package voiceleading_test

import (
	"errors"
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pitch"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertRepairError(t *testing.T, r vl.ScoreNoteRepairRequest, cause error, index int, stage vl.ScoreRepairCandidateStage) error {
	t.Helper()
	got, err := vl.FindScoreNoteRepairs(r)
	require.ErrorIs(t, err, cause)
	assert.Equal(t, vl.ScoreNoteRepairs{}, got, "an error must erase the complete report")
	ce, ok := errors.AsType[*vl.ScoreRepairCandidateError](err)
	if index < 0 {
		assert.False(t, ok)
		if cause == vl.ErrRepairTarget || cause == vl.ErrRepairAddress {
			for _, sentinel := range allSentinels {
				assert.NotErrorIs(t, err, sentinel)
			}
			if cause == vl.ErrRepairTarget {
				assert.NotErrorIs(t, err, vl.ErrRepairAddress)
			} else {
				assert.NotErrorIs(t, err, vl.ErrRepairTarget)
			}
		}
	} else {
		require.True(t, ok)
		require.NotNil(t, ce)
		assert.Equal(t, index, ce.Candidate)
		assert.Equal(t, stage, ce.Stage)
		assert.NotNil(t, ce.Unwrap())
		assert.True(t, strings.HasPrefix(ce.Error(), "voiceleading: "))
	}
	// Check Must's error type and chain, including the new repair wrapper.
	var panicValue any
	func() { defer func() { panicValue = recover() }(); vl.MustFindScoreNoteRepairs(r) }()
	panicErr, valid := panicValue.(error)
	require.True(t, valid)
	require.ErrorIs(t, panicErr, cause)
	assert.Equal(t, err.Error(), panicErr.Error())
	if index >= 0 {
		candidate, ok := errors.AsType[*vl.ScoreRepairCandidateError](panicErr)
		require.True(t, ok)
		assert.Equal(t, index, candidate.Candidate)
		assert.Equal(t, stage, candidate.Stage)
	}
	return err
}

func TestScoreNoteRepairsInvalidInputPriority(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		edit  func(*vl.ScoreNoteRepairRequest)
		cause error
	}{
		{"nil score", func(r *vl.ScoreNoteRepairRequest) { r.Score = nil; r.Options.System = nil }, score.ErrUnset},
		{"unset score", func(r *vl.ScoreNoteRepairRequest) { r.Score = &score.Score{} }, score.ErrUnset},
		{"nil system before count", func(r *vl.ScoreNoteRepairRequest) { r.Options.System = nil; r.Options.Voices = nil }, vl.ErrNoSystem},
		{"unset system", func(r *vl.ScoreNoteRepairRequest) { r.Options.System = &system.System{} }, system.ErrInvalid},
		{"nil voices before mode", func(r *vl.ScoreNoteRepairRequest) { r.Options.Voices = nil; r.Options.Mode = 255 }, vl.ErrPartCount},
		{"one voice", func(r *vl.ScoreNoteRepairRequest) { r.Options.Voices = r.Options.Voices[:1] }, vl.ErrPartCount},
		{"mode before checks", func(r *vl.ScoreNoteRepairRequest) { r.Options.Mode = 255; r.Options.Checks = nil }, track.ErrInvalidArgument},
		{"nil checks before duplicate", func(r *vl.ScoreNoteRepairRequest) { r.Options.Checks = nil; r.Options.Voices[1] = r.Options.Voices[0] }, vl.ErrOption},
		{"empty checks", func(r *vl.ScoreNoteRepairRequest) { r.Options.Checks = []vl.ScoreFindingKind{} }, vl.ErrOption},
		{"unset check", func(r *vl.ScoreNoteRepairRequest) {
			r.Options.Checks = []vl.ScoreFindingKind{vl.FindingFifths, vl.FindingUnset}
		}, vl.ErrOption},
		{"unknown check", func(r *vl.ScoreNoteRepairRequest) { r.Options.Checks = []vl.ScoreFindingKind{255} }, vl.ErrOption},
		{"duplicate voice", func(r *vl.ScoreNoteRepairRequest) { r.Options.Voices[1] = r.Options.Voices[0] }, vl.ErrPart},
		{"zero part", func(r *vl.ScoreNoteRepairRequest) { r.Options.Voices[0].Part = score.PartID{} }, score.ErrPart},
		{"zero voice", func(r *vl.ScoreNoteRepairRequest) { r.Options.Voices[0].Voice = track.VoiceID{} }, track.ErrVoice},
		{"foreign keys", func(r *vl.ScoreNoteRepairRequest) {
			_, _, v := findingScores([][]string{{"C4"}, {"G4"}}, -1, 0, "")
			r.Options.Voices[1] = v[1]
		}, score.ErrPart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := repairBase(t)
			r.Target = vl.ScoreFindingPlace{}
			r.Edit = vl.ScoreNoteAddress{}
			r.Candidates = []pitch.Pitch{{}}
			tc.edit(&r)
			require.Error(t, assertRepairError(t, r, tc.cause, -1, 0))
		})
	}
}

