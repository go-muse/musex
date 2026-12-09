package musicxml

import (
	"slices"
	"strings"

	"github.com/go-muse/musex/score"
)

func authoredFamily(e *sourceElement) (string, *sourceElement) {
	if e.parent != nil && slices.Contains([]string{"attributes", "backup", "forward", "barline", "direction", "figure", "figured-bass", "harmony", "lyric", "notations", "note", "part-group"}, e.parent.name) && (e.name == "footnote" || e.name == "level") {
		return "editorial", e.parent
	}
	if e.name == "lyric-language" && e.parent != nil && e.parent.name == "defaults" {
		return "lyric-language", e.parent
	}
	if e.parent != nil && e.parent.name == "direction-type" {
		switch e.name {
		case "words", "symbol", "rehearsal":
			return "direction-text", ancestor(e, "direction")
		case "other-direction":
			return "other-direction", ancestor(e, "direction")
		}
	}
	if e.name == "other-notation" && e.parent != nil && e.parent.name == "notations" {
		return "other-notation", ancestor(e, "note")
	}
	for a := e; a != nil; a = a.parent {
		if slices.Contains([]string{"harmony", "lyric", "figured-bass"}, a.name) {
			// Frame contents belong exclusively to the established instrumental layer.
			if frame := ancestor(e, "frame"); frame != nil && frame != e {
				return "", nil
			}
			return a.name, a
		}
		if a.name == "note" || a.name == "direction" {
			break
		}
	}
	return "", nil
}
func (b *notationBuilder) authoredSource(e *sourceElement) {
	if e == nil || e.parent == nil {
		return
	}
	if e.id != 0 {
		if family, _ := authoredFamily(e); family == "" {
			return
		}
	}
	b.authoredSource(e.parent)
	wasNew := e.id == 0
	b.source(e, score.StructureAnnotation, e.parent.id)
	if wasNew {
		b.authoredNodeIndex[e.id] = len(b.data.Nodes) - 1
	}
	// Authored trees use the actual XML parent, even for an already materialized reading.
	b.data.Nodes[b.authoredNodeIndex[e.id]].Parent = e.parent.id
	b.occurrence(e)
	if e.part == nil {
		if _, ok := b.occurrences[e.id]; !ok {
			b.occurrences[e.id] = len(b.data.Occurrences)
			b.data.Occurrences = append(b.data.Occurrences, score.StructureOccurrence{Node: e.id})
		}
	}
}
func (b *notationBuilder) authoredPosition(e, owner *sourceElement) FormPosition {
	p := FormPosition{Reading: formUnavailable("authored-position-inapplicable", e.id)}
	if e.part == nil {
		return p
	}
	var f FormData
	for _, v := range b.state.forms {
		if v.Part == e.part.id {
			f = v
			break
		}
	}
	if owner == nil {
		owner = e
	}
	p = b.formPosition(owner, f)
	if owner.name == "harmony" {
		p.Source = copyPoint(owner.point)
		point := copyPoint(owner.point)
		if off := owner.child("offset"); off != nil {
			if owner.checked == nil || point == nil {
				point = nil
			} else if delta, err := notationDuration(off.value, owner.checked.divisions); err != nil {
				point = nil
			} else if sum, err := point.Offset.Add(delta); err != nil {
				point = nil
			} else {
				point.Offset = sum
			}
		}
		p.Boundary = formBoundaryAt(point, f)
		if p.Boundary == nil {
			p.Reading = formUnavailable("form-position-unavailable", owner.id)
		} else {
			p.Reading = formResolved()
		}
	}
	return p
}
func (b *notationBuilder) buildAuthored() {
	st := b.state
	b.authoredNodeIndex = make(map[score.StructureID]int)
	for i, nd := range b.data.Nodes {
		b.authoredNodeIndex[nd.ID] = i
	}
	st.authoredIndex = make(map[score.StructureID]int)
	st.authoredHarmonyIndex = make(map[score.StructureID]int)
	st.authoredLyricIndex = make(map[score.StructureID]int)
	st.authoredBassIndex = make(map[score.StructureID]int)
	for _, e := range b.elements {
		if family, _ := authoredFamily(e); family != "" {
			b.authoredSource(e)
		}
	}
	for _, e := range b.elements {
		family, owner := authoredFamily(e)
		if family == "" {
			continue
		}
		d := AuthoredDeclaration{Node: e.id, Kind: e.name, Family: family, Reading: formResolved()}
		if e.parent != nil {
			d.Parent = e.parent.id
		}
		if owner != nil {
			d.Owner = owner.id
		}
		if e.part != nil {
			d.Part = e.part.id
			d.Occurrence = score.StructureOccurrence{Node: e.id, Part: d.Part, Voice: e.voice, Staff: e.staff, Point: copyPoint(e.point)}
		} else {
			d.Occurrence.Node = e.id
		}
		if note := ancestor(e, "note"); note != nil {
			d.Note = note.id
		}
		posOwner := owner
		if d.Note != 0 {
			posOwner = b.byNode[d.Note]
		} else if family == "editorial" {
			posOwner = owner
		}
		d.Position = b.authoredPosition(e, posOwner)
		d.Position.Source = copyPoint(e.point)
		for a := e; a != nil; a = a.parent {
			if c, ok := st.formCondition(a.id); ok {
				d.Conditions = append(d.Conditions, c)
			}
		}
		slices.Reverse(d.Conditions)
		if owner != nil {
			for _, c := range owner.children {
				if c.name == "offset" {
					d.Offsets = append(d.Offsets, c.id)
				}
			}
		}
		if e.name == "frame" {
			d.Existing = append(d.Existing, "Frame")
		}
		if slices.ContainsFunc(st.tempoReadings, func(r TempoReading) bool { return r.Node == e.id }) {
			d.Existing = append(d.Existing, "TempoReading")
		}
		d.Fields = authoredFields(e)
		if !authoredShapeValid(e) {
			d.Reading = formUnavailable("authored-shape-invalid", d.Node)
		}
		for _, f := range d.Fields {
			if f.Raw != nil && f.Reading.Resolution != score.ResolutionResolved && d.Reading.Resolution == score.ResolutionResolved {
				d.Reading = f.Reading
			}
		}
		st.authoredIndex[e.id] = len(st.authored.Declarations)
		st.authored.Declarations = append(st.authored.Declarations, d)
	}
	for i := range st.authored.Declarations {
		d := &st.authored.Declarations[i]
		if parent := st.authoredDeclaration(d.Parent); parent != nil {
			parent.Children = append(parent.Children, d.Node)
		}
		root := true
		for a := b.byNode[d.Node].parent; a != nil; a = a.parent {
			if st.authoredDeclaration(a.id) != nil {
				root = false
				break
			}
		}
		if root {
			st.authored.Roots = append(st.authored.Roots, d.Node)
		}
	}
	b.authoredTextContext()
	for _, e := range b.elements {
		switch e.name {
		case "harmony":
			b.authoredHarmony(e)
		case "lyric":
			b.authoredLyric(e)
		case "figured-bass":
			b.authoredBass(e)
		}
	}
	// Bass descendants share its effective address, never its target's source occurrence.
	for i := range st.authored.Declarations {
		d := &st.authored.Declarations[i]
		if d.Family == "figured-bass" || d.Family == "editorial" {
			if bass := ancestor(b.byNode[d.Node], "figured-bass"); bass != nil {
				d.Position = st.authoredDeclaration(bass.id).Position
				d.Position.Source = copyPoint(b.byNode[d.Node].point)
			}
		}
	}
	b.buildAuthoredLinks()
	for _, d := range st.authored.Declarations {
		statuses := []FormStatus{d.Reading}
		for _, f := range d.Fields {
			if f.Raw != nil {
				statuses = append(statuses, f.Reading)
			}
		}
		for _, s := range statuses {
			if s.Reason == "authored-shape-invalid" || s.Reason == "authored-token-unknown" || strings.HasPrefix(s.Reason, "authored-number-") || s.Reason == "authored-arithmetic-limit" {
				b.problem(b.byNode[d.Node], s.Reason, s.Related...)
			}
		}
	}
}
func authoredShapeValid(e *sourceElement) bool {
	required := map[string][]string{"root": {"root-step"}, "bass": {"bass-step"}, "numeral": {"numeral-root"}, "numeral-key": {"numeral-fifths", "numeral-mode"}, "degree": {"degree-value", "degree-alter", "degree-type"}}
	for _, name := range required[e.name] {
		count := 0
		for _, c := range e.children {
			if c.name == name {
				count++
			}
		}
		if count != 1 {
			return false
		}
	}
	if e.name == "lyric-language" && e.attribute("xml:lang") == nil {
		return false
	}
	if e.name == "harmony" && authoredHarmonyMissingKind(e) {
		return false
	}
	if e.name == "figured-bass" && e.child("figure") == nil {
		return false
	}
	if e.name == "lyric" {
		text, alternate := false, 0
		for _, c := range e.children {
			if c.name == "text" {
				text = true
			}
			if c.name == "humming" || c.name == "laughing" {
				alternate++
			}
		}
		if alternate > 1 || alternate > 0 && text || !text && alternate == 0 && e.child("extend") == nil {
			return false
		}
	}
	return true
}

