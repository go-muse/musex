package tendency_test

import (
	"fmt"
	"math"
	"math/big"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/problemsolving/modal/tendency"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file compare Between, ValidatePlace, ResolveInterval and
// CheckInterval with an independent math/big oracle of the symbolic
// coordinates of the tendency contract: an interval of sign σ and size n with
// n−1 = 7q+r has the coordinates (σ(n−1), σ(12q+B[r]+deviation)), and a place
// of a closed structure is degreeInterval + Cycle·cycleInterval.

const (
	primeP = 65521
	primeQ = 65519
	// driftLimit cycles of a cycle with the deviation 1/primeP accumulate
	// exactly the largest alteration magnitude.
	driftLimit = alteration.MaxMagnitude * primeP
	// 7·wrapCycle = 2⁶⁴ + 5, so the letter steps of an octave cycle wrap
	// around to a small int64 value.
	wrapCycle = 2635249153387078803
)

var basicChromatic = [7]int64{0, 2, 4, 5, 7, 9, 11}

type symbolic struct {
	steps     *big.Int
	chromatic *big.Rat
}

type rangeFailure uint8

const (
	inRange rangeFailure = iota
	sizeOutOfRange
	deviationOutOfRange
)

type intervalExpectation struct {
	value     interval.Interval
	direction tendency.Motion
	failure   rangeFailure
}

func ratOf(a alteration.Alteration) *big.Rat {
	num, den := a.Fraction()
	return new(big.Rat).SetFrac(big.NewInt(int64(num)), big.NewInt(int64(den)))
}

func ratIsAlteration(r *big.Rat) bool {
	return new(big.Rat).Abs(r).Cmp(new(big.Rat).SetInt64(alteration.MaxMagnitude)) <= 0 &&
		r.Denom().Cmp(big.NewInt(alteration.MaxDenominator)) <= 0
}

// basicCoordinate returns 12q+B[r] for n−1 = moves = 7q+r.
func basicCoordinate(moves *big.Int) *big.Int {
	q, r := new(big.Int).QuoRem(moves, big.NewInt(7), new(big.Int))
	base := new(big.Int).Mul(q, big.NewInt(12))
	return base.Add(base, big.NewInt(basicChromatic[r.Int64()]))
}

func symbolicOf(i interval.Interval) symbolic {
	steps := big.NewInt(int64(i.Size() - 1))
	chromatic := new(big.Rat).SetInt(basicCoordinate(steps))
	chromatic.Add(chromatic, ratOf(i.Deviation()))
	if i.IsDescending() {
		steps.Neg(steps)
		chromatic.Neg(chromatic)
	}
	return symbolic{steps: steps, chromatic: chromatic}
}

// plus returns s + k·o.
func (s symbolic) plus(o symbolic, k int64) symbolic {
	steps := new(big.Int).Mul(o.steps, big.NewInt(k))
	chromatic := new(big.Rat).Mul(o.chromatic, new(big.Rat).SetInt64(k))
	return symbolic{steps: steps.Add(steps, s.steps), chromatic: chromatic.Add(chromatic, s.chromatic)}
}

func expectInterval(s symbolic) intervalExpectation {
	sign := s.steps.Sign()
	if sign == 0 {
		sign = s.chromatic.Sign()
	}
	direction := tendency.Stationary
	switch {
	case sign > 0:
		direction = tendency.Ascending
	case sign < 0:
		direction = tendency.Descending
	}
	moves := new(big.Int).Abs(s.steps)
	if moves.Cmp(big.NewInt(interval.MaxSize-1)) > 0 {
		return intervalExpectation{failure: sizeOutOfRange}
	}
	deviation := new(big.Rat).Set(s.chromatic)
	if sign < 0 {
		deviation.Neg(deviation)
	}
	deviation.Sub(deviation, new(big.Rat).SetInt(basicCoordinate(moves)))
	if !ratIsAlteration(deviation) {
		return intervalExpectation{failure: deviationOutOfRange}
	}
	d := alteration.MustFromFraction(int(deviation.Num().Int64()), int(deviation.Denom().Int64()))
	value := interval.MustFromDeviation(int(moves.Int64())+1, d)
	if sign < 0 {
		value = value.MustDown()
	}
	return intervalExpectation{value: value, direction: direction}
}

// placeSymbolic returns the coordinate of p relative to degree I of cycle 0.
func placeSymbolic(m mode.Mode, p tendency.Place) symbolic {
	degrees := m.DegreeIntervals()
	s := symbolicOf(degrees[p.Degree-1]).plus(symbolicOf(degrees[0]), -1)
	if cycle, ok := m.Cycle(); ok {
		s = s.plus(symbolicOf(cycle), int64(p.Cycle))
	}
	return s
}

func assertRangeError(t *testing.T, failure rangeFailure, err error, msgAndArgs ...any) {
	t.Helper()
	assert.ErrorIs(t, err, tendency.ErrOutOfRange, msgAndArgs...)
	assert.ErrorIs(t, err, interval.ErrOutOfRange, msgAndArgs...)
	if failure == deviationOutOfRange {
		assert.ErrorIs(t, err, alteration.ErrOutOfRange, msgAndArgs...)
	}
}

func fraction(num, den int) alteration.Alteration { return alteration.MustFromFraction(num, den) }

func fractionalInterval(size, num, den int) interval.Interval {
	return interval.MustFromDeviation(size, fraction(num, den))
}

type coordinateFixture struct {
	name    string
	m       mode.Mode
	degrees []int
	cycles  []int
}

func extremeCycles() []int {
	return []int{
		0, 1, -1, primeP, -primeP,
		driftLimit, -driftLimit, driftLimit + 1, -(driftLimit + 1), driftLimit + primeP, -(driftLimit + primeP),
		math.MaxInt/12 - 1, math.MaxInt/12 + 1, -(math.MaxInt/12 + 1),
		math.MaxInt/7 - 1, math.MaxInt / 7, math.MaxInt/7 + 1, -(math.MaxInt/7 - 1), math.MinInt / 7, math.MinInt/7 - 1,
		wrapCycle, -wrapCycle,
		math.MaxInt - 1, math.MaxInt, math.MinInt, math.MinInt + 1,
	}
}

func coordinateFixtures(t testing.TB) []coordinateFixture {
	t.Helper()
	// Fractional degrees with an exact octave cycle stay valid up to the
	// letter limit.
	fractionalDegrees, err := mode.ClosedFromDegreeIntervals([]interval.Interval{
		iv("P1"), fractionalInterval(2, 1, primeP), fractionalInterval(3, 1, primeP), fractionalInterval(4, -1, primeP),
		iv("P5"), fractionalInterval(6, 1, primeP), iv("M7"),
	}, iv("P8"))
	require.NoError(t, err)
	// Each cycle adds 1/primeP to the deviation, so the limit of the
	// alteration magnitude is reached exactly after driftLimit cycles.
	drifting, err := mode.ClosedFromDegreeIntervals([]interval.Interval{iv("P1"), iv("M3"), iv("P5")}, fractionalInterval(8, 1, primeP))
	require.NoError(t, err)
	// One cycle moves the deviation by nearly the largest magnitude, so only
	// a few cycles around 0 are representable.
	wide, err := mode.ClosedFromDegreeIntervals([]interval.Interval{iv("P1"), interval.MustFromDeviation(2, alteration.MustFromInt(-alteration.MaxMagnitude/2))},
		fractionalInterval(8, -(driftLimit-1), primeP))
	require.NoError(t, err)
	openFractional, err := mode.OpenFromDegreeIntervals([]interval.Interval{iv("P1"), fractionalInterval(2, 1, primeQ), fractionalInterval(5, -1, primeQ)})
	require.NoError(t, err)
	return []coordinateFixture{
		{name: "ionian", m: ionian(), degrees: []int{1, 4, 7}, cycles: extremeCycles()},
		{name: "fractional degrees", m: fractionalDegrees, degrees: []int{1, 2, 3, 4, 6}, cycles: extremeCycles()},
		{name: "drifting cycle", m: drifting, degrees: []int{1, 2, 3}, cycles: extremeCycles()},
		{name: "wide deviations", m: wide, degrees: []int{1, 2}, cycles: append(extremeCycles(), 2, -2, 3, -3)},
		{name: "open fractional", m: openFractional, degrees: []int{1, 2, 3}, cycles: []int{0}},
	}
}

func TestValidatePlaceExactCoordinates(t *testing.T) {
	t.Parallel()
	for _, fixture := range coordinateFixtures(t) {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			for _, cycle := range fixture.cycles {
				for _, degree := range fixture.degrees {
					p := place(degree, cycle)
					want := expectInterval(placeSymbolic(fixture.m, p))
					err := tendency.ValidatePlace(fixture.m, p)
					if want.failure != inRange {
						assertRangeError(t, want.failure, err, "place %+v", p)
						continue
					}
					assert.NoError(t, err, "place %+v", p)
				}
			}
		})
	}
}

