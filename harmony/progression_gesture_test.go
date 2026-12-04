package harmony_test

import (
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func progressionGesture(t *testing.T, got *harmony.Progression, value, status string, path []harmony.ChoiceRef, start, end int) harmony.Finding {
	t.Helper()
	for _, f := range progressionFindings(got, "OMT", "gesture", path) {
		if f.Value == value && f.Status == status && f.Start.Equal(progressionTick(start)) && f.End.Equal(progressionTick(end)) {
			assert.NotEmpty(t, f.Rules)
			require.NotEmpty(t, f.Sounds)
			for _, i := range f.Sounds {
				require.GreaterOrEqual(t, i, 0)
				require.Less(t, i, len(got.Sounds))
				assert.NotEmpty(t, got.Sounds[i].Sources)
			}
			return f
		}
	}
	t.Fatalf("no OMT %s (%s) at %v in [%d/16, %d/16)", value, status, path, start, end)
	return harmony.Finding{}
}

func progressionMember(t *testing.T, out *harmony.Progression, path []harmony.ChoiceRef, start, end int, sound int, value, status, reason string) {
	t.Helper()
	for _, f := range progressionFindings(out, "", "membership", path) {
		if f.Value == value && f.Status == status && f.Start.Equal(progressionTick(start)) && f.End.Equal(progressionTick(end)) &&
			assert.ObjectsAreEqual([]int{sound}, f.Sounds) {
			assert.Equal(t, reason, f.Reason)
			assert.NotEmpty(t, f.Rules)
			return
		}
	}
	t.Fatalf("no membership %q (%s) at %v for sound %d in [%d/16, %d/16)", value, status, path, sound, start, end)
}

// K-6: the expected gesture is identified by its contour, addresses, and actual membership.
func TestAnalyzeProgressionLocalContour(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, rule          string
		pitches             []string
		approach, departure string
	}{
		{"passing", "non-chord-tone/inv-3", []string{"C4", "D4", "E4"}, "up-step", "up-step"},
		{"neighbor", "non-chord-tone/inv-4", []string{"C4", "D4", "C4"}, "up-step", "down-step"},
		{"appoggiatura", "non-chord-tone/inv-5", []string{"C4", "A4", "G4"}, "up-leap", "down-step"},
		{"escape", "non-chord-tone/inv-6", []string{"G4", "A4", "E4"}, "up-step", "down-leap"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := harmony.ProgressionRequest{Sections: []harmony.HarmonicSection{progressionSection(0, 12, progressionSupport("C", progressionMajor))}}
			in.Score, _ = progressionScore(progressionFourFour(), progressionQuarters(tc.pitches...))
			got := progressionAnalyze(t, in)
			path := progressionPath(0)
			f := progressionGesture(t, got, tc.name, "confirmed", path, 4, 8)
			assert.Contains(t, f.Sounds, 1)
			progressionRequireRule(t, f, tc.rule, "non-chord-tone/op-2", "progression/НГ-2")
			progressionMember(t, got, path, 4, 8, 1, "nonmember", "confirmed", "")
			for i, value := range []string{tc.approach, tc.departure} {
				matched := false
				for _, contour := range progressionFindings(got, "", "contour", path) {
					if contour.Status == "confirmed" && contour.Value == value && assert.ObjectsAreEqual([]int{i, i + 1}, contour.Sounds) {
						matched = true
						assert.NotEmpty(t, contour.Rules)
					}
				}
				assert.True(t, matched, "contour %d: %s", i, value)
			}
		})
	}
}

func progressionSuspension(first, last string, oldChord, newChord harmony.HarmonicSupport, preparation duration.Base, change int, linked bool) (harmony.ProgressionRequest, score.PartID) {
	line := progressionLine{{
		{base: duration.Quarter},
		{pitch: first, base: preparation, tie: linked},
		{pitch: first, base: duration.Sixteenth},
		{pitch: last, base: duration.Sixteenth},
	}}
	s, ids := progressionScore(progressionFourFour(), line)
	return harmony.ProgressionRequest{Score: s, Sections: []harmony.HarmonicSection{
		progressionSection(0, change, oldChord), progressionSection(change, change+2, newChord),
	}}, ids[0]
}

func progressionMetric(t *testing.T, got harmony.Finding, part score.PartID, a, b int, relation, source string, index int) {
	t.Helper()
	require.Greater(t, len(got.Metric), index)
	comparison := got.Metric[index]
	assert.Equal(t, part, comparison.Part)
	assert.True(t, comparison.A.Equal(progressionTick(a)), "metric pair %d A", index)
	assert.True(t, comparison.B.Equal(progressionTick(b)), "metric pair %d B", index)
	assert.Equal(t, relation, comparison.Relation)
	assert.Equal(t, source, comparison.Source)
}

