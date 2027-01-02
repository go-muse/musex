package voiceleading_test

import (
	"errors"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type hcErrorContext struct {
	variant             int
	id, metric          string
	position, to, voice int
	pair                vl.Pair
}

func hcError(t *testing.T, c *vl.HarmonizationComparison, err error, want hcErrorContext, reasons ...error) {
	t.Helper()
	assert.Nil(t, c)
	require.Error(t, err)
	e, ok := errors.AsType[*vl.HarmonizationError](err)
	require.True(t, ok)
	require.NotNil(t, e)
	assert.Equal(t, want.variant, e.Variant)
	assert.Equal(t, want.id, e.ID)
	assert.Equal(t, want.metric, e.Metric)
	assert.Equal(t, want.position, e.Position)
	assert.Equal(t, want.to, e.ToPosition)
	assert.Equal(t, want.voice, e.Voice)
	assert.Equal(t, want.pair, e.Pair)
	require.NotNil(t, e.Unwrap())
	assert.NotEmpty(t, e.Error())
	for _, reason := range reasons {
		assert.ErrorIs(t, err, reason)
	}
}
func hcInputError(v int, id string, p, to, voice int) hcErrorContext {
	return hcErrorContext{v, id, "input", p, to, voice, vl.Pair{First: -1, Second: -1}}
}

func TestHarmonizationComparisonGeneralValidation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		edit   func(*testing.T, *vl.HarmonizationOptions)
		reason error
		extra  error
		where  hcErrorContext
	}{
		{"missing system", func(t *testing.T, o *vl.HarmonizationOptions) { o.System = nil }, vl.ErrNoSystem, nil, hcInputError(-1, "", -1, -1, -1)},
		{"unset system", func(t *testing.T, o *vl.HarmonizationOptions) { o.System = new(system.System) }, vl.ErrUnset, system.ErrInvalid, hcInputError(-1, "", -1, -1, -1)},
		{"unsupported system", func(t *testing.T, o *vl.HarmonizationOptions) { o.System = system.Positions19() }, sonance.ErrUnsupportedSystem, nil, hcInputError(-1, "", -1, -1, -1)},
		{"twelve classes with unsupported chromatic unit", func(t *testing.T, o *vl.HarmonizationOptions) { o.System = hcTwelveSystem(t, 2) }, sonance.ErrUnsupportedSystem, nil, hcInputError(-1, "", -1, -1, -1)},
		{"unset profile", func(t *testing.T, o *vl.HarmonizationOptions) { o.Profile = sonance.PairProfile{} }, sonance.ErrUnset, nil, hcInputError(-1, "", -1, -1, -1)},
		{"unordered", func(t *testing.T, o *vl.HarmonizationOptions) { o.Order = vl.Unordered }, vl.ErrNoOrder, nil, hcInputError(-1, "", -1, -1, -1)},
		{"unknown order", func(t *testing.T, o *vl.HarmonizationOptions) { o.Order = vl.Order(255) }, vl.ErrNoOrder, nil, hcInputError(-1, "", -1, -1, -1)},
		{"unset check", func(t *testing.T, o *vl.HarmonizationOptions) { o.Checks = []vl.ScoreFindingKind{vl.FindingUnset} }, vl.ErrOption, nil, hcInputError(-1, "", -1, -1, -1)},
		{"unknown check after valid", func(t *testing.T, o *vl.HarmonizationOptions) {
			o.Checks = []vl.ScoreFindingKind{vl.FindingFifths, 255}
		}, vl.ErrOption, nil, hcInputError(-1, "", -1, -1, -1)},
		{"negative pin position", func(t *testing.T, o *vl.HarmonizationOptions) {
			o.Pins = []vl.HarmonizationPin{{Position: -2, Voice: 1}}
		}, vl.ErrOption, nil, hcInputError(-1, "", -2, -2, 1)},
		{"negative pin voice", func(t *testing.T, o *vl.HarmonizationOptions) {
			o.Pins = []vl.HarmonizationPin{{Position: 1, Voice: -2}}
		}, vl.ErrOption, nil, hcInputError(-1, "", 1, 1, -2)},
		{"unset pin", func(t *testing.T, o *vl.HarmonizationOptions) {
			o.Pins = []vl.HarmonizationPin{{Position: 8, Voice: 9}}
		}, vl.ErrUnset, note.ErrUnset, hcInputError(-1, "", 8, 8, 9)},
		{"pin without octave", func(t *testing.T, o *vl.HarmonizationOptions) {
			o.Pins = []vl.HarmonizationPin{{Position: 2, Voice: 1, Note: hcName(t, "C")}}
		}, vl.ErrNoOctave, nil, hcInputError(-1, "", 2, 2, 1)},
		{"pin inadmissible", func(t *testing.T, o *vl.HarmonizationOptions) {
			o.Pins = []vl.HarmonizationPin{{Position: 2, Voice: 1, Note: hcNote(t, "C+1/2"+"4", nil)}}
		}, system.ErrInadmissible, nil, hcInputError(-1, "", 2, 2, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, v := range [][]vl.Harmonization{nil, hcInputs(t)} {
				o := hcOptions()
				tc.edit(t, &o)
				c, err := vl.CompareHarmonizations(v, o)
				hcError(t, c, err, tc.where, tc.reason)
				if tc.extra != nil {
					assert.ErrorIs(t, err, tc.extra)
				}
			}
		})
	}
	// SG-C16: order is mandatory independently of transitions or selected rules.
	for _, v := range [][]vl.Harmonization{nil, {hcVariant(t, "one", []string{"C4", "G4"})}, {hcVariant(t, "two", []string{"C4", "G4"}, []string{"D4", "A4"})}} {
		o := hcOptions()
		o.Checks = nil
		o.Order = vl.Unordered
		c, err := vl.CompareHarmonizations(v, o)
		hcError(t, c, err, hcInputError(-1, "", -1, -1, -1), vl.ErrNoOrder)
		o.Order = vl.LowToHigh
		hcCompare(t, v, o)
	}
}

