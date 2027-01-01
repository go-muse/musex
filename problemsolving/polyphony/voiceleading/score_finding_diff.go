package voiceleading

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
)

// ScoreFindingKind selects one existing voice-leading search, not a bit mask.
type ScoreFindingKind uint8

const (
	// FindingUnset is not a valid search selection.
	FindingUnset ScoreFindingKind = iota
	// FindingFifths selects strict perfect fifth parallels.
	FindingFifths
	// FindingOctaves selects strict perfect octave parallels.
	FindingOctaves
	// FindingCrossing selects each vertical of a crossed region.
	FindingCrossing
	// FindingOverlap selects each direction of an adjacent-voice overlap.
	FindingOverlap
)

// OverlapDirection distinguishes the two independently compared overlap places.
type OverlapDirection uint8

const (
	// OverlapNone is used by all non-overlap findings.
	OverlapNone OverlapDirection = iota
	// LowerAbovePreviousUpper means the lower voice passes the former upper height.
	LowerAbovePreviousUpper
	// UpperBelowPreviousLower means the upper voice passes the former lower height.
	UpperBelowPreviousLower
)

// ScoreFindingOptions selects at least two distinct voices in nominal low-to-high
// order and a nonempty list of searches. Mode defaults to track.Exact. System is
// mandatory. Compound extends fifths/octaves; Unisons extends only octaves.
// Repeated Checks are collapsed. The zero options value is invalid.
type ScoreFindingOptions struct {
	Voices   []ScoreVoice
	Mode     track.LineMode
	System   *system.System
	Checks   []ScoreFindingKind
	Compound bool
	Unisons  bool
}

// ScoreFindingPlace is the comparable key of an atomic finding. Pair indexes
// Options.Voices. Start/End are the two transition starts, or the boundaries of
// one crossed vertical. Heights, sources and crossing Region are not in the key.
type ScoreFindingPlace struct {
	Kind       ScoreFindingKind
	Pair       Pair
	Start, End duration.Position
	Direction  OverlapDirection
}

// ScoreCrossing retains one crossed vertical, its complete source sounds, and
// the maximal crossed Region in this version. Region may differ across versions.
type ScoreCrossing struct {
	Vertical Vertical
	Sources  [2]score.Sound
	Region   track.Span
}

// ScoreFinding is one version's atomic finding. FindingCrossing fills Crossing
// and leaves Transition zero; all other kinds fill Transition and leave Crossing
// zero. Keep Options with a finding to interpret its voice indices and searches.
type ScoreFinding struct {
	Place      ScoreFindingPlace
	Transition ScoreTransition
	Crossing   ScoreCrossing
}

// RetainedScoreFinding pairs equal places with independent data from each version.
type RetainedScoreFinding struct {
	Before, After ScoreFinding
}

// ScoreSoundChange identifies the single replaced full sound in Options.Voices,
// including all tied occurrences in both versions, even outside pairwise ends.
type ScoreSoundChange struct {
	Voice         int
	Before, After score.Sound
}

// ScoreFindingsDiff partitions all places into appeared, disappeared and retained
// findings, each sorted by (Start, End, Pair.First, Pair.Second, Kind, Direction).
// Change is nil when selected records are equal. All slices, source Parts,
// Change and the Options.System wrapper belong to the caller independently.
// Assignment is shallow; user copies share their slices/pointers. Concurrent
// reads and independent comparisons are safe while inputs remain unchanged.
// Zero result values are storable but do not certify a successful comparison.
type ScoreFindingsDiff struct {
	Options     ScoreFindingOptions
	Change      *ScoreSoundChange
	Appeared    []ScoreFinding
	Disappeared []ScoreFinding
	Retained    []RetainedScoreFinding
}

