package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

type slashChain struct {
	markers     []score.StructureID
	part, staff score.StructureID
	start, end  *fraction.Fraction
	resolution  score.StructureResolution
	closed      bool
}

func (b *notationBuilder) absolutePoint(p *score.StructurePoint) *fraction.Fraction {
	if p == nil {
		return nil
	}
	base, ok := b.state.measureStarts[p.Measure]
	if !ok {
		return nil
	}
	v, err := base.Add(p.Offset)
	if err != nil {
		return nil
	}
	return new(v)
}
func slashIntersects(a, z score.StructureID) bool { return a == 0 || z == 0 || a == z }
func (b *notationBuilder) slashAssociations() {
	var chains []*slashChain
	markers := slices.Clone(b.state.slashMarkers)
	slices.SortStableFunc(markers, func(a, z SlashMarker) int {
		if a.Scope.Part != z.Scope.Part {
			return cmp.Compare(a.Scope.Part, z.Scope.Part)
		}
		pa, pz := b.absolutePoint(a.Point), b.absolutePoint(z.Point)
		if pa == nil {
			if pz == nil {
				return 0
			}
			return -1
		}
		if pz == nil {
			return 1
		}
		return pa.Compare(*pz)
	})
	for _, m := range markers {
		pos := b.absolutePoint(m.Point)
		known := pos != nil && (m.Number == nil || m.Scope.Staff != 0) && (m.Type == "start" || m.Type == "stop")
		if !known && m.Number != nil {
			m.Scope.Staff = 0
		}
		var active []*slashChain
		for _, c := range chains {
			if !c.closed && c.part == m.Scope.Part && slashIntersects(c.staff, m.Scope.Staff) {
				active = append(active, c)
			}
		}
		if known && m.Type == "stop" && len(active) == 1 && active[0].resolution == score.ResolutionResolved && active[0].staff == m.Scope.Staff {
			c := active[0]
			c.markers = append(c.markers, m.Node)
			c.end = pos
			c.closed = true
			continue
		}
		if known && m.Type == "start" && len(active) == 0 {
			chains = append(chains, &slashChain{markers: []score.StructureID{m.Node}, part: m.Scope.Part, staff: m.Scope.Staff, start: pos, resolution: score.ResolutionResolved})
			continue
		}
		resolution := score.ResolutionUnavailable
		if known && len(active) > 0 {
			resolution = score.ResolutionAmbiguous
		}
		c := &slashChain{part: m.Scope.Part, staff: m.Scope.Staff, start: pos, resolution: resolution}
		for _, a := range active {
			c.markers = append(c.markers, a.markers...)
			a.closed = true
			if a.start == nil || c.start == nil {
				c.start = nil
			} else if a.start.Less(*c.start) {
				c.start = a.start
			}
			if a.staff != c.staff {
				c.staff = 0
			}
			if a.resolution == score.ResolutionUnavailable {
				c.resolution = score.ResolutionUnavailable
			}
			if a.resolution == score.ResolutionAmbiguous && c.resolution != score.ResolutionUnavailable {
				c.resolution = score.ResolutionAmbiguous
			}
			chains = slices.DeleteFunc(chains, func(x *slashChain) bool { return x == a })
		}
		c.markers = append(c.markers, m.Node)
		chains = append(chains, c)
	}
	for _, c := range chains {
		slices.SortFunc(c.markers, func(a, z score.StructureID) int { return cmp.Compare(b.byNode[a].order, b.byNode[z].order) })
		c.markers = slices.Compact(c.markers)
		if c.resolution != score.ResolutionResolved {
			for _, id := range c.markers {
				b.problem(b.byNode[id], "material-slash-context-unresolved", c.markers...)
			}
		}
		for i := range b.state.notes {
			m := &b.state.notes[i]
			e := b.byNode[m.Node]
			if e.part.id != c.part || !slashIntersects(e.staff.Target, c.staff) {
				continue
			}
			pos := b.absolutePoint(m.Time.Start)
			if pos != nil {
				if c.start != nil && pos.Less(*c.start) {
					continue
				}
				if c.end != nil && pos.Compare(*c.end) >= 0 {
					continue
				}
			}
			m.Slash = append(m.Slash, SlashAssociation{Markers: slices.Clone(c.markers), Resolution: c.resolution, Applicability: score.ResolutionUnavailable})
		}
	}
}
