package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

func instrumentTimbre(e *sourceElement) InstrumentTimbre {
	v := InstrumentTimbre{Sound: directText(e, "instrument-sound"), Solo: e.child("solo") != nil, Ensemble: directText(e, "ensemble")}
	if c := e.child("virtual-instrument"); c != nil {
		v.Virtual = &VirtualInstrumentData{Library: directText(c, "virtual-library"), Name: directText(c, "virtual-name")}
	}
	return v
}
func (b *notationBuilder) instrumentAddress(e *sourceElement) (score.StructureID, []score.StructureID, PitchStatus) {
	ref, found := b.pitchReferences[e.id]
	if !found {
		return 0, nil, pitchStatus(score.ResolutionUnavailable, "reference-unavailable", e.id)
	}
	rel := b.pitchRelations[ref.Relation]
	var targets []score.StructureID
	if rel.Resolution == score.ResolutionResolved || rel.Resolution == score.ResolutionAmbiguous {
		for _, id := range rel.Targets {
			target := b.byNode[id]
			if target != nil && target.name == "score-instrument" && target.part == e.part {
				targets = append(targets, id)
			}
		}
		slices.SortFunc(targets, b.sourceOrder)
	}
	if rel.Resolution == score.ResolutionResolved {
		return rel.ID, targets, pitchResolved()
	}
	related := slices.Clone(rel.Targets)
	if rel.Resolution == score.ResolutionMissing || len(related) == 0 {
		related = []score.StructureID{e.id}
	}
	slices.SortFunc(related, b.sourceOrder)
	code := "reference-unavailable"
	if rel.Resolution == score.ResolutionMissing {
		code = "reference-missing"
	}
	if rel.Resolution == score.ResolutionAmbiguous {
		code = "reference-ambiguous"
	}
	return rel.ID, targets, pitchStatus(rel.Resolution, code, related...)
}
func (b *notationBuilder) buildInstrumentState(e *sourceElement) {
	owner := ancestor(e, "sound")
	initial := e.parent != nil && e.parent.name == "score-part"
	if !initial && owner == nil {
		return
	}
	v := InstrumentState{Node: e.id, Part: e.part.id, Initial: initial, InstrumentID: e.attribute("id")}
	if initial {
		v.Owner = e.part.id
	} else {
		v.Owner = owner.id
		v.Point = copyPoint(e.point)
		v.TimeOnly = fieldText(owner, "TimeOnly")
	}
	v.Relation, v.Targets, v.Address = b.instrumentAddress(e)
	switch e.name {
	case "instrument-change":
		v.Kind = InstrumentStateChange
		v.Change = new(instrumentTimbre(e))
	case "midi-device":
		v.Kind = InstrumentStateDevice
		v.Device = &MIDIDeviceData{Name: valueText(e.value), Port: fieldUint(e, "Port")}
	case "midi-instrument":
		v.Kind = InstrumentStateMIDI
		v.MIDI = &MIDIInstrumentData{Channel: directUint(e, "midi-channel"), Bank: directUint(e, "midi-bank"), Program: directUint(e, "midi-program"), Unpitched: directUint(e, "midi-unpitched"), Name: directText(e, "midi-name"), Volume: rawFloat(e.child("volume")), Pan: rawFloat(e.child("pan")), Elevation: rawFloat(e.child("elevation"))}
	}
	b.state.instrumentStates = append(b.state.instrumentStates, v)
	b.pitchProblem(e, v.Address)
}

// InstrumentAt returns the source history without merging partial timbre or
// MIDI assignments into an invented effective instrument.
func (n *Notation) InstrumentAt(instrument score.StructureID, at score.StructurePoint) (InstrumentContext, error) {
	def, err := n.ScoreInstrument(instrument)
	if err != nil {
		return InstrumentContext{}, err
	}
	if err = n.pitchPoint(def.Part, at); err != nil {
		return InstrumentContext{}, err
	}
	pos := n.state.rhythmPosition(&at)
	v := InstrumentContext{Instrument: instrument, Declarations: []score.StructureID{instrument}}
	for _, s := range n.state.instrumentStates {
		if s.Part != def.Part {
			continue
		}
		sp := n.state.rhythmPosition(s.Point)
		if s.Address.Resolution != score.ResolutionResolved {
			if s.Initial || pos == nil || sp == nil || !sp.Greater(*pos) {
				v.Unresolved = append(v.Unresolved, s.Node)
			}
			continue
		}
		if !slices.Contains(s.Targets, instrument) {
			continue
		}
		if s.Initial {
			v.Declarations = append(v.Declarations, s.Node)
		} else if pos == nil || sp == nil {
			v.Unplaced = append(v.Unplaced, s.Node)
		} else if !sp.Greater(*pos) {
			v.Declarations = append(v.Declarations, s.Node)
		}
	}
	v.Composition = pitchStatus(score.ResolutionUnavailable, "instrument-composition-not-supported", n.state.pitchIDs(v.Declarations, v.Unplaced, v.Unresolved)...)
	return v, nil
}
