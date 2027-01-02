package voiceleading

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/system"
)

// Harmonization is a named, complete chain in nominal voice order.
// IDs are compared exactly; Chords must be nonempty and equally shaped.
type Harmonization struct {
	ID     string
	Chords []chord.Chord
}

// HarmonizationPin fixes a written note at a zero-based position and voice.
// Compare notes with Note.Equal; sources are retained but never read.
type HarmonizationPin struct {
	Position, Voice int
	Note            note.Note
}

// HarmonizationOptions declares one explicit 12/1 system, LowToHigh order,
// selected checks, pair profile, and optional common pins. Empty Checks
// disables findings. Repeated checks are collapsed; repeated pin addresses
// are errors. Compound and Unisons follow FindParallels.
type HarmonizationOptions struct {
	System            *system.System
	Order             Order
	Checks            []ScoreFindingKind
	Compound, Unisons bool
	Profile           sonance.PairProfile
	Pins              []HarmonizationPin
}

// HarmonizationMetrics keeps three independent totals, or their deltas.
// It defines no overall ranking. Sonance is not rounded.
type HarmonizationMetrics struct {
	Movement system.Step
	Findings int
	Sonance  float64
}

// HarmonizationRuleCount counts one selected rule, including zero findings.
type HarmonizationRuleCount struct {
	Kind         ScoreFindingKind
	Count, Delta int
}

// HarmonizationTransition retains a complete adjacent connection.
type HarmonizationTransition struct {
	From, To   int
	Connection Connection
}

// HarmonizationFindingPlace identifies one atom, without musical time.
// For crossings From equals To; overlaps distinguish both directions.
type HarmonizationFindingPlace struct {
	Kind      ScoreFindingKind
	From, To  int
	Pair      Pair
	Direction OverlapDirection
}

// HarmonizationFinding explains an atom with complete endpoint sonorities.
// Crossing moves are zero; other moves correspond to Place.Pair.
type HarmonizationFinding struct {
	Place    HarmonizationFindingPlace
	From, To *Sonority
	Moves    [2]VoiceMove
}

// HarmonizationSonance retains ScoreNotes and all twelve contributions.
type HarmonizationSonance struct {
	Position int
	Score    sonance.Score
}

// HarmonizationRow holds an input variant and its independent measurements.
// Returned containers belong to the caller. Connections and findings point
// into this row's Sonorities; modifying a row never changes the snapshot.
type HarmonizationRow struct {
	ID            string
	Sonorities    []*Sonority
	Totals, Delta HarmonizationMetrics
	Counts        []HarmonizationRuleCount
	Transitions   []HarmonizationTransition
	Findings      []HarmonizationFinding
	Sonance       []HarmonizationSonance
}

// HarmonizationComparison is an immutable report. Its zero value and nil
// pointer are unset. Assignment shares only immutable saved data; values
// are not comparable. Concurrent readers are safe; callers synchronize
// writes to their own input and returned copies. Note sources are borrowed.
type HarmonizationComparison struct {
	set  bool
	opts HarmonizationOptions
	rows []HarmonizationRow
}

// ErrComparisonOutOfRange indicates overflow of an accumulated movement,
// counter, contribution, score, sonance total, or sonance delta.
var ErrComparisonOutOfRange = errors.New("voiceleading: comparison result out of range")

// HarmonizationError localizes a failure. Missing indices and pair members
// are -1; common options have Variant=-1 and ID="". Metric is input,
// movement, findings, sonance, or sonance-delta. Inspect the cause with
// errors.Is and the context with errors.AsType[*HarmonizationError].
type HarmonizationError struct {
	Variant              int
	ID, Metric           string
	Position, ToPosition int
	Voice                int
	Pair                 Pair
	Err                  error
}

// Error returns a nonempty diagnostic, including for nil receivers/causes.
func (e *HarmonizationError) Error() string {
	if e == nil {
		return "voiceleading: harmonization error"
	}
	return fmt.Sprintf("voiceleading: harmonization %d (%s), %s at %d->%d voice %d pair %v: %v", e.Variant, e.ID, e.Metric, e.Position, e.ToPosition, e.Voice, e.Pair, e.Err)
}

// Unwrap returns the cause, or nil for a nil receiver.
func (e *HarmonizationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// IsSet reports successful construction, including an empty comparison.
func (c *HarmonizationComparison) IsSet() bool { return c != nil && c.set }

// BaselineID returns the first ID, or "", false for empty/unset reports.
func (c *HarmonizationComparison) BaselineID() (string, bool) {
	if !c.IsSet() || len(c.rows) == 0 {
		return "", false
	}
	return c.rows[0].ID, true
}
func copyHarmonizationOptions(o HarmonizationOptions) HarmonizationOptions {
	if o.System != nil {
		s := *o.System
		o.System = &s
	}
	o.Checks = slices.Clone(o.Checks)
	o.Pins = slices.Clone(o.Pins)
	return o
}

// Options returns independent containers and a private system wrapper.
// An unset comparison returns the zero options.
func (c *HarmonizationComparison) Options() HarmonizationOptions {
	if !c.IsSet() {
		return HarmonizationOptions{}
	}
	return copyHarmonizationOptions(c.opts)
}

// Rows returns fresh containers and a separate Sonority/System wrapper for
// every position. Endpoint aliases inside each returned row are preserved.
// Immutable musical data and Score internals may be shared. An unset report
// returns nil; input order is preserved and no winner is selected.
func (c *HarmonizationComparison) Rows() []HarmonizationRow {
	if !c.IsSet() {
		return nil
	}
	rows := slices.Clone(c.rows)
	for i := range rows {
		r := &rows[i]
		r.Sonorities = slices.Clone(r.Sonorities)
		for p, s := range r.Sonorities {
			cp := *s
			sys := *s.sys
			cp.sys = &sys
			r.Sonorities[p] = &cp
		}
		r.Counts = slices.Clone(r.Counts)
		r.Sonance = slices.Clone(r.Sonance)
		r.Transitions = slices.Clone(r.Transitions)
		for j := range r.Transitions {
			t := &r.Transitions[j]
			t.Connection.From = r.Sonorities[t.From]
			t.Connection.To = r.Sonorities[t.To]
			t.Connection.Moves = slices.Clone(t.Connection.Moves)
			t.Connection.Common = slices.Clone(t.Connection.Common)
		}
		r.Findings = slices.Clone(r.Findings)
		for j := range r.Findings {
			f := &r.Findings[j]
			f.From = r.Sonorities[f.Place.From]
			f.To = r.Sonorities[f.Place.To]
		}
	}
	return rows
}
