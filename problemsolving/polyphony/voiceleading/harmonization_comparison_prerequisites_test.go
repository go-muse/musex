package voiceleading_test

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/octave"
	"github.com/go-muse/musex/octave/number"
	"github.com/go-muse/musex/pitch"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This entire file can be tested alone as a command-line test package before
// the new API exists. It has no feature stub or dependency on new DTOs.
func hcExtremeNote(t testing.TB, name string, n int) note.Note {
	t.Helper()
	o, err := octave.FromNumber(n, number.MustNew(0, 0))
	require.NoError(t, err)
	p, err := pitch.New(spelling.MustParse(name), o)
	require.NoError(t, err)
	result, err := note.FromPitch(p, cents.Zero(), nil)
	require.NoError(t, err)
	return result
}
func hcPrerequisiteChord(t *testing.T, names ...string) chord.Chord {
	t.Helper()
	ns := make([]note.Note, len(names))
	for i, n := range names {
		p, err := pitch.FromASPN(spelling.MustParse(n[:len(n)-1]), int(n[len(n)-1]-'0'))
		require.NoError(t, err)
		ns[i], err = note.FromPitch(p, cents.Zero(), nil)
		require.NoError(t, err)
	}
	c, err := chord.New(ns...)
	require.NoError(t, err)
	return c
}
func TestHarmonizationComparisonPublicPrerequisites(t *testing.T) {
	t.Parallel()
	sys := system.Traditional()
	q := math.MaxInt / 12
	d := system.Step(12 * q)
	assert.Equal(t, system.Step(math.MaxInt-7), d)
	a := chord.MustNew(hcExtremeNote(t, "C", 0), hcExtremeNote(t, "C", 0))
	b := chord.MustNew(hcExtremeNote(t, "C", 0), hcExtremeNote(t, "C", q))
	both := chord.MustNew(hcExtremeNote(t, "C", q), hcExtremeNote(t, "C", q))
	sa, err := vl.NewSonority(a, sys)
	require.NoError(t, err)
	sb, err := vl.NewSonority(b, sys)
	require.NoError(t, err)
	sc, err := vl.NewSonority(both, sys)
	require.NoError(t, err)
	for _, ends := range [][2]*vl.Sonority{{sa, sb}, {sb, sa}} {
		c, err := vl.Connect(ends[0], ends[1])
		require.NoError(t, err)
		assert.Equal(t, d, c.Total)
	}
	_, err = vl.Connect(sa, sc)
	assert.ErrorIs(t, err, system.ErrOutOfRange)
	for _, tc := range []struct {
		name                             string
		notes                            []string
		weights                          map[int]float64
		finiteContributions, finiteScore bool
	}{
		{"E3a", []string{"C4", "G4", "G4"}, map[int]float64{7: math.MaxFloat64}, false, false},
		{"E3b", []string{"C4", "E4", "G4"}, map[int]float64{4: 0.75 * math.MaxFloat64, 7: 0.75 * math.MaxFloat64}, true, false},
		{"E4 position", []string{"C4", "G4"}, map[int]float64{7: 0.75 * math.MaxFloat64}, true, true},
		{"E5 negative", []string{"C4", "F4"}, map[int]float64{5: -0.75 * math.MaxFloat64, 7: 0.75 * math.MaxFloat64}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			weights := make([]float64, 12)
			for d, w := range tc.weights {
				weights[d] = w
			}
			p, err := sonance.NewPairProfile(weights)
			require.NoError(t, err)
			c := hcPrerequisiteChord(t, tc.notes...)
			_, err = vl.NewSonority(c, sys)
			require.NoError(t, err)
			s, err := sonance.ScoreNotes(sys, c.Notes(), p)
			require.NoError(t, err)
			finite := true
			for _, c := range s.Contributions() {
				finite = finite && !math.IsInf(c.Value(), 0) && !math.IsNaN(c.Value())
			}
			assert.Equal(t, tc.finiteContributions, finite)
			assert.Equal(t, tc.finiteScore, !math.IsInf(s.Value(), 0) && !math.IsNaN(s.Value()))
		})
	}
	// Factories must accept the fractional spelling used by validation tests,
	// while the explicit traditional system must reject it.
	n, err := note.FromPitch(pitch.MustFromASPN(spelling.MustParse("G+1/2"), 4), cents.Zero(), nil)
	require.NoError(t, err)
	_, err = chord.New(n)
	require.NoError(t, err)
	_, err = sys.Admits(n.Spelling())
	require.NoError(t, err)
	assert.False(t, sys.MustAdmits(n.Spelling()))
}

