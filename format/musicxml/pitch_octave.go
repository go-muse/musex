package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/score"
)

func (b *notationBuilder) buildOctaveMarker(e *sourceElement) {
	v := OctaveShiftMarker{Node: e.id, Type: valueText(e.field("Type")), Number: fieldUint(e, "Number"), Size: fieldUint(e, "Size"), NumberReading: pitchResolved(), SizeReading: pitchResolved()}
	if d := ancestor(e, "direction"); d != nil {
		v.Direction = d.id
	}
	if num := effectiveNumber(v.Number, 16); num != 0 {
		v.EffectiveNumber = new(num)
	} else {
		v.NumberReading = pitchStatus(score.ResolutionUnavailable, "octave-shift-number-unavailable", e.id)
	}
	size := uint64(8)
	if v.Size != nil {
		size = *v.Size
	}
	if size > 0 {
		v.EffectiveSize = new(size)
	}
	switch size {
	case 8:
		v.Octaves = new(uint64(1))
	case 15:
		v.Octaves = new(uint64(2))
	case 22:
		v.Octaves = new(uint64(3))
	default:
		v.SizeReading = pitchStatus(score.ResolutionUnavailable, "octave-shift-size-unavailable", e.id)
	}
	b.state.octaveShifts = append(b.state.octaveShifts, v)
	b.pitchProblem(e, v.NumberReading)
	b.pitchProblem(e, v.SizeReading)
}
func (b *notationBuilder) finishOctaveSpan(v OctaveShiftSpan, res score.StructureResolution, reason string) {
	slices.SortFunc(v.Markers, b.sourceOrder)
	slices.SortFunc(v.Continues, b.sourceOrder)
	v.Key = v.Markers[0]
	if res == score.ResolutionResolved {
		v.Endpoints = pitchResolved()
	} else {
		v.Endpoints = pitchStatus(res, reason, v.Markers...)
	}
	if res == score.ResolutionUnavailable || res == score.ResolutionAmbiguous {
		v.Start = 0
		v.Stop = 0
		v.Continues = nil
	}
	v.Applicability = pitchStatus(score.ResolutionUnavailable, "octave-shift-applicability-not-supported", v.Markers...)
	b.state.octaveSpans = append(b.state.octaveSpans, v)
	if res != score.ResolutionResolved {
		b.problem(b.byNode[v.Key], reason, v.Markers...)
	}
}
func (b *notationBuilder) buildOctaveSpans() {
	type stream struct {
		part, staff score.StructureID
		number      uint64
	}
	streams := make(map[stream][]OctaveShiftMarker)
	var order []stream
	for _, m := range b.state.octaveShifts {
		e := b.byNode[m.Node]
		k := stream{part: e.part.id, staff: e.staff.Target}
		if m.EffectiveNumber != nil {
			k.number = *m.EffectiveNumber
		}
		if k.number == 0 || k.staff == 0 {
			reason := "octave-shift-context-unavailable"
			if k.number == 0 {
				reason = m.NumberReading.Reason
			}
			b.finishOctaveSpan(OctaveShiftSpan{Part: k.part, Staff: k.staff, Number: k.number, Markers: []score.StructureID{m.Node}}, score.ResolutionUnavailable, reason)
			continue
		}
		if _, ok := streams[k]; !ok {
			order = append(order, k)
		}
		streams[k] = append(streams[k], m)
	}
	for _, k := range order {
		markers := streams[k]
		all := OctaveShiftSpan{Part: k.part, Staff: k.staff, Number: k.number}
		reason := ""
		for _, m := range markers {
			all.Markers = append(all.Markers, m.Node)
			if !slices.Contains([]string{"up", "down", "continue", "stop"}, m.Type) {
				reason = "octave-shift-type-unavailable"
			}
		}
		if reason == "" {
			for _, m := range markers {
				if b.absolutePoint(b.byNode[m.Node].point) == nil {
					reason = "octave-shift-position-unavailable"
					break
				}
			}
		}
		if reason != "" {
			b.finishOctaveSpan(all, score.ResolutionUnavailable, reason)
			continue
		}
		slices.SortStableFunc(markers, func(a, z OctaveShiftMarker) int {
			pa, pz := b.absolutePoint(b.byNode[a.Node].point), b.absolutePoint(b.byNode[z.Node].point)
			return cmp.Or(pa.Compare(*pz), b.sourceOrder(a.Node, z.Node))
		})
		var current *OctaveShiftSpan
		overlap := false
		for _, m := range markers {
			switch m.Type {
			case "up", "down":
				if current == nil {
					current = &OctaveShiftSpan{Part: k.part, Staff: k.staff, Number: k.number, Start: m.Node}
				} else {
					overlap = true
				}
				current.Markers = append(current.Markers, m.Node)
			case "continue", "stop":
				if current == nil {
					orphan := OctaveShiftSpan{Part: k.part, Staff: k.staff, Number: k.number, Markers: []score.StructureID{m.Node}}
					if m.Type == "stop" {
						orphan.Stop = m.Node
					} else {
						orphan.Continues = []score.StructureID{m.Node}
					}
					b.finishOctaveSpan(orphan, score.ResolutionMissing, "octave-shift-start-missing")
					continue
				}
				current.Markers = append(current.Markers, m.Node)
				if m.Type == "continue" {
					current.Continues = append(current.Continues, m.Node)
				} else {
					current.Stop = m.Node
					if overlap {
						b.finishOctaveSpan(*current, score.ResolutionAmbiguous, "octave-shift-overlap")
					} else {
						b.finishOctaveSpan(*current, score.ResolutionResolved, "")
					}
					current = nil
					overlap = false
				}
			}
		}
		if current != nil {
			if overlap {
				b.finishOctaveSpan(*current, score.ResolutionAmbiguous, "octave-shift-overlap")
			} else {
				b.finishOctaveSpan(*current, score.ResolutionMissing, "octave-shift-stop-missing")
			}
		}
	}
	slices.SortFunc(b.state.octaveSpans, func(a, z OctaveShiftSpan) int { return b.sourceOrder(a.Key, z.Key) })
}
