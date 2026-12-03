package harmony

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/go-muse/musex/internal/chordform"
	"github.com/go-muse/musex/spelling"
)

type formula struct {
	kind             string
	members          []chordform.Interval
	suffix           string
	lowercase        bool
	symbol           bool
	extendedDominant bool
}

func tertian(kind, suffix string, semitones ...int) formula {
	return formula{kind: kind, members: chordform.Tertian(semitones...), suffix: suffix, symbol: true}
}

func named(kind, suffix string, degrees, semitones []int) formula {
	f := stacked(kind, degrees, semitones)
	f.suffix, f.symbol = suffix, true
	return f
}

func stacked(kind string, degrees, semitones []int) formula {
	members := make([]chordform.Interval, len(degrees))
	for i, degree := range degrees {
		members[i] = chordform.Interval{Degree: degree, Semitones: semitones[i]}
	}
	return formula{kind: kind, members: members}
}

func lower(f formula) formula {
	f.lowercase = true
	return f
}

func extended(f formula) formula {
	f.extendedDominant = true
	return f
}

var catalog = []formula{
	tertian("triad-major", "", 0, 4, 7),
	tertian("triad-minor", "m", 0, 3, 7),
	tertian("triad-diminished", "dim", 0, 3, 6),
	tertian("triad-augmented", "aug", 0, 4, 8),
	tertian("seventh-major-minor", "7", 0, 4, 7, 10),
	tertian("seventh-minor-minor", "m7", 0, 3, 7, 10),
	tertian("seventh-half-diminished", "ø7", 0, 3, 6, 10),
	tertian("seventh-diminished", "°7", 0, 3, 6, 9),
	tertian("seventh-major-major", "maj7", 0, 4, 7, 11),
	tertian("seventh-minor-major", "m(maj7)", 0, 3, 7, 11),
	tertian("seventh-augmented-major", " 7< 5<", 0, 4, 8, 11),
	tertian("ninth-1", " 9 7<", 0, 4, 7, 11, 14),
	extended(tertian("ninth-2", "9", 0, 4, 7, 10, 14)),
	extended(tertian("ninth-3", " 9>", 0, 4, 7, 10, 13)),
	lower(tertian("ninth-4", " 9 7<", 0, 3, 7, 11, 14)),
	lower(tertian("ninth-5", " 9", 0, 3, 7, 10, 14)),
	stacked("ninth-6", []int{1, 3, 5, 7, 9}, []int{0, 3, 7, 10, 13}),
	lower(tertian("ninth-7", " 9 7 5>", 0, 3, 6, 10, 14)),
	stacked("ninth-8", []int{1, 3, 5, 7, 9}, []int{0, 3, 6, 10, 13}),
	lower(tertian("ninth-9", " 9> 7> 5>", 0, 3, 6, 9, 13)),
	tertian("ninth-10", " 9 7< 5<", 0, 4, 8, 11, 14),
	tertian("ninth-11", " 9< 7< 5<", 0, 4, 8, 11, 15),
	tertian("ninth-12", " 9< 7<", 0, 4, 7, 11, 15),
	named("added-sixth", "6", []int{1, 3, 5, 6}, []int{0, 4, 7, 9}),
	named("added-ninth", "add9", []int{1, 3, 5, 9}, []int{0, 4, 7, 14}),
	named("added-second", "add2", []int{1, 2, 3, 5}, []int{0, 2, 4, 7}),
	named("sus4", "sus4", []int{1, 4, 5}, []int{0, 5, 7}),
	named("sus2", "sus2", []int{1, 2, 5}, []int{0, 2, 7}),
	named("power", "5", []int{1, 5}, []int{0, 7}),
	extended(tertian("dominant-thirteenth", "13", 0, 4, 7, 10, 14, 17, 21)),
	stacked("quartal-seventh-minor", []int{1, 4, 7}, []int{0, 5, 10}),
	stacked("quartal-seventh-major", []int{1, 4, 7}, []int{0, 5, 11}),
	stacked("quartal-tenth-minor", []int{1, 4, 7, 10}, []int{0, 5, 10, 15}),
	stacked("quartal-seventh-major-ap", []int{1, 4, 7}, []int{0, 6, 11}),
	stacked("quartal-perfect-5", []int{1, 4, 7, 10, 13}, []int{0, 5, 10, 15, 20}),
	stacked("quintal-two-fifths", []int{1, 5, 9}, []int{0, 7, 14}),
	stacked("secundal-major-major", []int{1, 2, 3}, []int{0, 2, 4}),
	stacked("secundal-major-minor", []int{1, 2, 3}, []int{0, 2, 3}),
	stacked("secundal-minor-major", []int{1, 2, 3}, []int{0, 1, 3}),
	stacked("secundal-minor-minor", []int{1, 2, 3}, []int{0, 1, 2}),
	extended(tertian("dominant-eleventh", "11", 0, 4, 7, 10, 14, 17)),
	named("sixth-ninth", "6/9", []int{1, 3, 5, 6, 9}, []int{0, 4, 7, 9, 14}),
	named("dominant-sus4", "7sus", []int{1, 4, 5, 7}, []int{0, 5, 7, 10}),
	stacked("dominant-flat-fifth", []int{1, 3, 5, 7}, []int{0, 4, 6, 10}),
	stacked("dominant-sharp-fifth", []int{1, 3, 5, 7}, []int{0, 4, 8, 10}),
}

