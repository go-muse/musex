package template_test

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file check that the exact (t,v) arithmetic of section
// 4.4.4 of the template specification is preserved for fractional deviations
// whose denominators are pairwise coprime and close to the alteration limit.
// Expectations come from an independent math/big oracle.

// coprimeDenominators returns the count largest primes below 2^16. Their
// pairwise products exceed alteration.MaxDenominator, so every partial sum of
// two or more different reciprocals is unrepresentable.
func coprimeDenominators(count int) []int {
	result := make([]int, 0, count)
	for candidate := alteration.MaxDenominator - 1; len(result) < count; candidate-- {
		if big.NewInt(int64(candidate)).ProbablyPrime(32) {
			result = append(result, candidate)
		}
	}
	return result
}

func fractionalSecond(num, den int) interval.Interval {
	return interval.MustFromDeviation(2, alteration.MustFromFraction(num, den))
}

// mirroredCoprimeSeconds returns seconds raised by 1/p for every denominator,
// followed by seconds lowered by 1/p in reverse order. The complete sum is
// representable, while inner partial sums need hundreds of bits.
func mirroredCoprimeSeconds(denominators []int) []interval.Interval {
	result := make([]interval.Interval, 0, 2*len(denominators))
	for _, den := range denominators {
		result = append(result, fractionalSecond(1, den))
	}
	for i := len(denominators) - 1; i >= 0; i-- {
		result = append(result, fractionalSecond(-1, denominators[i]))
	}
	return result
}

func exactBase(size *big.Int) *big.Int {
	base := [...]int64{0, 2, 4, 5, 7, 9, 11}
	steps := new(big.Int).Sub(size, big.NewInt(1))
	octaves, remainder := new(big.Int).QuoRem(steps, big.NewInt(7), new(big.Int))
	octaves.Mul(octaves, big.NewInt(12))
	return octaves.Add(octaves, big.NewInt(base[remainder.Int64()]))
}

// exactCoordinateOf is coordinateOf without the int64 limit on the size.
func exactCoordinateOf(value interval.Interval) linearCoordinate {
	size := big.NewInt(int64(value.Size()))
	num, den := value.Deviation().Fraction()
	v := new(big.Rat).SetFrac(big.NewInt(int64(num)), big.NewInt(int64(den)))
	v.Add(v, new(big.Rat).SetInt(exactBase(size)))
	t := new(big.Int).Sub(size, big.NewInt(1))
	if value.IsDescending() {
		t.Neg(t)
		v.Neg(v)
	}
	return linearCoordinate{t: t, v: v}
}

// exactRepresentable applies the inverse rule of 4.4.4 and reports whether
// the resulting size fits in an int and the deviation is an alteration value.
func exactRepresentable(c linearCoordinate) bool {
	var deviation *big.Rat
	switch c.t.Sign() {
	case 0:
		deviation = new(big.Rat).Abs(c.v)
	default:
		size := new(big.Int).Abs(c.t)
		size.Add(size, big.NewInt(1))
		if !size.IsInt64() || size.Int64() > int64(math.MaxInt) {
			return false
		}
		deviation = new(big.Rat).Set(c.v)
		if c.t.Sign() < 0 {
			deviation.Neg(deviation)
		}
		deviation.Sub(deviation, new(big.Rat).SetInt(exactBase(size)))
	}
	limit := new(big.Rat).SetInt64(alteration.MaxMagnitude)
	return new(big.Rat).Abs(deviation).Cmp(limit) <= 0 &&
		deviation.Denom().Cmp(big.NewInt(alteration.MaxDenominator)) <= 0
}

func requireExactInterval(t testing.TB, want linearCoordinate, got interval.Interval) {
	t.Helper()
	require.True(t, got.IsValid(), "invalid interval, want (%s,%s)", want.t, want.v)
	actual := exactCoordinateOf(got)
	assert.Zero(t, actual.t.Cmp(want.t), "coordinate t = %s, want %s", actual.t, want.t)
	assert.Zero(t, actual.v.Cmp(want.v), "coordinate v = %s, want %s", actual.v, want.v)
}

