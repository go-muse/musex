package musicxml

import (
	"github.com/go-muse/musex/score"

	gomusicxml "github.com/go-muse/musicxml"
)

// PitchStatus describes one independent reading and its source evidence.
type PitchStatus struct {
	Resolution score.StructureResolution
	Reason     string
	Related    []score.StructureID
}

// PitchSelection identifies a declaration or the candidates preventing a selection.
type PitchSelection struct {
	Node       score.StructureID
	Candidates []score.StructureID
	Status     PitchStatus
}

// AccidentalNotation retains a displayed accidental independently of pitch alteration.
type AccidentalNotation struct {
	Node                                        score.StructureID
	Value                                       string
	Cautionary, Editorial, Parentheses, Bracket *string
	SMuFL                                       *string
	EffectiveCautionary, EffectiveEditorial     *bool
	Defaults                                    PitchStatus
}

// KeyDeclaration connects a source key to the shared signature normalizer and optional projection.
type KeyDeclaration struct {
	Node         score.StructureID
	Number       *uint64
	Scope        score.StructureScope
	ScopeReading PitchStatus
	Point        *score.StructurePoint
	Source       gomusicxml.Key
	Signature    *KeySignature
	Projection   *KeyID
	Reading      PitchStatus
}

// ClefValues retains local clef fields without inventing a default line or octave.
type ClefValues struct {
	Sign               string
	Line, OctaveChange *int64
}

// ClefDeclaration retains a source clef and its independently readable scope and values.
type ClefDeclaration struct {
	Node                score.StructureID
	Number              *uint64
	Scope               score.StructureScope
	ScopeReading        PitchStatus
	Point               *score.StructurePoint
	Values              ClefValues
	Additional          *string
	EffectiveAdditional *bool
	Reading             PitchStatus
}

// TransposeDouble retains doubling notation without creating another note.
type TransposeDouble struct {
	Above          *string
	EffectiveAbove *bool
	Reading        PitchStatus
}

// TransposeValues retains the written-to-sounding interval and optional doubling.
type TransposeValues struct {
	Diatonic, OctaveChange *int64
	Chromatic              float64
	Double                 *TransposeDouble
}

// TransposeDeclaration retains an interval and whether the existing projection can apply it.
type TransposeDeclaration struct {
	Node          score.StructureID
	Number        *uint64
	Scope         score.StructureScope
	ScopeReading  PitchStatus
	Point         *score.StructurePoint
	Values        TransposeValues
	Applicability PitchStatus
}

// ForPartDeclaration describes a potential extracted part rather than a source staff.
type ForPartDeclaration struct {
	Node, Part              score.StructureID
	Number                  *uint64
	Point                   *score.StructurePoint
	ClefNode, TransposeNode score.StructureID
	Clef                    *ClefValues
	Transpose               TransposeValues
	TargetReading           PitchStatus
}

// PartPitchMode distinguishes requested projection, actual mode, and interval blockers.
type PartPitchMode struct {
	Part               score.StructureID
	Requested, Applied PitchMode
	Projection         bool
	Applicability      PitchStatus
	Blockers           []score.StructureID
}

// OctaveShiftMarker retains one display marker without changing an authored pitch.
type OctaveShiftMarker struct {
	Node, Direction                score.StructureID
	Type                           string
	Number, Size                   *uint64
	EffectiveNumber, EffectiveSize *uint64
	NumberReading, SizeReading     PitchStatus
	Octaves                        *uint64
}

// OctaveShiftSpan pairs supported marker streams without asserting note applicability.
type OctaveShiftSpan struct {
	Key, Part, Staff         score.StructureID
	Number                   uint64
	Markers                  []score.StructureID
	Start, Stop              score.StructureID
	Continues                []score.StructureID
	Endpoints, Applicability PitchStatus
}

// VirtualInstrumentData retains optional library and patch names.
type VirtualInstrumentData struct{ Library, Name *string }

// InstrumentTimbre retains partial source timbre declarations without merging them.
type InstrumentTimbre struct {
	Sound    *string
	Solo     bool
	Ensemble *string
	Virtual  *VirtualInstrumentData
}

// ScoreInstrumentData identifies one authored instrument definition in its source part.
type ScoreInstrumentData struct {
	Node, Part   score.StructureID
	ID, Name     string
	Abbreviation *string
	Timbre       InstrumentTimbre
}

// NoteInstrumentReference retains one note reference and the structural resolver result.
type NoteInstrumentReference struct {
	Node, Note, Relation score.StructureID
	ID                   string
	Targets              []score.StructureID
	Address              PitchStatus
}

