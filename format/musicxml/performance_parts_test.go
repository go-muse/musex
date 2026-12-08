package musicxml_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func form15TwoParts(cut, secondRepeat bool) xdoc {
	marker := ""
	if cut {
		marker = `<sound segno="A"/>`
	}
	a := []xmeasure{meas("same", attributes(divisions("4"), timeSig("2", "4")), form15Note("a"), marker, form15Note("b"))}
	b := []xmeasure{meas("same", attributes(divisions("4"), timeSig("2", "4")), c4("8", "half").withAttrs(` id="c"`))}
	if secondRepeat {
		b = []xmeasure{meas("same", form15Forward(), attributes(divisions("4"), timeSig("2", "4")), c4("8", "half").withAttrs(` id="c"`), form15Backward(` times="2"`))}
	}
	return xdoc{parts: []xpart{{id: "P1", measures: a}, {id: "P2", measures: b}}}
}

func TestPerformance15CommonCutsPrecedeWalkAndDoNotRepeatOnsets(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(map[bool]string{false: "partwise", true: "timewise"}[tw], func(t *testing.T) {
			t.Parallel()
			r, _ := form15Read(t, form15TwoParts(true, false), tw)
			p1 := notationID(t, r.Notation, "P1")
			p2 := notationID(t, r.Notation, "P2")
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Parts: []score.StructureID{p2, p1}, Limits: musicxml.PerformanceLimits{MaxSteps: 4}})
			require.Len(t, d.Parts, 2)
			assert.Equal(t, p1, d.Parts[0].Part)
			assert.Equal(t, p2, d.Parts[1].Part)
			form15Status(t, d.Agreement, score.ResolutionResolved, "")
			require.Len(t, d.Common, 2)
			require.Len(t, d.Parts[0].Steps, 2)
			require.Len(t, d.Parts[1].Steps, 2)
			assert.Len(t, d.Parts[0].Notes, 2)
			require.Len(t, d.Parts[1].Notes, 1)
			form15Fraction(t, d.Parts[1].Notes[0].End, 1, 2)
			for i, c := range d.Common {
				assert.Equal(t, []uint64{d.Parts[0].Steps[i].ID, d.Parts[1].Steps[i].ID}, c.Steps)
			}
			var stepID, noteID uint64
			for _, p := range d.Parts {
				assert.True(t, p.Complete)
				for _, s := range p.Steps {
					stepID++
					assert.Equal(t, stepID, s.ID)
				}
				for _, v := range p.Notes {
					noteID++
					assert.Equal(t, noteID, v.ID)
				}
			}
			// The union costs real budget before either part is emitted. A late
			// split-and-renumber implementation would incorrectly complete both.
			_, limited := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 2}})
			require.Len(t, limited.Parts, 2)
			assert.True(t, limited.Parts[0].Complete)
			assert.False(t, limited.Parts[1].Complete)
			assert.Empty(t, limited.Parts[1].Steps)
			assert.Empty(t, limited.Parts[1].Notes)
			assert.Equal(t, "form-resource-limit", limited.Parts[1].Order.Reason)
			form15Status(t, limited.Agreement, score.ResolutionUnavailable, "form-parts-unavailable")
			assert.Nil(t, limited.Common)
			_, solo := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Parts: []score.StructureID{p2}, Limits: musicxml.PerformanceLimits{MaxSteps: 1}})
			assert.True(t, form15Local(t, solo).Complete)
			assert.Len(t, form15Local(t, solo).Steps, 1)
		})
	}
}

