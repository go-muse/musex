package mode_test

import (
	"math"
	"math/big"
	"slices"
	"strconv"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/scale"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file check rule Р-19 and the exact coordinates of
// template §4.4.4 used by mode: only the promised result must be whole and
// representable. Expectations come from an independent math/big oracle built
// from the public intervals, alterations, and system definitions.

const (
	// primeP and primeQ are the two largest primes below 2^16; their product
	// exceeds alteration.MaxDenominator.
	primeP = 65521
	primeQ = 65519
)

var (
	traditionalSteps = [letter.Count]int{2, 2, 1, 2, 2, 2, 1}
	// fractionalSteps define a system in which an alteration of 1/primeP is
	// exactly one position; it is not regular.
	fractionalSteps = [letter.Count]int{1, 1, 1, 1, 1, 1, primeP - 6}
	naturalBase     = [letter.Count]int64{0, 2, 4, 5, 7, 9, 11}
)

func fractionalSystem() *system.System {
	return system.MustFromSteps(letter.C, fractionalSteps, primeP, system.MustMultiples(primeP), "p-fractional test system")
}

// exactCoordinate is the pair (t, v) of template §4.4.4: signed letter steps
// and chromatic distance in traditional semitones.
type exactCoordinate struct {
	t *big.Int
	v *big.Rat
}

func zeroCoordinate() exactCoordinate {
	return exactCoordinate{t: new(big.Int), v: new(big.Rat)}
}

// naturalAt is the traditional semitone offset of the natural letter that lies
// letters letter steps above C0.
func naturalAt(letters *big.Int) *big.Int {
	q, m := new(big.Int).DivMod(letters, big.NewInt(letter.Count), new(big.Int))
	q.Mul(q, big.NewInt(12))
	return q.Add(q, big.NewInt(naturalBase[m.Int64()]))
}

func coordinateOfInterval(value interval.Interval) exactCoordinate {
	t := big.NewInt(int64(value.Size()) - 1)
	num, den := value.Deviation().Fraction()
	v := big.NewRat(int64(num), int64(den))
	v.Add(v, new(big.Rat).SetInt(naturalAt(t)))
	if value.IsDescending() {
		t.Neg(t)
		v.Neg(v)
	}
	return exactCoordinate{t: t, v: v}
}

func (c exactCoordinate) plus(o exactCoordinate) exactCoordinate {
	return exactCoordinate{t: new(big.Int).Add(c.t, o.t), v: new(big.Rat).Add(c.v, o.v)}
}

func (c exactCoordinate) minus(o exactCoordinate) exactCoordinate {
	return exactCoordinate{t: new(big.Int).Sub(c.t, o.t), v: new(big.Rat).Sub(c.v, o.v)}
}

func (c exactCoordinate) times(n *big.Int) exactCoordinate {
	return exactCoordinate{t: new(big.Int).Mul(c.t, n), v: new(big.Rat).Mul(c.v, new(big.Rat).SetInt(n))}
}

func (c exactCoordinate) equal(o exactCoordinate) bool {
	return c.t.Cmp(o.t) == 0 && c.v.Cmp(o.v) == 0
}

func alterationFits(a *big.Rat) bool {
	limit := new(big.Rat).SetInt64(alteration.MaxMagnitude)
	return new(big.Rat).Abs(a).Cmp(limit) <= 0 && a.Denom().Cmp(big.NewInt(alteration.MaxDenominator)) <= 0
}

func intFits(value *big.Int) bool {
	return value.Cmp(big.NewInt(math.MinInt)) >= 0 && value.Cmp(big.NewInt(math.MaxInt)) <= 0
}

func alterationOf(a *big.Rat) alteration.Alteration {
	return alteration.MustFromFraction(int(a.Num().Int64()), int(a.Denom().Int64()))
}

// deviation returns the inverse rule of §4.4.4 for an ascending coordinate.
func (c exactCoordinate) ascending() (interval.Interval, bool) {
	if c.t.Sign() <= 0 {
		return interval.Interval{}, false
	}
	size := new(big.Int).Add(c.t, big.NewInt(1))
	deviation := new(big.Rat).Sub(c.v, new(big.Rat).SetInt(naturalAt(c.t)))
	if !intFits(size) || !alterationFits(deviation) {
		return interval.Interval{}, false
	}
	return interval.MustFromDeviation(int(size.Int64()), alterationOf(deviation)), true
}

// representable reports whether a coordinate is an interval.Interval value.
func (c exactCoordinate) representable() bool {
	if c.t.Sign() == 0 {
		return alterationFits(c.v)
	}
	size := new(big.Int).Abs(c.t)
	letters := new(big.Int).Set(size)
	size.Add(size, big.NewInt(1))
	deviation := new(big.Rat).Set(c.v)
	if c.t.Sign() < 0 {
		deviation.Neg(deviation)
	}
	deviation.Sub(deviation, new(big.Rat).SetInt(naturalAt(letters)))
	return intFits(size) && alterationFits(deviation)
}

// exactStructure holds the degree intervals and the cycle of a closed mode.
type exactStructure struct {
	degrees []exactCoordinate
	cycle   exactCoordinate
}

func exactClosed(adjacent []interval.Interval) exactStructure {
	current := zeroCoordinate()
	degrees := make([]exactCoordinate, 0, len(adjacent))
	for _, value := range adjacent {
		degrees = append(degrees, current)
		current = current.plus(coordinateOfInterval(value))
	}
	return exactStructure{degrees: degrees, cycle: current}
}

func (s exactStructure) at(number, cycle int) exactCoordinate {
	return s.degrees[number-1].plus(s.cycle.times(big.NewInt(int64(cycle))))
}

// shifted returns the place offset elements after start in structural order.
func (s exactStructure) shifted(start mode.Start, offset int) exactCoordinate {
	k := len(s.degrees)
	g := start.Index + offset
	q, r := g/k, g%k
	if r < 0 {
		q, r = q-1, r+k
	}
	cycles := new(big.Int).Add(big.NewInt(int64(start.Cycle)), big.NewInt(int64(q)))
	return s.degrees[r].plus(s.cycle.times(cycles))
}

// exactName is a note name with an optional octave as the number of letter
// steps above C0 and an exact alteration.
type exactName struct {
	letters *big.Int
	alt     *big.Rat
}

func nameOf(s spelling.Spelling, octave int) exactName {
	l, a := s.Parts()
	letters := big.NewInt(int64(octave))
	letters.Mul(letters, big.NewInt(letter.Count))
	letters.Add(letters, big.NewInt(int64(l.Ordinal())))
	num, den := a.Fraction()
	return exactName{letters: letters, alt: big.NewRat(int64(num), int64(den))}
}

func (n exactName) moved(c exactCoordinate) exactName {
	letters := new(big.Int).Add(n.letters, c.t)
	alt := new(big.Rat).Add(n.alt, c.v)
	alt.Sub(alt, new(big.Rat).SetInt(naturalAt(letters)))
	alt.Add(alt, new(big.Rat).SetInt(naturalAt(n.letters)))
	return exactName{letters: letters, alt: alt}
}

func (n exactName) spelling() (spelling.Spelling, bool) {
	if !alterationFits(n.alt) {
		return spelling.Spelling{}, false
	}
	m := new(big.Int).Mod(n.letters, big.NewInt(letter.Count))
	return spelling.MustNew(letter.MustFromOrdinal(int(m.Int64())), alterationOf(n.alt)), true
}

// octaveFit classifies an octave of a built note.
type octaveFit uint8

const (
	octaveFits octaveFit = iota
	octaveBeyondInt
)

// octave returns the ASPN octave of the pitch with this name in the system
// FromSteps(letter.C, steps, chromatic, ...): the octave of its position, not
// the written octave (interval §4.9). The written octave, the number of
// letter steps divided by seven, is an intermediate value and may lie beyond
// int when the Octave fits (mode §4 on the errors of building notes; system
// §5.9 «Регистр записи», ОП-21 and ОП-22).
func (n exactName) octave(steps [letter.Count]int, chromatic int) (int, octaveFit) {
	var classes int64
	for _, step := range steps {
		classes += int64(step)
	}
	pos := n.position(steps, chromatic)
	sounding := new(big.Int).Div(pos.Num(), new(big.Int).Mul(pos.Denom(), big.NewInt(classes)))
	if !intFits(sounding) {
		return 0, octaveBeyondInt
	}
	return int(sounding.Int64()), octaveFits
}

// nameAtASPN is the name s of the note with the ASPN number aspn: its written
// octave is aspn minus the carry ⌊(p(l) + a·c)/N⌋ of s in the system
// FromSteps(letter.C, steps, chromatic, ...).
func nameAtASPN(s spelling.Spelling, aspn int, steps [letter.Count]int, chromatic int) exactName {
	shift := nameOf(s, 0).position(steps, chromatic)
	var classes int64
	for _, step := range steps {
		classes += int64(step)
	}
	carry := new(big.Int).Div(shift.Num(), new(big.Int).Mul(shift.Denom(), big.NewInt(classes)))
	written := new(big.Int).Sub(big.NewInt(int64(aspn)), carry)
	l, a := s.Parts()
	letters := written.Mul(written, big.NewInt(letter.Count))
	letters.Add(letters, big.NewInt(int64(l.Ordinal())))
	num, den := a.Fraction()
	return exactName{letters: letters, alt: big.NewRat(int64(num), int64(den))}
}

// octaveIn is the octave rule of a system for checkBuiltNote and
// checkExpansion; nil means a result without octaves.
type octaveIn func(exactName) (int, octaveFit)

func octaveRule(steps [letter.Count]int, chromatic int) octaveIn {
	return func(n exactName) (int, octaveFit) { return n.octave(steps, chromatic) }
}

// position is the position of the name in the system FromSteps(letter.C,
// steps, chromatic, ...).
func (n exactName) position(steps [letter.Count]int, chromatic int) *big.Rat {
	q, m := new(big.Int).DivMod(n.letters, big.NewInt(letter.Count), new(big.Int))
	var classes, offset int64
	for i, step := range steps {
		if int64(i) < m.Int64() {
			offset += int64(step)
		}
		classes += int64(step)
	}
	q.Mul(q, big.NewInt(classes))
	q.Add(q, big.NewInt(offset))
	pos := new(big.Rat).SetInt(q)
	return pos.Add(pos, new(big.Rat).Mul(n.alt, new(big.Rat).SetInt64(int64(chromatic))))
}

func deviated(name string, num, den int) interval.Interval {
	base := interval.MustParse(name)
	return interval.MustFromDeviation(base.Size(), base.Deviation().MustAdd(alteration.MustFromFraction(num, den)))
}

type exactFixture struct {
	name     string
	adjacent []interval.Interval
	// integer fixtures have only integer deviations, so the traditional system
	// admits their names; fractional fixtures with only primeP denominators
	// are admissible in fractionalSystem.
	integer, inFractional bool
}

func (f exactFixture) mode(t testing.TB) mode.Mode {
	t.Helper()
	m, err := mode.ClosedFromIntervals(f.adjacent)
	require.NoError(t, err)
	return m
}

func exactFixtures() []exactFixture {
	const magnitude = alteration.MaxMagnitude
	nearLimit := magnitude*primeP - 1 // (2^24 - 1/p)·p
	return []exactFixture{
		{name: "ionian", adjacent: intervals(ionian), integer: true, inFractional: true},
		{name: "fourth cycle", adjacent: intervals("M2 M2 m2"), integer: true, inFractional: true},
		{
			name: "integer extreme",
			adjacent: []interval.Interval{
				deviated("M2", magnitude-1, 1), deviated("M2", 1-magnitude, 1),
				interval.MinorSecond(), interval.MajorSecond(), interval.MajorSecond(), interval.MajorSecond(), interval.MinorSecond(),
			},
			integer: true, inFractional: true,
		},
		{
			name: "fractional drift",
			adjacent: []interval.Interval{
				deviated("M2", 1, primeP), interval.MajorSecond(), interval.MinorSecond(),
				interval.MajorSecond(), interval.MajorSecond(), interval.MajorSecond(), interval.MinorSecond(),
			},
			inFractional: true,
		},
		{
			name: "fractional near limit",
			adjacent: []interval.Interval{
				deviated("M2", nearLimit, primeP), deviated("M2", -nearLimit, primeP),
				interval.MinorSecond(), interval.MajorSecond(), interval.MajorSecond(), interval.MajorSecond(), deviated("m2", -1, primeP),
			},
			inFractional: true,
		},
		{
			name: "coprime balanced",
			adjacent: []interval.Interval{
				deviated("M2", 1, primeP), interval.MajorSecond(), deviated("m2", -1, primeP),
				deviated("M2", 1, primeQ), interval.MajorSecond(), deviated("M2", -1, primeQ), interval.MinorSecond(),
			},
		},
	}
}

func extremeCycles() []int {
	const magnitude = alteration.MaxMagnitude
	return []int{
		0, 1, -1, 7, -7, primeP, -primeP, 1 << 40, -(1 << 40),
		primeP*magnitude - 1, primeP * magnitude, primeP*magnitude + 1, -primeP * magnitude, -primeP*magnitude - 1,
		math.MaxInt / 7, math.MinInt / 7, math.MaxInt - 1, math.MaxInt, math.MinInt + 1, math.MinInt,
	}
}

func checkBuiltNote(t *testing.T, want exactName, rule octaveIn, got note.Note, err error, context string) {
	t.Helper()
	withOctave := rule != nil
	name, nameOK := want.spelling()
	fit := octaveFits
	var octave int
	if withOctave {
		octave, fit = rule(want)
	}
	if !nameOK || fit != octaveFits {
		require.Error(t, err, context)
		checkError(t, err, mode.ErrCannotBuildNote)
		return
	}
	require.NoError(t, err, context)
	assert.True(t, name.Equal(got.Spelling()), "%s: got %s, want %s", context, got.Spelling(), name)
	if withOctave {
		assert.Equal(t, octave, got.MustASPN(), context)
	} else {
		assert.False(t, got.HasOctave(), context)
	}
}

func TestNoteFromExactCycles(t *testing.T) {
	t.Parallel()
	starts := []spelling.Spelling{
		spelling.C(), spelling.G(), spelling.FSharp(),
		spelling.MustNew(letter.D, alteration.MustFromFraction(-3, primeP)),
		spelling.MustNew(letter.C, alteration.MustFromFraction(1, primeQ)),
	}
	for _, f := range exactFixtures() {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			m := f.mode(t)
			exact := exactClosed(f.adjacent)
			for _, start := range starts {
				first := note.MustFromSpelling(start, cents.Zero(), nil)
				for number := 1; number <= m.Len(); number++ {
					for _, cycle := range extremeCycles() {
						context := start.String() + " " + strconv.Itoa(number) + " " + strconv.Itoa(cycle)
						want := nameOf(start, 0).moved(exact.at(number, cycle))
						got, err := m.NoteFrom(first, number, cycle)
						checkBuiltNote(t, want, nil, got, err, context)
					}
				}
			}
		})
	}
}

