package musicxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance17InitialMIDIIsStructuralRatherThanPlaybackState(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", pitch14NoteRef(form15Note("a"), `<instrument id="I1"/>`)), form15Bar("2", `<sound><midi-instrument id="I1"><pan>30</pan><elevation>40</elevation></midi-instrument></sound>`, pitch14NoteRef(form15Note("b"), `<instrument id="I1"/>`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), `<midi-instrument id="I1"><pan>10</pan><elevation>20</elevation></midi-instrument>`)}
	r, d := perf17Read(t, f, false)
	var initial []score.StructureID
	var initialMIDI musicxml.PerformanceDeclaration
	for _, decl := range d.Declarations {
		if decl.Owner == d.Part && decl.Family == "midi-instrument" {
			initial = append(initial, decl.Node)
			assert.Nil(t, decl.Position.Source)
			assert.Nil(t, decl.Position.Boundary)
			assert.Empty(t, decl.Offsets)
			if decl.Kind == "midi-instrument" {
				initialMIDI = decl
			}
			if decl.Kind == "pan" {
				perf17Number(t, perf17Field(t, decl, "#text").Value, 10, 1, "degrees")
			}
			if decl.Kind == "elevation" {
				perf17Number(t, perf17Field(t, decl, "#text").Value, 20, 1, "degrees")
			}
		}
	}
	require.Len(t, initial, 3)
	state, e := r.Notation.InstrumentState(initialMIDI.Node)
	require.NoError(t, e)
	assert.True(t, state.Initial)
	assert.Nil(t, state.Point)
	require.NotNil(t, state.MIDI)
	assert.Equal(t, new(float64(10)), state.MIDI.Pan)
	assert.Equal(t, new(float64(20)), state.MIDI.Elevation)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.Len(t, local.Notes, 2)
	selection := musicxml.PlaybackSelection{Instrument: notationID(t, r.Notation, "I1")}
	for i, visit := range local.Notes {
		t.Run(fmt.Sprintf("visit%d", i), func(t *testing.T) {
			source, e := r.Notation.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: visit.Note, Selection: selection})
			require.NoError(t, e)
			replay, e := p.PlaybackForVisit(visit.ID, selection)
			require.NoError(t, e)
			for _, context := range []musicxml.PlaybackContext{source, replay} {
				for _, app := range append(context.Encountered, context.Unplaced...) {
					assert.NotContains(t, initial, app.Evidence.Node, "structural initial state has no playback visit")
				}
				for _, tc := range []struct {
					parameter string
					number    int
				}{{"pan", 30}, {"elevation", 40}} {
					slot := perf17Slot(t, context.State, tc.parameter)
					if i == 0 {
						assert.Nil(t, slot.Value)
						assert.Empty(t, slot.Sources)
						perf17Status(t, slot.Reading, score.ResolutionMissing, "performance-state-absent")
					} else {
						perf17Number(t, slot.Value, tc.number, 1, "degrees")
						tempo16Resolved(t, slot.Reading)
					}
					for _, evidence := range slot.Sources {
						assert.NotContains(t, initial, evidence.Node)
					}
				}
			}
		})
	}
}

func TestPerformance17UnknownSoundPositionIsNotAnInitialDeclaration(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", `<sound><midi-instrument id="I1"><pan>30</pan><elevation>40</elevation></midi-instrument><offset>-1</offset></sound>`, pitch14NoteRef(form15Note("a"), `<instrument id="I1"/>`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), `<midi-instrument id="I1"><pan>10</pan><elevation>20</elevation></midi-instrument>`)}
	r, d := perf17Read(t, f, false)
	sound := perf17Only(t, d, "sound")
	assert.Nil(t, sound.Position.Boundary)
	assert.NotEmpty(t, sound.Offsets)
	var initial []score.StructureID
	for _, decl := range d.Declarations {
		if decl.Owner == d.Part && decl.Family == "midi-instrument" {
			initial = append(initial, decl.Node)
		}
	}
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	visit := form15Local(t, pd).Notes[0]
	selection := musicxml.PlaybackSelection{Instrument: notationID(t, r.Notation, "I1")}
	source, e := r.Notation.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: visit.Note, Selection: selection})
	require.NoError(t, e)
	replay, e := p.PlaybackForVisit(visit.ID, selection)
	require.NoError(t, e)
	for _, context := range []musicxml.PlaybackContext{source, replay} {
		var unplaced []score.StructureID
		for _, app := range context.Unplaced {
			unplaced = append(unplaced, app.Evidence.Node)
			assert.NotContains(t, initial, app.Evidence.Node)
		}
		assert.Contains(t, unplaced, sound.Node)
		for _, name := range []string{"pan", "elevation"} {
			slot := perf17Slot(t, context.State, name)
			assert.Nil(t, slot.Value)
			perf17Status(t, slot.Reading, score.ResolutionUnavailable, "performance-state-unknown")
		}
	}
}

