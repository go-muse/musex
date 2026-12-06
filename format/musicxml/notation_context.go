package musicxml

import (
	"math"
	"reflect"
	"strconv"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

func (b *notationBuilder) measure(e *sourceElement, p *notationPart, ordinal int, inferred bool) {
	assignSourceMeasure(e, ordinal)
	e.part = p
	b.source(e, score.StructureMeasure, p.id)
	p.measures[ordinal] = e
	meta := e
	if e.parent != nil && e.parent.name == "measure" {
		meta = e.parent
	}
	b.state.measures = append(b.state.measures, measureNotation(e, meta, inferred))
	cursor := fraction.Zero()
	div := fraction.Fraction{}
	if ordinal > 1 {
		div = pDivision(p)
	}
	var head *sourceElement
	for index, c := range e.children {
		if c.name == "attributes" {
			if d := c.child("divisions"); d != nil {
				div, _ = decimalNumber(d.value)
			}
			setDivision(p, div)
		}
		pos := cursor
		if c.name == "note" && c.child("chord") != nil && head != nil && head.point != nil {
			pos = head.point.Offset
		}
		point := &score.StructurePoint{Measure: e.id, Offset: pos}
		b.musical(c, e.id, p, point, div, 0, 0, nil)
		if c.name == "note" {
			p.notes[noteAddress{ordinal, index}] = c
			if c.child("chord") == nil {
				head = c
			} else if head != nil {
				b.chord(head, c)
			}
			if c.child("chord") == nil && c.child("grace") == nil {
				if d := c.child("duration"); d != nil {
					if length, err := notationDuration(d.value, div); err == nil {
						cursor, _ = cursor.Add(length)
					}
				}
			}
		}
		if c.name == "forward" || c.name == "backup" {
			if d := c.child("duration"); d != nil {
				if length, err := notationDuration(d.value, div); err == nil {
					if c.name == "backup" {
						cursor, _ = cursor.Sub(length)
					} else {
						cursor, _ = cursor.Add(length)
					}
				}
			}
		}
	}
}

// Divisions is local importing state, not published notation data.
func pDivision(p *notationPart) fraction.Fraction      { return p.divisions }
func setDivision(p *notationPart, d fraction.Fraction) { p.divisions = d }
func decimalNumber(v reflect.Value) (fraction.Fraction, error) {
	v = scalar(v)
	if v.IsValid() {
		if v.Kind() == reflect.Struct {
			v = scalar(v.FieldByName("Value"))
		}
		if v.IsValid() && (v.Kind() == reflect.Float64 || v.Kind() == reflect.Float32) {
			return decimal(v.Float())
		}
	}
	return fraction.Fraction{}, ErrNotation
}
func notationDuration(v reflect.Value, div fraction.Fraction) (fraction.Fraction, error) {
	d, err := decimalNumber(v)
	if err != nil {
		return d, err
	}
	q, err := d.Div(div)
	if err != nil {
		return q, err
	}
	return q.Div(fraction.FromInt(4))
}
func copyPoint(p *score.StructurePoint) *score.StructurePoint {
	if p == nil {
		return nil
	}
	return new(*p)
}
func (b *notationBuilder) musical(e *sourceElement, parent score.StructureID, p *notationPart, base *score.StructurePoint, div fraction.Fraction, owner, print score.StructureID, scopeParent *sourceElement) {
	e.part = p
	e.point = copyPoint(base)
	if !e.carrier() {
		p.order++
		if e.point != nil {
			e.point.Order = p.order
		}
		if scopeParent != nil {
			e.voice = parentBinding(scopeParent.voice, scopeParent.id)
			e.staff = parentBinding(scopeParent.staff, scopeParent.id)
		}
		for _, c := range e.children {
			b.musical(c, parent, p, e.point, div, owner, print, scopeParent)
		}
		return
	}
	kind := score.StructureAnnotation
	if e.name == "note" {
		kind = score.StructureEvent
		owner = p.id
	}
	if e.name == "print" {
		kind = score.StructurePrint
		owner = p.id
	}
	if e.name == "part-symbol" {
		kind = score.StructureGroup
		parent = p.id
	}
	b.source(e, kind, parent)
	p.order++
	if e.point != nil {
		e.point.Order = p.order
		if !e.point.Offset.IsValid() {
			e.point = nil
			b.problem(e, "position-unavailable")
		}
	}
	if e.name == "print" {
		print = e.id
	}
	if v := directText(e, "voice"); v != nil {
		e.voice = score.StructureBinding{Target: p.voices[*v], Origin: score.OriginExplicit}
	} else if scopeParent != nil {
		e.voice = parentBinding(scopeParent.voice, scopeParent.id)
	}
	if scopeParent != nil {
		e.staff = parentBinding(scopeParent.staff, scopeParent.id)
	}
	if e.name == "note" || e.name == "forward" || e.name == "direction" || e.name == "harmony" {
		e.staff = b.staffBinding(e, directUint(e, "staff"), e.name == "note")
	}
	decl := declarationKey(e)
	if decl != "" && decl != "direction" && decl != "sound" {
		e.voice = score.StructureBinding{}
		e.staff = score.StructureBinding{}
		if selector := fieldText(e, "Number"); selector != nil {
			number, err := strconv.ParseUint(*selector, 10, 64)
			if err != nil || number == 0 {
				e.staff = score.StructureBinding{Origin: score.OriginUnavailable}
				b.problem(e, "staff-unavailable")
			} else {
				e.staff = score.StructureBinding{Target: b.staff(p, number), Origin: score.OriginExplicit}
				if p.count != nil && number > *p.count {
					b.problem(e, "staff-outside-declaration", p.declaration)
				}
			}
		} else if decl == "clef" || decl == "staff-details" {
			e.staff = score.StructureBinding{Target: b.staff(p, 1), Origin: score.OriginDefault, Rule: "musicxml." + decl + ".number"}
		}
	}
	if e.name == "direction" || e.name == "sound" {
		off := e.child("offset")
		if off != nil {
			if d, err := notationDuration(off.value, div); err == nil && e.point != nil {
				v, err := base.Offset.Add(d)
				if err == nil {
					e.point.Offset = v
				} else {
					e.point = nil
					b.problem(e, "position-unavailable")
				}
			} else {
				e.point = nil
				b.problem(e, "position-unavailable")
			}
		}
	}
	if e.name == "offset" {
		var value *fraction.Fraction
		if d, err := notationDuration(e.value, div); err == nil {
			value = new(d)
		} else {
			b.problem(e, "position-unavailable")
		}
		b.state.offsets = append(b.state.offsets, StructureOffset{Node: e.id, Value: value, Sound: fieldBool(e, "Sound")})
	}
	b.occurrence(e)
	b.label(e, owner, print)
	b.structuralDTO(e)
	if decl != "" {
		b.declaration(e, decl)
	}
	if e.name == "part-symbol" {
		b.staffGroup(e)
	}
	childScope := scopeParent
	if e.name == "note" || e.name == "direction" || e.name == "harmony" {
		childScope = e
	}
	for _, c := range e.children {
		childBase := e.point
		if e.name == "direction" && c.name == "sound" {
			childBase = copyPoint(base)
			// A direction offset is a sound offset only with an explicit yes.
			if c.child("offset") == nil {
				if off := e.child("offset"); off != nil {
					if sound := fieldBool(off, "Sound"); sound != nil && *sound {
						childBase = e.point
					}
				}
			}
		}
		b.musical(c, e.id, p, childBase, div, owner, print, childScope)
	}
}
func parentBinding(parent score.StructureBinding, id score.StructureID) score.StructureBinding {
	if parent.Target != 0 {
		return score.StructureBinding{Target: parent.Target, Origin: score.OriginDerived, Rule: "musicxml.scope.parent", Evidence: []score.StructureID{id}}
	}
	if parent.Origin == score.OriginUnavailable {
		return score.StructureBinding{Origin: score.OriginUnavailable, Evidence: []score.StructureID{id}}
	}
	return score.StructureBinding{}
}
func (b *notationBuilder) staffBinding(e *sourceElement, number *uint64, isNote bool) score.StructureBinding {
	p := e.part
	if number != nil {
		if *number > 0 {
			id := b.staff(p, *number)
			if p.count != nil && *number > *p.count {
				b.problem(e, "staff-outside-declaration", p.declaration)
			}
			return score.StructureBinding{Target: id, Origin: score.OriginExplicit}
		}
		b.problem(e, "staff-unavailable")
		return score.StructureBinding{Origin: score.OriginUnavailable}
	}
	if p.count != nil && *p.count == 1 {
		return score.StructureBinding{Target: b.staff(p, 1), Origin: score.OriginDefault, Rule: "musicxml.staff.single"}
	}
	if isNote {
		evidence := []score.StructureID{e.id}
		if p.declaration != 0 {
			evidence = append(evidence, p.declaration)
		}
		return score.StructureBinding{Target: b.staff(p, 1), Origin: score.OriginDerived, Rule: "musicxml.note-staff.r24i", Evidence: evidence}
	}
	b.problem(e, "staff-unavailable")
	return score.StructureBinding{Origin: score.OriginUnavailable}
}
func declarationKey(e *sourceElement) string {
	switch e.name {
	case "staves", "instruments", "key", "time", "clef", "transpose", "staff-details", "measure-style", "direction", "sound":
		return e.name
	case "directive":
		if e.parent != nil && e.parent.name == "attributes" {
			return "attributes-directive"
		}
	}
	return ""
}
func declarationPresence(e *sourceElement, key string) score.StructurePresence {
	fields := map[string][]string{
		"key": {"Cancel", "Fifths", "Mode", "Content", "KeyOctave"}, "time": {"Content", "Interchangeable", "SenzaMisura"}, "clef": {"Sign", "Line", "ClefOctaveChange", "Additional"}, "staff-details": {"StaffType", "StaffLines", "Capo", "StaffTuning"}, "measure-style": {"MultipleRest", "MeasureRepeat", "BeatRepeat", "Slash"}, "direction": {"DirectionType", "Sound", "Listening", "Footnote", "Level"}, "sound": {"Content", "Swing", "Tempo", "Dynamics", "Dacapo", "Segno", "Dalsegno", "Coda", "Tocoda", "ForwardRepeat", "Fine", "TimeOnly", "Pizzicato", "Pan", "Elevation", "DamperPedal", "SoftPedal", "SostenutoPedal"}}
	if key == "staves" || key == "instruments" || key == "transpose" {
		return score.PresenceValue
	}
	if key == "attributes-directive" {
		if valueText(e.value) != "" {
			return score.PresenceValue
		}
		return score.PresenceEmpty
	}
	for _, f := range fields[key] {
		v := e.field(f)
		if v.IsValid() && present(v) {
			return score.PresenceValue
		}
	}
	return score.PresenceEmpty
}
func (b *notationBuilder) declaration(e *sourceElement, key string) {
	d := StructureDeclaration{Node: e.id, Key: key, Number: fieldText(e, "Number")}
	interpreted := false
	if key == "staves" || key == "instruments" {
		v := scalar(e.value)
		if v.IsValid() && v.Kind() == reflect.Uint64 {
			d.Count = new(v.Uint())
			interpreted = *d.Count > 0 && *d.Count <= math.MaxInt
		}
		if !interpreted {
			b.problem(e, "value-unavailable")
		}
	}
	b.state.declarations = append(b.state.declarations, d)
	if key == "staves" {
		e.part.declaration = e.id
		if interpreted {
			e.part.count = new(*d.Count)
			for i := uint64(1); i <= *d.Count; i++ {
				b.staff(e.part, i)
			}
		} else {
			e.part.count = nil
		}
	}
	if e.point == nil || e.voice.Origin == score.OriginUnavailable || e.staff.Origin == score.OriginUnavailable {
		return
	}
	b.contextIndex[e.id] = len(b.data.Context)
	b.data.Context = append(b.data.Context, score.ContextChange{Node: e.id, Key: key, Scope: score.StructureScope{Part: e.part.id, Voice: e.voice.Target, Staff: e.staff.Target}, Point: *e.point, Presence: declarationPresence(e, key), Interpreted: interpreted})
}
func (b *notationBuilder) chord(head, member *sourceElement) {
	b.chordHeads[member.id] = head.id
	if i, ok := b.chordRelations[head.id]; ok {
		b.data.Relations[i].Targets = append(b.data.Relations[i].Targets, member.id)
		return
	}
	b.chordRelations[head.id] = len(b.data.Relations)
	b.relation(head.id, score.RelationChord, score.ResolutionResolved, []score.StructureID{member.id})
}
func (b *notationBuilder) staffGroup(e *sourceElement) {
	top, bottom := fieldUint(e, "TopStaff"), fieldUint(e, "BottomStaff")
	b.state.staffGroups = append(b.state.staffGroups, StaffGroup{Node: e.id, TopStaff: top, BottomStaff: bottom})
	var targets []score.StructureID
	valid := false
	lo, hi := uint64(1), uint64(0)
	if top == nil && bottom == nil {
		if e.part.count != nil {
			hi = *e.part.count
			valid = hi > 0
		}
	} else if top != nil && bottom != nil {
		lo, hi = *top, *bottom
		valid = lo > 0 && lo <= hi
	}
	if valid {
		for i := lo; ; i++ {
			targets = append(targets, b.staff(e.part, i))
			if e.part.count != nil && i > *e.part.count {
				b.problem(e, "staff-outside-declaration", e.part.declaration)
			}
			if i == hi {
				break
			}
		}
		b.relation(e.id, score.RelationMembership, score.ResolutionResolved, targets)
	} else {
		b.relation(e.id, score.RelationMembership, score.ResolutionUnavailable, nil)
		b.problem(e, "reference-unavailable")
	}
}

func assignSourceMeasure(e *sourceElement, ordinal int) {
	e.measure = ordinal
	for _, c := range e.children {
		assignSourceMeasure(c, ordinal)
	}
}
