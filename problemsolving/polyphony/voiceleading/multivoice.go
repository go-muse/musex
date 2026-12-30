package voiceleading

import (
	"fmt"
	"slices"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/system"
)

// VoiceDomain describes one voice in bass-to-top order. A fixed voice requires
// a complete Note and no Candidates. A free voice requires an unset Note and
// an ordered finite Candidates list; nil and empty lists provide no choices.
// Notes retain their settings sources, which FillVoices never reads.
type VoiceDomain struct {
	Fixed      bool
	Note       note.Note
	Candidates []note.Note
}

// FillVoicesRequest describes at least two voices, a nonempty expected set of
// spellings, and a mandatory explicit System. Any number of voices may be
// fixed. DistanceUnset with no Limits disables distance checking. Other norms
// must apply to the number of voices. The zero request is invalid.
//
// FillVoices neither changes nor retains the input containers. Assignment of
// this request or its VoiceDomain values follows ordinary Go slice aliasing.
// Concurrent calls are safe while the inputs and System wrapper are unchanged.
type FillVoicesRequest struct {
	Voices    []VoiceDomain
	Expected  chord.Chord
	System    *system.System
	Distances DistanceNorm
}

// VoiceChoice identifies a free voice and the first equal candidate's index
// in its original Candidates list. Both indices start at zero. This comparable
// value is meaningful as a choice only when present in a completion's Choices.
type VoiceChoice struct {
	Voice          int
	CandidateIndex int
}

// SonorityCompletion contains a measured complete sonority in bass-to-top
// order and one Choice per free voice, in increasing voice order. An all-fixed
// solution has no Choices. Each result owns its Choices, Sonority wrapper and
// System wrapper. Notes keep their original sources. Assignment shares the
// result's slices and pointers; it is not a deep copy. The zero value is not a
// solution. Musical equality uses the ordered notes' Note.Equal, not pointers.
type SonorityCompletion struct {
	Choices  []VoiceChoice
	Sonority *Sonority
}

// CompletionError identifies the complete candidate being evaluated. Choices
// owns a copy of the full vector of original free-voice indices. Err retains
// the underlying musical operation's context and cause. Assignment shares
// Choices; use errors.Is and errors.AsType to inspect the error chain.
type CompletionError struct {
	Choices []VoiceChoice
	Err     error
}

// Error returns a nonempty description, also for a nil receiver or cause.
func (e *CompletionError) Error() string {
	if e == nil {
		return "voiceleading: completion error"
	}
	return fmt.Sprintf("voiceleading: completion %v: %v", e.Choices, e.Err)
}

