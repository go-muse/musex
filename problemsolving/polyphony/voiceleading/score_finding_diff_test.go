package voiceleading_test

import (
	"slices"
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func findingOptions(voices []vl.ScoreVoice) vl.ScoreFindingOptions {
	return vl.ScoreFindingOptions{Voices: voices, System: system.Traditional(), Checks: []vl.ScoreFindingKind{vl.FindingFifths, vl.FindingOctaves, vl.FindingCrossing, vl.FindingOverlap}}
}
func findingPlace(kind vl.ScoreFindingKind, first, second, start, end int, direction vl.OverlapDirection) vl.ScoreFindingPlace {
	return vl.ScoreFindingPlace{Kind: kind, Pair: vl.Pair{First: first, Second: second}, Start: pos(start, 4), End: pos(end, 4), Direction: direction}
}
func findingPlaces(rows []vl.ScoreFinding) []vl.ScoreFindingPlace {
	places := make([]vl.ScoreFindingPlace, len(rows))
	for i, row := range rows {
		places[i] = row.Place
	}
	return places
}
func retainedFindingPlaces(rows []vl.RetainedScoreFinding) []vl.ScoreFindingPlace {
	places := make([]vl.ScoreFindingPlace, len(rows))
	for i, row := range rows {
		places[i] = row.Before.Place
	}
	return places
}
func assertFindingPlaces(t *testing.T, want []vl.ScoreFindingPlace, got []vl.ScoreFindingPlace) {
	t.Helper()
	require.Len(t, got, len(want))
	for i, p := range want {
		assert.Equal(t, p, got[i])
	}
}
func assertFindingSide(t *testing.T, want, got vl.ScoreFinding) {
	t.Helper()
	assert.Equal(t, want.Place, got.Place)
	if want.Place.Kind == vl.FindingCrossing {
		assert.Equal(t, vl.ScoreTransition{}, got.Transition)
		assertVertical(t, want.Crossing.Vertical, got.Crossing.Vertical)
		assertPosition(t, want.Crossing.Region.Start, got.Crossing.Region.Start)
		assertPosition(t, want.Crossing.Region.End, got.Crossing.Region.End)
		for i := range 2 {
			assertFindingSound(t, want.Crossing.Sources[i], got.Crossing.Sources[i])
		}
	} else {
		assert.Equal(t, vl.ScoreCrossing{}, got.Crossing)
		assertTransition(t, want.Transition.Transition, got.Transition.Transition)
		for i := range 2 {
			assertFindingSound(t, want.Transition.From[i], got.Transition.From[i])
			assertFindingSound(t, want.Transition.To[i], got.Transition.To[i])
		}
	}
}

// Existing public searches provide full musical sides, not the diff oracle.
// Fixed places in TestCompareScoreFindingsMusicalExamples remain independent.
func findingAtoms(s *score.Score, o vl.ScoreFindingOptions) map[vl.ScoreFindingPlace]vl.ScoreFinding {
	a := vl.MustAnalyzeScore(s, o.Voices, o.Mode, vl.Options{System: o.System, Order: vl.LowToHigh})
	out := make(map[vl.ScoreFindingPlace]vl.ScoreFinding)
	addTransition := func(kind vl.ScoreFindingKind, direction vl.OverlapDirection, tr vl.Transition) {
		place := vl.ScoreFindingPlace{Kind: kind, Pair: tr.From.Pair, Start: tr.From.Start, End: tr.To.Start, Direction: direction}
		from0, from1 := a.MustVerticalSources(tr.From)
		to0, to1 := a.MustVerticalSources(tr.To)
		out[place] = vl.ScoreFinding{Place: place, Transition: vl.ScoreTransition{Transition: tr, From: [2]score.Sound{from0, from1}, To: [2]score.Sound{to0, to1}}}
	}
	for _, kind := range o.Checks {
		switch kind {
		case vl.FindingFifths, vl.FindingOctaves:
			perfect := vl.PerfectFifths
			unisons := false
			if kind == vl.FindingOctaves {
				perfect = vl.PerfectOctaves
				unisons = o.Unisons
			}
			for _, tr := range a.MustFindParallels(vl.ParallelOptions{Perfect: perfect, Compound: o.Compound, Unisons: unisons}) {
				addTransition(kind, vl.OverlapNone, tr)
			}
		case vl.FindingCrossing:
			for _, cross := range a.MustFindCrossings() {
				for _, v := range cross.Verticals {
					place := vl.ScoreFindingPlace{Kind: kind, Pair: v.Pair, Start: v.Start, End: v.End}
					low, high := a.MustVerticalSources(v)
					out[place] = vl.ScoreFinding{Place: place, Crossing: vl.ScoreCrossing{Vertical: v, Sources: [2]score.Sound{low, high}, Region: track.Span{Start: cross.Start, End: cross.End}}}
				}
			}
		case vl.FindingOverlap:
			for _, overlap := range a.MustFindOverlaps() {
				if overlap.FirstAbovePreviousSecond {
					addTransition(kind, vl.LowerAbovePreviousUpper, overlap.Transition)
				}
				if overlap.SecondBelowPreviousFirst {
					addTransition(kind, vl.UpperBelowPreviousLower, overlap.Transition)
				}
			}
		}
	}
	return out
}
func compareFindingPlace(a, b vl.ScoreFindingPlace) int {
	if c := a.Start.Compare(b.Start); c != 0 {
		return c
	}
	if c := a.End.Compare(b.End); c != 0 {
		return c
	}
	for _, p := range [][2]int{{a.Pair.First, b.Pair.First}, {a.Pair.Second, b.Pair.Second}, {int(a.Kind), int(b.Kind)}, {int(a.Direction), int(b.Direction)}} {
		if p[0] < p[1] {
			return -1
		}
		if p[0] > p[1] {
			return 1
		}
	}
	return 0
}
func assertFindingPartition(t *testing.T, before, after *score.Score, o vl.ScoreFindingOptions, got vl.ScoreFindingsDiff) {
	t.Helper()
	old, newer := findingAtoms(before, o), findingAtoms(after, o)
	seen := make(map[vl.ScoreFindingPlace]bool)
	for _, rows := range [][]vl.ScoreFinding{got.Disappeared, got.Appeared} {
		for i, row := range rows {
			if i > 0 {
				assert.Negative(t, compareFindingPlace(rows[i-1].Place, row.Place))
			}
			assert.False(t, seen[row.Place])
			seen[row.Place] = true
		}
	}
	for _, row := range got.Disappeared {
		want, ok := old[row.Place]
		require.True(t, ok)
		assertFindingSide(t, want, row)
		_, ok = newer[row.Place]
		assert.False(t, ok)
		delete(old, row.Place)
	}
	for _, row := range got.Appeared {
		want, ok := newer[row.Place]
		require.True(t, ok)
		assertFindingSide(t, want, row)
		_, ok = old[row.Place]
		assert.False(t, ok)
		delete(newer, row.Place)
	}
	for i, row := range got.Retained {
		assert.False(t, seen[row.Before.Place])
		seen[row.Before.Place] = true
		assert.Equal(t, row.Before.Place, row.After.Place)
		if i > 0 {
			assert.Negative(t, compareFindingPlace(got.Retained[i-1].Before.Place, row.Before.Place))
		}
		want, ok := old[row.Before.Place]
		require.True(t, ok)
		assertFindingSide(t, want, row.Before)
		want, ok = newer[row.After.Place]
		require.True(t, ok)
		assertFindingSide(t, want, row.After)
		delete(old, row.Before.Place)
		delete(newer, row.After.Place)
	}
	assert.Empty(t, old)
	assert.Empty(t, newer)
}

func TestCompareScoreFindingsMusicalExamples(t *testing.T) {
	t.Parallel()
	fifth := func(a, b int) vl.ScoreFindingPlace { return findingPlace(vl.FindingFifths, 0, 1, a, b, vl.OverlapNone) }
	octave := func(a, b int) vl.ScoreFindingPlace {
		return findingPlace(vl.FindingOctaves, 0, 1, a, b, vl.OverlapNone)
	}
	cross := func(a, b int) vl.ScoreFindingPlace {
		return findingPlace(vl.FindingCrossing, 0, 1, a, b, vl.OverlapNone)
	}
	overlap := func(a, b int, d vl.OverlapDirection) vl.ScoreFindingPlace {
		return findingPlace(vl.FindingOverlap, 0, 1, a, b, d)
	}
	for _, tc := range []struct {
		name                            string
		lines                           [][]string
		voice, index                    int
		replacement                     string
		appeared, disappeared, retained []vl.ScoreFindingPlace
	}{
		{"NR-C1", [][]string{{"C4", "D4"}, {"G4", "A4"}}, 1, 1, "B4", nil, []vl.ScoreFindingPlace{fifth(0, 1)}, nil},
		{"NR-C2", [][]string{{"C4", "D4"}, {"C5", "E5"}}, 1, 1, "D5", []vl.ScoreFindingPlace{octave(0, 1)}, nil, nil},
		{"NR-C3", [][]string{{"C4", "E4"}, {"G4", "C5"}}, 0, 1, "A4", []vl.ScoreFindingPlace{overlap(0, 1, vl.LowerAbovePreviousUpper)}, nil, nil},
		{"NR-C4", [][]string{{"C4", "E4"}, {"G4", "C5"}}, 0, 1, "D5", []vl.ScoreFindingPlace{overlap(0, 1, vl.LowerAbovePreviousUpper), cross(1, 2)}, nil, nil},
		{"NR-C5", [][]string{{"G4", "A4", "B4"}, {"F4", "F4", "F4"}}, 0, 1, "E4", []vl.ScoreFindingPlace{overlap(1, 2, vl.LowerAbovePreviousUpper)}, []vl.ScoreFindingPlace{cross(1, 2)}, []vl.ScoreFindingPlace{cross(0, 1), cross(2, 3)}},
		{"NR-C6", [][]string{{"C4", "A4"}, {"G4", "B3"}}, 0, 1, "E4", nil, []vl.ScoreFindingPlace{overlap(0, 1, vl.LowerAbovePreviousUpper)}, []vl.ScoreFindingPlace{overlap(0, 1, vl.UpperBelowPreviousLower), cross(1, 2)}},
		{"NR-C7", [][]string{{"C3", "D3"}, {"G3", "A3"}, {"D4", "E4"}}, 1, 1, "B3", nil, []vl.ScoreFindingPlace{findingPlace(vl.FindingFifths, 0, 1, 0, 1, vl.OverlapNone), findingPlace(vl.FindingFifths, 1, 2, 0, 1, vl.OverlapNone)}, nil},
		{"NR-C11", [][]string{{"C4", "-", "D4"}, {"G4", "G4", "A4"}}, 1, 2, "B4", nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			before, after, voices := findingScores(tc.lines, tc.voice, tc.index, tc.replacement)
			o := findingOptions(voices)
			got, err := vl.CompareScoreFindings(before, after, o)
			require.NoError(t, err)
			require.NotNil(t, got.Change)
			assert.Equal(t, tc.voice, got.Change.Voice)
			assertFindingPlaces(t, tc.appeared, findingPlaces(got.Appeared))
			assertFindingPlaces(t, tc.disappeared, findingPlaces(got.Disappeared))
			assertFindingPlaces(t, tc.retained, retainedFindingPlaces(got.Retained))
			oldSounds := before.MustSounds(score.Selection{Part: voices[tc.voice].Part, Voices: []track.VoiceID{voices[tc.voice].Voice}})
			newSounds := after.MustSounds(score.Selection{Part: voices[tc.voice].Part, Voices: []track.VoiceID{voices[tc.voice].Voice}})
			soundIndex := tc.index
			assertFindingSound(t, oldSounds[soundIndex], got.Change.Before)
			assertFindingSound(t, newSounds[soundIndex], got.Change.After)
			assertFindingPartition(t, before, after, o, got)
			if tc.name == "NR-C5" {
				for i, row := range got.Retained {
					assertPosition(t, pos(0, 4), row.Before.Crossing.Region.Start)
					assertPosition(t, pos(3, 4), row.Before.Crossing.Region.End)
					assertPosition(t, pos(i*2, 4), row.After.Crossing.Region.Start)
					assertPosition(t, pos(i*2+1, 4), row.After.Crossing.Region.End)
				}
			}
			reverse, err := vl.CompareScoreFindings(after, before, o)
			require.NoError(t, err)
			require.NotNil(t, reverse.Change)
			assertFindingPlaces(t, tc.disappeared, findingPlaces(reverse.Appeared))
			assertFindingPlaces(t, tc.appeared, findingPlaces(reverse.Disappeared))
			assertFindingSound(t, got.Change.Before, reverse.Change.After)
			assertFindingSound(t, got.Change.After, reverse.Change.Before)
			for i, row := range got.Retained {
				assertFindingSide(t, row.Before, reverse.Retained[i].After)
				assertFindingSide(t, row.After, reverse.Retained[i].Before)
			}
			repeated := vl.MustCompareScoreFindings(before, after, o)
			assertFindingPartition(t, before, after, o, repeated)
		})
	}
}

