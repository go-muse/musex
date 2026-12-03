package chordform

import (
	"math"

	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/spelling"
)

// Interval describes a chord member relative to its root.
type Interval struct {
	Degree    int
	Semitones int
}

var natural = [letter.Count]int{0, 2, 4, 5, 7, 9, 11}

// Name returns the written member at the specified interval from root.
func (i Interval) Name(root spelling.Spelling) (spelling.Spelling, bool) {
	steps := i.Degree - 1
	octaves, step := steps/letter.Count, steps%letter.Count
	if octaves > math.MaxInt/12 {
		return spelling.Spelling{}, false
	}
	start := root.Letter().Ordinal()
	end := root.Letter().Shift(step)
	distance := (natural[end.Ordinal()] - natural[start] + 12) % 12
	delta := i.Semitones
	whole := octaves * 12
	if delta < math.MinInt+whole {
		return spelling.Spelling{}, false
	}
	delta -= whole
	if delta < math.MinInt+distance {
		return spelling.Spelling{}, false
	}
	name, err := root.RaiseBy(delta - distance)
	if err != nil {
		return spelling.Spelling{}, false
	}
	return spelling.MustNew(end, name.Alteration()), true
}

// Distance returns the written interval in semitones for the requested degree.
func Distance(root, name spelling.Spelling, degree int) int {
	steps := degree - 1
	distance := (natural[name.Letter().Ordinal()] - natural[root.Letter().Ordinal()] + 12) % 12
	from, _ := root.Alteration().Fraction()
	to, _ := name.Alteration().Fraction()
	return 12*(steps/letter.Count) + distance + to - from
}

// Tertian returns the intervals of a formula stacked in thirds.
func Tertian(semitones ...int) []Interval {
	members := make([]Interval, len(semitones))
	for i, size := range semitones {
		members[i] = Interval{Degree: 2*i + 1, Semitones: size}
	}
	return members
}

// AllowsMissing reports whether the sounding members may omit the listed
// degrees from a seventh chord or an extended dominant formula.
func AllowsMissing(seventh, extendedDominant, hasEleventh bool, missing []int) bool {
	if len(missing) == 0 {
		return true
	}
	if seventh {
		return len(missing) == 1 && (missing[0] == 3 || missing[0] == 5)
	}
	if !extendedDominant {
		return false
	}
	for _, degree := range missing {
		switch degree {
		case 3:
			if !hasEleventh {
				return false
			}
		case 5:
		case 9, 11:
			// The largest degree of the formula must sound. The caller
			// excludes it from the optional lower extensions.
		default:
			return false
		}
	}
	return true
}
