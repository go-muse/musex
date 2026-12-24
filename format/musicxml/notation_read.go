package musicxml

import (
	"errors"
	"reflect"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/track"
)

var ErrNotation = errors.New("invalid notation query")

type notationPlace struct {
	part  int
	place track.Place
}
type notationOriginKey struct {
	part  int
	place track.Place
	slot  int
}
type notationState struct {
	exactDivisions map[score.StructureID]fraction.Fraction
	exactPitches   map[score.StructureID]string
	exactValues    []string
	authoredState
	performanceNotationState
	tempoDeclarations []TempoDeclaration
	tempoReadings     []TempoReading

	formState
	pitchState

	relationMarkers                                        []NoteRelationMarker
	noteRelations                                          []NoteRelation
	fermatas                                               []FermataNotation
	arpeggiationMarkers                                    []ArpeggiationMarker
	arpeggiations                                          []ArpeggiationGroup
	graces                                                 []GraceNotation
	relationMarkerIndex, noteRelationIndex, fermataIndex   map[score.StructureID]int
	arpeggiationMarkerIndex, arpeggiationIndex, graceIndex map[score.StructureID]int

	tupletIndex       map[score.StructureID]int
	rhythmOccurrences map[score.StructureID]score.StructureOccurrence
	rhythmVoiceNames  map[score.StructureID]string
	times             []TimeDeclaration
	tupletMarkers     []TupletMarker
	tuplets           []TupletGroup
	beamMarkers       []BeamMarker
	beams             []BeamGroup
	barlines          []BarlineNotation
	multipleRests     []MultipleRestNotation
	notes             []NoteMaterial
	moves             []CursorMove
	divisionsChanges  []DivisionsChange
	slashMarkers      []SlashMarker
	noteIndex         map[score.StructureID]int
	measureStarts     map[score.StructureID]fraction.Fraction
	sourceIndex       map[score.StructureID]int
	xmlIndex          map[string][]score.StructureID
	projectionIndex   map[score.StructureID][]EventProjection
	originIndex       map[notationOriginKey][]score.StructureID
	labelIndex        map[score.StructureID][]StructureLabel
	measureIndex      map[score.StructureID][]MeasureNotation
	structure         *score.Structure
	sources           []StructureSource
	parts             []PartProjection
	voices            []VoiceProjection
	projections       []EventProjection
	labels            []StructureLabel
	prints            []PrintContext
	declarations      []StructureDeclaration
	directions        []DirectionContext
	offsets           []StructureOffset
	staffGroups       []StaffGroup
	partGroups        []PartGroupMarker
	groupNames        []PartGroupName
	measures          []MeasureNotation
	links             []StructureLink
	bookmarks         []StructureBookmark
	references        []StructureReference
	resources         []StructureResource
	groupings         []StructureGrouping
	problems          []StructureProblem
	places            map[notationPlace]int
	partCount         int
}

func (n *Notation) IsSet() bool { return n != nil && n.state != nil }
func (n *Notation) valid(id score.StructureID) bool {
	if !n.IsSet() || id == 0 {
		return false
	}
	_, ok, err := n.state.structure.Node(id)
	return ok && err == nil
}
func (n *Notation) Structure() (*score.Structure, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return new(*n.state.structure), nil
}