func TestNoteFromInExactCycles(t *testing.T) {
	t.Parallel()
	traditional := system.Traditional()
	fractional := fractionalSystem()
	for _, f := range exactFixtures() {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			m := f.mode(t)
			exact := exactClosed(f.adjacent)
			type target struct {
				sys   *system.System
				rule  octaveIn
				start spelling.Spelling
				aspn  int
			}
			var targets []target
			traditionalRule := octaveRule(traditionalSteps, 1)
			if f.integer {
				targets = append(targets, target{traditional, traditionalRule, spelling.D(), 4}, target{traditional, traditionalRule, spelling.BFlat(), -3})
			}
			if f.inFractional {
				targets = append(targets, target{fractional, octaveRule(fractionalSteps, primeP), spelling.MustNew(letter.E, alteration.MustFromFraction(5, primeP)), 2})
			}
			for _, tg := range targets {
				first := note.MustFromASPN(tg.start, tg.aspn, cents.Zero(), nil)
				for number := 1; number <= m.Len(); number++ {
					for _, cycle := range extremeCycles() {
						context := tg.sys.Name() + " " + strconv.Itoa(number) + " " + strconv.Itoa(cycle)
						want := nameOf(tg.start, tg.aspn).moved(exact.at(number, cycle))
						got, err := m.NoteFromIn(tg.sys, first, number, cycle)
						checkBuiltNote(t, want, tg.rule, got, err, context)
					}
				}
			}
		})
	}
	t.Run("ionian at the largest octave", func(t *testing.T) {
		t.Parallel()
		d4 := note.MustFromASPN(spelling.D(), 4, cents.Zero(), nil)
		_, err := mode.MustFromName("Ionian").NoteFromIn(traditional, d4, 7, math.MaxInt)
		checkError(t, err, mode.ErrCannotBuildNote)
		got, err := mode.MustFromName("Ionian").NoteFromIn(traditional, d4, 7, math.MaxInt-5)
		require.NoError(t, err)
		assert.True(t, spelling.CSharp().Equal(got.Spelling()))
		assert.Equal(t, math.MaxInt, got.MustASPN())
	})
}

