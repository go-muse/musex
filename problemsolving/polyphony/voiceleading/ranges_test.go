package voiceleading_test

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/instrument"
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

func rangeOf(t testing.TB, low, high string) instrument.Range {
	t.Helper()
	r, err := instrument.NewRange(writtenPitch(t, low), writtenPitch(t, high))
	require.NoError(t, err)
	return r
}

func rangeRequest(t testing.TB) vl.FillVoicesInRangesRequest {
	t.Helper()
	return vl.FillVoicesInRangesRequest{Voices: []vl.VoiceRange{
		{Range: rangeOf(t, "C4", "E4")}, {Range: rangeOf(t, "E4", "C5")},
	}, Chord: namesChord(t, "C", "E"), System: traditionalSystem()}
}

func satbRangeRequest(t testing.TB) vl.FillVoicesInRangesRequest {
	t.Helper()
	return vl.FillVoicesInRangesRequest{Voices: []vl.VoiceRange{
		{Range: rangeOf(t, "C3", "C3"), Fixed: true, Note: noteOf(t, "C3", nil)},
		{Range: rangeOf(t, "E3", "E4")}, {Range: rangeOf(t, "E4", "G4")},
		{Range: rangeOf(t, "C5", "C5"), Fixed: true, Note: noteOf(t, "C5", nil)},
	}, Chord: namesChord(t, "C", "E", "G"), System: traditionalSystem(), Distances: vl.DistanceNorm{Rule: vl.DistanceMT21SATB}}
}

// Explicit domains are independently supplied by each oracle, never obtained
// from FillVoicesInRanges or a private domain generator.
func explicitRangeRequest(r vl.FillVoicesInRangesRequest, domains [][]note.Note) vl.FillVoicesRequest {
	out := vl.FillVoicesRequest{Voices: make([]vl.VoiceDomain, len(r.Voices)), Expected: r.Chord, System: r.System, Distances: r.Distances}
	for v, voice := range r.Voices {
		out.Voices[v] = vl.VoiceDomain{Fixed: voice.Fixed, Note: voice.Note}
		if !voice.Fixed {
			out.Voices[v].Candidates = domains[v]
		}
	}
	return out
}

func assertRangeRows(t testing.TB, req vl.FillVoicesInRangesRequest, got []vl.SonorityCompletion, names [][]string, indices [][]int) {
	t.Helper()
	require.Len(t, got, len(names))
	require.Len(t, indices, len(names))
	for i, row := range got {
		require.NotNil(t, row.Sonority)
		ns, err := row.Sonority.Notes()
		require.NoError(t, err)
		require.Len(t, ns, len(req.Voices))
		assertNotesAre(t, names[i], ns)
		assert.Equal(t, vl.LowToHigh, row.Sonority.MustOrder())
		parts, bound, err := row.Sonority.Parts()
		require.NoError(t, err)
		assert.False(t, bound)
		assert.Empty(t, parts)
		silent, err := row.Sonority.Silent()
		require.NoError(t, err)
		assert.Empty(t, silent)
		sys, ok, err := row.Sonority.System()
		require.NoError(t, err)
		require.True(t, ok)
		assert.True(t, req.System.Equal(sys))
		k := 0
		for v, voice := range req.Voices {
			p, err := ns[v].Pitch()
			require.NoError(t, err)
			inside, err := voice.Range.Contains(req.System, p)
			require.NoError(t, err)
			assert.True(t, inside)
			if voice.Fixed {
				assert.True(t, voice.Note.Equal(ns[v]))
				if voice.Note.IsBound() {
					assert.True(t, voice.Note.SameSource(ns[v]))
				}
			} else {
				require.Less(t, k, len(row.Choices))
				require.Less(t, k, len(indices[i]))
				assert.Equal(t, vl.VoiceChoice{Voice: v, CandidateIndex: indices[i][k]}, row.Choices[k])
				k++
			}
		}
		assert.Len(t, row.Choices, k)
		assert.Len(t, indices[i], k)
	}
}

