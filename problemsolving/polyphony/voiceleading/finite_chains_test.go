package voiceleading_test

import (
	"strconv"
	"testing"

	"github.com/go-muse/musex/chord"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func finiteRequest(t testing.TB, start []string, layers ...[][]string) vl.ChordChainRequest {
	t.Helper()
	r := vl.ChordChainRequest{Start: chordOf(t, start...), System: system.Traditional()}
	for _, layer := range layers {
		cs := make([]chord.Chord, len(layer))
		for i, ns := range layer {
			cs[i] = chordOf(t, ns...)
		}
		r.Layers = append(r.Layers, cs)
	}
	return r
}

func finiteConditions() vl.ChainConditions {
	return vl.ChainConditions{NoCrossings: true, Parallels: vl.ParallelOptions{Perfect: vl.PerfectBoth}}
}

func finiteIndices(rows []vl.ChordChain) [][]int {
	result := make([][]int, len(rows))
	for i, row := range rows {
		result[i] = row.Indices
	}
	return result
}

// The expected selected notes come from the input indices, while Connect is
// checked independently through the existing public two-sonority operation.
func assertFiniteChain(t *testing.T, r vl.ChordChainRequest, row vl.ChordChain) {
	t.Helper()
	require.Len(t, row.Indices, len(r.Layers))
	require.Len(t, row.Sonorities, len(r.Layers)+1)
	require.Len(t, row.Connections, len(r.Layers))
	for i, s := range row.Sonorities {
		require.NotNil(t, s)
		want := r.Start
		if i > 0 {
			require.GreaterOrEqual(t, row.Indices[i-1], 0)
			require.Less(t, row.Indices[i-1], len(r.Layers[i-1]))
			want = r.Layers[i-1][row.Indices[i-1]]
		}
		ns := s.MustNotes()
		require.Len(t, ns, len(want.Notes()))
		for j, n := range want.Notes() {
			assert.True(t, n.Equal(ns[j]), "position %d voice %d", i, j)
			assert.Equal(t, n.Source(), ns[j].Source())
		}
		assert.Equal(t, vl.LowToHigh, s.MustOrder())
		assert.Empty(t, s.MustSilent())
		sys, explicit := s.MustSystem()
		assert.True(t, explicit)
		require.NotNil(t, sys)
		assert.True(t, r.System.Equal(sys))
		for j := range i {
			assert.NotSame(t, row.Sonorities[j], s)
		}
	}
	for i, c := range row.Connections {
		assert.Same(t, row.Sonorities[i], c.From)
		assert.Same(t, row.Sonorities[i+1], c.To)
		from := vl.MustNewSonority(r.Start, r.System)
		if i > 0 {
			from = vl.MustNewSonority(r.Layers[i-1][row.Indices[i-1]], r.System)
		}
		to := vl.MustNewSonority(r.Layers[i][row.Indices[i]], r.System)
		want := vl.MustConnect(from, to)
		assert.Equal(t, want.Total, c.Total)
		assert.Equal(t, want.Kind, c.Kind)
		assert.Equal(t, want.Moves, c.Moves)
		assert.Equal(t, want.Common, c.Common)
	}
}

func TestFindChordChainsScenarios(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		start   []string
		layers  [][][]string
		indices [][]int
		totals  [][]int
	}{
		{"A1 all four paths", []string{"C4"}, [][][]string{{{"D4"}, {"E4"}}, {{"F4"}, {"G4"}}, {{"A4"}}}, [][]int{{0, 0, 0}, {0, 1, 0}, {1, 0, 0}, {1, 1, 0}}, [][]int{{2, 3, 4}, {2, 5, 2}, {4, 1, 4}, {4, 3, 2}}},
		{"A2 parallel first edge", []string{"C4", "G4"}, [][][]string{{{"D4", "A4"}, {"E4", "C5"}}, {{"F4", "D5"}}, {{"G4", "E5"}}}, [][]int{{1, 0, 0}}, [][]int{{9, 3, 4}}},
		{"A3 no full path", []string{"C4", "G4"}, [][][]string{{{"D4", "A4"}}, {{"F4", "D5"}}, {{"G4", "E5"}}}, [][]int{}, nil},
		{"A4 first admissible edge is a dead end", []string{"C4", "E4"}, [][][]string{{{"E4", "B4"}, {"E4", "C5"}}, {{"F4", "C5"}}, {{"G4", "E5"}}}, [][]int{{1, 0, 0}}, nil},
		{"A5 first duplicate indices", []string{"C4"}, [][][]string{{{"D4"}, {"D4"}, {"E4"}}, {{"F4"}, {"F4"}}}, [][]int{{0, 0}, {2, 0}}, nil},
		{"A6 single layer", []string{"C4", "E4"}, [][][]string{{{"D4", "F4"}}}, [][]int{{0}}, [][]int{{3}}},
		{"A8 internal empty layer", []string{"C4"}, [][][]string{{{"D4"}}, {}, {{"E4"}}}, [][]int{}, nil},
		{"A9 repeated positions", []string{"C4"}, [][][]string{{{"C4"}}, {{"C4"}}}, [][]int{{0, 0}}, [][]int{{0, 0}}},
		{"three branching layers are lexicographic not ranked", []string{"C4"}, [][][]string{{{"E4"}, {"D4"}}, {{"G4"}, {"F4"}}, {{"B4"}, {"A4"}}}, [][]int{{0, 0, 0}, {0, 0, 1}, {0, 1, 0}, {0, 1, 1}, {1, 0, 0}, {1, 0, 1}, {1, 1, 0}, {1, 1, 1}}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := finiteRequest(t, tc.start, tc.layers...)
			r.Conditions = finiteConditions()
			rows, err := vl.FindChordChains(r)
			require.NoError(t, err)
			assert.Equal(t, tc.indices, finiteIndices(rows))
			require.Len(t, rows, len(tc.indices))
			for i, row := range rows {
				assertFiniteChain(t, r, row)
				if tc.totals != nil {
					totals := make([]int, len(row.Connections))
					for j, c := range row.Connections {
						totals[j] = int(c.Total)
					}
					assert.Equal(t, tc.totals[i], totals)
				}
			}
			must := vl.MustFindChordChains(r)
			assert.Equal(t, finiteIndices(rows), finiteIndices(must))
			for i := range must {
				assertFiniteChain(t, r, must[i])
			}
		})
	}
}

