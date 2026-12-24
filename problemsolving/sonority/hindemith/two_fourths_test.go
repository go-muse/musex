package hindemith_test

import (
	"slices"
	"testing"

	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/hindemith"
	"github.com/go-muse/musex/spelling"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests of this file pin the rule of the chord of two fourths
// (ХН-П7а, ХН-Т12, task 34.2): three pitch classes a, a+5, a+10. It is
// group V only in close position, with doublings of the lowest tone below
// and of the highest tone above; otherwise it is group III, with the root
// and the best interval from the lowest perfect fifth among all input
// notes, doublings included, or from the lowest fourth of the reduced
// chord when there is no fifth. Notes at one position are one note.

// pitchPos is the position of a note in semitones from C0 in the
// traditional system, for notes whose name does not cross the octave
// boundary.
func pitchPos(x note.Note) int {
	offsets := [7]int{0, 2, 4, 5, 7, 9, 11}
	num, den := x.Alteration().Fraction()
	if den != 1 {
		panic("a fractional alteration in a test note")
	}
	return 12*x.MustOctave().MustASPN() + offsets[x.Letter().Ordinal()] + num
}

// twoFourthsRow is one row of ХН-К3а. A chord without root has the zero
// root and best notes.
type twoFourthsRow struct {
	name     string
	notes    []note.Note
	anyOrder bool
	group    hindemith.Group
	sub      hindemith.Subgroup
	bass     note.Note
	root     note.Note
	hasRoot  bool
	bestLow  note.Note
	bestHigh note.Note
	bestName string
	value    int
}

func twoFourthsRows() []twoFourthsRow {
	c, f, bb, g, d := spelling.C(), spelling.F(), spelling.BFlat(), spelling.G(), spelling.D()
	v := func(name string, bass note.Note, notes ...note.Note) twoFourthsRow {
		return twoFourthsRow{
			name: name, notes: notes, group: hindemith.GroupV, sub: hindemith.SubNone, bass: bass, value: 11,
		}
	}
	iii := func(name string, sub hindemith.Subgroup, bass, root, low, high note.Note, bestName string, notes ...note.Note) twoFourthsRow {
		value := 7
		if sub == hindemith.Sub2 {
			value = 8
		}
		return twoFourthsRow{
			name: name, notes: notes, group: hindemith.GroupIII, sub: sub, bass: bass, root: root, hasRoot: true,
			bestLow: low, bestHigh: high, bestName: bestName, value: value,
		}
	}
	anyOrder := func(r twoFourthsRow) twoFourthsRow {
		r.anyOrder = true
		return r
	}
	const fifth, fourth = "perfect fifth", "perfect fourth"

	return []twoFourthsRow{
		v("close position C4 F4 Bb4", n(c, 4), n(c, 4), n(f, 4), n(bb, 4)),
		v("close position from another tone G3 C4 F4", n(g, 3), n(g, 3), n(c, 4), n(f, 4)),
		v("the spelling is not counted C4 F4 A#4", n(c, 4), n(c, 4), n(f, 4), n(spelling.ASharp(), 4)),
		v("lowest tone doubled below C3 C4 F4 Bb4", n(c, 3), n(c, 3), n(c, 4), n(f, 4), n(bb, 4)),
		v("highest tone doubled above C4 F4 Bb4 Bb5", n(c, 4), n(c, 4), n(f, 4), n(bb, 4), n(bb, 5)),
		v("both allowed doublings, lowest tone twice C2 C3 C4 F4 Bb4 Bb5", n(c, 2),
			n(c, 2), n(c, 3), n(c, 4), n(f, 4), n(bb, 4), n(bb, 5)),
		v("middle tone repeated at the same pitch C4 F4 F4 Bb4", n(c, 4), n(c, 4), n(f, 4), n(f, 4), n(bb, 4)),
		v("lowest tone repeated at the same pitch C4 C4 F4 Bb4", n(c, 4), n(c, 4), n(c, 4), n(f, 4), n(bb, 4)),
		anyOrder(iii("two fifths one above the other C3 G3 D4: the lower fifth", hindemith.Sub1,
			n(c, 3), n(c, 3), n(c, 3), n(g, 3), fifth, n(c, 3), n(g, 3), n(d, 4))),
		iii("lowest tone moved an octave up F4 Bb4 C5", hindemith.Sub1,
			n(f, 4), n(f, 4), n(f, 4), n(c, 5), fifth, n(f, 4), n(bb, 4), n(c, 5)),
		iii("highest tone moved an octave down Bb4 C5 F5", hindemith.Sub1,
			n(bb, 4), n(bb, 4), n(bb, 4), n(f, 5), fifth, n(bb, 4), n(c, 5), n(f, 5)),
		anyOrder(iii("lowest tone doubled above C4 F4 Bb4 C5", hindemith.Sub2,
			n(c, 4), n(f, 4), n(f, 4), n(c, 5), fifth, n(c, 4), n(f, 4), n(bb, 4), n(c, 5))),
		anyOrder(iii("middle tone doubled above C4 F4 Bb4 F5", hindemith.Sub2,
			n(c, 4), n(bb, 4), n(bb, 4), n(f, 5), fifth, n(c, 4), n(f, 4), n(bb, 4), n(f, 5))),
		iii("highest tone doubled below Bb3 C4 F4 Bb4", hindemith.Sub1,
			n(bb, 3), n(bb, 3), n(bb, 3), n(f, 4), fifth, n(bb, 3), n(c, 4), n(f, 4), n(bb, 4)),
		iii("middle tone doubled below F3 C4 F4 Bb4", hindemith.Sub1,
			n(f, 3), n(f, 3), n(f, 3), n(c, 4), fifth, n(f, 3), n(c, 4), n(f, 4), n(bb, 4)),
		iii("two fifths with doublings C4 F4 Bb4 C5 F5: the lower", hindemith.Sub2,
			n(c, 4), n(f, 4), n(f, 4), n(c, 5), fifth, n(c, 4), n(f, 4), n(bb, 4), n(c, 5), n(f, 5)),
		iii("two fifths from one lower note F4 C5 C6 Bb4: the lower upper note", hindemith.Sub1,
			n(f, 4), n(f, 4), n(f, 4), n(c, 5), fifth, n(f, 4), n(c, 5), n(c, 6), n(bb, 4)),
		iii("tones an octave apart without a fifth C3 F4 Bb4", hindemith.Sub2,
			n(c, 3), n(f, 4), n(c, 3), n(f, 4), fourth, n(c, 3), n(f, 4), n(bb, 4)),
		iii("doubling without a fifth C4 F4 F5 Bb5: the general rule", hindemith.Sub2,
			n(c, 4), n(f, 4), n(c, 4), n(f, 4), fourth, n(c, 4), n(f, 4), n(f, 5), n(bb, 5)),
	}
}

// samePair reports whether the dyad joins the two notes in either input
// order.
func samePair(d hindemith.Dyad, a, b note.Note) bool {
	return (d.From().Equal(a) && d.To().Equal(b)) || (d.From().Equal(b) && d.To().Equal(a))
}

// TestTwoFourthsControlExamples checks the 19 rows of ХН-К3а, the rows
// "in any order" in every order of the notes (ХН-Т12).
func TestTwoFourthsControlExamples(t *testing.T) {
	t.Parallel()

	for _, row := range twoFourthsRows() {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			check := func(ns []note.Note) {
				context := spelled(ns)
				c, err := hindemith.AnalyzeChord(trad(), ns)
				if !assert.NoError(t, err, context) {
					return
				}
				assert.Equal(t, row.group, c.Group(), "%s: group", context)
				assert.Equal(t, row.sub, c.Subgroup(), "%s: subgroup", context)
				assert.Equal(t, row.value, c.Value(), "%s: value", context)
				assert.True(t, c.Bass().Equal(row.bass), "%s: bass %v, want %v", context, c.Bass(), row.bass)
				if !assert.Equal(t, row.hasRoot, c.HasRoot(), "%s: has root", context) {
					return
				}
				if row.hasRoot {
					assert.True(t, c.Root().Equal(row.root), "%s: root %v, want %v", context, c.Root(), row.root)
					best := c.Best()
					if assert.True(t, best.IsValid(), "%s: best", context) {
						assert.True(t, samePair(best, row.bestLow, row.bestHigh),
							"%s: best %v -> %v, want %v and %v", context, best.From(), best.To(), row.bestLow, row.bestHigh)
						assert.Equal(t, row.bestName, best.Name(), "%s: best name", context)
						assert.True(t, best.Root().Equal(row.root), "%s: best root %v", context, best.Root())
					}
				} else {
					assert.False(t, c.Root().IsValid(), "%s: root", context)
					assert.False(t, c.Best().IsValid(), "%s: best", context)
				}
				assertEvidence(t, c, ns, context)
			}
			if row.anyOrder {
				permutations(row.notes, check)
				return
			}
			check(row.notes)
		})
	}
}

