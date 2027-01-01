package voiceleading_test

import (
	"slices"
	"testing"

	"github.com/go-muse/musex/pitch"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func repairRequest(t *testing.T, lines [][]string, kind vl.ScoreFindingKind, voice, index int, names ...string) vl.ScoreNoteRepairRequest {
	t.Helper()
	s, _, voices := findingScores(lines, -1, 0, "")
	o := findingOptions(voices)
	original := vl.MustCompareScoreFindings(s, s, o)
	var target vl.ScoreFindingPlace
	for _, row := range original.Retained {
		if row.Before.Place.Kind == kind {
			target = row.Before.Place
			break
		}
	}
	require.NotEqual(t, vl.FindingUnset, target.Kind)
	r := vl.ScoreNoteRepairRequest{Score: s, Options: o, Target: target,
		Edit: vl.ScoreNoteAddress{Part: voices[voice].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: voices[voice].Voice, Bar: 1, Index: index}}}}
	for _, name := range names {
		r.Candidates = append(r.Candidates, writtenPitch(t, name))
	}
	return r
}

func repairBase(t *testing.T, names ...string) vl.ScoreNoteRepairRequest {
	t.Helper()
	return repairRequest(t, [][]string{{"C4", "D4"}, {"G4", "A4"}}, vl.FindingFifths, 1, 1, names...)
}

// Build the trial solely through public immutable editing operations. All
// occurrences are committed together, so a tied sound is never half edited.
func repairAfter(t *testing.T, r vl.ScoreNoteRepairRequest, editable score.Sound, p pitch.Pitch) *score.Score {
	t.Helper()
	return repairScoreAfter(t, r.Score, r.Edit.Part, editable, p)
}

func assertRepairDiff(t *testing.T, want, got vl.ScoreFindingsDiff) {
	t.Helper()
	assert.Equal(t, want.Options.Voices, got.Options.Voices)
	assert.Equal(t, want.Options.Checks, got.Options.Checks)
	assert.Equal(t, want.Options.Mode, got.Options.Mode)
	assert.Equal(t, want.Options.Compound, got.Options.Compound)
	assert.Equal(t, want.Options.Unisons, got.Options.Unisons)
	require.NotNil(t, got.Options.System)
	assert.True(t, want.Options.System.Equal(got.Options.System))
	require.NotNil(t, want.Change)
	require.NotNil(t, got.Change)
	assert.Equal(t, want.Change.Voice, got.Change.Voice)
	assertRepairSound(t, want.Change.Before, got.Change.Before)
	assertRepairSound(t, want.Change.After, got.Change.After)
	for _, group := range []struct{ want, got []vl.ScoreFinding }{{want.Appeared, got.Appeared}, {want.Disappeared, got.Disappeared}} {
		require.Len(t, group.got, len(group.want))
		for i := range group.want {
			assertFindingSide(t, group.want[i], group.got[i])
			assertRepairFindingSources(t, group.want[i], group.got[i])
		}
	}
	require.Len(t, got.Retained, len(want.Retained))
	for i, row := range want.Retained {
		assertFindingSide(t, row.Before, got.Retained[i].Before)
		assertFindingSide(t, row.After, got.Retained[i].After)
		assertRepairFindingSources(t, row.Before, got.Retained[i].Before)
		assertRepairFindingSources(t, row.After, got.Retained[i].After)
	}
}

func assertRepairSound(t *testing.T, want, got score.Sound) {
	t.Helper()
	assertFindingSound(t, want, got)
	if want.Sound.Note.Source() == nil {
		assert.Nil(t, got.Sound.Note.Source())
	} else {
		assert.True(t, settings.SameSource(want.Sound.Note.Source(), got.Sound.Note.Source()))
	}
}
func assertRepairFindingSources(t *testing.T, want, got vl.ScoreFinding) {
	t.Helper()
	if want.Place.Kind == vl.FindingCrossing {
		for i := range 2 {
			assertRepairSound(t, want.Crossing.Sources[i], got.Crossing.Sources[i])
		}
	} else {
		for i := range 2 {
			assertRepairSound(t, want.Transition.From[i], got.Transition.From[i])
			assertRepairSound(t, want.Transition.To[i], got.Transition.To[i])
		}
	}
}

func repairIndices(rows []vl.ScoreNoteRepairTrial) []int {
	out := make([]int, len(rows))
	for i, row := range rows {
		out[i] = row.Index
	}
	return out
}