func TestPerformance17StringPedalNumbersUseDecimalGrammarAndResourceLimit(t *testing.T) {
	t.Parallel()
	for _, attribute := range []string{"damper-pedal", "soft-pedal", "sostenuto-pedal"} {
		for _, tc := range []struct{ name, raw, reason string }{{"fraction", "1/2", "performance-number-invalid"}, {"hexadecimal", "0x10", "performance-number-invalid"}, {"exponent", "1e1", "performance-number-invalid"}, {"large valid decimal", "0." + strings.Repeat("0", 22000) + "1", "performance-arithmetic-limit"}} {
			t.Run(attribute+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				_, d := perf17Read(t, onePart(perf17Bar(`<sound `+attribute+`="`+tc.raw+`" pizzicato="yes"/>`, form15Note("a"))), false)
				decl := perf17Only(t, d, "sound")
				field := perf17Field(t, decl, "@"+attribute)
				require.NotNil(t, field.Raw)
				assert.Equal(t, "text", field.Raw.Kind)
				assert.Equal(t, tc.raw, field.Raw.Text)
				assert.Equal(t, "explicit", field.Basis)
				assert.Nil(t, field.Value)
				perf17Status(t, field.Reading, score.ResolutionUnavailable, tc.reason)
				perf17Flag(t, perf17Field(t, decl, "@pizzicato").Value, true)
			})
		}
	}
}

func TestPerformance17AmbiguousEndpointDiagnosticsKeepLinearReferences(t *testing.T) {
	t.Parallel()
	for _, count := range []int{32, 128} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			t.Parallel()
			items := []any{attributes(divisions("4"), timeSig(fmt.Sprint(count), "4"))}
			for i := range count {
				typ := "start"
				if i%2 == 1 {
					typ = "stop"
				}
				items = append(items, perf17LinkNote("tremolo", typ, "", fmt.Sprintf("n%d", i)))
			}
			r, d := perf17Read(t, onePart(meas("1", items...)), false)
			require.Len(t, d.Links, 1)
			link := d.Links[0]
			assert.Nil(t, link.CandidateKeys)
			assert.Zero(t, link.Start)
			assert.Zero(t, link.Stop)
			perf17Status(t, link.Endpoints, score.ResolutionAmbiguous, "performance-link-ambiguous")
			markers := perf17Kinds(d, "tremolo")
			require.Len(t, markers, count)
			var ids []score.StructureID
			for _, marker := range markers {
				ids = append(ids, marker.Node)
			}
			assert.Equal(t, ids, link.Markers)
			assert.Equal(t, ids[0], link.Key)
			problems, e := r.Notation.Problems()
			require.NoError(t, e)
			var nodes, invalidReferences []score.StructureID
			references := len(link.Markers)
			for _, problem := range problems {
				if problem.Code == "performance-link-ambiguous" {
					nodes = append(nodes, problem.Node)
					if len(problem.Related) != 1 || problem.Related[0] != link.Key {
						invalidReferences = append(invalidReferences, problem.Node)
					}
					references += len(problem.Related)
				}
			}
			assert.Equal(t, ids, nodes)
			assert.Empty(t, invalidReferences, "each addressed problem references only the group key")
			assert.Equal(t, 2*count, references, "one marker list plus one key reference per addressed problem")
		})
	}
}

func TestPerformance17StringPedalDecimalsRetainExactReducedValues(t *testing.T) {
	t.Parallel()
	for _, attribute := range []string{"damper-pedal", "soft-pedal", "sostenuto-pedal"} {
		for _, tc := range []struct {
			name, raw, reason      string
			numerator, denominator int
		}{
			{"fifth", "0.2", "", 1, 5},
			{"eighth", "0.125", "", 1, 8},
			{"three tenths", "0.3", "", 3, 10},
			{"signed redundant zeroes", "+000.5000", "", 1, 2},
			{"long fractional zeroes", "0.5" + strings.Repeat("0", 22000), "", 1, 2},
			{"long leading zeroes", strings.Repeat("0", 22000) + "50", "", 50, 1},
			{"fraction representation limit", "0." + strings.Repeat("0", 80) + "2", "performance-number-unrepresentable", 0, 0},
		} {
			t.Run(attribute+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				r, data := perf17Read(t, onePart(perf17Bar(`<sound `+attribute+`="`+tc.raw+`"/>`, form15Note("a"))), false)
				decl, err := r.Notation.PerformanceDeclaration(perf17Only(t, data, "sound").Node)
				require.NoError(t, err)
				field := perf17Field(t, decl, "@"+attribute)
				require.NotNil(t, field.Raw)
				assert.Equal(t, "text", field.Raw.Kind)
				assert.Equal(t, tc.raw, field.Raw.Text)
				assert.Equal(t, "explicit", field.Basis)
				assert.Equal(t, "yes-no-number", field.SchemaType)
				if tc.reason != "" {
					assert.Nil(t, field.Value)
					perf17Status(t, field.Reading, score.ResolutionUnavailable, tc.reason)
				} else {
					perf17Number(t, field.Value, tc.numerator, tc.denominator, "percent")
					tempo16Resolved(t, field.Reading)
				}
			})
		}
	}
}
