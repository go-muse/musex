package voiceleading_test

import (
	"errors"
	"math"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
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
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompareScoreFindingsInvalidInputsAndPriority(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		edit  func(*score.Score, *vl.ScoreFindingOptions) (*score.Score, *score.Score)
		cause error
		part  int
	}{
		{"nil before wins options", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.System = nil
			o.Voices = nil
			return nil, s
		}, score.ErrUnset, -1},
		{"unset before", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) { return &score.Score{}, s }, score.ErrUnset, -1},
		{"nil after wins system", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.System = nil
			return s, nil
		}, score.ErrUnset, -1},
		{"unset after", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) { return s, &score.Score{} }, score.ErrUnset, -1},
		{"system wins count", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.System = nil
			o.Voices = nil
			return s, s
		}, vl.ErrNoSystem, -1},
		{"unset system wins count", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.System = &system.System{}
			o.Voices = nil
			return s, s
		}, system.ErrInvalid, -1},
		{"nil voices wins mode", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Voices = nil
			o.Mode = 255
			return s, s
		}, vl.ErrPartCount, -1},
		{"one voice wins checks", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Voices = o.Voices[:1]
			o.Checks = nil
			return s, s
		}, vl.ErrPartCount, -1},
		{"mode wins checks", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Mode = 255
			o.Checks = nil
			return s, s
		}, track.ErrInvalidArgument, 0},
		{"nil checks wins duplicate", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Checks = nil
			o.Voices[1] = o.Voices[0]
			return s, s
		}, vl.ErrOption, -1},
		{"empty checks", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Checks = []vl.ScoreFindingKind{}
			return s, s
		}, vl.ErrOption, -1},
		{"unset check", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Checks = []vl.ScoreFindingKind{vl.FindingFifths, vl.FindingUnset}
			return s, s
		}, vl.ErrOption, -1},
		{"unknown check", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Checks = []vl.ScoreFindingKind{vl.FindingCrossing, 255}
			return s, s
		}, vl.ErrOption, -1},
		{"duplicate", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Voices[1] = o.Voices[0]
			return s, s
		}, vl.ErrPart, 1},
		{"zero part", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Voices[1] = vl.ScoreVoice{}
			return s, s
		}, score.ErrPart, 1},
		{"zero voice", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Voices[1].Voice = track.VoiceID{}
			return s, s
		}, track.ErrVoice, 1},
		{"foreign part", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			_, _, v := findingScores([][]string{{"C4"}, {"G4"}}, -1, 0, "")
			o.Voices[1] = v[1]
			return s, s
		}, score.ErrPart, 1},
		{"foreign voice", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			o.Voices[1].Voice = o.Voices[0].Voice
			return s, s
		}, track.ErrVoice, 1},
		{"keys do not rematch", func(s *score.Score, o *vl.ScoreFindingOptions) (*score.Score, *score.Score) {
			other, _, _ := findingScores([][]string{{"C4"}, {"G4"}}, -1, 0, "")
			return s, other
		}, score.ErrPart, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b, _, voices := findingScores([][]string{{"C4"}, {"G4"}}, -1, 0, "")
			o := findingOptions(voices)
			b, a := tc.edit(b, &o)
			got, err := vl.CompareScoreFindings(b, a, o)
			require.ErrorIs(t, err, tc.cause)
			assert.Equal(t, vl.ScoreFindingsDiff{}, got)
			if tc.cause == score.ErrUnset || tc.cause == system.ErrInvalid {
				assert.ErrorIs(t, err, vl.ErrUnset)
			}
			if tc.part >= 0 {
				pe, ok := errors.AsType[*vl.PartError](err)
				require.True(t, ok)
				require.NotNil(t, pe)
				assert.Equal(t, tc.part, pe.Part)
				assert.Equal(t, -1, pe.Element)
			}
			assertMustPanics(t, err, func() { vl.MustCompareScoreFindings(b, a, o) })
		})
	}
}

