package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRhythmBeamRepeatedBeginConflictOverridesUnknownValueInEitherOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		values []string
	}{
		{"unknown before repeated begin", []string{"begin", "alien", "begin", "end"}},
		{"repeated begin before unknown", []string{"begin", "begin", "alien", "end"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := make([]any, len(tc.values))
			for i, value := range tc.values {
				items[i] = rhythmBeamed(c4("2", "eighth").withAttrs(fmt.Sprintf(` id="n%d"`, i)), rhythmBeam(value, ""))
			}
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				sources := notationSources(t, n, "beam")
				require.Len(t, sources, 4)
				markers, err := n.BeamMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, markers, 4)
				want := make([]score.StructureID, len(sources))
				for i, source := range sources {
					want[i] = source.Node
					assert.Equal(t, source.Node, markers[i].Node)
					assert.Equal(t, tc.values[i], markers[i].Value)
					assert.Equal(t, notationID(t, n, fmt.Sprintf("n%d", i)), markers[i].Note)
					assert.Equal(t, uint64(1), markers[i].EffectiveNumber)
				}
				groups, err := n.Beams(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, groups, 1)
				g := groups[0]
				rhythmStatus(t, g.Reading, score.ResolutionAmbiguous, "beam-chain-ambiguous")
				assert.Equal(t, want[0], g.Key)
				assert.Equal(t, want, g.Markers)
				assert.Zero(t, g.Start)
				assert.Zero(t, g.Stop)
				assert.Empty(t, g.Members)
				assert.Empty(t, g.Hook)
			})
		})
	}
}

func TestRhythmTimeAtUnknownAbsolutePositionIsNotMissingEvenWithoutDeclarations(t *testing.T) {
	t.Parallel()
	// Fallback supplies the projection grid but must not fabricate a source time.
	f := onePart(meas("1", attributes(divisions("4")), c4("4", "quarter")), meas("2", c4("4", "quarter").withAttrs(` id="second"`)))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		scope := rhythmStaffScope(t, n, "second")
		declarations, err := n.Times(scope)
		require.NoError(t, err)
		assert.Empty(t, declarations)
		at := *material(t, n, "second").Time.Start
		known, err := n.TimeAt(scope, at)
		require.NoError(t, err)
		rhythmStatus(t, known.Status, score.ResolutionMissing, "time-missing")
		assert.Zero(t, known.Node)
		assert.Empty(t, known.Candidates)
		assert.Empty(t, known.Status.Related)
		// The local argument is valid; adding the positive measure start exceeds
		// fraction's bound. The absolute query is therefore unavailable.
		at.Offset = fraction.MustParse(fraction.MaxComponentString)
		unknown, err := n.TimeAt(scope, at)
		require.NoError(t, err)
		rhythmStatus(t, unknown.Status, score.ResolutionUnavailable, "position-unavailable")
		assert.Zero(t, unknown.Node)
		assert.Empty(t, unknown.Candidates)
		assert.Empty(t, unknown.Status.Related)
	})
}

func TestRhythmLongAmbiguousTupletStreamRetainsEveryConflictWitness(t *testing.T) {
	t.Parallel()
	const count = 256
	items := make([]any, count)
	for i := range count {
		actual := "3"
		if i%2 != 0 {
			actual = "5"
		}
		portions := rhythmPortion("actual", actual, "eighth", 0) + rhythmPortion("normal", "2", "eighth", 0)
		items[i] = c4("1", "16th").withNotations(rhythmTuplet("start", "1", portions))
	}
	rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		sources := notationSources(t, n, "tuplet")
		require.Len(t, sources, count)
		markers, err := n.TupletMarkers(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, markers, count)
		want := make([]score.StructureID, count)
		seen := map[score.StructureID]bool{}
		for i, source := range sources {
			assert.NotZero(t, source.Node)
			assert.False(t, seen[source.Node])
			seen[source.Node] = true
			want[i] = source.Node
			assert.Equal(t, source.Node, markers[i].Node)
			assert.Equal(t, "start", markers[i].Type)
			require.NotNil(t, markers[i].Actual)
			require.NotNil(t, markers[i].Actual.Number)
			assert.Equal(t, uint64(3+2*(i%2)), *markers[i].Actual.Number)
			require.NotNil(t, markers[i].Normal)
			assert.Equal(t, new(uint64(2)), markers[i].Normal.Number)
		}
		groups, err := n.Tuplets(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, groups, 1)
		g := groups[0]
		assert.Equal(t, want[0], g.Key)
		assert.Equal(t, want, g.Markers)
		assert.Zero(t, g.Start)
		assert.Zero(t, g.Stop)
		assert.Empty(t, g.Members)
		rhythmStatus(t, g.Endpoints, score.ResolutionAmbiguous, "tuplet-pairing-ambiguous")
		rhythmStatus(t, g.Reading.CountsReading, score.ResolutionAmbiguous, "tuplet-reading-conflict")
		assert.False(t, g.Reading.Counts.IsSet())
		assert.Equal(t, want, g.Reading.CountsReading.Related)
	})
}
