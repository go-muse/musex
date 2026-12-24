package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

func noteRelationResolved() NoteRelationStatus {
	return NoteRelationStatus{Resolution: score.ResolutionResolved}
}
func (b *notationBuilder) noteRelationStatus(res score.StructureResolution, reason string, ids ...score.StructureID) NoteRelationStatus {
	s := NoteRelationStatus{Resolution: res, Reason: reason}
	for _, id := range ids {
		if id != 0 && !slices.Contains(s.Related, id) {
			s.Related = append(s.Related, id)
		}
	}
	slices.SortFunc(s.Related, b.sourceOrder)
	return s
}
func relationNumber(raw *uint64, implicit bool) *uint64 {
	if raw == nil {
		if implicit {
			return nil
		}
		return new(uint64(1))
	}
	if *raw < 1 || *raw > 16 {
		return nil
	}
	return new(*raw)
}
func relationString(raw *string, fallback string) string {
	if raw != nil {
		return *raw
	}
	return fallback
}
func relationFloat(raw *float64, fallback float64) float64 {
	if raw != nil {
		return *raw
	}
	return fallback
}
func (b *notationBuilder) relationNote(id score.StructureID) NoteMaterial {
	return b.state.notes[b.state.noteIndex[id]]
}
func (b *notationBuilder) relationStart(id score.StructureID) *fraction.Fraction {
	return b.state.rhythmPosition(b.relationNote(id).Time.Start)
}
func (b *notationBuilder) relationEnd(id score.StructureID) *fraction.Fraction {
	m := b.relationNote(id)
	if m.Time.Start == nil || m.Time.End == nil {
		return nil
	}
	return b.state.rhythmPosition(&score.StructurePoint{Measure: m.Time.Start.Measure, Offset: *m.Time.End})
}

type graceMainContext struct {
	part     score.StructureID
	voice    string
	hasVoice bool
}

