package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

func rhythmScopeMatches(want, have score.StructureScope, common bool) bool {
	return (want.Part == 0 || want.Part == have.Part) && (want.Voice == 0 || want.Voice == have.Voice) && (want.Staff == 0 || want.Staff == have.Staff || (common && have.Staff == 0))
}
func (n Notation) rhythmScope(scope score.StructureScope, noVoice bool) (map[score.StructureID]bool, error) {
	if noVoice && scope.Voice != 0 {
		return nil, ErrNotation
	}
	return n.materialScope(scope)
}

// Times returns source time signatures, including declarations without a numeric reading.
func (n Notation) Times(scope score.StructureScope) ([]TimeDeclaration, error) {
	if _, err := n.rhythmScope(scope, true); err != nil {
		return nil, err
	}
	var out []TimeDeclaration
	for _, t := range n.state.times {
		if rhythmScopeMatches(scope, t.Scope, t.ScopeReading.Resolution == score.ResolutionResolved) {
			out = append(out, notationCopy(t))
		}
	}
	return out, nil
}
func (st *notationState) rhythmPosition(p *score.StructurePoint) *fraction.Fraction {
	if p == nil {
		return nil
	}
	base, ok := st.measureStarts[p.Measure]
	if !ok {
		return nil
	}
	v, err := base.Add(p.Offset)
	if err != nil {
		return nil
	}
	return new(v)
}
func (st *notationState) rhythmRank(id score.StructureID) int { return st.sourceIndex[id] }

// TimeAt selects the last applicable source declaration in musical and source order.
func (n Notation) TimeAt(scope score.StructureScope, at score.StructurePoint) (TimeSelection, error) {
	if scope.Part == 0 || scope.Staff == 0 || scope.Voice != 0 || !at.Offset.IsValid() || at.Offset.Sign() < 0 {
		return TimeSelection{}, ErrNotation
	}
	if _, err := n.rhythmScope(scope, true); err != nil {
		return TimeSelection{}, err
	}
	me, ok, err := n.state.structure.Node(at.Measure)
	if err != nil || !ok || me.Kind != score.StructureMeasure || me.Parent != scope.Part {
		return TimeSelection{}, ErrNotation
	}
	pos := n.state.rhythmPosition(&at)
	var chosen *TimeDeclaration
	var chosenPos *fraction.Fraction
	potential := make(map[score.StructureID]bool)
	for _, t := range n.state.times {
		if t.Scope.Part != scope.Part || (t.ScopeReading.Resolution == score.ResolutionResolved && t.Scope.Staff != 0 && t.Scope.Staff != scope.Staff) {
			continue
		}
		tp := n.state.rhythmPosition(t.Point)
		if pos != nil && tp != nil && tp.Greater(*pos) {
			continue
		}
		if pos == nil || tp == nil || t.ScopeReading.Resolution != score.ResolutionResolved {
			potential[t.Node] = true
			continue
		}
		if chosen == nil || tp.Greater(*chosenPos) || (tp.Equal(*chosenPos) && n.state.rhythmRank(t.Node) > n.state.rhythmRank(chosen.Node)) {
			chosen = new(t)
			chosenPos = tp
		}
	}
	var candidates []score.StructureID
	for _, t := range n.state.times {
		if chosen != nil && t.Node == chosen.Node {
			candidates = append(candidates, t.Node)
			continue
		}
		if !potential[t.Node] {
			continue
		}
		tp := n.state.rhythmPosition(t.Point)
		if chosen != nil && tp != nil && (tp.Less(*chosenPos) || (tp.Equal(*chosenPos) && n.state.rhythmRank(t.Node) < n.state.rhythmRank(chosen.Node))) {
			continue
		}
		candidates = append(candidates, t.Node)
	}
	if pos == nil && len(candidates) > 0 {
		return TimeSelection{Candidates: candidates, Status: rhythmStatus(score.ResolutionUnavailable, "position-unavailable", candidates...)}, nil
	}
	if chosen != nil && len(candidates) == 1 {
		return TimeSelection{Node: chosen.Node, Candidates: candidates, Status: rhythmResolved()}, nil
	}
	if len(candidates) > 0 {
		return TimeSelection{Candidates: candidates, Status: rhythmStatus(score.ResolutionUnavailable, "time-selection-unavailable", candidates...)}, nil
	}
	return TimeSelection{Status: rhythmStatus(score.ResolutionMissing, "time-missing")}, nil
}