func hcSpelling(t testing.TB, text string) spelling.Spelling {
	t.Helper()
	if len(text) > 1 && strings.Trim(text[1:], "#") == "" {
		text = fmt.Sprintf("%s+%d", text[:1], len(text)-1)
	}
	if len(text) > 1 && strings.Trim(text[1:], "b") == "" {
		text = fmt.Sprintf("%s-%d", text[:1], len(text)-1)
	}
	s, err := spelling.Parse(text)
	require.NoError(t, err)
	return s
}
func hcNote(t testing.TB, token string, src settings.Source) note.Note {
	t.Helper()
	require.GreaterOrEqual(t, len(token), 2)
	p, err := pitch.FromASPN(hcSpelling(t, token[:len(token)-1]), int(token[len(token)-1]-'0'))
	require.NoError(t, err)
	n, err := note.FromPitch(p, cents.Zero(), src)
	require.NoError(t, err)
	return n
}
func hcName(t testing.TB, name string) note.Note {
	t.Helper()
	n, err := note.FromSpelling(hcSpelling(t, name), cents.Zero(), nil)
	require.NoError(t, err)
	return n
}
func hcChord(t testing.TB, names ...string) chord.Chord {
	t.Helper()
	ns := make([]note.Note, len(names))
	for i, n := range names {
		ns[i] = hcNote(t, n, nil)
	}
	c, err := chord.New(ns...)
	require.NoError(t, err)
	return c
}

type hcSource struct {
	mu      sync.Mutex
	current *settings.Settings
	calls   int
}

func (s *hcSource) Settings() *settings.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.current
}
func (s *hcSource) reset(next *settings.Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = next
	s.calls = 0
}
func (s *hcSource) count() int { s.mu.Lock(); defer s.mu.Unlock(); return s.calls }

func hcBaseAnalysis(t *testing.T, positions ...[]string) *vl.Analysis {
	t.Helper()
	lines := make([]*voice.Line, len(positions[0]))
	for v := range lines {
		elements := make([]voice.Element, len(positions))
		for p, ns := range positions {
			e, err := voice.NewSound(hcNote(t, ns[v], nil), voice.MustValueDuration(duration.MustNew(1, 4)))
			require.NoError(t, err)
			elements[p] = e
		}
		line, err := voice.New(elements...)
		require.NoError(t, err)
		lines[v] = line
	}
	a, err := vl.Analyze(lines, vl.Options{System: system.Traditional(), Order: vl.LowToHigh})
	require.NoError(t, err)
	return a
}

func TestHarmonizationComparisonMusicalPrerequisites(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id        string
		positions [][]string
		movement  int
		fifths    int
		values    []float64
	}{
		{"A", [][]string{{"C4", "G4"}, {"D4", "A4"}, {"G3", "C4"}}, 20, 1, []float64{2, 2, 1}},
		{"B", [][]string{{"C4", "G4"}, {"A3", "D4"}, {"G3", "C4"}}, 12, 0, []float64{2, 1, 1}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()
			weights := make([]float64, 12)
			weights[5] = 1
			weights[7] = 2
			profile := sonance.MustNewPairProfile(weights)
			total := system.Step(0)
			var previous *vl.Sonority
			for p, names := range tc.positions {
				c := hcChord(t, names...)
				s, err := vl.NewSonority(c, system.Traditional())
				require.NoError(t, err)
				if previous != nil {
					connection, err := vl.Connect(previous, s)
					require.NoError(t, err)
					total += connection.Total
				}
				previous = s
				score, err := sonance.ScoreNotes(system.Traditional(), c.Notes(), profile)
				require.NoError(t, err)
				assert.Equal(t, tc.values[p], score.Value())
			}
			assert.Equal(t, system.Step(tc.movement), total)
			found, err := hcBaseAnalysis(t, tc.positions...).FindParallels(vl.ParallelOptions{Perfect: vl.PerfectFifths})
			require.NoError(t, err)
			assert.Len(t, found, tc.fifths)
		})
	}
	for _, tc := range hcWrittenRuleCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			found, err := hcBaseAnalysis(t, tc.a, tc.b).FindParallels(vl.ParallelOptions{Perfect: vl.PerfectFifths, Compound: true})
			require.NoError(t, err)
			assert.Len(t, found, tc.fifths)
		})
	}
}

func hcWrittenRuleCases() []struct {
	name   string
	a, b   []string
	fifths int
} {
	return []struct {
		name   string
		a, b   []string
		fifths int
	}{
		{"ordinary", []string{"C4", "G4"}, []string{"D4", "A4"}, 1},
		{"enharmonic augmented fourth", []string{"Ab3", "D#4"}, []string{"G3", "D4"}, 0},
		{"hidden fifth", []string{"C4", "E4"}, []string{"D4", "A4"}, 0},
		{"contrary consecutive fifths", []string{"C4", "G4"}, []string{"G3", "D5"}, 0},
		{"different complete sizes", []string{"C4", "G4"}, []string{"D4", "A5"}, 0},
		{"oblique", []string{"C4", "G4"}, []string{"C4", "G5"}, 0},
		{"stationary", []string{"C4", "G4"}, []string{"C4", "G4"}, 0},
		{"enharmonic written motion at zero chromatic cost", []string{"C#4", "G#4"}, []string{"Db4", "Ab4"}, 1},
		{"minor second transposition", []string{"C4", "G4"}, []string{"Db4", "Ab4"}, 1},
	}
}

