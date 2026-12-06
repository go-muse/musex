package musicxml

import (
	"slices"

	"github.com/go-muse/musex/duration"
)

// Report is an immutable ordered list of report entries: the content of the
// document that the import did not transfer, and the content that it
// converted. A nil Report and the zero Report are empty.
//
// The entries come in the order of the document: the header entries first,
// then the parts in the order of the part-list; in a part, its part-level
// entries, then the measures in order, and in a measure, its elements in the
// order of the document.
//
// Every method accepts a nil receiver as an empty report. Methods that return
// entries return new slices in report order, including new Components slices;
// changing them does not change the report. An empty list is nil. Only the
// import makes a filled report.
type Report struct {
	entries []Entry
}

// Len returns the number of entries; 0 for an empty report.
func (r *Report) Len() int {
	if r == nil {
		return 0
	}
	return len(r.entries)
}

// Entries returns all entries.
func (r *Report) Entries() []Entry {
	return r.filter(func(Entry) bool { return true })
}

// ByKind returns the entries of kind k.
func (r *Report) ByKind(k EntryKind) []Entry {
	return r.filter(func(e Entry) bool { return e.Kind == k })
}

// ByElement returns the entries of element e.
func (r *Report) ByElement(e Element) []Entry {
	return r.filter(func(x Entry) bool { return x.Element == e })
}

// ByConversion returns the conversion entries with conversion c. It returns
// nil for the zero c.
func (r *Report) ByConversion(c Conversion) []Entry {
	if c == 0 {
		return nil
	}
	return r.filter(func(e Entry) bool { return e.Kind == EntryConversion && e.Conversion == c })
}

// ByPart returns the entries of the file part with the 1-based ordinal n:
// the entries at the part and measure levels whose PartOrdinal is n.
func (r *Report) ByPart(n int) []Entry {
	return r.filter(func(e Entry) bool {
		return (e.Place.Level == LevelPart || e.Place.Level == LevelMeasure) && e.Place.PartOrdinal == n
	})
}

// Header returns the entries at the header level.
func (r *Report) Header() []Entry {
	return r.filter(func(e Entry) bool { return e.Place.Level == LevelHeader })
}

// ByReason returns the loss entries with reason reason. For the zero reason it
// returns the losses without a reason.
func (r *Report) ByReason(reason Reason) []Entry {
	return r.filter(func(e Entry) bool { return e.Kind == EntryLoss && e.Reason == reason })
}

// Totals returns one ElementTotal per element, in the order of the first
// entry of the element; its Count is the sum of the Count of the entries of
// the element.
func (r *Report) Totals() []ElementTotal {
	if r.Len() == 0 {
		return nil
	}
	var out []ElementTotal
	index := make(map[Element]int)
	for _, e := range r.entries {
		i, ok := index[e.Element]
		if !ok {
			i = len(out)
			index[e.Element] = i
			out = append(out, ElementTotal{Element: e.Element})
		}
		out[i].Count += e.Count
	}
	return out
}

// Total returns the sum of the Count of the entries of element e; 0 when there
// are none.
func (r *Report) Total(e Element) int {
	if r == nil {
		return 0
	}
	total := 0
	for _, x := range r.entries {
		if x.Element == e {
			total += x.Count
		}
	}
	return total
}

// Equal reports whether r and other have the same entries in the same order
// by Entry.Equal. A nil and an empty report are equal.
func (r *Report) Equal(other *Report) bool {
	if r.Len() != other.Len() {
		return false
	}
	if r.Len() == 0 {
		return true
	}
	return slices.EqualFunc(r.entries, other.entries, Entry.Equal)
}

// filter returns new copies of the entries that keep accepts, or nil.
func (r *Report) filter(keep func(Entry) bool) []Entry {
	if r == nil {
		return nil
	}
	var out []Entry
	for _, e := range r.entries {
		if keep(e) {
			e.Components = slices.Clone(e.Components)
			out = append(out, e)
		}
	}
	return out
}

// EntryKind is the kind of a report entry. The zero value is invalid.
type EntryKind uint8

// Entry kinds.
const (
	// EntryLoss is content of the document that is not transferred.
	EntryLoss EntryKind = iota + 1
	// EntryConversion is content that is transferred in another form.
	EntryConversion
)

// IsValid reports whether k is one of the named entry kinds.
func (k EntryKind) IsValid() bool {
	return k == EntryLoss || k == EntryConversion
}

// String returns "loss" or "conversion", or "EntryKind(invalid)" for any
// other value.
func (k EntryKind) String() string {
	switch k {
	case EntryLoss:
		return "loss"
	case EntryConversion:
		return "conversion"
	default:
		return "EntryKind(invalid)"
	}
}

