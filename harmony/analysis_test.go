package harmony_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pcset"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHarmonyReadingsPreserveRegisterSpellingAndOrder(t *testing.T) {
	t.Parallel()

	sys := system.Traditional()
	input := writtenTones(t, "C5 G3 E3 C4 E3 F♭3")
	result := harmony.MustAnalyze(sys, input...)
	assert.Equal(t, input, result.Tones)
	assert.Equal(t, []int{2, 4, 5}, result.BassIndices)
	assert.True(t, result.Classes.Equal(pcset.MustNew(12, 0, 4, 7)))
	assert.False(t, slices.ContainsFunc(result.Readings, hasReading("triad-major", "C")),
		"an extra enharmonic spelling remains a separate member")

	doubled := harmony.MustAnalyze(sys, input[:5]...)
	reading := requireReading(t, doubled.Readings, "triad-major", "C")
	assert.Equal(t, "C/E", reading.Symbol)
	assert.Equal(t, spelling.E(), reading.Bass)
	assert.Equal(t, 1, reading.Inversion)
	assert.Equal(t, harmonicMembers("C E G", []int{1, 3, 5}), reading.Present)
	assert.Empty(t, reading.Missing)
	assert.Equal(t, []int{2, 4}, doubled.BassIndices)
	simple := readVertical(t, "E3 G3 C4")
	assert.Equal(t, doubled.Readings, simple.Readings)

	c6 := readVertical(t, "C3 E3 G3 A3")
	require.GreaterOrEqual(t, len(c6.Readings), 2)
	assert.Equal(t, "C6", c6.Readings[0].Symbol)
	assert.Equal(t, "Am7/C", c6.Readings[1].Symbol)
	assert.Empty(t, c6.Readings[0].Missing)
	assert.Empty(t, c6.Readings[1].Missing)
	assert.Equal(t, spelling.A(), c6.Readings[1].Root)
	assert.Equal(t, 1, c6.Readings[1].Inversion)
	assert.Equal(t, c6.Readings, readVertical(t, "A3 E3 C3 G3").Readings)
	g7 := requireReading(t, readVertical(t, "B2 D3 F3 G3").Readings, "seventh-major-minor", "G")
	assert.Equal(t, "G7/B", g7.Symbol)
	assert.Equal(t, 1, g7.Inversion)

	added := readVertical(t, "D5 C4 D4 E4 G4")
	assert.Equal(t, "Cadd2", requireReading(t, added.Readings, "added-second", "C").Symbol)
	assert.Equal(t, "Cadd9", requireReading(t, added.Readings, "added-ninth", "C").Symbol)
	assert.False(t, slices.ContainsFunc(added.Readings, hasReading("ninth-2", "C")))
	assert.False(t, slices.ContainsFunc(readVertical(t, "C4 E4 G4 D5").Readings, hasReading("added-second", "C")))

	sharp := requireReading(t, readVertical(t, "E♯3 G♯3 C♯4").Readings, "triad-major", "C♯")
	assert.Equal(t, "C♯/E♯", sharp.Symbol)
	large := requireReading(t, readVertical(t, "C+34 E+34 G+34").Readings, "triad-major", "C+3")
	assert.Equal(t, "C(+3)", large.Symbol)
}

func TestHarmonyAddedToneRegisterWithThirdInBass(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, pitches       string
		kind, other, symbol string
		members             string
		degrees             []int
	}{
		{"second_above_root", "E3 G3 C4 D4", "added-second", "added-ninth", "Cadd2/E", "C D E G", []int{1, 2, 3, 5}},
		{"ninth_above_root", "E3 G3 C4 D5", "added-ninth", "added-second", "Cadd9/E", "C E G D", []int{1, 3, 5, 9}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := readVertical(t, tc.pitches)
			reading := requireReading(t, got.Readings, tc.kind, "C")
			assert.Equal(t, tc.symbol, reading.Symbol)
			assert.Equal(t, spelling.E(), reading.Bass)
			assert.Equal(t, harmonicMembers(tc.members, tc.degrees), reading.Present)
			assert.Empty(t, reading.Missing)
			assert.False(t, slices.ContainsFunc(got.Readings, hasReading(tc.other, "C")))
		})
	}
}

