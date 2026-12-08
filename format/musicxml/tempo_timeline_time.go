package musicxml

import (
	"math/big"
	"slices"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
)

type tempoSegment struct {
	from, to tempoLocation
	curve    tempomap.Map
	origin   tempoLocation
	shift    fraction.Fraction
	reading  FormStatus
}

func (st *tempoTimelineState) location(p TempoPoint) (tempoLocation, error) {
	part, ok := st.measurePart[p.Boundary.Measure]
	if !ok {
		return tempoLocation{}, tempoError("point", p.Boundary.Measure)
	}
	a := st.axes[part]
	if !a.valid(p.Boundary) {
		return tempoLocation{}, tempoError("point", p.Boundary.Measure)
	}
	var ri int
	if st.performance == nil {
		if p.Step != 0 {
			return tempoLocation{}, tempoError("point", p.Boundary.Measure)
		}
		ri = st.measures[p.Boundary.Measure]
	} else {
		var found bool
		ri, found = st.steps[p.Step]
		if !found {
			return tempoLocation{}, tempoError("point", p.Boundary.Measure)
		}
		s := st.routes[ri].sides[part]
		if s.ID != p.Step || p.Boundary.Measure != s.From.Measure || a.compare(p.Boundary, s.From) < 0 || a.compare(p.Boundary, s.To) > 0 {
			return tempoLocation{}, tempoError("point", p.Boundary.Measure)
		}
	}
	l := tempoLocation{ri, p.Boundary}
	if ri < 0 || ri >= len(st.routes) {
		return tempoLocation{}, tempoError("point", p.Boundary.Measure)
	}
	if len(st.data.Frontier) > 0 {
		f := st.data.Frontier[0]
		var fr int
		if st.performance != nil {
			fr = st.steps[f.Step]
		} else {
			fr = st.measures[f.Boundary.Measure]
		}
		if st.compare(l, tempoLocation{fr, f.Boundary}) > 0 {
			return tempoLocation{}, tempoError("point", p.Boundary.Measure)
		}
	}
	return l, nil
}
func (st *tempoTimelineState) distance(x, y tempoLocation) *fraction.Fraction {
	if st.compare(x, y) > 0 {
		return nil
	}
	if st.routes[x.route].island != st.routes[y.route].island {
		return nil
	}
	local := func(l tempoLocation) *big.Rat {
		part := st.measurePart[l.boundary.Measure]
		a := st.axes[part]
		r := st.routes[l.route]
		from := a.offset(r.sides[part].From)
		at := a.offset(l.boundary)
		if from == nil || at == nil {
			return nil
		}
		v := new(big.Rat).Sub(tempoRat(*at), tempoRat(*from))
		return v.Add(v, r.local)
	}
	from, to := local(x), local(y)
	if from == nil || to == nil {
		return nil
	}
	rat := new(big.Rat).Sub(to, from)
	v, _ := tempoFraction(rat)
	return v
}
func (st *tempoTimelineState) rawState(l tempoLocation) TempoState {
	i, _ := slices.BinarySearchFunc(st.locations, l, st.compare)
	if i >= len(st.locations) || st.compare(st.locations[i], l) != 0 {
		i--
	}
	s := notationCopy(st.initial)
	if i >= 0 {
		s = notationCopy(st.data.Moments[i].After)
	}
	if s.Gradual != 0 {
		s = st.gradualState(s, l)
	}
	status := s.Reading
	s.Reading = tempoStateReading(s)
	if status.Resolution != score.ResolutionResolved && s.Reading.Resolution == score.ResolutionResolved {
		s.Reading = status
	}
	return s
}

