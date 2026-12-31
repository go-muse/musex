package voiceleading_test

import (
	"strconv"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindChordChainsParallelConditions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		from, to []string
		opts     vl.ParallelOptions
		count    int
	}{
		{"disabled fifths", []string{"C4", "G4"}, []string{"D4", "A4"}, vl.ParallelOptions{}, 1},
		{"fifths", []string{"C4", "G4"}, []string{"D4", "A4"}, vl.ParallelOptions{Perfect: vl.PerfectFifths}, 0},
		{"fifths outside selection", []string{"C4", "G4"}, []string{"D4", "A4"}, vl.ParallelOptions{Perfect: vl.PerfectOctaves}, 1},
		{"octaves", []string{"C4", "C5"}, []string{"D4", "D5"}, vl.ParallelOptions{Perfect: vl.PerfectOctaves}, 0},
		{"octaves outside selection", []string{"C4", "C5"}, []string{"D4", "D5"}, vl.ParallelOptions{Perfect: vl.PerfectFifths}, 1},
		{"both includes fifths", []string{"C4", "G4"}, []string{"D4", "A4"}, vl.ParallelOptions{Perfect: vl.PerfectBoth}, 0},
		{"both includes octaves", []string{"C4", "C5"}, []string{"D4", "D5"}, vl.ParallelOptions{Perfect: vl.PerfectBoth}, 0},
		{"compound disabled", []string{"C4", "G5"}, []string{"D4", "A5"}, vl.ParallelOptions{Perfect: vl.PerfectFifths}, 1},
		{"compound enabled", []string{"C4", "G5"}, []string{"D4", "A5"}, vl.ParallelOptions{Perfect: vl.PerfectFifths, Compound: true}, 0},
		{"compound full sizes differ", []string{"C4", "G5"}, []string{"D4", "A6"}, vl.ParallelOptions{Perfect: vl.PerfectBoth, Compound: true}, 1},
		{"unisons disabled", []string{"C4", "C4"}, []string{"D4", "D4"}, vl.ParallelOptions{Perfect: vl.PerfectOctaves}, 1},
		{"unisons enabled", []string{"C4", "C4"}, []string{"D4", "D4"}, vl.ParallelOptions{Perfect: vl.PerfectOctaves, Unisons: true}, 0},
		{"nonadjacent pair", []string{"C4", "E4", "G4"}, []string{"D4", "F4", "A4"}, vl.ParallelOptions{Perfect: vl.PerfectBoth}, 0},
		{"hidden arrival is allowed", []string{"C4", "E4"}, []string{"D4", "A4"}, vl.ParallelOptions{Perfect: vl.PerfectBoth}, 1},
		{"consecutive different families allowed", []string{"C4", "G4"}, []string{"D4", "D5"}, vl.ParallelOptions{Perfect: vl.PerfectBoth}, 1},
		{"contrary arrival allowed", []string{"C4", "C5"}, []string{"D4", "D4"}, vl.ParallelOptions{Perfect: vl.PerfectBoth, Unisons: true}, 1},
		{"oblique arrival allowed", []string{"C4", "G4"}, []string{"C4", "C5"}, vl.ParallelOptions{Perfect: vl.PerfectBoth}, 1},
		{"repeated perfect interval allowed", []string{"C4", "G4"}, []string{"C4", "G4"}, vl.ParallelOptions{Perfect: vl.PerfectBoth}, 1},
		{"enharmonic diminished sixth is not fifth", []string{"C4", "G4"}, []string{"D4", "Bbb4"}, vl.ParallelOptions{Perfect: vl.PerfectBoth}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for edge := range 4 {
				r := finiteRequest(t, tc.from)
				r.Conditions.Parallels = tc.opts
				for layer := range 4 {
					ns := tc.from
					if layer >= edge {
						ns = tc.to
					}
					r.Layers = append(r.Layers, []chord.Chord{chordOf(t, ns...)})
				}
				rows, err := vl.FindChordChains(r)
				require.NoError(t, err)
				assert.Len(t, rows, tc.count, "edge %d", edge)
				for _, row := range rows {
					assertFiniteChain(t, r, row)
				}
			}
		})
	}
}

