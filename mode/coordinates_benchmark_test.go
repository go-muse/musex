package mode_test

import (
	"math"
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

	"github.com/stretchr/testify/require"
)

var (
	coordinateErrSink   error
	coordinateCountSink int
)

// pairedSeconds returns count major seconds; the second at index shift is
// raised by 1/primeP and the next one lowered by it, so every degree interval
// is representable.
func pairedSeconds(count, shift int) []interval.Interval {
	result := make([]interval.Interval, count)
	for i := range result {
		switch i {
		case shift:
			result[i] = deviated("M2", 1, primeP)
		case (shift + 1) % count:
			result[i] = deviated("M2", -1, primeP)
		default:
			result[i] = interval.MajorSecond()
		}
	}
	return result
}

// alternatingSeconds returns count major seconds raised and lowered by
// 1/primeP in turn.
func alternatingSeconds(count int) []interval.Interval {
	result := make([]interval.Interval, count)
	for i := range result {
		result[i] = deviated("M2", 1-2*(i%2), primeP)
	}
	return result
}

type modeCoordinateCase struct {
	name string
	run  func() error
}

func modeCoordinateCases(b *testing.B) []modeCoordinateCase {
	traditional := system.Traditional()
	fractional := fractionalSystem()
	forward := mode.BuildOptions{Direction: scale.Forward}
	fixtures := exactFixtures()
	drift := fixtures[3]
	near := fixtures[4]
	require.Equal(b, "fractional drift", drift.name)
	require.Equal(b, "fractional near limit", near.name)
	ionianMode := mode.MustParse(ionian)
	driftMode := drift.mode(b)
	nearMode := near.mode(b)
	longIntervals, err := mode.ClosedFromIntervals(alternatingSeconds(128))
	require.NoError(b, err)
	longNumbers, err := mode.ClosedFromIntervals(alternatingSeconds(4096))
	require.NoError(b, err)

	c := note.MustFromSpelling(spelling.C(), cents.Zero(), nil)
	d4 := note.MustFromASPN(spelling.D(), 4, cents.Zero(), nil)
	fractionalC := spelling.MustNew(letter.C, alteration.MustFromFraction(3, primeP))
	fractionalNote := note.MustFromSpelling(fractionalC, cents.Zero(), nil)
	fractionalPitch := note.MustFromASPN(spelling.MustNew(letter.C, alteration.MustFromFraction(4, primeP)), 1, cents.Zero(), nil)

	driftExact := exactClosed(drift.adjacent)
	center := 1 << 39
	far, ok := driftExact.at(drift.mode(b).Len(), center).minus(driftExact.at(1, 0)).ascending()
	require.True(b, ok)
	longWant, ok := exactClosed(alternatingSeconds(128)).at(64, 1).minus(exactClosed(alternatingSeconds(128)).at(3, 0)).ascending()
	require.True(b, ok)

	entries := []template.Entry{template.MustNewEntry("accumulated", []string{"Accumulated"}, accumulatedTemplate(18))}
	for shift := range 64 {
		code := "paired-" + strconv.Itoa(shift)
		entries = append(entries, template.MustNewEntry(code, []string{code}, template.MustClosedFromIntervals(pairedSeconds(64, shift))))
	}
	catalog := template.MustNewCatalog(entries...)
	repo := mode.MustNewRepository(&catalog)
	pairedStart := spelling.MustNew(letter.E, alteration.MustFromFraction(-2, primeP))
	pairedNumbers := expectedPositions(nameOf(pairedStart, 0), exactClosed(pairedSeconds(64, 63)), fractionalSteps, primeP).Adjacent
	builtIn := mode.BuiltInRepository()
	ionianNumbers := stepList(2, 2, 1, 2, 2, 2, 1)

	collect := func(seq func(func(mode.IntervalAt) bool), err error) error {
		if err != nil {
			return err
		}
		coordinateCountSink = 0
		for range seq {
			coordinateCountSink++
		}
		return nil
	}
	return []modeCoordinateCase{
		{"FromTonicCount/typical_ionian_12", func() error {
			_, err := ionianMode.FromTonicCount(c, 12, forward)
			return err
		}},
		{"FromTonicCount/heavy_drift_4096_from_cycle_2^39", func() error {
			_, err := driftMode.FromTonicCount(fractionalNote, 4096, mode.BuildOptions{Start: mode.Start{Cycle: 1 << 39}, Direction: scale.Forward})
			return err
		}},
		{"FromTonicOctaves/typical_ionian_1", func() error {
			_, err := ionianMode.FromTonicOctavesIn(traditional, d4, 1, forward)
			return err
		}},
		{"FromTonicOctaves/heavy_drift_512_fractional", func() error {
			_, err := driftMode.FromTonicOctavesIn(fractional, fractionalPitch, 512, forward)
			return err
		}},
		{"StepsBetween/typical_ionian", func() error {
			_, err := ionianMode.StepsBetween(traditional, place(1, 0), place(5, 1))
			return err
		}},
		{"StepsBetween/heavy_near_limit_cycles_p_x_2^20", func() error {
			_, err := nearMode.StepsBetween(traditional, place(2, primeP<<20), place(2, -primeP<<20))
			return err
		}},
		{"StepsBetweenFrom/typical_ionian", func() error {
			_, err := ionianMode.StepsBetweenFrom(traditional, spelling.G(), place(2, 0), place(7, -1))
			return err
		}},
		{"StepsBetweenFrom/heavy_drift_fractional_cycles_2^20", func() error {
			_, err := driftMode.StepsBetweenFrom(fractional, fractionalC, place(2, 1<<20), place(7, -(1<<20)))
			return err
		}},
		{"NoteFrom/typical_ionian", func() error {
			_, err := ionianMode.NoteFrom(c, 5, 1)
			return err
		}},
		{"NoteFrom/heavy_near_limit_cycle_p_x_2^24", func() error {
			_, err := nearMode.NoteFrom(fractionalNote, 2, primeP*alteration.MaxMagnitude-1)
			return err
		}},
		{"NoteFromIn/typical_ionian", func() error {
			_, err := ionianMode.NoteFromIn(traditional, d4, 7, 3)
			return err
		}},
		{"NoteFromIn/heavy_ionian_cycle_near_max_int", func() error {
			_, err := ionianMode.NoteFromIn(traditional, d4, 7, math.MaxInt-5)
			return err
		}},
		{"FindInterval/typical_family", func() error {
			_, err := mode.FindInterval(interval.MajorThird(), mode.IntervalScope{Families: []mode.IntervalFamily{mode.FamilyI}, Cycles: &mode.CycleWindow{First: 0, Last: 1}})
			return err
		}},
		{"FindInterval/heavy_drift_window_2^39", func() error {
			_, err := mode.FindInterval(far, mode.IntervalScope{Templates: []template.Template{driftMode.Template()}, Cycles: &mode.CycleWindow{First: center - 2, Last: center + 2}})
			return err
		}},
		{"Intervals/typical_ionian", func() error { return collect(ionianMode.Intervals()) }},
		{"Intervals/heavy_fractional_128", func() error { return collect(longIntervals.Intervals()) }},
		{"DegreesForInterval/typical_ionian", func() error {
			_, err := ionianMode.DegreesForInterval(interval.PerfectFifth())
			return err
		}},
		{"DegreesForInterval/heavy_fractional_128", func() error {
			_, err := longIntervals.DegreesForInterval(longWant)
			return err
		}},
		{"Numbers/typical_ionian", func() error {
			_, err := ionianMode.Numbers(traditional)
			return err
		}},
		{"Numbers/heavy_fractional_4096", func() error {
			_, err := longNumbers.NumbersFrom(fractional, spelling.C())
			return err
		}},
		{"IdentifyNumbers/typical_built_in", func() error {
			_, err := builtIn.IdentifyNumbers(mode.Closed, traditional, ionianNumbers)
			return err
		}},
		{"IdentifyNumbers/heavy_fractional_catalog_65", func() error {
			got, err := repo.IdentifyNumbersFrom(mode.Closed, fractional, pairedNumbers, pairedStart)
			coordinateCountSink = len(got)
			return err
		}},
	}
}

