package musicxml

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

// FormStatus describes one independently established property and its source evidence.
type FormStatus struct {
	Resolution score.StructureResolution
	Reason     string
	Related    []score.StructureID
}

// FormBoundary addresses a start, end, or exact point of a source measure.
type FormBoundary struct {
	Measure score.StructureID
	Edge    string             // "start", "end", "point"
	Offset  *fraction.Fraction // Set only for point boundaries.
}

// FormPosition keeps a structural source point separate from its effective form boundary.
type FormPosition struct {
	Source   *score.StructurePoint
	Boundary *FormBoundary
	Reading  FormStatus
}

// FormMeasure retains the checked source-grid length independently of note projections.
type FormMeasure struct {
	Node   score.StructureID
	Length *fraction.Fraction
	Timing FormStatus
}

// PerformanceError identifies an invalid calculation parameter or query.
type PerformanceError struct {
	Field string
	Node  score.StructureID
}

// FormCarrier retains one barline, sound, or listening occurrence.
type FormCarrier struct {
	Node      score.StructureID
	Kind      string // barline, sound, listening
	Divisions *float64
	Tempo     *float64
	Position  FormPosition
}

// RepeatMark retains one authored repeat without inventing a repetition count.
type RepeatMark struct {
	Node, Barline score.StructureID
	Direction     string
	Times         *uint64
	AfterJump     *string
	Position      FormPosition
	Endings       []score.StructureID
	Reading       FormStatus
}

// EndingMark retains one authored ending marker and its own number predicate.
type EndingMark struct {
	Node, Barline score.StructureID
	Number, Type  string
	Text          string
	Passes        []uint64
	Position      FormPosition
	Reading       FormStatus
}

// NavigationMark retains a visible sign or one navigation attribute on its exact carrier.
type NavigationMark struct {
	Node, Owner score.StructureID
	Carrier     string
	Kind        string
	Value       *string
	Divisions   *float64
	Position    FormPosition
}

// PassCondition retains one carrier's optional time-only predicate.
type PassCondition struct {
	Node, Owner score.StructureID
	Carrier     string
	Scope       string
	Raw         *string
	Passes      []uint64
	Reading     FormStatus
}

// RepeatStyleMark retains a measure-repeat or beat-repeat display declaration.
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

// RepeatStyleRegion relates a display interval to written notes without copying a sample.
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

// FormData is the detached source form of one part, including unprojected sources.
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

// RepeatInput supplies missing boundaries or a positive total for one backward marker.
type RepeatInput struct {
	Backward score.StructureID
	Start    *FormBoundary
	Exit     *FormBoundary
	Total    *uint64
}

// PerformanceLimits bounds calculation resources; zero selects a finite default.
type PerformanceLimits struct {
	MaxSteps       uint64
	MaxVisits      uint64
	MaxTransitions uint64
}

// PerformanceOptions selects source parts, explicit repeat inputs, and resource limits.
type PerformanceOptions struct {
	Parts   []score.StructureID
	Repeats []RepeatInput
	Limits  PerformanceLimits
}

// RepeatDecision records repeat boundaries, count, and their source or parameter provenance.
type RepeatDecision struct {
	Backward                          score.StructureID
	Start, Exit                       *FormBoundary
	Total                             *uint64
	StartBasis, ExitBasis, TotalBasis string
	Input                             *int
	Reading                           FormStatus
}

// PerformancePass identifies the local repeat or jump-profile pass.
type PerformancePass struct {
	Scope score.StructureID
	Kind  string // "repeat" or "jump-profile"
	Pass  uint64
}

// PerformanceStep is one visited source interval with its independent performance time.
type PerformanceStep struct {
	ID         uint64
	From, To   FormBoundary
	Passes     []PerformancePass
	Start, End *fraction.Fraction
	Timing     FormStatus
	Transition string
	Via        []score.StructureID
}

// PassEvaluation distinguishes a carrier's predicate match from its effective activation.
type PassEvaluation struct {
	Carrier score.StructureID
	Scope   score.StructureID
	Pass    *uint64
	Basis   string
	Matches *bool
	Active  *bool
	Reading FormStatus
}

// ConditionVisit records one predicate evaluation on a visited step.
type ConditionVisit struct {
	Step       uint64
	Evaluation PassEvaluation
}

// NoteVisit identifies one visit to a written note, including inactive material.
type NoteVisit struct {
	ID, Step    uint64
	Note        score.StructureID
	Occurrence  score.StructureOccurrence
	Projections []EventProjection
	Start, End  *fraction.Fraction
	Timing      FormStatus
	Condition   PassEvaluation
}

// VisitMarker addresses a source marker on one specific note visit.
type VisitMarker struct {
	Visit  uint64
	Marker score.StructureID
}

// PerformanceTie retains a uniquely established visit pair or its unresolved candidates.
type PerformanceTie struct {
	Candidates  []VisitMarker
	Start, Stop *VisitMarker
	Reading     FormStatus
}

// ContextVisit records a reached declaration without composing an effective state.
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

// PartPerformance contains one part's proven route prefix and independent property readings.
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

// CommonStep maps already calculated steps across parts with proven matching routes.
type CommonStep struct{ Steps []uint64 }

// PerformanceData is the detached result of a bounded calculation.
type PerformanceData struct {
	Parts     []PartPerformance
	Inputs    []RepeatInput
	Common    []CommonStep
	Agreement FormStatus
	Limits    PerformanceLimits
}

// VisitContext separates source readings, encountered history, and proven applications.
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
