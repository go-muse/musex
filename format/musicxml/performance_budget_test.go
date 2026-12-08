package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fallback meter supplies the grid without a source time declaration or
// context change. Divisions is not a ContextChange (§36.10's closed table).
// Each note fills that 4/4 grid, so an exit sound does not add an inner cut.
func form15BudgetBar(number string, items ...any) xmeasure {
	return meas(number, append([]any{attributes(divisions("4"))}, items...)...)
}
func form15BudgetNote(id string) xnote { return c4("16", "whole").withAttrs(` id="` + id + `"`) }

// This checks the public rows against an independent fixture oracle. Form
// markers lacking a public visit row are additionally tested by exact cost.
func form15PublicStepNodes(t *testing.T, p musicxml.PartPerformance, want [][]score.StructureID) {
	t.Helper()
	require.Len(t, p.Steps, len(want))
	for i, step := range p.Steps {
		var got []score.StructureID
		seen := map[score.StructureID]bool{}
		add := func(id score.StructureID) {
			if !seen[id] {
				got = append(got, id)
				seen[id] = true
			}
		}
		for _, v := range p.Notes {
			if v.Step == step.ID {
				add(v.Note)
			}
		}
		for _, v := range p.Conditions {
			if v.Step == step.ID {
				add(v.Evaluation.Carrier)
			}
		}
		for _, v := range p.Context {
			if v.Step == step.ID {
				add(v.Node)
			}
		}
		assert.ElementsMatch(t, want[i], got, "public visit nodes of step %d", i+1)
	}
	for _, v := range p.Context {
		assert.NotZero(t, v.Step, "fixture has no initial context group")
	}
}

func TestPerformance15FormMarkersHaveIndependentExactVisitCost(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, sound string
		total       uint64
		active      bool
		nav         int
	}{
		{"repeat exit carriers", `<sound tempo="91"/>`, 2, true, 0},
		{"one inactive node with four navigation attributes", `<sound tempo="91" segno="S" coda="C" dacapo="no" fine="yes" time-only="2"/>`, 1, false, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := onePart(form15BudgetBar("1", form15Forward(), form15BudgetNote("a"), tc.sound, form15Backward(` times="`+fmt.Sprint(tc.total)+`"`)))
			r, form := form15Read(t, f, false, musicxml.WithFallbackMeter(meter.FourFour()))
			require.Len(t, form.Carriers, 3)
			require.Len(t, form.Repeats, 2)
			require.Len(t, form.Navigation, tc.nav)
			left, sound, right := form.Carriers[0].Node, form.Carriers[1].Node, form.Carriers[2].Node
			sourceData, e := notationStructure(t, r.Notation).Data()
			require.NoError(t, e)
			require.Len(t, sourceData.Context, 1)
			assert.Equal(t, sound, sourceData.Context[0].Node)
			assert.Equal(t, "sound", sourceData.Context[0].Key)
			note := notationID(t, r.Notation, "a")
			forward, backward := form.Repeats[0].Node, form.Repeats[1].Node
			// Exactly these six distinct Nodes are reached on EACH Step. A parent
			// barline and repeat child are distinct; every sound representation and
			// all four inactive navigation attributes share the one sound Node.
			reached := []score.StructureID{left, forward, note, sound, right, backward}
			assert.Len(t, unique15(reached), 6)
			assert.NotEqual(t, left, forward)
			assert.NotEqual(t, right, backward)
			for _, nav := range form.Navigation {
				assert.Equal(t, sound, nav.Node)
			}
			cost := uint64(6) * tc.total
			_, exact := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: cost}})
			p := form15Local(t, exact)
			require.True(t, p.Complete)
			require.Len(t, p.Notes, int(tc.total))
			var visible [][]score.StructureID
			for range tc.total {
				visible = append(visible, []score.StructureID{note, sound})
			}
			form15PublicStepNodes(t, p, visible)
			rows := form15ContextByNode(p.Context, sound)
			require.Len(t, rows, int(tc.total))
			for i, row := range rows {
				require.NotNil(t, row.Condition)
				assert.Equal(t, new(uint64(i+1)), row.Condition.Pass)
				assert.Equal(t, new(tc.active), row.Condition.Active)
			}
			_, less := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: cost - 1}})
			q := form15Local(t, less)
			assert.False(t, q.Complete)
			assert.Equal(t, "form-resource-limit", q.Order.Reason)
			require.Len(t, q.Steps, int(tc.total-1))
			assert.Len(t, q.Notes, int(tc.total-1))
			assert.Len(t, form15ContextByNode(q.Context, sound), int(tc.total-1))
			form15PublicStepNodes(t, q, visible[:tc.total-1])
		})
	}
}

func unique15(ids []score.StructureID) map[score.StructureID]bool {
	out := map[score.StructureID]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func TestPerformance15VisitBudgetExcludesBypassedLeftAndReferencedTarget(t *testing.T) {
	t.Parallel()
	f := onePart(form15BudgetBar("1", `<sound segno="S"/>`, form15BudgetNote("a")), form15BudgetBar("2", form15BudgetNote("b"), `<sound dalsegno="S"/>`), form15BudgetBar("3", `<barline location="left" coda="C"><coda/></barline>`, form15BudgetNote("unreached")))
	r, form := form15Read(t, f, false, musicxml.WithFallbackMeter(meter.FourFour()))
	require.Len(t, form.Navigation, 4)
	require.Len(t, form.Carriers, 3)
	var bypassed []score.StructureID
	for _, nav := range form.Navigation {
		if nav.Kind == "visible-coda" || nav.Kind == "coda" {
			bypassed = append(bypassed, nav.Node)
		}
	}
	require.Len(t, unique15(bypassed), 2, "unreached left barline and its visible child are distinct")
	var target, command score.StructureID
	for _, nav := range form.Navigation {
		if nav.Kind == "segno" {
			target = nav.Node
		}
		if nav.Kind == "dalsegno" {
			command = nav.Node
		}
	}
	require.NotZero(t, target)
	require.NotZero(t, command)
	a, b := notationID(t, r.Notation, "a"), notationID(t, r.Notation, "b")
	// Step 1 reaches {target sound, a}; Step 2 reaches {b, command sound}.
	// The D.S. target is only referenced on Step 2; its NEW visit belongs
	// to the next landing Step. The following measure's left barline/coda
	// is bypassed by D.S. Both are outside this explicit four-Node budget.
	reached := [][]score.StructureID{{target, a}, {b, command}}
	assert.Len(t, unique15(append(append([]score.StructureID(nil), reached[0]...), reached[1]...)), 4)
	for _, budget := range []uint64{4, 3} {
		t.Run(fmt.Sprint(budget), func(t *testing.T) {
			t.Parallel()
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 2, MaxVisits: budget}})
			p := form15Local(t, d)
			assert.False(t, p.Complete)
			assert.Equal(t, "form-resource-limit", p.Order.Reason)
			count := 1
			if budget == 4 {
				count = 2
			}
			form15PublicStepNodes(t, p, reached[:count])
			require.Len(t, p.Notes, count)
			assert.Len(t, form15ContextByNode(p.Context, target), 1, "reference must not create another target visit before landing")
			assert.Len(t, form15ContextByNode(p.Context, command), count-1)
			for _, id := range bypassed {
				assert.Empty(t, form15ContextByNode(p.Context, id))
				for _, v := range p.Conditions {
					assert.NotEqual(t, id, v.Evaluation.Carrier)
				}
			}
			for _, v := range p.Notes {
				assert.NotEqual(t, notationID(t, r.Notation, "unreached"), v.Note)
			}
		})
	}
}
