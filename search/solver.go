package search

import (
	"slices"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

// The solver works on exact fractions without a fallback to math/big: the
// alterations, progression parameters and stream indices it combines are
// bounded by the system and alteration limits, and every intermediate
// numerator and denominator stays far below fraction.MaxComponentBits (at most
// about 2^209). The Must variants of fraction operations therefore cannot
// fail; a panic from them means that this bound is broken.

// degreeData contains exact interval alterations and their positional offsets
// from one possible letter of the first degree.
type degreeData struct {
	deltas  []fraction.Fraction
	offsets []int
}

// familySolver solves the finite alteration constraints of one tonic family.
type familySolver struct {
	sys        *system.System
	class      int
	letters    []letter.Letter
	data       map[letter.Letter]degreeData
	inputNames map[spelling.Spelling]struct{}
}

func makeDegreeData(sys *system.System, intervals []interval.Interval, first letter.Letter) (degreeData, bool) {
	data := degreeData{
		deltas:  make([]fraction.Fraction, len(intervals)),
		offsets: make([]int, len(intervals)),
	}
	chromatic := sys.Chromatic()
	modulus := sys.Classes()

	for i, current := range intervals {
		r := (current.Size() - 1) % letter.Count
		delta := ratOfAlteration(current.Deviation()).MustSubInt(int(naturalDeviation(first, r)))
		scaled := delta.MustMulInt(chromatic)
		if !scaled.IsInteger() {
			return degreeData{}, false
		}

		steps := int64(0)
		for j := range r {
			step, err := sys.StepAfter(first.Shift(j))
			if err != nil {
				return degreeData{}, false
			}
			steps += int64(step)
		}

		data.deltas[i] = delta
		data.offsets[i] = int(floorMod(steps+int64(exactInt(scaled)), int64(modulus)))
	}

	return data, true
}

var (
	naturalOffsets = [letter.Count]int64{0, 2, 4, 5, 7, 9, 11}
	basicSemitones = [letter.Count]int64{0, 2, 4, 5, 7, 9, 11}
)

func naturalDeviation(first letter.Letter, r int) int64 {
	steps := (naturalOffsets[(first.Ordinal()+r)%letter.Count] - naturalOffsets[first.Ordinal()] + 12) % 12
	return steps - basicSemitones[r]
}

func ratOfAlteration(value alteration.Alteration) fraction.Fraction {
	return fraction.MustNew(value.Fraction())
}

func alterationOfRat(value fraction.Fraction) (alteration.Alteration, bool) {
	num, den, ok := value.ReducedPair()
	if !ok {
		return alteration.Alteration{}, false
	}

	result, err := alteration.FromFraction(num, den)
	return result, err == nil
}

// exactInt returns the value of an integer fraction that is known to fit in
// int.
func exactInt(value fraction.Fraction) int {
	result, ok := value.Int()
	if !ok {
		panic("search: internal invariant violated: exact value is not an int")
	}
	return result
}

func streamValue(base, step fraction.Fraction, t int64) fraction.Fraction {
	return base.MustAdd(step.MustMulInt(int(t)))
}

// solutionStream is an ordered arithmetic stream of compatible alterations.
// Its values are base + step*(first + stride*n), within first..last.
type solutionStream struct {
	letter      letter.Letter
	base, step  fraction.Fraction
	first, last int64
	stride      int64
	single      bool
}

type valueConstraint struct {
	lo, hi      int64
	progression system.Progression
}

// exactProgression keeps the exact bounds of a progression so that they are
// converted from alterations once per solver run.
type exactProgression struct {
	progression system.Progression
	first, last fraction.Fraction
}

func exactProgressions(progressions []system.Progression) []exactProgression {
	result := make([]exactProgression, len(progressions))
	for i, progression := range progressions {
		result[i] = exactProgression{
			progression: progression,
			first:       ratOfAlteration(progression.First()),
			last:        ratOfAlteration(progression.Last()),
		}
	}
	return result
}

// streams returns the solution streams of every letter; a nil limit means no
// limit on the absolute alteration.
func (s familySolver) streams(limit *fraction.Fraction) []solutionStream {
	progressions := exactProgressions(s.sys.Alterations().Progressions())
	result := make([]solutionStream, 0)

	for _, currentLetter := range s.letters {
		data, exists := s.data[currentLetter]
		if !exists {
			continue
		}

		for _, progression := range progressions {
			result = append(result, s.streamsForProgression(currentLetter, data, progression, progressions, limit)...)
		}
	}

	return result
}

func (s familySolver) streamsForProgression(currentLetter letter.Letter, data degreeData,
	exact exactProgression, progressions []exactProgression, limit *fraction.Fraction,
) []solutionStream {
	progression := exact.progression
	if progression.Den() == 0 {
		value := exact.first
		if !s.singleMatches(currentLetter, value) || !withinLimit(value, limit) || !s.compatible(value, data) {
			return nil
		}

		return []solutionStream{{
			letter: currentLetter,
			base:   value,
			step:   fraction.Zero(),
			stride: 1,
			single: true,
		}}
	}

	d := int64(progression.Den())
	first, last := exact.first, exact.last
	chromatic := int64(s.sys.Chromatic())
	stepShift := chromatic / d
	firstShift := first.MustMulInt(int(chromatic))
	if !firstShift.IsInteger() {
		return nil
	}

	offset, err := s.sys.Offset(currentLetter)
	if err != nil {
		return nil
	}

	right := int64(s.class-offset) - int64(exactInt(firstShift))
	n0, period, ok := solveCongruence(stepShift, right, int64(s.sys.Classes()))
	if !ok {
		return nil
	}

	base := first.MustAdd(fraction.MustNew(int(n0), int(d)))
	step := fraction.MustNew(int(period), int(d))
	nMax := last.MustSub(first).MustMulInt(int(d))
	if !nMax.IsInteger() {
		return nil
	}

	lo := ceilDiv(-n0, period)
	hi := floorDiv(int64(exactInt(nMax))-n0, period)
	if limit != nil {
		lower := limit.MustNeg().MustSub(base).MustDiv(step)
		upper := limit.MustSub(base).MustDiv(step)
		lo = max(lo, ceilRat(lower))
		hi = min(hi, floorRat(upper))
	}

	if lo > hi {
		return nil
	}

	// With only the first degree, the source progression already proves the
	// sole membership condition a ∈ A. Avoid preparing periodic residues.
	if len(data.deltas) == 1 {
		return []solutionStream{{
			letter: currentLetter,
			base:   base,
			step:   step,
			first:  lo,
			last:   hi,
			stride: 1,
		}}
	}

	return s.compatibleStreams(currentLetter, data, progressions, base, step, d, period, lo, hi)
}

func (s familySolver) singleMatches(currentLetter letter.Letter, value fraction.Fraction) bool {
	offset, err := s.sys.Offset(currentLetter)
	if err != nil {
		return false
	}

	shift := value.MustMulInt(s.sys.Chromatic())
	if !shift.IsInteger() {
		return false
	}

	return floorMod(int64(offset)+int64(exactInt(shift)), int64(s.sys.Classes())) == int64(s.class)
}

func withinLimit(value fraction.Fraction, limit *fraction.Fraction) bool {
	return limit == nil || value.MustAbs().Compare(*limit) <= 0
}

func (s familySolver) compatible(value fraction.Fraction, data degreeData) bool {
	rule := s.sys.Alterations()
	for _, delta := range data.deltas {
		altered, ok := alterationOfRat(value.MustAdd(delta))
		if !ok {
			return false
		}

		contains, err := rule.Contains(altered)
		if err != nil || !contains {
			return false
		}
	}

	return true
}

func (s familySolver) compatibleStreams(currentLetter letter.Letter, data degreeData,
	progressions []exactProgression, base, step fraction.Fraction, d, period, lo, hi int64,
) []solutionStream {
	constraints := make([][]valueConstraint, len(data.deltas))
	for j := range constraints {
		constraints[j] = make([]valueConstraint, len(progressions))
	}
	events := make([]int64, 0, 2+2*len(data.deltas)*len(progressions))
	events = append(events, lo, hi+1)

	// The stream index of a value v is (v - base)/step = (v - base)*d/period;
	// scaling the bounds and deltas once leaves one subtraction per pair.
	scaledDeltas := make([]fraction.Fraction, len(data.deltas))
	for j, delta := range data.deltas {
		scaledDeltas[j] = toStreamIndex(delta, d, period)
	}

	for k, exact := range progressions {
		lower := toStreamIndex(exact.first.MustSub(base), d, period)
		upper := toStreamIndex(exact.last.MustSub(base), d, period)
		for j, delta := range scaledDeltas {
			constraint := valueConstraint{
				lo:          ceilRat(lower.MustSub(delta)),
				hi:          floorRat(upper.MustSub(delta)),
				progression: exact.progression,
			}
			constraints[j][k] = constraint
			events = append(events, constraint.lo, constraint.hi+1)
		}
	}

	slices.Sort(events)
	events = slices.Compact(events)
	result := make([]solutionStream, 0)

	for i := range len(events) - 1 {
		start, end := max(lo, events[i]), min(hi, events[i+1]-1)
		if start > end {
			continue
		}

		active := make([][]system.Progression, len(constraints))
		possible := true
		for j, degreeConstraints := range constraints {
			for _, constraint := range degreeConstraints {
				if constraint.lo <= start && end <= constraint.hi {
					active[j] = append(active[j], constraint.progression)
				}
			}
			if len(active[j]) == 0 {
				possible = false
				break
			}
		}
		if !possible {
			continue
		}

		lastResidue := min(end, start+d-1)
		for t := start; t <= lastResidue; t++ {
			if compatibleResidue(base, step, data.deltas, active, t) {
				result = append(result, solutionStream{
					letter: currentLetter,
					base:   base,
					step:   step,
					first:  t,
					last:   end,
					stride: d,
				})
			}
		}
	}

	return result
}

func toStreamIndex(value fraction.Fraction, d, period int64) fraction.Fraction {
	return value.MustMulInt(int(d)).MustDivInt(int(period))
}

func compatibleResidue(base, step fraction.Fraction, deltas []fraction.Fraction, active [][]system.Progression, t int64) bool {
	value := streamValue(base, step, t)
	for j, delta := range deltas {
		altered, ok := alterationOfRat(value.MustAdd(delta))
		if !ok {
			return false
		}

		accepted := false
		for _, progression := range active[j] {
			if progression.Contains(altered) {
				accepted = true
				break
			}
		}
		if !accepted {
			return false
		}
	}

	return true
}

// representative returns a winner after processing every cursor at the first
// reachable magnitude of alteration. It never enumerates the whole family.
func (s familySolver) representative() (spelling.Spelling, bool) {
	cursors := newSolutionCursors(s.streams(nil))
	var (
		winner    spelling.Spelling
		winnerKey int
		found     bool
	)

	for {
		var (
			best     fraction.Fraction
			haveBest bool
		)
		for i := range cursors {
			if cursors[i].done {
				continue
			}

			magnitude := cursors[i].value().MustAbs()
			if !haveBest || magnitude.Compare(best) < 0 {
				best, haveBest = magnitude, true
			}
		}
		if !haveBest {
			return spelling.Spelling{}, false
		}

		for i := range cursors {
			cursor := &cursors[i]
			if cursor.done || cursor.value().MustAbs().Compare(best) != 0 {
				continue
			}

			name, ok := cursor.name()
			if ok {
				score := 0
				if _, exists := s.inputNames[name]; exists {
					score = 1
				}

				if !found || score > winnerKey || score == winnerKey && name.Compare(winner) < 0 {
					winner, winnerKey, found = name, score, true
				}
			}
			cursor.advance()
		}

		if found {
			return winner, true
		}
	}
}

type solutionCursor struct {
	stream solutionStream
	t      int64
	up     bool
	done   bool
}

func newSolutionCursors(streams []solutionStream) []solutionCursor {
	result := make([]solutionCursor, 0, 2*len(streams))
	for _, stream := range streams {
		if stream.single {
			cursor := solutionCursor{stream: stream, up: stream.base.Sign() >= 0}
			result = append(result, cursor)
			continue
		}

		zero := stream.base.MustNeg().MustDiv(stream.step)
		up := alignUp(ceilRat(zero), stream.first, stream.stride)
		if up <= stream.last {
			result = append(result, solutionCursor{stream: stream, t: up, up: true})
		}

		down := alignDown(floorRat(zero), stream.first, stream.stride)
		if down >= stream.first {
			result = append(result, solutionCursor{stream: stream, t: down})
		}
	}

	return result
}

func (c solutionCursor) value() fraction.Fraction {
	return streamValue(c.stream.base, c.stream.step, c.t)
}

func (c solutionCursor) name() (spelling.Spelling, bool) {
	value, ok := alterationOfRat(c.value())
	if !ok {
		return spelling.Spelling{}, false
	}

	name, err := spelling.New(c.stream.letter, value)
	return name, err == nil
}

func (c *solutionCursor) advance() {
	if c.stream.single {
		c.done = true
		return
	}

	if c.up {
		if c.t > c.stream.last-c.stream.stride {
			c.done = true
		} else {
			c.t += c.stream.stride
		}
		return
	}

	if c.t < c.stream.first+c.stream.stride {
		c.done = true
	} else {
		c.t -= c.stream.stride
	}
}

// spellings enumerates the names of the family; a nil limit means no limit on
// the absolute alteration.
func (s familySolver) spellings(limit *fraction.Fraction) func(func(spelling.Spelling) bool) {
	streams := s.streams(limit)
	return func(yield func(spelling.Spelling) bool) {
		for _, currentLetter := range s.letters {
			cursors := make([]solutionCursor, 0)
			for _, stream := range streams {
				if stream.letter == currentLetter {
					cursors = append(cursors, solutionCursor{stream: stream, t: stream.first, up: true})
				}
			}

			var (
				last    spelling.Spelling
				started bool
			)
			for {
				best := -1
				var value fraction.Fraction
				for i := range cursors {
					if cursors[i].done {
						continue
					}
					current := cursors[i].value()
					if best < 0 || current.Compare(value) < 0 {
						best, value = i, current
					}
				}
				if best < 0 {
					break
				}

				name, ok := cursors[best].name()
				cursors[best].advance()
				if !ok || started && name == last {
					continue
				}
				if !yield(name) {
					return
				}
				last, started = name, true
			}
		}
	}
}

func alignUp(value, first, stride int64) int64 {
	return first + ceilDiv(value-first, stride)*stride
}

func alignDown(value, first, stride int64) int64 {
	return first + floorDiv(value-first, stride)*stride
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

func ceilDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && a > 0 {
		q++
	}
	return q
}

func floorRat(value fraction.Fraction) int64 {
	return int64(value.MustRoundToInt(fraction.RoundFloor))
}

func ceilRat(value fraction.Fraction) int64 {
	return int64(value.MustRoundToInt(fraction.RoundCeil))
}

func floorMod(a, b int64) int64 {
	r := a % b
	if r < 0 {
		r += b
	}
	return r
}

func gcd(a, b int64) int64 {
	if a < 0 {
		a = -a
	}
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func solveCongruence(a, b, modulus int64) (start, period int64, ok bool) {
	divisor := gcd(a, modulus)
	b = floorMod(b, modulus)
	if b%divisor != 0 {
		return 0, 0, false
	}

	period = modulus / divisor
	if period == 1 {
		return 0, period, true
	}

	inverse := modInverse(floorMod(a/divisor, period), period)
	start = floorMod(floorMod(b/divisor, period)*inverse, period)
	return start, period, true
}

func modInverse(a, modulus int64) int64 {
	oldR, r := a, modulus
	oldS, s := int64(1), int64(0)
	for r != 0 {
		q := oldR / r
		oldR, r = r, oldR-q*r
		oldS, s = s, oldS-q*s
	}
	return floorMod(oldS, modulus)
}
