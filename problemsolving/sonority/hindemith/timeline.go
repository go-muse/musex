package hindemith

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
)

// ReasonTooFewNotes identifies a timeline state with fewer than two sounds.
// Its unset Chord is not a classification with tension zero.
const ReasonTooFewNotes = "too-few-notes"

// TimelineState contains complete sounds in Score.Sounds order and their
// chord classification, or ReasonTooFewNotes and an unset Chord.
type TimelineState struct {
	Sounds []score.Sound
	Chord  Chord
	Reason string
}

// TimelineSegment classifies the half-open, positive-length Time span.
type TimelineSegment struct {
	Time  track.Span
	State TimelineState
}

// TimelineChange describes an unequal fluctuation value at an internal
// boundary between immediately adjacent classified segments. Both states
// include independent source containers.
type TimelineChange struct {
	Position      duration.Position
	Before, After TimelineState
	Step          Step
}

// Timeline is an immutable classification of a score's written time. Its
// zero value is unset. Assignment shares only immutable state; Timeline is
// not comparable. Reading independent results concurrently is safe. Methods
// return fresh nested containers; ordinary copies of those DTOs follow Go
// slice aliasing rules. Note settings sources are preserved but never read.
type Timeline struct {
	set      bool
	end      duration.Position
	segments []TimelineSegment
	changes  []TimelineChange
}

// TimelineError preserves an underlying failure and, when established, the
// failed sound or vertical's start and complete sounds. General input and
// score interpretation errors have an unset Position and nil Sounds.
type TimelineError struct {
	Err      error
	Position duration.Position
	Sounds   []score.Sound
}

// Error returns diagnostic text, or an empty string for a nil receiver/cause.
func (e *TimelineError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return fmt.Sprintf("hindemith: timeline at %v: %v", e.Position, e.Err)
}

// Unwrap returns the underlying cause, or nil for a nil receiver.
func (e *TimelineError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// AnalyzeTimeline classifies every exact sounding vertical from origin to
// source.End in the mandatory supported system. Selection follows Score.Sounds:
// no selection means all parts; no voices means all voices of that part.
// Ties remain one complete sound, repeated attacks create distinct segments,
// and silence or one sound is explicitly unclassified. Changes never cross
// an unclassified segment or introduce a fictitious chord at End.
// Every selected note is validated before classification, even in a solo
// segment. Failure returns an unset Timeline and *TimelineError preserving
// dependency causes, with no partial result. The input is never edited.
func AnalyzeTimeline(source *score.Score, sys *system.System, selection ...score.Selection) (Timeline, error) {
	const op = "AnalyzeTimeline"
	if !source.IsSet() {
		return Timeline{}, &TimelineError{Err: errors.Join(ErrUnset, score.ErrUnset)}
	}
	if err := checkSystem(op, sys); err != nil {
		return Timeline{}, &TimelineError{Err: err}
	}
	end, err := source.End()
	if err != nil {
		return Timeline{}, &TimelineError{Err: err}
	}
	sounds, err := source.Sounds(selection...)
	if err != nil {
		return Timeline{}, &TimelineError{Err: err}
	}
	for _, s := range sounds {
		ns := []note.Note{s.Sound.Note}
		if err := checkNotes(op, ns); err != nil {
			return Timeline{}, timelineSoundError(err, s.Sound.Time.Start, []score.Sound{s})
		}
		if err := checkAdmitted(op, sys, ns); err != nil {
			return Timeline{}, timelineSoundError(err, s.Sound.Time.Start, []score.Sound{s})
		}
	}
	boundaries := []duration.Position{duration.Origin(), end}
	for _, s := range sounds {
		boundaries = append(boundaries, s.Sound.Time.Start, s.Sound.Time.End)
	}
	slices.SortFunc(boundaries, duration.Position.Compare)
	boundaries = slices.CompactFunc(boundaries, duration.Position.Equal)
	out := Timeline{set: true, end: end}
	for i := 1; i < len(boundaries); i++ {
		start, finish := boundaries[i-1], boundaries[i]
		state := TimelineState{Reason: ReasonTooFewNotes}
		var ns []note.Note
		for _, s := range sounds {
			if s.Sound.Time.Start.Compare(start) <= 0 && start.Compare(s.Sound.Time.End) < 0 {
				state.Sounds = append(state.Sounds, s)
				ns = append(ns, s.Sound.Note)
			}
		}
		state.Sounds = cloneTimelineSounds(state.Sounds)
		if len(ns) >= 2 {
			c, err := AnalyzeChord(sys, ns)
			if err != nil {
				return Timeline{}, timelineSoundError(err, start, state.Sounds)
			}
			state.Chord, state.Reason = c, ""
		}
		if len(out.segments) > 0 {
			previous := out.segments[len(out.segments)-1].State
			if previous.Chord.IsValid() && state.Chord.IsValid() && previous.Chord.Value() != state.Chord.Value() {
				out.changes = append(out.changes, TimelineChange{
					Position: start, Before: cloneTimelineState(previous), After: cloneTimelineState(state),
					Step: Step{from: previous.Chord.Value(), to: state.Chord.Value()},
				})
			}
		}
		out.segments = append(out.segments, TimelineSegment{Time: track.Span{Start: start, End: finish}, State: state})
	}
	return out, nil
}

func timelineSoundError(err error, at duration.Position, sounds []score.Sound) *TimelineError {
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

// MustAnalyzeTimeline is like AnalyzeTimeline but panics with its error.
func MustAnalyzeTimeline(source *score.Score, sys *system.System, selection ...score.Selection) Timeline {
	return must(AnalyzeTimeline(source, sys, selection...))
}

// IsValid reports whether AnalyzeTimeline successfully created the timeline.
func (t Timeline) IsValid() bool { return t.set }

// End returns the complete score end, or an unset position for Timeline{}.
func (t Timeline) End() duration.Position { return t.end }

// Segments returns chronological segments with independent Sounds and Parts.
// An unset or zero-length timeline has no segments.
func (t Timeline) Segments() []TimelineSegment {
	out := slices.Clone(t.segments)
	for i := range out {
		out[i].State = cloneTimelineState(out[i].State)
	}
	return out
}

// Changes returns chronological unequal-value boundaries. Every side and
// every call has independent source containers, also from Segments.
func (t Timeline) Changes() []TimelineChange {
	out := slices.Clone(t.changes)
	for i := range out {
		out[i].Before = cloneTimelineState(out[i].Before)
		out[i].After = cloneTimelineState(out[i].After)
	}
	return out
}
