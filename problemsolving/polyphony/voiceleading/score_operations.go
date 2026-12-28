package voiceleading

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/problemsolving/modal/tendency"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
)

// ErrIncomparable indicates that two otherwise readable selected records are
// not the same structure with at most one sustained pitch replaced.
var ErrIncomparable = errors.New("voiceleading: incomparable score versions")

// ScorePairOptions selects two distinct recorded voices in nominal
// bass-to-top order. System is mandatory; Mode defaults to track.Exact.
type ScorePairOptions struct {
	Voices [2]ScoreVoice
	Mode   track.LineMode
	System *system.System
}

// ScoreTransition retains a measured transition and the four complete sounds,
// including independent slices of all tied occurrences in each endpoint.
type ScoreTransition struct {
	Transition Transition
	From, To   [2]score.Sound
}

// RetainedFifth pairs findings at the same musical place in both versions.
type RetainedFifth struct {
	Before, After ScoreTransition
}

// FifthsDiff partitions the union of fifth findings by musical place. Each
// group is chronological. Options.System is an independent wrapper; slices
// and nested source occurrences belong to the caller.
type FifthsDiff struct {
	Options     ScorePairOptions
	Compound    bool
	Appeared    []ScoreTransition
	Disappeared []ScoreTransition
	Retained    []RetainedFifth
}

// ResolutionCheck preserves the interval AM scheme's decision, knowledge,
// reasons and facts, together with the selected voices and complete sources.
type ResolutionCheck struct {
	Voices     [2]ScoreVoice
	Transition ScoreTransition
	Check      tendency.CheckResult
}

func scorePairInputs(sources []*score.Score, opts ScorePairOptions) error {
	for _, s := range sources {
		if !s.IsSet() {
			return unset("score", score.ErrUnset)
		}
	}
	if err := explicitSystem(opts.System); err != nil {
		return err
	}
	if opts.Mode != track.Exact && opts.Mode != track.PrincipalOnly {
		return &PartError{Part: 0, Element: -1, Err: track.ErrInvalidArgument}
	}
	return nil
}

func sourceTransition(a *Analysis, t Transition) (ScoreTransition, error) {
	x, y, err := a.VerticalSources(t.From)
	if err != nil {
		return ScoreTransition{}, err
	}
	z, w, err := a.VerticalSources(t.To)
	if err != nil {
		return ScoreTransition{}, err
	}
	return ScoreTransition{Transition: t, From: [2]score.Sound{x, y}, To: [2]score.Sound{z, w}}, nil
}

// CheckScoreResolutions applies the existing interval AM scheme to each
// directly adjacent sounding transition, without simplifying or reversing its
// initial interval. Pauses break adjacency. Unknown rule coverage remains
// distinct from denial. Errors preserve extraction/measurement/scheme causes
// and return no partial list. No settings source is read.
func CheckScoreResolutions(source *score.Score, opts ScorePairOptions) ([]ResolutionCheck, error) {
	if err := scorePairInputs([]*score.Score{source}, opts); err != nil {
		return nil, err
	}
	sys := *opts.System
	a, err := AnalyzeScore(source, opts.Voices[:], opts.Mode, Options{System: &sys, Order: LowToHigh})
	if err != nil {
		return nil, err
	}
	scheme, err := tendency.Builtin(tendency.AMIntervalResolution)
	if err != nil {
		return nil, err
	}
	var out []ResolutionCheck
	for _, t := range a.data[0].transitions {
		if !t.From.Sounding || !t.To.Sounding {
			continue
		}
		check, err := scheme.CheckInterval(t.From.Specific, tendency.Motions{First: t.First, Second: t.Second})
		if err != nil {
			return nil, err
		}
		st, err := sourceTransition(a, t)
		if err != nil {
			return nil, err
		}
		out = append(out, ResolutionCheck{Voices: opts.Voices, Transition: st, Check: check})
	}
	return out, nil
}

// MustCheckScoreResolutions is like CheckScoreResolutions but panics with its error.
func MustCheckScoreResolutions(source *score.Score, opts ScorePairOptions) []ResolutionCheck {
	return must(CheckScoreResolutions(source, opts))
}

// CompareScoreFifths compares the existing strict perfect-fifth search on two
// versions with identical selected records and at most one sustained pitch
// replaced. The entire selected record, including tails and skipped grace
// events, must remain structurally equal. Cents cannot change. Tied parts of
// a changed sound must all agree. Other voices are outside this comparison.
// Read/measurement errors retain their causes; structural changes give
// ErrIncomparable. An error returns a zero diff, never a partial partition.
func CompareScoreFifths(before, after *score.Score, opts ScorePairOptions, compound bool) (FifthsDiff, error) {
	if err := scorePairInputs([]*score.Score{before, after}, opts); err != nil {
		return FifthsDiff{}, err
	}
	sys := *opts.System
	opts.System = &sys
	a, err := AnalyzeScore(before, opts.Voices[:], opts.Mode, Options{System: &sys, Order: LowToHigh})
	if err != nil {
		return FifthsDiff{}, err
	}
	b, err := AnalyzeScore(after, opts.Voices[:], opts.Mode, Options{System: &sys, Order: LowToHigh})
	if err != nil {
		return FifthsDiff{}, err
	}
	if err := comparableScores(before, after, opts, a, b); err != nil {
		return FifthsDiff{}, err
	}
	search := ParallelOptions{Perfect: PerfectFifths, Compound: compound}
	left, err := a.FindParallels(search)
	if err != nil {
		return FifthsDiff{}, err
	}
	right, err := b.FindParallels(search)
	if err != nil {
		return FifthsDiff{}, err
	}
	out := FifthsDiff{Options: opts, Compound: compound}
	i, j := 0, 0
	for i < len(left) || j < len(right) {
		order := 0
		switch {
		case i == len(left):
			order = 1
		case j == len(right):
			order = -1
		default:
			order = compareTransitionPlace(left[i], right[j])
		}
		switch {
		case order < 0:
			x, err := sourceTransition(a, left[i])
			if err != nil {
				return FifthsDiff{}, err
			}
			out.Disappeared = append(out.Disappeared, x)
			i++
		case order > 0:
			x, err := sourceTransition(b, right[j])
			if err != nil {
				return FifthsDiff{}, err
			}
			out.Appeared = append(out.Appeared, x)
			j++
		default:
			x, err := sourceTransition(a, left[i])
			if err != nil {
				return FifthsDiff{}, err
			}
			y, err := sourceTransition(b, right[j])
			if err != nil {
				return FifthsDiff{}, err
			}
			out.Retained = append(out.Retained, RetainedFifth{Before: x, After: y})
			i++
			j++
		}
	}
	return out, nil
}