// K-6 and K-8: neither metric pair can substitute for the other.
func TestAnalyzeProgressionSuspensionMetric(t *testing.T) {
	t.Parallel()
	for _, contour := range []struct {
		name, first, last, oldRoot, newRoot string
	}{
		{"suspension", "C4", "B3", "C", "G"}, {"retardation", "B3", "C4", "G", "C"},
	} {
		t.Run(contour.name, func(t *testing.T) {
			t.Parallel()
			for _, metric := range []struct {
				name                                                   string
				change                                                 int
				preparation                                            duration.Base
				givenPrep, givenResolution                             string
				wantPrep, prepSource, wantResolution, resolutionSource string
				status, reason                                         string
			}{
				{"confirmed", 8, duration.Quarter, "", "stronger", "stronger", "grid", "stronger", "explicit", "confirmed", ""},
				{"unknown resolution", 8, duration.Quarter, "", "", "stronger", "grid", "unknown", "unknown", "insufficient", "no-metric-comparison"},
				{"weak against resolution", 8, duration.Quarter, "", "weaker", "stronger", "grid", "weaker", "explicit", "outside-rule", "metric-condition-failed"},
				{"equal to resolution", 8, duration.Quarter, "", "equal", "stronger", "grid", "equal", "explicit", "outside-rule", "metric-condition-failed"},
				{"equal grid weights leave preparation unknown", 12, duration.Half, "", "stronger", "unknown", "unknown", "stronger", "explicit", "insufficient", "no-metric-comparison"},
				{"weak against preparation overrides unknown resolution", 12, duration.Half, "weaker", "", "weaker", "explicit", "unknown", "unknown", "outside-rule", "metric-condition-failed"},
			} {
				t.Run(metric.name, func(t *testing.T) {
					t.Parallel()
					change := metric.change
					in, part := progressionSuspension(contour.first, contour.last, progressionSupport(contour.oldRoot, progressionMajor),
						progressionSupport(contour.newRoot, progressionMajor), metric.preparation, change, true)
					if metric.givenPrep != "" {
						in.Metric = append(in.Metric, harmony.MetricPair{Part: part, A: progressionTick(change), B: progressionTick(4), Relation: metric.givenPrep})
					}
					switch metric.givenResolution {
					case "stronger":
						// Reverse order exercises inversion of a supplied relation.
						in.Metric = append(in.Metric, harmony.MetricPair{Part: part, A: progressionTick(change + 1), B: progressionTick(change), Relation: "weaker"})
					case "weaker", "equal":
						in.Metric = append(in.Metric, harmony.MetricPair{Part: part, A: progressionTick(change), B: progressionTick(change + 1), Relation: metric.givenResolution})
					}
					got := progressionAnalyze(t, in)
					require.Len(t, got.Sounds, 2)
					require.Len(t, got.Sounds[0].Sources, 2)
					assert.Equal(t, measure.MustNewAddress(1, progressionTick(4)), got.Sounds[0].Sources[0].Address)
					assert.Equal(t, measure.MustNewAddress(1, progressionTick(change)), got.Sounds[0].Sources[1].Address)
					progressionMember(t, got, progressionPath(0), 4, change, 0, "member", "confirmed", "")
					progressionMember(t, got, progressionPath(1), change, change+1, 0, "nonmember", "confirmed", "")
					f := progressionGesture(t, got, contour.name, metric.status, progressionPath(0, 1), change, change+1)
					assert.Equal(t, metric.reason, f.Reason)
					require.Len(t, f.Metric, 2)
					progressionMetric(t, f, part, change, 4, metric.wantPrep, metric.prepSource, 0)
					progressionMetric(t, f, part, change, change+1, metric.wantResolution, metric.resolutionSource, 1)
				})
			}
		})
	}

	t.Run("reattack at the boundary", func(t *testing.T) {
		t.Parallel()
		in, part := progressionSuspension("C4", "B3", progressionSupport("C", progressionMajor), progressionSupport("G", progressionMajor), duration.Quarter, 8, false)
		in.Metric = []harmony.MetricPair{{Part: part, A: progressionTick(8), B: progressionTick(9), Relation: "stronger"}}
		got := progressionAnalyze(t, in)
		require.Len(t, got.Sounds, 3)
		require.Len(t, got.Sounds[0].Sources, 1)
		require.Len(t, got.Sounds[1].Sources, 1)
		assert.Equal(t, measure.MustNewAddress(1, progressionTick(4)), got.Sounds[0].Sources[0].Address)
		assert.Equal(t, measure.MustNewAddress(1, progressionTick(8)), got.Sounds[1].Sources[0].Address)
		assert.True(t, got.Sounds[0].End.Equal(got.Sounds[1].Start))
		assert.True(t, got.Sounds[0].Pitch.Equal(got.Sounds[1].Pitch))
		reattack := progressionFinding(t, got, "", "contour", "reattack", "confirmed", nil)
		assert.Equal(t, []int{0, 1}, reattack.Sounds)
	})
}

