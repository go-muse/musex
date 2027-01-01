package voiceleading_test

import (
	"errors"
	"math"
	"math/big"
	"slices"
	"strconv"
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/interval"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Shared assertions use only the published Connect and FC contracts. The fixed
// musical expectations below remain independent of either search operation.
func assertMinimum(t *testing.T, req vl.ChordChainRequest, got *vl.MinimumMovementResult) {
	t.Helper()
	require.NotNil(t, got)
	assertFiniteChain(t, req, got.Chain)
	sum := new(big.Int)
	for _, c := range got.Chain.Connections {
		edge := new(big.Int)
		for _, move := range c.Moves {
			edge.Add(edge, new(big.Int).Abs(big.NewInt(int64(move.Chromatic))))
		}
		assert.Equal(t, big.NewInt(int64(c.Total)), edge)
		sum.Add(sum, edge)
	}
	assert.Equal(t, big.NewInt(int64(got.Total)), sum)
	assert.GreaterOrEqual(t, got.Total, system.Step(0))
}

// This adapter lets the inherited condition matrix check the single-result
// operation, including the nil result for every rejected complete chain.
func minimumChains(t *testing.T, req vl.ChordChainRequest) ([]vl.ChordChain, error) {
	t.Helper()
	got, err := vl.FindMinimumMovementChain(req)
	if err != nil {
		assert.Nil(t, got)
		return nil, err
	}
	if got == nil {
		return nil, nil
	}
	assertMinimum(t, req, got)
	assert.False(t, got.HasOtherMinimum) // All callers supply one candidate per layer.
	return []vl.ChordChain{got.Chain}, nil
}

func TestMinimumMovementMusicalScenarios(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		start      []string
		layers     [][][]string
		indices    []int
		total      int
		other      bool
		moves      [][]int
		conditions vl.ChainConditions
	}{
		{"A1 global rather than greedy", []string{"C4", "G4"}, [][][]string{{{"D4", "A4"}, {"A3", "D4"}}, {{"G3", "C4"}}}, []int{1, 0}, 12, false, [][]int{{-3, -5}, {-2, -2}}, vl.ChainConditions{}},
		{"A2 constraints disabled", []string{"C4", "G4"}, [][][]string{{{"D4", "A4"}}, {{"G3", "C4"}}}, []int{0, 0}, 20, false, [][]int{{2, 2}, {-7, -9}}, vl.ChainConditions{}},
		{"A2 parallel edge excluded", []string{"C4", "G4"}, [][][]string{{{"D4", "A4"}}, {{"G3", "C4"}}}, nil, 0, false, nil, vl.ChainConditions{Parallels: vl.ParallelOptions{Perfect: vl.PerfectBoth}}},
		{"A3 equal final convergence", []string{"C4", "G4"}, [][][]string{{{"D4", "A4"}, {"Bb3", "F4"}}, {{"C4", "G4"}}}, []int{0, 0}, 8, true, [][]int{{2, 2}, {-2, -2}}, vl.ChainConditions{}},
		{"A3 reordered candidates", []string{"C4", "G4"}, [][][]string{{{"Bb3", "F4"}, {"D4", "A4"}}, {{"C4", "G4"}}}, []int{0, 0}, 8, true, [][]int{{-2, -2}, {2, 2}}, vl.ChainConditions{}},
		{"A4 full lexicographic order", []string{"C4"}, [][][]string{{{"Ab4"}, {"D4"}}, {{"E4"}, {"A4"}}, {{"Bb4"}}}, []int{0, 1, 0}, 10, true, [][]int{{8}, {1}, {1}}, vl.ChainConditions{}},
		{"A5 duplicate candidates", []string{"C4"}, [][][]string{{{"D4"}, {"D4"}}, {{"C4"}}}, []int{0, 0}, 4, false, [][]int{{2}, {-2}}, vl.ChainConditions{}},
		{"A6 repeated positions", []string{"C4"}, [][][]string{{{"C4"}}, {{"C4"}}}, []int{0, 0}, 0, false, [][]int{{0}, {0}}, vl.ChainConditions{}},
		{"A8 a valid first edge can lead to a dead end", []string{"C4", "E4"}, [][][]string{{{"E4", "B4"}, {"E4", "C5"}}, {{"F4", "C5"}}, {{"G4", "E5"}}}, []int{1, 0, 0}, 19, false, [][]int{{4, 8}, {1, 0}, {2, 4}}, finiteConditions()},
		{"A9 internal empty layer", []string{"C4"}, [][][]string{{{"D4"}}, {}, {{"E4"}}}, nil, 0, false, nil, vl.ChainConditions{}},
		{"early convergence preserves alternatives", []string{"C4"}, [][][]string{{{"D4"}, {"Bb3"}}, {{"C4"}}, {{"D4"}, {"E4"}}}, []int{0, 0, 0}, 6, true, [][]int{{2}, {-2}, {2}}, vl.ChainConditions{}},
		{"more expensive alternative is not another minimum", []string{"C4"}, [][][]string{{{"D4"}, {"E4"}}, {{"C4"}}}, []int{0, 0}, 4, false, [][]int{{2}, {-2}}, vl.ChainConditions{}},
		{"opposing voices do not cancel", []string{"C4", "G4"}, [][][]string{{{"D4", "F4"}}}, []int{0}, 4, false, [][]int{{2, -2}}, vl.ChainConditions{}},
		{"voice order distinguishes equal cost candidates", []string{"C4", "C4"}, [][][]string{{{"D4", "F4"}, {"F4", "D4"}, {"D4", "F4"}}}, []int{0}, 7, true, [][]int{{2, 5}}, vl.ChainConditions{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := finiteRequest(t, tc.start, tc.layers...)
			req.Conditions = tc.conditions
			got, err := vl.FindMinimumMovementChain(req)
			require.NoError(t, err)
			if tc.indices == nil {
				assert.Nil(t, got)
				assert.Nil(t, vl.MustFindMinimumMovementChain(req))
				return
			}
			assertMinimum(t, req, got)
			assert.Equal(t, tc.indices, got.Chain.Indices)
			assert.Equal(t, system.Step(tc.total), got.Total)
			assert.Equal(t, tc.other, got.HasOtherMinimum)
			for i, c := range got.Chain.Connections {
				moves := make([]int, len(c.Moves))
				for j, m := range c.Moves {
					moves[j] = int(m.Chromatic)
				}
				assert.Equal(t, tc.moves[i], moves)
			}
			must := vl.MustFindMinimumMovementChain(req)
			assertMinimum(t, req, must)
			assert.Equal(t, got.Total, must.Total)
			assert.Equal(t, got.HasOtherMinimum, must.HasOtherMinimum)
			assert.Equal(t, got.Chain.Indices, must.Chain.Indices)
		})
	}
}

