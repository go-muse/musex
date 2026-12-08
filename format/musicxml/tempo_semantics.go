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
type TempoError struct { Field string; Node score.StructureID }
func (e *TempoError) Error() string { if e == nil { return ErrTempo.Error() }; return fmt.Sprintf("%s: %s (node %d)", ErrTempo, e.Field,e.Node) }
func (e *TempoError) Unwrap() error { return ErrTempo }
type TempoComponent struct {
    Node score.StructureID
    Kind string
    Text *string
    Value *uint64
    Number *uint64
    Type, Bracket, ShowNumber *string
    Children []TempoComponent
}

type MetronomeNotation struct {
    Parentheses, PrintObject *string
    Content []TempoComponent
}

type TempoDeclaration struct {
    Node, Owner, Part score.StructureID
    Kind string // sound, metronome, words
    Scope score.StructureScope
    Instruments []score.StructureID
    Address FormStatus
    Position FormPosition
    Offsets []score.StructureID
    Sound *float64
    Words *string
    Metronome *MetronomeNotation
    Condition *PassCondition
}

type TempoDuration struct {
    Node score.StructureID
    Written duration.Written
    Value *fraction.Fraction
    Reading FormStatus
}

type TempoLink struct {
    Kind string // tie, tuplet
    Markers, Members []score.StructureID
    Ratio *fraction.Fraction // normal/actual; только tuplet
    Reading FormStatus
}

type TempoSide struct {
    Components []score.StructureID
    Values []TempoDuration
    Links []TempoLink
    Tied duration.Tied // задан только для полностью залигованной стороны >=2 знаков
    Value *fraction.Fraction
    Reading FormStatus
}

type TempoNumber struct {
    Kind string // exact, approximate, range, unknown, absent
    Raw *string
    Lower, Upper *fraction.Fraction // число ударов/мин, до перевода единицы
    Reading FormStatus
}

type TempoTermReading struct {
    Profile string
    Term term.Term
}

type TempoReading struct {
    Node score.StructureID
    Form string // absolute, relation, single-side, words, invalid
    Sides []TempoSide
    Relation *string
    RelationBasis string // element, beat-pair, absent
    RelationReading FormStatus
    Number TempoNumber
    Exact tempo.Tempo // эквивалент в четвертях; unset при неточности/невычислимости
    Terms []TempoTermReading
    Command string // a-tempo, tempo-i, accelerando, ritardando, ritenuto либо ""
    Profile string
    UnitProfile string // musicxml-metronome-simple-v1 для metronome, иначе ""
    Reading FormStatus
}

type TempoData struct {
    Part score.StructureID
    Declarations []TempoDeclaration
    Readings []TempoReading
}

type TempoScope struct {
    Parts []score.StructureID
    Common bool
    Voice, Staff, Instrument score.StructureID
}

type TempoInput struct {
    Node score.StructureID
    Role string
    Number string
    Value tempo.Tempo
    OldSide string // left, right
    Law tempomap.Law
    Basis string // обязательное непустое объяснение пользовательского прочтения
}

type TempoOptions struct {
    Scope TempoScope
    Initial tempo.Tempo
    AbsoluteRole string // "", main, jump
    Inputs []TempoInput
    MaxEvents uint64
}

type TempoPoint struct {
    Step uint64 // 0 в source; существующий ID в performance
    Boundary FormBoundary
}

type TempoOrigin struct {
    Moment uint64 // индекс TempoMoment; 0 только для Initial parameter
    Parameter bool
}

type TempoValue struct {
    QPM *fraction.Fraction
    Origin *TempoOrigin
    Reading FormStatus
}

type TempoState struct {
    Initial, Main, Current TempoValue
    Deviating *bool
    Gradual uint64 // ID начавшего TempoMoment; 0 — нет установленной открытой области
    Reading FormStatus
}

type TempoEvent struct {
    ID uint64
    Node score.StructureID
    Point TempoPoint
    Position *fraction.Fraction
    Condition *PassEvaluation
    Input *int // индекс точной копии TempoOptions.Inputs
    Role, RoleBasis, NumberBasis, RelationBasis, LawBasis string
    QPM *fraction.Fraction
    Active *bool
    Reading FormStatus
}

type TempoMoment struct {
    ID uint64
    Points []TempoPoint
    Position *fraction.Fraction
    Events []uint64
    Before, After TempoState
    Reading FormStatus
}

type TempoGradual struct {
    Start uint64 // TempoMoment.ID
    End *uint64
    Direction string // faster, slower, unknown
    Target TempoValue
    Law tempomap.Law // 0 — не выбран
    Bounds, Reading FormStatus
}

type TempoTimelineData struct {
    Mode string // source, performance
    Options TempoOptions // отделённая копия, эффективный MaxEvents
    Events []TempoEvent
    Moments []TempoMoment
    Graduals []TempoGradual
    Unplaced []score.StructureID
    Frontier []TempoPoint // достигнутые границы неполного префикса; nil при Complete
    Duration *fraction.Fraction
    Complete bool
    Order, Timing, Reading FormStatus
}

type TempoElapsed struct {
    Value tempomap.SecondsResult // unset, если Reading не resolved
    Reading FormStatus
}

type TempoVisit struct {
    Visit uint64
    State TempoState
    Start, End TempoElapsed
    Condition PassEvaluation
}

type TempoProjection struct {
    Intervals []tempomap.PositionInterval
    Map tempomap.Map
    Duration *fraction.Fraction
    Coverage FormStatus // численное покрытие всего [0, Duration]
    MapReading FormStatus // отдельная представимость одной Map
    Reading FormStatus
}

