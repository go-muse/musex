package musicxml

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"

	"github.com/go-muse/musex/score"
)

func playbackError(field string, node score.StructureID, visit uint64) error {
	return &PlaybackError{Field: field, Node: node, Visit: visit}
}

type playbackCarrierOccurrence struct {
	Node score.StructureID
	Step uint64
}
type playbackConditionKey struct {
	Node score.StructureID
	Step uint64
}

type playbackReader struct {
	n                *Notation
	p                *Performance
	q                PlaybackQuery
	ctx              PlaybackContext
	axis             formAxis
	note             *NoteMaterial
	visit            *NoteVisit
	part             *PartPerformance
	index            performanceContextIndex
	instruments      []score.StructureID
	instrumentsKnown bool
	conditions       map[playbackConditionKey]PassEvaluation
	visits           map[uint64]NoteVisit
}

func (n *Notation) playbackReader(q PlaybackQuery) (*playbackReader, error) {
	if !n.IsSet() {
		return nil, playbackError("receiver", 0, 0)
	}
	if n.pitchPart(q.Part) != nil {
		return nil, playbackError("part", q.Part, 0)
	}
	if q.Pass != nil && *q.Pass == 0 {
		return nil, playbackError("pass", 0, 0)
	}
	r := &playbackReader{n: n, q: q}
	f, _ := n.Form(q.Part)
	r.axis = newFormAxis(f)
	r.ctx = PlaybackContext{Mode: "source", Part: q.Part, Note: q.Note, Selection: q.Selection, Reading: formResolved()}
	if (q.Note == 0) == (q.At == nil) {
		return nil, playbackError("note", q.Note, 0)
	}
	if q.Note != 0 {
		i, ok := n.state.noteIndex[q.Note]
		if !ok || n.state.rhythmOccurrences[q.Note].Part != q.Part {
			return nil, playbackError("note", q.Note, 0)
		}
		m := n.state.notes[i]
		r.note = &m
		r.ctx.Point = FormPosition{Source: m.Time.Start, Boundary: formBoundaryAt(m.Time.Start, f), Reading: formResolved()}
		o := n.state.rhythmOccurrences[m.Node]
		if o.Voice.Target != 0 {
			r.ctx.Selection.Voice = o.Voice.Target
		}
		if o.Staff.Target != 0 {
			r.ctx.Selection.Staff = o.Staff.Target
		}
		refs, _ := n.NoteInstruments(m.Node)
		r.instrumentsKnown = len(refs) > 0
		for _, ref := range refs {
			if ref.Address.Resolution != score.ResolutionResolved {
				r.instrumentsKnown = false
			}
			r.instruments = append(r.instruments, ref.Targets...)
		}
		r.instruments = n.state.pitchIDs(r.instruments)
	} else {
		if !r.axis.valid(*q.At) {
			return nil, playbackError("at", q.At.Measure, 0)
		}
		r.ctx.Point = FormPosition{Boundary: q.At, Reading: formResolved()}
		if r.axis.offset(*q.At) == nil {
			r.ctx.Point.Boundary = nil
		}
	}
	for _, s := range []struct {
		id    score.StructureID
		kind  score.StructureKind
		field string
	}{{q.Selection.Voice, score.StructureVoice, "selection.voice"}, {q.Selection.Staff, score.StructureStaff, "selection.staff"}, {q.Selection.Instrument, score.StructureInstrument, "selection.instrument"}, {q.Selection.Player, score.StructurePlayer, "selection.player"}} {
		if s.id == 0 {
			continue
		}
		nd, ok, e := n.state.structure.Node(s.id)
		if e != nil || !ok || nd.Kind != s.kind || nd.Parent != q.Part {
			return nil, playbackError(s.field, s.id, 0)
		}
	}
	if r.note != nil {
		for _, v := range []struct {
			selected, actual score.StructureID
			field            string
		}{{q.Selection.Voice, r.ctx.Selection.Voice, "selection.voice"}, {q.Selection.Staff, r.ctx.Selection.Staff, "selection.staff"}} {
			if v.selected != 0 && v.actual != 0 && v.selected != v.actual {
				return nil, playbackError(v.field, v.selected, 0)
			}
		}
		if q.Selection.Instrument != 0 && r.instrumentsKnown && !slices.Contains(r.instruments, q.Selection.Instrument) {
			return nil, playbackError("selection.instrument", q.Selection.Instrument, 0)
		}
	}
	if r.ctx.Point.Boundary == nil {
		r.ctx.Reading = formUnavailable("performance-position-unavailable", q.Note)
	}
	return r, nil
}
func (p *Performance) playbackReader(visit uint64, s PlaybackSelection) (*playbackReader, error) {
	if !p.IsSet() {
		return nil, playbackError("receiver", 0, visit)
	}
	i, ok := p.state.contexts[visit]
	if !ok {
		return nil, playbackError("visit", 0, visit)
	}
	part := p.state.data.Parts[i.part]
	v := part.Notes[i.index]
	r, e := p.state.notation.playbackReader(PlaybackQuery{Part: part.Part, Note: v.Note, Selection: s})
	if e != nil {
		return nil, e
	}
	r.p = p
	r.visit = &v
	r.part = &part
	r.index = i
	r.ctx.Mode = "performance"
	r.ctx.Visit = visit
	r.conditions = make(map[playbackConditionKey]PassEvaluation)
	for _, c := range part.Conditions {
		if c.Step <= v.Step {
			r.conditions[playbackConditionKey{Node: c.Evaluation.Carrier, Step: c.Step}] = c.Evaluation
		}
	}
	r.visits = make(map[uint64]NoteVisit)
	for _, own := range part.Notes[:i.index+1] {
		r.visits[own.ID] = own
	}
	return r, nil
}
func (r *playbackReader) scope(d PerformanceDeclaration) *bool {
	if d.Part != r.q.Part {
		return new(false)
	}
	if d.Note != 0 {
		if d.Note != r.q.Note {
			return new(false)
		}
	}
	proved := d.Address.Reading.Resolution == score.ResolutionResolved
	s := r.ctx.Selection
	for _, v := range []struct{ declared, selected score.StructureID }{{d.Address.Scope.Voice, s.Voice}, {d.Address.Scope.Staff, s.Staff}} {
		if v.declared != 0 {
			if v.selected == 0 {
				proved = false
			} else if v.selected != v.declared {
				return new(false)
			}
		}
	}
	if r.note != nil {
		o := r.n.state.rhythmOccurrences[r.q.Note]
		if d.Address.Scope.Voice != 0 && o.Voice.Origin == score.OriginUnavailable || d.Address.Scope.Staff != 0 && o.Staff.Origin == score.OriginUnavailable {
			proved = false
		}
	}
	if len(d.Address.Instruments) > 0 {
		if s.Instrument != 0 {
			if !slices.Contains(d.Address.Instruments, s.Instrument) {
				return new(false)
			}
			if r.note != nil && !r.instrumentsKnown {
				proved = false
			}
		} else if r.instrumentsKnown {
			intersect, all := false, true
			for _, id := range r.instruments {
				found := slices.Contains(d.Address.Instruments, id)
				intersect = intersect || found
				all = all && found
			}
			if !intersect {
				return new(false)
			}
			proved = proved && all
		} else {
			proved = false
		}
	}
	if len(d.Address.Players) > 0 {
		if s.Player == 0 {
			proved = false
		} else if !slices.Contains(d.Address.Players, s.Player) {
			return new(false)
		}
	}
	if proved {
		return new(true)
	}
	return nil
}
func (r *playbackReader) soundOwned(d PerformanceDeclaration) bool {
	i, ok := r.n.state.sourceIndex[d.Owner]
	if !ok {
		return false
	}
	path := r.n.state.sources[i].Path
	return len(path) > 0 && path[len(path)-1].Element == "sound"
}
func (r *playbackReader) sourceReached(d PerformanceDeclaration) *bool {
	if d.Note != 0 && d.Note == r.q.Note {
		return new(true)
	}
	if d.Position.Boundary == nil || r.ctx.Point.Boundary == nil {
		return nil
	}
	c := r.axis.compare(*d.Position.Boundary, *r.ctx.Point.Boundary)
	if c != 0 {
		return new(c < 0)
	}
	if r.note != nil && d.Note == 0 && r.soundOwned(d) {
		owner := d.Owner
		if owner == 0 {
			owner = d.Node
		}
		return new(r.n.state.rhythmRank(owner) < r.n.state.rhythmRank(r.q.Note))
	}
	return new(true)
}
func (r *playbackReader) application(d PerformanceDeclaration, step, visit uint64, reached *bool) PlaybackApplication {
	a := PlaybackApplication{Evidence: PlaybackEvidence{Node: d.Node, Step: step, Visit: visit}, Address: d.Address, Position: d.Position, Scope: r.scope(d), Reached: reached, Reading: formResolved()}
	active := triAnd(a.Scope, a.Reached)
	for _, c := range d.Conditions {
		ev := evaluateCondition(c, r.q.Pass, "absent", 0)
		if r.q.Pass != nil {
			ev = evaluateCondition(c, r.q.Pass, "parameter", 0)
		}
		if r.p != nil {
			actual, found := r.conditions[playbackConditionKey{Node: c.Node, Step: step}]
			if found {
				ev = actual
			}
			if own, ok := r.visits[visit]; ok && c.Node == own.Note {
				ev = own.Condition
				found = true
			}
			if !found && c.Raw == nil {
				ev = evaluateCondition(c, nil, "absent", 0)
			}
		}
		a.Conditions = append(a.Conditions, ev)
		active = triAnd(active, ev.Active)
	}
	a.Active = active
	if active == nil {
		switch {
		case a.Scope == nil:
			a.Reading = formUnavailable("performance-scope-unavailable", d.Node)
		case a.Reached == nil:
			a.Reading = formUnavailable("performance-position-unavailable", d.Node)
		default:
			for _, c := range a.Conditions {
				if c.Active == nil {
					a.Reading = c.Reading
					break
				}
			}
		}
	}
	return a
}

