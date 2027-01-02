package voiceleading_test

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// SG-C1/2/3/5/15: these values are derived from signed steps, atomic
// fifths, and W's pair weights, independently of the new operation.
func TestHarmonizationComparisonControlValues(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                                 string
		reverse, single, duplicate, disabled bool
		profile                              sonance.PairProfile
		scores                               []float64
	}{
		{"SG-C1", false, false, false, false, hcProfile(1, 2), []float64{5, 4}},
		{"SG-C2 reverse", true, false, false, false, hcProfile(1, 2), []float64{4, 5}},
		{"SG-C2 single", false, true, false, false, hcProfile(1, 2), []float64{4}},
		{"SG-C3 zero profile", false, false, false, false, hcProfile(0, 0), []float64{0, 0}},
		{"SG-C3 checks off", false, false, false, true, hcProfile(1, 2), []float64{5, 4}},
		{"SG-C5 equal chains", false, false, true, false, hcProfile(1, 2), []float64{5, 5}},
		{"SG-C15 Huron", false, false, false, false, sonance.HuronPairProfile(), []float64{3.72, 3.72}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			inputs := hcInputs(t)
			o := hcOptions()
			o.Profile = tc.profile
			if tc.reverse {
				inputs[0], inputs[1] = inputs[1], inputs[0]
			}
			if tc.single {
				inputs = inputs[1:]
			}
			if tc.duplicate {
				inputs[1].Chords = inputs[0].Chords
			}
			if tc.disabled {
				o.Checks = nil
			}
			c := hcCompare(t, inputs, o)
			rows := c.Rows()
			require.Len(t, rows, len(inputs))
			id, ok := c.BaselineID()
			assert.True(t, ok)
			assert.Equal(t, inputs[0].ID, id)
			for i, row := range rows {
				movement, findings := 20, 1
				if inputs[i].ID == "B" && !tc.duplicate {
					movement, findings = 12, 0
				}
				if tc.disabled {
					findings = 0
				}
				hcMetrics(t, row.Totals, movement, findings, tc.scores[i])
				hcMetrics(t, row.Delta, movement-int(rows[0].Totals.Movement), findings-rows[0].Totals.Findings, tc.scores[i]-tc.scores[0])
				hcExplain(t, row, inputs[i], o)
				if tc.disabled {
					assert.Empty(t, row.Counts)
				} else {
					require.Len(t, row.Counts, 1)
					assert.Equal(t, vl.FindingFifths, row.Counts[0].Kind)
					assert.Equal(t, findings, row.Counts[0].Count)
					assert.Equal(t, findings-rows[0].Counts[0].Count, row.Counts[0].Delta)
				}
				expectedMoves := [][]int{{2, 2}, {-7, -9}}
				expectedCosts := []int{4, 16}
				if inputs[i].ID == "B" && !tc.duplicate {
					expectedMoves = [][]int{{-3, -5}, {-2, -2}}
					expectedCosts = []int{8, 4}
				}
				for p, tr := range row.Transitions {
					assert.Equal(t, system.Step(expectedCosts[p]), tr.Connection.Total)
					for k, m := range tr.Connection.Moves {
						assert.Equal(t, system.Step(expectedMoves[p][k]), m.Chromatic)
					}
				}
				if findings == 1 {
					assert.Equal(t, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingFifths, 0, 1, 0, 1, vl.OverlapNone)}, hcPlaces(row))
				}
			}
			must := vl.MustCompareHarmonizations(inputs, o)
			assert.Equal(t, hcPlaces(rows[0]), hcPlaces(must.Rows()[0]))
			hcMetrics(t, must.Rows()[0].Totals, int(rows[0].Totals.Movement), rows[0].Totals.Findings, rows[0].Totals.Sonance)
		})
	}
}