func (st *tempoTimelineState) gradualState(s TempoState, l tempoLocation) TempoState {
	g := st.data.Graduals[st.gradualIndex[s.Gradual]]
	if g.Reading.Resolution != score.ResolutionResolved {
		s.Current = tempoUnknown(g.Reading.Reason, g.Reading.Related...)
		return s
	}
	start := st.locations[g.Start-1]
	end := st.locations[*g.End-1]
	if st.compare(l, end) >= 0 {
		return s
	}
	length := st.distance(start, end)
	offset := st.distance(start, l)
	q0 := st.data.Moments[g.Start-1].Before.Current.QPM
	if length == nil || offset == nil || length.Sign() == 0 || q0 == nil || g.Target.QPM == nil {
		s.Current = tempoUnknown("tempo-time-unavailable")
		return s
	}
	q := new(big.Rat).Sub(tempoRat(*g.Target.QPM), tempoRat(*q0))
	q.Mul(q, tempoRat(*offset))
	q.Quo(q, tempoRat(*length))
	q.Add(q, tempoRat(*q0))
	f, why := tempoFraction(q)
	if why != "" {
		s.Current = tempoUnknown(why)
	} else {
		s.Current = tempoValueAt(f, g.Start)
	}
	return s
}
func (t *TempoTimeline) StateAt(p TempoPoint) (TempoState, error) {
	if !t.IsSet() {
		return TempoState{}, tempoError("timeline", 0)
	}
	l, e := t.state.location(p)
	if e != nil {
		return TempoState{}, e
	}
	s := t.state.rawState(l)
	if len(t.state.data.Unplaced) > 0 {
		s.Current = tempoUnknown("tempo-position-unavailable", t.state.data.Unplaced...)
		s.Main = s.Current
		s.Deviating = nil
		s.Reading = s.Current.Reading
	}
	for _, f := range t.state.data.Frontier {
		fl, err := t.state.location(f)
		if err == nil && t.state.compare(l, fl) == 0 {
			s.Current = tempoUnknown(t.state.data.Order.Reason, t.state.data.Order.Related...)
			s.Reading = s.Current.Reading
			break
		}
	}
	return notationCopy(s), nil
}
func tempoCurve(q0, q1 fraction.Fraction, from, to fraction.Fraction) (tempomap.Map, error) {
	initial, e := tempo.NewQuarter(q0)
	if e != nil {
		return tempomap.Map{}, e
	}
	m, e := tempomap.New(initial)
	if e != nil {
		return m, e
	}
	if q1.Equal(q0) {
		return m, nil
	}
	a, e := duration.PositionFromFraction(from)
	if e != nil {
		return tempomap.Map{}, e
	}
	z, e := duration.PositionFromFraction(to)
	if e != nil {
		return tempomap.Map{}, e
	}
	g, e := tempomap.NewGradual(tempomap.MustAt(a), tempomap.LinearSpeed)
	if e != nil {
		return tempomap.Map{}, e
	}
	if from.Sign() == 0 {
		g, e = g.WithSlot(tempomap.SlotSecond)
		if e != nil {
			return tempomap.Map{}, e
		}
	}
	target, e := tempo.NewQuarter(q1)
	if e != nil {
		return tempomap.Map{}, e
	}
	last, e := tempomap.NewMain(tempomap.MustAt(z), target)
	if e != nil {
		return tempomap.Map{}, e
	}
	cs := m.MustChanges()
	cs = append(cs, g, last)
	return tempoMapChanges(cs)
}
func tempoMapChanges(cs []tempomap.Change) (tempomap.Map, error) {
	var b strings.Builder
	b.WriteString("tempomap[")
	for i, c := range cs {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(c.String())
	}
	b.WriteByte(']')
	return tempomap.Parse(b.String())
}
func (st *tempoTimelineState) buildSegments() {
	if len(st.routes) == 0 {
		return
	}
	ramps := make(map[uint64]tempoSegment)
	for _, g := range st.data.Graduals {
		if g.End == nil {
			continue
		}
		from, to := st.locations[g.Start-1], st.locations[*g.End-1]
		seg := tempoSegment{from: from, to: to, origin: from, shift: fraction.Zero(), reading: g.Reading}
		length := st.distance(from, to)
		q := st.data.Moments[g.Start-1].Before.Current.QPM
		if length == nil {
			seg.reading = tempoBad("tempo-time-unavailable")
		} else if length.Sign() > 0 && seg.reading.Resolution == score.ResolutionResolved && q != nil && g.Target.QPM != nil {
			start := st.coordinate(from)
			end := st.coordinate(to)
			x, z := fraction.Zero(), *length
			if start != nil && end != nil {
				x, z = *start, *end
			}
			seg.shift = x
			var e error
			seg.curve, e = tempoCurve(*q, *g.Target.QPM, x, z)
			if e != nil {
				seg.reading = tempoBad("tempo-number-range")
			}
		}
		ramps[g.Start] = seg
	}
	for ri, r := range st.routes {
		part := st.data.Options.Scope.Parts[0]
		step := r.sides[part]
		from, to := tempoLocation{ri, step.From}, tempoLocation{ri, step.To}
		cuts := []tempoLocation{from, to}
		lo, _ := slices.BinarySearchFunc(st.locations, from, st.compare)
		for i := lo; i < len(st.locations) && st.locations[i].route == ri; i++ {
			cuts = append(cuts, st.locations[i])
		}
		if len(st.data.Frontier) > 0 {
			f := st.data.Frontier[0]
			fl, e := st.location(f)
			if e == nil {
				if ri > fl.route {
					break
				}
				if ri == fl.route {
					to = fl
					cuts = append(cuts, fl)
				}
			}
		}
		slices.SortStableFunc(cuts, st.compare)
		cuts = slices.CompactFunc(cuts, func(a, b tempoLocation) bool { return st.compare(a, b) == 0 })
		for i := 0; i+1 < len(cuts); i++ {
			a, z := cuts[i], cuts[i+1]
			if st.compare(a, to) >= 0 {
				break
			}
			if st.compare(z, to) > 0 {
				z = to
			}
			s := st.rawState(a)
			seg := tempoSegment{from: a, to: z, origin: a, shift: fraction.Zero(), reading: s.Current.Reading}
			if len(st.data.Unplaced) > 0 {
				seg.reading = tempoBad("tempo-position-unavailable", st.data.Unplaced...)
			} else if s.Gradual != 0 {
				if ramp, ok := ramps[s.Gradual]; ok {
					seg.curve = ramp.curve
					seg.origin = ramp.origin
					seg.shift = ramp.shift
					seg.reading = ramp.reading
				} else {
					seg.reading = tempoBad("tempo-gradual-end-unavailable")
				}
			} else if s.Current.QPM != nil {
				t, e := tempo.NewQuarter(*s.Current.QPM)
				if e == nil {
					seg.curve, e = tempomap.New(t)
				}
				if e != nil {
					seg.reading = tempoBad("tempo-number-range")
				}
				if c := st.coordinate(a); c != nil {
					seg.shift = *c
				}
			}
			if st.distance(a, z) == nil {
				seg.reading = tempoBad("tempo-time-unavailable")
			}
			st.segments = append(st.segments, seg)
		}
	}
}
func (st *tempoTimelineState) interval(seg tempoSegment, from, to tempoLocation) (tempomap.PositionInterval, FormStatus) {
	if seg.reading.Resolution != score.ResolutionResolved {
		return tempomap.PositionInterval{}, seg.reading
	}
	if !seg.curve.IsSet() {
		return tempomap.PositionInterval{}, tempoBad("tempo-time-unavailable")
	}
	x, z := st.distance(seg.origin, from), st.distance(seg.origin, to)
	if x == nil || z == nil {
		return tempomap.PositionInterval{}, tempoBad("tempo-time-unavailable")
	}
	a, e := x.Add(seg.shift)
	if e != nil {
		return tempomap.PositionInterval{}, tempoBad("tempo-number-range")
	}
	b, e := z.Add(seg.shift)
	if e != nil {
		return tempomap.PositionInterval{}, tempoBad("tempo-number-range")
	}
	ap, e := duration.PositionFromFraction(a)
	if e != nil {
		return tempomap.PositionInterval{}, tempoBad("tempo-number-range")
	}
	bp, e := duration.PositionFromFraction(b)
	if e != nil {
		return tempomap.PositionInterval{}, tempoBad("tempo-number-range")
	}
	return tempomap.PositionInterval{Map: seg.curve, From: ap, To: bp}, formResolved()
}
func tempoPrecision(places int, mode rounding.Mode) error {
	if places < 0 || places > tempomap.MaxPlaces {
		return tempoError("places", 0)
	}
	if !mode.IsValid() {
		return tempoError("rounding", 0)
	}
	return nil
}
func (t *TempoTimeline) Between(from, to TempoPoint, places int, mode rounding.Mode) (TempoElapsed, error) {
	if !t.IsSet() {
		return TempoElapsed{}, tempoError("timeline", 0)
	}
	st := t.state
	a, e := st.location(from)
	if e != nil {
		return TempoElapsed{}, e
	}
	z, e := st.location(to)
	if e != nil {
		return TempoElapsed{}, e
	}
	if st.compare(a, z) > 0 {
		return TempoElapsed{}, tempoError("point", to.Boundary.Measure)
	}
	if e = tempoPrecision(places, mode); e != nil {
		return TempoElapsed{}, e
	}
	return st.between(a, z, places, mode), nil
}
func (st *tempoTimelineState) between(a, z tempoLocation, places int, mode rounding.Mode) TempoElapsed {
	if st.compare(a, z) == 0 {
		v, e := tempomap.SumIntervals(nil, places, mode)
		if e != nil {
			return TempoElapsed{Reading: tempoBad("tempo-number-range")}
		}
		return TempoElapsed{Value: v, Reading: formResolved()}
	}
	length := st.distance(a, z)
	if length == nil {
		return TempoElapsed{Reading: tempoBad("tempo-time-unavailable")}
	}
	if length.Sign() == 0 {
		v, e := tempomap.SumIntervals(nil, places, mode)
		if e != nil {
			return TempoElapsed{Reading: tempoBad("tempo-number-range")}
		}
		return TempoElapsed{Value: v, Reading: formResolved()}
	}
	var intervals []tempomap.PositionInterval
	for _, seg := range st.segments {
		if st.compare(seg.to, a) <= 0 || st.compare(seg.from, z) >= 0 {
			continue
		}
		x, y := seg.from, seg.to
		if st.compare(x, a) < 0 {
			x = a
		}
		if st.compare(y, z) > 0 {
			y = z
		}
		if d := st.distance(x, y); d != nil && d.Sign() == 0 {
			continue
		}
		v, status := st.interval(seg, x, y)
		if status.Resolution != score.ResolutionResolved {
			return TempoElapsed{Reading: status}
		}
		intervals = append(intervals, v)
	}
	if len(intervals) == 0 {
		return TempoElapsed{Reading: tempoBad("tempo-time-unavailable")}
	}
	v, e := tempomap.SumIntervals(intervals, places, mode)
	if e != nil {
		return TempoElapsed{Reading: tempoBad("tempo-number-range")}
	}
	return TempoElapsed{Value: v, Reading: formResolved()}
}
func (t *TempoTimeline) Start(point TempoPoint, places int, mode rounding.Mode) (TempoElapsed, error) {
	if !t.IsSet() {
		return TempoElapsed{}, tempoError("timeline", 0)
	}
	if len(t.state.routes) == 0 {
		return TempoElapsed{}, tempoError("point", point.Boundary.Measure)
	}
	part := t.state.data.Options.Scope.Parts[0]
	s := t.state.routes[0].sides[part]
	return t.Between(TempoPoint{s.ID, s.From}, point, places, mode)
}
func (t *TempoTimeline) Projection() (TempoProjection, error) {
	if !t.IsSet() {
		return TempoProjection{}, tempoError("timeline", 0)
	}
	st := t.state
	p := TempoProjection{Duration: st.data.Duration, Coverage: formResolved(), Reading: st.data.Reading, MapReading: formResolved()}
	if p.Duration == nil {
		p.Coverage = tempoBad("tempo-time-unavailable")
	}
	cuts := make(map[string]bool, len(st.data.Moments))
	for _, m := range st.data.Moments {
		if m.Position != nil {
			cuts[m.Position.Reduce().String()] = true
		}
	}
	for _, s := range st.segments {
		a, z := st.coordinate(s.from), st.coordinate(s.to)
		if a == nil || z == nil {
			p.Coverage = tempoBad("tempo-time-unavailable")
			continue
		}
		if a.Equal(*z) {
			continue
		}
		v, status := st.interval(s, s.from, s.to)
		if status.Resolution != score.ResolutionResolved {
			if p.Coverage.Resolution == score.ResolutionResolved {
				p.Coverage = status
			}
			continue
		}
		if len(p.Intervals) > 0 && !cuts[a.Reduce().String()] {
			last := &p.Intervals[len(p.Intervals)-1]
			if last.Map.Equal(v.Map) && last.To.Equal(v.From) {
				last.To = v.To
				continue
			}
		}
		p.Intervals = append(p.Intervals, v)
	}
	if st.data.Order.Resolution != score.ResolutionResolved {
		p.Reading = st.data.Order
	}
	if !st.data.Complete && p.Reading.Resolution == score.ResolutionResolved {
		p.Reading = tempoBad("tempo-axis-unavailable")
	}
	if p.Coverage.Resolution != score.ResolutionResolved && p.Reading.Resolution == score.ResolutionResolved {
		p.Reading = p.Coverage
	}
	initial := st.initial.Initial
	for _, m := range st.data.Moments {
		if m.Position != nil && m.Position.Sign() == 0 && m.After.Initial.QPM != nil {
			initial = m.After.Initial
		}
	}
	if initial.QPM == nil && p.Reading.Resolution == score.ResolutionResolved {
		p.Reading = initial.Reading
	}
	if p.Reading.Resolution != score.ResolutionResolved {
		p.MapReading = p.Reading
		return notationCopy(p), nil
	}
	for _, g := range st.data.Graduals {
		if g.End != nil && g.Target.QPM != nil {
			end := st.data.Moments[*g.End-1].Position
			if end == nil {
				continue
			}
			for _, m := range st.data.Moments[*g.End:] {
				if m.Position == nil || !m.Position.Equal(*end) {
					break
				}
				if m.After.Current.QPM != nil && !m.After.Current.QPM.Equal(*g.Target.QPM) {
					p.MapReading = tempoBad("tempo-map-unrepresentable")
					return notationCopy(p), nil
				}
			}
		}
	}
	if initial.QPM == nil {
		p.MapReading = tempoBad("tempo-initial-missing")
		return notationCopy(p), nil
	}
	base, e := tempo.NewQuarter(*initial.QPM)
	if e != nil {
		p.MapReading = tempoBad("tempo-number-range")
		return notationCopy(p), nil
	}
	m, e := tempomap.New(base)
	if e != nil {
		p.MapReading = tempoBad("tempo-map-unrepresentable")
		return notationCopy(p), nil
	}
	cs := m.MustChanges()
	for i := 0; i < len(st.data.Moments); {
		j := i + 1
		for j < len(st.data.Moments) && st.data.Moments[i].Position != nil && st.data.Moments[j].Position != nil && st.data.Moments[j].Position.Equal(*st.data.Moments[i].Position) {
			j++
		}
		significant := false
		for _, moment := range st.data.Moments[i:j] {
			for _, id := range moment.Events {
				event := st.data.Events[id-1]
				significant = significant || event.Role != "ignore" && event.Active != nil && *event.Active
			}
		}
		if !significant {
			i = j
			continue
		}
		mm := st.data.Moments[j-1]
		if mm.Position == nil {
			p.MapReading = tempoBad("tempo-time-unavailable")
			return notationCopy(p), nil
		}
		if mm.After.Current.QPM != nil {
			at, err := duration.PositionFromFraction(*mm.Position)
			if err != nil {
				e = err
				break
			}
			value, err := tempo.NewQuarter(*mm.After.Current.QPM)
			if err != nil {
				e = err
				break
			}
			change, err := tempomap.NewMain(tempomap.MustAt(at), value)
			if err != nil {
				e = err
				break
			}
			if mm.Position.Sign() == 0 {
				change, err = change.WithSlot(tempomap.SlotFirst)
				if err != nil {
					e = err
					break
				}
				cs[0] = change
			} else {
				cs = append(cs, change)
			}
			if mm.After.Gradual != 0 {
				g, err := tempomap.NewGradual(tempomap.MustAt(at), tempomap.LinearSpeed)
				if err != nil {
					e = err
					break
				}
				if mm.Position.Sign() == 0 {
					g, err = g.WithSlot(tempomap.SlotSecond)
				} else {
					cs = cs[:len(cs)-1]
				}
				if err != nil {
					e = err
					break
				}
				cs = append(cs, g)
			}
		}
		i = j
	}
	if e == nil {
		p.Map, e = tempoMapChanges(cs)
	}
	if e != nil {
		p.Map = tempomap.Map{}
		p.MapReading = tempoBad("tempo-map-unrepresentable")
	}
	return notationCopy(p), nil
}
func (t *TempoTimeline) Visit(id uint64, places int, mode rounding.Mode) (TempoVisit, error) {
	if !t.IsSet() {
		return TempoVisit{}, tempoError("timeline", 0)
	}
	st := t.state
	if st.performance == nil {
		return TempoVisit{}, tempoError("visit", 0)
	}
	var visit *NoteVisit
	for _, p := range st.performance.state.data.Parts {
		if !slices.Contains(st.data.Options.Scope.Parts, p.Part) {
			continue
		}
		for _, v := range p.Notes {
			if v.ID == id {
				visit = &v
				break
			}
		}
	}
	if visit == nil {
		return TempoVisit{}, tempoError("visit", 0)
	}
	o := visit.Occurrence
	s := st.data.Options.Scope
	if s.Voice != 0 && o.Voice.Target != s.Voice || s.Staff != 0 && o.Staff.Target != s.Staff {
		return TempoVisit{}, tempoError("visit", 0)
	}
	if s.Instrument != 0 {
		refs, e := st.n.NoteInstruments(visit.Note)
		if e != nil {
			return TempoVisit{}, tempoError("visit", 0)
		}
		found := false
		for _, r := range refs {
			found = found || slices.Contains(r.Targets, s.Instrument)
		}
		if !found {
			return TempoVisit{}, tempoError("visit", 0)
		}
	}
	if o.Point == nil {
		return TempoVisit{Visit: id, Condition: notationCopy(visit.Condition), State: TempoState{Current: tempoUnknown(visit.Timing.Reason)}, Start: TempoElapsed{Reading: visit.Timing}, End: TempoElapsed{Reading: visit.Timing}}, nil
	}
	point := TempoPoint{visit.Step, FormBoundary{Measure: o.Point.Measure, Edge: "point", Offset: new(o.Point.Offset)}}
	state, e := t.StateAt(point)
	if e != nil {
		return TempoVisit{}, tempoError("visit", 0)
	}
	if e = tempoPrecision(places, mode); e != nil {
		return TempoVisit{}, e
	}
	out := TempoVisit{Visit: id, Condition: notationCopy(visit.Condition), State: state}
	out.Start, e = t.Start(point, places, mode)
	if e != nil {
		return TempoVisit{}, e
	}
	out.End.Reading = visit.Timing
	if visit.End != nil {
		endLoc, ok := st.timeLocation(*visit.End)
		if ok {
			part := st.data.Options.Scope.Parts[0]
			endStep := st.routes[endLoc.route].sides[part]
			// A note end may be known in Performance but lie beyond this
			// tempo calculation's bounded prefix. Never return prefix time
			// as if it were the elapsed time to that later note end.
			if _, err := st.location(TempoPoint{endStep.ID, endLoc.boundary}); err != nil {
				out.End.Reading = st.data.Order
				if out.End.Reading.Resolution == score.ResolutionResolved {
					out.End.Reading = tempoBad("tempo-time-unavailable", visit.Note)
				}
			} else {
				start := tempoLocation{0, st.routes[0].sides[part].From}
				out.End = st.between(start, endLoc, places, mode)
			}
		} else {
			out.End.Reading = tempoBad("tempo-time-unavailable", visit.Note)
		}
	}
	return notationCopy(out), nil
}
func (st *tempoTimelineState) timeLocation(x fraction.Fraction) (tempoLocation, bool) {
	for i, r := range st.routes {
		if r.start == nil || r.length == nil {
			continue
		}
		end, e := r.start.Add(*r.length)
		if e != nil || x.Less(*r.start) || x.Greater(end) {
			continue
		}
		part := st.data.Options.Scope.Parts[0]
		s := r.sides[part]
		base := st.axes[part].offset(s.From)
		if base == nil {
			continue
		}
		off, e := x.Sub(*r.start)
		if e != nil {
			continue
		}
		off, e = off.Add(*base)
		if e == nil {
			return tempoLocation{i, FormBoundary{Measure: s.From.Measure, Edge: "point", Offset: &off}}, true
		}
	}
	return tempoLocation{}, false
}