func sourceGraceContext(e *sourceElement) graceMainContext {
	k := graceMainContext{part: e.part.id}
	if v := directText(e, "voice"); v != nil {
		k.voice, k.hasVoice = *v, true
	}
	return k
}
func (b *notationBuilder) buildNoteRelations() {
	mains := make(map[graceMainContext][]*sourceElement)
	for _, e := range b.elements {
		if e.part != nil && e.name == "note" {
			m := b.relationNote(e.id)
			if !m.Grace && !m.Chord {
				k := sourceGraceContext(e)
				mains[k] = append(mains[k], e)
			}
		}
	}
	for _, e := range b.elements {
		if e.part == nil {
			continue
		}
		note := ancestor(e, "note")
		owner := note
		if e.name == "fermata" && owner == nil {
			owner = ancestor(e, "barline")
		}
		switch e.name {
		case "tie", "tied", "slur", "glissando", "slide", "fermata", "arpeggiate", "non-arpeggiate", "grace":
			if owner == nil {
				continue
			}
			// Rebind after voice projection, always citing the source note rather than
			// a materialized notations ancestor or the note's original provenance.
			e.point = copyPoint(owner.point)
			if note != nil {
				e.voice = parentBinding(note.voice, note.id)
				e.staff = parentBinding(note.staff, note.id)
			} else {
				e.voice, e.staff = owner.voice, owner.staff
			}
			b.occurrence(e)
		default:
			continue
		}
		switch e.name {
		case "tie", "tied", "slur", "glissando", "slide":
			m := NoteRelationMarker{Node: e.id, Note: note.id, Kind: NoteRelationKind(e.name), Type: valueText(e.field("Type"))}
			if m.Kind == NoteRelationTie {
				m.TimeOnly = fieldText(e, "TimeOnly")
			} else {
				m.Number = fieldUint(e, "Number")
				m.EffectiveNumber = relationNumber(m.Number, m.Kind == NoteRelationTied)
				m.LineType = fieldText(e, "LineType")
				m.EffectiveLineType = notationCopy(m.LineType)
				if m.Kind == NoteRelationGlissando || m.Kind == NoteRelationSlide {
					m.Text = new(valueText(e.value))
					if m.EffectiveLineType == nil {
						fallback := "wavy"
						if m.Kind == NoteRelationSlide {
							fallback = "solid"
						}
						m.EffectiveLineType = new(fallback)
					}
				}
				if m.Number != nil && m.EffectiveNumber == nil {
					b.problem(e, "note-relation-number-unavailable", e.id)
				}
			}
			if m.Kind == NoteRelationSlide {
				s := &SlideSound{Accelerate: fieldText(e, "Accelerate"), Beats: rawFloatField(e, "Beats"), FirstBeat: rawFloatField(e, "FirstBeat"), LastBeat: rawFloatField(e, "LastBeat")}
				s.EffectiveAccelerate = relationString(s.Accelerate, "no")
				s.EffectiveBeats = relationFloat(s.Beats, 4)
				s.EffectiveFirstBeat = relationFloat(s.FirstBeat, 25)
				s.EffectiveLastBeat = relationFloat(s.LastBeat, 75)
				m.Slide = s
			}
			b.state.relationMarkers = append(b.state.relationMarkers, m)
		case "fermata":
			f := FermataNotation{Node: e.id, Owner: owner.id, Shape: valueText(e.value), Type: fieldText(e, "Type")}
			f.EffectiveShape = f.Shape
			if f.Shape == "" {
				f.EffectiveShape = "normal"
			}
			f.EffectiveType = relationString(f.Type, "upright")
			b.state.fermatas = append(b.state.fermatas, f)
		case "arpeggiate", "non-arpeggiate":
			m := ArpeggiationMarker{Node: e.id, Note: note.id, Kind: ArpeggiationKind(e.name), Number: fieldUint(e, "Number")}
			m.EffectiveNumber = relationNumber(m.Number, false)
			if m.Kind == ArpeggiationNonArpeggiate {
				m.Type = fieldText(e, "Type")
			} else {
				m.Direction, m.Unbroken = fieldText(e, "Direction"), fieldText(e, "Unbroken")
				m.EffectiveDirection = new(relationString(m.Direction, "up"))
			}
			if m.EffectiveNumber == nil {
				b.problem(e, "arpeggiation-number-unavailable", e.id)
			}
			b.state.arpeggiationMarkers = append(b.state.arpeggiationMarkers, m)
		case "grace":
			m := b.relationNote(note.id)
			g := GraceNotation{Node: e.id, Note: note.id, Slash: fieldText(e, "Slash"), StealTimePrevious: rawFloatField(e, "StealTimePrevious"), StealTimeFollowing: rawFloatField(e, "StealTimeFollowing"), MakeTime: rawFloatField(e, "MakeTime"), Divisions: notationCopy(m.Time.Divisions), DivisionsNode: m.Time.DivisionsNode}
			b.graceAttachment(&g, mains[sourceGraceContext(note)])
			b.state.graces = append(b.state.graces, g)
		}
	}
	b.pairNoteRelations()
	b.groupArpeggiations()
	orderNotation(b.state.noteRelations, func(id score.StructureID) int { return b.byNode[id].order }, func(r NoteRelation) score.StructureID { return r.Key })
	for _, r := range b.state.noteRelations {
		b.relationProblem(r.Key, r.Endpoints)
		if r.Endpoints.Resolution == 0 || r.Endpoints.Resolution == score.ResolutionResolved {
			b.relationProblem(r.Key, r.Connection)
		}
	}
	for _, g := range b.state.arpeggiations {
		b.relationProblem(g.Key, g.Grouping)
		if g.Grouping.Resolution == score.ResolutionResolved {
			b.relationProblem(g.Key, g.Endpoints)
		}
	}
	for _, g := range b.state.graces {
		b.relationProblem(g.Node, g.Attachment)
	}
}
func rawFloatField(e *sourceElement, field string) *float64 {
	v := scalar(e.field(field))
	if !v.IsValid() {
		return nil
	}
	return new(v.Float())
}
func (b *notationBuilder) relationProblem(node score.StructureID, status NoteRelationStatus) {
	if status.Reason != "" {
		b.problem(b.byNode[node], status.Reason, status.Related...)
	}
}
func (b *notationBuilder) relationMembers(markers []score.StructureID, note func(score.StructureID) score.StructureID) []score.StructureID {
	var out []score.StructureID
	for _, id := range markers {
		member := note(id)
		if !slices.Contains(out, member) {
			out = append(out, member)
		}
	}
	slices.SortFunc(out, b.sourceOrder)
	return out
}
func (b *notationBuilder) newNoteRelation(indices []int) NoteRelation {
	r := NoteRelation{Form: NoteRelationUnresolved}
	for _, index := range indices {
		m := b.state.relationMarkers[index]
		r.Markers = append(r.Markers, m.Node)
		r.Kind = m.Kind
		r.Part = b.byNode[m.Node].part.id
	}
	b.finishRelationMembers(&r)
	return r
}
func (b *notationBuilder) finishRelationMembers(r *NoteRelation) {
	slices.SortFunc(r.Markers, b.sourceOrder)
	r.Key = r.Markers[0]
	r.DeclaredMembers = b.relationMembers(r.Markers, func(id score.StructureID) score.StructureID { return ancestor(b.byNode[id], "note").id })
	if r.Form == NoteRelationLocal || r.Form == NoteRelationLetRing {
		r.Membership = noteRelationResolved()
	} else {
		r.Membership = b.noteRelationStatus(score.ResolutionUnavailable, "note-relation-membership-unavailable", r.DeclaredMembers...)
	}
}
func (b *notationBuilder) unresolvedRelation(indices []int, res score.StructureResolution, reason string) NoteRelation {
	r := b.newNoteRelation(indices)
	r.Endpoints = b.noteRelationStatus(res, reason, r.Markers...)
	r.Connection = b.noteRelationStatus(score.ResolutionUnavailable, "note-relation-endpoints-unavailable", r.Markers...)
	return r
}
func (b *notationBuilder) pairedRelation(start, stop int, localWithoutTime bool) NoteRelation {
	a, z := b.state.relationMarkers[start], b.state.relationMarkers[stop]
	r := b.newNoteRelation([]int{start, stop})
	reason := ""
	// Performance tie adjacency has already been proved from the outgoing
	// end and incoming start. The first onset is not a necessary boundary.
	if !localWithoutTime && r.Kind != NoteRelationTie {
		lo, hi := b.relationStart(a.Note), b.relationStart(z.Note)
		switch {
		case lo == nil || hi == nil:
			reason = "note-relation-position-unavailable"
		case lo.Greater(*hi):
			reason = "note-relation-order-unavailable"
		}
	}
	if reason != "" {
		return b.unresolvedRelation([]int{start, stop}, score.ResolutionUnavailable, reason)
	}
	r.Form = NoteRelationSpan
	if r.Kind == NoteRelationTied && a.Note == z.Note {
		r.Form = NoteRelationLocal
	}
	r.Start, r.Stop = a.Node, z.Node
	r.Endpoints, r.Connection = noteRelationResolved(), noteRelationResolved()
	if r.Kind == NoteRelationTie {
		switch {
		case a.TimeOnly == nil && z.TimeOnly == nil:
		case a.TimeOnly != nil && z.TimeOnly != nil && *a.TimeOnly != "" && *a.TimeOnly == *z.TimeOnly:
			r.TimeOnly = notationCopy(a.TimeOnly)
		default:
			r.Connection = b.noteRelationStatus(score.ResolutionUnavailable, "note-relation-condition-unavailable", r.Markers...)
		}
	}
	b.finishRelationMembers(&r)
	return r
}

