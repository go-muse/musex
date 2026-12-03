package harmony_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func harmonicSpelling(name string) spelling.Spelling {
	return spelling.MustParse(strings.NewReplacer("♭♭", "-2", "♯♯", "+2", "♭", "-1", "♯", "+1").Replace(name))
}

func writtenTones(t *testing.T, pitches string) []harmony.Tone {
	t.Helper()

	fields := strings.Fields(pitches)
	tones := make([]harmony.Tone, 0, len(fields))
	for _, field := range fields {
		name, register := field[:len(field)-1], field[len(field)-1:]
		octave, err := strconv.Atoi(register)
		require.NoError(t, err)
		tones = append(tones, harmony.Tone{
			Note: note.MustFromASPN(harmonicSpelling(name), octave, cents.Zero(), nil),
		})
	}
	return tones
}

func harmonicMembers(names string, degrees []int) []harmony.Member {
	result := make([]harmony.Member, 0, len(degrees))
	for i, name := range strings.Fields(names) {
		result = append(result, harmony.Member{Degree: degrees[i], Name: harmonicSpelling(name)})
	}
	return result
}

func readVertical(t *testing.T, pitches string) *harmony.Analysis {
	t.Helper()

	analysis, err := harmony.Analyze(system.Traditional(), writtenTones(t, pitches)...)
	require.NoError(t, err)
	require.NotNil(t, analysis)
	return analysis
}

func hasReading(kind, root string) func(harmony.Reading) bool {
	name := harmonicSpelling(root)
	return func(reading harmony.Reading) bool {
		return reading.Kind == kind && reading.Root.Equal(name)
	}
}

func requireReading(t *testing.T, readings []harmony.Reading, kind, root string) harmony.Reading {
	t.Helper()

	index := slices.IndexFunc(readings, hasReading(kind, root))
	require.NotEqual(t, -1, index, "missing %s from %s in %v", kind, root, readings)
	return readings[index]
}

