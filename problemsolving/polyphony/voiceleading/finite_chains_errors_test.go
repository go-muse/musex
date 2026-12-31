package voiceleading_test

import (
	"errors"
	"math"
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

func assertFiniteChordError(t *testing.T, err error, layer, candidate, n int) {
	t.Helper()
	at, ok := errors.AsType[*vl.ChainChordError](err)
	require.True(t, ok, "missing ChainChordError: %v", err)
	require.NotNil(t, at)
	assert.Equal(t, layer, at.Layer)
	assert.Equal(t, candidate, at.Candidate)
	assert.Equal(t, n, at.Note)
	require.Error(t, at.Unwrap())
	assert.NotEmpty(t, at.Error())
	_, edge := errors.AsType[*vl.ChainConnectionError](err)
	assert.False(t, edge)
}

func assertFiniteEdgeError(t *testing.T, err error, layer, from, to int, cause error) {
	t.Helper()
	require.ErrorIs(t, err, cause)
	at, ok := errors.AsType[*vl.ChainConnectionError](err)
	require.True(t, ok, "missing ChainConnectionError: %v", err)
	require.NotNil(t, at)
	assert.Equal(t, layer, at.Layer)
	assert.Equal(t, from, at.FromIndex)
	assert.Equal(t, to, at.ToIndex)
	assert.ErrorIs(t, at.Unwrap(), cause)
	assert.NotEmpty(t, at.Error())
	_, vertex := errors.AsType[*vl.ChainChordError](err)
	assert.False(t, vertex)
}

func assertFiniteNoAddress(t *testing.T, err error) {
	t.Helper()
	_, vertex := errors.AsType[*vl.ChainChordError](err)
	_, edge := errors.AsType[*vl.ChainConnectionError](err)
	assert.False(t, vertex)
	assert.False(t, edge)
}

func TestFindChordChainsSystemAndParameterErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		change       func(*vl.ChordChainRequest)
		cause, inner error
	}{
		{"nil system", func(r *vl.ChordChainRequest) { r.System = nil }, vl.ErrNoSystem, nil},
		{"zero system", func(r *vl.ChordChainRequest) { r.System = &system.System{} }, vl.ErrUnset, system.ErrInvalid},
		{"disabled distances with limits", func(r *vl.ChordChainRequest) { r.Conditions.Distances.Limits = []interval.Interval{ivl(t, "P8")} }, vl.ErrOption, nil},
		{"unknown norm", func(r *vl.ChordChainRequest) { r.Conditions.Distances.Rule = vl.DistanceRule(255) }, vl.ErrOption, nil},
		{"builtin with limits", func(r *vl.ChordChainRequest) {
			r.Conditions.Distances = vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies, Limits: []interval.Interval{ivl(t, "P8")}}
		}, vl.ErrOption, nil},
		{"custom missing limits", func(r *vl.ChordChainRequest) { r.Conditions.Distances.Rule = vl.DistanceCustom }, vl.ErrOption, nil},
		{"unknown perfect", func(r *vl.ChordChainRequest) { r.Conditions.Parallels.Perfect = vl.PerfectSet(255) }, vl.ErrOption, nil},
		{"compound without perfect", func(r *vl.ChordChainRequest) { r.Conditions.Parallels.Compound = true }, vl.ErrOption, nil},
		{"unisons without perfect", func(r *vl.ChordChainRequest) { r.Conditions.Parallels.Unisons = true }, vl.ErrOption, nil},
		{"inapplicable SATB", func(r *vl.ChordChainRequest) { r.Conditions.Distances.Rule = vl.DistanceMT21SATB }, vl.ErrOption, nil},
		{"inapplicable OMT SATB", func(r *vl.ChordChainRequest) { r.Conditions.Distances.Rule = vl.DistanceOMTSATB }, vl.ErrOption, nil},
		{"custom wrong pair count", func(r *vl.ChordChainRequest) {
			r.Conditions.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{{}, {}, {}}}
		}, vl.ErrOption, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, empty := range []bool{false, true} {
				r := finiteRequest(t, []string{"C4", "E4"})
				if !empty {
					r.Layers = [][]chord.Chord{nil, {chordOf(t, "D4", "F4")}}
				}
				tc.change(&r)
				rows, err := vl.FindChordChains(r)
				require.ErrorIs(t, err, tc.cause)
				if tc.inner != nil {
					assert.ErrorIs(t, err, tc.inner)
				}
				assert.Nil(t, rows)
				assertFiniteNoAddress(t, err)
			}
		})
	}
	t.Run("one voice norms remain inapplicable without transitions", func(t *testing.T) {
		for _, norm := range []vl.DistanceNorm{
			{Rule: vl.DistanceMT21SATB}, {Rule: vl.DistanceOMTSATB}, {Rule: vl.DistanceOMTFirstSpecies},
			{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}},
		} {
			for _, layers := range [][][]chord.Chord{nil, {nil}} {
				r := finiteRequest(t, []string{"C4"})
				r.Conditions.Distances = norm
				r.Layers = layers
				rows, err := vl.FindChordChains(r)
				require.ErrorIs(t, err, vl.ErrOption)
				assert.Nil(t, rows)
				assertFiniteNoAddress(t, err)
			}
		}
	})
	rows, err := vl.FindChordChains(vl.ChordChainRequest{})
	require.ErrorIs(t, err, vl.ErrNoSystem)
	assert.Nil(t, rows)
	assertFiniteNoAddress(t, err)
}