func TestHarmonizationComparisonVariantValidation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		edit    func(*testing.T, []vl.Harmonization)
		where   hcErrorContext
		reasons []error
	}{
		{"empty ID", func(t *testing.T, v []vl.Harmonization) { v[1].ID = "" }, hcInputError(1, "", -1, -1, -1), []error{vl.ErrOption}},
		{"duplicate ID", func(t *testing.T, v []vl.Harmonization) { v[1].ID = "A" }, hcInputError(1, "A", -1, -1, -1), []error{vl.ErrOption}},
		{"nil positions", func(t *testing.T, v []vl.Harmonization) { v[1].Chords = nil }, hcInputError(1, "B", -1, -1, -1), []error{vl.ErrEmpty}},
		{"empty positions", func(t *testing.T, v []vl.Harmonization) { v[1].Chords = []chord.Chord{} }, hcInputError(1, "B", -1, -1, -1), []error{vl.ErrEmpty}},
		{"different positions", func(t *testing.T, v []vl.Harmonization) { v[1].Chords = v[1].Chords[:2] }, hcInputError(1, "B", -1, -1, -1), []error{vl.ErrIncomparable}},
		{"unset chord", func(t *testing.T, v []vl.Harmonization) { v[1].Chords[1] = chord.Chord{} }, hcInputError(1, "B", 1, 1, -1), []error{vl.ErrUnset, chord.ErrUnset}},
		{"first no voices", func(t *testing.T, v []vl.Harmonization) { v[0].Chords[0] = chord.MustNew() }, hcInputError(0, "A", 0, 0, -1), []error{vl.ErrPartCount}},
		{"first one voice", func(t *testing.T, v []vl.Harmonization) { v[0].Chords[0] = hcChord(t, "C4") }, hcInputError(0, "A", 0, 0, -1), []error{vl.ErrPartCount}},
		{"later missing voice", func(t *testing.T, v []vl.Harmonization) { v[0].Chords[1] = hcChord(t, "C4") }, hcInputError(0, "A", 1, 1, -1), []error{vl.ErrVoiceCount}},
		{"later empty chord", func(t *testing.T, v []vl.Harmonization) { v[1].Chords[2] = chord.MustNew() }, hcInputError(1, "B", 2, 2, -1), []error{vl.ErrVoiceCount}},
		{"later extra voice", func(t *testing.T, v []vl.Harmonization) { v[1].Chords[2] = hcChord(t, "C4", "E4", "G4") }, hcInputError(1, "B", 2, 2, -1), []error{vl.ErrVoiceCount}},
		{"no octave", func(t *testing.T, v []vl.Harmonization) {
			v[1].Chords[1] = chord.MustNew(hcNote(t, "C4", nil), hcName(t, "G"))
		}, hcInputError(1, "B", 1, 1, 1), []error{vl.ErrNoOctave}},
		{"inadmissible note", func(t *testing.T, v []vl.Harmonization) {
			v[1].Chords[1] = chord.MustNew(hcNote(t, "C4", nil), hcNote(t, "G+1/2"+"4", nil))
		}, hcInputError(1, "B", 1, 1, 1), []error{system.ErrInadmissible}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := hcInputs(t)
			tc.edit(t, v)
			c, err := vl.CompareHarmonizations(v, hcOptions())
			hcError(t, c, err, tc.where, tc.reasons...)
		})
	}
	// Unset notes are not constructible inside a valid Chord by its public API.
	c, err := chord.New(note.Note{})
	assert.ErrorIs(t, err, chord.ErrUnset)
	assert.False(t, c.IsValid())
}