// TestWrittenOctaveBeyondInt checks that a written octave beyond int is an
// intermediate value: a note whose name is representable and whose Octave fits
// in int is built, and only an Octave beyond int is ErrCannotBuildNote.
func TestWrittenOctaveBeyondInt(t *testing.T) {
	t.Parallel()
	traditional := system.Traditional()
	rule := octaveRule(traditionalSteps, 1)
	cFlat := spelling.MustNew(letter.C, alteration.MustFromInt(-1))
	bSharp := spelling.MustNew(letter.B, alteration.MustFromInt(1))
	ionianMode := mode.MustFromName("Ionian")
	ionianExact := exactClosed(intervals(ionian))

	t.Run("NoteFromIn", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name          string
			start         spelling.Spelling
			aspn, cycle   int
			wantASPN      int
			cannotBuildIt bool
		}{
			{name: "C flat up to the largest octave", start: cFlat, aspn: math.MaxInt - 1, cycle: 1, wantASPN: math.MaxInt},
			{name: "B sharp down to the smallest octave", start: bSharp, aspn: math.MinInt + 1, cycle: -1, wantASPN: math.MinInt},
			{name: "C flat above the largest octave", start: cFlat, aspn: math.MaxInt, cycle: 1, cannotBuildIt: true},
			{name: "B sharp below the smallest octave", start: bSharp, aspn: math.MinInt, cycle: -1, cannotBuildIt: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				first := note.MustFromASPN(tc.start, tc.aspn, cents.Zero(), nil)
				got, err := ionianMode.NoteFromIn(traditional, first, 1, tc.cycle)
				want := nameAtASPN(tc.start, tc.aspn, traditionalSteps, 1).moved(ionianExact.at(1, tc.cycle))
				checkBuiltNote(t, want, rule, got, err, tc.name)
				if tc.cannotBuildIt {
					checkError(t, err, mode.ErrCannotBuildNote)
					return
				}
				require.NoError(t, err)
				assert.True(t, tc.start.Equal(got.Spelling()), "got %s", got.Spelling())
				assert.Equal(t, tc.wantASPN, got.MustASPN())
			})
		}
	})

	t.Run("NotesFromIn", func(t *testing.T) {
		t.Parallel()
		locrian := mode.MustFromName("Locrian")
		dFlat := spelling.MustNew(letter.D, alteration.MustFromInt(-1))
		got, err := locrian.NotesFromIn(traditional, note.MustFromASPN(dFlat, math.MaxInt, cents.Zero(), nil))
		require.NoError(t, err)
		require.Len(t, got, 7)
		origin := nameAtASPN(dFlat, math.MaxInt, traditionalSteps, 1)
		exact := exactClosed(locrian.Template().AdjacentIntervals())
		for i, n := range got {
			want := origin.moved(exact.degrees[i])
			name, ok := want.spelling()
			require.True(t, ok)
			octave, fit := rule(want)
			require.Equal(t, octaveFits, fit)
			assert.True(t, name.Equal(n.Spelling()), "note %d: got %s, want %s", i, n.Spelling(), name)
			assert.Equal(t, math.MaxInt, octave, "note %d", i)
			assert.Equal(t, math.MaxInt, n.MustASPN(), "note %d", i)
		}
		last, _ := origin.moved(exact.degrees[6]).spelling()
		assert.True(t, cFlat.Equal(last))
		assert.False(t, intFits(new(big.Int).Div(origin.moved(exact.degrees[6]).letters, big.NewInt(letter.Count))),
			"the written octave of the last note must lie beyond int")
	})

	t.Run("FromTonicCountIn", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name      string
			tonic     spelling.Spelling
			aspn      int
			direction scale.Direction
			step      int
			lastASPN  int
		}{
			{name: "C flat forward", tonic: cFlat, aspn: math.MaxInt - 1, direction: scale.Forward, step: 1, lastASPN: math.MaxInt},
			{name: "B sharp backward", tonic: bSharp, aspn: math.MinInt + 1, direction: scale.Backward, step: -1, lastASPN: math.MinInt},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				first := note.MustFromASPN(tc.tonic, tc.aspn, cents.Zero(), nil)
				got, err := ionianMode.FromTonicCountIn(traditional, first, 8, mode.BuildOptions{Direction: tc.direction})
				want, ok := expectedExpansion(nameAtASPN(tc.tonic, tc.aspn, traditionalSteps, 1), ionianExact, mode.Start{}, 8, tc.step)
				require.True(t, ok)
				checkExpansion(t, want, ok, rule, got, err)
				require.NoError(t, err)
				ns := got.Notes()
				require.Len(t, ns, 8)
				assert.True(t, tc.tonic.Equal(ns[7].Spelling()), "got %s", ns[7].Spelling())
				assert.Equal(t, tc.lastASPN, ns[7].MustASPN())
			})
		}
	})

	// In these cases the modes have cycles longer than seven letter steps, and
	// the letter steps of the transfer, divided by seven, lie beyond int, while
	// the built note may still fit.
	octaves := []interval.Interval{interval.PerfectOctave(), interval.PerfectOctave()}
	widest := []interval.Interval{interval.MustFromDeviation(math.MaxInt, alteration.MustFromInt(0))}
	bFive := spelling.MustNew(letter.B, alteration.MustFromInt(5))

	t.Run("NoteFromIn with cycle letter steps beyond int", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name          string
			adjacent      []interval.Interval
			aspn          int
			number, cycle int
			want          spelling.Spelling
			wantASPN      int
			cannotBuildIt bool
		}{
			{name: "two octaves up to the octave below the largest", adjacent: octaves, aspn: math.MinInt, number: 1, cycle: math.MaxInt, want: spelling.C(), wantASPN: math.MaxInt - 1},
			{name: "two octaves up to the largest octave", adjacent: octaves, aspn: math.MinInt, number: 2, cycle: math.MaxInt, want: spelling.C(), wantASPN: math.MaxInt},
			{name: "two octaves down to the octave above the smallest", adjacent: octaves, aspn: math.MaxInt, number: 1, cycle: -math.MaxInt, want: spelling.C(), wantASPN: math.MinInt + 1},
			{name: "two octaves down to the smallest octave", adjacent: octaves, aspn: math.MaxInt, number: 2, cycle: math.MinInt, want: spelling.C(), wantASPN: math.MinInt},
			{name: "two octaves below the smallest octave", adjacent: octaves, aspn: math.MaxInt, number: 1, cycle: math.MinInt, cannotBuildIt: true},
			{name: "widest interval eight cycles", adjacent: widest, aspn: math.MinInt, number: 1, cycle: 8, want: bFive, wantASPN: 1317624576693539399},
			{name: "widest interval nine cycles", adjacent: widest, aspn: math.MinInt, number: 1, cycle: 9},
			{name: "widest interval sixteen cycles", adjacent: widest, aspn: math.MinInt, number: 1, cycle: 16, cannotBuildIt: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				m, err := mode.ClosedFromIntervals(tc.adjacent)
				require.NoError(t, err)
				exact := exactClosed(tc.adjacent)
				c := exact.at(tc.number, tc.cycle)
				// The class of inputs: letter steps of at least 7·MaxInt + 7 or
				// below 7·MinInt, that is, ⌊letters/7⌋ beyond int.
				require.False(t, intFits(new(big.Int).Div(c.t, big.NewInt(letter.Count))),
					"the letter steps of the transfer divided by seven must lie beyond int")
				first := note.MustFromASPN(spelling.C(), tc.aspn, cents.Zero(), nil)
				got, err := m.NoteFromIn(traditional, first, tc.number, tc.cycle)
				want := nameAtASPN(spelling.C(), tc.aspn, traditionalSteps, 1).moved(c)
				checkBuiltNote(t, want, rule, got, err, tc.name)
				if tc.cannotBuildIt {
					checkError(t, err, mode.ErrCannotBuildNote)
					return
				}
				if tc.wantASPN == 0 {
					return
				}
				require.NoError(t, err)
				assert.True(t, tc.want.Equal(got.Spelling()), "got %s", got.Spelling())
				assert.Equal(t, tc.wantASPN, got.MustASPN())
			})
		}
	})

	t.Run("FromTonicCountIn with a start cycle beyond int letter steps", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name      string
			adjacent  []interval.Interval
			aspn      int
			start     mode.Start
			count     int
			direction scale.Direction
			buildable bool
		}{
			{name: "two octaves up to the largest octave", adjacent: octaves, aspn: math.MinInt, start: mode.Start{Cycle: math.MaxInt}, count: 2, direction: scale.Forward, buildable: true},
			{name: "two octaves above the largest octave", adjacent: octaves, aspn: math.MinInt, start: mode.Start{Cycle: math.MaxInt}, count: 3, direction: scale.Forward},
			{name: "two octaves from the second degree", adjacent: octaves, aspn: math.MinInt, start: mode.Start{Index: 1, Cycle: math.MaxInt}, count: 2, direction: scale.Forward},
			{name: "two octaves down to the smallest octave", adjacent: octaves, aspn: math.MaxInt, start: mode.Start{Index: 1, Cycle: math.MinInt}, count: 1, direction: scale.Backward, buildable: true},
			{name: "two octaves below the smallest octave", adjacent: octaves, aspn: math.MaxInt, start: mode.Start{Index: 1, Cycle: math.MinInt}, count: 2, direction: scale.Backward},
			{name: "widest interval from eight cycles", adjacent: widest, aspn: math.MinInt, start: mode.Start{Cycle: 8}, count: 2, direction: scale.Forward, buildable: true},
			{name: "widest interval back from eight cycles", adjacent: widest, aspn: math.MinInt, start: mode.Start{Cycle: 8}, count: 3, direction: scale.Backward, buildable: true},
			{name: "widest interval from sixteen cycles", adjacent: widest, aspn: math.MinInt, start: mode.Start{Cycle: 16}, count: 1, direction: scale.Forward},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				m, err := mode.ClosedFromIntervals(tc.adjacent)
				require.NoError(t, err)
				exact := exactClosed(tc.adjacent)
				step := 1
				if tc.direction == scale.Backward {
					step = -1
				}
				origin := nameAtASPN(spelling.C(), tc.aspn, traditionalSteps, 1)
				want, ok := expectedExpansion(origin, exact, tc.start, tc.count, step)
				first := note.MustFromASPN(spelling.C(), tc.aspn, cents.Zero(), nil)
				got, err := m.FromTonicCountIn(traditional, first, tc.count, mode.BuildOptions{Start: tc.start, Direction: tc.direction})
				checkExpansion(t, want, ok, rule, got, err)
				if tc.buildable {
					require.NoError(t, err)
				} else {
					checkError(t, err, mode.ErrCannotBuildNote)
				}
			})
		}
		t.Run("widest interval eight cycles is B quintuple sharp", func(t *testing.T) {
			t.Parallel()
			m, err := mode.ClosedFromIntervals(widest)
			require.NoError(t, err)
			first := note.MustFromASPN(spelling.C(), math.MinInt, cents.Zero(), nil)
			got, err := m.FromTonicCountIn(traditional, first, 1, mode.BuildOptions{Start: mode.Start{Cycle: 8}, Direction: scale.Forward})
			require.NoError(t, err)
			ns := got.Notes()
			require.Len(t, ns, 1)
			assert.True(t, bFive.Equal(ns[0].Spelling()), "got %s", ns[0].Spelling())
			assert.Equal(t, 1317624576693539399, ns[0].MustASPN())
		})
	})

	t.Run("FromTonicOctavesIn", func(t *testing.T) {
		t.Parallel()
		first := note.MustFromASPN(cFlat, math.MaxInt-1, cents.Zero(), nil)
		got, err := ionianMode.FromTonicOctavesIn(traditional, first, 1, mode.BuildOptions{Direction: scale.Forward})
		want, ok := expectedExpansion(nameAtASPN(cFlat, math.MaxInt-1, traditionalSteps, 1), ionianExact, mode.Start{}, 8, 1)
		require.True(t, ok)
		checkExpansion(t, want, ok, rule, got, err)
		require.NoError(t, err)
		ns := got.Notes()
		require.Len(t, ns, 8)
		assert.True(t, cFlat.Equal(ns[7].Spelling()), "got %s", ns[7].Spelling())
		assert.Equal(t, math.MaxInt, ns[7].MustASPN())
	})
}