func BenchmarkModeCoordinates(b *testing.B) {
	for _, bc := range modeCoordinateCases(b) {
		require.NoError(b, bc.run(), bc.name)
		b.Run(bc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				coordinateErrSink = bc.run()
			}
		})
	}
}

// TestModeCoordinateBenchmarkInputs keeps the benchmark inputs meaningful: the
// heavy searches find what they measure.
func TestModeCoordinateBenchmarkInputs(t *testing.T) {
	t.Parallel()
	fixtures := exactFixtures()
	drift := fixtures[3].mode(t)
	exact := exactClosed(fixtures[3].adjacent)
	center := 1 << 39
	far, ok := exact.at(drift.Len(), center).minus(exact.at(1, 0)).ascending()
	require.True(t, ok)
	got, err := mode.FindInterval(far, mode.IntervalScope{Templates: []template.Template{drift.Template()}, Cycles: &mode.CycleWindow{First: center - 2, Last: center + 2}})
	require.NoError(t, err)
	require.Contains(t, witnessKeys(got), witnessKey{0, 0, 1, drift.Len(), center})

	entries := []template.Entry{template.MustNewEntry("accumulated", []string{"Accumulated"}, accumulatedTemplate(18))}
	for shift := range 64 {
		code := "paired-" + strconv.Itoa(shift)
		entries = append(entries, template.MustNewEntry(code, []string{code}, template.MustClosedFromIntervals(pairedSeconds(64, shift))))
	}
	catalog := template.MustNewCatalog(entries...)
	start := spelling.MustNew(letter.E, alteration.MustFromFraction(-2, primeP))
	numbers := expectedPositions(nameOf(start, 0), exactClosed(pairedSeconds(64, 63)), fractionalSteps, primeP).Adjacent
	found, err := mode.MustNewRepository(&catalog).IdentifyNumbersFrom(mode.Closed, fractionalSystem(), numbers, start)
	require.NoError(t, err)
	require.True(t, slices.Contains(codes(found), "paired-63"))
}
