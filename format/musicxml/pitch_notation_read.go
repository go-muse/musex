package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/score"
)

func pitchFind[T any](items []T, id score.StructureID, node func(T) score.StructureID) (T, error) {
	if id != 0 {
		for _, v := range items {
			if node(v) == id {
				return notationCopy(v), nil
			}
		}
	}
	var zero T
	return zero, ErrNotation
}
func pitchList[T any](items []T, match func(T) bool) []T {
	var out []T
	for _, v := range items {
		if match(v) {
			out = append(out, notationCopy(v))
		}
	}
	return out
}
func (n *Notation) pitchPart(part score.StructureID) error {
	if !n.IsSet() || part == 0 {
		return ErrNotation
	}
	nd, ok, err := n.state.structure.Node(part)
	if err != nil || !ok || nd.Kind != score.StructurePart {
		return ErrNotation
	}
	return nil
}
func (n *Notation) pitchNote(note score.StructureID) error {
	if !n.IsSet() || note == 0 {
		return ErrNotation
	}
	if _, ok := n.state.noteIndex[note]; !ok {
		return ErrNotation
	}
	return nil
}
func (n *Notation) pitchScopeQuery(scope score.StructureScope, noVoice bool) (map[score.StructureID]bool, error) {
	if noVoice && scope.Voice != 0 {
		return nil, ErrNotation
	}
	return n.materialScope(scope)
}
func (n *Notation) pitchPoint(part score.StructureID, at score.StructurePoint) error {
	if err := n.pitchPart(part); err != nil {
		return err
	}
	if !at.Offset.IsValid() || at.Offset.Sign() < 0 {
		return ErrNotation
	}
	nd, ok, err := n.state.structure.Node(at.Measure)
	if err != nil || !ok || nd.Kind != score.StructureMeasure || nd.Parent != part {
		return ErrNotation
	}
	return nil
}
func (st *notationState) pitchIDs(groups ...[]score.StructureID) []score.StructureID {
	var out []score.StructureID
	seen := make(map[score.StructureID]bool)
	for _, g := range groups {
		for _, id := range g {
			if id != 0 && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	slices.SortFunc(out, func(a, b score.StructureID) int { return cmp.Compare(st.rhythmRank(a), st.rhythmRank(b)) })
	return out
}

// Fingerings returns the authored fingerings of a note or one frame-note.
func (n *Notation) Fingerings(owner score.StructureID) ([]FingeringData, error) {
	if !n.IsSet() || owner == 0 {
		return nil, ErrNotation
	}
	_, note := n.state.noteIndex[owner]
	i, source := n.state.sourceIndex[owner]
	frame := source && n.state.sources[i].Path[len(n.state.sources[i].Path)-1].Element == "frame-note"
	if !note && !frame {
		return nil, ErrNotation
	}
	return pitchList(n.state.fingerings, func(v FingeringData) bool { return v.Owner == owner }), nil
}

// Clef returns a detached record of exactly one source occurrence.
func (n *Notation) Clef(id score.StructureID) (ClefDeclaration, error) {
	if !n.IsSet() {
		return ClefDeclaration{}, ErrNotation
	}
	return pitchFind(n.state.clefs, id, func(v ClefDeclaration) score.StructureID { return v.Node })
}

// Key returns a detached record of exactly one source occurrence.
func (n *Notation) Key(id score.StructureID) (KeyDeclaration, error) {
	if !n.IsSet() {
		return KeyDeclaration{}, ErrNotation
	}
	return pitchFind(n.state.keys, id, func(v KeyDeclaration) score.StructureID { return v.Node })
}

// Transpose returns a detached record of exactly one source occurrence.
func (n *Notation) Transpose(id score.StructureID) (TransposeDeclaration, error) {
	if !n.IsSet() {
		return TransposeDeclaration{}, ErrNotation
	}
	return pitchFind(n.state.transposes, id, func(v TransposeDeclaration) score.StructureID { return v.Node })
}

// ForPart returns a detached record of exactly one source occurrence.
func (n *Notation) ForPart(id score.StructureID) (ForPartDeclaration, error) {
	if !n.IsSet() {
		return ForPartDeclaration{}, ErrNotation
	}
	return pitchFind(n.state.forParts, id, func(v ForPartDeclaration) score.StructureID { return v.Node })
}

// OctaveShift returns a detached record of exactly one source occurrence.
func (n *Notation) OctaveShift(id score.StructureID) (OctaveShiftMarker, error) {
	if !n.IsSet() {
		return OctaveShiftMarker{}, ErrNotation
	}
	return pitchFind(n.state.octaveShifts, id, func(v OctaveShiftMarker) score.StructureID { return v.Node })
}

// ScoreInstrument returns a detached record of exactly one source occurrence.
func (n *Notation) ScoreInstrument(id score.StructureID) (ScoreInstrumentData, error) {
	if !n.IsSet() {
		return ScoreInstrumentData{}, ErrNotation
	}
	return pitchFind(n.state.scoreInstruments, id, func(v ScoreInstrumentData) score.StructureID { return v.Node })
}

// InstrumentState returns a detached record of exactly one source occurrence.
func (n *Notation) InstrumentState(id score.StructureID) (InstrumentState, error) {
	if !n.IsSet() {
		return InstrumentState{}, ErrNotation
	}
	return pitchFind(n.state.instrumentStates, id, func(v InstrumentState) score.StructureID { return v.Node })
}

// StaffDetail returns a detached record of exactly one source occurrence.
func (n *Notation) StaffDetail(id score.StructureID) (StaffDetailsData, error) {
	if !n.IsSet() {
		return StaffDetailsData{}, ErrNotation
	}
	return pitchFind(n.state.staffDetails, id, func(v StaffDetailsData) score.StructureID { return v.Node })
}

// Scordatura returns a detached record of exactly one source occurrence.
func (n *Notation) Scordatura(id score.StructureID) (ScordaturaData, error) {
	if !n.IsSet() {
		return ScordaturaData{}, ErrNotation
	}
	return pitchFind(n.state.scordaturas, id, func(v ScordaturaData) score.StructureID { return v.Node })
}

// Frame returns a detached record of exactly one source occurrence.
func (n *Notation) Frame(id score.StructureID) (FrameData, error) {
	if !n.IsSet() {
		return FrameData{}, ErrNotation
	}
	return pitchFind(n.state.frames, id, func(v FrameData) score.StructureID { return v.Node })
}

// Clefs returns all source declarations matching the requested scope.
func (n *Notation) Clefs(scope score.StructureScope) ([]ClefDeclaration, error) {
	if _, err := n.pitchScopeQuery(scope, true); err != nil {
		return nil, err
	}
	return pitchList(n.state.clefs, func(v ClefDeclaration) bool { return rhythmScopeMatches(scope, v.Scope, false) }), nil
}

// Keys returns all source declarations matching the requested scope.
func (n *Notation) Keys(scope score.StructureScope) ([]KeyDeclaration, error) {
	if _, err := n.pitchScopeQuery(scope, true); err != nil {
		return nil, err
	}
	return pitchList(n.state.keys, func(v KeyDeclaration) bool {
		return rhythmScopeMatches(scope, v.Scope, v.ScopeReading.Resolution == score.ResolutionResolved)
	}), nil
}

// Transposes returns all source declarations matching the requested scope.
func (n *Notation) Transposes(scope score.StructureScope) ([]TransposeDeclaration, error) {
	if _, err := n.pitchScopeQuery(scope, true); err != nil {
		return nil, err
	}
	return pitchList(n.state.transposes, func(v TransposeDeclaration) bool {
		return rhythmScopeMatches(scope, v.Scope, v.ScopeReading.Resolution == score.ResolutionResolved)
	}), nil
}

// StaffDetails returns all source declarations matching the requested scope.
func (n *Notation) StaffDetails(scope score.StructureScope) ([]StaffDetailsData, error) {
	if _, err := n.pitchScopeQuery(scope, true); err != nil {
		return nil, err
	}
	return pitchList(n.state.staffDetails, func(v StaffDetailsData) bool { return rhythmScopeMatches(scope, v.Scope, false) }), nil
}

// ForParts returns source records of one existing source part.
func (n *Notation) ForParts(part score.StructureID) ([]ForPartDeclaration, error) {
	if err := n.pitchPart(part); err != nil {
		return nil, err
	}
	return pitchList(n.state.forParts, func(v ForPartDeclaration) bool { return v.Part == part }), nil
}

// ScoreInstruments returns source records of one existing source part.
func (n *Notation) ScoreInstruments(part score.StructureID) ([]ScoreInstrumentData, error) {
	if err := n.pitchPart(part); err != nil {
		return nil, err
	}
	return pitchList(n.state.scoreInstruments, func(v ScoreInstrumentData) bool { return v.Part == part }), nil
}

// InstrumentStates returns source records of one existing source part.
func (n *Notation) InstrumentStates(part score.StructureID) ([]InstrumentState, error) {
	if err := n.pitchPart(part); err != nil {
		return nil, err
	}
	return pitchList(n.state.instrumentStates, func(v InstrumentState) bool { return v.Part == part }), nil
}

// NoteInstruments returns this source note's records in source order.
func (n *Notation) NoteInstruments(note score.StructureID) ([]NoteInstrumentReference, error) {
	if err := n.pitchNote(note); err != nil {
		return nil, err
	}
	return pitchList(n.state.noteInstruments, func(v NoteInstrumentReference) bool { return v.Note == note }), nil
}

// TechnicalPositions returns this source note's records in source order.
func (n *Notation) TechnicalPositions(note score.StructureID) ([]TechnicalPosition, error) {
	if err := n.pitchNote(note); err != nil {
		return nil, err
	}
	return pitchList(n.state.technicalPositions, func(v TechnicalPosition) bool { return v.Note == note }), nil
}

// Harmonics returns this source note's records in source order.
func (n *Notation) Harmonics(note score.StructureID) ([]HarmonicData, error) {
	if err := n.pitchNote(note); err != nil {
		return nil, err
	}
	return pitchList(n.state.harmonics, func(v HarmonicData) bool { return v.Note == note }), nil
}

// OctaveShifts selects original occurrences using the structural scope.
func (n *Notation) OctaveShifts(scope score.StructureScope) ([]OctaveShiftMarker, error) {
	ids, err := n.pitchScopeQuery(scope, false)
	if err != nil {
		return nil, err
	}
	return pitchList(n.state.octaveShifts, func(v OctaveShiftMarker) bool { return ids[v.Node] }), nil
}

// Scordaturas selects original occurrences using the structural scope.
func (n *Notation) Scordaturas(scope score.StructureScope) ([]ScordaturaData, error) {
	ids, err := n.pitchScopeQuery(scope, false)
	if err != nil {
		return nil, err
	}
	return pitchList(n.state.scordaturas, func(v ScordaturaData) bool { return ids[v.Node] }), nil
}

// Frames selects original occurrences using the structural scope.
func (n *Notation) Frames(scope score.StructureScope) ([]FrameData, error) {
	ids, err := n.pitchScopeQuery(scope, false)
	if err != nil {
		return nil, err
	}
	return pitchList(n.state.frames, func(v FrameData) bool { return ids[v.Node] }), nil
}

// PitchModeForPart distinguishes the requested conversion from its actual projection.
func (n *Notation) PitchModeForPart(part score.StructureID) (PartPitchMode, error) {
	if err := n.pitchPart(part); err != nil {
		return PartPitchMode{}, err
	}
	return pitchFind(n.state.pitchModes, part, func(v PartPitchMode) score.StructureID { return v.Part })
}

// OctaveShiftSpans returns complete candidate chains when any marker matches.
func (n *Notation) OctaveShiftSpans(scope score.StructureScope) ([]OctaveShiftSpan, error) {
	ids, err := n.pitchScopeQuery(scope, false)
	if err != nil {
		return nil, err
	}
	return pitchList(n.state.octaveSpans, func(v OctaveShiftSpan) bool {
		for _, id := range v.Markers {
			if ids[id] {
				return true
			}
		}
		return false
	}), nil
}