// requireExactResult checks a derived interval against the oracle: an equal
// exact coordinate when it is representable, otherwise Е-8 with the interval
// cause and an invalid interval.
func requireExactResult(t testing.TB, want linearCoordinate, got interval.Interval, err error) {
	t.Helper()
	if exactRepresentable(want) {
		require.NoError(t, err)
		requireExactInterval(t, want, got)
		return
	}
	requireTemplateRangeError(t, err, false)
	assert.False(t, got.IsValid())
}

// exactPlaces returns the oracle coordinates of places 1..len(adjacent)+1 of
// a closed template, the last being the full cycle.
func exactPlaces(adjacent []interval.Interval) []linearCoordinate {
	result := make([]linearCoordinate, 0, len(adjacent)+1)
	current := newCoordinate(0, new(big.Rat))
	result = append(result, current)
	for _, value := range adjacent {
		current = addCoordinates(current, exactCoordinateOf(value))
		result = append(result, current)
	}
	return result
}

func TestCoprimeAccumulationWithRepresentableCycle(t *testing.T) {
	t.Parallel()
	denominators := coprimeDenominators(18)
	adjacent := mirroredCoprimeSeconds(denominators)
	places := exactPlaces(adjacent)
	k := len(adjacent)
	cycle := places[k]

	tmpl, err := template.ClosedFromIntervals(adjacent)
	require.NoError(t, err)
	require.Equal(t, k, tmpl.Len())

	widest := new(big.Int)
	for _, place := range places {
		if place.v.Denom().BitLen() > widest.BitLen() {
			widest = place.v.Denom()
		}
	}
	require.Greater(t, widest.BitLen(), 255, "the fixture must need more than 255 bits")
	require.True(t, exactRepresentable(cycle))

	t.Run("cycle", func(t *testing.T) {
		t.Parallel()
		got, ok := tmpl.Cycle()
		require.True(t, ok)
		requireExactInterval(t, cycle, got)
	})

	t.Run("place intervals", func(t *testing.T) {
		t.Parallel()
		for place := 1; place <= 3*k+1; place++ {
			t.Run(strconv.Itoa(place), func(t *testing.T) {
				q, r := (place-1)/k, (place-1)%k
				want := addCoordinates(places[r], mulCoordinate(cycle, int64(q)))
				got, err := tmpl.PlaceInterval(place)
				requireExactResult(t, want, got, err)
			})
		}
	})

	t.Run("all places", func(t *testing.T) {
		t.Parallel()
		got, err := tmpl.PlaceIntervals()
		requireTemplateRangeError(t, err, false)
		assert.Nil(t, got)
	})

	t.Run("between mirrored places", func(t *testing.T) {
		t.Parallel()
		middle := len(denominators) + 1
		for offset := 0; offset < len(denominators); offset++ {
			i, j := middle-offset, middle+offset
			t.Run(strconv.Itoa(offset), func(t *testing.T) {
				want := subCoordinates(places[j-1], places[i-1])
				require.True(t, exactRepresentable(want))
				got, err := tmpl.BetweenPlaces(i, j)
				requireExactResult(t, want, got, err)
				back, err := tmpl.BetweenPlaces(j, i)
				requireExactResult(t, subCoordinates(places[i-1], places[j-1]), back, err)
			})
		}
	})

	t.Run("between arbitrary places", func(t *testing.T) {
		t.Parallel()
		pairs := [][2]int{{2, 3}, {3, 5}, {2, 36}, {1, 37}, {5, 33}, {37, 2*k + 1}, {19, 19 + k}, {10, 30}}
		for _, pair := range pairs {
			t.Run(strconv.Itoa(pair[0])+"-"+strconv.Itoa(pair[1]), func(t *testing.T) {
				place := func(j int) linearCoordinate {
					q, r := (j-1)/k, (j-1)%k
					return addCoordinates(places[r], mulCoordinate(cycle, int64(q)))
				}
				want := subCoordinates(place(pair[1]), place(pair[0]))
				got, err := tmpl.BetweenPlaces(pair[0], pair[1])
				requireExactResult(t, want, got, err)
			})
		}
	})

	t.Run("mismatching places", func(t *testing.T) {
		t.Parallel()
		swapped := append([]interval.Interval(nil), adjacent...)
		swapped[0], swapped[1] = swapped[1], swapped[0]
		other, err := template.ClosedFromIntervals(swapped)
		require.NoError(t, err)

		same, err := tmpl.MismatchingPlaces(tmpl, template.FromFirst)
		require.NoError(t, err)
		assert.NotNil(t, same)
		assert.Empty(t, same)

		fromFirst, err := tmpl.MismatchingPlaces(other, template.FromFirst)
		require.NoError(t, err)
		assert.Equal(t, []int{2}, fromFirst)

		adjacentPlaces, err := tmpl.MismatchingPlaces(other, template.Adjacent)
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2}, adjacentPlaces)
	})

	t.Run("rotation keeps the exact cycle", func(t *testing.T) {
		t.Parallel()
		for _, start := range []int{2, len(denominators) + 1, k} {
			t.Run(strconv.Itoa(start), func(t *testing.T) {
				rotated, err := tmpl.Rotate(start)
				require.NoError(t, err)
				got, ok := rotated.Cycle()
				require.True(t, ok)
				requireExactInterval(t, cycle, got)

				rotatedPlaces := exactPlaces(rotated.AdjacentIntervals())
				for place := 1; place <= k+1; place++ {
					value, err := rotated.PlaceInterval(place)
					requireExactResult(t, rotatedPlaces[place-1], value, err)
				}
				back, ok := rotated.RotationOf(tmpl)
				require.True(t, ok)
				assert.Equal(t, start, back)
			})
		}
	})

	t.Run("text round trip", func(t *testing.T) {
		t.Parallel()
		parsed, err := template.Parse(tmpl.String())
		require.NoError(t, err)
		requireTemplate(t, tmpl, parsed)
	})

	t.Run("open template checks every place", func(t *testing.T) {
		t.Parallel()
		got, err := template.OpenFromIntervals(adjacent)
		requireTemplateRangeError(t, err, false)
		assert.False(t, got.IsValid())
	})
}

