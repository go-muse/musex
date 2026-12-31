package voiceleading

import (
	"fmt"
	"math"
	"math/big"
	"slices"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/system"
)

// VoiceRange describes a voice in bass-to-top order. Range is mandatory,
// including for a fixed voice. A free voice must have an unset Note.
// Assignment copies the range and note, sharing the note's settings source.
// Use Range.Equal and Note.Equal for domain equality, rather than ==.
type VoiceRange struct {
	Range instrument.Range
	Fixed bool
	Note  note.Note
}

// FillVoicesInRangesRequest generates complete sonorities from the chord's
// spellings and each voice's inclusive range. System is mandatory; an unset
// distance norm disables distance checks. The zero request is invalid.
// Assignment shares Voices, System and distance limits. Calls neither change
// nor retain these containers and never read the notes' settings sources.
// Concurrent calls are safe when callers do not modify their inputs.
type FillVoicesInRangesRequest struct {
	Voices    []VoiceRange
	Chord     chord.Chord
	System    *system.System
	Distances DistanceNorm
}

// VoiceRangeError locates an input or generated domain before completion.
// A coordinate of -1 means that coordinate does not apply. Err retains the
// dependency's cause. Use errors.Is and errors.AsType to inspect errors.
type VoiceRangeError struct {
	Voice  int
	Sample int
	Err    error
}

// Error is safe for nil receivers and nil causes.
func (e *VoiceRangeError) Error() string {
	if e == nil {
		return "voiceleading: voice range error"
	}
	return fmt.Sprintf("voiceleading: voice %d sample %d: %v", e.Voice, e.Sample, e.Err)
}

