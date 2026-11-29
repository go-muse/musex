package mode

import (
	"errors"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/spelling"
)

// Coordinates describe signed letter steps and chromatic distance. They let
// operations range-check the requested result after all terms have canceled.
//
// The letter steps are an integer fraction.Fraction: a coordinate is at most a
// short sum of interval sizes below 2^63, each possibly multiplied by an int,
// or a sum of at most 2^16 sizes, so the letters stay far below the range of
// fraction.Fraction and its Must operations cannot fail. The chromatic
// distance has no such bound, because coprime denominators accumulate, and
// falls back to math/big in rational.
type coordinates struct {
	letters   fraction.Fraction
	chromatic rational
}

const lettersPerOctave = 7
const semitonesPerOctave = 12

var naturalOffsets = [...]int{0, 2, 4, 5, 7, 9, 11}

// smallLetters bounds the letter steps whose chromatic coordinate is computed
// in int: 12/7 of it, times an alteration denominator of at most 2^16, plus an
// alteration numerator of at most 2^40 stays below 2^63.
const smallLetters = 1 << 45

// splitLetters uses floor division so the residue also works for a descent.
// The quotient is an integer fraction.Fraction because letter steps can exceed
// 7·MaxInt.
func splitLetters(steps fraction.Fraction) (fraction.Fraction, int) {
	if n, ok := intValue(steps); ok {
		octaves, rem := n/lettersPerOctave, n%lettersPerOctave
		if rem < 0 {
			octaves, rem = octaves-1, rem+lettersPerOctave
		}
		return fraction.FromInt(octaves), rem
	}
	if octaves, rem, err := steps.DivModFloor(fraction.FromInt(lettersPerOctave)); err == nil {
		r, _ := intValue(rem)
		return fraction.FromInt(octaves), r
	}
	octaves := steps.MustDivInt(lettersPerOctave).MustRoundToDenominator(1, fraction.RoundFloor)
	rem, _ := steps.MustSub(octaves.MustMulInt(lettersPerOctave)).Int()
	return octaves, rem
}

func naturalDistance(steps fraction.Fraction, start int) fraction.Fraction {
	if n, ok := intValue(steps); ok && n > -smallLetters && n < smallLetters {
		octaves, rem := n/lettersPerOctave, n%lettersPerOctave
		if rem < 0 {
			octaves, rem = octaves-1, rem+lettersPerOctave
		}
		end := start + rem
		if end >= lettersPerOctave {
			octaves, end = octaves+1, end-lettersPerOctave
		}
		return fraction.FromInt(octaves*semitonesPerOctave + naturalOffsets[end] - naturalOffsets[start])
	}
	octaves, rem := splitLetters(steps)
	return naturalAfter(octaves, rem, start)
}

// naturalAfter is naturalDistance for letter steps already split by
// splitLetters.
func naturalAfter(octaves fraction.Fraction, rem, start int) fraction.Fraction {
	offset := naturalOffset(rem, start)
	if n, ok := intValue(octaves); ok && n > -smallLetters && n < smallLetters {
		return fraction.FromInt(n*semitonesPerOctave + offset)
	}
	return plusInt(times(octaves, semitonesPerOctave), offset)
}

// naturalOffset is the natural distance of rem letter steps, from 0 through
// 6, from the letter with ordinal start, without whole octaves of the steps.
func naturalOffset(rem, start int) int {
	end, offset := start+rem, -naturalOffsets[start]
	if end >= lettersPerOctave {
		end -= lettersPerOctave
		offset += semitonesPerOctave
	}
	return offset + naturalOffsets[end]
}

// accidental returns chromatic + α − N for letter steps split by
// splitLetters, where α is the alteration value of start and N is the natural
// distance of the steps from its letter.
func accidental(chromatic rational, octaves fraction.Fraction, rem int, start spelling.Spelling) rational {
	offset := naturalOffset(rem, start.Letter().Ordinal())
	alter := alterationValue(start.Alteration())
	n, ok := intValue(octaves)
	if ok && n > -smallLetters && n < smallLetters {
		return chromatic.add(fractionRational(minusInt(alter, n*semitonesPerOctave+offset)))
	}
	if ok && chromatic.slow == nil {
		// Large octaves cancel against chromatic: with chromatic = 12·c + r
		// and 0 ≤ r < 12, the result is r + α − offset + 12·(c − octaves).
		if c, r, err := chromatic.fast.DivModFloor(fraction.FromInt(semitonesPerOctave)); err == nil {
			if d := c - n; (d < c) == (n > 0) && d > -smallLetters && d < smallLetters {
				return fractionRational(r).add(fractionRational(minusInt(alter, offset-d*semitonesPerOctave)))
			}
		}
	}
	return chromatic.sub(fractionRational(times(octaves, semitonesPerOctave))).add(fractionRational(minusInt(alter, offset)))
}