func TestMinimumMovementZeroAndGrowth(t *testing.T) {
	t.Parallel()
	for _, k := range []int{0, 1, 2, 128} {
		t.Run(strconv.Itoa(k), func(t *testing.T) {
			t.Parallel()
			req := finiteRequest(t, []string{"C4"})
			for range k {
				req.Layers = append(req.Layers, []chord.Chord{req.Start, chordOf(t, "D4")})
			}
			got, err := vl.FindMinimumMovementChain(req)
			require.NoError(t, err)
			assertMinimum(t, req, got)
			assert.Len(t, got.Chain.Indices, k)
			for _, i := range got.Chain.Indices {
				assert.Zero(t, i)
			}
			assert.Zero(t, got.Total)
			assert.False(t, got.HasOtherMinimum)
		})
	}
	for _, layers := range [][][]chord.Chord{nil, {}, {nil}, {{}}, {{chordOf(t, "C4")}, nil}, {nil, {chordOf(t, "C4")}}} {
		req := finiteRequest(t, []string{"C4"})
		req.Layers = layers
		got, err := vl.FindMinimumMovementChain(req)
		require.NoError(t, err)
		if len(layers) == 0 {
			assertMinimum(t, req, got)
			assert.Zero(t, got.Total)
			assert.False(t, got.HasOtherMinimum)
		} else {
			assert.Nil(t, got)
		}
	}
}