// TupletMarkers returns each source tuplet marker in document order.
func (n Notation) TupletMarkers(scope score.StructureScope) ([]TupletMarker, error) {
	ids, err := n.rhythmScope(scope, false)
	if err != nil {
		return nil, err
	}
	var out []TupletMarker
	for _, m := range n.state.tupletMarkers {
		if ids[m.Node] {
			out = append(out, notationCopy(m))
		}
	}
	return out, nil
}
func rhythmGroupMatches(ids map[score.StructureID]bool, markers, members []score.StructureID) bool {
	for _, id := range markers {
		if ids[id] {
			return true
		}
	}
	for _, id := range members {
		if ids[id] {
			return true
		}
	}
	return false
}

// Tuplets returns complete candidate records without trimming their membership.
func (n Notation) Tuplets(scope score.StructureScope) ([]TupletGroup, error) {
	ids, err := n.rhythmScope(scope, false)
	if err != nil {
		return nil, err
	}
	var out []TupletGroup
	for _, g := range n.state.tuplets {
		if rhythmGroupMatches(ids, g.Markers, g.Members) {
			out = append(out, notationCopy(g))
		}
	}
	return out, nil
}

// Tuplet returns a candidate by its first source marker, or false for an existing nonkey node.
func (n Notation) Tuplet(key score.StructureID) (TupletGroup, bool, error) {
	if !n.valid(key) {
		return TupletGroup{}, false, ErrNotation
	}
	for _, g := range n.state.tuplets {
		if g.Key == key {
			return notationCopy(g), true, nil
		}
	}
	return TupletGroup{}, false, nil
}

// BeamMarkers returns the retained explicit beams in document order.
func (n Notation) BeamMarkers(scope score.StructureScope) ([]BeamMarker, error) {
	ids, err := n.rhythmScope(scope, false)
	if err != nil {
		return nil, err
	}
	var out []BeamMarker
	for _, m := range n.state.beamMarkers {
		if ids[m.Node] {
			out = append(out, notationCopy(m))
		}
	}
	return out, nil
}

// Beams returns explicit beam chains and local hooks, including unresolved candidates.
func (n Notation) Beams(scope score.StructureScope) ([]BeamGroup, error) {
	ids, err := n.rhythmScope(scope, false)
	if err != nil {
		return nil, err
	}
	var out []BeamGroup
	for _, g := range n.state.beams {
		if rhythmGroupMatches(ids, g.Markers, g.Members) {
			out = append(out, notationCopy(g))
		}
	}
	return out, nil
}

// Barlines returns authored barlines; a barline never synthesizes another measure.
func (n Notation) Barlines(scope score.StructureScope) ([]BarlineNotation, error) {
	if _, err := n.rhythmScope(scope, true); err != nil {
		return nil, err
	}
	var out []BarlineNotation
	for _, m := range n.state.barlines {
		o := n.state.rhythmOccurrences[m.Node]
		if scope.Part == 0 || scope.Part == o.Part {
			out = append(out, notationCopy(m))
		}
	}
	return out, nil
}

// MultipleRests returns raw counts and independently established source-measure ranges.
func (n Notation) MultipleRests(scope score.StructureScope) ([]MultipleRestNotation, error) {
	if _, err := n.rhythmScope(scope, true); err != nil {
		return nil, err
	}
	var out []MultipleRestNotation
	for _, m := range n.state.multipleRests {
		if rhythmScopeMatches(scope, m.Scope, m.ScopeReading.Resolution == score.ResolutionResolved) {
			out = append(out, notationCopy(m))
		}
	}
	return out, nil
}

