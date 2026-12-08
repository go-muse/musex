package musicxml

import (
	"slices"
	"strconv"

	"github.com/go-muse/musex/score"
)

func performanceMarkerType(d PerformanceDeclaration) string { return performanceToken(d, "@type") }
func performanceMarkerStart(d PerformanceDeclaration) bool {
	t := performanceMarkerType(d)
	return t == "start" || d.Kind == "wedge" && (t == "crescendo" || t == "diminuendo") || d.Kind == "pedal" && t == "sostenuto"
}
func performanceMarkerInternal(d PerformanceDeclaration) bool {
	t := performanceMarkerType(d)
	return t == "continue" || d.Kind == "pedal" && slices.Contains([]string{"change", "discontinue", "resume"}, t)
}
func performanceNumber(d PerformanceDeclaration) *uint64 {
	f := performanceField(d, "@number")
	if f == nil || f.Value == nil || f.Value.Number == nil {
		return nil
	}
	v, e := strconv.ParseUint(f.Value.Number.String(), 10, 64)
	if e != nil {
		r, _ := f.Value.Number.BigRat()
		if !r.IsInt() || !r.Num().IsUint64() {
			return nil
		}
		v = r.Num().Uint64()
	}
	return new(v)
}
func (b *notationBuilder) performanceCompare(a, z PerformanceDeclaration) (int, bool) {
	if a.Position.Boundary == nil || z.Position.Boundary == nil {
		return 0, false
	}
	for _, f := range b.state.forms {
		if f.Part == a.Part {
			axis := newFormAxis(f)
			if axis.offset(*a.Position.Boundary) == nil || axis.offset(*z.Position.Boundary) == nil {
				return 0, false
			}
			return axis.compare(*a.Position.Boundary, *z.Position.Boundary), true
		}
	}
	return 0, false
}
func (b *notationBuilder) buildPerformanceLinks() {
	type key struct {
		part   score.StructureID
		kind   string
		number uint64
	}
	groups := map[key][]PerformanceDeclaration{}
	unknown := map[key]bool{}
	var order []key
	for _, d := range b.state.performanceDeclarations {
		if !slices.Contains([]string{"wedge", "pedal", "wavy-line", "hammer-on", "pull-off", "tremolo", "principal-voice"}, d.Kind) {
			continue
		}
		t := performanceMarkerType(d)
		if d.Kind == "tremolo" && (t == "single" || t == "unmeasured") {
			continue
		}
		k := key{part: d.Part, kind: d.Kind}
		if d.Kind != "tremolo" && d.Kind != "principal-voice" {
			n := performanceNumber(d)
			if n != nil {
				k.number = *n
			} else {
				unknown[key{part: d.Part, kind: d.Kind}] = true
			}
		}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], d)
	}
	merged := map[key]bool{}
	for _, k := range order {
		base := key{part: k.part, kind: k.kind}
		ds := groups[k]
		if unknown[base] {
			if merged[base] {
				continue
			}
			merged[base] = true
			ds = nil
			for _, g := range order {
				if g.part == k.part && g.kind == k.kind {
					ds = append(ds, groups[g]...)
				}
			}
			slices.SortFunc(ds, func(a, z PerformanceDeclaration) int { return b.sourceOrder(a.Node, z.Node) })
			k.number = 0
		}
		makeLink := func(markers []PerformanceDeclaration, status FormStatus) PerformanceLink {
			l := PerformanceLink{Key: markers[0].Node, Part: k.part, Kind: k.kind, Endpoints: status, Continuation: status, Membership: formUnavailable("performance-membership-not-inferred")}
			if k.number != 0 {
				l.Number = new(k.number)
			}
			for _, d := range markers {
				l.Markers = append(l.Markers, d.Node)
				id := d.Note
				if id == 0 {
					id = d.Owner
				}
				if id != 0 && !slices.Contains(l.DeclaredMembers, id) {
					l.DeclaredMembers = append(l.DeclaredMembers, id)
				}
			}
			return l
		}
		var ends, internal []PerformanceDeclaration
		bad := unknown[base]
		for _, d := range ds {
			t := performanceMarkerType(d)
			if d.Reading.Reason == "performance-shape-invalid" {
				bad = true
			}
			if performanceMarkerInternal(d) {
				internal = append(internal, d)
			} else if performanceMarkerStart(d) || t == "stop" {
				ends = append(ends, d)
			} else {
				bad = true
				ends = append(ends, d)
			}
		}
		if bad {
			l := makeLink(ds, formUnavailable("performance-link-unavailable"))
			b.state.performanceLinks = append(b.state.performanceLinks, l)
			continue
		}
		collision := (k.kind == "tremolo" || k.kind == "principal-voice") && len(ends) > 2
		for i := 0; i+1 < len(ends); i += 2 {
			if performanceMarkerStart(ends[i]) == performanceMarkerStart(ends[i+1]) {
				collision = true
			}
		}
		if collision {
			b.state.performanceLinks = append(b.state.performanceLinks, makeLink(ds, formStatus(score.ResolutionAmbiguous, "performance-link-ambiguous")))
			continue
		}
		var pairs []int
		for i := 0; i < len(ends); i += 2 {
			if i+1 == len(ends) {
				b.state.performanceLinks = append(b.state.performanceLinks, makeLink(ends[i:i+1], formStatus(score.ResolutionMissing, "performance-link-end-missing")))
				break
			}
			a, z := ends[i], ends[i+1]
			l := makeLink(ends[i:i+2], formResolved())
			if !performanceMarkerStart(a) {
				a, z = z, a
			}
			l.Start = a.Node
			l.Stop = z.Node
			c, ok := b.performanceCompare(a, z)
			if !ok {
				l.Endpoints = formUnavailable("performance-link-unavailable")
			} else if c > 0 {
				l.Endpoints = formUnavailable("performance-link-order")
			} else if slices.Contains([]string{"hammer-on", "pull-off", "tremolo"}, k.kind) && (a.Note == 0 || a.Note == z.Note) {
				l.Endpoints = formUnavailable("performance-link-same-note")
			}
			if l.Endpoints.Resolution != score.ResolutionResolved {
				l.Start = 0
				l.Stop = 0
				l.Continuation = l.Endpoints
			} else {
				pairs = append(pairs, len(b.state.performanceLinks))
			}
			b.state.performanceLinks = append(b.state.performanceLinks, l)
		}
		for _, d := range internal {
			var candidates []int
			unplaced := d.Position.Boundary == nil
			for _, i := range pairs {
				l := b.state.performanceLinks[i]
				a := b.state.performanceDeclarations[b.state.performanceIndex[l.Start]]
				z := b.state.performanceDeclarations[b.state.performanceIndex[l.Stop]]
				ca, oka := b.performanceCompare(a, d)
				cz, okz := b.performanceCompare(d, z)
				if !oka || !okz {
					unplaced = true
					candidates = append(candidates, i)
				} else if ca <= 0 && cz <= 0 {
					candidates = append(candidates, i)
				}
			}
			if len(candidates) == 1 && !unplaced {
				l := &b.state.performanceLinks[candidates[0]]
				l.Markers = append(l.Markers, d.Node)
				l.Continues = append(l.Continues, d.Node)
				member := d.Note
				if member == 0 {
					member = d.Owner
				}
				if member != 0 && !slices.Contains(l.DeclaredMembers, member) {
					l.DeclaredMembers = append(l.DeclaredMembers, member)
				}
				slices.SortFunc(l.Markers, b.sourceOrder)
				slices.SortFunc(l.DeclaredMembers, b.sourceOrder)
				continue
			}
			status := formStatus(score.ResolutionMissing, "performance-link-end-missing")
			if len(candidates) > 1 {
				status = formStatus(score.ResolutionAmbiguous, "performance-link-ambiguous", d.Node)
			}
			if unplaced {
				status = formUnavailable("performance-link-unavailable", d.Node)
			}
			l := makeLink([]PerformanceDeclaration{d}, status)
			for _, i := range candidates {
				l.CandidateKeys = append(l.CandidateKeys, b.state.performanceLinks[i].Key)
				b.state.performanceLinks[i].Continuation = status
			}
			b.state.performanceLinks = append(b.state.performanceLinks, l)
		}
	}
	slices.SortFunc(b.state.performanceLinks, func(a, z PerformanceLink) int { return b.sourceOrder(a.Key, z.Key) })
}
func (b *notationBuilder) performanceWedgeFields() {
	for i := range b.state.performanceDeclarations {
		d := &b.state.performanceDeclarations[i]
		if d.Kind != "wedge" {
			continue
		}
		typ := performanceMarkerType(*d)
		startType := ""
		if typ == "stop" {
			for _, l := range b.state.performanceLinks {
				if l.Stop == d.Node && l.Endpoints.Resolution == score.ResolutionResolved {
					startType = performanceMarkerType(b.state.performanceDeclarations[b.state.performanceIndex[l.Start]])
				}
			}
		}
		for j := range d.Fields {
			f := &d.Fields[j]
			if f.Value == nil {
				continue
			}
			switch f.Name {
			case "@niente":
				if f.Value.Flag == nil || !*f.Value.Flag {
					continue
				}
				if typ == "crescendo" || typ == "stop" && startType == "diminuendo" {
					f.Reading = formResolved()
				} else if typ == "stop" && startType == "" || typ == "" {
					f.Reading = formUnavailable("performance-field-context-unavailable", d.Node)
				} else {
					f.Reading = formUnavailable("performance-field-inapplicable", d.Node)
				}
			case "@spread":
				if typ == "crescendo" || typ == "stop" && startType == "diminuendo" {
					f.Reading = formUnavailable("performance-field-inapplicable", d.Node)
				} else if typ == "stop" && startType == "" || typ == "" {
					f.Reading = formUnavailable("performance-field-context-unavailable", d.Node)
				}
			}
		}
		d.Reading = formResolved()
		for _, f := range d.Fields {
			if f.Reading.Resolution != score.ResolutionResolved {
				d.Reading = f.Reading
				break
			}
		}
	}
}
