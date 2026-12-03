package harmony_test

import (
	"slices"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pcset"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func structuresOfKind(got *harmony.Analysis, kind string) []harmony.Structure {
	var structures []harmony.Structure
	for _, structure := range got.Structures {
		if structure.Kind == kind {
			structures = append(structures, structure)
		}
	}
	return structures
}

func requireStructure(t *testing.T, got *harmony.Analysis, kind string, group int) harmony.Structure {
	t.Helper()

	index := slices.IndexFunc(got.Structures, func(s harmony.Structure) bool {
		return s.Kind == kind && s.Group == group
	})
	require.NotEqual(t, -1, index, "missing %s for group %d in %v", kind, group, got.Structures)
	return got.Structures[index]
}

func TestHarmonyIntervalAndStructuralRows(t *testing.T) {
	t.Parallel()

	type row struct {
		kind    string
		indices []int
	}
	cases := []struct {
		name, pitches string
		indices       []int
		gaps          []harmony.Gap
		rows          []row
	}{
		{
			"perfect_fourths", "B♭3 C3 F3", []int{1, 2, 0},
			[]harmony.Gap{{Steps: 3, Semitones: 5}, {Steps: 3, Semitones: 5}},
			[]row{{"quartal", []int{1, 2, 0}}, {"mirror", []int{1, 2, 0}}},
		},
		{
			"fourths_displaced", "B♭3 C4 F4", []int{0, 1, 2},
			[]harmony.Gap{{Steps: 1, Semitones: 2}, {Steps: 3, Semitones: 5}},
			[]row{{"quartal", []int{1, 2, 0}}},
		},
		{
			"augmented_fourth_above", "B4 C4 F4", []int{1, 2, 0},
			[]harmony.Gap{{Steps: 3, Semitones: 5}, {Steps: 3, Semitones: 6}},
			[]row{{"quartal", []int{1, 2, 0}}},
		},
		{
			"augmented_fourth_below", "F♯4 B4 C4", []int{2, 0, 1},
			[]harmony.Gap{{Steps: 3, Semitones: 6}, {Steps: 3, Semitones: 5}},
			[]row{{"quartal", []int{2, 0, 1}}},
		},
		{
			"fifths", "D4 C3 G3", []int{1, 2, 0},
			[]harmony.Gap{{Steps: 4, Semitones: 7}, {Steps: 4, Semitones: 7}},
			[]row{{"quintal", []int{1, 2, 0}}, {"mirror", []int{1, 2, 0}}},
		},
		{
			"two_whole_steps", "E4 C4 D4", []int{1, 2, 0},
			[]harmony.Gap{{Steps: 1, Semitones: 2}, {Steps: 1, Semitones: 2}},
			[]row{{"secundal", []int{1, 2, 0}}, {"cluster", []int{1, 2, 0}}, {"mirror", []int{1, 2, 0}}},
		},
		{
			"whole_and_half_step", "E♭4 C4 D4", []int{1, 2, 0},
			[]harmony.Gap{{Steps: 1, Semitones: 2}, {Steps: 1, Semitones: 1}},
			[]row{{"secundal", []int{1, 2, 0}}, {"cluster", []int{1, 2, 0}}},
		},
		{
			"chromatic_half_step", "D4 E♭4 C4 D♭4", []int{2, 3, 0, 1},
			[]harmony.Gap{{Steps: 1, Semitones: 1}, {Steps: 0, Semitones: 1}, {Steps: 1, Semitones: 1}},
			[]row{{"cluster", []int{2, 3, 0, 1}}, {"mirror", []int{2, 3, 0, 1}}},
		},
		{
			"mixed_intervals", "A4 C4 E♭4", []int{1, 2, 0},
			[]harmony.Gap{{Steps: 2, Semitones: 3}, {Steps: 3, Semitones: 6}},
			nil,
		},
		{
			"unison_representative", "D♭4 C♯4 E4 C♯4", []int{1, 2},
			[]harmony.Gap{{Steps: 2, Semitones: 3}},
			nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := readVertical(t, tc.pitches)
			require.NotEmpty(t, got.Structures)
			assert.Equal(t, "intervals", got.Structures[0].Kind)
			assert.Equal(t, tc.indices, got.Structures[0].Indices)
			assert.Equal(t, tc.gaps, got.Structures[0].Gaps)
			for index, want := range tc.rows {
				s := requireStructure(t, got, want.kind, 0)
				assert.Equal(t, want.indices, s.Indices)
				if want.kind == "cluster" || want.kind == "mirror" {
					assert.Equal(t, tc.gaps, s.Gaps)
				}
				if index > 0 {
					assert.Less(t, structureIndex(got, tc.rows[index-1].kind), structureIndex(got, want.kind))
				}
			}
			if tc.rows == nil {
				assert.Len(t, got.Structures, 1)
			}
		})
	}

	fourths := requireStructure(t, readVertical(t, "B♭3 C3 F3"), "quartal", 0)
	assert.ElementsMatch(t, []spelling.Spelling{spelling.C(), spelling.F(), spelling.BFlat()}, fourths.Roots)
}