func TestCompareScoreFindingsStrictRecording(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit func(*score.Score, []vl.ScoreVoice) *score.Score
	}{
		{"two voices", func(s *score.Score, v []vl.ScoreVoice) *score.Score {
			s = replaceOperationEvent(s, v[0], 0, sourceTone("B3", duration.Quarter, event.Marks{}))
			return replaceOperationEvent(s, v[1], 1, sourceTone("B4", duration.Quarter, event.Marks{}))
		}},
		{"two repeated attacks NR-C14", func(s *score.Score, v []vl.ScoreVoice) *score.Score {
			s = replaceOperationEvent(s, v[0], 0, sourceTone("E4", duration.Quarter, event.Marks{}))
			return replaceOperationEvent(s, v[0], 1, sourceTone("E4", duration.Quarter, event.Marks{}))
		}},
		{"duration value", func(s *score.Score, v []vl.ScoreVoice) *score.Score {
			return replaceOperationEvent(s, v[0], 0, sourceTone("C4", duration.Eighth, event.Marks{}))
		}},
		{"duration form despite equal length", func(s *score.Score, v []vl.ScoreVoice) *score.Score {
			return replaceOperationEvent(s, v[0], 0, event.MustNew(event.MustNoteContent(note.MustParsePitch(settings.Standard(), "C4")), event.MustValueDuration(fraction.MustNew(1, 4)), event.Marks{}))
		}},
		{"fermata", func(s *score.Score, v []vl.ScoreVoice) *score.Score {
			return replaceOperationEvent(s, v[0], 0, sourceTone("C4", duration.Quarter, event.Marks{Fermata: true}))
		}},
		{"insert attack", func(s *score.Score, v []vl.ScoreVoice) *score.Score {
			p := s.MustPart(v[0].Part)
			return s.MustReplace(v[0].Part, p.MustSplice(v[0].Voice, 1, 0, 0, sourceTone("C4", duration.Quarter, event.Marks{})))
		}},
		{"remove attack", func(s *score.Score, v []vl.ScoreVoice) *score.Score {
			p := s.MustPart(v[0].Part)
			return s.MustReplace(v[0].Part, p.MustSplice(v[0].Voice, 1, 0, 1))
		}},
		{"only cents", func(s *score.Score, v []vl.ScoreVoice) *score.Score {
			n, err := note.FromPitch(pitch.MustFromASPN(spelling.MustParse("C"), 4), cents.MustFromInt(3), settings.Standard())
			if err != nil {
				panic(err)
			}
			return replaceOperationEvent(s, v[0], 0, event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{}))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b, _, voices := findingScores([][]string{{"C4", "C4"}, {"G4", "A4"}}, -1, 0, "")
			a := tc.edit(b, voices)
			o := findingOptions(voices)
			got, err := vl.CompareScoreFindings(b, a, o)
			require.ErrorIs(t, err, vl.ErrIncomparable)
			assert.Equal(t, vl.ScoreFindingsDiff{}, got)
		})
	}
	// A rest and a notated gap have identical silence but different records.
	p := sourceTrack(sourceTone("C4", duration.Quarter, event.Marks{}))
	v := p.MustVoices()[0]
	p = p.MustSplice(v, 2, 0, 0, findingTone("-", duration.Quarter, event.Marks{}))
	b, voices := sourceScore(p, sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{})))
	a := b.MustReplace(voices[0].Part, p.MustSplice(v, 2, 0, 1))
	got, err := vl.CompareScoreFindings(b, a, findingOptions(voices))
	require.ErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
	// Removing a tie changes one sound into two attacks, with no pitch change.
	b, _, voices = findingTieScores("")
	p = b.MustPart(voices[0].Part)
	p = p.MustSplice(voices[0].Voice, 1, 0, 1, sourceTone("C4", duration.Quarter, event.Marks{}))
	a = b.MustReplace(voices[0].Part, p)
	got, err = vl.CompareScoreFindings(b, a, findingOptions(voices))
	require.ErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
}

