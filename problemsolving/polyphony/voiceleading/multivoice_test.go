package voiceleading_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pitch"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MV-A1...A12 are the independent musical oracle from the accepted business
// specification. Other cases exercise MV-T3...T7 without private APIs.
func multiRequest(t testing.TB) vl.FillVoicesRequest {
	t.Helper()
	return vl.FillVoicesRequest{
		Voices: []vl.VoiceDomain{
			{Fixed: true, Note: noteOf(t, "C3", nil)},
			{Candidates: notesOf(t, "E3", "E4", "G3")},
			{Candidates: notesOf(t, "E4", "G4")},
			{Fixed: true, Note: noteOf(t, "C5", nil)},
		},
		Expected: namesChord(t, "C", "E", "G"), System: traditionalSystem(),
		Distances: vl.DistanceNorm{Rule: vl.DistanceMT21SATB},
	}
}

func fixedDomains(t testing.TB, tokens ...string) []vl.VoiceDomain {
	t.Helper()
	out := make([]vl.VoiceDomain, len(tokens))
	for i, token := range tokens {
		out[i] = vl.VoiceDomain{Fixed: true, Note: noteOf(t, token, nil)}
	}
	return out
}

func assertCompletions(t testing.TB, req vl.FillVoicesRequest, got []vl.SonorityCompletion, notes [][]string, indices [][]int) {
	t.Helper()
	require.Len(t, got, len(notes))
	require.Len(t, indices, len(notes))
	for i, row := range got {
		require.NotNil(t, row.Sonority)
		ns, err := row.Sonority.Notes()
		require.NoError(t, err)
		require.Len(t, ns, len(req.Voices))
		assertNotesAre(t, notes[i], ns)
		assert.Equal(t, vl.LowToHigh, row.Sonority.MustOrder())
		parts, ok, err := row.Sonority.Parts()
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Empty(t, parts)
		silent, err := row.Sonority.Silent()
		require.NoError(t, err)
		assert.Empty(t, silent)
		sys, ok, err := row.Sonority.System()
		require.NoError(t, err)
		require.True(t, ok)
		assert.True(t, req.System.Equal(sys))
		var choices []vl.VoiceChoice
		k := 0
		for v, d := range req.Voices {
			if d.Fixed {
				assert.True(t, d.Note.Equal(ns[v]))
				if d.Note.IsBound() {
					assert.True(t, d.Note.SameSource(ns[v]))
				} else {
					assert.Nil(t, ns[v].Source())
				}
				continue
			}
			require.Less(t, k, len(indices[i]))
			index := indices[i][k]
			k++
			choices = append(choices, vl.VoiceChoice{Voice: v, CandidateIndex: index})
			assert.True(t, d.Candidates[index].Equal(ns[v]))
			if d.Candidates[index].IsBound() {
				assert.True(t, d.Candidates[index].SameSource(ns[v]))
			} else {
				assert.Nil(t, ns[v].Source())
			}
		}
		assert.Equal(t, len(indices[i]), k)
		require.Len(t, row.Choices, len(choices))
		for j := range choices {
			assert.Equal(t, choices[j], row.Choices[j])
		}
	}
}