type relationContext struct {
	part, voice score.StructureID
	cue         bool
	step        string
	octave      uint64
	alter       string
}

func (b *notationBuilder) noteRelationContext(note score.StructureID) (relationContext, bool) {
	m, e := b.relationNote(note), b.byNode[note]
	k := relationContext{part: e.part.id, voice: e.voice.Target, cue: m.Cue}
	if m.Grace || m.Kind != MaterialPitch || m.Pitch == nil || e.voice.Target == 0 {
		return k, false
	}
	k.step, k.octave = string(m.Pitch.Step), uint64(m.Pitch.Octave)
	k.alter = "0/1"
	if p := e.child("pitch"); p != nil {
		if a := p.child("alter"); a != nil {
			f, err := a.exactNumber("#text")
			if err != nil {
				return k, false
			}
			k.alter = f.String()
		}
	}
	return k, true
}
func (b *notationBuilder) graceAttachment(g *GraceNotation, mains []*sourceElement) {
	own := b.byNode[g.Note]
	var candidate *sourceElement
	i, _ := slices.BinarySearchFunc(mains, own.order+1, func(e *sourceElement, order int) int { return cmp.Compare(e.order, order) })
	if i < len(mains) && mains[i].measure <= own.measure+1 {
		candidate = mains[i]
	}

	if candidate == nil {
		g.Attachment = b.noteRelationStatus(score.ResolutionMissing, "grace-main-missing")
		return
	}
	g.Candidates = []score.StructureID{candidate.id}
	m := b.relationNote(candidate.id)
	reason := ""
	a, z := b.relationStart(g.Note), b.relationStart(candidate.id)
	switch {
	case m.Kind != MaterialPitch || m.Cue:
		reason = "grace-main-context-unavailable"
	case a == nil || z == nil:
		reason = "grace-main-position-unavailable"
	case !a.Equal(*z):
		reason = "grace-main-position-mismatch"
	}
	if reason != "" {
		g.Attachment = b.noteRelationStatus(score.ResolutionUnavailable, reason, g.Candidates...)
		return
	}
	g.Main, g.Basis, g.Attachment = candidate.id, "following-main-note-p25b3", noteRelationResolved()
}
func (st *notationState) indexNoteRelations() {
	st.relationMarkerIndex = make(map[score.StructureID]int, len(st.relationMarkers))
	for i, v := range st.relationMarkers {
		st.relationMarkerIndex[v.Node] = i
	}
	st.noteRelationIndex = make(map[score.StructureID]int, len(st.noteRelations))
	for i, v := range st.noteRelations {
		st.noteRelationIndex[v.Key] = i
	}
	st.fermataIndex = make(map[score.StructureID]int, len(st.fermatas))
	for i, v := range st.fermatas {
		st.fermataIndex[v.Node] = i
	}
	st.arpeggiationMarkerIndex = make(map[score.StructureID]int, len(st.arpeggiationMarkers))
	for i, v := range st.arpeggiationMarkers {
		st.arpeggiationMarkerIndex[v.Node] = i
	}
	st.arpeggiationIndex = make(map[score.StructureID]int, len(st.arpeggiations))
	for i, v := range st.arpeggiations {
		st.arpeggiationIndex[v.Key] = i
	}
	st.graceIndex = make(map[score.StructureID]int, len(st.graces))
	for i, v := range st.graces {
		st.graceIndex[v.Note] = i
	}
}

