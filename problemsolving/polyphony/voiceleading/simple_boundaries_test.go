package voiceleading_test

import (
	"math"
	"sync"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/modal/tendency"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolutionFactsHaveIndependentBackingArrays(t *testing.T) {
	t.Parallel()
	s, o := operationScore([]string{"B3", "C4", "B3", "C4"}, []string{"F4", "E4", "F4", "E4"})
	rows, err := vl.CheckScoreResolutions(s, o)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	// The same independently established AM check occurs twice. Select an
	// actual nonempty facts container, rather than assigning a slice header.
	checked := 0
	for i, reason := range rows[0].Check.Reasons {
		if len(reason.Facts) == 0 {
			continue
		}
		require.Len(t, rows[2].Check.Reasons, len(rows[0].Check.Reasons))
		saved := rows[2].Check.Reasons[i].Facts[0]
		rows[0].Check.Reasons[i].Facts[0].Value = "changed"
		assert.Equal(t, saved, rows[2].Check.Reasons[i].Facts[0])
		fresh := vl.MustCheckScoreResolutions(s, o)
		assert.Equal(t, saved, fresh[0].Check.Reasons[i].Facts[0])
		checked++
	}
	require.Positive(t, checked, "AM tritone-resolution reasons must provide the relevant source/motion facts")
}

func TestChainParallelOptionsAreApplied(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		notes   [3][]string
		options vl.ParallelOptions
		count   int
	}{
		{"fifths selected", [3][]string{{"C4", "G4"}, {"D4", "A4"}, {"E4", "B4"}}, vl.ParallelOptions{Perfect: vl.PerfectFifths}, 0},
		{"fifths not selected", [3][]string{{"C4", "G4"}, {"D4", "A4"}, {"E4", "B4"}}, vl.ParallelOptions{Perfect: vl.PerfectOctaves}, 1},
		{"octaves selected", [3][]string{{"C4", "C5"}, {"D4", "D5"}, {"E4", "E5"}}, vl.ParallelOptions{Perfect: vl.PerfectOctaves}, 0},
		{"octaves not selected", [3][]string{{"C4", "C5"}, {"D4", "D5"}, {"E4", "E5"}}, vl.ParallelOptions{Perfect: vl.PerfectFifths}, 1},
		{"compound disabled", [3][]string{{"C4", "G5"}, {"D4", "A5"}, {"E4", "B5"}}, vl.ParallelOptions{Perfect: vl.PerfectFifths}, 1},
		{"compound enabled", [3][]string{{"C4", "G5"}, {"D4", "A5"}, {"E4", "B5"}}, vl.ParallelOptions{Perfect: vl.PerfectFifths, Compound: true}, 0},
		{"unisons disabled", [3][]string{{"C4", "C4"}, {"D4", "D4"}, {"E4", "E4"}}, vl.ParallelOptions{Perfect: vl.PerfectOctaves}, 1},
		{"unisons enabled", [3][]string{{"C4", "C4"}, {"D4", "D4"}, {"E4", "E4"}}, vl.ParallelOptions{Perfect: vl.PerfectOctaves, Unisons: true}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := vl.ChainRequest{Start: chordOf(t, tc.notes[0]...), First: []chord.Chord{chordOf(t, tc.notes[1]...)}, Second: []chord.Chord{chordOf(t, tc.notes[2]...)}, System: system.Traditional(), Conditions: vl.ChainConditions{Parallels: tc.options}}
			rows, err := vl.FindThreeChordChains(req)
			require.NoError(t, err)
			assert.Len(t, rows, tc.count)
		})
	}
}

func TestCompoundFifthsRequireSameFullMagnitude(t *testing.T) {
	t.Parallel()
	s, o := operationScore([]string{"C4", "D4"}, []string{"G5", "A6"})
	diff, err := vl.CompareScoreFifths(s, s, o, true)
	require.NoError(t, err)
	assert.Empty(t, diff.Retained)
	assert.Empty(t, diff.Appeared)
	assert.Empty(t, diff.Disappeared)
}