func TestHarmonizationComparisonAtoms(t *testing.T) {
	t.Parallel()
	all := []vl.ScoreFindingKind{vl.FindingOverlap, vl.FindingCrossing, vl.FindingOctaves, vl.FindingFifths, vl.FindingFifths}
	for _, tc := range []struct {
		name              string
		positions         [][]string
		checks            []vl.ScoreFindingKind
		compound, unisons bool
		places            []vl.HarmonizationFindingPlace
	}{
		{"SG-C4 one triad", [][]string{{"C4", "G4", "C5"}}, all, false, false, nil},
		{"SG-C6 crossing per position", [][]string{{"G4", "F4"}, {"A4", "F4"}, {"B4", "F4"}}, []vl.ScoreFindingKind{vl.FindingCrossing}, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingCrossing, 0, 0, 0, 1, 0), hcPlace(vl.FindingCrossing, 1, 1, 0, 1, 0), hcPlace(vl.FindingCrossing, 2, 2, 0, 1, 0)}},
		{"SG-C7 both overlap directions", [][]string{{"C4", "G4"}, {"A4", "B3"}}, []vl.ScoreFindingKind{vl.FindingOverlap, vl.FindingCrossing, vl.FindingOverlap}, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.LowerAbovePreviousUpper), hcPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.UpperBelowPreviousLower), hcPlace(vl.FindingCrossing, 1, 1, 0, 1, 0)}},
		{"SG-C8 two fifths", [][]string{{"C3", "G3", "D4"}, {"D3", "A3", "E4"}}, []vl.ScoreFindingKind{vl.FindingFifths}, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingFifths, 0, 1, 0, 1, 0), hcPlace(vl.FindingFifths, 0, 1, 1, 2, 0)}},
		{"nonadjacent fifth", [][]string{{"C4", "E4", "G4"}, {"D4", "F4", "A4"}}, []vl.ScoreFindingKind{vl.FindingFifths}, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingFifths, 0, 1, 0, 2, 0)}},
		{"crossings include nonadjacent pairs", [][]string{{"G4", "F4", "C4"}}, []vl.ScoreFindingKind{vl.FindingCrossing}, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingCrossing, 0, 0, 0, 1, 0), hcPlace(vl.FindingCrossing, 0, 0, 0, 2, 0), hcPlace(vl.FindingCrossing, 0, 0, 1, 2, 0)}},
		{"position first sorting across all pairs", [][]string{{"G4", "F4", "C4"}, {"A4", "G4", "D4"}}, []vl.ScoreFindingKind{vl.FindingCrossing}, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingCrossing, 0, 0, 0, 1, 0), hcPlace(vl.FindingCrossing, 0, 0, 0, 2, 0), hcPlace(vl.FindingCrossing, 0, 0, 1, 2, 0), hcPlace(vl.FindingCrossing, 1, 1, 0, 1, 0), hcPlace(vl.FindingCrossing, 1, 1, 0, 2, 0), hcPlace(vl.FindingCrossing, 1, 1, 1, 2, 0)}},
		{"rule ordering at same transition and pair", [][]string{{"C4", "G4"}, {"C5", "G5"}}, all, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingFifths, 0, 1, 0, 1, 0), hcPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.LowerAbovePreviousUpper)}},

		{"SG-C9 compound off", [][]string{{"C3", "G4"}, {"D3", "A4"}}, []vl.ScoreFindingKind{vl.FindingFifths}, false, false, nil},
		{"SG-C9 compound on", [][]string{{"C3", "G4"}, {"D3", "A4"}}, []vl.ScoreFindingKind{vl.FindingFifths}, true, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingFifths, 0, 1, 0, 1, 0)}},
		{"SG-C9 unisons off", [][]string{{"C4", "C4"}, {"D4", "D4"}}, []vl.ScoreFindingKind{vl.FindingOctaves}, true, false, nil},
		{"SG-C9 unisons on simple", [][]string{{"C4", "C4"}, {"D4", "D4"}}, []vl.ScoreFindingKind{vl.FindingOctaves}, false, true, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingOctaves, 0, 1, 0, 1, 0)}},
		{"SG-C9 unisons on compound", [][]string{{"C4", "C4"}, {"D4", "D4"}}, []vl.ScoreFindingKind{vl.FindingOctaves}, true, true, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingOctaves, 0, 1, 0, 1, 0)}},
		{"unisons cannot select octaves", [][]string{{"C4", "C4"}, {"D4", "D4"}}, []vl.ScoreFindingKind{vl.FindingFifths}, true, true, nil},
		{"SG-C10 one crossing", [][]string{{"G4", "F4"}}, all, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingCrossing, 0, 0, 0, 1, 0)}},
		{"SG-C10 equal heights", [][]string{{"C4", "C4"}}, all, false, false, nil},
		{"SG-C10 enharmonic equality", [][]string{{"B#3", "C4"}}, all, false, false, nil},
		{"octaves", [][]string{{"C4", "C5"}, {"D4", "D5"}}, all, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingOctaves, 0, 1, 0, 1, 0)}},
		{"compound octaves", [][]string{{"C3", "C5"}, {"D3", "D5"}}, []vl.ScoreFindingKind{vl.FindingOctaves}, true, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingOctaves, 0, 1, 0, 1, 0)}},
		{"no new overlap from existing crossing", [][]string{{"G4", "C4"}, {"A4", "B3"}}, []vl.ScoreFindingKind{vl.FindingOverlap}, false, false, nil},
		{"overlap strict equality", [][]string{{"C4", "G4"}, {"G4", "C4"}}, []vl.ScoreFindingKind{vl.FindingOverlap}, false, false, nil},
		{"overlap only neighbors", [][]string{{"C4", "G4", "C5"}, {"D5", "E5", "F5"}}, []vl.ScoreFindingKind{vl.FindingOverlap}, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.LowerAbovePreviousUpper), hcPlace(vl.FindingOverlap, 0, 1, 1, 2, vl.LowerAbovePreviousUpper)}},
		{"same place different rules", [][]string{{"G4", "C4"}, {"A4", "D4"}}, []vl.ScoreFindingKind{vl.FindingFifths, vl.FindingCrossing}, false, false, []vl.HarmonizationFindingPlace{hcPlace(vl.FindingCrossing, 0, 0, 0, 1, 0), hcPlace(vl.FindingFifths, 0, 1, 0, 1, 0), hcPlace(vl.FindingCrossing, 1, 1, 0, 1, 0)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input := hcVariant(t, "v", tc.positions...)
			o := hcOptions()
			o.Checks = tc.checks
			o.Compound = tc.compound
			o.Unisons = tc.unisons
			c := hcCompare(t, []vl.Harmonization{input}, o)
			row := c.Rows()[0]
			hcExplain(t, row, input, o)
			assert.Equal(t, len(tc.places), len(row.Findings))
			if len(tc.places) > 0 {
				assert.Equal(t, tc.places, hcPlaces(row))
			}
			kinds := map[vl.ScoreFindingKind]bool{}
			for _, k := range tc.checks {
				kinds[k] = true
			}
			assert.Len(t, row.Counts, len(kinds))
			for _, count := range row.Counts {
				assert.True(t, kinds[count.Kind])
				assert.Zero(t, count.Delta)
			}
			normalized := c.Options()
			assert.Equal(t, tc.compound, normalized.Compound)
			assert.Equal(t, tc.unisons, normalized.Unisons)
			for i, count := range row.Counts {
				assert.Equal(t, count.Kind, normalized.Checks[i])
			}
			if tc.name == "SG-C4 one triad" {
				hcMetrics(t, row.Totals, 0, 0, 3)
				cs := row.Sonance[0].Score.Contributions()
				assert.Equal(t, 1, cs[0].Count())
				assert.Equal(t, 1, cs[5].Count())
				assert.Equal(t, 1, cs[7].Count())
			}
		})
	}
}