func progressionAnticipation() (harmony.ProgressionRequest, score.PartID) {
	line := progressionLine{{{base: duration.Sixteenth}, {pitch: "E4", base: duration.Sixteenth, tie: true}, {pitch: "E4", base: duration.Sixteenth}}}
	s, ids := progressionScore(progressionFourFour(), line)
	return harmony.ProgressionRequest{Score: s, Sections: []harmony.HarmonicSection{
		progressionSection(0, 2, progressionSupport("G", progressionMajor)),
		progressionSection(2, 3, progressionSupport("C", progressionMajor)),
	}}, ids[0]
}

// K-7: one repeated pitch can support a pedal and a local anticipation.
func TestAnalyzeProgressionPedalAndAnticipation(t *testing.T) {
	t.Parallel()
	in, _ := progressionAnticipation()
	got := progressionAnalyze(t, in)
	require.Len(t, got.Sounds, 1)
	require.Len(t, got.Sounds[0].Sources, 2)
	progressionMember(t, got, progressionPath(0), 1, 2, 0, "nonmember", "confirmed", "")
	progressionMember(t, got, progressionPath(1), 2, 3, 0, "member", "confirmed", "")
	progressionGesture(t, got, "anticipation", "confirmed", progressionPath(0, 1), 1, 2)

	pedal := harmony.ProgressionRequest{Sections: []harmony.HarmonicSection{
		progressionSection(0, 4, progressionSupport("C", progressionMajor)),
		progressionSection(4, 8, progressionSupport("F", progressionMajor)),
		progressionSection(8, 12, progressionSupport("G", progressionMajor)),
	}}
	for _, tc := range []struct {
		name                     string
		notes                    progressionLine
		wantSounds, firstSources int
		local                    bool
	}{
		{"one tied sound", progressionLine{{{pitch: "G2", base: duration.Quarter, tie: true}, {pitch: "G2", base: duration.Quarter, tie: true}, {pitch: "G2", base: duration.Quarter}}}, 1, 3, false},
		{"reattack in the middle chord", progressionLine{{{pitch: "G2", base: duration.Quarter}, {pitch: "G2", base: duration.Quarter, tie: true}, {pitch: "G2", base: duration.Quarter}}}, 2, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := pedal
			in.Score, _ = progressionScore(progressionFourFour(), tc.notes)
			got := progressionAnalyze(t, in)
			require.Len(t, got.Sounds, tc.wantSounds)
			require.Len(t, got.Sounds[0].Sources, tc.firstSources)
			progressionMember(t, got, progressionPath(1), 4, 8, tc.wantSounds-1, "nonmember", "confirmed", "")
			progressionGesture(t, got, "pedal", "confirmed", progressionPath(0, 1, 2), 0, 12)
			if tc.local {
				progressionGesture(t, got, "anticipation", "confirmed", progressionPath(1, 2), 4, 8)
			}
		})
	}
}

