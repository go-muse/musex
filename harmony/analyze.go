package harmony

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pcset"
	"github.com/go-muse/musex/pitch"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

var (
	// ErrInvalidTone reports an unset tone or a tone without an octave.
	ErrInvalidTone = errors.New("harmony: tone needs a written pitch")
	// ErrUnsupportedPitch reports an unsupported system, spelling or correction.
	ErrUnsupportedPitch = errors.New("harmony: unsupported pitch")
	// ErrInvalidGroup reports a negative group number.
	ErrInvalidGroup = errors.New("harmony: invalid group")
	// ErrInvalidBass reports incompatible external-bass annotations.
	ErrInvalidBass = errors.New("harmony: invalid external bass")
	// ErrRange reports an unrepresentable written pitch or interval.
	ErrRange = errors.New("harmony: pitch range exceeded")
)

// Tone is an observation in a verticality. A positive Group assigns the tone
// to an explicitly identified component. ExternalBass annotates a possible
// bass outside the upper chord.
type Tone struct {
	Note         note.Note
	Group        int
	ExternalBass bool
}

// Member is a chord degree with its exact written name.
type Member struct {
	Degree int
	Name   spelling.Spelling
}

// Reading describes one form of the verticality. Inversion is the zero-based
// index of the bass in the full formula, or -1. Empty Missing denotes a
// complete form. Empty Symbol means no confirmed canonical symbol.
type Reading struct {
	Kind             string
	Root             spelling.Spelling
	Bass             spelling.Spelling
	Inversion        int
	Present, Missing []Member
	Symbol           string
}

// Gap is a directed difference in written letter steps and semitones.
type Gap struct{ Steps, Semitones int }

// Structure describes a row or component with indices into Analysis.Tones.
// Roots contains any established candidates and Readings gives the readings of
// an individual component.
type Structure struct {
	Kind     string
	Group    int
	Indices  []int
	Gaps     []Gap
	Roots    []spelling.Spelling
	Readings []Reading
}

// Analysis holds the result of one call, with all slices owned by the caller.
// The Tones retain their original settings sources. All computed data is a
// snapshot of the written pitches at the time of the call.
type Analysis struct {
	Tones       []Tone
	BassIndices []int
	Classes     pcset.Set
	Readings    []Reading
	Structures  []Structure
}

type observation struct {
	pitch         pitch.Pitch
	index         int
	class         int
	octave        int
	writtenOctave int
	writtenLetter int
}

func (o observation) name() spelling.Spelling { return o.pitch.Spelling() }

// Analyze reads tones in sys using their written pitches. Input order is
// preserved in Tones and all indices refer to that order. An empty input is
// valid. Separate calls own independent result slices.
func Analyze(sys *system.System, tones ...Tone) (*Analysis, error) {
	traditional, err := sys.HasTraditionalLayout()
	if err != nil || !traditional {
		return nil, ErrUnsupportedPitch
	}
	observed, classes, err := observe(sys, tones)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(observed, compareObservation)
	bass := bassObservations(observed)
	external, err := externalBass(tones, bass)
	if err != nil {
		return nil, err
	}
	if len(observed) > 1 {
		if _, err := sys.Distance(observed[0].pitch, observed[len(observed)-1].pitch); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrRange, err)
		}
	}

	result := &Analysis{Tones: slices.Clone(tones), Classes: pcset.MustNew(12, classes...)}
	for _, o := range bass {
		result.BassIndices = append(result.BassIndices, o.index)
	}
	result.Readings = readVertical(observed, external)
	result.Structures = structures(observed, tones)
	return result, nil
}

// MustAnalyze is like Analyze but panics with its error.
func MustAnalyze(sys *system.System, tones ...Tone) *Analysis {
	analysis, err := Analyze(sys, tones...)
	if err != nil {
		panic(err)
	}
	return analysis
}

func observe(sys *system.System, tones []Tone) ([]observation, []int, error) {
	var observed []observation
	var classes []int
	for i, tone := range tones {
		if tone.Group < 0 {
			return nil, nil, fmt.Errorf("%w: tone %d", ErrInvalidGroup, i)
		}
		if !tone.Note.IsValid() || !tone.Note.HasOctave() {
			return nil, nil, fmt.Errorf("%w: tone %d", ErrInvalidTone, i)
		}
		p := tone.Note.MustPitch()
		if !p.IsInteger() || tone.Note.Cents().Sign() != 0 {
			return nil, nil, fmt.Errorf("%w: tone %d", ErrUnsupportedPitch, i)
		}
		class, err := sys.PitchClass(p)
		if err != nil {
			category := ErrUnsupportedPitch
			if errors.Is(err, system.ErrOutOfRange) {
				category = ErrRange
			}
			return nil, nil, fmt.Errorf("%w: tone %d: %w", category, i, err)
		}
		written, err := sys.WrittenOctave(p)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: tone %d: %w", ErrRange, i, err)
		}
		observed = append(observed, observation{p, i, class.Number(), p.Octave().MustASPN(), written.MustASPN(), sys.Boundary().DistanceUp(p.Spelling().Letter())})
		classes = append(classes, class.Number())
	}
	return observed, classes, nil
}

func compareHeight(a, b observation) int {
	if c := cmp.Compare(a.octave, b.octave); c != 0 {
		return c
	}
	return cmp.Compare(a.class, b.class)
}

func compareObservation(a, b observation) int {
	if c := compareHeight(a, b); c != 0 {
		return c
	}
	if c := a.name().Compare(b.name()); c != 0 {
		return c
	}
	return cmp.Compare(a.index, b.index)
}

func bassObservations(sorted []observation) []observation {
	if len(sorted) == 0 {
		return nil
	}
	i := 1
	for i < len(sorted) && compareHeight(sorted[0], sorted[i]) == 0 {
		i++
	}
	return sorted[:i]
}

func externalBass(tones []Tone, bass []observation) (spelling.Spelling, error) {
	var name spelling.Spelling
	for _, tone := range tones {
		if !tone.ExternalBass {
			continue
		}
		if name.IsValid() && !name.Equal(tone.Note.Spelling()) {
			return spelling.Spelling{}, ErrInvalidBass
		}
		name = tone.Note.Spelling()
	}
	if name.IsValid() && !slices.ContainsFunc(bass, func(o observation) bool { return tones[o.index].ExternalBass }) {
		return spelling.Spelling{}, ErrInvalidBass
	}
	return name, nil
}
