package musicxml

import (
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tuplet"
)

// RhythmStatus describes one independently established property. A resolved property has
// no reason or related evidence; other statuses preserve source-ordered evidence.
type RhythmStatus struct {
	Resolution score.StructureResolution
	Reason     string
	Related    []score.StructureID
}

// TimeComponent retains one beats or beat-type string without normalizing its spelling.
type TimeComponent struct {
	Kind  string // "beats" or "beat-type"
	Value string
}

// TimeAlternative retains an interchangeable signature without choosing it as the active meter.
type TimeAlternative struct {
	Components         []TimeComponent
	Relation           *string
	Symbol             *string
	Separator          *string
	Meter              meter.Meter
	Reading            RhythmStatus
	EffectiveSymbol    string
	EffectiveSeparator string
	Defaults           RhythmStatus
}

// TimeDeclaration retains one source time signature and independently readable defaults and meter.
type TimeDeclaration struct {
	Node                 score.StructureID
	Scope                score.StructureScope
	ScopeReading         RhythmStatus
	Number               *string
	Point                *score.StructurePoint
	Components           []TimeComponent
	Symbol               *string
	Separator            *string
	PrintObject          *string
	SenzaMisura          *string
	Interchangeable      *TimeAlternative
	Meter                meter.Meter
	Reading              RhythmStatus
	EffectiveSymbol      string
	EffectiveSeparator   string
	EffectivePrintObject bool
	Defaults             RhythmStatus
}

// TimeSelection identifies the active source declaration, or the candidates preventing selection.
type TimeSelection struct {
	Node       score.StructureID
	Candidates []score.StructureID
	Status     RhythmStatus
}

// NoteheadNotation retains a source head value and the presence of its symbolic attributes.
type NoteheadNotation struct {
	Value       string
	Filled      *string
	Parentheses *string
	SMuFL       *string
}

// NoteheadTextToken is one ordered text or accidental token within an authored notehead.
type NoteheadTextToken struct {
	Kind        LabelTokenKind
	Text        string
	SMuFL       *string
	Lang        *string
	Space       *string
	Direction   *string
	Underline   *uint64
	Overline    *uint64
	LineThrough *uint64
	Enclosure   *string
}

// NoteheadTextNotation retains the presence and ordered contents of notehead-text.
type NoteheadTextNotation struct {
	Tokens []NoteheadTextToken
}

// NoteNotation retains symbolic notation owned by an individual source note.
type NoteNotation struct {
	Stem     *string
	Head     *NoteheadNotation
	HeadText *NoteheadTextNotation
}

// TupletPortion retains the independently optional count, type, and dots of one tuplet side.
type TupletPortion struct {
	Number *uint64
	Type   *string
	Dots   int
}

// TupletMarker addresses one explicit source tuplet, without inferring membership from its number.
type TupletMarker struct {
	Node            score.StructureID
	Note            score.StructureID
	Type            string
	Number          *uint64
	EffectiveNumber uint64 // 0 if outside supported number-level range
	Actual          *TupletPortion
	Normal          *TupletPortion
}

// TupletReading keeps counts, units, and formal scale independently available.
// Scale does not assert how the group was actually performed.
type TupletReading struct {
	Counts        tuplet.Tuplet
	CountsReading RhythmStatus
	ActualUnit    duration.Written
	ActualReading RhythmStatus
	NormalUnit    duration.Written
	NormalReading RhythmStatus
	Scale         tuplet.Tuplet
	ScaleReading  RhythmStatus
}

// TupletGroup is a source-marker candidate with independent endpoint and membership readings.
// Key is its earliest marker. Members is complete only when Membership is resolved.
type TupletGroup struct {
	Key        score.StructureID
	Part       score.StructureID
	Markers    []score.StructureID
	Start      score.StructureID // source note, 0 unless endpoints resolved
	Stop       score.StructureID // source note, 0 unless endpoints resolved
	Endpoints  RhythmStatus
	Members    []score.StructureID // full set only
	Membership RhythmStatus
	Reading    TupletReading
}

// BeamMarker retains one explicit beam and independently checked effective defaults.
type BeamMarker struct {
	Node              score.StructureID
	Note              score.StructureID
	Value             string
	Number            *uint64
	Fan               *string
	Repeater          *string
	EffectiveNumber   uint64
	EffectiveFan      string
	EffectiveRepeater bool
	Defaults          RhythmStatus
}

// BeamGroup is an explicit chain, local hook, or unresolved source-marker candidate.
// Only a resolved non-hook chain has Start and Stop; hooks have one Member.
type BeamGroup struct {
	Key     score.StructureID
	Part    score.StructureID
	Voice   score.StructureID
	Cue     bool
	Grace   bool
	Level   uint64
	Hook    string // empty, "forward hook", or "backward hook"
	Markers []score.StructureID
	Start   score.StructureID
	Stop    score.StructureID
	Members []score.StructureID
	Reading RhythmStatus
}

// BarlineNotation retains a barline without creating a source-measure boundary.
type BarlineNotation struct {
	Node              score.StructureID
	Location          *string
	Style             *string
	EffectiveLocation string
	Point             *score.StructurePoint
	Reading           RhythmStatus
}

// MultipleRestNotation retains an authored count and its complete source-measure coverage, when known.
type MultipleRestNotation struct {
	Node         score.StructureID
	Owner        score.StructureID // measure-style
	Measure      score.StructureID
	Count        uint64
	Number       *string // measure-style staff selector
	Scope        score.StructureScope
	ScopeReading RhythmStatus
	Measures     []score.StructureID
	Coverage     RhythmStatus
}

// SlashProfile retains local slash notation without deciding note applicability or performance.
type SlashProfile struct {
	UseStems          *string
	UseDots           *string
	Type              *string
	Dots              int
	ExceptVoices      []string
	EffectiveUseStems bool
	EffectiveUseDots  bool
	Defaults          RhythmStatus
	DisplayUnit       duration.Written
	DisplayReading    RhythmStatus
}
