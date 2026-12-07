package musicxml

import (
	"reflect"

	"github.com/go-muse/musex/score"
)

func pitchUint(e *sourceElement) uint64 {
	if e == nil {
		return 0
	}
	v := scalar(e.value)
	if v.IsValid() && v.Kind() == reflect.Struct {
		v = scalar(v.FieldByName("Value"))
	}
	if v.IsValid() && v.Kind() == reflect.Uint64 {
		return v.Uint()
	}
	return 0
}
func tuningPitch(e *sourceElement) TuningPitch {
	var octave int64
	if c := e.child("tuning-octave"); c != nil {
		v := scalar(c.value)
		if v.IsValid() {
			octave = v.Int()
		}
	}
	return TuningPitch{Step: relationString(directText(e, "tuning-step"), ""), Alter: rawFloat(e.child("tuning-alter")), Octave: octave}
}
func (b *notationBuilder) buildStaffDetails(e *sourceElement) {
	scope, scopeReading := b.pitchScope(e, false)
	v := StaffDetailsData{Node: e.id, Number: fieldUint(e, "Number"), Scope: scope, ScopeReading: scopeReading, Point: copyPoint(e.point), StaffType: directText(e, "staff-type"), ShowFrets: fieldText(e, "ShowFrets"), StaffLines: directUint(e, "staff-lines"), Capo: directUint(e, "capo")}
	typ, ok := effectiveString(v.StaffType, "regular", "regular", "ossia", "editorial", "cue", "alternate")
	if ok {
		v.EffectiveStaffType = new(typ)
	}
	frets, ok := effectiveString(v.ShowFrets, "numbers", "numbers", "letters")
	if ok {
		v.EffectiveShowFrets = new(frets)
	}
	v.Defaults = pitchDefaults(e.id, v.EffectiveStaffType != nil && v.EffectiveShowFrets != nil)
	for _, c := range e.children {
		if c.name == "staff-tuning" {
			v.Tunings = append(v.Tunings, StaffTuningData{Node: c.id, Line: pitchUintField(c, "Line"), Pitch: tuningPitch(c)})
		}
	}
	b.state.staffDetails = append(b.state.staffDetails, v)
	b.pitchProblem(e, scopeReading)
	b.pitchProblem(e, v.Defaults)
}
func pitchUintField(e *sourceElement, name string) uint64 {
	if p := fieldUint(e, name); p != nil {
		return *p
	}
	return 0
}
func (b *notationBuilder) buildScordatura(e *sourceElement) {
	v := ScordaturaData{Node: e.id}
	if d := ancestor(e, "direction"); d != nil {
		v.Direction = d.id
	}
	for _, c := range e.children {
		if c.name == "accord" {
			v.Accords = append(v.Accords, AccordData{Node: c.id, String: fieldUint(c, "String"), Pitch: tuningPitch(c)})
		}
	}
	b.state.scordaturas = append(b.state.scordaturas, v)
}
func (b *notationBuilder) buildFingering(e *sourceElement, owner score.StructureID) FingeringData {
	v := FingeringData{Node: e.id, Owner: owner, Text: valueText(e.value), Substitution: fieldText(e, "Substitution"), Alternate: fieldText(e, "Alternate")}
	v.EffectiveSubstitution = pitchDefaultBool(v.Substitution)
	v.EffectiveAlternate = pitchDefaultBool(v.Alternate)
	v.Defaults = pitchDefaults(e.id, v.EffectiveSubstitution != nil && v.EffectiveAlternate != nil)
	b.pitchProblem(e, v.Defaults)
	return v
}
func (b *notationBuilder) buildFrame(e *sourceElement) {
	v := FrameData{Node: e.id, Strings: pitchUint(e.child("frame-strings")), Frets: pitchUint(e.child("frame-frets")), Reading: pitchResolved(), EffectiveFirstFret: new(uint64(1))}
	if h := ancestor(e, "harmony"); h != nil {
		v.Harmony = h.id
	}
	if c := e.child("first-fret"); c != nil {
		v.FirstFret = new(pitchUint(c))
		if *v.FirstFret > 0 {
			v.EffectiveFirstFret = new(*v.FirstFret)
		} else {
			v.EffectiveFirstFret = nil
			v.Reading = pitchStatus(score.ResolutionUnavailable, "frame-first-fret-unavailable", e.id)
		}
	}
	for _, c := range e.children {
		if c.name != "frame-note" {
			continue
		}
		note := FrameNoteData{Node: c.id, String: pitchUint(c.child("string")), Fret: pitchUint(c.child("fret"))}
		if f := c.child("fingering"); f != nil {
			finger := b.buildFingering(f, c.id)
			note.Fingering = new(notationCopy(finger))
			b.state.fingerings = append(b.state.fingerings, finger)
		}
		if bar := c.child("barre"); bar != nil {
			note.Barre = &BarreData{Node: bar.id, Type: valueText(bar.field("Type"))}
		}
		v.Notes = append(v.Notes, note)
	}
	b.state.frames = append(b.state.frames, v)
	b.pitchProblem(e, v.Reading)
}
func harmonicReading(id score.StructureID, name string, flags ...bool) PitchStatus {
	count := 0
	for _, v := range flags {
		if v {
			count++
		}
	}
	if count == 1 {
		return pitchResolved()
	}
	if count == 0 {
		return pitchStatus(score.ResolutionMissing, "harmonic-"+name+"-missing", id)
	}
	return pitchStatus(score.ResolutionAmbiguous, "harmonic-"+name+"-ambiguous", id)
}
func (b *notationBuilder) buildHarmonic(e *sourceElement) {
	owner := ancestor(e, "note")
	if owner == nil {
		return
	}
	v := HarmonicData{Node: e.id, Note: owner.id, Natural: e.child("natural") != nil, Artificial: e.child("artificial") != nil, BasePitch: e.child("base-pitch") != nil, TouchingPitch: e.child("touching-pitch") != nil, SoundingPitch: e.child("sounding-pitch") != nil, PrintObject: fieldText(e, "PrintObject")}
	v.KindReading = harmonicReading(e.id, "kind", v.Natural, v.Artificial)
	v.RoleReading = harmonicReading(e.id, "role", v.BasePitch, v.TouchingPitch, v.SoundingPitch)
	b.state.harmonics = append(b.state.harmonics, v)
	b.pitchProblem(e, v.KindReading)
	b.pitchProblem(e, v.RoleReading)
}