func TestFindChordChainsVertexErrorsAndPriority(t *testing.T) {
	t.Parallel()
	half := note.MustFromASPN(spelling.MustParse("E+1/2"), 4, cents.Zero(), nil)
	tests := []struct {
		name         string
		bad          chord.Chord
		cause, inner error
		n            int
	}{
		{"unset", chord.Chord{}, vl.ErrUnset, chord.ErrUnset, -1},
		{"empty", chord.MustNew(), vl.ErrVoiceCount, nil, -1},
		{"wrong voice count", chordOf(t, "C4"), vl.ErrVoiceCount, nil, -1},
		{"first no octave", chord.MustNew(nameOf(t, "C"), noteOf(t, "E4", nil)), vl.ErrNoOctave, nil, 0},
		{"second no octave", chord.MustNew(noteOf(t, "C4", nil), nameOf(t, "E")), vl.ErrNoOctave, nil, 1},
		{"inadmissible", chord.MustNew(noteOf(t, "C4", nil), half), system.ErrInadmissible, nil, 1},
		{"note order precedes later spelling", chord.MustNew(nameOf(t, "C"), half), vl.ErrNoOctave, nil, 0},
		{"voice count before notes", chord.MustNew(nameOf(t, "C")), vl.ErrVoiceCount, nil, -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// A valid candidate precedes the bad one, including an exact duplicate.
			// Later layers contain another error, proving the address is the first.
			for layer := -1; layer < 4; layer++ {
				r := finiteRequest(t, []string{"C4", "E4"}, [][]string{{"D4", "F4"}}, [][]string{{"D4", "F4"}}, [][]string{{"D4", "F4"}}, [][]string{{"D4", "F4"}})
				index := 2
				if layer == -1 {
					// Start establishes its own voice count, so a one-voice start is valid.
					if tc.name == "wrong voice count" || tc.name == "voice count before notes" {
						continue
					}
					r.Start = tc.bad
					index = -1
				} else {
					r.Layers[layer] = []chord.Chord{r.Layers[layer][0], r.Layers[layer][0], tc.bad}
				}
				if layer < 3 {
					r.Layers[layer+1] = []chord.Chord{{}}
				}
				rows, err := vl.FindChordChains(r)
				require.ErrorIs(t, err, tc.cause)
				if tc.inner != nil {
					assert.ErrorIs(t, err, tc.inner)
				}
				assert.Nil(t, rows)
				assertFiniteChordError(t, err, layer, index, tc.n)
			}
		})
	}
	t.Run("after empty and rejected start", func(t *testing.T) {
		r := finiteRequest(t, []string{"E4", "C4"}, [][]string{}, [][]string{{"C4", "E4"}}, [][]string{{"C4", "E4"}})
		r.Conditions.NoCrossings = true
		r.Layers[2] = []chord.Chord{chord.MustNew(noteOf(t, "C4", nil), nameOf(t, "E"))}
		rows, err := vl.FindChordChains(r)
		require.ErrorIs(t, err, vl.ErrNoOctave)
		assert.Nil(t, rows)
		assertFiniteChordError(t, err, 2, 0, 1)
	})
}