type voicing map[spelling.Spelling][]observation

func voice(observed []observation) voicing {
	notes := make(voicing)
	for _, o := range observed {
		notes[o.name()] = append(notes[o.name()], o)
	}
	return notes
}

func readVertical(observed []observation, external spelling.Spelling) []Reading {
	readings := readingsFor(observed, spelling.Spelling{})
	if external.IsValid() {
		upper := make([]observation, 0, len(observed))
		for _, o := range observed {
			if !o.name().Equal(external) {
				upper = append(upper, o)
			}
		}
		readings = append(readings, readingsFor(upper, external)...)
	}
	slices.SortFunc(readings, compareReading)
	return slices.CompactFunc(readings, func(a, b Reading) bool { return compareReading(a, b) == 0 })
}

func readingsFor(observed []observation, external spelling.Spelling) []Reading {
	basses := bassObservations(observed)
	if len(basses) == len(observed) {
		return nil
	}
	notes := voice(observed)
	if len(notes) > 7 {
		return nil
	}
	var out []Reading
	for root := range notes {
		knownTertian := false
		for _, f := range catalog {
			r, names, ok := f.match(root, notes)
			if !ok {
				continue
			}
			knownTertian = knownTertian || (len(r.Missing) == 0 && isTertianFormula(f.members))
			out = appendReadings(out, r, f, names, basses, external)
		}
		if !knownTertian {
			if f, ok := genericTertian(root, notes); ok {
				r, names, ok := f.match(root, notes)
				if ok {
					out = appendReadings(out, r, f, names, basses, external)
				}
			}
		}
	}
	return out
}

func isTertianFormula(members []chordform.Interval) bool {
	for i, member := range members {
		if member.Degree != 2*i+1 {
			return false
		}
	}
	return true
}

func (f formula) match(root spelling.Spelling, notes voicing) (Reading, []spelling.Spelling, bool) {
	r := Reading{Kind: f.kind, Root: root}
	if len(notes) > len(f.members) {
		return r, nil, false
	}
	var missing []int
	var names []spelling.Spelling
	hasEleventh := false
	for _, member := range f.members {
		name, ok := member.Name(root)
		if !ok {
			return r, nil, false
		}
		names = append(names, name)
		value := Member{Degree: member.Degree, Name: name}
		if _, ok := notes[name]; ok {
			r.Present = append(r.Present, value)
			hasEleventh = hasEleventh || member.Degree == 11
		} else {
			r.Missing = append(r.Missing, value)
			missing = append(missing, member.Degree)
		}
	}
	if len(r.Present) != len(notes) {
		return r, nil, false
	}
	last := f.members[len(f.members)-1].Degree
	if slices.Contains(missing, last) ||
		!chordform.AllowsMissing(len(f.members) == 4 && last == 7, f.extendedDominant, hasEleventh, missing) {
		return r, nil, false
	}
	return r, names, f.registerMatches(notes, names)
}

