package musicxml

import "github.com/go-muse/musex/score"

// NoteRelationStatus describes one independent property of a source relation.
// A nonresolved property retains its reason and source-ordered evidence.
type NoteRelationStatus struct {
	Resolution score.StructureResolution
	Reason     string
	Related    []score.StructureID
}

// NoteRelationKind distinguishes performance ties from notation spans.
type NoteRelationKind string

const (
	NoteRelationTie       NoteRelationKind = "tie"
	NoteRelationTied      NoteRelationKind = "tied"
	NoteRelationSlur      NoteRelationKind = "slur"
	NoteRelationGlissando NoteRelationKind = "glissando"
	NoteRelationSlide     NoteRelationKind = "slide"
)

// SlideSound retains authored playback hints and independent MusicXML defaults.
// Effective values do not assert a computed performance trajectory.
type SlideSound struct {
	Accelerate                                            *string
	Beats, FirstBeat, LastBeat                            *float64
	EffectiveAccelerate                                   string
	EffectiveBeats, EffectiveFirstBeat, EffectiveLastBeat float64
}

// NoteRelationMarker is one source occurrence owned by its exact source note.
// Optional pointers retain presence, including explicit defaults and empty text.
type NoteRelationMarker struct {
	Node, Note                  score.StructureID
	Kind                        NoteRelationKind
	Type                        string
	Number, EffectiveNumber     *uint64
	TimeOnly                    *string
	LineType, EffectiveLineType *string
	Text                        *string
	Slide                       *SlideSound
}

// NoteRelationForm distinguishes paired, local, let-ring, and unresolved records.
type NoteRelationForm string

const (
	NoteRelationSpan       NoteRelationForm = "span"
	NoteRelationLocal      NoteRelationForm = "local"
	NoteRelationLetRing    NoteRelationForm = "let-ring"
	NoteRelationUnresolved NoteRelationForm = "unresolved"
)

// NoteRelation retains explicit markers with independent endpoint, connection,
// and membership readings. Start, Stop, and Continues address markers, not notes.
// DeclaredMembers never promises all internal notes of a phrase.
type NoteRelation struct {
	Key, Part             score.StructureID
	Kind                  NoteRelationKind
	Form                  NoteRelationForm
	Markers               []score.StructureID
	Start, Stop           score.StructureID
	Continues             []score.StructureID
	Endpoints, Connection NoteRelationStatus
	TimeOnly              *string
	DeclaredMembers       []score.StructureID
	Membership            NoteRelationStatus
}

// FermataNotation retains a shape and orientation on one note or barline.
// It does not specify a duration or spread its owner's scope to other staves.
type FermataNotation struct {
	Node, Owner                   score.StructureID
	Shape                         string
	Type                          *string
	EffectiveShape, EffectiveType string
}

// ArpeggiationKind distinguishes a roll from a non-arpeggiate bracket.
type ArpeggiationKind string

const (
	ArpeggiationArpeggiate    ArpeggiationKind = "arpeggiate"
	ArpeggiationNonArpeggiate ArpeggiationKind = "non-arpeggiate"
)

// ArpeggiationMarker retains a single explicit sign and its local defaults.
type ArpeggiationMarker struct {
	Node, Note                                    score.StructureID
	Kind                                          ArpeggiationKind
	Number, EffectiveNumber                       *uint64
	Type, Direction, Unbroken, EffectiveDirection *string
}

// ArpeggiationGroup contains all explicitly marked notes at one known time,
// number, kind, and part. Top and Bottom address markers, not source notes.
// Membership does not infer unmarked internal chord notes.
type ArpeggiationGroup struct {
	Key, Part                score.StructureID
	Kind                     ArpeggiationKind
	Number                   *uint64
	Markers, DeclaredMembers []score.StructureID
	Grouping                 NoteRelationStatus
	Top, Bottom              score.StructureID
	Endpoints, Membership    NoteRelationStatus
}

// GraceNotation retains one grace declaration and its independently recovered
// following main note. Percentages and real-time divisions are not seconds.
type GraceNotation struct {
	Node, Note                                      score.StructureID
	Slash                                           *string
	StealTimePrevious, StealTimeFollowing, MakeTime *float64
	Divisions                                       *float64
	DivisionsNode                                   score.StructureID
	Main                                            score.StructureID
	Candidates                                      []score.StructureID
	Attachment                                      NoteRelationStatus
	Basis                                           string
}