func TestFillVoicesMusicalContract(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		change  func(testing.TB, *vl.FillVoicesRequest)
		notes   [][]string
		indices [][]int
	}{
		{"MV-A1 outer fixed", nil, [][]string{{"C3", "E4", "G4", "C5"}, {"C3", "G3", "E4", "C5"}}, [][]int{{1, 1}, {2, 0}}},
		{"MV-A2 distances disabled", func(_ testing.TB, r *vl.FillVoicesRequest) { r.Distances = vl.DistanceNorm{} }, [][]string{{"C3", "E3", "G4", "C5"}, {"C3", "E4", "G4", "C5"}, {"C3", "G3", "E4", "C5"}}, [][]int{{0, 1}, {1, 1}, {2, 0}}},
		{"MV-A3 soprano fixed", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[0] = vl.VoiceDomain{Candidates: notesOf(t, "C3")}
			r.Voices[1].Candidates = notesOf(t, "E3", "E4")
			r.Voices[2].Candidates = notesOf(t, "G4")
		}, [][]string{{"C3", "E4", "G4", "C5"}}, [][]int{{0, 1, 0}}},
		{"MV-A4 tenor and soprano fixed", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[0] = vl.VoiceDomain{Candidates: notesOf(t, "C3", "G2")}
			r.Voices[1] = vl.VoiceDomain{Fixed: true, Note: noteOf(t, "E4", nil)}
			r.Voices[2].Candidates = notesOf(t, "G4")
		}, [][]string{{"C3", "E4", "G4", "C5"}, {"G2", "E4", "G4", "C5"}}, [][]int{{0, 0}, {1, 0}}},
		{"MV-A5 none fixed", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices = []vl.VoiceDomain{{Candidates: notesOf(t, "C4", "E4")}, {Candidates: notesOf(t, "E4", "C4")}}
			r.Expected = namesChord(t, "C", "E")
			r.Distances = vl.DistanceNorm{}
		}, [][]string{{"C4", "E4"}}, [][]int{{0, 0}}},
		{"MV-A6 all fixed", func(t testing.TB, r *vl.FillVoicesRequest) { r.Voices = fixedDomains(t, "C3", "E4", "G4", "C5") }, [][]string{{"C3", "E4", "G4", "C5"}}, [][]int{{}}},
		{"MV-A6 crossed fixed", func(t testing.TB, r *vl.FillVoicesRequest) { r.Voices = fixedDomains(t, "C3", "G4", "E4", "C5") }, nil, nil},
		{"MV-A7 nil domain", func(_ testing.TB, r *vl.FillVoicesRequest) { r.Voices[1].Candidates = nil }, nil, nil},
		{"MV-A7 empty domain", func(_ testing.TB, r *vl.FillVoicesRequest) { r.Voices[1].Candidates = []note.Note{} }, nil, nil},
		{"MV-A8 one free", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[1].Candidates = notesOf(t, "E3", "E4", "E4")
			r.Voices[2] = vl.VoiceDomain{Fixed: true, Note: noteOf(t, "G4", nil)}
		}, [][]string{{"C3", "E4", "G4", "C5"}}, [][]int{{1}}},
		{"MV-A9 unison", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices = []vl.VoiceDomain{{Candidates: notesOf(t, "C4")}, {Candidates: notesOf(t, "C4", "C4")}}
			r.Expected = namesChord(t, "C")
			r.Distances = vl.DistanceNorm{}
		}, [][]string{{"C4", "C4"}}, [][]int{{0, 0}}},
		{"MV-A10 remarks accepted", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices = []vl.VoiceDomain{{Fixed: true, Note: noteOf(t, "C3", nil)}, {Candidates: notesOf(t, "E4")}}
			r.Expected = namesChord(t, "C", "E")
			r.Distances = vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies}
		}, [][]string{{"C3", "E4"}}, [][]int{{0}}},
		{"MV-A12 extra fixed", func(t testing.TB, r *vl.FillVoicesRequest) { r.Voices[0].Note = noteOf(t, "F3", nil) }, nil, nil},
		{"MV-A12 too many required spellings", func(t testing.TB, r *vl.FillVoicesRequest) { r.Expected = namesChord(t, "C", "E", "G", "B", "D") }, nil, nil},
		{"repeated registered expected", func(t testing.TB, r *vl.FillVoicesRequest) { r.Expected = chordOf(t, "G5", "C2", "E7", "C4") }, [][]string{{"C3", "E4", "G4", "C5"}, {"C3", "G3", "E4", "C5"}}, [][]int{{1, 1}, {2, 0}}},
		{"enharmonic extra rejected", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[1].Candidates = notesOf(t, "Fb4")
			r.Voices[2].Candidates = notesOf(t, "G4")
		}, nil, nil},
		{"required spelling missing", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[1].Candidates = notesOf(t, "G3")
			r.Voices[2].Candidates = notesOf(t, "G4")
		}, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := multiRequest(t)
			if tc.change != nil {
				tc.change(t, &r)
			}
			got, err := vl.FillVoices(r)
			require.NoError(t, err)
			assertCompletions(t, r, got, tc.notes, tc.indices)
			must := vl.MustFillVoices(r)
			require.Len(t, must, len(got))
			for i := range got {
				assert.Equal(t, got[i].Choices, must[i].Choices)
				assert.True(t, got[i].Sonority.Equal(must[i].Sonority))
			}
		})
	}
}

