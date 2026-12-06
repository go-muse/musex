package musicxml

import "github.com/go-muse/musex/score"

// noteRelationSelection validates a note query without widening it to its chord.
func (n *Notation) noteRelationSelection(note score.StructureID) error {
	if !n.valid(note) {
		return ErrNotation
	}
	if _, ok := n.state.noteIndex[note]; !ok {
		return ErrNotation
	}
	return nil
}

func relationList[T any](n *Notation, scope score.StructureScope, items []T, markers func(T) []score.StructureID) ([]T, error) {
	ids, err := n.materialScope(scope)
	if err != nil {
		return nil, err
	}
	var out []T
	for _, item := range items {
		if rhythmGroupMatches(ids, markers(item), nil) {
			out = append(out, notationCopy(item))
		}
	}
	return out, nil
}
func relationForNote[T any](n *Notation, note score.StructureID, items []T, members func(T) []score.StructureID) ([]T, error) {
	if err := n.noteRelationSelection(note); err != nil {
		return nil, err
	}
	var out []T
	for _, item := range items {
		for _, member := range members(item) {
			if member == note {
				out = append(out, notationCopy(item))
				break
			}
		}
	}
	return out, nil
}
func relationByID[T any](n *Notation, id score.StructureID, items []T, index map[score.StructureID]int) (T, bool, error) {
	var zero T
	if !n.valid(id) {
		return zero, false, ErrNotation
	}
	if i, ok := index[id]; ok {
		return notationCopy(items[i]), true, nil
	}
	return zero, false, nil
}

// NoteRelationMarkers returns complete source records in document order, with detached data.
func (n *Notation) NoteRelationMarkers(scope score.StructureScope) ([]NoteRelationMarker, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationList(n, scope, n.state.relationMarkers, func(v NoteRelationMarker) []score.StructureID { return []score.StructureID{v.Node} })
}

// NoteRelationMarker returns one record; an existing node of another kind gives false.
func (n *Notation) NoteRelationMarker(id score.StructureID) (NoteRelationMarker, bool, error) {
	if !n.IsSet() {
		return NoteRelationMarker{}, false, ErrNotation
	}
	return relationByID(n, id, n.state.relationMarkers, n.state.relationMarkerIndex)
}

// NoteRelationMarkersForNote selects only signs authored on this note, retaining complete groups.
func (n *Notation) NoteRelationMarkersForNote(note score.StructureID) ([]NoteRelationMarker, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationForNote(n, note, n.state.relationMarkers, func(v NoteRelationMarker) []score.StructureID { return []score.StructureID{v.Note} })
}

// NoteRelations returns complete source records in document order, with detached data.
func (n *Notation) NoteRelations(scope score.StructureScope) ([]NoteRelation, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationList(n, scope, n.state.noteRelations, func(v NoteRelation) []score.StructureID { return v.Markers })
}

// NoteRelation returns one record; an existing node of another kind gives false.
func (n *Notation) NoteRelation(id score.StructureID) (NoteRelation, bool, error) {
	if !n.IsSet() {
		return NoteRelation{}, false, ErrNotation
	}
	return relationByID(n, id, n.state.noteRelations, n.state.noteRelationIndex)
}

// NoteRelationsForNote selects only signs authored on this note, retaining complete groups.
func (n *Notation) NoteRelationsForNote(note score.StructureID) ([]NoteRelation, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationForNote(n, note, n.state.noteRelations, func(v NoteRelation) []score.StructureID { return v.DeclaredMembers })
}

// Fermatas returns complete source records in document order, with detached data.
func (n *Notation) Fermatas(scope score.StructureScope) ([]FermataNotation, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationList(n, scope, n.state.fermatas, func(v FermataNotation) []score.StructureID { return []score.StructureID{v.Node} })
}

// Fermata returns one record; an existing node of another kind gives false.
func (n *Notation) Fermata(id score.StructureID) (FermataNotation, bool, error) {
	if !n.IsSet() {
		return FermataNotation{}, false, ErrNotation
	}
	return relationByID(n, id, n.state.fermatas, n.state.fermataIndex)
}

// FermatasForNote selects only signs authored on this note, retaining complete groups.
func (n *Notation) FermatasForNote(note score.StructureID) ([]FermataNotation, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationForNote(n, note, n.state.fermatas, func(v FermataNotation) []score.StructureID { return []score.StructureID{v.Owner} })
}

// ArpeggiationMarkers returns complete source records in document order, with detached data.
func (n *Notation) ArpeggiationMarkers(scope score.StructureScope) ([]ArpeggiationMarker, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationList(n, scope, n.state.arpeggiationMarkers, func(v ArpeggiationMarker) []score.StructureID { return []score.StructureID{v.Node} })
}

// ArpeggiationMarker returns one record; an existing node of another kind gives false.
func (n *Notation) ArpeggiationMarker(id score.StructureID) (ArpeggiationMarker, bool, error) {
	if !n.IsSet() {
		return ArpeggiationMarker{}, false, ErrNotation
	}
	return relationByID(n, id, n.state.arpeggiationMarkers, n.state.arpeggiationMarkerIndex)
}

// ArpeggiationMarkersForNote selects only signs authored on this note, retaining complete groups.
func (n *Notation) ArpeggiationMarkersForNote(note score.StructureID) ([]ArpeggiationMarker, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationForNote(n, note, n.state.arpeggiationMarkers, func(v ArpeggiationMarker) []score.StructureID { return []score.StructureID{v.Note} })
}

// Arpeggiations returns complete source records in document order, with detached data.
func (n *Notation) Arpeggiations(scope score.StructureScope) ([]ArpeggiationGroup, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationList(n, scope, n.state.arpeggiations, func(v ArpeggiationGroup) []score.StructureID { return v.Markers })
}

// Arpeggiation returns one record; an existing node of another kind gives false.
func (n *Notation) Arpeggiation(id score.StructureID) (ArpeggiationGroup, bool, error) {
	if !n.IsSet() {
		return ArpeggiationGroup{}, false, ErrNotation
	}
	return relationByID(n, id, n.state.arpeggiations, n.state.arpeggiationIndex)
}

// ArpeggiationsForNote selects only signs authored on this note, retaining complete groups.
func (n *Notation) ArpeggiationsForNote(note score.StructureID) ([]ArpeggiationGroup, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationForNote(n, note, n.state.arpeggiations, func(v ArpeggiationGroup) []score.StructureID { return v.DeclaredMembers })
}

// Graces returns complete source records in document order, with detached data.
func (n *Notation) Graces(scope score.StructureScope) ([]GraceNotation, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return relationList(n, scope, n.state.graces, func(v GraceNotation) []score.StructureID { return []score.StructureID{v.Node} })
}

// Grace returns one record; an existing node of another kind gives false.
func (n *Notation) Grace(id score.StructureID) (GraceNotation, bool, error) {
	if !n.IsSet() {
		return GraceNotation{}, false, ErrNotation
	}
	return relationByID(n, id, n.state.graces, n.state.graceIndex)
}