func structureIndex(got *harmony.Analysis, kind string) int {
	return slices.IndexFunc(got.Structures, func(s harmony.Structure) bool { return s.Kind == kind })
}

func TestHarmonyQuintalRowPreservesRepeatedPitchClass(t *testing.T) {
	t.Parallel()

	tones := writtenTones(t, "C3 G3 D4 A4 E5 B5 F♯6 C♯7 G♯7 D♯8 A♯8 E♯9")
	// Written B sharp 9 sounds in positional octave 10, like C10.
	last := note.MustFromWrittenASPN(settings.Standard(), spelling.BSharp(), 9, cents.Zero())
	require.Equal(t, 10, last.MustASPN())
	tones = append(tones, harmony.Tone{Note: last})
	got := harmony.MustAnalyze(system.Traditional(), tones...)
	wantIndices := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	assert.Len(t, got.Tones, len(wantIndices))
	assert.True(t, got.Classes.Equal(pcset.MustNew(12, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11)))
	assert.Empty(t, got.Readings)

	intervals := requireStructure(t, got, "intervals", 0)
	assert.Equal(t, wantIndices, intervals.Indices)
	assert.Equal(t, slices.Repeat([]harmony.Gap{{Steps: 4, Semitones: 7}}, 12), intervals.Gaps)
	quintal := requireStructure(t, got, "quintal", 0)
	assert.Equal(t, wantIndices, quintal.Indices)
}

func TestHarmonyClusterUsesContiguousRegister(t *testing.T) {
	t.Parallel()

	got := readVertical(t, "F5 C4 G5 D4 A5 E4")
	clusters := structuresOfKind(got, "cluster")
	require.Len(t, clusters, 2)
	assert.Equal(t, []int{1, 3, 5}, clusters[0].Indices)
	assert.Equal(t, []int{0, 2, 4}, clusters[1].Indices)
	assert.True(t, got.Classes.Equal(pcset.MustNew(12, 0, 2, 4, 5, 7, 9)))
	assert.Empty(t, structuresOfKind(readVertical(t, "C4 D4 E5"), "cluster"))
}

func TestHarmonyGroupAnalysisAndIndependentResults(t *testing.T) {
	t.Parallel()

	sys := system.Traditional()
	input := writtenTones(t, "D♭5 G4 A♭5 C4 F5 E4")
	baseline := harmony.MustAnalyze(sys, input...)
	assert.Empty(t, structuresOfKind(baseline, "component"))
	assert.Empty(t, structuresOfKind(baseline, "polychord"))
	for i := range input {
		if i%2 == 0 {
			input[i].Group = 2
		} else {
			input[i].Group = 1
		}
	}
	got := harmony.MustAnalyze(sys, input...)
	major := requireStructure(t, got, "component", 1)
	assert.ElementsMatch(t, []int{1, 3, 5}, major.Indices)
	assert.Equal(t, "C", requireReading(t, major.Readings, "triad-major", "C").Symbol)
	flat := requireStructure(t, got, "component", 2)
	assert.ElementsMatch(t, []int{0, 2, 4}, flat.Indices)
	assert.Equal(t, "D♭", requireReading(t, flat.Readings, "triad-major", "D♭").Symbol)
	polychord := requireStructure(t, got, "polychord", 0)
	assert.ElementsMatch(t, []int{0, 1, 2, 3, 4, 5}, polychord.Indices)
	assert.True(t, got.Classes.Equal(baseline.Classes))
	assert.Equal(t, []int{3}, got.BassIndices)

	local := slices.Clone(input)
	fromLocal := harmony.MustAnalyze(sys, local...)
	local[0] = harmony.Tone{}
	assert.Equal(t, input, fromLocal.Tones)

	for _, name := range []string{"first_reader", "second_reader"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			result := harmony.MustAnalyze(sys, input...)
			require.Equal(t, got, result)
			result.Tones[0] = harmony.Tone{}
			result.BassIndices[0] = -1
			group := requireStructure(t, result, "component", 2)
			group.Indices[0] = -1
			requireReading(t, group.Readings, "triad-major", "D♭").Present[0] = harmony.Member{}
			result.Structures[0].Gaps[0] = harmony.Gap{}

			again := harmony.MustAnalyze(sys, input...)
			assert.Equal(t, input, again.Tones)
			assert.Equal(t, []int{3}, again.BassIndices)
			flat := requireStructure(t, again, "component", 2)
			assert.ElementsMatch(t, []int{0, 2, 4}, flat.Indices)
			expected := harmonicMembers("D♭ F A♭", []int{1, 3, 5})
			assert.Equal(t, expected, requireReading(t, flat.Readings, "triad-major", "D♭").Present)
			require.NotEmpty(t, again.Structures[0].Gaps)
			assert.Equal(t, harmony.Gap{Steps: 2, Semitones: 4}, again.Structures[0].Gaps[0])
		})
	}
}
