package musicxml

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempo/term"
	"github.com/go-muse/musex/tempomap"
)

var ErrTempo = errors.New("invalid musicxml tempo query")

type TempoError struct {
	Field string
	Node  score.StructureID
}

func (e *TempoError) Error() string {
	if e == nil {
		return ErrTempo.Error()
	}
	return fmt.Sprintf("%s: %s (node %d)", ErrTempo, e.Field, e.Node)
}
func (e *TempoError) Unwrap() error { return ErrTempo }

type TempoComponent struct {
	Node                      score.StructureID
	Kind                      string
	Text                      *string
	Value                     *uint64
	Number                    *uint64
	Type, Bracket, ShowNumber *string
	Children                  []TempoComponent
}

type MetronomeNotation struct {
	Parentheses, PrintObject *string
	Content                  []TempoComponent
}

type TempoDeclaration struct {
	Node, Owner, Part score.StructureID
	Kind              string // sound, metronome, words
	Scope             score.StructureScope
	Instruments       []score.StructureID
	Address           FormStatus
	Position          FormPosition
	Offsets           []score.StructureID
	Sound             *float64
	Words             *string
	Metronome         *MetronomeNotation
	Condition         *PassCondition
}

type TempoDuration struct {
	Node    score.StructureID
	Written duration.Written
	Value   *fraction.Fraction
	Reading FormStatus
}

type TempoLink struct {
	Kind             string // tie, tuplet
	Markers, Members []score.StructureID
	Ratio            *fraction.Fraction // normal/actual, for a tuplet only
	Reading          FormStatus
}

type TempoSide struct {
	Components []score.StructureID
	Values     []TempoDuration
	Links      []TempoLink
	Tied       duration.Tied // Set only for a completely tied side with at least two signs.
	Value      *fraction.Fraction
	Reading    FormStatus
}

type TempoNumber struct {
	Kind         string // exact, approximate, range, unknown, absent
	Raw          *string
	Lower, Upper *fraction.Fraction // Beats per minute, before unit conversion.
	Reading      FormStatus
}

type TempoTermReading struct {
	Profile string
	Term    term.Term
}

type TempoReading struct {
	Node            score.StructureID
	Form            string // absolute, relation, single-side, words, invalid
	Sides           []TempoSide
	Relation        *string
	RelationBasis   string // element, beat-pair, absent
	RelationReading FormStatus
	Number          TempoNumber
	Exact           tempo.Tempo // Exact quarter equivalent; unset for uncertain or unavailable values.
	Terms           []TempoTermReading
	Command         string // a-tempo, tempo-i, accelerando, ritardando, ritenuto, or empty.
	Profile         string
	UnitProfile     string // musicxml-metronome-simple-v1 for metronomes, otherwise empty.
	Reading         FormStatus
}

type TempoData struct {
	Part         score.StructureID
	Declarations []TempoDeclaration
	Readings     []TempoReading
}

type TempoScope struct {
	Parts                    []score.StructureID
	Common                   bool
	Voice, Staff, Instrument score.StructureID
}

type TempoInput struct {
	Node    score.StructureID
	Role    string
	Number  string
	Value   tempo.Tempo
	OldSide string // left, right
	Law     tempomap.Law
	Basis   string // Required nonempty explanation of the caller interpretation.
}

type TempoOptions struct {
	Scope        TempoScope
	Initial      tempo.Tempo
	AbsoluteRole string // "", main, jump
	Inputs       []TempoInput
	MaxEvents    uint64
}

type TempoPoint struct {
	Step     uint64 // Zero in source mode; an existing step ID in performance mode.
	Boundary FormBoundary
}

type TempoOrigin struct {
	Moment    uint64 // TempoMoment ID; zero only for the Initial parameter.
	Parameter bool
}

type TempoValue struct {
	QPM     *fraction.Fraction
	Origin  *TempoOrigin
	Reading FormStatus
}

type TempoState struct {
	Initial, Main, Current TempoValue
	Deviating              *bool
	Gradual                uint64 // Starting TempoMoment ID; zero when no gradual region is open.
	Reading                FormStatus
}

type TempoEvent struct {
	ID                                                    uint64
	Node                                                  score.StructureID
	Point                                                 TempoPoint
	Position                                              *fraction.Fraction
	Condition                                             *PassEvaluation
	Input                                                 *int // Index in the detached TempoOptions.Inputs copy.
	Role, RoleBasis, NumberBasis, RelationBasis, LawBasis string
	QPM                                                   *fraction.Fraction
	Active                                                *bool
	Reading                                               FormStatus
}

type TempoMoment struct {
	ID            uint64
	Points        []TempoPoint
	Position      *fraction.Fraction
	Events        []uint64
	Before, After TempoState
	Reading       FormStatus
}

type TempoGradual struct {
	Start           uint64 // TempoMoment.ID
	End             *uint64
	Direction       string // faster, slower, unknown
	Target          TempoValue
	Law             tempomap.Law // Zero means no law was chosen.
	Bounds, Reading FormStatus
}

type TempoTimelineData struct {
	Mode                   string       // source, performance
	Options                TempoOptions // Detached copy with the effective MaxEvents.
	Events                 []TempoEvent
	Moments                []TempoMoment
	Graduals               []TempoGradual
	Unplaced               []score.StructureID
	Frontier               []TempoPoint // Reached boundaries of an incomplete prefix; nil when Complete.
	Duration               *fraction.Fraction
	Complete               bool
	Order, Timing, Reading FormStatus
}

type TempoElapsed struct {
	Value   tempomap.SecondsResult // Unset unless Reading is resolved.
	Reading FormStatus
}

type TempoVisit struct {
	Visit      uint64
	State      TempoState
	Start, End TempoElapsed
	Condition  PassEvaluation
}

type TempoProjection struct {
	Intervals  []tempomap.PositionInterval
	Map        tempomap.Map
	Duration   *fraction.Fraction
	Coverage   FormStatus // Numerical coverage of the entire [0, Duration].
	MapReading FormStatus // Independent representability by one Map.
	Reading    FormStatus
}