func TestFindChordChainsCrossingsAtEveryPosition(t *testing.T) {
	t.Parallel()
	for badAt := -1; badAt < 3; badAt++ {
		t.Run(strconv.Itoa(badAt), func(t *testing.T) {
			t.Parallel()
			r := finiteRequest(t, []string{"C4", "E4"}, [][]string{{"C4", "E4"}}, [][]string{{"C4", "E4"}}, [][]string{{"C4", "E4"}})
			if badAt == -1 {
				r.Start = chordOf(t, "E4", "C4")
			} else {
				r.Layers[badAt][0] = chordOf(t, "E4", "C4")
			}
			for _, enabled := range []bool{false, true} {
				r.Conditions.NoCrossings = enabled
				rows, err := vl.FindChordChains(r)
				require.NoError(t, err)
				if enabled {
					assert.Empty(t, rows)
				} else {
					require.Len(t, rows, 1)
					assertFiniteChain(t, r, rows[0])
				}
			}
		})
	}
	r := finiteRequest(t, []string{"C4", "C4"})
	r.Conditions.NoCrossings = true
	rows, err := vl.FindChordChains(r)
	require.NoError(t, err)
	assert.Len(t, rows, 1)
	r.Start = chordOf(t, "E4", "C4")
	rows, err = vl.FindChordChains(r)
	require.NoError(t, err)
	assert.Empty(t, rows)
	r.Conditions.NoCrossings = false
	rows, err = vl.FindChordChains(r)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assertNotesAre(t, []string{"E4", "C4"}, rows[0].Sonorities[0].MustNotes())
}

func TestFindChordChainsDistanceConditions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		ns    []string
		norm  vl.DistanceNorm
		count int
	}{
		{"A11 MT21 violation", []string{"C3", "E3", "G4", "C5"}, vl.DistanceNorm{Rule: vl.DistanceMT21SATB}, 0},
		{"A11 disabled", []string{"C3", "E3", "G4", "C5"}, vl.DistanceNorm{}, 1},
		{"OMT SATB bass limit", []string{"C2", "G4", "B4", "D5"}, vl.DistanceNorm{Rule: vl.DistanceOMTSATB}, 0},
		{"MT21 unlimited bass", []string{"C2", "G4", "B4", "D5"}, vl.DistanceNorm{Rule: vl.DistanceMT21SATB}, 1},
		{"OMT SATB boundary", []string{"C3", "G4", "G5", "G6"}, vl.DistanceNorm{Rule: vl.DistanceOMTSATB}, 1},
		{"P12 boundary", []string{"C4", "G5"}, vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies}, 1},
		{"beyond P12", []string{"C4", "A5"}, vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies}, 0},
		{"P9 remark is allowed", []string{"C4", "D5"}, vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies}, 1},
		{"custom P8", []string{"C4", "C5"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}, 1},
		{"augmented octave exceeds P8", []string{"C4", "C#5"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}, 0},
		{"diminished ninth exceeds P8", []string{"B#3", "C5"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}, 0},
		{"custom repeated limit", []string{"C4", "E4", "G4"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P5")}}, 1},
		{"custom per pair unlimited bass", []string{"C1", "C4", "G4"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{{}, ivl(t, "P5")}}, 1},
		{"crossed absolute interval is allowed", []string{"G4", "C4"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P5")}}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// Rotate the tested sonority through start and every layer. Other
			// positions use unisons, so only this position can violate the norm.
			for at := -1; at < 3; at++ {
				unison := make([]string, len(tc.ns))
				for i := range unison {
					unison[i] = "C4"
				}
				r := finiteRequest(t, unison, [][]string{unison}, [][]string{unison}, [][]string{unison})
				if at == -1 {
					r.Start = chordOf(t, tc.ns...)
				} else {
					r.Layers[at][0] = chordOf(t, tc.ns...)
				}
				r.Conditions.Distances = tc.norm
				rows, err := vl.FindChordChains(r)
				require.NoError(t, err)
				assert.Len(t, rows, tc.count, "position %d", at)
			}
			r := finiteRequest(t, tc.ns)
			r.Conditions.Distances = tc.norm
			rows, err := vl.FindChordChains(r)
			require.NoError(t, err)
			assert.Len(t, rows, tc.count, "start only")
		})
	}
}

func TestFindChordChainsQuarterToneSystemAndCents(t *testing.T) {
	t.Parallel()
	half := note.MustFromASPN(spelling.MustParse("E-1/2"), 4, cents.Zero(), nil)
	r := vl.ChordChainRequest{Start: chordOf(t, "C4"), Layers: [][]chord.Chord{{chord.MustNew(half)}, {chordOf(t, "F4")}, {chordOf(t, "G4")}}, System: system.QuarterTones24(), Conditions: finiteConditions()}
	rows, err := vl.FindChordChains(r)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assertFiniteChain(t, r, rows[0])
	assert.Equal(t, system.Step(7), rows[0].Connections[0].Total)
	assert.Equal(t, system.Step(3), rows[0].Connections[1].Total)
	assert.Equal(t, system.Step(4), rows[0].Connections[2].Total)
	r = finiteRequest(t, []string{"C4", "G4"}, [][]string{{"D4", "A4"}})
	altered := note.MustFromPitch(noteOf(t, "A4", nil).MustPitch(), cents.MustParse("-80"), nil)
	r.Layers[0][0] = chord.MustNew(noteOf(t, "D4", nil), altered)
	r.Conditions.Parallels = vl.ParallelOptions{Perfect: vl.PerfectBoth}
	rows, err = vl.FindChordChains(r)
	require.NoError(t, err)
	assert.Empty(t, rows, "cents do not conceal parallel fifths")
}