// RD-A1...A13: independent, isolated educational chords from business-spec.
func TestFillVoicesInRangesMusicalContract(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		prepare func(testing.TB) vl.FillVoicesInRangesRequest
		change  func(testing.TB, *vl.FillVoicesInRangesRequest)
		notes   [][]string
		indices [][]int
	}{
		{"RD-A1 none fixed", rangeRequest, nil, [][]string{{"C4", "E4"}, {"E4", "C5"}}, [][]int{{0, 1}, {1, 0}}},
		{"RD-A2 lower fixed", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Fixed = true
			r.Voices[0].Note = noteOf(t, "C4", nil)
		}, [][]string{{"C4", "E4"}}, [][]int{{1}}},
		{"RD-A2 upper fixed", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[1].Fixed = true
			r.Voices[1].Note = noteOf(t, "C5", nil)
		}, [][]string{{"E4", "C5"}}, [][]int{{1}}},
		{"RD-A3 all fixed", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Fixed = true
			r.Voices[0].Note = noteOf(t, "C4", nil)
			r.Voices[1].Fixed = true
			r.Voices[1].Note = noteOf(t, "E4", nil)
		}, [][]string{{"C4", "E4"}}, [][]int{{}}},
		{"RD-A3 crossed fixed", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices = []vl.VoiceRange{{Range: rangeOf(t, "C4", "E4"), Fixed: true, Note: noteOf(t, "E4", nil)}, {Range: rangeOf(t, "C4", "E4"), Fixed: true, Note: noteOf(t, "C4", nil)}}
		}, nil, nil},
		{"RD-A4 SATB distances", satbRangeRequest, nil, [][]string{{"C3", "E4", "G4", "C5"}, {"C3", "G3", "E4", "C5"}}, [][]int{{2, 1}, {3, 0}}},
		{"RD-A5 distances off", satbRangeRequest, func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { r.Distances = vl.DistanceNorm{} }, [][]string{{"C3", "E3", "G4", "C5"}, {"C3", "E4", "G4", "C5"}, {"C3", "G3", "E4", "C5"}}, [][]int{{1, 1}, {2, 1}, {3, 0}}},
		{"RD-A6 point and unison", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = namesChord(t, "C")
			r.Voices = []vl.VoiceRange{{Range: rangeOf(t, "C4", "C4")}, {Range: rangeOf(t, "C4", "C4")}}
		}, [][]string{{"C4", "C4"}}, [][]int{{0, 0}}},
		{"RD-A7 empty domain", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Range = rangeOf(t, "D4", "D4")
			r.Voices[1].Range = rangeOf(t, "E4", "E4")
		}, nil, nil},
		{"RD-A8 fixed outside", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Fixed = true
			r.Voices[0].Note = noteOf(t, "C3", nil)
		}, nil, nil},
		{"RD-A9 duplicate original octaves", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = chordOf(t, "C3", "C5", "E3")
			r.Voices[1].Range = rangeOf(t, "C4", "E4")
		}, [][]string{{"C4", "E4"}}, [][]int{{0, 1}}},
		{"RD-A11 written register boundary", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = namesChord(t, "B#", "E")
			r.Voices = []vl.VoiceRange{{Range: rangeOf(t, "C4", "C4")}, {Range: rangeOf(t, "E4", "E4")}}
		}, [][]string{{"B#3", "E4"}}, [][]int{{0, 0}}},
		{"RD-A11 no enharmonic replacement", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = namesChord(t, "Cb", "E")
			r.Voices = []vl.VoiceRange{{Range: rangeOf(t, "C4", "C4")}, {Range: rangeOf(t, "E4", "E4")}}
		}, nil, nil},
		{"RD-A13 too many spellings", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = namesChord(t, "C", "E", "G")
			r.Voices = []vl.VoiceRange{{Range: rangeOf(t, "C4", "G4")}, {Range: rangeOf(t, "C4", "G4")}}
		}, nil, nil},
		{"required spelling has no position", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices = []vl.VoiceRange{{Range: rangeOf(t, "C4", "C4")}, {Range: rangeOf(t, "C4", "C4")}}
		}, nil, nil},
		{"extra fixed spelling", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0] = vl.VoiceRange{Range: rangeOf(t, "C4", "G4"), Fixed: true, Note: noteOf(t, "F4", nil)}
		}, nil, nil},
		{"reversed ranges between places", rangeRequest, func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices = []vl.VoiceRange{{Range: rangeOf(t, "E4", "E4")}, {Range: rangeOf(t, "C4", "C4")}}
		}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := tc.prepare(t)
			if tc.change != nil {
				tc.change(t, &r)
			}
			got, err := vl.FillVoicesInRanges(r)
			require.NoError(t, err)
			assertRangeRows(t, r, got, tc.notes, tc.indices)
			again := vl.MustFillVoicesInRanges(r)
			require.Len(t, again, len(got))
			for i := range got {
				assert.True(t, got[i].Sonority.Equal(again[i].Sonority))
				assert.Equal(t, got[i].Choices, again[i].Choices)
			}
		})
	}
}

