package search_test

import (
	"math/big"
	"slices"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/search"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file check positional search in a system whose rule of
// alterations has the largest number of progressions, denominators near 2¹⁶
// and values at both limits of the alteration range. The expected families,
// representatives and spellings come from a math/big oracle of the
// compatibility condition of the search contract: a ∈ A,
// (p(l) + a·c) mod N = τ, and a + δ_j ∈ A for every place j.
//
// The steps of the two progressions at the limits are multiples of N/c, so
// names there keep the class of their letter: every family found here also has
// names near zero, and the names at the limits are reached through the bounded
// lists of spellings.

const (
	// eightChromatic is divisible by every denominator of eightProgressions.
	eightChromatic = 65520
	eightClasses   = 12
)

// progressionSpec is the set {base + n/den : from <= n <= to}, or the single
// value base when den is 0.
type progressionSpec struct {
	base     int
	from, to int
	den      int
}

var eightProgressions = []progressionSpec{
	{base: 0},
	{base: alteration.MaxMagnitude, from: -40, to: 0, den: 5460},
	{base: -alteration.MaxMagnitude, from: 0, to: 30, den: 2730},
	{base: 0, from: -20, to: 20, den: 21840},
	// The next progressions overlap the one with the denominator 21840 and
	// each other, so some names are produced more than once.
	{base: 0, from: -10, to: 10, den: 65520},
	{base: 0, from: -5, to: 5, den: 32760},
	{base: 0, from: -10, to: 10, den: 13104},
	{base: 0, from: -10, to: 10, den: 16380},
}

func specAlteration(base, n, den int) alteration.Alteration {
	if den == 0 {
		return alteration.MustFromInt(base)
	}
	return alteration.MustFromFraction(base*den+n, den)
}

func specRat(base, n, den int) *big.Rat {
	if den == 0 {
		return new(big.Rat).SetInt64(int64(base))
	}
	return new(big.Rat).SetFrac64(int64(base)*int64(den)+int64(n), int64(den))
}

func eightProgressionSystem(t testing.TB) *system.System {
	t.Helper()
	progressions := make([]system.Progression, 0, len(eightProgressions))
	for _, spec := range eightProgressions {
		if spec.den == 0 {
			p, err := system.NewProgression(specAlteration(spec.base, 0, 0), alteration.Natural())
			require.NoError(t, err)
			progressions = append(progressions, p)
			continue
		}
		p, err := system.NewProgression(specAlteration(spec.base, spec.from, spec.den), alteration.MustFromFraction(1, spec.den))
		require.NoError(t, err)
		p, err = p.WithLower(specAlteration(spec.base, spec.from, spec.den))
		require.NoError(t, err)
		p, err = p.WithUpper(specAlteration(spec.base, spec.to, spec.den))
		require.NoError(t, err)
		progressions = append(progressions, p)
	}
	require.Len(t, progressions, system.MaxProgressions)
	rule, err := system.NewRule(progressions...)
	require.NoError(t, err)
	require.Len(t, rule.Progressions(), system.MaxProgressions)
	return customSystem("eight-progressions", eightClasses, eightChromatic, naturalOffsets(), rule)
}

// eightValues returns the admissible alteration values, ascending and without
// repeats.
func eightValues() []*big.Rat {
	values := make([]*big.Rat, 0)
	for _, spec := range eightProgressions {
		if spec.den == 0 {
			values = append(values, specRat(spec.base, 0, 0))
			continue
		}
		for n := spec.from; n <= spec.to; n++ {
			values = append(values, specRat(spec.base, n, spec.den))
		}
	}
	slices.SortFunc(values, func(a, b *big.Rat) int { return a.Cmp(b) })
	return slices.CompactFunc(values, func(a, b *big.Rat) bool { return a.Cmp(b) == 0 })
}

var traditionalLetterSteps = [letter.Count]int64{2, 2, 1, 2, 2, 2, 1}

var basicSteps = [7]int64{0, 2, 4, 5, 7, 9, 11}

// placeShift returns δ_j = d_j − d0(l, r_j) for the place interval i read
// from the letter l.
func placeShift(l letter.Letter, i interval.Interval) *big.Rat {
	moves := i.Size() - 1
	r := moves % 7
	natural := int64(0)
	for step := range r {
		natural += traditionalLetterSteps[(l.Ordinal()+step)%7]
	}
	num, den := i.Deviation().Fraction()
	shift := new(big.Rat).SetFrac64(int64(num), int64(den))
	return shift.Sub(shift, new(big.Rat).SetInt64(natural-basicSteps[r]))
}

type familyExpectation struct {
	letter         letter.Letter
	representative spelling.Spelling
	spellings      []*big.Rat
}

func ratSpelling(t testing.TB, l letter.Letter, a *big.Rat) spelling.Spelling {
	t.Helper()
	value, err := alteration.FromFraction(int(a.Num().Int64()), int(a.Denom().Int64()))
	require.NoError(t, err)
	return spelling.MustNew(l, value)
}

func ratAbsCompare(a, b *big.Rat) int {
	return new(big.Rat).Abs(a).Cmp(new(big.Rat).Abs(b))
}

// expectFamilies returns the nonregular families of class τ in letter order,
// with the representative of rule П-14 for the input names.
func expectFamilies(t testing.TB, places []interval.Interval, class int, inputs []spelling.Spelling) []familyExpectation {
	t.Helper()
	values := eightValues()
	admissible := func(a *big.Rat) bool {
		_, found := slices.BinarySearchFunc(values, a, func(x, y *big.Rat) int { return x.Cmp(y) })
		return found
	}
	result := make([]familyExpectation, 0)
	for _, l := range letter.All() {
		candidates := make([]*big.Rat, 0)
		for _, a := range values {
			shifted := new(big.Rat).Mul(a, new(big.Rat).SetInt64(eightChromatic))
			require.True(t, shifted.IsInt())
			position := new(big.Int).Add(shifted.Num(), big.NewInt(int64(naturalOffsets()[l])))
			if new(big.Int).Mod(position, big.NewInt(eightClasses)).Int64() != int64(class) {
				continue
			}
			compatible := true
			for _, place := range places {
				if !admissible(new(big.Rat).Add(a, placeShift(l, place))) {
					compatible = false
					break
				}
			}
			if compatible {
				candidates = append(candidates, a)
			}
		}
		if len(candidates) == 0 {
			continue
		}
		var best spelling.Spelling
		var bestAbs *big.Rat
		bestMatches := -1
		for _, a := range candidates {
			name := ratSpelling(t, l, a)
			matches := 0
			if slices.ContainsFunc(inputs, name.Equal) {
				matches = 1
			}
			switch {
			case bestAbs == nil, ratAbsCompare(a, bestAbs) < 0,
				ratAbsCompare(a, bestAbs) == 0 && matches > bestMatches,
				ratAbsCompare(a, bestAbs) == 0 && matches == bestMatches && name.Compare(best) < 0:
				best, bestAbs, bestMatches = name, a, matches
			}
		}
		result = append(result, familyExpectation{letter: l, representative: best, spellings: candidates})
	}
	return result
}

func expectedSpellings(t testing.TB, family familyExpectation, limit *big.Rat) []string {
	t.Helper()
	names := make([]spelling.Spelling, 0)
	for _, a := range family.spellings {
		if new(big.Rat).Abs(a).Cmp(limit) <= 0 {
			names = append(names, ratSpelling(t, family.letter, a))
		}
	}
	slices.SortFunc(names, spelling.Spelling.Compare)
	return spellingStrings(names)
}

func TestPositionSearchEightProgressionFamilies(t *testing.T) {
	t.Parallel()
	sys := eightProgressionSystem(t)
	regularity, err := sys.Regularity()
	require.NoError(t, err)
	// Families of a system that is not regular by classes keep their letter.
	require.False(t, regularity.RegularByClasses)

	unison := interval.PerfectUnison()
	raised := interval.MustFromDeviation(1, alteration.MustFromFraction(1, 5460))
	templates := []struct {
		name   string
		places []interval.Interval
	}{
		{"one place", []interval.Interval{unison}},
		// The second place has the class of the first and needs a + 1/5460 ∈ A:
		// the shifted upper bound of the progression at +2²⁴ leaves the
		// alteration range, and the progression at −2²⁴ drops out.
		{"fractional second place", []interval.Interval{unison, raised}},
	}
	inputs := []struct {
		name  string
		names []spelling.Spelling
	}{
		{"natural", []spelling.Spelling{sp("C")}},
		{"near upper limit", []spelling.Spelling{spelling.MustNew(letter.E, specAlteration(alteration.MaxMagnitude, -40, 5460))}},
		{"near lower limit", []spelling.Spelling{spelling.MustNew(letter.B, specAlteration(-alteration.MaxMagnitude, 5, 2730))}},
		{"small fraction", []spelling.Spelling{spelling.MustNew(letter.G, specAlteration(0, 7, 21840))}},
		// C±2/21840 have equal modules; the exact input name decides the tie.
		{"tie by input name", []spelling.Spelling{spelling.MustNew(letter.C, specAlteration(0, 2, 21840))}},
		// The input has the class of C±2/21840 under another letter, so the
		// order of spellings decides the tie for C.
		{"tie without input name", []spelling.Spelling{spelling.MustNew(letter.F, specAlteration(0, 1, 65520))}},
		{"two names of one class", []spelling.Spelling{sp("C"), spelling.MustNew(letter.D, specAlteration(0, -2, 65520))}},
	}
	limits := []*big.Rat{
		new(big.Rat).SetInt64(alteration.MaxMagnitude),
		specRat(alteration.MaxMagnitude, -1, 5460),
		specRat(alteration.MaxMagnitude, -40, 5460),
		specRat(alteration.MaxMagnitude, -41, 5460),
		new(big.Rat).SetInt64(1),
		specRat(0, 2, 21840),
		specRat(0, 1, 21840),
		new(big.Rat),
	}
	for _, tmpl := range templates {
		searcher := searcherFor(t, entry("probe", template.MustClosedFromPlaceIntervals(tmpl.places, interval.MustParse("P8"))))
		for _, in := range inputs {
			t.Run(tmpl.name+"/"+in.name, func(t *testing.T) {
				t.Parallel()
				input := make([]string, 0, len(in.names))
				classes := make(map[int]struct{})
				for _, name := range in.names {
					admits, err := sys.Admits(name)
					require.NoError(t, err)
					require.True(t, admits, "fixture name %s", spellingText(name))
					input = append(input, spellingText(name))
					classes[sys.MustClass(name).Number()] = struct{}{}
				}
				require.Len(t, classes, 1, "fixture names share one class")
				class := sys.MustClass(in.names[0]).Number()
				want := expectFamilies(t, tmpl.places, class, in.names)
				require.NotEmpty(t, want)

				matches, err := searcher.ByPosition(sys, notes(input...), search.FullMatch)
				require.NoError(t, err)
				require.Len(t, matches, len(want))
				for i, match := range matches {
					family := match.Family()
					l, ok := family.Letter()
					require.True(t, ok)
					assert.Equal(t, want[i].letter, l)
					assert.Equal(t, class, family.Class().Number())
					assert.Equal(t, spellingText(want[i].representative), spellingText(match.Tonic()), "letter %s", l)
					for _, limit := range limits {
						value := alteration.MustFromFraction(int(limit.Num().Int64()), int(limit.Denom().Int64()))
						seq, err := family.Spellings(value)
						require.NoError(t, err)
						assert.Equal(t, expectedSpellings(t, want[i], limit), spellingStrings(collectSpellings(seq, -1)), "letter %s, limit %s", l, limit.RatString())
					}
				}
			})
		}
	}
}