func (b *notationBuilder) groupArpeggiations() {
	type key struct {
		part   score.StructureID
		kind   ArpeggiationKind
		number uint64
		time   fraction.Fraction
	}
	index := make(map[key]int)
	markerNotes := make(map[score.StructureID]score.StructureID)
	for _, m := range b.state.arpeggiationMarkers {
		markerNotes[m.Node] = m.Note
		part := b.byNode[m.Node].part.id
		pos := b.relationStart(m.Note)
		status := noteRelationResolved()
		switch {
		case m.EffectiveNumber == nil:
			status = b.noteRelationStatus(score.ResolutionUnavailable, "arpeggiation-number-unavailable", m.Node)
		case pos == nil:
			status = b.noteRelationStatus(score.ResolutionUnavailable, "arpeggiation-position-unavailable", m.Node)
		}
		g := ArpeggiationGroup{Key: m.Node, Part: part, Kind: m.Kind, Number: notationCopy(m.EffectiveNumber), Markers: []score.StructureID{m.Node}, Grouping: status}
		if status.Resolution == score.ResolutionResolved {
			k := key{part, m.Kind, *m.EffectiveNumber, pos.Reduce()}
			if i, ok := index[k]; ok {
				b.state.arpeggiations[i].Markers = append(b.state.arpeggiations[i].Markers, m.Node)
				continue
			}
			index[k] = len(b.state.arpeggiations)
		}
		b.state.arpeggiations = append(b.state.arpeggiations, g)
	}
	markers := make(map[score.StructureID]ArpeggiationMarker)
	for _, m := range b.state.arpeggiationMarkers {
		markers[m.Node] = m
	}
	for i := range b.state.arpeggiations {
		g := &b.state.arpeggiations[i]
		g.DeclaredMembers = b.relationMembers(g.Markers, func(id score.StructureID) score.StructureID { return markerNotes[id] })
		g.Membership = b.noteRelationStatus(score.ResolutionUnavailable, "arpeggiation-membership-unavailable", g.DeclaredMembers...)
		if g.Kind != ArpeggiationNonArpeggiate {
			continue
		}
		if g.Grouping.Resolution != score.ResolutionResolved {
			g.Endpoints = b.noteRelationStatus(score.ResolutionUnavailable, "arpeggiation-group-unavailable", g.Markers...)
			continue
		}
		var top, bottom []score.StructureID
		unknown := false
		for _, id := range g.Markers {
			m := markers[id]
			switch {
			case m.Type != nil && *m.Type == "top":
				top = append(top, id)
			case m.Type != nil && *m.Type == "bottom":
				bottom = append(bottom, id)
			default:
				unknown = true
			}
		}
		res, reason := score.ResolutionUnavailable, ""
		switch {
		case unknown:
			reason = "arpeggiation-endpoints-unavailable"
		case len(top) > 1 || len(bottom) > 1:
			res, reason = score.ResolutionAmbiguous, "arpeggiation-endpoints-ambiguous"
		case len(top) == 0 || len(bottom) == 0:
			res, reason = score.ResolutionMissing, "arpeggiation-end-missing"
		case markerNotes[top[0]] == markerNotes[bottom[0]]:
			reason = "arpeggiation-endpoints-unavailable"
		}
		if reason != "" {
			g.Endpoints = b.noteRelationStatus(res, reason, g.Markers...)
			continue
		}
		g.Top, g.Bottom, g.Endpoints = top[0], bottom[0], noteRelationResolved()
	}
	slices.SortFunc(b.state.arpeggiations, func(a, z ArpeggiationGroup) int { return cmp.Compare(b.byNode[a.Key].order, b.byNode[z.Key].order) })
}