// SlashExcludes tests exact explicit voice-name membership without interpreting applicability.
func (n Notation) SlashExcludes(marker, voice score.StructureID) (bool, RhythmStatus, error) {
	if !n.valid(marker) || !n.valid(voice) {
		return false, RhythmStatus{}, ErrNotation
	}
	v, _, _ := n.state.structure.Node(voice)
	if v.Kind != score.StructureVoice {
		return false, RhythmStatus{}, ErrNotation
	}
	var m *SlashMarker
	for _, candidate := range n.state.slashMarkers {
		if candidate.Node == marker {
			m = new(candidate)
			break
		}
	}
	if m == nil || m.Scope.Part != v.Parent {
		return false, RhythmStatus{}, ErrNotation
	}
	name, ok := n.state.rhythmVoiceNames[voice]
	if !ok {
		return false, rhythmStatus(score.ResolutionUnavailable, "voice-name-unavailable", voice), nil
	}
	return slices.Contains(m.Profile.ExceptVoices, name), rhythmResolved(), nil
}

// TupletNesting establishes only strict containment of complete, compatible memberships.
func (n Notation) TupletNesting(inner, outer score.StructureID) (bool, RhythmStatus, error) {
	a, ok, err := n.Tuplet(inner)
	if err != nil || !ok {
		return false, RhythmStatus{}, ErrNotation
	}
	z, ok, err := n.Tuplet(outer)
	if err != nil || !ok {
		return false, RhythmStatus{}, ErrNotation
	}
	if inner == outer || a.Part != z.Part {
		return false, rhythmResolved(), nil
	}
	var bad []score.StructureID
	for _, g := range []TupletGroup{a, z} {
		if g.Membership.Resolution != score.ResolutionResolved {
			bad = append(bad, g.Key)
		}
	}
	if len(bad) > 0 {
		return false, n.rhythmOrderedStatus(score.ResolutionUnavailable, "tuplet-nesting-unavailable", bad...), nil
	}
	am := n.state.notes[n.state.noteIndex[a.Start]]
	zm := n.state.notes[n.state.noteIndex[z.Start]]
	if n.state.rhythmOccurrences[a.Start].Voice.Target != n.state.rhythmOccurrences[z.Start].Voice.Target || am.Cue != zm.Cue {
		return false, rhythmResolved(), nil
	}
	lo, hi := n.state.rhythmPosition(am.Time.Start), n.state.rhythmPosition(n.state.notes[n.state.noteIndex[a.Stop]].Time.Start)
	zo, zi := n.state.rhythmPosition(zm.Time.Start), n.state.rhythmPosition(n.state.notes[n.state.noteIndex[z.Stop]].Time.Start)
	if lo.Compare(*zo) >= 0 && hi.Compare(*zi) <= 0 {
		if lo.Equal(*zo) || hi.Equal(*zi) {
			return false, n.rhythmOrderedStatus(score.ResolutionUnavailable, "tuplet-nesting-order-unavailable", inner, outer), nil
		}
		if len(a.Members) < len(z.Members) {
			set := make(map[score.StructureID]bool, len(z.Members))
			for _, id := range z.Members {
				set[id] = true
			}
			for _, id := range a.Members {
				if !set[id] {
					return false, rhythmResolved(), nil
				}
			}
			return true, rhythmResolved(), nil
		}
	}
	return false, rhythmResolved(), nil
}

func (n Notation) rhythmOrderedStatus(resolution score.StructureResolution, reason string, ids ...score.StructureID) RhythmStatus {
	status := rhythmStatus(resolution, reason, ids...)
	slices.SortStableFunc(status.Related, func(a, z score.StructureID) int { return cmp.Compare(n.state.rhythmRank(a), n.state.rhythmRank(z)) })
	return status
}
