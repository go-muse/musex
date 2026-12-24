package musicxml

import (
	"errors"
	"fmt"
	"math"
	"reflect"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/tuplet"

	gomusicxml "github.com/go-muse/musicxml"
)

// MaterialKind identifies the independently retained note payload.
type MaterialKind string

const (
	MaterialPitch     MaterialKind = "pitch"
	MaterialUnpitched MaterialKind = "unpitched"
	MaterialRest      MaterialKind = "rest"
	MaterialAmbiguous MaterialKind = "ambiguous"
)

// MaterialPlayback describes the local musical role, before group interpretation.
type MaterialPlayback string

const (
	PlaybackPitched     MaterialPlayback = "pitched"
	PlaybackSilent      MaterialPlayback = "silent"
	PlaybackUnpitched   MaterialPlayback = "unpitched"
	PlaybackGrace       MaterialPlayback = "grace"
	PlaybackUnavailable MaterialPlayback = "unavailable"
)

// MaterialProjection describes whether the source has an executable projection.
type MaterialProjection string

const (
	MaterialProjected             MaterialProjection = "projected"
	MaterialNotProjected          MaterialProjection = "not-projected"
	MaterialProjectionUnavailable MaterialProjection = "unavailable"
)

// MaterialRhythm retains the authored rhythmic spelling independently of time.
type MaterialRhythm struct {
	NormalType               *string
	NormalDots               int
	NormalUnit               duration.Written
	NormalReading            RhythmStatus
	WrittenReading           RhythmStatus
	Type                     *string
	Dots                     int
	ActualNotes, NormalNotes *uint64
	Written                  duration.Written
}

// MaterialTime retains checked source time in whole notes relative to its measure.
type MaterialTime struct {
	Start                     *score.StructurePoint
	SourceDuration, Divisions *float64
	DivisionsNode             score.StructureID
	Length                    fraction.Fraction
	End                       *fraction.Fraction
}

// NoteMaterial is an independent snapshot of one source note occurrence.
type NoteMaterial struct {
	Accidental        *AccidentalNotation
	Notation          NoteNotation
	Node              score.StructureID
	Kind              MaterialKind
	Pitch             *gomusicxml.Pitch
	Unpitched         *gomusicxml.Unpitched
	Rest              *gomusicxml.Rest
	Cue, Grace, Chord bool
	Head              score.StructureID
	Time              MaterialTime
	Rhythm            MaterialRhythm
	PrintObject       *gomusicxml.YesNo
	Note              note.Note
	PitchMode         PitchMode
	Playback          MaterialPlayback
	Projection        MaterialProjection
	Slash             []SlashAssociation
}

// CursorKind distinguishes backward and forward moves.
type CursorKind string

const (
	CursorBackup  CursorKind = "backup"
	CursorForward CursorKind = "forward"
)

// CursorMove preserves one checked source cursor movement.
type CursorMove struct {
	Node score.StructureID
	Kind CursorKind
	Time MaterialTime
	To   *score.StructurePoint
}

// DivisionsChange preserves each explicit scale declaration, including repeats.
type DivisionsChange struct {
	Node  score.StructureID
	Value float64
	Exact fraction.Fraction
}

// SlashMarker retains the source declaration without assigning note visibility.
type SlashMarker struct {
	Profile     SlashProfile
	Node, Owner score.StructureID
	Type        string
	Scope       score.StructureScope
	Number      *string
	Point       *score.StructurePoint
}

// SlashAssociation connects potential context markers; applicability is unresolved.
type SlashAssociation struct {
	Markers       []score.StructureID
	Resolution    score.StructureResolution
	Applicability score.StructureResolution
}

// ErrMaterialTime indicates that a complete time slice cannot be represented.
var ErrMaterialTime = errors.New("musicxml: material time unavailable")

