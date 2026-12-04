package harmony_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tonalReferences(names string) [7]spelling.Spelling {
	var result [7]spelling.Spelling
	for i, name := range strings.Fields(names) {
		result[i] = harmonicSpelling(name)
	}
	return result
}

func TestTonalContextReferences(t *testing.T) {
	t.Parallel()

	cases := []struct{ tonic, mode, refs string }{
		{"C", "ionian", "C D E F G A B"},
		{"F", "ionian", "F G A B♭ C D E"},
		{"A", "aeolian", "A B C D E F G"},
		{"A", "harmonic-minor", "A B C D E F G♯"},
		{"A", "melodic-minor", "A B C D E F♯ G♯"},
		{"C", "harmonic-major", "C D E F G A♭ B"},
		{"G♯", "harmonic-minor", "G♯ A♯ B C♯ D♯ E F♯♯"},
	}
	for _, tc := range cases {
		t.Run(tc.tonic+"_"+tc.mode, func(t *testing.T) {
			t.Parallel()

			tonic, scale := harmonicSpelling(tc.tonic), mode.MustFromCode(tc.mode)
			want := tonalReferences(tc.refs)
			ctx, err := harmony.NewTonalContext(tonic, scale)
			require.NoError(t, err)
			assert.True(t, ctx.IsValid())
			assert.Equal(t, want, ctx.References())

			rebuilt, err := mode.ClosedFromDegreeIntervals(scale.DegreeIntervals(), interval.MustParse("P8"))
			require.NoError(t, err)
			equivalent := harmony.MustNewTonalContext(tonic, rebuilt)
			assert.True(t, ctx.Equal(equivalent))
			assert.Equal(t, "same references", map[harmony.TonalContext]string{ctx: "same references"}[equivalent])
			assert.False(t, ctx.Equal(harmony.TonalContext{}))

			refs := ctx.References()
			refs[0] = spelling.Spelling{}
			assert.NotEqual(t, refs, ctx.References())
			assert.Equal(t, want, ctx.References())
		})
	}
}

func TestTonalContextConstructionErrors(t *testing.T) {
	t.Parallel()

	major := mode.MustFromCode("ionian")
	pentatonic := mode.MustFromCode("pentatonic-major")
	open, err := mode.OpenFromDegreeIntervals(major.DegreeIntervals())
	require.NoError(t, err)
	nonOctave, err := mode.ClosedFromDegreeIntervals(major.DegreeIntervals(), interval.MustParse("P15"))
	require.NoError(t, err)
	intervals := major.DegreeIntervals()
	intervals[3] = interval.MustParse("A3")
	repeated, err := mode.ClosedFromDegreeIntervals(intervals, interval.MustParse("P8"))
	require.NoError(t, err)
	intervals[4] = interval.MustFromDeviation(5, alteration.MustFromFraction(1, 2))
	fractional, err := mode.ClosedFromDegreeIntervals(intervals, interval.MustParse("P8"))
	require.NoError(t, err)

	cases := []struct {
		name  string
		tonic spelling.Spelling
		scale mode.Mode
		want  error
	}{
		{"missing_tonic_precedes_missing_mode", spelling.Spelling{}, mode.Mode{}, harmony.ErrInvalidTonic},
		{"fractional_tonic", spelling.MustNew(letter.C, alteration.MustFromFraction(1, 2)), major, harmony.ErrInvalidTonic},
		{"missing_mode", spelling.C(), mode.Mode{}, harmony.ErrModeSize},
		{"only_five_degrees", spelling.C(), pentatonic, harmony.ErrModeSize},
		{"open_seven_degrees", spelling.C(), open, harmony.ErrModeCycle},
		{"double_octave_cycle", spelling.C(), nonOctave, harmony.ErrModeCycle},
		{"repeated_reference_letter", spelling.C(), repeated, harmony.ErrDegreeSpelling},
		{"fractional_reference_precedes_repeated_letters", spelling.C(), fractional, harmony.ErrFractionalReference},
		{"reference_above_spelling_range", spelling.MustNew(letter.G, alteration.MustFromInt(alteration.MaxMagnitude)), major, harmony.ErrRange},
		{"reference_below_spelling_range", spelling.MustNew(letter.F, alteration.MustFromInt(-alteration.MaxMagnitude)), major, harmony.ErrRange},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := harmony.NewTonalContext(tc.tonic, tc.scale)
			require.ErrorIs(t, err, tc.want)
			assert.True(t, got.Equal(harmony.TonalContext{}))
			assert.PanicsWithError(t, err.Error(), func() {
				harmony.MustNewTonalContext(tc.tonic, tc.scale)
			})
		})
	}
}

