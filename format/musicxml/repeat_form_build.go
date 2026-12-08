package musicxml

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

type formContext struct {
	Value    ContextVisit
	Position FormPosition
	Initial  bool
}
type formState struct {
	formConditions map[score.StructureID]PassCondition
	forms          []FormData
	formContexts   []formContext
}

func formResolved() FormStatus { return FormStatus{Resolution: score.ResolutionResolved} }
func formUnavailable(reason string, ids ...score.StructureID) FormStatus {
	return formStatus(score.ResolutionUnavailable, reason, ids...)
}
func formStatus(r score.StructureResolution, reason string, ids ...score.StructureID) FormStatus {
	var out []score.StructureID
	for _, id := range ids {
		if id != 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return FormStatus{r, reason, out}
}
func formPitch(s PitchStatus) FormStatus {
	return FormStatus{s.Resolution, s.Reason, slices.Clone(s.Related)}
}
func formPasses(raw *string, strict bool) ([]uint64, bool) {
	if raw == nil {
		return nil, true
	}
	var out []uint64
	for _, token := range strings.Split(*raw, ",") {
		token = strings.TrimSpace(token)
		if token == "" || token[0] == '0' {
			return nil, false
		}
		for _, c := range token {
			if c < '0' || c > '9' {
				return nil, false
			}
		}
		v, err := strconv.ParseUint(token, 10, 64)
		if err != nil || v == 0 || (strict && len(out) > 0 && v <= out[len(out)-1]) {
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
}
func (n *Notation) Form(part score.StructureID) (FormData, error) {
	if !n.IsSet() {
		return FormData{}, ErrNotation
	}
	for _, v := range n.state.forms {
		if v.Part == part {
			return notationCopy(v), nil
		}
	}
	return FormData{}, ErrNotation
}
func (st *notationState) formCondition(id score.StructureID) (PassCondition, bool) {
	v, ok := st.formConditions[id]
	return v, ok
}

func evaluateCondition(c PassCondition, pass *uint64, basis string, scope score.StructureID) PassEvaluation {
	e := PassEvaluation{Carrier: c.Node, Scope: scope, Pass: pass, Basis: basis, Reading: c.Reading}
	if c.Raw != nil && pass == nil && basis != "parameter" {
		e.Basis = "unavailable"
	}
	if c.Reading.Resolution != score.ResolutionResolved {
		return e
	}
	if c.Raw == nil {
		e.Matches = new(true)
	} else if pass == nil {
		e.Reading = formUnavailable("form-pass-unavailable", c.Node)
		e.Basis = "unavailable"
	} else {
		e.Matches = new(slices.Contains(c.Passes, *pass))
	}
	e.Active = notationCopy(e.Matches)
	return e
}
func (n *Notation) EvaluatePass(carrier score.StructureID, pass uint64) (PassEvaluation, error) {
	if !n.IsSet() {
		return PassEvaluation{}, ErrNotation
	}
	c, ok := n.state.formCondition(carrier)
	if !ok {
		return PassEvaluation{}, ErrNotation
	}
	if pass == 0 {
		return PassEvaluation{}, &PerformanceError{Field: "pass", Node: carrier}
	}
	return notationCopy(evaluateCondition(c, new(pass), "parameter", 0)), nil
}
func formBoundaryAt(point *score.StructurePoint, f FormData) *FormBoundary {
	if point == nil || !point.Offset.IsValid() || point.Offset.Sign() < 0 {
		return nil
	}
	for _, m := range f.Measures {
		if m.Node == point.Measure {
			if m.Length != nil && point.Offset.Greater(*m.Length) {
				return nil
			}
			return &FormBoundary{Measure: m.Node, Edge: "point", Offset: new(point.Offset)}
		}
	}
	return nil
}
func (b *notationBuilder) formPosition(e *sourceElement, f FormData) FormPosition {
	v := FormPosition{Source: copyPoint(e.point), Reading: formResolved()}
	if e.name == "barline" {
		location, valid := effectiveString(fieldText(e, "Location"), "right", "left", "right", "middle")
		me := e.parent
		if valid && me != nil {
			index := slices.Index(me.children, e)
			others := me.children[:index]
			if location == "right" {
				others = me.children[index+1:]
			}
			if location != "middle" {
				for _, c := range others {
					if c.name != "print" && c.name != "bookmark" && c.name != "link" {
						valid = false
					}
				}
			}
			if valid && location != "middle" {
				edge := "start"
				if location == "right" {
					edge = "end"
				}
				v.Boundary = &FormBoundary{Measure: me.id, Edge: edge}
			}
		}
		if !valid {
			v.Reading = formUnavailable("form-position-conflict", e.id)
			return v
		}
	}
	point := e.point
	if e.name == "listening" {
		top := e
		for top.parent != nil && top.parent.name != "measure" && top.parent.name != "part" {
			top = top.parent
		}
		if top.checked != nil && e.point != nil {
			point = copyPoint(e.point)
			point.Offset = top.checked.start
			own := e.child("offset")
			if own == nil && e.parent != nil && e.parent.name == "direction" {
				off := e.parent.child("offset")
				if off != nil {
					yes := fieldBool(off, "Sound")
					if yes != nil && *yes {
						own = off
					}
				}
			}
			if own != nil {
				d, err := notationDuration(own.value, top.checked.divisions)
				if err != nil {
					point = nil
				} else {
					sum, err := point.Offset.Add(d)
					if err != nil {
						point = nil
					} else {
						point.Offset = sum
					}
				}
			}
		}
	}
	if v.Boundary == nil {
		v.Boundary = formBoundaryAt(point, f)
	}
	if v.Boundary == nil {
		v.Reading = formUnavailable("form-position-unavailable", e.id)
	}
	return v
}
func (b *notationBuilder) buildForm() {
	b.state.formConditions = make(map[score.StructureID]PassCondition)
	// Part-list order, including parts without an executable projection.
	for _, node := range b.data.Nodes {
		if node.Kind != score.StructurePart {
			continue
		}
		var p *notationPart
		for _, candidate := range b.parts {
			if candidate.id == node.ID {
				p = candidate
				break
			}
		}
		if p == nil {
			continue
		}
		f := FormData{Part: p.id}
		for _, m := range b.state.measures {
			e := b.byNode[m.Node]
			if e == nil || e.part != p {
				continue
			}
			v := FormMeasure{Node: m.Node, Timing: formUnavailable("form-time-unavailable", m.Node)}
			if p.execution != nil && e.measure > 0 && e.measure <= len(p.execution.measures) {
				length := p.execution.measures[e.measure-1].length
				if length.IsValid() {
					v.Length = new(length)
					v.Timing = formResolved()
				}
			}
			f.Measures = append(f.Measures, v)
		}
		for _, e := range b.elements {
			if e.part != p {
				continue
			}
			switch e.name {
			case "barline", "sound", "listening":
				c := FormCarrier{Node: e.id, Kind: e.name, Position: b.formPosition(e, f)}
				if e.name != "listening" {
					c.Divisions = fieldFloat(e, "Divisions")
				}
				if e.name == "sound" {
					c.Tempo = fieldFloat(e, "Tempo")
				}
				f.Carriers = append(f.Carriers, c)
				for _, kind := range []string{"visible-segno", "visible-coda", "segno", "coda", "dacapo", "dalsegno", "tocoda", "forward-repeat", "fine"} {
					if strings.HasPrefix(kind, "visible-") {
						child := e.child(strings.TrimPrefix(kind, "visible-"))
						if child != nil {
							f.Navigation = append(f.Navigation, NavigationMark{Node: child.id, Owner: e.id, Carrier: e.name, Kind: kind, Position: c.Position})
						}
						continue
					}
					if v := e.attribute(kind); v != nil {
						f.Navigation = append(f.Navigation, NavigationMark{Node: e.id, Owner: e.id, Carrier: e.name, Kind: kind, Value: v, Divisions: c.Divisions, Position: c.Position})
					}
				}
			case "segno", "coda":
				if ancestor(e, "barline") == nil {
					owner := ancestor(e, "direction")
					if owner != nil {
						f.Navigation = append(f.Navigation, NavigationMark{Node: e.id, Owner: owner.id, Carrier: e.name, Kind: "visible-" + e.name, Position: b.formPosition(e, f)})
					}
				}
			case "repeat":
				bar := ancestor(e, "barline")
				if bar == nil {
					continue
				}
				r := RepeatMark{Node: e.id, Barline: bar.id, Direction: valueText(e.field("Direction")), Times: fieldUint(e, "Times"), AfterJump: fieldText(e, "AfterJump"), Position: b.formPosition(bar, f), Reading: formResolved()}
				if r.Direction != "forward" && r.Direction != "backward" {
					r.Reading = formUnavailable("form-command-invalid", e.id)
				}
				if r.AfterJump != nil && *r.AfterJump != "yes" && *r.AfterJump != "no" {
					r.Reading = formUnavailable("form-command-invalid", e.id)
				}
				f.Repeats = append(f.Repeats, r)
			case "ending":
				bar := ancestor(e, "barline")
				if bar == nil {
					continue
				}
				v := EndingMark{Node: e.id, Barline: bar.id, Number: valueText(e.field("Number")), Type: valueText(e.field("Type")), Text: valueText(e.value), Position: b.formPosition(bar, f), Reading: formResolved()}
				var ok bool
				v.Passes, ok = formPasses(new(v.Number), false)
				if !ok {
					v.Reading = formUnavailable("form-ending-number-unavailable", e.id)
				}
				if !slices.Contains([]string{"start", "stop", "discontinue"}, v.Type) {
					v.Reading = formUnavailable("form-command-invalid", e.id)
				}
				f.Endings = append(f.Endings, v)
			case "measure-repeat", "beat-repeat":
				owner := ancestor(e, "measure-style")
				if owner == nil {
					continue
				}
				scope, status := b.rhythmScope(owner)
				v := RepeatStyleMark{Node: e.id, Owner: owner.id, Kind: e.name, Type: valueText(e.field("Type")), Text: valueText(e.value), Slashes: fieldUint(e, "Slashes"), Number: fieldText(owner, "Number"), Scope: scope, ScopeReading: FormStatus(status), Position: b.formPosition(e, f)}
				if e.name == "measure-repeat" {
					if count, err := strconv.ParseUint(v.Text, 10, 64); err == nil {
						v.Count = new(count)
					}
				} else {
					v.UseDots = fieldText(e, "UseDots")
					v.SlashType = directText(e, "slash-type")
					for _, c := range e.children {
						if c.name == "slash-dot" {
							v.SlashDots = append(v.SlashDots, c.id)
						}
						if c.name == "except-voice" {
							v.ExceptVoices = append(v.ExceptVoices, valueText(c.value))
						}
					}
				}
				f.Styles = append(f.Styles, v)
			}
			scopes := map[string]string{"note": "play-note", "tie": "apply-tie", "sound": "apply-sound", "lyric": "sing-lyric", "assess": "note-listening", "wait": "note-listening", "other-listen": "note-listening", "sync": "listening-state", "other-listening": "listening-state"}
			if scope, ok := scopes[e.name]; ok {
				owner := e.id
				if e.name != "note" && e.name != "sound" {
					if note := ancestor(e, "note"); note != nil {
						owner = note.id
					} else if listen := ancestor(e, "listening"); listen != nil {
						owner = listen.id
					}
				}
				c := PassCondition{Node: e.id, Owner: owner, Carrier: e.name, Scope: scope, Raw: fieldText(e, "TimeOnly"), Reading: formResolved()}
				var ok bool
				c.Passes, ok = formPasses(c.Raw, true)
				if !ok {
					c.Reading = formUnavailable("form-condition-invalid", e.id)
				}
				f.Conditions = append(f.Conditions, c)
			}
		}
		b.formEndingMembership(&f)
		b.buildStyleRegions(&f)
		for _, c := range f.Conditions {
			b.state.formConditions[c.Node] = c
		}
		b.state.forms = append(b.state.forms, f)
	}
	b.buildFormContext()
	for _, f := range b.state.forms {
		problem := func(id score.StructureID, s FormStatus) {
			if s.Resolution != score.ResolutionResolved && s.Reason != "" {
				b.problem(b.byNode[id], s.Reason, s.Related...)
			}
		}
		for _, v := range f.Carriers {
			problem(v.Node, v.Position.Reading)
		}
		for _, v := range f.Repeats {
			problem(v.Node, v.Reading)
		}
		for _, v := range f.Endings {
			problem(v.Node, v.Reading)
		}
		for _, v := range f.Conditions {
			problem(v.Node, v.Reading)
		}
		for _, v := range f.Styles {
			problem(v.Node, v.ScopeReading)
		}
		for _, v := range f.StyleRegions {
			problem(v.Key, v.Coverage)
		}
	}
}
func fieldFloat(e *sourceElement, name string) *float64 {
	v := scalar(e.field(name))
	if v.IsValid() && v.CanFloat() {
		return new(v.Float())
	}
	return nil
}

type formAxis struct {
	form     FormData
	measures map[score.StructureID]int
}

func newFormAxis(f FormData) formAxis {
	a := formAxis{form: f, measures: make(map[score.StructureID]int)}
	for i, m := range f.Measures {
		a.measures[m.Node] = i
	}
	return a
}
func (a formAxis) offset(b FormBoundary) *fraction.Fraction {
	i, ok := a.measures[b.Measure]
	if !ok {
		return nil
	}
	switch b.Edge {
	case "start":
		return new(fraction.Zero())
	case "end":
		return a.form.Measures[i].Length
	case "point":
		return b.Offset
	}
	return nil
}
func (a formAxis) compare(x, y FormBoundary) int {
	ix, iy := a.measures[x.Measure], a.measures[y.Measure]
	if ix != iy {
		if ix+1 == iy && a.isEnd(x) && a.isStart(y) {
			return 0
		}
		if iy+1 == ix && a.isEnd(y) && a.isStart(x) {
			return 0
		}
		return cmp.Compare(ix, iy)
	}
	ox, oy := a.offset(x), a.offset(y)
	if ox != nil && oy != nil {
		return ox.Compare(*oy)
	}
	rank := func(b FormBoundary) int {
		if b.Edge == "start" {
			return 0
		}
		if b.Edge == "end" {
			return 2
		}
		return 1
	}
	return cmp.Compare(rank(x), rank(y))
}

// sideCompare preserves distinct right/left source phases at a shared
// musical boundary. XML order within one phase does not make it earlier.
func (a formAxis) sideCompare(x, y FormBoundary) int {
	if c := a.compare(x, y); c != 0 {
		return c
	}
	return cmp.Compare(a.measures[x.Measure], a.measures[y.Measure])
}
func (a formAxis) isStart(b FormBoundary) bool {
	o := a.offset(b)
	return b.Edge == "start" || o != nil && o.Sign() == 0
}
func (a formAxis) isEnd(b FormBoundary) bool {
	i, ok := a.measures[b.Measure]
	o := a.offset(b)
	return b.Edge == "end" || ok && o != nil && a.form.Measures[i].Length != nil && o.Equal(*a.form.Measures[i].Length)
}
func (a formAxis) valid(b FormBoundary) bool {
	_, ok := a.measures[b.Measure]
	return ok && (b.Edge == "start" || b.Edge == "end") && b.Offset == nil || ok && b.Edge == "point" && b.Offset != nil && formBoundaryAt(&score.StructurePoint{Measure: b.Measure, Offset: *b.Offset}, a.form) != nil
}
func (b *notationBuilder) formEndingMembership(f *FormData) {
	a := newFormAxis(*f)
	var starts []EndingMark
	assign := func(start EndingMark, stop *EndingMark, ambiguous bool) {
		for i := range f.Repeats {
			r := &f.Repeats[i]
			if r.Position.Boundary == nil || start.Position.Boundary == nil {
				continue
			}
			rp, sp := *r.Position.Boundary, *start.Position.Boundary
			if a.measures[rp.Measure] < a.measures[sp.Measure] || a.compare(rp, sp) < 0 {
				continue
			}
			if stop != nil && (stop.Position.Boundary == nil || a.compare(rp, *stop.Position.Boundary) > 0) {
				continue
			}
			if ambiguous || stop == nil {
				r.Reading = formUnavailable("form-ending-conflict", start.Node, r.Node)
			} else {
				r.Endings = append(r.Endings, start.Node)
			}
		}
	}
	for _, v := range f.Endings {
		if v.Type == "start" {
			starts = append(starts, v)
			continue
		}
		if v.Type != "stop" && v.Type != "discontinue" {
			continue
		}
		if len(starts) == 0 {
			continue
		}
		if len(starts) == 1 {
			assign(starts[0], &v, false)
		} else {
			assign(starts[0], &v, true)
		}
		starts = nil
	}
	if len(starts) > 0 {
		assign(starts[0], nil, true)
	}
}
