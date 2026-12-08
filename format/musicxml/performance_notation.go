package musicxml

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

// PerformanceScalar preserves one scalar from the parsed input model, including its kind.
type PerformanceScalar struct {
	Kind     string // text, decimal, integer, unsigned, boolean
	Text     string
	Decimal  float64
	Integer  int64
	Unsigned uint64
	Boolean  bool
}

// SwingDeclaration describes straight playback or a written swing ratio.
type SwingDeclaration struct {
	Form          string // straight, ratio
	First, Second *fraction.Fraction
	Type          string // eighth, 16th; empty when unavailable
	Style         *string
}

// PerformanceValue contains one normalized reading with its explicit musical unit.
type PerformanceValue struct {
	Kind   string // text, token, number, flag, swing
	Text   string
	Number *fraction.Fraction
	Flag   *bool
	Swing  *SwingDeclaration
	Unit   string
}

// PerformanceField keeps a field's raw presence, normalized value and reading independent.
type PerformanceField struct {
	Name       string // @local-attribute-name or #text
	SchemaType string
	Role       string
	Raw        *PerformanceScalar
	Value      *PerformanceValue
	Basis      string // explicit, xsd-default, text-default, unavailable
	Reading    FormStatus
}

// PerformanceAddress identifies confirmed recipients without treating unknown references as global.
type PerformanceAddress struct {
	Scope                score.StructureScope
	Instruments, Players []score.StructureID
	Reading              FormStatus
}

// PerformanceDeclaration describes one source occurrence and its musical parameters.
type PerformanceDeclaration struct {
	Node, Parent, Owner, Note, Part score.StructureID
	Kind, Family                    string
	Fields                          []PerformanceField
	Children                        []score.StructureID
	Address                         PerformanceAddress
	Position                        FormPosition
	Offsets                         []score.StructureID
	Conditions                      []PassCondition
	Existing                        string
	Reading, Effect                 FormStatus
}

// PerformanceLink retains established endpoints and unresolved marker candidates.
type PerformanceLink struct {
	Key, Part                           score.StructureID
	Kind                                string
	Number                              *uint64
	Markers                             []score.StructureID
	Start, Stop                         score.StructureID
	Continues, DeclaredMembers          []score.StructureID
	CandidateKeys                       []score.StructureID
	Endpoints, Continuation, Membership FormStatus
}

// PerformanceNotationData contains a part's declarations and limited marker relations.
type PerformanceNotationData struct {
	Part         score.StructureID
	Roots        []score.StructureID
	Declarations []PerformanceDeclaration
	Links        []PerformanceLink
}

// PlaybackError identifies an invalid query parameter; it unwraps to ErrPlayback.
type PlaybackError struct {
	Field string
	Node  score.StructureID
	Visit uint64
}

// PlaybackSelection optionally selects confirmed voice, staff, instrument and player recipients.
type PlaybackSelection struct {
	Voice, Staff, Instrument, Player score.StructureID
}

// PlaybackQuery selects exactly one source note or measure boundary of a part.
type PlaybackQuery struct {
	Part      score.StructureID
	Note      score.StructureID
	At        *FormBoundary
	Selection PlaybackSelection
	Pass      *uint64
}

// PlaybackEvidence addresses a source field and, in replay mode, its actual visit.
type PlaybackEvidence struct {
	Node        score.StructureID
	Field       string // source field name; empty for whole sign/container
	Step, Visit uint64 // zero in source mode
}

// PlaybackApplication separates scope, reachability and conditional activation.
type PlaybackApplication struct {
	Evidence               PlaybackEvidence
	Address                PerformanceAddress
	Position               FormPosition
	Conditions             []PassEvaluation
	Scope, Reached, Active *bool
	Reading                FormStatus
}

// PlaybackSlot retains the current candidates for one parameter without choosing a conflicting value.
type PlaybackSlot struct {
	Parameter string
	Value     *PerformanceValue
	Sources   []PlaybackEvidence
	Reading   FormStatus
}

// PlaybackContext returns detached source or route history and independent parameter readings.
type PlaybackContext struct {
	Mode                    string // source, performance
	Part, Note              score.StructureID
	Visit                   uint64
	Point                   FormPosition
	Selection               PlaybackSelection
	Encountered, Unplaced   []PlaybackApplication
	State, Local, Effective []PlaybackSlot
	Assessment              PlaybackSlot
	Reading                 FormStatus
}

// NotePerformanceTime separates written note bounds from authored attack and release offsets.
type NotePerformanceTime struct {
	Note                                  score.StructureID
	Visit                                 uint64
	WrittenStart, WrittenEnd              *fraction.Fraction
	Attack, Release                       *fraction.Fraction
	Start, End                            *fraction.Fraction
	AttackReading, ReleaseReading, Bounds FormStatus
}

// SwingPairResult reports formal swing timing while preserving the original note bounds.
type SwingPairResult struct {
	Declaration             score.StructureID
	First, Second           score.StructureID
	FirstVisit, SecondVisit uint64
	FirstShare, SecondShare *fraction.Fraction
	FirstTime, SecondTime   NotePerformanceTime
	Reading                 FormStatus
}

// ErrPlayback identifies an invalid playback query.
var ErrPlayback = errors.New("invalid musicxml playback query")

// Error describes the invalid parameter and is safe on a nil receiver.
func (e *PlaybackError) Error() string {
	if e == nil {
		return ErrPlayback.Error()
	}
	return fmt.Sprintf("%s: %s (node %d, visit %d)", ErrPlayback, e.Field, e.Node, e.Visit)
}

// Unwrap returns ErrPlayback, including for a nil receiver.
func (e *PlaybackError) Unwrap() error { return ErrPlayback }