func TestFillVoicesInRangesCanonicalDomainsAndCompatibility(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name               string
		samples, low, high []string
		bounds             [][2]string
		indices            [][]int
		notes              [][]string
	}{
		{"octaves inclusive and outside excluded", []string{"C"}, []string{"C3", "C4", "C5"}, []string{"C5", "C6"}, [][2]string{{"C3", "C5"}, {"C5", "B6"}}, [][]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}, {2, 0}, {2, 1}}, [][]string{{"C3", "C5"}, {"C3", "C6"}, {"C4", "C5"}, {"C4", "C6"}, {"C5", "C5"}, {"C5", "C6"}}},
		{"reordered samples", []string{"E", "C", "E", "C"}, []string{"E4", "C4"}, []string{"E4", "C5"}, [][2]string{{"C4", "E4"}, {"E4", "C5"}}, [][]int{{0, 1}, {1, 0}}, [][]string{{"E4", "C5"}, {"C4", "E4"}}},
		{"enharmonic positions stay distinct", []string{"C", "B#"}, []string{"C4", "B#3"}, []string{"C4", "B#3"}, [][2]string{{"C4", "C4"}, {"C4", "C4"}}, [][]int{{0, 1}, {1, 0}}, [][]string{{"C4", "B#3"}, {"B#3", "C4"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := rangeRequest(t)
			r.Chord = namesChord(t, tc.samples...)
			for v, b := range tc.bounds {
				r.Voices[v].Range = rangeOf(t, b[0], b[1])
			}
			explicit := explicitRangeRequest(r, [][]note.Note{notesOf(t, tc.low...), notesOf(t, tc.high...)})
			got, err := vl.FillVoicesInRanges(r)
			require.NoError(t, err)
			assertRangeRows(t, r, got, tc.notes, tc.indices)
			previous, err := vl.FillVoices(explicit)
			require.NoError(t, err)
			require.Len(t, previous, len(got))
			for i := range got {
				assert.True(t, previous[i].Sonority.Equal(got[i].Sonority))
				assert.Equal(t, previous[i].Choices, got[i].Choices)
			}
		})
	}
	// SATB and every single fixed/free placement share the unchanged FillVoices contract.
	for _, norm := range []vl.DistanceNorm{{}, {Rule: vl.DistanceMT21SATB}} {
		r := satbRangeRequest(t)
		r.Distances = norm
		explicit := explicitRangeRequest(r, [][]note.Note{nil, notesOf(t, "C4", "E3", "E4", "G3"), notesOf(t, "E4", "G4"), nil})
		got, err := vl.FillVoicesInRanges(r)
		require.NoError(t, err)
		old, err := vl.FillVoices(explicit)
		require.NoError(t, err)
		require.Len(t, got, len(old))
		for i := range got {
			assert.True(t, old[i].Sonority.Equal(got[i].Sonority))
			assert.Equal(t, old[i].Choices, got[i].Choices)
		}
	}
}

func TestFillVoicesInRangesOtherSystemsAndDistanceRules(t *testing.T) {
	t.Parallel()
	r := rangeRequest(t)
	r.System = system.Positions19()
	got, err := vl.FillVoicesInRanges(r)
	require.NoError(t, err)
	assertRangeRows(t, r, got, [][]string{{"C4", "E4"}, {"E4", "C5"}}, [][]int{{0, 1}, {1, 0}})
	assert.Equal(t, system.Step(6), got[0].Sonority.MustSpacing().Adjacent[0].Chromatic)

	// System's normative table gives C#=1 and Db=2 in nineteen positions;
	// they coincide only in the traditional system. Canonical indices also
	// detect incorrectly using traditional folds before a nineteen-position check.
	distinct := vl.FillVoicesInRangesRequest{
		Voices: []vl.VoiceRange{{Range: rangeOf(t, "C#4", "C#4")}, {Range: rangeOf(t, "Db4", "Db4")}},
		Chord:  namesChord(t, "C#", "Db"), System: system.Positions19(),
	}
	rows, err := vl.FillVoicesInRanges(distinct)
	require.NoError(t, err)
	assertRangeRows(t, distinct, rows, [][]string{{"C#4", "Db4"}}, [][]int{{0, 0}})
	assert.Equal(t, system.Step(1), rows[0].Sonority.MustSpacing().Adjacent[0].Chromatic)
	for _, tc := range []struct {
		name             string
		tokens, expected []string
		norm             vl.DistanceNorm
		count            int
	}{
		{"five voices common limit", []string{"C3", "C4", "E4", "G4", "C5"}, []string{"C", "E", "G"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}, 1},
		{"five voices bass unlimited", []string{"C2", "C4", "E4", "G4", "C5"}, []string{"C", "E", "G"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{{}, ivl(t, "P8"), ivl(t, "P8"), ivl(t, "P8")}}, 1},
		{"five voices bass violation", []string{"C2", "C4", "E4", "G4", "C5"}, []string{"C", "E", "G"}, vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}, 0},
		{"remarks accepted", []string{"C3", "E4"}, []string{"C", "E"}, vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies}, 1},
		{"written ninth exceeds octave", []string{"C3", "C4", "B4", "Cb6"}, []string{"C", "B", "Cb"}, vl.DistanceNorm{Rule: vl.DistanceOMTSATB}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := vl.FillVoicesInRangesRequest{Voices: make([]vl.VoiceRange, len(tc.tokens)), Chord: namesChord(t, tc.expected...), System: traditionalSystem(), Distances: tc.norm}
			for v, token := range tc.tokens {
				r.Voices[v] = vl.VoiceRange{Range: rangeOf(t, token, token), Fixed: true, Note: noteOf(t, token, nil)}
			}
			got, err := vl.FillVoicesInRanges(r)
			require.NoError(t, err)
			assert.Len(t, got, tc.count)
		})
	}
}

func assertVoiceRangeError(t testing.TB, err error, cause, sentinel error, voice, sample int, contextual bool) {
	t.Helper()
	require.ErrorIs(t, err, cause)
	assertSentinel(t, err, sentinel)
	re, ok := errors.AsType[*vl.VoiceRangeError](err)
	require.Equal(t, contextual, ok)
	if contextual {
		require.NotNil(t, re)
		assert.Equal(t, voice, re.Voice)
		assert.Equal(t, sample, re.Sample)
		assert.ErrorIs(t, re.Unwrap(), cause)
	}
	_, ok = errors.AsType[*vl.CompletionError](err)
	assert.False(t, ok, "input failure cannot identify a full combination")
}