func TestPerformance15AxisUnionRemainsWhenRoutesConflict(t *testing.T) {
	t.Parallel()
	r, _ := form15Read(t, form15TwoParts(true, true), false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	require.Len(t, d.Parts, 2)
	assert.True(t, d.Parts[0].Complete)
	assert.True(t, d.Parts[1].Complete)
	assert.Len(t, d.Parts[0].Steps, 2)
	assert.Len(t, d.Parts[1].Steps, 4)
	assert.Len(t, d.Parts[1].Notes, 2)
	form15Status(t, d.Agreement, score.ResolutionUnavailable, "form-parts-conflict")
	assert.Nil(t, d.Common)
}

func TestPerformance15EqualLabelsDoNotProveCommonAxis(t *testing.T) {
	t.Parallel()
	f := form15TwoParts(false, false)
	f.parts[1].measures = []xmeasure{form15Bar("same", form15Note("c"))}
	r, _ := form15Read(t, f, false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	require.Len(t, d.Parts, 2)
	for _, p := range d.Parts {
		assert.True(t, p.Complete)
	}
	assert.NotEqual(t, score.ResolutionResolved, d.Agreement.Resolution)
	assert.Nil(t, d.Common)
}

func TestPerformance15ArtificialCutDoesNotDuplicateInternalContext(t *testing.T) {
	t.Parallel()
	f := form15TwoParts(true, false)
	f.parts[1].measures = []xmeasure{meas("same", attributes(divisions("4"), timeSig("2", "4")), form15Note("c"), `<sound tempo="67"/>`, form15Note("d"))}
	r := notationImport(t, f, false)
	part := notationID(t, r.Notation, "P2")
	form, e := r.Notation.Form(part)
	require.NoError(t, e)
	sound := form15Sound(t, form, 67)
	p, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	require.Len(t, d.Parts, 2)
	rows := form15ContextByNode(d.Parts[1].Context, sound.Node)
	require.Len(t, rows, 1)
	assert.Equal(t, d.Parts[1].Steps[0].ID, rows[0].Step, "linear internal cut belongs to incoming step")
	assert.Len(t, d.Parts[1].Notes, 2)
	early, e := p.Context(d.Parts[1].Notes[0].ID)
	require.NoError(t, e)
	assert.Empty(t, form15ContextByNode(early.Encountered, sound.Node))
	late, e := p.Context(d.Parts[1].Notes[1].ID)
	require.NoError(t, e)
	assert.Len(t, form15ContextByNode(late.Encountered, sound.Node), 1)
}

func TestPerformance15ResourceDefaultsHugeTotalAndAtomicChord(t *testing.T) {
	t.Parallel()
	r, f := form15Read(t, form15Repeat(` times="18446744073709551615"`), false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 2}})
	p := form15Local(t, d)
	assert.False(t, p.Complete)
	assert.Len(t, p.Steps, 2)
	assert.Equal(t, "form-resource-limit", p.Order.Reason)
	assert.Equal(t, new(^uint64(0)), p.Decisions[0].Total)
	assert.Equal(t, uint64(100000), d.Limits.MaxVisits)
	assert.Equal(t, uint64(20000), d.Limits.MaxTransitions)
	_, defaulted := form15Performance(t, notationImport(t, form15Repeat(` times="1"`), false).Notation, musicxml.PerformanceOptions{})
	assert.Equal(t, musicxml.PerformanceLimits{MaxSteps: 10000, MaxVisits: 100000, MaxTransitions: 20000}, defaulted.Limits)
	assert.Equal(t, new(^uint64(0)), f.Repeats[1].Times)
	chord := onePart(form15BudgetBar("1", form15BudgetNote("a"), form15BudgetNote("b").withChord()))
	cr, _ := form15Read(t, chord, false, musicxml.WithFallbackMeter(meter.FourFour()))
	_, cd := form15Performance(t, cr.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: 1}})
	q := form15Local(t, cd)
	assert.False(t, q.Complete)
	assert.Nil(t, q.Steps)
	assert.Nil(t, q.Notes)
	assert.Equal(t, "form-resource-limit", q.Order.Reason)
	// The same node presented in both Notes and Conditions consumes one
	// visit; the expected cost is fixed by the two-note fixture.
	_, full := form15Performance(t, cr.Notation, musicxml.PerformanceOptions{})
	qp := form15Local(t, full)
	require.Len(t, qp.Notes, 2)
	// The fixture has exactly two source notes, no time declaration,
	// instrument definition, sound, or form marker. Two is the oracle;
	// the unlimited result cannot lower it by accidentally losing a note.
	require.Equal(t, form15IDs(t, cr.Notation, "a", "b"), []score.StructureID{qp.Notes[0].Note, qp.Notes[1].Note})
	assert.Empty(t, qp.Context)
	cost := uint64(2)
	assert.Equal(t, cost, form15VisitCost(qp))
	_, exact := form15Performance(t, cr.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: cost}})
	assert.True(t, form15Local(t, exact).Complete)
	assert.Len(t, form15Local(t, exact).Notes, 2)
	_, oneLess := form15Performance(t, cr.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: cost - 1}})
	assert.Empty(t, form15Local(t, oneLess).Notes)
}

// form15VisitCost counts emitted note/condition/context nodes only. Tests
// with navigation add visited form markers independently from Form.
func form15VisitCost(p musicxml.PartPerformance) uint64 {
	type visit struct {
		step uint64
		node score.StructureID
	}
	seen := map[visit]bool{}
	for _, v := range p.Notes {
		seen[visit{v.Step, v.Note}] = true
	}
	for _, v := range p.Conditions {
		seen[visit{v.Step, v.Evaluation.Carrier}] = true
	}
	for _, v := range p.Context {
		seen[visit{v.Step, v.Node}] = true
	}
	return uint64(len(seen))
}

func TestPerformance15MarkerOnlyCycleAndTransitionBudget(t *testing.T) {
	t.Parallel()
	r, _ := form15Read(t, onePart(form15Bar("1", `<sound dacapo="yes" time-only="1,2"/>`)), false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 20, MaxTransitions: 20}})
	p := form15Local(t, d)
	assert.False(t, p.Complete)
	assert.Empty(t, p.Notes)
	assert.Equal(t, "form-cycle", p.Order.Reason)
	rr, _ := form15Read(t, form15Repeat(` times="30"`), false)
	_, limited := form15Performance(t, rr.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxTransitions: 1}})
	q := form15Local(t, limited)
	assert.False(t, q.Complete)
	assert.Equal(t, "form-resource-limit", q.Order.Reason)
	assert.Nil(t, q.Duration)
}

func TestPerformance15IncompletePartDoesNotEraseEstablishedLocalRoute(t *testing.T) {
	t.Parallel()
	f := form15TwoParts(true, true)
	for i, s := range f.parts[1].measures[0].content {
		f.parts[1].measures[0].content[i] = strings.ReplaceAll(s, ` times="2"`, ``)
	}
	r := notationImport(t, f, false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	require.Len(t, d.Parts, 2)
	assert.True(t, d.Parts[0].Complete)
	assert.False(t, d.Parts[1].Complete)
	assert.Equal(t, "form-count-unavailable", d.Parts[1].Order.Reason)
	form15Status(t, d.Agreement, score.ResolutionUnavailable, "form-parts-unavailable")
	assert.Nil(t, d.Common)
	assert.Len(t, d.Parts[0].Notes, 2)
}