func TestHarmonyKnownOmissions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, pitches, kind, present, missing string
		degrees, absent                       []int
	}{
		{"fifth_optional", "C3 E3 B♭3", "seventh-major-minor", "C E B♭", "G", []int{1, 3, 7}, []int{5}},
		{"third_optional_in_seventh", "C3 G3 B♭3", "seventh-major-minor", "C G B♭", "E", []int{1, 5, 7}, []int{3}},
		{"root_required", "E3 G3 B♭3", "seventh-major-minor", "", "", nil, nil},
		{"seventh_required", "C3 E3 G3", "seventh-major-minor", "", "", nil, nil},
		{"one_omission_in_seventh", "C3 B♭3", "seventh-major-minor", "", "", nil, nil},
		{"extra_spelling", "C3 E3 B♭3 F♯4", "seventh-major-minor", "", "", nil, nil},
		{"extended_full", "C3 E3 G3 B♭3 D4", "ninth-2", "C E G B♭ D", "", []int{1, 3, 5, 7, 9}, nil},
		{"extension_required", "C3 E3 G3 B♭3", "ninth-2", "", "", nil, nil},
		{"extended_seventh_required", "C3 E3 G3 D4", "ninth-2", "", "", nil, nil},
		{"third_required_in_ninth", "C3 G3 B♭3 D4", "ninth-2", "", "", nil, nil},
		{"eleventh_permits_third_and_fifth", "C3 B♭3 D4 F4", "dominant-eleventh", "C B♭ D F", "E G", []int{1, 7, 9, 11}, []int{3, 5}},
		{"thirteenth_without_eleventh_requires_third", "C3 G3 B♭3 D4 A4", "dominant-thirteenth", "", "", nil, nil},
		{"thirteenth_with_eleventh_permits_third", "C3 B♭3 F4 A4", "dominant-thirteenth", "C B♭ F A", "E G D", []int{1, 7, 11, 13}, []int{3, 5, 9}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := readVertical(t, tc.pitches)
			if tc.present == "" {
				assert.False(t, slices.ContainsFunc(got.Readings, hasReading(tc.kind, "C")))
				return
			}
			reading := requireReading(t, got.Readings, tc.kind, "C")
			assert.Equal(t, harmonicMembers(tc.present, tc.degrees), reading.Present)
			assert.Equal(t, harmonicMembers(tc.missing, tc.absent), append([]harmony.Member{}, reading.Missing...))
		})
	}
	// The seventh remains the fourth member when its third is absent.
	inverted := requireReading(t, readVertical(t, "B♭2 C3 G3").Readings, "seventh-major-minor", "C")
	assert.Equal(t, 3, inverted.Inversion)
}