func TestFindChordChainsValidationStages(t *testing.T) {
	t.Parallel()
	t.Run("system before options and start", func(t *testing.T) {
		r := vl.ChordChainRequest{Conditions: vl.ChainConditions{Parallels: vl.ParallelOptions{Compound: true}}}
		_, err := vl.FindChordChains(r)
		require.ErrorIs(t, err, vl.ErrNoSystem)
		assertFiniteNoAddress(t, err)
		r.System = &system.System{}
		_, err = vl.FindChordChains(r)
		require.ErrorIs(t, err, system.ErrInvalid)
		assertFiniteNoAddress(t, err)
		r.System = system.Traditional()
		_, err = vl.FindChordChains(r)
		require.ErrorIs(t, err, vl.ErrOption)
		assertFiniteNoAddress(t, err)
		r.Conditions = vl.ChainConditions{}
		_, err = vl.FindChordChains(r)
		require.ErrorIs(t, err, chord.ErrUnset)
		assertFiniteChordError(t, err, -1, -1, -1)
	})
	t.Run("all vertices before applicability and edges", func(t *testing.T) {
		r := finiteRequest(t, []string{"C4", "E4"}, [][]string{}, [][]string{{"C4", "E4"}})
		r.Conditions.Distances.Rule = vl.DistanceMT21SATB
		r.Layers[1][0] = chord.MustNew(noteOf(t, "C4", nil), nameOf(t, "E"))
		_, err := vl.FindChordChains(r)
		require.ErrorIs(t, err, vl.ErrNoOctave)
		assertFiniteChordError(t, err, 1, 0, 1)
		r.Layers[1][0] = chordOf(t, "C4", "E4")
		_, err = vl.FindChordChains(r)
		require.ErrorIs(t, err, vl.ErrOption)
		assertFiniteNoAddress(t, err)
		r = finiteOverflowRequest(t)
		r.Layers = append(r.Layers, []chord.Chord{{}})
		_, err = vl.FindChordChains(r)
		require.ErrorIs(t, err, chord.ErrUnset)
		assertFiniteChordError(t, err, 1, 0, -1)
	})
	t.Run("current sonority is measured before next candidate", func(t *testing.T) {
		r := finiteRequest(t, []string{"C4", "E4"})
		r.Start = chord.MustNew(aspnNote(t, "C", math.MinInt), aspnNote(t, "C", math.MaxInt))
		r.Layers = [][]chord.Chord{{{}}}
		rows, err := vl.FindChordChains(r)
		require.ErrorIs(t, err, interval.ErrOutOfRange)
		assert.Nil(t, rows)
		at, ok := errors.AsType[*vl.ChainChordError](err)
		require.True(t, ok)
		assert.Equal(t, -1, at.Layer)
		assert.Equal(t, -1, at.Candidate)
	})
}

func finiteOverflowRequest(t testing.TB) vl.ChordChainRequest {
	t.Helper()
	a := chord.MustNew(aspnNote(t, "C", 0), aspnNote(t, "C", 0))
	b := chord.MustNew(aspnNote(t, "C", math.MaxInt/12), aspnNote(t, "C", math.MaxInt/12))
	return vl.ChordChainRequest{Start: a, Layers: [][]chord.Chord{{b}}, System: system.Traditional()}
}

