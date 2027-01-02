package voiceleading_test

import (
	"sync"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHarmonizationComparisonReturnedOwnership(t *testing.T) {
	t.Parallel()
	for _, positions := range [][][]string{
		{{"C4", "G4"}, {"C4", "G4"}, {"D4", "A4"}},
		{{"C4", "G4"}, {"A4", "B3"}, {"A4", "B3"}},
	} {
		input := []vl.Harmonization{hcVariant(t, "v", positions...), hcVariant(t, "same", positions...)}
		o := hcOptions()
		o.Checks = []vl.ScoreFindingKind{vl.FindingFifths, vl.FindingCrossing, vl.FindingOverlap}
		stored := hcCompare(t, input, o)
		independent := hcCompare(t, input, o)
		check := func() {
			t.Helper()
			for _, c := range []*vl.HarmonizationComparison{stored, independent} {
				rows := c.Rows()
				require.Len(t, rows, 2)
				for i := range rows {
					hcExplain(t, rows[i], input[i], o)
				}
				assert.Equal(t, hcPlaces(independent.Rows()[0]), hcPlaces(rows[0]))
				assert.Equal(t, independent.Rows()[0].Totals, rows[0].Totals)
			}
		}
		// Each mutation begins with a fresh returned graph so one corruption cannot
		// mask whether a later field was actually connected to retained state.
		for _, mutate := range []func([]vl.HarmonizationRow){
			func(r []vl.HarmonizationRow) { r[0].ID = "changed" },
			func(r []vl.HarmonizationRow) { r[0].Totals.Movement = -1; r[0].Delta.Findings = -1 },
			func(r []vl.HarmonizationRow) { r[0].Sonorities[0] = nil },
			func(r []vl.HarmonizationRow) { *r[0].Sonorities[0] = vl.Sonority{} },
			func(r []vl.HarmonizationRow) {
				r[0].Counts[0].Count = -1
				r[0].Counts[0].Delta = -1
				r[0].Counts[0].Kind = vl.FindingUnset
			},
			func(r []vl.HarmonizationRow) { r[0].Transitions[0].From = 99; r[0].Transitions[0].To = 99 },
			func(r []vl.HarmonizationRow) { r[0].Transitions[0].Connection.Moves[0] = vl.VoiceMove{} },
			func(r []vl.HarmonizationRow) {
				r[0].Transitions[0].Connection.Total = -1
				r[0].Transitions[0].Connection.Kind = vl.ConnectionUnset
			},
			func(r []vl.HarmonizationRow) {
				r[0].Transitions[0].Connection.From = nil
				r[0].Transitions[0].Connection.To = nil
			},
			func(r []vl.HarmonizationRow) {
				r[0].Sonance[0].Position = 99
				r[0].Sonance[0].Score = r[0].Sonance[1].Score
			},
			func(r []vl.HarmonizationRow) { cs := r[0].Sonance[0].Score.Contributions(); cs[0] = cs[7] },
			func(r []vl.HarmonizationRow) { r[0].Findings[0].Place = vl.HarmonizationFindingPlace{} },
			func(r []vl.HarmonizationRow) { r[0].Findings[0].Moves[0] = vl.VoiceMove{} },
			func(r []vl.HarmonizationRow) { *r[0].Findings[0].From = vl.Sonority{} },
			func(r []vl.HarmonizationRow) { *r[0].Findings[0].To = vl.Sonority{} },
			func(r []vl.HarmonizationRow) { r[0].Findings[0].From = nil; r[0].Findings[0].To = nil },
		} {
			rows := stored.Rows()
			require.NotEmpty(t, rows[0].Findings)
			mutate(rows)
			check()
		}
		for p := range positions {
			rows := stored.Rows()
			s, ok, err := rows[0].Sonorities[p].System()
			require.NoError(t, err)
			require.True(t, ok)
			require.NotNil(t, s)
			for j := range positions {
				if p != j {
					other, _ := rows[0].Sonorities[j].MustSystem()
					assert.NotSame(t, s, other)
				}
			}
			other, _ := rows[1].Sonorities[p].MustSystem()
			assert.NotSame(t, s, other)
			assert.NotSame(t, s, stored.Options().System)
			*s = *system.Positions19()
			assert.True(t, system.Traditional().Equal(other))
			check()
		}
		rows := stored.Rows()
		for _, tr := range rows[0].Transitions {
			assert.Same(t, rows[0].Sonorities[tr.From], tr.Connection.From)
			assert.Same(t, rows[0].Sonorities[tr.To], tr.Connection.To)
		}
		for _, f := range rows[0].Findings {
			assert.Same(t, rows[0].Sonorities[f.Place.From], f.From)
			assert.Same(t, rows[0].Sonorities[f.Place.To], f.To)
			if f.Place.Kind == vl.FindingCrossing {
				assert.Same(t, f.From, f.To)
			}
		}
		// Common has content on the first fixture's repeated transition.
		for p, tr := range rows[0].Transitions {
			if len(tr.Connection.Common) > 0 {
				r := stored.Rows()
				r[0].Transitions[p].Connection.Common[0] = spelling.F()
				check()
			}
		}
		copyValue := *stored
		assert.True(t, copyValue.IsSet())
		check()
	}
}

func TestHarmonizationComparisonInputAndOptionsOwnership(t *testing.T) {
	t.Parallel()
	input := hcInputs(t)
	o := hcOptions()
	o.Pins = []vl.HarmonizationPin{{Position: 0, Voice: 0, Note: hcNote(t, "C4", nil)}}
	expected := hcInputs(t)
	expectedOptions := hcOptions()
	assert.NotSame(t, system.Traditional(), o.System)
	assert.NotSame(t, o.System, expectedOptions.System)
	expectedOptions.Pins = []vl.HarmonizationPin{{Position: 0, Voice: 0, Note: hcNote(t, "C4", nil)}}
	c := hcCompare(t, input, o)
	// Comparison itself did not modify the input or its options.
	assert.Equal(t, []vl.ScoreFindingKind{vl.FindingFifths}, o.Checks)
	assert.True(t, system.Traditional().Equal(o.System))
	for i, v := range input {
		for p, ch := range v.Chords {
			assert.True(t, ch.Equal(expected[i].Chords[p]))
		}
	}
	input[0].ID = "replaced"
	input[0].Chords[0] = hcChord(t, "F4", "F5")
	input[1] = vl.Harmonization{}
	o.Checks[0] = vl.FindingOctaves
	o.Pins[0].Position = 2
	require.NoError(t, o.Pins[0].Note.SetCents(cents.MustFromInt(20)))
	*o.System = *system.Positions19()
	opts := c.Options()
	require.True(t, opts.Profile.Equal(expectedOptions.Profile))
	assert.True(t, system.Traditional().Equal(opts.System))
	assert.Equal(t, expectedOptions.Checks, opts.Checks)
	require.Len(t, opts.Pins, 1)
	assert.Equal(t, 0, opts.Pins[0].Position)
	assert.True(t, expectedOptions.Pins[0].Note.Equal(opts.Pins[0].Note))
	opts.Checks[0] = vl.FindingCrossing
	opts.Pins[0].Voice = 1
	*opts.System = *system.Positions19()
	again := c.Options()
	assert.Equal(t, expectedOptions.Checks, again.Checks)
	assert.Equal(t, 0, again.Pins[0].Voice)
	assert.True(t, system.Traditional().Equal(again.System))
	for i, row := range c.Rows() {
		hcExplain(t, row, expected[i], expectedOptions)
	}
	hcMetrics(t, c.Rows()[0].Totals, 20, 1, 5)
	hcMetrics(t, c.Rows()[1].Totals, 12, 0, 4)
}

func TestHarmonizationComparisonSourcesAndCents(t *testing.T) {
	t.Parallel()
	src := &hcSource{current: settings.Standard()}
	a := hcNote(t, "C4", src)
	b := hcNote(t, "G4", src)
	require.NoError(t, a.SetCents(cents.MustFromInt(27)))
	require.NoError(t, b.SetCents(cents.MustFromInt(-30)))
	// A source may become unset after note construction; an explicit System
	// still supplies every measurement and no Settings() call is allowed.
	src.reset(nil)
	input := []vl.Harmonization{{ID: "bound", Chords: []chord.Chord{chord.MustNew(a, b), chord.MustNew(a, b)}}}
	o := hcOptions()
	c := hcCompare(t, input, o)
	assert.Zero(t, src.count())
	hcMetrics(t, c.Rows()[0].Totals, 0, 0, 4)
	ns := c.Rows()[0].Sonorities[0].MustNotes()
	require.Len(t, ns, 2)
	assert.True(t, a.Equal(ns[0]))
	assert.True(t, b.Equal(ns[1]))
	assert.Same(t, src, ns[0].Source())
	src.reset(settings.Standard())
	hcMetrics(t, c.Rows()[0].Totals, 0, 0, 4)
	assert.Zero(t, src.count())
}

func TestHarmonizationComparisonConcurrentSnapshots(t *testing.T) {
	t.Parallel()
	input, o := hcInputs(t), hcOptions()
	c := hcCompare(t, input, o)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			for range 8 {
				// Fatal assertions stay in the test goroutine; workers report safely
				// with nonfatal assertions and guard dependent observations explicitly.
				rows := c.Rows()
				if assert.Len(t, rows, 2) {
					assert.Equal(t, system.Step(20), rows[0].Totals.Movement)
					assert.Equal(t, system.Step(12), rows[1].Totals.Movement)
				}
				opts := c.Options()
				assert.True(t, opts.Profile.Equal(o.Profile))
				id, ok := c.BaselineID()
				assert.True(t, ok)
				assert.Equal(t, "A", id)
				independent, err := vl.CompareHarmonizations(input, o)
				if assert.NoError(t, err) && assert.NotNil(t, independent) {
					assert.Len(t, independent.Rows(), 2)
				}
				if len(rows) > 0 && len(rows[0].Counts) > 0 {
					rows[0].Counts[0].Count = -1
				}
			}
		})
	}
	wg.Wait()
	hcMetrics(t, c.Rows()[0].Totals, 20, 1, 5)
}

type hcSliceSource []*settings.Settings

func (s hcSliceSource) Settings() *settings.Settings { return s[0] }
func TestHarmonizationComparisonNoncomparableSource(t *testing.T) {
	t.Parallel()
	source := hcSliceSource{settings.Standard()}
	a := hcNote(t, "C4", source)
	b := hcNote(t, "G4", source)
	input := []vl.Harmonization{{ID: "one", Chords: []chord.Chord{chord.MustNew(a, b)}}, {ID: "two", Chords: []chord.Chord{chord.MustNew(a, b)}}}
	o := hcOptions()
	o.Pins = []vl.HarmonizationPin{{Position: 0, Voice: 0, Note: a}}
	c := hcCompare(t, input, o)
	for _, row := range c.Rows() {
		ns := row.Sonorities[0].MustNotes()
		require.Len(t, ns, 2)
		assert.True(t, a.Equal(ns[0]))
		copied, ok := ns[0].Source().(hcSliceSource)
		require.True(t, ok)
		require.Len(t, copied, 1)
		assert.Same(t, source[0], copied[0])
		hcMetrics(t, row.Totals, 0, 0, 2)
	}
	assert.True(t, a.Equal(c.Options().Pins[0].Note))
}