// Entry is one report entry. Copying an Entry copies its fields; the copies
// share the Components slice.
type Entry struct {
	// Kind is the kind of the entry.
	Kind EntryKind
	// Element is the element of the parsed document.
	Element Element
	// Components names the attributes, own character data, and child elements that
	// are not transferred, in the order of the document; losses only. It is
	// empty when the element is not transferred at all.
	Components []Component
	// Conversion names the conversion; conversions only.
	Conversion Conversion
	// Reason is the reason of the loss; losses only, zero when there is none.
	Reason Reason
	// Count is the number of occurrences that the entry stands for, at least
	// 1.
	Count int
	// HarmonyOrdinal is the 1-based harmony occurrence within the measure,
	// or zero for an entry unrelated to a harmony mark.
	HarmonyOrdinal int
	// KeyOrdinal is the 1-based key occurrence within the measure, or zero
	// when the entry is unrelated to a key change.
	KeyOrdinal int
	// Place is the address of the entry.
	Place Place
	// Comment is free text for people; programs do not rely on it.
	Comment string
}

// Equal reports whether e and other have equal fields: all fields by ==, and
// Components element by element, with a nil and an empty slice equal.
func (e Entry) Equal(other Entry) bool {
	return e.Kind == other.Kind &&
		e.Element == other.Element &&
		slices.Equal(e.Components, other.Components) &&
		e.Conversion == other.Conversion &&
		e.Reason == other.Reason &&
		e.Count == other.Count &&
		e.HarmonyOrdinal == other.HarmonyOrdinal &&
		e.KeyOrdinal == other.KeyOrdinal &&
		e.Place == other.Place &&
		e.Comment == other.Comment
}

// Element names an element of the parsed document by its parent and its name,
// such as direction-type/dynamics or note/lyric. The header and the musical
// data of a measure have the parents ParentScore and ParentMeasure, which do
// not depend on the kind of the document. An element outside the list of
// MusicXML elements has the name of its parent element in the document.
// Elements are comparable with ==, which matches Equal.
type Element struct {
	// Parent is the level of the element list, or the parent element.
	Parent string
	// Name is the name of the element.
	Name string
}

// The parents of the header and the measure levels, which do not depend on
// the kind of the document.
const (
	// ParentScore is the parent of the elements of the score header, such as
	// score/work and score/credit.
	ParentScore = "score"
	// ParentMeasure is the parent of the musical data of a measure, such as
	// measure/harmony and measure/sound.
	ParentMeasure = "measure"
)

// String returns Parent + "/" + Name.
func (e Element) String() string {
	return e.Parent + "/" + e.Name
}

// Equal reports whether e == other.
func (e Element) Equal(other Element) bool {
	return e == other
}

// Component is an attribute, child element, or the own character data of an element. Components are
// comparable with ==, which matches Equal.
type Component struct {
	// Name is the name of the attribute or child element. Attribute names
	// with a namespace have their prefix, such as xml:lang.
	Name string
	// Attribute reports whether the component is an attribute.
	Attribute bool
	// Text identifies the element's own untransferred character data.
	Text bool
}

// String returns "#text" for character data, "@" + Name for an attribute,
// and Name for a child element. Text takes precedence in manually mixed DTOs.
func (c Component) String() string {
	if c.Text {
		return "#text"
	}
	if c.Attribute {
		return "@" + c.Name
	}
	return c.Name
}

// Equal reports whether c == other.
func (c Component) Equal(other Component) bool {
	return c == other
}

// Conversion names a conversion: content transferred in another form than in
// the document. The zero value means none. Later versions may add values at
// the end of the list; programs must handle values that they do not know.
type Conversion uint8

