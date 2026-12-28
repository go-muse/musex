package voiceleading_test

import (
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fillRequest(t *testing.T) vl.FillRequest {
	t.Helper()
	return vl.FillRequest{Notes: []note.Note{noteOf(t, "C3", nil), {}, noteOf(t, "G4", nil), noteOf(t, "C5", nil)}, Voice: 1, Expected: namesChord(t, "C", "E", "G"), Candidates: notesOf(t, "E3", "E4"), System: system.Traditional(), Distances: vl.DistanceNorm{Rule: vl.DistanceMT21SATB}}
}

func TestFillVoiceContract(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		candidates []string
		indices    []int
	}{
		{"FILL-A1", []string{"E3", "E4"}, []int{1}},
		{"FILL-A2", []string{"E3", "F4"}, nil},
		{"FILL-A3 first duplicate", []string{"E4", "E4", "E3"}, []int{0}},
		{"empty candidates", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := fillRequest(t)
			req.Candidates = notesOf(t, tc.candidates...)
			got, err := vl.FillVoice(req)
			require.NoError(t, err)
			require.Len(t, got, len(tc.indices))
			must := vl.MustFillVoice(req)
			require.Len(t, must, len(got))
			for i, index := range tc.indices {
				assert.Equal(t, index, got[i].CandidateIndex)
				assert.True(t, req.Candidates[index].Equal(got[i].Note))
				ns := got[i].Sonority.MustNotes()
				require.Len(t, ns, 4)
				for j := range ns {
					want := req.Notes[j]
					if j == req.Voice {
						want = req.Candidates[index]
					}
					assert.True(t, want.Equal(ns[j]))
				}
				assert.True(t, got[i].Sonority.Equal(must[i].Sonority))
			}
		})
	}
}

func TestFillVoicePositionsAndComposition(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		notes      []string
		hole       int
		expected   []string
		candidates []string
		count      int
	}{
		{"bass", []string{"", "E4", "G4"}, 0, []string{"C", "E", "G"}, []string{"C4", "D4"}, 1},
		{"top", []string{"C4", "E4", ""}, 2, []string{"C", "E", "G"}, []string{"G4", "G3"}, 1},
		{"unison allowed", []string{"C4", "", "G4"}, 1, []string{"C", "G", "C"}, []string{"C4"}, 1},
		{"extra fixed pitch", []string{"D3", "", "G4", "C5"}, 1, []string{"C", "E", "G"}, []string{"E4"}, 0},
		{"fixed crossing", []string{"G4", "", "C4"}, 1, []string{"C", "E", "G"}, []string{"E4"}, 0},
		{"spelling is exact", []string{"C4", "", "G4"}, 1, []string{"C", "E", "G"}, []string{"Fb4", "E4"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ns := make([]note.Note, len(tc.notes))
			for i, s := range tc.notes {
				if s != "" {
					ns[i] = noteOf(t, s, nil)
				}
			}
			req := vl.FillRequest{Notes: ns, Voice: tc.hole, Expected: namesChord(t, tc.expected...), Candidates: notesOf(t, tc.candidates...), System: system.Traditional()}
			got, err := vl.FillVoice(req)
			require.NoError(t, err)
			assert.Len(t, got, tc.count)
		})
	}
}

func TestFillVoiceErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(*vl.FillRequest)
		cause  error
	}{
		{"nil system", func(r *vl.FillRequest) { r.System = nil }, vl.ErrNoSystem},
		{"unset system", func(r *vl.FillRequest) { r.System = &system.System{} }, vl.ErrUnset},
		{"negative hole", func(r *vl.FillRequest) { r.Voice = -1 }, vl.ErrOption},
		{"past end hole", func(r *vl.FillRequest) { r.Voice = len(r.Notes) }, vl.ErrOption},
		{"no hole", func(r *vl.FillRequest) { r.Notes[1] = noteOf(t, "E4", nil) }, vl.ErrOption},
		{"two holes", func(r *vl.FillRequest) { r.Notes[0] = note.Note{} }, vl.ErrOption},
		{"one voice", func(r *vl.FillRequest) { r.Notes = []note.Note{{}}; r.Voice = 0 }, vl.ErrOption},
		{"unset expected", func(r *vl.FillRequest) { r.Expected = chord.Chord{} }, vl.ErrUnset},
		{"empty expected", func(r *vl.FillRequest) { r.Expected = chord.MustNew() }, vl.ErrOption},
		{"no candidate octave", func(r *vl.FillRequest) { r.Candidates = []note.Note{nameOf(t, "E")} }, vl.ErrNoOctave},
		{"unset candidate", func(r *vl.FillRequest) { r.Candidates = []note.Note{{}} }, vl.ErrUnset},
		{"fixed octave required with empty candidates", func(r *vl.FillRequest) { r.Candidates = nil; r.Notes[0] = nameOf(t, "C") }, vl.ErrNoOctave},
		{"wrong norm voices", func(r *vl.FillRequest) { r.Notes = r.Notes[:3] }, vl.ErrOption},
		{"disabled norm with limits", func(r *vl.FillRequest) { r.Distances = vl.DistanceNorm{Limits: []interval.Interval{ivl(t, "P8")}} }, vl.ErrOption},
		{"unknown norm", func(r *vl.FillRequest) { r.Distances.Rule = vl.DistanceRule(255) }, vl.ErrOption},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := fillRequest(t)
			tc.change(&req)
			got, err := vl.FillVoice(req)
			require.ErrorIs(t, err, tc.cause)
			assert.Empty(t, got)
			assertMustPanics(t, err, func() { vl.MustFillVoice(req) })
		})
	}
}

func TestFillVoiceCustomDistancesAndOwnership(t *testing.T) {
	t.Parallel()
	req := fillRequest(t)
	req.Distances = vl.DistanceNorm{}
	got, err := vl.FillVoice(req)
	require.NoError(t, err)
	require.Len(t, got, 2)
	original := got[1].Sonority.MustNotes()
	req.Notes[0] = noteOf(t, "F3", nil)
	req.Candidates[1] = noteOf(t, "F4", nil)
	*got[0].Sonority = vl.Sonority{}
	assert.True(t, original[0].Equal(got[1].Sonority.MustNotes()[0]))
	assert.True(t, noteOf(t, "E4", nil).Equal(got[1].Note))
	req = fillRequest(t)
	req.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{{}, ivl(t, "P8"), ivl(t, "P8")}}
	got, err = vl.FillVoice(req)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, 1, got[0].CandidateIndex)
}

func chainRequest(t *testing.T) vl.ChainRequest {
	t.Helper()
	return vl.ChainRequest{Start: chordOf(t, "C4", "G4"), First: []chord.Chord{chordOf(t, "D4", "A4"), chordOf(t, "E4", "C5")}, Second: []chord.Chord{chordOf(t, "F4", "D5")}, System: system.Traditional(), Conditions: vl.ChainConditions{NoCrossings: true, Parallels: vl.ParallelOptions{Perfect: vl.PerfectBoth}}}
}

