package harmony

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/pitch"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
)

// ErrInvalidProgression reports an invalid progression request.
var ErrInvalidProgression = errors.New("harmony: invalid progression")

// ProgressionRequest supplies explicit harmony, context, and optional score evidence.
type ProgressionRequest struct {
	Score     *score.Score
	Selection []score.Selection
	Sections  []HarmonicSection
	Contexts  []ContextSpan
	Phrases   []PhraseMark
	Metric    []MetricPair
	Links     []LineLink
}

// HarmonicSection is a half-open interval with zero or more harmonic choices.
type HarmonicSection struct {
	Start, End duration.Position
	Choices    []HarmonicSupport
}

// HarmonicSupport describes one reading or structure. Open allows unknown
// members when the given material cannot determine a complete formula.
type HarmonicSupport struct {
	Reading   *Reading
	Structure *Structure
	Names     []spelling.Spelling
	Open      bool
	Sources   []NoteSource
}

// NoteSource identifies a written occurrence in a score participation.
type NoteSource struct {
	Part       score.PartID
	Occurrence track.Occurrence
}

// LineLink identifies two successive attacks in the same line.
type LineLink struct{ From, To NoteSource }

// PhraseMark identifies an inclusive section range or a cadential dominant.
type PhraseMark struct {
	Kind        string
	First, Last int
}

// MetricPair gives the relative weight of A compared with B in one part.
type MetricPair struct {
	Part     score.PartID
	A, B     duration.Position
	Relation string
}

// Progression contains independent snapshots of the request and its analysis.
type Progression struct {
	Sections []HarmonicSection
	Frames   []TonalFrame
	Sounds   []ProgressionSound
	Findings []Finding
}

// TonalFrame projects one section under a constant explicit tonal context.
type TonalFrame struct {
	Section    int
	Start, End duration.Position
	Context    TonalContext
	Degrees    []SupportDegrees
}

// SupportDegrees projects the reading or the candidate roots of a structure.
type SupportDegrees struct {
	Reading DegreeReading
	Roots   []RootDegree
}

// ProgressionSound represents one attack and all of its tied occurrences.
type ProgressionSound struct {
	Pitch      pitch.Pitch
	Start, End duration.Position
	Sources    []LocatedNote
}

// LocatedNote gives the address and complete original time of an occurrence.
type LocatedNote struct {
	Source     NoteSource
	Address    measure.Address
	Start, End duration.Position
}

// ChoiceRef identifies a section and one of its choices. Choice -1 marks a gap.
type ChoiceRef struct{ Section, Choice int }

// Finding is an addressed conclusion, observation, or explanation of missing evidence.
type Finding struct {
	School, Kind, Value, Status, Reason string
	Rules                               []string
	Start, End                          duration.Position
	Path                                []ChoiceRef
	Sounds                              []int
	Motion                              *ResolutionMotion
	Metric                              []MetricComparison
}

// ResolutionMotion describes one chord member's directed scale-degree motion.
type ResolutionMotion struct {
	Member    int
	From, To  RootDegree
	Direction string
}

// MetricComparison records the actual relation of A to B and its source.
type MetricComparison struct {
	Part             score.PartID
	A, B             duration.Position
	Relation, Source string
}

type progressionAnalysis struct {
	*Progression
	sys            *system.System
	supports       [][]progressionSupport
	observation    []observation
	frames         [][]int
	grid           map[score.PartID]measure.Grid
	metric         map[metricKey]string
	previous, next []int
}

const (
	confirmed       = "confirmed"
	insufficient    = "insufficient"
	outsideRule     = "outside-rule"
	alternative     = "alternative"
	noContext       = "no-context"
	noSupport       = "no-support"
	noRoot          = "no-root"
	noInversion     = "no-inversion"
	unsupportedForm = "unsupported-form"
	noLine          = "no-line"
	ambiguousLine   = "ambiguous-line"
	unknown         = "unknown"
	omt             = "OMT"
	am              = "AM"
)

// AnalyzeProgression interprets explicit harmonic supports in both schools.
// With a score it also records voice motion and OMT non-chord-tone gestures.
func AnalyzeProgression(sys *system.System, in ProgressionRequest) (*Progression, error) {
	traditional, err := sys.HasTraditionalLayout()
	if err != nil || !traditional {
		return nil, ErrUnsupportedPitch
	}
	a := progressionAnalysis{Progression: &Progression{}, sys: sys}
	if err := a.readRequest(in); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidProgression, err)
	}
	a.analyzeFunctions(in.Phrases)
	a.analyzeTransitions(in.Phrases)
	a.analyzeGestures()
	return a.Progression, nil
}

// MustAnalyzeProgression is like AnalyzeProgression but panics with its error.
func MustAnalyzeProgression(sys *system.System, in ProgressionRequest) *Progression {
	out, err := AnalyzeProgression(sys, in)
	if err != nil {
		panic(err)
	}
	return out
}

func (a *progressionAnalysis) readRequest(in ProgressionRequest) error {
	if err := a.readSections(in.Sections, in.Score != nil); err != nil {
		return err
	}
	if err := checkPhraseMarks(in.Phrases, len(in.Sections)); err != nil {
		return err
	}
	if in.Score == nil && (len(in.Selection) != 0 || len(in.Links) != 0 || len(in.Metric) != 0) {
		return errors.New("score evidence requires a score")
	}
	if err := a.readFrames(in.Contexts); err != nil {
		return err
	}
	if in.Score != nil {
		return a.readScore(in)
	}
	return nil
}

func (a *progressionAnalysis) inside(pos duration.Position) bool {
	return pos.IsSet() && len(a.Sections) != 0 && pos.Compare(a.Sections[0].Start) >= 0 &&
		pos.Compare(a.Sections[len(a.Sections)-1].End) < 0
}

func intersects(start, end, otherStart, otherEnd duration.Position) bool {
	return start.Compare(otherEnd) < 0 && end.Compare(otherStart) > 0
}

func (a *progressionAnalysis) finding(kind, school, value, status, reason, rule string,
	start, end duration.Position, path []ChoiceRef, sounds []int,
) *Finding {
	a.Findings = append(a.Findings, Finding{
		Kind: kind, School: school, Value: value, Status: status, Reason: reason,
		Rules: []string{rule}, Start: start, End: end, Path: slices.Clone(path), Sounds: slices.Clone(sounds),
	})
	return &a.Findings[len(a.Findings)-1]
}
