package musicxml

import (
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

// pitchCandidate separates the applicability of a declaration's scope from
// the independent readability of its local musical payload.
type pitchCandidate struct {
	node       score.StructureID
	scope      score.StructureScope
	point      *score.StructurePoint
	known      bool
	additional *bool
}

func (st *notationState) pitchCandidates(kind string) []pitchCandidate {
	var out []pitchCandidate
	switch kind {
	case "clef":
		for _, v := range st.clefs {
			out = append(out, pitchCandidate{v.Node, v.Scope, v.Point, v.ScopeReading.Resolution == score.ResolutionResolved, v.EffectiveAdditional})
		}
	case "key":
		for _, v := range st.keys {
			out = append(out, pitchCandidate{node: v.Node, scope: v.Scope, point: v.Point, known: v.ScopeReading.Resolution == score.ResolutionResolved})
		}
	case "transpose":
		for _, v := range st.transposes {
			out = append(out, pitchCandidate{node: v.Node, scope: v.Scope, point: v.Point, known: v.ScopeReading.Resolution == score.ResolutionResolved})
		}
	}
	return out
}
func (st *notationState) pitchSelection(kind string, part, staff score.StructureID, pos *fraction.Fraction, location bool) PitchSelection {
	entries := st.pitchCandidates(kind)
	var chosen score.StructureID
	var chosenPos *fraction.Fraction
	var potential []pitchCandidate
	for _, v := range entries {
		if v.scope.Part != part || (staff != 0 && v.known && v.scope.Staff != 0 && v.scope.Staff != staff) {
			continue
		}
		if kind == "clef" && v.additional != nil && *v.additional {
			continue
		}
		vp := st.rhythmPosition(v.point)
		if pos != nil && vp != nil && vp.Greater(*pos) {
			continue
		}
		if !location || vp == nil || !v.known || (kind == "clef" && v.additional == nil) {
			potential = append(potential, v)
			continue
		}
		if chosen == 0 || vp.Greater(*chosenPos) || (vp.Equal(*chosenPos) && st.rhythmRank(v.node) > st.rhythmRank(chosen)) {
			chosen = v.node
			chosenPos = vp
		}
	}
	var candidates []score.StructureID
	if chosen != 0 {
		candidates = append(candidates, chosen)
	}
	for _, v := range potential {
		vp := st.rhythmPosition(v.point)
		if chosen != 0 && vp != nil && (vp.Less(*chosenPos) || (vp.Equal(*chosenPos) && st.rhythmRank(v.node) < st.rhythmRank(chosen))) {
			continue
		}
		candidates = append(candidates, v.node)
	}
	candidates = st.pitchIDs(candidates)
	if !location || len(candidates) > 1 || (len(candidates) == 1 && chosen == 0) {
		return PitchSelection{Candidates: candidates, Status: pitchStatus(score.ResolutionUnavailable, "pitch-selection-unavailable", candidates...)}
	}
	if chosen == 0 {
		return PitchSelection{Status: pitchStatus(score.ResolutionMissing, kind+"-missing")}
	}
	return PitchSelection{Node: chosen, Candidates: candidates, Status: pitchResolved()}
}

// PitchContextAt reads source notation at a musical position of a known staff.
func (n *Notation) PitchContextAt(scope score.StructureScope, at score.StructurePoint) (PitchContext, error) {
	if scope.Part == 0 || scope.Staff == 0 || scope.Voice != 0 {
		return PitchContext{}, ErrNotation
	}
	if _, err := n.pitchScopeQuery(scope, true); err != nil {
		return PitchContext{}, err
	}
	if err := n.pitchPoint(scope.Part, at); err != nil {
		return PitchContext{}, err
	}
	at.Order = 0
	v := PitchContext{Part: scope.Part, Staff: scope.Staff, Point: new(at), Location: pitchResolved()}
	pos := n.state.rhythmPosition(&at)
	if pos == nil {
		v.Location = pitchStatus(score.ResolutionUnavailable, "position-unavailable")
	}
	return n.pitchContext(v, pos), nil
}

// PitchContextForNote uses the note's own staff and time, including chord members.
func (n *Notation) PitchContextForNote(note score.StructureID) (PitchContext, error) {
	if err := n.pitchNote(note); err != nil {
		return PitchContext{}, err
	}
	o := n.state.rhythmOccurrences[note]
	v := PitchContext{Part: o.Part, Staff: o.Staff.Target, Note: note, Point: copyPoint(o.Point), Location: pitchResolved()}
	pos := n.state.rhythmPosition(v.Point)
	if v.Staff == 0 {
		v.Location = pitchStatus(score.ResolutionUnavailable, "staff-unavailable", note)
	} else if pos == nil {
		v.Location = pitchStatus(score.ResolutionUnavailable, "position-unavailable", note)
	}
	return n.pitchContext(v, pos), nil
}
func (n *Notation) pitchContext(v PitchContext, pos *fraction.Fraction) PitchContext {
	st := n.state
	located := v.Location.Resolution == score.ResolutionResolved
	v.Clef = st.pitchSelection("clef", v.Part, v.Staff, pos, located)
	v.Key = st.pitchSelection("key", v.Part, v.Staff, pos, located)
	v.Transpose = st.pitchSelection("transpose", v.Part, v.Staff, pos, located)
	if located {
		for _, c := range st.clefs {
			cp := st.rhythmPosition(c.Point)
			if c.Scope.Part == v.Part && c.ScopeReading.Resolution == score.ResolutionResolved && (c.Scope.Staff == 0 || c.Scope.Staff == v.Staff) && c.EffectiveAdditional != nil && *c.EffectiveAdditional && cp != nil && !cp.Greater(*pos) {
				v.AdditionalClefs = append(v.AdditionalClefs, c.Node)
			}
		}
		for _, f := range st.forParts {
			fp := st.rhythmPosition(f.Point)
			if f.Part == v.Part && fp != nil && !fp.Greater(*pos) {
				v.ForParts = append(v.ForParts, f.Node)
			}
		}
	}
	for _, m := range st.octaveShifts {
		o := st.rhythmOccurrences[m.Node]
		if o.Part == v.Part && (v.Staff == 0 || o.Staff.Target == v.Staff) {
			v.OctaveShifts = append(v.OctaveShifts, m.Node)
		}
	}
	v.OctaveApplicability = pitchStatus(score.ResolutionUnavailable, "octave-shift-applicability-not-supported", v.OctaveShifts...)
	v.Tuning = st.pitchTuning(v.Part, v.Staff, pos)
	return v
}
func (st *notationState) pitchTuning(part, staff score.StructureID, pos *fraction.Fraction) TuningContext {
	var v TuningContext
	for _, s := range st.staffDetails {
		if s.Scope.Part != part || (staff != 0 && s.ScopeReading.Resolution == score.ResolutionResolved && s.Scope.Staff != staff) {
			continue
		}
		sp := st.rhythmPosition(s.Point)
		if pos != nil && sp != nil && sp.Greater(*pos) {
			continue
		}
		if staff == 0 || pos == nil || sp == nil || s.ScopeReading.Resolution != score.ResolutionResolved {
			v.Unplaced = append(v.Unplaced, s.Node)
		} else {
			v.StaffDetails = append(v.StaffDetails, s.Node)
		}
	}
	for _, s := range st.scordaturas {
		o := st.rhythmOccurrences[s.Node]
		if o.Part != part || (staff != 0 && o.Staff.Target != 0 && o.Staff.Target != staff) {
			continue
		}
		if staff == 0 || o.Staff.Target == 0 || st.rhythmPosition(o.Point) == nil {
			v.Unplaced = append(v.Unplaced, s.Node)
		} else {
			v.Scordaturas = append(v.Scordaturas, s.Node)
		}
	}
	v.Unplaced = st.pitchIDs(v.Unplaced)
	ids := st.pitchIDs(v.StaffDetails, v.Scordaturas, v.Unplaced)
	if len(ids) == 0 {
		v.Composition = pitchStatus(score.ResolutionMissing, "tuning-missing")
		v.LineToString = pitchStatus(score.ResolutionMissing, "tuning-missing")
	} else {
		v.Composition = pitchStatus(score.ResolutionUnavailable, "tuning-composition-not-supported", ids...)
		v.LineToString = pitchStatus(score.ResolutionUnavailable, "tuning-line-string-not-supported", ids...)
	}
	return v
}
