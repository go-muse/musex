package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPitch14ContextUsesOwnStaffMusicalTimeAndLastSource(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("1"), timeSig("4", "4"), `<staves>2</staves>`, pitch14Clef("", "G", `<line>2</line>`), pitch14Clef(` number="2"`, "F", `<line>4</line>`), transposeEl("1", "0", "0", ""), transposeEl("2", "-1", "-2", "")),
		c5("1", "quarter").withStaff("1").withAttrs(` id="first"`), c5("1", "quarter").withStaff("2").withChord().withAttrs(` id="member"`),
		attributes(pitch14Clef("", "C", `<line>3</line>`), pitch14Clef("", "F", `<line>4</line>`), pitch14Clef(` additional="yes"`, "G", `<line>1</line>`), tr("0", "0")),
		c5("1", "quarter").withStaff("1").withAttrs(` id="later1"`), backup("2"), c5("1", "quarter").withVoice("2").withStaff("2").withAttrs(` id="earlier2"`), c5("1", "quarter").withVoice("2").withStaff("2").withAttrs(` id="later2"`)))
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		cs, e := n.Clefs(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, cs, 5)
		trs, e := n.Transposes(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, trs, 3)
		for _, tt := range []struct {
			id              string
			clef, transpose int
			extra           int
		}{{"first", 0, 0, 0}, {"member", 1, 1, 0}, {"earlier2", 1, 1, 0}, {"later1", 3, 2, 1}, {"later2", 1, 2, 0}} {
			ctx, e := n.PitchContextForNote(notationID(t, n, tt.id))
			require.NoError(t, e)
			pitch14Status(t, ctx.Location, score.ResolutionResolved, "")
			assert.Equal(t, cs[tt.clef].Node, ctx.Clef.Node)
			assert.Equal(t, trs[tt.transpose].Node, ctx.Transpose.Node)
			assert.Len(t, ctx.AdditionalClefs, tt.extra)
			assert.Equal(t, notationID(t, n, tt.id), ctx.Note)
			scope := pitch14Scope(t, n, tt.id)
			assert.Equal(t, scope.Staff, ctx.Staff)
			at, e := n.PitchContextAt(scope, *ctx.Point)
			require.NoError(t, e)
			assert.Zero(t, at.Note)
			assert.Equal(t, ctx.Clef, at.Clef)
			assert.Equal(t, ctx.Transpose, at.Transpose)
			pitch14Status(t, ctx.Key.Status, score.ResolutionMissing, "key-missing")
			pitch14Status(t, ctx.OctaveApplicability, score.ResolutionUnavailable, "octave-shift-applicability-not-supported")
			pitch14Status(t, ctx.Tuning.Composition, score.ResolutionMissing, "tuning-missing")
		}
	})
}

func TestPitch14UnavailableSelectionIsNotPreviousPayload(t *testing.T) {
	t.Parallel()
	for _, repair := range []bool{false, true} {
		t.Run(fmt.Sprint(repair), func(t *testing.T) {
			t.Parallel()
			children := []string{pitch14Clef("", "G", ""), pitch14Clef(` number="0"`, "F", "")}
			if repair {
				children = append(children, pitch14Clef("", "alien", ""))
			}
			f := onePart(bar1(attributes(children...), c4w().withAttrs(` id="a"`)))
			pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				rows, e := n.Clefs(score.StructureScope{})
				require.NoError(t, e)
				ctx, e := n.PitchContextForNote(notationID(t, n, "a"))
				require.NoError(t, e)
				if repair {
					pitch14Status(t, ctx.Clef.Status, score.ResolutionResolved, "")
					assert.Equal(t, rows[2].Node, ctx.Clef.Node)
					pitch14Status(t, rows[2].Reading, score.ResolutionUnavailable, "clef-reading-unavailable", rows[2].Node)
				} else {
					assert.Zero(t, ctx.Clef.Node)
					assert.Equal(t, []score.StructureID{rows[0].Node, rows[1].Node}, ctx.Clef.Candidates)
					pitch14Status(t, ctx.Clef.Status, score.ResolutionUnavailable, "pitch-selection-unavailable", ctx.Clef.Candidates...)
				}
			})
		})
	}
}

