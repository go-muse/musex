package voiceleading

import (
	"errors"
	"slices"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/system"
)

// FillRequest describes voices in bass-to-top order with exactly one unset
// note at Voice. Expected supplies spellings, Candidates supplies complete
// notes, and System is mandatory. DistanceUnset disables distance checking.
// Input containers are neither changed nor retained. Notes preserve their
// settings sources, which are never read by the operation.
type FillRequest struct {
	Notes      []note.Note
	Voice      int
	Expected   chord.Chord
	Candidates []note.Note
	System     *system.System
	Distances  DistanceNorm
}

// VoiceCompletion contains one candidate and its complete measured sonority.
// CandidateIndex is the first equal candidate's original index. Each result
// owns its Sonority wrapper; copying a result follows ordinary Go aliasing.
type VoiceCompletion struct {
	CandidateIndex int
	Note           note.Note
	Sonority       *Sonority
}

func explicitSystem(sys *system.System) error {
	if sys == nil {
		return ErrNoSystem
	}
	if !sys.IsValid() {
		return unset("system", system.ErrInvalid)
	}
	return nil
}

func operationNote(sys *system.System, n note.Note, octave bool) error {
	if !n.IsValid() {
		return unset("note", note.ErrUnset)
	}
	if octave && !n.HasOctave() {
		return ErrNoOctave
	}
	return admit(sys, n.Spelling())
}

func operationNorm(norm DistanceNorm, voices int, checkVoices bool) error {
	if norm.Rule == DistanceUnset {
		if len(norm.Limits) != 0 {
			return ErrOption
		}
		return nil
	}
	text, err := validateNorm(norm)
	if err != nil {
		return err
	}
	if checkVoices {
		if !text.fitsVoices(voices) {
			return ErrOption
		}
		if _, ok := text.pairLimits(norm, voices); !ok {
			return ErrOption
		}
	}
	return nil
}

func operationDistances(s *Sonority, norm DistanceNorm) (bool, error) {
	if norm.Rule == DistanceUnset {
		return true, nil
	}
	a, err := s.CheckDistances(norm)
	if err != nil {
		return false, err
	}
	return a.Applicable && len(a.Violations) == 0, nil
}

// FillVoice enumerates the distinct supplied candidates that complete the
// expected spellings without crossings or distance violations. Unisons are
// allowed. All inputs and candidate measurements are checked before filtering;
// an error returns no partial solutions. Equal notes collapse in input order,
// preserving the first occurrence's sources and cents without reading sources.
// Invalid shape/norm gives ErrOption; note errors carry ChordError indices
// 0 (Notes), 1 (Expected), or 2 (Candidates), and dependency causes survive.
func FillVoice(req FillRequest) ([]VoiceCompletion, error) {
	if len(req.Notes) < 2 || req.Voice < 0 || req.Voice >= len(req.Notes) || req.Notes[req.Voice].IsValid() {
		return nil, ErrOption
	}
	for i, n := range req.Notes {
		if i != req.Voice && !n.IsValid() {
			return nil, ErrOption
		}
	}
	if err := explicitSystem(req.System); err != nil {
		return nil, err
	}
	if !req.Expected.IsValid() {
		return nil, chordErr(1, -1, unset("expected", chord.ErrUnset))
	}
	if req.Expected.IsEmpty() {
		return nil, chordErr(1, -1, ErrOption)
	}
	if err := operationNorm(req.Distances, len(req.Notes), true); err != nil {
		return nil, err
	}
	for i, n := range req.Notes {
		if i != req.Voice {
			if err := operationNote(req.System, n, true); err != nil {
				return nil, chordErr(0, i, err)
			}
		}
	}
	for i, ns := range [][]note.Note{req.Expected.Notes(), req.Candidates} {
		for j, n := range ns {
			if err := operationNote(req.System, n, i == 1); err != nil {
				return nil, chordErr(i+1, j, err)
			}
		}
	}
	// Snapshot the system wrapper as well as each mutable result wrapper.
	sys := *req.System
	measured := make([]VoiceCompletion, len(req.Candidates))
	for i, n := range req.Candidates {
		ns := slices.Clone(req.Notes)
		ns[req.Voice] = n
		s, err := NewSonority(chord.MustNew(ns...), &sys)
		if err != nil {
			return nil, chordErr(2, i, err)
		}
		measured[i] = VoiceCompletion{CandidateIndex: i, Note: n, Sonority: s}
	}
	var out []VoiceCompletion
	for _, candidate := range measured {
		s := candidate.Sonority
		d, err := s.Doublings(BySpelling, req.Expected)
		if err != nil {
			return nil, err
		}
		fits, err := operationDistances(s, req.Distances)
		if err != nil {
			return nil, err
		}
		if !d.Complete || len(d.Extra) != 0 || len(s.crossed()) != 0 || !fits {
			continue
		}
		if !slices.ContainsFunc(out, func(c VoiceCompletion) bool { return c.Note.Equal(candidate.Note) }) {
			out = append(out, candidate)
		}
	}
	return out, nil
}

// MustFillVoice is like FillVoice but panics with its error.
func MustFillVoice(req FillRequest) []VoiceCompletion { return must(FillVoice(req)) }

// remapChordError retains dependency causes while assigning the operation's
// flat argument index. It does not expose a false nested chord index.
func remapChordError(index int, err error) error {
	if e, ok := errors.AsType[*ChordError](err); ok {
		return chordErr(index, e.Note, e.Err)
	}
	return chordErr(index, -1, err)
}