func TestCoprimeAccumulationWithUnrepresentableCycle(t *testing.T) {
	t.Parallel()
	denominators := coprimeDenominators(18)
	full := mirroredCoprimeSeconds(denominators)
	// The last two lowering seconds are removed, so 1/p1 + 1/p2 remains.
	adjacent := full[:len(full)-2]
	places := exactPlaces(adjacent)
	require.False(t, exactRepresentable(places[len(adjacent)]))

	got, err := template.ClosedFromIntervals(adjacent)
	requireTemplateRangeError(t, err, false)
	assert.False(t, got.IsValid())

	_, err = template.Parse(strings.Join(intervalTexts(adjacent), " "))
	requireTemplateRangeError(t, err, false)
}

func TestFractionalCycleMultipleBoundary(t *testing.T) {
	t.Parallel()
	den := coprimeDenominators(1)[0]
	tests := []struct {
		name  string
		value interval.Interval
	}{
		{name: "raised second", value: fractionalSecond(1, den)},
		{name: "lowered third", value: interval.MustFromDeviation(3, alteration.MustFromFraction(-1, den))},
		{name: "augmented fractional fourth", value: interval.MustFromDeviation(4, alteration.MustFromFraction(65537, den))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmpl, err := template.ClosedFromIntervals([]interval.Interval{tc.value})
			require.NoError(t, err)
			step := exactCoordinateOf(tc.value)
			place := func(j int) linearCoordinate { return mulCoordinate(step, int64(j-1)) }

			// The oracle finds the last representable place by bisection.
			low, high := 1, math.MaxInt
			require.False(t, exactRepresentable(place(high)))
			for high-low > 1 {
				mid := low + (high-low)/2
				if exactRepresentable(place(mid)) {
					low = mid
				} else {
					high = mid
				}
			}
			for _, j := range []int{1, 2, low - 1, low, high, high + 1, math.MaxInt} {
				t.Run(strconv.Itoa(j), func(t *testing.T) {
					got, err := tmpl.PlaceInterval(j)
					requireExactResult(t, place(j), got, err)
				})
			}
			between, err := tmpl.BetweenPlaces(low, math.MaxInt)
			requireExactResult(t, subCoordinates(place(math.MaxInt), place(low)), between, err)
			between, err = tmpl.BetweenPlaces(math.MaxInt-1, math.MaxInt)
			requireExactResult(t, step, between, err)
		})
	}
}

