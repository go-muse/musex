package mode

import (
	"cmp"
	"errors"
	"math"
	"math/big"
	"math/bits"

	"github.com/go-muse/musex/alteration"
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
		panic("mode: internal invariant violated: unset rational")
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
	panic("mode: internal invariant violated: " + err.Error())
}

func (r rational) add(other rational) rational {
	if r.slow == nil && other.slow == nil {
		if f, ok := smallAdd(r.fast, other.fast); ok {
			return rational{fast: f}
		}
		if result, ok := fastResult(r.fast.Add(other.fast)); ok {
			return result
		}
	}
	return bigRational(new(big.Rat).Add(r.bigValue(), other.bigValue()))
}

func (r rational) sub(other rational) rational {
	if r.slow == nil && other.slow == nil {
		if f, ok := smallSub(r.fast, other.fast); ok {
			return rational{fast: f}
		}
		if result, ok := fastResult(r.fast.Sub(other.fast)); ok {
			return result
		}
	}
	return bigRational(new(big.Rat).Sub(r.bigValue(), other.bigValue()))
}

func (r rational) mulInt(n int) rational {
	if r.slow == nil {
		if f, ok := smallMulInt(r.fast, n); ok {
			return rational{fast: f}
		}
		if result, ok := fastResult(r.fast.MulInt(n)); ok {
			return result
		}
	}
	return bigRational(new(big.Rat).Mul(r.bigValue(), new(big.Rat).SetInt64(int64(n))))
}

// div panics for a zero divisor, as big.Rat.Quo did; callers exclude it.
func (r rational) div(other rational) rational {
	if r.slow == nil && other.slow == nil {
		if result, ok := fastResult(r.fast.Div(other.fast)); ok {
			return result
		}
	}
	return bigRational(new(big.Rat).Quo(r.bigValue(), other.bigValue()))
}

// neg keeps the form: the range of fraction.Fraction is symmetric.
func (r rational) neg() rational {
	if r.slow == nil {
		return rational{fast: r.fast.MustNeg()}
	}
	return rational{slow: new(big.Rat).Neg(r.slow)}
}

// trunc returns the integer part, rounded toward zero. Its magnitude does not
// exceed that of r, so a fast value stays fast.
func (r rational) trunc() rational {
	if r.slow == nil {
		return rational{fast: r.fast.MustRoundToDenominator(1, fraction.RoundTrunc)}
	}
	quotient := new(big.Int).Quo(r.slow.Num(), r.slow.Denom())
	return bigRational(new(big.Rat).SetInt(quotient))
}

func (r rational) sign() int {
	if r.slow != nil {
		return r.slow.Sign()
	}
	return r.fast.Sign()
}

func (r rational) isInteger() bool {
	if r.slow != nil {
		return r.slow.IsInt()
	}
	return r.fast.IsInteger()
}

// toInt converts an integer value that fits in an int.
func (r rational) toInt() (int, bool) {
	if r.slow != nil {
		if !r.slow.IsInt() || !r.slow.Num().IsInt64() {
			return 0, false
		}
		return int(r.slow.Num().Int64()), true
	}
	return intValue(r.fast)
}

func (r rational) compare(other rational) int {
	if r.slow == nil && other.slow == nil {
		if c, ok := smallCompare(r.fast, other.fast); ok {
			return c
		}
		return r.fast.Compare(other.fast)
	}
	return r.bigValue().Cmp(other.bigValue())
}

// equal relies on the invariant: a fast and a slow value always differ.
func (r rational) equal(other rational) bool {
	switch {
	case r.slow == nil && other.slow == nil:
		return same(r.fast, other.fast)
	case r.slow != nil && other.slow != nil:
		return r.slow.Cmp(other.slow) == 0
	default:
		return false
	}
}

// alterationOf converts a final rational value to an alteration.
func alterationOf(q rational) (alteration.Alteration, error) {
	if q.slow != nil {
		num, den := q.slow.Num(), q.slow.Denom()
		if !num.IsInt64() || !den.IsInt64() {
			return alteration.Alteration{}, alteration.ErrOutOfRange
		}
		return alteration.FromFraction(int(num.Int64()), int(den.Int64()))
	}
	num, den, ok := q.fast.ReducedPair()
	if !ok {
		return alteration.Alteration{}, alteration.ErrOutOfRange
	}
	return alteration.FromFraction(num, den)
}

// alterationValue converts an alteration exactly; its denominator is
// positive, so the conversion cannot fail.
func alterationValue(a alteration.Alteration) fraction.Fraction {
	return fraction.MustNew(a.Fraction())
}

// The helpers below shortcut fraction.Fraction operations whose operands have
// stored pairs that fit in int and whose result, over the least common
// denominator for a sum or a comparison, fits in int. Such values are the
// common case here, and the general 256-bit operations cost several times
// more. A sum with one larger operand over the same stored denominator, or
// with an integer, changes only that operand's numerator (stepSum). The result
// is exact; it may be unreduced, which fraction.Fraction allows: its
// comparisons and conversions use the value, not the stored pair. Other
// operands use the fraction.Fraction operation.

func smallSum(an, bn, den int) (fraction.Fraction, bool) {
	sum := an + bn
	if (sum > an) != (bn > 0) {
		return fraction.Fraction{}, false
	}
	return fraction.MustNew(sum, den), true
}

func smallProduct(a, b int) (int, bool) {
	hi, lo := bits.Mul64(magnitude(a), magnitude(b))
	if hi != 0 || lo > math.MaxInt {
		return 0, false
	}
	if (a < 0) != (b < 0) {
		return -int(lo), true
	}
	return int(lo), true
}