// classPositions is the classification of a chord as positions: what does
// not depend on the order of the notes (ХН-А7а, «Свойства»).
type classPositions struct {
	group   hindemith.Group
	sub     hindemith.Subgroup
	value   int
	bass    int
	root    int
	hasRoot bool
	best    [2]int
}

func positionsOf(c hindemith.Chord) classPositions {
	out := classPositions{group: c.Group(), sub: c.Subgroup(), value: c.Value(), bass: pitchPos(c.Bass()), hasRoot: c.HasRoot()}
	if c.HasRoot() {
		out.root = pitchPos(c.Root())
		a, b := pitchPos(c.Best().From()), pitchPos(c.Best().To())
		out.best = [2]int{min(a, b), max(a, b)}
	}
	return out
}

// TestTwoFourthsProperties checks the properties of ХН-А7а on every row of
// ХН-К3а and on further voicings, in every order of the notes: Best is one
// of the dyads and carries the root; the root is the lowest occurrence of
// its class; group V has no root and no best interval; n notes give
// n(n − 1)/2 dyads; the classification by positions does not depend on the
// order (ХН-Т4).
func TestTwoFourthsProperties(t *testing.T) {
	t.Parallel()

	chords := make([][]note.Note, 0, 32)
	for _, row := range twoFourthsRows() {
		chords = append(chords, row.notes)
	}
	c, f, bb := spelling.C(), spelling.F(), spelling.BFlat()
	chords = append(chords,
		[]note.Note{n(f, 3), n(c, 4), n(bb, 4)},
		[]note.Note{n(c, 4), n(bb, 4), n(f, 5)},
		[]note.Note{n(c, 3), n(f, 3), n(bb, 3), n(c, 4), n(f, 4), n(bb, 4)},
		[]note.Note{n(spelling.D(), 4), n(spelling.G(), 4), n(spelling.C(), 5), n(spelling.G(), 5)},
		[]note.Note{n(spelling.E(), 3), n(spelling.A(), 3), n(spelling.D(), 4), n(spelling.E(), 4)},
	)

	for _, ns := range chords {
		t.Run(spelled(ns), func(t *testing.T) {
			t.Parallel()
			want := positionsOf(analyzed(t, ns))
			permutations(ns, func(p []note.Note) {
				context := spelled(p)
				got := analyzed(t, p)
				assert.Equal(t, want, positionsOf(got), "%s: classification by positions", context)
				assert.Len(t, got.Notes(), len(p), context)
				assert.Len(t, got.Dyads(), len(p)*(len(p)-1)/2, context)
				if got.Group() == hindemith.GroupV {
					assert.False(t, got.HasRoot(), "%s: group V has no root", context)
					assert.False(t, got.Best().IsValid(), "%s: group V has no best interval", context)
					return
				}
				require.True(t, got.HasRoot(), context)
				best := got.Best()
				assert.True(t, slices.ContainsFunc(got.Dyads(), best.Equal), "%s: best is one of the dyads", context)
				assert.True(t, best.Root().Equal(got.Root()), "%s: best root %v", context, best.Root())
				root := pitchPos(got.Root())
				for _, x := range p {
					if (pitchPos(x)-root)%12 == 0 {
						assert.GreaterOrEqual(t, pitchPos(x), root, "%s: the root is the lowest of its class", context)
					}
				}
			})
		})
	}
}

