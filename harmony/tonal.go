package harmony

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/spelling"
)

var (
	// ErrNoContext reports the absence of a tonal context.
	ErrNoContext = errors.New("harmony: no tonal context")
	// ErrInvalidTonic reports an unset or fractional tonic spelling.
	ErrInvalidTonic = errors.New("harmony: invalid tonic spelling")
	// ErrModeSize reports a mode without exactly seven degrees.
	ErrModeSize = errors.New("harmony: mode must have seven degrees")
	// ErrModeCycle reports a mode without a perfect octave cycle.
	ErrModeCycle = errors.New("harmony: mode must have a perfect octave cycle")
	// ErrDegreeSpelling reports a repeated letter among the mode's degrees.
	ErrDegreeSpelling = errors.New("harmony: repeated degree letter")
	// ErrFractionalReference reports a degree with a fractional alteration.
	ErrFractionalReference = errors.New("harmony: fractional degree spelling")
)

// TonalContext is an immutable, comparable set of seven written references
// in scale-degree order. Its zero value denotes an absent context.
type TonalContext struct {
	references [7]spelling.Spelling
}

// NewTonalContext builds a context in twelve equal semitones from tonic and
// the actual degrees of m. It checks the tonic, mode size, and cycle in that
// order, then each transposed spelling before checking for repeated letters.
func NewTonalContext(tonic spelling.Spelling, m mode.Mode) (TonalContext, error) {
	if !tonic.IsValid() || !tonic.Alteration().IsInteger() {
		return TonalContext{}, ErrInvalidTonic
	}
	var c TonalContext
	if m.Len() != len(c.references) {
		return TonalContext{}, ErrModeSize
	}
	if !m.IsOctave() {
		return TonalContext{}, ErrModeCycle
	}
	for i, offset := range m.DegreeIntervals() {
		ref, err := interval.Transpose(tonic, offset)
		if err != nil {
			return TonalContext{}, fmt.Errorf("%w: degree %d: %w", ErrRange, i+1, err)
		}
		if !ref.Alteration().IsInteger() {
			return TonalContext{}, fmt.Errorf("degree %d: %w", i+1, ErrFractionalReference)
		}
		c.references[i] = ref
	}
	for i, ref := range c.references {
		if slices.ContainsFunc(c.references[:i], ref.SameLetter) {
			return TonalContext{}, fmt.Errorf("degree %d: %w", i+1, ErrDegreeSpelling)
		}
	}
	return c, nil
}

// MustNewTonalContext is like NewTonalContext but panics with its error.
func MustNewTonalContext(tonic spelling.Spelling, m mode.Mode) TonalContext {
	c, err := NewTonalContext(tonic, m)
	if err != nil {
		panic(err)
	}
	return c
}

// IsValid reports whether c represents a tonal context.
func (c TonalContext) IsValid() bool { return c.references[0].IsValid() }

// References returns a copy of the seven spellings in scale-degree order.
// An absent context returns an array of unset spellings.
func (c TonalContext) References() [7]spelling.Spelling { return c.references }

// Equal compares the ordered references, including equality of absent contexts.
// It matches ==.
func (c TonalContext) Equal(other TonalContext) bool { return c == other }

// RootDegree locates a root by its written letter. Number is one-based and
// Alter is the signed number of semitones from Reference. The zero value
// represents an absent root.
type RootDegree struct {
	Number    int
	Reference spelling.Spelling
	Alter     int
}

// DegreeReading pairs an independent copy of a reading with its root degree
// and, when supported, its Roman-numeral label.
type DegreeReading struct {
	Reading Reading
	Degree  RootDegree
	Roman   string
}

// Interpret projects the established root of r into c and labels supported
// kinds and inversions. It returns ErrNoContext for an absent context and
// ErrUnsupportedPitch for a fractional root. An unset root has no degree or
// label. The result owns independent copies of Present and Missing.
func (c TonalContext) Interpret(r Reading) (DegreeReading, error) {
	if !c.IsValid() {
		return DegreeReading{}, ErrNoContext
	}
	degree, err := c.rootDegree(r.Root)
	if err != nil {
		return DegreeReading{}, err
	}
	r.Present = slices.Clone(r.Present)
	r.Missing = slices.Clone(r.Missing)
	return DegreeReading{Reading: r, Degree: degree, Roman: romanDegree(degree, r.Kind, r.Inversion)}, nil
}

// StructureDegrees projects the established roots of s in order into a new
// slice. A rootless structure returns nil. It uses the same context and root
// validation as Interpret.
func (c TonalContext) StructureDegrees(s Structure) ([]RootDegree, error) {
	if !c.IsValid() {
		return nil, ErrNoContext
	}
	if len(s.Roots) == 0 {
		return nil, nil
	}
	degrees := make([]RootDegree, len(s.Roots))
	for i, root := range s.Roots {
		degree, err := c.rootDegree(root)
		if err != nil {
			return nil, fmt.Errorf("root %d: %w", i+1, err)
		}
		degrees[i] = degree
	}
	return degrees, nil
}

func (c TonalContext) rootDegree(root spelling.Spelling) (RootDegree, error) {
	if !root.IsValid() {
		return RootDegree{}, nil
	}
	alter, den := root.Alteration().Fraction()
	if den != 1 {
		return RootDegree{}, ErrUnsupportedPitch
	}
	for i, ref := range c.references {
		if root.SameLetter(ref) {
			refAlter, _ := ref.Alteration().Fraction()
			return RootDegree{Number: i + 1, Reference: ref, Alter: alter - refAlter}, nil
		}
	}
	return RootDegree{}, ErrDegreeSpelling
}

func romanDegree(degree RootDegree, kind string, inversion int) string {
	if degree.Number == 0 || degree.Alter < -1 || degree.Alter > 1 || inversion < 0 {
		return ""
	}
	prefix := [...]string{"♭", "", "♯"}[degree.Alter+1]
	numeral := [...]string{"I", "II", "III", "IV", "V", "VI", "VII"}[degree.Number-1]
	var sign string
	switch kind {
	case "triad-major", "seventh-major-major", "seventh-major-minor":
	case "triad-minor", "seventh-minor-minor":
		numeral = strings.ToLower(numeral)
	case "triad-diminished", "seventh-diminished":
		numeral, sign = strings.ToLower(numeral), "°"
	case "seventh-half-diminished":
		numeral, sign = strings.ToLower(numeral), "ø"
	case "triad-augmented":
		sign = "+"
	default:
		return ""
	}
	if strings.HasPrefix(kind, "seventh-") {
		suffixes := [...]string{"7", "6/5", "4/3", "4/2"}
		if inversion >= len(suffixes) {
			return ""
		}
		return prefix + numeral + sign + suffixes[inversion]
	}
	suffixes := [...]string{"", "6", "6/4"}
	if inversion >= len(suffixes) {
		return ""
	}
	return prefix + numeral + sign + suffixes[inversion]
}