func magnitude(n int) uint64 {
	if n < 0 {
		return uint64(-(n + 1)) + 1
	}
	return uint64(n)
}

// smallCommon brings two stored pairs with positive denominators to their
// least common denominator.
func smallCommon(an, ad, bn, bd int) (x, y, den int, ok bool) {
	if ad == bd {
		return an, bn, ad, true
	}
	if ad <= 0 || bd <= 0 {
		return 0, 0, 0, false
	}
	g := gcd(ad, bd)
	den, ok = smallProduct(ad/g, bd)
	if !ok {
		return 0, 0, 0, false
	}
	if x, ok = smallProduct(an, bd/g); !ok {
		return 0, 0, 0, false
	}
	if y, ok = smallProduct(bn, ad/g); !ok {
		return 0, 0, 0, false
	}
	return x, y, den, true
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// stepSum returns a + bn/bd when the stored denominator of a is bd, or bd is
// 1 and bn times that denominator fits in int. The sum then changes only the
// stored numerator of a, which fraction.Fraction.StepNumerator does without
// the general 256-bit multiplications.
func stepSum(a fraction.Fraction, bn, bd int) (fraction.Fraction, bool) {
	ad, ok := a.Denominator()
	if !ok {
		return fraction.Fraction{}, false
	}
	delta := bn
	if ad != bd {
		if bd != 1 {
			return fraction.Fraction{}, false
		}
		if delta, ok = smallProduct(bn, ad); !ok {
			return fraction.Fraction{}, false
		}
	}
	f, err := a.StepNumerator(delta)
	return f, err == nil
}

func smallAdd(a, b fraction.Fraction) (fraction.Fraction, bool) {
	an, ad, okA := a.Pair()
	bn, bd, okB := b.Pair()
	switch {
	case okA && okB:
		x, y, den, ok := smallCommon(an, ad, bn, bd)
		if !ok {
			return fraction.Fraction{}, false
		}
		return smallSum(x, y, den)
	case okB:
		return stepSum(a, bn, bd)
	case okA:
		return stepSum(b, an, ad)
	default:
		return fraction.Fraction{}, false
	}
}

func smallSub(a, b fraction.Fraction) (fraction.Fraction, bool) {
	an, ad, okA := a.Pair()
	bn, bd, okB := b.Pair()
	switch {
	case okA && okB:
		x, y, den, ok := smallCommon(an, ad, bn, bd)
		if !ok || y == math.MinInt {
			return fraction.Fraction{}, false
		}
		return smallSum(x, -y, den)
	case okB && bn != math.MinInt:
		return stepSum(a, -bn, bd)
	case okA && an != math.MinInt:
		// a − b = −(b − a); the range of fraction.Fraction is symmetric.
		f, ok := stepSum(b, -an, ad)
		if !ok {
			return fraction.Fraction{}, false
		}
		return f.MustNeg(), true
	default:
		return fraction.Fraction{}, false
	}
}

func smallMulInt(a fraction.Fraction, n int) (fraction.Fraction, bool) {
	an, ad, ok := a.Pair()
	if !ok {
		return fraction.Fraction{}, false
	}
	product, ok := smallProduct(an, n)
	if !ok {
		return fraction.Fraction{}, false
	}
	return fraction.MustNew(product, ad), true
}

func smallAddInt(a fraction.Fraction, n int) (fraction.Fraction, bool) {
	an, ad, ok := a.Pair()
	if !ok {
		return stepSum(a, n, 1)
	}
	scaled, ok := smallProduct(n, ad)
	if !ok {
		return fraction.Fraction{}, false
	}
	return smallSum(an, scaled, ad)
}

// smallCompare compares values with positive stored denominators.
func smallCompare(a, b fraction.Fraction) (int, bool) {
	an, ad, ok := a.Pair()
	if !ok || ad <= 0 {
		return 0, false
	}
	bn, bd, ok := b.Pair()
	if !ok {
		return 0, false
	}
	x, y, _, ok := smallCommon(an, ad, bn, bd)
	if !ok {
		return 0, false
	}
	return cmp.Compare(x, y), true
}

// The following operations are used only where the bounds of this package
// prove that the fraction.Fraction operation cannot fail.

func plus(a, b fraction.Fraction) fraction.Fraction {
	if f, ok := smallAdd(a, b); ok {
		return f
	}
	return a.MustAdd(b)
}

func minus(a, b fraction.Fraction) fraction.Fraction {
	if f, ok := smallSub(a, b); ok {
		return f
	}
	return a.MustSub(b)
}

func times(a fraction.Fraction, n int) fraction.Fraction {
	if f, ok := smallMulInt(a, n); ok {
		return f
	}
	return a.MustMulInt(n)
}

func plusInt(a fraction.Fraction, n int) fraction.Fraction {
	if f, ok := smallAddInt(a, n); ok {
		return f
	}
	return a.MustAddInt(n)
}

func minusInt(a fraction.Fraction, n int) fraction.Fraction {
	if n != math.MinInt {
		if f, ok := smallAddInt(a, -n); ok {
			return f
		}
	}
	return a.MustSubInt(n)
}

func same(a, b fraction.Fraction) bool {
	if c, ok := smallCompare(a, b); ok {
		return c == 0
	}
	return a.Equal(b)
}

// intValue returns the value of an integer that fits in int.
func intValue(f fraction.Fraction) (int, bool) {
	if n, d, ok := f.Pair(); ok && d == 1 {
		return n, true
	}
	return f.Int()
}