func extremePlaces(k int) []mode.DegreePlace {
	var result []mode.DegreePlace
	for _, number := range []int{1, 2, k} {
		for _, cycle := range []int{0, 1, -1, primeP, 1 << 40, -(1 << 40), math.MaxInt / 12, math.MaxInt, math.MinInt} {
			result = append(result, place(number, cycle))
		}
	}
	return result
}

func TestStepsBetweenExactCycles(t *testing.T) {
	t.Parallel()
	traditional := system.Traditional()
	fractional := fractionalSystem()
	for _, f := range exactFixtures() {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			m := f.mode(t)
			exact := exactClosed(f.adjacent)
			places := extremePlaces(m.Len())
			t.Run("without a name", func(t *testing.T) {
				t.Parallel()
				for _, from := range places {
					for _, to := range places {
						diff := new(big.Rat).Sub(exact.at(to.Number, to.Cycle).v, exact.at(from.Number, from.Cycle).v)
						r := unnamed(m, traditional, from, to)
						switch {
						case !diff.IsInt():
							checkStepsFailure(t, r, interval.ErrFractionalSteps)
						case !intFits(diff.Num()):
							checkStepsFailure(t, r, mode.ErrOutOfRange, interval.ErrOutOfRange)
						default:
							checkStepsSuccess(t, r, system.Step(diff.Num().Int64()))
						}
					}
				}
			})
			if !f.inFractional {
				return
			}
			t.Run("from a name", func(t *testing.T) {
				t.Parallel()
				starts := []spelling.Spelling{spelling.C(), spelling.MustNew(letter.A, alteration.MustFromFraction(-7, primeP))}
				for _, start := range starts {
					origin := nameOf(start, 0)
					for _, from := range places {
						for _, to := range places {
							a := origin.moved(exact.at(from.Number, from.Cycle))
							b := origin.moved(exact.at(to.Number, to.Cycle))
							r := stepsRequest{m: m, sys: fractional, named: true, start: start, from: from, to: to}
							if !alterationFits(a.alt) || !alterationFits(b.alt) {
								checkStepsFailure(t, r, mode.ErrOutOfRange, interval.ErrOutOfRange, alteration.ErrOutOfRange)
								continue
							}
							diff := new(big.Rat).Sub(b.position(fractionalSteps, primeP), a.position(fractionalSteps, primeP))
							require.True(t, diff.IsInt())
							if !intFits(diff.Num()) {
								checkStepsFailure(t, r, mode.ErrOutOfRange, interval.ErrOutOfRange)
								continue
							}
							checkStepsSuccess(t, r, system.Step(diff.Num().Int64()))
						}
					}
				}
			})
		})
	}
}

