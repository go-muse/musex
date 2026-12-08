package musicxml_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance15TimeOverflowKeepsFiniteOrder(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("0.25"), timeSig("4", "4")), form15Forward(), c4("4e76", "").withAttrs(` id="long"`), form15Backward(` times="2"`)))
	r, _ := form15Read(t, f, false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 8}})
	p := form15Local(t, d)
	assert.True(t, p.Complete)
	form15Route(t, r.Notation, p, "long", "long")
	form15Status(t, p.Order, score.ResolutionResolved, "")
	form15Status(t, p.Timing, score.ResolutionUnavailable, "form-time-overflow")
	assert.Nil(t, p.Duration)
}

func TestForm15SourceOnlyPartAndUnknownMusicalTime(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Note("a")))
	f.scoreParts = []string{scorePart("P1", "Part"), scorePart("silent", "Silent")}
	r := notationImport(t, f, false)
	part := notationID(t, r.Notation, "silent")
	data, e := r.Notation.Form(part)
	require.NoError(t, e)
	assert.Equal(t, part, data.Part)
	assert.Nil(t, data.Measures)
	assert.Nil(t, data.Carriers)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Parts: []score.StructureID{part}})
	assert.Equal(t, part, form15Local(t, d).Part)
	// Grace material can exist without divisions or a Track projection.
	g := onePart(meas("1", attributes(timeSig("4", "4")), form15Note("g").asGrace(`<grace/>`)))
	gr, form := form15Read(t, g, false)
	assert.Len(t, form.Measures, 1)
	_, gd := form15Performance(t, gr.Notation, musicxml.PerformanceOptions{})
	gp := form15Local(t, gd)
	require.Len(t, gp.Notes, 1)
	assert.Equal(t, notationID(t, gr.Notation, "g"), gp.Notes[0].Note)
	assert.Empty(t, gp.Notes[0].Projections)
}

func TestPerformance15ForeignAndUnselectedInputsAreRejected(t *testing.T) {
	t.Parallel()
	f := form15TwoParts(false, true)
	r := notationImport(t, f, false)
	p1 := notationID(t, r.Notation, "P1")
	p2 := notationID(t, r.Notation, "P2")
	a, e := r.Notation.Form(p1)
	require.NoError(t, e)
	b, e := r.Notation.Form(p2)
	require.NoError(t, e)
	require.Len(t, b.Repeats, 2)
	for _, tc := range []struct {
		field   string
		options musicxml.PerformanceOptions
	}{
		{"repeat", musicxml.PerformanceOptions{Parts: []score.StructureID{p1}, Repeats: []musicxml.RepeatInput{{Backward: b.Repeats[1].Node, Total: new(uint64(2))}}}},
		{"start", musicxml.PerformanceOptions{Parts: []score.StructureID{p2}, Repeats: []musicxml.RepeatInput{{Backward: b.Repeats[1].Node, Start: &musicxml.FormBoundary{Measure: a.Measures[0].Node, Edge: "start"}}}}},
		{"exit", musicxml.PerformanceOptions{Parts: []score.StructureID{p2}, Repeats: []musicxml.RepeatInput{{Backward: b.Repeats[1].Node, Exit: &musicxml.FormBoundary{Measure: a.Measures[0].Node, Edge: "end"}}}}},
	} {
		_, e := r.Notation.Performance(tc.options)
		require.ErrorIs(t, e, musicxml.ErrPerformance)
		var pe *musicxml.PerformanceError
		require.ErrorAs(t, e, &pe)
		assert.Equal(t, tc.field, pe.Field)
	}
}

func TestPerformance15ConflictingEndingPredicatesAndBounds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, first, last string
		total             uint64
	}{
		{"duplicate active alternative", "1,2", "2", 2}, {"uncovered pass", "1", "3", 3}, {"last alternative returns too early", "1,3", "2", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, f := form15Read(t, form15Ending(tc.first, tc.last), false)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: f.Repeats[1].Node, Total: new(tc.total)}}})
			p := form15Local(t, d)
			assert.False(t, p.Complete)
			assert.Equal(t, "form-ending-conflict", p.Order.Reason)
		})
	}
	t.Run("overlapping starts", func(t *testing.T) {
		t.Parallel()
		f := form15Ending("1", "2")
		f.parts[0].measures[3].content = append([]string(nil), f.parts[0].measures[3].content...)
		for i, s := range f.parts[0].measures[3].content {
			f.parts[0].measures[3].content[i] = strings.ReplaceAll(s, `<ending number="99" type="stop">End text</ending>`, ``)
		}
		r, d := form15Read(t, f, false)
		assert.Len(t, d.Endings, 3)
		_, p := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: d.Repeats[1].Node, Total: new(uint64(2))}}})
		assert.False(t, form15Local(t, p).Complete)
	})
}