func TestCompareScoreFifthsNoteLengthsAndTiePartition(t *testing.T) {
	t.Parallel()
	s, vs := fifthsScore()
	o := vl.ScorePairOptions{Voices: [2]vl.ScoreVoice{vs[0], vs[1]}, System: system.Traditional()}
	p := s.MustPart(vs[0].Part)
	p = p.MustSplice(vs[0].Voice, 1, 0, 2, sourceTone("C4", duration.Half, event.Marks{}))
	diff, err := vl.CompareScoreFifths(s, s.MustReplace(vs[0].Part, p), o, false)
	require.ErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.FifthsDiff{}, diff)
	// Individual lengths are expressible only on KindChord. Score-pair
	// extraction rejects that form before comparability, preserving ErrChord.
	n := noteOf(t, "C4", nil)
	base := event.MustNew(event.MustChordContent(chord.MustNew(n)), event.MustWrittenDuration(duration.MustNewWritten(duration.Half, 0)), event.Marks{})
	short := base.MustWithNoteLengths(duration.MustNew(1, 4))
	s, vs = sourceScore(sourceTrack(base), sourceTrack(sourceTone("G4", duration.Half, event.Marks{})))
	o.Voices = [2]vl.ScoreVoice{vs[0], vs[1]}
	after := replaceOperationEvent(s, vs[0], 0, short)
	diff, err = vl.CompareScoreFifths(s, after, o, false)
	require.ErrorIs(t, err, voice.ErrChord)
	assert.NotErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.FifthsDiff{}, diff)
}

func TestNestedConnectionAndRetainedOwnership(t *testing.T) {
	t.Parallel()
	req := vl.ChainRequest{Start: chordOf(t, "C4", "E4", "G4"), First: []chord.Chord{chordOf(t, "C4", "F4", "A4"), chordOf(t, "C4", "F4", "B4")}, Second: []chord.Chord{chordOf(t, "C4", "G4", "C5")}, System: system.Traditional()}
	rows, err := vl.FindThreeChordChains(req)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.NotEmpty(t, rows[0].Connections[0].Common)
	saved := rows[1].Connections[0].Common[0]
	rows[0].Connections[0].Common[0] = spelling.D()
	assert.True(t, saved.Equal(rows[1].Connections[0].Common[0]))
	assert.True(t, spelling.C().Equal(rows[0].Connections[1].Common[0]))
	rows[0].Connections[0].Moves[0].Voice = 99
	assert.Zero(t, rows[1].Connections[0].Moves[0].Voice)
	assert.Zero(t, vl.MustFindThreeChordChains(req)[0].Connections[0].Moves[0].Voice)
	s, o := operationScore([]string{"C4", "D4", "E4"}, []string{"G4", "A4", "B4"})
	diff := vl.MustCompareScoreFifths(s, s, o, false)
	require.Len(t, diff.Retained, 2)
	diff.Retained[0].Before.From[0].Sound.Parts[0].Place.Index = 99
	assert.Zero(t, diff.Retained[0].After.From[0].Sound.Parts[0].Place.Index)
	assert.Equal(t, 1, diff.Retained[1].Before.From[0].Sound.Parts[0].Place.Index)
	assert.Zero(t, vl.MustCompareScoreFifths(s, s, o, false).Retained[0].Before.From[0].Sound.Parts[0].Place.Index)
}