func TestTonalContextInterpretsRecognizedReadings(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, pitches, kind, root, tonic, scale, reference, roman string
		number, alter, inversion                                  int
	}{
		{"C_over_E_in_C", "E3 G3 C4", "triad-major", "C", "C", "ionian", "C", "I6", 1, 0, 1},
		{"C_over_E_in_F", "E3 G3 C4", "triad-major", "C", "F", "ionian", "C", "V6", 5, 0, 1},
		{"harmonic_minor_leading_tone", "G♯3 B3 D4 F4", "seventh-diminished", "G♯", "A", "harmonic-minor", "G♯", "vii°7", 7, 0, 0},
		{"natural_minor_raised_seventh", "G♯3 B3 D4 F4", "seventh-diminished", "G♯", "A", "aeolian", "G", "♯vii°7", 7, 1, 0},
		{"raised_fourth", "F♯3 A♯3 C♯4", "triad-major", "F♯", "C", "ionian", "F", "♯IV", 4, 1, 0},
		{"lowered_fifth", "G♭3 B♭3 D♭4", "triad-major", "G♭", "C", "ionian", "G", "♭V", 5, -1, 0},
		{"second_inversion_of_dominant_seventh", "G3 B♭3 C4 E4", "seventh-major-minor", "C", "C", "ionian", "C", "I4/3", 1, 0, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			original := requireReading(t, readVertical(t, tc.pitches).Readings, tc.kind, tc.root)
			require.Equal(t, tc.inversion, original.Inversion)
			ctx := harmony.MustNewTonalContext(harmonicSpelling(tc.tonic), mode.MustFromCode(tc.scale))
			got, err := ctx.Interpret(original)
			require.NoError(t, err)
			assert.Equal(t, original, got.Reading)
			assert.Equal(t, harmony.RootDegree{
				Number: tc.number, Reference: harmonicSpelling(tc.reference), Alter: tc.alter,
			}, got.Degree)
			assert.Equal(t, tc.roman, got.Roman)
		})
	}
}

func TestTonalContextKeepsIndependentReadings(t *testing.T) {
	t.Parallel()

	ctx := harmony.MustNewTonalContext(spelling.C(), mode.MustFromCode("ionian"))
	analysis := readVertical(t, "C3 E3 G3 A3")
	sixth := requireReading(t, analysis.Readings, "added-sixth", "C")
	minor := requireReading(t, analysis.Readings, "seventh-minor-minor", "A")
	for _, tc := range []struct {
		input  harmony.Reading
		symbol string
		degree harmony.RootDegree
		roman  string
	}{
		{sixth, "C6", harmony.RootDegree{Number: 1, Reference: spelling.C()}, ""},
		{minor, "Am7/C", harmony.RootDegree{Number: 6, Reference: spelling.A()}, "vi6/5"},
	} {
		got, err := ctx.Interpret(tc.input)
		require.NoError(t, err)
		assert.Equal(t, tc.symbol, got.Reading.Symbol)
		assert.Equal(t, tc.input, got.Reading)
		assert.Equal(t, tc.degree, got.Degree)
		assert.Equal(t, tc.roman, got.Roman)
	}

	assert.Empty(t, readVertical(t, "").Readings)
	withoutRoot := requireStructure(t, readVertical(t, "C4 C♯4 D4"), "cluster", 0)
	require.Empty(t, withoutRoot.Roots)
	degrees, err := ctx.StructureDegrees(withoutRoot)
	require.NoError(t, err)
	assert.Nil(t, degrees)

	tones := writtenTones(t, "E3 G3 C4 D♭4 F4 A♭4")
	for i := range tones {
		tones[i].Group = i/3 + 1
	}
	grouped := harmony.MustAnalyze(system.Traditional(), tones...)
	for _, tc := range []struct {
		group       int
		root, roman string
	}{
		{1, "C", "I6"},
		{2, "D♭", "♭II"},
	} {
		component := requireStructure(t, grouped, "component", tc.group)
		reading := requireReading(t, component.Readings, "triad-major", tc.root)
		got, err := ctx.Interpret(reading)
		require.NoError(t, err)
		assert.Equal(t, reading, got.Reading)
		assert.Equal(t, tc.roman, got.Roman)
	}
}