func assertRepairTrials(t *testing.T, r vl.ScoreNoteRepairRequest, got vl.ScoreNoteRepairs) {
	t.Helper()
	before := vl.MustCompareScoreFindings(r.Score, r.Score, r.Options)
	var target *vl.ScoreFinding
	for i := range before.Retained {
		if before.Retained[i].Before.Place == r.Target {
			target = &before.Retained[i].Before
		}
	}
	require.NotNil(t, target)
	assertFindingSide(t, *target, got.Target)
	assertRepairFindingSources(t, *target, got.Target)
	var sources []score.Sound
	if target.Place.Kind == vl.FindingCrossing {
		sources = append(sources, target.Crossing.Sources[:]...)
	} else {
		sources = append(sources, target.Transition.From[:]...)
		sources = append(sources, target.Transition.To[:]...)
	}
	var editable *score.Sound
	for i := range sources {
		if sources[i].Part == r.Edit.Part && slices.Contains(sources[i].Sound.Parts, r.Edit.Occurrence) {
			editable = &sources[i]
			break
		}
	}
	require.NotNil(t, editable, "the exact address must identify a full source sound")
	assertRepairSound(t, *editable, got.Editable)
	assert.Equal(t, before.Options.Voices, got.Options.Voices)
	assert.Equal(t, before.Options.Checks, got.Options.Checks)
	assert.Equal(t, before.Options.Mode, got.Options.Mode)
	assert.Equal(t, before.Options.Compound, got.Options.Compound)
	assert.Equal(t, before.Options.Unisons, got.Options.Unisons)
	assert.True(t, before.Options.System.Equal(got.Options.System))
	require.Len(t, got.Candidates, len(r.Candidates))
	var solutionIndices []int
	for i, row := range got.Candidates {
		assert.Equal(t, i, row.Index)
		assert.True(t, r.Candidates[i].Equal(row.Pitch))
		first := slices.Index(r.Candidates, row.Pitch)
		assert.Equal(t, first, row.FirstIndex)
		if first != i {
			assert.Equal(t, vl.RepairDuplicate, row.Status)
			assert.Empty(t, row.Reasons)
			assert.Nil(t, row.Trial)
			continue
		}
		if row.Pitch.Equal(got.Editable.Sound.Note.MustPitch()) {
			assert.Equal(t, vl.RepairUnchanged, row.Status)
			assert.Equal(t, []vl.ScoreRepairReason{vl.RepairNoChange}, row.Reasons)
			assert.Nil(t, row.Trial)
			continue
		}
		require.NotNil(t, row.Trial)
		assert.Equal(t, i, row.Trial.Index)
		assert.True(t, row.Pitch.Equal(row.Trial.Pitch))
		shift, err := r.Options.System.Distance(got.Editable.Sound.Note.MustPitch(), row.Pitch)
		require.NoError(t, err)
		assert.Equal(t, shift, row.Trial.Shift)
		after := repairAfter(t, r, got.Editable, row.Pitch)
		want := vl.MustCompareScoreFindings(r.Score, after, r.Options)
		assertRepairDiff(t, want, row.Trial.Diff)
		assertFindingPartition(t, r.Score, after, r.Options, row.Trial.Diff)
		var reasons []vl.ScoreRepairReason
		if !slices.Contains(findingPlaces(want.Disappeared), r.Target) {
			reasons = append(reasons, vl.RepairTargetRetained)
		}
		if len(want.Appeared) > 0 {
			reasons = append(reasons, vl.RepairNewFindings)
		}
		assert.Equal(t, len(reasons), len(row.Reasons))
		for j := range reasons {
			assert.Equal(t, reasons[j], row.Reasons[j])
		}
		if len(reasons) == 0 {
			assert.Equal(t, vl.RepairSolution, row.Status)
			solutionIndices = append(solutionIndices, i)
		} else {
			assert.Equal(t, vl.RepairRejected, row.Status)
		}
	}
	actual := repairIndices(got.Solutions)
	slices.Sort(actual)
	slices.Sort(solutionIndices)
	require.Len(t, actual, len(solutionIndices))
	for i, index := range actual {
		assert.Equal(t, solutionIndices[i], index)
	}
	for _, solution := range got.Solutions {
		require.GreaterOrEqual(t, solution.Index, 0)
		require.Less(t, solution.Index, len(r.Candidates))
		candidate := got.Candidates[solution.Index]
		require.NotNil(t, candidate.Trial)
		assert.Equal(t, vl.RepairSolution, candidate.Status)
		assert.True(t, r.Candidates[solution.Index].Equal(solution.Pitch))
		assert.Equal(t, candidate.Trial.Shift, solution.Shift)
		assertRepairDiff(t, candidate.Trial.Diff, solution.Diff)
	}
}