func TestHarmonyCatalog(t *testing.T) {
	t.Parallel()

	triad := []int{1, 3, 5}
	seventh := []int{1, 3, 5, 7}
	ninth := []int{1, 3, 5, 7, 9}
	quartal := []int{1, 4, 7}
	secundal := []int{1, 2, 3}
	cases := []struct {
		kind, pitches, members, symbol string
		degrees                        []int
	}{
		{"triad-major", "C4 E4 G4", "C E G", "C", triad},
		{"triad-minor", "C4 E♭4 G4", "C E♭ G", "Cm", triad},
		{"triad-diminished", "C4 E♭4 G♭4", "C E♭ G♭", "Cdim", triad},
		{"triad-augmented", "C4 E4 G♯4", "C E G♯", "Caug", triad},
		{"seventh-major-minor", "C4 E4 G4 B♭4", "C E G B♭", "C7", seventh},
		{"seventh-minor-minor", "C4 E♭4 G4 B♭4", "C E♭ G B♭", "Cm7", seventh},
		{"seventh-half-diminished", "C4 E♭4 G♭4 B♭4", "C E♭ G♭ B♭", "Cø7", seventh},
		{"seventh-diminished", "C4 E♭4 G♭4 B♭♭4", "C E♭ G♭ B♭♭", "C°7", seventh},
		{"seventh-major-major", "C4 E4 G4 B4", "C E G B", "Cmaj7", seventh},
		{"seventh-minor-major", "C4 E♭4 G4 B4", "C E♭ G B", "Cm(maj7)", seventh},
		{"seventh-augmented-major", "C4 E4 G♯4 B4", "C E G♯ B", "C 7< 5<", seventh},
		{"ninth-1", "C4 E4 G4 B4 D5", "C E G B D", "C 9 7<", ninth},
		{"ninth-2", "C4 E4 G4 B♭4 D5", "C E G B♭ D", "C9", ninth},
		{"ninth-3", "C4 E4 G4 B♭4 D♭5", "C E G B♭ D♭", "C 9>", ninth},
		{"ninth-4", "C4 E♭4 G4 B4 D5", "C E♭ G B D", "c 9 7<", ninth},
		{"ninth-5", "C4 E♭4 G4 B♭4 D5", "C E♭ G B♭ D", "c 9", ninth},
		{"ninth-6", "C4 E♭4 G4 B♭4 D♭5", "C E♭ G B♭ D♭", "", ninth},
		{"ninth-7", "C4 E♭4 G♭4 B♭4 D5", "C E♭ G♭ B♭ D", "c 9 7 5>", ninth},
		{"ninth-8", "C4 E♭4 G♭4 B♭4 D♭5", "C E♭ G♭ B♭ D♭", "", ninth},
		{"ninth-9", "C4 E♭4 G♭4 B♭♭4 D♭5", "C E♭ G♭ B♭♭ D♭", "c 9> 7> 5>", ninth},
		{"ninth-10", "C4 E4 G♯4 B4 D5", "C E G♯ B D", "C 9 7< 5<", ninth},
		{"ninth-11", "C4 E4 G♯4 B4 D♯5", "C E G♯ B D♯", "C 9< 7< 5<", ninth},
		{"ninth-12", "C4 E4 G4 B4 D♯5", "C E G B D♯", "C 9< 7<", ninth},
		{"added-sixth", "C4 E4 G4 A4", "C E G A", "C6", []int{1, 3, 5, 6}},
		{"added-ninth", "C4 E4 G4 D5", "C E G D", "Cadd9", []int{1, 3, 5, 9}},
		{"added-second", "C4 D4 E4 G4", "C D E G", "Cadd2", []int{1, 2, 3, 5}},
		{"sus4", "C4 F4 G4", "C F G", "Csus4", []int{1, 4, 5}},
		{"sus2", "C4 D4 G4", "C D G", "Csus2", []int{1, 2, 5}},
		{"power", "C4 G4", "C G", "C5", []int{1, 5}},
		{"dominant-thirteenth", "C4 E4 G4 B♭4 D5 F5 A5", "C E G B♭ D F A", "C13", []int{1, 3, 5, 7, 9, 11, 13}},
		{"quartal-seventh-minor", "C4 F4 B♭4", "C F B♭", "", quartal},
		{"quartal-seventh-major", "C4 F4 B4", "C F B", "", quartal},
		{"quartal-tenth-minor", "C4 F4 B♭4 E♭5", "C F B♭ E♭", "", []int{1, 4, 7, 10}},
		{"quartal-seventh-major-ap", "C4 F♯4 B4", "C F♯ B", "", quartal},
		{"quartal-perfect-5", "C4 F4 B♭4 E♭5 A♭5", "C F B♭ E♭ A♭", "", []int{1, 4, 7, 10, 13}},
		{"quintal-two-fifths", "C4 G4 D5", "C G D", "", []int{1, 5, 9}},
		{"secundal-major-major", "C4 D4 E4", "C D E", "", secundal},
		{"secundal-major-minor", "C4 D4 E♭4", "C D E♭", "", secundal},
		{"secundal-minor-major", "C4 D♭4 E♭4", "C D♭ E♭", "", secundal},
		{"secundal-minor-minor", "C4 D♭4 E♭♭4", "C D♭ E♭♭", "", secundal},
		{"dominant-eleventh", "C4 E4 G4 B♭4 D5 F5", "C E G B♭ D F", "C11", []int{1, 3, 5, 7, 9, 11}},
		{"sixth-ninth", "C4 E4 G4 A4 D5", "C E G A D", "C6/9", []int{1, 3, 5, 6, 9}},
		{"dominant-sus4", "C4 F4 G4 B♭4", "C F G B♭", "C7sus", []int{1, 4, 5, 7}},
		{"tertian", "C4 E♭4 G4 B♭4 D5 F5", "C E♭ G B♭ D F", "", []int{1, 3, 5, 7, 9, 11}},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()

			got := readVertical(t, tc.pitches)
			reading := requireReading(t, got.Readings, tc.kind, "C")
			assert.Equal(t, spelling.C(), reading.Bass)
			assert.Zero(t, reading.Inversion)
			assert.Empty(t, reading.Missing)
			assert.Equal(t, harmonicMembers(tc.members, tc.degrees), reading.Present)
			assert.Equal(t, tc.symbol, reading.Symbol)
			if tc.kind != "tertian" {
				assert.False(t, slices.ContainsFunc(got.Readings, hasReading("tertian", "C")),
					"a known form at the same root must not be repeated as unnamed tertian")
			}
		})
	}
}

func TestHarmonyAlteredDominants(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ kind, pitches, members string }{
		{"dominant-flat-fifth", "C4 E4 G♭4 B♭4", "C E G♭ B♭"},
		{"dominant-sharp-fifth", "C4 E4 G♯4 B♭4", "C E G♯ B♭"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()

			reading := requireReading(t, readVertical(t, tc.pitches).Readings, tc.kind, "C")
			assert.Empty(t, reading.Missing)
			assert.Empty(t, reading.Symbol)
			assert.Equal(t, harmonicMembers(tc.members, []int{1, 3, 5, 7}), reading.Present)
		})
	}
}