func TestFindChordChainsAllEdgesMeasured(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		change          func(*vl.ChordChainRequest)
		layer, from, to int
	}{
		{"FC-E1 reachable", func(*vl.ChordChainRequest) {}, 0, -1, 0},
		{"safe candidate before error", func(r *vl.ChordChainRequest) { r.Layers[0] = []chord.Chord{r.Start, r.Start, r.Layers[0][0]} }, 0, -1, 2},
		{"late edge after empty", func(r *vl.ChordChainRequest) { r.Layers = [][]chord.Chord{nil, {r.Start}, {r.Layers[0][0]}} }, 2, 0, 0},
		{"late edge after crossed start", func(r *vl.ChordChainRequest) {
			a, b := r.Start, r.Layers[0][0]
			r.Start = chordOf(t, "C1", "C0")
			r.Layers = [][]chord.Chord{{a}, {b}}
			r.Conditions.NoCrossings = true
		}, 1, 0, 0},
		{"late edge after distance rejection", func(r *vl.ChordChainRequest) {
			a, b := r.Start, r.Layers[0][0]
			r.Start = chordOf(t, "C0", "G2")
			r.Layers = [][]chord.Chord{{a}, {b}}
			r.Conditions.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}
		}, 1, 0, 0},
		{"late edge after parallel dead end", func(r *vl.ChordChainRequest) {
			a, b := r.Start, r.Layers[0][0]
			r.Start = chordOf(t, "C0", "G0")
			r.Layers = [][]chord.Chord{{chordOf(t, "D0", "A0")}, {a}, {b}}
			r.Conditions.Parallels = vl.ParallelOptions{Perfect: vl.PerfectBoth}
		}, 2, 0, 0},
		{"original from index order", func(r *vl.ChordChainRequest) {
			a, b := r.Start, r.Layers[0][0]
			r.Layers = [][]chord.Chord{nil, {a, a, b}, {a, a, b}}
		}, 2, 0, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := finiteOverflowRequest(t)
			tc.change(&r)
			rows, err := vl.FindChordChains(r)
			assert.Nil(t, rows)
			assertFiniteEdgeError(t, err, tc.layer, tc.from, tc.to, system.ErrOutOfRange)
		})
	}
	t.Run("empty layer does not create a bridging edge", func(t *testing.T) {
		r := finiteOverflowRequest(t)
		r.Layers = [][]chord.Chord{nil, r.Layers[0]}
		rows, err := vl.FindChordChains(r)
		require.NoError(t, err)
		assert.Empty(t, rows)
		r = finiteOverflowRequest(t)
		r.Layers = [][]chord.Chord{{r.Start}, nil, r.Layers[0]}
		rows, err = vl.FindChordChains(r)
		require.NoError(t, err)
		assert.Empty(t, rows)
	})
	t.Run("applicability precedes overflowing edge", func(t *testing.T) {
		r := finiteOverflowRequest(t)
		r.Conditions.Distances.Rule = vl.DistanceMT21SATB
		rows, err := vl.FindChordChains(r)
		require.ErrorIs(t, err, vl.ErrOption)
		assert.Nil(t, rows)
		assertFiniteNoAddress(t, err)
	})
	t.Run("individual move exceeds interval range", func(t *testing.T) {
		r := vl.ChordChainRequest{Start: chord.MustNew(aspnNote(t, "C", math.MinInt)), Layers: [][]chord.Chord{{chord.MustNew(aspnNote(t, "C", math.MaxInt))}}, System: system.Traditional()}
		rows, err := vl.FindChordChains(r)
		assert.Nil(t, rows)
		assertFiniteEdgeError(t, err, 0, -1, 0, interval.ErrOutOfRange)
	})
}

