package voiceleading_test

import (
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/problemsolving/modal/tendency"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func operationScore(low, high []string) (*score.Score, vl.ScorePairOptions) {
	parts := make([]*track.Track, 2)
	for i, names := range [][]string{low, high} {
		es := make([]*event.Event, len(names))
		for j, name := range names {
			es[j] = sourceTone(name, duration.Quarter, event.Marks{})
		}
		parts[i] = sourceTrack(es...)
	}
	s, vs := sourceScore(parts...)
	return s, vl.ScorePairOptions{Voices: [2]vl.ScoreVoice{vs[0], vs[1]}, System: system.Traditional()}
}

func replaceOperationEvent(s *score.Score, v vl.ScoreVoice, index int, e *event.Event) *score.Score {
	p := s.MustPart(v.Part)
	return s.MustReplace(v.Part, p.MustSplice(v.Voice, 1, index, 1, e))
}

func assertScoreTransition(t *testing.T, row vl.ScoreTransition, opts vl.ScorePairOptions) {
	t.Helper()
	assert.True(t, row.Transition.From.Sounding)
	assert.True(t, row.Transition.To.Sounding)
	for i := range 2 {
		assert.Equal(t, opts.Voices[i].Part, row.From[i].Part)
		assert.Equal(t, opts.Voices[i].Part, row.To[i].Part)
		require.NotEmpty(t, row.From[i].Sound.Parts)
		require.NotEmpty(t, row.To[i].Sound.Parts)
		assert.Equal(t, opts.Voices[i].Voice, row.From[i].Sound.Parts[0].Place.Voice)
	}
}

func TestCompareScoreFifthsContract(t *testing.T) {
	t.Parallel()
	before, opts := operationScore([]string{"C4", "D4", "E4", "F4"}, []string{"G4", "A4", "B4", "C5"})
	after := replaceOperationEvent(before, opts.Voices[1], 1, sourceTone("F4", duration.Quarter, event.Marks{}))
	got, err := vl.CompareScoreFifths(before, after, opts, false)
	require.NoError(t, err)
	assert.Empty(t, got.Appeared)
	require.Len(t, got.Disappeared, 2)
	require.Len(t, got.Retained, 1)
	for i, row := range got.Disappeared {
		assertPosition(t, pos(i, 4), row.Transition.From.Start)
		assertPosition(t, pos(i+1, 4), row.Transition.To.Start)
		assertScoreTransition(t, row, opts)
	}
	assertPosition(t, pos(2, 4), got.Retained[0].Before.Transition.From.Start)
	assertScoreTransition(t, got.Retained[0].After, opts)
	reverse, err := vl.CompareScoreFifths(after, before, opts, false)
	require.NoError(t, err)
	assert.Len(t, reverse.Appeared, 2)
	assert.Empty(t, reverse.Disappeared)
	assert.Len(t, reverse.Retained, 1)
	identity := vl.MustCompareScoreFifths(before, before, opts, false)
	assert.Empty(t, identity.Appeared)
	assert.Empty(t, identity.Disappeared)
	assert.Len(t, identity.Retained, 3)
	got.Disappeared[0].From[0].Sound.Parts[0].Place.Index = 99
	assert.Zero(t, before.MustSounds()[0].Sound.Parts[0].Place.Index)
	assert.NotEqual(t, 99, got.Disappeared[1].From[0].Sound.Parts[0].Place.Index)
	*got.Options.System = system.System{}
	assert.True(t, opts.System.IsValid())
}

