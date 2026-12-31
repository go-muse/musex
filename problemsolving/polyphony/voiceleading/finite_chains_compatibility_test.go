package voiceleading_test

import (
	"errors"
	"testing"

	"github.com/go-muse/musex/chord"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindChordChainsThreeChordCompatibility(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		r       func(*testing.T) vl.ChordChainRequest
		indices [][]int
	}{
		{"CHAIN-A1", func(t *testing.T) vl.ChordChainRequest {
			return finiteRequest(t, []string{"C4", "G4"}, [][]string{{"D4", "A4"}, {"E4", "C5"}}, [][]string{{"F4", "D5"}})
		}, [][]int{{1, 0}}},
		{"CHAIN-A2", func(t *testing.T) vl.ChordChainRequest {
			return finiteRequest(t, []string{"C4", "G4"}, [][]string{{"D4", "A4"}}, [][]string{{"F4", "D5"}})
		}, [][]int{}},
		{"CHAIN-A3", func(t *testing.T) vl.ChordChainRequest {
			return finiteRequest(t, []string{"C4"}, [][]string{{"D4"}, {"D4"}, {"E4"}}, [][]string{{"F4"}, {"F4"}})
		}, [][]int{{0, 0}, {2, 0}}},
		{"CHAIN-A4", func(t *testing.T) vl.ChordChainRequest {
			return finiteRequest(t, []string{"C4"}, [][]string{}, [][]string{{"F4"}})
		}, [][]int{}},
		{"CHAIN-A5", func(t *testing.T) vl.ChordChainRequest {
			return finiteRequest(t, []string{"C4"}, [][]string{{"D4"}, {"E4"}}, [][]string{{"F4"}})
		}, [][]int{{0, 0}, {1, 0}}},
		{"input order", func(t *testing.T) vl.ChordChainRequest {
			return finiteRequest(t, []string{"C4"}, [][]string{{"E4"}, {"D4"}}, [][]string{{"G4"}, {"F4"}})
		}, [][]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := tc.r(t)
			r.Conditions = finiteConditions()
			old := vl.ChainRequest{Start: r.Start, First: r.Layers[0], Second: r.Layers[1], System: r.System, Conditions: r.Conditions}
			rows, err := vl.FindChordChains(r)
			require.NoError(t, err)
			prior, err := vl.FindThreeChordChains(old)
			require.NoError(t, err)
			assert.Equal(t, tc.indices, finiteIndices(rows))
			require.Len(t, prior, len(tc.indices))
			require.Len(t, rows, len(prior))
			must := vl.MustFindThreeChordChains(old)
			require.Len(t, must, len(prior))
			for i, row := range rows {
				assert.Equal(t, []int{prior[i].FirstIndex, prior[i].SecondIndex}, row.Indices)
				assertFiniteChain(t, r, row)
				for j := range 3 {
					assert.True(t, prior[i].Sonorities[j].Equal(row.Sonorities[j]))
					assert.True(t, must[i].Sonorities[j].Equal(row.Sonorities[j]))
				}
				for j := range 2 {
					assert.Equal(t, prior[i].Connections[j].Total, row.Connections[j].Total)
					assert.Equal(t, prior[i].Connections[j].Kind, row.Connections[j].Kind)
					assert.Equal(t, prior[i].Connections[j].Moves, row.Connections[j].Moves)
					assert.Equal(t, prior[i].Connections[j].Common, row.Connections[j].Common)
				}
			}
		})
	}
}

func TestFindChordChainsOldErrorCausesAndAddresses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                string
		change              func(*vl.ChordChainRequest)
		cause               error
		layer, candidate, n int
	}{
		{"unset start", func(r *vl.ChordChainRequest) { r.Start = chord.Chord{} }, chord.ErrUnset, -1, -1, -1},
		{"empty start", func(r *vl.ChordChainRequest) { r.Start = chord.MustNew() }, vl.ErrVoiceCount, -1, -1, -1},
		{"wrong first voices", func(r *vl.ChordChainRequest) { r.Layers[0][1] = chordOf(t, "D4") }, vl.ErrVoiceCount, 0, 1, -1},
		{"wrong second voices", func(r *vl.ChordChainRequest) { r.Layers[1][0] = chordOf(t, "F4") }, vl.ErrVoiceCount, 1, 0, -1},
		{"first no octave", func(r *vl.ChordChainRequest) { r.Layers[0][1] = namesChord(t, "E", "C") }, vl.ErrNoOctave, 0, 1, 0},
		{"second invalid after empty first", func(r *vl.ChordChainRequest) { r.Layers[0] = nil; r.Layers[1][0] = chord.Chord{} }, chord.ErrUnset, 1, 0, -1},
		{"first invalid with empty second", func(r *vl.ChordChainRequest) { r.Layers[0][1] = chord.Chord{}; r.Layers[1] = nil }, chord.ErrUnset, 0, 1, -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := finiteRequest(t, []string{"C4", "G4"}, [][]string{{"D4", "A4"}, {"E4", "C5"}}, [][]string{{"F4", "D5"}})
			tc.change(&r)
			rows, err := vl.FindChordChains(r)
			require.ErrorIs(t, err, tc.cause)
			assert.Nil(t, rows)
			assertFiniteChordError(t, err, tc.layer, tc.candidate, tc.n)
			oldRows, oldErr := vl.FindThreeChordChains(vl.ChainRequest{Start: r.Start, First: r.Layers[0], Second: r.Layers[1], System: r.System, Conditions: r.Conditions})
			require.ErrorIs(t, oldErr, tc.cause)
			assert.Empty(t, oldRows)
			at, ok := errors.AsType[*vl.ChordError](oldErr)
			require.True(t, ok)
			flat := 0
			if tc.layer == 0 {
				flat = 1 + tc.candidate
			} else if tc.layer == 1 {
				flat = 1 + len(r.Layers[0]) + tc.candidate
			}
			assert.Equal(t, flat, at.Chord)
			assert.Equal(t, tc.n, at.Note)
		})
	}
	for _, change := range []func(*vl.ChordChainRequest){
		func(r *vl.ChordChainRequest) { r.System = nil; r.Start = chord.Chord{} },
		func(r *vl.ChordChainRequest) { r.System = &system.System{} },
		func(r *vl.ChordChainRequest) { r.Conditions.Parallels.Compound = true; r.Start = chord.Chord{} },
		func(r *vl.ChordChainRequest) { r.Conditions.Distances.Rule = vl.DistanceMT21SATB },
	} {
		r := finiteRequest(t, []string{"C4", "G4"}, [][]string{{"D4", "A4"}}, [][]string{{"F4", "D5"}})
		change(&r)
		_, err := vl.FindChordChains(r)
		_, oldErr := vl.FindThreeChordChains(vl.ChainRequest{Start: r.Start, First: r.Layers[0], Second: r.Layers[1], System: r.System, Conditions: r.Conditions})
		require.Error(t, err)
		require.Error(t, oldErr)
		for _, cause := range []error{vl.ErrNoSystem, vl.ErrUnset, vl.ErrOption, system.ErrInvalid, chord.ErrUnset} {
			assert.Equal(t, errors.Is(oldErr, cause), errors.Is(err, cause))
		}
	}
}