func TestChainDistancesApplyToStartAndLayerOrder(t *testing.T) {
	t.Parallel()
	req := vl.ChainRequest{Start: chordOf(t, "C3", "G5"), First: []chord.Chord{chordOf(t, "D4", "F4")}, Second: []chord.Chord{chordOf(t, "E4", "G4")}, System: system.Traditional(), Conditions: vl.ChainConditions{Distances: vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies}}}
	rows, err := vl.FindThreeChordChains(req)
	require.NoError(t, err)
	assert.Empty(t, rows)
	req = vl.ChainRequest{Start: chordOf(t, "C4"), First: []chord.Chord{chordOf(t, "E4"), chordOf(t, "D4")}, Second: []chord.Chord{chordOf(t, "G4"), chordOf(t, "F4")}, System: system.Traditional()}
	rows, err = vl.FindThreeChordChains(req)
	require.NoError(t, err)
	require.Len(t, rows, 4)
	assertNotesAre(t, []string{"E4"}, rows[0].Sonorities[1].MustNotes())
	assertNotesAre(t, []string{"G4"}, rows[0].Sonorities[2].MustNotes())
	assertNotesAre(t, []string{"D4"}, rows[3].Sonorities[1].MustNotes())
	assertNotesAre(t, []string{"F4"}, rows[3].Sonorities[2].MustNotes())
}

func TestResolutionNeutralSourceIsNotNormalized(t *testing.T) {
	t.Parallel()
	neutral := note.MustFromASPN(spelling.MustParse("E-1/2"), 4, cents.Zero(), nil)
	upper := event.MustNew(event.MustNoteContent(neutral), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	s, vs := sourceScore(sourceTrack(sourceTone("C4", duration.Quarter, event.Marks{}), sourceTone("D4", duration.Quarter, event.Marks{})), sourceTrack(upper, sourceTone("F4", duration.Quarter, event.Marks{})))
	o := vl.ScorePairOptions{Voices: [2]vl.ScoreVoice{vs[0], vs[1]}, System: system.QuarterTones24()}
	rows, err := vl.CheckScoreResolutions(s, o)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, tendency.Undetermined, rows[0].Check.Decision)
	tr := rows[0].Transition.Transition
	want := tendency.MustBuiltin(tendency.AMIntervalResolution).MustCheckInterval(tr.From.Specific, tendency.Motions{First: tr.First, Second: tr.Second})
	assert.Equal(t, want, rows[0].Check)
}

func TestCompareScoreFifthsWholeSelectedTail(t *testing.T) {
	t.Parallel()
	low := sourceTrack(sourceTone("C4", duration.Quarter, event.Marks{}), sourceTone("D4", duration.Quarter, event.Marks{}))
	v := low.MustVoices()[0]
	low = low.MustSplice(v, 2, 0, 0, sourceTone("E4", duration.Quarter, event.Marks{}))
	high := track.MustNew(instrument.MustNew(instrument.Piano()), measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1))
	high = high.MustSplice(high.MustVoices()[0], 1, 0, 0, sourceTone("G4", duration.Quarter, event.Marks{}), sourceTone("A4", duration.Quarter, event.Marks{}))
	s, vs := sourceScore(low, high)
	o := vl.ScorePairOptions{Voices: [2]vl.ScoreVoice{vs[0], vs[1]}, System: system.Traditional()}
	first := replaceOperationEvent(s, o.Voices[1], 1, sourceTone("F4", duration.Quarter, event.Marks{}))
	changedLow := first.MustPart(vs[0].Part).MustSplice(v, 2, 0, 1, sourceTone("F4", duration.Quarter, event.Marks{}))
	_, err := vl.CompareScoreFifths(s, first.MustReplace(vs[0].Part, changedLow), o, false)
	assert.ErrorIs(t, err, vl.ErrIncomparable)
}

func TestCompareScoreFifthsThreeDisjointGroups(t *testing.T) {
	t.Parallel()
	s, o := operationScore([]string{"C4", "D4", "E4", "F4"}, []string{"G5", "A4", "B4", "C5"})
	after := replaceOperationEvent(s, o.Voices[1], 1, sourceTone("A5", duration.Quarter, event.Marks{}))
	got, err := vl.CompareScoreFifths(s, after, o, true)
	require.NoError(t, err)
	require.Len(t, got.Appeared, 1)
	require.Len(t, got.Disappeared, 1)
	require.Len(t, got.Retained, 1)
	assertPosition(t, duration.Origin(), got.Appeared[0].Transition.From.Start)
	assertPosition(t, pos(1, 4), got.Disappeared[0].Transition.From.Start)
	assertPosition(t, pos(1, 2), got.Retained[0].Before.Transition.From.Start)
}

