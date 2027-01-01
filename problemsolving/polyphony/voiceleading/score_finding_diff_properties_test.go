package voiceleading_test

import (
	"slices"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompareScoreFindingsPairGridAndNeighbors(t *testing.T) {
	t.Parallel()
	p := sourceTrack(sourceTone("G4", duration.Half, event.Marks{}), sourceTone("A4", duration.Quarter, event.Marks{}))
	q := sourceTrack(sourceTone("F4", duration.Half, event.Marks{}), sourceTone("F4", duration.Quarter, event.Marks{}))
	r := sourceTrack(sourceTone("C5", duration.Quarter, event.Marks{}), sourceTone("D5", duration.Quarter, event.Marks{}), sourceTone("E5", duration.Quarter, event.Marks{}))
	b, voices := sourceScore(p, q, r)
	o := findingOptions(voices)
	o.Checks = []vl.ScoreFindingKind{vl.FindingCrossing}
	got := vl.MustCompareScoreFindings(b, b, o)
	var selected []vl.ScoreFindingPlace
	for _, row := range got.Retained {
		if row.Before.Place.Pair == pair {
			selected = append(selected, row.Before.Place)
		}
	}
	assert.Equal(t, []vl.ScoreFindingPlace{findingPlace(vl.FindingCrossing, 0, 1, 0, 2, vl.OverlapNone), findingPlace(vl.FindingCrossing, 0, 1, 2, 3, vl.OverlapNone)}, selected)
	assertFindingPartition(t, b, b, o, got)
	// Removing the middle selected voice makes former (0,2) neighbors.
	b, a, voices := findingScores([][]string{{"C4", "E4"}, {"E4", "F4"}, {"G4", "C5"}}, 0, 1, "A4")
	o = findingOptions(voices)
	o.Checks = []vl.ScoreFindingKind{vl.FindingOverlap}
	got = vl.MustCompareScoreFindings(b, a, o)
	for _, row := range got.Appeared {
		assert.Equal(t, row.Place.Pair.First+1, row.Place.Pair.Second)
	}
	o.Voices = []vl.ScoreVoice{voices[0], voices[2]}
	got = vl.MustCompareScoreFindings(b, a, o)
	require.Len(t, got.Appeared, 1)
	assert.Equal(t, findingPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.LowerAbovePreviousUpper), got.Appeared[0].Place)
	assertFindingPartition(t, b, a, o, got)
}

func TestCompareScoreFindingsChronologicalOrderingAndIdentity(t *testing.T) {
	t.Parallel()
	// Pair (0,1) supplies fifths, (0,2) octaves and (1,2) fourths.
	// Reversing the nominal order also supplies crossings without changing pitch.
	for _, lines := range [][][]string{
		{{"C3", "D3", "E3"}, {"G3", "A3", "B3"}, {"C4", "D4", "E4"}},
		{{"C4", "A4"}, {"G4", "B3"}},
		{{"C5", "A5", "B5"}, {"G4", "B3", "C4"}, {"C4", "A4", "B4"}},
	} {
		b, _, voices := findingScores(lines, -1, 0, "")
		o := findingOptions(voices)
		got, err := vl.CompareScoreFindings(b, b, o)
		require.NoError(t, err)
		assert.Nil(t, got.Change)
		assert.Empty(t, got.Appeared)
		assert.Empty(t, got.Disappeared)
		assertFindingPartition(t, b, b, o, got)
		o.Checks = []vl.ScoreFindingKind{vl.FindingOverlap, vl.FindingOctaves, vl.FindingCrossing, vl.FindingFifths, vl.FindingFifths}
		repeated := vl.MustCompareScoreFindings(b, b, o)
		assertFindingPlaces(t, retainedFindingPlaces(got.Retained), retainedFindingPlaces(repeated.Retained))
		assertFindingPartition(t, b, b, o, repeated)
	}
	// A place is a comparable exact key, including normalized musical fractions.
	a := vl.ScoreFindingPlace{Kind: vl.FindingFifths, Pair: pair, Start: pos(1, 4), End: pos(1, 2)}
	b := a
	b.Start = pos(2, 8)
	b.End = pos(2, 4)
	assert.Equal(t, a, b)
	seen := map[vl.ScoreFindingPlace]bool{a: true}
	assert.True(t, seen[b])
	b.Kind = vl.FindingOctaves
	assert.False(t, seen[b])
	b = a
	b.Direction = vl.LowerAbovePreviousUpper
	assert.False(t, seen[b])
	b = a
	b.Pair.Second = 2
	assert.False(t, seen[b])
	b = a
	b.End = pos(3, 4)
	assert.False(t, seen[b])
}

