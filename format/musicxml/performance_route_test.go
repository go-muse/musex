package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance15SimpleRepeatExactPasses(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		for _, total := range []uint64{1, 3} {
			t.Run(fmt.Sprint(tw, total), func(t *testing.T) {
				t.Parallel()
				r, f := form15Read(t, form15Repeat(fmt.Sprintf(` times="%d"`, total)), tw)
				_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				p := form15Local(t, d)
				require.True(t, p.Complete)
				form15Status(t, p.Order, score.ResolutionResolved, "")
				form15Status(t, p.Timing, score.ResolutionResolved, "")
				form15Fraction(t, p.Duration, int(total)*3, 4)
				var names []string
				for range total {
					names = append(names, "a", "b", "c")
				}
				form15Route(t, r.Notation, p, names...)
				require.Len(t, p.Decisions, 1)
				dec := p.Decisions[0]
				assert.Equal(t, new(total), dec.Total)
				assert.Equal(t, "source", dec.TotalBasis)
				assert.Equal(t, "source", dec.StartBasis)
				assert.Equal(t, "source", dec.ExitBasis)
				assert.Nil(t, dec.Input)
				for i, v := range p.Notes {
					form15Fraction(t, v.Start, i, 4)
					form15Fraction(t, v.End, i+1, 4)
					assert.Equal(t, new(uint64(i/3+1)), v.Condition.Pass)
					assert.Equal(t, f.Repeats[1].Node, v.Condition.Scope)
					assert.Equal(t, "repeat", v.Condition.Basis)
					assert.Equal(t, new(true), v.Condition.Active)
				}
				source, e := r.Notation.Notes(score.StructureScope{Part: f.Part})
				require.NoError(t, e)
				assert.Len(t, source, 3, "source material is not unfolded")
			})
		}
	}
}

func TestPerformance15CountProvenanceAndConflict(t *testing.T) {
	t.Parallel()
	for _, attrs := range []string{"", ` times="0"`, ` times="3"`} {
		t.Run(attrs, func(t *testing.T) {
			t.Parallel()
			r, f := form15Read(t, form15Repeat(attrs), false)
			back := f.Repeats[1].Node
			if attrs != ` times="3"` {
				_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				p := form15Local(t, d)
				assert.False(t, p.Complete)
				form15Status(t, p.Order, score.ResolutionUnavailable, "form-count-unavailable")
				assert.Nil(t, p.Decisions[0].Total)
			}
			opts := musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: back, Total: new(uint64(3))}}}
			_, d := form15Performance(t, r.Notation, opts)
			p := form15Local(t, d)
			assert.True(t, p.Complete)
			form15Route(t, r.Notation, p, "a", "b", "c", "a", "b", "c", "a", "b", "c")
			assert.Equal(t, new(0), p.Decisions[0].Input)
			assert.Equal(t, opts.Repeats, d.Inputs)
			basis := "parameter"
			if attrs == ` times="3"` {
				basis = "source"
			}
			assert.Equal(t, basis, p.Decisions[0].TotalBasis)
			after, e := r.Notation.Form(f.Part)
			require.NoError(t, e)
			assert.Equal(t, f, after)
			if attrs == ` times="3"` {
				opts.Repeats[0].Total = new(uint64(2))
				_, bad := form15Performance(t, r.Notation, opts)
				q := form15Local(t, bad)
				assert.False(t, q.Complete)
				form15Status(t, q.Decisions[0].Reading, score.ResolutionUnavailable, "form-input-conflict")
				assert.Equal(t, new(uint64(3)), q.Decisions[0].Total)
			}
		})
	}
}

func TestPerformance15CallerSuppliesMissingStart(t *testing.T) {
	t.Parallel()
	r, f := form15Read(t, onePart(form15Bar("1", form15Note("a")), form15Bar("2", form15Note("b"), form15Backward(` times="2"`))), false)
	_, missing := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	assert.False(t, form15Local(t, missing).Complete)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: f.Repeats[0].Node, Start: &musicxml.FormBoundary{Measure: f.Measures[0].Node, Edge: "start"}}}})
	p := form15Local(t, d)
	assert.True(t, p.Complete)
	form15Route(t, r.Notation, p, "a", "b", "a", "b")
	assert.Equal(t, "parameter", p.Decisions[0].StartBasis)
}