func TestHarmonizationComparisonWrittenRules(t *testing.T) {
	t.Parallel()
	for _, tc := range hcWrittenRuleCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := hcOptions()
			o.Compound = true
			v := hcVariant(t, "v", tc.a, tc.b)
			r := hcCompare(t, []vl.Harmonization{v}, o).Rows()[0]
			hcExplain(t, r, v, o)
			assert.Len(t, r.Findings, tc.fifths)
		})
	}
}

func TestHarmonizationComparisonEmptyZeroAndIDs(t *testing.T) {
	t.Parallel()
	for _, c := range []*vl.HarmonizationComparison{nil, new(vl.HarmonizationComparison)} {
		assert.False(t, c.IsSet())
		id, ok := c.BaselineID()
		assert.Empty(t, id)
		assert.False(t, ok)
		assert.Nil(t, c.Rows())
		assert.Equal(t, vl.HarmonizationOptions{}, c.Options())
	}
	for _, v := range [][]vl.Harmonization{nil, {}} {
		c := hcCompare(t, v, hcOptions())
		assert.Empty(t, c.Rows())
		id, ok := c.BaselineID()
		assert.Empty(t, id)
		assert.False(t, ok)
		assert.True(t, c.Options().Profile.Equal(hcOptions().Profile))
	}
	v := []vl.Harmonization{}
	for _, id := range []string{" ", "A", "a", "é", "e\u0301"} {
		v = append(v, hcVariant(t, id, []string{"C4", "G4"}))
	}
	rows := hcCompare(t, v, hcOptions()).Rows()
	require.Len(t, rows, len(v))
	for i := range v {
		assert.Equal(t, v[i].ID, rows[i].ID)
		hcMetrics(t, rows[i].Delta, 0, 0, 0)
	}
	var metrics vl.HarmonizationMetrics
	var count vl.HarmonizationRuleCount
	var place vl.HarmonizationFindingPlace
	var finding vl.HarmonizationFinding
	var transition vl.HarmonizationTransition
	var score vl.HarmonizationSonance
	var row vl.HarmonizationRow
	assert.Equal(t, vl.HarmonizationMetrics{}, metrics)
	assert.Equal(t, vl.FindingUnset, count.Kind)
	assert.Equal(t, vl.FindingUnset, place.Kind)
	assert.Nil(t, finding.From)
	assert.Nil(t, finding.To)
	assert.Zero(t, transition.Connection.Total)
	assert.Empty(t, score.Score.Contributions())
	assert.Empty(t, row.ID)
	assert.Nil(t, row.Sonorities)
}