// MIDIInstrumentData retains MusicXML numbers and optional raw MIDI fields.
type MIDIInstrumentData struct {
	Channel, Bank, Program, Unpitched *uint64
	Name                              *string
	Volume, Pan, Elevation            *float64
}

// MIDIDeviceData describes a source device declaration without contacting a device.
type MIDIDeviceData struct {
	Name string
	Port *uint64
}

// InstrumentStateKind identifies a local instrument declaration payload.
type InstrumentStateKind string

const (
	InstrumentStateChange InstrumentStateKind = "instrument-change"
	InstrumentStateMIDI   InstrumentStateKind = "midi-instrument"
	InstrumentStateDevice InstrumentStateKind = "midi-device"
)

// InstrumentState retains one initial assignment or later partial instrument change.
type InstrumentState struct {
	Node, Part, Owner, Relation score.StructureID
	Kind                        InstrumentStateKind
	Initial                     bool
	InstrumentID                *string
	Targets                     []score.StructureID
	Address                     PitchStatus
	Point                       *score.StructurePoint
	TimeOnly                    *string
	Change                      *InstrumentTimbre
	MIDI                        *MIDIInstrumentData
	Device                      *MIDIDeviceData
}

// InstrumentContext lists addressed history and evidence that cannot be placed or resolved.
type InstrumentContext struct {
	Instrument                         score.StructureID
	Declarations, Unplaced, Unresolved []score.StructureID
	Composition                        PitchStatus
}

// TuningPitch retains one authored open pitch with optional alteration.
type TuningPitch struct {
	Step   string
	Alter  *float64
	Octave int64
}

// StaffTuningData retains one tuning declaration whose line is numbered bottom to top.
type StaffTuningData struct {
	Node  score.StructureID
	Line  uint64
	Pitch TuningPitch
}

// StaffDetailsData retains one staff declaration without composing a physical tuning.
type StaffDetailsData struct {
	Node                                   score.StructureID
	Number                                 *uint64
	Scope                                  score.StructureScope
	ScopeReading                           PitchStatus
	Point                                  *score.StructurePoint
	StaffType, ShowFrets                   *string
	StaffLines, Capo                       *uint64
	EffectiveStaffType, EffectiveShowFrets *string
	Defaults                               PitchStatus
	Tunings                                []StaffTuningData
}

// AccordData retains a scordatura pitch with an optional string address.
type AccordData struct {
	Node   score.StructureID
	String *uint64
	Pitch  TuningPitch
}

// ScordaturaData retains a local retuning marker and its authored accords.
type ScordaturaData struct {
	Node, Direction score.StructureID
	Accords         []AccordData
}

// FingeringData retains fingering text and flags on its own note or frame-note.
type FingeringData struct {
	Node, Owner                               score.StructureID
	Text                                      string
	Substitution, Alternate                   *string
	EffectiveSubstitution, EffectiveAlternate *bool
	Defaults                                  PitchStatus
}

// BarreData retains a spatial edge of a frame barre, not a temporal note relation.
type BarreData struct {
	Node score.StructureID
	Type string
}

// FrameNoteData retains one explicitly authored string position in a frame.
type FrameNoteData struct {
	Node         score.StructureID
	String, Fret uint64
	Fingering    *FingeringData
	Barre        *BarreData
}

// FrameData retains a diagram without synthesizing absent strings or pitches.
type FrameData struct {
	Node, Harmony      score.StructureID
	Strings, Frets     uint64
	FirstFret          *uint64
	EffectiveFirstFret *uint64
	Reading            PitchStatus
	Notes              []FrameNoteData
}

// TechnicalPosition retains an independent string or fret on its own source note.
type TechnicalPosition struct {
	Node, Note score.StructureID
	Kind       string // "string" or "fret"
	Value      uint64
}

// HarmonicData retains explicit harmonic kind and pitch roles without acoustic inference.
type HarmonicData struct {
	Node, Note                                                   score.StructureID
	Natural, Artificial, BasePitch, TouchingPitch, SoundingPitch bool
	PrintObject                                                  *string
	KindReading, RoleReading                                     PitchStatus
}

// TuningContext lists local tuning evidence and the limits of its composition.
type TuningContext struct {
	StaffDetails, Scordaturas, Unplaced []score.StructureID
	Composition, LineToString           PitchStatus
}

// PitchContext reads the source context of a staff position or individual note.
type PitchContext struct {
	Part, Staff, Note         score.StructureID
	Point                     *score.StructurePoint
	Location                  PitchStatus
	Clef, Key, Transpose      PitchSelection
	AdditionalClefs, ForParts []score.StructureID
	OctaveShifts              []score.StructureID
	OctaveApplicability       PitchStatus
	Tuning                    TuningContext
}
