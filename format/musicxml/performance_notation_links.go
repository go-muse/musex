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
func performanceCompare(axis formAxis, a, z PerformanceDeclaration) (int, bool) {
	if a.Position.Boundary == nil || z.Position.Boundary == nil {
		return 0, false
	}
	if axis.offset(*a.Position.Boundary) == nil || axis.offset(*z.Position.Boundary) == nil {
		return 0, false
	}
	return axis.compare(*a.Position.Boundary, *z.Position.Boundary), true
}
func (b *notationBuilder) buildPerformanceLinks() {
	axes := make(map[score.StructureID]formAxis)
	for _, f := range b.state.forms {
		axes[f.Part] = newFormAxis(f)
	}
	type key struct {
		part   score.StructureID
		kind   string
		number uint64
	}
	groups := map[key][]PerformanceDeclaration{}
	families := map[key][]PerformanceDeclaration{}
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
		base := key{part: k.part, kind: k.kind}
		families[base] = append(families[base], d)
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
			ds = families[base]
			k.number = 0
		}
		makeLink := func(markers []PerformanceDeclaration, status FormStatus) PerformanceLink {
			l := PerformanceLink{Key: markers[0].Node, Part: k.part, Kind: k.kind, Endpoints: status, Continuation: status, Membership: formUnavailable("performance-membership-not-inferred")}
			if k.number != 0 {
				l.Number = new(k.number)
			}
			seen := make(map[score.StructureID]bool)
			for _, d := range markers {
				l.Markers = append(l.Markers, d.Node)
				id := d.Note
				if id == 0 {
					id = d.Owner
				}
				if id != 0 && !seen[id] {
					seen[id] = true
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
			c, ok := performanceCompare(axes[k.part], a, z)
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
		candidatesByNode := b.performanceContinuationCandidates(axes[k.part], pairs, internal)
		for _, d := range internal {
			candidates := candidatesByNode[d.Node]
			unplaced := d.Position.Boundary == nil || axes[k.part].offset(*d.Position.Boundary) == nil
			if len(candidates) == 1 && !unplaced {
				l := &b.state.performanceLinks[candidates[0]]
				l.Markers = append(l.Markers, d.Node)
				l.Continues = append(l.Continues, d.Node)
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
				pair := &b.state.performanceLinks[i]
				l.CandidateKeys = append(l.CandidateKeys, pair.Key)
				if pair.Continuation.Resolution == score.ResolutionResolved {
					pair.Continuation = status
				} else {
					pair.Continuation.Related = append(pair.Continuation.Related, d.Node)
				}
			}
			b.state.performanceLinks = append(b.state.performanceLinks, l)
		}
	}
	for i := range b.state.performanceLinks {
		l := &b.state.performanceLinks[i]
		slices.SortFunc(l.Markers, b.sourceOrder)
		l.DeclaredMembers = nil
		seen := make(map[score.StructureID]bool)
		for _, id := range l.Markers {
			d := b.state.performanceDeclarations[b.state.performanceIndex[id]]
			member := d.Note
			if member == 0 {
				member = d.Owner
			}
			if member != 0 && !seen[member] {
				seen[member] = true
				l.DeclaredMembers = append(l.DeclaredMembers, member)
			}
		}
		slices.SortFunc(l.DeclaredMembers, b.sourceOrder)
	}
	slices.SortFunc(b.state.performanceLinks, func(a, z PerformanceLink) int { return b.sourceOrder(a.Key, z.Key) })
}

// A sweep retains only intervals covering each continuation. Work for an
// uncertain continuation is proportional to the candidate list it must return.
func (b *notationBuilder) performanceContinuationCandidates(axis formAxis, pairs []int, markers []PerformanceDeclaration) map[score.StructureID][]int {
	type event struct {
		at   FormBoundary
		kind int // start, query, stop: inclusive at both ends
		link int
		node score.StructureID
	}
	var events []event
	for _, i := range pairs {
		l := b.state.performanceLinks[i]
		start := b.state.performanceDeclarations[b.state.performanceIndex[l.Start]]
		stop := b.state.performanceDeclarations[b.state.performanceIndex[l.Stop]]
		events = append(events, event{at: *start.Position.Boundary, kind: 0, link: i}, event{at: *stop.Position.Boundary, kind: 2, link: i})
	}
	out := make(map[score.StructureID][]int)
	for _, d := range markers {
		if d.Position.Boundary == nil || axis.offset(*d.Position.Boundary) == nil {
			out[d.Node] = slices.Clone(pairs)
		} else {
			events = append(events, event{at: *d.Position.Boundary, kind: 1, node: d.Node})
		}
	}
	slices.SortFunc(events, func(a, z event) int {
		if c := axis.compare(a.at, z.at); c != 0 {
			return c
		}
		return a.kind - z.kind
	})
	active := make(map[int]bool)
	for _, e := range events {
		switch e.kind {
		case 0:
			active[e.link] = true
		case 2:
			delete(active, e.link)
		case 1:
			for i := range active {
				out[e.node] = append(out[e.node], i)
			}
			// Pair indices follow endpoint source order within this partition.
			slices.Sort(out[e.node])
		}
	}
	return out
}
func (b *notationBuilder) performanceWedgeFields() {
	startTypes := make(map[score.StructureID]string)
	for _, l := range b.state.performanceLinks {
		if l.Kind == "wedge" && l.Endpoints.Resolution == score.ResolutionResolved {
			startTypes[l.Stop] = performanceMarkerType(b.state.performanceDeclarations[b.state.performanceIndex[l.Start]])
		}
	}
	for i := range b.state.performanceDeclarations {
		d := &b.state.performanceDeclarations[i]
		if d.Kind != "wedge" {
			continue
		}
		typ := performanceMarkerType(*d)
		startType := ""
		if typ == "stop" {
			startType = startTypes[d.Node]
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
