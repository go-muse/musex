package musicxml

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"

	gomusicxml "github.com/go-muse/musicxml"
)

func rhythmResolved() RhythmStatus { return RhythmStatus{Resolution: score.ResolutionResolved} }
func rhythmStatus(r score.StructureResolution, reason string, ids ...score.StructureID) RhythmStatus {
	var related []score.StructureID
	seen := make(map[score.StructureID]bool, len(ids))
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			related = append(related, id)
		}
	}
	return RhythmStatus{Resolution: r, Reason: reason, Related: related}
}
func rhythmUnit(typ *string, dots int, ids ...score.StructureID) (duration.Written, RhythmStatus) {
	if typ == nil && dots == 0 {
		return duration.Written{}, rhythmStatus(score.ResolutionMissing, "unit-missing", ids...)
	}
	if typ != nil {
		if base, ok := noteBases[gomusicxml.NoteTypeValue(*typ)]; ok {
			if w, err := duration.NewWritten(base, dots); err == nil {
				return w, rhythmResolved()
			}
		}
	}
	return duration.Written{}, rhythmStatus(score.ResolutionUnavailable, "unit-unavailable", ids...)
}
func countChildren(e *sourceElement, name string) int {
	n := 0
	for _, c := range e.children {
		if c.name == name {
			n++
		}
	}
	return n
}
func effectiveString(raw *string, fallback string, allowed ...string) (string, bool) {
	if raw == nil {
		return fallback, true
	}
	if slices.Contains(allowed, *raw) {
		return *raw, true
	}
	return "", false
}
func effectiveBool(raw *string) (bool, bool) {
	if raw == nil || *raw == "no" {
		return false, true
	}
	return *raw == "yes", *raw == "yes"
}
func effectiveNumber(raw *uint64, max uint64) uint64 {
	if raw == nil {
		return 1
	}
	if *raw > 0 && *raw <= max {
		return *raw
	}
	return 0
}
func (b *notationBuilder) rhythmScope(e *sourceElement) (score.StructureScope, RhythmStatus) {
	scope := score.StructureScope{Part: e.part.id, Staff: e.staff.Target}
	if selector := fieldText(e, "Number"); selector != nil {
		number, err := strconv.ParseUint(*selector, 10, 64)
		count := b.rhythmStaffCounts[e.id]
		if err != nil || number == 0 || count == 0 || number > count || scope.Staff == 0 {
			scope.Staff = 0
			return scope, rhythmStatus(score.ResolutionUnavailable, "scope-unavailable", e.id)
		}
	}
	return scope, rhythmResolved()
}