// SourcePlayback reads declarations through one source note or boundary.
func (n *Notation) SourcePlayback(q PlaybackQuery) (PlaybackContext, error) {
	r, e := n.playbackReader(q)
	if e != nil {
		return PlaybackContext{}, e
	}
	r.collect()
	return notationCopy(r.ctx), nil
}

// PerformanceApplies reads source scope, reachability and pass conditions for a declaration.
func (n *Notation) PerformanceApplies(node score.StructureID, q PlaybackQuery) (PlaybackApplication, error) {
	r, e := n.playbackReader(q)
	if e != nil {
		return PlaybackApplication{}, e
	}
	d, e := n.PerformanceDeclaration(node)
	if e != nil || d.Part != q.Part {
		return PlaybackApplication{}, playbackError("declaration", node, 0)
	}
	return notationCopy(r.application(d, 0, 0, r.sourceReached(d))), nil
}

// PlaybackForVisit replays only the proven prefix through an existing note visit.
func (p *Performance) PlaybackForVisit(visit uint64, s PlaybackSelection) (PlaybackContext, error) {
	r, e := p.playbackReader(visit, s)
	if e != nil {
		return PlaybackContext{}, e
	}
	r.collect()
	return notationCopy(r.ctx), nil
}

// PerformanceApplies reads a declaration against an existing route visit.
func (p *Performance) PerformanceApplies(node score.StructureID, visit uint64, s PlaybackSelection) (PlaybackApplication, error) {
	r, e := p.playbackReader(visit, s)
	if e != nil {
		return PlaybackApplication{}, e
	}
	d, e := r.n.PerformanceDeclaration(node)
	if e != nil || d.Part != r.q.Part {
		return PlaybackApplication{}, playbackError("declaration", node, visit)
	}
	applications := r.collect()
	if result, ok := applications[node]; ok {
		return notationCopy(result), nil
	}
	reached := new(false)
	if d.Position.Boundary == nil {
		reached = nil
	}
	return notationCopy(r.application(d, 0, 0, reached)), nil
}
func (r *playbackReader) collect() map[score.StructureID]PlaybackApplication {
	applications := make(map[score.StructureID]PlaybackApplication)
	appendApp := func(d PerformanceDeclaration, step, visit uint64, reached *bool) {
		a := r.application(d, step, visit, reached)
		// Explicit lookup retains the source's actual visit, even when it is
		// incompatible with this query or belongs to an earlier local visit.
		applications[d.Node] = a
		if a.Scope != nil && !*a.Scope || r.p != nil && d.Note != 0 && visit != r.visit.ID {
			return
		}
		if reached == nil {
			r.ctx.Unplaced = append(r.ctx.Unplaced, a)
		} else if *reached {
			r.ctx.Encountered = append(r.ctx.Encountered, a)
		}
	}
	if r.p == nil {
		for _, d := range r.n.state.performanceDeclarations {
			if d.Part == r.q.Part && d.Owner != d.Part {
				appendApp(d, 0, 0, r.sourceReached(d))
			}
		}
	} else {
		byOwner := make(map[score.StructureID][]PerformanceDeclaration)
		byNote := make(map[score.StructureID][]PerformanceDeclaration)
		for _, d := range r.n.state.performanceDeclarations {
			if d.Part != r.q.Part || d.Owner == d.Part {
				continue
			}
			if d.Note != 0 {
				byNote[d.Note] = append(byNote[d.Note], d)
			} else {
				byOwner[d.Owner] = append(byOwner[d.Owner], d)
				if d.Position.Boundary == nil {
					appendApp(d, 0, 0, nil)
				}
			}
		}
		// Context and carrier evidence share the route's existing Step IDs.
		// In particular, barlines have carrier evidence but no public Context.
		seen := make(map[playbackCarrierOccurrence]bool)
		var owners []playbackCarrierOccurrence
		addOwner := func(v playbackCarrierOccurrence) {
			if v.Step > r.visit.Step || len(byOwner[v.Node]) == 0 || seen[v] {
				return
			}
			seen[v] = true
			owners = append(owners, v)
		}
		for _, c := range r.part.Context {
			if c.Owner == c.Node {
				addOwner(playbackCarrierOccurrence{Node: c.Owner, Step: c.Step})
			}
		}
		for _, c := range r.p.state.playbackCarriers[r.q.Part] {
			addOwner(c)
		}
		slices.SortStableFunc(owners, func(a, b playbackCarrierOccurrence) int {
			if c := cmp.Compare(a.Step, b.Step); c != 0 {
				return c
			}
			x, y := byOwner[a.Node][0].Position.Boundary, byOwner[b.Node][0].Position.Boundary
			if x != nil && y != nil {
				if c := r.axis.sideCompare(*x, *y); c != 0 {
					return c
				}
			}
			return cmp.Compare(r.n.state.rhythmRank(a.Node), r.n.state.rhythmRank(b.Node))
		})
		for _, own := range owners {
			for _, d := range byOwner[own.Node] {
				if own.Step == r.visit.Step {
					if reached := r.sourceReached(d); reached != nil && !*reached {
						continue
					}
				} else if r.soundOwned(d) && r.continuous(own.Step, r.visit.Step) && d.Position.Boundary != nil && r.ctx.Point.Boundary != nil && r.axis.compare(*d.Position.Boundary, *r.ctx.Point.Boundary) == 0 && r.n.state.rhythmRank(d.Owner) > r.n.state.rhythmRank(r.q.Note) {
					continue
				}
				appendApp(d, own.Step, 0, new(true))
			}
		}
		for _, own := range r.part.Notes[:r.index.index+1] {
			for _, d := range byNote[own.Note] {
				appendApp(d, own.Step, own.ID, new(true))
			}
		}
	}
	slices.SortStableFunc(r.ctx.Encountered, func(a, b PlaybackApplication) int {
		if c := cmp.Compare(a.Evidence.Step, b.Evidence.Step); c != 0 {
			return c
		}
		if a.Position.Boundary != nil && b.Position.Boundary != nil {
			if c := r.axis.sideCompare(*a.Position.Boundary, *b.Position.Boundary); c != 0 {
				return c
			}
		}
		return cmp.Compare(r.n.state.rhythmRank(a.Evidence.Node), r.n.state.rhythmRank(b.Evidence.Node))
	})
	r.slots()
	return applications
}
func (r *playbackReader) continuous(first, last uint64) bool {
	var prev *PerformanceStep
	started := false
	for _, s := range r.part.Steps {
		if s.ID == first {
			started = true
		}
		if !started {
			continue
		}
		if prev != nil && (prev.Transition != "next" || prev.To.Measure != s.From.Measure || r.axis.compare(prev.To, s.From) != 0) {
			return false
		}
		if s.ID == last {
			return true
		}
		v := s
		prev = &v
	}
	return false
}

