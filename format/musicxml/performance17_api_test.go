package musicxml_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func perf17Error(t *testing.T, e error, field string) {
	t.Helper()
	require.Error(t, e)
	assert.ErrorIs(t, e, musicxml.ErrPlayback)
	detail, ok := errors.AsType[*musicxml.PlaybackError](e)
	require.True(t, ok)
	assert.Equal(t, field, detail.Field)
}
func TestPerformance17NilUnsetAndZeroResults(t *testing.T) {
	t.Parallel()
	for _, n := range []*musicxml.Notation{nil, {}} {
		d, e := n.PerformanceNotation(0)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		assert.Equal(t, musicxml.PerformanceNotationData{}, d)
		v, e := n.PerformanceDeclaration(0)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		assert.Equal(t, musicxml.PerformanceDeclaration{}, v)
		c, e := n.SourcePlayback(musicxml.PlaybackQuery{})
		perf17Error(t, e, "receiver")
		assert.Equal(t, musicxml.PlaybackContext{}, c)
		a, e := n.PerformanceApplies(0, musicxml.PlaybackQuery{})
		perf17Error(t, e, "receiver")
		assert.Equal(t, musicxml.PlaybackApplication{}, a)
		nt, e := n.NotePerformanceTime(0)
		perf17Error(t, e, "receiver")
		assert.Equal(t, musicxml.NotePerformanceTime{}, nt)
		s, e := n.SwingPair(0, 0, 0)
		perf17Error(t, e, "receiver")
		assert.Equal(t, musicxml.SwingPairResult{}, s)
	}
	for _, p := range []*musicxml.Performance{nil, {}} {
		c, e := p.PlaybackForVisit(0, musicxml.PlaybackSelection{})
		perf17Error(t, e, "receiver")
		assert.Equal(t, musicxml.PlaybackContext{}, c)
		a, e := p.PerformanceApplies(0, 0, musicxml.PlaybackSelection{})
		perf17Error(t, e, "receiver")
		assert.Equal(t, musicxml.PlaybackApplication{}, a)
		nt, e := p.NotePerformanceTime(0)
		perf17Error(t, e, "receiver")
		assert.Equal(t, musicxml.NotePerformanceTime{}, nt)
		s, e := p.SwingPair(0, 0, 0)
		perf17Error(t, e, "receiver")
		assert.Equal(t, musicxml.SwingPairResult{}, s)
	}
	var e *musicxml.PlaybackError
	assert.NotPanics(t, func() { _ = e.Error() })
	assert.ErrorIs(t, e.Unwrap(), musicxml.ErrPlayback)
}
func TestPerformance17InvalidQueriesAndSelectors(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, onePart(perf17Bar(`<sound pizzicato="yes"/>`, form15Note("a"), form15Note("b"))), false)
	n := r.Notation
	note := notationID(t, n, "a")
	base := musicxml.PlaybackQuery{Part: d.Part, Note: note}
	for _, tc := range []struct {
		name, field string
		alter       func(*musicxml.PlaybackQuery)
	}{
		{"missing part", "part", func(q *musicxml.PlaybackQuery) { q.Part = 0 }},
		{"wrong part kind", "part", func(q *musicxml.PlaybackQuery) { q.Part = note }},
		{"missing subject", "subject", func(q *musicxml.PlaybackQuery) { q.Note = 0 }},
		{"wrong note kind", "note", func(q *musicxml.PlaybackQuery) { q.Note = d.Part }},
		{"foreign note", "note", func(q *musicxml.PlaybackQuery) { q.Note = 999999 }},
		{"both note and point", "subject", func(q *musicxml.PlaybackQuery) { q.At = perf17Point(t, n, new(fraction.MustNew(0, 1))).At }},
		{"zero pass", "pass", func(q *musicxml.PlaybackQuery) { q.Pass = new(uint64(0)) }},
		{"wrong voice", "selection.voice", func(q *musicxml.PlaybackQuery) { q.Selection.Voice = note }},
		{"wrong staff", "selection.staff", func(q *musicxml.PlaybackQuery) { q.Selection.Staff = note }},
		{"wrong instrument", "selection.instrument", func(q *musicxml.PlaybackQuery) { q.Selection.Instrument = note }},
		{"wrong player", "selection.player", func(q *musicxml.PlaybackQuery) { q.Selection.Player = note }},
		{"negative offset", "at", func(q *musicxml.PlaybackQuery) { *q = perf17Point(t, n, new(fraction.MustNew(-1, 4))) }},
		{"outside offset", "at", func(q *musicxml.PlaybackQuery) { *q = perf17Point(t, n, new(fraction.MustNew(10, 1))) }},
		{"unset offset", "at", func(q *musicxml.PlaybackQuery) { *q = perf17Point(t, n, new(fraction.Fraction{})) }},
		{"unknown edge", "at", func(q *musicxml.PlaybackQuery) {
			*q = perf17Point(t, n, new(fraction.MustNew(0, 1)))
			q.At.Edge = "future"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := base
			tc.alter(&q)
			v, e := n.SourcePlayback(q)
			if tc.field == "subject" {
				require.ErrorIs(t, e, musicxml.ErrPlayback)
				detail, ok := errors.AsType[*musicxml.PlaybackError](e)
				require.True(t, ok)
				assert.Contains(t, []string{"note", "at"}, detail.Field)
			} else {
				perf17Error(t, e, tc.field)
			}
			assert.Equal(t, musicxml.PlaybackContext{}, v)
		})
	}
	_, e := n.PerformanceDeclaration(note)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
	_, e = n.PerformanceNotation(note)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
	_, e = n.PerformanceApplies(note, base)
	perf17Error(t, e, "declaration")
	_, e = n.NotePerformanceTime(d.Part)
	perf17Error(t, e, "note")
	p, pd := form15Performance(t, n, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	for _, visit := range []uint64{0, 999999} {
		_, e = p.PlaybackForVisit(visit, musicxml.PlaybackSelection{})
		perf17Error(t, e, "visit")
		_, e = p.NotePerformanceTime(visit)
		perf17Error(t, e, "visit")
	}
	_, e = p.PerformanceApplies(note, local.Notes[0].ID, musicxml.PlaybackSelection{})
	perf17Error(t, e, "declaration")
}
func TestPerformance17SnapshotAndNestedResultsAreDetached(t *testing.T) {
	t.Parallel()
	fixture := onePart(perf17Bar(`<sound pizzicato="yes"><play><ipa>ɑ</ipa></play><swing><first>2</first><second>1</second></swing></sound>`, perf17Direction(`<wedge type="crescendo"/>`), form15Note("a").withNotations(`<technical><pluck>p</pluck></technical>`), perf17Direction(`<wedge type="stop"/>`), form15Note("b")))
	doc := decodeText(t, fixture.partwise())
	r, e := musicxml.Import(doc)
	require.NoError(t, e)
	n := r.Notation
	part := notationID(t, n, "P1")
	original, e := n.PerformanceNotation(part)
	require.NoError(t, e)
	data, e := n.PerformanceNotation(part)
	require.NoError(t, e)
	data.Roots[0] = 0
	data.Declarations[0].Address.Instruments = append(data.Declarations[0].Address.Instruments, 999999)
	for i := range data.Declarations {
		for j := range data.Declarations[i].Fields {
			f := &data.Declarations[i].Fields[j]
			if f.Raw != nil {
				f.Raw.Text = "mutated"
				f.Raw.Boolean = false
			}
			if f.Value != nil {
				f.Value.Text = "mutated"
				if f.Value.Flag != nil {
					*f.Value.Flag = false
				}
				if f.Value.Swing != nil {
					f.Value.Swing.Type = "16th"
					f.Value.Swing.Style = new("changed")
				}
			}
		}
		if len(data.Declarations[i].Children) > 0 {
			data.Declarations[i].Children[0] = 0
		}
	}
	require.NotEmpty(t, data.Links)
	data.Links[0].Markers[0] = 0
	if data.Links[0].Number != nil {
		*data.Links[0].Number = 16
	}
	got, e := n.PerformanceNotation(part)
	require.NoError(t, e)
	assert.Equal(t, original, got)
	context := perf17Context(t, n, "a")
	copyContext := perf17Context(t, n, "a")
	for i := range copyContext.State {
		if copyContext.State[i].Value != nil {
			copyContext.State[i].Value.Text = "changed"
		}
		if len(copyContext.State[i].Sources) > 0 {
			copyContext.State[i].Sources[0].Node = 0
		}
	}
	if len(copyContext.Encountered) > 0 {
		copyContext.Encountered[0].Address.Instruments = append(copyContext.Encountered[0].Address.Instruments, 999999)
		if copyContext.Encountered[0].Active != nil {
			*copyContext.Encountered[0].Active = false
		}
	}
	assert.Equal(t, context, perf17Context(t, n, "a"))
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	pw.Part = nil
	got, e = n.PerformanceNotation(part)
	require.NoError(t, e)
	assert.Equal(t, original, got)
	ncopy := *n
	got, e = ncopy.PerformanceNotation(part)
	require.NoError(t, e)
	assert.Equal(t, original, got)
}
func TestPerformance17EqualReportAndConcurrentReads(t *testing.T) {
	t.Parallel()
	makeFixture := func(value string) xdoc {
		return onePart(perf17Bar(`<sound pizzicato="`+value+`"/>`, form15Note("a").withNotations(`<technical><pluck>p</pluck><other-technical>author</other-technical></technical>`)))
	}
	a, d := perf17Read(t, makeFixture("yes"), false)
	b, _ := perf17Read(t, makeFixture("yes"), false, musicxml.WithReport(false))
	different, _ := perf17Read(t, makeFixture("no"), false)
	assert.True(t, a.Notation.Equal(b.Notation))
	assert.False(t, a.Notation.Equal(different.Notation))
	assert.Empty(t, b.Report.Entries())
	pa, _ := form15Performance(t, a.Notation, musicxml.PerformanceOptions{})
	pb, _ := form15Performance(t, different.Notation, musicxml.PerformanceOptions{})
	assert.False(t, pa.Equal(pb))
	for _, path := range []string{"technical/pluck", "technical/other-technical", "measure/sound"} {
		for _, e := range a.Report.ByElement(element(path)) {
			assert.NotEqual(t, musicxml.EntryLoss, e.Kind)
		}
	}
	expected := perf17Context(t, a.Notation, "a")
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			got, e := a.Notation.PerformanceNotation(d.Part)
			assert.NoError(t, e)
			assert.Equal(t, d, got)
			c, e := a.Notation.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: expected.Note})
			assert.NoError(t, e)
			assert.Equal(t, expected, c)
		})
	}
	wg.Wait()
}