func timeComponents(e *sourceElement) []TimeComponent {
	var out []TimeComponent
	for _, c := range e.children {
		if c.name == "beats" || c.name == "beat-type" {
			out = append(out, TimeComponent{c.name, valueText(c.value)})
		}
	}
	return out
}
func rhythmInteger(s string) (int, string) {
	if s == "" {
		return 0, "meter-form-unsupported"
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, "meter-form-unsupported"
		}
	}
	v, err := strconv.ParseUint(s, 10, 63)
	if err != nil {
		return 0, "numeric-unavailable"
	}
	if v == 0 {
		return 0, "meter-form-unsupported"
	}
	return int(v), ""
}
func readMeter(cs []TimeComponent, senza *string, id score.StructureID) (meter.Meter, RhythmStatus) {
	if senza != nil {
		if len(cs) > 0 {
			return meter.Meter{}, rhythmStatus(score.ResolutionAmbiguous, "meter-conflict", id)
		}
		return meter.Meter{}, rhythmStatus(score.ResolutionUnavailable, "meter-senza-misura", id)
	}
	if len(cs) == 0 {
		return meter.Meter{}, rhythmStatus(score.ResolutionMissing, "meter-components-missing", id)
	}
	if len(cs)%2 != 0 {
		return meter.Meter{}, rhythmStatus(score.ResolutionUnavailable, "meter-form-unsupported", id)
	}
	var parts []meter.Meter
	for i := 0; i < len(cs); i += 2 {
		if cs[i].Kind != "beats" || cs[i+1].Kind != "beat-type" {
			return meter.Meter{}, rhythmStatus(score.ResolutionUnavailable, "meter-form-unsupported", id)
		}
		var adds []int
		for _, s := range strings.Split(cs[i].Value, "+") {
			v, reason := rhythmInteger(s)
			if reason != "" {
				return meter.Meter{}, rhythmStatus(score.ResolutionUnavailable, reason, id)
			}
			adds = append(adds, v)
		}
		den, reason := rhythmInteger(cs[i+1].Value)
		if reason != "" {
			return meter.Meter{}, rhythmStatus(score.ResolutionUnavailable, reason, id)
		}
		m, err := meter.NewAdditive(adds, den)
		if len(adds) == 1 {
			m, err = meter.New(adds[0], den)
		}
		if err != nil {
			return meter.Meter{}, rhythmStatus(score.ResolutionUnavailable, "numeric-unavailable", id)
		}
		parts = append(parts, m)
	}
	if len(parts) == 1 {
		return parts[0], rhythmResolved()
	}
	m, err := meter.NewSum(parts...)
	if err != nil {
		return meter.Meter{}, rhythmStatus(score.ResolutionUnavailable, "numeric-unavailable", id)
	}
	return m, rhythmResolved()
}
func timeDefaults(symbol, separator *string, senza bool, id score.StructureID) (string, string, RhythmStatus) {
	sym, ok := effectiveString(symbol, "normal", "normal", "common", "cut", "single-number", "note", "dotted-note")
	if senza {
		sym = ""
		ok = true
	}
	sep, sepOK := effectiveString(separator, "none", "none", "adjacent", "horizontal", "diagonal", "vertical")
	if !ok || !sepOK {
		return sym, sep, rhythmStatus(score.ResolutionUnavailable, "time-default-unavailable", id)
	}
	return sym, sep, rhythmResolved()
}
func (b *notationBuilder) rhythmTime(e *sourceElement) {
	t := TimeDeclaration{Node: e.id, Number: fieldText(e, "Number"), Point: copyPoint(e.point), Components: timeComponents(e), Symbol: fieldText(e, "Symbol"), Separator: fieldText(e, "Separator"), PrintObject: fieldText(e, "PrintObject"), SenzaMisura: directText(e, "senza-misura")}
	t.Scope, t.ScopeReading = b.rhythmScope(e)
	t.Meter, t.Reading = readMeter(t.Components, t.SenzaMisura, e.id)
	t.EffectiveSymbol, t.EffectiveSeparator, t.Defaults = timeDefaults(t.Symbol, t.Separator, t.SenzaMisura != nil, e.id)
	po, ok := effectiveString(t.PrintObject, "yes", "yes", "no")
	t.EffectivePrintObject = po == "yes"
	if !ok {
		t.Defaults = rhythmStatus(score.ResolutionUnavailable, "time-default-unavailable", e.id)
	}
	if c := e.child("interchangeable"); c != nil {
		a := &TimeAlternative{Components: timeComponents(c), Relation: directText(c, "time-relation"), Symbol: fieldText(c, "Symbol"), Separator: fieldText(c, "Separator")}
		a.Meter, a.Reading = readMeter(a.Components, nil, e.id)
		a.EffectiveSymbol, a.EffectiveSeparator, a.Defaults = timeDefaults(a.Symbol, a.Separator, false, e.id)
		t.Interchangeable = a
	}
	b.state.times = append(b.state.times, t)
}
func rhythmNote(e *sourceElement, m *NoteMaterial) {
	r := &m.Rhythm
	if tm := e.child("time-modification"); tm != nil {
		r.NormalType = directText(tm, "normal-type")
		r.NormalDots = countChildren(tm, "normal-dot")
	}
	r.NormalUnit, r.NormalReading = rhythmUnit(r.NormalType, r.NormalDots, e.id)
	r.WrittenReading = rhythmResolved()
	if !r.Written.IsSet() {
		r.WrittenReading = rhythmStatus(score.ResolutionUnavailable, "written-unavailable", e.id)
	} else if r.NormalType != nil || r.NormalDots > 0 {
		r.WrittenReading = rhythmStatus(score.ResolutionUnavailable, "written-normal-unit-uninterpreted", e.id)
	}
	n := NoteNotation{Stem: directText(e, "stem")}
	if h := e.child("notehead"); h != nil {
		n.Head = &NoteheadNotation{Value: valueText(h.value), Filled: fieldText(h, "Filled"), Parentheses: fieldText(h, "Parentheses"), SMuFL: fieldText(h, "SMuFL")}
	}
	if h := e.child("notehead-text"); h != nil {
		n.HeadText = &NoteheadTextNotation{}
		for _, c := range h.children {
			kind := LabelText
			if c.name == "accidental-text" {
				kind = LabelAccidental
			}
			n.HeadText.Tokens = append(n.HeadText.Tokens, NoteheadTextToken{Kind: kind, Text: valueText(c.value), SMuFL: fieldText(c, "SMuFL"), Lang: fieldText(c, "Lang"), Space: fieldText(c, "Space"), Direction: fieldText(c, "Dir"), Underline: fieldUint(c, "Underline"), Overline: fieldUint(c, "Overline"), LineThrough: fieldUint(c, "LineThrough"), Enclosure: fieldText(c, "Enclosure")})
		}
	}
	m.Notation = n
}
func rhythmPortion(e *sourceElement) *TupletPortion {
	if e == nil {
		return nil
	}
	return &TupletPortion{Number: directUintValue(e, "tuplet-number"), Type: directText(e, "tuplet-type"), Dots: countChildren(e, "tuplet-dot")}
}
func directUintValue(e *sourceElement, name string) *uint64 {
	c := e.child(name)
	if c == nil {
		return nil
	}
	s := valueText(c.value)
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return nil
	}
	return new(v)
}
func ancestor(e *sourceElement, name string) *sourceElement {
	for p := e.parent; p != nil; p = p.parent {
		if p.name == name {
			return p
		}
	}
	return nil
}
func (b *notationBuilder) rhythmBeam(e *sourceElement) {
	note := ancestor(e, "note")
	if note == nil {
		return
	}
	m := BeamMarker{Node: e.id, Note: note.id, Value: valueText(e.value), Number: fieldUint(e, "Number"), Fan: fieldText(e, "Fan"), Repeater: fieldText(e, "Repeater"), Defaults: rhythmResolved()}
	m.EffectiveNumber = effectiveNumber(m.Number, 8)
	var ok, ok2 bool
	m.EffectiveFan, ok = effectiveString(m.Fan, "none", "none", "accel", "rit")
	m.EffectiveRepeater, ok2 = effectiveBool(m.Repeater)
	if m.EffectiveNumber == 0 || !ok || !ok2 {
		m.Defaults = rhythmStatus(score.ResolutionUnavailable, "beam-default-unavailable", e.id)
	}
	b.state.beamMarkers = append(b.state.beamMarkers, m)
}
func (b *notationBuilder) rhythmMultipleRest(e *sourceElement) {
	owner := ancestor(e, "measure-style")
	if owner == nil {
		return
	}
	m := MultipleRestNotation{Node: e.id, Owner: owner.id, Count: 0, Number: fieldText(owner, "Number")}
	if v, err := strconv.ParseUint(valueText(e.value), 10, 64); err == nil {
		m.Count = v
	}
	if e.point != nil {
		m.Measure = e.point.Measure
	} else if me := ancestor(e, "measure"); me != nil {
		m.Measure = me.id
	}
	m.Scope, m.ScopeReading = b.rhythmScope(owner)
	m.Coverage = rhythmStatus(score.ResolutionUnavailable, "multiple-rest-measures-unavailable", e.id)
	ms := b.rhythmMeasures[e.part]
	start := slices.IndexFunc(ms, func(me MeasureNotation) bool { return me.Node == m.Measure })
	if start >= 0 && m.Count > 0 && m.Count <= uint64(len(ms)-start) {
		valid := true
		for _, me := range ms[start : start+int(m.Count)] {
			if me.Inferred {
				valid = false
				break
			}
		}
		if valid {
			for _, me := range ms[start : start+int(m.Count)] {
				m.Measures = append(m.Measures, me.Node)
			}
			m.Coverage = rhythmResolved()
		}
	}
	b.state.multipleRests = append(b.state.multipleRests, m)
}
func rhythmSlash(e *sourceElement) SlashProfile {
	p := SlashProfile{UseStems: fieldText(e, "UseStems"), UseDots: fieldText(e, "UseDots"), Type: directText(e, "slash-type"), Dots: countChildren(e, "slash-dot"), Defaults: rhythmResolved()}
	var ok, ok2 bool
	p.EffectiveUseStems, ok = effectiveBool(p.UseStems)
	dots, ok2 := effectiveBool(p.UseDots)
	p.EffectiveUseDots = !p.EffectiveUseStems && dots
	if !ok || !ok2 {
		p.Defaults = rhythmStatus(score.ResolutionUnavailable, "slash-default-unavailable", e.id)
	}
	for _, c := range e.children {
		if c.name == "except-voice" {
			p.ExceptVoices = append(p.ExceptVoices, valueText(c.value))
		}
	}
	p.DisplayUnit, p.DisplayReading = rhythmUnit(p.Type, p.Dots, e.id)
	if p.Type == nil {
		p.DisplayReading = rhythmStatus(score.ResolutionUnavailable, "slash-unit-meter-dependent", e.id)
	}
	return p
}
func (b *notationBuilder) rhythm() {
	b.rhythmNotes = make(map[rhythmNoteContext][]NoteMaterial)
	for _, m := range b.state.notes {
		if !m.Grace {
			e := b.byNode[m.Node]
			k := rhythmNoteContext{e.part.id, e.voice.Target, m.Cue}
			b.rhythmNotes[k] = append(b.rhythmNotes[k], m)
		}
	}
	b.rhythmMeasures = make(map[*notationPart][]MeasureNotation)
	for _, m := range b.state.measures {
		if e := b.byNode[m.Node]; e != nil {
			b.rhythmMeasures[e.part] = append(b.rhythmMeasures[e.part], m)
		}
	}
	b.rhythmStaffCounts = make(map[score.StructureID]uint64)
	counts := make(map[*notationPart]uint64)
	for _, p := range b.parts {
		counts[p] = 1
	}
	for _, e := range b.elements {
		if e.part == nil {
			continue
		}
		if e.name == "attributes" {
			if staves := e.child("staves"); staves != nil {
				v, err := strconv.ParseUint(valueText(staves.value), 10, 64)
				if err != nil {
					v = 0
				}
				counts[e.part] = v
			}
		}
		if e.name == "time" || e.name == "measure-style" {
			b.rhythmStaffCounts[e.id] = counts[e.part]
		}
	}
	b.state.rhythmVoiceNames = make(map[score.StructureID]string)
	for _, p := range b.parts {
		for name, id := range p.voices {
			b.state.rhythmVoiceNames[id] = name
		}
	}
	for i := range b.state.notes {
		m := &b.state.notes[i]
		rhythmNote(b.byNode[m.Node], m)
	}
	for i := range b.state.slashMarkers {
		m := &b.state.slashMarkers[i]
		m.Profile = rhythmSlash(b.byNode[m.Node])
	}
	for _, e := range b.elements {
		if e.part == nil {
			continue
		}
		switch e.name {
		case "time":
			b.rhythmTime(e)
		case "tuplet":
			if note := ancestor(e, "note"); note != nil {
				m := TupletMarker{Node: e.id, Note: note.id, Type: valueText(e.field("Type")), Number: fieldUint(e, "Number"), Actual: rhythmPortion(e.child("tuplet-actual")), Normal: rhythmPortion(e.child("tuplet-normal"))}
				m.EffectiveNumber = effectiveNumber(m.Number, 16)
				b.state.tupletMarkers = append(b.state.tupletMarkers, m)
			}
		case "beam":
			b.rhythmBeam(e)
		case "barline":
			m := BarlineNotation{Node: e.id, Location: fieldText(e, "Location"), Style: directText(e, "bar-style"), Point: copyPoint(e.point), Reading: rhythmResolved()}
			var ok bool
			m.EffectiveLocation, ok = effectiveString(m.Location, "right", "left", "right", "middle")
			if !ok {
				m.Reading = rhythmStatus(score.ResolutionUnavailable, "barline-location-unavailable", e.id)
			} else if m.EffectiveLocation == "middle" && m.Point == nil {
				m.Reading = rhythmStatus(score.ResolutionUnavailable, "position-unavailable", e.id)
			}
			b.state.barlines = append(b.state.barlines, m)
		case "multiple-rest":
			b.rhythmMultipleRest(e)
		}
	}
	b.rhythmTuplets()
	b.rhythmBeams()
}
func (b *notationBuilder) sourceOrder(a, z score.StructureID) int {
	return cmp.Compare(b.byNode[a].order, b.byNode[z].order)
}
