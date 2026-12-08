package musicxml_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance15UnsetErrorsAndMust(t *testing.T) {
	t.Parallel()
	var nilN *musicxml.Notation
	for _, n := range []*musicxml.Notation{nilN, {}} {
		_, e := n.Form(0)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		_, e = n.EvaluatePass(0, 1)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		p, e := n.Performance(musicxml.PerformanceOptions{})
		assert.Nil(t, p)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		assert.Panics(t, func() { n.MustPerformance(musicxml.PerformanceOptions{}) })
	}
	var nilP *musicxml.Performance
	zero := &musicxml.Performance{}
	for _, p := range []*musicxml.Performance{nilP, zero} {
		assert.False(t, p.IsSet())
		assert.True(t, p.Equal(nilP))
		assert.True(t, p.Equal(zero))
		_, e := p.Data()
		assert.ErrorIs(t, e, musicxml.ErrPerformance)
		_, e = p.Context(1)
		assert.ErrorIs(t, e, musicxml.ErrPerformance)
	}
	r, _ := form15Read(t, form15Repeat(""), false)
	assert.NotPanics(t, func() {
		p := r.Notation.MustPerformance(musicxml.PerformanceOptions{})
		d, e := p.Data()
		require.NoError(t, e)
		assert.False(t, d.Parts[0].Complete)
	})
	p, _ := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	for _, id := range []uint64{0, ^uint64(0)} {
		_, e := p.Context(id)
		assert.ErrorIs(t, e, musicxml.ErrPerformance)
	}
	assert.False(t, p.Equal(nilP))
}

func TestForm15AndPerformanceDeepSnapshots(t *testing.T) {
	t.Parallel()
	fixture := form15Repeat("")
	fixture.parts[0].measures[0].content = append(fixture.parts[0].measures[0].content[:2], append([]string{`<sound tempo="60"/>`}, fixture.parts[0].measures[0].content[2:]...)...)
	doc := decodeText(t, fixture.partwise())
	r, e := musicxml.Import(doc)
	require.NoError(t, e)
	part := notationID(t, r.Notation, "P1")
	f, e := r.Notation.Form(part)
	require.NoError(t, e)
	before, e := r.Notation.Form(part)
	require.NoError(t, e)
	require.Len(t, f.Repeats, 2)
	require.Len(t, f.Measures, 3)
	require.NotEmpty(t, f.Conditions)
	require.NotNil(t, f.Repeats[0].Position.Source)
	require.NotNil(t, f.Repeats[0].Position.Boundary, "the positive fixture has a left barline before attributes")
	require.NotNil(t, f.Repeats[1].Position.Boundary)

	opts := musicxml.PerformanceOptions{Parts: []score.StructureID{part}, Repeats: []musicxml.RepeatInput{{Backward: f.Repeats[1].Node, Start: f.Repeats[0].Position.Boundary, Exit: f.Repeats[1].Position.Boundary, Total: new(uint64(3))}}}
	p, d := form15Performance(t, r.Notation, opts)
	original, e := p.Data()
	require.NoError(t, e)
	require.NotEmpty(t, d.Parts[0].Notes)
	require.True(t, d.Parts[0].Complete)
	require.NotEmpty(t, d.Parts[0].Steps)
	require.NotEmpty(t, d.Parts[0].Steps[0].Passes)
	require.NotNil(t, d.Parts[0].Steps[0].Start)
	require.NotNil(t, d.Parts[0].Notes[0].Start)
	require.NotNil(t, d.Parts[0].Notes[0].Condition.Pass)
	require.NotEmpty(t, d.Inputs)
	require.NotNil(t, d.Inputs[0].Start)
	require.NotEmpty(t, d.Parts[0].Decisions)
	require.NotNil(t, d.Parts[0].Decisions[0].Start)
	require.NotEmpty(t, d.Parts[0].Conditions)
	require.NotEmpty(t, d.Common)
	require.NotEmpty(t, d.Common[0].Steps)

	ctx, e := p.Context(d.Parts[0].Notes[0].ID)
	require.NoError(t, e)
	ctxBefore, e := p.Context(d.Parts[0].Notes[0].ID)
	require.NoError(t, e)
	// Mutate all distinct layers of the returned DTO tree, not private state.
	f.Measures[0].Node = 0
	f.Measures[0].Length = nil
	f.Repeats[0].Direction = "changed"
	f.Repeats[0].Position.Source.Measure = 0
	f.Repeats[0].Position.Boundary.Measure = 0
	f.Conditions[0].Owner = 0
	*opts.Repeats[0].Total = 99
	opts.Parts[0] = 0
	opts.Repeats[0].Backward = 0
	*d.Inputs[0].Total = 77
	d.Inputs[0].Start.Measure = 0
	*d.Parts[0].Steps[0].Start = fraction.FromInt(88)
	*d.Parts[0].Notes[0].Start = fraction.FromInt(99)
	*d.Parts[0].Notes[0].Condition.Pass = 77
	if d.Parts[0].Notes[0].Occurrence.Point != nil {
		d.Parts[0].Notes[0].Occurrence.Point.Measure = 0
	}
	d.Parts[0].Decisions[0].Start.Measure = 0
	d.Parts[0].Steps[0].From.Measure = 0
	d.Parts[0].Steps[0].Passes[0].Pass = 77
	d.Parts[0].Notes[0].Occurrence.Node = 0
	d.Parts[0].Conditions[0].Evaluation.Carrier = 0
	d.Parts[0].Decisions[0].Total = new(uint64(88))
	d.Common[0].Steps[0] = 0
	if len(ctx.Encountered) > 0 {
		ctx.Encountered[0].Kind = "changed"
		if ctx.Encountered[0].Condition != nil && ctx.Encountered[0].Condition.Active != nil {
			*ctx.Encountered[0].Condition.Active = false
		}
	}
	ctx.SourceChanges = nil
	ctx.SourceInstruments = nil
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	pw.Part[0].Measure = nil
	r.Parts = nil
	after, e := r.Notation.Form(part)
	require.NoError(t, e)
	assert.Equal(t, before, after)
	again, e := p.Data()
	require.NoError(t, e)
	assert.Equal(t, original, again)
	ctxAfter, e := p.Context(original.Parts[0].Notes[0].ID)
	require.NoError(t, e)
	assert.Equal(t, ctxBefore, ctxAfter)
	copyN := *r.Notation
	copyP := *p
	assert.True(t, r.Notation.Equal(&copyN))
	assert.True(t, p.Equal(&copyP))
}

