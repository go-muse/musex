package musicxml

import (
	"math/big"
	"reflect"
	"slices"

	"github.com/go-muse/musex/score"

	gomusicxml "github.com/go-muse/musicxml"
)

// pitchState owns the profile's immutable occurrence records. Public methods
// detach these records before exposing any pointer or slice to a caller.
type pitchState struct {
	clefs              []ClefDeclaration
	keys               []KeyDeclaration
	transposes         []TransposeDeclaration
	forParts           []ForPartDeclaration
	pitchModes         []PartPitchMode
	octaveShifts       []OctaveShiftMarker
	octaveSpans        []OctaveShiftSpan
	scoreInstruments   []ScoreInstrumentData
	noteInstruments    []NoteInstrumentReference
	instrumentStates   []InstrumentState
	staffDetails       []StaffDetailsData
	scordaturas        []ScordaturaData
	frames             []FrameData
	technicalPositions []TechnicalPosition
	fingerings         []FingeringData
	harmonics          []HarmonicData
}

func (p pitchState) values() []any {
	return []any{p.clefs, p.keys, p.transposes, p.forParts, p.pitchModes, p.octaveShifts, p.octaveSpans, p.scoreInstruments, p.noteInstruments, p.instrumentStates, p.staffDetails, p.scordaturas, p.frames, p.technicalPositions, p.fingerings, p.harmonics}
}
func pitchResolved() PitchStatus { return PitchStatus{Resolution: score.ResolutionResolved} }
func pitchStatus(res score.StructureResolution, reason string, ids ...score.StructureID) PitchStatus {
	var related []score.StructureID
	for _, id := range ids {
		if id != 0 && !slices.Contains(related, id) {
			related = append(related, id)
		}
	}
	return PitchStatus{Resolution: res, Reason: reason, Related: related}
}
func (b *notationBuilder) pitchProblem(e *sourceElement, s PitchStatus) {
	if s.Resolution != score.ResolutionResolved && s.Resolution != score.ResolutionMissing {
		b.problem(e, s.Reason, s.Related...)
	}
}
func (b *notationBuilder) pitchScope(e *sourceElement, common bool) (score.StructureScope, PitchStatus) {
	s := score.StructureScope{Part: e.part.id, Staff: e.staff.Target}
	if e.staff.Origin == score.OriginUnavailable || (!common && s.Staff == 0) {
		return s, pitchStatus(score.ResolutionUnavailable, "staff-unavailable", e.id)
	}
	return s, pitchResolved()
}
func fieldInt(e *sourceElement, name string) *int64 {
	v := scalar(e.field(name))
	if v.IsValid() && v.Kind() == reflect.Int64 {
		return new(v.Int())
	}
	return nil
}
func pitchDefaultBool(raw *string) *bool {
	v, ok := effectiveBool(raw)
	if !ok {
		return nil
	}
	return new(v)
}
func pitchDefaults(id score.StructureID, valid bool) PitchStatus {
	if valid {
		return pitchResolved()
	}
	return pitchStatus(score.ResolutionUnavailable, "pitch-default-unavailable", id)
}
func clefValues(e *sourceElement) ClefValues {
	return ClefValues{Sign: valueText(e.field("Sign")), Line: fieldInt(e, "Line"), OctaveChange: fieldInt(e, "ClefOctaveChange")}
}
func transposeValues(e *sourceElement) TransposeValues {
	v := TransposeValues{Diatonic: fieldInt(e, "Diatonic"), OctaveChange: fieldInt(e, "OctaveChange")}
	if c := e.child("chromatic"); c != nil {
		if f := rawFloat(c); f != nil {
			v.Chromatic = *f
		}
	}
	if c := e.child("double"); c != nil {
		raw := fieldText(c, "Above")
		eff := pitchDefaultBool(raw)
		v.Double = &TransposeDouble{Above: raw, EffectiveAbove: eff, Reading: pitchDefaults(c.id, eff != nil)}
	}
	return v
}
func transposeApplicability(e *sourceElement, v TransposeValues) PitchStatus {
	f, err := e.child("chromatic").exactNumber("#text")
	c, ok := exactFractionInteger(f, err)
	if !ok {
		return pitchStatus(score.ResolutionUnavailable, "transpose-chromatic-unavailable", e.id)
	}
	if v.Diatonic == nil && new(big.Int).Mod(c, big.NewInt(12)).Sign() != 0 {
		return pitchStatus(score.ResolutionUnavailable, "transpose-diatonic-unavailable", e.id)
	}
	raw, _ := as[gomusicxml.Transpose](e.value)
	if raw != nil && transpositionOf(raw, e.exact) == nil {
		return pitchStatus(score.ResolutionUnavailable, "transpose-spelling-unavailable", e.id)
	}
	return pitchResolved()
}
func (b *notationBuilder) interpreted(e *sourceElement, yes bool) {
	if i, ok := b.contextIndex[e.id]; ok {
		b.data.Context[i].Interpreted = yes
	}
}
func (b *notationBuilder) buildPitchNotation(im *importer, res *Result) {
	b.pitchReferences = make(map[score.StructureID]StructureReference, len(b.state.references))
	for _, r := range b.state.references {
		b.pitchReferences[r.Node] = r
	}
	b.pitchRelations = make(map[score.StructureID]score.StructureRelation, len(b.data.Relations))
	for _, r := range b.data.Relations {
		b.pitchRelations[r.ID] = r
	}
	projections := make(map[score.StructureID]int)
	for _, p := range b.state.parts {
		projections[p.Node] = p.PartIndex
	}
	keyOrdinals := make(map[*notationPart]map[int]int)
	projectionKeys := make(map[KeyID]KeyChange)
	for _, p := range res.Parts {
		for _, k := range p.Keys {
			projectionKeys[k.ID()] = k
		}
	}
	for _, e := range b.elements {
		if e.part == nil || e.id == 0 {
			continue
		}
		switch e.name {
		case "accidental":
			if e.parent == nil || e.parent.name != "note" {
				continue
			}
			a := AccidentalNotation{Node: e.id, Value: valueText(e.value), Cautionary: fieldText(e, "Cautionary"), Editorial: fieldText(e, "Editorial"), Parentheses: fieldText(e, "Parentheses"), Bracket: fieldText(e, "Bracket"), SMuFL: fieldText(e, "SMuFL")}
			a.EffectiveCautionary = pitchDefaultBool(a.Cautionary)
			a.EffectiveEditorial = pitchDefaultBool(a.Editorial)
			a.Defaults = pitchDefaults(e.id, a.EffectiveCautionary != nil && a.EffectiveEditorial != nil)
			b.state.notes[b.state.noteIndex[e.parent.id]].Accidental = &a
			b.pitchProblem(e, a.Defaults)
		case "clef":
			if e.parent == nil || e.parent.name != "attributes" {
				continue
			}
			scope, reading := b.pitchScope(e, false)
			v := ClefDeclaration{Node: e.id, Number: fieldUint(e, "Number"), Scope: scope, ScopeReading: reading, Point: copyPoint(e.point), Values: clefValues(e), Additional: fieldText(e, "Additional"), Reading: pitchResolved()}
			v.EffectiveAdditional = pitchDefaultBool(v.Additional)
			if v.EffectiveAdditional == nil {
				b.pitchProblem(e, pitchDefaults(e.id, false))
			}
			if v.EffectiveAdditional == nil || !slices.Contains([]string{"G", "F", "C", "percussion", "TAB", "jianpu", "none"}, v.Values.Sign) {
				v.Reading = pitchStatus(score.ResolutionUnavailable, "clef-reading-unavailable", e.id)
			}
			b.state.clefs = append(b.state.clefs, v)
			b.pitchProblem(e, reading)
			b.pitchProblem(e, v.Reading)
			b.interpreted(e, v.Reading.Resolution == score.ResolutionResolved)
		case "transpose":
			if e.parent == nil || e.parent.name != "attributes" {
				continue
			}
			scope, reading := b.pitchScope(e, true)
			v := TransposeDeclaration{Node: e.id, Number: fieldUint(e, "Number"), Scope: scope, ScopeReading: reading, Point: copyPoint(e.point), Values: transposeValues(e)}
			v.Applicability = transposeApplicability(e, v.Values)
			b.state.transposes = append(b.state.transposes, v)
			b.pitchProblem(e, reading)
			b.pitchProblem(e, v.Applicability)
			b.interpreted(e, v.Applicability.Resolution == score.ResolutionResolved)
		case "double":
			b.pitchProblem(e, transposeValues(e.parent).Double.Reading)
		case "key":
			if e.parent == nil || e.parent.name != "attributes" {
				continue
			}
			scope, reading := b.pitchScope(e, true)
			raw, _ := as[gomusicxml.Key](e.value)
			v := KeyDeclaration{Node: e.id, Number: fieldUint(e, "Number"), Scope: scope, ScopeReading: reading, Point: copyPoint(e.point), Source: notationCopy(*raw)}
			ord := keyOrdinals[e.part]
			if ord == nil {
				ord = make(map[int]int)
				keyOrdinals[e.part] = ord
			}
			ord[e.measure]++
			var sig KeySignature
			var known, projected bool
			if pi, ok := projections[e.part.id]; ok {
				id := KeyID{Part: pi + 1, Measure: e.measure, Ordinal: ord[e.measure]}
				if k, ok := projectionKeys[id]; ok {
					v.Projection = new(id)
					v.Source = k.Source()
					sig, known = k.Signature()
					projected = true
				}
			}
			if !projected {
				sig, known = keySignatureOf(raw, e.exact)
			}
			if known {
				v.Signature = new(sig)
				v.Reading = pitchResolved()
			} else {
				v.Reading = pitchStatus(score.ResolutionUnavailable, "key-reading-unavailable", e.id)
			}
			b.state.keys = append(b.state.keys, v)
			b.pitchProblem(e, reading)
			b.pitchProblem(e, v.Reading)
			b.interpreted(e, known)
		case "for-part":
			v := ForPartDeclaration{Node: e.id, Part: e.part.id, Number: fieldUint(e, "Number"), Point: copyPoint(e.point), TargetReading: pitchResolved()}
			if v.Number != nil && *v.Number == 0 {
				v.TargetReading = pitchStatus(score.ResolutionUnavailable, "for-part-target-unavailable", e.id)
			}
			if c := e.child("part-clef"); c != nil {
				v.ClefNode = c.id
				v.Clef = new(clefValues(c))
			}
			if c := e.child("part-transpose"); c != nil {
				v.TransposeNode = c.id
				v.Transpose = transposeValues(c)
			}
			b.state.forParts = append(b.state.forParts, v)
			b.pitchProblem(e, v.TargetReading)
		case "octave-shift":
			b.buildOctaveMarker(e)
		case "score-instrument":
			b.state.scoreInstruments = append(b.state.scoreInstruments, ScoreInstrumentData{Node: e.id, Part: e.part.id, ID: valueText(e.field("ID")), Name: valueText(e.field("InstrumentName")), Abbreviation: fieldText(e, "InstrumentAbbreviation"), Timbre: instrumentTimbre(e)})
		case "instrument":
			if e.parent != nil && e.parent.name == "note" {
				rel, targets, address := b.instrumentAddress(e)
				b.state.noteInstruments = append(b.state.noteInstruments, NoteInstrumentReference{Node: e.id, Note: e.parent.id, Relation: rel, ID: valueText(e.field("ID")), Targets: targets, Address: address})
			}
		case "instrument-change", "midi-instrument", "midi-device":
			b.buildInstrumentState(e)
		case "staff-details":
			b.buildStaffDetails(e)
		case "scordatura":
			b.buildScordatura(e)
		case "frame":
			b.buildFrame(e)
		case "string", "fret":
			if e.parent != nil && e.parent.name == "technical" {
				if owner := ancestor(e, "note"); owner != nil {
					b.state.technicalPositions = append(b.state.technicalPositions, TechnicalPosition{Node: e.id, Note: owner.id, Kind: e.name, Value: pitchUint(e)})
				}
			}
		case "fingering":
			if e.parent != nil && e.parent.name == "technical" {
				if owner := ancestor(e, "note"); owner != nil {
					b.state.fingerings = append(b.state.fingerings, b.buildFingering(e, owner.id))
				}
			}
		case "harmonic":
			b.buildHarmonic(e)
		}
	}
	blockers := make(map[score.StructureID][]score.StructureID)
	for _, tr := range b.state.transposes {
		if tr.Applicability.Resolution != score.ResolutionResolved {
			blockers[tr.Scope.Part] = append(blockers[tr.Scope.Part], tr.Node)
		}
	}
	for _, in := range b.partsInOrder() {
		p := b.parts[in.scorePart.ID]
		v := PartPitchMode{Part: p.id, Requested: im.cfg.pitchMode, Applicability: pitchResolved()}
		if pi, ok := projections[p.id]; ok {
			v.Projection = true
			v.Applied = res.Parts[pi].PitchMode
		}
		v.Blockers = blockers[p.id]
		if len(v.Blockers) > 0 {
			v.Applicability = pitchStatus(score.ResolutionUnavailable, "transpose-part-unavailable", v.Blockers...)
		}
		b.state.pitchModes = append(b.state.pitchModes, v)
	}
	b.buildOctaveSpans()
}
