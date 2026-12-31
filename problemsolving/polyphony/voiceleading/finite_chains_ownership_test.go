package voiceleading_test

import (
	"sync"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindChordChainsDuplicatesAndSources(t *testing.T) {
	t.Parallel()
	first, second := &testSource{current: settings.Standard()}, &testSource{current: settings.Standard()}
	base := noteOf(t, "D4", first)
	duplicate := noteOf(t, "D4", second)
	shifted := note.MustFromPitch(base.MustPitch(), cents.MustParse("12"), second)
	enharmonic := noteOf(t, "Ebb4", second)
	register := noteOf(t, "D5", second)
	r := vl.ChordChainRequest{Start: chordOf(t, "C4"), Layers: [][]chord.Chord{{chord.MustNew(base), chord.MustNew(duplicate), chord.MustNew(shifted), chord.MustNew(enharmonic), chord.MustNew(register), chord.MustNew(base)}, {chord.MustNew(duplicate), chord.MustNew(base)}}, System: system.Traditional()}
	first.reset(nil)
	second.reset(nil)
	rows, err := vl.FindChordChains(r)
	require.NoError(t, err)
	require.Equal(t, [][]int{{0, 0}, {2, 0}, {3, 0}, {4, 0}}, finiteIndices(rows))
	for _, row := range rows {
		assertFiniteChain(t, r, row)
		assert.Same(t, second, row.Sonorities[2].MustNotes()[0].Source())
	}
	assert.Same(t, first, rows[0].Sonorities[1].MustNotes()[0].Source())
	assert.True(t, shifted.Equal(rows[1].Sonorities[1].MustNotes()[0]))
	assert.Equal(t, rows[0].Connections[0].Total, rows[1].Connections[0].Total)
	assert.Equal(t, rows[0].Connections[0].Total, rows[2].Connections[0].Total)
	assert.Zero(t, first.count())
	assert.Zero(t, second.count())
	// Sources can change afterward; explicit-system measurements are snapshots.
	first.reset(settings.Standard())
	second.reset(settings.Standard())
	assert.Equal(t, system.Step(2), rows[0].Connections[0].Total)
	assert.Zero(t, first.count())
	assert.Zero(t, second.count())
}

func TestFindChordChainsDoesNotReadSourcesEvenOnFailure(t *testing.T) {
	t.Parallel()
	src := &testSource{current: settings.Standard()}
	n := noteOf(t, "C4", src)
	for _, sys := range []*system.System{nil, {}, system.Traditional()} {
		r := vl.ChordChainRequest{Start: chord.MustNew(n), Layers: [][]chord.Chord{{chord.MustNew(n)}}, System: sys}
		src.reset(nil)
		_, err := vl.FindChordChains(r)
		if sys == nil {
			assert.ErrorIs(t, err, vl.ErrNoSystem)
		} else if !sys.IsValid() {
			assert.Error(t, err)
		} else {
			assert.NoError(t, err)
		}
		assert.Zero(t, src.count())
	}
}

func TestFindChordChainsOwnsInputAndResultContainers(t *testing.T) {
	t.Parallel()
	r := finiteRequest(t, []string{"C4", "E4", "G4"}, [][]string{{"C4", "F4", "A4"}, {"C4", "F4", "B4"}}, [][]string{{"C4", "G4", "C5"}}, [][]string{{"C4", "A4", "D5"}})
	// Built-in systems are shared immutable pointers. Only overwrite a
	// caller-owned wrapper when testing the search's input snapshot.
	requestSystem := *r.System
	r.System = &requestSystem
	r.Conditions.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P12")}}
	beforeStart := r.Start
	beforeLayers := make([][]chord.Chord, len(r.Layers))
	for i := range r.Layers {
		beforeLayers[i] = append([]chord.Chord(nil), r.Layers[i]...)
	}
	beforeSystem := *r.System
	beforeLimit := r.Conditions.Distances.Limits[0]
	rows, err := vl.FindChordChains(r)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for i, n := range beforeStart.Notes() {
		assert.True(t, n.Equal(r.Start.Notes()[i]))
	}
	for l, cs := range beforeLayers {
		for c, ns := range cs {
			for v, n := range ns.Notes() {
				assert.True(t, n.Equal(r.Layers[l][c].Notes()[v]))
			}
		}
	}
	assert.True(t, beforeSystem.Equal(r.System))
	assert.True(t, beforeLimit.Equal(r.Conditions.Distances.Limits[0]))
	for _, row := range rows {
		assertFiniteChain(t, r, row)
	}
	fresh, err := vl.FindChordChains(r)
	require.NoError(t, err)
	for _, a := range rows {
		for _, b := range fresh {
			for _, x := range a.Sonorities {
				for _, y := range b.Sonorities {
					assert.NotSame(t, x, y)
				}
			}
		}
	}
	for _, x := range rows[0].Sonorities {
		for _, y := range rows[1].Sonorities {
			assert.NotSame(t, x, y)
		}
	}
	// Mutate all input container levels, a chord value, limits, and the
	// system wrapper. None may change an already returned chain.
	r.Start.MustReplaceAt(0, noteOf(t, "B3", nil))
	r.Layers[0][0].MustReplaceAt(0, noteOf(t, "B3", nil))
	r.Layers[0][1] = chordOf(t, "D4", "F4", "B4")
	r.Layers[1] = nil
	r.Layers = append(r.Layers[:0], nil)
	r.Conditions.Distances.Limits[0] = ivl(t, "P1")
	*r.System = system.System{}
	assertNotesAre(t, []string{"C4", "E4", "G4"}, rows[0].Sonorities[0].MustNotes())
	assertNotesAre(t, []string{"C4", "F4", "A4"}, rows[0].Sonorities[1].MustNotes())
	for _, row := range rows {
		for _, s := range row.Sonorities {
			sys, _ := s.MustSystem()
			assert.True(t, beforeSystem.Equal(sys))
		}
	}
	// Save independent observable values before mutations, not just slice headers.
	moves := append([]vl.VoiceMove(nil), rows[1].Connections[0].Moves...)
	common := append([]spelling.Spelling(nil), rows[1].Connections[0].Common...)
	require.NotEmpty(t, common)
	require.NotEmpty(t, moves)
	require.NotEmpty(t, rows[0].Connections[0].Common)
	require.NotEmpty(t, rows[0].Connections[0].Moves)
	rows[0].Indices[0] = 99
	assert.Equal(t, []int{1, 0, 0}, rows[1].Indices)
	rows[0].Connections[0].Moves[0].Voice = 99
	rows[0].Connections[0].Common[0] = spelling.D()
	assert.Equal(t, moves, rows[1].Connections[0].Moves)
	assert.Equal(t, common, rows[1].Connections[0].Common)
	assert.Zero(t, fresh[0].Connections[0].Moves[0].Voice)
	assert.True(t, spelling.C().Equal(fresh[0].Connections[0].Common[0]))
	// Every position wrapper is independent, even repeated start values.
	*rows[0].Sonorities[0] = vl.Sonority{}
	assert.True(t, rows[1].Sonorities[0].IsSet())
	assert.True(t, rows[0].Sonorities[1].IsSet())
	rows[0].Sonorities[1] = nil
	assert.True(t, rows[1].Sonorities[1].IsSet())
	rows[0].Connections[1] = vl.Connection{}
	assert.NotEmpty(t, rows[1].Connections[1].Moves)
	// User-made shallow copies deliberately share their containers.
	copyRow := rows[1]
	copyRow.Indices[0] = 7
	assert.Equal(t, 7, rows[1].Indices[0])
	copyRow.Connections[0].Moves[0].Voice = 8
	assert.Equal(t, 8, rows[1].Connections[0].Moves[0].Voice)
	*copyRow.Sonorities[0] = vl.Sonority{}
	assert.False(t, rows[1].Sonorities[0].IsSet())
	assert.True(t, fresh[1].Sonorities[0].IsSet())
}

func TestFindChordChainsRepeatedAndConcurrentCalls(t *testing.T) {
	t.Parallel()
	r := finiteRequest(t, []string{"C4"}, [][]string{{"E4"}, {"D4"}}, [][]string{{"G4"}, {"F4"}}, [][]string{{"B4"}, {"A4"}})
	r.Conditions = finiteConditions()
	want := [][]int{{0, 0, 0}, {0, 0, 1}, {0, 1, 0}, {0, 1, 1}, {1, 0, 0}, {1, 0, 1}, {1, 1, 0}, {1, 1, 1}}
	saved, err := vl.FindChordChains(r)
	require.NoError(t, err)
	require.Len(t, saved, len(want))
	const workers = 12
	results := make([][]vl.ChordChain, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			results[i], errs[i] = vl.FindChordChains(r)
			// All workers read the same immutable prior result while searching.
			for _, row := range saved {
				for _, s := range row.Sonorities {
					_ = s.MustNotes()
				}
			}
		})
	}
	wg.Wait()
	for i, rows := range results {
		require.NoError(t, errs[i])
		require.Len(t, rows, len(want))
		assert.Equal(t, want, finiteIndices(rows))
		for j, row := range rows {
			assertFiniteChain(t, r, row)
			assert.NotSame(t, saved[j].Sonorities[0], row.Sonorities[0])
		}
	}
	for i := range 3 {
		rows, e := vl.FindChordChains(r)
		require.NoError(t, e)
		assert.Equal(t, want, finiteIndices(rows), "repeat %d", i)
	}
}

