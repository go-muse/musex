package musicxml_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaterialSnapshotsOwnNestedDataAndAreConcurrent(t *testing.T) {
	t.Parallel()
	fixture := onePart(materialBar(materialSlash("start", "1", ""),
		c4("4", "quarter").withAlter("0.5").withDots(1).withTuplet(3, 2, "").withAttrs(` id="subject" print-object="yes"`).withStaff("1"),
		unpitchedNote("4", "quarter").withAttrs(` id="unpitched"`),
		`<note id="rest"><rest measure="no"><display-step>F</display-step><display-octave>5</display-octave></rest><duration>4</duration><voice>1</voice><type>quarter</type></note>`,
		materialSlash("stop", "1", "")))
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			text := fixture.partwise()
			if tw {
				text = fixture.timewise()
			}
			doc := decodeText(t, text)
			input := notationAliasCarriers(t, doc)
			r, err := musicxml.Import(doc)
			require.NoError(t, err)
			n := r.Notation
			part, subjectID := notationID(t, n, "P1"), notationID(t, n, "subject")
			occurrence := notationOccurrence(t, notationStructure(t, n), subjectID)
			require.NotNil(t, occurrence.Point)
			// Only scalar identity/order values are captured. No expected pointer or
			// slice is borrowed from a result whose ownership is being tested.
			measureID, sourceOrder := occurrence.Point.Measure, occurrence.Point.Order
			declarations, err := n.DivisionsChanges(part)
			require.NoError(t, err)
			require.Len(t, declarations, 1)
			divisionsID := declarations[0].Node
			markers, err := n.SlashMarkers(score.StructureScope{Part: part})
			require.NoError(t, err)
			require.Len(t, markers, 2)
			require.NotNil(t, markers[0].Point)
			require.NotNil(t, markers[1].Point)
			require.NotNil(t, markers[0].Number)
			require.NotNil(t, markers[1].Number)
			startID, stopID := markers[0].Node, markers[1].Node
			startOwner, stopOwner := markers[0].Owner, markers[1].Owner
			startOrder, stopOrder := markers[0].Point.Order, markers[1].Point.Order
			staffID := markers[0].Scope.Staff

			checkSubject := func(m musicxml.NoteMaterial) {
				t.Helper()
				assert.Equal(t, subjectID, m.Node)
				assert.Equal(t, subjectID, m.Head)
				assert.Equal(t, musicxml.MaterialPitch, m.Kind)
				assert.False(t, m.Cue)
				assert.False(t, m.Grace)
				assert.False(t, m.Chord)
				assert.Equal(t, musicxml.MaterialProjected, m.Projection)
				assert.Equal(t, musicxml.PlaybackPitched, m.Playback)
				assert.Equal(t, musicxml.PitchSounding, m.PitchMode)
				require.NotNil(t, m.Pitch)
				assert.Equal(t, mx.Step("C"), m.Pitch.Step)
				assert.Equal(t, mx.Octave(4), m.Pitch.Octave)
				assert.Equal(t, new(mx.Semitones(0.5)), m.Pitch.Alter)
				assertMaterialTime(t, m, "0/1", "1/4", "1/4")
				assert.Equal(t, measureID, m.Time.Start.Measure)
				assert.Equal(t, sourceOrder, m.Time.Start.Order)
				assert.Equal(t, divisionsID, m.Time.DivisionsNode)
				assert.Equal(t, new(float64(4)), m.Time.Divisions)
				assert.Equal(t, new(float64(4)), m.Time.SourceDuration)
				assert.Equal(t, new("quarter"), m.Rhythm.Type)
				assert.Equal(t, 1, m.Rhythm.Dots)
				assert.Equal(t, new(uint64(3)), m.Rhythm.ActualNotes)
				assert.Equal(t, new(uint64(2)), m.Rhythm.NormalNotes)
				require.True(t, m.Rhythm.Written.IsSet())
				assert.Equal(t, "1/4", m.Rhythm.Written.MustDuration().MustFraction().String())
				assert.Equal(t, new(mx.YesNo("yes")), m.PrintObject)
				assert.Equal(t, "C4{50}", noteText(m.Note))
				require.Len(t, m.Slash, 1)
				assert.Equal(t, []score.StructureID{startID, stopID}, m.Slash[0].Markers)
				assert.Equal(t, score.ResolutionResolved, m.Slash[0].Resolution)
				assert.Equal(t, score.ResolutionUnavailable, m.Slash[0].Applicability)
			}
			damageSubject := func(m *musicxml.NoteMaterial) {
				t.Helper()
				require.NotNil(t, m.Pitch)
				require.NotNil(t, m.Pitch.Alter)
				require.NotNil(t, m.Time.Start)
				require.NotNil(t, m.Time.End)
				require.NotNil(t, m.Time.SourceDuration)
				require.NotNil(t, m.Time.Divisions)
				require.NotNil(t, m.Rhythm.Type)
				require.NotNil(t, m.Rhythm.ActualNotes)
				require.NotNil(t, m.Rhythm.NormalNotes)
				require.NotNil(t, m.PrintObject)
				m.Pitch.Step = mx.Step("G")
				m.Pitch.Octave = 8
				*m.Pitch.Alter = 2
				*m.Time.SourceDuration = 9
				*m.Time.Divisions = 99
				m.Time.Start.Measure = 0
				m.Time.Start.Offset = fraction.FromInt(9)
				m.Time.Start.Order = 0
				*m.Time.End = fraction.FromInt(9)
				m.Time.Length = fraction.Zero()
				m.Time.DivisionsNode = 0
				*m.Rhythm.Type = "whole"
				m.Rhythm.Dots = 9
				*m.Rhythm.ActualNotes = 9
				*m.Rhythm.NormalNotes = 9
				require.NoError(t, m.Rhythm.Written.UnmarshalText([]byte("1")))
				*m.PrintObject = mx.YesNo("no")
				m.Note.MustSetASPN(8)
				require.Len(t, m.Slash, 1)
				require.Len(t, m.Slash[0].Markers, 2)
				m.Slash[0].Markers[0] = 0
				m.Slash[0].Markers[1] = 0
				m.Slash[0].Resolution = score.ResolutionAmbiguous
				m.Slash[0].Applicability = score.ResolutionResolved
				m.Node = 0
				m.Head = 0
				m.Kind = musicxml.MaterialRest
				m.Cue = true
				m.Grace = true
				m.Chord = true
				m.Projection = musicxml.MaterialNotProjected
				m.Playback = musicxml.PlaybackSilent
				m.PitchMode = 0
			}
			checkOtherPayloads := func() {
				t.Helper()
				u := material(t, n, "unpitched")
				require.NotNil(t, u.Unpitched)
				assert.Equal(t, new(mx.Step("E")), u.Unpitched.DisplayStep)
				assert.Equal(t, new(mx.Octave(4)), u.Unpitched.DisplayOctave)
				z := material(t, n, "rest")
				require.NotNil(t, z.Rest)
				assert.Equal(t, new(mx.Step("F")), z.Rest.DisplayStep)
				assert.Equal(t, new(mx.Octave(5)), z.Rest.DisplayOctave)
				assert.Equal(t, new(mx.YesNo("no")), z.Rest.Measure)
			}
			// Change input-owned nested data, then compare against literal originals.
			*input.notes[0].Pitch.Alter = 1
			input.notes[0].Pitch.Step = mx.Step("G")
			input.notes[0].Pitch.Octave = 9
			*input.notes[0].Duration = 1
			input.notes[0].Type.Value = mx.NoteTypeValue("whole")
			input.notes[0].Dot = nil
			input.notes[0].TimeModification.ActualNotes = 9
			input.notes[0].TimeModification.NormalNotes = 9
			*input.notes[0].PrintObject = mx.YesNo("no")
			*input.attributes[0].Divisions = 99
			*input.notes[1].Unpitched.DisplayStep = mx.Step("G")
			*input.notes[1].Unpitched.DisplayOctave = 9
			*input.notes[2].Rest.DisplayStep = mx.Step("G")
			*input.notes[2].Rest.DisplayOctave = 9
			*input.notes[2].Rest.Measure = mx.YesNo("yes")
			checkSubject(material(t, n, "subject"))
			checkOtherPayloads()
			returned := material(t, n, "subject")
			damageSubject(&returned)
			checkSubject(material(t, n, "subject"))
			u := material(t, n, "unpitched")
			*u.Unpitched.DisplayStep = mx.Step("G")
			*u.Unpitched.DisplayOctave = 9
			z := material(t, n, "rest")
			*z.Rest.DisplayStep = mx.Step("G")
			*z.Rest.DisplayOctave = 9
			*z.Rest.Measure = mx.YesNo("yes")
			checkOtherPayloads()

			// Mutate the actual returned slice element, including its scalar fields.
			rows, err := n.Notes(score.StructureScope{Part: part})
			require.NoError(t, err)
			require.Len(t, rows, 3)
			damageSubject(&rows[0])
			*rows[1].Unpitched.DisplayStep = mx.Step("G")
			*rows[1].Unpitched.DisplayOctave = 9
			*rows[2].Rest.DisplayStep = mx.Step("G")
			*rows[2].Rest.DisplayOctave = 9
			*rows[2].Rest.Measure = mx.YesNo("yes")
			checkSubject(material(t, n, "subject"))
			checkOtherPayloads()
			again, err := n.Notes(score.StructureScope{Part: part})
			require.NoError(t, err)
			require.Len(t, again, 3)
			checkSubject(again[0])
			active, err := n.MaterialAt(score.StructureScope{Part: part}, score.StructurePoint{Measure: measureID, Offset: fraction.Zero()})
			require.NoError(t, err)
			require.Len(t, active, 1)
			checkSubject(active[0])
			for _, tc := range []struct {
				offset fraction.Fraction
				id     string
			}{
				{fraction.MustNew(1, 4), "unpitched"},
				{fraction.MustNew(1, 2), "rest"},
			} {
				activePayload := materialSlice(t, r, measureID, tc.offset)
				require.Len(t, activePayload, 1)
				if tc.id == "unpitched" {
					*activePayload[0].Unpitched.DisplayStep = mx.Step("G")
					*activePayload[0].Unpitched.DisplayOctave = 9
				} else {
					*activePayload[0].Rest.DisplayStep = mx.Step("G")
					*activePayload[0].Rest.DisplayOctave = 9
					*activePayload[0].Rest.Measure = mx.YesNo("yes")
				}
				*activePayload[0].Time.SourceDuration = 99
				checkOtherPayloads()
				assert.Equal(t, new(float64(4)), material(t, n, tc.id).Time.SourceDuration)
				fresh := materialSlice(t, r, measureID, tc.offset)
				require.Len(t, fresh, 1)
				assert.Equal(t, new(float64(4)), fresh[0].Time.SourceDuration)
				if tc.id == "unpitched" {
					assert.Equal(t, new(mx.Step("E")), fresh[0].Unpitched.DisplayStep)
					assert.Equal(t, new(mx.Octave(4)), fresh[0].Unpitched.DisplayOctave)
				} else {
					assert.Equal(t, new(mx.Step("F")), fresh[0].Rest.DisplayStep)
					assert.Equal(t, new(mx.Octave(5)), fresh[0].Rest.DisplayOctave)
					assert.Equal(t, new(mx.YesNo("no")), fresh[0].Rest.Measure)
				}
			}
			damageSubject(&active[0])
			checkSubject(material(t, n, "subject"))
			active, err = n.MaterialAt(score.StructureScope{Part: part}, score.StructurePoint{Measure: measureID, Offset: fraction.Zero()})
			require.NoError(t, err)
			require.Len(t, active, 1)
			checkSubject(active[0])

			declarations[0].Node = 0
			declarations[0].Value = 99
			declarations[0].Exact = fraction.Zero()
			freshDeclarations, err := n.DivisionsChanges(part)
			require.NoError(t, err)
			require.Len(t, freshDeclarations, 1)
			assert.Equal(t, divisionsID, freshDeclarations[0].Node)
			assert.Equal(t, float64(4), freshDeclarations[0].Value)
			assert.Equal(t, "4/1", freshDeclarations[0].Exact.String())
			for i := range markers {
				markers[i].Node = 0
				markers[i].Owner = 0
				markers[i].Type = "changed"
				markers[i].Scope = score.StructureScope{}
				*markers[i].Number = "99"
				markers[i].Point.Measure = 0
				markers[i].Point.Offset = fraction.FromInt(9)
				markers[i].Point.Order = 0
			}
			freshMarkers, err := n.SlashMarkers(score.StructureScope{Part: part})
			require.NoError(t, err)
			require.Len(t, freshMarkers, 2)
			for i, want := range []struct {
				node, owner score.StructureID
				typ, offset string
				order       uint64
			}{
				{startID, startOwner, "start", "0/1", startOrder}, {stopID, stopOwner, "stop", "3/4", stopOrder},
			} {
				m := freshMarkers[i]
				assert.Equal(t, want.node, m.Node)
				assert.Equal(t, want.owner, m.Owner)
				assert.Equal(t, want.typ, m.Type)
				assert.Equal(t, score.StructureScope{Part: part, Staff: staffID}, m.Scope)
				assert.Equal(t, new("1"), m.Number)
				require.NotNil(t, m.Point)
				assert.Equal(t, measureID, m.Point.Measure)
				assert.Equal(t, want.offset, m.Point.Offset.String())
				assert.Equal(t, want.order, m.Point.Order)
			}
			var wg sync.WaitGroup
			var concurrent [8][]musicxml.NoteMaterial
			var errs [8]error
			for i := range concurrent {
				wg.Go(func() {
					concurrent[i], errs[i] = n.Notes(score.StructureScope{})
					if len(concurrent[i]) > 0 && concurrent[i][0].Time.SourceDuration != nil {
						*concurrent[i][0].Time.SourceDuration = float64(i)
					}
				})
			}
			wg.Wait()
			for _, err := range errs {
				require.NoError(t, err)
			}
			checkSubject(material(t, n, "subject"))
			checkOtherPayloads()
		})
	}
}