func TestTonalContextRomanKindsAndInversions(t *testing.T) {
	t.Parallel()

	ctx := harmony.MustNewTonalContext(spelling.C(), mode.MustFromCode("ionian"))
	cases := []struct{ kind, numeral string }{
		{"triad-major", "II"}, {"triad-minor", "ii"}, {"triad-diminished", "ii°"}, {"triad-augmented", "II+"},
		{"seventh-major-major", "II"}, {"seventh-major-minor", "II"}, {"seventh-minor-minor", "ii"},
		{"seventh-half-diminished", "iiø"}, {"seventh-diminished", "ii°"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()

			figures := []string{"", "6", "6/4"}
			if strings.HasPrefix(tc.kind, "seventh-") {
				figures = []string{"7", "6/5", "4/3", "4/2"}
			}
			for inversion, figure := range figures {
				input := harmony.Reading{Kind: tc.kind, Root: spelling.D(), Inversion: inversion, Symbol: "unparsed"}
				got, err := ctx.Interpret(input)
				require.NoError(t, err)
				assert.Equal(t, input, got.Reading)
				assert.Equal(t, tc.numeral+figure, got.Roman, "inversion %d", inversion)
			}
			tooHigh := harmony.Reading{Kind: tc.kind, Root: spelling.D(), Inversion: len(figures)}
			got, err := ctx.Interpret(tooHigh)
			require.NoError(t, err)
			assert.Equal(t, 2, got.Degree.Number)
			assert.Empty(t, got.Roman)
		})
	}
}

func TestTonalContextUnavailableRoman(t *testing.T) {
	t.Parallel()

	ctx := harmony.MustNewTonalContext(spelling.C(), mode.MustFromCode("ionian"))
	cases := []struct {
		name, kind, root string
		inversion        int
		degree           harmony.RootDegree
	}{
		{"unknown_inversion", "triad-major", "C", -1, harmony.RootDegree{Number: 1, Reference: spelling.C()}},
		{"other_negative_inversion", "triad-major", "C", -2, harmony.RootDegree{Number: 1, Reference: spelling.C()}},
		{"minor_major_seventh", "seventh-minor-major", "C", 0, harmony.RootDegree{Number: 1, Reference: spelling.C()}},
		{"augmented_major_seventh", "seventh-augmented-major", "C", 0, harmony.RootDegree{Number: 1, Reference: spelling.C()}},
		{"expanded_tertian", "dominant-eleventh", "F", 0, harmony.RootDegree{Number: 4, Reference: spelling.F()}},
		{"non_tertian", "quartal-pp", "C", 0, harmony.RootDegree{Number: 1, Reference: spelling.C()}},
		{"unknown_kind", "unlisted", "C", 0, harmony.RootDegree{Number: 1, Reference: spelling.C()}},
		{"raised_twice", "triad-major", "C♯♯", 0, harmony.RootDegree{Number: 1, Reference: spelling.C(), Alter: 2}},
		{"lowered_twice", "triad-major", "D♭♭", 0, harmony.RootDegree{Number: 2, Reference: spelling.D(), Alter: -2}},
		{"no_octave_reduction_of_alteration", "triad-major", "C+12", 0, harmony.RootDegree{Number: 1, Reference: spelling.C(), Alter: 12}},
		{"without_root", "triad-major", "", 0, harmony.RootDegree{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			input := harmony.Reading{Kind: tc.kind, Bass: spelling.E(), Inversion: tc.inversion, Symbol: "C/E"}
			if tc.root != "" {
				input.Root = harmonicSpelling(tc.root)
			}
			got, err := ctx.Interpret(input)
			require.NoError(t, err)
			assert.Equal(t, input, got.Reading)
			assert.Equal(t, tc.degree, got.Degree)
			assert.Empty(t, got.Roman)
		})
	}
}

