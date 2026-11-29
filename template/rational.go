package template

import (
	"errors"
	"math/big"

	"github.com/go-muse/musex/common/fraction"
)

// rational is an exact rational number. It holds a fraction.Fraction while the
// value fits there and an immutable *big.Rat only when it does not, so long
// accumulations with many coprime denominators stay exact. The zero value is
// invalid; zeroRational, fractionRational, and the operations below create
// values.
type rational struct {
	fast fraction.Fraction
	// slow is non-nil exactly when the value is not representable as a
	// fraction.Fraction. It is never modified after creation, so copies may
	// share it.
	slow *big.Rat
}

func zeroRational() rational { return rational{fast: fraction.Zero()} }

func fractionRational(f fraction.Fraction) rational { return rational{fast: f} }

// bigRational takes ownership of r and returns the fast form when it fits.
func bigRational(r *big.Rat) rational {
	if f, err := fraction.FromBigRat(r); err == nil {
		return rational{fast: f}
	}
	return rational{slow: r}
}

// bigValue returns r as a *big.Rat that the caller must not modify.
func (r rational) bigValue() *big.Rat {
	if r.slow != nil {
		return r.slow
	}
	value, ok := r.fast.BigRat()
	if !ok {
		panic("template: internal invariant violated: unset rational")
	}
	return value
}

// fastResult returns the result of a fast operation, or false when the
// result needs the slow form. Any other failure breaks an invariant.
func fastResult(f fraction.Fraction, err error) (rational, bool) {
	if err == nil {
		return rational{fast: f}, true
	}
	if errors.Is(err, fraction.ErrOutOfRange) {
		return rational{}, false
	}
	panic("template: internal invariant violated: " + err.Error())
}

func (r rational) add(other rational) rational {
	if r.slow == nil && other.slow == nil {
		if result, ok := fastResult(r.fast.Add(other.fast)); ok {
			return result
		}
	}
	return bigRational(new(big.Rat).Add(r.bigValue(), other.bigValue()))
}

func (r rational) sub(other rational) rational {
	if r.slow == nil && other.slow == nil {
		if result, ok := fastResult(r.fast.Sub(other.fast)); ok {
			return result
		}
	}
	return bigRational(new(big.Rat).Sub(r.bigValue(), other.bigValue()))
}

func (r rational) mulInt(n int) rational {
	if r.slow == nil {
		if result, ok := fastResult(r.fast.MulInt(n)); ok {
			return result
		}
	}
	return bigRational(new(big.Rat).Mul(r.bigValue(), new(big.Rat).SetInt64(int64(n))))
}

// neg keeps the form: the range of fraction.Fraction is symmetric.
func (r rational) neg() rational {
	if r.slow == nil {
		return rational{fast: r.fast.MustNeg()}
	}
	return rational{slow: new(big.Rat).Neg(r.slow)}
}

func (r rational) abs() rational {
	if r.sign() < 0 {
		return r.neg()
	}
	return r
}

func (r rational) sign() int {
	if r.slow != nil {
		return r.slow.Sign()
	}
	return r.fast.Sign()
}

// equal relies on the invariant: a fast and a slow value always differ.
func (r rational) equal(other rational) bool {
	switch {
	case r.slow == nil && other.slow == nil:
		return r.fast.Equal(other.fast)
	case r.slow != nil && other.slow != nil:
		return r.slow.Cmp(other.slow) == 0
	default:
		return false
	}
}