func TestFillVoicesDistances(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name             string
		tokens, expected []string
		norm             vl.DistanceNorm
		count            int
	}{
		{"five voices common limit", []string{"C3", "C4", "E4", "G4", "C5"}, []string{"C", "E", "G"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}, 1},
		{"five voices no bass limit", []string{"C2", "C4", "E4", "G4", "C5"}, []string{"C", "E", "G"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{{}, ivl(t, "P8"), ivl(t, "P8"), ivl(t, "P8")}}, 1},
		{"five voices bass limited", []string{"C2", "C4", "E4", "G4", "C5"}, []string{"C", "E", "G"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}, 0},
		{"diminished ninth exceeds P8 despite twelve semitones", []string{"C3", "C4", "B4", "Cb6"}, []string{"C", "B", "Cb"}, vl.DistanceNorm{Rule: vl.DistanceOMTSATB}, 0},
		{"augmented octave exceeds P8", []string{"C3", "C4", "C5", "C#6"}, []string{"C", "C#"}, vl.DistanceNorm{Rule: vl.DistanceOMTSATB}, 0},
		{"enharmonic unison retains distinct spellings", []string{"C4", "B#3"}, []string{"C", "B#"}, vl.DistanceNorm{}, 1},
		{"first species rejects beyond twelfth", []string{"C3", "E5"}, []string{"C", "E"}, vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies}, 0},
		{"OMT limits fixed bass tenor", []string{"C2", "C4", "G4", "E5"}, []string{"C", "E", "G"}, vl.DistanceNorm{Rule: vl.DistanceOMTSATB}, 0},
		{"MT21 permits fixed bass tenor", []string{"C2", "C4", "G4", "E5"}, []string{"C", "E", "G"}, vl.DistanceNorm{Rule: vl.DistanceMT21SATB}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := vl.FillVoicesRequest{Voices: fixedDomains(t, tc.tokens...), Expected: namesChord(t, tc.expected...), System: traditionalSystem(), Distances: tc.norm}
			got, err := vl.FillVoices(r)
			require.NoError(t, err)
			assert.Len(t, got, tc.count)
		})
	}
}

func TestFillVoicesOrderDeduplicationAndCompleteness(t *testing.T) {
	t.Parallel()
	r := vl.FillVoicesRequest{Voices: []vl.VoiceDomain{
		{Candidates: notesOf(t, "C4", "C3", "C4", "C3")},
		{Candidates: notesOf(t, "C6", "C5", "C6")},
	}, Expected: namesChord(t, "C"), System: traditionalSystem()}
	got, err := vl.FillVoices(r)
	require.NoError(t, err)
	assertCompletions(t, r, got, [][]string{{"C4", "C6"}, {"C4", "C5"}, {"C3", "C6"}, {"C3", "C5"}}, [][]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}})
	again, err := vl.FillVoices(r)
	require.NoError(t, err)
	require.Len(t, again, len(got))
	for i := range got {
		assert.Equal(t, got[i].Choices, again[i].Choices)
		assert.True(t, got[i].Sonority.Equal(again[i].Sonority))
	}
	// Twelve two-note domains produce 4096 distinct complete unisons/octaves.
	// This tests a full result well beyond a small implicit display limit.
	r.Voices = make([]vl.VoiceDomain, 12)
	for v := range r.Voices {
		r.Voices[v].Candidates = []note.Note{aspnNote(t, "C", 2*v), aspnNote(t, "C", 2*v+1)}
	}
	got, err = vl.FillVoices(r)
	require.NoError(t, err)
	require.Len(t, got, 1<<12)
	for i, row := range got {
		require.Len(t, row.Choices, 12)
		for v, c := range row.Choices {
			assert.Equal(t, vl.VoiceChoice{Voice: v, CandidateIndex: (i >> (11 - v)) & 1}, c)
		}
	}
}