// A body-less source Part has no Track; an unprojected note is a separate case.
func TestPitch14SourceOnlyPartAndUnknownNoteLocation(t *testing.T) {
	t.Parallel()
	pitch14Forms(t, pitch14SourceOnlyFixture(), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		part := notationID(t, n, "silent")
		keys, e := n.Keys(score.StructureScope{Part: part})
		require.NoError(t, e)
		assert.Empty(t, keys)
		mode, e := n.PitchModeForPart(part)
		require.NoError(t, e)
		assert.False(t, mode.Projection)
		assert.Zero(t, mode.Applied)
		assert.Equal(t, musicxml.PitchSounding, mode.Requested)
		pitch14Status(t, mode.Applicability, score.ResolutionResolved, "")
		defs, e := n.ScoreInstruments(part)
		require.NoError(t, e)
		require.Len(t, defs, 1)
		assert.Equal(t, "silent-I", defs[0].ID)
		states, e := n.InstrumentStates(part)
		require.NoError(t, e)
		require.Len(t, states, 1)
		assert.True(t, states[0].Initial)
		assert.Equal(t, []score.StructureID{defs[0].Node}, states[0].Targets)
		assert.Equal(t, new(uint64(7)), states[0].MIDI.Program)
		assert.Nil(t, r.Score)
		assert.False(t, r.TempoMap.IsSet())
	})
	pitch14Forms(t, pitch14GraceOnlyFixture(), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		part := notationID(t, n, "grace-only")
		keys, e := n.Keys(score.StructureScope{Part: part})
		require.NoError(t, e)
		require.Len(t, keys, 1)
		require.NotNil(t, keys[0].Projection)
		assert.Equal(t, r.Parts[1].Keys[0].ID(), *keys[0].Projection)
		require.NotNil(t, keys[0].Signature)
		note := notationID(t, n, "only")
		positions, e := n.TechnicalPositions(note)
		require.NoError(t, e)
		assert.Len(t, positions, 2)
		projections, e := n.Projections(note)
		require.NoError(t, e)
		assert.Empty(t, projections)
		ctx, e := n.PitchContextForNote(note)
		require.NoError(t, e)
		pitch14Status(t, ctx.Location, score.ResolutionUnavailable, "staff-unavailable", note)
		assert.Zero(t, ctx.Clef.Node)
		assert.Equal(t, "pitch-selection-unavailable", ctx.Clef.Status.Reason)
		assert.Empty(t, ctx.AdditionalClefs)
		assert.Empty(t, ctx.ForParts)
		declared, e := n.ForParts(part)
		require.NoError(t, e)
		require.Len(t, declared, 1)
		assert.Equal(t, notationID(t, n, "unlocated-part"), declared[0].Node)
	})
}