// Retrofitted intermediate XML parents may have been allocated after an
// existing reading. Structure requires parents before children, independent
// of numeric source identities and source-document order.
func (b *notationBuilder) authoredOrderNodes() {
	nodes := make(map[score.StructureID]score.StructureNode, len(b.data.Nodes))
	for _, nd := range b.data.Nodes {
		nodes[nd.ID] = nd
	}
	visited := make(map[score.StructureID]bool, len(nodes))
	ordered := make([]score.StructureNode, 0, len(nodes))
	var add func(score.StructureID)
	add = func(id score.StructureID) {
		if id == 0 || visited[id] {
			return
		}
		visited[id] = true
		nd := nodes[id]
		add(nd.Parent)
		ordered = append(ordered, nd)
	}
	for _, nd := range b.data.Nodes {
		add(nd.ID)
	}
	b.data.Nodes = ordered
}

// A missing kind belongs to the enclosing harmony because a grammatical
// harmony-chord has no independent source container.
func authoredHarmonyMissingKind(e *sourceElement) bool {
	pending := false
	for _, c := range e.children {
		switch c.name {
		case "root", "numeral", "function":
			if pending {
				return true
			}
			pending = true
		case "kind":
			pending = false
		case "inversion", "bass", "degree":
		default:
			if pending {
				return true
			}
		}
	}
	return pending
}

// Only actual local form/explicit-field failures participate in aggregate
// readings. Optional defaults and unresolved relationships remain independent.
func (b *notationBuilder) authoredActualReading(e *sourceElement) FormStatus {
	if d := b.state.authoredDeclaration(e.id); d != nil && d.Reading.Resolution != score.ResolutionResolved {
		return d.Reading
	}
	for _, c := range e.children {
		if reading := b.authoredActualReading(c); reading.Resolution != score.ResolutionResolved {
			return reading
		}
	}
	return formResolved()
}
