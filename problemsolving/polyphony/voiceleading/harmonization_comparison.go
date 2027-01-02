package voiceleading

import (
	"errors"
	"math"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/system"
)

func harmonizationErr(variant int, id, metric string, p, to, voice int, pair Pair, err error) *HarmonizationError {
	return &HarmonizationError{Variant: variant, ID: id, Metric: metric, Position: p, ToPosition: to, Voice: voice, Pair: pair, Err: err}
}
func harmonizationInput(variant int, id string, p, voice int, err error) *HarmonizationError {
	return harmonizationErr(variant, id, "input", p, p, voice, Pair{-1, -1}, err)
}

// CompareHarmonizations compares complete chains without searching or ranking.
// It validates all common options, pins, and variants before measuring any
// totals. Movement, selected rule atoms, and equally weighted ScoreNotes
// values are independent; deltas subtract the first variant. It never sorts
// voices, reads settings, performs I/O, or changes inputs.
//
// System must explicitly be valid with twelve classes and chromatic unit 1;
// Profile must be set, Order must be LowToHigh, and checks must be known.
// IDs must be nonempty/unique, chains nonempty and equally shaped, and every
// chord must have at least two octave-bearing notes admitted by System.
// Pins must have unique nonnegative addresses and match all variants by
// Note.Equal. All failures return nil and *HarmonizationError, preserving
// underlying causes; no partial rows escape. Unrepresentable totals and
// non-finite sonance arithmetic return ErrComparisonOutOfRange. Empty input
// with valid options returns a set empty report. Input containers and the
// system wrapper may be changed after return without changing the snapshot.
func CompareHarmonizations(variants []Harmonization, opts HarmonizationOptions) (*HarmonizationComparison, error) {
	o, err := harmonizationOptions(opts)
	if err != nil {
		return nil, err
	}
	rows, err := harmonizationInputs(variants, o)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if err := measureHarmonization(&rows[i], i, o); err != nil {
			return nil, err
		}
	}
	for i := 1; i < len(rows); i++ {
		r, base := &rows[i], &rows[0]
		r.Delta = HarmonizationMetrics{Movement: r.Totals.Movement - base.Totals.Movement, Findings: r.Totals.Findings - base.Totals.Findings, Sonance: r.Totals.Sonance - base.Totals.Sonance}
		if !harmonizationFinite(r.Delta.Sonance) {
			return nil, harmonizationErr(i, r.ID, "sonance-delta", -1, -1, -1, Pair{-1, -1}, ErrComparisonOutOfRange)
		}
		for j := range r.Counts {
			r.Counts[j].Delta = r.Counts[j].Count - base.Counts[j].Count
		}
	}
	return &HarmonizationComparison{set: true, opts: o, rows: rows}, nil
}

// MustCompareHarmonizations is like CompareHarmonizations but panics with its error.
func MustCompareHarmonizations(variants []Harmonization, opts HarmonizationOptions) *HarmonizationComparison {
	return must(CompareHarmonizations(variants, opts))
}
func harmonizationOptions(o HarmonizationOptions) (HarmonizationOptions, error) {
	bad := func(err error) (HarmonizationOptions, error) {
		return HarmonizationOptions{}, harmonizationInput(-1, "", -1, -1, err)
	}
	switch {
	case o.System == nil:
		return bad(ErrNoSystem)
	case !o.System.IsValid():
		return bad(unset("system", system.ErrInvalid))
	case o.System.Classes() != 12 || o.System.Chromatic() != 1:
		return bad(sonance.ErrUnsupportedSystem)
	case !o.Profile.IsValid():
		return bad(sonance.ErrUnset)
	case o.Order != LowToHigh:
		return bad(ErrNoOrder)
	}
	var checks [FindingOverlap + 1]bool
	for _, k := range o.Checks {
		if k < FindingFifths || k > FindingOverlap {
			return bad(ErrOption)
		}
		checks[k] = true
	}
	o = copyHarmonizationOptions(o)
	o.Checks = []ScoreFindingKind{}
	for k := FindingFifths; k <= FindingOverlap; k++ {
		if checks[k] {
			o.Checks = append(o.Checks, k)
		}
	}
	seen := map[[2]int]bool{}
	for _, pin := range o.Pins {
		addr := [2]int{pin.Position, pin.Voice}
		var err error
		switch {
		case pin.Position < 0 || pin.Voice < 0 || seen[addr]:
			err = ErrOption
		default:
			err = harmonizationNote(o.System, pin.Note)
		}
		if err != nil {
			return HarmonizationOptions{}, harmonizationInput(-1, "", pin.Position, pin.Voice, err)
		}
		seen[addr] = true
	}
	return o, nil
}
func harmonizationNote(sys *system.System, n note.Note) error {
	if !n.IsValid() {
		return unset("note", note.ErrUnset)
	}
	if !n.HasOctave() {
		return ErrNoOctave
	}
	return admit(sys, n.Spelling())
}
func harmonizationInputs(variants []Harmonization, o HarmonizationOptions) ([]HarmonizationRow, error) {
	rows := make([]HarmonizationRow, len(variants))
	seen := map[string]bool{}
	positions, voices := 0, 0
	for i, v := range variants {
		fail := func(p, k int, e error) ([]HarmonizationRow, error) { return nil, harmonizationInput(i, v.ID, p, k, e) }
		if v.ID == "" || seen[v.ID] {
			return fail(-1, -1, ErrOption)
		}
		seen[v.ID] = true
		if len(v.Chords) == 0 {
			return fail(-1, -1, ErrEmpty)
		}
		if i == 0 {
			positions = len(v.Chords)
		} else if len(v.Chords) != positions {
			return fail(-1, -1, ErrIncomparable)
		}
		r := &rows[i]
		r.ID = v.ID
		r.Sonorities = make([]*Sonority, positions)
		for p, ch := range v.Chords {
			if !ch.IsValid() {
				return fail(p, -1, unset("chord", chord.ErrUnset))
			}
			ns := ch.Notes()
			if i == 0 && p == 0 {
				voices = len(ns)
				if voices < 2 {
					return fail(p, -1, ErrPartCount)
				}
			} else if len(ns) != voices {
				return fail(p, -1, ErrVoiceCount)
			}
			for k, n := range ns {
				if err := harmonizationNote(o.System, n); err != nil {
					return fail(p, k, err)
				}
			}
			s, err := NewSonority(ch, o.System)
			if err != nil {
				k := -1
				if ce, ok := errors.AsType[*ChordError](err); ok {
					k = ce.Note
				}
				return fail(p, k, err)
			}
			r.Sonorities[p] = s
		}
	}
	if len(rows) > 0 {
		for _, pin := range o.Pins {
			if pin.Position >= positions || pin.Voice >= voices {
				return nil, harmonizationInput(-1, "", pin.Position, pin.Voice, ErrOption)
			}
		}
		for i, r := range rows {
			for _, pin := range o.Pins {
				if !r.Sonorities[pin.Position].notes[pin.Voice].Equal(pin.Note) {
					return nil, harmonizationInput(i, r.ID, pin.Position, pin.Voice, ErrIncomparable)
				}
			}
		}
	}
	return rows, nil
}
func harmonizationFinite(v float64) bool { return !math.IsInf(v, 0) && !math.IsNaN(v) }