func TestPitch14KeyEmptyUnavailableRecoveryAndCommonOverride(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("1"), timeSig("4", "4"), `<staves>2</staves>`),
		c4("1", "quarter").withStaff("1").withAttrs(` id="none"`),
		attributes(`<key><fifths>0</fifths></key>`), c4("1", "quarter").withStaff("2").withAttrs(` id="empty"`),
		attributes(`<key number="2"><key-step>F</key-step><key-alter>0.1</key-alter></key>`),
		c4("1", "quarter").withStaff("2").withAttrs(` id="unknown"`), c4("1", "quarter").withChord().withStaff("1").withAttrs(` id="unknown-staff1"`),
		attributes(`<key><fifths>-1</fifths></key>`), c4("1", "quarter").withStaff("2").withAttrs(` id="recovered"`), c4("1", "quarter").withChord().withStaff("1").withAttrs(` id="recovered-staff1"`)))
	f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{bar1(attributes(`<key><fifths>2</fifths></key>`), c4("2", "half"), c4("1", "quarter").withAttrs(` id="foreign-at-bad"`), c4("1", "quarter").withAttrs(` id="foreign-at-recovery"`))}})
	graceMaterialForms(t, f, func(t *testing.T, doc mx.Document) {
		in := notationAliasCarriers(t, doc)
		in.attributes[2].Key[0].Content[1].KeyAlter = new(mx.Semitones(1e-300))
	}, func(t *testing.T, r *musicxml.Result, _ bool) {
		n := r.Notation
		rows, e := n.Keys(score.StructureScope{Part: notationID(t, n, "P1")})
		require.NoError(t, e)
		require.Len(t, rows, 3)
		foreign, e := n.Keys(score.StructureScope{Part: notationID(t, n, "P2")})
		require.NoError(t, e)
		require.Len(t, foreign, 1)
		require.NotNil(t, rows[0].Signature)
		assert.Equal(t, new(0), rows[0].Signature.Fifths)
		assert.Nil(t, rows[1].Signature)
		pitch14Status(t, rows[1].Reading, score.ResolutionUnavailable, "key-reading-unavailable", rows[1].Node)
		require.NotNil(t, rows[2].Signature)
		assert.Equal(t, new(-1), rows[2].Signature.Fifths)
		require.NotNil(t, foreign[0].Signature)
		assert.Equal(t, new(2), foreign[0].Signature.Fifths)
		cases := []struct {
			id     string
			node   score.StructureID
			fifths *int
		}{
			{"none", 0, nil}, {"empty", rows[0].Node, new(0)}, {"unknown", rows[1].Node, nil}, {"unknown-staff1", rows[0].Node, new(0)},
			{"recovered", rows[2].Node, new(-1)}, {"recovered-staff1", rows[2].Node, new(-1)},
			{"foreign-at-bad", foreign[0].Node, new(2)}, {"foreign-at-recovery", foreign[0].Node, new(2)},
		}
		for _, tt := range cases {
			t.Run(tt.id, func(t *testing.T) {
				ctx, e := n.PitchContextForNote(notationID(t, n, tt.id))
				require.NoError(t, e)
				require.NotNil(t, ctx.Point)
				at, e := n.PitchContextAt(pitch14Scope(t, n, tt.id), *ctx.Point)
				require.NoError(t, e)
				for _, selection := range []musicxml.PitchSelection{ctx.Key, at.Key} {
					assert.Equal(t, tt.node, selection.Node)
					if tt.node == 0 {
						pitch14Status(t, selection.Status, score.ResolutionMissing, "key-missing")
						assert.Empty(t, selection.Candidates)
					} else {
						pitch14Status(t, selection.Status, score.ResolutionResolved, "")
						assert.Equal(t, []score.StructureID{tt.node}, selection.Candidates)
					}
				}
				if tt.node != 0 {
					decl, e := n.Key(tt.node)
					require.NoError(t, e)
					if tt.fifths == nil {
						assert.Nil(t, decl.Signature)
					} else {
						require.NotNil(t, decl.Signature)
						assert.Equal(t, tt.fifths, decl.Signature.Fifths)
					}
				}
			})
		}
		for _, tt := range []struct {
			id   string
			want []score.StructureID
		}{{"unknown-staff1", []score.StructureID{rows[0].Node, rows[2].Node}}, {"unknown", []score.StructureID{rows[0].Node, rows[1].Node, rows[2].Node}}, {"foreign-at-bad", []score.StructureID{foreign[0].Node}}} {
			scoped, e := n.Keys(pitch14Scope(t, n, tt.id))
			require.NoError(t, e)
			var ids []score.StructureID
			for _, k := range scoped {
				ids = append(ids, k.Node)
			}
			assert.Equal(t, tt.want, ids, tt.id)
		}
	})
}