func TestFindChordChainsRepeatedEdgeContainersAreIndependent(t *testing.T) {
	t.Parallel()
	r := finiteRequest(t, []string{"C4"}, [][]string{{"C4"}}, [][]string{{"C4"}}, [][]string{{"C4"}})
	rows, err := vl.FindChordChains(r)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	row := rows[0]
	require.Len(t, row.Connections, 3)
	for _, c := range row.Connections {
		require.Len(t, c.Moves, 1)
		require.Len(t, c.Common, 1)
	}
	row.Connections[0].Moves[0].Voice = 99
	row.Connections[0].Common[0] = spelling.D()
	for i := 1; i < 3; i++ {
		assert.Zero(t, row.Connections[i].Moves[0].Voice)
		assert.True(t, spelling.C().Equal(row.Connections[i].Common[0]))
	}
	*row.Sonorities[0] = vl.Sonority{}
	for i := 1; i < 4; i++ {
		assert.True(t, row.Sonorities[i].IsSet())
	}
}

func TestFindChordChainsCandidateEqualityKeepsNominalVoiceOrder(t *testing.T) {
	t.Parallel()
	r := finiteRequest(t, []string{"C4", "E4"}, [][]string{{"D4", "F4"}, {"F4", "D4"}, {"D4", "F4"}})
	rows, err := vl.FindChordChains(r)
	require.NoError(t, err)
	require.Equal(t, [][]int{{0}, {1}}, finiteIndices(rows))
	for _, row := range rows {
		assertFiniteChain(t, r, row)
	}
}