func expectedPositions(origin exactName, exact exactStructure, steps [letter.Count]int, chromatic int) mode.Positions {
	k := len(exact.degrees)
	base := origin.position(steps, chromatic)
	positionAt := func(c exactCoordinate) system.Step {
		pos := new(big.Rat).Sub(origin.moved(c).position(steps, chromatic), base)
		return system.Step(pos.Num().Int64())
	}
	want := mode.Positions{Degrees: make([]system.Step, k), Adjacent: make([]system.Step, k), HasCycle: true}
	for j := range k {
		want.Degrees[j] = positionAt(exact.degrees[j])
	}
	want.Cycle = positionAt(exact.cycle)
	for j := range k - 1 {
		want.Adjacent[j] = want.Degrees[j+1] - want.Degrees[j]
	}
	want.Adjacent[k-1] = want.Cycle - want.Degrees[k-1]
	return want
}

func TestNumbersExactCoordinates(t *testing.T) {
	t.Parallel()
	traditional := system.Traditional()
	fractional := fractionalSystem()
	for _, f := range exactFixtures() {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			m := f.mode(t)
			exact := exactClosed(f.adjacent)
			got, err := m.Numbers(traditional)
			if f.integer {
				require.NoError(t, err)
				assert.Equal(t, expectedPositions(nameOf(spelling.C(), 0), exact, traditionalSteps, 1), got)
			} else {
				assert.ErrorIs(t, err, interval.ErrFractionalSteps)
			}
			if !f.inFractional {
				return
			}
			for _, num := range []int{-2, 2} {
				start := spelling.MustNew(letter.G, alteration.MustFromFraction(num, primeP))
				origin := nameOf(start, 0)
				representable := true
				for _, c := range append(slices.Clone(exact.degrees), exact.cycle) {
					_, ok := origin.moved(c).spelling()
					representable = representable && ok
				}
				got, err := m.NumbersFrom(fractional, start)
				if !representable {
					checkError(t, err, mode.ErrOutOfRange, interval.ErrOutOfRange)
					continue
				}
				require.NoError(t, err, start.String())
				assert.Equal(t, expectedPositions(origin, exact, fractionalSteps, primeP), got, start.String())
			}
		})
	}
}