func TestCompareScoreFifthsAppearsFromEmptyBaseline(t *testing.T) {
	t.Parallel()
	before, opts := operationScore([]string{"C4", "D4"}, []string{"G4", "F4"})
	after := replaceOperationEvent(before, opts.Voices[1], 1, sourceTone("A4", duration.Quarter, event.Marks{}))
	baseline, err := vl.CompareScoreFifths(before, before, opts, false)
	require.NoError(t, err)
	assert.Empty(t, baseline.Appeared)
	assert.Empty(t, baseline.Disappeared)
	assert.Empty(t, baseline.Retained)
	got, err := vl.CompareScoreFifths(before, after, opts, false)
	require.NoError(t, err)
	require.Len(t, got.Appeared, 1)
	assert.Empty(t, got.Disappeared)
	assert.Empty(t, got.Retained)
	row := got.Appeared[0]
	assertPosition(t, duration.Origin(), row.Transition.From.Start)
	assertPosition(t, pos(1, 4), row.Transition.To.Start)
	assertScoreTransition(t, row, opts)
	for i, selected := range opts.Voices {
		sources := after.MustSounds(score.Selection{Part: selected.Part, Voices: []track.VoiceID{selected.Voice}})
		require.Len(t, sources, 2)
		for j, actual := range []score.Sound{row.From[i], row.To[i]} {
			assert.Equal(t, sources[j].Part, actual.Part)
			assert.True(t, sources[j].Sound.Note.Equal(actual.Sound.Note))
			assertPosition(t, sources[j].Sound.Time.Start, actual.Sound.Time.Start)
			assertPosition(t, sources[j].Sound.Time.End, actual.Sound.Time.End)
			assert.Equal(t, sources[j].Sound.Parts, actual.Sound.Parts)
		}
	}
	assert.True(t, noteOf(t, "A4", nil).Equal(row.To[1].Sound.Note))
}

func TestCompareScoreFifthsCompoundAndTies(t *testing.T) {
	t.Parallel()
	s, opts := operationScore([]string{"C4", "D4"}, []string{"G5", "A5"})
	simple, err := vl.CompareScoreFifths(s, s, opts, false)
	require.NoError(t, err)
	assert.Empty(t, simple.Retained)
	expanded, err := vl.CompareScoreFifths(s, s, opts, true)
	require.NoError(t, err)
	assert.Len(t, expanded.Retained, 1)
	s, vs := fifthsScore()
	opts = vl.ScorePairOptions{Voices: [2]vl.ScoreVoice{vs[0], vs[1]}, System: system.Traditional()}
	p := s.MustPart(vs[0].Part)
	p = p.MustSplice(vs[0].Voice, 1, 0, 2, sourceTone("B3", duration.Quarter, event.Marks{Ties: []int{0}}), sourceTone("B3", duration.Quarter, event.Marks{}))
	after := s.MustReplace(vs[0].Part, p)
	diff, err := vl.CompareScoreFifths(s, after, opts, false)
	require.NoError(t, err)
	require.Len(t, diff.Disappeared, 1)
	assert.Len(t, diff.Disappeared[0].From[0].Sound.Parts, 2)
}

func TestCompareScoreFifthsStrictRecording(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(*score.Score, vl.ScorePairOptions) *score.Score
	}{
		{"two sounds", func(s *score.Score, o vl.ScorePairOptions) *score.Score {
			s = replaceOperationEvent(s, o.Voices[0], 0, sourceTone("B3", duration.Quarter, event.Marks{}))
			return replaceOperationEvent(s, o.Voices[1], 1, sourceTone("F4", duration.Quarter, event.Marks{}))
		}},
		{"duration", func(s *score.Score, o vl.ScorePairOptions) *score.Score {
			return replaceOperationEvent(s, o.Voices[1], 1, sourceTone("A4", duration.Half, event.Marks{}))
		}},
		{"marks despite same sounds", func(s *score.Score, o vl.ScorePairOptions) *score.Score {
			return replaceOperationEvent(s, o.Voices[1], 1, sourceTone("A4", duration.Quarter, event.Marks{Fermata: true}))
		}},
		{"insert event", func(s *score.Score, o vl.ScorePairOptions) *score.Score {
			p := s.MustPart(o.Voices[0].Part)
			return s.MustReplace(o.Voices[0].Part, p.MustSplice(o.Voices[0].Voice, 1, 0, 0, sourceTone("C4", duration.Quarter, event.Marks{})))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, o := operationScore([]string{"C4", "D4"}, []string{"G4", "A4"})
			got, err := vl.CompareScoreFifths(s, tc.change(s, o), o, false)
			require.ErrorIs(t, err, vl.ErrIncomparable)
			assert.Empty(t, got.Appeared)
			assert.Empty(t, got.Disappeared)
			assert.Empty(t, got.Retained)
			assertMustPanics(t, err, func() { vl.MustCompareScoreFifths(s, tc.change(s, o), o, false) })
		})
	}
	s, o := operationScore([]string{"C4", "D4"}, []string{"G4", "A4"})
	same := replaceOperationEvent(s, o.Voices[1], 1, sourceTone("A4", duration.Quarter, event.Marks{}))
	_, err := vl.CompareScoreFifths(s, same, o, false)
	require.NoError(t, err)
	unrelated, _ := operationScore([]string{"C4", "D4"}, []string{"G4", "A4"})
	_, err = vl.CompareScoreFifths(s, unrelated, o, false)
	require.Error(t, err)
	assert.NotErrorIs(t, err, vl.ErrIncomparable)
}