func TestTonalContextReadingOwnershipAndErrors(t *testing.T) {
	t.Parallel()

	ctx := harmony.MustNewTonalContext(spelling.C(), mode.MustFromCode("ionian"))
	input := requireReading(t, readVertical(t, "E3 B♭3 C4").Readings, "seventh-major-minor", "C")
	require.NotEmpty(t, input.Missing)
	first, err := ctx.Interpret(input)
	require.NoError(t, err)
	second, err := ctx.Interpret(input)
	require.NoError(t, err)
	assert.Equal(t, "I6/5", first.Roman)
	require.Equal(t, input, first.Reading)
	require.Equal(t, input, second.Reading)

	first.Reading.Present[0] = harmony.Member{}
	first.Reading.Missing[0] = harmony.Member{}
	assert.NotEqual(t, first.Reading.Present, input.Present)
	assert.NotEqual(t, first.Reading.Missing, input.Missing)
	assert.Equal(t, input, second.Reading)
	input.Present[0] = harmony.Member{}
	input.Missing[0] = harmony.Member{}
	assert.NotEqual(t, input.Present, second.Reading.Present)
	assert.NotEqual(t, input.Missing, second.Reading.Missing)

	zero := harmony.TonalContext{}
	assert.False(t, zero.IsValid())
	assert.True(t, zero.Equal(harmony.TonalContext{}))
	assert.Equal(t, [7]spelling.Spelling{}, zero.References())
	fractional := spelling.MustNew(letter.C, alteration.MustFromFraction(1, 2))
	reading := harmony.Reading{Root: fractional}
	got, err := ctx.Interpret(reading)
	require.ErrorIs(t, err, harmony.ErrUnsupportedPitch)
	assert.Zero(t, got)
	got, err = zero.Interpret(reading)
	require.ErrorIs(t, err, harmony.ErrNoContext)
	assert.Zero(t, got)
}

func TestTonalContextStructureDegrees(t *testing.T) {
	t.Parallel()

	ctx := harmony.MustNewTonalContext(spelling.C(), mode.MustFromCode("ionian"))
	source := harmony.Structure{Roots: []spelling.Spelling{spelling.GFlat(), {}, spelling.FSharp(), spelling.GFlat()}}
	want := []harmony.RootDegree{
		{Number: 5, Reference: spelling.G(), Alter: -1}, {},
		{Number: 4, Reference: spelling.F(), Alter: 1}, {Number: 5, Reference: spelling.G(), Alter: -1},
	}
	first, err := ctx.StructureDegrees(source)
	require.NoError(t, err)
	second, err := ctx.StructureDegrees(source)
	require.NoError(t, err)
	require.Equal(t, want, first)
	first[0] = harmony.RootDegree{}
	assert.Equal(t, spelling.GFlat(), source.Roots[0])
	assert.Equal(t, want, second)

	source.Roots[1] = spelling.MustNew(letter.E, alteration.MustFromFraction(-1, 2))
	got, err := ctx.StructureDegrees(source)
	require.ErrorIs(t, err, harmony.ErrUnsupportedPitch)
	assert.Nil(t, got)
	got, err = (harmony.TonalContext{}).StructureDegrees(source)
	require.ErrorIs(t, err, harmony.ErrNoContext)
	assert.Nil(t, got)
}

