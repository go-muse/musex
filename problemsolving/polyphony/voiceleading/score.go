package voiceleading

import (
	"errors"
	"slices"

	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"
)

var (
	// ErrNoScore indicates an analysis or melody built from plain lines.
	ErrNoScore = errors.New("voiceleading: no score sources")
	// ErrSourceMismatch indicates a record that does not match the selected slot.
	ErrSourceMismatch = errors.New("voiceleading: finding does not match the score analysis")
)

// ScoreVoice selects a recorded voice within one participation in a score.
// The same track can participate more than once.
type ScoreVoice struct {
	Part  score.PartID
	Voice track.VoiceID
}

// lineSources is indexed by element, including rests. A nil slice identifies
// a plain line, distinct from an empty line extracted from a score.
type lineSources []score.Sound

func (v ScoreVoice) extract(part *track.Track, mode track.LineMode) (*voice.Line, lineSources, error) {
	line, sounds, err := part.ExtractSoundLine(v.Voice, mode)
	if err != nil {
		return nil, nil, err
	}
	if line.MustSoundCount() != len(sounds) {
		return nil, nil, ErrSourceMismatch
	}
	sources := make(lineSources, line.MustLen())
	for i := range sources {
		n, sounding := line.MustElement(i).MustNote()
		if !sounding {
			continue
		}
		s := sounds[0]
		sounds = sounds[1:]
		if !n.Equal(s.Note) || !line.MustStartOf(i).Equal(s.Time.Start) || !line.MustEndOf(i).Equal(s.Time.End) {
			return nil, nil, ErrSourceMismatch
		}
		sources[i] = score.Sound{Part: v.Part, Sound: s}
	}
	return line, sources, nil
}

// AnalyzeScore applies Analyze to at least two distinct score voices in
// caller order. Each input slot selects one monophonic line. track.Exact
// rejects grace events and track.PrincipalOnly skips them. Neither splits
// chords. See track.Track.ExtractSoundLine for rests, gaps and tied values.
// Addresses refer to this version of the score, in written musical time.
func AnalyzeScore(s *score.Score, voices []ScoreVoice, mode track.LineMode, opts Options) (*Analysis, error) {
	if len(voices) < 2 {
		return nil, ErrPartCount
	}
	lines := make([]*voice.Line, len(voices))
	sources := make([]lineSources, len(voices))
	seen := make(map[ScoreVoice]bool, len(voices))
	parts := make(map[score.PartID]*track.Track)
	for i, v := range voices {
		if seen[v] {
			return nil, &PartError{Part: i, Element: -1, Err: ErrPart}
		}
		seen[v] = true
		p := parts[v.Part]
		var err error
		if p == nil {
			p, err = s.Part(v.Part)
			if err != nil {
				return nil, &PartError{Part: i, Element: -1, Err: err}
			}
			parts[v.Part] = p
		}
		lines[i], sources[i], err = v.extract(p, mode)
		if err != nil {
			return nil, &PartError{Part: i, Element: -1, Err: err}
		}
	}
	a, err := Analyze(lines, opts)
	if err != nil {
		return nil, err
	}
	a.sources = sources
	return a, nil
}

// MustAnalyzeScore is like AnalyzeScore but panics with its error.
func MustAnalyzeScore(s *score.Score, voices []ScoreVoice, mode track.LineMode, opts Options) *Analysis {
	return must(AnalyzeScore(s, voices, mode, opts))
}

// NewScoreMelody applies NewMelody to one selected score voice, retaining
// the source occurrences for moves and melodic assessments.
func NewScoreMelody(s *score.Score, v ScoreVoice, mode track.LineMode, sys *system.System) (*Melody, error) {
	p, err := s.Part(v.Part)
	if err != nil {
		return nil, &PartError{Part: 0, Element: -1, Err: err}
	}
	line, sources, err := v.extract(p, mode)
	if err != nil {
		return nil, &PartError{Part: 0, Element: -1, Err: err}
	}
	m, err := NewMelody(line, sys)
	if err != nil {
		return nil, err
	}
	m.sources = sources
	return m, nil
}

// MustNewScoreMelody is like NewScoreMelody but panics with its error.
func MustNewScoreMelody(s *score.Score, v ScoreVoice, mode track.LineMode, sys *system.System) *Melody {
	return must(NewScoreMelody(s, v, mode, sys))
}

func (sources lineSources) lookup(elements []ElementAt, e ElementAt) (score.Sound, bool, error) {
	if sources == nil {
		return score.Sound{}, false, ErrNoScore
	}
	if e.Index < 0 || e.Index >= len(elements) || !equalElement(elements[e.Index], e) {
		return score.Sound{}, false, ErrSourceMismatch
	}
	if !e.Element.IsSound() {
		return score.Sound{}, false, nil
	}
	return sources.copySound(e.Index), true, nil
}

func (sources lineSources) copySound(index int) score.Sound {
	s := sources[index]
	s.Sound.Parts = slices.Clone(s.Sound.Parts)
	return s
}

// Source looks up an element of a finding by input slot and full element
// record. It returns the entire sustained sound with a fresh slice of all
// occurrences, or zero, false, nil for a rest or gap. Equal records resolve
// in the selected slot of this snapshot. No score identity is inferred.
func (a *Analysis) Source(part int, e ElementAt) (score.Sound, bool, error) {
	if err := a.check(); err != nil {
		return score.Sound{}, false, err
	}
	if part < 0 || part >= len(a.parts) {
		return score.Sound{}, false, ErrPart
	}
	if a.sources == nil {
		return score.Sound{}, false, ErrNoScore
	}
	return a.sources[part].lookup(a.parts[part], e)
}

// MustSource is like Source but panics with its error.
func (a *Analysis) MustSource(part int, e ElementAt) (score.Sound, bool) {
	return must2(a.Source(part, e))
}

// Source resolves an element from this melody, including either endpoint
// of a Move. The result follows Analysis.Source's ownership and rest rules.
func (m *Melody) Source(e ElementAt) (score.Sound, bool, error) {
	if err := m.check(); err != nil {
		return score.Sound{}, false, err
	}
	return m.sources.lookup(m.elements, e)
}

// MustSource is like Source but panics with its error.
func (m *Melody) MustSource(e ElementAt) (score.Sound, bool) { return must2(m.Source(e)) }

// VerticalSources resolves both slots of a vertical from this analysis.
// Apply it to From and To for a transition, or to each vertical in a
// crossing. A resting slot returns a zero score.Sound. Each sounding slot
// retains its full time span, even across several pairwise verticals.
func (a *Analysis) VerticalSources(v Vertical) (score.Sound, score.Sound, error) {
	current, ok, err := a.VerticalAt(v.Pair, v.Start)
	if err != nil {
		return score.Sound{}, score.Sound{}, err
	}
	if a.sources == nil {
		return score.Sound{}, score.Sound{}, ErrNoScore
	}
	if !ok || !equalVertical(current, v) {
		return score.Sound{}, score.Sound{}, ErrSourceMismatch
	}
	return a.sources[v.Pair.First].copySound(v.First.Index), a.sources[v.Pair.Second].copySound(v.Second.Index), nil
}

// MustVerticalSources is like VerticalSources but panics with its error.
func (a *Analysis) MustVerticalSources(v Vertical) (score.Sound, score.Sound) {
	return must2(a.VerticalSources(v))
}