func TestHarmonizationComparisonPins(t *testing.T) {
	t.Parallel()
	o := hcOptions()
	o.Pins = []vl.HarmonizationPin{{Position: 2, Voice: 1, Note: hcNote(t, "C4", nil)}, {Position: 0, Voice: 0, Note: hcNote(t, "C4", nil)}}
	input := hcInputs(t)
	c := hcCompare(t, input, o)
	gotPins := c.Options().Pins
	require.Len(t, gotPins, len(o.Pins))
	for i, pin := range o.Pins {
		assert.Equal(t, pin.Position, gotPins[i].Position)
		assert.Equal(t, pin.Voice, gotPins[i].Voice)
		assert.True(t, pin.Note.Equal(gotPins[i].Note))
	}
	for _, tc := range []struct {
		name             string
		pin              vl.HarmonizationPin
		duplicate, empty bool
		reason           error
		where            hcErrorContext
	}{
		{"wrong variant", vl.HarmonizationPin{Position: 1, Voice: 0, Note: hcNote(t, "D4", nil)}, false, false, vl.ErrIncomparable, hcInputError(1, "B", 1, 1, 0)},
		{"wrong spelling", vl.HarmonizationPin{Position: 0, Voice: 0, Note: hcNote(t, "B#3", nil)}, false, false, vl.ErrIncomparable, hcInputError(0, "A", 0, 0, 0)},
		{"wrong cents", vl.HarmonizationPin{Position: 0, Voice: 0, Note: *noteOfPtr(t, "C4", cents.MustFromInt(1))}, false, false, vl.ErrIncomparable, hcInputError(0, "A", 0, 0, 0)},
		{"position outside", vl.HarmonizationPin{Position: 3, Voice: 0, Note: hcNote(t, "C4", nil)}, false, false, vl.ErrOption, hcInputError(-1, "", 3, 3, 0)},
		{"voice outside", vl.HarmonizationPin{Position: 0, Voice: 2, Note: hcNote(t, "C4", nil)}, false, false, vl.ErrOption, hcInputError(-1, "", 0, 0, 2)},
		{"duplicate even same note", o.Pins[0], true, false, vl.ErrOption, hcInputError(-1, "", 2, 2, 1)},
		{"duplicate in empty input", o.Pins[0], true, true, vl.ErrOption, hcInputError(-1, "", 2, 2, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opts := hcOptions()
			opts.Pins = []vl.HarmonizationPin{tc.pin}
			if tc.duplicate {
				opts.Pins = append(opts.Pins, tc.pin)
			}
			v := hcInputs(t)
			if tc.empty {
				v = nil
			}
			c, err := vl.CompareHarmonizations(v, opts)
			hcError(t, c, err, tc.where, tc.reason)
		})
	}
	// Empty input skips only upper bounds, preserving the incoming pin order.
	o.Pins = []vl.HarmonizationPin{{Position: 999, Voice: 999, Note: hcNote(t, "C4", nil)}}
	hcCompare(t, nil, o)
}
func noteOfPtr(t *testing.T, name string, c cents.Cents) *note.Note {
	t.Helper()
	n := hcNote(t, name, nil)
	require.NoError(t, n.SetCents(c))
	return &n
}

