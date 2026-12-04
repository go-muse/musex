package musicxml

import (
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/tempo"
)

// Option is one import setting, made by one of the With functions. The zero
// Option sets nothing and is not a refusal. Whether Option values compare
// with == is not part of the contract.
//
// The With functions do not check their values: the import checks them and
// refuses an invalid value with ErrInvalidSetting, so "a setting is not given"
// and "a setting is given an unset value" stay distinct. When a setting is
// given more than once, the last one applies. An import checks its options
// in argument order and refuses the first invalid one, even when a valid
// value of the same setting follows.
type Option struct {
	setting     Setting
	pitchMode   PitchMode
	microtones  MicrotoneMode
	instruments InstrumentRule
	tempo       tempo.Tempo
	meter       meter.Meter
	report      *bool
}

// WithReport controls whether a successful import returns report entries.
// The default is true. When false, the result still has a non-nil, empty
// Report. The option does not change import validation or transferred data.
func WithReport(enabled bool) Option {
	return Option{report: new(enabled)}
}

// WithPitchMode selects sounding or written pitches for transposing
// instruments. Without it, pitches are imported as they sound
// (PitchSounding): every pitch that goes to a part is recalculated by the
// transposition in effect. With PitchWritten, pitches are as in the document.
// A part with a transpose that is not applicable stays as written; its
// Part.PitchMode is PitchWritten. The mode is one for the whole document.
func WithPitchMode(m PitchMode) Option {
	return Option{setting: SettingPitchMode, pitchMode: m}
}

// WithMicrotones selects how a fractional alter value is imported: as a cent
// offset or as a fractional alteration. Without it, it is imported as a cent
// offset (MicrotonesCents).
func WithMicrotones(m MicrotoneMode) Option {
	return Option{setting: SettingMicrotones, microtones: m}
}

// WithInstruments sets the rule that returns the instrument instance of each
// part of the file. Without it, every part gets a new instrument instance.
func WithInstruments(rule InstrumentRule) Option {
	return Option{setting: SettingInstruments, instruments: rule}
}

// WithInitialTempo sets the initial tempo for a document without a tempo
// change at position 0. A tempo of the document at position 0 takes
// precedence. Without the option and such a tempo, the result has no tempo
// map and no score.
func WithInitialTempo(t tempo.Tempo) Option {
	return Option{setting: SettingInitialTempo, tempo: t}
}

// WithFallbackMeter sets the time signature to use when the file has none.
// Without it, there is no such time signature, and a file without one is
// refused with ErrNoMeter.
func WithFallbackMeter(m meter.Meter) Option {
	return Option{setting: SettingFallbackMeter, meter: m}
}

// PitchMode selects sounding or written pitches. The zero value is invalid.
type PitchMode uint8

// Pitch modes.
const (
	// PitchSounding imports the sounding pitches of transposing instruments.
	// It is the default.
	PitchSounding PitchMode = iota + 1
	// PitchWritten imports the pitches as they are written.
	PitchWritten
)

// IsValid reports whether m is one of the named pitch modes.
func (m PitchMode) IsValid() bool {
	return m == PitchSounding || m == PitchWritten
}

// String returns "sounding" or "written", or "PitchMode(invalid)" for any
// other value.
func (m PitchMode) String() string {
	switch m {
	case PitchSounding:
		return "sounding"
	case PitchWritten:
		return "written"
	default:
		return "PitchMode(invalid)"
	}
}

// MicrotoneMode selects how a fractional alter value is imported. The zero
// value is invalid.
type MicrotoneMode uint8

// Microtone modes.
const (
	// MicrotonesCents imports a fractional alter value as a cent offset. It
	// is the default.
	MicrotonesCents MicrotoneMode = iota + 1
	// MicrotonesAlteration imports a fractional alter value as a fractional
	// alteration.
	MicrotonesAlteration
)

// IsValid reports whether m is one of the named microtone modes.
func (m MicrotoneMode) IsValid() bool {
	return m == MicrotonesCents || m == MicrotonesAlteration
}

// String returns "cents" or "alteration", or "MicrotoneMode(invalid)" for any
// other value.
func (m MicrotoneMode) String() string {
	switch m {
	case MicrotonesCents:
		return "cents"
	case MicrotonesAlteration:
		return "alteration"
	default:
		return "MicrotoneMode(invalid)"
	}
}

// FilePart describes a part of the file: a score-part of the part-list.
type FilePart struct {
	// ID is the id attribute of the score-part.
	ID string
	// Name is the text of the part-name.
	Name string
	// Abbreviation is the text of the part-abbreviation; "" when it is absent
	// or empty.
	Abbreviation string
	// Ordinal is the 1-based place of the score-part in the part-list.
	Ordinal int
}

// InstrumentRule returns the instrument instance of a file part. The import
// gives the instance to the track of that part, so instances that the rule
// shares are shared by the tracks. An error of the rule, or a nil instrument,
// refuses the import with ErrNoInstrument. The import calls the rule in its
// own goroutine, at most once per part that has a part element, in the order
// of the part-list, and no more after the rule fails.
type InstrumentRule func(part FilePart) (*instrument.Instrument, error)

// Setting names a setting in a refusal of kind ErrInvalidSetting. The zero
// value means no setting.
type Setting uint8

// Settings.
const (
	// SettingPitchMode is the setting of WithPitchMode.
	SettingPitchMode Setting = iota + 1
	// SettingMicrotones is the setting of WithMicrotones.
	SettingMicrotones
	// SettingInstruments is the setting of WithInstruments.
	SettingInstruments
	// SettingInitialTempo is the setting of WithInitialTempo.
	SettingInitialTempo
	// SettingFallbackMeter is the setting of WithFallbackMeter.
	SettingFallbackMeter
)

// IsValid reports whether s is one of the named settings.
func (s Setting) IsValid() bool {
	return s >= SettingPitchMode && s <= SettingFallbackMeter
}

// String returns "pitch-mode", "microtones", "instruments", "initial-tempo"
// or "fallback-meter"; "Setting(none)" for zero and "Setting(invalid)" for
// any other value.
func (s Setting) String() string {
	switch s {
	case 0:
		return "Setting(none)"
	case SettingPitchMode:
		return "pitch-mode"
	case SettingMicrotones:
		return "microtones"
	case SettingInstruments:
		return "instruments"
	case SettingInitialTempo:
		return "initial-tempo"
	case SettingFallbackMeter:
		return "fallback-meter"
	default:
		return "Setting(invalid)"
	}
}