func TestPitch14OctaveShiftDefaultsNumbersAndSizes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, attrs           string
		number, size, octaves *uint64
		nr, sr                string
	}{{"defaults", "", new(uint64(1)), new(uint64(8)), new(uint64(1)), "", ""}, {"explicit", ` number="1" size="8"`, new(uint64(1)), new(uint64(8)), new(uint64(1)), "", ""}, {"two octaves", ` number="2" size="15"`, new(uint64(2)), new(uint64(15)), new(uint64(2)), "", ""}, {"three octaves", ` size="22"`, new(uint64(1)), new(uint64(22)), new(uint64(3)), "", ""}, {"nonstandard", ` size="9"`, new(uint64(1)), new(uint64(9)), nil, "", "octave-shift-size-unavailable"}, {"zero size", ` size="0"`, new(uint64(1)), nil, nil, "", "octave-shift-size-unavailable"}, {"zero number", ` number="0"`, nil, new(uint64(8)), new(uint64(1)), "octave-shift-number-unavailable", ""}, {"large number", ` number="17"`, nil, new(uint64(8)), new(uint64(1)), "octave-shift-number-unavailable", ""}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pitch14Forms(t, onePart(bar1(pitch14Shift("down", tt.attrs, `<staff>1</staff>`), c5("4", "whole").withAttrs(` id="a"`))), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				rows, e := n.OctaveShifts(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, rows, 1)
				m := rows[0]
				assert.Equal(t, tt.number, m.EffectiveNumber)
				assert.Equal(t, tt.size, m.EffectiveSize)
				assert.Equal(t, tt.octaves, m.Octaves)
				for _, v := range []struct {
					s      musicxml.PitchStatus
					reason string
				}{{m.NumberReading, tt.nr}, {m.SizeReading, tt.sr}} {
					if v.reason == "" {
						pitch14Status(t, v.s, score.ResolutionResolved, "")
					} else {
						pitch14Status(t, v.s, score.ResolutionUnavailable, v.reason, m.Node)
					}
				}
				if tt.attrs == "" {
					assert.Nil(t, m.Number)
					assert.Nil(t, m.Size)
				}
				ctx, e := n.PitchContextForNote(notationID(t, n, "a"))
				require.NoError(t, e)
				assert.Equal(t, []score.StructureID{m.Node}, ctx.OctaveShifts)
				pitch14Status(t, ctx.OctaveApplicability, score.ResolutionUnavailable, "octave-shift-applicability-not-supported", m.Node)
				assert.Equal(t, "C5", noteText(material(t, n, "a").Note))
			})
		})
	}
}

func TestPitch14OctaveSpanEndpointsAndAlwaysUnavailableApplication(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		types       []string
		res         score.StructureResolution
		reason      string
		start, stop int
		continues   []int
	}{
		{"simple", []string{"down", "continue", "stop"}, score.ResolutionResolved, "", 0, 2, []int{1}},
		{"orphan stop", []string{"stop"}, score.ResolutionMissing, "octave-shift-start-missing", -1, 0, nil},
		{"orphan continue", []string{"continue"}, score.ResolutionMissing, "octave-shift-start-missing", -1, -1, []int{0}},
		{"unclosed", []string{"up", "continue"}, score.ResolutionMissing, "octave-shift-stop-missing", 0, -1, []int{1}},
		{"overlap", []string{"up", "down", "continue", "stop"}, score.ResolutionAmbiguous, "octave-shift-overlap", -1, -1, nil},
		{"overlap unclosed", []string{"up", "down"}, score.ResolutionAmbiguous, "octave-shift-overlap", -1, -1, nil},
		{"unknown type", []string{"alien", "stop"}, score.ResolutionUnavailable, "octave-shift-type-unavailable", -1, -1, nil}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var items []any
			for i, typ := range tt.types {
				items = append(items, pitch14Shift(typ, ` number="1"`, `<staff>1</staff>`), c5("1", "quarter").withAttrs(fmt.Sprintf(` id="a%d"`, i)))
			}
			pitch14Forms(t, onePart(bar1(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				ms, e := n.OctaveShifts(score.StructureScope{})
				require.NoError(t, e)
				ss, e := n.OctaveShiftSpans(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, ss, 1)
				s := ss[0]
				var ids []score.StructureID
				for _, m := range ms {
					ids = append(ids, m.Node)
				}
				assert.Equal(t, ids, s.Markers)
				assert.Equal(t, ids[0], s.Key)
				if tt.start < 0 {
					assert.Zero(t, s.Start)
				} else {
					assert.Equal(t, ids[tt.start], s.Start)
				}
				if tt.stop < 0 {
					assert.Zero(t, s.Stop)
				} else {
					assert.Equal(t, ids[tt.stop], s.Stop)
				}
				var continues []score.StructureID
				for _, i := range tt.continues {
					continues = append(continues, ids[i])
				}
				assert.Equal(t, len(continues), len(s.Continues))
				if len(continues) > 0 {
					assert.Equal(t, continues, s.Continues)
				}
				related := ids
				if tt.res == score.ResolutionResolved {
					related = nil
				}
				pitch14Status(t, s.Endpoints, tt.res, tt.reason, related...)
				pitch14Status(t, s.Applicability, score.ResolutionUnavailable, "octave-shift-applicability-not-supported", ids...)
			})
		})
	}
}

