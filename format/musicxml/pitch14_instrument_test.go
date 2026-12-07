package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pitch14Reference(t *testing.T, n *musicxml.Notation, node, relation score.StructureID, targets []score.StructureID, status musicxml.PitchStatus) {
	t.Helper()
	rel := notationRelation(t, notationStructure(t, n), node, score.RelationReference)
	assert.Equal(t, relation, rel.ID)
	assert.Equal(t, rel.Resolution, status.Resolution)
	switch status.Resolution {
	case score.ResolutionResolved:
		assert.Equal(t, len(rel.Targets), len(targets))
		if len(targets) > 0 {
			assert.Equal(t, rel.Targets, targets)
		}
		pitch14Status(t, status, score.ResolutionResolved, "")
	case score.ResolutionAmbiguous:
		pitch14Status(t, status, score.ResolutionAmbiguous, "reference-ambiguous", rel.Targets...)
	case score.ResolutionMissing:
		assert.Empty(t, targets)
		pitch14Status(t, status, score.ResolutionMissing, "reference-missing", node)
	case score.ResolutionUnavailable:
		assert.Empty(t, targets)
		related := rel.Targets
		if len(related) == 0 {
			related = []score.StructureID{node}
		}
		pitch14Status(t, status, score.ResolutionUnavailable, "reference-unavailable", related...)
	default:
		assert.Fail(t, "unexpected local reference resolution")
	}
}