func TestCompareScoreFindingsGraceAndIgnoredRecords(t *testing.T) {
	t.Parallel()
	grace := sourceTone("D4", duration.Eighth, event.Marks{Grace: true})
	b, voices := sourceScore(sourceTrack(grace, sourceTone("C4", duration.Quarter, event.Marks{}), sourceTone("D4", duration.Quarter, event.Marks{})), sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{}), sourceTone("A4", duration.Quarter, event.Marks{})))
	o := findingOptions(voices)
	o.Mode = track.PrincipalOnly
	for _, marks := range []event.Marks{{Grace: true}, {Grace: true, Fermata: true}} {
		a := replaceOperationEvent(b, voices[0], 0, sourceTone("E4", duration.Eighth, marks))
		got, err := vl.CompareScoreFindings(b, a, o)
		require.ErrorIs(t, err, vl.ErrIncomparable)
		assert.Equal(t, vl.ScoreFindingsDiff{}, got)
	}
	a := replaceOperationEvent(b, voices[0], 1, sourceTone("E4", duration.Quarter, event.Marks{}))
	got, err := vl.CompareScoreFindings(b, a, o)
	require.NoError(t, err)
	require.NotNil(t, got.Change)
	assert.Equal(t, 1, got.Change.Before.Sound.Parts[0].Place.Index)
	assertFindingPartition(t, b, a, o, got)
	o.Mode = track.Exact
	got, err = vl.CompareScoreFindings(b, a, o)
	require.ErrorIs(t, err, voice.ErrGrace)
	assert.NotErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
	b, _, voices = findingScores([][]string{{"C4", "D4"}, {"G4", "A4"}, {"C5", "D5"}}, -1, 0, "")
	a = replaceOperationEvent(b, voices[2], 0, sourceTone("E5", duration.Quarter, event.Marks{}))
	a = a.MustWithMap(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(77))))
	o = findingOptions(voices[:2])
	got, err = vl.CompareScoreFindings(b, a, o)
	require.NoError(t, err)
	assert.Nil(t, got.Change)
	assert.Empty(t, got.Appeared)
	assert.Empty(t, got.Disappeared)
	require.Len(t, got.Retained, 1)
	assertFindingPartition(t, b, a, o, got)
	// Enharmonic spelling remains a pitch replacement, despite equal sound.
	b, a, voices = findingEnharmonicScores(t)
	o = findingOptions(voices)
	o.Checks = []vl.ScoreFindingKind{vl.FindingFifths}
	got = vl.MustCompareScoreFindings(b, a, o)
	require.NotNil(t, got.Change)
	require.Len(t, got.Disappeared, 1)
	assert.Empty(t, got.Appeared)
	assert.Empty(t, got.Retained)
	// A reconstructed equal event and a different settings source are not edits.
	n := noteOf(t, "C#4", nil)
	a = replaceOperationEvent(b, voices[0], 0, event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{}))
	got = vl.MustCompareScoreFindings(b, a, o)
	assert.Nil(t, got.Change)
	require.Len(t, got.Retained, 1)
}

func TestCompareScoreFindingsTailAndSharedTrack(t *testing.T) {
	t.Parallel()
	b, a, voices := findingScores([][]string{{"C4", "D4", "E4"}, {"G4"}}, 0, 2, "F4")
	o := findingOptions(voices)
	got, err := vl.CompareScoreFindings(b, a, o)
	require.NoError(t, err)
	require.NotNil(t, got.Change)
	assertPosition(t, pos(1, 2), got.Change.Before.Sound.Time.Start)
	assert.Empty(t, got.Appeared)
	assert.Empty(t, got.Disappeared)
	assert.Empty(t, got.Retained)
	a = replaceOperationEvent(a, voices[0], 0, sourceTone("B3", duration.Quarter, event.Marks{}))
	got, err = vl.CompareScoreFindings(b, a, o)
	require.ErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
	p := sourceTrack(sourceTone("C4", duration.Quarter, event.Marks{}), sourceTone("D4", duration.Quarter, event.Marks{}))
	b, voices = sourceScore(p, p)
	o = findingOptions(voices)
	o.Unisons = true
	got = vl.MustCompareScoreFindings(b, b, o)
	assert.Nil(t, got.Change)
	require.Len(t, got.Retained, 2)
	assertFindingPlaces(t, []vl.ScoreFindingPlace{
		findingPlace(vl.FindingOctaves, 0, 1, 0, 1, vl.OverlapNone),
		findingPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.LowerAbovePreviousUpper),
	}, retainedFindingPlaces(got.Retained))
	assertFindingPartition(t, b, b, o, got)
	assert.True(t, got.Retained[0].Before.Transition.From[0].Part != got.Retained[0].Before.Transition.From[1].Part)
	a = replaceOperationEvent(b, voices[0], 0, sourceTone("E4", duration.Quarter, event.Marks{}))
	a = replaceOperationEvent(a, voices[1], 0, sourceTone("E4", duration.Quarter, event.Marks{}))
	got, err = vl.CompareScoreFindings(b, a, o)
	require.ErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
}