func TestPitch14OctaveBoundaryOrderCrossingAndIndependentStreams(t *testing.T) {
	t.Parallel()
	for _, before := range []bool{false, true} {
		t.Run(fmt.Sprint(before), func(t *testing.T) {
			t.Parallel()
			items := []any{pitch14Shift("down", "", `<staff>1</staff>`), pitch14Shift("up", ` number="2" size="22"`, `<staff>1</staff>`), c5("2", "half").withAttrs(` id="crossing"`), backup("1")}
			stop := pitch14Shift("stop", "", `<staff>1</staff>`)
			note := c5("1", "quarter").withVoice("2").withAttrs(` id="boundary"`)
			if before {
				items = append(items, stop, note)
			} else {
				items = append(items, note, backup("1"), stop)
			}
			items = append(items, pitch14Shift("stop", ` number="2"`, `<staff>1</staff>`), pitch14Shift("up", ` number="1"`, `<staff>2</staff>`))
			f := onePart(materialBar(items...))
			f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{bar1(pitch14Shift("down", "", `<staff>1</staff>`), c4w())}})
			pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				spans, e := n.OctaveShiftSpans(score.StructureScope{})
				require.NoError(t, e)
				assert.Len(t, spans, 4)
				for _, id := range []string{"boundary", "crossing"} {
					ctx, e := n.PitchContextForNote(notationID(t, n, id))
					require.NoError(t, e)
					assert.Len(t, ctx.OctaveShifts, 4)
					pitch14Status(t, ctx.OctaveApplicability, score.ResolutionUnavailable, "octave-shift-applicability-not-supported", ctx.OctaveShifts...)
					assert.Equal(t, "C5", noteText(material(t, n, id).Note))
				}
				ctx, e := n.PitchContextForNote(notationID(t, n, "boundary"))
				require.NoError(t, e)
				at := *ctx.Point
				at.Offset = fraction.FromInt(9)
				_, e = n.PitchContextAt(pitch14Scope(t, n, "boundary"), at)
				require.NoError(t, e)
			})
		})
	}
}

func TestPitch14ForPartsContextHistoryIgnoresExtractedStaffSelectors(t *testing.T) {
	t.Parallel()
	fp := func(id, number string) string {
		return `<for-part id="` + id + `" number="` + number + `"><part-transpose><diatonic>1</diatonic><chromatic>2</chromatic></part-transpose></for-part>`
	}
	f := withConcertScore(onePart(meas("1", attributes(divisions("1"), timeSig("4", "4"), `<staves>2</staves>`, fp("first-part", "9"), fp("second-part", "2")),
		c4("1", "quarter").withStaff("1").withAttrs(` id="first-note"`), c4("1", "quarter").withChord().withStaff("2").withAttrs(` id="first-other-staff"`),
		attributes(fp("middle-part", "99")), c4("1", "quarter").withStaff("1").withAttrs(` id="middle-note"`), c4("1", "quarter").withChord().withStaff("2").withAttrs(` id="middle-other-staff"`),
		attributes(fp("late-part", "1")), c4("2", "half").withStaff("1").withAttrs(` id="late-note"`), c4("2", "half").withChord().withStaff("2").withAttrs(` id="late-other-staff"`))))
	f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{bar1(attributes(fp("foreign-part", "1")), c4w().withAttrs(` id="foreign-note"`))}})
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		early := []score.StructureID{notationID(t, n, "first-part"), notationID(t, n, "second-part")}
		middle := append(append([]score.StructureID(nil), early...), notationID(t, n, "middle-part"))
		late := append(append([]score.StructureID(nil), middle...), notationID(t, n, "late-part"))
		for _, tt := range []struct {
			id   string
			want []score.StructureID
		}{{"first-note", early}, {"first-other-staff", early}, {"middle-note", middle}, {"middle-other-staff", middle}, {"late-note", late}, {"late-other-staff", late}, {"foreign-note", []score.StructureID{notationID(t, n, "foreign-part")}}} {
			t.Run(tt.id, func(t *testing.T) {
				ctx, e := n.PitchContextForNote(notationID(t, n, tt.id))
				require.NoError(t, e)
				assert.Equal(t, tt.want, ctx.ForParts)
				require.NotNil(t, ctx.Point)
				at, e := n.PitchContextAt(pitch14Scope(t, n, tt.id), *ctx.Point)
				require.NoError(t, e)
				assert.Equal(t, tt.want, at.ForParts)
				assert.Equal(t, "C4", noteText(material(t, n, tt.id).Note))
			})
		}
	})
}
