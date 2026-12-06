package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertNotationMeasureMetadata(t *testing.T, r *musicxml.Result, text *string, implicit, nonControlling *bool) {
	t.Helper()
	n := r.Notation
	part := notationID(t, n, "P1")
	measures, err := n.Measures(part)
	require.NoError(t, err)
	require.Len(t, measures, 1)
	got := measures[0]
	assert.Equal(t, "1", got.Number)
	assert.Equal(t, text, got.Text)
	assert.Equal(t, implicit, got.Implicit)
	assert.Equal(t, nonControlling, got.NonControlling)
	assert.False(t, got.Inferred)
	s := notationStructure(t, n)
	node, found, err := s.Node(got.Node)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, score.StructureMeasure, node.Kind)
	assert.Equal(t, part, node.Parent)
	source, found, err := n.Source(got.Node)
	require.NoError(t, err)
	require.True(t, found)
	require.NotEmpty(t, source.Path)
}

func TestNotationReportFullyRetainedMeasureMetadata(t *testing.T) {
	t.Parallel()
	texts := []struct {
		name, attribute string
		want            *string
	}{
		{"absent", "", nil},
		{"empty", ` text=""`, new("")},
		{"value", ` text="BarA"`, new("BarA")},
	}
	flags := []struct {
		name, value string
		want        *bool
	}{
		{"absent", "", nil}, {"yes", "yes", new(true)}, {"no", "no", new(false)},
	}
	for _, text := range texts {
		for _, implicit := range flags {
			for _, nonControlling := range flags {
				for _, tw := range []bool{false, true} {
					for _, report := range []bool{false, true} {
						t.Run(fmt.Sprintf("text=%s/implicit=%s/nonControlling=%s/timewise=%t/report=%t", text.name, implicit.name, nonControlling.name, tw, report), func(t *testing.T) {
							t.Parallel()
							attrs := text.attribute
							if implicit.value != "" {
								attrs += ` implicit="` + implicit.value + `"`
							}
							if nonControlling.value != "" {
								attrs += ` non-controlling="` + nonControlling.value + `"`
							}
							fixture := onePart(bar1(mrest("4")).withAttrs(attrs))
							r := notationImport(t, fixture, tw, musicxml.WithReport(report))
							assertNotationMeasureMetadata(t, r, text.want, implicit.want, nonControlling.want)
							part := onlyPart(t, r)
							assert.Equal(t, grid4(1), gridText(part))
							assert.Equal(t, [][]ev{{at("0/1", "rest", "m:1")}}, allEvents(t, part))
							require.NotNil(t, r.Report)
							assertEntries(t, nil, r.Report)
						})
					}
				}
			}
		}
	}
}

func TestNotationMeasureMetadataPreservesRealBarConversion(t *testing.T) {
	t.Parallel()
	for _, implicit := range []struct {
		name, attribute string
		want            *bool
		grid            string
		incomplete      bool
	}{
		{"absent", "", nil, grid4(1), true},
		{"no", ` implicit="no"`, new(false), grid4(1), true},
		{"yes", ` implicit="yes"`, new(true), measure.MustNew(meter.FourFour()).MustWithLength(1, whole(1, 4), measure.AlignEnd).MustWithBarCount(1).String(), false},
	} {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("implicit=%s/timewise=%t/report=%t", implicit.name, tw, report), func(t *testing.T) {
					t.Parallel()
					fixture := onePart(bar1(c4("1", "quarter")).withAttrs(` text="BarA" non-controlling="yes"` + implicit.attribute))
					r := notationImport(t, fixture, tw, musicxml.WithReport(report))
					assertNotationMeasureMetadata(t, r, new("BarA"), implicit.want, new(true))
					part := onlyPart(t, r)
					assert.Equal(t, implicit.grid, gridText(part))
					assert.Equal(t, [][]ev{{at("0/1", "C4", "w:4")}}, allEvents(t, part))
					var entries []musicxml.Entry
					if report && implicit.incomplete {
						entries = []musicxml.Entry{conv("score/measure", musicxml.ConversionIncompleteBar, m1("0"))}
					}
					require.NotNil(t, r.Report)
					assertEntries(t, entries, r.Report)
				})
			}
		}
	}
}

func TestNotationMeasureMetadataPreservesExistingRefusals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		doc  xdoc
		kind error
	}{
		{"no meter", onePart(meas("1", attributes(divisions("1")), mrest("4")).withAttrs(` text="BarA" implicit="yes" non-controlling="yes"`)), musicxml.ErrNoMeter},
		{"zero duration", onePart(bar1(c4("0", "quarter")).withAttrs(` text="" implicit="no" non-controlling="yes"`)), musicxml.ErrInconsistent},
	} {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/timewise=%t/report=%t", tc.name, tw, report), func(t *testing.T) {
					t.Parallel()
					text := tc.doc.partwise()
					if tw {
						text = tc.doc.timewise()
					}
					result, err := musicxml.Import(decodeText(t, text), musicxml.WithReport(report))
					refusal := requireRefusal(t, result, err, tc.kind)
					assert.Equal(t, musicxml.LevelMeasure, refusal.Place.Level)
					assert.Equal(t, "1", refusal.Place.MeasureNumber)
					assert.Equal(t, "P1", refusal.Place.PartID)
				})
			}
		}
	}
}
