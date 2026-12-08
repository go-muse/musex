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
	unknown := make(map[relationContext]bool)
	for _, v := range w.result.Notes {
		m := w.n.state.notes[w.n.state.noteIndex[v.Note]]
		if m.Grace || m.Kind != MaterialPitch || m.Pitch == nil {
			continue
		}
		context := relationContext{part: w.f.Part, voice: v.Occurrence.Voice.Target, cue: m.Cue, step: string(m.Pitch.Step), octave: uint64(m.Pitch.Octave)}
		if m.Pitch.Alter != nil {
			context.alter = float64(*m.Pitch.Alter)
		}
		for _, marker := range markers[v.Note] {
			if marker.Note != v.Note || marker.Kind != NoteRelationTie || marker.Type != "start" && marker.Type != "stop" {
				continue
			}
			var evaluation *PassEvaluation
			if ev, ok := evaluations[evaluationKey{v.Step, marker.Node}]; ok {
				evaluation = &ev
			}
			if evaluation != nil && evaluation.Active != nil && !*evaluation.Active {
				continue
			}
			end := performanceTieEnd{marker: VisitMarker{Visit: v.ID, Marker: marker.Node}, kind: marker.Type, context: context, known: evaluation != nil && evaluation.Active != nil && *evaluation.Active && context.voice != 0 && !math.IsNaN(context.alter) && !math.IsInf(context.alter, 0)}
			at := v.End
			if marker.Type == "stop" {
				at = v.Start
			}
			if at == nil {
				end.known = false
			} else {
				end.time = at.Reduce().String()
			}
			if !end.known {
				unknown[context] = true
			}
			ends = append(ends, end)
		}
	}
	type key struct {
		context relationContext
		time    string
	}
	groups := make(map[key][]performanceTieEnd)
	var order []key
	for _, e := range ends {
		k := key{context: e.context, time: e.time}
		if unknown[e.context] {
			k.time = ""
		}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], e)
	}
	for _, k := range order {
		group := groups[k]
		r := PerformanceTie{Reading: formResolved()}
		var starts, stops []VisitMarker
		unavailable := unknown[k.context]
		for _, e := range group {
			r.Candidates = append(r.Candidates, e.marker)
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