func TestHarmonizationComparisonProfilesAndSmallDelta(t *testing.T) {
	t.Parallel()
	v := []vl.Harmonization{hcVariant(t, "fourth", []string{"C4", "F4"}), hcVariant(t, "fifth", []string{"C4", "G4"})}
	for _, weights := range [][2]float64{{-3, -2}, {0, math.SmallestNonzeroFloat64}, {1, 1 + 1e-12}} {
		o := hcOptions()
		o.Profile = hcProfile(weights[0], weights[1])
		rows := hcCompare(t, v, o).Rows()
		assert.Equal(t, weights[1]-weights[0], rows[1].Delta.Sonance)
		assert.NotZero(t, rows[1].Delta.Sonance)
	}
	// Register and doubling are preserved: pair distances 7, 0, 5 under W.
	v = []vl.Harmonization{hcVariant(t, "lower doubled", []string{"C4", "G4", "C5"}), hcVariant(t, "upper doubled", []string{"C4", "G4", "G4"})}
	rows := hcCompare(t, v, hcOptions()).Rows()
	hcMetrics(t, rows[0].Totals, 0, 0, 3)
	hcMetrics(t, rows[1].Totals, 0, 0, 4)
}

func TestHarmonizationComparisonChainAdapters(t *testing.T) {
	t.Parallel()
	request := vl.ChordChainRequest{Start: hcChord(t, "C4", "G4"), Layers: [][]chord.Chord{{hcChord(t, "D4", "A4"), hcChord(t, "A3", "D4")}, {hcChord(t, "G3", "C4")}}, System: system.Traditional()}
	chains, err := vl.FindChordChains(request)
	require.NoError(t, err)
	require.Len(t, chains, 2)
	minimum, err := vl.FindMinimumMovementChain(request)
	require.NoError(t, err)
	require.NotNil(t, minimum)
	v := []vl.Harmonization{hcFromChain(t, "A", chains[0]), hcFromChain(t, "B", minimum.Chain)}
	rows := hcCompare(t, v, hcOptions()).Rows()
	hcMetrics(t, rows[0].Totals, 20, 1, 5)
	hcMetrics(t, rows[1].Totals, 12, 0, 4)
}

func TestHarmonizationComparisonRuleDeltas(t *testing.T) {
	t.Parallel()
	o := hcOptions()
	o.Checks = []vl.ScoreFindingKind{vl.FindingOverlap, vl.FindingOctaves, vl.FindingCrossing, vl.FindingFifths}
	v := []vl.Harmonization{hcVariant(t, "cross", []string{"C4", "G4"}, []string{"A4", "B3"}), hcVariant(t, "fifth", []string{"C4", "G4"}, []string{"D4", "A4"})}
	for _, reverse := range []bool{false, true} {
		if reverse {
			v[0], v[1] = v[1], v[0]
		}
		rows := hcCompare(t, v, o).Rows()
		for i := range rows {
			hcExplain(t, rows[i], v[i], o)
		}
		expected := []vl.HarmonizationRuleCount{{Kind: vl.FindingFifths, Count: 1, Delta: 1}, {Kind: vl.FindingOctaves, Count: 0, Delta: 0}, {Kind: vl.FindingCrossing, Count: 0, Delta: -1}, {Kind: vl.FindingOverlap, Count: 0, Delta: -2}}
		if reverse {
			expected = []vl.HarmonizationRuleCount{{Kind: vl.FindingFifths, Count: 0, Delta: -1}, {Kind: vl.FindingOctaves, Count: 0, Delta: 0}, {Kind: vl.FindingCrossing, Count: 1, Delta: 1}, {Kind: vl.FindingOverlap, Count: 2, Delta: 2}}
		}
		assert.Equal(t, expected, rows[1].Counts)
		sign := 1
		if reverse {
			sign = -1
		}
		hcMetrics(t, rows[1].Delta, -13*sign, -2*sign, 2*float64(sign))
	}
}