func TestScoreNoteRepairsBasicCandidates(t *testing.T) {
	t.Parallel()
	for _, fifthsOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "IZ-C1", true: "IZ-C2"}[fifthsOnly], func(t *testing.T) {
			t.Parallel()
			r := repairBase(t, "A4", "B4", "B4", "C4", "E4", "A4", "C4")
			if fifthsOnly {
				r.Options.Checks = []vl.ScoreFindingKind{vl.FindingFifths}
			}
			got, err := vl.FindScoreNoteRepairs(r)
			require.NoError(t, err)
			assertRepairTrials(t, r, got)
			want := []int{1, 4}
			if fifthsOnly {
				want = append(want, 3)
			}
			assert.Equal(t, want, repairIndices(got.Solutions))
			assert.Equal(t, []system.Step{2, -9, -5}, []system.Step{got.Candidates[1].Trial.Shift, got.Candidates[3].Trial.Shift, got.Candidates[4].Trial.Shift})
			assertFindingPlaces(t, []vl.ScoreFindingPlace{r.Target}, findingPlaces(got.Candidates[1].Trial.Diff.Disappeared))
			assert.Empty(t, got.Candidates[1].Trial.Diff.Appeared)
			assert.Empty(t, got.Candidates[1].Trial.Diff.Retained)
			if !fifthsOnly {
				assertFindingPlaces(t, []vl.ScoreFindingPlace{findingPlace(vl.FindingCrossing, 0, 1, 1, 2, vl.OverlapNone)}, findingPlaces(got.Candidates[3].Trial.Diff.Appeared))
			}
		})
	}
}

func TestScoreNoteRepairsMusicalControls(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                            string
		lines                           [][]string
		kind                            vl.ScoreFindingKind
		voice, index                    int
		names                           []string
		checks                          []vl.ScoreFindingKind
		shifts                          []system.Step
		solutions                       []int
		disappeared, appeared, retained []vl.ScoreFindingPlace
	}{
		{"IZ-C3", [][]string{{"C4", "D4", "E4"}, {"G4", "A4", "E5"}}, vl.FindingFifths, 1, 1, []string{"D5"}, []vl.ScoreFindingKind{vl.FindingFifths, vl.FindingOctaves}, []system.Step{5}, nil, []vl.ScoreFindingPlace{findingPlace(vl.FindingFifths, 0, 1, 0, 1, vl.OverlapNone)}, []vl.ScoreFindingPlace{findingPlace(vl.FindingOctaves, 0, 1, 1, 2, vl.OverlapNone)}, nil},
		{"IZ-C4", [][]string{{"C4", "D4"}, {"G4", "A4"}}, vl.FindingFifths, 1, 1, []string{"G4", "B4"}, nil, []system.Step{-2, 2}, []int{0, 1}, nil, nil, nil},
		{"IZ-C5", [][]string{{"C4", "D4"}, {"G4", "A4"}}, vl.FindingFifths, 1, 1, []string{"Bbb4"}, nil, []system.Step{0}, []int{0}, nil, nil, nil},
		{"IZ-C6 crossing", [][]string{{"G4", "A4", "B4"}, {"F4", "F4", "F4"}}, vl.FindingCrossing, 0, 1, []string{"E4"}, []vl.ScoreFindingKind{vl.FindingCrossing}, []system.Step{-5}, []int{0}, []vl.ScoreFindingPlace{findingPlace(vl.FindingCrossing, 0, 1, 1, 2, vl.OverlapNone)}, nil, []vl.ScoreFindingPlace{findingPlace(vl.FindingCrossing, 0, 1, 0, 1, vl.OverlapNone), findingPlace(vl.FindingCrossing, 0, 1, 2, 3, vl.OverlapNone)}},
		{"IZ-C6 overlap", [][]string{{"G4", "A4", "B4"}, {"F4", "F4", "F4"}}, vl.FindingCrossing, 0, 1, []string{"E4"}, []vl.ScoreFindingKind{vl.FindingCrossing, vl.FindingOverlap}, []system.Step{-5}, nil, nil, []vl.ScoreFindingPlace{findingPlace(vl.FindingOverlap, 0, 1, 1, 2, vl.LowerAbovePreviousUpper)}, nil},
		{"IZ-C7", [][]string{{"C4", "A4"}, {"G4", "F4"}}, vl.FindingCrossing, 1, 1, []string{"B3"}, nil, []system.Step{-6}, nil, nil, []vl.ScoreFindingPlace{findingPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.UpperBelowPreviousLower)}, []vl.ScoreFindingPlace{findingPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.LowerAbovePreviousUpper), findingPlace(vl.FindingCrossing, 0, 1, 1, 2, vl.OverlapNone)}},
		{"IZ-C8", [][]string{{"C4", "D4"}, {"G4", "A4"}}, vl.FindingFifths, 1, 0, []string{"F4"}, nil, []system.Step{-2}, []int{0}, nil, nil, nil},
		{"octave target", [][]string{{"C4", "D4"}, {"C5", "D5"}}, vl.FindingOctaves, 1, 1, []string{"E5"}, nil, []system.Step{2}, []int{0}, nil, nil, nil},
		{"overlap target", [][]string{{"C4", "A4"}, {"G4", "C5"}}, vl.FindingOverlap, 0, 1, []string{"E4"}, nil, []system.Step{-5}, []int{0}, nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := repairRequest(t, tc.lines, tc.kind, tc.voice, tc.index, tc.names...)
			if tc.name == "IZ-C6 crossing" || tc.name == "IZ-C6 overlap" {
				r.Target = findingPlace(vl.FindingCrossing, 0, 1, 1, 2, vl.OverlapNone)
			}
			if tc.checks != nil {
				r.Options.Checks = tc.checks
			}
			got, err := vl.FindScoreNoteRepairs(r)
			require.NoError(t, err)
			assertRepairTrials(t, r, got)
			assert.Equal(t, len(tc.solutions), len(got.Solutions))
			for i := range tc.solutions {
				assert.Equal(t, tc.solutions[i], got.Solutions[i].Index)
			}
			for i, shift := range tc.shifts {
				assert.Equal(t, shift, got.Candidates[i].Trial.Shift)
			}
			diff := got.Candidates[0].Trial.Diff
			if tc.disappeared != nil {
				assertFindingPlaces(t, tc.disappeared, findingPlaces(diff.Disappeared))
			}
			if tc.appeared != nil {
				assertFindingPlaces(t, tc.appeared, findingPlaces(diff.Appeared))
			}
			if tc.retained != nil {
				assertFindingPlaces(t, tc.retained, retainedFindingPlaces(diff.Retained))
			}
			if tc.name == "IZ-C7" {
				assert.Equal(t, []vl.ScoreRepairReason{vl.RepairTargetRetained, vl.RepairNewFindings}, got.Candidates[0].Reasons)
			}
			if tc.name == "IZ-C6 crossing" {
				for i, row := range diff.Retained {
					assertPosition(t, pos(0, 4), row.Before.Crossing.Region.Start)
					assertPosition(t, pos(3, 4), row.Before.Crossing.Region.End)
					assertPosition(t, pos(i*2, 4), row.After.Crossing.Region.Start)
					assertPosition(t, pos(i*2+1, 4), row.After.Crossing.Region.End)
				}
			}
		})
	}
}