func TestMaterialOccurrencesDoNotCollapseSharedSourcePointers(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(materialBar(c4("4", "quarter").asCue().withLyric("la"), c4("4", "quarter").asCue().withLyric("la")))
			text := fixture.partwise()
			if tw {
				text = fixture.timewise()
			}
			doc := decodeText(t, text)
			if pw, ok := mx.AsScorePartwise(doc); ok {
				pw.Part[0].Measure[0].Content[2].Note = pw.Part[0].Measure[0].Content[1].Note
			} else {
				twdoc, ok := mx.AsScoreTimewise(doc)
				require.True(t, ok)
				twdoc.Measure[0].Part[0].Content[2].Note = twdoc.Measure[0].Part[0].Content[1].Note
			}
			r, err := musicxml.Import(doc)
			require.NoError(t, err)
			rows, err := r.Notation.Notes(score.StructureScope{})
			require.NoError(t, err)
			require.Len(t, rows, 2)
			assert.NotEqual(t, rows[0].Node, rows[1].Node)
			assertMaterialTime(t, rows[0], "0/1", "1/4", "1/4")
			assertMaterialTime(t, rows[1], "1/4", "1/4", "1/2")
			assert.Empty(t, r.Report.ByElement(element("note/lyric")))
			lyrics := authored18RetainedTexts(t, r.Notation, "lyric", "la", "la")
			assert.NotEqual(t, lyrics[0].Node, lyrics[1].Node)
			for i, offset := range []string{"0/1", "1/4"} {
				assert.Equal(t, rows[i].Node, lyrics[i].Note)
				require.NotNil(t, lyrics[i].Occurrence.Point)
				assert.Equal(t, offset, lyrics[i].Occurrence.Point.Offset.String())
			}
		})
	}
}

