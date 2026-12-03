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

func parseHarmony(source gomusicxml.Harmony) (authorChord, string) {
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
	members, reason := modifyHarmonyForm(base, group.degrees)
	if reason != "" {
		return authorChord{}, reason
	}
	return writtenChord(group, members, mode)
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
	explicit bool
	removed  bool
}

func modifyHarmonyForm(base []chordform.Interval, degrees []*gomusicxml.Degree) ([]modifiedInterval, string) {
	members := make([]modifiedInterval, 0, len(base)+len(degrees))
	for _, interval := range base {
		members = append(members, modifiedInterval{Interval: interval})
	}
	for _, spec := range degrees {
		degree, err := toInt(spec.DegreeValue.Value)
		if err != nil {
			return nil, "unsupported-pitch"
		}
		if degree == 0 {
			return nil, "conflicting-spec"
		}
		alter, ok := integerOf(float64(spec.DegreeAlter.Value))
		if !ok || !alter.IsInt64() {
			return nil, "unsupported-pitch"
		}
		n := int(alter.Int64())
		switch spec.DegreeType.Value {
		case "add":
			interval, ok := addedInterval(degree, n)
			if !ok {
				return nil, "unsupported-pitch"
			}
			if slices.Contains(base, interval) {
				return nil, "conflicting-spec"
			}
			members = append(members, modifiedInterval{Interval: interval, explicit: true})
		case "alter", "subtract":
			i := slices.IndexFunc(base, func(m chordform.Interval) bool { return m.Degree == degree })
			if i < 0 || members[i].explicit {
				return nil, "conflicting-spec"
			}
			switch spec.DegreeType.Value {
			case "alter":
				if n > math.MaxInt-base[i].Semitones {
					return nil, "unsupported-pitch"
				}
				members[i].Semitones += n
			case "subtract":
				if n != 0 {
					return nil, "conflicting-spec"
				}
				members[i].removed = true
			}
			members[i].explicit = true
		default:
			return nil, "conflicting-spec"
		}
	}
	members = slices.DeleteFunc(members, func(m modifiedInterval) bool { return m.removed })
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

func writtenChord(group harmonyGroup, intervals []modifiedInterval, mode gomusicxml.HarmonyType) (authorChord, string) {
	inversion := -1
	if group.inversion != nil {
		i, err := toInt(group.inversion.Value)
		if err != nil || i < 0 || i >= len(intervals) {
			return authorChord{}, "conflicting-spec"
		}
		inversion = i
	}
	root, ok := harmonyName(group.root.RootStep.Value, group.root.RootAlter)
	if !ok {
		return authorChord{}, "unsupported-pitch"
	}
	chord := authorChord{root: root, inversion: -1, kind: group.kind, mode: mode, unmodified: len(group.degrees) == 0}
	names := make(map[spelling.Spelling]bool, len(intervals))
	for _, interval := range intervals {
		name, ok := interval.Name(root)
		if !ok {
			return authorChord{}, "unsupported-pitch"
		}
		if names[name] {
			return authorChord{}, "conflicting-spec"
		}
		names[name] = true
		chord.members = append(chord.members, authorMember{
			Member: harmony.Member{Degree: interval.Degree, Name: name}, explicit: interval.explicit,
		})
	}
	if group.bass != nil {
		chord.bass, ok = harmonyName(group.bass.BassStep.Value, group.bass.BassAlter)
		if !ok {
			return authorChord{}, "unsupported-pitch"
		}
		chord.inversion = chord.index(chord.bass)
	}
	if inversion >= 0 {
		name := chord.members[inversion].Name
		if chord.bass.IsValid() && !chord.bass.Equal(name) {
			return authorChord{}, "conflicting-spec"
		}
		chord.bass, chord.inversion = name, inversion
	}
	return chord, ""
}

func harmonyName(step gomusicxml.Step, value *gomusicxml.HarmonyAlter) (spelling.Spelling, bool) {
	alter := alteration.Natural()
	if value != nil {
		n, ok := integerOf(float64(value.Value))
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