func TestHarmonizationComparisonValidationPriority(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		edit   func(*testing.T, *vl.HarmonizationOptions, []vl.Harmonization)
		want   hcErrorContext
		reason error
	}{
		{"system before profile", func(t *testing.T, o *vl.HarmonizationOptions, _ []vl.Harmonization) {
			o.System = nil
			o.Profile = sonance.PairProfile{}
		}, hcInputError(-1, "", -1, -1, -1), vl.ErrNoSystem},
		{"profile before order", func(t *testing.T, o *vl.HarmonizationOptions, _ []vl.Harmonization) {
			o.Profile = sonance.PairProfile{}
			o.Order = vl.Unordered
		}, hcInputError(-1, "", -1, -1, -1), sonance.ErrUnset},
		{"order before checks", func(t *testing.T, o *vl.HarmonizationOptions, _ []vl.Harmonization) {
			o.Order = vl.Unordered
			o.Checks = []vl.ScoreFindingKind{0}
		}, hcInputError(-1, "", -1, -1, -1), vl.ErrNoOrder},
		{"checks before pins", func(t *testing.T, o *vl.HarmonizationOptions, _ []vl.Harmonization) {
			o.Checks = []vl.ScoreFindingKind{0}
			o.Pins = []vl.HarmonizationPin{{Position: -1}}
		}, hcInputError(-1, "", -1, -1, -1), vl.ErrOption},
		{"pins before ID", func(t *testing.T, o *vl.HarmonizationOptions, v []vl.Harmonization) {
			o.Pins = []vl.HarmonizationPin{{Position: 0, Voice: 0}}
			v[0].ID = ""
		}, hcInputError(-1, "", 0, 0, 0), vl.ErrUnset},
		{"pin address before note", func(t *testing.T, o *vl.HarmonizationOptions, _ []vl.Harmonization) {
			o.Pins = []vl.HarmonizationPin{{Position: -1, Voice: 2}}
		}, hcInputError(-1, "", -1, -1, 2), vl.ErrOption},
		{"variant structural before pin bounds", func(t *testing.T, o *vl.HarmonizationOptions, v []vl.Harmonization) {
			o.Pins = []vl.HarmonizationPin{{Position: 99, Voice: 0, Note: hcNote(t, "C4", nil)}}
			v[1].ID = ""
		}, hcInputError(1, "", -1, -1, -1), vl.ErrOption},
		{"ID before chords", func(t *testing.T, _ *vl.HarmonizationOptions, v []vl.Harmonization) { v[0].ID = ""; v[0].Chords = nil }, hcInputError(0, "", -1, -1, -1), vl.ErrOption},
		{"finish earlier variant", func(t *testing.T, _ *vl.HarmonizationOptions, v []vl.Harmonization) {
			v[0].Chords[2] = chord.Chord{}
			v[1].ID = ""
		}, hcInputError(0, "A", 2, 2, -1), vl.ErrUnset},
		{"bounds before mismatch", func(t *testing.T, o *vl.HarmonizationOptions, _ []vl.Harmonization) {
			o.Pins = []vl.HarmonizationPin{{Position: 0, Voice: 0, Note: hcNote(t, "D4", nil)}, {Position: 8, Voice: 0, Note: hcNote(t, "C4", nil)}}
		}, hcInputError(-1, "", 8, 8, 0), vl.ErrOption},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := hcInputs(t)
			o := hcOptions()
			tc.edit(t, &o, v)
			c, err := vl.CompareHarmonizations(v, o)
			hcError(t, c, err, tc.want, tc.reason)
		})
	}
}

func TestHarmonizationComparisonErrorsAndMust(t *testing.T) {
	t.Parallel()
	var nilError *vl.HarmonizationError
	assert.NotEmpty(t, nilError.Error())
	assert.Nil(t, nilError.Unwrap())
	empty := &vl.HarmonizationError{}
	assert.NotEmpty(t, empty.Error())
	assert.Nil(t, empty.Unwrap())
	cause := errors.New("test cause")
	e := &vl.HarmonizationError{Err: cause}
	assert.Same(t, cause, e.Unwrap())
	assert.ErrorIs(t, e, cause)
	o := hcOptions()
	o.Order = vl.Unordered
	var caught any
	func() { defer func() { caught = recover() }(); vl.MustCompareHarmonizations(hcInputs(t), o) }()
	err, ok := caught.(error)
	require.True(t, ok)
	hcError(t, nil, err, hcInputError(-1, "", -1, -1, -1), vl.ErrNoOrder)
}