func TestFillVoicesInputErrorsAndPriority(t *testing.T) {
	t.Parallel()
	half, err := note.FromPitch(pitch.MustFromASPN(spelling.MustParse("C+1/2"), 4), cents.Zero(), nil)
	require.NoError(t, err)
	cases := []struct {
		name             string
		change           func(testing.TB, *vl.FillVoicesRequest)
		cause, sentinel  error
		container, index int
	}{
		{"zero request", func(t testing.TB, r *vl.FillVoicesRequest) { *r = vl.FillVoicesRequest{} }, vl.ErrOption, vl.ErrOption, -1, -1},
		{"empty voices", func(t testing.TB, r *vl.FillVoicesRequest) { r.Voices = []vl.VoiceDomain{} }, vl.ErrOption, vl.ErrOption, -1, -1},
		{"one voice", func(t testing.TB, r *vl.FillVoicesRequest) { r.Voices = r.Voices[:1] }, vl.ErrOption, vl.ErrOption, -1, -1},
		{"fixed with candidates before system", func(t testing.TB, r *vl.FillVoicesRequest) { r.Voices[0].Candidates = notesOf(t, "C3"); r.System = nil }, vl.ErrOption, vl.ErrOption, 0, 0},
		{"free with note before system", func(t testing.TB, r *vl.FillVoicesRequest) { r.Voices[1].Note = noteOf(t, "E4", nil); r.System = nil }, vl.ErrOption, vl.ErrOption, 0, 1},
		{"form voices in order", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[0].Candidates = notesOf(t, "C3")
			r.Voices[1].Note = noteOf(t, "E4", nil)
		}, vl.ErrOption, vl.ErrOption, 0, 0},
		{"nil system before expected", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.System = nil
			r.Expected = chord.Chord{}
			r.Voices[1].Candidates = nil
		}, vl.ErrNoSystem, vl.ErrNoSystem, -1, -1},
		{"unset system with empty domain", func(t testing.TB, r *vl.FillVoicesRequest) { r.System = &system.System{}; r.Voices[1].Candidates = nil }, system.ErrInvalid, vl.ErrUnset, -1, -1},
		{"unset expected before norm", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Expected = chord.Chord{}
			r.Distances.Rule = vl.DistanceRule(255)
		}, chord.ErrUnset, vl.ErrUnset, 1, -1},
		{"empty expected", func(t testing.TB, r *vl.FillVoicesRequest) { r.Expected = chord.MustNew() }, vl.ErrOption, vl.ErrOption, 1, -1},
		{"unknown norm before fixed note", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Distances.Rule = vl.DistanceRule(255)
			r.Voices[0].Note = note.Note{}
		}, vl.ErrOption, vl.ErrOption, -1, -1},
		{"disabled norm with limits", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Distances = vl.DistanceNorm{Limits: []interval.Interval{ivl(t, "P8")}}
		}, vl.ErrOption, vl.ErrOption, -1, -1},
		{"built in norm with limits", func(t testing.TB, r *vl.FillVoicesRequest) { r.Distances.Limits = []interval.Interval{ivl(t, "P8")} }, vl.ErrOption, vl.ErrOption, -1, -1},
		{"custom without limits", func(t testing.TB, r *vl.FillVoicesRequest) { r.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom} }, vl.ErrOption, vl.ErrOption, -1, -1},
		{"custom wrong number of limits", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{{}, {}}}
		}, vl.ErrOption, vl.ErrOption, -1, -1},
		{"SATB with two voices", func(t testing.TB, r *vl.FillVoicesRequest) { r.Voices = r.Voices[:2]; r.Voices[1].Candidates = nil }, vl.ErrOption, vl.ErrOption, -1, -1},
		{"first species with four voices", func(t testing.TB, r *vl.FillVoicesRequest) { r.Distances.Rule = vl.DistanceOMTFirstSpecies }, vl.ErrOption, vl.ErrOption, -1, -1},
		{"unset fixed despite empty domain", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[0].Note = note.Note{}
			r.Voices[1].Candidates = nil
		}, note.ErrUnset, vl.ErrUnset, 0, 0},
		{"fixed no octave", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[3].Note = nameOf(t, "C")
			r.Voices[1].Candidates = nil
		}, vl.ErrNoOctave, vl.ErrNoOctave, 0, 3},
		{"fixed inadmissible before expected", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[3].Note = half
			r.Expected = chord.MustNew(half)
			r.Voices[1].Candidates = nil
		}, system.ErrInadmissible, nil, 0, 3},
		{"expected inadmissible before candidates", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Expected = chord.MustNew(nameOf(t, "C"), half)
			r.Voices[1].Candidates = []note.Note{{}}
		}, system.ErrInadmissible, nil, 1, 1},
		{"unset candidate with other empty domain", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[1].Candidates = nil
			r.Voices[2].Candidates = []note.Note{{}}
		}, note.ErrUnset, vl.ErrUnset, 4, 0},
		{"candidate no octave with empty domain", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[1].Candidates = nil
			r.Voices[2].Candidates = []note.Note{nameOf(t, "E")}
		}, vl.ErrNoOctave, vl.ErrNoOctave, 4, 0},
		{"inadmissible candidate with empty domain", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[1].Candidates = nil
			r.Voices[2].Candidates = []note.Note{half}
		}, system.ErrInadmissible, nil, 4, 0},
		{"candidate original index after duplicates", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[1].Candidates = []note.Note{noteOf(t, "E4", nil), noteOf(t, "E4", nil), {}}
		}, note.ErrUnset, vl.ErrUnset, 3, 2},
		{"candidate voice order before candidate index", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Voices[1].Candidates = []note.Note{noteOf(t, "E4", nil), {}}
			r.Voices[2].Candidates = []note.Note{half}
		}, note.ErrUnset, vl.ErrUnset, 3, 1},
		{"bad norm despite impossible composition", func(t testing.TB, r *vl.FillVoicesRequest) {
			r.Expected = namesChord(t, "C", "D", "E", "F", "G")
			r.Distances.Rule = vl.DistanceRule(255)
		}, vl.ErrOption, vl.ErrOption, -1, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := multiRequest(t)
			tc.change(t, &r)
			got, err := vl.FillVoices(r)
			require.ErrorIs(t, err, tc.cause)
			assert.Nil(t, got)
			assertSentinel(t, err, tc.sentinel)
			if tc.container >= 0 {
				assertChordError(t, err, tc.cause, tc.container, tc.index)
			} else {
				assertNoChordError(t, err)
			}
			_, ok := errors.AsType[*vl.CompletionError](err)
			assert.False(t, ok, "input errors have no complete candidate")
			assertMustPanics(t, err, func() { vl.MustFillVoices(r) })
		})
	}
}

