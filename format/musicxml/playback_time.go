package musicxml

import (
	"math/big"
	"slices"
	"strconv"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

// NotePerformanceTime reads independent formal note boundaries and authored offsets.
func (n *Notation) NotePerformanceTime(note score.StructureID) (NotePerformanceTime, error) {
	if !n.IsSet() {
		return NotePerformanceTime{}, playbackError("receiver", 0, 0)
	}
	i, ok := n.state.noteIndex[note]
	if !ok {
		return NotePerformanceTime{}, playbackError("note", note, 0)
	}
	m := n.state.notes[i]
	start := n.state.rhythmPosition(m.Time.Start)
	var end *fraction.Fraction
	if m.Time.Start != nil && m.Time.End != nil {
		end = n.state.rhythmPosition(&score.StructurePoint{Measure: m.Time.Start.Measure, Offset: *m.Time.End})
	}
	return notationCopy(n.performanceTime(m, 0, start, end, start, end)), nil
}

// NotePerformanceTime reads offsets on an existing visit of the bounded route.
func (p *Performance) NotePerformanceTime(visit uint64) (NotePerformanceTime, error) {
	r, e := p.playbackReader(visit, PlaybackSelection{})
	if e != nil {
		return NotePerformanceTime{}, e
	}
	v := r.visit
	return notationCopy(r.n.performanceTime(*r.note, visit, v.Start, v.End, v.Start, v.End)), nil
}
func (n *Notation) performanceTime(m NoteMaterial, visit uint64, wstart, wend, start, end *fraction.Fraction) NotePerformanceTime {
	out := NotePerformanceTime{Note: m.Node, Visit: visit, WrittenStart: wstart, WrittenEnd: wend, Start: start, End: end, AttackReading: formStatus(score.ResolutionMissing, "performance-field-absent"), ReleaseReading: formStatus(score.ResolutionMissing, "performance-field-absent"), Bounds: formResolved()}
	d, _ := n.PerformanceDeclaration(m.Node)
	for _, entry := range []struct {
		name     string
		amount   **fraction.Fraction
		boundary **fraction.Fraction
		reading  *FormStatus
		tie      string
	}{{"attack", &out.Attack, &out.Start, &out.AttackReading, "stop"}, {"release", &out.Release, &out.End, &out.ReleaseReading, "start"}} {
		f := performanceField(d, "@"+entry.name)
		if f == nil {
			continue
		}
		*entry.reading = f.Reading
		if f.Value == nil || f.Value.Number == nil {
			*entry.boundary = nil
			continue
		}
		if m.Time.Divisions == nil || *m.Time.Divisions <= 0 {
			*entry.reading = formUnavailable("performance-time-unavailable", m.Node)
			*entry.boundary = nil
			continue
		}
		div, e := decimal(*m.Time.Divisions)
		if e != nil || div.Sign() <= 0 {
			*entry.reading = formUnavailable("performance-time-unavailable", m.Node)
			*entry.boundary = nil
			continue
		}
		rat := new(big.Rat).Quo(tempoRat(*f.Value.Number), tempoRat(div))
		rat.Quo(rat, big.NewRat(4, 1))
		var why string
		*entry.amount, why = performanceFraction(rat)
		if why != "" {
			*entry.reading = formUnavailable(why, m.Node)
			*entry.boundary = nil
			continue
		}
		forbidden := false
		for _, marker := range n.state.relationMarkers {
			if marker.Note == m.Node && marker.Kind == NoteRelationTie && (marker.Type == entry.tie || marker.Type != "start" && marker.Type != "stop") {
				forbidden = true
			}
		}
		if forbidden {
			*entry.reading = formUnavailable("performance-tie-parameter", m.Node)
			*entry.boundary = nil
			continue
		}
		if *entry.boundary == nil {
			*entry.reading = formUnavailable("performance-time-unavailable", m.Node)
			continue
		}
		rat.Add(tempoRat(**entry.boundary), rat)
		*entry.boundary, why = performanceFraction(rat)
		if why != "" {
			*entry.reading = formUnavailable(why, m.Node)
		}
	}
	if out.Start == nil || out.End == nil {
		out.Bounds = formUnavailable("performance-time-unavailable", m.Node)
	} else if out.End.Less(*out.Start) {
		out.Bounds = formUnavailable("performance-time-order", m.Node)
	}
	return out
}

// SwingPair applies one effective swing declaration to an eligible source pair.
func (n *Notation) SwingPair(declaration, first, second score.StructureID) (SwingPairResult, error) {
	if !n.IsSet() {
		return SwingPairResult{}, playbackError("receiver", 0, 0)
	}
	return n.swingPair(nil, declaration, first, second, 0, 0)
}

// SwingPair applies swing to two existing route visits, preserving source identity.
func (p *Performance) SwingPair(declaration score.StructureID, firstVisit, secondVisit uint64) (SwingPairResult, error) {
	if !p.IsSet() {
		return SwingPairResult{}, playbackError("receiver", 0, 0)
	}
	a, e := p.playbackReader(firstVisit, PlaybackSelection{})
	if e != nil {
		return SwingPairResult{}, e
	}
	z, e := p.playbackReader(secondVisit, PlaybackSelection{})
	if e != nil {
		return SwingPairResult{}, e
	}
	if firstVisit == secondVisit {
		return SwingPairResult{}, playbackError("visit", 0, firstVisit)
	}
	return p.state.notation.swingPair(p, declaration, a.q.Note, z.q.Note, firstVisit, secondVisit)
}
func (n *Notation) swingPair(p *Performance, declaration, first, second score.StructureID, fv, sv uint64) (SwingPairResult, error) {
	d, e := n.PerformanceDeclaration(declaration)
	if e != nil || d.Kind != "swing" {
		return SwingPairResult{}, playbackError("declaration", declaration, 0)
	}
	for _, id := range []score.StructureID{first, second} {
		if _, ok := n.state.noteIndex[id]; !ok {
			return SwingPairResult{}, playbackError("note", id, 0)
		}
	}
	if p == nil && first == second {
		return SwingPairResult{}, playbackError("note", second, 0)
	}
	a, z := n.state.notes[n.state.noteIndex[first]], n.state.notes[n.state.noteIndex[second]]
	result := SwingPairResult{Declaration: declaration, First: first, Second: second, FirstVisit: fv, SecondVisit: sv, Reading: formUnavailable("performance-swing-inapplicable", declaration, first, second)}
	var err error
	if p == nil {
		result.FirstTime, err = n.NotePerformanceTime(first)
		if err != nil {
			return result, err
		}
		result.SecondTime, err = n.NotePerformanceTime(second)
	} else {
		result.FirstTime, err = p.NotePerformanceTime(fv)
		if err != nil {
			return result, err
		}
		result.SecondTime, err = p.NotePerformanceTime(sv)
	}
	if err != nil {
		return result, err
	}
	field := performanceField(d, "$swing")
	if field == nil || field.Value == nil || field.Value.Swing == nil {
		return result, nil
	}
	s := field.Value.Swing
	if s.Form == "straight" {
		result.FirstShare = new(fraction.MustNew(1, 2))
		result.SecondShare = new(fraction.MustNew(1, 2))
	} else if s.First != nil && s.Second != nil {
		sum := new(big.Rat).Add(tempoRat(*s.First), tempoRat(*s.Second))
		if sum.Sign() <= 0 {
			return result, nil
		}
		result.FirstShare, _ = performanceFraction(new(big.Rat).Quo(tempoRat(*s.First), sum))
		result.SecondShare, _ = performanceFraction(new(big.Rat).Quo(tempoRat(*s.Second), sum))
	}
	if result.FirstShare == nil || result.SecondShare == nil {
		return result, nil
	}
	part := n.state.rhythmOccurrences[first].Part
	if part != d.Part || n.state.rhythmOccurrences[second].Part != part {
		return result, nil
	}
	var ca, cz PlaybackContext
	if p == nil {
		ca, err = n.SourcePlayback(PlaybackQuery{Part: part, Note: first})
		if err == nil {
			cz, err = n.SourcePlayback(PlaybackQuery{Part: part, Note: second})
		}
	} else {
		ca, err = p.PlaybackForVisit(fv, PlaybackSelection{})
		if err == nil {
			cz, err = p.PlaybackForVisit(sv, PlaybackSelection{})
		}
	}
	if err != nil {
		return result, err
	}
	effective := func(c PlaybackContext) bool {
		for _, slot := range c.Effective {
			if slot.Parameter == "swing" && slot.Reading.Resolution == score.ResolutionResolved && slot.Value != nil && slices.ContainsFunc(slot.Sources, func(e PlaybackEvidence) bool { return e.Node == declaration }) {
				return true
			}
		}
		return false
	}
	if !effective(ca) || !effective(cz) {
		return result, nil
	}
	voice := n.state.rhythmOccurrences[first].Voice
	other := n.state.rhythmOccurrences[second].Voice
	if voice.Target == 0 || voice.Target != other.Target || voice.Origin == score.OriginUnavailable || other.Origin == score.OriginUnavailable {
		return result, nil
	}
	u := fraction.MustNew(1, 8)
	if s.Type == "16th" {
		u = fraction.MustNew(1, 16)
	}
	for _, m := range []NoteMaterial{a, z} {
		if m.Grace || m.Kind == MaterialRest || m.Kind == MaterialAmbiguous || m.Rhythm.Type == nil || *m.Rhythm.Type != s.Type || m.Rhythm.Dots != 0 || !m.Time.Length.IsValid() || !m.Time.Length.Equal(u) || m.Rhythm.ActualNotes != nil && m.Rhythm.NormalNotes != nil && *m.Rhythm.ActualNotes != *m.Rhythm.NormalNotes {
			return result, nil
		}
	}
	start, end := result.FirstTime.WrittenStart, result.SecondTime.WrittenStart
	if start == nil || end == nil || result.SecondTime.WrittenEnd == nil {
		return result, nil
	}
	delta, err := end.Sub(*start)
	if err != nil || !delta.Equal(u) {
		return result, nil
	}
	if p == nil {
		for _, m := range n.state.notes {
			if n.state.rhythmOccurrences[m.Node].Voice.Target == voice.Target {
				at := n.state.rhythmPosition(m.Time.Start)
				if at != nil && at.Greater(*start) && at.Less(*end) {
					return result, nil
				}
			}
		}
	} else {
		for _, pp := range p.state.data.Parts {
			if pp.Part == part {
				for _, v := range pp.Notes {
					if v.Occurrence.Voice.Target == voice.Target && v.Start != nil && v.Start.Greater(*start) && v.Start.Less(*end) {
						return result, nil
					}
				}
			}
		}
	}
	if !n.swingMetric(a, u) {
		result.Reading = formUnavailable("performance-swing-metric-unavailable", first)
		return result, nil
	}
	middle := new(big.Rat).Mul(tempoRat(u), big.NewRat(2, 1))
	middle.Mul(middle, tempoRat(*result.FirstShare))
	middle.Add(middle, tempoRat(*start))
	mid, why := performanceFraction(middle)
	if why != "" {
		result.Reading = formUnavailable(why)
		return result, nil
	}
	result.FirstTime = n.performanceTime(a, fv, result.FirstTime.WrittenStart, result.FirstTime.WrittenEnd, start, mid)
	result.SecondTime = n.performanceTime(z, sv, result.SecondTime.WrittenStart, result.SecondTime.WrittenEnd, mid, result.SecondTime.WrittenEnd)
	result.Reading = formResolved()
	return result, nil
}
func (n *Notation) swingMetric(m NoteMaterial, u fraction.Fraction) bool {
	if m.Time.Start == nil {
		return false
	}
	o := n.state.rhythmOccurrences[m.Node]
	sel, e := n.TimeAt(score.StructureScope{Part: o.Part, Staff: o.Staff.Target}, *m.Time.Start)
	if e != nil || sel.Status.Resolution != score.ResolutionResolved {
		return false
	}
	var time *TimeDeclaration
	for _, t := range n.state.times {
		if t.Node == sel.Node {
			time = &t
		}
	}
	if time == nil || time.SenzaMisura != nil || time.Interchangeable != nil || len(time.Components) != 2 {
		return false
	}
	beats, err := strconv.ParseInt(time.Components[0].Value, 10, 64)
	if err != nil || beats <= 0 {
		return false
	}
	den, err := strconv.ParseInt(time.Components[1].Value, 10, 64)
	if err != nil || den <= 0 {
		return false
	}
	if beats > 3 && beats%3 == 0 {
		return false
	}
	length := new(big.Rat).SetFrac(big.NewInt(beats), big.NewInt(den))
	f, _ := n.Form(o.Part)
	var measureLength *fraction.Fraction
	for _, fm := range f.Measures {
		if fm.Node == m.Time.Start.Measure {
			measureLength = fm.Length
		}
	}
	if measureLength == nil || tempoRat(*measureLength).Cmp(length) != 0 {
		return false
	}
	for _, mn := range n.state.measures {
		if mn.Node == m.Time.Start.Measure && (mn.Implicit != nil && *mn.Implicit || mn.Inferred) {
			return false
		}
	}
	pair := new(big.Rat).Mul(tempoRat(u), big.NewRat(2, 1))
	beat := new(big.Rat).SetFrac(big.NewInt(1), big.NewInt(den))
	if !new(big.Rat).Quo(beat, pair).IsInt() {
		return false
	}
	return new(big.Rat).Quo(tempoRat(m.Time.Start.Offset), pair).IsInt()
}