// C14-12,13: identities and every local field remain independently readable.
func TestPitch14InstrumentDefinitionsAndLocalStates(t *testing.T) {
	t.Parallel()
	pitch14Forms(t, pitch14Rich(), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		part := notationID(t, n, "P1")
		defs, e := n.ScoreInstruments(part)
		require.NoError(t, e)
		require.Len(t, defs, 2)
		for i, d := range defs {
			assert.Equal(t, fmt.Sprintf("I%d", i+1), d.ID)
			assert.Equal(t, "Same", d.Name)
			assert.Equal(t, new("S"), d.Abbreviation)
			assert.Equal(t, new("strings.guitar"), d.Timbre.Sound)
			assert.True(t, d.Timbre.Solo)
			assert.Equal(t, new(""), d.Timbre.Ensemble)
			require.NotNil(t, d.Timbre.Virtual)
			assert.Equal(t, new("library"), d.Timbre.Virtual.Library)
			assert.Equal(t, new("patch"), d.Timbre.Virtual.Name)
			assert.Equal(t, part, d.Part)
			one, e := n.ScoreInstrument(d.Node)
			require.NoError(t, e)
			assert.Equal(t, d, one)
		}
		refs, e := n.NoteInstruments(notationID(t, n, "a"))
		require.NoError(t, e)
		require.Len(t, refs, 2)
		for i, ref := range refs {
			assert.Equal(t, defs[i].ID, ref.ID)
			assert.Equal(t, []score.StructureID{defs[i].Node}, ref.Targets)
			assert.Equal(t, notationID(t, n, "a"), ref.Note)
			pitch14Reference(t, n, ref.Node, ref.Relation, ref.Targets, ref.Address)
		}
		empty, e := n.NoteInstruments(notationID(t, n, "b"))
		require.NoError(t, e)
		assert.Empty(t, empty)
		states, e := n.InstrumentStates(part)
		require.NoError(t, e)
		require.Len(t, states, 5)
		assert.Equal(t, musicxml.InstrumentStateDevice, states[0].Kind)
		assert.Equal(t, musicxml.InstrumentStateMIDI, states[1].Kind)
		for i, s := range states {
			assert.Equal(t, part, s.Part)
			pitch14Reference(t, n, s.Node, s.Relation, s.Targets, s.Address)
			one, e := n.InstrumentState(s.Node)
			require.NoError(t, e)
			assert.Equal(t, s, one)
			count := 0
			if s.Change != nil {
				count++
			}
			if s.MIDI != nil {
				count++
			}
			if s.Device != nil {
				count++
			}
			assert.Equal(t, 1, count)
			if i < 2 {
				assert.True(t, s.Initial)
				assert.Equal(t, part, s.Owner)
				assert.Nil(t, s.Point)
				assert.Nil(t, s.TimeOnly)
			} else {
				assert.False(t, s.Initial)
				require.NotNil(t, s.Point)
				assert.Equal(t, "1/4", s.Point.Offset.String())
				assert.Equal(t, new("1,3"), s.TimeOnly)
				src, found, e := n.Source(s.Owner)
				require.NoError(t, e)
				require.True(t, found)
				assert.Equal(t, "sound", src.Path[len(src.Path)-1].Element)
			}
			if s.Kind == musicxml.InstrumentStateChange {
				assert.Equal(t, new("I2"), s.InstrumentID)
				assert.Equal(t, new("strings.violin"), s.Change.Sound)
				assert.True(t, s.Change.Solo)
				assert.Nil(t, s.Change.Ensemble)
				require.NotNil(t, s.Change.Virtual)
				assert.Nil(t, s.Change.Virtual.Name)
				assert.Nil(t, s.Change.Virtual.Library)
			}
			if s.MIDI != nil && !s.Initial {
				assert.Equal(t, new(uint64(2)), s.MIDI.Channel)
				assert.Equal(t, new(uint64(16384)), s.MIDI.Bank)
				assert.Equal(t, new(uint64(128)), s.MIDI.Program)
				assert.Equal(t, new(uint64(128)), s.MIDI.Unpitched)
				assert.Equal(t, new("Patch"), s.MIDI.Name)
				assert.Equal(t, new(25.5), s.MIDI.Volume)
				assert.Equal(t, new(-45.25), s.MIDI.Pan)
				assert.Equal(t, new(30.5), s.MIDI.Elevation)
			}
			if s.Device != nil {
				assert.Nil(t, s.InstrumentID)
				assert.Equal(t, []score.StructureID{defs[0].Node, defs[1].Node}, s.Targets)
				if !s.Initial {
					assert.Equal(t, new(uint64(0)), s.Device.Port)
					assert.Equal(t, "device", s.Device.Name)
				} else {
					assert.Nil(t, s.Device.Port)
				}
			}
		}
		at := *material(t, n, "a").Time.Start
		for i, d := range defs {
			ctx, e := n.InstrumentAt(d.Node, at)
			require.NoError(t, e)
			want := []score.StructureID{d.Node, states[0].Node}
			if i == 0 {
				want = append(want, states[1].Node)
			}
			assert.Equal(t, want, ctx.Declarations)
			assert.Empty(t, ctx.Unresolved)
			assert.Empty(t, ctx.Unplaced)
			pitch14Status(t, ctx.Composition, score.ResolutionUnavailable, "instrument-composition-not-supported", ctx.Declarations...)
			at.Offset = fraction.MustNew(1, 4)
			later, e := n.InstrumentAt(d.Node, at)
			require.NoError(t, e)
			assert.Contains(t, later.Declarations, states[3].Node)
			if i == 0 {
				assert.NotContains(t, later.Declarations, states[2].Node)
				assert.NotContains(t, later.Declarations, states[4].Node)
			} else {
				assert.Contains(t, later.Declarations, states[2].Node)
				assert.Contains(t, later.Declarations, states[4].Node)
			}
			at.Offset = fraction.Zero()
		}
	})
}

func TestPitch14UnqualifiedDeviceHasResolvedRelationIncludingEmptySet(t *testing.T) {
	t.Parallel()
	for _, count := range []int{0, 2} {
		for _, initial := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/%t", count, initial), func(t *testing.T) {
				t.Parallel()
				f := onePart(bar1(`<sound><midi-device>dev</midi-device></sound>`, c4w()))
				var definitions string
				for i := range count {
					definitions += pitch14Instrument(fmt.Sprintf("I%d", i))
				}
				if initial {
					definitions += `<midi-device>start</midi-device>`
				}
				f.scoreParts = []string{scorePart("P1", "Part", definitions)}
				pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
					n := r.Notation
					part := notationID(t, n, "P1")
					defs, e := n.ScoreInstruments(part)
					require.NoError(t, e)
					require.Len(t, defs, count)
					states, e := n.InstrumentStates(part)
					require.NoError(t, e)
					wantCount := 1
					if initial {
						wantCount++
					}
					require.Len(t, states, wantCount)
					for _, s := range states {
						assert.Nil(t, s.InstrumentID)
						pitch14Reference(t, n, s.Node, s.Relation, s.Targets, s.Address)
						pitch14Status(t, s.Address, score.ResolutionResolved, "")
						assert.Len(t, s.Targets, count)
					}
				})
			})
		}
	}
}