func TestFillVoicesMeasurementErrorsAreNeverFiltered(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		reverse  bool
		expected string
		limited  bool
		late     bool
	}{
		{"otherwise valid", false, "C", false, false},
		{"incomplete composition", false, "E", false, false},
		{"crossed voices", true, "C", false, false},
		{"distance violation", false, "C", true, false},
		{"late failure discards prior solution", false, "C", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			low, high := aspnNote(t, "C", math.MinInt), aspnNote(t, "C", math.MaxInt)
			if tc.reverse {
				low, high = high, low
			}
			candidates := []note.Note{high}
			index := 0
			if tc.late {
				candidates = []note.Note{low, high}
				index = 1
			}
			r := vl.FillVoicesRequest{Voices: []vl.VoiceDomain{{Fixed: true, Note: low}, {Candidates: candidates}}, Expected: namesChord(t, tc.expected), System: traditionalSystem()}
			if tc.limited {
				r.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}
			}
			got, err := vl.FillVoices(r)
			require.ErrorIs(t, err, interval.ErrOutOfRange)
			assert.Nil(t, got)
			assertSentinel(t, err, nil)
			ce, ok := errors.AsType[*vl.CompletionError](err)
			require.True(t, ok)
			require.NotNil(t, ce)
			require.Equal(t, []vl.VoiceChoice{{Voice: 1, CandidateIndex: index}}, ce.Choices)
			assertChordError(t, err, interval.ErrOutOfRange, 0, 1)
			assert.ErrorIs(t, ce.Unwrap(), interval.ErrOutOfRange)
			var panicError error
			func() {
				defer func() { value := recover(); var ok bool; panicError, ok = value.(error); assert.True(t, ok) }()
				vl.MustFillVoices(r)
			}()
			require.ErrorIs(t, panicError, interval.ErrOutOfRange)
			panicContext, ok := errors.AsType[*vl.CompletionError](panicError)
			require.True(t, ok)
			require.Equal(t, ce.Choices, panicContext.Choices)
			ce.Choices[0].CandidateIndex = 99
			assert.Equal(t, index, panicContext.Choices[0].CandidateIndex)
			ce.Choices[0].CandidateIndex = index

			// Error context survives a later call and mutation of caller containers.
			saved := slices.Clone(ce.Choices)
			r.Voices[1].Candidates = nil
			_, nextErr := vl.FillVoices(r)
			require.NoError(t, nextErr)
			assert.Equal(t, saved, ce.Choices)
		})
	}
	// No free voices still evaluates the full sonority and supplies empty Choices.
	r := vl.FillVoicesRequest{Voices: []vl.VoiceDomain{{Fixed: true, Note: aspnNote(t, "C", math.MinInt)}, {Fixed: true, Note: aspnNote(t, "C", math.MaxInt)}}, Expected: namesChord(t, "E"), System: traditionalSystem()}
	got, err := vl.FillVoices(r)
	assert.Nil(t, got)
	require.ErrorIs(t, err, interval.ErrOutOfRange)
	ce, ok := errors.AsType[*vl.CompletionError](err)
	require.True(t, ok)
	assert.Empty(t, ce.Choices)
	// Adjacent intervals succeed here; the complete span overflows System.Step.
	r.Voices = []vl.VoiceDomain{{Fixed: true, Note: aspnNote(t, "C", 0)}, {Candidates: []note.Note{aspnNote(t, "C", math.MaxInt/16)}}, {Fixed: true, Note: aspnNote(t, "C", math.MaxInt/8)}}
	got, err = vl.FillVoices(r)
	assert.Nil(t, got)
	require.ErrorIs(t, err, system.ErrOutOfRange)
	assertChordError(t, err, system.ErrOutOfRange, 0, 2)
	ce, ok = errors.AsType[*vl.CompletionError](err)
	require.True(t, ok)
	assert.Equal(t, []vl.VoiceChoice{{Voice: 1, CandidateIndex: 0}}, ce.Choices)
}

