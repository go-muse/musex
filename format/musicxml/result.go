package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

// Result is a complete import result. It is a new value that belongs to the
// caller. Copying a Result copies its fields; the copies share the Parts slice
// and the pointers.
type Result struct {
	// Input preserves the received source independently of musical interpretation.
	Input *Input
	// Notation preserves source structure independently of the executable score.
	Notation *Notation
	// Parts holds one part per imported part of the file, in the order of the
	// part-list.
	Parts []Part
	// TempoMap is the common tempo map of the parts; it is unset when there is
	// none.
	TempoMap tempomap.Map
	// Score holds all parts with the common tempo map; it is nil when TempoMap
	// is unset.
	Score *score.Score
	// Report is the report of untransferred and converted content; it is
	// non-nil after a successful import.
	Report *Report
}

// Tracks returns a new slice of the tracks of r.Parts, in the order of Parts.
// It returns nil for a nil result and for a result without parts.
func (r *Result) Tracks() []*track.Track {
	if r == nil || len(r.Parts) == 0 {
		return nil
	}
	out := make([]*track.Track, len(r.Parts))
	for i, p := range r.Parts {
		out[i] = p.Track
	}
	return out
}

// Equal reports whether r and other hold equal parts by Part.Equal, equal
// tempo maps, equal scores, equal reports, and equal source notation. Two nil results are equal; a nil
// and a non-nil result are not.
func (r *Result) Equal(other *Result) bool {
	if r == nil || other == nil {
		return r == nil && other == nil
	}
	return r.Input.Equal(other.Input) && slices.EqualFunc(r.Parts, other.Parts, Part.Equal) &&
		r.TempoMap.Equal(other.TempoMap) &&
		r.Score.Equal(other.Score) &&
		r.Report.Equal(other.Report) && r.Notation.Equal(other.Notation)
}

// Part is one imported part with the information about its source. Copying a
// Part copies its fields; the copies share the track and the Voices,
// Measures, Harmonies, and Keys slices.
type Part struct {
	// Track is the imported part.
	Track *track.Track
	// File describes the part of the file.
	File FilePart
	// PitchMode is the applied pitch mode.
	PitchMode PitchMode
	// Voices holds one entry per voice of Track, in the order of
	// Track.Voices.
	Voices []VoiceSource
	// Measures holds one entry per bar of Track, in bar order.
	Measures []MeasureSource
	// Harmonies holds every authored harmony mark in source measure and
	// occurrence order.
	Harmonies []HarmonyMark
	// Keys holds every written key change in source measure and occurrence
	// order, including changes whose signature is unavailable.
	Keys []KeyChange

	frames      map[track.Occurrence]bool
	pitchSystem *system.System
}

// Voice returns the entry of Voices with the voice key v and true, or the
// empty entry and false when there is none.
func (p Part) Voice(v track.VoiceID) (VoiceSource, bool) {
	for _, s := range p.Voices {
		if s.Voice == v {
			return s, true
		}
	}
	return VoiceSource{}, false
}

// Measure returns the entry of Measures with the bar number bar and true, or
// the empty entry and false when there is none.
func (p Part) Measure(bar int) (MeasureSource, bool) {
	for _, s := range p.Measures {
		if s.Bar == bar {
			return s, true
		}
	}
	return MeasureSource{}, false
}

// Equal reports whether p and other are equal: their tracks by Track.Equal,
// which compares instrument instances by identity; their file parts and pitch
// modes by ==; their Voices element by element by Kind, Value and Layer,
// without the voice keys, which differ between imports; and their Measures
// element by element by ==. Harmony marks and keys compare by
// HarmonyMark.Equal and KeyChange.Equal, respectively.
// A nil and an empty slice are equal.
func (p Part) Equal(other Part) bool {
	return p.Track.Equal(other.Track) &&
		p.File == other.File &&
		p.PitchMode == other.PitchMode &&
		slices.EqualFunc(p.Voices, other.Voices, func(a, b VoiceSource) bool {
			return a.Kind == b.Kind && a.Value == b.Value && a.Layer == b.Layer
		}) &&
		slices.Equal(p.Measures, other.Measures) &&
		slices.EqualFunc(p.Harmonies, other.Harmonies, HarmonyMark.Equal) &&
		slices.EqualFunc(p.Keys, other.Keys, KeyChange.Equal)
}

// VoiceKind tells where a voice of a part comes from. The zero value is
// invalid.
type VoiceKind uint8

// Voice kinds.
const (
	// VoiceFromFile is a voice value of the file.
	VoiceFromFile VoiceKind = iota + 1
	// VoiceUnlabeled is a layer of notes without a voice value.
	VoiceUnlabeled
	// VoiceUnmatched is the only, empty voice of a part without notes and
	// rests.
	VoiceUnmatched
)

// IsValid reports whether k is one of the named voice kinds.
func (k VoiceKind) IsValid() bool {
	return k >= VoiceFromFile && k <= VoiceUnmatched
}

// String returns "from-file", "unlabeled" or "unmatched", or
// "VoiceKind(invalid)" for any other value.
func (k VoiceKind) String() string {
	switch k {
	case VoiceFromFile:
		return "from-file"
	case VoiceUnlabeled:
		return "unlabeled"
	case VoiceUnmatched:
		return "unmatched"
	default:
		return "VoiceKind(invalid)"
	}
}

// VoiceSource relates a voice of a part to the file.
type VoiceSource struct {
	// Voice is the key of the voice in the track of the part.
	Voice track.VoiceID
	// Kind tells where the voice comes from.
	Kind VoiceKind
	// Value is the voice value of the file; VoiceFromFile only, "" otherwise.
	Value string
	// Layer is the 1-based ordinal of the layer; VoiceUnlabeled only, 0
	// otherwise.
	Layer int
}

// MeasureSource relates a bar of a part to a measure of the file.
type MeasureSource struct {
	// Bar is the bar of the track: 0 for a pickup, then 1, 2 and so on.
	Bar int
	// Ordinal is the 1-based place of the measure in its file part.
	Ordinal int
	// Number is the number attribute of the measure.
	Number string
}