func TestFillVoicesInRangesInputErrorsAndPriority(t *testing.T) {
	t.Parallel()
	half, err := note.FromSpelling(spelling.MustParse("C+1/2"), cents.Zero(), nil)
	require.NoError(t, err)
	halfPitch := pitch.MustFromASPN(half.Spelling(), 4)
	hp, err := note.FromPitch(halfPitch, cents.Zero(), nil)
	require.NoError(t, err)
	for _, tc := range []struct {
		name            string
		change          func(testing.TB, *vl.FillVoicesInRangesRequest)
		cause, sentinel error
		voice, sample   int
		context         bool
	}{
		{"zero request", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { *r = vl.FillVoicesInRangesRequest{} }, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"empty voices", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { r.Voices = []vl.VoiceRange{} }, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"RD-A12 one voice before form", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices = r.Voices[:1]
			r.Voices[0].Note = nameOf(t, "C")
		}, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"free note before system", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[1].Note = noteOf(t, "E4", nil)
			r.System = nil
		}, vl.ErrOption, vl.ErrOption, 1, -1, true},
		{"form in voice order", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Note = nameOf(t, "C")
			r.Voices[1].Note = nameOf(t, "E")
		}, vl.ErrOption, vl.ErrOption, 0, -1, true},
		{"nil system before chord", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { r.System = nil; r.Chord = chord.Chord{} }, vl.ErrNoSystem, vl.ErrNoSystem, -1, -1, false},
		{"unset system", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { r.System = &system.System{} }, system.ErrInvalid, vl.ErrUnset, -1, -1, false},
		{"unset chord before norm", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = chord.Chord{}
			r.Distances.Rule = vl.DistanceRule(255)
		}, chord.ErrUnset, vl.ErrUnset, -1, -1, true},
		{"RD-A12 empty chord", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { r.Chord = chord.MustNew() }, vl.ErrOption, vl.ErrOption, -1, -1, true},
		{"unknown norm before fixed", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Distances.Rule = vl.DistanceRule(255)
			r.Voices[0].Fixed = true
		}, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"disabled norm with limits", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Distances.Limits = []interval.Interval{ivl(t, "P8")}
		}, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"builtin with limits", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Distances = vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies, Limits: []interval.Interval{ivl(t, "P8")}}
		}, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"custom missing limits", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { r.Distances.Rule = vl.DistanceCustom }, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"custom wrong count", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{{}, {}, {}}}
		}, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"RD-A12 SATB inapplicable", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { r.Distances.Rule = vl.DistanceMT21SATB }, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"first species inapplicable", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices = append(r.Voices, r.Voices[1])
			r.Distances.Rule = vl.DistanceOMTFirstSpecies
		}, vl.ErrOption, vl.ErrOption, -1, -1, false},
		{"unset fixed before samples", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[1].Fixed = true
			r.Chord = chord.MustNew(half)
		}, note.ErrUnset, vl.ErrUnset, 1, -1, true},
		{"fixed without octave before ranges", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[1].Fixed = true
			r.Voices[1].Note = nameOf(t, "E")
			r.Voices[0].Range = instrument.Range{}
		}, vl.ErrNoOctave, vl.ErrNoOctave, 1, -1, true},
		{"inadmissible fixed before sample", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Fixed = true
			r.Voices[0].Note = hp
			r.Chord = chord.MustNew(half)
		}, system.ErrInadmissible, nil, 0, -1, true},
		{"fixed checked by voice", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Fixed = true
			r.Voices[0].Note = hp
			r.Voices[1].Fixed = true
		}, system.ErrInadmissible, nil, 0, -1, true},
		{"late sample before ranges", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = chord.MustNew(nameOf(t, "C"), nameOf(t, "C"), half)
			r.Voices[0].Range = instrument.Range{}
		}, system.ErrInadmissible, nil, -1, 2, true},
		{"sample despite empty domain", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = chord.MustNew(nameOf(t, "C"), half)
			r.Voices[0].Range = rangeOf(t, "D4", "D4")
		}, system.ErrInadmissible, nil, -1, 1, true},
		{"sample despite all fixed", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = chord.MustNew(nameOf(t, "C"), half)
			for v, token := range []string{"C4", "E4"} {
				r.Voices[v].Fixed = true
				r.Voices[v].Note = noteOf(t, token, nil)
			}
		}, system.ErrInadmissible, nil, -1, 1, true},
		{"sample despite fixed outside", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Chord = chord.MustNew(nameOf(t, "C"), half)
			r.Voices[0].Fixed = true
			r.Voices[0].Note = noteOf(t, "C3", nil)
		}, system.ErrInadmissible, nil, -1, 1, true},
		{"unset range", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) { r.Voices[0].Range = instrument.Range{} }, instrument.ErrNoRange, nil, 0, -1, true},
		{"unset range fixed voice", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[1] = vl.VoiceRange{Fixed: true, Note: noteOf(t, "E4", nil)}
		}, instrument.ErrNoRange, nil, 1, -1, true},
		{"range voice order", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Range = instrument.MustNewRange(halfPitch, halfPitch)
			r.Voices[1].Range = instrument.Range{}
		}, instrument.ErrInadmissible, nil, 0, -1, true},
		{"inadmissible lower", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[1].Range = instrument.MustNewRange(halfPitch, writtenPitch(t, "E4"))
		}, instrument.ErrInadmissible, nil, 1, -1, true},
		{"inadmissible upper", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[1].Range = instrument.MustNewRange(writtenPitch(t, "C4"), halfPitch)
		}, instrument.ErrInadmissible, nil, 1, -1, true},
		{"lower inadmissible before upper and inversion", func(_ testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[1].Range = instrument.MustNewRange(pitch.MustFromASPN(half.Spelling(), 5), halfPitch)
		}, instrument.ErrInadmissible, nil, 1, -1, true},
		{"inverted only in explicit nineteen-position system", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.System = system.Positions19()
			r.Voices[0].Range = rangeOf(t, "Db4", "C#4")
		}, instrument.ErrInverted, nil, 0, -1, true},
		{"inverted range", func(t testing.TB, r *vl.FillVoicesInRangesRequest) { r.Voices[1].Range = rangeOf(t, "E4", "C4") }, instrument.ErrInverted, nil, 1, -1, true},
		{"RD-A7 empty does not mask inadmissible range", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Range = rangeOf(t, "D4", "D4")
			r.Voices[1].Range = instrument.MustNewRange(halfPitch, halfPitch)
		}, instrument.ErrInadmissible, nil, 1, -1, true},
		{"RD-A7 empty does not mask later range", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Range = rangeOf(t, "D4", "D4")
			r.Voices[1].Range = rangeOf(t, "E4", "C4")
		}, instrument.ErrInverted, nil, 1, -1, true},
		{"fixed outside does not mask late range", func(t testing.TB, r *vl.FillVoicesInRangesRequest) {
			r.Voices[0].Fixed = true
			r.Voices[0].Note = noteOf(t, "C3", nil)
			r.Voices[1].Range = instrument.Range{}
		}, instrument.ErrNoRange, nil, 1, -1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := rangeRequest(t)
			tc.change(t, &r)
			got, err := vl.FillVoicesInRanges(r)
			assert.Nil(t, got)
			assertVoiceRangeError(t, err, tc.cause, tc.sentinel, tc.voice, tc.sample, tc.context)
			if errors.Is(err, instrument.ErrInadmissible) {
				assert.ErrorIs(t, err, system.ErrInadmissible)
				// The wrapped Range.Check description identifies the failing boundary.
				reason := r.Voices[tc.voice].Range.Check(r.System)
				require.Error(t, reason)
				assert.ErrorContains(t, err, reason.Error())
			}
			assertMustPanics(t, err, func() { vl.MustFillVoicesInRanges(r) })
		})
	}
}

