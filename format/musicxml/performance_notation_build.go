package musicxml

import (
	"cmp"
	"reflect"
	"slices"
	"strings"

	"github.com/go-muse/musex/score"
)

type performanceNotationState struct {
	performanceDeclarations []PerformanceDeclaration
	performanceLinks        []PerformanceLink
	performanceIndex        map[score.StructureID]int
}

// PerformanceNotation returns the detached performance declarations of a source part.
func (n *Notation) PerformanceNotation(part score.StructureID) (PerformanceNotationData, error) {
	if !n.IsSet() {
		return PerformanceNotationData{}, ErrNotation
	}
	nd, ok, e := n.state.structure.Node(part)
	if e != nil || !ok || nd.Kind != score.StructurePart {
		return PerformanceNotationData{}, ErrNotation
	}
	out := PerformanceNotationData{Part: part}
	for _, d := range n.state.performanceDeclarations {
		if d.Part == part {
			out.Declarations = append(out.Declarations, d)
			root := true
			for p := d.Parent; p != 0; {
				if _, ok := n.state.performanceIndex[p]; ok {
					root = false
					break
				}
				v, ok, _ := n.state.structure.Node(p)
				if !ok {
					break
				}
				p = v.Parent
			}
			if root {
				out.Roots = append(out.Roots, d.Node)
			}
		}
	}
	for _, l := range n.state.performanceLinks {
		if l.Part == part {
			out.Links = append(out.Links, l)
		}
	}
	return notationCopy(out), nil
}

// PerformanceDeclaration returns one occurrence without exposing snapshot storage.
func (n *Notation) PerformanceDeclaration(node score.StructureID) (PerformanceDeclaration, error) {
	if n.IsSet() {
		if i, ok := n.state.performanceIndex[node]; ok {
			return notationCopy(n.state.performanceDeclarations[i]), nil
		}
	}
	return PerformanceDeclaration{}, ErrNotation
}

