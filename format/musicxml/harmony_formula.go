package musicxml

import (
	"cmp"
	"math"
	"slices"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/internal/chordform"
	"github.com/go-muse/musex/spelling"

	gomusicxml "github.com/go-muse/musicxml"
)

// The MusicXML kinds use the schema's formulas even when there is no
// independent harmony catalog entry for the same chord.
var xmlChordForms = map[gomusicxml.KindValue][]chordform.Interval{
	"major":              chordform.Tertian(0, 4, 7),
	"minor":              chordform.Tertian(0, 3, 7),
	"augmented":          chordform.Tertian(0, 4, 8),
	"diminished":         chordform.Tertian(0, 3, 6),
	"dominant":           chordform.Tertian(0, 4, 7, 10),
	"major-seventh":      chordform.Tertian(0, 4, 7, 11),
	"minor-seventh":      chordform.Tertian(0, 3, 7, 10),
	"diminished-seventh": chordform.Tertian(0, 3, 6, 9),
	"augmented-seventh":  chordform.Tertian(0, 4, 8, 10),
	"half-diminished":    chordform.Tertian(0, 3, 6, 10),
	"major-minor":        chordform.Tertian(0, 3, 7, 11),
	"major-sixth":        {{Degree: 1}, {Degree: 3, Semitones: 4}, {Degree: 5, Semitones: 7}, {Degree: 6, Semitones: 9}},
	"minor-sixth":        {{Degree: 1}, {Degree: 3, Semitones: 3}, {Degree: 5, Semitones: 7}, {Degree: 6, Semitones: 9}},
	"dominant-ninth":     chordform.Tertian(0, 4, 7, 10, 14),
	"major-ninth":        chordform.Tertian(0, 4, 7, 11, 14),
	"minor-ninth":        chordform.Tertian(0, 3, 7, 10, 14),
	"dominant-11th":      chordform.Tertian(0, 4, 7, 10, 14, 17),
	"major-11th":         chordform.Tertian(0, 4, 7, 11, 14, 17),
	"minor-11th":         chordform.Tertian(0, 3, 7, 10, 14, 17),
	"dominant-13th":      chordform.Tertian(0, 4, 7, 10, 14, 17, 21),
	"major-13th":         chordform.Tertian(0, 4, 7, 11, 14, 17, 21),
	"minor-13th":         chordform.Tertian(0, 3, 7, 10, 14, 17, 21),
	"suspended-second":   {{Degree: 1}, {Degree: 2, Semitones: 2}, {Degree: 5, Semitones: 7}},
	"suspended-fourth":   {{Degree: 1}, {Degree: 4, Semitones: 5}, {Degree: 5, Semitones: 7}},
	"power":              {{Degree: 1}, {Degree: 5, Semitones: 7}},
	"Tristan":            {{Degree: 1}, {Degree: 4, Semitones: 6}, {Degree: 6, Semitones: 10}, {Degree: 9, Semitones: 15}},
	"other":              nil,
}

type harmonyGroup struct {
	root      *gomusicxml.Root
	kind      gomusicxml.KindValue
	bass      *gomusicxml.Bass
	inversion *gomusicxml.Inversion
	degrees   []*gomusicxml.Degree
}

type authorMember struct {
	harmony.Member
	explicit bool
}

type authorChord struct {
	root, bass spelling.Spelling
	inversion  int // -1 without an internal bass constraint
	members    []authorMember
	kind       gomusicxml.KindValue
	mode       gomusicxml.HarmonyType
	unmodified bool
}

func parseHarmony(source gomusicxml.Harmony, exact exactInput) (authorChord, string) {
	var mode gomusicxml.HarmonyType
	if source.Type != nil {
		mode = *source.Type
	}
	group, reason := parseHarmonyGroup(source.Content)
	if reason == "no-chord" || reason == "unsupported-form" {
		return authorChord{}, reason
	}
	if source.Type != nil && mode != "explicit" && mode != "alternate" && mode != "implied" {
		return authorChord{}, "unsupported-form"
	}
	base, ok := xmlChordForms[group.kind]
	if !ok || (group.kind == "other" && len(group.degrees) == 0) {
		return authorChord{}, "unsupported-form"
	}
	if reason != "" {
		return authorChord{}, reason
	}
	members, reason := modifyHarmonyForm(base, group.degrees, exact)
	if reason != "" {
		return authorChord{}, reason
	}
	return writtenChord(group, members, mode, exact)
}

