package musicxml

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

// ErrAuthored identifies an invalid authored-layer query.
var ErrAuthored = errors.New("invalid musicxml authored-layer query")

type AuthoredError struct {
	Field string // notation, part, declaration, harmony, lyric, figured-bass, performance, visit
	Node  score.StructureID
	Visit uint64
}

type AuthoredScalar struct {
	Kind     string // text, decimal, integer, unsigned, boolean
	Text     string
	Decimal  float64
	Integer  int64
	Unsigned uint64
	Boolean  bool
}
type AuthoredValue struct {
	Kind   string // text, token, number, flag
	Text   string
	Number *fraction.Fraction
	Flag   *bool
	Unit   string // empty except for number
}
type AuthoredEvidence struct {
	Node  score.StructureID
	Field string // @attribute or #text
}
type AuthoredField struct {
	Name    string // @local-name; @xml:lang/@xml:space retain namespace; #text
	Raw     *AuthoredScalar
	Value   *AuthoredValue
	Basis   string // explicit, inherited, lyric-language, xsd-default, text-default, boundary-consensus, absent, unavailable
	From    []AuthoredEvidence
	Reading FormStatus
}
type AuthoredDeclaration struct {
	Node, Parent, Owner, Note, Part score.StructureID
	Kind, Family                    string
	Fields                          []AuthoredField
	Children                        []score.StructureID
	Occurrence                      score.StructureOccurrence
	Position                        FormPosition
	Offsets                         []score.StructureID
	Conditions                      []PassCondition
	Existing                        []string // Frame, TempoReading; only when that reading exists
	Reading                         FormStatus
}
type AuthoredHarmonyGroup struct {
	Key                                            score.StructureID
	Form                                           string // root, numeral, function; empty for malformed group
	Root, Numeral, Function, Kind, Inversion, Bass score.StructureID
	Degrees, Members                               []score.StructureID
	Reading                                        FormStatus
}
type AuthoredHarmonyData struct {
	Node    score.StructureID
	Groups  []AuthoredHarmonyGroup
	Frame   score.StructureID
	Reading FormStatus
}
type AuthoredLine struct{ Number, Name *string }
type AuthoredSyllable struct {
	Key                      score.StructureID // first text part
	Parts                    []score.StructureID
	Text                     string
	Syllabic                 score.StructureID
	Type                     *string // single, begin, middle, end; nil if absent/unreadable
	Reading, SyllabicReading FormStatus
}
type AuthoredElision struct {
	Node    score.StructureID
	Form    string // text, smufl, application
	Value   *string
	Reading FormStatus
}
type AuthoredLyricData struct {
	Node, Note score.StructureID
	Line       AuthoredLine
	Content    []score.StructureID
	Syllables  []AuthoredSyllable
	Elisions   []AuthoredElision
	Reading    FormStatus
}
type AuthoredBassData struct {
	Node             score.StructureID
	Figures          []score.StructureID
	Target           score.StructureID
	TargetOccurrence *score.StructureOccurrence
	TargetReading    FormStatus
	DurationNode     score.StructureID
	Duration         *fraction.Fraction // whole notes, not borrowed note length
	DurationReading  FormStatus
}
type AuthoredLink struct {
	Key, Part     score.StructureID
	Kind          string                // lyric-word, lyric-extend, figure-extend, other-notation, editorial-level
	Scope         *score.StructureScope // nil if unknown or inapplicable; never an unknown-as-wide scope
	Line          *AuthoredLine         // lyric families only
	Number        *uint64               // other-notation only
	Markers       []score.StructureID
	Start, Stop   score.StructureID
	Members       []score.StructureID // syllable keys or own marker IDs, not inferred sounding notes
	CandidateKeys []score.StructureID
	Reading       FormStatus
}
type AuthoredNotationData struct {
	Part         score.StructureID
	Roots        []score.StructureID
	Declarations []AuthoredDeclaration
	Harmonies    []AuthoredHarmonyData
	Lyrics       []AuthoredLyricData
	Basses       []AuthoredBassData
	Links        []AuthoredLink
}
type AuthoredApplication struct {
	Node, Owner, Note score.StructureID
	Conditions        []PassEvaluation
	Active            *bool
	Reading           FormStatus
}
type AuthoredVisit struct {
	Visit, Step  uint64
	Note         score.StructureID
	Applications []AuthoredApplication
}

func (e *AuthoredError) Error() string {
	if e == nil {
		return ErrAuthored.Error()
	}
	return fmt.Sprintf("%s: %s (node %d, visit %d)", ErrAuthored, e.Field, e.Node, e.Visit)
}
func (e *AuthoredError) Unwrap() error { return ErrAuthored }