func TestPerformance15EqualityIncludesSourceProvenanceAndEffectiveLimits(t *testing.T) {
	t.Parallel()
	a, fa := form15Read(t, form15Repeat(` times="3"`), false)
	b, fb := form15Read(t, form15Repeat(` times="3"`), false)
	pa, _ := form15Performance(t, a.Notation, musicxml.PerformanceOptions{})
	pb, _ := form15Performance(t, b.Notation, musicxml.PerformanceOptions{})
	assert.True(t, a.Notation.Equal(b.Notation))
	assert.True(t, pa.Equal(pb))
	assert.True(t, pb.Equal(pa))
	explicit, _ := form15Performance(t, a.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 10000, MaxVisits: 100000, MaxTransitions: 20000}})
	assert.True(t, pa.Equal(explicit))
	smaller, _ := form15Performance(t, a.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 9999}})
	assert.False(t, pa.Equal(smaller))
	supplied, _ := form15Performance(t, b.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: fb.Repeats[1].Node, Total: new(uint64(3))}}})
	assert.False(t, pa.Equal(supplied), "input provenance is observable even when route matches")
	c, _ := form15Read(t, form15Repeat(` times="2"`), false)
	assert.False(t, a.Notation.Equal(c.Notation))
	assert.Equal(t, new(uint64(3)), fa.Repeats[1].Times)
	// Every newly retained source field participates in semantic equality.
	for _, tc := range []struct {
		name string
		a, b xdoc
	}{
		{"ending number", form15Ending("1", "2"), form15Ending("1", "3")},
		{"condition presence", onePart(form15Bar("1", form15Note("x"))), onePart(form15Bar("1", form15Note("x").withAttrs(` time-only=""`)))},
		{"after jump", form15Repeat(` times="3" after-jump="no"`), form15Repeat(` times="3" after-jump="yes"`)},
		{"tempo", onePart(form15Bar("1", `<sound tempo="60"/>`, form15Note("x"))), onePart(form15Bar("1", `<sound tempo="61"/>`, form15Note("x")))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			x, _ := form15Read(t, tc.a, false)
			y, _ := form15Read(t, tc.b, false)
			assert.False(t, x.Notation.Equal(y.Notation))
		})
	}
}

func TestPerformance15ConcurrentIndependentReadsAndCalculations(t *testing.T) {
	t.Parallel()
	r, f := form15Read(t, form15Repeat(` times="3"`), false)
	p, want := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	note := notationID(t, r.Notation, "a")
	errs := make(chan error, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 5 {
				form, e := r.Notation.Form(f.Part)
				if e != nil {
					errs <- e
					return
				}
				if len(form.Repeats) != 2 {
					errs <- fmt.Errorf("incomplete source snapshot")
					return
				}
				v, e := r.Notation.EvaluatePass(note, 3)
				if e != nil {
					errs <- e
					return
				}
				if v.Active == nil || !*v.Active {
					errs <- fmt.Errorf("absent predicate changed")
					return
				}
				q, e := r.Notation.Performance(musicxml.PerformanceOptions{})
				if e != nil {
					errs <- e
					return
				}
				if !q.Equal(p) {
					errs <- fmt.Errorf("independent calculation differs")
					return
				}
				d, e := q.Data()
				if e != nil {
					errs <- e
					return
				}
				if len(d.Parts[0].Notes) != len(want.Parts[0].Notes) {
					errs <- fmt.Errorf("visit count changed")
					return
				}
				_, e = q.Context(d.Parts[0].Notes[0].ID)
				if e != nil {
					errs <- e
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		assert.NoError(t, e)
	}
}
