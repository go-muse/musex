package search_test

import (
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/search"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/template"
)

var benchmarkFamilySpellings []spelling.Spelling

// BenchmarkEightProgressionRule measures positional search and bounded lists
// of spellings in the system of eightProgressionSystem: eight progressions,
// denominators up to 65520, the chromatic unit 65520 and values at ±2²⁴.
func BenchmarkEightProgressionRule(b *testing.B) {
	sys := eightProgressionSystem(b)
	probe := searcherFor(b, entry("probe", template.MustClosedFromPlaceIntervals(
		[]interval.Interval{interval.PerfectUnison(), interval.MustFromDeviation(1, alteration.MustFromFraction(1, 5460))},
		interval.MustParse("P8"))))
	positions := []struct {
		name      string
		searcher  search.Searcher
		input     []string
		condition search.Condition
	}{
		{"position/fractional places", probe, []string{"C"}, search.FullMatch},
		{"position/ionian", builtInSearcher(b, "ionian"), []string{"C", "E", "G"}, search.Containment},
		{"position/diatonic modes", builtInSearcher(b, "ionian", "dorian", "phrygian", "lydian", "mixolydian", "aeolian", "locrian"), []string{"C", "E", "G"}, search.Containment},
	}
	for _, bc := range positions {
		input := notes(bc.input...)
		b.Run(bc.name, func(b *testing.B) {
			var err error
			for b.Loop() {
				benchmarkPositionMatches, err = bc.searcher.ByPosition(sys, input, bc.condition)
			}
			if err != nil {
				b.Fatal(err)
			}
		})
	}

	matches, err := probe.ByPosition(sys, notes("C"), search.FullMatch)
	if err != nil {
		b.Fatal(err)
	}
	if len(matches) == 0 {
		b.Fatal("no family of C")
	}
	family := matches[0].Family()
	limits := []struct {
		name  string
		limit alteration.Alteration
	}{
		{"spellings/limit 1", alteration.MustFromInt(1)},
		{"spellings/limit 2^24", alteration.MustFromInt(alteration.MaxMagnitude)},
	}
	for _, bc := range limits {
		b.Run(bc.name, func(b *testing.B) {
			for b.Loop() {
				seq, err := family.Spellings(bc.limit)
				if err != nil {
					b.Fatal(err)
				}
				benchmarkFamilySpellings = collectSpellings(seq, -1)
			}
		})
	}
}
