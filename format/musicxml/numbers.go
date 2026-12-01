package musicxml

import (
	"errors"
	"math"
	"math/big"
	"strconv"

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

// errNotFinite is the cause of a decimal value of the document that is not a
// finite number.
var errNotFinite = errors.New("format/musicxml: value is not a finite number")

// errNotPositive is the cause of divisions or a duration that is not
// positive.
var errNotPositive = errors.New("format/musicxml: value is not positive")

// errNegative is the cause of a negative tempo of a sound.
var errNegative = errors.New("format/musicxml: value is negative")

// decimal converts a decimal value of the document, which go-muse/musicxml
// keeps as a float64, to the exact fraction of its shortest decimal text that
// reads back as the same float64: 0.5 is 1/2 and 0.1 is 1/10. It returns
// ErrInconsistent for a value that is not finite and ErrOutOfRange for a value
// outside the range of common/fraction.
func decimal(x float64) (fraction.Fraction, error) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return fraction.Fraction{}, refuse(ErrInconsistent, errNotFinite)
	}
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(x, 'g', -1, 64))
	if !ok {
		return fraction.Fraction{}, refuse(ErrInconsistent, errNotFinite)
	}
	f, err := fraction.FromBigRat(r)
	if err != nil {
		return fraction.Fraction{}, refuse(ErrOutOfRange, err)
	}
	return f, nil
}

// positiveDecimal is decimal for divisions and durations, which also must be
// positive.
func positiveDecimal(x float64) (fraction.Fraction, error) {
	f, err := decimal(x)
	if err != nil {
		return f, err
	}
	if f.Sign() <= 0 {
		return fraction.Fraction{}, refuse(ErrInconsistent, errNotPositive)
	}
	return f, nil
}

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
