package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRhythmRetainedFieldsAreNotReportedAsLoss(t *testing.T) {
	t.Parallel()
	rhythmForms(t, rhythmRichFixture(), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		for _, elementName := range []string{"attributes/time", "time/interchangeable", "time/senza-misura", "note/time-modification", "notations/tuplet", "note/beam", "note/stem", "note/notehead", "note/notehead-text", "measure-style/multiple-rest", "measure-style/slash"} {
			for _, e := range r.Report.ByElement(element(elementName)) {
				assert.NotEqual(t, musicxml.EntryLoss, e.Kind, elementName)
			}
		}
		for _, kind := range []string{"beam", "tuplet", "multiple-rest"} {
			sources := notationSources(t, n, kind)
			require.NotEmpty(t, sources, kind)
			seen := map[score.StructureID]bool{}
			for _, source := range sources {
				assert.False(t, seen[source.Node])
				seen[source.Node] = true
				node, found, err := notationStructure(t, n).Node(source.Node)
				require.NoError(t, err)
				require.True(t, found)
				assert.Equal(t, score.StructureAnnotation, node.Kind)
				o := notationOccurrence(t, notationStructure(t, n), source.Node)
				assert.Equal(t, notationID(t, n, "P1"), o.Part)
			}
		}
	})
	// Retaining a parent does not hide a different unsupported child or attribute.
	f := onePart(materialBar(c4("4", "quarter").withNotations(rhythmTuplet("start", "", "")+`<other-notation type="single">unknown</other-notation>`), `<barline location="right" segno="S"><bar-style>dashed</bar-style></barline>`))
	for _, tw := range []bool{false, true} {
		r := notationImport(t, f, tw)
		bars, err := r.Notation.Barlines(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, bars, 1)
		assert.Equal(t, new("dashed"), bars[0].Style)
		entries := r.Report.ByElement(element("measure/barline"))
		// 36.15 retains the raw segno attribute even without a child sign;
		// unavailable playback targeting is distinct from losing that field.
		for _, entry := range entries {
			assert.NotEqual(t, musicxml.EntryLoss, entry.Kind)
		}
		assert.Empty(t, r.Report.ByElement(element("notations/other-notation")), "M18-13: the open sign is retained")
		authored18RetainedTexts(t, r.Notation, "other-notation", "unknown")
	}
}

func TestRhythmSharedInputPointersStillHaveDistinctCarriers(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := onePart(materialBar(
				rhythmBeamed(c4("4", "quarter").withAttrs(` id="first"`).withNotations(rhythmTuplet("start", "", rhythmPortion("actual", "3", "eighth", 0))), rhythmBeam("forward hook", "")),
				rhythmBeamed(c4("4", "quarter").withAttrs(` id="second"`).withNotations(rhythmTuplet("start", "", rhythmPortion("actual", "3", "eighth", 0))), rhythmBeam("forward hook", ""))))
			text := f.partwise()
			if tw {
				text = f.timewise()
			}
			doc := decodeText(t, text)
			input := notationAliasCarriers(t, doc)
			require.Len(t, input.notes, 2)
			input.notes[1].Beam = input.notes[0].Beam
			input.notes[1].Notations = input.notes[0].Notations
			r, err := musicxml.Import(doc)
			require.NoError(t, err)
			n := r.Notation
			for _, kind := range []string{"beam", "tuplet"} {
				ss := notationSources(t, n, kind)
				require.Len(t, ss, 2)
				assert.NotEqual(t, ss[0].Node, ss[1].Node)
				assert.NotEqual(t, ss[0].Path, ss[1].Path)
			}
			bm, err := n.BeamMarkers(score.StructureScope{})
			require.NoError(t, err)
			require.Len(t, bm, 2)
			assert.Equal(t, notationID(t, n, "first"), bm[0].Note)
			assert.Equal(t, notationID(t, n, "second"), bm[1].Note)
			tm, err := n.TupletMarkers(score.StructureScope{})
			require.NoError(t, err)
			require.Len(t, tm, 2)
			assert.Equal(t, notationID(t, n, "first"), tm[0].Note)
			assert.Equal(t, notationID(t, n, "second"), tm[1].Note)
		})
	}
}

func TestRhythmLongExplicitBeamChainHasNoArtificialLimit(t *testing.T) {
	t.Parallel()
	const count = 256
	items := make([]any, 0, count)
	for i := range count {
		value := "continue"
		if i == 0 {
			value = "begin"
		}
		if i == count-1 {
			value = "end"
		}
		items = append(items, rhythmBeamed(c4("1", "16th").asCue(), rhythmBeam(value, "")))
	}
	rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
		gs, err := r.Notation.Beams(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, gs, 1)
		rhythmStatus(t, gs[0].Reading, score.ResolutionResolved, "")
		assert.Len(t, gs[0].Markers, count)
		assert.Len(t, gs[0].Members, count)
	})
}

func TestRhythmMultipleRestDoesNotCountInferredTimewiseMeasure(t *testing.T) {
	t.Parallel()
	f := xdoc{parts: []xpart{{id: "P1", measures: []xmeasure{materialBar(rest("4", "quarter")), meas("2", rest("4", "quarter")), meas("3", rest("4", "quarter"))}}, {id: "P2", measures: []xmeasure{materialBar(attributes(`<measure-style><multiple-rest>3</multiple-rest></measure-style>`), rest("4", "quarter")), meas("2").absent(), meas("3", rest("4", "quarter"))}}}}
	r := notationImport(t, f, true)
	n := r.Notation
	rows, err := n.MultipleRests(score.StructureScope{Part: notationID(t, n, "P2")})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, uint64(3), rows[0].Count)
	assert.Empty(t, rows[0].Measures)
	rhythmStatus(t, rows[0].Coverage, score.ResolutionUnavailable, "multiple-rest-measures-unavailable")
}
