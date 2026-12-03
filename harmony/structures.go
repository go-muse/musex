package harmony

import (
	"slices"

	"github.com/go-muse/musex/internal/chordform"
	"github.com/go-muse/musex/spelling"
)

func structures(observed []observation, tones []Tone) []Structure {
	row := slices.CompactFunc(slices.Clone(observed), func(a, b observation) bool { return compareHeight(a, b) == 0 })
	if len(row) < 2 {
		return nil
	}
	gaps := registeredGaps(row)
	out := []Structure{structure("intervals", row, gaps)}
	out = append(out, stackedStructures(voice(observed))...)
	for first, gap := range gaps {
		// A maximal cluster starts after the preceding gap fails.
		if !clusterGap(gap) || (first > 0 && clusterGap(gaps[first-1])) {
			continue
		}
		end := first + 1
		for end < len(gaps) && clusterGap(gaps[end]) {
			end++
		}
		if end-first >= 2 {
			out = append(out, structure("cluster", row[first:end+1], gaps[first:end]))
		}
	}
	mirror := len(gaps) >= 2
	for i := range len(gaps) / 2 {
		mirror = mirror && gaps[i].Semitones == gaps[len(gaps)-1-i].Semitones
	}
	if mirror {
		out = append(out, structure("mirror", row, gaps))
	}
	return append(out, groupStructures(observed, tones)...)
}

func structure(kind string, row []observation, gaps []Gap) Structure {
	s := Structure{Kind: kind, Gaps: slices.Clone(gaps)}
	for _, o := range row {
		s.Indices = append(s.Indices, o.index)
	}
	return s
}

func soundingGap(a, b observation) int {
	if compareHeight(a, b) > 0 {
		return -soundingGap(b, a)
	}
	octaves := b.octave - a.octave
	if octaves == 0 {
		return b.class - a.class
	}
	// The first product fits even if the full octave count times twelve
	// would overflow before subtracting the class of the lower pitch.
	return 12*(octaves-1) + (12 + b.class - a.class)
}

func registeredGaps(row []observation) []Gap {
	out := make([]Gap, 0, len(row)-1)
	for i, a := range row[:len(row)-1] {
		b := row[i+1]
		steps := 7*(b.writtenOctave-a.writtenOctave) + b.writtenLetter - a.writtenLetter
		out = append(out, Gap{Steps: steps, Semitones: soundingGap(a, b)})
	}
	return out
}

func clusterGap(gap Gap) bool {
	return (gap.Steps == 1 && (gap.Semitones == 1 || gap.Semitones == 2)) ||
		(gap.Steps == 0 && gap.Semitones == 1)
}

type stackKind struct {
	name   string
	degree int
	sizes  []int
}

var stacks = []stackKind{
	{name: "quartal", degree: 4, sizes: []int{5, 6}},
	{name: "quintal", degree: 5, sizes: []int{7}},
	{name: "secundal", degree: 2, sizes: []int{1, 2}},
}

// The rows are in a root-relative register. An index points to the lowest
// observed instance of the corresponding written name in the original input.
func stackedStructures(notes voicing) []Structure {
	if len(notes) < 3 {
		return nil
	}
	var letters [7][]observation
	byIndex := make(map[int]observation, len(notes))
	for name, xs := range notes {
		i := name.Letter().Ordinal()
		letters[i] = append(letters[i], xs[0])
		byIndex[xs[0].index] = xs[0]
	}
	for i := range letters {
		slices.SortFunc(letters[i], func(a, b observation) int { return a.name().Compare(b.name()) })
	}

	var out []Structure
	for _, kind := range stacks {
		rows := kind.rows(letters, len(notes))
		slices.SortStableFunc(rows, func(a, b Structure) int {
			for i := range a.Indices {
				ai, bi := a.Indices[i], b.Indices[i]
				if c := compareObservation(byIndex[ai], byIndex[bi]); c != 0 {
					return c
				}
			}
			return 0
		})
		out = append(out, rows...)
	}
	return out
}