func payloadCount(n *gomusicxml.Note) int {
	count := 0
	if n.Pitch != nil {
		count++
	}
	if n.Rest != nil {
		count++
	}
	if n.Unpitched != nil {
		count++
	}
	return count
}
func (n *Notation) materialScope(scope score.StructureScope) (map[score.StructureID]bool, error) {
	if !n.IsSet() {
		return nil, ErrNotation
	}
	os, err := n.state.structure.Occurrences(scope)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotation, err)
	}
	ids := make(map[score.StructureID]bool, len(os))
	for _, o := range os {
		ids[o.Node] = true
	}
	return ids, nil
}

// Notes returns snapshots in part-list and source order, preserving duplicates.
func (n *Notation) Notes(scope score.StructureScope) ([]NoteMaterial, error) {
	ids, err := n.materialScope(scope)
	if err != nil {
		return nil, err
	}
	var out []NoteMaterial
	for _, m := range n.state.notes {
		if ids[m.Node] {
			out = append(out, notationCopy(m))
		}
	}
	return out, nil
}

// Note returns one source note; an existing node of another kind gives false.
func (n *Notation) Note(id score.StructureID) (NoteMaterial, bool, error) {
	if !n.valid(id) {
		return NoteMaterial{}, false, ErrNotation
	}
	if i, ok := n.state.noteIndex[id]; ok {
		return notationCopy(n.state.notes[i]), true, nil
	}
	return NoteMaterial{}, false, nil
}

// CursorMoves returns source cursor movements using the structure's scope rules.
func (n *Notation) CursorMoves(scope score.StructureScope) ([]CursorMove, error) {
	ids, err := n.materialScope(scope)
	if err != nil {
		return nil, err
	}
	var out []CursorMove
	for _, m := range n.state.moves {
		if ids[m.Node] {
			out = append(out, notationCopy(m))
		}
	}
	return out, nil
}

// DivisionsChanges returns all declarations of the specified source part.
func (n *Notation) DivisionsChanges(part score.StructureID) ([]DivisionsChange, error) {
	if !n.valid(part) {
		return nil, ErrNotation
	}
	nd, _, _ := n.state.structure.Node(part)
	if nd.Kind != score.StructurePart {
		return nil, ErrNotation
	}
	ids, err := n.materialScope(score.StructureScope{Part: part})
	if err != nil {
		return nil, err
	}
	var out []DivisionsChange
	for _, d := range n.state.divisionsChanges {
		if ids[d.Node] {
			out = append(out, d)
		}
	}
	return out, nil
}

// SlashMarkers returns declarations; a voice selector does not interpret except-voice.
func (n *Notation) SlashMarkers(scope score.StructureScope) ([]SlashMarker, error) {
	if _, err := n.materialScope(scope); err != nil {
		return nil, err
	}
	var out []SlashMarker
	for _, m := range n.state.slashMarkers {
		if (scope.Part == 0 || m.Scope.Part == scope.Part) && (scope.Staff == 0 || m.Scope.Staff == 0 || m.Scope.Staff == scope.Staff) {
			out = append(out, notationCopy(m))
		}
	}
	return out, nil
}

