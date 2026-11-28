package interval_test

import (
	"math"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/require"
)

var (
	coordinateResolveSink interval.Interval
	coordinateErrorSink   error
	coordinateCountSink   int
)

type resolveBenchmarkScenario struct {
	name    string
	sys     *system.System
	size    int
	steps   int
	start   spelling.Spelling
	dir     interval.Direction
	palette interval.Palette
	// outOfRange marks a Resolve input whose result is not representable.
	outOfRange bool
	// noCandidates marks a ForShift input that has no representable size.
	noCandidates bool
}

func resolveBenchmarkScenarios(b *testing.B) []resolveBenchmarkScenario {
	b.Helper()
	bottom := alteration.MustFromInt(-alteration.MaxMagnitude)
	regular := regularFractionalSystem(b)
	regularSize := int64(1) << 50
	regularSteps := -regularBasic(b, regular, regularSize).Int64() - 1
	return []resolveBenchmarkScenario{
		{
			name: "typical_traditional_third", sys: system.Traditional(), size: 3, steps: 4,
			start: spelling.C(), dir: interval.Up, palette: interval.DefaultPalette(),
		},
		{
			name: "typical_traditional_tenth_down", sys: system.Traditional(), size: 10, steps: 15,
			start: spelling.FSharp(), dir: interval.Down, palette: interval.DefaultPalette(),
		},
		{
			name: "typical_traditional_without_start", sys: system.Traditional(), size: 6, steps: 8,
			dir: interval.Up, palette: interval.DefaultPalette(),
		},
		{
			name: "heavy_one_class_max_size", sys: oneClassSystem(b), size: interval.MaxSize,
			steps: int(letterDistance(systemSteps(oneClassSystem(b)), 0, int64(interval.MaxSize), false).Int64()) - 1,
			start: spelling.MustNew(letter.E, alteration.MustFromFraction(-12345, alteration.MaxDenominator)),
			dir:   interval.Up, palette: interval.Deviations(bottom),
		},
		{
			name: "heavy_wide_irregular_extreme_shift", sys: wideIrregularSystem(b), size: 1 << 40, steps: math.MinInt,
			start: spelling.D(), dir: interval.Up, palette: interval.Deviations(bottom, alteration.MustFromFraction(1, alteration.MaxDenominator)),
			outOfRange: true,
		},
		{
			name: "heavy_regular_fractional_without_start", sys: regular, size: int(regularSize), steps: int(regularSteps),
			dir: interval.Down, palette: interval.Deviations(alteration.MustFromFraction(-1, 8192), alteration.Natural()),
		},
	}
}

// BenchmarkResolve measures the exact recovery of a quality on typical
// traditional inputs and on extreme sizes, shifts and denominators near 2^16.
func BenchmarkResolve(b *testing.B) {
	for _, scenario := range resolveBenchmarkScenarios(b) {
		b.Run(scenario.name, func(b *testing.B) {
			g := interval.MustNewGeneric(scenario.size)
			c := interval.MustNewChromatic(scenario.sys, scenario.steps)
			_, err := g.Resolve(c, scenario.start, scenario.dir)
			if scenario.outOfRange {
				require.ErrorIs(b, err, interval.ErrOutOfRange)
			} else {
				require.NoError(b, err)
			}
			for b.Loop() {
				coordinateResolveSink, coordinateErrorSink = g.Resolve(c, scenario.start, scenario.dir)
			}
		})
	}
}

// BenchmarkForShift measures the enumeration of all sizes for a shift. The
// heavy cases search octave windows of a one-class system with c = 2^16 and
// palettes at the alteration limit, where the windows reach beyond int.
func BenchmarkForShift(b *testing.B) {
	scenarios := resolveBenchmarkScenarios(b)
	one := oneClassSystem(b)
	bottom := alteration.MustFromInt(-alteration.MaxMagnitude)
	scenarios = append(scenarios,
		resolveBenchmarkScenario{
			name: "heavy_one_class_bottom_palette", sys: one, steps: 1 << 39,
			start: spelling.C(), dir: interval.Up, palette: interval.Deviations(bottom),
		},
		// With one class an octave of seven letters adds one step, so a shift
		// of at least MaxInt − 2^40 needs a size near 7·MaxInt: no size is
		// representable and only the window cut-off is measured.
		resolveBenchmarkScenario{
			name: "heavy_one_class_window_beyond_int", sys: one, steps: math.MaxInt,
			start: spelling.C(), dir: interval.Up,
			palette:      interval.Deviations(bottom, alteration.MustFromInt(alteration.MaxMagnitude)),
			noCandidates: true,
		},
	)
	for _, scenario := range scenarios {
		b.Run(scenario.name, func(b *testing.B) {
			c := interval.MustNewChromatic(scenario.sys, scenario.steps)
			candidates, err := interval.ForShift(c, scenario.start, scenario.dir, scenario.palette)
			require.NoError(b, err)
			if scenario.noCandidates {
				count := 0
				for range candidates {
					count++
				}
				require.Zero(b, count)
			}
			for b.Loop() {
				seq, err := interval.ForShift(c, scenario.start, scenario.dir, scenario.palette)
				coordinateErrorSink = err
				count := 0
				for range seq {
					count++
				}
				coordinateCountSink = count
			}
		})
	}
}
