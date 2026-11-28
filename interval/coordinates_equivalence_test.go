package interval_test

import (
	"math"
	"math/big"
	"slices"
	"strconv"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file check Generic.Resolve and ForShift against an
// independent math/big oracle built from the formulas of the shared contract
// "interval measurement and reading": aEnd = aStart + (s − H)/c with a start
// name, and d = (ε·s − B)/u without it in a regular system.

type resolveOutcome uint8

const (
	resolveOK resolveOutcome = iota + 1
	resolveOutOfRange
	resolveInvalidArgument
	resolveInadmissible
	// resolveAmbiguous marks inputs where the contract does not order two
	// simultaneous failures; the tests then require only some error.
	resolveAmbiguous
)

type resolveExpectation struct {
	outcome   resolveOutcome
	deviation *big.Rat
	down      bool
}

var traditionalSteps = [letter.Count]int64{2, 2, 1, 2, 2, 2, 1}

func ratOf(a alteration.Alteration) *big.Rat {
	num, den := a.Fraction()
	return new(big.Rat).SetFrac(big.NewInt(int64(num)), big.NewInt(int64(den)))
}

func ratIsAlteration(r *big.Rat) bool {
	return new(big.Rat).Abs(r).Cmp(new(big.Rat).SetInt64(alteration.MaxMagnitude)) <= 0 &&
		r.Denom().Cmp(big.NewInt(alteration.MaxDenominator)) <= 0
}

func ratToAlteration(t testing.TB, r *big.Rat) alteration.Alteration {
	t.Helper()
	require.True(t, ratIsAlteration(r), "%s is not an alteration", r)
	return alteration.MustFromFraction(int(r.Num().Int64()), int(r.Denom().Int64()))
}

// letterDistance returns the sum of the steps crossed by size−1 letter moves
// from the letter with ordinal start, upward or downward, as a positive value.
func letterDistance(steps [letter.Count]int64, start int, size int64, down bool) *big.Int {
	moves := size - 1
	total := int64(0)
	for _, step := range steps {
		total += step
	}
	result := new(big.Int).Mul(big.NewInt(moves/7), big.NewInt(total))
	for i := range int(moves % 7) {
		ordinal := (start + i) % 7
		if down {
			ordinal = ((start-i-1)%7 + 7) % 7
		}
		result.Add(result, big.NewInt(steps[ordinal]))
	}
	return result
}

func basicTraditional(size int64) *big.Int {
	return letterDistance(traditionalSteps, 0, size, false)
}

func systemSteps(sys *system.System) [letter.Count]int64 {
	var result [letter.Count]int64
	for i, step := range sys.Steps() {
		result[i] = int64(step)
	}
	return result
}

// resolveDeviation returns the exact deviation of the written direction and
// the exact alteration of the end name for a start name.
func resolveDeviation(sys *system.System, size int64, steps int, start spelling.Spelling, dir interval.Direction) (deviation, end *big.Rat) {
	down := dir == interval.Down
	ordinal := start.Letter().Ordinal()
	positional := letterDistance(systemSteps(sys), ordinal, size, down)
	written := letterDistance(traditionalSteps, ordinal, size, down)
	if down {
		positional.Neg(positional)
	}
	shift := new(big.Rat).SetFrac(new(big.Int).Sub(big.NewInt(int64(steps)), positional), big.NewInt(int64(sys.Chromatic())))
	end = new(big.Rat).Add(ratOf(start.Alteration()), shift)

	deviation = new(big.Rat).SetInt(written)
	if down {
		deviation.Sub(deviation, shift)
	} else {
		deviation.Add(deviation, shift)
	}
	deviation.Sub(deviation, new(big.Rat).SetInt(basicTraditional(size)))
	return deviation, end
}

// expectFromDeviation applies the unison rules of Resolve to a deviation of
// the written direction.
func expectFromDeviation(size int64, deviation *big.Rat, dir interval.Direction) resolveExpectation {
	if size == 1 {
		switch {
		case deviation.Sign() < 0 && !ratIsAlteration(deviation):
			return resolveExpectation{outcome: resolveAmbiguous}
		case deviation.Sign() < 0:
			return resolveExpectation{outcome: resolveInvalidArgument}
		case deviation.Sign() == 0:
			return resolveExpectation{outcome: resolveOK, deviation: deviation}
		}
	}
	if !ratIsAlteration(deviation) {
		return resolveExpectation{outcome: resolveOutOfRange}
	}
	return resolveExpectation{outcome: resolveOK, deviation: deviation, down: dir == interval.Down}
}

// expectResolve is the oracle for Resolve with an admissible start name.
func expectResolve(t testing.TB, sys *system.System, size int64, steps int, start spelling.Spelling, dir interval.Direction) resolveExpectation {
	t.Helper()
	deviation, end := resolveDeviation(sys, size, steps, start, dir)
	want := expectFromDeviation(size, deviation, dir)
	switch {
	case want.outcome != resolveOK:
		return want
	case !ratIsAlteration(end):
		return resolveExpectation{outcome: resolveAmbiguous}
	}
	admitted, err := sys.Admits(spelling.MustNew(start.Letter(), ratToAlteration(t, end)))
	require.NoError(t, err)
	if !admitted {
		return resolveExpectation{outcome: resolveInadmissible}
	}
	return want
}

func regularBasic(t testing.TB, sys *system.System, size int64) *big.Int {
	t.Helper()
	regularity, err := sys.Regularity()
	require.NoError(t, err)
	require.True(t, regularity.Regular)
	large, small := int64(regularity.Large), int64(regularity.Small)
	return letterDistance([letter.Count]int64{large, large, small, large, large, large, small}, 0, size, false)
}

// expectResolveWithoutStart is the oracle for Resolve in a regular system
// without a start name.
func expectResolveWithoutStart(t testing.TB, sys *system.System, size int64, steps int, dir interval.Direction) resolveExpectation {
	t.Helper()
	signed := big.NewInt(int64(steps))
	if dir == interval.Down {
		signed.Neg(signed)
	}
	deviation := new(big.Rat).SetFrac(signed.Sub(signed, regularBasic(t, sys, size)), big.NewInt(int64(sys.Chromatic())))
	return expectFromDeviation(size, deviation, dir)
}

func requireResolved(t testing.TB, want resolveExpectation, size int, got interval.Interval, err error) {
	t.Helper()
	switch want.outcome {
	case resolveOK:
		require.NoError(t, err)
		require.True(t, got.IsValid())
		assert.Equal(t, size, got.Size())
		assert.Zero(t, ratOf(got.Deviation()).Cmp(want.deviation), "deviation = %s, want %s", got.Deviation(), want.deviation)
		if size == 1 && want.deviation.Sign() == 0 {
			assert.True(t, got.IsPerfectUnison())
		} else {
			assert.Equal(t, want.down, got.IsDescending())
		}
	case resolveOutOfRange:
		require.ErrorIs(t, err, interval.ErrOutOfRange)
		assert.ErrorIs(t, err, alteration.ErrOutOfRange)
		assert.False(t, got.IsValid())
	case resolveInvalidArgument:
		require.ErrorIs(t, err, interval.ErrInvalidArgument)
		assert.False(t, got.IsValid())
	case resolveInadmissible:
		require.ErrorIs(t, err, system.ErrInadmissible)
		assert.False(t, got.IsValid())
	case resolveAmbiguous:
		require.Error(t, err)
		assert.False(t, got.IsValid())
	default:
		require.FailNow(t, "unknown outcome")
	}
}

// oneClassSystem is the search example of the contract: N = 1, c = 2^16 and
// the alteration values (1/2^16)Z. It is not regular.
func oneClassSystem(t testing.TB) *system.System {
	t.Helper()
	sys, err := system.New(system.Definition{
		Name:        "one-class-65536",
		Classes:     1,
		Boundary:    letter.C,
		Chromatic:   alteration.MaxDenominator,
		Alterations: system.MustMultiples(alteration.MaxDenominator),
	})
	require.NoError(t, err)
	return sys
}

func wideIrregularSystem(t testing.TB) *system.System {
	t.Helper()
	sys, err := system.New(system.Definition{
		Name:        "wide-65536",
		Classes:     system.MaxClasses,
		Boundary:    letter.C,
		Offsets:     [letter.Count]int{0, 9000, 18000, 25000, 35000, 45000, 55000},
		Chromatic:   alteration.MaxDenominator,
		Alterations: system.MustMultiples(alteration.MaxDenominator),
	})
	require.NoError(t, err)
	return sys
}

// unitOneClassSystem has N = 1, c = 1 and the integer alteration values.
func unitOneClassSystem(t testing.TB) *system.System {
	t.Helper()
	sys, err := system.New(system.Definition{
		Name:        "one-class-unit",
		Classes:     1,
		Boundary:    letter.C,
		Chromatic:   1,
		Alterations: system.Integers(),
	})
	require.NoError(t, err)
	return sys
}

func regularFractionalSystem(t testing.TB) *system.System {
	t.Helper()
	sys, err := system.NewRegular(8193, 1, letter.C, system.MustMultiples(8192), "regular-8192")
	require.NoError(t, err)
	return sys
}

// limitedSystem admits only the integers from -1 to 1 so that some ends are
// inadmissible.
func limitedSystem(t testing.TB) *system.System {
	t.Helper()
	sys, err := system.NewRegular(2, 1, letter.C, system.MustIntegerRange(-1, 1), "limited-12")
	require.NoError(t, err)
	return sys
}

func clampedSteps(base *big.Int, delta int64) (int, bool) {
	value := new(big.Int).Add(base, big.NewInt(delta))
	if !value.IsInt64() || value.Int64() > int64(math.MaxInt) || value.Int64() < int64(math.MinInt) {
		return 0, false
	}
	return int(value.Int64()), true
}

func TestResolveExactCoordinates(t *testing.T) {
	t.Parallel()
	limit := int64(alteration.MaxMagnitude) * int64(alteration.MaxDenominator)
	systems := []struct {
		name string
		sys  func(testing.TB) *system.System
	}{
		{name: "traditional", sys: func(testing.TB) *system.System { return system.Traditional() }},
		{name: "one class", sys: oneClassSystem},
		{name: "wide irregular", sys: wideIrregularSystem},
		{name: "regular 8192", sys: regularFractionalSystem},
		{name: "limited", sys: limitedSystem},
	}
	sizes := []int64{1, 2, 3, 7, 8, 9, 15, 1000, 1 << 40, int64(interval.MaxSize) - 6, int64(interval.MaxSize)}
	starts := []spelling.Spelling{
		spelling.C(),
		spelling.B(),
		spelling.MustNew(letter.F, alteration.Flat()),
		spelling.MustNew(letter.E, alteration.MustFromFraction(alteration.MaxMagnitude*alteration.MaxDenominator-1, alteration.MaxDenominator)),
		spelling.MustNew(letter.A, alteration.MustFromFraction(-12345, alteration.MaxDenominator)),
	}
	for _, sc := range systems {
		t.Run(sc.name, func(t *testing.T) {
			t.Parallel()
			sys := sc.sys(t)
			c := int64(sys.Chromatic())
			deltas := []int64{0, 1, -1, c, -c, c / 2, limit, limit + 1, -limit, -limit - 1, 3 * c * alteration.MaxMagnitude}
			for _, start := range starts {
				admitted, err := sys.Admits(start)
				require.NoError(t, err)
				if !admitted {
					continue
				}
				for _, size := range sizes {
					g := interval.MustNewGeneric(int(size))
					for _, dir := range []interval.Direction{interval.Up, interval.Down} {
						positional := letterDistance(systemSteps(sys), start.Letter().Ordinal(), size, dir == interval.Down)
						if dir == interval.Down {
							positional.Neg(positional)
						}
						stepsSet := []int{math.MinInt, math.MinInt + 1, -1, 0, 1, math.MaxInt - 1, math.MaxInt}
						for _, delta := range deltas {
							if steps, ok := clampedSteps(positional, delta); ok {
								stepsSet = append(stepsSet, steps)
							}
						}
						for _, steps := range stepsSet {
							name := start.String() + "/" + strconv.FormatInt(size, 10) + "/" + dir.String() + "/" + strconv.Itoa(steps)
							t.Run(name, func(t *testing.T) {
								want := expectResolve(t, sys, size, steps, start, dir)
								got, err := g.Resolve(interval.MustNewChromatic(sys, steps), start, dir)
								requireResolved(t, want, int(size), got, err)
							})
						}
					}
				}
			}
		})
	}
}

func TestResolveRegularWithoutStart(t *testing.T) {
	t.Parallel()
	sys := regularFractionalSystem(t)
	c := int64(sys.Chromatic())
	limit := int64(alteration.MaxMagnitude) * c
	sizes := []int64{1, 2, 4, 5, 8, 12, 1 << 20, int64(interval.MaxSize)}
	for _, size := range sizes {
		g := interval.MustNewGeneric(int(size))
		basic := regularBasic(t, sys, size)
		for _, dir := range []interval.Direction{interval.Up, interval.Down} {
			base := new(big.Int).Set(basic)
			if dir == interval.Down {
				base.Neg(base)
			}
			stepsSet := []int{math.MinInt, -1, 0, 1, math.MaxInt}
			for _, delta := range []int64{0, 1, -1, c, -c, limit, limit + 1, -limit, -limit - 1} {
				if steps, ok := clampedSteps(base, delta); ok {
					stepsSet = append(stepsSet, steps)
				}
			}
			for _, steps := range stepsSet {
				t.Run(strconv.FormatInt(size, 10)+"/"+dir.String()+"/"+strconv.Itoa(steps), func(t *testing.T) {
					want := expectResolveWithoutStart(t, sys, size, steps, dir)
					got, err := g.Resolve(interval.MustNewChromatic(sys, steps), spelling.Spelling{}, dir)
					requireResolved(t, want, int(size), got, err)
					if want.outcome != resolveOK {
						return
					}
					withStart, err := g.Resolve(interval.MustNewChromatic(sys, steps), spelling.C(), dir)
					if err == nil {
						assert.True(t, withStart.Equal(got), "with start %s, without %s", withStart, got)
					}
				})
			}
		}
	}
}

func TestResolveIrregularFractionalErrors(t *testing.T) {
	t.Parallel()
	sys := oneClassSystem(t)
	g := interval.MustNewGeneric(3)
	_, err := g.Resolve(interval.MustNewChromatic(sys, 5), spelling.Spelling{}, interval.Up)
	require.ErrorIs(t, err, interval.ErrStartRequired)

	_, err = interval.ForShift(interval.MustNewChromatic(sys, 5), spelling.Spelling{}, interval.Up, interval.Deviations(alteration.Natural()))
	require.ErrorIs(t, err, interval.ErrStartRequired)

	limited := limitedSystem(t)
	_, err = g.Resolve(interval.MustNewChromatic(limited, 5), spelling.MustNew(letter.C, alteration.MustFromInt(2)), interval.Up)
	require.ErrorIs(t, err, system.ErrInadmissible)

	unison := interval.MustNewGeneric(1)
	tests := []struct {
		name  string
		steps int
		dir   interval.Direction
	}{
		{name: "lowered unison up", steps: -1, dir: interval.Up},
		{name: "raised unison down", steps: 1, dir: interval.Down},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := unison.Resolve(interval.MustNewChromatic(sys, tc.steps), spelling.C(), tc.dir)
			require.ErrorIs(t, err, interval.ErrInvalidArgument)
			assert.False(t, got.IsValid())
		})
	}
}