func TestMaterialEqualityIncludesPresenceRolesLengthsAndRawData(t *testing.T) {
	t.Parallel()
	for _, change := range []struct {
		name string
		n    xnote
	}{
		{"cue", c4("4", "quarter").asCue()},
		{"print absent versus explicit", c4("4", "quarter").withAttrs(` print-object="yes"`)},
		{"type absent", c4("4", "")},
		{"actual duration", c4("2", "quarter")},
		{"alter absent versus zero", c4("4", "quarter").withAlter("0")},
	} {
		t.Run(change.name, func(t *testing.T) {
			t.Parallel()
			base := notationImport(t, onePart(materialBar(c4("4", "quarter"))), false)
			same := notationImport(t, onePart(materialBar(c4("4", "quarter"))), false)
			other := notationImport(t, onePart(materialBar(change.n)), false)
			assert.True(t, base.Notation.Equal(same.Notation))
			assert.False(t, base.Notation.Equal(other.Notation))
			assert.False(t, base.Equal(other))
		})
	}
}

func TestMaterialReportKeepsUnsupportedPartsOnFormerlySkippedBranches(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, prefix string
		n            xnote
	}{
		{"cue", "", c4("4", "quarter").asCue()},
		{"unpitched", "", unpitchedNote("4", "quarter")},
		{"slash", materialSlash("start", "1", ""), c4("4", "quarter").withStaff("1")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, tw := range []bool{false, true} {
				r := notationImport(t, onePart(materialBar(tc.prefix, tc.n.withAttrs(` id="subject" attack="1"`).withLyric("preserve the loss"))), tw)
				m := material(t, r.Notation, "subject")
				assert.NotZero(t, m.Node)
				lyric, attribute := false, false
				for _, entry := range r.Report.Entries() {
					if strings.HasSuffix(entry.Element.String(), "lyric") {
						lyric = true
					}
					for _, part := range entry.Components {
						if part.Name == "attack" {
							attribute = true
						}
					}
					assert.NotEqual(t, musicxml.ConversionChordDuration, entry.Conversion)
					if entry.Kind == musicxml.EntryLoss {
						assert.NotEqual(t, "note/cue", entry.Element.String())
						assert.NotEqual(t, "note/unpitched", entry.Element.String())
					}
				}
				assert.False(t, lyric, "M18-13: the lyric is fully retained")
				lyrics := authored18RetainedTexts(t, r.Notation, "lyric", "preserve the loss")
				assert.Equal(t, m.Node, lyrics[0].Note)
				assert.False(t, attribute, "note attack is retained")
			}
		})
	}
}