func TestHarmonizationComparisonFiniteGrowth(t *testing.T) {
	t.Parallel()
	positions := make([][]string, 129)
	for i := range positions {
		positions[i] = []string{"C4", "G4"}
	}
	v := make([]vl.Harmonization, 65)
	for i := range v {
		v[i] = hcVariant(t, fmt.Sprintf("v%d", i), positions...)
	}
	rows := hcCompare(t, v, hcOptions()).Rows()
	require.Len(t, rows, 65)
	for i, row := range rows {
		assert.Equal(t, v[i].ID, row.ID)
		assert.Len(t, row.Sonorities, 129)
		assert.Len(t, row.Transitions, 128)
		hcMetrics(t, row.Totals, 0, 0, 258)
		hcMetrics(t, row.Delta, 0, 0, 0)
	}
}

func ExampleCompareHarmonizations() {
	sys := system.Traditional()
	n := func(name string, oct int) note.Note {
		return note.MustFromASPN(spelling.MustParse(name), oct, cents.Zero(), nil)
	}
	a := []chord.Chord{chord.MustNew(n("C", 4), n("G", 4)), chord.MustNew(n("D", 4), n("A", 4))}
	c, err := vl.CompareHarmonizations([]vl.Harmonization{{ID: "A", Chords: a}}, vl.HarmonizationOptions{System: sys, Order: vl.LowToHigh, Checks: []vl.ScoreFindingKind{vl.FindingFifths}, Profile: sonance.HuronPairProfile()})
	if err != nil {
		fmt.Println(err)
		return
	}
	row := c.Rows()[0]
	fmt.Printf("%s movement=%d findings=%d sonance=%.3f\n", row.ID, row.Totals.Movement, row.Totals.Findings, row.Totals.Sonance)
	_, err = vl.CompareHarmonizations(nil, vl.HarmonizationOptions{System: sys, Order: vl.Unordered, Profile: sonance.HuronPairProfile()})
	fmt.Println("order rejected:", errors.Is(err, vl.ErrNoOrder))
	// Output:
	// A movement=4 findings=1 sonance=2.480
	// order rejected: true
}

func TestHarmonizationComparisonRepeatedNotesAndUnisonWeight(t *testing.T) {
	t.Parallel()
	o := hcOptions()
	weights := make([]float64, 12)
	weights[0] = -2
	o.Profile = sonance.MustNewPairProfile(weights)
	v := []vl.Harmonization{hcVariant(t, "three identical voices", []string{"C4", "C4", "C4"}), hcVariant(t, "octave doublings", []string{"C3", "C4", "C5"})}
	rows := hcCompare(t, v, o).Rows()
	for i, row := range rows {
		hcExplain(t, row, v[i], o)
		hcMetrics(t, row.Totals, 0, 0, -6)
		assert.Equal(t, 3, row.Sonance[0].Score.Contributions()[0].Count())
	}
}

func TestHarmonizationComparisonExplicitCustomSystem(t *testing.T) {
	t.Parallel()
	sys := hcTwelveSystem(t, 1)
	o := hcOptions()
	o.System = sys
	o.Checks = nil
	input := []vl.Harmonization{hcVariant(t, "moving", []string{"C4", "G4"}, []string{"D4", "A4"}), hcVariant(t, "still", []string{"C4", "G4"}, []string{"C4", "G4"})}
	c := hcCompare(t, input, o)
	rows := c.Rows()
	require.Len(t, rows, 2)
	// Offsets C=0,D=1,G=6,A=8 give moves +1,+2. Pair distances
	// 6 then 7 contribute 0 then 2 under W, unlike Traditional's 4/4.
	hcMetrics(t, rows[0].Totals, 3, 0, 2)
	hcMetrics(t, rows[0].Delta, 0, 0, 0)
	hcMetrics(t, rows[1].Totals, 0, 0, 0)
	hcMetrics(t, rows[1].Delta, -3, 0, -2)
	assert.Equal(t, float64(0), rows[0].Sonance[0].Score.Value())
	assert.Equal(t, float64(2), rows[0].Sonance[1].Score.Value())
	assert.True(t, sys.Equal(c.Options().System))
	assert.False(t, system.Traditional().Equal(c.Options().System))
	for i, row := range rows {
		hcExplain(t, row, input[i], o)
		for _, s := range row.Sonorities {
			measured, ok := s.MustSystem()
			require.True(t, ok)
			assert.True(t, sys.Equal(measured))
			assert.False(t, system.Traditional().Equal(measured))
		}
	}
}
