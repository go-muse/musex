package musicxml

import (
	"errors"
	"strconv"
	"strings"
)

// Refusal kinds. Every refusal of an import operation is an *Error whose Kind
// is exactly one of them. The kinds are pairwise distinct, and none wraps
// another.
var (
	// ErrNotImplemented reported that the import was not implemented. The
	// import operations no longer return it; it stays for compatibility.
	ErrNotImplemented = errors.New("format/musicxml: import is not implemented")
	// ErrNoDocument reports a missing input: a nil document or reader, or an
	// empty path.
	ErrNoDocument = errors.New("format/musicxml: no document")
	// ErrNotRead reports a document that could not be read: an error of the
	// file system or of go-muse/musicxml, which the refusal holds as its
	// Cause.
	ErrNotRead = errors.New("format/musicxml: document not read")
	// ErrUnsupportedKind reports an unknown document implementation.
	ErrUnsupportedKind = errors.New("format/musicxml: unsupported document kind")
	// ErrInconsistent reports a document whose content that the import reads
	// contradicts itself: the references of the parts, the divisions, the
	// durations or the positions.
	ErrInconsistent = errors.New("format/musicxml: inconsistent document")
	// ErrNoMeter reports a part without a time signature, neither in the file
	// nor in the fallback setting, or a time signature that is not read as a
	// meter.
	ErrNoMeter = errors.New("format/musicxml: time signature not defined")
	// ErrVoiceOverlap reports events of one voice that overlap in time.
	ErrVoiceOverlap = errors.New("format/musicxml: events of a voice overlap")
	// ErrNoInstrument reports a part for which no instrument was obtained: the
	// instrument rule returned an error, which the refusal holds as its Cause,
	// or no instrument.
	ErrNoInstrument = errors.New("format/musicxml: instrument not obtained")
	// ErrNoteNotAdmitted reports a note that the settings of the instrument of
	// its part do not admit.
	ErrNoteNotAdmitted = errors.New("format/musicxml: note not admitted by the instrument settings")
	// ErrOutOfRange reports a value of the document outside the range that
	// musex represents.
	ErrOutOfRange = errors.New("format/musicxml: value out of range")
	// ErrRejected reports content that a musex package rejected; the refusal
	// holds the error of that package as its Cause.
	ErrRejected = errors.New("format/musicxml: rejected by a musex package")
	// ErrInvalidSetting reports an invalid import setting, which the refusal
	// names in its Setting field.
	ErrInvalidSetting = errors.New("format/musicxml: invalid setting")
)

// refusedText is the text of a refusal without a kind.
const refusedText = "format/musicxml: import refused"

// Error is a refusal of an import. Import operations return it as a pointer,
// a new value on every call; the caller may change its fields without
// affecting other calls. A program may also build its own Error values.
//
// Kind is read with errors.AsType[*Error] and its Kind field, which names the
// refusal unambiguously; errors.Is also finds the kind and the cause.
type Error struct {
	Input   *Input
	Field   *InputField
	Reason  string
	Limit   string
	Related []InputAddress
	// Kind is the kind of the refusal: exactly one of the twelve Err values.
	Kind error
	// Place is the address of the refusal: the zero Place when the kind names
	// no place.
	Place Place
	// Setting names the invalid setting of an ErrInvalidSetting refusal; it is
	// zero otherwise.
	Setting Setting
	// Cause is the original error, nil when there is none.
	Cause error
}

// Error returns the text of the kind, then the place, the setting and the
// cause when they are present. A refusal without a kind starts with
// "format/musicxml: import refused". The text of a refusal with neither a
// place, a setting nor a cause is exactly the text of its kind. The format of
// the details is not part of the contract, except that the text of a place at
// the measure level contains "bar <N>" when its Bar is at least 0, including
// the pickup bar 0, and no "bar" when its Bar is -1. A nil Error returns "".
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	var b strings.Builder
	if e.Kind == nil {
		b.WriteString(refusedText)
	} else {
		b.WriteString(e.Kind.Error())
	}
	if e.Place != (Place{}) {
		b.WriteString(" at ")
		writePlace(&b, e.Place)
	}
	if e.Setting != 0 {
		b.WriteString(" (setting ")
		b.WriteString(e.Setting.String())
		b.WriteString(")")
	}
	if e.Cause != nil {
		b.WriteString(": ")
		b.WriteString(e.Cause.Error())
	}
	return b.String()
}

// Unwrap returns the kind and the cause, without nil elements: a refusal with
// only a cause returns just the cause, and a refusal with neither returns nil.
// A nil Error returns nil.
func (e *Error) Unwrap() []error {
	if e == nil {
		return nil
	}
	var out []error
	if e.Kind != nil {
		out = append(out, e.Kind)
	}
	if e.Cause != nil {
		out = append(out, e.Cause)
	}
	return out
}

// writePlace writes a readable description of a place to b.
func writePlace(b *strings.Builder, p Place) {
	b.WriteString(p.Level.String())
	if p.PartID != "" || p.PartOrdinal != 0 {
		b.WriteString(" part ")
		b.WriteString(strconv.Quote(p.PartID))
		b.WriteString(" #")
		b.WriteString(strconv.Itoa(p.PartOrdinal))
	}
	if p.MeasureOrdinal != 0 || p.MeasureNumber != "" {
		b.WriteString(" measure ")
		b.WriteString(strconv.Quote(p.MeasureNumber))
		b.WriteString(" #")
		b.WriteString(strconv.Itoa(p.MeasureOrdinal))
	}
	if p.Level == LevelMeasure && p.Bar >= 0 {
		b.WriteString(" bar ")
		b.WriteString(strconv.Itoa(p.Bar))
	}
	if p.Offset.IsSet() {
		b.WriteString(" offset ")
		b.WriteString(p.Offset.String())
	}
	if p.HasVoice {
		b.WriteString(" voice ")
		b.WriteString(strconv.Quote(p.Voice))
	}
	if p.Staff != 0 {
		b.WriteString(" staff ")
		b.WriteString(strconv.Itoa(p.Staff))
	}
}