// Conversions, in the order of the list of conversions.
const (
	// ConversionMeterMoved is a time signature in the middle of a measure,
	// which applies from the next measure: it is moved to the barline.
	ConversionMeterMoved Conversion = iota + 1
	// ConversionLongBar is a bar longer than its time signature.
	ConversionLongBar
	// ConversionIncompleteBar is a bar whose events end before its end; the
	// rest of the bar is empty.
	ConversionIncompleteBar
	// ConversionVoiceNotGiven is a part whose notes without a voice value form
	// layers, which become voices of the part.
	ConversionVoiceNotGiven
	// ConversionGapRest is a gap in a voice that becomes a rest of the exact
	// value without a written value.
	ConversionGapRest
	// ConversionWrittenMismatch is a note whose type, dots and time
	// modification disagree with its duration: the event has the exact value
	// without a written value.
	ConversionWrittenMismatch
	// ConversionTremoloValue is a note of a double tremolo: the event has the
	// exact value without a written value.
	ConversionTremoloValue
	// ConversionMicrotoneCents is a fractional alter value that becomes a
	// whole alteration and a cent offset.
	ConversionMicrotoneCents
	// ConversionChordDuration is a chord note whose duration differs from the
	// duration of the first note of the chord, which the chord has.
	ConversionChordDuration
	// ConversionMeasureRest is a measure rest that is not the only event of
	// its voice in the measure: it becomes an ordinary rest.
	ConversionMeasureRest
	// ConversionHiddenNote is a note that is not printed, imported as a
	// sounding note.
	ConversionHiddenNote
	// ConversionHiddenRest is a rest that is not printed, imported as an
	// ordinary rest.
	ConversionHiddenRest
	// ConversionFermataShape is a fermata of another shape than normal: the
	// event or the barline gets a normal fermata sign.
	ConversionFermataShape
	// ConversionTempoMovedToStart is an element of a tempo indication whose
	// position is before the common start: its tempo change is at position 0.
	ConversionTempoMovedToStart
	// ConversionHarmonyBeforeBar reports a harmony mark before its measure.
	ConversionHarmonyBeforeBar
	// ConversionHarmonyAtOrAfterBar reports a harmony mark at or beyond its
	// measure end.
	ConversionHarmonyAtOrAfterBar
)

// IsValid reports whether c is one of the named conversions.
func (c Conversion) IsValid() bool {
	return c >= ConversionMeterMoved && c <= ConversionHarmonyAtOrAfterBar
}

// String returns the name of the conversion, such as "gap-to-rest";
// "Conversion(none)" for zero and "Conversion(invalid)" for any other value.
func (c Conversion) String() string {
	switch c {
	case 0:
		return "Conversion(none)"
	case ConversionMeterMoved:
		return "meter-moved-to-barline"
	case ConversionLongBar:
		return "bar-longer-than-meter"
	case ConversionIncompleteBar:
		return "incomplete-bar"
	case ConversionVoiceNotGiven:
		return "voice-not-given"
	case ConversionGapRest:
		return "gap-to-rest"
	case ConversionWrittenMismatch:
		return "written-duration-mismatch"
	case ConversionTremoloValue:
		return "tremolo-duration-unwritten"
	case ConversionMicrotoneCents:
		return "microtone-to-cents"
	case ConversionChordDuration:
		return "chord-note-duration-replaced"
	case ConversionMeasureRest:
		return "measure-rest-to-rest"
	case ConversionHiddenNote:
		return "hidden-note"
	case ConversionHiddenRest:
		return "hidden-rest"
	case ConversionFermataShape:
		return "fermata-shape-to-normal"
	case ConversionTempoMovedToStart:
		return "tempo-moved-to-start"
	case ConversionHarmonyBeforeBar:
		return "harmony-before-bar"
	case ConversionHarmonyAtOrAfterBar:
		return "harmony-at-or-after-bar"
	default:
		return "Conversion(invalid)"
	}
}

// Reason is the reason of a loss. The zero value means none: the musex
// packages do not keep such content. Later versions may add values at the end
// of the list; programs must handle values that they do not know.
type Reason uint8

// Reasons, in the order of the list of reasons.
const (
	// ReasonNotYetImported is content that the musex packages keep but the
	// import does not transfer yet, such as metric modulations: later
	// versions may transfer it.
	ReasonNotYetImported Reason = iota + 1
	// ReasonTranspositionNotApplied is a transpose of a part that stays as
	// written although sounding pitches were asked for: a transposition of the
	// part is not applicable.
	ReasonTranspositionNotApplied
	// ReasonNoMeasures is a score-part without a part with measures.
	ReasonNoMeasures
	// ReasonConventionalPitch is a note of slash notation, whose pitch is
	// conventional.
	ReasonConventionalPitch
	// ReasonNoChordFirstNote is a chord note whose first note did not become
	// an event or is a rest.
	ReasonNoChordFirstNote
	// ReasonNowhereToMove is content that the musex packages keep but that
	// has no place in the part: a time signature in the middle of the last
	// measure, a fermata at the left barline of the first measure or at a
	// middle barline, an arpeggio of a single note, a multiple rest that no
	// voice collects.
	ReasonNowhereToMove
	// ReasonNoFreeEqualNote is a tie start whose next event has no free note
	// with the same written pitch.
	ReasonNoFreeEqualNote
	// ReasonNoNextNote is a tie start followed by a rest, empty time or the
	// end of the part, or a grace note without a main note at its position.
	ReasonNoNextNote
	// ReasonTieWithoutStart is a tie stop at a note that no carried-over tie
	// holds.
	ReasonTieWithoutStart
	// ReasonNoWrittenDuration is a grace note without a type.
	ReasonNoWrittenDuration
	// ReasonZeroTempo is a sound with tempo 0, or a metronome that would be
	// exact but has a per-minute value of 0: the document gives no tempo.
	ReasonZeroTempo
	// ReasonOtherTempoSamePosition is a sound or an exact metronome of a tempo
	// indication that differs from the tempo change at its position.
	ReasonOtherTempoSamePosition
	// ReasonNoInitialTempo is a sound with a tempo or an exact metronome of a
	// document without a common tempo map: the initial tempo is known neither
	// from the document nor from WithInitialTempo.
	ReasonNoInitialTempo
)