// Unwrap returns exactly Err, or nil for a nil receiver.
func (e *VoiceRangeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func rangeError(v, i int, err error) error { return &VoiceRangeError{Voice: v, Sample: i, Err: err} }

// FillVoicesInRanges enumerates all distinct complete sonorities without
// crossings, with exactly the requested spellings and no distance violations.
// Samples retain their spelling, correction and source; only their positional
// octave changes. Domains follow sample order, then ascending octave, with
// equal candidates collapsed to their first occurrence. Choices indexes those
// canonical domains. The lowest free voice changes slowest. Each result owns
// its Choices, Sonority and System wrappers; note sources remain shared.
//
// Validation checks shapes, System, Chord, norm, fixed notes, all samples,
// ranges and fixed membership, then exact domain sizes before materialization.
// Empty domains and fixed notes outside ranges do not mask later errors.
// Every complete combination is measured before filtering. Errors return nil
// results, with VoiceRangeError before completion and CompletionError during
// completion. A valid request can have no solutions. No search limit is used;
// large finite domains can require substantial memory and computation.
func FillVoicesInRanges(req FillVoicesInRangesRequest) ([]SonorityCompletion, error) {
	if err := validateRanges(req); err != nil {
		return nil, err
	}
	inside := true
	for v, voice := range req.Voices {
		if voice.Fixed {
			ok, err := voice.Range.Contains(req.System, voice.Note.MustPitch())
			if err != nil {
				return nil, rangeError(v, -1, err)
			}
			inside = inside && ok
		}
	}
	samples := req.Chord.Notes()
	indices := distinctRangeSamples(samples)
	// Count every domain before allocating any, including when another is empty.
	for v, voice := range req.Voices {
		if voice.Fixed {
			continue
		}
		total := new(big.Int)
		for _, i := range indices {
			count, err := rangeSampleCount(voice.Range, req.System, samples[i])
			if err != nil {
				return nil, rangeError(v, i, err)
			}
			total.Add(total, count)
			if total.Cmp(big.NewInt(math.MaxInt)) > 0 {
				return nil, rangeError(v, i, system.ErrOutOfRange)
			}
		}
	}
	domains := make([]VoiceDomain, len(req.Voices))
	for v, voice := range req.Voices {
		domains[v] = VoiceDomain{Fixed: voice.Fixed, Note: voice.Note}
		if voice.Fixed {
			continue
		}
		for _, i := range indices {
			sample := samples[i]
			if err := sample.SetOctave(voice.Range.Lower().Octave()); err != nil {
				return nil, rangeError(v, i, err)
			}
			folds, err := voice.Range.Folds(req.System, sample.MustPitch())
			if err != nil {
				return nil, rangeError(v, i, err)
			}
			for p := range folds {
				n := samples[i]
				if err := n.SetOctave(p.Octave()); err != nil {
					return nil, rangeError(v, i, err)
				}
				domains[v].Candidates = append(domains[v].Candidates, n)
			}
		}
	}
	return completeRanges(FillVoicesRequest{Voices: domains, Expected: req.Chord, System: req.System, Distances: req.Distances}, inside)
}

// MustFillVoicesInRanges is like FillVoicesInRanges but panics with its error.
func MustFillVoicesInRanges(req FillVoicesInRangesRequest) []SonorityCompletion {
	return must(FillVoicesInRanges(req))
}

func validateRanges(req FillVoicesInRangesRequest) error {
	if len(req.Voices) < 2 {
		return ErrOption
	}
	for v, voice := range req.Voices {
		if !voice.Fixed && voice.Note.IsValid() {
			return rangeError(v, -1, ErrOption)
		}
	}
	if err := explicitSystem(req.System); err != nil {
		return err
	}
	if !req.Chord.IsValid() {
		return rangeError(-1, -1, unset("chord", chord.ErrUnset))
	}
	if req.Chord.IsEmpty() {
		return rangeError(-1, -1, ErrOption)
	}
	if err := operationNorm(req.Distances, len(req.Voices), true); err != nil {
		return err
	}
	for v, voice := range req.Voices {
		if voice.Fixed {
			if err := operationNote(req.System, voice.Note, true); err != nil {
				return rangeError(v, -1, err)
			}
		}
	}
	for i, n := range req.Chord.Notes() {
		if err := operationNote(req.System, n, false); err != nil {
			return rangeError(-1, i, err)
		}
	}
	for v, voice := range req.Voices {
		if err := voice.Range.Check(req.System); err != nil {
			return rangeError(v, -1, err)
		}
	}
	return nil
}

func distinctRangeSamples(ns []note.Note) []int {
	var indices []int
	for i, n := range ns {
		if !slices.ContainsFunc(indices, func(j int) bool { return ns[j].Spelling().Equal(n.Spelling()) && ns[j].Cents().Equal(n.Cents()) }) {
			indices = append(indices, i)
		}
	}
	return indices
}

// rangeSampleCount uses positional octave bounds, never absolute positions or
// a shift from the sample's original octave. The difference is computed exactly.
func rangeSampleCount(r instrument.Range, sys *system.System, n note.Note) (*big.Int, error) {
	if err := n.SetOctave(r.Lower().Octave()); err != nil {
		return nil, err
	}
	folds, err := r.Folds(sys, n.MustPitch())
	if err != nil {
		return nil, err
	}
	first := 0
	found := false
	for p := range folds {
		first = p.Octave().MustASPN()
		found = true
		break
	}
	if !found {
		return new(big.Int), nil
	}
	if err := n.SetOctave(r.Upper().Octave()); err != nil {
		return nil, err
	}
	cmp, err := sys.Compare(n.MustPitch(), r.Upper())
	if err != nil {
		return nil, err
	}
	last := r.Upper().Octave().MustASPN()
	// A nonempty sequence guarantees the decrement is representable.
	if cmp > 0 {
		last--
	}
	count := new(big.Int).Sub(big.NewInt(int64(last)), big.NewInt(int64(first)))
	return count.Add(count, big.NewInt(1)), nil
}

func completeRanges(req FillVoicesRequest, inside bool) ([]SonorityCompletion, error) {
	notes := make([]note.Note, len(req.Voices))
	var choices []VoiceChoice
	for v, voice := range req.Voices {
		if voice.Fixed {
			notes[v] = voice.Note
			continue
		}
		if len(voice.Candidates) == 0 {
			return nil, nil
		}
		choices = append(choices, VoiceChoice{Voice: v})
	}
	var out []SonorityCompletion
	for {
		for _, choice := range choices {
			notes[choice.Voice] = req.Voices[choice.Voice].Candidates[choice.CandidateIndex]
		}
		s, fits, err := measureCompletion(notes, req)
		if err != nil {
			return nil, &CompletionError{Choices: slices.Clone(choices), Err: err}
		}
		if fits && inside {
			if len(out) == math.MaxInt {
				return nil, &CompletionError{Choices: slices.Clone(choices), Err: system.ErrOutOfRange}
			}
			out = append(out, SonorityCompletion{Choices: slices.Clone(choices), Sonority: s})
		}
		i := len(choices) - 1
		for ; i >= 0; i-- {
			c := &choices[i]
			c.CandidateIndex++
			if c.CandidateIndex < len(req.Voices[c.Voice].Candidates) {
				break
			}
			c.CandidateIndex = 0
		}
		if i < 0 {
			return out, nil
		}
	}
}