// TestTwoFourthsDistinctPositions checks that notes at one position are one
// note, also in another spelling (ХН-П7а, item 1): a repetition is not a
// doubling, so the close position stays group V.
func TestTwoFourthsDistinctPositions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		notes []note.Note
	}{
		{"highest tone as A#4 and Bb4", []note.Note{n(spelling.C(), 4), n(spelling.F(), 4), n(spelling.ASharp(), 4), n(spelling.BFlat(), 4)}},
		{"middle tone as F4 and E#4", []note.Note{n(spelling.C(), 4), n(spelling.F(), 4), n(spelling.ESharp(), 4), n(spelling.BFlat(), 4)}},
		{"middle tone repeated in unison", []note.Note{n(spelling.C(), 4), n(spelling.F(), 4), n(spelling.BFlat(), 4), n(spelling.F(), 4)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			permutations(tc.notes, func(p []note.Note) {
				context := spelled(p)
				c := analyzed(t, p)
				assert.Equal(t, hindemith.GroupV, c.Group(), "%s: group", context)
				assert.Equal(t, hindemith.SubNone, c.Subgroup(), "%s: subgroup", context)
				assert.Equal(t, 11, c.Value(), "%s: value", context)
				assert.Equal(t, pitchPos(n(spelling.C(), 4)), pitchPos(c.Bass()), "%s: bass", context)
				assert.False(t, c.HasRoot(), context)
				assert.Len(t, c.Dyads(), 6, context)
			})
		})
	}
}