func TestScoreNoteRepairsExactTargetAndAddress(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		edit  func(*vl.ScoreNoteRepairRequest)
		cause error
	}{
		{"zero target before address", func(r *vl.ScoreNoteRepairRequest) { r.Target = vl.ScoreFindingPlace{}; r.Edit = vl.ScoreNoteAddress{} }, vl.ErrRepairTarget},
		{"unset start", func(r *vl.ScoreNoteRepairRequest) { r.Target.Start = duration.Position{} }, vl.ErrRepairTarget},
		{"unset end", func(r *vl.ScoreNoteRepairRequest) { r.Target.End = duration.Position{} }, vl.ErrRepairTarget},
		{"wrong pair", func(r *vl.ScoreNoteRepairRequest) { r.Target.Pair = vl.Pair{First: 1, Second: 0} }, vl.ErrRepairTarget},
		{"wrong direction", func(r *vl.ScoreNoteRepairRequest) { r.Target.Direction = vl.UpperBelowPreviousLower }, vl.ErrRepairTarget},
		{"wrong time", func(r *vl.ScoreNoteRepairRequest) { r.Target.Start = pos(1, 8) }, vl.ErrRepairTarget},
		{"wrong kind", func(r *vl.ScoreNoteRepairRequest) { r.Target.Kind = vl.FindingCrossing }, vl.ErrRepairTarget},
		{"unselected kind", func(r *vl.ScoreNoteRepairRequest) { r.Options.Checks = []vl.ScoreFindingKind{vl.FindingOctaves} }, vl.ErrRepairTarget},
		{"zero address", func(r *vl.ScoreNoteRepairRequest) { r.Edit = vl.ScoreNoteAddress{} }, vl.ErrRepairAddress},
		{"foreign address", func(r *vl.ScoreNoteRepairRequest) {
			_, _, v := findingScores([][]string{{"C4"}, {"G4"}}, -1, 0, "")
			r.Edit.Part = v[1].Part
			r.Edit.Occurrence.Place.Voice = v[1].Voice
		}, vl.ErrRepairAddress},
		{"wrong voice", func(r *vl.ScoreNoteRepairRequest) { r.Edit.Occurrence.Place.Voice = r.Options.Voices[0].Voice }, vl.ErrRepairAddress},
		{"wrong bar", func(r *vl.ScoreNoteRepairRequest) { r.Edit.Occurrence.Place.Bar = 2 }, vl.ErrRepairAddress},
		{"negative index", func(r *vl.ScoreNoteRepairRequest) { r.Edit.Occurrence.Place.Index = -1 }, vl.ErrRepairAddress},
		{"missing index", func(r *vl.ScoreNoteRepairRequest) { r.Edit.Occurrence.Place.Index = 100 }, vl.ErrRepairAddress},
		{"note slot", func(r *vl.ScoreNoteRepairRequest) { r.Edit.Occurrence.NoteIndex = 1 }, vl.ErrRepairAddress},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := repairBase(t)
			tc.edit(&r)
			require.Error(t, assertRepairError(t, r, tc.cause, -1, 0))
		})
	}
	for _, index := range []int{2, 3} {
		r := repairRequest(t, [][]string{{"C4", "D4", "E4", "F4"}, {"G4", "A4", "-", "A4"}}, vl.FindingFifths, 1, index)
		require.Error(t, assertRepairError(t, r, vl.ErrRepairAddress, -1, 0))
	}
	r := repairBase(t)
	// Keep the fresh score's keys: the absence of a target, not key failure,
	// must be observed for valid all-rest voices.
	var voices []vl.ScoreVoice
	r.Score, voices = sourceScore(sourceTrack(findingTone("-", duration.Quarter, event.Marks{})), sourceTrack(findingTone("-", duration.Quarter, event.Marks{})))
	r.Options.Voices = voices
	require.Error(t, assertRepairError(t, r, vl.ErrRepairTarget, -1, 0))
}