func TestLongFractionalTemplates(t *testing.T) {
	t.Parallel()
	denominators := coprimeDenominators(18)
	tests := []struct {
		name   string
		blocks int
		short  bool
	}{
		{name: "thousands of places", blocks: 128, short: true},
		{name: "maximum places", blocks: template.MaxPlaces / (2 * len(denominators)), short: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if !tc.short && testing.Short() {
				t.Skip("2^16 places are checked without -short")
			}
			block := mirroredCoprimeSeconds(denominators)
			adjacent := make([]interval.Interval, 0, tc.blocks*len(block))
			for range tc.blocks {
				adjacent = append(adjacent, block...)
			}
			tmpl, err := template.ClosedFromIntervals(adjacent)
			require.NoError(t, err)
			places := exactPlaces(adjacent)
			k := len(adjacent)

			cycle, ok := tmpl.Cycle()
			require.True(t, ok)
			requireExactInterval(t, places[k], cycle)

			checked := []int{1, 2, len(block) + 1, k/2 + 1, k, k + 1}
			for _, place := range checked {
				got, err := tmpl.PlaceInterval(place)
				requireExactResult(t, places[place-1], got, err)
			}
			for _, place := range []int{3, len(block)/2 + 1, k - 1} {
				got, err := tmpl.PlaceInterval(place)
				requireExactResult(t, places[place-1], got, err)
			}
			got, err := tmpl.BetweenPlaces(2, k)
			requireExactResult(t, subCoordinates(places[k-1], places[1]), got, err)
			got, err = tmpl.BetweenPlaces(len(block)/2, k-len(block)/2+2)
			requireExactResult(t, subCoordinates(places[k-len(block)/2+1], places[len(block)/2-1]), got, err)

			all, err := tmpl.PlaceIntervals()
			requireTemplateRangeError(t, err, false)
			assert.Nil(t, all)

			same, err := tmpl.MismatchingPlaces(tmpl, template.FromFirst)
			require.NoError(t, err)
			assert.Empty(t, same)

			rotated, err := tmpl.Rotate(k/2 + 3)
			require.NoError(t, err)
			rotatedCycle, ok := rotated.Cycle()
			require.True(t, ok)
			requireExactInterval(t, places[k], rotatedCycle)
		})
	}
}

func TestLongRepresentableFractionalTemplate(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("2^16 places are checked without -short")
	}
	den := coprimeDenominators(1)[0]
	adjacent := make([]interval.Interval, template.MaxPlaces)
	for i := range adjacent {
		num := 1
		if i%2 == 1 {
			num = -1
		}
		adjacent[i] = fractionalSecond(num, den)
	}
	places := exactPlaces(adjacent)
	for _, closedKind := range []bool{true, false} {
		t.Run(strconv.FormatBool(closedKind), func(t *testing.T) {
			var (
				tmpl template.Template
				err  error
			)
			if closedKind {
				tmpl, err = template.ClosedFromIntervals(adjacent)
			} else {
				tmpl, err = template.OpenFromIntervals(adjacent[:len(adjacent)-1])
			}
			require.NoError(t, err)
			got, err := tmpl.PlaceIntervals()
			require.NoError(t, err)
			require.Len(t, got, template.MaxPlaces)
			for i, value := range got {
				want := places[i]
				actual := exactCoordinateOf(value)
				if actual.t.Cmp(want.t) != 0 || actual.v.Cmp(want.v) != 0 {
					require.Failf(t, "place differs", "place %d = (%s,%s), want (%s,%s)",
						i+1, actual.t, actual.v, want.t, want.v)
				}
			}
		})
	}
}

