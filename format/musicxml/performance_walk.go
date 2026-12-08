package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

type performanceSourceEvent struct {
	at    FormBoundary
	id    score.StructureID
	kind  string
	index int
}
type performanceWalkState struct {
	measure         score.StructureID
	edge            string
	offset          fraction.Fraction
	entry           bool
	epoch, jumpPass uint64
}
type performancePassInterval struct {
	region     int
	start, end FormBoundary
}
type performanceWalk struct {
	regionLookup      map[score.StructureID]int
	repeatExits       map[performanceBoundaryKey][]performanceRepeatExit
	endingEntries     map[performanceBoundaryKey][]performanceEndingEntry
	navigationExits   map[performanceBoundaryKey][]NavigationMark
	invalidRepeats    map[performanceBoundaryKey][]score.StructureID
	unplacedControls  map[score.StructureID][]NavigationMark
	counterEpoch      uint64
	passIntervals     []performancePassInterval
	events            map[score.StructureID][]performanceSourceEvent
	conditionsByOwner map[score.StructureID][]PassCondition
	n                 *Notation
	f                 FormData
	axis              formAxis
	cuts              [][]FormBoundary
	regions           []performanceRegion
	jump              *performanceJump
	jumpPass          uint64
	passes            map[score.StructureID]uint64
	budget            *performanceBudget
	state             *performanceState
	partIndex         int
	result            PartPerformance
	clock             *fraction.Fraction
	seen              map[performanceWalkState]bool
}
type performanceExit struct {
	kind        string
	target      *FormBoundary
	via         []score.StructureID
	status      FormStatus
	fineNumeric bool
	repeat      score.StructureID
}
type performanceBatch struct {
	carriers   []score.StructureID
	notes      []NoteVisit
	conditions []ConditionVisit
	context    []ContextVisit
	prefixes   []int
	nodes      map[score.StructureID]bool
}

func newPerformanceWalk(n *Notation, f FormData, cuts [][]FormBoundary, regions []performanceRegion, budget *performanceBudget, state *performanceState, index int) *performanceWalk {
	w := &performanceWalk{n: n, f: f, axis: newFormAxis(f), cuts: cuts, regions: regions, jump: performanceJumpProfile(f), jumpPass: 1, passes: make(map[score.StructureID]uint64), budget: budget, state: state, partIndex: index, clock: new(fraction.Zero()), seen: make(map[performanceWalkState]bool)}
	w.result = PartPerformance{Part: f.Part, Order: formResolved(), Timing: formResolved(), Material: formResolved(), Relations: formResolved()}
	for _, r := range regions {
		w.result.Decisions = append(w.result.Decisions, notationCopy(r.decision))
		w.passes[r.decision.Backward] = 1
	}
	w.prepareCommands()
	w.preparePassIntervals()
	w.prepareEvents()
	return w
}
func (w *performanceWalk) fail(status FormStatus) {
	w.result.Complete = false
	if w.result.Order.Resolution == score.ResolutionResolved {
		w.result.Order = status
	}
}
func (w *performanceWalk) limit() {
	w.budget.exhausted = true
	w.fail(formUnavailable("form-resource-limit"))
}
func (w *performanceWalk) sourceCompare(x, y FormBoundary) int { return w.axis.sideCompare(x, y) }

func (w *performanceWalk) preparePassIntervals() {
	for i, r := range w.regions {
		end := r.decision.Exit
		if end == nil {
			end = r.backward.Position.Boundary
		}
		if r.decision.Start != nil && end != nil && !r.complex {
			w.passIntervals = append(w.passIntervals, performancePassInterval{i, *r.decision.Start, *end})
		}
	}
	slices.SortStableFunc(w.passIntervals, func(x, y performancePassInterval) int { return w.sourceCompare(x.start, y.start) })
}
func (w *performanceWalk) passAt(b FormBoundary) []PerformancePass {
	i, _ := slices.BinarySearchFunc(w.passIntervals, b, func(v performancePassInterval, b FormBoundary) int { return w.sourceCompare(v.start, b) })
	if i == len(w.passIntervals) || w.sourceCompare(w.passIntervals[i].start, b) != 0 {
		i--
	}
	if i >= 0 && i < len(w.passIntervals) {
		v := w.passIntervals[i]
		if w.sourceCompare(b, v.end) <= 0 {
			d := w.regions[v.region].decision
			return []PerformancePass{{Scope: d.Backward, Kind: "repeat", Pass: w.passes[d.Backward]}}
		}
	}
	if w.jump != nil && w.jump.target != nil && w.jump.command.Position.Boundary != nil && w.sourceCompare(b, *w.jump.target) >= 0 && w.sourceCompare(b, *w.jump.command.Position.Boundary) <= 0 {
		return []PerformancePass{{Scope: w.jump.command.Node, Kind: "jump-profile", Pass: w.jumpPass}}
	}
	return nil
}