// writtenOctaves is the floor of (steps + h)/7 for letter steps split by
// splitLetters and a boundary distance h from letter.DistanceUp, from -1
// through 6.
func writtenOctaves(octaves fraction.Fraction, rem, h int) fraction.Fraction {
	sum := rem + h
	carry := sum / lettersPerOctave
	if sum < 0 {
		carry--
	}
	return plusInt(octaves, carry)
}

func coordinatesOf(i interval.Interval) coordinates {
	letters := i.Size() - 1
	num, den := i.Deviation().Fraction()
	var chromatic fraction.Fraction
	if letters < smallLetters {
		natural := letters/lettersPerOctave*semitonesPerOctave + naturalOffsets[letters%lettersPerOctave]
		chromatic = fraction.MustNew(natural*den+num, den)
	} else {
		chromatic = naturalDistance(fraction.FromInt(letters), 0).MustAdd(fraction.MustNew(num, den))
	}
	if i.IsDescending() {
		letters = -letters
		chromatic = chromatic.MustNeg()
	}
	return coordinates{fraction.FromInt(letters), fractionRational(chromatic)}
}

func (a coordinates) add(b coordinates) coordinates {
	return coordinates{plus(a.letters, b.letters), a.chromatic.add(b.chromatic)}
}

func (a coordinates) sub(b coordinates) coordinates {
	return coordinates{minus(a.letters, b.letters), a.chromatic.sub(b.chromatic)}
}

func (a coordinates) mul(n int) coordinates {
	return coordinates{times(a.letters, n), a.chromatic.mulInt(n)}
}

func (a coordinates) equal(b coordinates) bool {
	return same(a.letters, b.letters) && a.chromatic.equal(b.chromatic)
}

// Interval tables move upward in the written order. Their exact coordinates
// have nonnegative letter steps, including for augmented unisons.
func (a coordinates) deviation() rational {
	return a.chromatic.sub(fractionRational(naturalDistance(a.letters, 0)))
}

func (a coordinates) ascendingInterval() (interval.Interval, error) {
	size, ok := intValue(plusInt(a.letters, 1))
	if !ok {
		return interval.Interval{}, errors.Join(ErrOutOfRange, interval.ErrOutOfRange)
	}
	d, err := alterationOf(a.deviation())
	if err != nil {
		return interval.Interval{}, errors.Join(ErrOutOfRange, interval.ErrOutOfRange, err)
	}
	return interval.FromDeviation(size, d)
}

func (a coordinates) qualities() (diatonic, chromatic bool) {
	d := a.deviation()
	if !d.isInteger() {
		return false, false
	}
	value, err := alterationOf(d)
	if err != nil {
		// The whole deviations that give basic intervals are -1, 0, and 1.
		return false, true
	}
	_, rem := splitLetters(a.letters)
	size := rem + 1
	if size == 1 && a.letters.Sign() != 0 {
		size = 8
	}
	i := interval.MustFromDeviation(size, value)
	return i.IsDiatonic(), i.IsChromatic()
}

func (a coordinates) transposeName(start spelling.Spelling) (spelling.Spelling, error) {
	name, _, _, err := a.transposeSplit(start)
	return name, err
}

// transposeSplit is transposeName that also returns the letter steps split by
// splitLetters, so a caller does not split them again.
func (a coordinates) transposeSplit(start spelling.Spelling) (spelling.Spelling, fraction.Fraction, int, error) {
	octaves, rem := splitLetters(a.letters)
	value, err := alterationOf(accidental(a.chromatic, octaves, rem, start))
	if err != nil {
		return spelling.Spelling{}, octaves, rem, errors.Join(interval.ErrOutOfRange, err)
	}
	name, err := spelling.New(start.Letter().Shift(rem), value)
	return name, octaves, rem, err
}
