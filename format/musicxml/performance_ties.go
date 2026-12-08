package musicxml

import (
	"math"
	"slices"

	"github.com/go-muse/musex/score"
)

type performanceTieEnd struct {
	marker  VisitMarker
	kind    string
	known   bool
	time    string
	context relationContext
}

// tieComponents links endpoint buckets, rather than enumerating every possible
// start/stop edge. Unknown voice and time are compatibility wildcards; an
// unknown condition retains its exact known address and time.
func tieComponents(ends []performanceTieEnd) [][]performanceTieEnd {
	parents := make([]int, len(ends))
	for i := range parents {
		parents[i] = i
	}
	root := func(i int) int {
		for parents[i] != i {
			parents[i] = parents[parents[i]]
			i = parents[i]
		}
		return i
	}
	join := func(a, b int) {
		a, b = root(a), root(b)
		if a != b {
			if a > b {
				a, b = b, a
			}
			parents[b] = a
		}
	}
	bases := make(map[relationContext][]int)
	for i, e := range ends {
		base := e.context
		base.voice = 0
		bases[base] = append(bases[base], i)
	}
	type bucket struct {
		voice score.StructureID
		time  string
	}
	for _, indices := range bases {
		exact := make(map[bucket]int)
		byVoice := make(map[score.StructureID][]int)
		byTime := make(map[string][]int)
		var voiceWild, timeWild []int
		both := -1
		for _, i := range indices {
			e := ends[i]
			k := bucket{e.context.voice, e.time}
			if prior, ok := exact[k]; ok {
				join(prior, i)
				continue
			}
			exact[k] = i
			byVoice[k.voice] = append(byVoice[k.voice], i)
			byTime[k.time] = append(byTime[k.time], i)
			switch {
			case k.voice == 0 && k.time == "":
				both = i
			case k.voice == 0:
				voiceWild = append(voiceWild, i)
			case k.time == "":
				timeWild = append(timeWild, i)
			}
		}
		if both >= 0 {
			for _, i := range indices {
				join(both, i)
			}
			continue
		}
		for _, i := range voiceWild {
			for _, j := range byTime[ends[i].time] {
				join(i, j)
			}
		}
		for _, i := range timeWild {
			for _, j := range byVoice[ends[i].context.voice] {
				join(i, j)
			}
		}
		// Every unknown-voice endpoint is compatible with every unknown-time
		// endpoint of the same pitch frame. One star represents this component.
		if len(voiceWild) > 0 && len(timeWild) > 0 {
			first := voiceWild[0]
			for _, i := range voiceWild {
				join(first, i)
			}
			for _, i := range timeWild {
				join(first, i)
			}
		}
	}
	var out [][]performanceTieEnd
	positions := make(map[int]int)
	for i, e := range ends {
		r := root(i)
		p, ok := positions[r]
		if !ok {
			p = len(out)
			positions[r] = p
			out = append(out, nil)
		}
		out[p] = append(out[p], e)
	}
	return out
}
func (w *performanceWalk) buildTies() {
	markers := make(map[score.StructureID][]NoteRelationMarker)
	for _, m := range w.n.state.relationMarkers {
		if m.Kind == NoteRelationTie {
			markers[m.Note] = append(markers[m.Note], m)
		}
	}
	type evaluationKey struct {
		step    uint64
		carrier score.StructureID
	}
	evaluations := make(map[evaluationKey]PassEvaluation)
	for _, c := range w.result.Conditions {
		evaluations[evaluationKey{c.Step, c.Evaluation.Carrier}] = c.Evaluation
	}
	var ends []performanceTieEnd
	for _, v := range w.result.Notes {
		m := w.n.state.notes[w.n.state.noteIndex[v.Note]]
		if m.Grace || m.Kind != MaterialPitch || m.Pitch == nil {
			continue
		}
		context := relationContext{part: w.f.Part, voice: v.Occurrence.Voice.Target, cue: m.Cue, step: string(m.Pitch.Step), octave: uint64(m.Pitch.Octave)}
		if m.Pitch.Alter != nil {
			context.alter = float64(*m.Pitch.Alter)
		}
		if math.IsNaN(context.alter) || math.IsInf(context.alter, 0) {
			continue
		}
		for _, marker := range markers[v.Note] {
			if marker.Type != "start" && marker.Type != "stop" {
				continue
			}
			evaluation, hasEvaluation := evaluations[evaluationKey{v.Step, marker.Node}]
			if hasEvaluation && evaluation.Active != nil && !*evaluation.Active {
				continue
			}
			end := performanceTieEnd{marker: VisitMarker{Visit: v.ID, Marker: marker.Node}, kind: marker.Type, context: context, known: hasEvaluation && evaluation.Active != nil && *evaluation.Active && context.voice != 0}
			at := v.End
			if marker.Type == "stop" {
				at = v.Start
			}
			if at == nil {
				end.known = false
			} else {
				end.time = at.Reduce().String()
			}
			ends = append(ends, end)
		}
	}
	for _, group := range tieComponents(ends) {
		r := PerformanceTie{Reading: formResolved()}
		var starts, stops []VisitMarker
		unavailable := false
		for _, e := range group {
			r.Candidates = append(r.Candidates, e.marker)
			if !e.known {
				unavailable = true
			}
			if e.kind == "start" {
				starts = append(starts, e.marker)
			} else {
				stops = append(stops, e.marker)
			}
		}
		var ids []score.StructureID
		for _, c := range r.Candidates {
			ids = append(ids, c.Marker)
		}
		ids = w.n.state.pitchIDs(ids)
		switch {
		case unavailable:
			r.Reading = formUnavailable("form-tie-unavailable", ids...)
		case len(starts) > 1 || len(stops) > 1:
			r.Reading = formStatus(score.ResolutionAmbiguous, "form-tie-ambiguous", ids...)
		case len(starts) == 0 || len(stops) == 0:
			r.Reading = formStatus(score.ResolutionMissing, "form-tie-end-missing", ids...)
		case starts[0].Visit == stops[0].Visit:
			r.Reading = formUnavailable("form-tie-unavailable", ids...)
		default:
			r.Start = new(starts[0])
			r.Stop = new(stops[0])
		}
		if r.Reading.Resolution != score.ResolutionResolved && w.result.Relations.Resolution == score.ResolutionResolved {
			w.result.Relations = r.Reading
		}
		w.result.Ties = append(w.result.Ties, r)
	}
	slices.SortStableFunc(w.result.Ties, func(x, y PerformanceTie) int {
		if x.Candidates[0].Visit < y.Candidates[0].Visit {
			return -1
		}
		if x.Candidates[0].Visit > y.Candidates[0].Visit {
			return 1
		}
		return w.n.state.rhythmRank(x.Candidates[0].Marker) - w.n.state.rhythmRank(y.Candidates[0].Marker)
	})
}