func TestScoreNoteRepairsEmptyAndNormalization(t *testing.T) {
	t.Parallel()
	for _, names := range [][]string{nil, {}, {"C4"}} {
		r := repairBase(t, names...)
		r.Options.Checks = []vl.ScoreFindingKind{vl.FindingOverlap, vl.FindingFifths, vl.FindingCrossing, vl.FindingFifths}
		r.Options.Compound = true
		r.Options.Unisons = true
		got, err := vl.FindScoreNoteRepairs(r)
		require.NoError(t, err)
		assert.Empty(t, got.Solutions)
		assertRepairTrials(t, r, got)
		assert.Equal(t, []vl.ScoreFindingKind{vl.FindingFifths, vl.FindingCrossing, vl.FindingOverlap}, got.Options.Checks)
		assert.True(t, got.Options.Compound)
		assert.True(t, got.Options.Unisons)
		assert.Equal(t, track.Exact, got.Options.Mode)
		assert.True(t, writtenPitch(t, "A4").Equal(got.Editable.Sound.Note.MustPitch()))
		must := vl.MustFindScoreNoteRepairs(r)
		assert.Equal(t, len(got.Candidates), len(must.Candidates))
		assert.Empty(t, must.Solutions)
	}
}

func TestScoreNoteRepairsCompleteFiniteDomain(t *testing.T) {
	t.Parallel()
	r := repairBase(t)
	for octave := -64; octave <= 64; octave++ {
		r.Candidates = append(r.Candidates, pitch.MustFromASPN(spelling.C(), octave))
	}
	got, err := vl.FindScoreNoteRepairs(r)
	require.NoError(t, err)
	require.Len(t, got.Candidates, 129)
	assertRepairTrials(t, r, got)
	assert.Equal(t, 128, got.Candidates[128].Index)
}
