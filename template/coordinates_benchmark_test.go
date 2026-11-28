package template_test

import (
	"strconv"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/template"

	"github.com/stretchr/testify/require"
)

var (
	coordinateIntervalSink  interval.Interval
	coordinateIntervalsSink []interval.Interval
	coordinatePlacesSink    []int
	coordinateTemplateSink  template.Template
	coordinateBoolSink      bool
	coordinateErrorSink     error
)

type coordinateBenchmarkScenario struct {
	name     string
	adjacent []interval.Interval
	names    []spelling.Spelling
	other    template.Template
	tmpl     template.Template
	i, j     int
	virtual  int
}

func coordinateBenchmarkScenarios(b *testing.B) []coordinateBenchmarkScenario {
	b.Helper()
	den := coprimeDenominators(1)[0]
	heavy := make([]interval.Interval, 4096)
	for i := range heavy {
		num := 1
		if i%2 == 1 {
			num = -1
		}
		heavy[i] = fractionalSecond(num, den)
	}
	heavyOther := append([]interval.Interval(nil), heavy...)
	heavyOther[len(heavyOther)/2] = fractionalSecond(3, den)

	heavyNames := make([]spelling.Spelling, 0, 7)
	for i, natural := range names("C D E F G A B") {
		num, _ := natural.Alteration().Fraction()
		heavyNames = append(heavyNames, spelling.MustNew(natural.Letter(), alteration.MustFromFraction(num*den+i, den)))
	}

	scenarios := []coordinateBenchmarkScenario{
		{
			name:     "typical_ionian",
			adjacent: intervals("M2 M2 m2 M2 M2 M2 m2"),
			names:    names("C D E F G A B"),
			other:    template.Dorian(),
			i:        3, j: 6, virtual: 7*1000 + 3,
		},
		{
			name:     "typical_harmonic_minor",
			adjacent: intervals("M2 m2 M2 M2 m2 A2 m2"),
			names:    names("A B C D E F G♯"),
			other:    template.Aeolian(),
			i:        2, j: 7, virtual: 7*1000 + 5,
		},
		{
			name:     "heavy_4096_places_fractional",
			adjacent: heavy,
			names:    heavyNames,
			other:    template.MustClosedFromIntervals(heavyOther),
			i:        2, j: 4095, virtual: 4096*1000 + 2049,
		},
	}
	for i := range scenarios {
		tmpl, err := template.ClosedFromIntervals(scenarios[i].adjacent)
		require.NoError(b, err)
		scenarios[i].tmpl = tmpl
	}
	return scenarios
}