func TestBetweenExactCoordinates(t *testing.T) {
	t.Parallel()
	for _, fixture := range coordinateFixtures(t) {
		places := make([]tendency.Place, 0, len(fixture.cycles)*len(fixture.degrees))
		coordinates := make([]symbolic, 0, cap(places))
		validity := make([]intervalExpectation, 0, cap(places))
		for _, cycle := range fixture.cycles {
			for _, degree := range fixture.degrees {
				p := place(degree, cycle)
				places = append(places, p)
				coordinates = append(coordinates, placeSymbolic(fixture.m, p))
				validity = append(validity, expectInterval(coordinates[len(coordinates)-1]))
			}
		}
		for i, from := range places {
			t.Run(fmt.Sprintf("%s/from %d,%d", fixture.name, from.Degree, from.Cycle), func(t *testing.T) {
				t.Parallel()
				for j, to := range places {
					var want intervalExpectation
					switch {
					case validity[i].failure != inRange:
						want = validity[i]
					case validity[j].failure != inRange:
						want = validity[j]
					default:
						want = expectInterval(coordinates[j].plus(coordinates[i], -1))
					}
					got, err := tendency.Between(fixture.m, from, to)
					if want.failure != inRange {
						assertRangeError(t, want.failure, err, "to %+v", to)
						assert.Equal(t, tendency.Movement{}, got, "to %+v", to)
						continue
					}
					if assert.NoError(t, err, "to %+v", to) {
						assert.Equal(t, tendency.Movement{From: from, To: to, Interval: want.value, Direction: want.direction}, got, "to %+v", to)
					}
				}
			})
		}
	}
}

