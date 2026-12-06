package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

type beamContext struct {
	part, voice score.StructureID
	cue, grace  bool
	level       uint64
}

func (b *notationBuilder) beamContext(m BeamMarker) beamContext {
	e := b.byNode[m.Note]
	note := b.state.notes[b.state.noteIndex[m.Note]]
	return beamContext{e.part.id, e.voice.Target, note.Cue, note.Grace, m.EffectiveNumber}
}
func (b *notationBuilder) rhythmBeams() {
	contexts := make(map[beamContext][]BeamMarker)
	var keys []beamContext
	var unknown []BeamMarker
	for _, m := range b.state.beamMarkers {
		k := b.beamContext(m)
		if k.voice == 0 || k.level == 0 || b.absolutePoint(b.byNode[m.Note].point) == nil {
			unknown = append(unknown, m)
			b.beamCandidate(k, []BeamMarker{m}, "", rhythmStatus(score.ResolutionUnavailable, "beam-context-unavailable", m.Node))
			continue
		}
		if _, ok := contexts[k]; !ok {
			keys = append(keys, k)
		}
		contexts[k] = append(contexts[k], m)
	}
	for _, k := range keys {
		ms := contexts[k]
		slices.SortStableFunc(ms, func(a, z BeamMarker) int {
			ap, zp := b.absolutePoint(b.byNode[a.Note].point), b.absolutePoint(b.byNode[z.Note].point)
			if c := ap.Compare(*zp); c != 0 {
				return c
			}
			return b.sourceOrder(a.Node, z.Node)
		})
		b.beamChains(k, ms)
	}
	for i := range b.state.beams {
		g := &b.state.beams[i]
		if g.Reading.Resolution != score.ResolutionResolved || g.Hook != "" {
			continue
		}
		a, z := b.absolutePoint(b.byNode[g.Start].point), b.absolutePoint(b.byNode[g.Stop].point)
		var blockers []score.StructureID
		for _, m := range unknown {
			k := b.beamContext(m)
			if k.part != g.Part || k.cue != g.Cue || k.grace != g.Grace || (k.level != 0 && k.level != g.Level) || (k.voice != 0 && k.voice != g.Voice) {
				continue
			}
			p := b.absolutePoint(b.byNode[m.Note].point)
			if p != nil && (p.Less(*a) || p.Greater(*z)) {
				continue
			}
			blockers = append(blockers, m.Node)
		}
		if len(blockers) > 0 {
			g.Reading = rhythmStatus(score.ResolutionUnavailable, "beam-context-unavailable", blockers...)
			g.Start = 0
			g.Stop = 0
			g.Members = nil
		}
	}
	slices.SortStableFunc(b.state.beams, func(a, z BeamGroup) int { return b.sourceOrder(a.Key, z.Key) })
}
func (b *notationBuilder) beamCandidate(k beamContext, ms []BeamMarker, hook string, status RhythmStatus) {
	if len(ms) == 0 {
		return
	}
	g := BeamGroup{Part: k.part, Voice: k.voice, Cue: k.cue, Grace: k.grace, Level: k.level, Hook: hook, Reading: status}
	for _, m := range ms {
		g.Markers = append(g.Markers, m.Node)
	}
	slices.SortFunc(g.Markers, b.sourceOrder)
	g.Key = g.Markers[0]
	if status.Resolution == score.ResolutionResolved {
		if hook != "" {
			g.Members = []score.StructureID{ms[0].Note}
		} else {
			seen := make(map[score.StructureID]bool, len(ms))
			for _, m := range ms {
				if !seen[m.Note] {
					seen[m.Note] = true
					g.Members = append(g.Members, m.Note)
				}
			}
			if len(g.Members) < 2 {
				g.Members = nil
				g.Reading = rhythmStatus(score.ResolutionAmbiguous, "beam-chain-ambiguous", g.Markers...)
			} else {
				g.Start = g.Members[0]
				g.Stop = g.Members[len(g.Members)-1]
			}
		}
	}
	if g.Reading.Resolution != score.ResolutionResolved && len(g.Reading.Related) == 0 {
		g.Reading.Related = slices.Clone(g.Markers)
	}
	b.state.beams = append(b.state.beams, g)
}
func beamHook(value string) bool { return value == "forward hook" || value == "backward hook" }
func (b *notationBuilder) beamChains(k beamContext, ms []BeamMarker) {
	var open []BeamMarker
	var problem RhythmStatus
	begun := false
	flush := func(complete bool) {
		if len(open) == 0 {
			return
		}
		status := problem
		if status.Resolution == 0 {
			if complete {
				status = rhythmResolved()
			} else {
				status = rhythmStatus(score.ResolutionMissing, "beam-end-missing")
			}
		}
		b.beamCandidate(k, open, "", status)
		open = nil
		problem = RhythmStatus{}
		begun = false
	}
	for i := 0; i < len(ms); {
		end := i + 1
		for end < len(ms) && ms[end].Note == ms[i].Note {
			end++
		}
		batch := ms[i:end]
		duplicate := len(batch) > 1
		if duplicate {
			if slices.ContainsFunc(batch, func(m BeamMarker) bool { return m.Value == "begin" }) {
				begun = true
			}
			open = append(open, batch...)
			problem = rhythmStatus(score.ResolutionAmbiguous, "beam-chain-ambiguous")
			if slices.ContainsFunc(batch, func(m BeamMarker) bool { return m.Value == "end" }) {
				flush(false)
			}
			i = end
			continue
		}
		m := batch[0]
		if beamHook(m.Value) {
			if problem.Resolution == 0 {
				flush(false)
			}
			b.beamCandidate(k, batch, m.Value, rhythmResolved())
			i = end
			continue
		}
		if problem.Resolution != 0 {
			if m.Value == "begin" {
				if begun {
					problem = rhythmStatus(score.ResolutionAmbiguous, "beam-chain-ambiguous")
				}
				begun = true
			}
			open = append(open, m)
			if m.Value == "end" {
				flush(false)
			}
			i = end
			continue
		}
		switch m.Value {
		case "begin":
			begun = true
			if len(open) > 0 {
				problem = rhythmStatus(score.ResolutionAmbiguous, "beam-chain-ambiguous")
			}
			open = append(open, m)
		case "continue", "end":
			if len(open) == 0 {
				b.beamCandidate(k, batch, "", rhythmStatus(score.ResolutionMissing, "beam-end-missing", m.Node))
			} else {
				open = append(open, m)
				if m.Value == "end" {
					flush(true)
				}
			}
		default:
			open = append(open, m)
			problem = rhythmStatus(score.ResolutionUnavailable, "beam-value-unavailable")
		}
		i = end
	}
	flush(false)
}