// Unwrap returns exactly Err, or nil for a nil receiver.
func (e *CompletionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// FillVoices enumerates every distinct complete sonority with exactly the
// expected spellings, no crossings (unisons are allowed), and no violations of
// the selected distance norm. It never generates notes or ranks solutions.
// Equal candidates collapse to their first occurrence after all original
// inputs have been validated. Results are ordered lexicographically by the
// free voices' original candidate indices, with the lowest voice changing
// slowest. There is no result limit. A valid request may have no solutions.
//
// Errors are checked in this order: voice count and domain shapes, System,
// Expected, distance norm, fixed notes, expected notes, then every original
// free candidate. ChordError identifies fixed notes by {0, voice}, expected
// notes by {1, index}, and free candidates by {2+voice, index}. Every complete
// combination is measured and checked before filtering; an operation failure
// carries CompletionError and returns nil, never partial solutions. Sources
// are preserved without being read; cents do not affect positional heights.
func FillVoices(req FillVoicesRequest) ([]SonorityCompletion, error) {
	if err := validateFillVoices(req); err != nil {
		return nil, err
	}
	notes := make([]note.Note, len(req.Voices))
	var domains [][]int
	var choices []VoiceChoice
	for v, domain := range req.Voices {
		if domain.Fixed {
			notes[v] = domain.Note
			continue
		}
		indices := distinctCandidateIndices(domain.Candidates)
		if len(indices) == 0 {
			return nil, nil
		}
		domains = append(domains, indices)
		choices = append(choices, VoiceChoice{Voice: v})
	}
	positions := make([]int, len(domains))
	var out []SonorityCompletion
	for {
		for i, indices := range domains {
			choice := &choices[i]
			choice.CandidateIndex = indices[positions[i]]
			notes[choice.Voice] = req.Voices[choice.Voice].Candidates[choice.CandidateIndex]
		}
		s, fits, err := measureCompletion(notes, req)
		if err != nil {
			return nil, &CompletionError{Choices: slices.Clone(choices), Err: err}
		}
		if fits {
			out = append(out, SonorityCompletion{Choices: slices.Clone(choices), Sonority: s})
		}
		if !nextCompletion(positions, domains) {
			return out, nil
		}
	}
}

// MustFillVoices is like FillVoices but panics with its error.
func MustFillVoices(req FillVoicesRequest) []SonorityCompletion { return must(FillVoices(req)) }

func validateFillVoices(req FillVoicesRequest) error {
	if len(req.Voices) < 2 {
		return ErrOption
	}
	for v, domain := range req.Voices {
		if domain.Fixed && len(domain.Candidates) != 0 || !domain.Fixed && domain.Note.IsValid() {
			return chordErr(0, v, ErrOption)
		}
	}
	if err := explicitSystem(req.System); err != nil {
		return err
	}
	if !req.Expected.IsValid() {
		return chordErr(1, -1, unset("expected", chord.ErrUnset))
	}
	if req.Expected.IsEmpty() {
		return chordErr(1, -1, ErrOption)
	}
	if err := operationNorm(req.Distances, len(req.Voices), true); err != nil {
		return err
	}
	for v, domain := range req.Voices {
		if domain.Fixed {
			if err := operationNote(req.System, domain.Note, true); err != nil {
				return chordErr(0, v, err)
			}
		}
	}
	for i, n := range req.Expected.Notes() {
		if err := operationNote(req.System, n, false); err != nil {
			return chordErr(1, i, err)
		}
	}
	for v, domain := range req.Voices {
		for i, n := range domain.Candidates {
			if err := operationNote(req.System, n, true); err != nil {
				return chordErr(2+v, i, err)
			}
		}
	}
	return nil
}

func distinctCandidateIndices(ns []note.Note) []int {
	var indices []int
	for i, n := range ns {
		if !slices.ContainsFunc(indices, func(first int) bool { return ns[first].Equal(n) }) {
			indices = append(indices, i)
		}
	}
	return indices
}

// nextCompletion increments a mixed-radix counter without multiplying domain
// lengths or using recursion. An empty vector represents the all-fixed case.
func nextCompletion(positions []int, domains [][]int) bool {
	for i := len(positions) - 1; i >= 0; i-- {
		positions[i]++
		if positions[i] < len(domains[i]) {
			return true
		}
		positions[i] = 0
	}
	return false
}

func measureCompletion(notes []note.Note, req FillVoicesRequest) (*Sonority, bool, error) {
	// Each completion owns a separate snapshot of the caller's system wrapper.
	sys := *req.System
	s, err := NewSonority(chord.MustNew(notes...), &sys)
	if err != nil {
		return nil, false, err
	}
	d, err := s.Doublings(BySpelling, req.Expected)
	if err != nil {
		return nil, false, err
	}
	ordered := true
	for i := 1; i < len(s.pitches); i++ {
		cmp, err := sys.Compare(s.pitches[i-1], s.pitches[i])
		if err != nil {
			return nil, false, err
		}
		if cmp > 0 {
			ordered = false
		}
	}
	fits, err := operationDistances(s, req.Distances)
	if err != nil {
		return nil, false, err
	}
	return s, d.Complete && len(d.Extra) == 0 && ordered && fits, nil
}