var playbackParameters = []string{"dynamics", "pizzicato", "damper-pedal", "soft-pedal", "sostenuto-pedal", "pan", "elevation", "swing", "play.ipa", "play.mute", "play.semi-pitched", "listening.sync"}

type playbackCandidate struct {
	d         PerformanceDeclaration
	a         PlaybackApplication
	f         PerformanceField
	parameter string
	slot      PlaybackSlot
}

func playbackFields(d PerformanceDeclaration) map[string]PerformanceField {
	out := map[string]PerformanceField{}
	if d.Kind == "note" || d.Kind == "sound" {
		for _, f := range d.Fields {
			key := f.Name[1:]
			if slices.Contains(append(slices.Clone(playbackParameters), "end-dynamics"), key) {
				out[key] = f
			}
		}
	}
	if d.Family == "play" && slices.Contains([]string{"ipa", "mute", "semi-pitched"}, d.Kind) {
		if f := performanceField(d, "#text"); f != nil {
			out["play."+d.Kind] = *f
		}
	}
	if d.Kind == "swing" {
		if f := performanceField(d, "$swing"); f != nil {
			out["swing"] = *f
		}
	}
	if d.Family == "midi-instrument" && (d.Kind == "pan" || d.Kind == "elevation") {
		if f := performanceField(d, "#text"); f != nil {
			out[d.Kind] = *f
		}
	}
	if d.Kind == "sync" {
		if f := performanceField(d, "@type"); f != nil {
			out["listening.sync"] = *f
		}
	}
	if d.Kind == "assess" {
		if f := performanceField(d, "@type"); f != nil {
			out["listen.assess"] = *f
		}
	}
	return out
}
func playbackEmpty(parameter string) PlaybackSlot {
	return PlaybackSlot{Parameter: parameter, Reading: formStatus(score.ResolutionMissing, "performance-state-absent")}
}
func playbackCombine(parameter string, cs []PlaybackSlot) PlaybackSlot {
	out := playbackEmpty(parameter)
	unknown, conflict := false, false
	for _, c := range cs {
		if c.Reading.Resolution == score.ResolutionMissing {
			continue
		}
		out.Sources = append(out.Sources, c.Sources...)
		if c.Value == nil || c.Reading.Resolution != score.ResolutionResolved {
			if c.Reading.Reason == "performance-value-conflict" {
				conflict = true
			} else {
				unknown = true
			}
			continue
		}
		if out.Value == nil {
			out.Value = c.Value
		} else if !materialEqualValue(reflect.ValueOf(out.Value), reflect.ValueOf(c.Value)) {
			conflict = true
		}
	}
	if len(out.Sources) == 0 {
		return out
	}
	out.Reading = formResolved()
	if unknown {
		out.Value = nil
		out.Reading = formUnavailable("performance-state-unknown")
	} else if conflict {
		out.Value = nil
		out.Reading = formStatus(score.ResolutionAmbiguous, "performance-value-conflict")
	}
	for _, s := range out.Sources {
		if out.Reading.Resolution != score.ResolutionResolved && !slices.Contains(out.Reading.Related, s.Node) {
			out.Reading.Related = append(out.Reading.Related, s.Node)
		}
	}
	return out
}
func playbackLine(d PerformanceDeclaration, a PlaybackApplication) string {
	return fmt.Sprintf("%v/%v/%v/%v/%v/%v", d.Address.Scope.Part, d.Address.Scope.Voice, d.Address.Scope.Staff, d.Address.Instruments, d.Address.Players, d.Address.Reading.Resolution)
}
func (r *playbackReader) sameMoment(a, z playbackCandidate) bool {
	if a.a.Evidence.Step != z.a.Evidence.Step {
		return false
	}
	if a.d.Position.Boundary == nil || z.d.Position.Boundary == nil {
		return false
	}
	return r.axis.compare(*a.d.Position.Boundary, *z.d.Position.Boundary) == 0
}
func (r *playbackReader) slots() {
	lines := map[string][]playbackCandidate{}
	local := map[string][]PlaybackSlot{}
	var assessment []PlaybackSlot
	all := append(slices.Clone(r.ctx.Encountered), r.ctx.Unplaced...)
	for _, a := range all {
		d := r.n.state.performanceDeclarations[r.n.state.performanceIndex[a.Evidence.Node]]
		if a.Active != nil && !*a.Active {
			continue
		}
		for parameter, f := range playbackFields(d) {
			e := a.Evidence
			e.Field = f.Name
			slot := PlaybackSlot{Parameter: parameter, Value: f.Value, Sources: []PlaybackEvidence{e}, Reading: f.Reading}
			if a.Active == nil || f.Reading.Resolution != score.ResolutionResolved || f.Value == nil {
				slot.Value = nil
				slot.Reading = formUnavailable("performance-state-unknown", d.Node)
			}
			if d.Note != 0 {
				if parameter == "listen.assess" {
					assessment = append(assessment, slot)
				} else {
					local[parameter] = append(local[parameter], slot)
				}
				continue
			}
			if parameter == "listen.assess" {
				continue
			}
			key := parameter + ":" + playbackLine(d, a)
			c := playbackCandidate{d: d, a: a, f: f, parameter: parameter, slot: slot}
			prior := lines[key]
			if len(prior) > 0 && !r.sameMoment(prior[len(prior)-1], c) && d.Position.Boundary != nil && d.Address.Reading.Resolution == score.ResolutionResolved {
				prior = nil
			}
			lines[key] = append(prior, c)
		}
	}
	state := map[string][]PlaybackSlot{}
	for _, cs := range lines {
		for _, c := range cs {
			slot := c.slot
			// A child only replaces its own sound's scalar for its proven recipient.
			if c.d.Kind == "sound" && (c.parameter == "pan" || c.parameter == "elevation") {
				suppressed := false
				for _, xs := range lines {
					for _, x := range xs {
						if x.parameter == c.parameter && x.d.Family == "midi-instrument" && x.d.Owner == c.d.Node && x.a.Evidence.Step == c.a.Evidence.Step && x.a.Active != nil && *x.a.Active {
							suppressed = true
						}
					}
				}
				if suppressed {
					continue
				}
			}
			if c.d.Family == "midi-instrument" && (c.parameter == "pan" || c.parameter == "elevation") {
				for _, xs := range lines {
					for _, parent := range xs {
						if parent.d.Node == c.d.Owner && parent.parameter == c.parameter && parent.a.Evidence.Step == c.a.Evidence.Step {
							slot.Sources = append(slices.Clone(parent.slot.Sources), slot.Sources...)
						}
					}
				}
			}
			state[c.parameter] = append(state[c.parameter], slot)
		}
	}
	for _, key := range append(slices.Clone(playbackParameters), "end-dynamics") {
		s := playbackCombine(key, state[key])
		l := playbackCombine(key, local[key])
		r.orderSlot(&s)
		r.orderSlot(&l)
		if key != "end-dynamics" {
			r.ctx.State = append(r.ctx.State, s)
		}
		if len(l.Sources) > 0 {
			r.ctx.Local = append(r.ctx.Local, l)
		}
		if key != "end-dynamics" || len(l.Sources) > 0 {
			effective := playbackCombine(key, []PlaybackSlot{s, l})
			r.orderSlot(&effective)
			r.ctx.Effective = append(r.ctx.Effective, effective)
		}
	}
	r.ctx.Assessment = playbackCombine("listen.assess", assessment)
	r.orderSlot(&r.ctx.Assessment)
	if r.note == nil {
		r.ctx.Assessment.Reading = formUnavailable("performance-note-required")
	} else if len(assessment) == 0 {
		e := PlaybackEvidence{Node: r.q.Note, Field: "$assessment-default"}
		if r.visit != nil {
			e.Step = r.visit.Step
			e.Visit = r.visit.ID
		}
		r.ctx.Assessment = PlaybackSlot{Parameter: "listen.assess", Value: &PerformanceValue{Kind: "flag", Flag: new(!r.note.Cue)}, Sources: []PlaybackEvidence{e}, Reading: formResolved()}
	}
}

func (r *playbackReader) orderSlot(slot *PlaybackSlot) {
	// Sources distinguish repeated route visits; Related names source nodes
	// once, in the same canonical source order as other FormStatus values.
	slices.SortStableFunc(slot.Sources, func(a, b PlaybackEvidence) int {
		if c := cmp.Compare(a.Step, b.Step); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Visit, b.Visit); c != 0 {
			return c
		}
		if c := cmp.Compare(r.n.state.rhythmRank(a.Node), r.n.state.rhythmRank(b.Node)); c != 0 {
			return c
		}
		return cmp.Compare(a.Field, b.Field)
	})
	slot.Sources = slices.Compact(slot.Sources)
	slot.Reading.Related = r.n.state.pitchIDs(slot.Reading.Related)
}