// TestTwoFourthsFluctuation checks ХН-К4 with chords of two fourths: 11, 8,
// 7 with two falls, and 11, 11 level (ХН-Т6).
func TestTwoFourthsFluctuation(t *testing.T) {
	t.Parallel()

	c, f, bb := spelling.C(), spelling.F(), spelling.BFlat()
	closeVoicing := []note.Note{n(c, 4), n(f, 4), n(bb, 4)}

	t.Run("fall, fall", func(t *testing.T) {
		t.Parallel()
		p, err := hindemith.AnalyzeProgression(trad(), [][]note.Note{
			closeVoicing,
			{n(c, 4), n(f, 4), n(bb, 4), n(c, 5)},
			{n(c, 3), n(spelling.G(), 3), n(spelling.D(), 4)},
		})
		require.NoError(t, err)
		values := make([]int, 0, 3)
		for _, ch := range p.Chords() {
			values = append(values, ch.Value())
		}
		assert.Equal(t, []int{11, 8, 7}, values)
		steps := p.Steps()
		require.Len(t, steps, 2)
		assert.Equal(t, hindemith.Fall, steps[0].Direction())
		assert.Equal(t, -3, steps[0].Delta())
		assert.Equal(t, hindemith.Fall, steps[1].Direction())
		assert.Equal(t, -1, steps[1].Delta())
	})
	t.Run("level", func(t *testing.T) {
		t.Parallel()
		p, err := hindemith.AnalyzeProgression(trad(), [][]note.Note{closeVoicing, {n(c, 3), n(c, 4), n(f, 4), n(bb, 4)}})
		require.NoError(t, err)
		require.Len(t, p.Chords(), 2)
		assert.Equal(t, 11, p.Chords()[0].Value())
		assert.Equal(t, 11, p.Chords()[1].Value())
		require.Len(t, p.Steps(), 1)
		assert.Equal(t, hindemith.Level, p.Steps()[0].Direction())
		assert.Equal(t, 0, p.Steps()[0].Delta())
	})
}

// TestDoublingsChangeOnlyTheTwoFourths checks the exception of ХН-Т3: a
// doubling of a tone of the chord of two fourths may change its class,
// while the augmented triad stays group V in any voicing.
func TestDoublingsChangeOnlyTheTwoFourths(t *testing.T) {
	t.Parallel()

	c, e, gs, f, bb := spelling.C(), spelling.E(), spelling.GSharp(), spelling.F(), spelling.BFlat()
	cases := []struct {
		name  string
		notes []note.Note
		group hindemith.Group
	}{
		{"two fourths in close position", []note.Note{n(c, 4), n(f, 4), n(bb, 4)}, hindemith.GroupV},
		{"two fourths with the lowest tone doubled above", []note.Note{n(c, 4), n(f, 4), n(bb, 4), n(c, 5)}, hindemith.GroupIII},
		{"two fourths with the middle tone doubled above", []note.Note{n(c, 4), n(f, 4), n(bb, 4), n(f, 5)}, hindemith.GroupIII},
		{"two fourths with the highest tone doubled above", []note.Note{n(c, 4), n(f, 4), n(bb, 4), n(bb, 5)}, hindemith.GroupV},
		{"augmented triad", []note.Note{n(c, 4), n(e, 4), n(gs, 4)}, hindemith.GroupV},
		{"augmented triad inverted", []note.Note{n(e, 4), n(gs, 4), n(c, 5)}, hindemith.GroupV},
		{"augmented triad spread", []note.Note{n(c, 3), n(gs, 3), n(e, 5)}, hindemith.GroupV},
		{"augmented triad with every tone doubled", []note.Note{n(c, 3), n(e, 4), n(gs, 4), n(c, 5), n(e, 5), n(gs, 3)}, hindemith.GroupV},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ch := analyzed(t, tc.notes)
			assert.Equal(t, tc.group, ch.Group(), spelled(tc.notes))
			assert.Equal(t, tc.group != hindemith.GroupV, ch.HasRoot())
		})
	}
}