func TestBetweenWrappedCycleProducts(t *testing.T) {
	t.Parallel()
	// A truncated int64 product would turn these cycles into nearby places.
	cases := []struct {
		name     string
		from, to tendency.Place
	}{
		{"upward wrap", place(1, 0), place(1, wrapCycle)},
		{"downward wrap", place(1, 0), place(1, -wrapCycle)},
		{"wrap to wrap", place(3, -wrapCycle), place(3, wrapCycle)},
		{"largest cycle", place(7, math.MaxInt), place(7, math.MaxInt)},
		{"smallest cycle", place(1, math.MinInt), place(1, math.MinInt)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := tendency.Between(ionian(), tc.from, tc.to)
			assertRangeError(t, sizeOutOfRange, err)
			assert.Equal(t, tendency.Movement{}, got)
			assert.Panics(t, func() { tendency.MustBetween(ionian(), tc.from, tc.to) })
		})
	}
}

type resolutionRow struct {
	name    string
	source  interval.Interval
	options []tendency.Motions
}

var (
	widestInterval = interval.MustFromDeviation(interval.MaxSize, alteration.Natural())
	// nearTopInterval has nearly the largest size and deviation.
	nearTopInterval  = interval.MustFromDeviation(interval.MaxSize-7, fraction(driftLimit-1, primeP))
	fractionalFifth  = fractionalInterval(5, 1, primeP)
	secondPlusP      = fractionalInterval(2, 1, primeP)
	secondPlusQ      = fractionalInterval(2, 1, primeQ)
	secondMinusP     = fractionalInterval(2, -1, primeP)
	stationaryVoices = tendency.Motions{First: iv("P1"), Second: iv("P1")}
)

func resolutionRows() []resolutionRow {
	return []resolutionRow{
		{"widest source", widestInterval, []tendency.Motions{
			// The sum source+Second exceeds the largest size before First is subtracted.
			{First: iv("M2"), Second: iv("M2")},
			{First: iv("P1"), Second: iv("M2").MustDown()},
			{First: iv("m3"), Second: iv("P1")},
		}},
		{"coprime fractional source", fractionalFifth, []tendency.Motions{
			// The intermediate sum has the denominator primeP·primeQ.
			{First: secondPlusP, Second: secondPlusQ},
			{First: iv("P1"), Second: secondMinusP},
			{First: secondMinusP.MustDown(), Second: iv("P1")},
		}},
		{"near largest size and deviation", nearTopInterval, []tendency.Motions{
			{First: iv("P1"), Second: iv("P8")},
			{First: secondPlusP, Second: iv("m3")},
			{First: iv("M2").MustDown(), Second: iv("M2").MustDown()},
		}},
	}
}

func finalOf(source interval.Interval, moves tendency.Motions) intervalExpectation {
	return expectInterval(symbolicOf(source).plus(symbolicOf(moves.Second), 1).plus(symbolicOf(moves.First), -1))
}