// MustCompareScoreFifths is like CompareScoreFifths but panics with its error.
func MustCompareScoreFifths(before, after *score.Score, opts ScorePairOptions, compound bool) FifthsDiff {
	return must(CompareScoreFifths(before, after, opts, compound))
}

func compareTransitionPlace(a, b Transition) int {
	if c := a.From.Start.Compare(b.From.Start); c != 0 {
		return c
	}
	return a.To.Start.Compare(b.To.Start)
}

func incomparable(reason string) error { return fmt.Errorf("%w: %s", ErrIncomparable, reason) }

func sameSpan(a, b track.Span) bool { return a.Start.Equal(b.Start) && a.End.Equal(b.End) }

// selectedRecord reads sparse entries through a nonpublishing replacement
// proposal. It never iterates empty bars or changes the original track.
func selectedRecord(t *track.Track, v track.VoiceID) ([]track.Entry, duration.Position, error) {
	g, err := t.Grid()
	if err != nil {
		return nil, duration.Position{}, err
	}
	end, _, err := g.End()
	if err != nil {
		return nil, duration.Position{}, err
	}
	at, err := g.Locate(duration.Origin())
	if err != nil {
		return nil, duration.Position{}, err
	}
	var replacement []*event.Event
	p, err := t.WriteEvents(v, at, replacement, track.WriteOptions{Mode: track.ReplaceVoice})
	if err != nil {
		return nil, duration.Position{}, err
	}
	var out []track.Entry
	for _, c := range p.Changes {
		out = append(out, c.From...)
	}
	return out, end, nil
}

func soundingSources(s lineSources) []score.Sound {
	var out []score.Sound
	for _, x := range s {
		if x.Sound.Note.IsValid() {
			out = append(out, x)
		}
	}
	return out
}

func comparableScores(before, after *score.Score, opts ScorePairOptions, a, b *Analysis) error {
	changed := 0
	for i, v := range opts.Voices {
		x, y := soundingSources(a.sources[i]), soundingSources(b.sources[i])
		if len(x) != len(y) {
			return incomparable("sound count")
		}
		allowed := make(map[track.Occurrence]bool)
		for j, old := range x {
			fresh := y[j]
			if !sameSpan(old.Sound.Time, fresh.Sound.Time) || !slices.Equal(old.Sound.Parts, fresh.Sound.Parts) {
				return incomparable("sound span or tie occurrences")
			}
			if old.Sound.Note.Equal(fresh.Sound.Note) {
				continue
			}
			if old.Sound.Note.Cents() != fresh.Sound.Note.Cents() {
				return incomparable("note correction")
			}
			changed++
			if changed > 1 {
				return incomparable("more than one changed sound")
			}
			for _, part := range old.Sound.Parts {
				allowed[part] = true
			}
		}
		p, err := before.Part(v.Part)
		if err != nil {
			return &PartError{Part: i, Element: -1, Err: err}
		}
		q, err := after.Part(v.Part)
		if err != nil {
			return &PartError{Part: i, Element: -1, Err: err}
		}
		old, end, err := selectedRecord(p, v.Voice)
		if err != nil {
			return &PartError{Part: i, Element: -1, Err: err}
		}
		fresh, nextEnd, err := selectedRecord(q, v.Voice)
		if err != nil {
			return &PartError{Part: i, Element: -1, Err: err}
		}
		if !end.Equal(nextEnd) || len(old) != len(fresh) {
			return incomparable("selected end or event count")
		}
		for j, e := range old {
			if err := comparableEntry(e, fresh[j], allowed); err != nil {
				return err
			}
		}
	}
	return nil
}

func comparableEntry(a, b track.Entry, allowed map[track.Occurrence]bool) error {
	if a.Place != b.Place || !sameSpan(a.Time, b.Time) || a.Event.Kind() != b.Event.Kind() {
		return incomparable("event place, span or kind")
	}
	x, y := a.Event.MustContent(), b.Event.MustContent()
	ns, ms := x.MustNotes(), y.MustNotes()
	if len(ns) != len(ms) {
		return incomparable("event shape")
	}
	for i, n := range ns {
		if !n.Equal(ms[i]) && !allowed[track.Occurrence{Place: a.Place, NoteIndex: i}] {
			return incomparable("pitch outside the changed sound")
		}
	}
	// Retain b's complete duration form, own slot lengths and marks while
	// normalizing only content. Event.Equal then verifies the complete record.
	normalized, err := b.Event.WithContentAndMarks(x, b.Event.MustMarks())
	if err != nil {
		return err
	}
	if !a.Event.Equal(normalized) {
		return incomparable("duration, slot lengths or marks")
	}
	return nil
}