// notationCopy recursively separates the public DTO containers; fractions and
// other immutable values with private fields are copied as values.
func notationCopy[T any](v T) T { return copyNotationValue(reflect.ValueOf(v)).Interface().(T) }
func copyNotationValue(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(copyNotationValue(v.Elem()))
		return out
	case reflect.Slice:
		if v.Len() == 0 {
			return reflect.Zero(v.Type())
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			out.Index(i).Set(copyNotationValue(v.Index(i)))
		}
		return out
	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		for i := range v.NumField() {
			if out.Field(i).CanSet() && v.Type().Field(i).IsExported() {
				out.Field(i).Set(copyNotationValue(v.Field(i)))
			}
		}
		return out
	default:
		return v
	}
}
func (n *Notation) Sources() ([]StructureSource, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.sources), nil
}
func (n *Notation) Source(id score.StructureID) (StructureSource, bool, error) {
	if !n.valid(id) {
		return StructureSource{}, false, ErrNotation
	}
	if i, ok := n.state.sourceIndex[id]; ok {
		return notationCopy(n.state.sources[i]), true, nil
	}
	return StructureSource{}, false, nil
}
func (n *Notation) FindXMLID(id string) ([]score.StructureID, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return slices.Clone(n.state.xmlIndex[id]), nil
}
func (n *Notation) PartProjections() ([]PartProjection, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return slices.Clone(n.state.parts), nil
}
func (n *Notation) VoiceProjections() ([]VoiceProjection, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return slices.Clone(n.state.voices), nil
}
func (n *Notation) Projections(id score.StructureID) ([]EventProjection, error) {
	if !n.valid(id) {
		return nil, ErrNotation
	}
	return slices.Clone(n.state.projectionIndex[id]), nil
}
func (n *Notation) Origins(partIndex int, place track.Place, noteIndex int) ([]score.StructureID, error) {
	if !n.IsSet() || partIndex < 0 || partIndex >= n.state.partCount || noteIndex < -1 {
		return nil, ErrNotation
	}
	count, ok := n.state.places[notationPlace{partIndex, place}]
	if !ok || (noteIndex >= 0 && noteIndex >= count) {
		return nil, ErrNotation
	}
	return slices.Clone(n.state.originIndex[notationOriginKey{partIndex, place, noteIndex}]), nil
}
func (n *Notation) Labels(owner score.StructureID) ([]StructureLabel, error) {
	if !n.IsSet() || (owner != 0 && !n.valid(owner)) {
		return nil, ErrNotation
	}
	if owner == 0 {
		return notationCopy(n.state.labels), nil
	}
	return notationCopy(n.state.labelIndex[owner]), nil
}
func (n *Notation) Measures(part score.StructureID) ([]MeasureNotation, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	p, ok, err := n.state.structure.Node(part)
	if !ok || err != nil || p.Kind != score.StructurePart {
		return nil, ErrNotation
	}
	return notationCopy(n.state.measureIndex[part]), nil
}
func (n *Notation) Equal(other *Notation) bool {
	if !n.IsSet() || !other.IsSet() {
		return n.IsSet() == other.IsSet()
	}
	if !n.state.structure.Equal(other.state.structure) {
		return false
	}
	canonical := func(x *Notation) []any {
		data, _ := x.state.structure.Data()
		ids := map[score.StructureID]score.StructureID{0: 0}
		for i, nd := range data.Nodes {
			ids[nd.ID] = score.StructureID(i + 1)
		}
		voices := make(map[track.VoiceID]track.VoiceID)
		for i, v := range x.state.voices {
			if i < len(n.state.voices) {
				voices[v.Voice] = n.state.voices[i].Voice
			}
		}
		var remap func(reflect.Value)
		remap = func(v reflect.Value) {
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
			if v.Type() == reflect.TypeFor[track.VoiceID]() {
				v.Set(reflect.ValueOf(voices[v.Interface().(track.VoiceID)]))
				return
			}
			switch v.Kind() {
			case reflect.Pointer:
				if !v.IsNil() {
					remap(v.Elem())
				}
			case reflect.Slice:
				for i := range v.Len() {
					remap(v.Index(i))
				}
			case reflect.Struct:
				for i := range v.NumField() {
					if v.Field(i).CanSet() {
						remap(v.Field(i))
					}
				}
			}
		}
		var starts []fraction.Fraction
		for _, nd := range data.Nodes {
			if nd.Kind == score.StructureMeasure {
				starts = append(starts, x.state.measureStarts[nd.ID])
			}
		}
		values := []any{x.state.exactValues, x.state.sources, x.state.parts, x.state.voices, x.state.projections, x.state.labels, x.state.prints, x.state.declarations, x.state.directions, x.state.offsets, x.state.staffGroups, x.state.partGroups, x.state.groupNames, x.state.measures, x.state.links, x.state.bookmarks, x.state.references, x.state.resources, x.state.groupings, x.state.problems, x.state.notes, x.state.moves, x.state.divisionsChanges, x.state.slashMarkers, x.state.times, x.state.tupletMarkers, x.state.tuplets, x.state.beamMarkers, x.state.beams, x.state.barlines, x.state.multipleRests, x.state.relationMarkers, x.state.noteRelations, x.state.fermatas, x.state.arpeggiationMarkers, x.state.arpeggiations, x.state.graces, starts, x.state.forms, x.state.formContexts, x.state.tempoDeclarations, x.state.tempoReadings, x.state.performanceDeclarations, x.state.performanceLinks}
		values = append(values, x.state.values()...)
		values = append(values, x.state.authored)
		for i, v := range values {
			rv := copyNotationValue(reflect.ValueOf(v))
			remap(rv)
			values[i] = rv.Interface()
		}
		return values
	}
	return materialEqualValue(reflect.ValueOf(canonical(n)), reflect.ValueOf(canonical(other)))
}
func (n *Notation) Prints() ([]PrintContext, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.prints), nil
}
func (n *Notation) Declarations() ([]StructureDeclaration, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.declarations), nil
}
func (n *Notation) Directions() ([]DirectionContext, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.directions), nil
}
func (n *Notation) Offsets() ([]StructureOffset, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.offsets), nil
}
func (n *Notation) StaffGroups() ([]StaffGroup, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.staffGroups), nil
}
func (n *Notation) PartGroupMarkers() ([]PartGroupMarker, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.partGroups), nil
}
func (n *Notation) PartGroupNames() ([]PartGroupName, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.groupNames), nil
}
func (n *Notation) Links() ([]StructureLink, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.links), nil
}
func (n *Notation) Bookmarks() ([]StructureBookmark, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.bookmarks), nil
}
func (n *Notation) References() ([]StructureReference, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.references), nil
}
func (n *Notation) Resources() ([]StructureResource, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.resources), nil
}
func (n *Notation) Groupings() ([]StructureGrouping, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.groupings), nil
}
func (n *Notation) Problems() ([]StructureProblem, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	return notationCopy(n.state.problems), nil
}