// MaterialAt returns a complete half-open musical slice, including silent material.
func (n *Notation) MaterialAt(scope score.StructureScope, at score.StructurePoint) ([]NoteMaterial, error) {
	if !n.IsSet() || scope.Part == 0 || !at.Offset.IsValid() || at.Offset.Sign() < 0 {
		return nil, ErrNotation
	}
	ms, err := n.Notes(scope)
	if err != nil {
		return nil, err
	}
	nd, ok, err := n.state.structure.Node(at.Measure)
	if err != nil || !ok || nd.Kind != score.StructureMeasure || nd.Parent != scope.Part {
		return nil, ErrNotation
	}
	start, ok := n.state.measureStarts[at.Measure]
	if !ok {
		return nil, ErrMaterialTime
	}
	pos, err := start.Add(at.Offset)
	if err != nil {
		return nil, fmt.Errorf("%w: query: %w", ErrMaterialTime, err)
	}
	var out []NoteMaterial
	for _, m := range ms {
		if m.Grace {
			continue
		}
		a, z, err := n.state.materialBounds(m)
		if err != nil {
			return nil, fmt.Errorf("%w: note %d: %w", ErrMaterialTime, m.Node, err)
		}
		if pos.Compare(a) >= 0 && pos.Compare(z) < 0 {
			out = append(out, m)
		}
	}
	return out, nil
}
func (st *notationState) materialBounds(m NoteMaterial) (fraction.Fraction, fraction.Fraction, error) {
	if m.Time.Start == nil || m.Time.End == nil {
		return fraction.Fraction{}, fraction.Fraction{}, ErrMaterialTime
	}
	base, ok := st.measureStarts[m.Time.Start.Measure]
	if !ok {
		return fraction.Fraction{}, fraction.Fraction{}, ErrMaterialTime
	}
	a, err := base.Add(m.Time.Start.Offset)
	if err != nil {
		return a, fraction.Fraction{}, err
	}
	z, err := base.Add(*m.Time.End)
	return a, z, err
}
func rawFloat(e *sourceElement) *float64 {
	if e == nil {
		return nil
	}
	v := scalar(e.value)
	if v.IsValid() && v.Kind() == reflect.Struct {
		v = scalar(v.FieldByName("Value"))
	}
	if v.IsValid() && v.Kind() == reflect.Float64 {
		return new(v.Float())
	}
	return nil
}
func materialRhythm(n *gomusicxml.Note) MaterialRhythm {
	r := MaterialRhythm{Dots: len(n.Dot)}
	if n.Type != nil {
		r.Type = new(string(n.Type.Value))
	}
	if tm := n.TimeModification; tm != nil {
		r.ActualNotes = new(uint64(tm.ActualNotes))
		r.NormalNotes = new(uint64(tm.NormalNotes))
	}
	if r.Type == nil {
		return r
	}
	base, ok := noteBases[n.Type.Value]
	if !ok {
		return r
	}
	var chain []tuplet.Tuplet
	if tm := n.TimeModification; tm != nil {
		a, e := toInt(tm.ActualNotes)
		if e != nil {
			return r
		}
		z, e := toInt(tm.NormalNotes)
		if e != nil {
			return r
		}
		t, e := tuplet.New(a, z)
		if e != nil {
			return r
		}
		chain = append(chain, t)
	}
	w, err := duration.NewWritten(base, r.Dots, chain...)
	if err == nil {
		r.Written = w
	}
	return r
}
func (b *notationBuilder) materials(im *importer, res *Result) {
	b.state.noteIndex = make(map[score.StructureID]int)
	b.state.measureStarts = make(map[score.StructureID]fraction.Fraction)
	elements := make(map[*notationPart][]*sourceElement)
	for _, e := range b.elements {
		if e.part != nil {
			elements[e.part] = append(elements[e.part], e)
		}
	}
	projections := make(map[score.StructureID]EventProjection, len(b.state.projections))
	events := make(map[notationPlace]*event.Event)
	entries := make(map[notationPlace][]track.Entry)
	for _, proj := range b.state.projections {
		projections[proj.Node] = proj
		key := notationPlace{proj.PartIndex, proj.Place}
		if events[key] == nil {
			barKey := notationPlace{proj.PartIndex, track.Place{Voice: proj.Place.Voice, Bar: proj.Place.Bar, Index: -1}}
			if _, ok := entries[barKey]; !ok {
				entries[barKey] = res.Parts[proj.PartIndex].Track.MustEntries(proj.Place.Voice, proj.Place.Bar)
			}
			events[key] = entries[barKey][proj.Place.Index].Event
		}
	}
	for _, ps := range im.parts {
		p := b.parts[ps.id]
		var div *float64
		var divID score.StructureID
		for _, ms := range ps.measures {
			b.state.measureStarts[p.measures[ms.ordinal].id] = ms.start
		}
		for _, e := range elements[p] {
			switch e.name {
			case "divisions":
				div = rawFloat(e)
				divID = e.id
				if div != nil {
					exact, err := e.exactNumber("#text")
					if err == nil {
						b.state.divisionsChanges = append(b.state.divisionsChanges, DivisionsChange{e.id, *div, exact})
					}
				}
			case "note", "backup", "forward":
				t := MaterialTime{Start: copyPoint(e.point), Divisions: notationCopy(div), DivisionsNode: divID, SourceDuration: rawFloat(e.child("duration"))}
				if e.checked != nil {
					t.Length = e.checked.length
				}
				if e.name != "note" {
					kind := CursorForward
					if e.name == "backup" {
						kind = CursorBackup
					}
					var to *score.StructurePoint
					if e.checked != nil {
						to = &score.StructurePoint{Measure: e.point.Measure, Offset: e.checked.to, Order: e.point.Order}
					}
					b.state.moves = append(b.state.moves, CursorMove{e.id, kind, t, to})
					continue
				}
				raw, _ := as[gomusicxml.Note](e.value)
				m := NoteMaterial{Node: e.id, Pitch: notationCopy(raw.Pitch), Rest: notationCopy(raw.Rest), Unpitched: notationCopy(raw.Unpitched), Cue: raw.Cue != nil, Grace: raw.Grace != nil, Chord: raw.Chord != nil, Head: e.id, Time: t, Rhythm: materialRhythm(raw), PrintObject: notationCopy(raw.PrintObject), Projection: MaterialNotProjected}
				if h := b.chordHeads[e.id]; h != 0 {
					m.Head = h
				}
				switch {
				case payloadCount(raw) > 1:
					m.Kind = MaterialAmbiguous
					b.problem(e, "material-payload-ambiguous")
				case raw.Pitch != nil:
					m.Kind = MaterialPitch
				case raw.Rest != nil:
					m.Kind = MaterialRest
				default:
					m.Kind = MaterialUnpitched
				}
				if !m.Grace && m.Time.Start != nil && m.Time.Length.IsValid() {
					end, err := m.Time.Start.Offset.Add(m.Time.Length)
					if err == nil {
						m.Time.End = new(end)
					}
				}
				proj, projected := projections[e.id]
				if projected {
					m.Projection = MaterialProjected
					if proj.NoteIndex >= 0 {
						m.Note = events[notationPlace{proj.PartIndex, proj.Place}].MustContent().MustAt(proj.NoteIndex)
						m.PitchMode = ps.pitches
					}
				}

				if raw.Pitch != nil && !m.Note.IsValid() && m.Kind != MaterialAmbiguous {
					mw := ps.measures[e.measure-1].walk
					at := mw.base
					if e.point != nil {
						at.pos = e.point.Offset
					}
					wp, _, err := mw.readPitch(raw.Pitch, at)
					if err == nil {
						var tr *transposition
						if ps.pitches == PitchSounding {
							tr = transpositionAt(mw.startTranspose, mw.transposes, at.pos, max(1, staffOf(raw.Staff)))
						}
						m.Note, err = mw.buildPitch(wp, tr, at)
					}
					if err != nil {
						b.problem(e, "material-pitch-unavailable")
					} else {
						m.PitchMode = ps.pitches
					}
				}
				switch {
				case m.Kind == MaterialAmbiguous:
					m.Playback = PlaybackUnavailable
				case m.Cue || m.Kind == MaterialRest:
					m.Playback = PlaybackSilent
				case m.Grace:
					m.Playback = PlaybackGrace
				case m.Kind == MaterialUnpitched:
					m.Playback = PlaybackUnpitched
				case m.Note.IsValid():
					m.Playback = PlaybackPitched
				default:
					m.Playback = PlaybackUnavailable
				}
				unavailable := m.Kind == MaterialAmbiguous || (m.Kind == MaterialPitch && !m.Note.IsValid())
				if m.Rhythm.Type != nil && !m.Rhythm.Written.IsSet() {
					b.problem(e, "material-written-unavailable")
				}
				if m.Chord {
					h := b.byNode[m.Head]
					if h != nil {
						hr, _ := as[gomusicxml.Note](h.value)
						headUnavailable := hr.Rest != nil || payloadCount(hr) > 1
						// A successfully bound grace slot uses the group's
						// Written record, not the ambiguous head's pitch.
						if m.Grace && projected && payloadCount(hr) > 1 {
							headUnavailable = false
						}
						if (hr.Cue == nil) != (!m.Cue) || (hr.Grace == nil) != (!m.Grace) || m.Kind == MaterialRest || headUnavailable {
							b.problem(e, "material-chord-interpretation-unavailable", h.id)
							unavailable = true
						}
						if e.checked != nil && h.checked != nil && !m.Grace && e.checked.length.Greater(h.checked.length) {
							b.problem(e, "material-chord-duration", h.id)
							unavailable = true
						}
					}
				}
				if unavailable {
					m.Projection = MaterialProjectionUnavailable
					if m.Head != m.Node {
						b.problem(e, "material-projection-unavailable", m.Head)
					} else {
						b.problem(e, "material-projection-unavailable")
					}
				}
				if !m.Grace {
					if _, _, err := b.state.materialBounds(m); err != nil {
						b.problem(e, "material-time-unavailable")
					}
				}
				if projected && proj.NoteIndex >= 0 && e.checked != nil {
					ev := events[notationPlace{proj.PartIndex, proj.Place}]
					if ev.MustIsTied(proj.NoteIndex) && m.Time.Length.Less(ev.MustLength()) {
						b.problem(e, "material-tie-gap")
					}
				}

				b.state.noteIndex[e.id] = len(b.state.notes)
				b.state.notes = append(b.state.notes, m)
			case "slash":
				owner := e.parent
				marker := SlashMarker{Node: e.id, Owner: owner.id, Type: valueText(e.field("Type")), Scope: score.StructureScope{Part: p.id, Staff: owner.staff.Target}, Number: fieldText(owner, "Number"), Point: copyPoint(e.point)}
				for _, problem := range b.state.problems {
					if problem.Node == owner.id && problem.Code == "staff-outside-declaration" {
						marker.Scope.Staff = 0
						break
					}
				}
				b.state.slashMarkers = append(b.state.slashMarkers, marker)
			}
		}
	}
	b.slashAssociations()
}