func TestScoreNoteRepairsCandidatesAndSourcePriority(t *testing.T) {
	t.Parallel()
	withoutOctave := nameOf(t, "C")
	_, err := withoutOctave.Pitch()
	require.ErrorIs(t, err, note.ErrNoOctave)
	for _, tc := range []struct {
		name       string
		candidates func(*testing.T) []pitch.Pitch
		index      int
		cause      error
	}{
		{"unset after solution", func(t *testing.T) []pitch.Pitch { return []pitch.Pitch{writtenPitch(t, "B4"), {}} }, 1, pitch.ErrInvalid},
		{"inadmissible after solution", func(t *testing.T) []pitch.Pitch {
			return []pitch.Pitch{writtenPitch(t, "B4"), pitch.MustFromASPN(spelling.MustParse("C+1/2"), 4)}
		}, 1, system.ErrInadmissible},
		{"unset first", func(t *testing.T) []pitch.Pitch { return []pitch.Pitch{{}, writtenPitch(t, "B4")} }, 0, pitch.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := repairBase(t)
			r.Candidates = tc.candidates(t)
			require.Error(t, assertRepairError(t, r, tc.cause, tc.index, vl.RepairCandidateInput))
		})
	}
	for _, current := range []*settings.Settings{nil, {}, settings19(t)} {
		src := &testSource{current: settings.Standard()}
		r := repairBase(t, "B4")
		n := noteOf(t, "A4", src)
		r.Score = replaceOperationEvent(r.Score, r.Options.Voices[1], 1, event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{}))
		src.reset(current)
		if current == nil || !current.IsValid() {
			probe := n
			cause := probe.ReplaceWithPitch(r.Candidates[0])
			require.Error(t, cause)
			require.Error(t, assertRepairError(t, r, note.ErrUnsetSettings, 0, vl.RepairCandidateTrial))
			// The input pass must finish before even the first failing trial.
			r.Candidates = append(r.Candidates, pitch.Pitch{})
			src.reset(current)
			require.Error(t, assertRepairError(t, r, pitch.ErrInvalid, 1, vl.RepairCandidateInput))
			assert.Zero(t, src.count())
			// Original and duplicate original candidates create no trial or Source read.
			r.Candidates = []pitch.Pitch{writtenPitch(t, "A4"), writtenPitch(t, "A4")}
			src.reset(current)
			got, e := vl.FindScoreNoteRepairs(r)
			require.NoError(t, e)
			assert.Zero(t, src.count())
			assert.Equal(t, vl.RepairUnchanged, got.Candidates[0].Status)
		} else {
			// A different, valid source system is not an equality constraint.
			got, e := vl.FindScoreNoteRepairs(r)
			require.NoError(t, e)
			assert.Len(t, got.Solutions, 1)
			assert.True(t, settings.SameSource(src, got.Solutions[0].Diff.Change.After.Sound.Note.Source()))
		}
	}
	// Admissibility in the explicit system does not bypass the Note's own
	// current source. A late trial error also erases the earlier solution.
	r := repairBase(t, "B4")
	r.Options.System = system.QuarterTones24()
	r.Candidates = append(r.Candidates, pitch.MustFromASPN(spelling.MustParse("B+1/2"), 4))
	require.Error(t, assertRepairError(t, r, note.ErrInadmissible, 1, vl.RepairCandidateTrial))
}

func repairExtreme(t *testing.T, upper string, candidates ...pitch.Pitch) vl.ScoreNoteRepairRequest {
	t.Helper()
	e := func(n note.Note) *event.Event {
		return event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	}
	s, v := sourceScore(sourceTrack(e(aspnNote(t, "C", 0))), sourceTrack(e(aspnNote(t, upper, -1))))
	o := findingOptions(v)
	o.Checks = []vl.ScoreFindingKind{vl.FindingCrossing}
	return vl.ScoreNoteRepairRequest{Score: s, Options: o, Target: findingPlace(vl.FindingCrossing, 0, 1, 0, 1, vl.OverlapNone), Edit: vl.ScoreNoteAddress{Part: v[0].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: v[0].Voice, Bar: 1}}}, Candidates: candidates}
}