// A typical metric position is evidence for these shapes, but does not determine the shape.
func TestAnalyzeProgressionDescriptiveMetric(t *testing.T) {
	t.Parallel()
	for _, shape := range []struct {
		name, typical, opposite string
		pitches                 []string
	}{
		{"appoggiatura", "stronger", "weaker", []string{"C4", "A4", "G4"}},
		{"escape", "weaker", "stronger", []string{"G4", "A4", "E4"}},
		{"anticipation", "weaker", "stronger", nil},
	} {
		t.Run(shape.name, func(t *testing.T) {
			t.Parallel()
			for _, tc := range []struct{ name, relation string }{
				{"typical", shape.typical}, {"opposite", shape.opposite}, {"explicit equal", "equal"}, {"unknown", "unknown"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					var in harmony.ProgressionRequest
					var part score.PartID
					path := progressionPath(0)
					neighbors := []int{1, 3}
					if shape.name == "anticipation" {
						in, part = progressionAnticipation()
						path = progressionPath(0, 1)
						neighbors = []int{2}
					} else {
						line := progressionLine{{{base: duration.Sixteenth},
							{pitch: shape.pitches[0], base: duration.Sixteenth},
							{pitch: shape.pitches[1], base: duration.Sixteenth},
							{pitch: shape.pitches[2], base: duration.Sixteenth}}}
						var ids []score.PartID
						in.Score, ids = progressionScore(progressionFourFour(), line)
						part = ids[0]
						in.Sections = []harmony.HarmonicSection{progressionSection(0, 4, progressionSupport("C", progressionMajor))}
					}
					start, end := 2, 3
					if shape.name == "anticipation" {
						start, end = 1, 2
					}
					source := "unknown"
					if tc.relation != "unknown" {
						source = "explicit"
						for _, pos := range neighbors {
							in.Metric = append(in.Metric, harmony.MetricPair{Part: part, A: progressionTick(start), B: progressionTick(pos), Relation: tc.relation})
						}
					}
					got := progressionAnalyze(t, in)
					f := progressionGesture(t, got, shape.name, "confirmed", path, start, end)
					require.Len(t, f.Metric, len(neighbors))
					for i, pos := range neighbors {
						progressionMetric(t, f, part, start, pos, tc.relation, source, i)
					}
				})
			}
		})
	}
}

func TestAnalyzeProgressionDoesNotInventLineOrStep(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		lines []progressionLine
	}{
		{"pause", []progressionLine{progressionQuarters("C4", "D4", "", "E4")}},
		{"different voices", []progressionLine{progressionQuarters("C4", "", "E4"), progressionQuarters("", "D4")}},
		{"augmented second", []progressionLine{progressionQuarters("C4", "D#4", "E4")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, _ := progressionScore(progressionFourFour(), tc.lines...)
			in := harmony.ProgressionRequest{Score: s, Sections: []harmony.HarmonicSection{progressionSection(0, 16, progressionSupport("C", progressionMajor))}}
			got := progressionAnalyze(t, in)
			assert.False(t, progressionHas(got, "OMT", "gesture", "passing", nil))
			progressionMember(t, got, progressionPath(0), 4, 8, 1, "nonmember", "confirmed", "")
		})
	}
}

func TestAnalyzeProgressionExplicitLineLinks(t *testing.T) {
	t.Parallel()
	piano := instrument.MustNew(instrument.Piano())
	part := track.MustNew(piano, progressionFourFour())
	voice := part.MustVoices()[0]
	quarter := event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0))
	for i, pair := range [][2]string{{"C4", "G4"}, {"D4", "A4"}, {"E4", "B4"}} {
		c := chord.MustNew(note.MustParsePitch(piano, pair[0]), note.MustParsePitch(piano, pair[1]))
		e := event.MustNew(event.MustChordContent(c), quarter, event.Marks{})
		part = part.MustSplice(voice, 1, i, 0, e)
	}
	s, id := score.MustNew(tempomap.MustNew(progressionTempo())).MustAdd(part)
	in := harmony.ProgressionRequest{Score: s, Sections: []harmony.HarmonicSection{progressionSection(0, 12, progressionSupport("C", progressionMajor))}}
	source := func(index, noteIndex int) harmony.NoteSource {
		return harmony.NoteSource{Part: id, Occurrence: track.Occurrence{Place: track.Place{Voice: voice, Bar: 1, Index: index}, NoteIndex: noteIndex}}
	}
	got := progressionAnalyze(t, in)
	assert.False(t, progressionHas(got, "OMT", "gesture", "passing", nil))
	first := harmony.LineLink{From: source(0, 0), To: source(1, 0)}
	second := harmony.LineLink{From: source(1, 0), To: source(2, 0)}
	in.Links = []harmony.LineLink{first, second, first}
	got = progressionAnalyze(t, in)
	f := progressionGesture(t, got, "passing", "confirmed", progressionPath(0), 4, 8)
	assert.Contains(t, f.Sounds, 2) // D4 in the first occurrence of the middle event.

	in.Links = append(in.Links, harmony.LineLink{From: source(0, 1), To: source(1, 0)})
	invalid, err := harmony.AnalyzeProgression(system.Traditional(), in)
	require.ErrorIs(t, err, harmony.ErrInvalidProgression)
	assert.Nil(t, invalid)
}