// Architecture 6's full candidate relation must survive profile filtering.
func TestPitch14InstrumentReferenceCandidateCollisions(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, local, foreign, body, id string
		res                            score.StructureResolution
		targets                        int
	}{
		{"known", pitch14Instrument("I"), "", "", "I", score.ResolutionResolved, 1},
		{"missing", pitch14Instrument("I"), "", "", "unknown", score.ResolutionMissing, 0},
		{"explicit empty", pitch14Instrument("I"), "", "", "", score.ResolutionUnavailable, 0},
		{"duplicate local", pitch14Instrument("I") + pitch14Instrument("I"), "", "", "I", score.ResolutionAmbiguous, 2},
		{"mixed kind", pitch14Instrument("I"), "", `<bookmark id="I"/>`, "I", score.ResolutionAmbiguous, 1},
		{"foreign unique", "", pitch14Instrument("I"), "", "I", score.ResolutionUnavailable, 0},
		{"local foreign", pitch14Instrument("I"), pitch14Instrument("I"), "", "I", score.ResolutionAmbiguous, 1},
		{"foreign only collision", "", pitch14Instrument("I") + pitch14Instrument("I"), "", "I", score.ResolutionAmbiguous, 0},
		{"wrong kind only", "", "", `<bookmark id="I"/>`, "I", score.ResolutionUnavailable, 0}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			refs := `<instrument id="` + tt.id + `"/>`
			sound := `<sound><instrument-change id="` + tt.id + `"><solo/></instrument-change><midi-instrument id="` + tt.id + `"><midi-program>1</midi-program></midi-instrument><midi-device id="` + tt.id + `">dev</midi-device></sound>`
			f := onePart(bar1(tt.body, sound, pitch14NoteRef(c4w().withAttrs(` id="a"`), refs)))
			f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{bar1(c4w())}})
			f.scoreParts = []string{scorePart("P1", "Part", tt.local), scorePart("P2", "Part", tt.foreign)}
			pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				nr, e := n.NoteInstruments(notationID(t, n, "a"))
				require.NoError(t, e)
				require.Len(t, nr, 1)
				all, e := n.InstrumentStates(notationID(t, n, "P1"))
				require.NoError(t, e)
				require.Len(t, all, 3)
				for _, ref := range nr {
					assert.Equal(t, tt.res, ref.Address.Resolution)
					assert.Len(t, ref.Targets, tt.targets)
					pitch14Reference(t, n, ref.Node, ref.Relation, ref.Targets, ref.Address)
				}
				for _, s := range all {
					assert.Equal(t, tt.res, s.Address.Resolution)
					assert.Len(t, s.Targets, tt.targets)
					pitch14Reference(t, n, s.Node, s.Relation, s.Targets, s.Address)
					for _, target := range s.Targets {
						d, e := n.ScoreInstrument(target)
						require.NoError(t, e)
						assert.Equal(t, notationID(t, n, "P1"), d.Part)
					}
				}
				if tt.name == "mixed kind" || tt.name == "local foreign" {
					assert.Len(t, nr[0].Address.Related, 2)
				}
			})
		})
	}
}

func TestPitch14InstrumentHistoryOffsetsTimeOnlyAndUnresolved(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(direction(wordsType(""), `<offset>2</offset><staff>1</staff><sound time-only="2"><midi-instrument id="I1"><midi-program>2</midi-program></midi-instrument><offset>1</offset></sound>`), `<sound><midi-instrument id="missing"><midi-program>3</midi-program></midi-instrument><offset>2</offset></sound>`, c4w().withAttrs(` id="a"`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"))}
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		defs, e := n.ScoreInstruments(notationID(t, n, "P1"))
		require.NoError(t, e)
		states, e := n.InstrumentStates(defs[0].Part)
		require.NoError(t, e)
		require.Len(t, states, 2)
		assert.Equal(t, "1/4", states[0].Point.Offset.String())
		assert.Equal(t, new("2"), states[0].TimeOnly)
		at := *material(t, n, "a").Time.Start
		for _, tt := range []struct {
			offset           fraction.Fraction
			decl, unresolved int
		}{{fraction.Zero(), 1, 0}, {fraction.MustNew(1, 4), 2, 0}, {fraction.MustNew(1, 2), 2, 1}} {
			at.Offset = tt.offset
			ctx, e := n.InstrumentAt(defs[0].Node, at)
			require.NoError(t, e)
			assert.Len(t, ctx.Declarations, tt.decl)
			assert.Len(t, ctx.Unresolved, tt.unresolved)
			if tt.unresolved > 0 {
				assert.Equal(t, []score.StructureID{states[1].Node}, ctx.Unresolved)
			}
		}
	})
}