func TestPerformance17SharedInputPointersAreDistinctSourceOccurrences(t *testing.T) {
	t.Parallel()
	doc := decodeText(t, onePart(perf17Bar(`<sound pizzicato="yes"/>`, form15Note("a"), `<sound pizzicato="yes"/>`, form15Note("b"))).partwise())
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	content := pw.Part[0].Measure[0].Content
	var indexes []int
	for i, item := range content {
		if item.Sound != nil {
			indexes = append(indexes, i)
		}
	}
	require.Len(t, indexes, 2)
	content[indexes[1]].Sound = content[indexes[0]].Sound
	r, e := musicxml.Import(doc)
	require.NoError(t, e)
	d, e := r.Notation.PerformanceNotation(notationID(t, r.Notation, "P1"))
	require.NoError(t, e)
	rows := perf17Kinds(d, "sound")
	require.Len(t, rows, 2)
	assert.NotEqual(t, rows[0].Node, rows[1].Node)
}

func TestPerformance17ProblemsRemainAddressedAndDoNotChangeOnQuery(t *testing.T) {
	t.Parallel()
	f := onePart(perf17Bar(`<sound pan="181" pizzicato="yes"/>`, form15Note("a").withNotations(`<ornaments><trill-mark/></ornaments>`)))
	r, d := perf17Read(t, f, false)
	off, _ := perf17Read(t, f, false, musicxml.WithReport(false))
	problems, e := r.Notation.Problems()
	require.NoError(t, e)
	without, e := off.Notation.Problems()
	require.NoError(t, e)
	assert.Equal(t, problems, without)
	sound := perf17Only(t, d, "sound")
	found := false
	for i, p := range problems {
		if p.Node == sound.Node && p.Code == "performance-number-range" {
			found = true
		}
		assert.NotEqual(t, "performance-effect-unspecified", p.Code)
		assert.NotEqual(t, "performance-default-conflict", p.Code)
		for _, q := range problems[:i] {
			assert.False(t, p.Node == q.Node && p.Code == q.Code && assert.ObjectsAreEqual(p.Related, q.Related), "duplicate problem")
		}
	}
	assert.True(t, found)
	_ = perf17Context(t, r.Notation, "a")
	after, e := r.Notation.Problems()
	require.NoError(t, e)
	assert.Equal(t, problems, after)
}

func TestPerformance17SwingRejectsInvalidSubjects(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, onePart(perf17Bar(`<sound><swing><first>2</first><second>1</second></swing></sound>`, c4("2", "eighth").withAttrs(` id="a"`), c4("2", "eighth").withAttrs(` id="b"`), rest("12", "half"))), false)
	n := r.Notation
	decl := perf17Only(t, d, "swing")
	a, b := notationID(t, n, "a"), notationID(t, n, "b")
	for _, tc := range []struct {
		name, field         string
		decl, first, second score.StructureID
	}{{"not swing", "declaration", a, a, b}, {"missing declaration", "declaration", 999999, a, b}, {"same note", "note", decl.Node, a, a}, {"note wrong kind", "note", decl.Node, d.Part, b}, {"missing note", "note", decl.Node, 999999, b}} {
		t.Run(tc.name, func(t *testing.T) {
			v, e := n.SwingPair(tc.decl, tc.first, tc.second)
			perf17Error(t, e, tc.field)
			assert.Equal(t, musicxml.SwingPairResult{}, v)
		})
	}
	p, pd := form15Performance(t, n, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	_, e := p.SwingPair(decl.Node, local.Notes[0].ID, local.Notes[0].ID)
	perf17Error(t, e, "visit")
}
