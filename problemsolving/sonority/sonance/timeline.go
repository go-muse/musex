package sonance

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/pcset"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
)

// TimelineMode selects how a timeline counts simultaneous pitches.
// The zero value and unknown modes are invalid.
type TimelineMode uint8

const (
	// TimelineNotePairs counts every pair of actual pitches, including doubles.
	TimelineNotePairs TimelineMode = iota + 1
	// TimelinePitchClasses counts distinct pitch classes, ignoring octaves.
	TimelinePitchClasses
)

// TimelineOptions specifies an explicit system, mode, and matching profile.
// Exactly one profile must be set: PairProfile for TimelineNotePairs, or
// SetProfile for TimelinePitchClasses. The zero options are invalid.
type TimelineOptions struct {
	System      *system.System
	Mode        TimelineMode
	PairProfile PairProfile
	SetProfile  Profile
}

// TimelineState holds a complete simultaneous inventory and its score.
// Sounds retain their full spans and every tied occurrence, without clipping.
// A successful empty inventory has nil Sounds and a full zero-count Score.
type TimelineState struct {
	Sounds []score.Sound
	Score  Score
}

// TimelineSegment is a positive half-open musical interval of constant sounds.
type TimelineSegment struct {
	Time  track.Span
	State TimelineState
}

// TimelineChange is an exact boundary where the score's value changes.
// Delta is After.Score.Value() minus Before.Score.Value().
type TimelineChange struct {
	Position duration.Position
	Before   TimelineState
	After    TimelineState
	Delta    float64
}

// Timeline is an immutable analysis of a score's entire musical extent.
// Its zero value is invalid. Copies may share private immutable data; getters
// return independent containers, including all nested occurrence slices.
// Values and their copies are safe for concurrent reading.
type Timeline struct {
	valid    bool
	opts     TimelineOptions
	end      duration.Position
	segments []TimelineSegment
	changes  []TimelineChange
	terminal TimelineState
}

// IsValid reports whether analysis succeeded, including for an empty score.
func (t Timeline) IsValid() bool { return t.valid }

// Options returns the analysis options, or zero options for an invalid timeline.
func (t Timeline) Options() TimelineOptions { return t.opts }

// End returns the end of the entire source score, including unselected parts.
// It returns an unset position for an invalid timeline.
func (t Timeline) End() duration.Position { return t.end }

// Segments returns independent states covering [0, End), in musical order.
// Equal adjacent scores are retained when the sounding inventory changes.
// It returns nil when the score has zero extent or the timeline is invalid.
func (t Timeline) Segments() []TimelineSegment {
	out := slices.Clone(t.segments)
	for i := range out {
		out[i].State = cloneTimelineState(out[i].State)
	}
	return out
}

// Changes returns independent before/after states for numerical changes.
// Values are compared exactly, without tolerance; positive and negative zero
// are equal. There is no initial change at zero. A nonzero final value changes
// to Terminal at End. An empty list is nil.
func (t Timeline) Changes() []TimelineChange {
	out := slices.Clone(t.changes)
	for i := range out {
		out[i].Before = cloneTimelineState(out[i].Before)
		out[i].After = cloneTimelineState(out[i].After)
	}
	return out
}

// Terminal returns the empty, fully scored state at End, even for an empty
// source score. For an invalid timeline it returns the zero state instead.
func (t Timeline) Terminal() TimelineState { return cloneTimelineState(t.terminal) }

// TimelineError preserves an analysis failure and optional source addresses.
// Position is unset for request or score-interpretation failures. Sounds
// identifies one invalid note or the two sources of an unrepresentable pair;
// it is nil for request, interpretation, and non-finite arithmetic failures.
// Its containers belong to the caller; Err retains the original error chain.
type TimelineError struct {
	Err      error
	Position duration.Position
	Sounds   []score.Sound
}

// Error returns a diagnostic description, or an empty string for nil or no cause.
func (e *TimelineError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return fmt.Sprintf("sonance: AnalyzeTimeline: %v", e.Err)
}