func performanceFamily(e *sourceElement) string {
	for a := e; a != nil; a = a.parent {
		switch a.name {
		case "note", "sound", "dynamics", "wedge", "pedal", "articulations", "ornaments", "technical", "play", "listen", "listening", "swing", "instrument-change", "midi-device", "midi-instrument", "harp-pedals", "damp", "damp-all", "string-mute", "principal-voice", "percussion", "accordion-registration":
			return a.name
		case "barline":
			if e.name == "wavy-line" {
				return "ornaments"
			}
		}
	}
	return ""
}
func performanceRoot(e *sourceElement) bool {
	p := ""
	if e.parent != nil {
		p = e.parent.name
	}
	switch e.name {
	case "note":
		for _, a := range []string{"attack", "release", "dynamics", "end-dynamics", "pizzicato"} {
			if e.attribute(a) != nil {
				return true
			}
		}
		return false
	case "sound":
		for _, a := range []string{"dynamics", "pizzicato", "pan", "elevation", "damper-pedal", "soft-pedal", "sostenuto-pedal", "divisions"} {
			if e.attribute(a) != nil {
				return true
			}
		}
		for _, c := range e.children {
			if slices.Contains([]string{"play", "swing", "instrument-change", "midi-device", "midi-instrument"}, c.name) {
				return true
			}
		}
		return false
	case "dynamics":
		return p == "notations" || p == "direction-type"
	case "articulations", "ornaments", "technical":
		return p == "notations"
	case "swing":
		return p == "sound"
	case "play", "listen", "listening", "instrument-change", "midi-device", "midi-instrument":
		return true
	case "wavy-line":
		return p == "barline"
	case "wedge", "pedal", "harp-pedals", "damp", "damp-all", "string-mute", "principal-voice", "percussion", "accordion-registration":
		return p == "direction-type"
	}
	return false
}
func performanceIncluded(e *sourceElement) bool {
	if performanceRoot(e) {
		return true
	}
	for a := e.parent; a != nil; a = a.parent {
		if performanceRoot(a) && a.name != "note" && a.name != "sound" {
			return true
		}
		if a.name == "note" || a.name == "sound" {
			return false
		}
	}
	return false
}
func (b *notationBuilder) performanceSource(e *sourceElement) {
	if e.id != 0 {
		return
	}
	if e.parent == nil {
		return
	}
	b.performanceSource(e.parent)
	b.source(e, score.StructureAnnotation, e.parent.id)
	b.occurrence(e)
}
func (b *notationBuilder) buildPerformanceNotation() {
	st := b.state
	st.performanceIndex = make(map[score.StructureID]int)
	for _, e := range b.elements {
		if e.part == nil || !performanceIncluded(e) {
			continue
		}
		b.performanceSource(e)
		d := PerformanceDeclaration{Node: e.id, Kind: e.name, Family: performanceFamily(e), Part: e.part.id, Reading: formResolved(), Effect: formUnavailable("performance-effect-unspecified", e.id)}
		if e.parent != nil {
			d.Parent = e.parent.id
		}
		owner := e
		for owner != nil && !slices.Contains([]string{"note", "sound", "listening", "direction", "barline"}, owner.name) {
			owner = owner.parent
		}
		if owner != nil {
			d.Owner = owner.id
		}
		if no := ancestor(e, "note"); no != nil {
			d.Note = no.id
		}
		if e.name == "note" {
			d.Note = e.id
		}
		initial := ancestor(e, "score-part") != nil
		if initial {
			d.Owner = d.Part
		} else if owner != nil {
			for _, f := range st.forms {
				if f.Part == d.Part {
					d.Position = b.formPosition(owner, f)
					for _, c := range f.Carriers {
						if c.Node == owner.id {
							d.Position = c.Position
						}
					}
					break
				}
			}
		}
		d.Address = PerformanceAddress{Scope: score.StructureScope{Part: d.Part}, Reading: formResolved()}
		if owner != nil {
			d.Address.Scope.Voice = owner.voice.Target
			d.Address.Scope.Staff = owner.staff.Target
			if owner.voice.Origin == score.OriginUnavailable || owner.staff.Origin == score.OriginUnavailable {
				d.Address.Reading = formUnavailable("performance-scope-unavailable", e.id)
			}
		}
		// Conditions belong to every applicable ancestor, independently of
		// which carrier supplies the closest instrument restriction.
		for a := e; a != nil && a.part == e.part; a = a.parent {
			if c, ok := st.formCondition(a.id); ok {
				d.Conditions = append(d.Conditions, c)
			}
		}
		for a := e; a != nil && a.part == e.part; a = a.parent {
			if slices.Contains([]string{"play", "midi-device", "midi-instrument", "instrument-change"}, a.name) {
				if a.name == "play" && a.attribute("id") != nil {
					_, targets, status := b.instrumentAddress(a)
					d.Address.Instruments = targets
					if d.Address.Reading.Resolution == score.ResolutionResolved {
						d.Address.Reading = formPitch(status)
					}
				}
				for _, s := range st.instrumentStates {
					if s.Node == a.id {
						d.Address.Instruments = slices.Clone(s.Targets)
						if d.Address.Reading.Resolution == score.ResolutionResolved {
							d.Address.Reading = formPitch(s.Address)
						}
						break
					}
				}
				break
			}
		}
		if d.Note != 0 {
			if c, ok := st.formCondition(d.Note); ok && !slices.ContainsFunc(d.Conditions, func(x PassCondition) bool { return x.Node == c.Node }) {
				d.Conditions = append(d.Conditions, c)
			}
		}
		for a := e; a != nil && a.part == e.part; a = a.parent {
			if raw := a.attribute("player"); raw != nil {
				for _, id := range b.definitions[*raw] {
					nd := b.byNode[id]
					if nd != nil && nd.part == e.part && nd.name == "player" {
						d.Address.Players = append(d.Address.Players, id)
					}
				}
				if len(d.Address.Players) != 1 {
					d.Address.Reading = formUnavailable("performance-scope-unavailable", a.id)
				}
				break
			}
			if a.name == "note" || a.name == "sound" || a.name == "listening" {
				break
			}
		}
		if !initial {
			for _, o := range st.offsets {
				oe := b.byNode[o.Node]
				if oe != nil && owner != nil && (oe.parent == owner || ancestor(owner, "direction") != nil && oe.parent == ancestor(owner, "direction")) {
					d.Offsets = append(d.Offsets, o.Node)
				}
			}
		}
		switch e.name {
		case "instrument-change", "midi-device", "midi-instrument":
			d.Existing = "InstrumentState"
		case "harmonic":
			d.Existing = "Harmonics"
		case "string", "fret":
			if d.Family == "technical" {
				d.Existing = "TechnicalPositions"
			}
		case "fingering":
			d.Existing = "Fingerings"
		}
		d.Fields = performanceReadFields(e)
		if !performanceShapeValid(e) {
			d.Reading = formUnavailable("performance-shape-invalid", d.Node)
		}
		if e.name == "wavy-line" && e.parent.name == "barline" && valueText(e.field("Type")) != "continue" {
			d.Reading = formUnavailable("performance-shape-invalid", d.Node)
		}
		for _, f := range d.Fields {
			if f.Reading.Resolution != score.ResolutionResolved && d.Reading.Resolution == score.ResolutionResolved {
				d.Reading = f.Reading
			}
		}
		st.performanceIndex[d.Node] = len(st.performanceDeclarations)
		st.performanceDeclarations = append(st.performanceDeclarations, d)
	}
	for i := range st.performanceDeclarations {
		d := &st.performanceDeclarations[i]
		if j, ok := st.performanceIndex[d.Parent]; ok {
			st.performanceDeclarations[j].Children = append(st.performanceDeclarations[j].Children, d.Node)
		}
		slices.SortStableFunc(d.Conditions, func(a, z PassCondition) int { return b.sourceOrder(a.Node, z.Node) })
	}
	b.buildPerformanceLinks()
	b.performanceWedgeFields()
	for _, d := range st.performanceDeclarations {
		for _, s := range append([]FormStatus{d.Reading}, performanceFieldStatuses(d.Fields)...) {
			if strings.HasPrefix(s.Reason, "performance-") && s.Reason != "performance-default-conflict" && s.Reason != "performance-field-inapplicable" && s.Reason != "performance-field-context-unavailable" {
				b.problem(b.byNode[d.Node], s.Reason, s.Related...)
			}
		}
	}
	for _, l := range st.performanceLinks {
		if l.Endpoints.Resolution != score.ResolutionResolved {
			for _, id := range l.Markers {
				b.problem(b.byNode[id], l.Endpoints.Reason, l.Markers...)
			}
		}
	}
}
func performanceFieldStatuses(fs []PerformanceField) []FormStatus {
	var out []FormStatus
	for _, f := range fs {
		out = append(out, f.Reading)
	}
	return out
}
func performanceField(d PerformanceDeclaration, name string) *PerformanceField {
	for _, f := range d.Fields {
		if f.Name == name {
			return &f
		}
	}
	return nil
}
func performanceToken(d PerformanceDeclaration, name string) string {
	f := performanceField(d, name)
	if f != nil && f.Value != nil {
		return f.Value.Text
	}
	return ""
}
func performanceType(e *sourceElement) string {
	if e.name == "note" {
		return "note"
	}
	// These scalar bases also occur in virtual-instrument-data groups,
	// whose element declarations are not expanded in the container model.
	switch e.name {
	case "with-bar", "instrument-name", "instrument-abbreviation", "instrument-sound", "virtual-library", "virtual-name":
		return "xs:string"
	}
	if e.parent != nil {
		p := performanceType(e.parent)
		s := performanceSchemas[p]
		for _, token := range strings.FieldsFunc(s.Model, func(r rune) bool { return r == '(' || r == ')' || r == ';' }) {
			name, rest, ok := strings.Cut(token, ":")
			if ok && name == e.name {
				typ, _, _ := strings.Cut(rest, "[")
				return typ
			}
		}
	}
	v := scalar(e.value)
	if v.IsValid() {
		name := v.Type().Name()
		if name != "" {
			return kebab(name)
		}
	}
	return "xs:string"
}
func performanceRaw(v reflect.Value) *PerformanceScalar {
	v = scalar(v)
	if !v.IsValid() {
		return nil
	}
	if v.Kind() == reflect.Struct {
		v = scalar(v.FieldByName("Value"))
		if !v.IsValid() {
			return nil
		}
	}
	r := &PerformanceScalar{}
	switch v.Kind() {
	case reflect.String:
		r.Kind = "text"
		r.Text = v.String()
	case reflect.Float32, reflect.Float64:
		r.Kind = "decimal"
		r.Decimal = v.Float()
	case reflect.Int, reflect.Int64, reflect.Int32:
		r.Kind = "integer"
		r.Integer = v.Int()
	case reflect.Uint, reflect.Uint64, reflect.Uint32:
		r.Kind = "unsigned"
		r.Unsigned = v.Uint()
	case reflect.Bool:
		r.Kind = "boolean"
		r.Boolean = v.Bool()
	default:
		return nil
	}
	return r
}
func performanceSchemaBase(t string) string {
	for range 12 {
		s, ok := performanceSchemas[t]
		if !ok || s.Base == "" {
			return t
		}
		t = s.Base
	}
	return t
}
func performanceReadFields(e *sourceElement) []PerformanceField {
	typ := performanceType(e)
	schema := performanceSchemas[typ]
	attrs := schema.Attrs
	if e.name == "note" {
		attrs = map[string]performanceAttribute{"attack": {"divisions", ""}, "release": {"divisions", ""}, "dynamics": {"non-negative-decimal", ""}, "end-dynamics": {"non-negative-decimal", ""}, "pizzicato": {"yes-no", ""}}
	}
	defaults := performanceDefaults(e, typ)
	var out []PerformanceField
	v := scalar(e.value)
	meta := metaOf(v.Type())
	for name, a := range attrs {
		if e.name == "sound" && !slices.Contains([]string{"dynamics", "pizzicato", "pan", "elevation", "damper-pedal", "soft-pedal", "sostenuto-pedal", "divisions"}, name) {
			continue
		}
		var raw *PerformanceScalar
		if meta != nil {
			for _, f := range meta.attrs {
				if f.name == name {
					raw = performanceRaw(v.FieldByIndex(f.index))
					break
				}
			}
		}
		def, basis := a.Default, "xsd-default"
		if x, ok := defaults[name]; ok && def == "" {
			def = x
			basis = "text-default"
		}
		if raw == nil && def == "" {
			continue
		}
		f := PerformanceField{Name: "@" + name, SchemaType: a.Type, Role: performanceRole(e, name, a.Type), Raw: raw, Basis: "explicit", Reading: formResolved()}
		if raw == nil {
			f.Basis = basis
		}
		if def == "$conflict" && raw == nil {
			f.Basis = "unavailable"
			f.Reading = formStatus(score.ResolutionAmbiguous, "performance-default-conflict", e.id)
		} else {
			input := raw
			if input == nil {
				input = &PerformanceScalar{Kind: "text", Text: def}
			}
			f.Value, f.Reading = performanceReadValue(e, name, a.Type, input)
		}
		out = append(out, f)
	}
	base := performanceSchemaBase(typ)
	if schema.Base != "" || meta == nil || ownText(e.value) {
		if raw := performanceRaw(e.value); raw != nil {
			f := PerformanceField{Name: "#text", SchemaType: base, Role: performanceRole(e, "#text", base), Raw: raw, Basis: "explicit"}
			f.Value, f.Reading = performanceReadValue(e, "#text", base, raw)
			out = append(out, f)
		}
	}
	if e.name == "swing" {
		out = append(out, performanceSwingField(e))
	}
	for i := range out {
		f := &out[i]
		if (e.name == "tremolo" && f.Name == "@smufl" && valueText(e.field("Type")) != "unmeasured") || (e.name == "tap" && f.Name == "@hand" && valueText(e.value) != "") {
			f.Value = nil
			f.Basis = "unavailable"
			f.Reading = formUnavailable("performance-field-inapplicable", e.id)
		}
	}
	slices.SortFunc(out, func(a, z PerformanceField) int { return cmp.Compare(a.Name, z.Name) })
	return out
}