func (kind stackKind) rows(letters [7][]observation, length int) []Structure {
	step := kind.degree - 1
	var rows []Structure
	next := make(map[int]observation, length-1)
	for start, roots := range letters {
		if len(roots) == 0 || !stackLettersFit(letters, length, start, step) {
			continue
		}
		end := (start + ((length-1)%7)*step) % 7
		for _, root := range roots {
			for _, last := range letters[end] {
				if root.index == last.index {
					continue
				}
				clear(next)
				if kind.linkStack(letters, root, last, next) {
					if s, ok := kind.stackStructure(root, length, next); ok {
						rows = append(rows, s)
					}
				}
			}
		}
	}
	return rows
}

func stackLettersFit(letters [7][]observation, length, start, step int) bool {
	for i := range 7 {
		count := length / 7
		if i < length%7 {
			count++
		}
		if len(letters[(start+i*step)%7]) != count {
			return false
		}
	}
	return true
}

// Every member other than last needs one successor, and every member other
// than root needs one predecessor. For a pair of successive letters, those
// links preserve the order of the accidentals: the admitted sizes differ by
// at most one semitone. Therefore the matching for these endpoints is unique.
func (kind stackKind) linkStack(letters [7][]observation, root, last observation, next map[int]observation) bool {
	for i, from := range letters {
		to := letters[(i+kind.degree-1)%7]
		j := 0
		for _, a := range from {
			if a.index == last.index {
				continue
			}
			if j < len(to) && to[j].index == root.index {
				j++
			}
			if j == len(to) || !slices.Contains(kind.sizes, chordform.Distance(a.name(), to[j].name(), kind.degree)) {
				return false
			}
			next[a.index] = to[j]
			j++
		}
	}
	return true
}

func (kind stackKind) stackStructure(root observation, length int, next map[int]observation) (Structure, bool) {
	row := make([]observation, 1, length)
	row[0] = root
	gaps := make([]Gap, 0, length-1)
	for last := root; len(row) < length; {
		following, ok := next[last.index]
		if !ok {
			return Structure{}, false
		}
		size := chordform.Distance(last.name(), following.name(), kind.degree)
		row = append(row, following)
		gaps = append(gaps, Gap{Steps: kind.degree - 1, Semitones: size})
		last = following
	}
	s := structure(kind.name, row, gaps)
	if kind.name == "quartal" && !slices.ContainsFunc(gaps, func(g Gap) bool { return g.Semitones != 5 }) {
		for _, o := range row {
			s.Roots = append(s.Roots, o.name())
		}
		slices.SortFunc(s.Roots, spelling.Spelling.Compare)
	} else {
		s.Roots = []spelling.Spelling{root.name()}
	}
	return s, true
}

func groupStructures(observed []observation, tones []Tone) []Structure {
	groups := make(map[int][]observation)
	for _, o := range observed {
		if key := tones[o.index].Group; key > 0 {
			groups[key] = append(groups[key], o)
		}
	}
	if len(groups) < 2 {
		return nil
	}
	var keys []int
	for group := range groups {
		keys = append(keys, group)
	}
	slices.Sort(keys)
	var out []Structure
	poly := Structure{Kind: "polychord"}
	for _, key := range keys {
		group := groups[key]
		readings := readVertical(group, spelling.Spelling{})
		if len(readings) == 0 {
			continue
		}
		component := structure("component", group, nil)
		component.Group, component.Readings = key, readings
		for _, r := range readings {
			component.Roots = append(component.Roots, r.Root)
		}
		slices.SortFunc(component.Roots, spelling.Spelling.Compare)
		component.Roots = slices.Compact(component.Roots)
		slices.Sort(component.Indices)
		poly.Indices = append(poly.Indices, component.Indices...)
		out = append(out, component)
	}
	if len(out) < 2 {
		return nil
	}
	slices.Sort(poly.Indices)
	return append(out, poly)
}