func TestIntervalTableExactCoordinates(t *testing.T) {
	t.Parallel()
	for _, f := range exactFixtures() {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			m := f.mode(t)
			exact := exactClosed(f.adjacent)
			k := m.Len()
			span := func(from, distance int) exactCoordinate {
				return exact.shifted(mode.Start{Index: from - 1}, distance).minus(exact.degrees[from-1])
			}
			all := true
			var rows []exactCoordinate
			for from := 1; from <= k; from++ {
				for distance := 1; distance < k; distance++ {
					c := span(from, distance)
					all = all && c.representable()
					rows = append(rows, c)
				}
			}
			seq, err := m.Intervals()
			if !all {
				checkError(t, err, mode.ErrOutOfRange)
			} else {
				require.NoError(t, err)
				i := 0
				for row := range seq {
					require.Less(t, i, len(rows))
					assert.Equal(t, i/(k-1)+1, row.Degree.Number())
					assert.Equal(t, i%(k-1)+1, row.Distance)
					assert.True(t, coordinateOfInterval(row.Interval).equal(rows[i]), "row %d: %s", i, row.Interval)
					i++
				}
				assert.Equal(t, len(rows), i)
			}

			wants := []interval.Interval{interval.PerfectUnison(), deviated("M3", 1, primeQ)}
			if cycle, ok := exact.cycle.ascending(); ok {
				wants = append(wants, cycle)
			}
			for _, c := range rows {
				if value, ok := c.ascending(); ok {
					wants = append(wants, value)
				}
			}
			for _, want := range wants {
				target := coordinateOfInterval(want)
				var expected []int
				for from := 1; from <= k; from++ {
					for distance := 0; distance <= k; distance++ {
						if span(from, distance).equal(target) {
							expected = append(expected, from)
							break
						}
					}
				}
				got, err := m.DegreesForInterval(want)
				require.NoError(t, err, want.String())
				numbers := make([]int, len(got))
				for i, d := range got {
					numbers[i] = d.Number()
				}
				assert.Equal(t, expected, emptyNumbers(numbers), want.String())
			}
		})
	}
}

func TestFindIntervalExactCycles(t *testing.T) {
	t.Parallel()
	for _, f := range exactFixtures() {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			m := f.mode(t)
			exact := exactClosed(f.adjacent)
			k := m.Len()
			tmpl := m.Template()
			centers := []int{0, 3, 1 << 40, primeP*alteration.MaxMagnitude - 1}
			if exact.cycle.t.Sign() > 0 {
				centers = append(centers, int((math.MaxInt-int64(2*k))/exact.cycle.t.Int64())-2)
			}
			for _, center := range centers {
				window := mode.CycleWindow{First: center - 2, Last: center + 2}
				for _, ends := range [][2]int{{1, 1}, {1, k}, {2, 1}, {k, 2}} {
					c := exact.at(ends[1], center).minus(exact.at(ends[0], 0))
					want, ok := c.ascending()
					if !ok {
						continue
					}
					target := coordinateOfInterval(want)
					var expected []witnessKey
					for from := 1; from <= k; from++ {
						for to := 1; to <= k; to++ {
							for cycle := window.First; cycle <= window.Last; cycle++ {
								if exact.at(to, cycle).minus(exact.at(from, 0)).equal(target) {
									expected = append(expected, witnessKey{0, 0, from, to, cycle})
								}
							}
						}
					}
					got, err := mode.FindInterval(want, mode.IntervalScope{Templates: []template.Template{tmpl}, Cycles: &window})
					require.NoError(t, err, want.String())
					assert.ElementsMatch(t, expected, witnessKeys(got), "%s in %v", want, window)
					for _, w := range got {
						assert.True(t, w.Interval.Equal(want))
						assert.Zero(t, w.From.Cycle)
					}
				}
			}
		})
	}
}

// accumulatedTemplate is the mirrored template of the template tests: its
// cycle is a major ninth, but every inner place needs hundreds of bits.
func accumulatedTemplate(count int) template.Template {
	var denominators []int
	for candidate := alteration.MaxDenominator - 1; len(denominators) < count; candidate-- {
		if big.NewInt(int64(candidate)).ProbablyPrime(32) {
			denominators = append(denominators, candidate)
		}
	}
	adjacent := make([]interval.Interval, 0, 2*count)
	for _, den := range denominators {
		adjacent = append(adjacent, deviated("M2", 1, den))
	}
	for i := len(denominators) - 1; i >= 0; i-- {
		adjacent = append(adjacent, deviated("M2", -1, denominators[i]))
	}
	return template.MustClosedFromIntervals(adjacent)
}

func TestRepositoryWithAccumulatedTemplates(t *testing.T) {
	t.Parallel()
	fixtures := exactFixtures()
	drift := fixtures[3]
	balanced := fixtures[5]
	require.Equal(t, "fractional drift", drift.name)
	require.Equal(t, "coprime balanced", balanced.name)
	accumulated := template.MustNewEntry("accumulated", []string{"Accumulated"}, accumulatedTemplate(18))
	catalog := template.MustNewCatalog(
		accumulated,
		template.MustNewEntry("drift", []string{"Drift"}, template.MustClosedFromIntervals(drift.adjacent)),
		template.MustNewEntry("balanced", []string{"Balanced"}, template.MustClosedFromIntervals(balanced.adjacent)),
		template.MustNewEntry("plain", []string{"Plain"}, template.MustClosedFromIntervals(intervals(ionian))),
	)
	repo := mode.MustNewRepository(&catalog)
	fractional := fractionalSystem()

	t.Run("mode from the accumulated entry", func(t *testing.T) {
		t.Parallel()
		got, err := mode.FromEntry(accumulated)
		checkError(t, err, mode.ErrOutOfRange)
		assert.False(t, got.IsValid())
	})

	t.Run("numbers without a name", func(t *testing.T) {
		t.Parallel()
		got, err := repo.IdentifyNumbers(mode.Closed, system.Traditional(), stepList(2, 2, 1, 2, 2, 2, 1))
		require.NoError(t, err)
		assert.Equal(t, []string{"plain"}, codes(got))
		same, err := repo.IdentifyInSystem(mode.MustParse(ionian), system.Traditional())
		require.NoError(t, err)
		assert.Equal(t, codes(got), codes(same))
	})

	t.Run("numbers from a name", func(t *testing.T) {
		t.Parallel()
		m := drift.mode(t)
		start := spelling.MustNew(letter.F, alteration.MustFromFraction(-1, primeP))
		want := expectedPositions(nameOf(start, 0), exactClosed(drift.adjacent), fractionalSteps, primeP)
		got, err := repo.IdentifyNumbersFrom(mode.Closed, fractional, want.Adjacent, start)
		require.NoError(t, err)
		assert.Equal(t, []string{"drift"}, codes(got))
		same, err := repo.IdentifyInSystemFrom(m, fractional, start)
		require.NoError(t, err)
		assert.Equal(t, codes(got), codes(same))
	})

	t.Run("structure", func(t *testing.T) {
		t.Parallel()
		got, err := repo.Identify(balanced.mode(t))
		require.NoError(t, err)
		assert.Equal(t, []string{"balanced"}, codes(got))
	})

	t.Run("numbers of other lengths", func(t *testing.T) {
		t.Parallel()
		checkIdentifyNumbersOfOtherLengths(t, accumulated)
	})
}

// numbersOracle is the system FromSteps(letter.C, steps, chromatic,
// Multiples(den), ...) for the expected numbers of catalog entries.
type numbersOracle struct {
	sys       *system.System
	steps     [letter.Count]int
	chromatic int
	den       int64
	regular   bool
}

func (o numbersOracle) admissible(n exactName) bool {
	if _, ok := n.spelling(); !ok {
		return false
	}
	return new(big.Rat).Mul(n.alt, new(big.Rat).SetInt64(o.den)).IsInt()
}