func TestVoiceRangeErrorPublicContract(t *testing.T) {
	t.Parallel()
	var nilError *vl.VoiceRangeError
	for _, e := range []*vl.VoiceRangeError{nilError, {}, {Voice: -19, Sample: math.MaxInt}, {Voice: math.MinInt, Sample: -1}} {
		assert.NotPanics(t, func() { assert.True(t, strings.HasPrefix(e.Error(), "voiceleading: ")); assert.NotEmpty(t, e.Error()) })
		assert.Nil(t, e.Unwrap())
	}
	cause := errors.New("independent range failure")
	e := &vl.VoiceRangeError{Voice: 2, Sample: 3, Err: cause}
	assert.Same(t, cause, e.Unwrap())
	assert.ErrorIs(t, e, cause)
	copied := *e
	copied.Voice = 9
	assert.Equal(t, 2, e.Voice)
	var zero vl.VoiceRange
	assert.False(t, zero.Range.IsValid())
	assert.False(t, zero.Fixed)
	assert.False(t, zero.Note.IsValid())
}

func TestFillVoicesInRangesCorrectionsSourcesAndOwnership(t *testing.T) {
	t.Parallel()
	x, y, fixedSource := &testSource{current: settings.Standard()}, &testSource{current: settings.Standard()}, &testSource{current: settings.Standard()}
	first, duplicate := noteOf(t, "C3", x), noteOf(t, "C5", y)
	e := nameOf(t, "E")
	tuned := first
	require.NoError(t, tuned.SetCents(cents.MustParse("5")))
	r := rangeRequest(t)
	r.Chord = chord.MustNew(first, duplicate, tuned, e)
	r.Voices[1].Range = rangeOf(t, "C4", "E4")
	systemCopy := *r.System
	r.System = &systemCopy
	r.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}
	x.reset(nil)
	y.reset(nil)
	beforeVoices, beforeNotes, beforeLimits := slices.Clone(r.Voices), r.Chord.Notes(), slices.Clone(r.Distances.Limits)
	got, err := vl.FillVoicesInRanges(r)
	require.NoError(t, err)
	assertRangeRows(t, r, got, [][]string{{"C4", "E4"}, {"C4", "E4"}}, [][]int{{0, 2}, {1, 2}})
	assert.Zero(t, x.count())
	assert.Zero(t, y.count())

	must := vl.MustFillVoicesInRanges(r)
	require.Len(t, must, len(got))
	for i := range got {
		assert.True(t, got[i].Sonority.Equal(must[i].Sonority))
		assert.Equal(t, got[i].Choices, must[i].Choices)
		assert.True(t, first.SameSource(must[i].Sonority.MustNotes()[0]))
	}
	assert.Zero(t, x.count())
	assert.Zero(t, y.count())
	for i, row := range got {
		ns := row.Sonority.MustNotes()
		assert.True(t, first.SameSource(ns[0]))
		assert.True(t, cents.MustParse([]string{"0", "5"}[i]).Equal(ns[0].Cents()))
	}
	assert.Equal(t, beforeVoices, r.Voices)
	assert.Equal(t, beforeLimits, r.Distances.Limits)
	afterNotes := r.Chord.Notes()
	require.Len(t, afterNotes, len(beforeNotes))
	for i := range beforeNotes {
		assert.True(t, beforeNotes[i].Equal(afterNotes[i]))
		if beforeNotes[i].IsBound() {
			assert.True(t, beforeNotes[i].SameSource(afterNotes[i]))
		}
	}
	// Stable first-source selection must follow the input order, not source identity.
	reverse := r
	reverse.Chord = chord.MustNew(duplicate, first, e)
	swapped, err := vl.FillVoicesInRanges(reverse)
	require.NoError(t, err)
	require.Len(t, swapped, 1)
	assert.True(t, duplicate.SameSource(swapped[0].Sonority.MustNotes()[0]))
	assert.Zero(t, x.count())
	assert.Zero(t, y.count())
	snapshot := got[1].Sonority.MustNotes()
	r.Voices[0] = vl.VoiceRange{}
	require.NoError(t, r.Chord.Clear())
	r.Distances.Limits[0] = ivl(t, "P1")
	*r.System = *system.Positions19()
	sys0, ok := got[0].Sonority.MustSystem()
	require.True(t, ok)
	sys1, ok := got[1].Sonority.MustSystem()
	require.True(t, ok)
	assert.NotSame(t, r.System, sys0)
	assert.NotSame(t, sys0, sys1)
	assert.True(t, traditionalSystem().Equal(sys0))
	assert.True(t, traditionalSystem().Equal(sys1))
	got[0].Choices[0].CandidateIndex = 99
	*got[0].Sonority = vl.Sonority{}
	assert.Equal(t, 1, got[1].Choices[0].CandidateIndex)
	assert.True(t, snapshot[0].Equal(got[1].Sonority.MustNotes()[0]))
	returned := got[1].Sonority.MustNotes()
	returned[0] = note.Note{}
	assert.True(t, snapshot[0].Equal(got[1].Sonority.MustNotes()[0]))
	alias := got[1]
	alias.Choices[0].CandidateIndex = 17
	assert.Equal(t, 17, got[1].Choices[0].CandidateIndex)
	assert.Same(t, alias.Sonority, got[1].Sonority)
	x.reset(settings.Standard())
	_, err = got[1].Sonority.MustNotes()[0].Settings()
	require.NoError(t, err)
	assert.Equal(t, 1, x.count())
	// Fixed notes retain their own correction and source, independent of samples.
	r = rangeRequest(t)
	r.System = system.Positions19()
	bass := noteOf(t, "C4", fixedSource)
	require.NoError(t, bass.SetCents(cents.MustParse("2000")))
	r.Voices[0].Fixed = true
	r.Voices[0].Note = bass
	fixedSource.reset(nil)
	got, err = vl.FillVoicesInRanges(r)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.True(t, bass.Equal(got[0].Sonority.MustNotes()[0]))
	assert.True(t, bass.SameSource(got[0].Sonority.MustNotes()[0]))
	assert.Zero(t, fixedSource.count())
	assert.Equal(t, system.Step(6), got[0].Sonority.MustSpacing().Adjacent[0].Chromatic)
	// RD-A10 plus very large corrections prove membership/order are positional.
	r = rangeRequest(t)
	r.Voices[1].Range = rangeOf(t, "C4", "E4")
	plain := nameOf(t, "C")
	highCorrection := plain
	require.NoError(t, highCorrection.SetCents(cents.MustParse("2000")))
	r.Chord = chord.MustNew(plain, highCorrection, e)
	got, err = vl.FillVoicesInRanges(r)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.True(t, highCorrection.Cents().Equal(got[1].Sonority.MustNotes()[0].Cents()))
}