// IsValid reports whether r is one of the named reasons.
func (r Reason) IsValid() bool {
	return r >= ReasonNotYetImported && r <= ReasonNoInitialTempo
}

// String returns the name of the reason, such as "not-yet-imported";
// "Reason(none)" for zero and "Reason(invalid)" for any other value.
func (r Reason) String() string {
	switch r {
	case 0:
		return "Reason(none)"
	case ReasonNotYetImported:
		return "not-yet-imported"
	case ReasonTranspositionNotApplied:
		return "transposition-not-applied"
	case ReasonNoMeasures:
		return "part-without-measures"
	case ReasonConventionalPitch:
		return "conventional-pitch"
	case ReasonNoChordFirstNote:
		return "chord-without-first-note"
	case ReasonNowhereToMove:
		return "nowhere-to-move"
	case ReasonNoFreeEqualNote:
		return "no-free-equal-note"
	case ReasonNoNextNote:
		return "no-next-note"
	case ReasonTieWithoutStart:
		return "tie-without-start"
	case ReasonNoWrittenDuration:
		return "no-written-duration"
	case ReasonZeroTempo:
		return "zero-tempo"
	case ReasonOtherTempoSamePosition:
		return "other-tempo-same-position"
	case ReasonNoInitialTempo:
		return "no-initial-tempo"
	default:
		return "Reason(invalid)"
	}
}

// Level is the level of a place. The zero value means no place.
type Level uint8

// Levels.
const (
	// LevelHeader is the header of the document.
	LevelHeader Level = iota + 1
	// LevelPart is a part of the file.
	LevelPart
	// LevelMeasure is a measure of a part of the file.
	LevelMeasure
)

// IsValid reports whether l is one of the named levels.
func (l Level) IsValid() bool {
	return l >= LevelHeader && l <= LevelMeasure
}

// String returns "header", "part" or "measure"; "Level(none)" for zero and
// "Level(invalid)" for any other value.
func (l Level) String() string {
	switch l {
	case 0:
		return "Level(none)"
	case LevelHeader:
		return "header"
	case LevelPart:
		return "part"
	case LevelMeasure:
		return "measure"
	default:
		return "Level(invalid)"
	}
}

// Place is the address of an entry or a refusal. Fields that do not belong to
// the level are zero; programs read the fields by Level:
//
//   - 0: nothing, no place (refusals only);
//   - LevelHeader: only Level;
//   - LevelPart: PartID and PartOrdinal;
//   - LevelMeasure: PartID, PartOrdinal, MeasureOrdinal, MeasureNumber, Bar
//     and Offset; Voice when HasVoice; Staff when the element has a staff
//     number.
//
// Places are comparable with ==, which matches Equal.
type Place struct {
	// Level is the level of the place.
	Level Level
	// PartID is the id of the file part; part and measure levels.
	PartID string
	// PartOrdinal is the 1-based ordinal of the file part; part and measure
	// levels.
	PartOrdinal int
	// MeasureOrdinal is the 1-based ordinal of the measure in its file part;
	// measure level.
	MeasureOrdinal int
	// MeasureNumber is the number attribute of the measure; measure level.
	MeasureNumber string
	// Bar is the bar of the track, 0 for a pickup; measure level. It is -1
	// when it is not known yet, which only refusals allow: the bar of a
	// measure depends on the lengths of the measures of all parts.
	Bar int
	// Offset is the position in the bar; measure level. It is unset when it
	// is not known, as for an unplaced harmony mark or a refusal.
	Offset duration.Position
	// Voice is the voice value of the file as it is; measure level, when
	// HasVoice.
	Voice string
	// HasVoice reports whether the element has a voice value.
	HasVoice bool
	// Staff is the staff number, at least 1; measure level, 0 when the element
	// has none.
	Staff int
}

// IsSet reports whether p names a place: whether its Level is valid.
func (p Place) IsSet() bool {
	return p.Level.IsValid()
}

// Equal reports whether p == other.
func (p Place) Equal(other Place) bool {
	return p == other
}

// ElementTotal is the sum of the occurrence counts of one element.
type ElementTotal struct {
	// Element is the element.
	Element Element
	// Count is the sum of the Count of its entries.
	Count int
}
