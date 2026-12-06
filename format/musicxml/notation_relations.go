package musicxml

import (
	"net/url"
	"slices"
	"strings"

	"github.com/go-muse/musex/score"
)

// Definitions are collected once in parsed source order. References clone
// candidate lists before imposing the graph's separate node-order contract.
func (b *notationBuilder) indexDefinitions() {
	b.definitions = make(map[string][]score.StructureID)
	b.instruments = make(map[*notationPart][]score.StructureID)
	for _, e := range b.elements {
		if e.id == 0 {
			continue
		}
		if !referenceID(e) {
			if id := e.attribute("id"); id != nil {
				b.definitions[*id] = append(b.definitions[*id], e.id)
			}
		}
		if e.name == "score-instrument" {
			b.instruments[e.part] = append(b.instruments[e.part], e.id)
		}
	}
}

func (b *notationBuilder) reference(e *sourceElement, value *string, instruments, allInstruments bool) {
	res := score.ResolutionUnavailable
	var targets []score.StructureID
	var related []score.StructureID
	if value == nil && allInstruments {
		res = score.ResolutionResolved
		targets = slices.Clone(b.instruments[e.part])
	} else if value != nil && *value != "" {
		targets = slices.Clone(b.definitions[*value])
		switch len(targets) {
		case 0:
			res = score.ResolutionMissing
		case 1:
			res = score.ResolutionResolved
			if instruments {
				target := b.byNode[targets[0]]
				if target == nil || target.name != "score-instrument" || target.part != e.part {
					res = score.ResolutionUnavailable
					related = targets
					targets = nil
				}
			} else if e.name == "part" {
				target := b.byNode[targets[0]]
				if target == nil || target.name != "score-part" {
					res = score.ResolutionUnavailable
					related = targets
					targets = nil
				}
			}
		default:
			res = score.ResolutionAmbiguous
			slices.Sort(targets)
		}
	}
	id := b.relation(e.id, score.RelationReference, res, targets)
	b.state.references = append(b.state.references, StructureReference{Node: e.id, Relation: id, Attribute: "id", Value: value})
	b.resolutionProblem(e, res, append(targets, related...))
}
func (b *notationBuilder) resolutionProblem(e *sourceElement, res score.StructureResolution, related []score.StructureID) {
	switch res {
	case score.ResolutionMissing:
		b.problem(e, "reference-missing", related...)
	case score.ResolutionAmbiguous:
		b.problem(e, "reference-ambiguous", related...)
	case score.ResolutionUnavailable:
		b.problem(e, "reference-unavailable", related...)
	}
}
func (b *notationBuilder) references() {
	for _, e := range b.elements {
		if e.id == 0 {
			continue
		}
		if referenceID(e) {
			b.reference(e, e.attribute("id"), e.name != "part", e.name == "midi-device")
		}
	}
	for _, l := range b.state.links {
		e := b.byNode[l.Node]
		res := score.ResolutionUnavailable
		var targets []score.StructureID
		if l.Href != "" {
			u, err := url.Parse(l.Href)
			if err == nil {
				if u.Scheme == "" && u.Host == "" && u.Path == "" && u.RawQuery == "" && !u.ForceQuery && strings.HasPrefix(l.Href, "#") {
					if u.Fragment != "" && !strings.ContainsAny(u.Fragment, "() \t\r\n/") {
						res = score.ResolutionMissing
						targets = slices.Clone(b.definitions[u.Fragment])
						if len(targets) == 1 {
							res = score.ResolutionResolved
						} else if len(targets) > 1 {
							res = score.ResolutionAmbiguous
							slices.Sort(targets)
						}
					}
				} else {
					res = score.ResolutionExternal
				}
			}
		}
		b.relation(e.id, score.RelationReference, res, targets)
		b.resolutionProblem(e, res, targets)
	}
	for _, r := range b.state.resources {
		b.relation(r.Node, score.RelationReference, score.ResolutionExternal, nil)
	}
}
func (b *notationBuilder) anchors() {
	for _, e := range b.elements {
		if e.id == 0 || (e.name != "link" && e.name != "bookmark") {
			continue
		}
		res := score.ResolutionMissing
		var targets []score.StructureID
		element := fieldText(e, "Element")
		position := fieldUint(e, "Position")
		if element != nil && (position == nil || *position == 0 || *element == "" || strings.ContainsAny(*element, "/:[]() \t\n")) {
			res = score.ResolutionUnavailable
		} else if e.parent != nil {
			siblings := e.parent.children
			index := slices.Index(siblings, e) + 1
			if element == nil {
				if index < len(siblings) {
					next := siblings[index]
					if next.name == "link" || next.name == "bookmark" {
						res = score.ResolutionUnavailable
					} else {
						res = score.ResolutionResolved
						targets = []score.StructureID{b.anchorTarget(next)}
					}
				}
			} else {
				for index < len(siblings) && (siblings[index].name == "link" || siblings[index].name == "bookmark") {
					index++
				}
				if index < len(siblings) {
					var found []*sourceElement
					var search func(*sourceElement)
					search = func(n *sourceElement) {
						if n.name == *element {
							found = append(found, n)
						}
						for _, c := range n.children {
							search(c)
						}
					}
					search(siblings[index])
					if len(found) > 0 {
						parent := found[0].parent
						valid := true
						for _, f := range found {
							if f.parent != parent {
								valid = false
							}
						}
						if !valid {
							res = score.ResolutionUnavailable
						} else if *position <= uint64(len(found)) {
							target := found[*position-1]
							res = score.ResolutionResolved
							targets = []score.StructureID{b.anchorTarget(target)}
						}
					}
				}
			}
		}
		b.relation(e.id, score.RelationAnchor, res, targets)
		b.resolutionProblem(e, res, targets)
	}
}
func (b *notationBuilder) groupingRelations() {
	type key struct {
		part           score.StructureID
		number, member string
		hasMember      bool
	}
	type markers struct{ starts, stops []*sourceElement }
	groups := make(map[key]*markers)
	var keys []key
	for _, g := range b.state.groupings {
		e := b.byNode[g.Node]
		if e == nil || e.part == nil || g.Type == "single" {
			continue
		}
		k := key{part: e.part.id, number: "1"}
		if g.Number != nil {
			k.number = *g.Number
		}
		if g.MemberOf != nil {
			k.hasMember = true
			k.member = *g.MemberOf
		}
		m := groups[k]
		if m == nil {
			m = &markers{}
			groups[k] = m
			keys = append(keys, k)
		}
		switch g.Type {
		case "start":
			m.starts = append(m.starts, e)
		case "stop":
			m.stops = append(m.stops, e)
		}
	}
	for _, k := range keys {
		m := groups[k]
		if len(m.starts) == 1 && len(m.stops) == 1 && m.starts[0].order < m.stops[0].order && m.starts[0].point != nil && m.stops[0].point != nil {
			b.relation(m.starts[0].id, score.RelationSpan, score.ResolutionResolved, []score.StructureID{m.stops[0].id})
			continue
		}
		res := score.ResolutionUnavailable
		if len(m.starts)+len(m.stops) == 1 {
			res = score.ResolutionMissing
		}
		for _, e := range append(slices.Clone(m.starts), m.stops...) {
			b.relation(e.id, score.RelationSpan, res, nil)
			b.resolutionProblem(e, res, nil)
		}
	}
}

func (b *notationBuilder) anchorTarget(e *sourceElement) score.StructureID {
	if e.id != 0 {
		return e.id
	}
	parent := e.parent
	for parent != nil && parent.id == 0 {
		parent = parent.parent
	}
	var id score.StructureID
	if parent != nil {
		id = parent.id
	}
	b.source(e, score.StructureAnnotation, id)
	b.occurrence(e)
	return e.id
}
