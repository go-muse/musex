package musicxml

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

type FormStatus struct {
	Resolution score.StructureResolution
	Reason     string
	Related    []score.StructureID
}

type FormBoundary struct {
	Measure score.StructureID
	Edge    string             // "start", "end", "point"
	Offset  *fraction.Fraction // Set only for point boundaries.
}

type FormPosition struct {
	Source   *score.StructurePoint
	Boundary *FormBoundary
	Reading  FormStatus
}

type FormMeasure struct {
	Node   score.StructureID
	Length *fraction.Fraction
	Timing FormStatus
}

type PerformanceError struct {
	Field string
	Node  score.StructureID
}

type FormCarrier struct {
	Node      score.StructureID
	Kind      string // barline, sound, listening
	Divisions *float64
	Tempo     *float64
	Position  FormPosition
}

type RepeatMark struct {
	Node, Barline score.StructureID
	Direction     string
	Times         *uint64
	AfterJump     *string
	Position      FormPosition
	Endings       []score.StructureID
	Reading       FormStatus
}

type EndingMark struct {
	Node, Barline score.StructureID
	Number, Type  string
	Text          string
	Passes        []uint64
	Position      FormPosition
	Reading       FormStatus
}

type NavigationMark struct {
	Node, Owner score.StructureID
	Carrier     string
	Kind        string
	Value       *string
	Divisions   *float64
	Position    FormPosition
}

type PassCondition struct {
	Node, Owner score.StructureID
	Carrier     string
	Scope       string
	Raw         *string
	Passes      []uint64
	Reading     FormStatus
}

type RepeatStyleMark struct {
	Node, Owner  score.StructureID
	Kind, Type   string
	Text         string
	Count        *uint64
	Slashes      *uint64
	UseDots      *string
	SlashType    *string
	SlashDots    []score.StructureID
	ExceptVoices []string
	Number       *string
	Scope        score.StructureScope
	ScopeReading FormStatus
	Position     FormPosition
}

type RepeatStyleRegion struct {
	Key, Start, Stop                 score.StructureID
	Kind                             string
	Scope                            score.StructureScope
	From, To                         *FormBoundary
	Markers                          []score.StructureID
	Coverage                         FormStatus
	Notes, Candidates, ExceptedNotes []score.StructureID
	Membership, Material             FormStatus
	SampleMeasures                   []score.StructureID
	Sample                           FormStatus
}

type FormData struct {
	Part         score.StructureID
	Measures     []FormMeasure
	Carriers     []FormCarrier
	Repeats      []RepeatMark
	Endings      []EndingMark
	Navigation   []NavigationMark
	Conditions   []PassCondition
	Styles       []RepeatStyleMark
	StyleRegions []RepeatStyleRegion
}

type RepeatInput struct {
	Backward score.StructureID
	Start    *FormBoundary
	Exit     *FormBoundary
	Total    *uint64
}

type PerformanceLimits struct {
	MaxSteps       uint64
	MaxVisits      uint64
	MaxTransitions uint64
}

type PerformanceOptions struct {
	Parts   []score.StructureID
	Repeats []RepeatInput
	Limits  PerformanceLimits
}

type RepeatDecision struct {
	Backward                          score.StructureID
	Start, Exit                       *FormBoundary
	Total                             *uint64
	StartBasis, ExitBasis, TotalBasis string
	Input                             *int
	Reading                           FormStatus
}

type PerformancePass struct {
	Scope score.StructureID
	Kind  string // "repeat" or "jump-profile"
	Pass  uint64
}

type PerformanceStep struct {
	ID         uint64
	From, To   FormBoundary
	Passes     []PerformancePass
	Start, End *fraction.Fraction
	Timing     FormStatus
	Transition string
	Via        []score.StructureID
}

type PassEvaluation struct {
	Carrier score.StructureID
	Scope   score.StructureID
	Pass    *uint64
	Basis   string
	Matches *bool
	Active  *bool
	Reading FormStatus
}

type ConditionVisit struct {
	Step       uint64
	Evaluation PassEvaluation
}

type NoteVisit struct {
	ID, Step    uint64
	Note        score.StructureID
	Occurrence  score.StructureOccurrence
	Projections []EventProjection
	Start, End  *fraction.Fraction
	Timing      FormStatus
	Condition   PassEvaluation
}

type VisitMarker struct {
	Visit  uint64
	Marker score.StructureID
}
type PerformanceTie struct {
	Candidates  []VisitMarker
	Start, Stop *VisitMarker
	Reading     FormStatus
}

type ContextVisit struct {
	Step              uint64
	Node, Owner       score.StructureID
	Kind              string
	Scope             score.StructureScope
	Instruments       []score.StructureID
	Address, Location FormStatus
	Tempo             *float64
	Condition         *PassEvaluation
}

type PartPerformance struct {
	Part                               score.StructureID
	Decisions                          []RepeatDecision
	Steps                              []PerformanceStep
	Notes                              []NoteVisit
	Conditions                         []ConditionVisit
	Context                            []ContextVisit
	Ties                               []PerformanceTie
	Unplaced                           []score.StructureID
	Complete                           bool
	Order, Timing, Material, Relations FormStatus
	Duration                           *fraction.Fraction
}

type CommonStep struct{ Steps []uint64 }
type PerformanceData struct {
	Parts     []PartPerformance
	Inputs    []RepeatInput
	Common    []CommonStep
	Agreement FormStatus
	Limits    PerformanceLimits
}

type VisitContext struct {
	SourcePitch       PitchContext
	SourceChanges     []score.ContextChange
	SourceInstruments []InstrumentContext
	Encountered       []ContextVisit
	Unplaced          []ContextVisit
	Applied           []ContextVisit
	Composition       FormStatus
}

// ErrPerformance identifies an invalid performance query or parameter.
var ErrPerformance = errors.New("invalid musicxml performance query")

func (e *PerformanceError) Error() string {
	if e == nil {
		return ErrPerformance.Error()
	}
	return fmt.Sprintf("%s: %s (node %d)", ErrPerformance, e.Field, e.Node)
}
func (e *PerformanceError) Unwrap() error { return ErrPerformance }