func TestCompletionErrorPublicContract(t *testing.T) {
	t.Parallel()
	var nilError *vl.CompletionError
	for _, e := range []*vl.CompletionError{nilError, {}, {Choices: []vl.VoiceChoice{{Voice: 2, CandidateIndex: 3}}}} {
		assert.NotPanics(t, func() { assert.True(t, strings.HasPrefix(e.Error(), "voiceleading: ")); assert.NotEmpty(t, e.Error()) })
		assert.Nil(t, e.Unwrap())
	}
	cause := errors.New("independent cause")
	e := &vl.CompletionError{Choices: []vl.VoiceChoice{{Voice: 1, CandidateIndex: 0}}, Err: cause}
	assert.Same(t, cause, e.Unwrap())
	assert.ErrorIs(t, e, cause)
	copied := *e
	copied.Choices[0].CandidateIndex = 7
	assert.Equal(t, 7, e.Choices[0].CandidateIndex)
	var zero vl.SonorityCompletion
	assert.Nil(t, zero.Sonority)
	assert.Empty(t, zero.Choices)
	address := map[vl.VoiceChoice]string{{Voice: 1, CandidateIndex: 0}: "first"}
	assert.Equal(t, "first", address[vl.VoiceChoice{Voice: 1, CandidateIndex: 0}])
}