func TestPerformance15EndingsUseCallerCountNotIgnoredTimes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		first, final string
		total        uint64
		route        []string
	}{
		{"1", "2", 2, []string{"n1", "n2", "n3", "n4", "n1", "n2", "n3", "n5"}},
		{"1,2", "3", 3, []string{"n1", "n2", "n3", "n4", "n1", "n2", "n3", "n4", "n1", "n2", "n3", "n5"}},
		{"2,1,1", "3", 3, []string{"n1", "n2", "n3", "n4", "n1", "n2", "n3", "n4", "n1", "n2", "n3", "n5"}},
	} {
		t.Run(tc.first, func(t *testing.T) {
			t.Parallel()
			r, f := form15Read(t, form15Ending(tc.first, tc.final), false)
			require.Len(t, f.Endings, 4)
			assert.Equal(t, "First text", f.Endings[0].Text)
			assert.Equal(t, "99", f.Endings[1].Number)
			assert.Equal(t, "End text", f.Endings[1].Text)
			assert.Equal(t, "discontinue", f.Endings[3].Type)
			assert.Equal(t, "Open text", f.Endings[3].Text)
			require.Len(t, f.Repeats, 2)
			assert.Equal(t, new(uint64(9)), f.Repeats[1].Times)
			assert.Equal(t, new("yes"), f.Repeats[1].AfterJump)
			assert.Equal(t, []score.StructureID{f.Endings[0].Node}, f.Repeats[1].Endings)
			_, missing := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			assert.False(t, form15Local(t, missing).Complete)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: f.Repeats[1].Node, Total: new(tc.total)}}})
			p := form15Local(t, d)
			assert.True(t, p.Complete)
			form15Route(t, r.Notation, p, tc.route...)
			assert.Equal(t, "parameter", p.Decisions[0].TotalBasis)
			form15Fraction(t, p.Duration, len(tc.route), 4)
		})
	}
	for _, number := range []string{"", "18446744073709551616", "1-2"} {
		t.Run("unknown "+number, func(t *testing.T) {
			t.Parallel()
			r, f := form15Read(t, form15Ending(number, "2"), false)
			assert.Nil(t, f.Endings[0].Passes)
			form15Status(t, f.Endings[0].Reading, score.ResolutionUnavailable, "form-ending-number-unavailable")
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: f.Repeats[1].Node, Total: new(uint64(2))}}})
			assert.False(t, form15Local(t, d).Complete)
		})
	}
}

func TestPerformance15DCalFineAndDSalCoda(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		for _, tc := range []struct {
			name    string
			fixture xdoc
			route   []string
		}{
			{"DC", form15DC("yes", `dacapo="yes"`), []string{"n1", "n2", "n3", "n4", "n5", "n6", "n1", "n2", "n3"}},
			{"DS sound", form15DS(`<sound segno="S"/>`), []string{"n1", "n2", "n3", "n4", "n2", "n3", "n5", "n6"}},
			{"DS barline", form15DS(`<barline location="left" segno="S"><segno/></barline>`), []string{"n1", "n2", "n3", "n4", "n2", "n3", "n5", "n6"}},
			{"same target boundary", form15DS(`<barline location="left" segno="S"><segno/></barline><sound segno="S"/>`), []string{"n1", "n2", "n3", "n4", "n2", "n3", "n5", "n6"}},
		} {
			t.Run(fmt.Sprint(tw)+tc.name, func(t *testing.T) {
				t.Parallel()
				r, _ := form15Read(t, tc.fixture, tw)
				_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				p := form15Local(t, d)
				assert.True(t, p.Complete)
				form15Route(t, r.Notation, p, tc.route...)
				form15Fraction(t, p.Duration, len(tc.route), 4)
				for _, s := range p.Steps {
					if s.Transition == "dacapo" || s.Transition == "dalsegno" || s.Transition == "tocoda" || s.Transition == "fine" {
						assert.NotEmpty(t, s.Via)
					}
				}
			})
		}
	}
}

func TestPerformance15NavigationUnavailableReasons(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		fixture xdoc
		reason  string
	}{
		{"visible is not named", form15DS(direction(directionType(`<segno/>`))), "form-target-missing"},
		{"barline without child", form15DS(`<barline location="left" segno="S"/>`), "form-target-missing"},
		{"other label", form15DS(`<sound segno="B"/>`), "form-target-missing"},
		{"two targets", form15DS(`<sound segno="S"/>` + form15Note("extra").String() + `<sound segno="S"/>`), "form-target-ambiguous"},
		{"invalid DC", form15DC("yes", `dacapo="maybe"`), "form-command-invalid"},
		{"invalid fine", form15DC("later", `dacapo="yes"`), "form-command-invalid"},
		{"cycle", form15DC("", `dacapo="yes" time-only="1,2"`), "form-cycle"},
		{"same phase competing", onePart(form15Bar("1", form15Note("a"), `<sound dacapo="yes"/><sound dacapo="yes"/>`)), "form-command-conflict"},
		{"same node competing fields", onePart(form15Bar("1", form15Note("a"), `<sound dacapo="yes" fine="yes" time-only="1"/>`)), "form-command-conflict"},
		{"unknown jump predicate", onePart(form15Bar("1", form15Note("a"), `<sound dacapo="yes" time-only=""/>`)), "form-condition-invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := form15Read(t, tc.fixture, false)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 40}})
			p := form15Local(t, d)
			assert.False(t, p.Complete)
			form15Status(t, p.Order, score.ResolutionUnavailable, tc.reason)
			assert.Nil(t, p.Duration)
		})
	}
}