func TestFindChordChainsParallelPairErrorsAreNotFiltered(t *testing.T) {
	t.Parallel()
	q := math.MaxInt / 20
	ns := []note.Note{aspnNote(t, "C", -q), aspnNote(t, "C", 0), aspnNote(t, "C", q), aspnNote(t, "C", 0), aspnNote(t, "C", -q)}
	next := append([]note.Note(nil), ns...)
	next[0] = aspnNote(t, "C", -q+1)
	next[1] = aspnNote(t, "C", 1)
	r := vl.ChordChainRequest{Start: chord.MustNew(ns...), Layers: [][]chord.Chord{{chord.MustNew(next...)}}, System: system.Traditional()}
	// Adjacent intervals and the outer span fit; zero/one-octave moves fit.
	// Only measuring the nonadjacent pair (0,2) overflows. Pair (0,1)
	// already violates compound-octave parallelism, which must not stop it.
	rows, err := vl.FindChordChains(r)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	r.Conditions.Parallels = vl.ParallelOptions{Perfect: vl.PerfectBoth, Compound: true}
	rows, err = vl.FindChordChains(r)
	assert.Nil(t, rows)
	assertFiniteEdgeError(t, err, 0, -1, 0, system.ErrOutOfRange)
	r.Layers = [][]chord.Chord{nil, {r.Start}, r.Layers[0]}
	rows, err = vl.FindChordChains(r)
	assert.Nil(t, rows)
	assertFiniteEdgeError(t, err, 2, 0, 0, system.ErrOutOfRange)
}

func TestFiniteChainErrorsAsValuesAndMust(t *testing.T) {
	t.Parallel()
	cause := errors.New("fixture cause")
	for _, at := range []*vl.ChainChordError{nil, {}, {Layer: 2, Candidate: 3, Note: 1}} {
		assert.Empty(t, at.Error())
		assert.NoError(t, at.Unwrap())
	}
	for _, at := range []*vl.ChainConnectionError{nil, {}, {Layer: 2, FromIndex: 3, ToIndex: 1}} {
		assert.Empty(t, at.Error())
		assert.NoError(t, at.Unwrap())
	}
	vertex := &vl.ChainChordError{Layer: 2, Candidate: 3, Note: 1, Err: cause}
	edge := &vl.ChainConnectionError{Layer: 2, FromIndex: 3, ToIndex: 1, Err: vertex}
	assert.NotEmpty(t, vertex.Error())
	assert.Same(t, cause, vertex.Unwrap())
	assert.NotEmpty(t, edge.Error())
	assert.Same(t, vertex, edge.Unwrap())
	assert.ErrorIs(t, edge, cause)
	got, ok := errors.AsType[*vl.ChainChordError](edge)
	require.True(t, ok)
	assert.Same(t, vertex, got)
	copyError := *vertex
	assert.Equal(t, vertex.Layer, copyError.Layer)
	assert.Same(t, cause, copyError.Err)
	for i, r := range []vl.ChordChainRequest{{}, {System: system.Traditional()},
		{Start: chordOf(t, "C4"), Layers: [][]chord.Chord{nil, {namesChord(t, "E")}}, System: system.Traditional()},
		{System: system.Traditional(), Conditions: vl.ChainConditions{Parallels: vl.ParallelOptions{Compound: true}}},
		finiteOverflowRequest(t)} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			_, want := vl.FindChordChains(r)
			require.Error(t, want)
			var panicValue any
			func() { defer func() { panicValue = recover() }(); vl.MustFindChordChains(r) }()
			actual, ok := panicValue.(error)
			require.True(t, ok, "panic must carry an error, got %T", panicValue)
			assert.IsType(t, want, actual)
			switch {
			case errors.Is(want, vl.ErrNoSystem):
				assert.ErrorIs(t, actual, vl.ErrNoSystem)
				assertFiniteNoAddress(t, actual)
			case errors.Is(want, vl.ErrOption):
				assert.ErrorIs(t, actual, vl.ErrOption)
				assertFiniteNoAddress(t, actual)
			case errors.Is(want, vl.ErrNoOctave):
				assert.ErrorIs(t, actual, vl.ErrNoOctave)
				assertFiniteChordError(t, actual, 1, 0, 0)
			case errors.Is(want, chord.ErrUnset):
				assert.ErrorIs(t, actual, chord.ErrUnset)
				assertFiniteChordError(t, actual, -1, -1, -1)
			default:
				assertFiniteEdgeError(t, actual, 0, -1, 0, system.ErrOutOfRange)
			}
		})
	}
}
