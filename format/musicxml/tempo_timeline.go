package musicxml

import (
	"cmp"
	"math/big"
	"reflect"
	"slices"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

// TempoTimeline is an immutable interpretation of retained tempo declarations.
type TempoTimeline struct{ state *tempoTimelineState }
type tempoRoute struct {
	local         *big.Rat
	island        int
	sides         map[score.StructureID]PerformanceStep
	start, length *fraction.Fraction
}
type tempoLocation struct {
	route    int
	boundary FormBoundary
}
type tempoTimelineState struct {
	n            *Notation
	performance  *Performance
	data         TempoTimelineData
	axes         map[score.StructureID]formAxis
	measurePart  map[score.StructureID]score.StructureID
	routes       []tempoRoute
	steps        map[uint64]int
	measures     map[score.StructureID]int
	declarations map[score.StructureID]TempoDeclaration
	readings     map[score.StructureID]TempoReading
	inputs       map[score.StructureID]int
	locations    []tempoLocation
	segments     []tempoSegment
	initial      TempoState
	gradualIndex map[uint64]int
	populations  map[score.StructureID]map[score.StructureKind]int
}

func (t *TempoTimeline) IsSet() bool { return t != nil && t.state != nil }
func (t *TempoTimeline) Data() (TempoTimelineData, error) {
	if !t.IsSet() {
		return TempoTimelineData{}, &TempoError{Field: "timeline"}
	}
	return notationCopy(t.state.data), nil
}
func (n *Notation) MustSourceTempo(o TempoOptions) *TempoTimeline {
	t, e := n.SourceTempo(o)
	if e != nil {
		panic(e)
	}
	return t
}
func (p *Performance) MustTempo(o TempoOptions) *TempoTimeline {
	t, e := p.Tempo(o)
	if e != nil {
		panic(e)
	}
	return t
}
func (n *Notation) SourceTempo(o TempoOptions) (*TempoTimeline, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return buildTempoTimeline(n, nil, o)
}
func (p *Performance) Tempo(o TempoOptions) (*TempoTimeline, error) {
	if !p.IsSet() {
		return nil, ErrPerformance
	}
	return buildTempoTimeline(p.state.notation, p, o)
}
func tempoError(field string, node score.StructureID) error {
	return &TempoError{Field: field, Node: node}
}
func buildTempoTimeline(n *Notation, p *Performance, o TempoOptions) (*TempoTimeline, error) {
	st := &tempoTimelineState{n: n, performance: p, axes: make(map[score.StructureID]formAxis), measurePart: make(map[score.StructureID]score.StructureID), steps: make(map[uint64]int), measures: make(map[score.StructureID]int), declarations: make(map[score.StructureID]TempoDeclaration), readings: make(map[score.StructureID]TempoReading), inputs: make(map[score.StructureID]int)}
	if e := st.validate(o); e != nil {
		return nil, e
	}
	o = notationCopy(o)
	slices.SortFunc(o.Scope.Parts, func(a, b score.StructureID) int { return cmp.Compare(n.state.rhythmRank(a), n.state.rhythmRank(b)) })
	if o.MaxEvents == 0 {
		o.MaxEvents = 100000
	}
	st.data = TempoTimelineData{Mode: "source", Options: o, Complete: true, Order: formResolved(), Timing: formResolved(), Reading: formResolved()}
	if p != nil {
		st.data.Mode = "performance"
	}
	for _, id := range o.Scope.Parts {
		f, _ := n.Form(id)
		st.axes[id] = newFormAxis(f)
		for _, m := range f.Measures {
			st.measurePart[m.Node] = id
		}
	}
	for i, d := range n.state.tempoDeclarations {
		if slices.Contains(o.Scope.Parts, d.Part) {
			st.declarations[d.Node] = d
			st.readings[d.Node] = n.state.tempoReadings[i]
		}
	}
	for i, in := range o.Inputs {
		st.inputs[in.Node] = i
	}
	st.initial = tempoInitial(o.Initial)
	if !st.prepareRoutes() {
		return &TempoTimeline{st}, nil
	}
	st.indexRoutes()
	st.collect()
	st.interpret()
	return &TempoTimeline{st}, nil
}
func (st *tempoTimelineState) validate(o TempoOptions) error {
	if len(o.Scope.Parts) == 0 {
		return tempoError("parts", 0)
	}
	seen := make(map[score.StructureID]bool)
	for _, id := range o.Scope.Parts {
		nd, ok, e := st.n.state.structure.Node(id)
		if e != nil || !ok || nd.Kind != score.StructurePart || seen[id] {
			return tempoError("parts", 0)
		}
		seen[id] = true
		if st.performance != nil && !slices.ContainsFunc(st.performance.state.data.Parts, func(p PartPerformance) bool { return p.Part == id }) {
			return tempoError("parts", 0)
		}
	}
	if !o.Scope.Common && len(o.Scope.Parts) != 1 || o.Scope.Common && (o.Scope.Voice != 0 || o.Scope.Staff != 0 || o.Scope.Instrument != 0) {
		return tempoError("scope", 0)
	}
	for _, v := range []struct {
		id    score.StructureID
		kind  score.StructureKind
		field string
	}{{o.Scope.Voice, score.StructureVoice, "voice"}, {o.Scope.Staff, score.StructureStaff, "staff"}, {o.Scope.Instrument, score.StructureInstrument, "instrument"}} {
		if v.id != 0 {
			nd, ok, e := st.n.state.structure.Node(v.id)
			if e != nil || !ok || nd.Kind != v.kind || nd.Parent != o.Scope.Parts[0] {
				return tempoError(v.field, 0)
			}
		}
	}
	if o.Initial.IsSet() {
		if q, e := o.Initial.QuartersPerMinute(); e != nil || q.Sign() <= 0 {
			return tempoError("initial", 0)
		}
	}
	if o.AbsoluteRole != "" && o.AbsoluteRole != "main" && o.AbsoluteRole != "jump" {
		return tempoError("absolute-role", 0)
	}
	// Index the immutable source once, without changing caller-order validation.
	declarations := make(map[score.StructureID]int, len(st.n.state.tempoDeclarations))
	for i, d := range st.n.state.tempoDeclarations {
		if seen[d.Part] {
			declarations[d.Node] = i
		}
	}
	used := make(map[score.StructureID]bool)
	for _, in := range o.Inputs {
		index, ok := declarations[in.Node]
		if !ok {
			return tempoError("node", in.Node)
		}
		r := st.n.state.tempoReadings[index]
		if used[in.Node] {
			return tempoError("input", in.Node)
		}
		used[in.Node] = true
		if strings.TrimSpace(in.Basis) == "" {
			return tempoError("basis", in.Node)
		}
		if !slices.Contains([]string{"", "main", "jump", "a-tempo", "tempo-i", "modulation", "gradual", "ignore"}, in.Role) {
			return tempoError("role", in.Node)
		}
		numberName := len(r.Terms) > 0
		absolute := r.Form == "absolute" || numberName
		roleOK := true
		switch in.Role {
		case "main":
			roleOK = absolute
		case "jump":
			roleOK = absolute || r.Command == "ritenuto"
		case "a-tempo", "tempo-i":
			roleOK = r.Command == in.Role
		case "gradual":
			roleOK = slices.Contains([]string{"accelerando", "ritardando", "ritenuto"}, r.Command)
		case "modulation":
			roleOK = r.Form == "relation" && r.RelationReading.Resolution == score.ResolutionResolved
		}
		if !roleOK {
			return tempoError("role", in.Node)
		}
		if !slices.Contains([]string{"", "nominal", "lower", "middle", "upper", "caller"}, in.Number) {
			return tempoError("number", in.Node)
		}
		numberOK := in.Number == "" || in.Number == "nominal" && r.Number.Kind == "approximate" || (in.Number == "lower" || in.Number == "middle" || in.Number == "upper") && r.Number.Kind == "range" || in.Number == "caller" && (numberName || r.Command == "ritenuto" && in.Role == "jump")
		if !numberOK || in.Number != "" && r.Number.Kind != "absent" && r.Number.Reading.Resolution != score.ResolutionResolved {
			return tempoError("number", in.Node)
		}
		if in.Number == "caller" {
			if !in.Value.IsSet() {
				return tempoError("value", in.Node)
			}
		} else if in.Value.IsSet() {
			return tempoError("value", in.Node)
		}
		if in.OldSide != "" && in.OldSide != "left" && in.OldSide != "right" || in.Role == "modulation" && in.OldSide == "" || in.Role != "modulation" && in.OldSide != "" {
			return tempoError("old-side", in.Node)
		}
		gradual := in.Role == "gradual" || in.Role == "" && (r.Command == "accelerando" || r.Command == "ritardando")
		if in.Law != 0 && (!in.Law.IsValid() || !gradual) {
			return tempoError("law", in.Node)
		}
		if in.Role == "ignore" && (in.Number != "" || in.Value.IsSet() || in.OldSide != "" || in.Law != 0) || in.Role == "modulation" && (in.Number != "" || in.Value.IsSet() || in.Law != 0) || in.Role == "" && in.Number == "" && in.Law == 0 {
			return tempoError("input", in.Node)
		}
	}
	if o.MaxEvents > 1000000 {
		return tempoError("limits", 0)
	}
	return nil
}
func (st *tempoTimelineState) prepareRoutes() bool {
	parts := st.data.Options.Scope.Parts
	first := st.axes[parts[0]]
	inferred := performanceInferred(st.n)
	if st.data.Options.Scope.Common {
		for _, part := range parts {
			a := st.axes[part]
			if len(a.form.Measures) != len(first.form.Measures) {
				st.axisFailure()
				return false
			}
			for i, m := range a.form.Measures {
				if m.Length == nil || first.form.Measures[i].Length == nil || !m.Length.Equal(*first.form.Measures[i].Length) || inferred[m.Node] {
					st.axisFailure()
					return false
				}
			}
		}
	}
	if st.performance == nil {
		clock := new(fraction.Zero())
		for i, m := range first.form.Measures {
			r := tempoRoute{sides: make(map[score.StructureID]PerformanceStep), start: clock, length: m.Length}
			for _, part := range parts {
				mm := st.axes[part].form.Measures[i]
				r.sides[part] = PerformanceStep{From: FormBoundary{Measure: mm.Node, Edge: "start"}, To: FormBoundary{Measure: mm.Node, Edge: "end"}}
				st.measures[mm.Node] = len(st.routes)
			}
			st.routes = append(st.routes, r)
			if clock != nil && m.Length != nil {
				v, e := clock.Add(*m.Length)
				if e == nil {
					clock = &v
				} else {
					clock = nil
					st.data.Timing = tempoBad("form-time-overflow", m.Node)
				}
			} else {
				clock = nil
			}
		}
		st.data.Duration = clock
	} else {
		selected := make([]PartPerformance, len(parts))
		forms := make([]FormData, len(parts))
		for i, id := range parts {
			forms[i] = st.axes[id].form
			for _, p := range st.performance.state.data.Parts {
				if p.Part == id {
					selected[i] = p
					break
				}
			}
		}
		if st.data.Options.Scope.Common {
			tmp := performanceState{notation: st.n, data: PerformanceData{Parts: selected, Agreement: formResolved()}}
			tmp.agreement(forms)
			if tmp.data.Agreement.Resolution != score.ResolutionResolved {
				st.axisFailure()
				return false
			}
		}
		base := selected[0]
		st.data.Timing = base.Timing
		for i, s := range base.Steps {
			r := tempoRoute{sides: make(map[score.StructureID]PerformanceStep), start: s.Start}
			a := first.offset(s.From)
			z := first.offset(s.To)
			if a != nil && z != nil {
				v, e := z.Sub(*a)
				if e == nil {
					r.length = &v
				}
			}
			for j, id := range parts {
				if i >= len(selected[j].Steps) {
					st.axisFailure()
					return false
				}
				ss := selected[j].Steps[i]
				r.sides[id] = ss
				st.steps[ss.ID] = len(st.routes)
			}
			st.routes = append(st.routes, r)
		}
		st.data.Complete = base.Complete
		st.data.Order = base.Order
		st.data.Duration = base.Duration
		if len(base.Steps) > 0 {
			last := base.Steps[len(base.Steps)-1]
			if !base.Complete {
				st.data.Duration = notationCopy(last.End)
				for _, id := range parts {
					ss := st.routes[len(st.routes)-1].sides[id]
					st.data.Frontier = append(st.data.Frontier, TempoPoint{ss.ID, ss.To})
				}
			}
		}
	}
	if st.data.Duration == nil && st.data.Timing.Resolution == score.ResolutionResolved {
		st.data.Timing = tempoBad("tempo-time-unavailable")
	}
	return true
}
func (st *tempoTimelineState) axisFailure() {
	st.data.Order = tempoBad("tempo-axis-unavailable")
	st.data.Timing = st.data.Order
	st.data.Reading = st.data.Order
	st.data.Complete = false
}
func (st *tempoTimelineState) compare(x, y tempoLocation) int {
	if c := cmp.Compare(x.route, y.route); c != 0 {
		return c
	}
	a := st.axes[st.measurePart[x.boundary.Measure]]
	b := st.axes[st.measurePart[y.boundary.Measure]]
	ox, oy := a.offset(x.boundary), b.offset(y.boundary)
	if ox != nil && oy != nil {
		return ox.Compare(*oy)
	}
	rank := func(v FormBoundary) int {
		if v.Edge == "start" {
			return 0
		}
		if v.Edge == "end" {
			return 2
		}
		return 1
	}
	return cmp.Compare(rank(x.boundary), rank(y.boundary))
}
func (st *tempoTimelineState) coordinate(l tempoLocation) *fraction.Fraction {
	r := st.routes[l.route]
	if r.start == nil {
		return nil
	}
	part := st.measurePart[l.boundary.Measure]
	s := r.sides[part]
	a := st.axes[part]
	x, z := a.offset(s.From), a.offset(l.boundary)
	if x == nil || z == nil {
		return nil
	}
	d, e := z.Sub(*x)
	if e != nil {
		return nil
	}
	v, e := r.start.Add(d)
	if e != nil {
		return nil
	}
	return new(v)
}
func (st *tempoTimelineState) compatible(d TempoDeclaration) (bool, bool) {
	o := st.data.Options.Scope
	if d.Address.Resolution != score.ResolutionResolved {
		return true, false
	}
	proved := true
	for _, s := range []struct{ source, selected score.StructureID }{{d.Scope.Voice, o.Voice}, {d.Scope.Staff, o.Staff}} {
		if s.source != 0 && s.selected != 0 && s.source != s.selected {
			return false, false
		}
		if s.source != 0 && s.selected == 0 && !st.wholePopulation(d.Part, s.source) {
			proved = false
		}
	}
	if len(d.Instruments) > 0 {
		if o.Instrument != 0 && !slices.Contains(d.Instruments, o.Instrument) {
			return false, false
		}
		if o.Instrument == 0 && (len(d.Instruments) != 1 || !st.wholePopulation(d.Part, d.Instruments[0])) {
			proved = false
		}
	}
	return true, proved
}
func (st *tempoTimelineState) collect() {
	type candidate struct {
		d         TempoDeclaration
		loc       tempoLocation
		point     TempoPoint
		condition *PassEvaluation
		proved    bool
	}
	byMeasure := make(map[score.StructureID][]TempoDeclaration)
	for _, d := range st.n.state.tempoDeclarations {
		if _, ok := st.declarations[d.Node]; !ok {
			continue
		}
		potential, _ := st.compatible(d)
		if !potential {
			continue
		}
		ignore := false
		if i, ok := st.inputs[d.Node]; ok {
			ignore = st.data.Options.Inputs[i].Role == "ignore"
		}
		if d.Position.Boundary == nil {
			if !ignore {
				st.data.Unplaced = append(st.data.Unplaced, d.Node)
			}
			continue
		}
		byMeasure[d.Position.Boundary.Measure] = append(byMeasure[d.Position.Boundary.Measure], d)
	}
	for m, ds := range byMeasure {
		a := st.axes[st.measurePart[m]]
		slices.SortStableFunc(ds, func(x, y TempoDeclaration) int { return a.compare(*x.Position.Boundary, *y.Position.Boundary) })
		byMeasure[m] = ds
	}
	conditions := make(map[uint64]map[score.StructureID]PassEvaluation)
	if st.performance != nil {
		for _, part := range st.performance.state.data.Parts {
			for _, c := range part.Conditions {
				if conditions[c.Step] == nil {
					conditions[c.Step] = make(map[score.StructureID]PassEvaluation)
				}
				conditions[c.Step][c.Evaluation.Carrier] = c.Evaluation
			}
		}
	}
	emit := func(candidates []candidate) bool {
		slices.SortStableFunc(candidates, func(x, y candidate) int {
			if c := st.compare(x.loc, y.loc); c != 0 {
				return c
			}
			return cmp.Compare(st.n.state.rhythmRank(x.d.Node), st.n.state.rhythmRank(y.d.Node))
		})
		for i := 0; i < len(candidates); {
			j := i + 1
			for j < len(candidates) && st.compare(candidates[i].loc, candidates[j].loc) == 0 {
				j++
			}
			if uint64(len(st.data.Events)+j-i) > st.data.Options.MaxEvents {
				st.data.Complete = false
				st.data.Order = tempoBad("tempo-resource-limit")
				st.data.Frontier = nil
				st.data.Duration = st.coordinate(candidates[i].loc)
				for _, c := range candidates[i:j] {
					if !slices.ContainsFunc(st.data.Frontier, func(p TempoPoint) bool {
						return p.Step == c.point.Step && p.Boundary.Measure == c.point.Boundary.Measure
					}) {
						st.data.Frontier = append(st.data.Frontier, c.point)
					}
				}
				return false
			}
			m := TempoMoment{ID: uint64(len(st.data.Moments) + 1), Position: st.coordinate(candidates[i].loc), Reading: formResolved()}
			st.locations = append(st.locations, candidates[i].loc)
			for _, c := range candidates[i:j] {
				e := st.event(c.d, c.point, c.condition, c.proved)
				e.ID = uint64(len(st.data.Events) + 1)
				e.Position = st.coordinate(c.loc)
				st.data.Events = append(st.data.Events, e)
				m.Events = append(m.Events, e.ID)
				if !slices.ContainsFunc(m.Points, func(p TempoPoint) bool {
					return p.Step == c.point.Step && p.Boundary.Measure == c.point.Boundary.Measure
				}) {
					m.Points = append(m.Points, c.point)
				}
			}
			st.data.Moments = append(st.data.Moments, m)
			i = j
		}
		return true
	}
	for ri, r := range st.routes {
		var candidates []candidate
		for _, part := range st.data.Options.Scope.Parts {
			s := r.sides[part]
			a := st.axes[part]
			ds := byMeasure[s.From.Measure]
			lo, _ := slices.BinarySearchFunc(ds, s.From, func(d TempoDeclaration, b FormBoundary) int { return a.compare(*d.Position.Boundary, b) })
			entry := ri == 0 || st.routes[ri-1].sides[part].To.Measure != s.From.Measure || a.compare(st.routes[ri-1].sides[part].To, s.From) != 0 || st.routes[ri-1].sides[part].Transition != "next"
			for _, d := range ds[lo:] {
				b := *d.Position.Boundary
				if a.compare(b, s.To) > 0 {
					break
				}
				if st.performance != nil && !entry && a.compare(b, s.From) == 0 {
					continue
				}
				_, proved := st.compatible(d)
				c := candidate{d: d, loc: tempoLocation{ri, b}, point: TempoPoint{Boundary: b}, proved: proved}
				if st.performance != nil {
					c.point.Step = s.ID
				}
				if d.Condition != nil {
					v := evaluateCondition(*d.Condition, nil, "absent", 0)
					if st.performance != nil {
						if known, ok := conditions[s.ID][d.Node]; ok {
							v = known
						}
					}
					c.condition = &v
				}
				candidates = append(candidates, c)
			}
		}
		if !emit(candidates) {
			break
		}
	}
	if len(st.data.Unplaced) > 0 {
		st.data.Order = tempoBad("tempo-position-unavailable", st.data.Unplaced...)
		st.data.Reading = st.data.Order
	}
}
func (t *TempoTimeline) Equal(other *TempoTimeline) bool {
	if !t.IsSet() || !other.IsSet() {
		return t.IsSet() == other.IsSet()
	}
	if !t.state.n.Equal(other.state.n) {
		return false
	}
	canonical := func(st *tempoTimelineState) TempoTimelineData {
		d := notationCopy(st.data)
		nodes, _ := st.n.state.structure.Data()
		ids := map[score.StructureID]score.StructureID{}
		for i, n := range nodes.Nodes {
			ids[n.ID] = score.StructureID(i + 1)
		}
		var walk func(reflect.Value)
		walk = func(v reflect.Value) {
			if !v.IsValid() {
				return
			}
			if v.Type() == reflect.TypeFor[score.StructureID]() {
				v.SetUint(uint64(ids[score.StructureID(v.Uint())]))
				return
			}
			if v.Type() == reflect.TypeFor[fraction.Fraction]() {
				v.Set(reflect.ValueOf(v.Interface().(fraction.Fraction).Reduce()))
				return
			}
			switch v.Kind() {
			case reflect.Pointer:
				if !v.IsNil() {
					walk(v.Elem())
				}
			case reflect.Slice:
				for i := range v.Len() {
					walk(v.Index(i))
				}
			case reflect.Struct:
				for i := range v.NumField() {
					if v.Field(i).CanSet() {
						walk(v.Field(i))
					}
				}
			}
		}
		walk(reflect.ValueOf(&d).Elem())
		return d
	}
	return materialEqualValue(reflect.ValueOf(canonical(t.state)), reflect.ValueOf(canonical(other.state)))
}

func (st *tempoTimelineState) wholePopulation(part, id score.StructureID) bool {
	nd, ok, e := st.n.state.structure.Node(id)
	if e != nil || !ok {
		return false
	}
	return st.populations[part][nd.Kind] == 1
}

// Local prefix sums retain differences after the public absolute axis overflows.
func (st *tempoTimelineState) indexRoutes() {
	clock := new(big.Rat)
	island := 0
	for i := range st.routes {
		r := &st.routes[i]
		r.local = new(big.Rat).Set(clock)
		r.island = island
		if r.length == nil {
			clock = new(big.Rat)
			island++
		} else {
			clock.Add(clock, tempoRat(*r.length))
		}
	}
	st.populations = make(map[score.StructureID]map[score.StructureKind]int)
	data, _ := st.n.state.structure.Data()
	for _, n := range data.Nodes {
		if st.populations[n.Parent] == nil {
			st.populations[n.Parent] = make(map[score.StructureKind]int)
		}
		st.populations[n.Parent][n.Kind]++
	}
}
