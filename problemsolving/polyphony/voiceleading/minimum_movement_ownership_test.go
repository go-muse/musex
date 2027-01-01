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

func TestMinimumMovementDuplicateIdentityAndSources(t *testing.T) {
	t.Parallel()
	for _, variant := range []string{"duplicate", "source", "cents", "enharmonic"} {
		t.Run(variant, func(t *testing.T) {
			t.Parallel()
			first, second := &testSource{current: settings.Standard()}, &testSource{current: settings.Standard()}
			base := noteOf(t, "D4", first)
			other := base
			switch variant {
			case "source":
				other = noteOf(t, "D4", second)
			case "cents":
				other = note.MustFromPitch(base.MustPitch(), cents.MustParse("12"), second)
			case "enharmonic":
				other = noteOf(t, "Ebb4", second)
			}
			req := vl.ChordChainRequest{Start: chordOf(t, "C4"), Layers: [][]chord.Chord{{chord.MustNew(base), chord.MustNew(other)}, {chordOf(t, "C4")}}, System: system.Traditional()}
			first.reset(nil)
			second.reset(nil)
			got, err := vl.FindMinimumMovementChain(req)
			require.NoError(t, err)
			assertMinimum(t, req, got)
			assert.Equal(t, []int{0, 0}, got.Chain.Indices)
			assert.Equal(t, system.Step(4), got.Total)
			assert.Equal(t, variant == "cents" || variant == "enharmonic", got.HasOtherMinimum)
			assert.Same(t, first, got.Chain.Sonorities[1].MustNotes()[0].Source())
			assert.Zero(t, first.count())
			assert.Zero(t, second.count())
			assert.True(t, base.Equal(req.Layers[0][0].Notes()[0]))
			assert.True(t, other.Equal(req.Layers[0][1].Notes()[0]))
			// Reordering distinct, equally expensive spellings/corrections changes the
			// selected musical value, while a duplicate retains its first source.
			req.Layers[0][0], req.Layers[0][1] = req.Layers[0][1], req.Layers[0][0]
			again, err := vl.FindMinimumMovementChain(req)
			require.NoError(t, err)
			assertMinimum(t, req, again)
			assert.True(t, other.Equal(again.Chain.Sonorities[1].MustNotes()[0]))
			assert.Equal(t, got.Total, again.Total)
			assert.Equal(t, got.HasOtherMinimum, again.HasOtherMinimum)
			assert.Same(t, other.Source(), again.Chain.Sonorities[1].MustNotes()[0].Source())
			first.reset(settings.Standard())
			second.reset(settings.Standard())
			assert.Equal(t, system.Step(4), got.Total)
			assert.Zero(t, first.count())
			assert.Zero(t, second.count())
		})
	}
}

func TestMinimumMovementDoesNotReadSourcesEvenOnFailure(t *testing.T) {
	t.Parallel()
	src := &testSource{current: settings.Standard()}
	n := noteOf(t, "C4", src)
	for _, sys := range []*system.System{nil, {}, system.Traditional()} {
		req := vl.ChordChainRequest{Start: chord.MustNew(n), Layers: [][]chord.Chord{{chord.MustNew(n)}}, System: sys}
		src.reset(nil)
		got, err := vl.FindMinimumMovementChain(req)
		if sys == nil {
			require.ErrorIs(t, err, vl.ErrNoSystem)
			assert.Nil(t, got)
		} else if !sys.IsValid() {
			require.Error(t, err)
			assert.Nil(t, got)
		} else {
			require.NoError(t, err)
			assertMinimum(t, req, got)
		}
		assert.Zero(t, src.count())
	}
}

