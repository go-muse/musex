package musicxml

import (
	"math/big"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
)

func tempoMissing() TempoValue {
	return TempoValue{Reading: formStatus(score.ResolutionMissing, "tempo-initial-missing")}
}
func tempoUnknown(reason string, ids ...score.StructureID) TempoValue {
	return TempoValue{Reading: tempoBad(reason, ids...)}
}
func tempoInitial(t tempo.Tempo) TempoState {
	v := tempoMissing()
	s := TempoState{Initial: v, Main: v, Current: v, Reading: v.Reading}
	if t.IsSet() {
		q, e := t.QuartersPerMinute()
		if e == nil {
			v = TempoValue{QPM: new(q), Origin: &TempoOrigin{Parameter: true}, Reading: formResolved()}
			s = TempoState{Initial: v, Main: v, Current: v, Deviating: new(false), Reading: formResolved()}
		}
	}
	return s
}
func tempoStateReading(s TempoState) FormStatus {
	for _, v := range []TempoValue{s.Current, s.Main, s.Initial} {
		if v.Reading.Resolution != score.ResolutionResolved {
			return v.Reading
		}
	}
	if s.Deviating == nil {
		return tempoBad("tempo-role-unavailable")
	}
	return formResolved()
}
func (st *tempoTimelineState) event(d TempoDeclaration, p TempoPoint, cond *PassEvaluation, proved bool) TempoEvent {
	r := st.readings[d.Node]
	e := TempoEvent{Node: d.Node, Point: p, Condition: cond, RoleBasis: "unavailable", NumberBasis: "unavailable", RelationBasis: "not-applicable", LawBasis: "not-applicable", Reading: formResolved(), Active: new(true)}
	in := TempoInput{}
	if i, ok := st.inputs[d.Node]; ok {
		e.Input = new(i)
		in = st.data.Options.Inputs[i]
	}
	if in.Role == "ignore" {
		e.Role = "ignore"
		e.RoleBasis = "parameter"
		e.NumberBasis = "not-applicable"
		e.Reading = formResolved()
		e.Active = new(false)
		return e
	}
	switch r.Command {
	case "a-tempo", "tempo-i":
		e.Role = r.Command
		e.RoleBasis = "words-profile"
	case "accelerando", "ritardando":
		e.Role = "gradual"
		e.RoleBasis = "words-profile"
	case "ritenuto":
		e.Reading = tempoBad("tempo-ritenuto-ambiguous", d.Node)
	}
	if in.Role != "" {
		e.Role = in.Role
		e.RoleBasis = "parameter"
		if r.Command == "ritenuto" {
			e.Reading = formResolved()
		}
	}
	if e.Role == "" && (r.Form == "absolute" || len(r.Terms) > 0) && st.data.Options.AbsoluteRole != "" {
		e.Role = st.data.Options.AbsoluteRole
		e.RoleBasis = "absolute-profile"
	}
	if r.Exact.IsSet() {
		q, err := r.Exact.QuartersPerMinute()
		if err == nil {
			e.QPM = new(q)
			e.NumberBasis = "source"
		}
	}
	if in.Number != "" {
		e.NumberBasis = "parameter"
		if in.Number == "caller" {
			q, err := in.Value.QuartersPerMinute()
			if err == nil {
				e.QPM = new(q)
			}
		} else if r.Number.Lower != nil && r.Number.Upper != nil && len(r.Sides) == 1 && r.Sides[0].Value != nil {
			v := tempoRat(*r.Number.Lower)
			switch in.Number {
			case "upper":
				v = tempoRat(*r.Number.Upper)
			case "middle":
				v.Add(v, tempoRat(*r.Number.Upper))
				v.Quo(v, big.NewRat(2, 1))
			}
			v.Mul(v, tempoRat(*r.Sides[0].Value))
			v.Mul(v, big.NewRat(4, 1))
			var why string
			e.QPM, why = tempoFraction(v)
			if why != "" {
				e.Reading = tempoBad(why, d.Node)
			}
		}
	}
	if e.Role == "modulation" {
		e.RelationBasis = "parameter"
		e.NumberBasis = "not-applicable"
	}
	if e.Role == "gradual" {
		e.NumberBasis = "not-applicable"
		e.LawBasis = "unavailable"
		if in.Law != 0 {
			e.LawBasis = "parameter"
		}
	}
	if e.Role == "a-tempo" || e.Role == "tempo-i" {
		e.NumberBasis = "not-applicable"
	}
	if e.Role == "" {
		if r.Form == "relation" {
			e.Reading = tempoBad("tempo-old-side-missing", d.Node)
		} else {
			e.Reading = tempoBad("tempo-role-unavailable", d.Node)
		}
	} else if (e.Role == "main" || e.Role == "jump") && e.QPM == nil {
		e.Reading = tempoBad("tempo-reading-unavailable", d.Node)
	}
	if r.Reading.Resolution != score.ResolutionResolved && e.QPM == nil && e.Role != "gradual" {
		e.Reading = r.Reading
		e.Reading.Related = st.n.state.pitchIDs(e.Reading.Related, []score.StructureID{d.Node})
	}
	if !proved {
		e.Reading = tempoBad("tempo-scope-unavailable", d.Node)
		e.Active = nil
	}
	if cond != nil {
		if cond.Active == nil {
			e.Active = nil
			e.Reading = tempoBad("tempo-condition-unavailable", d.Node)
		} else if !*cond.Active {
			e.Active = new(false)
			e.Reading = formResolved()
		}
	}
	return e
}
func tempoValueAt(q *fraction.Fraction, m uint64) TempoValue {
	if q == nil {
		return tempoUnknown("tempo-reading-unavailable")
	}
	return TempoValue{QPM: q, Origin: &TempoOrigin{Moment: m}, Reading: formResolved()}
}
func (st *tempoTimelineState) action(e *TempoEvent, before TempoState, m TempoMoment) TempoState {
	s := notationCopy(before)
	s.Gradual = 0
	v := tempoValueAt(e.QPM, m.ID)
	switch e.Role {
	case "main":
		s.Main = v
		s.Current = v
		s.Deviating = new(false)
		if m.Position != nil && m.Position.Sign() == 0 {
			s.Initial = v
		}
	case "jump":
		s.Current = v
		s.Deviating = new(true)
	case "a-tempo":
		if s.Deviating != nil && *s.Deviating && s.Main.QPM != nil {
			s.Current = s.Main
			s.Deviating = new(false)
			e.QPM = s.Current.QPM
		} else {
			s.Current = tempoUnknown("tempo-return-unavailable", e.Node)
			e.Reading = s.Current.Reading
		}
	case "tempo-i":
		if s.Initial.QPM != nil {
			s.Current = s.Initial
			s.Main = s.Initial
			s.Deviating = new(false)
			e.QPM = s.Current.QPM
		} else {
			s.Current = tempoUnknown("tempo-return-unavailable", e.Node)
			s.Main = s.Current
			e.Reading = s.Current.Reading
		}
	case "modulation":
		r := st.readings[e.Node]
		in := st.data.Options.Inputs[*e.Input]
		if len(r.Sides) == 2 && r.Sides[0].Value != nil && r.Sides[1].Value != nil && before.Current.QPM != nil && r.RelationReading.Resolution == score.ResolutionResolved {
			old, newValue := r.Sides[0].Value, r.Sides[1].Value
			if in.OldSide == "right" {
				old, newValue = newValue, old
			}
			rat := new(big.Rat).Mul(tempoRat(*before.Current.QPM), tempoRat(*newValue))
			rat.Quo(rat, tempoRat(*old))
			var why string
			e.QPM, why = tempoFraction(rat)
			if why != "" {
				e.Reading = tempoBad(why, e.Node)
			}
		}
		s.Current = tempoValueAt(e.QPM, m.ID)
		s.Main = s.Current
		s.Deviating = new(false)
		if e.QPM == nil {
			e.Reading = tempoBad("tempo-reading-unavailable", e.Node)
		}
	case "gradual":
		s.Gradual = m.ID
		s.Deviating = new(true)
		s.Current = tempoUnknown("tempo-gradual-end-unavailable", e.Node)
	default:
		s.Current = v
		s.Main = tempoUnknown("tempo-role-unavailable", e.Node)
		s.Deviating = nil
	}
	if e.Reading.Resolution != score.ResolutionResolved && e.QPM == nil && e.Role != "gradual" {
		s.Current.Reading = e.Reading
	}
	s.Reading = tempoStateReading(s)
	return s
}
func tempoMergeValue(a, b TempoValue) TempoValue {
	if a.QPM != nil && b.QPM != nil && a.QPM.Equal(*b.QPM) {
		v := a
		if (a.Origin == nil) != (b.Origin == nil) || a.Origin != nil && b.Origin != nil && *a.Origin != *b.Origin {
			v.Origin = nil
		}
		return v
	}
	return tempoUnknown("tempo-condition-unavailable")
}
func (st *tempoTimelineState) interpret() {
	state := notationCopy(st.initial)
	pending := -1
	for mi := range st.data.Moments {
		m := &st.data.Moments[mi]
		m.Before = notationCopy(state)
		var active []int
		unknown := false
		for _, id := range m.Events {
			idx := int(id - 1)
			e := st.data.Events[idx]
			if e.Active == nil {
				unknown = true
				active = append(active, idx)
			} else if *e.Active {
				active = append(active, idx)
			}
		}
		if len(active) == 0 {
			m.After = notationCopy(state)
			continue
		}
		previous := notationCopy(state)
		if pending >= 0 {
			g := &st.data.Graduals[pending]
			previous.Current = st.data.Moments[g.Start-1].Before.Current
		}
		var results []TempoState
		for _, idx := range active {
			e := &st.data.Events[idx]
			results = append(results, st.action(e, previous, *m))
		}
		chosen := results[0]
		conflict := false
		for i := 1; i < len(active); i++ {
			a, z := st.data.Events[active[0]], st.data.Events[active[i]]
			if a.Role != z.Role || (a.QPM == nil) != (z.QPM == nil) || a.QPM != nil && !a.QPM.Equal(*z.QPM) {
				conflict = true
			}
			if a.Role == "gradual" {
				la, lz := tempomap.Law(0), tempomap.Law(0)
				if a.Input != nil {
					la = st.data.Options.Inputs[*a.Input].Law
				}
				if z.Input != nil {
					lz = st.data.Options.Inputs[*z.Input].Law
				}
				conflict = conflict || la != lz || tempoDirection(st.readings[a.Node]) != tempoDirection(st.readings[z.Node])
			}
		}
		ids := make([]score.StructureID, 0, len(active))
		allNumeric := true
		var q *fraction.Fraction
		for _, idx := range active {
			e := st.data.Events[idx]
			ids = append(ids, e.Node)
			if e.QPM == nil {
				allNumeric = false
			} else if q == nil {
				q = e.QPM
			} else if !q.Equal(*e.QPM) {
				allNumeric = false
			}
		}
		roleUnknown := false
		for _, idx := range active {
			e := st.data.Events[idx]
			if e.Reading.Resolution != score.ResolutionResolved {
				roleUnknown = true
			}
		}
		if conflict {
			chosen = previous
			chosen.Current = tempoUnknown("tempo-candidate-conflict", ids...)
			chosen.Main = chosen.Current
			chosen.Deviating = nil
			m.Reading = chosen.Current.Reading
			// A shared exact value remains independently known when only role is missing.
			onlyRoles := allNumeric
			hasMissing := false
			for _, idx := range active {
				e := st.data.Events[idx]
				onlyRoles = onlyRoles && (e.Role == "" || e.Role == "main" || e.Role == "jump")
				hasMissing = hasMissing || e.Role == ""
			}
			if onlyRoles && hasMissing {
				chosen.Current = tempoValueAt(q, m.ID)
				m.Reading = tempoBad("tempo-role-unavailable", ids...)
			}
		} else if roleUnknown {
			m.Reading = st.data.Events[active[0]].Reading
		}
		if unknown {
			reason := "tempo-condition-unavailable"
			scopeUnknown := false
			for _, idx := range active {
				if st.data.Events[idx].Reading.Reason == "tempo-scope-unavailable" {
					scopeUnknown = true
				}
			}
			if scopeUnknown {
				reason = "tempo-scope-unavailable"
				chosen.Current = tempoUnknown(reason, ids...)
				chosen.Main = chosen.Current
				chosen.Deviating = nil
			} else {
				chosen.Initial = tempoMergeValue(previous.Initial, chosen.Initial)
				chosen.Main = tempoMergeValue(previous.Main, chosen.Main)
				chosen.Current = tempoMergeValue(previous.Current, chosen.Current)
				if previous.Deviating == nil || chosen.Deviating == nil || *previous.Deviating != *chosen.Deviating {
					chosen.Deviating = nil
				}
			}
			m.Reading = formStatus(score.ResolutionAmbiguous, reason, ids...)
			chosen.Gradual = 0
		}
		if pending >= 0 {
			g := &st.data.Graduals[pending]
			g.End = new(m.ID)
			g.Bounds = formResolved()
			target := chosen.Current
			independent := !unknown && !conflict && target.QPM != nil
			for _, idx := range active {
				role := st.data.Events[idx].Role
				independent = independent && role != "gradual" && role != "modulation"
			}
			if independent {
				g.Target = target
				g.Reading = formResolved()
				start := &st.data.Moments[g.Start-1]
				startQ := start.Before.Current.QPM
				if startQ == nil {
					g.Reading = start.Before.Current.Reading
				} else if g.Direction == "faster" && target.QPM.Less(*startQ) || g.Direction == "slower" && target.QPM.Greater(*startQ) {
					g.Reading = tempoBad("tempo-gradual-direction-conflict", ids...)
				} else if g.Law == 0 {
					g.Reading = tempoBad("tempo-law-missing", ids...)
				}
				if g.Reading.Resolution == score.ResolutionResolved {
					start.After.Current = tempoValueAt(startQ, g.Start)
					start.After.Reading = tempoStateReading(start.After)
					m.Before.Current = TempoValue{QPM: target.QPM, Origin: &TempoOrigin{Moment: g.Start}, Reading: formResolved()}
					m.Before.Reading = tempoStateReading(m.Before)
				}
			} else {
				g.Bounds = tempoBad("tempo-gradual-end-unavailable", ids...)
				g.Reading = g.Bounds
			}
			pending = -1
		}
		if !unknown && !conflict && st.data.Events[active[0]].Role == "gradual" {
			e := st.data.Events[active[0]]
			r := st.readings[e.Node]
			direction := tempoDirection(r)
			g := TempoGradual{Start: m.ID, Direction: direction, Bounds: tempoBad("tempo-gradual-end-unavailable", e.Node), Reading: tempoBad("tempo-gradual-end-unavailable", e.Node), Target: tempoUnknown("tempo-gradual-end-unavailable", e.Node)}
			if e.Input != nil {
				g.Law = st.data.Options.Inputs[*e.Input].Law
			}
			st.data.Graduals = append(st.data.Graduals, g)
			pending = len(st.data.Graduals) - 1
		}
		chosen.Reading = tempoStateReading(chosen)
		if m.Reading.Resolution != score.ResolutionResolved {
			chosen.Reading = m.Reading
		}
		state = chosen
		m.After = notationCopy(state)
	}
	st.gradualIndex = make(map[uint64]int, len(st.data.Graduals))
	for i, g := range st.data.Graduals {
		st.gradualIndex[g.Start] = i
	}
	// Finalize every stored snapshot after endpoints are established. Inactive
	// events inside a completed region retain the same interpolated history.
	for i := range st.data.Moments {
		m := &st.data.Moments[i]
		for _, state := range []*TempoState{&m.Before, &m.After} {
			if state.Gradual != 0 {
				*state = st.gradualState(*state, st.locations[i])
				state.Reading = tempoStateReading(*state)
			}
		}
	}
	for _, g := range st.data.Graduals {
		if g.Reading.Resolution != score.ResolutionResolved {
			m := &st.data.Moments[g.Start-1]
			m.After.Current = tempoUnknown(g.Reading.Reason, g.Reading.Related...)
			m.After.Reading = tempoStateReading(m.After)
		}
	}
	for _, m := range st.data.Moments {
		if m.Reading.Resolution != score.ResolutionResolved && st.data.Reading.Resolution == score.ResolutionResolved {
			st.data.Reading = m.Reading
		}
		if m.After.Reading.Resolution != score.ResolutionResolved && st.data.Reading.Resolution == score.ResolutionResolved {
			st.data.Reading = m.After.Reading
		}
	}
	if len(st.data.Unplaced) > 0 {
		st.data.Reading = tempoBad("tempo-position-unavailable", st.data.Unplaced...)
	}
	st.buildSegments()
}

func tempoDirection(r TempoReading) string {
	switch r.Command {
	case "accelerando":
		return "faster"
	case "ritardando", "ritenuto":
		return "slower"
	default:
		return "unknown"
	}
}
