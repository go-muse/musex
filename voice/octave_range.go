package voice

import (
	"fmt"
	"iter"
	"math/big"

	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/pitch"
	"github.com/go-muse/musex/system"
)

// OctaveFoldsIn returns all uniform octave placements of l in r, from lowest
// to highest, including the unchanged line when it fits. Every sound moves
// by the same whole number of octaves; names, corrections, settings sources,
// rhythm, fermatas, name and roles are preserved. Bounds are inclusive and
// compare written pitches in sys, without reading settings sources.
//
// All errors are reported before returning the sequence, in this order:
// ErrUnset for l, then sys (with system.ErrInvalid); ErrNoRange for an unset
// r; ErrNoSounds; the errors of r.Check(sys); system.ErrInadmissible in an
// *ItemError for the first inadmissible sound. An error returns a nil sequence.
// Valid inputs with no common placement return a non-nil empty sequence.
//
// The sequence snapshots the line's contents. Each traversal has independent
// state and can be repeated, nested or concurrent. Results may be retained;
// stopping a traversal immediately stops building its remaining lines. Even
// shifts larger than int are supported when the final octaves are representable.
func (l *Line) OctaveFoldsIn(sys *system.System, r instrument.Range) (iter.Seq[*Line], error) {
	if !l.IsSet() {
		return nil, errUnsetLine()
	}

	if err := checkSystem(sys); err != nil {
		return nil, err
	}

	if !r.IsValid() {
		return nil, fmt.Errorf("%w: octave placements", ErrNoRange)
	}

	sounds := l.soundIndexes()
	if len(sounds) == 0 {
		return nil, fmt.Errorf("%w: octave placements", ErrNoSounds)
	}

	if err := r.Check(sys); err != nil {
		return nil, err
	}

	// Validate every sound before an empty intersection can short-circuit.
	if err := l.checkSounds(sys, sounds); err != nil {
		return nil, err
	}

	var lower, upper big.Int

	for j, i := range sounds {
		p := l.pitchOf(i)
		first, last, ok, err := octaveFoldBounds(sys, r, p)
		if err != nil {
			return nil, err
		}

		if !ok {
			return emptyOctaveFolds, nil
		}

		var origin, lo, hi big.Int
		origin.SetInt64(int64(p.MustASPN()))
		lo.SetInt64(int64(first.MustASPN()))
		hi.SetInt64(int64(last.MustASPN()))
		lo.Sub(&lo, &origin)
		hi.Sub(&hi, &origin)

		if j == 0 || lo.Cmp(&lower) > 0 {
			lower.Set(&lo)
		}

		if j == 0 || hi.Cmp(&upper) < 0 {
			upper.Set(&hi)
		}
	}

	if lower.Cmp(&upper) > 0 {
		return emptyOctaveFolds, nil
	}

	// Line's slices are immutable. Copy the value so later assignment to the
	// caller's Line cannot change either the contents or metadata we captured.
	snapshot := *l

	return func(yield func(*Line) bool) {
		var shift, origin, target big.Int
		shift.Set(&lower)
		one := big.NewInt(1)

		for shift.Cmp(&upper) <= 0 {
			elems := append([]Element(nil), snapshot.elems...)

			for _, i := range sounds {
				origin.SetInt64(int64(snapshot.pitchOf(i).MustASPN()))
				target.Add(&origin, &shift)
				// The intersection bounds prove target is a representable
				// octave. Every sound is set; SetASPN reads no source and
				// cannot fail for a set note, including at the int limits.
				elems[i].note.MustSetASPN(int(target.Int64()))
			}

			if !yield(snapshot.withSameRhythm(elems)) {
				return
			}

			shift.Add(&shift, one)
		}
	}, nil
}

// MustOctaveFoldsIn is like OctaveFoldsIn but panics with its error.
func (l *Line) MustOctaveFoldsIn(sys *system.System, r instrument.Range) iter.Seq[*Line] {
	return must(l.OctaveFoldsIn(sys, r))
}

// octaveFoldBounds finds the extreme placements without walking the range.
// Candidates at the bound's octave fold to the corresponding extreme: there
// is no valid placement at an octave beyond the octaves of the bounds.
func octaveFoldBounds(sys *system.System, r instrument.Range, p pitch.Pitch) (pitch.Pitch, pitch.Pitch, bool, error) {
	// The pitch and both octaves are already valid, so WithOctave cannot fail.
	first, ok, err := r.Fold(sys, p.MustWithOctave(r.Lower().Octave()))
	if err != nil || !ok {
		return pitch.Pitch{}, pitch.Pitch{}, false, err
	}

	last, ok, err := r.Fold(sys, p.MustWithOctave(r.Upper().Octave()))
	if err != nil || !ok {
		return pitch.Pitch{}, pitch.Pitch{}, false, err
	}

	return first, last, true, nil
}

func emptyOctaveFolds(func(*Line) bool) {}