func TestFillVoicesSourcesCorrectionsAndOwnership(t *testing.T) {
	t.Parallel()
	first, second := &testSource{current: settings.Standard()}, &testSource{current: settings.Standard()}
	base := noteOf(t, "C4", first)
	duplicate := noteOf(t, "C4", second)
	tuned, err := note.FromPitch(writtenPitch(t, "C4"), cents.MustParse("2000"), first)
	require.NoError(t, err)
	r := vl.FillVoicesRequest{Voices: []vl.VoiceDomain{{Candidates: []note.Note{base, duplicate, tuned}}, {Candidates: notesOf(t, "C4", "C5")}}, Expected: chord.MustNew(base, duplicate, tuned), System: traditionalSystem(), Distances: vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}}
	sysCopy := *r.System
	r.System = &sysCopy
	first.reset(nil)
	second.reset(nil)
	beforeVoices := slices.Clone(r.Voices)
	beforeCandidates := slices.Clone(r.Voices[0].Candidates)
	beforeUpper := slices.Clone(r.Voices[1].Candidates)
	beforeLimits := slices.Clone(r.Distances.Limits)
	got, err := vl.FillVoices(r)
	require.NoError(t, err)
	require.Len(t, got, 4)
	assert.Zero(t, first.count())
	assert.Zero(t, second.count())
	for i, indices := range [][]int{{0, 0}, {0, 1}, {2, 0}, {2, 1}} {
		assert.Equal(t, []vl.VoiceChoice{{Voice: 0, CandidateIndex: indices[0]}, {Voice: 1, CandidateIndex: indices[1]}}, got[i].Choices)
		ns := got[i].Sonority.MustNotes()
		assert.True(t, r.Voices[0].Candidates[indices[0]].Equal(ns[0]))
		assert.True(t, base.SameSource(ns[0]))
	}
	assert.Equal(t, beforeVoices, r.Voices)
	assert.Equal(t, beforeCandidates, r.Voices[0].Candidates)
	assert.Equal(t, beforeUpper, r.Voices[1].Candidates)
	assert.Equal(t, beforeLimits, r.Distances.Limits)
	snapshot := got[3].Sonority.MustNotes()
	reqCopy := r
	reqCopy.Voices[0].Candidates[0] = noteOf(t, "D4", nil)
	assert.True(t, r.Voices[0].Candidates[0].Equal(reqCopy.Voices[0].Candidates[0]))
	r.Voices[0] = vl.VoiceDomain{}
	r.Voices[1].Candidates[1] = noteOf(t, "F5", nil)
	r.Distances.Limits[0] = ivl(t, "P1")
	*r.System = *system.Positions19()
	sys0, ok := got[0].Sonority.MustSystem()
	require.True(t, ok)
	sys3, ok := got[3].Sonority.MustSystem()
	require.True(t, ok)
	assert.NotSame(t, r.System, sys0)
	assert.NotSame(t, sys0, sys3)
	assert.True(t, traditionalSystem().Equal(sys0))
	assert.True(t, traditionalSystem().Equal(sys3))
	got[0].Choices[0].CandidateIndex = 99
	*got[0].Sonority = vl.Sonority{}
	assert.Equal(t, 2, got[3].Choices[0].CandidateIndex)
	assert.True(t, snapshot[0].Equal(got[3].Sonority.MustNotes()[0]))
	returned := got[3].Sonority.MustNotes()
	returned[0] = note.Note{}
	assert.True(t, snapshot[0].Equal(got[3].Sonority.MustNotes()[0]))
	copyOf := got[3]
	copyOf.Choices[0].CandidateIndex = 17
	assert.Equal(t, 17, got[3].Choices[0].CandidateIndex)
	assert.Same(t, copyOf.Sonority, got[3].Sonority)
	// The original source remains observable through a later explicit read.
	first.reset(settings.Standard())
	bound := got[3].Sonority.MustNotes()[0]
	_, err = bound.Settings()
	require.NoError(t, err)
	assert.Equal(t, 1, first.count())
}

func TestFillVoicesSingleFreeMatchesFillVoice(t *testing.T) {
	t.Parallel()
	for free := range 4 {
		t.Run(string(rune('0'+free)), func(t *testing.T) {
			t.Parallel()
			full := notesOf(t, "C3", "E4", "G4", "C5")
			old := vl.FillRequest{Notes: slices.Clone(full), Voice: free, Candidates: []note.Note{full[free], full[free]}, Expected: namesChord(t, "C", "E", "G"), System: traditionalSystem(), Distances: vl.DistanceNorm{Rule: vl.DistanceMT21SATB}}
			old.Notes[free] = note.Note{}
			r := vl.FillVoicesRequest{Voices: make([]vl.VoiceDomain, 4), Expected: old.Expected, System: old.System, Distances: old.Distances}
			for v, n := range full {
				r.Voices[v] = vl.VoiceDomain{Fixed: true, Note: n}
			}
			r.Voices[free] = vl.VoiceDomain{Candidates: old.Candidates}
			previous, err := vl.FillVoice(old)
			require.NoError(t, err)
			got, err := vl.FillVoices(r)
			require.NoError(t, err)
			require.Len(t, previous, 1)
			require.Len(t, got, len(previous))
			for i := range got {
				assert.Equal(t, []vl.VoiceChoice{{Voice: free, CandidateIndex: previous[i].CandidateIndex}}, got[i].Choices)
				assert.True(t, previous[i].Sonority.Equal(got[i].Sonority))
			}
		})
	}
}

