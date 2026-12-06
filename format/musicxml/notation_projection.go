package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

func (b *notationBuilder) projections(im *importer, res *Result) {
	resultIndex := 0
	for _, state := range im.parts {
		p := b.parts[state.id]
		if !state.in.hasPart {
			continue
		}
		part := res.Parts[resultIndex]
		for layer := 1; layer <= state.layers; layer++ {
			p.layers[layer] = b.node(score.StructureVoice, p.id, 0)
		}
		for _, assigned := range state.sourceVoices {
			e := p.notes[assigned.source]
			if e == nil || directText(e, "voice") != nil {
				continue
			}
			id := p.layers[assigned.voice.layer]
			if assigned.voice.layer == 0 {
				id = p.voices[assigned.voice.value]
			}
			if id != 0 {
				e.voice = score.StructureBinding{Target: id, Origin: score.OriginDerived, Rule: "musicxml.voice.p17", Evidence: []score.StructureID{e.id}}
				if head := b.chordHeads[e.id]; head != 0 {
					e.voice.Evidence = append(e.voice.Evidence, head)
				}
				b.occurrence(e)
				b.updateScopeChildren(e, e)
			}
		}
		b.state.parts = append(b.state.parts, PartProjection{Node: p.id, PartIndex: resultIndex})
		for _, vs := range part.Voices {
			id := p.voices[vs.Value]
			if vs.Kind == VoiceUnlabeled {
				id = p.layers[vs.Layer]
				if id == 0 {
					id = b.node(score.StructureVoice, p.id, 0)
					p.layers[vs.Layer] = id
				}
			}
			if vs.Kind != VoiceUnmatched && id != 0 {
				b.state.voices = append(b.state.voices, VoiceProjection{Node: id, PartIndex: resultIndex, Voice: vs.Voice})
			}
		}
		for place, count := range state.notationPlaces {
			b.state.places[notationPlace{resultIndex, place}] = count
		}
		for _, proj := range state.sourceProjections {
			e := p.notes[proj.source]
			if e == nil {
				continue
			}
			b.state.projections = append(b.state.projections, EventProjection{Node: e.id, PartIndex: resultIndex, Place: proj.place, NoteIndex: proj.slot})
			if directText(e, "voice") == nil {
				id := p.layers[proj.voice.layer]
				if proj.voice.layer == 0 {
					id = p.voices[proj.voice.value]
				}
				if id != 0 {
					e.voice = score.StructureBinding{Target: id, Origin: score.OriginDerived, Rule: "musicxml.voice.p17", Evidence: []score.StructureID{e.id}}
					for _, address := range proj.evidence {
						if witness := p.notes[address]; witness != nil && witness.id != e.id {
							if !slices.Contains(e.voice.Evidence, witness.id) {
								e.voice.Evidence = append(e.voice.Evidence, witness.id)
							}
						}
					}
					b.occurrence(e)
					b.updateScopeChildren(e, e)
				}
			}
		}
		resultIndex++
	}
}
func (b *notationBuilder) updateScopeChildren(e, owner *sourceElement) {
	for _, c := range e.children {
		if directText(c, "voice") == nil {
			c.voice = parentBinding(owner.voice, owner.id)
			if c.id != 0 {
				b.occurrence(c)
			}
			if i, ok := b.contextIndex[c.id]; ok {
				b.data.Context[i].Scope.Voice = c.voice.Target
			}
		}
		b.updateScopeChildren(c, owner)
	}
}
