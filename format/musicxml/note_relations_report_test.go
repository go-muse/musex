package musicxml_test

import (
	"math"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoteRelationRetainedDataReportHasOnlyRealResidualLosses(t *testing.T) {
	t.Parallel()
	rhythmForms(t, nrFixture(), func(t *testing.T, r *musicxml.Result) {
		for _, name := range []string{"note/tie", "notations/tied", "notations/slur", "notations/glissando", "notations/slide", "notations/fermata", "barline/fermata", "notations/arpeggiate", "notations/non-arpeggiate", "note/grace"} {
			for _, e := range r.Report.ByElement(element(name)) {
				assert.NotEqual(t, musicxml.EntryLoss, e.Kind, name)
			}
		}
		problems, err := r.Notation.Problems()
		require.NoError(t, err)
		for _, g := range nrRelations(t, r.Notation) {
			for _, p := range problems {
				assert.False(t, p.Node == g.Key && p.Code == "note-relation-membership-unavailable", "deliberately unavailable full phrase membership is not a problem")
			}
		}
	})
	// Preserving notations and source-only grace must not hide an unrelated lyric.
	f := onePart(materialBar(nrGraceNote("g", " slash=\"yes\" make-time=\"1.25\"").withoutType().withLyric("la").withNotations("<slide type=\"start\" beats=\"2.5\"> retained </slide><other-notation type=\"single\">lost</other-notation>"), c4("4", "quarter")))
	for _, tw := range []bool{false, true} {
		r := notationImport(t, f, tw)
		g := nrGrace(t, r.Notation, "g")
		assert.Equal(t, new("yes"), g.Slash)
		assert.Equal(t, new(1.25), g.MakeTime)
		markers := nrMarkers(t, r.Notation)
		require.Len(t, markers, 1)
		assert.Equal(t, new(" retained "), markers[0].Text)
		for _, entry := range r.Report.ByKind(musicxml.EntryLoss) {
			assert.NotEqual(t, element("note/grace"), entry.Element)
			assert.NotEqual(t, element("notations/slide"), entry.Element)
			assert.NotEqual(t, element("measure/note"), entry.Element, "preserved parent cannot become a whole loss")
		}
		// M18-13: these two formerly residual children now have authored readings.
		assert.Empty(t, r.Report.ByElement(element("note/lyric")))
		assert.Empty(t, r.Report.ByElement(element("notations/other-notation")))
		lyrics := authored18RetainedTexts(t, r.Notation, "lyric", "la")
		others := authored18RetainedTexts(t, r.Notation, "other-notation", "lost")
		assert.Equal(t, notationID(t, r.Notation, "g"), lyrics[0].Note)
		assert.Equal(t, lyrics[0].Note, others[0].Owner)
	}
}

func TestNoteRelationFermataConversionDescribesOnlyLegacyProjection(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		r := notationImport(t, onePart(materialBar(c4("16", "whole").withAttrs(" id=\"note\"").withNotations("<fermata>angled</fermata>"))), tw)
		assertEntries(t, []musicxml.Entry{conv("notations/fermata", musicxml.ConversionFermataShape, v1("0"))}, r.Report)
		rows, err := r.Notation.Fermatas(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, rows, 1)
		assert.Equal(t, "angled", rows[0].Shape)
		assert.Equal(t, "angled", rows[0].EffectiveShape)
	}
}

func nrReplaceNotationsID(text string) string {
	return strings.Replace(text, "<notations>", "<notations id=\"notations\">", 1)
}

func TestNoteRelationIntermediateNotationsIDReusesNearestParent(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(c4("4", "quarter").withAttrs(" id=\"note\"").withNotations("<slur type=\"start\" id=\"mark\"/>")))
	for _, tw := range []bool{false, true} {
		text := f.partwise()
		if tw {
			text = f.timewise()
		}
		// The actual source note stays Owner even when notations has its own ID.
		text = nrReplaceNotationsID(text)
		r, err := musicxml.Import(decodeText(t, text))
		require.NoError(t, err)
		n := r.Notation
		ms := nrMarkers(t, n)
		require.Len(t, ms, 1)
		assert.Equal(t, notationID(t, n, "mark"), ms[0].Node)
		assert.Equal(t, notationID(t, n, "note"), ms[0].Note)
		node, ok, err := notationStructure(t, n).Node(ms[0].Node)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, notationID(t, n, "notations"), node.Parent)
		rs, err := notationStructure(t, n).Relations(ms[0].Node)
		require.NoError(t, err)
		for _, relation := range rs {
			assert.NotEqual(t, score.RelationSpan, relation.Kind, "profile spans have only their Notation API")
		}
	}
}