func TestMinimumMovementOwnsAllContainers(t *testing.T) {
	t.Parallel()
	req := finiteRequest(t, []string{"C4", "E4", "G4"}, [][]string{{"C4", "F4", "A4"}, {"C4", "F4", "B4"}}, [][]string{{"C4", "G4", "C5"}}, [][]string{{"C4", "A4", "D5"}})
	requestSystem := *req.System
	req.System = &requestSystem
	req.Conditions.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P12")}}
	beforeStart := req.Start
	beforeSystem := *req.System
	beforeLimit := req.Conditions.Distances.Limits[0]
	before := make([][]chord.Chord, len(req.Layers))
	for i := range before {
		before[i] = append([]chord.Chord(nil), req.Layers[i]...)
	}
	got, err := vl.FindMinimumMovementChain(req)
	require.NoError(t, err)
	assertMinimum(t, req, got)
	fresh, err := vl.FindMinimumMovementChain(req)
	require.NoError(t, err)
	assertMinimum(t, req, fresh)
	assert.NotSame(t, got, fresh)
	assert.True(t, beforeSystem.Equal(req.System))
	assert.True(t, beforeLimit.Equal(req.Conditions.Distances.Limits[0]))
	for i, n := range beforeStart.Notes() {
		assert.True(t, n.Equal(req.Start.Notes()[i]))
	}
	for l, cs := range before {
		for c, x := range cs {
			for v, n := range x.Notes() {
				assert.True(t, n.Equal(req.Layers[l][c].Notes()[v]))
			}
		}
	}
	for _, x := range got.Chain.Sonorities {
		for _, y := range fresh.Chain.Sonorities {
			assert.NotSame(t, x, y)
		}
	}
	req.Start.MustReplaceAt(0, noteOf(t, "B3", nil))
	req.Layers[0][0].MustReplaceAt(0, noteOf(t, "B3", nil))
	req.Layers[0][1] = chordOf(t, "D4", "F4", "B4")
	req.Layers[1] = nil
	req.Layers = append(req.Layers[:0], nil)
	req.Conditions.Distances.Limits[0] = ivl(t, "P1")
	*req.System = system.System{}
	assertNotesAre(t, []string{"C4", "E4", "G4"}, got.Chain.Sonorities[0].MustNotes())
	assertNotesAre(t, []string{"C4", "F4", "A4"}, got.Chain.Sonorities[1].MustNotes())
	for _, s := range got.Chain.Sonorities {
		sys, _ := s.MustSystem()
		assert.True(t, beforeSystem.Equal(sys))
	}
	indices := append([]int(nil), fresh.Chain.Indices...)
	moves := append([]vl.VoiceMove(nil), fresh.Chain.Connections[0].Moves...)
	common := append([]spelling.Spelling(nil), fresh.Chain.Connections[0].Common...)
	require.NotEmpty(t, common)
	require.NotEmpty(t, moves)
	got.Total = 999
	got.HasOtherMinimum = !fresh.HasOtherMinimum
	got.Chain.Indices[0] = 99
	got.Chain.Connections[0].Moves[0].Voice = 99
	got.Chain.Connections[0].Common[0] = spelling.D()
	assert.Equal(t, indices, fresh.Chain.Indices)
	assert.Equal(t, moves, fresh.Chain.Connections[0].Moves)
	assert.Equal(t, common, fresh.Chain.Connections[0].Common)
	assert.NotEqual(t, got.Total, fresh.Total)
	*got.Chain.Sonorities[0] = vl.Sonority{}
	assert.True(t, fresh.Chain.Sonorities[0].IsSet())
	assert.True(t, got.Chain.Sonorities[1].IsSet())
	got.Chain.Sonorities[1] = nil
	assert.True(t, fresh.Chain.Sonorities[1].IsSet())
	got.Chain.Connections[1] = vl.Connection{}
	assert.NotEmpty(t, fresh.Chain.Connections[1].Moves)
	copyResult := *fresh
	copyResult.Total = 777
	assert.NotEqual(t, copyResult.Total, fresh.Total)
	copyResult.Chain.Indices[0] = 7
	assert.Equal(t, 7, fresh.Chain.Indices[0])
	copyResult.Chain.Connections[0].Moves[0].Voice = 8
	assert.Equal(t, 8, fresh.Chain.Connections[0].Moves[0].Voice)
	*copyResult.Chain.Sonorities[0] = vl.Sonority{}
	assert.False(t, fresh.Chain.Sonorities[0].IsSet())
}

func TestMinimumMovementRepeatedPositionsOwnTheirData(t *testing.T) {
	t.Parallel()
	req := finiteRequest(t, []string{"C4"}, [][]string{{"C4"}}, [][]string{{"C4"}}, [][]string{{"C4"}})
	got, err := vl.FindMinimumMovementChain(req)
	require.NoError(t, err)
	assertMinimum(t, req, got)
	for _, c := range got.Chain.Connections {
		require.Len(t, c.Moves, 1)
		require.Len(t, c.Common, 1)
	}
	got.Chain.Connections[0].Moves[0].Voice = 99
	got.Chain.Connections[0].Common[0] = spelling.D()
	for i := 1; i < 3; i++ {
		assert.Zero(t, got.Chain.Connections[i].Moves[0].Voice)
		assert.True(t, spelling.C().Equal(got.Chain.Connections[i].Common[0]))
	}
	*got.Chain.Sonorities[0] = vl.Sonority{}
	for i := 1; i < 4; i++ {
		assert.True(t, got.Chain.Sonorities[i].IsSet())
	}
}

func TestMinimumMovementConcurrentAndRepeatedCalls(t *testing.T) {
	t.Parallel()
	req := finiteRequest(t, []string{"C4"}, [][]string{{"Ab4"}, {"D4"}}, [][]string{{"E4"}, {"A4"}}, [][]string{{"Bb4"}})
	saved, err := vl.FindMinimumMovementChain(req)
	require.NoError(t, err)
	assertMinimum(t, req, saved)
	const workers = 12
	results := make([]*vl.MinimumMovementResult, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			results[i], errs[i] = vl.FindMinimumMovementChain(req)
			for _, s := range saved.Chain.Sonorities {
				_ = s.MustNotes()
			}
		})
	}
	wg.Wait()
	for i, got := range results {
		require.NoError(t, errs[i])
		assertMinimum(t, req, got)
		assert.Equal(t, []int{0, 1, 0}, got.Chain.Indices)
		assert.Equal(t, system.Step(10), got.Total)
		assert.True(t, got.HasOtherMinimum)
		assert.NotSame(t, saved, got)
		for j, s := range got.Chain.Sonorities {
			assert.NotSame(t, saved.Chain.Sonorities[j], s)
		}
	}
	results[0].Chain.Indices[0] = 99
	results[0].Chain.Connections[0].Moves[0].Voice = 99
	*results[0].Chain.Sonorities[0] = vl.Sonority{}
	for _, got := range results[1:] {
		assert.Equal(t, []int{0, 1, 0}, got.Chain.Indices)
		assert.Zero(t, got.Chain.Connections[0].Moves[0].Voice)
		assert.True(t, got.Chain.Sonorities[0].IsSet())
	}
	for range 3 {
		got, err := vl.FindMinimumMovementChain(req)
		require.NoError(t, err)
		assertMinimum(t, req, got)
		assert.Equal(t, saved.Total, got.Total)
		assert.Equal(t, saved.HasOtherMinimum, got.HasOtherMinimum)
		assert.Equal(t, saved.Chain.Indices, got.Chain.Indices)
	}
}