// Unwrap returns the preserved cause, or nil for a nil receiver.
func (e *TimelineError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func timelineError(err error, at duration.Position, sounds ...score.Sound) error {
	return &TimelineError{Err: err, Position: at, Sounds: cloneTimelineSounds(sounds)}
}

func cloneTimelineSounds(sounds []score.Sound) []score.Sound {
	out := slices.Clone(sounds)
	for i := range out {
		out[i].Sound.Parts = slices.Clone(out[i].Sound.Parts)
	}
	return out
}

func cloneTimelineState(state TimelineState) TimelineState {
	state.Sounds = cloneTimelineSounds(state.Sounds)
	return state
}

// AnalyzeTimeline scores all exact sounding inventories of the selected voices.
// No selection means all parts and voices; empty Voices selects all voices of
// that part. Sounds and ties follow Score.Sounds, while the domain always ends
// at the entire score's End. Notes are validated before any segment is scored.
//
// The request requires a set source, a supported mode with exactly its matching
// profile, and a twelve-class system with chromatic unit 1, in that order.
// Request and selection errors have no position. Note and pair errors identify
// their complete sources. Non-finite contributions, totals, or deltas match
// ErrOutOfRange at the affected boundary. Every failure is a *TimelineError
// and returns the zero Timeline, preserving Score/Track causes and details.
// Neither the input nor selection is modified or retained for later analysis.
func AnalyzeTimeline(source *score.Score, opts TimelineOptions, selection ...score.Selection) (Timeline, error) {
	if err := checkTimelineRequest(source, opts); err != nil {
		return Timeline{}, timelineError(err, duration.Position{})
	}
	sounds, err := source.Sounds(selection...)
	if err != nil {
		if errors.Is(err, score.ErrOutOfRange) || errors.Is(err, duration.ErrOutOfRange) {
			err = errors.Join(ErrOutOfRange, err)
		}
		// Interpretation problems retain their original causes and addresses.
		if _, problems := errors.AsType[*score.Problems](err); !problems {
			if errors.Is(err, score.ErrPart) || errors.Is(err, score.ErrVoice) ||
				errors.Is(err, score.ErrInvalidArgument) || errors.Is(err, track.ErrVoice) ||
				errors.Is(err, track.ErrInvalidArgument) {
				err = errors.Join(ErrInvalidArgument, err)
			}
		}
		return Timeline{}, timelineError(err, duration.Position{})
	}
	end, err := source.End()
	if err != nil {
		return Timeline{}, timelineError(errors.Join(ErrOutOfRange, err), duration.Position{})
	}
	classes, err := checkTimelineNotes(sounds, opts)
	if err != nil {
		return Timeline{}, err
	}
	terminal, err := scoreTimelineState(nil, nil, opts, end)
	if err != nil {
		return Timeline{}, err
	}
	out := Timeline{valid: true, opts: opts, end: end, terminal: terminal}
	bounds := timelineBoundaries(sounds, end)
	for i := 1; i < len(bounds); i++ {
		span := track.Span{Start: bounds[i-1], End: bounds[i]}
		var active []score.Sound
		var activeClasses []int
		for j, sound := range sounds {
			if sound.Sound.Time.Start.Compare(span.Start) <= 0 && span.Start.Compare(sound.Sound.Time.End) < 0 {
				active = append(active, sound)
				if opts.Mode == TimelinePitchClasses {
					activeClasses = append(activeClasses, classes[j])
				}
			}
		}
		state, err := scoreTimelineState(active, activeClasses, opts, span.Start)
		if err != nil {
			return Timeline{}, err
		}
		if len(out.segments) > 0 {
			if err := out.appendChange(span.Start, out.segments[len(out.segments)-1].State, state); err != nil {
				return Timeline{}, err
			}
		}
		out.segments = append(out.segments, TimelineSegment{Time: span, State: state})
	}
	if len(out.segments) > 0 {
		if err := out.appendChange(end, out.segments[len(out.segments)-1].State, terminal); err != nil {
			return Timeline{}, err
		}
	}
	return out, nil
}

// MustAnalyzeTimeline is like AnalyzeTimeline but panics with its error.
func MustAnalyzeTimeline(source *score.Score, opts TimelineOptions, selection ...score.Selection) Timeline {
	return must(AnalyzeTimeline(source, opts, selection...))
}

func checkTimelineRequest(source *score.Score, opts TimelineOptions) error {
	if !source.IsSet() {
		return errors.Join(ErrUnset, score.ErrUnset)
	}
	switch opts.Mode {
	case TimelineNotePairs:
		if opts.SetProfile.IsValid() {
			return ErrInvalidArgument
		}
		if !opts.PairProfile.IsValid() {
			return ErrUnset
		}
	case TimelinePitchClasses:
		if opts.PairProfile.IsValid() {
			return ErrInvalidArgument
		}
		if !opts.SetProfile.IsValid() {
			return ErrUnset
		}
	default:
		return ErrInvalidArgument
	}
	if !opts.System.IsValid() {
		return ErrUnset
	}
	if opts.System.Classes() != 12 || opts.System.Chromatic() != 1 {
		return ErrUnsupportedSystem
	}
	return nil
}

func checkTimelineNotes(sounds []score.Sound, opts TimelineOptions) ([]int, error) {
	var classes []int
	for _, sound := range sounds {
		n := sound.Sound.Note
		var err error
		switch {
		case !n.IsValid():
			err = ErrUnset
		case opts.Mode == TimelineNotePairs && !n.HasOctave():
			err = ErrNoOctave
		default:
			var admitted bool
			admitted, err = opts.System.Admits(n.Spelling())
			if err == nil && !admitted {
				err = errors.Join(ErrInadmissible, system.ErrInadmissible)
			}
		}
		if err != nil {
			return nil, timelineError(err, sound.Sound.Time.Start, sound)
		}
		if opts.Mode == TimelinePitchClasses {
			class, err := opts.System.Class(n.Spelling())
			if err != nil {
				return nil, timelineError(errors.Join(ErrOutOfRange, err), sound.Sound.Time.Start, sound)
			}
			classes = append(classes, class.Number())
		}
	}
	return classes, nil
}

func timelineBoundaries(sounds []score.Sound, end duration.Position) []duration.Position {
	bounds := []duration.Position{duration.Origin(), end}
	for _, sound := range sounds {
		bounds = append(bounds, sound.Sound.Time.Start, sound.Sound.Time.End)
	}
	slices.SortFunc(bounds, duration.Position.Compare)
	return slices.CompactFunc(bounds, duration.Position.Equal)
}

func scoreTimelineState(sounds []score.Sound, classes []int, opts TimelineOptions, at duration.Position) (TimelineState, error) {
	var value Score
	if opts.Mode == TimelineNotePairs {
		counts := make([]int, 12)
		for i, a := range sounds {
			for j := i + 1; j < len(sounds); j++ {
				b := sounds[j]
				// Note validation precedes scoring, so both pitches are set.
				step, err := opts.System.Distance(a.Sound.Note.MustPitch(), b.Sound.Note.MustPitch())
				if err != nil {
					return TimelineState{}, timelineError(errors.Join(ErrOutOfRange, err), at, a, b)
				}
				d := int(step)
				if d == math.MinInt {
					return TimelineState{}, timelineError(errors.Join(ErrOutOfRange, system.ErrOutOfRange), at, a, b)
				}
				if d < 0 {
					d = -d
				}
				counts[d%12]++
			}
		}
		value = build(opts.PairProfile.weights[:], counts)
	} else {
		// Validated class numbers and modulus make this set well-formed.
		set := pcset.MustNew(12, classes...)
		value = MustScoreSet(set, opts.SetProfile)
	}
	if !finite([]float64{value.Value()}) {
		return TimelineState{}, timelineError(ErrOutOfRange, at)
	}
	for _, contribution := range value.contributions {
		if !finite([]float64{contribution.Value()}) {
			return TimelineState{}, timelineError(ErrOutOfRange, at)
		}
	}
	return TimelineState{Sounds: sounds, Score: value}, nil
}

func (t *Timeline) appendChange(at duration.Position, before, after TimelineState) error {
	if before.Score.Value() == after.Score.Value() {
		return nil
	}
	delta := after.Score.Value() - before.Score.Value()
	if !finite([]float64{delta}) {
		return timelineError(ErrOutOfRange, at)
	}
	t.changes = append(t.changes, TimelineChange{Position: at, Before: before, After: after, Delta: delta})
	return nil
}