func TestCompareScoreFindingsEmptyAndNoTransitions(t *testing.T) {
	t.Parallel()
	for _, lines := range [][][]string{{{}, {}}, {{"-", "-"}, {"-", "-"}}, {{"C4"}, {"G4"}}, {{}, {"C4"}}} {
		b, _, voices := findingScores(lines, -1, 0, "")
		o := findingOptions(voices)
		got, err := vl.CompareScoreFindings(b, b, o)
		require.NoError(t, err)
		assert.Nil(t, got.Change)
		assert.Empty(t, got.Appeared)
		assert.Empty(t, got.Disappeared)
		assert.Empty(t, got.Retained)
		assert.True(t, o.System.Equal(got.Options.System))
		o.System = nil
		_, err = vl.CompareScoreFindings(b, b, o)
		assert.ErrorIs(t, err, vl.ErrNoSystem)
	}
}

func TestCompareScoreFindingsFifthsCompatibility(t *testing.T) {
	t.Parallel()
	for _, compound := range []bool{false, true} {
		for _, reversed := range []bool{false, true} {
			b, a, voices := findingScores([][]string{{"C3", "D3", "E3", "F3"}, {"G4", "A4", "B4", "C5"}}, 1, 1, "B4")
			if reversed {
				b, a = a, b
			}
			o := findingOptions(voices)
			o.Checks = []vl.ScoreFindingKind{vl.FindingFifths}
			o.Compound = compound
			got := vl.MustCompareScoreFindings(b, a, o)
			old := vl.MustCompareScoreFifths(b, a, vl.ScorePairOptions{Voices: [2]vl.ScoreVoice{voices[0], voices[1]}, System: o.System, Mode: o.Mode}, compound)
			require.Len(t, got.Appeared, len(old.Appeared))
			require.Len(t, got.Disappeared, len(old.Disappeared))
			require.Len(t, got.Retained, len(old.Retained))
			for _, group := range []struct {
				newer []vl.ScoreFinding
				old   []vl.ScoreTransition
			}{{got.Appeared, old.Appeared}, {got.Disappeared, old.Disappeared}} {
				for i, row := range group.newer {
					assertTransition(t, group.old[i].Transition, row.Transition.Transition)
					for j := range 2 {
						assertFindingSound(t, group.old[i].From[j], row.Transition.From[j])
						assertFindingSound(t, group.old[i].To[j], row.Transition.To[j])
					}
				}
			}
			for i, row := range got.Retained {
				for _, side := range []struct {
					newer vl.ScoreFinding
					old   vl.ScoreTransition
				}{{row.Before, old.Retained[i].Before}, {row.After, old.Retained[i].After}} {
					assertTransition(t, side.old.Transition, side.newer.Transition.Transition)
					for j := range 2 {
						assertFindingSound(t, side.old.From[j], side.newer.Transition.From[j])
						assertFindingSound(t, side.old.To[j], side.newer.Transition.To[j])
					}
				}
			}
		}
	}
}