// Notes on a repeat's exit are outside its half-open body. Exit carriers use
// passAt instead, preserving the incoming phase's counter at that boundary.
func (w *performanceWalk) outgoingPassAt(at FormBoundary) []PerformancePass {
	ps := w.passAt(at)
	if len(ps) == 0 || ps[0].Kind != "repeat" {
		return ps
	}
	if i, ok := w.regionLookup[ps[0].Scope]; ok {
		r := w.regions[i]
		if r.decision.Exit != nil && w.axis.compare(at, *r.decision.Exit) == 0 {
			return nil
		}
	}
	return ps
}
func (w *performanceWalk) evaluateNote(c PassCondition, at FormBoundary) PassEvaluation {
	ps := w.outgoingPassAt(at)
	if len(ps) > 0 {
		p := ps[len(ps)-1]
		return evaluateCondition(c, new(p.Pass), p.Kind, p.Scope)
	}
	return evaluateCondition(c, nil, "absent", 0)
}
func (w *performanceWalk) evaluate(c PassCondition, at FormBoundary) PassEvaluation {
	ps := w.passAt(at)
	if len(ps) > 0 {
		p := ps[len(ps)-1]
		return evaluateCondition(c, new(p.Pass), p.Kind, p.Scope)
	}
	return evaluateCondition(c, nil, "absent", 0)
}
func triAnd(a, b *bool) *bool {
	if a != nil && !*a || b != nil && !*b {
		return new(false)
	}
	if a == nil || b == nil {
		return nil
	}
	return new(true)
}
func (w *performanceWalk) initial() bool {
	var group []ContextVisit
	nodes := make(map[score.StructureID]bool)
	for _, v := range w.n.state.formContexts {
		if v.Initial && v.Value.Scope.Part == w.f.Part {
			group = append(group, notationCopy(v.Value))
			nodes[v.Value.Node] = true
		}
	}
	if w.budget.visits+uint64(len(nodes)) > w.budget.limits.MaxVisits {
		w.limit()
		return false
	}
	w.budget.visits += uint64(len(nodes))
	w.result.Context = append(w.result.Context, group...)
	return true
}
func (w *performanceWalk) findUnplaced() {
	add := func(id score.StructureID) {
		if !slices.Contains(w.result.Unplaced, id) {
			w.result.Unplaced = append(w.result.Unplaced, id)
		}
	}
	for _, m := range w.n.state.notes {
		if o := w.n.state.rhythmOccurrences[m.Node]; o.Part == w.f.Part && formBoundaryAt(m.Time.Start, w.f) == nil {
			add(m.Node)
		}
	}
	for _, c := range w.f.Carriers {
		if c.Position.Boundary == nil {
			add(c.Node)
		}
	}
	for _, r := range w.f.Repeats {
		if r.Position.Boundary == nil {
			add(r.Node)
		}
	}
	for _, e := range w.f.Endings {
		if e.Position.Boundary == nil {
			add(e.Node)
		}
	}
	for _, v := range w.f.Navigation {
		if v.Position.Boundary == nil {
			add(v.Node)
		}
	}
	for _, c := range w.n.state.formContexts {
		if c.Value.Scope.Part == w.f.Part && !c.Initial && c.Position.Boundary == nil {
			add(c.Value.Node)
			v := notationCopy(c.Value)
			if condition, ok := w.n.state.formCondition(c.Value.Owner); ok {
				e := evaluateCondition(condition, nil, "absent", 0)
				v.Condition = &e
			}
			w.state.unplaced[w.f.Part] = append(w.state.unplaced[w.f.Part], v)
		}
	}
	w.result.Unplaced = w.n.state.pitchIDs(w.result.Unplaced)
	if len(w.result.Unplaced) > 0 {
		w.result.Material = formUnavailable("form-material-unplaced", w.result.Unplaced...)
	}
}
func (w *performanceWalk) run() PartPerformance {
	w.findUnplaced()
	if w.budget.exhausted {
		w.limit()
		return w.result
	}
	if !w.initial() {
		return w.result
	}
	if len(w.f.Measures) == 0 {
		w.result.Complete = true
		w.result.Duration = new(fraction.Zero())
		return w.result
	}
	cursor := FormBoundary{Measure: w.f.Measures[0].Node, Edge: "start"}
	entry := true
	for {
		if status := w.unplacedOrder(cursor.Measure); status.Resolution != score.ResolutionResolved {
			w.fail(status)
			break
		}
		if w.budget.transitions >= w.budget.limits.MaxTransitions {
			w.limit()
			break
		}
		w.budget.transitions++
		// Repeat counters only increase in the supported simple profiles; no
		// reset is inferred. An epoch therefore identifies their complete vector
		// along this run without copying all regions into every visited state.
		key := performanceWalkState{measure: cursor.Measure, edge: cursor.Edge, entry: entry, epoch: w.counterEpoch, jumpPass: w.jumpPass}
		if offset := w.axis.offset(cursor); offset != nil {
			key.offset = offset.Reduce()
		}

		if w.seen[key] {
			w.fail(formUnavailable("form-cycle"))
			break
		}
		w.seen[key] = true
		exit := performanceExit{kind: "next", status: formResolved()}
		if entry {
			exit = w.exit(cursor, true)
		}
		from, to := cursor, cursor
		positive := false
		if exit.kind == "next" {
			mi := w.axis.measures[cursor.Measure]
			cuts := w.cuts[mi]
			next, _ := slices.BinarySearchFunc(cuts, cursor, w.axis.compare)
			for next < len(cuts) && w.axis.compare(cuts[next], cursor) <= 0 {
				next++
			}
			if next < len(cuts) {
				to = cuts[next]
				positive = true
			}
			if positive {
				exit = w.exit(to, false)
			} else {
				to = FormBoundary{Measure: cursor.Measure, Edge: "end"}
				exit = w.exit(to, false)
				if exit.kind == "next" && mi == len(w.f.Measures)-1 {
					exit.kind = "end"
				}
			}
		}
		batch := w.batch(from, to, entry, positive)
		// Empty, already-consumed terminal boundaries do not create another step.
		if positive && exit.kind == "next" && w.axis.measures[to.Measure] == len(w.f.Measures)-1 && w.axis.isEnd(to) && !w.terminalNotes(to) {
			exit.kind = "end"
		}
		if !positive && exit.kind == "next" && len(batch.nodes) == 0 {
			mi := w.axis.measures[cursor.Measure]
			if mi+1 < len(w.f.Measures) {
				cursor = FormBoundary{Measure: w.f.Measures[mi+1].Node, Edge: "start"}
				entry = true
				continue
			}
			w.result.Complete = true
			break
		}
		if !w.emit(from, to, exit, batch) {
			break
		}
		if exit.status.Resolution != score.ResolutionResolved {
			w.fail(exit.status)
			break
		}
		if exit.kind == "fine" || exit.kind == "end" {
			w.result.Complete = true
			break
		}
		if exit.target != nil {
			if exit.kind == "repeat" {
				w.passes[exit.repeat]++
				w.counterEpoch++
			}
			if exit.kind == "dacapo" || exit.kind == "dalsegno" {
				w.jumpPass = 2
			}
			cursor = *exit.target
			entry = true
			continue
		}
		mi := w.axis.measures[to.Measure]
		if w.axis.isEnd(to) {
			// Terminal zero-duration material has its own onset visit after right.
			terminal := mi == len(w.f.Measures)-1 && positive && w.terminalNotes(to)
			if terminal {
				cursor = to
				entry = false
				continue
			}
			if mi+1 >= len(w.f.Measures) {
				w.result.Complete = true
				break
			}
			cursor = FormBoundary{Measure: w.f.Measures[mi+1].Node, Edge: "start"}
			entry = true
		} else {
			cursor = to
			entry = false
		}
	}
	w.finishTime()
	w.buildTies()
	return w.result
}
func (w *performanceWalk) exit(at FormBoundary, entry bool) performanceExit {
	out := performanceExit{kind: "next", status: formResolved()}
	var commands []performanceExit
	makeUnavailable := func(reason string, ids ...score.StructureID) {
		commands = append(commands, performanceExit{kind: "unavailable", via: ids, status: formUnavailable(reason, ids...)})
	}
	// A malformed marker is still a reached command even when it cannot
	// participate in any backward region. It must not silently become next.
	key := w.boundaryKey(at)
	invalid := w.invalidRepeats[key]
	if len(invalid) > 0 && (entry || !w.axis.isStart(at)) {
		ids := w.n.state.pitchIDs(invalid)
		return performanceExit{kind: "unavailable", via: ids, status: formUnavailable("form-command-invalid", ids...)}
	}
	// Ending selection is evaluated only when its source start is reached.
	for _, candidate := range w.endingEntries[key] {
		r := w.regions[candidate.region]
		i := candidate.alternative
		e := r.alternatives[i]
		if !entry && w.axis.isStart(at) {
			continue
		}
		if r.decision.Reading.Resolution != score.ResolutionResolved {
			commands = append(commands, performanceExit{kind: "unavailable", status: r.decision.Reading, via: []score.StructureID{e.start.Node}})
			continue
		}
		pass := w.passes[r.decision.Backward]
		if !slices.Contains(e.start.Passes, pass) {
			target := r.decision.Exit
			for _, next := range r.alternatives[i+1:] {
				if slices.Contains(next.start.Passes, pass) {
					target = next.start.Position.Boundary
					break
				}
			}
			if target == nil {
				makeUnavailable("form-ending-conflict", e.start.Node)
			} else {
				commands = append(commands, performanceExit{kind: "ending-skip", target: target, via: []score.StructureID{e.start.Node}, status: formResolved()})
			}
		}
	}
	for _, candidate := range w.repeatExits[key] {
		r := w.regions[candidate.region]
		via := candidate.marker
		if entry && w.axis.isStart(at) {
			continue
		}
		d := r.decision
		status := d.Reading
		if w.jumpPass > 1 {
			if r.backward.AfterJump == nil {
				status = formUnavailable("form-after-jump-unavailable", via)
			} else {
				status = formUnavailable("form-repeat-complex", via)
			}
		}
		if status.Resolution != score.ResolutionResolved {
			commands = append(commands, performanceExit{kind: "unavailable", status: status, via: []score.StructureID{via}})
			continue
		}
		if w.passes[d.Backward] < *d.Total {
			commands = append(commands, performanceExit{kind: "repeat", target: d.Start, via: []score.StructureID{via}, status: formResolved(), repeat: d.Backward})
		}
	}
	for _, v := range w.navigationExits[key] {
		if !entry && w.axis.isStart(at) {
			continue
		}
		if v.Value == nil {
			continue
		}
		value := *v.Value
		if (v.Kind == "dacapo" || v.Kind == "forward-repeat") && value == "no" {
			continue
		}
		if v.Kind == "forward-repeat" {
			if value != "yes" {
				makeUnavailable("form-command-invalid", v.Node)
				continue
			}
			c, _ := w.n.state.formCondition(v.Node)
			ev := w.evaluate(c, at)
			if ev.Active == nil {
				commands = append(commands, performanceExit{kind: "unavailable", via: []score.StructureID{v.Node}, status: ev.Reading})
			}
			continue
		}
		c, _ := w.n.state.formCondition(v.Node)
		ev := w.evaluate(c, at)
		active := false
		if c.Raw != nil {
			if ev.Active == nil {
				commands = append(commands, performanceExit{kind: "unavailable", via: []score.StructureID{v.Node}, status: ev.Reading})
				continue
			}
			active = *ev.Active
		} else {
			switch v.Kind {
			case "dacapo", "dalsegno":
				active = w.jumpPass == 1
			case "tocoda", "fine":
				active = w.jumpPass == 2
			}
		}
		if v.Kind == "dacapo" {
			if value == "no" {
				active = false
			} else if value != "yes" {
				makeUnavailable("form-command-invalid", v.Node)
				continue
			}
		}
		if value == "" {
			makeUnavailable("form-command-invalid", v.Node)
			continue
		}
		if !active {
			continue
		}
		x := performanceExit{kind: v.Kind, via: []score.StructureID{v.Node}, status: formResolved()}
		switch v.Kind {
		case "dacapo", "dalsegno":
			if w.jump == nil {
				x.status = formUnavailable("form-repeat-complex", v.Node)
			} else if w.jumpPass == 2 {
				x.status = formUnavailable("form-cycle", v.Node)
			} else {
				x.target = w.jump.target
				x.status = w.jump.status
			}
			if len(w.regions) > 0 {
				x.status = formUnavailable("form-repeat-complex", v.Node)
				for _, region := range w.regions {
					if region.backward.AfterJump == nil {
						x.status = formUnavailable("form-after-jump-unavailable", region.backward.Node)
						break
					}
				}
			}
		case "tocoda":
			x.target, x.status = formTarget(w.f, "coda", value)
			if w.jump == nil || w.jump.command.Position.Boundary == nil || x.target != nil && w.sourceCompare(*x.target, *w.jump.command.Position.Boundary) <= 0 {
				x.status = formUnavailable("form-repeat-complex", v.Node)
			}
		case "fine":
			if value != "yes" {
				if !formDecimalToken(value) {
					x.status = formUnavailable("form-command-invalid", v.Node)
				} else {
					f, err := fraction.Parse(value)
					if err != nil || f.Sign() < 0 {
						x.status = formUnavailable("form-command-invalid", v.Node)
					} else {
						x.fineNumeric = true
					}
				}
			}
		}
		if x.status.Resolution != score.ResolutionResolved {
			x.kind = "unavailable"
		}
		commands = append(commands, x)
	}
	if len(commands) > 1 {
		var ids []score.StructureID
		for _, c := range commands {
			ids = append(ids, c.via...)
		}
		out.kind = "unavailable"
		out.status = formUnavailable("form-command-conflict", w.n.state.pitchIDs(ids)...)
		out.via = w.n.state.pitchIDs(ids)
		return out
	}
	if len(commands) == 1 {
		return commands[0]
	}
	return out
}
func (w *performanceWalk) within(pos *FormBoundary, from, to FormBoundary, entry, positive bool) bool {
	if pos == nil || pos.Measure != from.Measure {
		return false
	}
	l, r := w.axis.compare(*pos, from), w.axis.compare(*pos, to)
	return l > 0 && r <= 0 || entry && l == 0 || !positive && !entry && l == 0
}
func (w *performanceWalk) batch(from, to FormBoundary, entry, positive bool) performanceBatch {
	b := performanceBatch{nodes: make(map[score.StructureID]bool)}
	items := w.events[from.Measure]
	lo, _ := slices.BinarySearchFunc(items, from, func(e performanceSourceEvent, b FormBoundary) int { return w.axis.compare(e.at, b) })
	hi := lo
	for hi < len(items) && w.axis.compare(items[hi].at, to) <= 0 {
		hi++
	}
	events := items[lo:hi]
	for _, event := range events {
		if event.kind == "note" {
			m := w.n.state.notes[event.index]
			l, r := w.axis.compare(event.at, from), w.axis.compare(event.at, to)
			inside := l >= 0 && (positive && r < 0 || !positive && l == 0 && (m.Grace || m.Time.Length.IsValid() && m.Time.Length.Sign() == 0))
			if !inside {
				continue
			}
		} else if !positive && !entry || !w.within(&event.at, from, to, entry, positive) {
			continue
		}
		b.nodes[event.id] = true
		switch event.kind {
		case "note":
			m := w.n.state.notes[event.index]
			c, _ := w.n.state.formCondition(m.Node)
			condition := w.evaluateNote(c, event.at)
			v := NoteVisit{Note: m.Node, Occurrence: notationCopy(w.n.state.rhythmOccurrences[m.Node]), Projections: slices.Clone(w.n.state.projectionIndex[m.Node]), Condition: condition, Timing: formResolved()}
			v.Start = w.noteTime(from, m.Time.Start.Offset)
			if v.Start != nil && m.Time.Length.IsValid() && !m.Grace {
				end, err := v.Start.Add(m.Time.Length)
				if err == nil {
					v.End = new(end)
				}
			}
			if v.Start == nil || v.End == nil {
				v.Timing = formUnavailable("form-time-unavailable", m.Node)
			}
			b.notes = append(b.notes, v)
			b.prefixes = append(b.prefixes, len(w.result.Context)+len(b.context))
			for _, own := range w.conditionsByOwner[m.Node] {
				e := w.evaluateNote(own, event.at)
				if own.Node != m.Node {
					e.Active = triAnd(e.Matches, condition.Active)
				}
				b.conditions = append(b.conditions, ConditionVisit{Evaluation: e})
				b.nodes[own.Node] = true
			}
		case "carrier":
			b.carriers = append(b.carriers, event.id)
			for _, c := range w.conditionsByOwner[event.id] {
				if c.Node == event.id || c.Owner == event.id {
					e := w.evaluate(c, event.at)
					b.conditions = append(b.conditions, ConditionVisit{Evaluation: e})
					b.nodes[c.Node] = true
				}
			}
		case "context":
			fc := w.n.state.formContexts[event.index]
			v := notationCopy(fc.Value)
			if c, ok := w.n.state.formCondition(v.Owner); ok {
				ev := w.evaluate(c, event.at)
				v.Condition = &ev
			}
			b.context = append(b.context, v)
		}
	}
	return b
}
func (w *performanceWalk) noteTime(from FormBoundary, offset fraction.Fraction) *fraction.Fraction {
	base := w.axis.offset(from)
	if base == nil || w.clock == nil {
		return nil
	}
	d, err := offset.Sub(*base)
	if err != nil {
		return nil
	}
	at, err := w.clock.Add(d)
	if err != nil {
		return nil
	}
	return new(at)
}
func (w *performanceWalk) emit(from, to FormBoundary, exit performanceExit, b performanceBatch) bool {
	budget := w.budget
	if budget.steps >= budget.limits.MaxSteps || budget.visits+uint64(len(b.nodes)) > budget.limits.MaxVisits {
		w.limit()
		return false
	}
	budget.steps++
	budget.visits += uint64(len(b.nodes))
	s := PerformanceStep{ID: budget.steps, From: from, To: to, Passes: w.outgoingPassAt(from), Start: notationCopy(w.clock), Timing: formResolved(), Transition: exit.kind, Via: w.n.state.pitchIDs(exit.via)}
	x, z := w.axis.offset(from), w.axis.offset(to)
	if x != nil && z != nil && w.clock != nil {
		d, err := z.Sub(*x)
		if err == nil {
			end, err := w.clock.Add(d)
			if err == nil {
				s.End = new(end)
			}
		}
	}
	if s.End == nil {
		reason := "form-time-unavailable"
		if x != nil && z != nil && w.clock != nil {
			reason = "form-time-overflow"
		}
		s.Timing = formUnavailable(reason, from.Measure)
	}
	if exit.fineNumeric {
		s.Timing = formUnavailable("form-fine-duration-unavailable", exit.via...)
		s.End = nil
	}
	w.clock = notationCopy(s.End)
	for i := range b.notes {
		v := &b.notes[i]
		budget.notes++
		v.ID = budget.notes
		v.Step = s.ID
		w.state.contexts[v.ID] = performanceContextIndex{part: w.partIndex, index: len(w.result.Notes) + i, prefix: b.prefixes[i]}
		if v.Condition.Active == nil && w.result.Material.Resolution == score.ResolutionResolved {
			w.result.Material = v.Condition.Reading
		}
	}
	for i := range b.conditions {
		b.conditions[i].Step = s.ID
	}
	for i := range b.context {
		b.context[i].Step = s.ID
	}
	w.result.Steps = append(w.result.Steps, s)
	w.result.Notes = append(w.result.Notes, b.notes...)
	w.result.Conditions = append(w.result.Conditions, b.conditions...)
	w.result.Context = append(w.result.Context, b.context...)
	// Retain only carrier events committed with this existing route step.
	// This is evidence for readers, not an additional route visit or budget.
	if len(b.carriers) > 0 {
		if w.state.playbackCarriers == nil {
			w.state.playbackCarriers = make(map[score.StructureID][]playbackCarrierOccurrence)
		}
		for _, node := range b.carriers {
			w.state.playbackCarriers[w.f.Part] = append(w.state.playbackCarriers[w.f.Part], playbackCarrierOccurrence{Node: node, Step: s.ID})
		}
	}
	if s.Timing.Resolution != score.ResolutionResolved && w.result.Timing.Resolution == score.ResolutionResolved {
		w.result.Timing = s.Timing
	}
	return true
}
func (w *performanceWalk) finishTime() {
	var exits []PerformanceStep
	for _, s := range w.result.Steps {
		if s.Transition != "next" && s.Transition != "end" {
			exits = append(exits, s)
		}
	}
	for i := range w.result.Notes {
		v := &w.result.Notes[i]
		j, _ := slices.BinarySearchFunc(exits, v.Step, func(s PerformanceStep, id uint64) int { return cmp.Compare(s.ID, id) })
		if j < len(exits) {
			s := exits[j]
			if v.End == nil || s.End == nil || v.End.Greater(*s.End) {
				v.End = nil
				v.Timing = formUnavailable("form-crossing-duration-unavailable", v.Note)
			}
		}
		if v.Timing.Resolution != score.ResolutionResolved && w.result.Timing.Resolution == score.ResolutionResolved {
			w.result.Timing = v.Timing
		}
	}
	if w.result.Complete && w.result.Timing.Resolution == score.ResolutionResolved {
		w.result.Duration = notationCopy(w.clock)
	}
}

