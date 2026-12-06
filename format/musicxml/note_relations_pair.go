package musicxml

import (
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

type numberedRelationKey struct {
	part   score.StructureID
	kind   NoteRelationKind
	number uint64
}

func (b *notationBuilder) pairNoteRelations() {
	numbered := make(map[numberedRelationKey][]int)
	implicit := make(map[relationContext][]int)
	ties := make(map[relationContext][]int)
	// The exceptional implicit local pair must be isolated in the whole part,
	// before pitch/voice grouping. Continue and let-ring cannot supply its ends.
	locals := make(map[score.StructureID][]int)
	for i, m := range b.state.relationMarkers {
		if m.Kind == NoteRelationTied && m.Number == nil && m.Type != "continue" && m.Type != "let-ring" {
			part := b.byNode[m.Node].part.id
			locals[part] = append(locals[part], i)
		}
	}
	localDone := make(map[int]bool)
	for _, indices := range locals {
		if len(indices) != 2 {
			continue
		}
		a, z := b.state.relationMarkers[indices[0]], b.state.relationMarkers[indices[1]]
		if a.Note != z.Note || !oppositeRelationTypes(a.Type, z.Type) {
			continue
		}
		start, stop := indices[0], indices[1]
		if a.Type == "stop" {
			start, stop = stop, start
		}
		b.state.noteRelations = append(b.state.noteRelations, b.pairedRelation(start, stop, true))
		localDone[start], localDone[stop] = true, true
	}
	for i, m := range b.state.relationMarkers {
		if localDone[i] {
			continue
		}
		if m.Kind == NoteRelationTied && m.Type == "let-ring" {
			r := b.newNoteRelation([]int{i})
			r.Form, r.Connection = NoteRelationLetRing, noteRelationResolved()
			b.finishRelationMembers(&r)
			b.state.noteRelations = append(b.state.noteRelations, r)
			continue
		}
		if m.Kind != NoteRelationTie && m.Number != nil && m.EffectiveNumber == nil {
			b.state.noteRelations = append(b.state.noteRelations, b.unresolvedRelation([]int{i}, score.ResolutionUnavailable, "note-relation-number-unavailable"))
			continue
		}
		if m.Kind == NoteRelationTie || (m.Kind == NoteRelationTied && m.Number == nil) {
			unknown := m.Type != "start" && m.Type != "stop" && (m.Kind != NoteRelationTied || m.Type != "continue")
			if unknown && m.Kind == NoteRelationTie {
				b.state.noteRelations = append(b.state.noteRelations, b.unresolvedRelation([]int{i}, score.ResolutionUnavailable, "note-relation-type-unavailable"))
				continue
			}
			k, ok := b.noteRelationContext(m.Note)
			if !ok {
				reason := "note-relation-context-unavailable"
				if unknown {
					reason = "note-relation-type-unavailable"
				}
				b.state.noteRelations = append(b.state.noteRelations, b.unresolvedRelation([]int{i}, score.ResolutionUnavailable, reason))
				continue
			}
			if m.Kind == NoteRelationTie {
				ties[k] = append(ties[k], i)
			} else {
				implicit[k] = append(implicit[k], i)
			}
			continue
		}
		k := numberedRelationKey{b.byNode[m.Node].part.id, m.Kind, *m.EffectiveNumber}
		numbered[k] = append(numbered[k], i)
	}
	for _, indices := range numbered {
		b.pairNumberedRelations(indices, true)
	}
	for _, indices := range implicit {
		b.pairNumberedRelations(indices, false)
	}
	for _, indices := range ties {
		b.pairPerformanceTies(indices)
	}
}
func oppositeRelationTypes(a, z string) bool {
	return (a == "start" && z == "stop") || (a == "stop" && z == "start")
}

type relationPairCandidate struct {
	record      int
	start, stop int
}

func (b *notationBuilder) pairNumberedRelations(indices []int, reusable bool) {
	var ends, continues []int
	unknown := false
	for _, i := range indices {
		m := b.state.relationMarkers[i]
		if m.Type == "continue" && (m.Kind == NoteRelationTied || m.Kind == NoteRelationSlur) {
			continues = append(continues, i)
			continue
		}
		ends = append(ends, i)
		unknown = unknown || (m.Type != "start" && m.Type != "stop")
	}
	validPairs := len(ends) > 0 && len(ends)%2 == 0 && !unknown && (reusable || len(ends) == 2)
	if validPairs {
		for i := 0; i < len(ends); i += 2 {
			if !oppositeRelationTypes(b.state.relationMarkers[ends[i]].Type, b.state.relationMarkers[ends[i+1]].Type) {
				validPairs = false
				break
			}
		}
	}
	var candidates []relationPairCandidate
	collision := false
	var collisionMarkers []score.StructureID
	if validPairs {
		for i := 0; i < len(ends); i += 2 {
			start, stop := ends[i], ends[i+1]
			if b.state.relationMarkers[start].Type == "stop" {
				start, stop = stop, start
			}
			r := b.pairedRelation(start, stop, false)
			if r.Kind != NoteRelationTied || b.state.relationMarkers[start].Note != b.state.relationMarkers[stop].Note {
				candidates = append(candidates, relationPairCandidate{len(b.state.noteRelations), start, stop})
			}
			b.state.noteRelations = append(b.state.noteRelations, r)
		}
	} else if len(ends) > 0 {
		res, reason := score.ResolutionAmbiguous, "note-relation-pairing-ambiguous"
		switch {
		case unknown:
			res, reason = score.ResolutionUnavailable, "note-relation-type-unavailable"
		case len(ends) == 1:
			res, reason = score.ResolutionMissing, "note-relation-end-missing"
		}
		r := b.unresolvedRelation(ends, res, reason)
		collision, collisionMarkers = len(ends) > 1 || unknown, r.Markers
		b.state.noteRelations = append(b.state.noteRelations, r)
	}
	for _, i := range continues {
		b.attachRelationContinue(i, candidates, collision, collisionMarkers)
	}
}
func (b *notationBuilder) attachRelationContinue(index int, candidates []relationPairCandidate, collision bool, collisionMarkers []score.StructureID) {
	m := b.state.relationMarkers[index]
	var matches []int
	related := []score.StructureID{m.Node}
	uncertain := false
	pos := b.relationStart(m.Note)
	for _, p := range candidates {
		r := &b.state.noteRelations[p.record]
		if r.Form == NoteRelationLocal {
			continue
		}
		a, z := b.state.relationMarkers[p.start], b.state.relationMarkers[p.stop]
		lo, hi := b.relationStart(a.Note), b.relationStart(z.Note)
		// Even an unknown endpoint can be excluded by the other, known bound.
		if pos != nil && ((lo != nil && pos.Less(*lo)) || (hi != nil && pos.Greater(*hi))) {
			continue
		}
		related = append(related, a.Node, z.Node)
		if pos == nil || lo == nil || hi == nil {
			uncertain = true
			continue
		}
		if r.Endpoints.Resolution == score.ResolutionResolved {
			matches = append(matches, p.record)
		}
	}
	if !collision && !uncertain && len(matches) == 1 {
		r := &b.state.noteRelations[matches[0]]
		r.Markers = append(r.Markers, m.Node)
		r.Continues = append(r.Continues, m.Node)
		slices.SortFunc(r.Continues, b.sourceOrder)
		b.finishRelationMembers(r)
		return
	}
	res, reason := score.ResolutionUnavailable, "note-relation-order-unavailable"
	switch {
	case collision:
		res, reason = score.ResolutionAmbiguous, "note-relation-pairing-ambiguous"
		related = append([]score.StructureID{m.Node}, collisionMarkers...)
	case uncertain || (pos == nil && len(candidates) > 0):
		reason = "note-relation-position-unavailable"
	case len(matches) > 1:
		res, reason = score.ResolutionAmbiguous, "note-relation-continuation-ambiguous"
	case len(candidates) == 0:
		res, reason = score.ResolutionMissing, "note-relation-end-missing"
	}
	r := b.unresolvedRelation([]int{index}, res, reason)
	r.Endpoints = b.noteRelationStatus(res, reason, related...)
	b.state.noteRelations = append(b.state.noteRelations, r)
}

// pairPerformanceTies visits connected components of the possible endpoint
// graph. Unknown times create potential edges rather than fictitious zeroes.
func (b *notationBuilder) pairPerformanceTies(indices []int) {
	times := make([]*fraction.Fraction, len(indices))
	for i, index := range indices {
		m := b.state.relationMarkers[index]
		if m.Type == "start" {
			times[i] = b.relationEnd(m.Note)
		} else {
			times[i] = b.relationStart(m.Note)
		}
	}
	// A union forest records components without materializing dense conflict
	// graphs. Known boundaries are bucketed; only unknown-time contexts need
	// comparisons across buckets.
	parent := make([]int, len(indices))
	size := make([]int, len(indices))
	for i := range parent {
		parent[i], size[i] = i, 1
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	join := func(i, j int) {
		i, j = find(i), find(j)
		if i == j {
			return
		}
		if size[i] < size[j] {
			i, j = j, i
		}
		parent[j], size[i] = i, size[i]+size[j]
	}
	type boundary struct{ starts, stops []int }
	buckets := make(map[fraction.Fraction]*boundary)
	var unknownStarts, unknownStops, allStarts, allStops []int
	for i, index := range indices {
		start := b.state.relationMarkers[index].Type == "start"
		if start {
			allStarts = append(allStarts, i)
		} else {
			allStops = append(allStops, i)
		}
		if times[i] == nil {
			if start {
				unknownStarts = append(unknownStarts, i)
			} else {
				unknownStops = append(unknownStops, i)
			}
			continue
		}
		k := times[i].Reduce()
		bucket := buckets[k]
		if bucket == nil {
			bucket = &boundary{}
			buckets[k] = bucket
		}
		if start {
			bucket.starts = append(bucket.starts, i)
		} else {
			bucket.stops = append(bucket.stops, i)
		}
	}
	connect := func(starts, stops []int) {
		for _, a := range starts {
			for _, z := range stops {
				if b.state.relationMarkers[indices[a]].Note != b.state.relationMarkers[indices[z]].Note {
					join(a, z)
				}
			}
		}
	}
	for _, bucket := range buckets {
		connect(bucket.starts, bucket.stops)
	}
	connect(unknownStarts, allStops)
	connect(allStarts, unknownStops)
	components := make(map[int][]int)
	for i, index := range indices {
		components[find(i)] = append(components[find(i)], index)
	}
	for _, component := range components {
		unknown := false
		for _, index := range component {
			m := b.state.relationMarkers[index]
			var t *fraction.Fraction
			if m.Type == "start" {
				t = b.relationEnd(m.Note)
			} else {
				t = b.relationStart(m.Note)
			}
			unknown = unknown || t == nil
		}

		if !unknown && len(component) == 2 {
			start, stop := component[0], component[1]
			if b.state.relationMarkers[start].Type == "stop" {
				start, stop = stop, start
			}
			b.state.noteRelations = append(b.state.noteRelations, b.pairedRelation(start, stop, false))
			continue
		}
		res, reason := score.ResolutionAmbiguous, "note-relation-pairing-ambiguous"
		switch {
		case unknown:
			res, reason = score.ResolutionUnavailable, "note-relation-position-unavailable"
		case len(component) == 1:
			res, reason = score.ResolutionMissing, "note-relation-end-missing"
		}
		b.state.noteRelations = append(b.state.noteRelations, b.unresolvedRelation(component, res, reason))
	}
}