func intervalDefinition(rows []resolutionRow) tendency.Definition {
	d := definition(mode.Mode{})
	d.Intervals = make([]tendency.IntervalRule, 0, len(rows))
	for _, row := range rows {
		options := make([]tendency.IntervalOption, 0, len(row.options))
		for _, moves := range row.options {
			options = append(options, tendency.IntervalOption{Motions: moves, Bases: basis("option")})
		}
		d.Intervals = append(d.Intervals, tendency.IntervalRule{Source: row.source, Options: options, Bases: basis("row")})
	}
	return d
}

func TestResolveIntervalExactFinal(t *testing.T) {
	t.Parallel()
	rows := resolutionRows()
	s, err := tendency.New(intervalDefinition(rows))
	require.NoError(t, err)
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			r, err := s.ResolveInterval(row.source)
			require.NoError(t, err)
			assert.Equal(t, tendency.Known, r.Knowledge)
			assert.Equal(t, row.source, r.Initial)
			assert.Empty(t, r.Undetermined)
			assert.Empty(t, r.Rejected)
			require.Len(t, r.Allowed, len(row.options))
			for _, moves := range row.options {
				want := finalOf(row.source, moves)
				require.Equal(t, inRange, want.failure, "fixture option %+v", moves)
				found := false
				for _, c := range r.Allowed {
					if c.Motions == moves {
						found = true
						assert.Equal(t, want.value, c.Final, "option %+v", moves)
					}
				}
				assert.True(t, found, "option %+v", moves)
				check, err := s.CheckInterval(row.source, moves)
				require.NoError(t, err)
				assert.Equal(t, tendency.Allowed, check.Decision, "option %+v", moves)
			}
			// An existing row denies a representable combination it does not list.
			check, err := s.CheckInterval(row.source, stationaryVoices)
			require.NoError(t, err)
			assert.Equal(t, tendency.Denied, check.Decision)
		})
	}
}

func TestIntervalResolutionFinalOutOfRange(t *testing.T) {
	t.Parallel()
	rows := resolutionRows()
	s, err := tendency.New(intervalDefinition(rows))
	require.NoError(t, err)
	cases := []struct {
		name    string
		source  interval.Interval
		moves   tendency.Motions
		failure rangeFailure
	}{
		{"size beyond int", widestInterval, tendency.Motions{First: iv("m2").MustDown(), Second: iv("P1")}, sizeOutOfRange},
		{"size beyond int from both voices", nearTopInterval, tendency.Motions{First: iv("P5").MustDown(), Second: iv("P5")}, sizeOutOfRange},
		{"deviation beyond magnitude", nearTopInterval, tendency.Motions{First: iv("P1"), Second: secondPlusP}, deviationOutOfRange},
		{"denominator beyond limit", fractionalFifth, tendency.Motions{First: iv("P1"), Second: secondPlusQ}, deviationOutOfRange},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.failure, finalOf(tc.source, tc.moves).failure, "fixture")
			_, err := s.CheckInterval(tc.source, tc.moves)
			assertRangeError(t, tc.failure, err)
			_, err = tendency.New(intervalDefinition([]resolutionRow{{name: tc.name, source: tc.source, options: []tendency.Motions{tc.moves}}}))
			assert.ErrorIs(t, err, tendency.ErrInvalidDefinition)
			assertRangeError(t, tc.failure, err)
		})
	}
}

func TestAMIntervalResolutionExactInputs(t *testing.T) {
	t.Parallel()
	s := built(tendency.AMIntervalResolution)
	for _, source := range []interval.Interval{secondPlusP, fractionalInterval(2, -1, primeQ), fractionalFifth, nearTopInterval, widestInterval} {
		t.Run(source.String(), func(t *testing.T) {
			t.Parallel()
			r, err := s.ResolveInterval(source)
			require.NoError(t, err)
			assert.Equal(t, tendency.OutsideScope, r.Knowledge)
			assert.Empty(t, r.Allowed)
			check, err := s.CheckInterval(source, stationaryVoices)
			require.NoError(t, err)
			assert.Equal(t, tendency.Undetermined, check.Decision)
		})
	}
	moves := tendency.Motions{First: widestInterval.MustDown(), Second: widestInterval}
	require.Equal(t, sizeOutOfRange, finalOf(iv("m2"), moves).failure, "fixture")
	_, err := s.CheckInterval(iv("m2"), moves)
	assertRangeError(t, sizeOutOfRange, err)
}