// CompareScoreFindings compares explicitly selected searches across two score
// versions with identical selected records and at most one full sound's pitch
// replaced. Ties must change consistently; cents, event structure, marks,
// durations, skipped events and tails must stay equal. Unselected music is
// ignored. Existing extraction/measurement causes are preserved; incompatible
// records give ErrIncomparable. Every error returns a strictly zero diff.
// The call is synchronous and changes neither scores, options nor prior results.
// Explicit System avoids reading note settings sources. Crossings are compared
// per vertical and overlaps per direction; no artistic judgment is inferred.
func CompareScoreFindings(before, after *score.Score, opts ScoreFindingOptions) (ScoreFindingsDiff, error) {
	normalized, err := scoreFindingInputs(before, after, opts)
	if err != nil {
		return ScoreFindingsDiff{}, err
	}
	a, err := AnalyzeScore(before, normalized.Voices, normalized.Mode, Options{System: normalized.System, Order: LowToHigh})
	if err != nil {
		return ScoreFindingsDiff{}, err
	}
	b, err := AnalyzeScore(after, normalized.Voices, normalized.Mode, Options{System: normalized.System, Order: LowToHigh})
	if err != nil {
		return ScoreFindingsDiff{}, err
	}
	change, err := comparableScoreVoices(before, after, normalized.Voices, a, b)
	if err != nil {
		return ScoreFindingsDiff{}, err
	}
	left, err := scoreFindingAtoms(a, normalized)
	if err != nil {
		return ScoreFindingsDiff{}, err
	}
	right, err := scoreFindingAtoms(b, normalized)
	if err != nil {
		return ScoreFindingsDiff{}, err
	}
	out := ScoreFindingsDiff{Options: normalized, Change: change}
	for i, j := 0, 0; i < len(left) || j < len(right); {
		order := 0
		switch {
		case i == len(left):
			order = 1
		case j == len(right):
			order = -1
		default:
			order = compareFindingPlace(left[i].Place, right[j].Place)
		}
		switch {
		case order < 0:
			out.Disappeared = append(out.Disappeared, left[i])
			i++
		case order > 0:
			out.Appeared = append(out.Appeared, right[j])
			j++
		default:
			out.Retained = append(out.Retained, RetainedScoreFinding{Before: left[i], After: right[j]})
			i++
			j++
		}
	}
	return out, nil
}

// MustCompareScoreFindings calls CompareScoreFindings and panics with its error.
func MustCompareScoreFindings(before, after *score.Score, opts ScoreFindingOptions) ScoreFindingsDiff {
	return must(CompareScoreFindings(before, after, opts))
}

func scoreFindingInputs(before, after *score.Score, opts ScoreFindingOptions) (ScoreFindingOptions, error) {
	for _, s := range []*score.Score{before, after} {
		if !s.IsSet() {
			return ScoreFindingOptions{}, unset("score", score.ErrUnset)
		}
	}
	if err := explicitSystem(opts.System); err != nil {
		return ScoreFindingOptions{}, err
	}
	if len(opts.Voices) < 2 {
		return ScoreFindingOptions{}, ErrPartCount
	}
	if opts.Mode != track.Exact && opts.Mode != track.PrincipalOnly {
		return ScoreFindingOptions{}, &PartError{Part: 0, Element: -1, Err: track.ErrInvalidArgument}
	}
	if len(opts.Checks) == 0 {
		return ScoreFindingOptions{}, ErrOption
	}
	var selected [FindingOverlap + 1]bool
	for _, kind := range opts.Checks {
		if kind < FindingFifths || kind > FindingOverlap {
			return ScoreFindingOptions{}, ErrOption
		}
		selected[kind] = true
	}
	opts.Checks = nil
	for kind := FindingFifths; kind <= FindingOverlap; kind++ {
		if selected[kind] {
			opts.Checks = append(opts.Checks, kind)
		}
	}
	opts.Voices = slices.Clone(opts.Voices)
	sys := *opts.System
	opts.System = &sys
	return opts, nil
}

func copyScoreSound(s score.Sound) score.Sound {
	s.Sound.Parts = slices.Clone(s.Sound.Parts)
	return s
}

