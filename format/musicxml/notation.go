package musicxml

import (
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/track"
)

// Notation is an immutable snapshot of the imported source structure.
type Notation struct{ state *notationState }

type SourceStep struct {
	Element string
	Ordinal int
}
type StructureSource struct {
	Node  score.StructureID
	Path  []SourceStep
	XMLID *string
	Voice *string
	Staff *uint64
}

type PartProjection struct {
	Node      score.StructureID
	PartIndex int
}
type VoiceProjection struct {
	Node      score.StructureID
	PartIndex int
	Voice     track.VoiceID
}

type EventProjection struct {
	Node      score.StructureID
	PartIndex int // 0-based index of Result.Parts at import time
	Place     track.Place
	NoteIndex int // -1 for event-level/rest projection; otherwise chord/note slot
}

type StructureLabelRole uint8

const (
	LabelPartName StructureLabelRole = iota + 1
	LabelPartAbbreviation
	LabelPartNameDisplay
	LabelPartAbbreviationDisplay
	LabelGroupName
	LabelGroupAbbreviation
	LabelGroupNameDisplay
	LabelGroupAbbreviationDisplay
	LabelInstrumentName
	LabelInstrumentAbbreviation
	LabelPlayerName
)

type LabelTokenKind uint8

const (
	LabelText LabelTokenKind = iota + 1
	LabelAccidental
)

type LabelToken struct {
	Kind      LabelTokenKind
	Text      string
	SMuFL     *string
	Lang      *string
	Space     *string
	Direction *string
}

type StructureLabel struct {
	Node         score.StructureID
	Owner        score.StructureID
	Role         StructureLabelRole
	Tokens       []LabelToken
	PrintObject  *bool
	PrintContext score.StructureID // 0 for part-list, otherwise StructurePrint
}

type PrintContext struct {
	Node       score.StructureID
	NewSystem  *bool
	NewPage    *bool
	BlankPage  *uint64
	PageNumber *string
}

type StructureDeclaration struct {
	Node   score.StructureID
	Key    string
	Number *string // raw staff selector when present
	Count  *uint64 // staves/instruments only
}

type DirectionContext struct {
	Node      score.StructureID
	Directive *bool
	System    *string
}

type StructureOffset struct {
	Node  score.StructureID
	Value *fraction.Fraction // signed whole-note value; nil only when unrepresentable
	Sound *bool
}

type StaffGroup struct {
	Node                  score.StructureID // StructureGroup, source part-symbol
	TopStaff, BottomStaff *uint64
}

type PartGroupMarker struct {
	Node   score.StructureID
	Group  score.StructureID // 0 when no unique group is established
	Type   string
	Number *string
}

type PartGroupName struct {
	Node score.StructureID // score-part/group or part-link/group-link
	Text string
}

type MeasureNotation struct {
	Node           score.StructureID
	Number         string
	Text           *string
	Implicit       *bool
	NonControlling *bool
	Inferred       bool // missing timewise part-measure; not an authored empty measure
}

type StructureLink struct {
	Node                                   score.StructureID
	Href                                   string
	Name, Type, Role, Title, Show, Actuate *string
	Element                                *string
	Position                               *uint64
}

type StructureBookmark struct {
	Node          score.StructureID
	Name, Element *string
	Position      *uint64
}

type StructureReference struct {
	Node      score.StructureID
	Relation  score.StructureID
	Attribute string // "id" in the 36.10 imported profile
	Value     *string
}

type StructureResource struct {
	Node         score.StructureID
	Source, Type string // image URI and media type, without loading the resource
}

type GroupingFeature struct {
	Type *string
	Text string
}
type StructureGrouping struct {
	Node             score.StructureID
	Type             string
	Number, MemberOf *string
	Features         []GroupingFeature
}

type StructureProblem struct {
	Node    score.StructureID
	Code    string
	Related []score.StructureID
}
