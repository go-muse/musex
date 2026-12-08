package musicxml

import (
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

// cuts are finalized before any part consumes the shared calculation budget.
func performanceAxes(n *Notation, forms []FormData, inputs []RepeatInput) map[score.StructureID][][]FormBoundary {
	out := make(map[score.StructureID][][]FormBoundary)
	axes := make(map[score.StructureID]formAxis, len(forms))
	inferred := performanceInferred(n)
	aligned := true
	for i, f := range forms {
		if i > 0 && len(f.Measures) != len(forms[0].Measures) {
			aligned = false
		}
		for j, m := range f.Measures {
			if m.Length == nil {
				aligned = false
			}
			if i > 0 && j < len(forms[0].Measures) && (forms[0].Measures[j].Length == nil || m.Length == nil || !m.Length.Equal(*forms[0].Measures[j].Length)) {
				aligned = false
			}
			if inferred[m.Node] {
				aligned = false
			}
		}
		cuts := make([][]FormBoundary, len(f.Measures))
		a := newFormAxis(f)
		axes[f.Part] = a
		for j, m := range f.Measures {
			cuts[j] = []FormBoundary{{Measure: m.Node, Edge: "start"}, {Measure: m.Node, Edge: "end"}}
		}
		add := func(p FormPosition) {
			if p.Boundary == nil {
				return
			}
			i := a.measures[p.Boundary.Measure]
			cuts[i] = append(cuts[i], *p.Boundary)
		}
		for _, v := range f.Repeats {
			add(v.Position)
		}
		for _, v := range f.Endings {
			add(v.Position)
		}
		for _, v := range f.Navigation {
			add(v.Position)
		}
		for _, in := range inputs {
			for _, b := range []*FormBoundary{in.Start, in.Exit} {
				if b != nil {
					if i, ok := a.measures[b.Measure]; ok {
						cuts[i] = append(cuts[i], *b)
					}
				}
			}
		}
		out[f.Part] = cuts
	}
	if aligned && len(forms) > 1 {
		for mi := range forms[0].Measures {
			var offsets []fraction.Fraction
			for _, f := range forms {
				a := axes[f.Part]
				for _, b := range out[f.Part][mi] {
					if o := a.offset(b); o != nil {
						offsets = append(offsets, *o)
					}
				}
			}
			slices.SortFunc(offsets, func(a, b fraction.Fraction) int { return a.Compare(b) })
			offsets = slices.CompactFunc(offsets, func(a, b fraction.Fraction) bool { return a.Equal(b) })
			for _, f := range forms {
				for _, o := range offsets {
					out[f.Part][mi] = append(out[f.Part][mi], FormBoundary{Measure: f.Measures[mi].Node, Edge: "point", Offset: new(o)})
				}
			}
		}
	}
	for _, f := range forms {
		a := axes[f.Part]
		for i, cuts := range out[f.Part] {
			slices.SortStableFunc(cuts, a.compare)
			out[f.Part][i] = slices.CompactFunc(cuts, func(x, y FormBoundary) bool { return a.compare(x, y) == 0 })
		}
	}
	return out
}
func (st *performanceState) agreement(forms []FormData) {
	data := &st.data
	axes := make([]formAxis, len(forms))
	for i, f := range forms {
		axes[i] = newFormAxis(f)
	}
	inferred := performanceInferred(st.notation)
	if len(data.Parts) == 0 {
		return
	}
	unavailable := func() { data.Agreement = formUnavailable("form-parts-unavailable"); data.Common = nil }
	for i, p := range data.Parts {
		if !p.Complete {
			unavailable()
			return
		}
		if i > 0 && len(forms[i].Measures) != len(forms[0].Measures) {
			unavailable()
			return
		}
		for j, m := range forms[i].Measures {
			if m.Length == nil {
				unavailable()
				return
			}
			if inferred[m.Node] {
				unavailable()
				return
			}
			if i > 0 && (forms[0].Measures[j].Length == nil || !m.Length.Equal(*forms[0].Measures[j].Length)) {
				unavailable()
				return
			}
		}
	}
	first := data.Parts[0]
	for _, p := range data.Parts[1:] {
		if len(p.Steps) != len(first.Steps) {
			data.Agreement = formUnavailable("form-parts-conflict")
			return
		}
	}
	sameBoundary := func(x, y FormBoundary, fi int) bool {
		a, z := axes[0], axes[fi]
		if a.measures[x.Measure] != z.measures[y.Measure] {
			return false
		}
		u, v := a.offset(x), z.offset(y)
		return u != nil && v != nil && u.Equal(*v)
	}
	for i, s := range first.Steps {
		row := CommonStep{Steps: []uint64{s.ID}}
		for pi, p := range data.Parts[1:] {
			z := p.Steps[i]
			if !sameBoundary(s.From, z.From, pi+1) || !sameBoundary(s.To, z.To, pi+1) || s.Transition != z.Transition || len(s.Passes) != len(z.Passes) {
				data.Agreement = formUnavailable("form-parts-conflict")
				data.Common = nil
				return
			}
			for j, v := range s.Passes {
				if v.Kind != z.Passes[j].Kind || v.Pass != z.Passes[j].Pass {
					data.Agreement = formUnavailable("form-parts-conflict")
					data.Common = nil
					return
				}
			}
			row.Steps = append(row.Steps, z.ID)
		}
		data.Common = append(data.Common, row)
	}
}

func performanceInferred(n *Notation) map[score.StructureID]bool {
	out := make(map[score.StructureID]bool)
	for _, m := range n.state.measures {
		if m.Inferred {
			out[m.Node] = true
		}
	}
	return out
}
