package musicxml

import (
	"errors"
	"math"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/tuplet"
)

// errNotPositive is the cause of divisions or a duration that is not
// positive.
var errNotPositive = errors.New("format/musicxml: value is not positive")

// errNegative is the cause of a negative tempo of a sound.
var errNegative = errors.New("format/musicxml: value is negative")

// toInt converts an integer of the document to int; it returns ErrOutOfRange
// for a value outside int.
func toInt[T ~int64 | ~uint64](x T) (int, error) {
	if x < 0 {
		if int64(x) < math.MinInt {
			return 0, refuse(ErrOutOfRange, nil)
		}
		return int(x), nil
	}
	if uint64(x) > math.MaxInt {
		return 0, refuse(ErrOutOfRange, nil)
	}
	return int(x), nil
}

// fractionInts returns the numerator and the denominator of f as ints; it
// returns ErrOutOfRange when they do not fit.
func fractionInts(f fraction.Fraction) (num, den int, err error) {
	n, ok := f.Numerator()
	if !ok {
		return 0, 0, refuse(ErrOutOfRange, nil)
	}
	d, ok := f.Denominator()
	if !ok {
		return 0, 0, refuse(ErrOutOfRange, nil)
	}
	return n, d, nil
}

// refuse returns a new refusal of kind kind with the cause cause and no place.
func refuse(kind, cause error) *Error {
	return &Error{Kind: kind, Cause: cause}
}

// fromMusex returns the refusal for the error err of a musex package: the
// refusal of the import itself when err is one, ErrOutOfRange for a value out
// of the range of a package and ErrRejected otherwise.
func fromMusex(err error) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		return e
	}
	if outOfRange(err) {
		return refuse(ErrOutOfRange, err)
	}
	return refuse(ErrRejected, err)
}

// outOfRange reports whether err is a range error of a musex package.
func outOfRange(err error) bool {
	for _, target := range []error{
		fraction.ErrOutOfRange,
		duration.ErrOutOfRange,
		meter.ErrOutOfRange,
		measure.ErrOutOfRange,
		alteration.ErrOutOfRange,
		cents.ErrOutOfRange,
		note.ErrOutOfRange,
		tuplet.ErrOutOfRange,
		tempo.ErrOutOfRange,
		tempomap.ErrOutOfRange,
		score.ErrOutOfRange,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
