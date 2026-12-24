package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

func (n *Notation) Tempos(part score.StructureID) (TempoData, error) {
	if !n.IsSet() {
		return TempoData{}, ErrNotation
	}
	nd, ok, e := n.state.structure.Node(part)
	if e != nil || !ok || nd.Kind != score.StructurePart {
		return TempoData{}, ErrNotation
	}
	out := TempoData{Part: part}
	for i, d := range n.state.tempoDeclarations {
		if d.Part == part {
			out.Declarations = append(out.Declarations, d)
			out.Readings = append(out.Readings, n.state.tempoReadings[i])
		}
	}
	return notationCopy(out), nil
}
func (n *Notation) TempoReading(node score.StructureID) (TempoReading, error) {
	if n.IsSet() {
		for _, r := range n.state.tempoReadings {
			if r.Node == node {
				return notationCopy(r), nil
			}
		}
	}
	return TempoReading{}, ErrNotation
}
func (b *notationBuilder) tempoComponent(e *sourceElement, parent score.StructureID) TempoComponent {
	b.source(e, score.StructureAnnotation, parent)
	b.occurrence(e)
	c := TempoComponent{Node: e.id, Kind: e.name}
	switch e.name {
	case "beat-unit", "metronome-type", "normal-type", "per-minute", "metronome-relation", "metronome-beam":
		c.Text = new(valueText(e.value))
	}
	switch e.name {
	case "actual-notes", "normal-notes":
		c.Value = new(scalar(e.value).Uint())
	case "metronome-beam":
		c.Number = fieldUint(e, "Number")
	case "metronome-tied":
		c.Type = fieldText(e, "Type")
	case "metronome-tuplet":
		c.Type = fieldText(e, "Type")
		c.Bracket = fieldText(e, "Bracket")
		c.ShowNumber = fieldText(e, "ShowNumber")
		if c.Bracket != nil && !slices.Contains([]string{"yes", "no"}, *c.Bracket) || c.ShowNumber != nil && !slices.Contains([]string{"actual", "both", "none"}, *c.ShowNumber) {
			// Presentation uncertainty belongs to this marker; it does not
			// change an independently established actual/normal ratio.
			b.problem(e, "tempo-structure-invalid", e.id)
		}
	}
	for _, ch := range e.children {
		c.Children = append(c.Children, b.tempoComponent(ch, e.id))
	}
	return c
}
func (b *notationBuilder) buildTempos() {
	for _, e := range b.elements {
		if e.part == nil {
			continue
		}
		var r TempoReading
		switch e.name {
		case "sound":
			if fieldFloat(e, "Tempo") == nil {
				continue
			}
		case "metronome":
			if ancestor(e, "direction") == nil {
				continue
			}
		case "words":
			var ok bool
			r, ok = readTempoWords(valueText(e.value))
			if !ok {
				continue
			}
		default:
			continue
		}
		owner := e
		if e.name != "sound" {
			owner = ancestor(e, "direction")
		}
		if owner == nil {
			continue
		}
		b.source(e, score.StructureAnnotation, owner.id)
		b.occurrence(e)
		d := TempoDeclaration{Node: e.id, Owner: owner.id, Part: e.part.id, Kind: e.name, Scope: score.StructureScope{Part: e.part.id, Voice: owner.voice.Target, Staff: owner.staff.Target}, Address: formResolved()}
		if owner.voice.Origin == score.OriginUnavailable || owner.staff.Origin == score.OriginUnavailable {
			d.Address = formUnavailable("tempo-scope-unavailable", e.id)
		}
		dir := ancestor(e, "direction")
		var f FormData
		for _, v := range b.state.forms {
			if v.Part == d.Part {
				f = v
				break
			}
		}
		d.Position = b.formPosition(owner, f)
		if e.name == "sound" {
			for _, fc := range f.Carriers {
				if fc.Node == e.id {
					d.Position = fc.Position
					break
				}
			}
			d.Sound = fieldFloat(e, "Tempo")
			if c, ok := b.state.formCondition(e.id); ok {
				d.Condition = &c
			}
			r = readTempoSound(e.exactNumber("@tempo"))
		}
		for _, o := range b.state.offsets {
			oe := b.byNode[o.Node]
			if oe != nil && (oe.parent == owner || dir != nil && oe.parent == dir) {
				d.Offsets = append(d.Offsets, o.Node)
			}
		}
		if e.name == "metronome" {
			d.Metronome = &MetronomeNotation{Parentheses: fieldText(e, "Parentheses"), PrintObject: fieldText(e, "PrintObject")}
			for _, c := range e.children {
				d.Metronome.Content = append(d.Metronome.Content, b.tempoComponent(c, e.id))
			}
			r = readMetronome(*d.Metronome)
		}
		if e.name == "words" {
			d.Words = new(valueText(e.value))
		}
		r.Node = e.id
		b.state.tempoDeclarations = append(b.state.tempoDeclarations, d)
		b.state.tempoReadings = append(b.state.tempoReadings, r)
		statuses := []FormStatus{r.Reading, r.Number.Reading, r.RelationReading}
		for _, side := range r.Sides {
			statuses = append(statuses, side.Reading)
			for _, v := range side.Values {
				statuses = append(statuses, v.Reading)
			}
			for _, v := range side.Links {
				statuses = append(statuses, v.Reading)
			}
		}
		for _, s := range statuses {
			if s.Resolution != score.ResolutionResolved && s.Reason != "" {
				b.problem(e, s.Reason, s.Related...)
			}
		}
	}
	slices.SortStableFunc(b.state.tempoDeclarations, func(a, c TempoDeclaration) int { return b.sourceOrder(a.Node, c.Node) })
	slices.SortStableFunc(b.state.tempoReadings, func(a, c TempoReading) int { return b.sourceOrder(a.Node, c.Node) })
}