func TestNoteRelationRawSlideNonfiniteAndUnknownStringsRemainAvailable(t *testing.T) {
	t.Parallel()
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		f := onePart(materialBar(nrNote("n", "slide", "alien", " number=\"0\"")))
		graceMaterialForms(t, f, func(t *testing.T, doc mx.Document) {
			t.Helper()
			slide := notationAliasCarriers(t, doc).notes[0].Notations[0].Content[0].Slide
			require.NotNil(t, slide)
			slide.Accelerate = new(mx.YesNo("maybe"))
			slide.Beats = new(mx.TrillBeats(v))
			slide.FirstBeat = new(mx.Percent(v))
			slide.LastBeat = new(mx.Percent(v))
		}, func(t *testing.T, r *musicxml.Result, _ bool) {
			ms := nrMarkers(t, r.Notation)
			require.Len(t, ms, 1)
			m := ms[0]
			assert.Equal(t, "alien", m.Type)
			assert.Equal(t, new(uint64(0)), m.Number)
			assert.Nil(t, m.EffectiveNumber)
			require.NotNil(t, m.Slide)
			assert.Equal(t, new("maybe"), m.Slide.Accelerate)
			assert.Equal(t, "maybe", m.Slide.EffectiveAccelerate)
			for _, got := range []*float64{m.Slide.Beats, m.Slide.FirstBeat, m.Slide.LastBeat, &m.Slide.EffectiveBeats, &m.Slide.EffectiveFirstBeat, &m.Slide.EffectiveLastBeat} {
				require.NotNil(t, got)
				if math.IsNaN(v) {
					assert.True(t, math.IsNaN(*got))
				} else {
					assert.Equal(t, v, *got)
				}
			}
			gs := nrRelations(t, r.Notation)
			require.Len(t, gs, 1)
			assert.Equal(t, "note-relation-number-unavailable", gs[0].Endpoints.Reason, "unusable number precedes pairing type and position")
		})
	}
}

func TestNoteRelationKindsDoNotMixAndContinueNeverAttachesToLocal(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(c4("4", "quarter").withAttrs(" id=\"note\"").withNotations("<tied type=\"start\" number=\"1\"/><tied type=\"stop\" number=\"1\"/><tied type=\"continue\" number=\"1\"/><tied type=\"let-ring\" number=\"1\"/><slur type=\"stop\" number=\"1\"/><slide type=\"continue\" number=\"1\"/><glissando type=\"continue\" number=\"1\"/>")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		gs := nrRelations(t, r.Notation)
		require.Len(t, gs, 6)
		assert.Equal(t, musicxml.NoteRelationLocal, gs[0].Form)
		assert.Empty(t, gs[0].Continues)
		assert.Equal(t, musicxml.NoteRelationUnresolved, gs[1].Form)
		assert.Equal(t, "note-relation-end-missing", gs[1].Endpoints.Reason)
		assert.Equal(t, musicxml.NoteRelationLetRing, gs[2].Form)
		for _, g := range gs[4:] {
			nrStatus(t, g.Endpoints, score.ResolutionUnavailable, "note-relation-type-unavailable", g.Markers)
		}
	})
}

func TestNoteRelationArpeggiationRepeatedMarkersKeepMultiplicity(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(c4("4", "quarter").withAttrs(" id=\"head\"").withNotations("<arpeggiate/><arpeggiate/>"), pitched("E", 4, "4", "quarter").withChord().withAttrs(" id=\"member\""), nrArpNote("rest", "arpeggiate", "").withChord()))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		gs := nrArps(t, r.Notation)
		require.Len(t, gs, 1)
		g := gs[0]
		assert.Len(t, g.Markers, 3)
		assert.Equal(t, nrMembers(t, r.Notation, "head", "rest"), g.DeclaredMembers)
		assert.NotContains(t, g.DeclaredMembers, notationID(t, r.Notation, "member"))
		n := r.Notation
		other, found, err := n.Arpeggiation(g.Markers[1])
		require.NoError(t, err)
		assert.False(t, found)
		assert.Equal(t, musicxml.ArpeggiationGroup{}, other)
	})
}

func TestNoteRelationNonfiniteDeclarationEqualityUsesPreservedNaN(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		f := onePart(materialBar(nrGraceNote("g", " make-time=\"1\""), nrNote("note", "slide", "start", " beats=\"2\"")))
		text := f.partwise()
		if tw {
			text = f.timewise()
		}
		doc := decodeText(t, text)
		input := notationAliasCarriers(t, doc)
		input.notes[0].Grace.MakeTime = new(mx.Divisions(math.NaN()))
		input.notes[1].Notations[0].Content[0].Slide.Beats = new(mx.TrillBeats(math.NaN()))
		sharedInstrument := musicxml.WithInstruments(newCountingRule().rule())
		a, err := musicxml.Import(doc, sharedInstrument)
		require.NoError(t, err)
		b, err := musicxml.Import(doc, sharedInstrument)
		require.NoError(t, err)
		require.True(t, a.Parts[0].Track.Equal(b.Parts[0].Track), "the fixture shares instrument identity across imports")
		assert.True(t, a.Notation.Equal(b.Notation))
		assert.True(t, b.Notation.Equal(a.Notation))
		assert.True(t, a.Equal(b))
	}
}