func TestPitch14MIDIRawOutOfRangeFieldsAreNotClamped(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(c4w()))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I"), `<midi-device port="18446744073709551615">raw</midi-device><midi-instrument id="I"><midi-channel>0</midi-channel><midi-bank>18446744073709551615</midi-bank><midi-program>0</midi-program><midi-unpitched>18446744073709551615</midi-unpitched><volume>-1</volume><pan>999</pan><elevation>-999</elevation></midi-instrument>`)}
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		rows, e := r.Notation.InstrumentStates(notationID(t, r.Notation, "P1"))
		require.NoError(t, e)
		require.Len(t, rows, 2)
		assert.Equal(t, new(^uint64(0)), rows[0].Device.Port)
		m := rows[1].MIDI
		require.NotNil(t, m)
		assert.Equal(t, new(uint64(0)), m.Channel)
		assert.Equal(t, new(^uint64(0)), m.Bank)
		assert.Equal(t, new(uint64(0)), m.Program)
		assert.Equal(t, new(^uint64(0)), m.Unpitched)
		assert.Equal(t, new(float64(-1)), m.Volume)
		assert.Equal(t, new(float64(999)), m.Pan)
		assert.Equal(t, new(float64(-999)), m.Elevation)
	})
}

func TestPitch14InstrumentAtExcludesOtherPartStatesIncludingUnresolved(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(`<sound><midi-instrument id="I1"><midi-program>8</midi-program></midi-instrument><midi-instrument id="missing-local"><midi-program>9</midi-program></midi-instrument></sound>`, c4w().withAttrs(` id="local-point"`)))
	f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{bar1(`<sound><midi-instrument id="I2"><midi-program>20</midi-program></midi-instrument><midi-instrument id="missing-foreign"><midi-program>21</midi-program></midi-instrument></sound>`, c4w().withAttrs(` id="foreign-point"`))}})
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), `<midi-instrument id="I1"><midi-program>7</midi-program></midi-instrument>`), scorePart("P2", "Part", pitch14Instrument("I2"), `<midi-instrument id="missing-initial"><midi-program>19</midi-program></midi-instrument>`)}
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		for _, tt := range []struct {
			part, instrument, note string
			initialResolved        bool
		}{{"P1", "I1", "local-point", true}, {"P2", "I2", "foreign-point", false}} {
			t.Run(tt.part, func(t *testing.T) {
				part := notationID(t, n, tt.part)
				instrument := notationID(t, n, tt.instrument)
				states, e := n.InstrumentStates(part)
				require.NoError(t, e)
				require.Len(t, states, 3)
				assert.True(t, states[0].Initial)
				assert.False(t, states[1].Initial)
				assert.False(t, states[2].Initial)
				pitch14Status(t, states[1].Address, score.ResolutionResolved, "")
				pitch14Status(t, states[2].Address, score.ResolutionMissing, "reference-missing", states[2].Node)
				declarations := []score.StructureID{instrument}
				var unresolved []score.StructureID
				if tt.initialResolved {
					pitch14Status(t, states[0].Address, score.ResolutionResolved, "")
					declarations = append(declarations, states[0].Node)
				} else {
					pitch14Status(t, states[0].Address, score.ResolutionMissing, "reference-missing", states[0].Node)
					unresolved = append(unresolved, states[0].Node)
				}
				declarations = append(declarations, states[1].Node)
				unresolved = append(unresolved, states[2].Node)
				point := material(t, n, tt.note).Time.Start
				require.NotNil(t, point)
				ctx, e := n.InstrumentAt(instrument, *point)
				require.NoError(t, e)
				assert.Equal(t, declarations, ctx.Declarations)
				assert.Equal(t, unresolved, ctx.Unresolved)
				assert.Empty(t, ctx.Unplaced)
				pitch14Status(t, ctx.Composition, score.ResolutionUnavailable, "instrument-composition-not-supported", instrument, states[0].Node, states[1].Node, states[2].Node)
			})
		}
	})
}