func TestFractionalPlaceAndSpellingConstructors(t *testing.T) {
	t.Parallel()
	denominators := coprimeDenominators(3)
	octave := exactCoordinateOf(interval.PerfectOctave())

	t.Run("place intervals", func(t *testing.T) {
		t.Parallel()
		place := interval.MustFromDeviation(5, alteration.MustFromFraction(1, denominators[0]))
		tmpl, err := template.ClosedFromPlaceIntervals([]interval.Interval{interval.PerfectUnison(), place}, interval.PerfectOctave())
		require.NoError(t, err)
		adjacent := tmpl.AdjacentIntervals()
		require.Len(t, adjacent, 2)
		requireExactInterval(t, exactCoordinateOf(place), adjacent[0])
		requireExactInterval(t, subCoordinates(octave, exactCoordinateOf(place)), adjacent[1])
	})

	t.Run("spellings with one prime denominator", func(t *testing.T) {
		t.Parallel()
		naturals := []struct {
			letter letter.Letter
			steps  int64
		}{{letter.C, 0}, {letter.D, 2}, {letter.E, 4}, {letter.F, 5}}
		// All alterations share the largest prime below 2^16 as denominator,
		// so every adjacent interval between the names is representable.
		nums := []int{-1, 1, -3, 5}
		dens := []int{denominators[0], denominators[0], denominators[0], denominators[0]}
		names := make([]spelling.Spelling, len(naturals))
		coordinates := make([]linearCoordinate, len(naturals))
		for i, natural := range naturals {
			names[i] = spelling.MustNew(natural.letter, alteration.MustFromFraction(nums[i], dens[i]))
			v := new(big.Rat).SetFrac64(int64(nums[i]), int64(dens[i]))
			v.Add(v, new(big.Rat).SetInt64(natural.steps))
			coordinates[i] = newCoordinate(int64(i), v)
		}
		closedTmpl, err := template.ClosedFromSpellings(names, interval.PerfectOctave())
		require.NoError(t, err)
		adjacent := closedTmpl.AdjacentIntervals()
		require.Len(t, adjacent, len(names))
		for i := 1; i < len(names); i++ {
			requireExactInterval(t, subCoordinates(coordinates[i], coordinates[i-1]), adjacent[i-1])
		}
		requireExactInterval(t, subCoordinates(octave, subCoordinates(coordinates[3], coordinates[0])), adjacent[3])
		cycle, ok := closedTmpl.Cycle()
		require.True(t, ok)
		requireExactInterval(t, octave, cycle)
		for place := 1; place <= len(names); place++ {
			got, err := closedTmpl.PlaceInterval(place)
			requireExactResult(t, subCoordinates(coordinates[place-1], coordinates[0]), got, err)
		}

		openTmpl, err := template.OpenFromSpellings(names)
		require.NoError(t, err)
		openPlaces, err := openTmpl.PlaceIntervals()
		require.NoError(t, err)
		require.Len(t, openPlaces, len(names))
		for i, value := range openPlaces {
			requireExactInterval(t, subCoordinates(coordinates[i], coordinates[0]), value)
		}
	})
}

// spellingCoordinate is the linear coordinate of a name among C D E F G A B
// read upward from C: t is the number of letters above C and v is the natural
// number of steps plus the alteration num/den.
func spellingCoordinate(l letter.Letter, num, den int) linearCoordinate {
	naturalSteps := [...]int64{0, 2, 4, 5, 7, 9, 11}
	index := int64(l.Ordinal())
	v := new(big.Rat).SetFrac64(int64(num), int64(den))
	v.Add(v, new(big.Rat).SetInt64(naturalSteps[index]))
	return newCoordinate(index, v)
}

func fractionalName(l letter.Letter, num, den int) spelling.Spelling {
	return spelling.MustNew(l, alteration.MustFromFraction(num, den))
}

