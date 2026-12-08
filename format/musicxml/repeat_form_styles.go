package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

func (b *notationBuilder) buildStyleRegions(f *FormData) {
	a := newFormAxis(*f)
	type key struct {
		kind  string
		staff score.StructureID
	}
	pending := make(map[key][]RepeatStyleMark)
	finish := func(starts []RepeatStyleMark, stop *RepeatStyleMark) {
		first := starts[0]
		r := RepeatStyleRegion{Key: first.Node, Start: first.Node, Kind: first.Kind, Scope: first.Scope, From: first.Position.Boundary, Coverage: formResolved(), Membership: formResolved(), Material: formResolved(), Sample: formUnavailable("form-style-sample-unavailable", first.Node)}
		for _, v := range starts {
			r.Markers = append(r.Markers, v.Node)
		}
		if stop != nil {
			r.Stop = stop.Node
			r.Markers = append(r.Markers, stop.Node)
			r.To = stop.Position.Boundary
		} else if len(f.Measures) > 0 {
			r.To = &FormBoundary{Measure: f.Measures[len(f.Measures)-1].Node, Edge: "end"}
		}
		if len(starts) != 1 {
			r.Coverage = formStatus(score.ResolutionAmbiguous, "form-style-bounds-unavailable", r.Markers...)
		} else if first.Type != "start" || r.From == nil || r.To == nil || first.ScopeReading.Resolution != score.ResolutionResolved || stop != nil && stop.ScopeReading.Resolution != score.ResolutionResolved || a.compare(*r.From, *r.To) > 0 {
			r.Coverage = formUnavailable("form-style-bounds-unavailable", r.Markers...)
		}
		for _, m := range b.state.notes {
			e := b.byNode[m.Node]
			if e.part.id != f.Part {
				continue
			}
			if first.ScopeReading.Resolution == score.ResolutionResolved && r.Scope.Staff != 0 && e.staff.Target != 0 && r.Scope.Staff != e.staff.Target {
				continue
			}
			pos := formBoundaryAt(m.Time.Start, *f)
			if pos != nil && r.From != nil && a.compare(*pos, *r.From) < 0 {
				continue
			}
			if pos != nil && r.To != nil && a.compare(*pos, *r.To) >= 0 {
				continue
			}
			if pos == nil || r.Coverage.Resolution != score.ResolutionResolved || e.staff.Target == 0 && r.Scope.Staff != 0 {
				r.Candidates = append(r.Candidates, m.Node)
				continue
			}
			r.Notes = append(r.Notes, m.Node)
			raw := directText(e, "voice")
			if raw == nil {
				if v, ok := b.state.rhythmVoiceNames[e.voice.Target]; ok {
					raw = new(v)
				}
			}
			if len(first.ExceptVoices) > 0 && raw == nil {
				r.Candidates = append(r.Candidates, m.Node)
			} else if raw != nil && slices.Contains(first.ExceptVoices, *raw) {
				r.ExceptedNotes = append(r.ExceptedNotes, m.Node)
			}
		}
		if len(r.Candidates) > 0 || r.Coverage.Resolution != score.ResolutionResolved {
			r.Membership = formUnavailable("form-style-membership-unavailable", r.Markers...)
			r.Material = r.Membership
		} else if len(r.Notes) == 0 {
			r.Material = formStatus(score.ResolutionMissing, "form-style-material-missing", r.Markers...)
		}
		if first.Kind == "measure-repeat" && first.Count != nil && *first.Count > 0 && r.From != nil && a.isStart(*r.From) {
			i := a.measures[r.From.Measure]
			if *first.Count <= uint64(i) {
				valid := true
				for _, m := range f.Measures[i-int(*first.Count) : i] {
					for _, meta := range b.state.measures {
						if meta.Node == m.Node && meta.Inferred {
							valid = false
						}
					}
					if m.Length == nil {
						valid = false
					}
					for _, note := range b.state.notes {
						if e := b.byNode[note.Node]; e.part.id == f.Part && e.point != nil && e.point.Measure == m.Node && (note.Time.Start == nil || !note.Time.Length.IsValid()) {
							valid = false
						}
					}
					r.SampleMeasures = append(r.SampleMeasures, m.Node)
				}
				if valid {
					r.Sample = formResolved()
				} else {
					r.SampleMeasures = nil
				}
			}
		}
		f.StyleRegions = append(f.StyleRegions, r)
	}
	for _, v := range f.Styles {
		k := key{v.Kind, v.Scope.Staff}
		if v.Type == "start" {
			pending[k] = append(pending[k], v)
			continue
		}
		if v.Type == "stop" && len(pending[k]) > 0 {
			finish(pending[k], &v)
			delete(pending, k)
		} else {
			r := RepeatStyleRegion{Key: v.Node, Stop: v.Node, Kind: v.Kind, Scope: v.Scope, Markers: []score.StructureID{v.Node}, To: v.Position.Boundary, Coverage: formStatus(score.ResolutionMissing, "form-style-bounds-unavailable", v.Node), Membership: formUnavailable("form-style-membership-unavailable", v.Node), Material: formUnavailable("form-style-membership-unavailable", v.Node), Sample: formUnavailable("form-style-sample-unavailable", v.Node)}
			f.StyleRegions = append(f.StyleRegions, r)
		}
	}
	for _, v := range pending {
		finish(v, nil)
	}
	slices.SortFunc(f.StyleRegions, func(x, y RepeatStyleRegion) int { return b.sourceOrder(x.Key, y.Key) })
}