func TestCompareScoreFindingsFlagsAndSelection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name              string
		low, high         []string
		replacement       string
		kind              vl.ScoreFindingKind
		compound, unisons bool
		count, size       int
	}{
		{"NR-C8 simple", []string{"C3", "D3"}, []string{"G4", "A4"}, "B4", vl.FindingFifths, false, false, 0, 0},
		{"NR-C8 compound", []string{"C3", "D3"}, []string{"G4", "A4"}, "B4", vl.FindingFifths, true, false, 1, 12},
		{"NR-C9 excluded", []string{"C4", "D4"}, []string{"C4", "E4"}, "D4", vl.FindingOctaves, false, false, 0, 0},
		{"NR-C9 included", []string{"C4", "D4"}, []string{"C4", "E4"}, "D4", vl.FindingOctaves, false, true, 1, 1},
		{"compound octaves excluded", []string{"C3", "D3"}, []string{"C5", "E5"}, "D5", vl.FindingOctaves, false, false, 0, 0},
		{"compound octaves included", []string{"C3", "D3"}, []string{"C5", "E5"}, "D5", vl.FindingOctaves, true, false, 1, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b, a, voices := findingScores([][]string{tc.low, tc.high}, 1, 1, tc.replacement)
			o := findingOptions(voices)
			o.Checks = []vl.ScoreFindingKind{tc.kind}
			o.Compound = tc.compound
			o.Unisons = tc.unisons
			got, err := vl.CompareScoreFindings(b, a, o)
			require.NoError(t, err)
			rows := append(slices.Clone(got.Appeared), got.Disappeared...)
			require.Len(t, rows, tc.count)
			assert.Empty(t, got.Retained)
			if tc.count > 0 {
				assert.Equal(t, tc.size, rows[0].Transition.Transition.From.Specific.Size())
				assert.Equal(t, tc.size, rows[0].Transition.Transition.To.Specific.Size())
			}
			assertFindingPartition(t, b, a, o, got)
		})
	}
	b, a, voices := findingScores([][]string{{"C4", "E4"}, {"G4", "C5"}}, 0, 1, "D5")
	for _, kind := range []vl.ScoreFindingKind{vl.FindingFifths, vl.FindingOctaves, vl.FindingCrossing, vl.FindingOverlap} {
		o := findingOptions(voices)
		o.Checks = []vl.ScoreFindingKind{kind}
		got, err := vl.CompareScoreFindings(b, a, o)
		require.NoError(t, err)
		assertFindingPartition(t, b, a, o, got)
	}
	o := findingOptions(voices)
	o.Checks = []vl.ScoreFindingKind{vl.FindingOverlap, vl.FindingCrossing, vl.FindingOverlap}
	o.Compound = true
	o.Unisons = true
	got := vl.MustCompareScoreFindings(b, a, o)
	assert.Equal(t, []vl.ScoreFindingKind{vl.FindingCrossing, vl.FindingOverlap}, got.Options.Checks)
	assert.True(t, got.Options.Compound)
	assert.True(t, got.Options.Unisons)
	assert.Equal(t, []vl.ScoreFindingKind{vl.FindingOverlap, vl.FindingCrossing, vl.FindingOverlap}, o.Checks)
	assertFindingPartition(t, b, a, o, got)
}