func parseHarmonyGroup(content gomusicxml.HarmonyContents) (harmonyGroup, string) {
	var group harmonyGroup
	var groups, kinds int
	var outOfOrder, conflicting, functional bool
	for _, item := range content {
		switch {
		case item.Root != nil || item.Numeral != nil || item.Function != nil:
			groups++
			group.root = item.Root
			functional = item.Numeral != nil || item.Function != nil
		case item.Kind != nil:
			outOfOrder = outOfOrder || groups == 0
			kinds++
			group.kind = item.Kind.Value
		case item.Inversion != nil:
			outOfOrder = outOfOrder || groups == 0
			conflicting = conflicting || group.inversion != nil
			group.inversion = item.Inversion
		case item.Bass != nil:
			outOfOrder = outOfOrder || groups == 0
			conflicting = conflicting || group.bass != nil
			group.bass = item.Bass
		case item.Degree != nil:
			outOfOrder = outOfOrder || groups == 0
			group.degrees = append(group.degrees, item.Degree)
		}
	}
	switch {
	case groups <= 1 && kinds == 1 && group.kind == "none":
		return harmonyGroup{}, "no-chord"
	case groups != 1 || functional || outOfOrder || kinds == 0:
		return harmonyGroup{}, "unsupported-form"
	case kinds != 1 || conflicting:
		return group, "conflicting-spec"
	default:
		return group, ""
	}
}

type modifiedInterval struct {
	chordform.Interval
	explicit   bool
	removed    bool
	unresolved bool
	mayRemove  bool
}

func modifyHarmonyForm(base []chordform.Interval, degrees []*gomusicxml.Degree, exact exactInput) ([]modifiedInterval, string) {
	members := make([]modifiedInterval, 0, len(base)+len(degrees))
	for _, interval := range base {
		members = append(members, modifiedInterval{Interval: interval})
	}
	for _, spec := range degrees {
		degree, err := toInt(spec.DegreeValue.Value)
		if err == nil && degree == 0 {
			return nil, "conflicting-spec"
		}
		amount, whole := exact.integer(&spec.DegreeAlter, "Value")
		whole = whole && amount.IsInt64()
		switch spec.DegreeType.Value {
		case "add":
			member := modifiedInterval{explicit: true}
			if err != nil {
				// This degree follows every representable degree. Retain
				// its slot for independently verifiable shape conflicts.
				degree = math.MaxInt
			}
			member.Degree = degree
			member.unresolved = err != nil || !whole
			if !member.unresolved {
				interval, ok := addedInterval(degree, int(amount.Int64()))
				member.unresolved = !ok
				if ok {
					member.Interval = interval
				}
				if ok && slices.Contains(base, interval) {
					return nil, "conflicting-spec"
				}
			}
			members = append(members, member)
		case "alter", "subtract":
			i := slices.IndexFunc(base, func(m chordform.Interval) bool { return m.Degree == degree })
			if i < 0 || members[i].explicit {
				return nil, "conflicting-spec"
			}
			member := &members[i]
			member.explicit = true
			if !whole {
				member.unresolved = true
				member.mayRemove = spec.DegreeType.Value == "subtract"
				continue
			}
			n := int(amount.Int64())
			if spec.DegreeType.Value == "subtract" {
				if n != 0 {
					return nil, "conflicting-spec"
				}
				member.removed = true
			} else if n > math.MaxInt-base[i].Semitones {
				member.unresolved = true
			} else {
				member.Semitones += n
			}
		default:
			return nil, "conflicting-spec"
		}
	}

	members = slices.DeleteFunc(members, func(m modifiedInterval) bool { return m.removed })
	// Degrees separated by octaves identify the same written name when
	// their octave-independent intervals agree.
	seen := make(map[chordform.Interval]bool, len(members))
	for _, member := range members {
		if member.unresolved {
			continue
		}
		q, r := (member.Degree-1)/7, (member.Degree-1)%7
		name := chordform.Interval{Degree: r + 1, Semitones: member.Semitones - 12*q}
		if seen[name] {
			return nil, "conflicting-spec"
		}
		seen[name] = true
	}
	slices.SortFunc(members, func(a, b modifiedInterval) int {
		if c := cmp.Compare(a.Degree, b.Degree); c != 0 {
			return c
		}
		return cmp.Compare(a.Semitones, b.Semitones)
	})
	return members, ""
}