func (w *performanceWalk) prepareEvents() {
	w.events = make(map[score.StructureID][]performanceSourceEvent)
	w.conditionsByOwner = make(map[score.StructureID][]PassCondition)
	for _, c := range w.f.Conditions {
		w.conditionsByOwner[c.Owner] = append(w.conditionsByOwner[c.Owner], c)
	}
	add := func(pos *FormBoundary, id score.StructureID, kind string, index int) {
		if pos != nil {
			w.events[pos.Measure] = append(w.events[pos.Measure], performanceSourceEvent{*pos, id, kind, index})
		}
	}
	for i, m := range w.n.state.notes {
		add(formBoundaryAt(m.Time.Start, w.f), m.Node, "note", i)
	}
	for i, c := range w.f.Carriers {
		add(c.Position.Boundary, c.Node, "carrier", i)
	}
	for i, c := range w.n.state.formContexts {
		if !c.Initial && c.Value.Scope.Part == w.f.Part {
			add(c.Position.Boundary, c.Value.Node, "context", i)
		}
	}
	for _, v := range w.f.Repeats {
		add(v.Position.Boundary, v.Node, "marker", 0)
	}
	for _, v := range w.f.Endings {
		add(v.Position.Boundary, v.Node, "marker", 0)
	}
	for _, v := range w.f.Navigation {
		add(v.Position.Boundary, v.Node, "marker", 0)
	}
	for _, items := range w.events {
		slices.SortStableFunc(items, func(x, y performanceSourceEvent) int {
			if c := w.axis.compare(x.at, y.at); c != 0 {
				return c
			}
			return cmp.Compare(w.n.state.rhythmRank(x.id), w.n.state.rhythmRank(y.id))
		})
	}
}

func (w *performanceWalk) terminalNotes(at FormBoundary) bool {
	for _, e := range w.events[at.Measure] {
		if e.kind != "note" || w.axis.compare(e.at, at) != 0 {
			continue
		}
		m := w.n.state.notes[e.index]
		if m.Grace || m.Time.Length.IsValid() && m.Time.Length.Sign() == 0 {
			return true
		}
	}
	return false
}

// Fine's token is a decimal, not fraction.Parse's rational or mixed grammar.
func formDecimalToken(value string) bool {
	if value == "" {
		return false
	}
	if value[0] == '+' {
		value = value[1:]
	}
	digits, dots := 0, 0
	for _, c := range value {
		if c == '.' {
			dots++
			if dots > 1 {
				return false
			}
		} else if c >= '0' && c <= '9' {
			digits++
		} else {
			return false
		}
	}
	return digits > 0
}
