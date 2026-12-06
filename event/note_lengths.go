package event

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
)

// ErrNoteLengths reports incompatible individual note lengths.
var ErrNoteLengths = errors.New("event: incompatible note lengths")

// NoteLengths returns independent lengths of note occurrences, in content order.
func (e *Event) NoteLengths() ([]fraction.Fraction, error) {
	if !e.IsSet() {
		return nil, ErrUnset
	}
	if len(e.noteLengths) > 0 {
		return slices.Clone(e.noteLengths), nil
	}
	out := make([]fraction.Fraction, e.content.noteCount())
	if len(out) == 0 {
		return out, nil
	}
	length, err := e.Length()
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i] = length
	}
	return out, nil
}

// MustNoteLengths panics with the error returned by NoteLengths.
func (e *Event) MustNoteLengths() []fraction.Fraction { return must(e.NoteLengths()) }

// WithNoteLengths sets absolute lengths inside the occupied chord duration.
// An empty list resets the setting. The receiver and inputs remain unchanged.
func (e *Event) WithNoteLengths(lengths ...duration.Duration) (*Event, error) {
	if !e.IsSet() {
		return nil, ErrUnset
	}
	out := *e
	out.noteLengths = nil
	if len(lengths) == 0 {
		return &out, nil
	}
	if e.Kind() != KindChord || e.marks.Grace || len(lengths) != e.content.noteCount() {
		return nil, ErrNoteLengths
	}
	occupied := e.MustLength()
	values := make([]fraction.Fraction, len(lengths))
	full := true
	for i, d := range lengths {
		f, err := d.Fraction()
		if err != nil {
			return nil, fmt.Errorf("%w: slot %d: %w", ErrNoteLengths, i, err)
		}
		if f.Greater(occupied) {
			return nil, ErrNoteLengths
		}
		values[i] = f
		full = full && f.Equal(occupied)
	}
	if !full {
		out.noteLengths = values
	}
	return &out, nil
}

// MustWithNoteLengths panics with the error returned by WithNoteLengths.
func (e *Event) MustWithNoteLengths(lengths ...duration.Duration) *Event {
	return must(e.WithNoteLengths(lengths...))
}
func (e *Event) preserveLengths(out *Event, err error) (*Event, error) {
	if err != nil {
		return nil, err
	}
	if len(e.noteLengths) == 0 {
		return out, nil
	}
	ds := make([]duration.Duration, len(e.noteLengths))
	for i, f := range e.noteLengths {
		ds[i] = duration.MustFromFraction(f)
	}
	return out.WithNoteLengths(ds...)
}
