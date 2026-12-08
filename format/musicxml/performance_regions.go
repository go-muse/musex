package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

type performanceEnding struct {
	start, stop EndingMark
	backward    score.StructureID
}
type performanceRegion struct {
	decision     RepeatDecision
	backward     RepeatMark
	members      []score.StructureID
	alternatives []performanceEnding
	complex      bool
}
type performanceJump struct {
	command NavigationMark
	target  *FormBoundary
	status  FormStatus
}

func formPositionEqual(a formAxis, x, y *FormBoundary) bool {
	return x != nil && y != nil && a.compare(*x, *y) == 0
}
func formEndings(f FormData) []performanceEnding {
	var out []performanceEnding
	var open []EndingMark
	a := newFormAxis(f)
	for _, v := range f.Endings {
		if v.Type == "start" {
			open = append(open, v)
			continue
		}
		if v.Type != "stop" && v.Type != "discontinue" {
			continue
		}
		if len(open) == 1 && v.Position.Boundary != nil && open[0].Position.Boundary != nil {
			e := performanceEnding{start: open[0], stop: v}
			for _, r := range f.Repeats {
				if r.Direction == "backward" && formPositionEqual(a, r.Position.Boundary, v.Position.Boundary) {
					e.backward = r.Node
				}
			}
			out = append(out, e)
		}
		open = nil
	}
	if len(open) == 1 && open[0].Position.Boundary != nil {
		// The final authored predicate exists; its missing stop may be supplied by
		// the caller, without synthesizing another alternative or a source node.
		out = append(out, performanceEnding{start: open[0]})
	}
	return out
}
func performanceRegions(f FormData) []performanceRegion {
	a := newFormAxis(f)
	endings := formEndings(f)
	used := make(map[score.StructureID]bool)
	var forwards []RepeatMark
	var out []performanceRegion
	repeats := slices.Clone(f.Repeats)
	conditions := make(map[score.StructureID]PassCondition)
	for _, c := range f.Conditions {
		conditions[c.Node] = c
	}
	for _, nav := range f.Navigation {
		if nav.Kind == "forward-repeat" && nav.Value != nil && *nav.Value == "yes" && conditions[nav.Node].Raw == nil {
			repeats = append(repeats, RepeatMark{Node: nav.Node, Direction: "forward", Position: nav.Position, Reading: formResolved()})
		}
	}
	slices.SortStableFunc(repeats, func(x, y RepeatMark) int {
		if x.Position.Boundary == nil || y.Position.Boundary == nil {
			return 0
		}
		return a.compare(*x.Position.Boundary, *y.Position.Boundary)
	})
	for _, r := range repeats {
		if r.Direction == "forward" {
			forwards = append(forwards, r)
			continue
		}
		if r.Direction != "backward" || used[r.Node] {
			continue
		}
		v := performanceRegion{backward: r, decision: RepeatDecision{Backward: r.Node, StartBasis: "unavailable", ExitBasis: "source", TotalBasis: "unavailable", Exit: r.Position.Boundary, Reading: formResolved()}}
		if len(forwards) == 1 {
			v.decision.Start = forwards[0].Position.Boundary
			v.decision.StartBasis = "source"
		}
		if len(forwards) > 1 {
			v.complex = true
		}
		for i, e := range endings {
			if e.backward != r.Node {
				continue
			}
			v.alternatives = append(v.alternatives, e)
			for j := i + 1; j < len(endings); j++ {
				prev := v.alternatives[len(v.alternatives)-1]
				if !formPositionEqual(a, prev.stop.Position.Boundary, endings[j].start.Position.Boundary) {
					break
				}
				v.alternatives = append(v.alternatives, endings[j])
				if endings[j].backward != 0 {
					used[endings[j].backward] = true
					v.members = append(v.members, endings[j].backward)
				} else {
					v.decision.Exit = endings[j].stop.Position.Boundary
					break
				}
			}
			if v.alternatives[len(v.alternatives)-1].backward != 0 || v.decision.Exit == nil {
				v.decision.Exit = nil
				v.decision.ExitBasis = "unavailable"
			}
			break
		}
		if len(r.Endings) == 0 && r.Times != nil && *r.Times > 0 {
			v.decision.Total = r.Times
			v.decision.TotalBasis = "source"
		}
		if r.Reading.Resolution != score.ResolutionResolved {
			v.decision.Reading = r.Reading
		}
		if v.complex {
			v.decision.Reading = formUnavailable("form-repeat-complex", r.Node)
		}
		out = append(out, v)
		forwards = nil
	}
	markRegionOverlaps(a, out)
	return out
}
func finishDecision(a formAxis, r *performanceRegion, input *RepeatInput, index int) {
	d := &r.decision
	if input != nil {
		d.Input = new(index)
		for _, pair := range []struct {
			source **FormBoundary
			value  *FormBoundary
			basis  *string
		}{{&d.Start, input.Start, &d.StartBasis}, {&d.Exit, input.Exit, &d.ExitBasis}} {
			if pair.value == nil {
				continue
			}
			if *pair.source == nil {
				*pair.source = pair.value
				*pair.basis = "parameter"
			} else if a.compare(**pair.source, *pair.value) != 0 {
				d.Reading = formUnavailable("form-input-conflict", d.Backward)
			}
		}
		if input.Total != nil {
			if d.Total == nil {
				d.Total = input.Total
				d.TotalBasis = "parameter"
			} else if *d.Total != *input.Total {
				d.Reading = formUnavailable("form-input-conflict", d.Backward)
			}
		}
	}
	if d.Reading.Resolution != score.ResolutionResolved {
		return
	}
	if d.Total == nil {
		d.Reading = formUnavailable("form-count-unavailable", d.Backward)
		return
	}
	if d.Start == nil || d.Exit == nil || a.compare(*d.Start, *d.Exit) >= 0 {
		d.Reading = formStatus(score.ResolutionMissing, "form-repeat-complex", d.Backward)
		return
	}
	if len(r.alternatives) > 0 {
		last := &r.alternatives[len(r.alternatives)-1]
		if last.stop.Position.Boundary == nil && last.backward == 0 && last.start.Position.Boundary != nil && d.ExitBasis == "parameter" && a.compare(*last.start.Position.Boundary, *d.Exit) < 0 {
			last.stop.Position.Boundary = d.Exit
		}
		seen := make(map[uint64]int)
		valid := true
		for i, e := range r.alternatives {
			if e.start.Reading.Resolution != score.ResolutionResolved {
				valid = false
			}
			for _, p := range e.start.Passes {
				if p > *d.Total {
					valid = false
				}
				if owner, ok := seen[p]; ok {
					if owner != i {
						valid = false
					}
					continue
				}
				seen[p] = i
				if p < *d.Total && e.backward == 0 {
					valid = false
				}
				if p == *d.Total && (i != len(r.alternatives)-1 || e.backward != 0) {
					valid = false
				}
			}
		}
		if uint64(len(seen)) != *d.Total {
			valid = false
		}
		if !valid {
			d.Reading = formUnavailable("form-ending-conflict", d.Backward)
		}
	}
}
func formTarget(f FormData, kind, name string) (*FormBoundary, FormStatus) {
	a := newFormAxis(f)
	var target *FormBoundary
	var ids []score.StructureID
	unknown := false
	conflict := false
	for _, v := range f.Navigation {
		if v.Kind != kind || v.Value == nil || *v.Value != name {
			continue
		}
		ids = append(ids, v.Node)
		if v.Carrier == "barline" && !slices.ContainsFunc(f.Navigation, func(x NavigationMark) bool { return x.Owner == v.Node && x.Kind == "visible-"+kind }) {
			continue
		}
		if v.Position.Boundary == nil {
			unknown = true
			continue
		}
		if target != nil && a.compare(*target, *v.Position.Boundary) != 0 {
			conflict = true
		}
		target = v.Position.Boundary
	}
	if conflict {
		return nil, formUnavailable("form-target-ambiguous", ids...)
	}
	if unknown {
		return nil, formUnavailable("form-position-unavailable", ids...)
	}
	if target == nil || name == "" {
		return nil, formUnavailable("form-target-missing", ids...)
	}
	return target, formResolved()
}
func performanceJumpProfile(f FormData) *performanceJump {
	var commands []NavigationMark
	for _, v := range f.Navigation {
		if (v.Kind == "dacapo" && v.Value != nil && *v.Value != "no") || v.Kind == "dalsegno" {
			commands = append(commands, v)
		}
	}
	if len(commands) != 1 {
		return nil
	}
	v := commands[0]
	j := &performanceJump{command: v, status: formResolved()}
	if v.Kind == "dacapo" {
		if len(f.Measures) > 0 {
			j.target = &FormBoundary{Measure: f.Measures[0].Node, Edge: "start"}
		}
	} else if v.Value != nil {
		j.target, j.status = formTarget(f, "segno", *v.Value)
	}
	a := newFormAxis(f)
	if j.target == nil && j.status.Resolution == score.ResolutionResolved {
		j.status = formUnavailable("form-position-unavailable", v.Node)
	}
	if v.Kind == "dalsegno" && j.target != nil && v.Position.Boundary != nil && a.sideCompare(*j.target, *v.Position.Boundary) >= 0 {
		j.status = formUnavailable("form-repeat-complex", v.Node)
	}
	return j
}

// Ordered interval components establish overlap without comparing every pair.
func markRegionOverlaps(a formAxis, regions []performanceRegion) {
	var indices []int
	for i, r := range regions {
		if r.decision.Start != nil && r.decision.Exit != nil {
			indices = append(indices, i)
		}
	}
	slices.SortStableFunc(indices, func(i, j int) int { return a.compare(*regions[i].decision.Start, *regions[j].decision.Start) })
	var group []int
	var end *FormBoundary
	finish := func() {
		if len(group) < 2 {
			return
		}
		for _, i := range group {
			r := &regions[i]
			r.complex = true
			r.decision.Reading = formUnavailable("form-repeat-complex", r.backward.Node)
		}
	}
	for _, i := range indices {
		r := regions[i]
		if end != nil && a.compare(*r.decision.Start, *end) >= 0 {
			finish()
			group = nil
			end = nil
		}
		group = append(group, i)
		if end == nil || a.compare(*r.decision.Exit, *end) > 0 {
			end = r.decision.Exit
		}
	}
	finish()
}