type shiftCandidate struct {
	size      int64
	deviation *big.Rat
	down      bool
}

// expectForShift enumerates the Resolve results whose deviations are in the
// palette. For a fixed residue of the size modulo seven the deviation is an
// affine function of the number of octaves q with slope −N/c, so every
// palette value has at most one candidate per residue.
func expectForShift(t testing.TB, sys *system.System, steps int, start spelling.Spelling, dir interval.Direction, palette []alteration.Alteration) []shiftCandidate {
	t.Helper()
	var found []shiftCandidate
	slope := new(big.Rat).SetFrac64(int64(sys.Classes()), int64(sys.Chromatic()))
	for residue := int64(0); residue < 7; residue++ {
		base, _ := resolveDeviation(sys, residue+1, steps, start, dir)
		for _, value := range palette {
			octaves := new(big.Rat).Sub(base, ratOf(value))
			octaves.Quo(octaves, slope)
			if !octaves.IsInt() || octaves.Sign() < 0 {
				continue
			}
			size := new(big.Int).Mul(octaves.Num(), big.NewInt(7))
			size.Add(size, big.NewInt(residue+1))
			if !size.IsInt64() || size.Int64() > int64(interval.MaxSize) {
				continue
			}
			want := expectResolve(t, sys, size.Int64(), steps, start, dir)
			if want.outcome == resolveOK && want.deviation.Cmp(ratOf(value)) == 0 {
				found = append(found, shiftCandidate{size: size.Int64(), deviation: want.deviation, down: want.down})
			}
		}
	}
	slices.SortFunc(found, func(a, b shiftCandidate) int { return cmpInt64(a.size, b.size) })
	return slices.CompactFunc(found, func(a, b shiftCandidate) bool { return a.size == b.size })
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func requireShiftCandidates(t testing.TB, want []shiftCandidate, seq func(func(interval.Interval) bool)) {
	t.Helper()
	var got []interval.Interval
	for value := range seq {
		got = append(got, value)
		if len(got) > len(want)+1 {
			break
		}
	}
	require.Len(t, got, len(want))
	for i, value := range got {
		assert.Equal(t, int(want[i].size), value.Size(), "candidate %d", i)
		assert.Zero(t, ratOf(value.Deviation()).Cmp(want[i].deviation), "candidate %d deviation = %s, want %s", i, value.Deviation(), want[i].deviation)
		if want[i].size != 1 || want[i].deviation.Sign() != 0 {
			assert.Equal(t, want[i].down, value.IsDescending(), "candidate %d direction", i)
		}
	}
}

// ForShift scans the window of octaves between the extreme palette values,
// so palettes here are narrow (one or two neighboring values) when they are
// extreme, and moderate otherwise.
func TestForShiftExactCandidates(t *testing.T) {
	t.Parallel()
	den := alteration.MaxDenominator
	top := alteration.MustFromInt(alteration.MaxMagnitude)
	bottom := alteration.MustFromInt(-alteration.MaxMagnitude)
	nearBottom := alteration.MustFromFraction(-(alteration.MaxMagnitude*den - 1), den)
	tiny := alteration.MustFromFraction(1, den)
	extreme := [][]alteration.Alteration{{bottom}, {top}, {bottom, nearBottom}, {nearBottom}, {alteration.Natural(), tiny}}
	usual := [][]alteration.Alteration{{
		alteration.MustFromInt(-2), alteration.Flat(), alteration.MustFromFraction(-1, 2),
		alteration.Natural(), alteration.MustFromFraction(1, 8192), alteration.Sharp(),
	}}
	limit := alteration.MaxMagnitude * den
	// In the unit system the deviation decreases by one per octave, so these
	// shifts put the candidates of the bottom palette value next to MaxSize.
	edge := (math.MaxInt-1)/7 - alteration.MaxMagnitude
	edgeSteps := []int{math.MaxInt, math.MinInt}
	for delta := -3; delta <= 9; delta++ {
		edgeSteps = append(edgeSteps, edge+delta)
	}
	tests := []struct {
		name     string
		sys      func(testing.TB) *system.System
		start    spelling.Spelling
		palettes [][]alteration.Alteration
		steps    []int
		// shortSteps replaces steps under -short: downward candidates of an
		// extreme palette in the one-class system cost about 0.3 s each.
		shortSteps []int
	}{
		{
			name: "one class", sys: oneClassSystem, start: spelling.C(), palettes: extreme,
			steps:      []int{0, 1, -1, 65536, limit, -limit, 1 << 50, -(1 << 50), math.MaxInt, math.MinInt},
			shortSteps: []int{0, math.MaxInt, math.MinInt},
		},
		{
			name: "one class, fractional start", sys: oneClassSystem,
			start: spelling.MustNew(letter.G, alteration.MustFromFraction(-3, den)), palettes: extreme,
			steps:      []int{0, 7, -7, limit - 3, math.MaxInt, math.MinInt},
			shortSteps: []int{limit - 3, math.MaxInt, math.MinInt},
		},
		{
			name: "unit one class near MaxSize", sys: unitOneClassSystem, start: spelling.C(),
			palettes: [][]alteration.Alteration{{bottom}, {top}}, steps: edgeSteps,
		},
		{
			name: "wide irregular", sys: wideIrregularSystem, start: spelling.D(), palettes: extreme,
			steps: []int{0, 9000, -9000, 65536, 1 << 40, -(1 << 40), math.MaxInt, math.MinInt},
		},
		{
			name: "regular 8192", sys: regularFractionalSystem, start: spelling.C(), palettes: usual,
			steps: []int{0, 1, 4096, 8193, 40967, -40967, math.MaxInt, math.MinInt},
		},
		{
			name: "traditional", sys: func(testing.TB) *system.System { return system.Traditional() }, start: spelling.FSharp(),
			palettes: usual, steps: []int{0, 1, 6, -6, 12, math.MaxInt, math.MinInt},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sys := tc.sys(t)
			stepsSet := tc.steps
			if testing.Short() && tc.shortSteps != nil {
				stepsSet = tc.shortSteps
			}
			total := 0
			for p, palette := range tc.palettes {
				for _, steps := range stepsSet {
					for _, dir := range []interval.Direction{interval.Up, interval.Down} {
						want := expectForShift(t, sys, steps, tc.start, dir, palette)
						total += len(want)
						t.Run(strconv.Itoa(p)+"/"+strconv.Itoa(steps)+"/"+dir.String(), func(t *testing.T) {
							seq, err := interval.ForShift(interval.MustNewChromatic(sys, steps), tc.start, dir, interval.Deviations(palette...))
							require.NoError(t, err)
							require.NotNil(t, seq)
							requireShiftCandidates(t, want, seq)
						})
					}
				}
			}
			assert.Positive(t, total, "the fixture must produce candidates")
		})
	}
}

func TestForShiftMatchesResolve(t *testing.T) {
	t.Parallel()
	sys := oneClassSystem(t)
	palette := interval.Deviations(alteration.MustFromInt(-alteration.MaxMagnitude))
	start := spelling.C()
	for _, steps := range []int{0, 1 << 39, -(1 << 39)} {
		for _, dir := range []interval.Direction{interval.Up, interval.Down} {
			t.Run(strconv.Itoa(steps)+"/"+dir.String(), func(t *testing.T) {
				t.Parallel()
				c := interval.MustNewChromatic(sys, steps)
				seq, err := interval.ForShift(c, start, dir, palette)
				require.NoError(t, err)
				count := 0
				for value := range seq {
					count++
					again, err := value.Generic().Resolve(c, start, dir)
					require.NoError(t, err)
					assert.True(t, again.Equal(value), "Resolve = %s, ForShift = %s", again, value)
				}
				assert.Positive(t, count)
			})
		}
	}
}