func findingContainers(diff *vl.ScoreFindingsDiff) []*[]track.Occurrence {
	var out []*[]track.Occurrence
	if diff.Change != nil {
		out = append(out, &diff.Change.Before.Sound.Parts, &diff.Change.After.Sound.Parts)
	}
	side := func(row *vl.ScoreFinding) {
		if row.Place.Kind == vl.FindingCrossing {
			for i := range 2 {
				out = append(out, &row.Crossing.Sources[i].Sound.Parts)
			}
		} else {
			for i := range 2 {
				out = append(out, &row.Transition.From[i].Sound.Parts, &row.Transition.To[i].Sound.Parts)
			}
		}
	}
	for i := range diff.Appeared {
		side(&diff.Appeared[i])
	}
	for i := range diff.Disappeared {
		side(&diff.Disappeared[i])
	}
	for i := range diff.Retained {
		side(&diff.Retained[i].Before)
		side(&diff.Retained[i].After)
	}
	return out
}
func TestCompareScoreFindingsOwnership(t *testing.T) {
	t.Parallel()
	b, a, voices := findingTieScores("E4")
	o := findingOptions(voices)
	// Add a crossing scenario as well, including retained and overlapping sides.
	c, d, v := findingScores([][]string{{"C4", "A4"}, {"G4", "B3"}}, 0, 1, "E4")
	for _, input := range []struct {
		b, a *score.Score
		o    vl.ScoreFindingOptions
	}{{b, a, o}, {c, d, findingOptions(v)}} {
		baseline := vl.MustCompareScoreFindings(input.b, input.a, input.o)
		require.NotNil(t, baseline.Change)
		originalBefore := input.b.MustSounds()
		originalAfter := input.a.MustSounds()
		count := len(findingContainers(&baseline))
		for index := range count {
			got := vl.MustCompareScoreFindings(input.b, input.a, input.o)
			containers := findingContainers(&got)
			snapshots := make([][]track.Occurrence, len(containers))
			for i, p := range containers {
				snapshots[i] = slices.Clone(*p)
				require.NotEmpty(t, *p)
			}
			(*containers[index])[0] = track.Occurrence{}
			for i, p := range containers {
				if i != index {
					assert.Equal(t, snapshots[i], *p, "containers %d and %d must not alias", index, i)
				}
			}
			fresh := vl.MustCompareScoreFindings(input.b, input.a, input.o)
			for i, p := range findingContainers(&fresh) {
				assert.Equal(t, snapshots[i], *p)
			}
		}
		for i, sound := range input.b.MustSounds() {
			assertFindingSound(t, originalBefore[i], sound)
		}
		for i, sound := range input.a.MustSounds() {
			assertFindingSound(t, originalAfter[i], sound)
		}
		got := vl.MustCompareScoreFindings(input.b, input.a, input.o)
		fresh := vl.MustCompareScoreFindings(input.b, input.a, input.o)
		require.NotNil(t, got.Change)
		require.NotNil(t, fresh.Change)
		got.Options.Voices[0] = vl.ScoreVoice{}
		got.Options.Checks[0] = vl.FindingUnset
		*got.Options.System = system.System{}
		got.Change.Voice = 77
		assert.True(t, slices.Equal(input.o.Voices, fresh.Options.Voices))
		assert.Equal(t, input.o.Checks, fresh.Options.Checks)
		assert.True(t, input.o.System.IsValid())
		assert.True(t, fresh.Options.System.IsValid())
		assert.NotEqual(t, 77, fresh.Change.Voice)
		shallow := fresh
		shallow.Change.Voice = 19
		assert.Equal(t, 19, fresh.Change.Voice)
		// An ordinary assignment shares a caller-owned group slice, too.
		if len(shallow.Retained) > 0 {
			shallow.Retained[0].Before.Place.Kind = vl.FindingUnset
			assert.Equal(t, vl.FindingUnset, fresh.Retained[0].Before.Place.Kind)
		}
		assertFindingPartition(t, input.b, input.a, input.o, baseline)
	}
	// Changing request slices after return cannot change stored Options.
	got := vl.MustCompareScoreFindings(b, a, o)
	voices[0] = vl.ScoreVoice{}
	o.Checks[0] = vl.FindingUnset
	assert.NotEqual(t, vl.ScoreVoice{}, got.Options.Voices[0])
	assert.Equal(t, vl.FindingFifths, got.Options.Checks[0])
}

func TestCompareScoreFindingsConcurrentAndSourceSnapshot(t *testing.T) {
	t.Parallel()
	src := &testSource{current: settings.Standard()}
	e := func(name string) *event.Event {
		return event.MustNew(event.MustNoteContent(note.MustParsePitch(src, name)), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	}
	b, voices := sourceScore(sourceTrack(e("C4"), e("D4")), sourceTrack(e("G4"), e("A4")))
	a := replaceOperationEvent(b, voices[1], 1, e("B4"))
	o := findingOptions(voices)
	src.reset(nil)
	baseline, err := vl.CompareScoreFindings(b, a, o)
	require.NoError(t, err)
	assert.Zero(t, src.count())
	require.Len(t, baseline.Disappeared, 1)
	require.NotNil(t, baseline.Change)
	src.reset(settings19(t))
	assert.Equal(t, system.Step(7), baseline.Disappeared[0].Transition.Transition.From.Chromatic)
	// Notes keep their original source, while measured data stays frozen.
	bound, err := baseline.Change.Before.Sound.Note.Settings()
	require.NoError(t, err)
	assert.True(t, settings19(t).Equal(bound))
	src.reset(nil)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			got, err := vl.CompareScoreFindings(b, a, o)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, findingPlaces(baseline.Disappeared), findingPlaces(got.Disappeared))
			assert.Equal(t, system.Step(7), baseline.Disappeared[0].Transition.Transition.From.Chromatic)
			got.Change.Before.Sound.Parts[0] = track.Occurrence{}
		})
	}
	wg.Wait()
	assert.Zero(t, src.count())
	assertFindingPartition(t, b, a, o, baseline)
}