func TestPerformance15NestedAndSequentialRepeats(t *testing.T) {
	t.Parallel()
	t.Run("nested is preserved", func(t *testing.T) {
		t.Parallel()
		r, f := form15Read(t, onePart(form15Bar("1", form15Forward(), form15Note("a")), form15Bar("2", form15Forward(), form15Note("b")), form15Bar("3", form15Note("c"), form15Backward(` times="2"`)), form15Bar("4", form15Note("d"), form15Backward(` times="2"`))), false)
		assert.Len(t, f.Repeats, 4)
		_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
		p := form15Local(t, d)
		assert.False(t, p.Complete)
		assert.Equal(t, "form-repeat-complex", p.Order.Reason)
	})
	t.Run("sequential passes reset", func(t *testing.T) {
		t.Parallel()
		r, _ := form15Read(t, onePart(form15Bar("1", form15Forward(), form15Note("a"), form15Backward(` times="2"`)), form15Bar("2", form15Forward(), form15Note("b"), form15Backward(` times="3"`))), false)
		_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
		p := form15Local(t, d)
		require.True(t, p.Complete)
		form15Route(t, r.Notation, p, "a", "a", "b", "b", "b")
		var passes []uint64
		for _, v := range p.Notes {
			require.NotNil(t, v.Condition.Pass)
			passes = append(passes, *v.Condition.Pass)
		}
		assert.Equal(t, []uint64{1, 2, 1, 2, 3}, passes)
	})
	t.Run("unknown after jump", func(t *testing.T) {
		t.Parallel()
		f := form15Repeat(` times="2"`)
		f.parts[0].measures = append(f.parts[0].measures, form15Bar("4", form15Note("d"), `<sound dacapo="yes"/>`))
		r, _ := form15Read(t, f, false)
		_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
		p := form15Local(t, d)
		assert.False(t, p.Complete)
		assert.Equal(t, "form-after-jump-unavailable", p.Order.Reason)
	})
}

func TestPerformance15InvalidOptionsAndQueries(t *testing.T) {
	t.Parallel()
	r, f := form15Read(t, form15Repeat(` times="3"`), false)
	back := f.Repeats[1].Node
	m := f.Measures[0].Node
	for _, tc := range []struct {
		name, field string
		opts        musicxml.PerformanceOptions
	}{
		{"unknown part", "parts", musicxml.PerformanceOptions{Parts: []score.StructureID{^score.StructureID(0)}}},
		{"wrong kind", "parts", musicxml.PerformanceOptions{Parts: []score.StructureID{m}}},
		{"duplicate part", "parts", musicxml.PerformanceOptions{Parts: []score.StructureID{f.Part, f.Part}}},
		{"empty input", "repeat", musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: back}}}},
		{"forward input", "repeat", musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: f.Repeats[0].Node, Total: new(uint64(2))}}}},
		{"duplicate input", "repeat", musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: back, Total: new(uint64(2))}, {Backward: back, Total: new(uint64(2))}}}},
		{"zero count", "total", musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: back, Total: new(uint64(0))}}}},
		{"bad start edge", "start", musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: back, Start: &musicxml.FormBoundary{Measure: m, Edge: "somewhere"}}}}},
		{"negative point", "start", musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: back, Start: &musicxml.FormBoundary{Measure: m, Edge: "point", Offset: new(fraction.MustNew(-1, 4))}}}}},
		{"point outside", "exit", musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: back, Exit: &musicxml.FormBoundary{Measure: m, Edge: "point", Offset: new(fraction.MustNew(2, 1))}}}}},
		{"reversed boundaries", "exit", musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: back, Start: &musicxml.FormBoundary{Measure: m, Edge: "end"}, Exit: &musicxml.FormBoundary{Measure: m, Edge: "start"}}}}},
		{"excess steps", "limits", musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 100001}}},
		{"excess visits", "limits", musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: 1000001}}},
		{"excess transitions", "limits", musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxTransitions: 200001}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, e := r.Notation.Performance(tc.opts)
			assert.Nil(t, p)
			require.ErrorIs(t, e, musicxml.ErrPerformance)
			var pe *musicxml.PerformanceError
			require.ErrorAs(t, e, &pe)
			require.NotNil(t, pe)
			assert.Equal(t, tc.field, pe.Field)
			assert.Panics(t, func() { r.Notation.MustPerformance(tc.opts) })
		})
	}
	for _, id := range []score.StructureID{0, m, back, ^score.StructureID(0)} {
		_, e := r.Notation.Form(id)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
	}
	_, e := r.Notation.EvaluatePass(notationID(t, r.Notation, "a"), 0)
	assert.ErrorIs(t, e, musicxml.ErrPerformance)
	_, e = r.Notation.EvaluatePass(back, 1)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
	var pe *musicxml.PerformanceError
	assert.NotEmpty(t, pe.Error())
	assert.ErrorIs(t, pe.Unwrap(), musicxml.ErrPerformance)
}
