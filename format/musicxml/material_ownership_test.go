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
	fixture := onePart(materialBar(materialSlash("start", "1", ""), c4("4", "quarter").withAlter("0.5").withTuplet(3, 2, "").withAttrs(` id="subject" print-object="yes"`).withStaff("1"),
		unpitchedNote("4", "quarter").withAttrs(` id="unpitched"`), rest("4", "quarter").withAttrs(` id="rest"`), materialSlash("stop", "1", "")))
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
			before := material(t, r.Notation, "subject")
			*input.notes[0].Pitch.Alter = 1
			*input.notes[0].Duration = 1
			input.notes[0].Pitch.Step = mx.Step("G")
			m := material(t, r.Notation, "subject")
			require.NotNil(t, m.Pitch.Alter)
			assert.Equal(t, float64(0.5), float64(*m.Pitch.Alter))
			assert.Equal(t, mx.Step("C"), m.Pitch.Step)
			*m.Pitch.Alter = 2
			*m.Time.SourceDuration = 9
			*m.Time.Divisions = 99
			m.Time.Start.Offset = fraction.FromInt(9)
			*m.Time.End = fraction.FromInt(9)
			*m.Rhythm.Type = "whole"
			*m.Rhythm.ActualNotes = 9
			*m.Rhythm.NormalNotes = 9
			*m.PrintObject = mx.YesNo("no")
			require.NotEmpty(t, m.Slash)
			m.Slash[0].Markers[0] = 0
			u := material(t, r.Notation, "unpitched")
			require.NotNil(t, u.Unpitched.DisplayStep)
			*u.Unpitched.DisplayStep = mx.Step("G")
			*u.Unpitched.DisplayOctave = 9
			z := material(t, r.Notation, "rest")
			z.Rest.Measure = new(mx.YesNo("yes"))
			fresh := material(t, r.Notation, "subject")
			assert.Equal(t, before.Pitch, fresh.Pitch)
			assert.Equal(t, before.Time, fresh.Time)
			assert.Equal(t, before.Rhythm.Type, fresh.Rhythm.Type)
			assert.Equal(t, before.Rhythm.ActualNotes, fresh.Rhythm.ActualNotes)
			assert.Equal(t, before.Slash, fresh.Slash)
			assert.Equal(t, before.PrintObject, fresh.PrintObject)
			assert.Equal(t, mx.Step("E"), *material(t, r.Notation, "unpitched").Unpitched.DisplayStep)
			assert.Nil(t, material(t, r.Notation, "rest").Rest.Measure)
			part := notationID(t, r.Notation, "P1")
			changes, err := r.Notation.DivisionsChanges(part)
			require.NoError(t, err)
			changes[0].Value = 99
			markers, err := r.Notation.SlashMarkers(score.StructureScope{})
			require.NoError(t, err)
			require.NotNil(t, markers[0].Number)
			*markers[0].Number = "99"
			markers[0].Point.Offset = fraction.FromInt(9)
			var wg sync.WaitGroup
			var rows [8][]musicxml.NoteMaterial
			var errs [8]error
			for i := range rows {
				wg.Go(func() {
					rows[i], errs[i] = r.Notation.Notes(score.StructureScope{})
					if len(rows[i]) > 0 {
						*rows[i][0].Time.SourceDuration = float64(i)
					}
				})
			}
			wg.Wait()
			for _, err := range errs {
				require.NoError(t, err)
			}
			assert.Equal(t, before.Time, material(t, r.Notation, "subject").Time)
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
			losses := r.Report.ByElement(element("note/lyric"))
			require.Len(t, losses, 2)
			assert.Equal(t, "0/1", losses[0].Place.Offset.String())
			assert.Equal(t, "1/4", losses[1].Place.Offset.String())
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
				assert.True(t, lyric)
				assert.True(t, attribute)
			}
		})
	}
}
