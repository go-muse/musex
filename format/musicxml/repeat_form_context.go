package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

func (b *notationBuilder) buildFormContext() {
	for _, e := range b.elements {
		if e.part == nil {
			continue
		}
		kind := declarationKey(e)
		if e.name == "listening" {
			kind = "listening"
		}
		var instruments []score.StructureID
		address := formResolved()
		initial := false
		if e.name == "score-instrument" {
			kind = "instrument-definition"
			initial = true
			instruments = []score.StructureID{e.id}
		}
		for _, state := range b.state.instrumentStates {
			if state.Node == e.id {
				kind = "instrument-state"
				initial = state.Initial
				address = formPitch(state.Address)
				if address.Resolution == score.ResolutionResolved {
					instruments = slices.Clone(state.Targets)
				}
				break
			}
		}
		if kind == "" {
			continue
		}
		scope := score.StructureScope{Part: e.part.id, Voice: e.voice.Target, Staff: e.staff.Target}
		// A standalone carrier has no voice or staff restriction. Unknown bindings
		// inherited from a direction remain unknown rather than becoming global.
		if !initial && (e.voice.Origin == score.OriginUnavailable || e.staff.Origin == score.OriginUnavailable) {
			ids := []score.StructureID{e.id}
			ids = append(ids, e.voice.Evidence...)
			ids = append(ids, e.staff.Evidence...)
			if address.Resolution == score.ResolutionResolved {
				address = formUnavailable("form-context-scope-unavailable", ids...)
			} else {
				address.Related = b.state.pitchIDs(address.Related, ids)
			}
		}
		for _, c := range b.state.clefs {
			if c.Node == e.id && c.ScopeReading.Resolution != score.ResolutionResolved {
				address = formUnavailable("form-context-scope-unavailable", c.ScopeReading.Related...)
			}
		}
		owner := e
		if s := ancestor(e, "sound"); s != nil {
			owner = s
		} else if s := ancestor(e, "listening"); s != nil {
			owner = s
		}
		var f FormData
		for _, part := range b.state.forms {
			if part.Part == e.part.id {
				f = part
				break
			}
		}
		pos := b.formPosition(e, f)
		if owner != e {
			pos = b.formPosition(owner, f)
		}
		value := ContextVisit{Node: e.id, Owner: owner.id, Kind: kind, Scope: scope, Instruments: instruments, Address: address, Location: formResolved()}
		if kind == "sound" {
			value.Tempo = fieldFloat(e, "Tempo")
		}
		if !initial && pos.Boundary == nil {
			value.Location = formUnavailable("form-position-unavailable", e.id)
		}
		b.state.formContexts = append(b.state.formContexts, formContext{Value: value, Position: pos, Initial: initial})
	}
}
