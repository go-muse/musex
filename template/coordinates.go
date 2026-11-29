package template

import (
	"math"
	"math/big"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/spelling"
)

// coordinates are the exact linear coordinates of an interval: a signed letter
// distance t and a signed rational chromatic distance v. Values are immutable
// and may be copied freely.
//
// The letter distance is an integer fraction.Fraction: prefixes and cycles sum
// at most 2^16 sizes below 2^63, and a place multiplies the cycle by an int,
// so t stays below 2^144 and its Must operations cannot fail. The chromatic
// distance has no such bound, because coprime denominators accumulate, and
// falls back to math/big in rational.
type coordinates struct {
	t fraction.Fraction
	v rational
}

var naturalBase = [...]int{0, 2, 4, 5, 7, 9, 11}

// smallLetters bounds the letter distances whose chromatic coordinate is
// computed in int: 12/7 of it, times an alteration denominator of at most
// 2^16, plus an alteration numerator of at most 2^40 stays below 2^63.
const smallLetters = 1 << 45

func zeroCoordinates() coordinates {
	return coordinates{t: fraction.Zero(), v: zeroRational()}
}

// coordinatesOf converts a set interval to exact coordinates.
func coordinatesOf(i interval.Interval) coordinates {
	size := i.Size()
	t := size - 1
	num, den := i.Deviation().Fraction()
	var v fraction.Fraction
	if t < smallLetters {
		v = fraction.MustNew((t/7*12+naturalBase[t%7])*den+num, den)
	} else {
		v = naturalBaseAt(size).MustAdd(fraction.MustNew(num, den))
	}
	if i.IsDescending() {
		t = -t
		v = v.MustNeg()
	}
	return coordinates{t: fraction.FromInt(t), v: fractionRational(v)}
}

// naturalBaseAt returns the exact chromatic coordinate of the basic kind of n.
func naturalBaseAt(n int) fraction.Fraction {
	octaves, remainder := (n-1)/7, (n-1)%7
	if octaves <= (math.MaxInt-naturalBase[remainder])/12 {
		return fraction.FromInt(octaves*12 + naturalBase[remainder])
	}
	return fraction.FromInt(octaves).MustMulInt(12).MustAddInt(naturalBase[remainder])
}

func addCoordinates(a, b coordinates) coordinates {
	return coordinates{t: a.t.MustAdd(b.t), v: a.v.add(b.v)}
}

func subCoordinates(a, b coordinates) coordinates {
	return coordinates{t: a.t.MustSub(b.t), v: a.v.sub(b.v)}
}

func multiplyCoordinates(a coordinates, multiplier int) coordinates {
	return coordinates{t: a.t.MustMulInt(multiplier), v: a.v.mulInt(multiplier)}
}

func equalCoordinates(a, b coordinates) bool {
	return a.t.Equal(b.t) && a.v.equal(b.v)
}

// isAdjacent reports whether coordinates denote an ascending interval other
// than the perfect unison, without requiring that interval to be representable.
func isAdjacent(c coordinates) bool {
	return c.t.Sign() > 0 || (c.t.Sign() == 0 && c.v.sign() > 0)
}

// intervalFromCoordinates materializes only the final result of an exact
// calculation. Intermediate values may exceed both int and alteration ranges.
func intervalFromCoordinates(c coordinates, op string) (interval.Interval, error) {
	if c.t.Sign() == 0 {
		alterationValue, err := alterationFromRational(c.v.abs())
		if err != nil {
			return interval.Interval{}, rangeError(op, err)
		}
		result, err := interval.FromDeviation(1, alterationValue)
		if err != nil {
			return interval.Interval{}, rangeError(op, err)
		}
		if c.v.sign() < 0 {
			result, err = result.Down()
			if err != nil {
				return interval.Interval{}, rangeError(op, err)
			}
		}
		return result, nil
	}

	// The size |t| + 1 must fit in int, that is |t| <= MaxInt - 1.
	letters, ok := c.t.Int()
	if !ok || letters == math.MinInt || letters == math.MaxInt || letters == -math.MaxInt {
		return interval.Interval{}, rangeError(op, interval.ErrOutOfRange)
	}
	n := max(letters, -letters) + 1
	deviation := c.v
	if c.t.Sign() < 0 {
		deviation = deviation.neg()
	}
	deviation = deviation.sub(fractionRational(naturalBaseAt(n)))
	alterationValue, err := alterationFromRational(deviation)
	if err != nil {
		return interval.Interval{}, rangeError(op, err)
	}
	result, err := interval.FromDeviation(n, alterationValue)
	if err != nil {
		return interval.Interval{}, rangeError(op, err)
	}
	if c.t.Sign() < 0 {
		result, err = result.Down()
		if err != nil {
			return interval.Interval{}, rangeError(op, err)
		}
	}
	return result, nil
}

// alterationFromRational converts a final rational deviation to alteration.
func alterationFromRational(value rational) (alteration.Alteration, error) {
	if value.slow != nil {
		return alterationFromBigRat(value.slow)
	}
	num, den, ok := value.fast.ReducedPair()
	if !ok {
		return alteration.Alteration{}, alteration.ErrOutOfRange
	}
	return alteration.FromFraction(num, den)
}

func alterationFromBigRat(value *big.Rat) (alteration.Alteration, error) {
	num, den := value.Num(), value.Denom()
	if !num.IsInt64() || !den.IsInt64() {
		return alteration.Alteration{}, alteration.ErrOutOfRange
	}
	return alteration.FromFraction(int(num.Int64()), int(den.Int64()))
}

// coordinatesBetweenSpellings computes interval.Between(from, to, Up) exactly
// without rejecting an intermediate result outside the alteration range.
func coordinatesBetweenSpellings(from, to spelling.Spelling) coordinates {
	distance := from.LetterDistanceUp(to)
	difference := rationalDifference(to.Alteration(), from.Alteration())
	if distance != 0 {
		natural := interval.MustBetween(from.Natural(), to.Natural(), interval.Up)
		result := coordinatesOf(natural)
		result.v = result.v.add(difference)
		return result
	}
	if difference.sign() > 0 {
		return coordinates{t: fraction.Zero(), v: difference}
	}
	// Moving upward against the alteration gives a diminished octave.
	return coordinates{
		t: fraction.FromInt(7),
		v: fractionRational(difference.fast.MustAddInt(12)),
	}
}

// rationalDifference returns a - b; two alterations always give a fast value.
func rationalDifference(a, b alteration.Alteration) rational {
	return fractionRational(fraction.MustNew(a.Fraction()).MustSub(fraction.MustNew(b.Fraction())))
}

// sumCoordinates returns the exact sum of intervals in their given order.
func sumCoordinates(intervals []interval.Interval) coordinates {
	total := zeroCoordinates()
	for _, current := range intervals {
		total = addCoordinates(total, coordinatesOf(current))
	}
	return total
}

// prefixCoordinates returns the exact sum of the first count intervals.
func prefixCoordinates(intervals []interval.Interval, count int) coordinates {
	total := zeroCoordinates()
	for _, current := range intervals[:count] {
		total = addCoordinates(total, coordinatesOf(current))
	}
	return total
}
