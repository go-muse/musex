package musicxml

import (
	"reflect"
	"slices"
)

// A source identity includes its context. Shared input objects can occur at
// several document paths; the ordered list and consumption state below keep
// those occurrences distinct without comparing their musical values.
type reportSourceKey struct {
	typ           reflect.Type
	address       uintptr
	element       Element
	part, measure int
}

func reportValueKey(element Element, v reflect.Value, part, measure int) reportSourceKey {
	v = scalar(v)
	key := reportSourceKey{element: element, part: part, measure: measure}
	if v.IsValid() {
		key.typ = v.Type()
		if v.CanAddr() {
			key.address = v.Addr().Pointer()
		}
	}
	return key
}
func reportParent(e *sourceElement) string {
	if e.parent == nil {
		return ""
	}
	switch e.parent.name {
	case "score-partwise", "score-timewise":
		return ParentScore
	case "part":
		if p := e.parent.parent; p != nil && p.name == "measure" {
			return ParentMeasure
		}
	}
	return e.parent.name
}
func (b *notationBuilder) prepareReport() {
	b.reportElements = make(map[reportSourceKey][]*sourceElement)
	b.reportCursor = make(map[reportSourceKey]int)
	b.reportUsed = make(map[*sourceElement]bool)
	b.reportRetained = make(map[*sourceElement]bool)
	for _, e := range b.elements {
		part := 0
		if e.part != nil {
			part = e.part.input.ordinal
		}
		key := reportValueKey(Element{reportParent(e), e.name}, e.value, part, e.measure)
		b.reportElements[key] = append(b.reportElements[key], e)
	}
	for i := len(b.elements) - 1; i >= 0; i-- {
		e := b.elements[i]
		saved := e.id != 0 || materialReportContainer(e) || pitchReportContainer(e) || pitchReportValue(reportParent(e), e.name) || pitchReportText(reportParent(e), e.name)
		for _, c := range e.children {
			saved = saved || b.reportRetained[c]
		}
		b.reportRetained[e] = saved
	}
}
func (b *notationBuilder) reportSource(input *structuralLossInput) *sourceElement {
	key := reportValueKey(input.element, input.value, input.where.partOrdinal, input.where.measure)
	items := b.reportElements[key]
	i := b.reportCursor[key]
	for i < len(items) && b.reportUsed[items[i]] {
		i++
	}
	if i == len(items) {
		return nil
	}
	e := items[i]
	b.reportCursor[key] = i + 1
	b.reportUsed[e] = true
	return e
}
func (b *notationBuilder) reportEntries(r *rec) []Entry {
	e := b.reportSource(r.structural)
	if e == nil {
		// Some preexisting diagnostics are built from value copies. Their static
		// carrier contract still distinguishes retained identity from payload.
		var all []*sourceElement
		parent := &sourceElement{name: r.entry.Element.Parent}
		e = sourceTree(r.entry.Element.Name, r.structural.value, parent, nil, &all)
		for i := len(all) - 1; i >= 0; i-- {
			n := all[i]
			saved := n.carrier() || pitchReportContainer(n) || pitchReportValue(reportParent(n), n.name) || pitchReportText(reportParent(n), n.name)
			for _, c := range n.children {
				saved = saved || b.reportRetained[c]
			}
			b.reportRetained[n] = saved
		}
	}
	if r.structural.partial {
		if len(r.entry.Components) == 0 {
			return nil
		}
		return b.remainingEntries(r.entry, e, r.entry.Components)
	}
	return b.remainingEntries(r.entry, e, nil)
}
func (b *notationBuilder) consumeReportTree(e *sourceElement) {
	b.reportUsed[e] = true
	for _, c := range e.children {
		b.consumeReportTree(c)
	}
}

// A chord relation preserves this exact note's authored membership. A parent
// note alone does not preserve the separate chord marker's presence.
func (b *notationBuilder) keptReportSource(e *sourceElement) bool {
	if e.name == "metronome" && e.id != 0 {
		return true
	}
	if e.name == "chord" && e.parent != nil && e.parent.name == "note" {
		return e.id != 0 || b.chordHeads[e.parent.id] != 0
	}
	return notationKept(reportParent(e), e.name)
}
func (b *notationBuilder) remainingEntries(base Entry, e *sourceElement, selected []Component) []Entry {
	b.reportUsed[e] = true
	wanted := func(c Component) bool { return selected == nil || slices.Contains(selected, c) }
	parent := reportParent(e)
	if e.parent != nil && parent == "" {
		parent = e.parent.name
	}
	if b.keptReportSource(e) || layoutElements[Element{parent, e.name}] {
		return nil
	}
	base.Element = Element{parent, e.name}
	if e.name == "sound" && fieldFloat(e, "Tempo") != nil && (base.Reason == ReasonZeroTempo || base.Reason == ReasonNoInitialTempo || base.Reason == ReasonOtherTempoSamePosition) {
		base.Reason = 0
	}
	if !b.reportRetained[e] && selected == nil && !containers[Element{parent, e.name}] {
		b.consumeReportTree(e)
		base.Components = nil
		return []Entry{base}
	}
	n := node{value: e.value}
	var parts []Component
	for _, a := range n.attrs() {
		if wanted(Component{Name: a, Attribute: true}) && !layoutAttrs[a] && !b.pitchReportAttribute(e, parent, a) && !formReportAttribute(e, a) && !tempoReportAttribute(e, a) && !b.performanceReportField(e, "@"+a) && !b.authoredReportField(e, "@"+a) && (e.name != "grace" || a != "slash" || fieldText(e, "Slash") == nil || *fieldText(e, "Slash") != "no") {
			parts = append(parts, Component{Name: a, Attribute: true})
		}
	}
	if wanted(Component{Text: true}) && ownText(e.value) && (parent != "note" || e.name != "type") && !noteRelationsReportText(parent, e.name) && !pitchReportText(parent, e.name) && !formReportText(e) && !b.tempoReportText(e) && !b.performanceReportField(e, "#text") && !b.authoredReportField(e, "#text") {
		parts = append(parts, Component{Text: true})
	}
	seen := make(map[string]bool)
	var retained []*sourceElement
	for _, c := range e.children {
		if !wanted(Component{Name: c.name}) {
			continue
		}
		if layoutElements[Element{e.name, c.name}] || b.keptReportSource(c) {
			continue
		}
		if e.name == "note" || containers[Element{parent, e.name}] {
			retained = append(retained, c)
			continue
		}
		if b.reportRetained[c] {
			retained = append(retained, c)
			continue
		}
		b.consumeReportTree(c)
		if !seen[c.name] {
			seen[c.name] = true
			parts = append(parts, Component{Name: c.name})
		}
	}
	var out []Entry
	if len(parts) > 0 {
		base.Components = parts
		out = append(out, base)
	}
	for _, c := range retained {
		childBase := base
		childBase.Reason = 0
		if e.name == "note" && c.name == "grace" {
			childBase.Reason = base.Reason
		}
		childBase.Count = 1
		childBase.Components = nil
		out = append(out, b.remainingEntries(childBase, c, nil)...)
	}
	return out
}

func materialReportContainer(e *sourceElement) bool {
	if e.parent == nil {
		return false
	}
	if e.parent.name == "note" {
		switch e.name {
		case "type", "dot", "grace", "time-modification":
			return true
		}
	}
	return e.name == "slash" && e.parent.name == "measure-style"
}
