package voiceleading_test

import (
	"math"
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/interval"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHarmonizationComparisonNumericBoundaries(t *testing.T) {
	t.Parallel()
	q := math.MaxInt / 12
	d := 12 * q
	a := chord.MustNew(hcExtremeNote(t, "C", 0), hcExtremeNote(t, "C", 0))
	b := chord.MustNew(hcExtremeNote(t, "C", 0), hcExtremeNote(t, "C", q))
	both := chord.MustNew(hcExtremeNote(t, "C", q), hcExtremeNote(t, "C", q))
	for _, tc := range []struct {
		name     string
		chords   []chord.Chord
		want     hcErrorContext
		reason   error
		ownRange bool
	}{
		{"E1 movement accumulation", []chord.Chord{a, b, a}, hcErrorContext{0, "v", "movement", 1, 2, -1, vl.Pair{First: -1, Second: -1}}, vl.ErrComparisonOutOfRange, true},
		{"E2 Connect sum", []chord.Chord{a, both}, hcErrorContext{0, "v", "movement", 0, 1, -1, vl.Pair{First: -1, Second: -1}}, system.ErrOutOfRange, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := hcOptions()
			o.Checks = nil
			o.Profile = hcProfile(0, 0)
			v := []vl.Harmonization{{ID: "v", Chords: tc.chords}}
			c, err := vl.CompareHarmonizations(v, o)
			hcError(t, c, err, tc.want, tc.reason)
			if tc.ownRange {
				assert.NotErrorIs(t, err, system.ErrOutOfRange)
			} else {
				assert.NotErrorIs(t, err, vl.ErrComparisonOutOfRange)
			}
		})
	}
	for _, reverse := range []bool{false, true} {
		v := []vl.Harmonization{{ID: "still", Chords: []chord.Chord{a, a}}, {ID: "far", Chords: []chord.Chord{a, b}}}
		if reverse {
			v[0], v[1] = v[1], v[0]
		}
		o := hcOptions()
		o.Checks = nil
		o.Profile = hcProfile(0, 0)
		rows := hcCompare(t, v, o).Rows()
		sign := 1
		if reverse {
			sign = -1
		}
		assert.Equal(t, system.Step(sign*d), rows[1].Delta.Movement)
	}
	// The whole input is validated before even an earlier metric can overflow.
	o := hcOptions()
	o.Checks = nil
	o.Profile = hcProfile(0, 0)
	v := []vl.Harmonization{{ID: "overflow", Chords: []chord.Chord{a, b, a}}, {ID: "bad", Chords: []chord.Chord{a, a, {}}}}
	c, err := vl.CompareHarmonizations(v, o)
	hcError(t, c, err, hcInputError(1, "bad", 2, 2, -1), vl.ErrUnset, chord.ErrUnset)
	assert.NotErrorIs(t, err, vl.ErrComparisonOutOfRange)
}