func TestFillVoicesInRangesExtremeSmallDomains(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name           string
		edge, original int
	}{
		{"minimum positional octave", math.MinInt, math.MaxInt},
		{"maximum positional octave", math.MaxInt, math.MinInt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			target := aspnNote(t, "C", tc.edge)
			p, err := target.Pitch()
			require.NoError(t, err)
			point := instrument.MustNewRange(p, p)
			r := vl.FillVoicesInRangesRequest{Voices: []vl.VoiceRange{{Range: point}, {Range: point}}, Chord: chord.MustNew(aspnNote(t, "C", tc.original)), System: traditionalSystem()}
			got, err := vl.FillVoicesInRanges(r)
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, []vl.VoiceChoice{{Voice: 0, CandidateIndex: 0}, {Voice: 1, CandidateIndex: 0}}, got[0].Choices)
			for _, n := range got[0].Sonority.MustNotes() {
				assert.True(t, target.Equal(n))
			}
		})
	}
	// A missing fold beyond either representable octave is empty, not overflow.
	for _, tc := range []struct {
		edge             int
		boundary, sample string
	}{
		{math.MaxInt, "B", "C"}, {math.MinInt, "C", "B"},
	} {
		n := aspnNote(t, tc.boundary, tc.edge)
		p, err := n.Pitch()
		require.NoError(t, err)
		point := instrument.MustNewRange(p, p)
		r := vl.FillVoicesInRangesRequest{Voices: []vl.VoiceRange{{Range: point}, {Range: point}}, Chord: namesChord(t, tc.sample), System: traditionalSystem()}
		got, err := vl.FillVoicesInRanges(r)
		require.NoError(t, err)
		assert.Empty(t, got)
	}
}