func TestFillValidatesEveryCandidateAndContext(t *testing.T) {
	t.Parallel()
	bad := note.MustFromASPN(spelling.MustParse("E+1/2"), 4, cents.Zero(), nil)
	req := fillRequest(t)
	req.Candidates = []note.Note{noteOf(t, "E4", nil), bad}
	got, err := vl.FillVoice(req)
	require.ErrorIs(t, err, system.ErrInadmissible)
	assert.Empty(t, got)
	assertChordError(t, err, system.ErrInadmissible, 2, 1)
	req = fillRequest(t)
	req.Candidates = nil
	req.Expected = chord.MustNew(bad)
	got, err = vl.FillVoice(req)
	require.Error(t, err)
	assert.Empty(t, got)
	assertChordError(t, err, system.ErrInadmissible, 1, 0)
	req = fillRequest(t)
	req.Candidates = nil
	req.Notes[0] = bad
	got, err = vl.FillVoice(req)
	require.Error(t, err)
	assert.Empty(t, got)
	assertChordError(t, err, system.ErrInadmissible, 0, 0)
}

func TestCompareScoreFifthsRestVersusGapAndUnselectedChanges(t *testing.T) {
	t.Parallel()
	s, o := operationScore([]string{"C4", "D4"}, []string{"G4", "A4"})
	restEvent := event.MustNew(event.RestContent(), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	p := s.MustPart(o.Voices[0].Part)
	withRest := s.MustReplace(o.Voices[0].Part, p.MustSplice(o.Voices[0].Voice, 1, 2, 0, restEvent))
	_, err := vl.CompareScoreFifths(s, withRest, o, false)
	assert.ErrorIs(t, err, vl.ErrIncomparable)
	p, extra := p.MustAddVoice()
	s = s.MustReplace(o.Voices[0].Part, p)
	after := s.MustReplace(o.Voices[0].Part, p.MustSplice(extra, 1, 0, 0, sourceTone("B4", duration.Quarter, event.Marks{})))
	diff, err := vl.CompareScoreFifths(s, after, o, false)
	require.NoError(t, err)
	assert.Len(t, diff.Retained, 1)
}

func TestResolutionReasonsAndSourcesAreIndependent(t *testing.T) {
	t.Parallel()
	s, o := operationScore([]string{"C4", "C4", "C4"}, []string{"E4", "E4", "E4"})
	rows, err := vl.CheckScoreResolutions(s, o)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.NotEmpty(t, rows[0].Check.Reasons)
	require.NotEmpty(t, rows[1].Check.Reasons)
	rows[0].Check.Reasons[0].Rule = "changed"
	assert.NotEqual(t, "changed", rows[1].Check.Reasons[0].Rule)
	rows[0].Transition.To[0].Sound.Parts[0].Place.Index = 99
	assert.NotEqual(t, 99, rows[1].Transition.From[0].Sound.Parts[0].Place.Index)
	fresh := vl.MustCheckScoreResolutions(s, o)
	assert.NotEqual(t, "changed", fresh[0].Check.Reasons[0].Rule)
	var wg sync.WaitGroup
	results := make([][]vl.ResolutionCheck, 4)
	for i := range results {
		wg.Go(func() { results[i] = vl.MustCheckScoreResolutions(s, o) })
	}
	wg.Wait()
	for _, r := range results {
		assert.Len(t, r, 2)
	}
}

func TestChainAndFillMeasurementErrorsAreNotFiltered(t *testing.T) {
	t.Parallel()
	req := vl.ChainRequest{Start: chord.MustNew(aspnNote(t, "C", math.MinInt)), First: []chord.Chord{chord.MustNew(aspnNote(t, "C", math.MaxInt))}, System: system.Traditional()}
	got, err := vl.FindThreeChordChains(req)
	require.ErrorIs(t, err, interval.ErrOutOfRange)
	assert.Empty(t, got)
	req = vl.ChainRequest{Start: chordOf(t, "C0", "C1"), First: []chord.Chord{chord.MustNew(aspnNote(t, "C", math.MaxInt/16), aspnNote(t, "C", math.MaxInt/16+1))}, Second: []chord.Chord{chordOf(t, "C0", "C1")}, System: system.Traditional(), Conditions: vl.ChainConditions{Parallels: vl.ParallelOptions{Perfect: vl.PerfectBoth}}}
	got, err = vl.FindThreeChordChains(req)
	require.ErrorIs(t, err, system.ErrOutOfRange)
	assert.Empty(t, got)
	fill := vl.FillRequest{Notes: []note.Note{aspnNote(t, "C", math.MinInt), {}}, Voice: 1, Expected: namesChord(t, "C"), Candidates: []note.Note{aspnNote(t, "C", math.MaxInt)}, System: system.Traditional()}
	solutions, err := vl.FillVoice(fill)
	require.Error(t, err)
	assert.Empty(t, solutions)
	assertChordError(t, err, interval.ErrOutOfRange, 2, 0)
}

func TestFillAndChainExactValuesSourcesAndConcurrentCalls(t *testing.T) {
	t.Parallel()
	src := &testSource{current: settings.Standard()}
	base := noteOf(t, "E4", src)
	p := base.MustPitch()
	shifted := note.MustFromPitch(p, cents.MustParse("12"), src)
	req := fillRequest(t)
	req.Candidates = []note.Note{base, shifted, base}
	src.reset(nil)
	got, err := vl.FillVoice(req)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Zero(t, src.count())
	assert.Equal(t, 0, got[0].CandidateIndex)
	assert.Equal(t, 1, got[1].CandidateIndex)
	assert.True(t, shifted.Equal(got[1].Note))
	assert.Same(t, src, got[0].Note.Source())
	chain := vl.ChainRequest{Start: chordOf(t, "C4"), First: []chord.Chord{chord.MustNew(base), chord.MustNew(shifted), chord.MustNew(base)}, Second: []chord.Chord{chordOf(t, "F4")}, System: system.Traditional()}
	paths, err := vl.FindThreeChordChains(chain)
	require.NoError(t, err)
	require.Len(t, paths, 2)
	assert.Zero(t, src.count())
	var wg sync.WaitGroup
	errs := make([]error, 8)
	counts := make([]int, 8)
	for i := range errs {
		wg.Go(func() { rows, e := vl.FindThreeChordChains(chain); errs[i] = e; counts[i] = len(rows) })
	}
	wg.Wait()
	for i, e := range errs {
		require.NoError(t, e)
		assert.Equal(t, 2, counts[i])
	}
	assert.Zero(t, src.count())
}

func TestFillDistanceBoundaryAndRemarks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		top   string
		count int
	}{
		{"P12 boundary", "G5", 1}, {"beyond P12", "A5", 0}, {"P9 remark only", "D5", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := vl.FillRequest{Notes: []note.Note{noteOf(t, "C4", nil), {}}, Voice: 1, Expected: namesChord(t, "C", tc.top[:1]), Candidates: notesOf(t, tc.top), System: system.Traditional(), Distances: vl.DistanceNorm{Rule: vl.DistanceOMTFirstSpecies}}
			got, err := vl.FillVoice(req)
			require.NoError(t, err)
			assert.Len(t, got, tc.count)
		})
	}
}

