package voiceleading_test

import (
	"slices"
	"sync"
	"testing"

	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func repairDiffs(r *vl.ScoreNoteRepairs) []*vl.ScoreFindingsDiff {
	var out []*vl.ScoreFindingsDiff
	for i := range r.Candidates {
		if r.Candidates[i].Trial != nil {
			out = append(out, &r.Candidates[i].Trial.Diff)
		}
	}
	for i := range r.Solutions {
		out = append(out, &r.Solutions[i].Diff)
	}
	return out
}
func repairFindings(r *vl.ScoreNoteRepairs) []*vl.ScoreFinding {
	out := []*vl.ScoreFinding{&r.Target}
	for _, d := range repairDiffs(r) {
		for i := range d.Disappeared {
			out = append(out, &d.Disappeared[i])
		}
		for i := range d.Appeared {
			out = append(out, &d.Appeared[i])
		}
		for i := range d.Retained {
			out = append(out, &d.Retained[i].Before, &d.Retained[i].After)
		}
	}
	return out
}
func repairSounds(r *vl.ScoreNoteRepairs) []*score.Sound {
	out := []*score.Sound{&r.Editable}
	for _, d := range repairDiffs(r) {
		if d.Change != nil {
			out = append(out, &d.Change.Before, &d.Change.After)
		}
	}
	for _, f := range repairFindings(r) {
		if f.Place.Kind == vl.FindingCrossing {
			for i := range 2 {
				out = append(out, &f.Crossing.Sources[i])
			}
		} else {
			for i := range 2 {
				out = append(out, &f.Transition.From[i], &f.Transition.To[i])
			}
		}
	}
	return out
}
func repairOptions(r *vl.ScoreNoteRepairs) []*vl.ScoreFindingOptions {
	out := []*vl.ScoreFindingOptions{&r.Options}
	for _, d := range repairDiffs(r) {
		out = append(out, &d.Options)
	}
	return out
}

func TestScoreNoteRepairsIndependentContainers(t *testing.T) {
	t.Parallel()
	requests := []vl.ScoreNoteRepairRequest{
		repairBase(t, "A4", "B4", "C4", "E4", "B4"),
		repairRequest(t, [][]string{{"C4", "A4"}, {"G4", "F4"}}, vl.FindingCrossing, 1, 1, "F4", "B3", "D5", "G4"),
		repairRequest(t, [][]string{{"G4", "A4", "B4"}, {"F4", "F4", "F4"}}, vl.FindingCrossing, 0, 1, "A4", "E4", "D4"),
	}
	requests[2].Target = findingPlace(vl.FindingCrossing, 0, 1, 1, 2, vl.OverlapNone)
	requests[2].Options.Checks = []vl.ScoreFindingKind{vl.FindingCrossing}
	for _, r := range requests {
		original := r.Score.MustSounds()
		inputCandidates := slices.Clone(r.Candidates)
		baseline := vl.MustFindScoreNoteRepairs(r)
		baseSounds := repairSounds(&baseline)
		baseParts := make([][]track.Occurrence, len(baseSounds))
		baseNotes := make([]note.Note, len(baseSounds))
		for i, s := range baseSounds {
			baseParts[i] = slices.Clone(s.Sound.Parts)
			baseNotes[i] = s.Sound.Note
		}
		baseChecks := slices.Clone(baseline.Options.Checks)
		basePlaces := make([]vl.ScoreFindingPlace, len(repairFindings(&baseline)))
		for i, f := range repairFindings(&baseline) {
			basePlaces[i] = f.Place
		}
		baseReasons := make([][]vl.ScoreRepairReason, len(baseline.Candidates))
		for i, c := range baseline.Candidates {
			baseReasons[i] = slices.Clone(c.Reasons)
		}
		baseChangeVoices := make([]int, len(repairDiffs(&baseline)))
		for i, d := range repairDiffs(&baseline) {
			baseChangeVoices[i] = d.Change.Voice
		}
		baseSolutionIndices := repairIndices(baseline.Solutions)
		// Mutate each individual occurrence container, including both retained
		// sides and repeated occurrences of the same held sound.
		for index := range repairSounds(&baseline) {
			got := vl.MustFindScoreNoteRepairs(r)
			sounds := repairSounds(&got)
			snapshots := make([][]track.Occurrence, len(sounds))
			for i, s := range sounds {
				snapshots[i] = slices.Clone(s.Sound.Parts)
				require.NotEmpty(t, s.Sound.Parts)
			}
			sounds[index].Sound.Parts[0] = track.Occurrence{}
			for i, s := range repairSounds(&baseline) {
				assert.Equal(t, baseParts[i], s.Sound.Parts, "another call must remain unchanged")
			}
			for i, s := range sounds {
				if i != index {
					assert.Equal(t, snapshots[i], s.Sound.Parts, "addresses %d alias %d", index, i)
				}
			}
			fresh := vl.MustFindScoreNoteRepairs(r)
			for i, s := range repairSounds(&fresh) {
				assert.Equal(t, snapshots[i], s.Sound.Parts)
			}
		}
		// A Note field is caller-owned even when immutable data and Source are
		// intentionally shared. Do not compare their private representation.
		for index := range repairSounds(&baseline) {
			got := vl.MustFindScoreNoteRepairs(r)
			sounds := repairSounds(&got)
			notes := make([]note.Note, len(sounds))
			for i, s := range sounds {
				notes[i] = s.Sound.Note
			}
			sounds[index].Sound.Note = note.Note{}
			for i, s := range repairSounds(&baseline) {
				assert.True(t, baseNotes[i].Equal(s.Sound.Note))
			}
			for i, s := range sounds {
				if i != index {
					assert.True(t, notes[i].Equal(s.Sound.Note))
				}
			}
		}
		for index := range repairOptions(&baseline) {
			for _, field := range []string{"voices", "checks", "system"} {
				got := vl.MustFindScoreNoteRepairs(r)
				opts := repairOptions(&got)
				switch field {
				case "voices":
					opts[index].Voices[0] = vl.ScoreVoice{}
				case "checks":
					opts[index].Checks[0] = vl.FindingUnset
				case "system":
					*opts[index].System = system.System{}
				}
				for _, o := range repairOptions(&baseline) {
					assert.Equal(t, r.Options.Voices, o.Voices)
					assert.Equal(t, baseChecks, o.Checks)
					assert.True(t, r.Options.System.Equal(o.System))
				}
				for i, o := range opts {
					if i != index {
						assert.Equal(t, r.Options.Voices, o.Voices)
						assert.Equal(t, baseline.Options.Checks, o.Checks)
						assert.True(t, r.Options.System.Equal(o.System))
					}
				}
				assert.True(t, r.Options.System.IsValid())
				assert.NotEqual(t, vl.ScoreVoice{}, r.Options.Voices[0])
				assert.NotEqual(t, vl.FindingUnset, r.Options.Checks[0])
			}
		}
		// Mutating a group element must not change any neighboring finding,
		// Target, or a second copy of that trial in Solutions.
		for index := range repairFindings(&baseline) {
			got := vl.MustFindScoreNoteRepairs(r)
			rows := repairFindings(&got)
			places := make([]vl.ScoreFindingPlace, len(rows))
			for i, f := range rows {
				places[i] = f.Place
			}
			rows[index].Place.Kind = vl.FindingUnset
			for i, f := range repairFindings(&baseline) {
				assert.Equal(t, basePlaces[i], f.Place)
			}
			for i, f := range rows {
				if i != index {
					assert.Equal(t, places[i], f.Place)
				}
			}
		}
		for index := range repairDiffs(&baseline) {
			got := vl.MustFindScoreNoteRepairs(r)
			diffs := repairDiffs(&got)
			old := diffs[index].Change.Voice
			diffs[index].Change.Voice = 77
			for i, d := range repairDiffs(&baseline) {
				assert.Equal(t, baseChangeVoices[i], d.Change.Voice)
			}
			for i, d := range diffs {
				if i != index {
					assert.NotEqual(t, 77, d.Change.Voice)
				}
			}
			fresh := vl.MustFindScoreNoteRepairs(r)
			assert.Equal(t, old, repairDiffs(&fresh)[index].Change.Voice)
		}
		for i, row := range baseline.Candidates {
			got := vl.MustFindScoreNoteRepairs(r)
			got.Candidates[i].Index = 99
			for j, c := range baseline.Candidates {
				assert.Equal(t, j, c.Index)
			}
			for j, c := range got.Candidates {
				if j != i {
					assert.Equal(t, j, c.Index)
				}
			}
			if len(row.Reasons) > 0 {
				got.Candidates[i].Reasons[0] = vl.RepairReasonUnset
				for j, c := range baseline.Candidates {
					assert.Equal(t, len(baseReasons[j]), len(c.Reasons))
					for k := range baseReasons[j] {
						assert.Equal(t, baseReasons[j][k], c.Reasons[k])
					}
				}
				for j, other := range got.Candidates {
					if j != i {
						assert.Equal(t, len(baseReasons[j]), len(other.Reasons))
						for k := range baseReasons[j] {
							assert.Equal(t, baseReasons[j][k], other.Reasons[k])
						}
					}
				}
			}
			if row.Trial != nil {
				got.Candidates[i].Trial.Index = 99
				for j, c := range baseline.Candidates {
					if c.Trial != nil {
						assert.Equal(t, j, c.Trial.Index)
					}
				}
				for j, other := range got.Candidates {
					if j != i && other.Trial != nil {
						assert.Equal(t, j, other.Trial.Index)
					}
				}
				for _, solution := range got.Solutions {
					assert.NotEqual(t, 99, solution.Index)
				}
			}
		}
		got := vl.MustFindScoreNoteRepairs(r)
		if len(got.Solutions) > 0 {
			got.Solutions[0].Index = 99
			assert.Equal(t, baseSolutionIndices, repairIndices(baseline.Solutions))
			for i, row := range got.Candidates {
				assert.Equal(t, i, row.Index)
				if row.Trial != nil {
					assert.Equal(t, i, row.Trial.Index)
				}
			}
		}
		assert.Equal(t, inputCandidates, r.Candidates)
		for i, s := range r.Score.MustSounds() {
			assertFindingSound(t, original[i], s)
		}
		assertRepairTrials(t, r, baseline)
	}
}

func TestScoreNoteRepairsConcurrentAndRequestOwnership(t *testing.T) {
	t.Parallel()
	r := repairBase(t, "A4", "B4", "C4", "E4", "B4")
	// Traditional returns a shared immutable builtin. Only mutate a
	// caller-owned wrapper when testing ownership of the request after return.
	inputSystem := *r.Options.System
	r.Options.System = &inputSystem
	baseline := vl.MustFindScoreNoteRepairs(r)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			got, err := vl.FindScoreNoteRepairs(r)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, []int{1, 3}, repairIndices(got.Solutions))
			assert.Equal(t, baseline.Target.Place, got.Target.Place)
			got.Editable.Sound.Parts[0] = track.Occurrence{}
			got.Candidates[1].Trial.Diff.Change.After.Sound.Note = note.Note{}
		})
	}
	wg.Wait()
	assertRepairTrials(t, r, baseline)
	got := vl.MustFindScoreNoteRepairs(r)
	r.Options.Voices[0] = vl.ScoreVoice{}
	r.Options.Checks[0] = vl.FindingUnset
	*r.Options.System = system.System{}
	r.Candidates[1] = r.Candidates[0]
	assert.NotEqual(t, vl.ScoreVoice{}, got.Options.Voices[0])
	assert.Equal(t, vl.FindingFifths, got.Options.Checks[0])
	assert.True(t, got.Options.System.IsValid())
	assert.False(t, got.Candidates[0].Pitch.Equal(got.Candidates[1].Pitch))
	// Ordinary user assignment deliberately remains shallow.
	shallow := got
	shallow.Candidates[1].Trial.Index = 23
	assert.Equal(t, 23, got.Candidates[1].Trial.Index)
}