func (st *notationState) index() {
	st.indexNoteRelations()
	st.tupletIndex = make(map[score.StructureID]int, len(st.tuplets))
	for i, g := range st.tuplets {
		st.tupletIndex[g.Key] = i
	}
	st.rhythmOccurrences = make(map[score.StructureID]score.StructureOccurrence)
	os, _ := st.structure.Occurrences(score.StructureScope{})
	for _, o := range os {
		st.rhythmOccurrences[o.Node] = o
	}
	st.sourceIndex = make(map[score.StructureID]int)
	st.xmlIndex = make(map[string][]score.StructureID)
	st.projectionIndex = make(map[score.StructureID][]EventProjection)
	st.originIndex = make(map[notationOriginKey][]score.StructureID)
	st.labelIndex = make(map[score.StructureID][]StructureLabel)
	st.measureIndex = make(map[score.StructureID][]MeasureNotation)
	for i, s := range st.sources {
		st.sourceIndex[s.Node] = i
		if s.XMLID != nil {
			st.xmlIndex[*s.XMLID] = append(st.xmlIndex[*s.XMLID], s.Node)
		}
	}
	for _, p := range st.projections {
		st.projectionIndex[p.Node] = append(st.projectionIndex[p.Node], p)
	}
	seen := make(map[notationOriginKey]map[score.StructureID]bool)
	for _, s := range st.sources {
		for _, p := range st.projectionIndex[s.Node] {
			slots := []int{-1}
			if p.NoteIndex >= 0 {
				slots = append(slots, p.NoteIndex)
			}
			for _, slot := range slots {
				key := notationOriginKey{p.PartIndex, p.Place, slot}
				if seen[key] == nil {
					seen[key] = make(map[score.StructureID]bool)
				}
				if !seen[key][s.Node] {
					st.originIndex[key] = append(st.originIndex[key], s.Node)
					seen[key][s.Node] = true
				}
			}
		}
	}
	for _, l := range st.labels {
		st.labelIndex[l.Owner] = append(st.labelIndex[l.Owner], l)
	}
	for _, m := range st.measures {
		node, _, _ := st.structure.Node(m.Node)
		st.measureIndex[node.Parent] = append(st.measureIndex[node.Parent], m)
	}
}