func TestForm15RawTreesAndStyleListsAreDetached(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", attributes(`<measure-style><beat-repeat type="start" slashes="3" use-dots="yes"><slash-type>eighth</slash-type><slash-dot/><except-voice>2</except-voice></beat-repeat></measure-style>`), form15Note("a").withAttrs(` time-only="1,3"`), `<sound segno="A" tempo="60"/>`), form15Bar("2", form15Style("beat-repeat", "stop", ""), form15Note("b")))
	r, data := form15Read(t, f, false)
	want, e := r.Notation.Form(data.Part)
	require.NoError(t, e)
	*data.Styles[0].Slashes = 9
	*data.Styles[0].UseDots = "no"
	*data.Styles[0].SlashType = "whole"
	data.Styles[0].SlashDots[0] = 0
	data.Styles[0].ExceptVoices[0] = "changed"
	data.StyleRegions[0].Markers[0] = 0
	data.StyleRegions[0].Notes[0] = 0
	*data.Conditions[0].Raw = "2"
	data.Conditions[0].Passes[0] = 77
	*data.Navigation[0].Value = "B"
	*data.Carriers[0].Tempo = 99
	fresh, e := r.Notation.Form(want.Part)
	require.NoError(t, e)
	assert.Equal(t, want, fresh)
}

func TestPerformance15BoundaryVisitLimitDoesNotApplyExitPartially(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), form15Note("a"), `<sound tempo="91" time-only="1,2"/>`, form15Backward(` times="2"`)))
	r, form := form15Read(t, f, false)
	sound := form15Sound(t, form, 91)
	_, unlimited := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	full := form15Local(t, unlimited)
	require.True(t, full.Complete)
	// Reviewed clarification of §4/6.1: markers without an output row
	// also consume visits. Both passes reach both barlines and both repeat
	// children. The sound is already counted via Conditions/Context, once.
	var formNodesPerPass uint64
	for _, c := range form.Carriers {
		if c.Kind == "barline" {
			formNodesPerPass++
		}
	}
	formNodesPerPass += uint64(len(form.Repeats))
	cost := form15VisitCost(full) + 2*formNodesPerPass
	_, limited := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: cost - 1}})
	p := form15Local(t, limited)
	assert.False(t, p.Complete)
	assert.Equal(t, "form-resource-limit", p.Order.Reason)
	assert.Len(t, p.Notes, 1)
	rows := form15ContextByNode(p.Context, sound.Node)
	assert.Len(t, rows, 1)
	assert.Equal(t, p.Notes[0].Step, rows[0].Step)
	assert.Equal(t, new(uint64(1)), rows[0].Condition.Pass)
}

func TestPerformance15EndingGroupHasOnePrimaryInput(t *testing.T) {
	t.Parallel()
	f := form15Ending("1", "3")
	last := f.parts[0].measures[4]
	last.content = append([]string(nil), last.content...)
	for i, s := range last.content {
		last.content[i] = strings.ReplaceAll(s, `id="n5"`, `id="n6"`)
	}
	returning := form15Bar("5", `<barline location="left"><ending number="2" type="start"/></barline>`, form15Note("n5"), `<barline location="right"><ending number="2" type="stop"/><repeat direction="backward" times="77"/></barline>`)
	f.parts[0].measures = append(append([]xmeasure(nil), f.parts[0].measures[:4]...), returning, last)
	r, form := form15Read(t, f, false)
	require.Len(t, form.Repeats, 3)
	_, e := r.Notation.Performance(musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: form.Repeats[2].Node, Total: new(uint64(3))}}})
	require.ErrorIs(t, e, musicxml.ErrPerformance)
	var pe *musicxml.PerformanceError
	require.ErrorAs(t, e, &pe)
	assert.Equal(t, "repeat-member", pe.Field)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: form.Repeats[1].Node, Total: new(uint64(3))}}})
	p := form15Local(t, d)
	require.True(t, p.Complete)
	require.Len(t, p.Decisions, 1)
	assert.Equal(t, form.Repeats[1].Node, p.Decisions[0].Backward)
	form15Route(t, r.Notation, p, "n1", "n2", "n3", "n4", "n1", "n2", "n3", "n5", "n1", "n2", "n3", "n6")
}
