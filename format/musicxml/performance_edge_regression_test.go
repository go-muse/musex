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

func TestPerformance15InvalidRepeatTokensWithoutARegionCannotBecomeNext(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"direction", "after-jump"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			doc := decodeText(t, onePart(form15Bar("1", form15Forward(), form15Note("a"))).partwise())
			pw, ok := mx.AsScorePartwise(doc)
			require.True(t, ok)
			var marker *mx.Repeat
			for _, el := range pw.Part[0].Measure[0].Content {
				if el.Barline != nil {
					marker = el.Barline.Repeat
					break
				}
			}
			require.NotNil(t, marker)
			if kind == "direction" {
				marker.Direction = mx.BackwardForward("sideways")
			} else {
				marker.AfterJump = new(mx.YesNo("perhaps"))
			}
			r, e := musicxml.Import(doc)
			require.NoError(t, e)
			form, e := r.Notation.Form(notationID(t, r.Notation, "P1"))
			require.NoError(t, e)
			require.Len(t, form.Repeats, 1)
			form15Status(t, form.Repeats[0].Reading, score.ResolutionUnavailable, "form-command-invalid")
			if kind == "direction" {
				assert.Equal(t, "sideways", form.Repeats[0].Direction)
			} else {
				assert.Equal(t, new("perhaps"), form.Repeats[0].AfterJump)
			}
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			p := form15Local(t, d)
			assert.False(t, p.Complete)
			form15Status(t, p.Order, score.ResolutionUnavailable, "form-command-invalid")
		})
	}
}

func TestPerformance15TerminalGraceHasOwnVisitWithoutRepeatingExitCarrier(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Note("body"), `<sound tempo="79"/>`, form15Note("terminal").asGrace(`<grace/>`)))
	r, form := form15Read(t, f, false)
	sound := form15Sound(t, form, 79)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	require.True(t, p.Complete)
	form15Route(t, r.Notation, p, "body", "terminal")
	require.Len(t, p.Steps, 2)
	terminal := p.Steps[1]
	assert.Equal(t, terminal.From, terminal.To)
	assert.NotEqual(t, p.Notes[0].Step, p.Notes[1].Step)
	assert.Equal(t, terminal.ID, p.Notes[1].Step)
	form15Fraction(t, p.Notes[1].Start, 1, 4)
	source, ok, e := r.Notation.Note(p.Notes[1].Note)
	require.NoError(t, e)
	require.True(t, ok)
	if !source.Time.Length.IsValid() {
		assert.Nil(t, p.Notes[1].End, "unknown grace duration cannot become an invented zero-duration sound")
	}
	rows := form15ContextByNode(p.Context, sound.Node)
	require.Len(t, rows, 1)
	assert.Equal(t, p.Steps[0].ID, rows[0].Step)
	visits := 0
	for _, c := range p.Conditions {
		if c.Evaluation.Carrier == sound.Node {
			visits++
			assert.Equal(t, p.Steps[0].ID, c.Step)
		}
	}
	assert.Equal(t, 1, visits)
}

func TestPerformance15AmbiguousTargetRelatedKeepsAllThreeCandidates(t *testing.T) {
	t.Parallel()
	var bars []xmeasure
	for i := 1; i <= 3; i++ {
		bars = append(bars, form15Bar(fmt.Sprint(i), `<sound segno="A"/>`, form15Note(fmt.Sprintf("n%d", i))))
	}
	bars = append(bars, form15Bar("4", `<sound segno="B"/>`, form15Note("n4"), `<sound dalsegno="A"/>`))
	r, form := form15Read(t, onePart(bars...), false)
	var candidates []score.StructureID
	var other score.StructureID
	for _, nav := range form.Navigation {
		if nav.Kind == "segno" && nav.Value != nil {
			if *nav.Value == "A" {
				candidates = append(candidates, nav.Node)
			} else {
				other = nav.Node
			}
		}
	}
	require.Len(t, candidates, 3)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	assert.False(t, p.Complete)
	form15Status(t, p.Order, score.ResolutionUnavailable, "form-target-ambiguous")
	for _, id := range candidates {
		assert.Contains(t, p.Order.Related, id)
	}
	assert.NotContains(t, p.Order.Related, other)
}

func TestPerformance15CallerPointStartJoinsAllPartCutsBeforeBudgets(t *testing.T) {
	t.Parallel()
	f := xdoc{parts: []xpart{{id: "P1", measures: []xmeasure{meas("same", attributes(divisions("4"), timeSig("2", "4")), form15Note("a"), form15Note("b"), form15Backward(` times="2"`))}}, {id: "P2", measures: []xmeasure{meas("same", attributes(divisions("4"), timeSig("2", "4")), c4("8", "half").withAttrs(` id="c"`))}}}}
	r := notationImport(t, f, false)
	part1, part2 := notationID(t, r.Notation, "P1"), notationID(t, r.Notation, "P2")
	form, e := r.Notation.Form(part1)
	require.NoError(t, e)
	require.Len(t, form.Repeats, 1)
	opts := musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: form.Repeats[0].Node, Start: &musicxml.FormBoundary{Measure: form.Measures[0].Node, Edge: "point", Offset: new(fraction.MustNew(1, 4))}}}}
	_, d := form15Performance(t, r.Notation, opts)
	require.Len(t, d.Parts, 2)
	assert.Equal(t, part1, d.Parts[0].Part)
	assert.Equal(t, part2, d.Parts[1].Part)
	assert.True(t, d.Parts[0].Complete)
	assert.True(t, d.Parts[1].Complete)
	form15Route(t, r.Notation, d.Parts[0], "a", "b", "b")
	require.Len(t, d.Parts[0].Steps, 3)
	require.Len(t, d.Parts[1].Steps, 2)
	require.Len(t, d.Parts[1].Notes, 1)
	form15Fraction(t, d.Parts[1].Notes[0].End, 1, 2)
	opts.Limits = musicxml.PerformanceLimits{MaxSteps: 4}
	_, limited := form15Performance(t, r.Notation, opts)
	require.Len(t, limited.Parts, 2)
	assert.True(t, limited.Parts[0].Complete)
	assert.False(t, limited.Parts[1].Complete)
	require.Len(t, limited.Parts[1].Steps, 1)
	assert.Len(t, limited.Parts[1].Notes, 1)
	assert.Equal(t, "form-resource-limit", limited.Parts[1].Order.Reason)
	assert.Nil(t, limited.Common)
}

