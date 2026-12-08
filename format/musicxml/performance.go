package musicxml

import (
	"reflect"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/track"
)

// Performance is an immutable, bounded calculation over one Notation snapshot.
type Performance struct{ state *performanceState }
type performanceState struct {
	playbackCarriers map[score.StructureID][]playbackCarrierOccurrence
	notation         *Notation
	data             PerformanceData
	contexts         map[uint64]performanceContextIndex
	unplaced         map[score.StructureID][]ContextVisit
}
type performanceContextIndex struct{ part, index, prefix int }
type performanceBudget struct {
	limits                            PerformanceLimits
	steps, visits, transitions, notes uint64
	exhausted                         bool
}

func (p *Performance) IsSet() bool { return p != nil && p.state != nil }
func (p *Performance) Data() (PerformanceData, error) {
	if !p.IsSet() {
		return PerformanceData{}, ErrPerformance
	}
	return notationCopy(p.state.data), nil
}
func (n *Notation) MustPerformance(o PerformanceOptions) *Performance {
	p, e := n.Performance(o)
	if e != nil {
		panic(e)
	}
	return p
}
func (n *Notation) Performance(options PerformanceOptions) (*Performance, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	options = notationCopy(options)
	limits := options.Limits
	if limits.MaxSteps > 100000 || limits.MaxVisits > 1000000 || limits.MaxTransitions > 200000 {
		return nil, &PerformanceError{Field: "limits"}
	}
	if limits.MaxSteps == 0 {
		limits.MaxSteps = 10000
	}
	if limits.MaxVisits == 0 {
		limits.MaxVisits = 100000
	}
	if limits.MaxTransitions == 0 {
		limits.MaxTransitions = 20000
	}
	parts := make(map[score.StructureID]bool)
	for _, id := range options.Parts {
		if parts[id] {
			return nil, &PerformanceError{Field: "parts", Node: id}
		}
		if _, err := n.Form(id); err != nil {
			return nil, &PerformanceError{Field: "parts", Node: id}
		}
		parts[id] = true
	}
	var selected []FormData
	for _, f := range n.state.forms {
		if len(parts) == 0 || parts[f.Part] {
			selected = append(selected, f)
		}
	}
	regions := make(map[score.StructureID][]performanceRegion)
	for _, f := range selected {
		regions[f.Part] = performanceRegions(f)
	}
	inputs := make(map[score.StructureID]int)
	for i, in := range options.Repeats {
		if _, ok := inputs[in.Backward]; ok {
			return nil, &PerformanceError{Field: "repeat", Node: in.Backward}
		}
		found := false
		for _, f := range selected {
			for _, r := range regions[f.Part] {
				if slices.Contains(r.members, in.Backward) {
					return nil, &PerformanceError{Field: "repeat-member", Node: in.Backward}
				}
				if r.backward.Node != in.Backward {
					continue
				}
				found = true
				a := newFormAxis(f)
				if in.Start == nil && in.Exit == nil && in.Total == nil {
					return nil, &PerformanceError{Field: "repeat", Node: in.Backward}
				}
				if in.Start != nil && !a.valid(*in.Start) {
					return nil, &PerformanceError{Field: "start", Node: in.Backward}
				}
				if in.Exit != nil && !a.valid(*in.Exit) {
					return nil, &PerformanceError{Field: "exit", Node: in.Backward}
				}
				if in.Start != nil && in.Exit != nil && a.compare(*in.Start, *in.Exit) >= 0 {
					return nil, &PerformanceError{Field: "exit", Node: in.Backward}
				}
				if in.Total != nil && *in.Total == 0 {
					return nil, &PerformanceError{Field: "total", Node: in.Backward}
				}
			}
		}
		if !found {
			return nil, &PerformanceError{Field: "repeat", Node: in.Backward}
		}
		inputs[in.Backward] = i
	}
	state := &performanceState{notation: n, data: PerformanceData{Inputs: options.Repeats, Limits: limits, Agreement: formResolved()}, contexts: make(map[uint64]performanceContextIndex), unplaced: make(map[score.StructureID][]ContextVisit)}
	budget := &performanceBudget{limits: limits}
	axes := performanceAxes(n, selected, options.Repeats)
	for pi, f := range selected {
		rs := regions[f.Part]
		for i := range rs {
			var in *RepeatInput
			index, ok := inputs[rs[i].backward.Node]
			if ok {
				in = &options.Repeats[index]
			}
			finishDecision(newFormAxis(f), &rs[i], in, index)
		}
		w := newPerformanceWalk(n, f, axes[f.Part], rs, budget, state, pi)
		part := w.run()
		state.data.Parts = append(state.data.Parts, part)
	}
	state.agreement(selected)
	return &Performance{state: state}, nil
}
func (p *Performance) Equal(other *Performance) bool {
	if !p.IsSet() || !other.IsSet() {
		return p.IsSet() == other.IsSet()
	}
	if !p.state.notation.Equal(other.state.notation) {
		return false
	}
	canonical := func(p *Performance) PerformanceData {
		v := notationCopy(p.state.data)
		data, _ := p.state.notation.state.structure.Data()
		ids := map[score.StructureID]score.StructureID{0: 0}
		for i, n := range data.Nodes {
			ids[n.ID] = score.StructureID(i + 1)
		}
		voices := make(map[track.VoiceID]track.VoiceID)
		for i, v := range p.state.notation.state.voices {
			if i < len(other.state.notation.state.voices) {
				voices[v.Voice] = other.state.notation.state.voices[i].Voice
			}
		}
		var remap func(reflect.Value)
		remap = func(v reflect.Value) {
			if !v.IsValid() {
				return
			}
			if v.Type() == reflect.TypeFor[score.StructureID]() {
				v.SetUint(uint64(ids[score.StructureID(v.Uint())]))
				return
			}
			if v.Type() == reflect.TypeFor[track.VoiceID]() {
				v.Set(reflect.ValueOf(voices[v.Interface().(track.VoiceID)]))
				return
			}
			if v.Type() == reflect.TypeFor[fraction.Fraction]() {
				v.Set(reflect.ValueOf(v.Interface().(fraction.Fraction).Reduce()))
				return
			}
			switch v.Kind() {
			case reflect.Pointer:
				if !v.IsNil() {
					remap(v.Elem())
				}
			case reflect.Struct:
				for i := range v.NumField() {
					if v.Field(i).CanSet() {
						remap(v.Field(i))
					}
				}
			case reflect.Slice:
				for i := range v.Len() {
					remap(v.Index(i))
				}
			}
		}
		remap(reflect.ValueOf(&v).Elem())
		return v
	}
	return materialEqualValue(reflect.ValueOf(canonical(p)), reflect.ValueOf(canonical(other)))
}