func TestCheckScoreResolutionsContract(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                string
		low, high           []string
		from, first, second string
		decision            tendency.Decision
	}{
		{"RES-A1", []string{"B3", "C4"}, []string{"F4", "E4"}, "d5", "m2", "-m2", tendency.Allowed},
		{"RES-A2", []string{"B3", "A3"}, []string{"F4", "G4"}, "d5", "-M2", "M2", tendency.Denied},
		{"compound unchanged", []string{"C3", "D3"}, []string{"D4", "E4"}, "M9", "M2", "M2", tendency.Undetermined},
		{"descending", []string{"G4", "A4"}, []string{"C4", "D4"}, "-P5", "M2", "M2", tendency.Undetermined},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, o := operationScore(tc.low, tc.high)
			got, err := vl.CheckScoreResolutions(s, o)
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, o.Voices, got[0].Voices)
			assertScoreTransition(t, got[0].Transition, o)
			assert.Equal(t, tc.decision, got[0].Check.Decision)
			expected, err := tendency.MustBuiltin(tendency.AMIntervalResolution).CheckInterval(ivl(t, tc.from), tendency.Motions{First: ivl(t, tc.first), Second: ivl(t, tc.second)})
			require.NoError(t, err)
			assert.Equal(t, expected, got[0].Check)
			assert.Len(t, vl.MustCheckScoreResolutions(s, o), 1)
		})
	}
}

func TestScoreOperationsInvalidAndNoTransitions(t *testing.T) {
	t.Parallel()
	s, o := operationScore([]string{"C4"}, []string{"G4"})
	checks, err := vl.CheckScoreResolutions(s, o)
	require.NoError(t, err)
	assert.Empty(t, checks)
	for _, tc := range []struct {
		name   string
		change func(*vl.ScorePairOptions)
		cause  error
	}{
		{"no system", func(o *vl.ScorePairOptions) { o.System = nil }, vl.ErrNoSystem},
		{"same voice", func(o *vl.ScorePairOptions) { o.Voices[1] = o.Voices[0] }, vl.ErrPart},
		{"unknown mode", func(o *vl.ScorePairOptions) { o.Mode = track.LineMode(255) }, track.ErrInvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := o
			tc.change(&opts)
			checks, err := vl.CheckScoreResolutions(s, opts)
			require.ErrorIs(t, err, tc.cause)
			assert.Empty(t, checks)
			assertMustPanics(t, err, func() { vl.MustCheckScoreResolutions(s, opts) })
			diff, err := vl.CompareScoreFifths(s, s, opts, false)
			require.ErrorIs(t, err, tc.cause)
			assert.Equal(t, vl.FifthsDiff{}, diff)
		})
	}
	_, err = vl.CheckScoreResolutions(nil, o)
	assert.ErrorIs(t, err, score.ErrUnset)
	_, err = vl.CompareScoreFifths(nil, s, o, false)
	assert.ErrorIs(t, err, score.ErrUnset)
}