func TestChainsBothEdgesAndStartConditions(t *testing.T) {
	t.Parallel()
	req := vl.ChainRequest{Start: chordOf(t, "C4", "E4"), First: []chord.Chord{chordOf(t, "D4", "A4"), chordOf(t, "E4", "G4")}, Second: []chord.Chord{chordOf(t, "E4", "B4")}, System: system.Traditional(), Conditions: vl.ChainConditions{Parallels: vl.ParallelOptions{Perfect: vl.PerfectBoth}}}
	got, err := vl.FindThreeChordChains(req)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, 1, got[0].FirstIndex)
	req.Conditions = vl.ChainConditions{}
	got, err = vl.FindThreeChordChains(req)
	require.NoError(t, err)
	assert.Len(t, got, 2)
	req.Start = chordOf(t, "G4", "C4")
	req.Conditions.NoCrossings = true
	got, err = vl.FindThreeChordChains(req)
	require.NoError(t, err)
	assert.Empty(t, got)
	req.Conditions.NoCrossings = false
	got, err = vl.FindThreeChordChains(req)
	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestCompareScoreFifthsCentsFormsAndGrace(t *testing.T) {
	t.Parallel()
	s, o := operationScore([]string{"C4", "D4"}, []string{"G4", "A4"})
	tone := sourceTone("A4", duration.Quarter, event.Marks{})
	n := noteOf(t, "A4", nil)
	p := n.MustPitch()
	shift := note.MustFromPitch(p, cents.MustParse("1"), nil)
	for _, tc := range []struct {
		name string
		e    *event.Event
	}{
		{"cents are not a height replacement", tone.MustWithContent(event.MustNoteContent(shift))},
		{"duration representation", tone.MustWithDuration(event.MustValueDuration(fraction.MustNew(1, 4)))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			after := replaceOperationEvent(s, o.Voices[1], 1, tc.e)
			_, err := vl.CompareScoreFifths(s, after, o, false)
			assert.ErrorIs(t, err, vl.ErrIncomparable)
		})
	}
	grace := sourceTone("E4", duration.Eighth, event.Marks{Grace: true})
	part := s.MustPart(o.Voices[0].Part)
	part = part.MustSplice(o.Voices[0].Voice, 1, 0, 0, grace)
	before := s.MustReplace(o.Voices[0].Part, part)
	after := replaceOperationEvent(before, o.Voices[0], 0, sourceTone("F4", duration.Eighth, event.Marks{Grace: true}))
	o.Mode = track.PrincipalOnly
	_, err := vl.CompareScoreFifths(before, after, o, false)
	assert.ErrorIs(t, err, vl.ErrIncomparable)
}