func TestHarmonyExternalBass(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, pitches string
		flags         []int
		wantError     error
		wantReading   bool
	}{
		{"marked_lower_note", "G4 F♯2 C4 E4", []int{1}, nil, true},
		{"unmarked_octave_duplicate", "G4 F♯2 C4 E4 F♯3", []int{1}, nil, true},
		{"both_octaves_marked", "G4 F♯2 C4 E4 F♯3", []int{1, 4}, nil, true},
		{"unmarked_lower_note", "G4 F♯2 C4 E4", nil, nil, false},
		{"enharmonic_remains_in_upper_vertical", "G4 F♯2 C4 E4 G♭3", []int{1}, nil, false},
		{"marked_note_above_bass", "G4 F♯3 C4 E4 D2", []int{1}, harmony.ErrInvalidBass, false},
		{"different_marked_spellings", "G4 F♯2 C4 E4 G♭2", []int{1, 4}, harmony.ErrInvalidBass, false},
		{"no_upper_vertical", "F♯2 F♯3", []int{0}, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			input := writtenTones(t, tc.pitches)
			for _, index := range tc.flags {
				input[index].ExternalBass = true
			}
			got, err := harmony.Analyze(system.Traditional(), input...)
			if tc.wantError != nil {
				require.ErrorIs(t, err, tc.wantError)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, input, got.Tones)
			if !tc.wantReading {
				assert.False(t, slices.ContainsFunc(got.Readings, hasReading("triad-major", "C")))
				return
			}
			assert.Equal(t, []int{1}, got.BassIndices)
			assert.True(t, got.Classes.Equal(pcset.MustNew(12, 0, 4, 6, 7)))
			reading := requireReading(t, got.Readings, "triad-major", "C")
			assert.Equal(t, "C/F♯", reading.Symbol)
			assert.Equal(t, spelling.FSharp(), reading.Bass)
			assert.Equal(t, -1, reading.Inversion)
			assert.Empty(t, reading.Missing)
			assert.Equal(t, harmonicMembers("C E G", []int{1, 3, 5}), reading.Present)
			intervals := requireStructure(t, got, "intervals", 0)
			assert.Equal(t, 1, intervals.Indices[0])
		})
	}
}

func TestHarmonyEmptyAndErrors(t *testing.T) {
	t.Parallel()

	sys := system.Traditional()
	for _, tc := range []struct {
		name, pitches string
		bass          []int
		classes       pcset.Set
	}{
		{"empty", "", nil, pcset.MustNew(12)},
		{"one_note", "C4", []int{0}, pcset.MustNew(12, 0)},
		{"one_sounding_height", "D♭4 C♯4 D♭4", []int{1, 0, 2}, pcset.MustNew(12, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := readVertical(t, tc.pitches)
			assert.Len(t, result.Tones, len(strings.Fields(tc.pitches)))
			assert.ElementsMatch(t, tc.bass, result.BassIndices)
			if len(tc.bass) != 0 {
				assert.Equal(t, tc.bass, result.BassIndices)
			}
			assert.True(t, result.Classes.Equal(tc.classes))
			assert.Empty(t, result.Readings)
			assert.Empty(t, result.Structures)
		})
	}

	fractional := note.MustFromASPN(spelling.MustParse("C+1/2"), 4, cents.Zero(), nil)
	detuned := note.MustFromASPN(spelling.C(), 4, cents.MustFromInt(1), nil)
	missingOctave := note.MustFromSpelling(spelling.C(), cents.Zero(), nil)
	top := note.MustFromASPN(spelling.C(), math.MaxInt/2+1, cents.Zero(), nil)
	bottom := note.MustFromASPN(spelling.E(), math.MinInt/2, cents.Zero(), nil)
	for _, tc := range []struct {
		name   string
		system *system.System
		tones  []harmony.Tone
		want   error
	}{
		{"nil_system", nil, []harmony.Tone{{Group: -1}}, harmony.ErrUnsupportedPitch},
		{"other_layout", system.Fokker31(), nil, harmony.ErrUnsupportedPitch},
		{"negative_group_first", sys, []harmony.Tone{{Group: -1}}, harmony.ErrInvalidGroup},
		{"zero_note", sys, []harmony.Tone{{}, {Group: -1}}, harmony.ErrInvalidTone},
		{"unknown_octave", sys, []harmony.Tone{{Note: missingOctave}}, harmony.ErrInvalidTone},
		{"fractional", sys, []harmony.Tone{{Note: fractional}}, harmony.ErrUnsupportedPitch},
		{"nonzero_cents", sys, []harmony.Tone{{Note: detuned}}, harmony.ErrUnsupportedPitch},
		{"range", sys, []harmony.Tone{{Note: top}, {Note: bottom}}, harmony.ErrRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := harmony.Analyze(tc.system, tc.tones...)
			require.ErrorIs(t, err, tc.want)
			assert.Nil(t, got)
			assert.PanicsWithError(t, err.Error(), func() { harmony.MustAnalyze(tc.system, tc.tones...) })
		})
	}
}