func TestFindThreeChordChainsContract(t *testing.T) {
	t.Parallel()
	req := chainRequest(t)
	got, err := vl.FindThreeChordChains(req)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, 1, got[0].FirstIndex)
	assert.Zero(t, got[0].SecondIndex)
	assertNotesAre(t, []string{"C4", "G4"}, got[0].Sonorities[0].MustNotes())
	assertNotesAre(t, []string{"E4", "C5"}, got[0].Sonorities[1].MustNotes())
	assertNotesAre(t, []string{"F4", "D5"}, got[0].Sonorities[2].MustNotes())
	for i := range 2 {
		assert.Same(t, got[0].Sonorities[i], got[0].Connections[i].From)
		assert.Same(t, got[0].Sonorities[i+1], got[0].Connections[i].To)
		want := vl.MustConnect(got[0].Sonorities[i], got[0].Sonorities[i+1])
		assert.Equal(t, want.Total, got[0].Connections[i].Total)
		assert.Equal(t, want.Kind, got[0].Connections[i].Kind)
		assert.Equal(t, want.Moves, got[0].Connections[i].Moves)
		assert.Equal(t, want.Common, got[0].Connections[i].Common)
	}
	assert.Len(t, vl.MustFindThreeChordChains(req), 1)
	req.First = req.First[:1]
	none, err := vl.FindThreeChordChains(req)
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestFindThreeChordChainsAllPaths(t *testing.T) {
	t.Parallel()
	req := vl.ChainRequest{Start: chordOf(t, "C4"), First: []chord.Chord{chordOf(t, "D4"), chordOf(t, "E4"), chordOf(t, "D4")}, Second: []chord.Chord{chordOf(t, "F4"), chordOf(t, "G4"), chordOf(t, "F4")}, System: system.Traditional(), Conditions: vl.ChainConditions{NoCrossings: true, Parallels: vl.ParallelOptions{Perfect: vl.PerfectBoth}}}
	got, err := vl.FindThreeChordChains(req)
	require.NoError(t, err)
	require.Len(t, got, 4)
	for i, indices := range [][2]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}} {
		assert.Equal(t, indices[0], got[i].FirstIndex)
		assert.Equal(t, indices[1], got[i].SecondIndex)
	}
	*got[0].Sonorities[0] = vl.Sonority{}
	assert.True(t, got[1].Sonorities[0].IsSet())
	got[0].Connections[0].Moves = nil
	assert.NotEmpty(t, got[1].Connections[0].Moves)
	req.First[0] = chordOf(t, "A4")
	assertNotesAre(t, []string{"D4"}, got[1].Sonorities[1].MustNotes())
}

func TestFindThreeChordChainsErrorsAndEmpty(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(*vl.ChainRequest)
		cause  error
	}{
		{"system required even empty", func(r *vl.ChainRequest) { r.System = nil; r.First = nil }, vl.ErrNoSystem},
		{"unset start", func(r *vl.ChainRequest) { r.Start = chord.Chord{} }, vl.ErrUnset},
		{"empty start", func(r *vl.ChainRequest) { r.Start = chord.MustNew() }, vl.ErrVoiceCount},
		{"unequal count", func(r *vl.ChainRequest) { r.Second = []chord.Chord{chordOf(t, "F4")} }, vl.ErrVoiceCount},
		{"validate second with empty first", func(r *vl.ChainRequest) { r.First = nil; r.Second = []chord.Chord{{}} }, vl.ErrUnset},
		{"validate first with empty second", func(r *vl.ChainRequest) { r.Second = nil; r.First = []chord.Chord{namesChord(t, "D", "A")} }, vl.ErrNoOctave},
		{"compound without perfect", func(r *vl.ChainRequest) { r.Conditions.Parallels = vl.ParallelOptions{Compound: true} }, vl.ErrOption},
		{"unisons without perfect", func(r *vl.ChainRequest) { r.Conditions.Parallels = vl.ParallelOptions{Unisons: true} }, vl.ErrOption},
		{"unknown perfect", func(r *vl.ChainRequest) { r.Conditions.Parallels.Perfect = vl.PerfectSet(255) }, vl.ErrOption},
		{"inapplicable SATB", func(r *vl.ChainRequest) { r.Conditions.Distances.Rule = vl.DistanceMT21SATB }, vl.ErrOption},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := chainRequest(t)
			tc.change(&req)
			got, err := vl.FindThreeChordChains(req)
			require.ErrorIs(t, err, tc.cause)
			assert.Empty(t, got)
			assertMustPanics(t, err, func() { vl.MustFindThreeChordChains(req) })
		})
	}
	for _, firstEmpty := range []bool{false, true} {
		req := chainRequest(t)
		if firstEmpty {
			req.First = nil
		} else {
			req.Second = nil
		}
		got, err := vl.FindThreeChordChains(req)
		require.NoError(t, err)
		assert.Empty(t, got)
	}
}