func TestScoreNoteRepairsIntegerBoundaries(t *testing.T) {
	t.Parallel()
	q := math.MaxInt / 12
	p := func(name string, octave int) pitch.Pitch { return pitch.MustFromASPN(spelling.MustParse(name), octave) }
	// Derive expectations in exact integers, never negate MinInt in an int.
	m := big.NewInt(math.MaxInt)
	base := new(big.Int).Mul(big.NewInt(int64(-q-1)), big.NewInt(12))
	assert.Equal(t, "-9223372036854775808", new(big.Int).Add(new(big.Int).Set(base), big.NewInt(4)).String())
	assert.Equal(t, new(big.Int).Neg(m).String(), new(big.Int).Add(new(big.Int).Set(base), big.NewInt(5)).String())
	r := repairExtreme(t, "B", p("E", -q-1), p("F", -q-1))
	got, err := vl.FindScoreNoteRepairs(r)
	require.NoError(t, err)
	assert.Equal(t, []int{1, 0}, repairIndices(got.Solutions))
	assert.Equal(t, system.Step(math.MinInt), got.Candidates[0].Trial.Shift)
	assert.Equal(t, system.Step(-math.MaxInt), got.Candidates[1].Trial.Shift)
	assertRepairTrials(t, r, got)
	r = repairExtreme(t, "B", p("F", -q-1), p("D", -q-1))
	require.Error(t, assertRepairError(t, r, system.ErrOutOfRange, 1, vl.RepairCandidateShift))
	// Even an earlier unrepresentable shift is subordinate to the complete
	// input-validation pass.
	r = repairExtreme(t, "B", p("D", -q-1), pitch.Pitch{})
	require.Error(t, assertRepairError(t, r, pitch.ErrInvalid, 1, vl.RepairCandidateInput))
	r = repairExtreme(t, "B-1", p("E", -1), p("G", q))
	assert.Equal(t, m.String(), new(big.Int).Add(new(big.Int).Mul(big.NewInt(int64(q)), big.NewInt(12)), big.NewInt(7)).String())
	// VL-A4's Chromatic is System.Distance. Its M+2 result cannot fit;
	// preserve the system cause without prescribing an extra interval wrapper.
	err = assertRepairError(t, r, system.ErrOutOfRange, 1, vl.RepairCandidateTrial)
	measurement, ok := errors.AsType[*vl.MeasurementError](err)
	require.True(t, ok)
	assert.Equal(t, vl.Pair{First: 0, Second: 1}, measurement.Pair)
	assertPosition(t, duration.Origin(), measurement.At)
}

func TestScoreNoteRepairsOriginalAnalysisContext(t *testing.T) {
	t.Parallel()
	r := repairBase(t)
	r.Options.Voices[1].Part = score.PartID{}
	err := assertRepairError(t, r, score.ErrPart, -1, 0)
	part, ok := errors.AsType[*vl.PartError](err)
	require.True(t, ok)
	assert.Equal(t, 1, part.Part)
	assert.Equal(t, -1, part.Element)
	e := func(n note.Note) *event.Event {
		return event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	}
	b, v := sourceScore(sourceTrack(e(aspnNote(t, "C", math.MinInt))), sourceTrack(findingTone("-", duration.Quarter, event.Marks{})), sourceTrack(e(aspnNote(t, "C", math.MaxInt))))
	r.Score = b
	r.Options = findingOptions(v)
	r.Options.Checks = []vl.ScoreFindingKind{vl.FindingOverlap}
	r.Target = vl.ScoreFindingPlace{}
	r.Edit = vl.ScoreNoteAddress{}
	r.Candidates = []pitch.Pitch{{}}
	err = assertRepairError(t, r, interval.ErrOutOfRange, -1, 0)
	measurement, ok := errors.AsType[*vl.MeasurementError](err)
	require.True(t, ok)
	assert.Equal(t, vl.Pair{First: 0, Second: 2}, measurement.Pair)
	assertPosition(t, duration.Origin(), measurement.At)
}

func TestScoreNoteRepairsDependencyFailureAndErrorMethods(t *testing.T) {
	t.Parallel()
	for _, count := range []int{1, 2} {
		r := repairBase(t)
		ns := make([]note.Note, count)
		for i := range ns {
			ns[i] = noteOf(t, "A4", nil)
		}
		e := event.MustNew(event.MustChordContent(chord.MustNew(ns...)), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
		r.Score = replaceOperationEvent(r.Score, r.Options.Voices[1], 1, e)
		require.Error(t, assertRepairError(t, r, voice.ErrChord, -1, 0))
	}
	for _, e := range []*vl.ScoreRepairCandidateError{nil, {}, {Candidate: 7, Stage: vl.RepairCandidateTrial, Err: note.ErrNoSource}} {
		assert.True(t, strings.HasPrefix(e.Error(), "voiceleading: "))
		if e == nil {
			assert.NoError(t, e.Unwrap())
		} else {
			assert.Equal(t, e.Err, e.Unwrap())
		}
	}
	assert.NotNil(t, vl.ErrRepairTarget)
	assert.NotNil(t, vl.ErrRepairAddress)
	assert.NotEqual(t, vl.ErrRepairTarget, vl.ErrRepairAddress)
	// Candidate error chains preserve arbitrary nested context.
	nested := &vl.PartError{Part: 1, Element: 2, Err: note.ErrNoSource}
	err := &vl.ScoreRepairCandidateError{Candidate: 3, Stage: vl.RepairCandidateTrial, Err: nested}
	assert.ErrorIs(t, err, note.ErrNoSource)
	got, ok := errors.AsType[*vl.PartError](err)
	require.True(t, ok)
	assert.Same(t, nested, got)
}