func addedInterval(degree, alter int) (chordform.Interval, bool) {
	dominant := [...]int{0, 2, 4, 5, 7, 9, 10}
	octaves, step := (degree-1)/7, (degree-1)%7
	if octaves > (math.MaxInt-dominant[step])/12 {
		return chordform.Interval{}, false
	}
	base := octaves*12 + dominant[step]
	if alter > math.MaxInt-base {
		return chordform.Interval{}, false
	}
	return chordform.Interval{Degree: degree, Semitones: base + alter}, true
}

func writtenChord(group harmonyGroup, intervals []modifiedInterval, mode gomusicxml.HarmonyType, exact exactInput) (authorChord, string) {
	inversion := -1
	if group.inversion != nil {
		i, err := toInt(group.inversion.Value)
		if err != nil || i < 0 || i >= len(intervals) {
			return authorChord{}, "conflicting-spec"
		}
		inversion = i
	}
	root, rootOK := harmonyName(group.root.RootStep.Value, group.root.RootAlter, exact)
	chord := authorChord{root: root, inversion: -1, kind: group.kind, mode: mode, unmodified: len(group.degrees) == 0}
	unsupported := !rootOK
	for _, interval := range intervals {
		var name spelling.Spelling
		if rootOK && !interval.unresolved {
			name, _ = interval.Name(root)
		}
		unsupported = unsupported || !name.IsValid()
		chord.members = append(chord.members, authorMember{
			Member: harmony.Member{Degree: interval.Degree, Name: name}, explicit: interval.explicit,
		})
	}
	if group.bass != nil {
		var ok bool
		chord.bass, ok = harmonyName(group.bass.BassStep.Value, group.bass.BassAlter, exact)
		unsupported = unsupported || !ok
		chord.inversion = chord.index(chord.bass)
	}
	if inversion >= 0 {
		name := chord.members[inversion].Name
		degree := intervals[inversion].Degree
		// Lower degrees occupy their slots even when their written
		// alterations are unresolved. Only a subtraction with an unknown
		// outcome can change this degree's position in the formula.
		membershipUnknown := slices.ContainsFunc(intervals, func(interval modifiedInterval) bool {
			return interval.mayRemove && interval.Degree <= degree
		})
		if group.bass != nil && !membershipUnknown {
			requiredLetter := letters[group.root.RootStep.Value].Shift(degree - 1)
			bassLetter := letters[group.bass.BassStep.Value]
			degreeKnown := degree < math.MaxInt || !intervals[inversion].unresolved
			if degreeKnown && requiredLetter.IsValid() && bassLetter.IsValid() && requiredLetter != bassLetter {
				return authorChord{}, "conflicting-spec"
			}

			// Members of the same degree are ordered by alteration.
			spellingOrderUnknown := slices.ContainsFunc(intervals, func(interval modifiedInterval) bool {
				return interval.unresolved && interval.Degree == degree
			})
			if !spellingOrderUnknown && name.IsValid() && chord.bass.IsValid() && !chord.bass.Equal(name) {
				return authorChord{}, "conflicting-spec"
			}
		}
		chord.bass, chord.inversion = name, inversion
	}
	if unsupported {
		return authorChord{}, "unsupported-pitch"
	}

	return chord, ""
}

func harmonyName(step gomusicxml.Step, value *gomusicxml.HarmonyAlter, exact exactInput) (spelling.Spelling, bool) {
	alter := alteration.Natural()
	if value != nil {
		n, ok := exact.integer(value, "Value")
		if !ok || !n.IsInt64() {
			return spelling.Spelling{}, false
		}
		var err error
		alter, err = alteration.FromInt(int(n.Int64()))
		if err != nil {
			return spelling.Spelling{}, false
		}
	}
	name, err := spelling.New(letters[step], alter)
	return name, err == nil
}

func (c authorChord) index(name spelling.Spelling) int {
	return slices.IndexFunc(c.members, func(m authorMember) bool { return m.Name.Equal(name) })
}