func TestScoreOperationsRestAndRepeatedAttack(t *testing.T) {
	t.Parallel()
	restEvent := event.MustNew(event.RestContent(), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	low := sourceTrack(sourceTone("B3", duration.Quarter, event.Marks{}), restEvent, sourceTone("C4", duration.Quarter, event.Marks{}))
	high := sourceTrack(sourceTone("F4", duration.Quarter, event.Marks{}), sourceTone("E4", duration.Half, event.Marks{}))
	s, vs := sourceScore(low, high)
	o := vl.ScorePairOptions{Voices: [2]vl.ScoreVoice{vs[0], vs[1]}, System: system.Traditional()}
	checks, err := vl.CheckScoreResolutions(s, o)
	require.NoError(t, err)
	assert.Empty(t, checks)
	diff, err := vl.CompareScoreFifths(s, s, o, false)
	require.NoError(t, err)
	assert.Empty(t, diff.Retained)
	s, o = operationScore([]string{"C4", "C4"}, []string{"E4", "E4"})
	checks, err = vl.CheckScoreResolutions(s, o)
	require.NoError(t, err)
	require.Len(t, checks, 1)
	assert.NotEqual(t, checks[0].Transition.From[0].Sound.Parts[0].Place.Index, checks[0].Transition.To[0].Sound.Parts[0].Place.Index)
	want := tendency.MustBuiltin(tendency.AMIntervalResolution).MustCheckInterval(ivl(t, "M3"), tendency.Motions{First: ivl(t, "P1"), Second: ivl(t, "P1")})
	assert.Equal(t, want, checks[0].Check)
	found := false
	for _, r := range checks[0].Check.Reasons {
		if r.Rule == "resolution.not-required" {
			found = true
		}
	}
	assert.True(t, found)
}