func TestCompareScoreFindingsFullTieSourcesBeyondPairEnd(t *testing.T) {
	t.Parallel()
	b, a, voices := findingTieScores("A4")
	// Trim the upper line to the first quarter, keeping the same selected keys.
	trim := func(s *score.Score) *score.Score {
		p := s.MustPart(voices[1].Part)
		p = p.MustEdit(track.Edit{Bars: []track.BarEdit{
			{Voice: voices[1].Voice, Bar: 1, Events: []*event.Event{sourceTone("G4", duration.Quarter, event.Marks{})}},
			{Voice: voices[1].Voice, Bar: 2}, {Voice: voices[1].Voice, Bar: 3},
		}})
		return s.MustReplace(voices[1].Part, p)
	}
	b = trim(b)
	a = trim(a)
	o := findingOptions(voices)
	got := vl.MustCompareScoreFindings(b, a, o)
	require.Len(t, got.Appeared, 1)
	assert.Equal(t, vl.FindingCrossing, got.Appeared[0].Place.Kind)
	row := got.Appeared[0].Crossing
	assertPosition(t, pos(1, 4), row.Region.End)
	assertPosition(t, pos(1, 4), row.Vertical.End)
	held := row.Sources[0]
	assertPosition(t, pos(1, 2), held.Sound.Time.End)
	require.Len(t, held.Sound.Parts, 2)
	assert.Equal(t, 2, held.Sound.Parts[1].Place.Bar)
	assertFindingPartition(t, b, a, o, got)
}

func TestCompareScoreFindingsSparseTail(t *testing.T) {
	t.Parallel()
	b, a, voices := findingSparseScores()
	o := findingOptions(voices)
	got, err := vl.CompareScoreFindings(b, a, o)
	require.NoError(t, err)
	require.NotNil(t, got.Change)
	assertPosition(t, pos(999999, 4), got.Change.Before.Sound.Time.Start)
	assert.Equal(t, 1000000, got.Change.Before.Sound.Parts[0].Place.Bar)
	assert.Empty(t, got.Appeared)
	assert.Empty(t, got.Disappeared)
	assert.Empty(t, got.Retained)
}

func TestCompareScoreFindingsRepeatedAttackAndExactTime(t *testing.T) {
	t.Parallel()
	b, a, voices := findingScores([][]string{{"C4", "C4"}, {"G4", "A4"}}, 0, 1, "E4")
	got := vl.MustCompareScoreFindings(b, a, findingOptions(voices))
	require.NotNil(t, got.Change)
	assert.Equal(t, 1, got.Change.Before.Sound.Parts[0].Place.Index)
	assertPosition(t, pos(1, 4), got.Change.Before.Sound.Time.Start)
	// Exact fractions much smaller than a tick remain distinct musical positions.
	value := event.MustValueDuration(fraction.MustNew(1, 1000000007))
	tone := func(name string) *event.Event {
		return event.MustNew(event.MustNoteContent(note.MustParsePitch(settings.Standard(), name)), value, event.Marks{})
	}
	b, voices = sourceScore(sourceTrack(tone("C4"), tone("D4")), sourceTrack(tone("G4"), tone("A4")))
	a = replaceOperationEvent(b, voices[1], 1, tone("B4"))
	got = vl.MustCompareScoreFindings(b, a, findingOptions(voices))
	require.Len(t, got.Disappeared, 1)
	assertPosition(t, duration.Origin(), got.Disappeared[0].Place.Start)
	assertPosition(t, pos(1, 1000000007), got.Disappeared[0].Place.End)
	assertPosition(t, pos(2, 1000000007), got.Disappeared[0].Transition.Transition.To.End)
	assertFindingPartition(t, b, a, findingOptions(voices), got)
}