func TestFillVoicesConcurrentReadOnlyCalls(t *testing.T) {
	t.Parallel()
	r := multiRequest(t)
	type outcome struct {
		rows []vl.SonorityCompletion
		err  error
	}
	out := make(chan outcome, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { rows, err := vl.FillVoices(r); out <- outcome{rows, err} })
	}
	wg.Wait()
	close(out)
	for o := range out {
		require.NoError(t, o.err)
		assertCompletions(t, r, o.rows, [][]string{{"C3", "E4", "G4", "C5"}, {"C3", "G3", "E4", "C5"}}, [][]int{{1, 1}, {2, 0}})
	}
}

func TestFillVoicesDifferentSpellingsRemainDistinct(t *testing.T) {
	t.Parallel()
	r := vl.FillVoicesRequest{
		Voices: []vl.VoiceDomain{
			{Fixed: true, Note: noteOf(t, "C4", nil)},
			{Fixed: true, Note: noteOf(t, "B#3", nil)},
			{Candidates: notesOf(t, "C4", "B#3", "C4")},
		}, Expected: namesChord(t, "C", "B#"), System: traditionalSystem(),
	}
	got, err := vl.FillVoices(r)
	require.NoError(t, err)
	assertCompletions(t, r, got, [][]string{{"C4", "B#3", "C4"}, {"C4", "B#3", "B#3"}}, [][]int{{0}, {1}})
}

func TestFillVoicesExplicitSystemAndFixedSource(t *testing.T) {
	t.Parallel()
	src := &testSource{current: settings.Standard()}
	bass := noteOf(t, "C4", src)
	r := vl.FillVoicesRequest{Voices: []vl.VoiceDomain{{Fixed: true, Note: bass, Candidates: []note.Note{}}, {Candidates: notesOf(t, "E4")}}, Expected: namesChord(t, "C", "E"), System: system.Positions19()}
	src.reset(nil)
	got, err := vl.FillVoices(r)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Zero(t, src.count())
	assert.True(t, bass.SameSource(got[0].Sonority.MustNotes()[0]))
	assert.Equal(t, system.Step(6), got[0].Sonority.MustSpacing().Adjacent[0].Chromatic)
	sys, ok := got[0].Sonority.MustSystem()
	require.True(t, ok)
	assert.True(t, system.Positions19().Equal(sys))
}

// MV-T4/T5: after the first successful tuple, the upper free voice advances
// first. Both off-diagonal tuples overflow, but they have different failing
// adjacent pairs. Repeated notes retain their first original indices.
func TestFillVoicesFirstMultidimensionalError(t *testing.T) {
	t.Parallel()
	low, high := aspnNote(t, "C", math.MinInt), aspnNote(t, "C", math.MaxInt)
	r := vl.FillVoicesRequest{
		Voices: []vl.VoiceDomain{
			{Fixed: true, Note: low},
			{Candidates: []note.Note{low, low, high, low}},
			{Candidates: []note.Note{low, low, high, low}},
		},
		Expected: namesChord(t, "C"), System: traditionalSystem(),
	}
	got, err := vl.FillVoices(r)
	require.ErrorIs(t, err, interval.ErrOutOfRange)
	assert.Nil(t, got, "the successful all-low tuple must not escape after a later error")
	assertSentinel(t, err, nil)
	ce, ok := errors.AsType[*vl.CompletionError](err)
	require.True(t, ok)
	require.NotNil(t, ce)
	assert.Equal(t, []vl.VoiceChoice{{Voice: 1, CandidateIndex: 0}, {Voice: 2, CandidateIndex: 2}}, ce.Choices)
	assertChordError(t, err, interval.ErrOutOfRange, 0, 2)
	assert.ErrorIs(t, ce.Unwrap(), interval.ErrOutOfRange)
}