func (f formula) registerMatches(notes voicing, names []spelling.Spelling) bool {
	switch f.kind {
	case "added-second":
		roots, seconds := notes[names[0]], notes[names[1]]
		// The observed third is brought into the octave of the root. The
		// added tone itself must retain its observed register.
		for _, second := range seconds {
			i, _ := slices.BinarySearchFunc(roots, second, compareHeight)
			if i > 0 && soundingGap(roots[i-1], second) == 2 {
				return true
			}
		}
		return false
	case "added-ninth":
		ninths := notes[names[3]]
		return soundingGap(notes[names[0]][0], ninths[len(ninths)-1]) >= 12
	default:
		return true
	}
}

func genericTertian(root spelling.Spelling, notes voicing) (formula, bool) {
	if len(notes) < 3 {
		return formula{}, false
	}
	var byLetter [7]spelling.Spelling
	var usedClasses [12]bool
	for name, xs := range notes {
		i := root.LetterDistanceUp(name)
		if byLetter[i].IsValid() || usedClasses[xs[0].class] {
			return formula{}, false
		}
		byLetter[i] = name
		usedClasses[xs[0].class] = true
	}
	var sizes []int
	for i := range len(notes) {
		name := byLetter[2*i%7]
		if !name.IsValid() {
			return formula{}, false
		}
		steps := chordform.Distance(root, name, 2*i+1)
		if i > 0 {
			gap := steps - sizes[i-1]
			if gap != 3 && gap != 4 {
				return formula{}, false
			}
		}
		sizes = append(sizes, steps)
	}
	return formula{kind: "tertian", members: chordform.Tertian(sizes...)}, true
}

func appendReadings(out []Reading, r Reading, f formula, names []spelling.Spelling, basses []observation, external spelling.Spelling) []Reading {
	if external.IsValid() {
		if !slices.Contains(names, external) {
			return append(out, withBass(r, f, external, -1))
		}
		return out
	}
	var previous spelling.Spelling
	for _, bass := range basses {
		name := bass.name()
		if name.Equal(previous) {
			continue
		}
		previous = name
		if i := slices.Index(names, name); i >= 0 {
			out = append(out, withBass(r, f, name, i))
		}
	}
	return out
}

func withBass(r Reading, f formula, bass spelling.Spelling, inversion int) Reading {
	r.Bass, r.Inversion = bass, inversion
	// Readings of different basses are independently editable records.
	r.Present, r.Missing = slices.Clone(r.Present), slices.Clone(r.Missing)
	if f.symbol {
		r.Symbol = symbolName(r.Root, f.lowercase) + f.suffix
		if !bass.Equal(r.Root) {
			r.Symbol += "/" + symbolName(bass, false)
		}
	}
	return r
}

func symbolName(name spelling.Spelling, lowercase bool) string {
	s := name.Letter().String()
	if lowercase {
		s = strings.ToLower(s)
	}
	n, _ := name.Alteration().Fraction()
	switch {
	case n < -2 || n > 2:
		return fmt.Sprintf("%s(%+d)", s, n)
	case n < 0:
		return s + strings.Repeat("♭", -n)
	default:
		return s + strings.Repeat("♯", n)
	}
}

func compareReading(a, b Reading) int {
	if (len(a.Missing) == 0) != (len(b.Missing) == 0) {
		if len(a.Missing) == 0 {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
		return c
	}
	if c := a.Root.Compare(b.Root); c != 0 {
		return c
	}
	if c := a.Bass.Compare(b.Bass); c != 0 {
		return c
	}
	if c := slices.CompareFunc(a.Present, b.Present, compareMember); c != 0 {
		return c
	}
	if c := slices.CompareFunc(a.Missing, b.Missing, compareMember); c != 0 {
		return c
	}
	return cmp.Compare(a.Inversion, b.Inversion)
}

func compareMember(a, b Member) int {
	if c := cmp.Compare(a.Degree, b.Degree); c != 0 {
		return c
	}
	return a.Name.Compare(b.Name)
}