func TestHarmonizationComparisonFloatBoundaries(t *testing.T) {
	t.Parallel()
	f := math.MaxFloat64
	for _, tc := range []struct {
		name      string
		positions [][]string
		weights   map[int]float64
		position  int
	}{
		{"E3a contribution", [][]string{{"C4", "G4", "G4"}}, map[int]float64{7: f}, 0},
		{"E3b finite contributions overflow score", [][]string{{"C4", "E4", "G4"}}, map[int]float64{4: .75 * f, 7: .75 * f}, 0},
		{"E4 finite scores overflow row", [][]string{{"C4", "G4"}, {"C4", "G4"}}, map[int]float64{7: .75 * f}, 1},
		// The mandatory intermediate sum cannot be hidden by a later negative term.
		{"intermediate score overflow before cancellation", [][]string{{"C4", "E4", "G4"}}, map[int]float64{3: .75 * f, 4: .75 * f, 7: -.75 * f}, 0},
		{"intermediate row overflow before cancellation", [][]string{{"C4", "G4"}, {"C4", "G4"}, {"C4", "F4"}}, map[int]float64{7: .75 * f, 5: -.75 * f}, 1},
		{"negative contribution", [][]string{{"C4", "G4", "G4"}}, map[int]float64{7: -f}, 0},
		{"negative row sum", [][]string{{"C4", "G4"}, {"C4", "G4"}}, map[int]float64{7: -.75 * f}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := hcOptions()
			o.Checks = nil
			weights := make([]float64, 12)
			for d, w := range tc.weights {
				weights[d] = w
			}
			o.Profile = sonance.MustNewPairProfile(weights)
			v := hcVariant(t, "v", tc.positions...)
			c, err := vl.CompareHarmonizations([]vl.Harmonization{v}, o)
			hcError(t, c, err, hcErrorContext{0, "v", "sonance", tc.position, tc.position, -1, vl.Pair{First: -1, Second: -1}}, vl.ErrComparisonOutOfRange)
			assert.NotErrorIs(t, err, system.ErrOutOfRange)
		})
	}
	for _, reverse := range []bool{false, true} {
		o := hcOptions()
		o.Checks = nil
		o.Profile = hcProfile(-.75*f, .75*f)
		v := []vl.Harmonization{hcVariant(t, "negative", []string{"C4", "F4"}), hcVariant(t, "positive", []string{"C4", "G4"})}
		if reverse {
			v[0], v[1] = v[1], v[0]
		}
		c, err := vl.CompareHarmonizations(v, o)
		hcError(t, c, err, hcErrorContext{1, v[1].ID, "sonance-delta", -1, -1, -1, vl.Pair{First: -1, Second: -1}}, vl.ErrComparisonOutOfRange)
		assert.NotErrorIs(t, err, system.ErrOutOfRange)
	}
	// A malformed later variant wins over a finite-weight arithmetic failure.
	v := []vl.Harmonization{hcVariant(t, "overflow", []string{"C4", "G4", "G4"}), {ID: "later", Chords: []chord.Chord{{}}}}
	o := hcOptions()
	o.Profile = hcProfile(0, f)
	c, err := vl.CompareHarmonizations(v, o)
	hcError(t, c, err, hcInputError(1, "later", 0, 0, -1), vl.ErrUnset)
	require.NotNil(t, vl.ErrComparisonOutOfRange)
}

func TestHarmonizationComparisonPairDistanceErrors(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		for _, checks := range [][]vl.ScoreFindingKind{nil, {vl.FindingFifths}} {
			v := []vl.Harmonization{{ID: "bad distance", Chords: []chord.Chord{hcMinIntDistanceChord(t, reverse)}}}
			o := hcOptions()
			o.Checks = checks
			c, err := vl.CompareHarmonizations(v, o)
			// The written interval 7q+6 is valid even with fifths selected;
			// only the mandatory sonance pair distance rejects this input.
			hcError(t, c, err, hcErrorContext{0, "bad distance", "sonance", 0, 0, -1, vl.Pair{First: 0, Second: 3}}, sonance.ErrOutOfRange, system.ErrOutOfRange)
			assert.NotErrorIs(t, err, vl.ErrComparisonOutOfRange)
		}
	}
}

func TestHarmonizationComparisonMeasurementErrorContext(t *testing.T) {
	t.Parallel()
	a := chord.MustNew(hcExtremeNote(t, "C", 0), hcExtremeNote(t, "C", 0))
	huge := chord.MustNew(hcExtremeNote(t, "C", math.MaxInt), hcExtremeNote(t, "C", math.MaxInt))
	o := hcOptions()
	o.Checks = nil
	o.Profile = hcProfile(0, 0)
	c, err := vl.CompareHarmonizations([]vl.Harmonization{{ID: "move", Chords: []chord.Chord{a, huge}}}, o)
	hcError(t, c, err, hcErrorContext{0, "move", "movement", 0, 1, -1, vl.Pair{First: -1, Second: -1}}, interval.ErrOutOfRange)
	// Construction failure carries ChordError.Note into the public Voice field.
	bad := chord.MustNew(hcExtremeNote(t, "C", 0), hcExtremeNote(t, "C", math.MaxInt))
	c, err = vl.CompareHarmonizations([]vl.Harmonization{{ID: "vertical", Chords: []chord.Chord{bad}}}, o)
	hcError(t, c, err, hcInputError(0, "vertical", 0, 0, 1), interval.ErrOutOfRange)
}

func TestHarmonizationComparisonFindingMeasurementError(t *testing.T) {
	t.Parallel()
	o := hcOptions()
	o.Checks = []vl.ScoreFindingKind{vl.FindingFifths}
	v := []vl.Harmonization{{ID: "written distance", Chords: []chord.Chord{hcWrittenOverflowChord(t)}}}
	c, err := vl.CompareHarmonizations(v, o)
	hcError(t, c, err, hcErrorContext{0, "written distance", "findings", 0, 0, -1, vl.Pair{First: 0, Second: 3}}, interval.ErrOutOfRange)
}