func TestMinimumMovementExactCostBoundaries(t *testing.T) {
	t.Parallel()
	a := chord.MustNew(aspnNote(t, "C", 0))
	b := chord.MustNew(aspnNote(t, "C", math.MaxInt/12))
	g := chord.MustNew(aspnNote(t, "G", math.MaxInt/12))
	require.NotNil(t, vl.ErrChainCostOutOfRange)
	d := new(big.Int).Mul(big.NewInt(int64(math.MaxInt/12)), big.NewInt(12))
	assert.Positive(t, new(big.Int).Sub(new(big.Int).Mul(d, big.NewInt(2)), big.NewInt(math.MaxInt)).Sign())
	for _, tc := range []struct {
		name    string
		layers  [][]chord.Chord
		total   system.Step
		indices []int
	}{
		{"E1 sum exceeds max", [][]chord.Chord{{b}, {a}}, 0, nil},
		{"E2 overflowing alternative", [][]chord.Chord{{b, a}, {a}}, 0, []int{1, 0}},
		{"near maximum exact comparison", [][]chord.Chord{{g, b}}, system.Step(math.MaxInt - 7), []int{1}},
		{"E3 max inclusive", [][]chord.Chord{{g}}, system.Step(math.MaxInt), []int{0}},
		{"E4 max plus seven", [][]chord.Chord{{g}, {b}}, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := vl.ChordChainRequest{Start: a, Layers: tc.layers, System: system.Traditional()}
			got, err := vl.FindMinimumMovementChain(req)
			if tc.indices == nil {
				require.ErrorIs(t, err, vl.ErrChainCostOutOfRange)
				assert.Nil(t, got)
				assert.NotErrorIs(t, err, system.ErrOutOfRange)
				assertFiniteNoAddress(t, err)
				var caught any
				func() { defer func() { caught = recover() }(); vl.MustFindMinimumMovementChain(req) }()
				e, ok := caught.(error)
				require.True(t, ok)
				assert.ErrorIs(t, e, vl.ErrChainCostOutOfRange)
				assertFiniteNoAddress(t, e)
			} else {
				require.NoError(t, err)
				assertMinimum(t, req, got)
				assert.Equal(t, tc.total, got.Total)
				assert.Equal(t, tc.indices, got.Chain.Indices)
				assert.False(t, got.HasOtherMinimum)
			}
		})
	}
	// A later malformed candidate must win over an overflowing accumulated cost.
	req := vl.ChordChainRequest{Start: a, Layers: [][]chord.Chord{{b}, {a}, {{}}}, System: system.Traditional()}
	got, err := vl.FindMinimumMovementChain(req)
	assert.Nil(t, got)
	require.ErrorIs(t, err, chord.ErrUnset)
	assertFiniteChordError(t, err, 2, 0, -1)
	assert.NotErrorIs(t, err, vl.ErrChainCostOutOfRange)
	req.Layers = [][]chord.Chord{{b}, {a}, {chord.MustNew(aspnNote(t, "C", math.MinInt))}}
	got, err = vl.FindMinimumMovementChain(req)
	assert.Nil(t, got)
	assertFiniteEdgeError(t, err, 2, 0, 0, interval.ErrOutOfRange)
	assert.NotErrorIs(t, err, vl.ErrChainCostOutOfRange)

}

func TestMinimumMovementSmallEnumerationOracle(t *testing.T) {
	t.Parallel()
	// 64 finite selections, each with at most 3^3 paths. Candidate order and
	// duplicates vary; exact totals and lexicographic comparison are independent.
	pool := []string{"Bb3", "C4", "D4", "E4"}
	for seed := range 64 {
		req := finiteRequest(t, []string{"C4"})
		for layer := range 3 {
			req.Layers = append(req.Layers, []chord.Chord{chordOf(t, pool[(seed+layer)%4]), chordOf(t, pool[(seed/4+layer)%4]), chordOf(t, pool[(seed/16+layer)%4])})
		}
		for _, conditions := range []vl.ChainConditions{{}, finiteConditions()} {
			req.Conditions = conditions
			rows, err := vl.FindChordChains(req)
			require.NoError(t, err)
			var best *big.Int
			var expected vl.ChordChain
			count := 0
			for _, row := range rows {
				sum := new(big.Int)
				for _, c := range row.Connections {
					sum.Add(sum, big.NewInt(int64(c.Total)))
				}
				if best == nil || sum.Cmp(best) < 0 {
					best = new(big.Int).Set(sum)
					expected = row
					count = 1
				} else if sum.Cmp(best) == 0 {
					count++
					if slices.Compare(row.Indices, expected.Indices) < 0 {
						expected = row
					}
				}
			}
			got, err := vl.FindMinimumMovementChain(req)
			require.NoError(t, err)
			if best == nil {
				assert.Nil(t, got)
				continue
			}
			assertMinimum(t, req, got)
			assert.Equal(t, best, big.NewInt(int64(got.Total)), "seed %d", seed)
			assert.Equal(t, expected.Indices, got.Chain.Indices)
			assert.Equal(t, count > 1, got.HasOtherMinimum)
			for i, s := range expected.Sonorities {
				assert.True(t, s.Equal(got.Chain.Sonorities[i]))
			}
		}
	}
	// A separate empty layer must agree on the absence of a complete path.
	req := finiteRequest(t, []string{"C4"}, [][]string{})
	rows, err := vl.FindChordChains(req)
	require.NoError(t, err)
	require.Empty(t, rows)
	got, err := vl.FindMinimumMovementChain(req)
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestMinimumMovementSentinelIsStable(t *testing.T) {
	t.Parallel()
	assert.True(t, errors.Is(vl.ErrChainCostOutOfRange, vl.ErrChainCostOutOfRange))
	assert.NotErrorIs(t, vl.ErrChainCostOutOfRange, system.ErrOutOfRange)
}