// adjacent returns the numbers of the adjacent intervals of a closed structure
// placed at origin (П-21), or false when they cannot be computed: a position
// that is not whole or lies beyond int, or, with a name, a degree name or the
// first name of the next cycle that is not admissible.
func (o numbersOracle) adjacent(exact exactStructure, origin exactName, named bool) ([]system.Step, bool) {
	base := origin.position(o.steps, o.chromatic)
	previous := base
	result := make([]system.Step, 0, len(exact.degrees))
	for i, c := range append(slices.Clone(exact.degrees), exact.cycle) {
		name := origin.moved(c)
		if named && !o.admissible(name) {
			return nil, false
		}
		pos := name.position(o.steps, o.chromatic)
		fromFirst := new(big.Rat).Sub(pos, base)
		diff := new(big.Rat).Sub(pos, previous)
		if !fromFirst.IsInt() || !intFits(fromFirst.Num()) || !diff.IsInt() || !intFits(diff.Num()) {
			return nil, false
		}
		if i > 0 {
			result = append(result, system.Step(diff.Num().Int64()))
		}
		previous = pos
	}
	return result, true
}

// checkIdentifyNumbersOfOtherLengths searches by numbers whose length equals
// the length of the accumulated entry or of an entry whose inner place
// intervals are not representable, so that these entries are examined and
// not filtered out by length.
func checkIdentifyNumbersOfOtherLengths(t *testing.T, accumulated template.Entry) {
	t.Helper()
	const magnitude = alteration.MaxMagnitude
	wide := []interval.Interval{
		deviated("M2", magnitude, 1), deviated("M2", magnitude, 1),
		deviated("M2", -magnitude, 1), deviated("M2", -magnitude, 1),
	}
	halfWide := []interval.Interval{
		deviated("M2", 2*magnitude-1, 2), deviated("M2", 2*magnitude-1, 2),
		deviated("M2", 1-2*magnitude, 2), deviated("M2", 1-2*magnitude, 2),
	}
	seconds := slices.Repeat([]interval.Interval{interval.MajorSecond()}, 36)

	type candidate struct {
		code     string
		adjacent []interval.Interval
	}
	candidates := []candidate{
		{code: "accumulated", adjacent: accumulated.Template().AdjacentIntervals()},
		{code: "wide", adjacent: wide},
		{code: "half-wide", adjacent: halfWide},
		{code: "seconds", adjacent: seconds},
	}
	require.Len(t, candidates[0].adjacent, 36)
	entries := []template.Entry{accumulated}
	for _, c := range candidates[1:] {
		tmpl, err := template.ClosedFromIntervals(c.adjacent)
		require.NoError(t, err, c.code)
		entries = append(entries, template.MustNewEntry(c.code, []string{c.code}, tmpl))
	}
	for _, e := range entries[1:3] {
		_, err := e.Template().PlaceIntervals()
		require.ErrorIs(t, err, template.ErrOutOfRange, e.Code())
		_, err = mode.FromEntry(e)
		checkError(t, err, mode.ErrOutOfRange)
	}
	catalog := template.MustNewCatalog(entries...)
	repo := mode.MustNewRepository(&catalog)

	oracles := []numbersOracle{
		{sys: system.Traditional(), steps: traditionalSteps, chromatic: 1, den: 1, regular: true},
		{
			sys:   system.MustNewRegular(4, 2, letter.C, system.MustMultiples(2), "4/2 test system"),
			steps: [letter.Count]int{4, 4, 2, 4, 4, 4, 2}, chromatic: 2, den: 2, regular: true,
		},
		{sys: fractionalSystem(), steps: fractionalSteps, chromatic: primeP, den: primeP},
	}
	origin := nameOf(spelling.C(), 0)
	numbersOf := func(o numbersOracle, c candidate, named bool) ([]system.Step, bool) {
		return o.adjacent(exactClosed(c.adjacent), origin, named)
	}

	// Cross-checks of the oracle against values computed by hand from the
	// definitions: M2 ± 2^24 is 2 ± 2^24 positions in the traditional system
	// and (2 ± 2^24)·2 in the 4/2 system; M2 ± (2^24 − 1/2) is whole only
	// there; place 3 of both has the alteration 2^25 or 2^25 − 1 from C.
	reviewed := stepList(16777218, 16777218, -16777214, -16777214)
	got, ok := numbersOf(oracles[0], candidates[1], false)
	require.True(t, ok)
	require.Equal(t, reviewed, got)
	got, ok = numbersOf(oracles[1], candidates[1], false)
	require.True(t, ok)
	require.Equal(t, stepList(2*magnitude+4, 2*magnitude+4, 4-2*magnitude, 4-2*magnitude), got)
	got, ok = numbersOf(oracles[1], candidates[2], false)
	require.True(t, ok)
	require.Equal(t, stepList(2*magnitude+3, 2*magnitude+3, 5-2*magnitude, 5-2*magnitude), got)
	for _, o := range oracles {
		for _, c := range candidates[:3] {
			_, ok := numbersOf(o, c, true)
			require.False(t, ok, "%s from C in %s", c.code, o.sys.Name())
		}
	}
	for _, o := range oracles[:2] {
		_, ok := numbersOf(o, candidates[0], false)
		require.False(t, ok, "accumulated in %s", o.sys.Name())
	}
	_, ok = numbersOf(oracles[0], candidates[2], false)
	require.False(t, ok)

	queries := [][]system.Step{reviewed, slices.Repeat(stepList(2), 36), slices.Repeat(stepList(1), 36)}
	for _, o := range oracles {
		for _, c := range candidates {
			for _, named := range []bool{false, true} {
				if q, ok := numbersOf(o, c, named); ok {
					queries = append(queries, q)
				}
			}
		}
	}
	expected := func(o numbersOracle, query []system.Step, named bool) []string {
		result := []string{}
		for _, c := range candidates {
			if len(c.adjacent) != len(query) {
				continue
			}
			if numbers, ok := numbersOf(o, c, named); ok && slices.Equal(numbers, query) {
				result = append(result, c.code)
			}
		}
		return result
	}
	for _, o := range oracles {
		for qi, query := range queries {
			context := o.sys.Name() + " query " + strconv.Itoa(qi)
			if o.regular {
				got, err := repo.IdentifyNumbers(mode.Closed, o.sys, query)
				require.NoError(t, err, context)
				assert.NotNil(t, got, context)
				assert.Equal(t, expected(o, query, false), codes(got), context)
			}
			got, err := repo.IdentifyNumbersFrom(mode.Closed, o.sys, query, spelling.C())
			require.NoError(t, err, context)
			assert.NotNil(t, got, context)
			assert.Equal(t, expected(o, query, true), codes(got), context+" from C")
		}
	}

	found, err := repo.IdentifyNumbers(mode.Closed, system.Traditional(), reviewed)
	require.NoError(t, err)
	assert.Equal(t, []string{"wide"}, codes(found))
	found, err = repo.IdentifyNumbersFrom(mode.Closed, system.Traditional(), reviewed, spelling.C())
	require.NoError(t, err)
	assert.Empty(t, codes(found))
	found, err = repo.IdentifyNumbersFrom(mode.Closed, system.Traditional(), slices.Repeat(stepList(2), 36), spelling.C())
	require.NoError(t, err)
	assert.Equal(t, []string{"seconds"}, codes(found))
	halves, _ := numbersOf(oracles[1], candidates[2], false)
	found, err = repo.IdentifyNumbers(mode.Closed, oracles[1].sys, halves)
	require.NoError(t, err)
	assert.Equal(t, []string{"half-wide"}, codes(found))
	found, err = repo.IdentifyNumbers(mode.Closed, system.Traditional(), halves)
	require.NoError(t, err)
	assert.Empty(t, codes(found))
}