// materialEqualValue compares detached canonical DTOs, with semantic note equality
// and numeric NaN equality for retained, uninterpreted source values.
func materialEqualValue(a, z reflect.Value) bool {
	if !a.IsValid() || !z.IsValid() {
		return a.IsValid() == z.IsValid()
	}
	if a.Type() != z.Type() {
		return false
	}
	// Authored raw decimals retain the parsed scalar's NaN payload. Other
	// material values keep their established numeric comparison semantics.
	if a.Type() == reflect.TypeFor[AuthoredScalar]() {
		x, y := a.Interface().(AuthoredScalar), z.Interface().(AuthoredScalar)
		if x.Kind == "decimal" && y.Kind == "decimal" && (math.IsNaN(x.Decimal) || math.IsNaN(y.Decimal)) {
			return math.Float64bits(x.Decimal) == math.Float64bits(y.Decimal)
		}
	}
	if a.Type() == reflect.TypeFor[note.Note]() {
		x, y := a.Interface().(note.Note), z.Interface().(note.Note)
		return (!x.IsValid() && !y.IsValid()) || x.Equal(y)
	}
	switch a.Kind() {
	case reflect.Float64:
		return a.Float() == z.Float() || (math.IsNaN(a.Float()) && math.IsNaN(z.Float()))
	case reflect.Pointer:
		if a.IsNil() || z.IsNil() {
			return a.IsNil() == z.IsNil()
		}
		return materialEqualValue(a.Elem(), z.Elem())
	case reflect.Slice:
		if a.Len() != z.Len() {
			return false
		}
		for i := range a.Len() {
			if !materialEqualValue(a.Index(i), z.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Interface:
		if a.IsNil() || z.IsNil() {
			return a.IsNil() == z.IsNil()
		}
		return materialEqualValue(a.Elem(), z.Elem())
	case reflect.Struct:
		for i := range a.NumField() {
			if !a.Field(i).CanInterface() {
				return reflect.DeepEqual(a.Interface(), z.Interface())
			}
			if !materialEqualValue(a.Field(i), z.Field(i)) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(a.Interface(), z.Interface())
	}
}
