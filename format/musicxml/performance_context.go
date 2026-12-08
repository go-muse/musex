package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

func (p *Performance) Context(visit uint64) (VisitContext, error) {
	if !p.IsSet() || visit == 0 {
		return VisitContext{}, ErrPerformance
	}
	index, ok := p.state.contexts[visit]
	if !ok {
		return VisitContext{}, ErrPerformance
	}
	part := p.state.data.Parts[index.part]
	v := part.Notes[index.index]
	n := p.state.notation
	out := VisitContext{Composition: formUnavailable("form-context-composition-unavailable")}
	var err error
	out.SourcePitch, err = n.PitchContextForNote(v.Note)
	if err != nil {
		return VisitContext{}, err
	}
	refs, err := n.NoteInstruments(v.Note)
	if err != nil {
		return VisitContext{}, err
	}
	known := len(refs) > 0
	var instruments []score.StructureID
	for _, r := range refs {
		if r.Address.Resolution != score.ResolutionResolved {
			known = false
		}
		if r.Address.Resolution == score.ResolutionResolved {
			instruments = append(instruments, r.Targets...)
		}
	}
	instruments = n.state.pitchIDs(instruments)
	if known && v.Occurrence.Point != nil {
		for _, id := range instruments {
			c, err := n.InstrumentAt(id, *v.Occurrence.Point)
			if err == nil {
				out.SourceInstruments = append(out.SourceInstruments, c)
			}
		}
	}
	data, err := n.state.structure.Data()
	if err != nil {
		return VisitContext{}, err
	}
	pos := n.state.rhythmPosition(v.Occurrence.Point)
	for _, c := range data.Context {
		if c.Scope.Part != part.Part || c.Scope.Voice != 0 && v.Occurrence.Voice.Target != 0 && c.Scope.Voice != v.Occurrence.Voice.Target || c.Scope.Staff != 0 && v.Occurrence.Staff.Target != 0 && c.Scope.Staff != v.Occurrence.Staff.Target {
			continue
		}
		cp := n.state.rhythmPosition(&c.Point)
		if pos != nil && cp != nil && (cp.Less(*pos) || cp.Equal(*pos) && (v.Occurrence.Point.Order == 0 || c.Point.Order <= v.Occurrence.Point.Order)) {
			out.SourceChanges = append(out.SourceChanges, c)
		}
	}
	compatible := func(c ContextVisit) (bool, bool) {
		if c.Scope.Part != part.Part {
			return false, false
		}
		if c.Scope.Voice != 0 && v.Occurrence.Voice.Target != 0 && c.Scope.Voice != v.Occurrence.Voice.Target {
			return false, false
		}
		if c.Scope.Staff != 0 && v.Occurrence.Staff.Target != 0 && c.Scope.Staff != v.Occurrence.Staff.Target {
			return false, false
		}
		proved := c.Address.Resolution == score.ResolutionResolved && (c.Scope.Voice == 0 || v.Occurrence.Voice.Target == c.Scope.Voice) && (c.Scope.Staff == 0 || v.Occurrence.Staff.Target == c.Scope.Staff)
		if c.Kind == "instrument-state" || c.Kind == "instrument-definition" {
			if c.Address.Resolution == score.ResolutionResolved && len(c.Instruments) == 0 {
				return false, false
			}
			intersect := slices.ContainsFunc(c.Instruments, func(id score.StructureID) bool { return slices.Contains(instruments, id) })
			if known && c.Address.Resolution == score.ResolutionResolved && !intersect {
				return false, false
			}
			proved = proved && known && intersect
		}
		return true, proved
	}
	for _, c := range part.Context[:index.prefix] {
		potential, proved := compatible(c)
		if !potential {
			continue
		}
		out.Encountered = append(out.Encountered, c)
		if proved && c.Location.Resolution == score.ResolutionResolved && (c.Condition == nil || c.Condition.Active != nil && *c.Condition.Active) {
			out.Applied = append(out.Applied, c)
		}
		if c.Address.Resolution != score.ResolutionResolved {
			out.Composition.Related = append(out.Composition.Related, c.Address.Related...)
		}
	}
	for _, c := range p.state.unplaced[part.Part] {
		potential, _ := compatible(c)
		if potential {
			out.Unplaced = append(out.Unplaced, c)
			out.Composition.Related = append(out.Composition.Related, c.Node)
			out.Composition.Related = append(out.Composition.Related, c.Address.Related...)
		}
	}
	if !known {
		out.Composition.Related = append(out.Composition.Related, v.Note)
	}
	out.Composition.Related = n.state.pitchIDs(out.Composition.Related)
	return notationCopy(out), nil
}