// A child process bounds a broken preflight that might otherwise allocate or
// enumerate an enormous domain. Correct code only counts these intervals.
func TestFillVoicesInRangesDomainRepresentability(t *testing.T) {
	if os.Getenv("MUSEX_RANGE_PREFLIGHT_CHILD") != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFillVoicesInRangesDomainRepresentability$", "-test.timeout=25s")
		cmd.Env = append(os.Environ(), "MUSEX_RANGE_PREFLIGHT_CHILD=1")
		out, err := cmd.CombinedOutput()
		require.NoError(t, ctx.Err(), "domain size must be checked before materialization")
		require.NoError(t, err, "preflight subprocess: %s", out)
		return
	}
	makeRange := func(low, high int) instrument.Range {
		a, err := aspnNote(t, "C", low).Pitch()
		require.NoError(t, err)
		b, err := aspnNote(t, "C", high).Pitch()
		require.NoError(t, err)
		return instrument.MustNewRange(a, b)
	}
	for _, tc := range []struct {
		name          string
		change        func(*vl.FillVoicesInRangesRequest)
		voice, sample int
	}{
		{"single full-width sample", nil, 0, 0},
		{"empty first domain", func(r *vl.FillVoicesInRangesRequest) { r.Voices[0].Range = rangeOf(t, "D4", "D4") }, 1, 0},
		{"fixed outside first range", func(r *vl.FillVoicesInRangesRequest) {
			r.Voices[0] = vl.VoiceRange{Range: rangeOf(t, "D4", "D4"), Fixed: true, Note: noteOf(t, "C4", nil)}
		}, 1, 0},
		{"deduplicate before exact sum", func(r *vl.FillVoicesInRangesRequest) {
			r.Chord = chord.MustNew(aspnNote(t, "C", 3), aspnNote(t, "C", 5), nameOf(t, "E"), nameOf(t, "G"))
			r.Voices[0].Range = makeRange(0, math.MaxInt/2)
		}, 0, 3},
		{"different corrections increase size", func(r *vl.FillVoicesInRangesRequest) {
			c := nameOf(t, "C")
			d := c
			require.NoError(t, d.SetCents(cents.MustParse("5")))
			r.Chord = chord.MustNew(c, c, d)
			r.Voices[0].Range = makeRange(0, math.MaxInt/2)
		}, 0, 2},
		{"all sizes before first materialization", func(r *vl.FillVoicesInRangesRequest) {
			r.Chord = chord.MustNew(aspnNote(t, "C", 3), aspnNote(t, "C", 5), nameOf(t, "E"))
			r.Voices[0].Range = makeRange(0, math.MaxInt/2)
		}, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := rangeRequest(t)
			huge := makeRange(math.MinInt, math.MaxInt)
			r.Chord = namesChord(t, "C")
			r.Voices = []vl.VoiceRange{{Range: huge}, {Range: huge}}
			if tc.change != nil {
				tc.change(&r)
			}
			got, err := vl.FillVoicesInRanges(r)
			assert.Nil(t, got)
			assertVoiceRangeError(t, err, system.ErrOutOfRange, nil, tc.voice, tc.sample, true)
		})
	}
}