// expectedExpansion returns the names of count notes from start in direction,
// or false when one of them cannot be built.
func expectedExpansion(origin exactName, exact exactStructure, start mode.Start, count, direction int) ([]exactName, bool) {
	result := make([]exactName, 0, count)
	for i := range count {
		name := origin.moved(exact.shifted(start, direction*i))
		if _, ok := name.spelling(); !ok {
			return nil, false
		}
		result = append(result, name)
	}
	return result, true
}

func checkExpansion(t *testing.T, want []exactName, ok bool, rule octaveIn, got *scale.Scale, err error) {
	t.Helper()
	for _, name := range want {
		if rule == nil {
			break
		}
		_, fit := rule(name)
		ok = ok && fit == octaveFits
	}
	if !ok {
		checkError(t, err, mode.ErrCannotBuildNote)
		assert.Nil(t, got)
		return
	}
	require.NoError(t, err)
	require.NotNil(t, got)
	ns := got.Notes()
	require.Len(t, ns, len(want))
	for i, n := range ns {
		name, _ := want[i].spelling()
		assert.True(t, name.Equal(n.Spelling()), "note %d: got %s, want %s", i, n.Spelling(), name)
		if rule != nil {
			octave, _ := rule(want[i])
			assert.Equal(t, octave, n.MustASPN(), "note %d", i)
		} else {
			assert.False(t, n.HasOctave(), "note %d", i)
		}
	}
}

func TestFromTonicCountExactCursor(t *testing.T) {
	t.Parallel()
	fixtures := exactFixtures()
	limit := primeP*alteration.MaxMagnitude - 1
	counts := []int{1, 8, 9, 4096}
	if !testing.Short() {
		counts = append(counts, 1<<16)
	}
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			m := f.mode(t)
			exact := exactClosed(f.adjacent)
			tonic := spelling.MustNew(letter.C, alteration.MustFromFraction(3, primeP))
			first := note.MustFromSpelling(tonic, cents.Zero(), nil)
			starts := []mode.Start{{}, {Index: 1, Cycle: -2048}, {Index: m.Len() - 1, Cycle: 1 << 40}, {Cycle: limit}, {Index: 2, Cycle: -limit}}
			for _, start := range starts {
				for _, count := range counts {
					for _, direction := range []scale.Direction{scale.Forward, scale.Backward} {
						step := 1
						if direction == scale.Backward {
							step = -1
						}
						want, ok := expectedExpansion(nameOf(tonic, 0), exact, start, count, step)
						got, err := m.FromTonicCount(first, count, mode.BuildOptions{Start: start, Direction: direction})
						checkExpansion(t, want, ok, nil, got, err)
					}
				}
			}
		})
	}
	t.Run("octave beyond int", func(t *testing.T) {
		t.Parallel()
		d4 := note.MustFromASPN(spelling.D(), 4, cents.Zero(), nil)
		ionianMode := mode.MustParse(ionian)
		got, err := ionianMode.FromTonicCountIn(system.Traditional(), d4, 2, mode.BuildOptions{Start: mode.Start{Cycle: math.MaxInt - 4}, Direction: scale.Forward})
		want, ok := expectedExpansion(nameOf(spelling.D(), 4), exactClosed(intervals(ionian)), mode.Start{Cycle: math.MaxInt - 4}, 2, 1)
		checkExpansion(t, want, ok, octaveRule(traditionalSteps, 1), got, err)
		got, err = ionianMode.FromTonicCountIn(system.Traditional(), d4, 7, mode.BuildOptions{Start: mode.Start{Cycle: math.MaxInt - 4}, Direction: scale.Forward})
		checkError(t, err, mode.ErrCannotBuildNote)
		assert.Nil(t, got)
	})
}

func TestFromTonicOctavesExactCursor(t *testing.T) {
	t.Parallel()
	fractional := fractionalSystem()
	rule := octaveRule(fractionalSteps, primeP)
	octaves := []int{1, 3, 64}
	if !testing.Short() {
		octaves = append(octaves, 4096)
	}
	for _, f := range exactFixtures() {
		if !f.inFractional {
			continue
		}
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			m := f.mode(t)
			exact := exactClosed(f.adjacent)
			k := m.Len()
			tonic := spelling.MustNew(letter.C, alteration.MustFromFraction(4, primeP))
			first := note.MustFromASPN(tonic, 1, cents.Zero(), nil)
			origin := nameOf(tonic, 1)
			positionAt := func(start mode.Start, offset int) *big.Rat {
				return origin.moved(exact.shifted(start, offset)).position(fractionalSteps, primeP)
			}
			for _, start := range []mode.Start{{}, {Index: 1, Cycle: 1 << 20}} {
				// The increments repeat after R·k notes, R = 7/gcd(|D|, 7) (mode
				// §«Монотонность и границы вычислений»).
				letters := new(big.Int).Abs(exact.cycle.t)
				period := 7 / int(new(big.Int).GCD(nil, nil, letters, big.NewInt(7)).Int64())
				monotone := true
				for i := range period * k {
					monotone = monotone && positionAt(start, i+1).Cmp(positionAt(start, i)) > 0
				}
				for _, count := range octaves {
					got, err := m.FromTonicOctavesIn(fractional, first, count, mode.BuildOptions{Start: start, Direction: scale.Forward})
					if !monotone {
						checkError(t, err, mode.ErrNonMonotone)
						assert.Nil(t, got)
						continue
					}
					bound := new(big.Rat).Add(positionAt(start, 0), new(big.Rat).SetInt64(int64(count)*primeP))
					var want []exactName
					for i := 0; positionAt(start, i).Cmp(bound) <= 0; i++ {
						want = append(want, origin.moved(exact.shifted(start, i)))
					}
					checkExpansion(t, want, true, rule, got, err)
				}
			}
		})
	}
	t.Run("count beyond int", func(t *testing.T) {
		t.Parallel()
		d4 := note.MustFromASPN(spelling.D(), 4, cents.Zero(), nil)
		got, err := mode.MustParse(ionian).FromTonicOctavesIn(system.Traditional(), d4, math.MaxInt/7+1, mode.BuildOptions{Direction: scale.Forward})
		checkError(t, err, mode.ErrOutOfRange)
		assert.Nil(t, got)
	})
}