func hcMinIntDistanceChord(t testing.TB, reverse bool) chord.Chord {
	t.Helper()
	q := math.MaxInt / 12
	zero := hcExtremeNote(t, "C", 0)
	middle := hcExtremeNote(t, "C", -q/2)
	edge := hcExtremeNote(t, "E", -q-1)
	if reverse {
		zero, edge = edge, zero
	}
	c, err := chord.New(zero, zero, middle, edge, middle, zero)
	require.NoError(t, err)
	return c
}
func TestHarmonizationComparisonPairDistancePrerequisites(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		c := hcMinIntDistanceChord(t, reverse)
		_, err := vl.NewSonority(c, system.Traditional())
		require.NoError(t, err)
		ns := c.Notes()
		written, err := interval.BetweenPitches(system.Traditional(), ns[0].MustPitch(), ns[3].MustPitch())
		require.NoError(t, err)
		assert.Equal(t, 7*(math.MaxInt/12)+6, written.Size())
		distance, err := system.Traditional().Distance(ns[0].MustPitch(), ns[3].MustPitch())
		if reverse {
			assert.ErrorIs(t, err, system.ErrOutOfRange)
		} else {
			require.NoError(t, err)
			assert.Equal(t, system.Step(math.MinInt), distance)
		}
		_, err = sonance.ScoreNotes(system.Traditional(), c.Notes(), sonance.HuronPairProfile())
		assert.ErrorIs(t, err, sonance.ErrOutOfRange)
		assert.ErrorIs(t, err, system.ErrOutOfRange)
	}
}

func hcWrittenOverflowChord(t testing.TB) chord.Chord {
	t.Helper()
	q := math.MaxInt / 12
	a, b, c := hcExtremeNote(t, "C", 0), hcExtremeNote(t, "C", q), hcExtremeNote(t, "C", 2*q)
	result, err := chord.New(a, a, b, c, b, a)
	require.NoError(t, err)
	return result
}
func TestHarmonizationComparisonWrittenOverflowPrerequisite(t *testing.T) {
	t.Parallel()
	c := hcWrittenOverflowChord(t)
	_, err := vl.NewSonority(c, system.Traditional())
	require.NoError(t, err)
	ns := c.Notes()
	_, err = interval.BetweenPitches(system.Traditional(), ns[0].MustPitch(), ns[3].MustPitch())
	assert.ErrorIs(t, err, interval.ErrOutOfRange)
}

func hcTwelveSystem(t testing.TB, chromatic int) *system.System {
	t.Helper()
	def := system.Traditional().Definition()
	def.Name = "test-custom-twelve"
	// C,D,E,F,G,A,B have these offsets from the C boundary.
	def.Offsets = [letter.Count]int{0, 1, 3, 5, 6, 8, 10}
	def.Chromatic = chromatic
	s, err := system.New(def)
	require.NoError(t, err)
	return s
}

func TestHarmonizationComparisonCustomSystemPrerequisites(t *testing.T) {
	t.Parallel()
	for _, chromatic := range []int{1, 2} {
		sys := hcTwelveSystem(t, chromatic)
		assert.True(t, sys.IsValid())
		assert.Equal(t, 12, sys.Classes())
		assert.Equal(t, chromatic, sys.Chromatic())
		assert.False(t, sys.Equal(system.Traditional()))
		weights := make([]float64, 12)
		weights[5], weights[7] = 1, 2
		profile := sonance.MustNewPairProfile(weights)
		a, b := hcChord(t, "C4", "G4"), hcChord(t, "D4", "A4")
		if chromatic != 1 {
			_, err := sonance.ScoreNotes(sys, a.Notes(), profile)
			assert.ErrorIs(t, err, sonance.ErrUnsupportedSystem)
			continue
		}
		first, err := vl.NewSonority(a, sys)
		require.NoError(t, err)
		second, err := vl.NewSonority(b, sys)
		require.NoError(t, err)
		connection, err := vl.Connect(first, second)
		require.NoError(t, err)
		require.Len(t, connection.Moves, 2)
		assert.Equal(t, system.Step(1), connection.Moves[0].Chromatic)
		assert.Equal(t, system.Step(2), connection.Moves[1].Chromatic)
		assert.Equal(t, system.Step(3), connection.Total)
		for i, c := range []chord.Chord{a, b} {
			score, err := sonance.ScoreNotes(sys, c.Notes(), profile)
			require.NoError(t, err)
			assert.Equal(t, []float64{0, 2}[i], score.Value())
			assert.Equal(t, 1, score.Contributions()[[]int{6, 7}[i]].Count())
		}
	}
}