// BenchmarkTemplateCoordinates measures the operations that accumulate exact
// coordinates on typical seven-place templates and on a long template whose
// deviations have denominators close to 2^16.
func BenchmarkTemplateCoordinates(b *testing.B) {
	for _, scenario := range coordinateBenchmarkScenarios(b) {
		b.Run(scenario.name+"/Cycle", func(b *testing.B) {
			for b.Loop() {
				coordinateIntervalSink, coordinateBoolSink = scenario.tmpl.Cycle()
			}
		})
		b.Run(scenario.name+"/PlaceIntervals", func(b *testing.B) {
			_, err := scenario.tmpl.PlaceIntervals()
			require.NoError(b, err)
			for b.Loop() {
				coordinateIntervalsSink, coordinateErrorSink = scenario.tmpl.PlaceIntervals()
			}
		})
		b.Run(scenario.name+"/PlaceInterval_virtual", func(b *testing.B) {
			_, err := scenario.tmpl.PlaceInterval(scenario.virtual)
			require.NoError(b, err)
			for b.Loop() {
				coordinateIntervalSink, coordinateErrorSink = scenario.tmpl.PlaceInterval(scenario.virtual)
			}
		})
		b.Run(scenario.name+"/BetweenPlaces", func(b *testing.B) {
			_, err := scenario.tmpl.BetweenPlaces(scenario.i, scenario.j)
			require.NoError(b, err)
			for b.Loop() {
				coordinateIntervalSink, coordinateErrorSink = scenario.tmpl.BetweenPlaces(scenario.i, scenario.j)
			}
		})
		b.Run(scenario.name+"/MismatchingPlaces_FromFirst", func(b *testing.B) {
			other := scenario.other
			if other.Len() != scenario.tmpl.Len() {
				other = scenario.tmpl
			}
			_, err := scenario.tmpl.MismatchingPlaces(other, template.FromFirst)
			require.NoError(b, err)
			for b.Loop() {
				coordinatePlacesSink, coordinateErrorSink = scenario.tmpl.MismatchingPlaces(other, template.FromFirst)
			}
		})
		b.Run(scenario.name+"/ClosedFromIntervals", func(b *testing.B) {
			for b.Loop() {
				coordinateTemplateSink, coordinateErrorSink = template.ClosedFromIntervals(scenario.adjacent)
			}
		})
		b.Run(scenario.name+"/OpenFromIntervals", func(b *testing.B) {
			_, err := template.OpenFromIntervals(scenario.adjacent)
			require.NoError(b, err)
			for b.Loop() {
				coordinateTemplateSink, coordinateErrorSink = template.OpenFromIntervals(scenario.adjacent)
			}
		})
		b.Run(scenario.name+"/ClosedFromPlaceIntervals", func(b *testing.B) {
			places, err := scenario.tmpl.PlaceIntervals()
			require.NoError(b, err)
			cycle, ok := scenario.tmpl.Cycle()
			require.True(b, ok)
			for b.Loop() {
				coordinateTemplateSink, coordinateErrorSink = template.ClosedFromPlaceIntervals(places, cycle)
			}
		})
		b.Run(scenario.name+"/ClosedFromSpellings", func(b *testing.B) {
			_, err := template.ClosedFromSpellings(scenario.names, interval.PerfectOctave())
			require.NoError(b, err)
			for b.Loop() {
				coordinateTemplateSink, coordinateErrorSink = template.ClosedFromSpellings(scenario.names, interval.PerfectOctave())
			}
		})
	}
}

// BenchmarkTemplateCoprimeAccumulation measures the slow branch: partial sums
// of 18 pairwise coprime denominators near 2^16 need more than 255 bits while
// the cycle and mirrored differences stay representable.
func BenchmarkTemplateCoprimeAccumulation(b *testing.B) {
	block := mirroredCoprimeSeconds(coprimeDenominators(18))
	for _, blocks := range []int{1, 128} {
		adjacent := make([]interval.Interval, 0, blocks*len(block))
		for range blocks {
			adjacent = append(adjacent, block...)
		}
		tmpl, err := template.ClosedFromIntervals(adjacent)
		require.NoError(b, err)
		k := tmpl.Len()
		name := "places_" + strconv.Itoa(k)

		b.Run(name+"/ClosedFromIntervals", func(b *testing.B) {
			for b.Loop() {
				coordinateTemplateSink, coordinateErrorSink = template.ClosedFromIntervals(adjacent)
			}
		})
		b.Run(name+"/Cycle", func(b *testing.B) {
			for b.Loop() {
				coordinateIntervalSink, coordinateBoolSink = tmpl.Cycle()
			}
		})
		b.Run(name+"/BetweenPlaces", func(b *testing.B) {
			_, err := tmpl.BetweenPlaces(2, k)
			require.NoError(b, err)
			for b.Loop() {
				coordinateIntervalSink, coordinateErrorSink = tmpl.BetweenPlaces(2, k)
			}
		})
		b.Run(name+"/PlaceInterval_unrepresentable", func(b *testing.B) {
			_, err := tmpl.PlaceInterval(k - 1)
			require.ErrorIs(b, err, template.ErrOutOfRange)
			for b.Loop() {
				coordinateIntervalSink, coordinateErrorSink = tmpl.PlaceInterval(k - 1)
			}
		})
		b.Run(name+"/MismatchingPlaces_FromFirst", func(b *testing.B) {
			_, err := tmpl.MismatchingPlaces(tmpl, template.FromFirst)
			require.NoError(b, err)
			for b.Loop() {
				coordinatePlacesSink, coordinateErrorSink = tmpl.MismatchingPlaces(tmpl, template.FromFirst)
			}
		})
	}
}