func TestPerformance15EmptyImplicitMeasureKeepsNominalLengthAndRightPhase(t *testing.T) {
	t.Parallel()
	f := onePart(form15Measure("1", attributes(divisions("4"), timeSig("4", "4")), form15Forward(), `<sound tempo="73"><offset>16</offset></sound>`, form15Backward(` times="3"`)).implicit())
	r, form := form15Read(t, f, false)
	require.Len(t, form.Measures, 1)
	// The accepted import grid substitutes nominal duration for an empty
	// implicit measure (§P-12); it is not a known-zero-length source measure.
	form15Fraction(t, form.Measures[0].Length, 1, 1)
	require.Len(t, form.Repeats, 2)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 3}})
	p := form15Local(t, d)
	require.True(t, p.Complete)
	require.Len(t, p.Steps, 3)
	assert.Empty(t, p.Notes)
	form15Fraction(t, p.Duration, 3, 1)
	// The right-phase sound is reached on every pass even with no note.
	sound := form15Sound(t, form, 73)
	rows := form15ContextByNode(p.Context, sound.Node)
	require.Len(t, rows, 3)
	for i, s := range p.Steps {
		assert.Equal(t, s.ID, rows[i].Step)
		require.NotNil(t, rows[i].Condition)
		assert.Equal(t, new(uint64(i+1)), rows[i].Condition.Pass)
		if i < 2 {
			assert.Contains(t, s.Via, form.Repeats[1].Node)
		}
		require.NotEmpty(t, s.Passes)
		assert.Equal(t, uint64(i+1), s.Passes[0].Pass)
	}
}

func TestPerformance15CallerPointExitJoinsOtherPartBeforeItsBudget(t *testing.T) {
	t.Parallel()
	regular := []xmeasure{form15Bar("1", form15Note("u")), form15Bar("2", form15Note("v")), form15Measure("3", attributes(divisions("4"), timeSig("2", "4")), c4("8", "half").withAttrs(` id="w"`))}
	repeated := []xmeasure{form15Bar("1", form15Forward(), form15Note("a")), form15Bar("2", `<barline location="left"><ending number="1" type="start"/></barline>`, form15Note("b"), `<barline location="right"><ending number="1" type="stop"/><repeat direction="backward"/></barline>`), form15Measure("3", attributes(divisions("4"), timeSig("2", "4")), `<barline location="left"><ending number="2" type="start"/></barline>`, form15Note("c"), `<sound tempo="87" time-only="2"/>`, form15Note("after"))}
	r := notationImport(t, xdoc{parts: []xpart{{id: "P1", measures: regular}, {id: "P2", measures: repeated}}}, false)
	part2 := notationID(t, r.Notation, "P2")
	form, e := r.Notation.Form(part2)
	require.NoError(t, e)
	require.Len(t, form.Repeats, 2)
	opts := musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: form.Repeats[1].Node, Total: new(uint64(2)), Exit: &musicxml.FormBoundary{Measure: form.Measures[2].Node, Edge: "point", Offset: new(fraction.MustNew(1, 4))}}}}
	_, d := form15Performance(t, r.Notation, opts)
	require.Len(t, d.Parts, 2)
	require.True(t, d.Parts[0].Complete)
	require.True(t, d.Parts[1].Complete, "caller Exit must resolve the existing final alternative: %+v", d.Parts[1].Order)
	require.Len(t, d.Parts[0].Steps, 4)
	require.Len(t, d.Parts[0].Notes, 3)
	form15Route(t, r.Notation, d.Parts[1], "a", "b", "a", "c", "after")
	assert.Equal(t, "parameter", d.Parts[1].Decisions[0].ExitBasis)
	last := d.Parts[1].Notes[len(d.Parts[1].Notes)-1]
	form15Fraction(t, last.Start, 1, 1)
	assert.Nil(t, last.Condition.Pass, "continuation after caller Exit is outside the repeat")
	exitCarrier := form15Sound(t, form, 87)
	rows := form15ContextByNode(d.Parts[1].Context, exitCarrier.Node)
	require.Len(t, rows, 1)
	assert.Equal(t, d.Parts[1].Notes[3].Step, rows[0].Step, "exit carrier belongs to the incoming final-alternative step")
	require.NotNil(t, rows[0].Condition)
	assert.Equal(t, new(uint64(2)), rows[0].Condition.Pass)
	assert.Equal(t, new(true), rows[0].Condition.Active)
	assert.NotEqual(t, rows[0].Step, last.Step)

	opts.Limits = musicxml.PerformanceLimits{MaxSteps: 3}
	_, limited := form15Performance(t, r.Notation, opts)
	require.Len(t, limited.Parts, 2)
	assert.False(t, limited.Parts[0].Complete)
	require.Len(t, limited.Parts[0].Steps, 3)
	assert.Len(t, limited.Parts[0].Notes, 3)
	assert.Empty(t, limited.Parts[1].Steps)
	assert.Equal(t, "form-resource-limit", limited.Parts[0].Order.Reason)
	assert.Equal(t, "form-resource-limit", limited.Parts[1].Order.Reason)
}