func TestContextAtRanges(t *testing.T) {
	t.Parallel()

	major := mode.MustFromCode("ionian")
	c := harmony.MustNewTonalContext(spelling.C(), major)
	f := harmony.MustNewTonalContext(spelling.F(), major)
	equivalentC := harmony.MustNewTonalContext(spelling.C(), mode.MustFromName("major"))
	var absent harmony.TonalContext
	var unset duration.Position
	origin := duration.Origin()
	quarter := duration.MustNewPosition(1, 4)
	half := duration.MustNewPosition(1, 2)
	threeQuarters := duration.MustNewPosition(3, 4)
	whole := duration.MustNewPosition(1, 1)
	bounded := []harmony.ContextSpan{{Start: half, End: threeQuarters, Context: f}, {Start: origin, End: quarter, Context: c}}
	open := []harmony.ContextSpan{{Start: half, Context: f}, {Start: quarter, Context: c}}
	interrupted := []harmony.ContextSpan{{Start: half, End: threeQuarters, Context: f}, {Start: origin, Context: c}}
	overlap := []harmony.ContextSpan{{Start: quarter, End: whole, Context: f}, {Start: origin, End: half, Context: c}}
	compatible := []harmony.ContextSpan{{Start: quarter, Context: c}, {Start: quarter, End: half, Context: equivalentC}}
	conflict := []harmony.ContextSpan{{Start: quarter, Context: c}, {Start: quarter, Context: f}}

	cases := []struct {
		name  string
		at    duration.Position
		spans []harmony.ContextSpan
		want  harmony.TonalContext
		err   error
	}{
		{"first_start_is_inclusive", origin, bounded, c, nil},
		{"first_end_is_exclusive", quarter, bounded, absent, harmony.ErrNoContext},
		{"second_start_is_inclusive", half, bounded, f, nil},
		{"final_end_is_exclusive", threeQuarters, bounded, absent, harmony.ErrNoContext},
		{"before_first_start", origin, open, absent, harmony.ErrNoContext},
		{"open_ends_at_later_start", half, open, f, nil},
		{"latest_open_span_continues", whole, open, f, nil},
		{"bounded_start_ends_open_span", half, interrupted, f, nil},
		{"earlier_open_span_does_not_resume", threeQuarters, interrupted, absent, harmony.ErrNoContext},
		{"argument_order_determines_validation_error", origin, []harmony.ContextSpan{{Start: whole}, {End: quarter}}, absent, harmony.ErrNoContext},
		{"outside_overlap_before", origin, overlap, c, nil},
		{"different_bounded_contexts_overlap", quarter, overlap, absent, harmony.ErrContextConflict},
		{"outside_overlap_after", half, overlap, f, nil},
		{"equal_contexts_compatible_at_same_start", quarter, compatible, c, nil},
		{"same_start_does_not_end_open_span", whole, compatible, c, nil},
		{"different_contexts_at_same_start", quarter, conflict, absent, harmony.ErrContextConflict},
		{"no_spans", origin, nil, absent, harmony.ErrNoContext},
		{"query_position_checked_first", unset, []harmony.ContextSpan{{Start: origin}}, absent, harmony.ErrContextPosition},
		{"unset_start_precedes_missing_context", origin, []harmony.ContextSpan{{}}, absent, harmony.ErrContextPosition},
		{"equal_boundaries", origin, []harmony.ContextSpan{{Start: quarter, End: quarter, Context: f}}, absent, harmony.ErrContextPosition},
		{"reversed_boundaries", origin, []harmony.ContextSpan{{Start: half, End: quarter, Context: f}}, absent, harmony.ErrContextPosition},
		{"invalid_inactive_span", origin, append(append([]harmony.ContextSpan{}, bounded...), harmony.ContextSpan{Start: whole}), absent, harmony.ErrNoContext},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := harmony.ContextAt(tc.at, tc.spans...)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			} else {
				require.NoError(t, err)
			}
			assert.True(t, got.Equal(tc.want), "references at %v", tc.at)
		})
	}
}