func TestCompareScoreFindingsDependencyFailures(t *testing.T) {
	t.Parallel()
	n := note.MustParsePitch(settings.Standard(), "C4")
	chordEvent := event.MustNew(event.MustChordContent(chord.MustNew(n, n)), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	oneNote := event.MustNew(event.MustChordContent(chord.MustNew(n)), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{}).MustWithNoteLengths(duration.MustNew(1, 8))
	for _, e := range []*event.Event{chordEvent, oneNote} {
		b, voices := sourceScore(sourceTrack(e), sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{})))
		got, err := vl.CompareScoreFindings(b, b, findingOptions(voices))
		require.ErrorIs(t, err, voice.ErrChord)
		assert.NotErrorIs(t, err, vl.ErrIncomparable)
		assert.Equal(t, vl.ScoreFindingsDiff{}, got)
	}
	// ExtractSoundLine accepts numeric ties, but rejects an intermediate fermata.
	b, _, voices := findingTieScores("")
	p := b.MustPart(voices[0].Part)
	numeric := event.MustNew(event.MustNoteContent(n), event.MustValueDuration(fraction.MustNew(1, 4)), event.Marks{Ties: []int{0}, Fermata: true})
	a := b.MustReplace(voices[0].Part, p.MustSplice(voices[0].Voice, 1, 0, 1, numeric))
	got, err := vl.CompareScoreFindings(b, a, findingOptions(voices))
	require.ErrorIs(t, err, voice.ErrFermataInTie)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
	// Non-neighbor pair (0,2) must still be measured with overlap-only Checks.
	extreme := func(octave int) *event.Event {
		n, err := note.FromPitch(pitch.MustFromASPN(spelling.MustParse("C"), octave), cents.Zero(), nil)
		require.NoError(t, err)
		return event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	}
	b, voices = sourceScore(sourceTrack(extreme(math.MinInt)), sourceTrack(findingTone("-", duration.Quarter, event.Marks{})), sourceTrack(extreme(math.MaxInt)))
	o := findingOptions(voices)
	o.Checks = []vl.ScoreFindingKind{vl.FindingOverlap}
	got, err = vl.CompareScoreFindings(b, b, o)
	require.ErrorIs(t, err, interval.ErrOutOfRange)
	assert.NotErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
	me, ok := errors.AsType[*vl.MeasurementError](err)
	require.True(t, ok)
	require.NotNil(t, me)
	assert.Equal(t, vl.Pair{First: 0, Second: 2}, me.Pair)
	assertPosition(t, duration.Origin(), me.At)
}

func TestCompareScoreFindingsSpellingAndVersionPriority(t *testing.T) {
	t.Parallel()
	eventOf := func(n note.Note) *event.Event {
		return event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	}
	half := eventOf(aspnNote(t, "C+1/2", 4))
	b, voices := sourceScore(sourceTrack(half), sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{})))
	noOctave := eventOf(nameOf(t, "C"))
	a := replaceOperationEvent(b, voices[0], 0, noOctave)
	got, err := vl.CompareScoreFindings(b, a, findingOptions(voices))
	require.ErrorIs(t, err, system.ErrInadmissible)
	assert.NotErrorIs(t, err, voice.ErrNoOctave)
	assert.NotErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
	pe, ok := errors.AsType[*vl.PartError](err)
	require.True(t, ok)
	assert.Equal(t, 0, pe.Part)
	assert.Equal(t, 0, pe.Element)
	// The valid before must be analyzed before extraction fails in after.
	b, _, voices = findingScores([][]string{{"C4"}, {"G4"}}, -1, 0, "")
	a = replaceOperationEvent(b, voices[0], 0, noOctave)
	got, err = vl.CompareScoreFindings(b, a, findingOptions(voices))
	require.ErrorIs(t, err, voice.ErrNoOctave)
	assert.NotErrorIs(t, err, vl.ErrIncomparable)
	assert.Equal(t, vl.ScoreFindingsDiff{}, got)
}