func TestFractionalConstructorsUnrepresentableDifference(t *testing.T) {
	t.Parallel()
	denominators := coprimeDenominators(2)
	p, q := denominators[0], denominators[1]
	require.Greater(t, int64(p)*int64(q), int64(alteration.MaxDenominator))

	secondP := interval.MustFromDeviation(2, alteration.MustFromFraction(1, p))
	thirdQ := interval.MustFromDeviation(3, alteration.MustFromFraction(1, q))
	thirdP := interval.MustFromDeviation(3, alteration.MustFromFraction(-1, p))
	octaveQ := interval.MustFromDeviation(8, alteration.MustFromFraction(1, q))
	mixedPlaces := []interval.Interval{interval.PerfectUnison(), secondP, thirdQ}
	primePlaces := []interval.Interval{interval.PerfectUnison(), secondP, thirdP}
	mixedNames := []spelling.Spelling{fractionalName(letter.C, 1, p), fractionalName(letter.D, 1, q)}
	primeNames := []spelling.Spelling{fractionalName(letter.C, 1, p), fractionalName(letter.D, -2, p), fractionalName(letter.E, 3, p)}

	mixedSecond := subCoordinates(spellingCoordinate(letter.D, 1, q), spellingCoordinate(letter.C, 1, p))
	primeNamesSpan := subCoordinates(spellingCoordinate(letter.E, 3, p), spellingCoordinate(letter.C, 1, p))
	tests := []struct {
		name  string
		build func() (template.Template, error)
		// difference is the oracle coordinate of the interval that must be
		// materialized and is not representable.
		difference linearCoordinate
	}{
		{
			name: "closed place intervals with a mixed adjacent difference",
			build: func() (template.Template, error) {
				return template.ClosedFromPlaceIntervals(mixedPlaces, interval.PerfectOctave())
			},
			difference: subCoordinates(exactCoordinateOf(thirdQ), exactCoordinateOf(secondP)),
		},
		{
			name:       "open place intervals with a mixed adjacent difference",
			build:      func() (template.Template, error) { return template.OpenFromPlaceIntervals(mixedPlaces) },
			difference: subCoordinates(exactCoordinateOf(thirdQ), exactCoordinateOf(secondP)),
		},
		{
			name:       "closed place intervals with a mixed closing difference",
			build:      func() (template.Template, error) { return template.ClosedFromPlaceIntervals(primePlaces, octaveQ) },
			difference: subCoordinates(exactCoordinateOf(octaveQ), exactCoordinateOf(thirdP)),
		},
		{
			name: "closed spellings with a mixed adjacent difference",
			build: func() (template.Template, error) {
				return template.ClosedFromSpellings(mixedNames, interval.PerfectOctave())
			},
			difference: mixedSecond,
		},
		{
			name:       "open spellings with a mixed adjacent difference",
			build:      func() (template.Template, error) { return template.OpenFromSpellings(mixedNames) },
			difference: mixedSecond,
		},
		{
			name:       "spellings in octave with a mixed adjacent difference",
			build:      func() (template.Template, error) { return template.FromSpellingsInOctave(mixedNames) },
			difference: mixedSecond,
		},
		{
			name:       "closed spellings with a mixed closing difference",
			build:      func() (template.Template, error) { return template.ClosedFromSpellings(primeNames, octaveQ) },
			difference: subCoordinates(exactCoordinateOf(octaveQ), primeNamesSpan),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.False(t, exactRepresentable(tc.difference), "the fixture difference must be unrepresentable")
			got, err := tc.build()
			requireTemplateRangeError(t, err, false)
			assert.False(t, got.IsValid())
		})
	}

	t.Run("closed spellings and cycle with one prime denominator", func(t *testing.T) {
		t.Parallel()
		cycle := interval.MustFromDeviation(8, alteration.MustFromFraction(2, p))
		coordinates := []linearCoordinate{
			spellingCoordinate(letter.C, 1, p),
			spellingCoordinate(letter.D, -2, p),
			spellingCoordinate(letter.E, 3, p),
		}
		tmpl, err := template.ClosedFromSpellings(primeNames, cycle)
		require.NoError(t, err)
		adjacent := tmpl.AdjacentIntervals()
		require.Len(t, adjacent, len(primeNames))
		for i := 1; i < len(coordinates); i++ {
			requireExactInterval(t, subCoordinates(coordinates[i], coordinates[i-1]), adjacent[i-1])
		}
		closing := subCoordinates(exactCoordinateOf(cycle), primeNamesSpan)
		requireExactInterval(t, closing, adjacent[len(adjacent)-1])
		gotCycle, ok := tmpl.Cycle()
		require.True(t, ok)
		requireExactInterval(t, exactCoordinateOf(cycle), gotCycle)
		for place := 1; place <= len(coordinates)+1; place++ {
			want := exactCoordinateOf(cycle)
			if place <= len(coordinates) {
				want = subCoordinates(coordinates[place-1], coordinates[0])
			}
			got, err := tmpl.PlaceInterval(place)
			requireExactResult(t, want, got, err)
		}
	})
}