func TestCompareScoreFindingsTiesAndHeldSources(t *testing.T) {
	t.Parallel()
	b, a, voices := findingTieScores("E4")
	o := findingOptions(voices)
	got, err := vl.CompareScoreFindings(b, a, o)
	require.NoError(t, err)
	require.NotNil(t, got.Change)
	assert.Equal(t, 0, got.Change.Voice)
	require.Len(t, got.Disappeared, 1)
	assert.Empty(t, got.Appeared)
	assert.Empty(t, got.Retained)
	assertPosition(t, duration.Origin(), got.Disappeared[0].Place.Start)
	assertPosition(t, pos(1, 2), got.Disappeared[0].Place.End)
	for _, sound := range []score.Sound{got.Change.Before, got.Change.After, got.Disappeared[0].Transition.From[0], got.Disappeared[0].Transition.From[1]} {
		assertPosition(t, duration.Origin(), sound.Sound.Time.Start)
		assertPosition(t, pos(1, 2), sound.Sound.Time.End)
		require.Len(t, sound.Sound.Parts, 2)
		for i, part := range sound.Sound.Parts {
			assert.Equal(t, i+1, part.Place.Bar)
			assert.Zero(t, part.Place.Index)
			assert.Zero(t, part.NoteIndex)
		}
	}
	assertFindingPartition(t, b, a, o, got)
	b, voices = sourceScore(sourceTrack(sourceTone("C4", duration.Half, event.Marks{}), sourceTone("E4", duration.Quarter, event.Marks{})), sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{}), sourceTone("A4", duration.Quarter, event.Marks{}), sourceTone("C5", duration.Quarter, event.Marks{})))
	a = replaceOperationEvent(b, voices[0], 1, sourceTone("B4", duration.Quarter, event.Marks{}))
	o = findingOptions(voices)
	got = vl.MustCompareScoreFindings(b, a, o)
	require.Len(t, got.Appeared, 1)
	assert.Empty(t, got.Disappeared)
	assert.Empty(t, got.Retained)
	assert.Equal(t, findingPlace(vl.FindingOverlap, 0, 1, 1, 2, vl.LowerAbovePreviousUpper), got.Appeared[0].Place)
	held := got.Appeared[0].Transition.From[0]
	assertPosition(t, duration.Origin(), held.Sound.Time.Start)
	assertPosition(t, pos(1, 2), held.Sound.Time.End)
	assert.Zero(t, held.Sound.Parts[0].Place.Index)
	assertFindingPartition(t, b, a, o, got)
}