func comparableScoreVoices(before, after *score.Score, voices []ScoreVoice, a, b *Analysis) (*ScoreSoundChange, error) {
	var change *ScoreSoundChange
	for i, v := range voices {
		x, y := soundingSources(a.sources[i]), soundingSources(b.sources[i])
		if len(x) != len(y) {
			return nil, incomparable("sound count")
		}
		allowed := make(map[track.Occurrence]bool)
		for j, old := range x {
			fresh := y[j]
			if !sameSpan(old.Sound.Time, fresh.Sound.Time) || !slices.Equal(old.Sound.Parts, fresh.Sound.Parts) {
				return nil, incomparable("sound span or tie occurrences")
			}
			if old.Sound.Note.Equal(fresh.Sound.Note) {
				continue
			}
			if old.Sound.Note.Cents() != fresh.Sound.Note.Cents() {
				return nil, incomparable("note correction")
			}
			if change != nil {
				return nil, incomparable("more than one changed sound")
			}
			change = &ScoreSoundChange{Voice: i, Before: copyScoreSound(old), After: copyScoreSound(fresh)}
			for _, part := range old.Sound.Parts {
				allowed[part] = true
			}
		}
		p, err := before.Part(v.Part)
		if err != nil {
			return nil, &PartError{Part: i, Element: -1, Err: err}
		}
		q, err := after.Part(v.Part)
		if err != nil {
			return nil, &PartError{Part: i, Element: -1, Err: err}
		}
		old, end, err := selectedRecord(p, v.Voice)
		if err != nil {
			return nil, &PartError{Part: i, Element: -1, Err: err}
		}
		fresh, nextEnd, err := selectedRecord(q, v.Voice)
		if err != nil {
			return nil, &PartError{Part: i, Element: -1, Err: err}
		}
		if !end.Equal(nextEnd) || len(old) != len(fresh) {
			return nil, incomparable("selected end or event count")
		}
		for j, e := range old {
			if err := comparableEntry(e, fresh[j], allowed); err != nil {
				return nil, err
			}
		}
	}
	return change, nil
}

func scoreFindingAtoms(a *Analysis, opts ScoreFindingOptions) ([]ScoreFinding, error) {
	var out []ScoreFinding
	for _, kind := range opts.Checks {
		switch kind {
		case FindingFifths, FindingOctaves:
			perfect := PerfectFifths
			if kind == FindingOctaves {
				perfect = PerfectOctaves
			}
			ts, err := a.FindParallels(ParallelOptions{Perfect: perfect, Compound: opts.Compound, Unisons: kind == FindingOctaves && opts.Unisons})
			if err != nil {
				return nil, err
			}
			for _, t := range ts {
				f, err := transitionFinding(a, t, kind, OverlapNone)
				if err != nil {
					return nil, err
				}
				out = append(out, f)
			}
		case FindingCrossing:
			regions, err := a.FindCrossings()
			if err != nil {
				return nil, err
			}
			for _, region := range regions {
				for _, v := range region.Verticals {
					lower, upper, err := a.VerticalSources(v)
					if err != nil {
						return nil, err
					}
					out = append(out, ScoreFinding{
						Place:    ScoreFindingPlace{Kind: kind, Pair: v.Pair, Start: v.Start, End: v.End},
						Crossing: ScoreCrossing{Vertical: v, Sources: [2]score.Sound{lower, upper}, Region: track.Span{Start: region.Start, End: region.End}},
					})
				}
			}
		case FindingOverlap:
			overlaps, err := a.FindOverlaps()
			if err != nil {
				return nil, err
			}
			for _, overlap := range overlaps {
				for _, d := range []struct {
					direction OverlapDirection
					selected  bool
				}{
					{LowerAbovePreviousUpper, overlap.FirstAbovePreviousSecond},
					{UpperBelowPreviousLower, overlap.SecondBelowPreviousFirst},
				} {
					if !d.selected {
						continue
					}
					f, err := transitionFinding(a, overlap.Transition, kind, d.direction)
					if err != nil {
						return nil, err
					}
					out = append(out, f)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b ScoreFinding) int { return compareFindingPlace(a.Place, b.Place) })
	return out, nil
}

func transitionFinding(a *Analysis, t Transition, kind ScoreFindingKind, direction OverlapDirection) (ScoreFinding, error) {
	sourced, err := sourceTransition(a, t)
	if err != nil {
		return ScoreFinding{}, err
	}
	return ScoreFinding{
		Place:      ScoreFindingPlace{Kind: kind, Pair: t.From.Pair, Start: t.From.Start, End: t.To.Start, Direction: direction},
		Transition: sourced,
	}, nil
}

func compareFindingPlace(a, b ScoreFindingPlace) int {
	if c := a.Start.Compare(b.Start); c != 0 {
		return c
	}
	if c := a.End.Compare(b.End); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Pair.First, b.Pair.First); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Pair.Second, b.Pair.Second); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
		return c
	}
	return cmp.Compare(a.Direction, b.Direction)
}
