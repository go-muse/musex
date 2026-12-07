package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

func (b *notationBuilder) header() {
	type openGroup struct {
		start   *sourceElement
		first   int
		blocked bool
	}
	groups := make(map[string]*openGroup)
	var parts []score.StructureID
	var walk func(*sourceElement, score.StructureID, score.StructureID)
	walk = func(e *sourceElement, parent, owner score.StructureID) {
		if !e.carrier() {
			for _, c := range e.children {
				walk(c, parent, owner)
			}
			return
		}
		switch e.name {
		case "part", "measure":
			return
		case "score-part":
			p := b.parts[valueText(e.field("ID"))]
			if p == nil {
				return
			}
			p.id = b.source(e, score.StructurePart, 0)
			p.raw = e
			b.assignPart(e, p)
			parent = p.id
			owner = p.id
			parts = append(parts, p.id)
		case "part-group":
			kind := valueText(e.field("Type"))
			num := fieldText(e, "Number")
			token := "1"
			if num != nil {
				token = *num
			}
			var group score.StructureID
			if kind == "start" {
				group = b.source(e, score.StructureGroup, 0)
				if prev := groups[token]; prev != nil {
					prev.blocked = true
					b.problem(prev.start, "group-ambiguous")
					b.problem(e, "group-ambiguous")
				} else {
					groups[token] = &openGroup{start: e, first: len(parts)}
				}
			} else {
				b.source(e, score.StructureAnnotation, 0)
				if g := groups[token]; g != nil && !g.blocked {
					group = g.start.id
					b.relation(group, score.RelationMembership, score.ResolutionResolved, parts[g.first:])
					delete(groups, token)
				} else if g != nil {
					b.problem(e, "group-ambiguous")
				} else {
					b.problem(e, "group-unmatched-stop")
				}
			}
			b.state.partGroups = append(b.state.partGroups, PartGroupMarker{Node: e.id, Group: group, Type: kind, Number: num})
			owner = group
			if owner == 0 {
				owner = e.id
			}
			parent = e.id
		case "score-instrument":
			b.source(e, score.StructureInstrument, e.part.id)
			parent = e.id
			owner = e.id
		case "player":
			b.source(e, score.StructurePlayer, e.part.id)
			parent = e.id
			owner = e.id
		default:
			b.source(e, score.StructureAnnotation, parent)
			parent = e.id
		}
		b.label(e, owner, 0)
		b.structuralDTO(e)
		if e.name == "score-instrument" || e.name == "midi-instrument" || e.name == "midi-device" {
			b.occurrence(e)
		}
		for _, c := range e.children {
			walk(c, parent, owner)
		}
	}
	b.source(b.root, score.StructureAnnotation, 0)
	for _, c := range b.root.children {
		walk(c, b.root.id, 0)
	}
	var unfinished []*sourceElement
	for _, g := range groups {
		if !g.blocked {
			b.problem(g.start, "group-unmatched-start")
		}
		unfinished = append(unfinished, g.start)
	}
	slices.SortFunc(unfinished, func(a, c *sourceElement) int { return a.order - c.order })
	for _, e := range unfinished {
		b.relation(e.id, score.RelationMembership, score.ResolutionUnavailable, nil)
	}
}
func labelRole(name string) StructureLabelRole {
	switch name {
	case "part-name":
		return LabelPartName
	case "part-abbreviation":
		return LabelPartAbbreviation
	case "part-name-display":
		return LabelPartNameDisplay
	case "part-abbreviation-display":
		return LabelPartAbbreviationDisplay
	case "group-name":
		return LabelGroupName
	case "group-abbreviation":
		return LabelGroupAbbreviation
	case "group-name-display":
		return LabelGroupNameDisplay
	case "group-abbreviation-display":
		return LabelGroupAbbreviationDisplay
	case "instrument-name":
		return LabelInstrumentName
	case "instrument-abbreviation":
		return LabelInstrumentAbbreviation
	case "player-name":
		return LabelPlayerName
	}
	return 0
}
func labelToken(e *sourceElement, kind LabelTokenKind) LabelToken {
	return LabelToken{Kind: kind, Text: valueText(e.value), SMuFL: fieldText(e, "SMuFL"), Lang: fieldText(e, "Lang"), Space: fieldText(e, "Space"), Direction: fieldText(e, "Dir")}
}
func (b *notationBuilder) label(e *sourceElement, owner, print score.StructureID) {
	role := labelRole(e.name)
	if role == 0 {
		return
	}
	l := StructureLabel{Node: e.id, Owner: owner, Role: role, PrintObject: fieldBool(e, "PrintObject"), PrintContext: print}
	if e.name == "part-name-display" || e.name == "part-abbreviation-display" || e.name == "group-name-display" || e.name == "group-abbreviation-display" {
		for _, c := range e.children {
			switch c.name {
			case "display-text":
				l.Tokens = append(l.Tokens, labelToken(c, LabelText))
			case "accidental-text":
				l.Tokens = append(l.Tokens, labelToken(c, LabelAccidental))
			}
		}
	} else {
		l.Tokens = []LabelToken{labelToken(e, LabelText)}
	}
	b.state.labels = append(b.state.labels, l)
}
func (b *notationBuilder) structuralDTO(e *sourceElement) {
	switch e.name {
	case "print":
		b.state.prints = append(b.state.prints, PrintContext{Node: e.id, NewSystem: fieldBool(e, "NewSystem"), NewPage: fieldBool(e, "NewPage"), BlankPage: fieldUint(e, "BlankPage"), PageNumber: fieldText(e, "PageNumber")})
	case "direction":
		b.state.directions = append(b.state.directions, DirectionContext{Node: e.id, Directive: fieldBool(e, "Directive"), System: fieldText(e, "System")})
	case "link", "part-link":
		href := e.attribute("xlink:href")
		if href == nil {
			href = e.attribute("href")
		}
		l := StructureLink{Node: e.id, Name: fieldText(e, "Name"), Type: e.attribute("xlink:type"), Role: e.attribute("xlink:role"), Title: e.attribute("xlink:title"), Show: e.attribute("xlink:show"), Actuate: e.attribute("xlink:actuate"), Element: fieldText(e, "Element"), Position: fieldUint(e, "Position")}
		if href != nil {
			l.Href = *href
		}
		b.state.links = append(b.state.links, l)
	case "bookmark":
		b.state.bookmarks = append(b.state.bookmarks, StructureBookmark{Node: e.id, Name: fieldText(e, "Name"), Element: fieldText(e, "Element"), Position: fieldUint(e, "Position")})
	case "image":
		b.state.resources = append(b.state.resources, StructureResource{Node: e.id, Source: valueText(e.field("Source")), Type: valueText(e.field("Type"))})
	case "grouping":
		g := StructureGrouping{Node: e.id, Type: valueText(e.field("Type")), Number: fieldText(e, "Number"), MemberOf: fieldText(e, "MemberOf")}
		for _, c := range e.children {
			if c.name == "feature" {
				g.Features = append(g.Features, GroupingFeature{Type: fieldText(c, "Type"), Text: valueText(c.value)})
			}
		}
		b.state.groupings = append(b.state.groupings, g)
	case "group", "group-link":
		if e.parent != nil && (e.parent.name == "score-part" || e.parent.name == "part-link") {
			b.state.groupNames = append(b.state.groupNames, PartGroupName{Node: e.id, Text: valueText(e.value)})
		}
	}
}
func (b *notationBuilder) partwise(e *sourceElement) {
	p := e.part
	if p == nil {
		return
	}
	b.source(e, score.StructureAnnotation, p.id)
	b.occurrence(e)
	ordinal := 0
	for _, c := range e.children {
		if c.name == "measure" {
			ordinal++
			b.measure(c, p, ordinal, false)
		} else {
			b.simple(c, e.id, p, nil, 0, 0)
		}
	}
}
func (b *notationBuilder) timewise(e *sourceElement) {
	b.source(e, score.StructureAnnotation, 0)
	ordinal := e.path[len(e.path)-1].Ordinal
	var targets []score.StructureID
	for _, in := range b.partsInOrder() {
		p := b.parts[in.scorePart.ID]
		if !in.hasPart {
			continue
		}
		var participation *sourceElement
		for _, c := range e.children {
			if c.name == "part" && c.part == p {
				participation = c
				break
			}
		}
		if participation != nil {
			b.measure(participation, p, ordinal, false)
			targets = append(targets, participation.id)
		} else {
			m := &sourceElement{name: "part", part: p, order: e.order}
			m.id = b.node(score.StructureMeasure, p.id, 0)
			p.measures[ordinal] = m
			b.state.measures = append(b.state.measures, measureNotation(m, e, true))
			targets = append(targets, m.id)
		}
	}
	b.relation(e.id, score.RelationReference, score.ResolutionResolved, targets)
}
func (b *notationBuilder) partsInOrder() []*partInput {
	var out []*partInput
	for _, p := range b.parts {
		out = append(out, p.input)
	}
	slices.SortFunc(out, func(a, c *partInput) int { return a.ordinal - c.ordinal })
	return out
}
func measureNotation(e, meta *sourceElement, inferred bool) MeasureNotation {
	num := valueText(meta.field("Number"))
	return MeasureNotation{Node: e.id, Number: num, Text: fieldText(meta, "Text"), Implicit: fieldBool(meta, "Implicit"), NonControlling: fieldBool(meta, "NonControlling"), Inferred: inferred}
}

// simple preserves header-like carriers without inventing a musical position.
func (b *notationBuilder) simple(e *sourceElement, parent score.StructureID, p *notationPart, point *score.StructurePoint, owner, print score.StructureID) {
	e.part = p
	e.point = point
	if !e.carrier() {
		for _, c := range e.children {
			b.simple(c, parent, p, point, owner, print)
		}
		return
	}
	b.source(e, score.StructureAnnotation, parent)
	b.occurrence(e)
	b.label(e, owner, print)
	b.structuralDTO(e)
	for _, c := range e.children {
		b.simple(c, e.id, p, point, owner, print)
	}
}