func TestFindChordChainsEmptyAndLong(t *testing.T) {
	t.Parallel()
	for _, k := range []int{0, 1, 2, 3, 128} {
		t.Run(strconv.Itoa(k), func(t *testing.T) {
			t.Parallel()
			r := finiteRequest(t, []string{"C4"})
			r.Conditions = finiteConditions()
			r.Layers = make([][]chord.Chord, k)
			for i := range r.Layers {
				r.Layers[i] = []chord.Chord{r.Start}
			}
			rows, err := vl.FindChordChains(r)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			assertFiniteChain(t, r, rows[0])
			for _, index := range rows[0].Indices {
				assert.Zero(t, index)
			}
			for _, c := range rows[0].Connections {
				assert.Zero(t, c.Total)
				require.Len(t, c.Moves, 1)
				assert.True(t, c.Moves[0].IsRepeat())
			}
		})
	}
	for _, layers := range [][][]chord.Chord{nil, {}, {nil}, {{}}, {{chordOf(t, "D4")}, nil}, {nil, {chordOf(t, "D4")}}, {{chordOf(t, "D4")}, {}, {chordOf(t, "E4")}}} {
		r := finiteRequest(t, []string{"C4"})
		r.Layers = layers
		rows, err := vl.FindChordChains(r)
		require.NoError(t, err)
		count := 0
		if len(layers) == 0 {
			count = 1
		}
		require.Len(t, rows, count)
		if count == 1 {
			assertFiniteChain(t, r, rows[0])
		}
	}
}

func TestFindChordChainsDoesNotTruncateSolutions(t *testing.T) {
	t.Parallel()
	r := finiteRequest(t, []string{"C4"})
	for range 9 {
		r.Layers = append(r.Layers, []chord.Chord{chordOf(t, "D4"), chordOf(t, "E4")})
	}
	rows, err := vl.FindChordChains(r)
	require.NoError(t, err)
	require.Len(t, rows, 512)
	for i, row := range rows {
		want := make([]int, 9)
		for bit := range want {
			want[bit] = (i >> (8 - bit)) & 1
		}
		assert.Equal(t, want, row.Indices)
		assertFiniteChain(t, r, row)
	}
}