func TestFillVoicesInRangesMeasurementErrorsAreNotFiltered(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                                  string
		reverse, outside, incomplete, limited bool
	}{
		{name: "otherwise valid"}, {name: "crossed", reverse: true}, {name: "fixed outside", outside: true}, {name: "missing composition", incomplete: true}, {name: "distance violation", limited: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, b := aspnNote(t, "C", math.MinInt), aspnNote(t, "C", math.MaxInt)
			if tc.reverse {
				a, b = b, a
			}
			pa, err := a.Pitch()
			require.NoError(t, err)
			pb, err := b.Pitch()
			require.NoError(t, err)
			r := vl.FillVoicesInRangesRequest{Voices: []vl.VoiceRange{{Range: instrument.MustNewRange(pa, pa), Fixed: true, Note: a}, {Range: instrument.MustNewRange(pb, pb)}}, Chord: namesChord(t, "C"), System: traditionalSystem()}
			if tc.outside {
				r.Voices[0].Range = rangeOf(t, "C4", "C4")
			}
			if tc.incomplete {
				r.Chord = namesChord(t, "C", "E")
			}
			if tc.limited {
				r.Distances = vl.DistanceNorm{Rule: vl.DistanceCustom, Limits: []interval.Interval{ivl(t, "P8")}}
			}
			got, err := vl.FillVoicesInRanges(r)
			require.ErrorIs(t, err, interval.ErrOutOfRange)
			assert.Nil(t, got)
			ce, ok := errors.AsType[*vl.CompletionError](err)
			require.True(t, ok)
			require.NotNil(t, ce)
			assert.Equal(t, []vl.VoiceChoice{{Voice: 1, CandidateIndex: 0}}, ce.Choices)
			assertChordError(t, err, interval.ErrOutOfRange, 0, 1)
			_, ok = errors.AsType[*vl.VoiceRangeError](err)
			assert.False(t, ok)
			assertMustPanics(t, err, func() { vl.MustFillVoicesInRanges(r) })
			saved := slices.Clone(ce.Choices)
			r.Voices = nil
			_, _ = vl.FillVoicesInRanges(r)
			assert.Equal(t, saved, ce.Choices)
		})
	}
	// The first candidate is representable; the next chromatic span is not.
	// C octaves are twelve positions apart in the traditional system.
	a := aspnNote(t, "C", 0)
	b := aspnNote(t, "C", math.MaxInt/12)
	c := aspnNote(t, "C", math.MaxInt/12+1)
	pa, err := a.Pitch()
	require.NoError(t, err)
	pb, err := b.Pitch()
	require.NoError(t, err)
	pc, err := c.Pitch()
	require.NoError(t, err)
	r := vl.FillVoicesInRangesRequest{Voices: []vl.VoiceRange{{Range: instrument.MustNewRange(pa, pa), Fixed: true, Note: a}, {Range: instrument.MustNewRange(pb, pc)}}, Chord: namesChord(t, "C"), System: traditionalSystem()}
	got, err := vl.FillVoicesInRanges(r)
	require.ErrorIs(t, err, system.ErrOutOfRange)
	assert.Nil(t, got, "do not return the earlier successful tuple")
	ce, ok := errors.AsType[*vl.CompletionError](err)
	require.True(t, ok)
	assert.Equal(t, []vl.VoiceChoice{{Voice: 1, CandidateIndex: 1}}, ce.Choices)
	assertChordError(t, err, system.ErrOutOfRange, 0, 1)
	// All-fixed measurements still run and have no free choices.
	r.Voices[1].Fixed = true
	r.Voices[1].Note = c
	got, err = vl.FillVoicesInRanges(r)
	assert.Nil(t, got)
	require.ErrorIs(t, err, system.ErrOutOfRange)
	ce, ok = errors.AsType[*vl.CompletionError](err)
	require.True(t, ok)
	assert.Empty(t, ce.Choices)
}

func TestFillVoicesInRangesCompleteAndConcurrent(t *testing.T) {
	t.Parallel()
	r := vl.FillVoicesInRangesRequest{Voices: make([]vl.VoiceRange, 12), Chord: namesChord(t, "C"), System: traditionalSystem()}
	for v := range r.Voices {
		a, err := aspnNote(t, "C", 2*v).Pitch()
		require.NoError(t, err)
		b, err := aspnNote(t, "C", 2*v+1).Pitch()
		require.NoError(t, err)
		r.Voices[v].Range = instrument.MustNewRange(a, b)
	}
	got, err := vl.FillVoicesInRanges(r)
	require.NoError(t, err)
	require.Len(t, got, 1<<12)
	for i, row := range got {
		require.Len(t, row.Choices, 12)
		for v, c := range row.Choices {
			index := (i >> (11 - v)) & 1
			assert.Equal(t, vl.VoiceChoice{Voice: v, CandidateIndex: index}, c)
			assert.True(t, aspnNote(t, "C", 2*v+index).Equal(row.Sonority.MustNotes()[v]))
		}
	}
	r = rangeRequest(t)
	type outcome struct {
		rows []vl.SonorityCompletion
		err  error
	}
	out := make(chan outcome, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { rows, err := vl.FillVoicesInRanges(r); out <- outcome{rows, err} })
	}
	wg.Wait()
	close(out)
	for o := range out {
		require.NoError(t, o.err)
		assertRangeRows(t, r, o.rows, [][]string{{"C4", "E4"}, {"E4", "C5"}}, [][]int{{0, 1}, {1, 0}})
	}
}

func TestFillVoicesInRangesSpanErrorAndEmptyLimits(t *testing.T) {
	t.Parallel()
	r := rangeRequest(t)
	r.Distances.Limits = []interval.Interval{}
	got, err := vl.FillVoicesInRanges(r)
	require.NoError(t, err)
	assertRangeRows(t, r, got, [][]string{{"C4", "E4"}, {"E4", "C5"}}, [][]int{{0, 1}, {1, 0}})
	r.Voices = make([]vl.VoiceRange, 3)
	r.Chord = namesChord(t, "C")
	for v, oct := range []int{0, math.MaxInt / 16, math.MaxInt / 8} {
		n := aspnNote(t, "C", oct)
		p, err := n.Pitch()
		require.NoError(t, err)
		r.Voices[v] = vl.VoiceRange{Range: instrument.MustNewRange(p, p), Fixed: true, Note: n}
	}
	got, err = vl.FillVoicesInRanges(r)
	require.ErrorIs(t, err, system.ErrOutOfRange)
	assert.Nil(t, got)
	assertChordError(t, err, system.ErrOutOfRange, 0, 2)
	ce, ok := errors.AsType[*vl.CompletionError](err)
	require.True(t, ok)
	assert.Empty(t, ce.Choices)
}
