package voiceleading_test

import (
	"testing"

	"github.com/go-muse/musex/chord"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/system"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func hcProfile(w5, w7 float64) sonance.PairProfile {
	weights := make([]float64, 12)
	weights[5], weights[7] = w5, w7
	return sonance.MustNewPairProfile(weights)
}

func hcOptions() vl.HarmonizationOptions {
	// Built-ins are shared immutable values; this fixture owns its wrapper.
	ownedSystem := *system.Traditional()
	return vl.HarmonizationOptions{System: &ownedSystem, Order: vl.LowToHigh, Checks: []vl.ScoreFindingKind{vl.FindingFifths}, Profile: hcProfile(1, 2)}
}

func hcVariant(t testing.TB, id string, positions ...[]string) vl.Harmonization {
	t.Helper()
	v := vl.Harmonization{ID: id}
	for _, names := range positions {
		v.Chords = append(v.Chords, hcChord(t, names...))
	}
	return v
}

func hcInputs(t testing.TB) []vl.Harmonization {
	t.Helper()
	return []vl.Harmonization{
		hcVariant(t, "A", []string{"C4", "G4"}, []string{"D4", "A4"}, []string{"G3", "C4"}),
		hcVariant(t, "B", []string{"C4", "G4"}, []string{"A3", "D4"}, []string{"G3", "C4"}),
	}
}

func hcCompare(t *testing.T, v []vl.Harmonization, o vl.HarmonizationOptions) *vl.HarmonizationComparison {
	t.Helper()
	c, err := vl.CompareHarmonizations(v, o)
	require.NoError(t, err)
	require.NotNil(t, c)
	require.True(t, c.IsSet())
	return c
}

func hcMetrics(t *testing.T, got vl.HarmonizationMetrics, movement, findings int, score float64) {
	t.Helper()
	assert.Equal(t, system.Step(movement), got.Movement)
	assert.Equal(t, findings, got.Findings)
	assert.InDelta(t, score, got.Sonance, 1e-9)
}

// This checks all public fields and links, rather than comparing only totals.
// The public primitives supplement the independent numerical/atom expectations.
func hcExplain(t *testing.T, row vl.HarmonizationRow, input vl.Harmonization, o vl.HarmonizationOptions) {
	t.Helper()
	assert.Equal(t, input.ID, row.ID)
	require.Len(t, row.Sonorities, len(input.Chords))
	require.Len(t, row.Transitions, len(input.Chords)-1)
	require.Len(t, row.Sonance, len(input.Chords))
	movement, score := system.Step(0), float64(0)
	for p, s := range row.Sonorities {
		require.NotNil(t, s)
		expected := vl.MustNewSonority(input.Chords[p], o.System)
		assert.True(t, expected.Equal(s))
		assert.Equal(t, vl.LowToHigh, s.MustOrder())
		ns := s.MustNotes()
		original := input.Chords[p].Notes()
		require.Len(t, ns, len(original))
		for i := range ns {
			assert.True(t, original[i].Equal(ns[i]))
			assert.True(t, original[i].SameSource(ns[i]) || original[i].Source() == nil && ns[i].Source() == nil)
		}
		entry := row.Sonance[p]
		assert.Equal(t, p, entry.Position)
		want, err := sonance.ScoreNotes(o.System, original, o.Profile)
		require.NoError(t, err)
		assert.Equal(t, want.Value(), entry.Score.Value())
		contributions := entry.Score.Contributions()
		require.Len(t, contributions, 12)
		assert.Equal(t, want.Contributions(), contributions)
		sum, pairs := float64(0), 0
		for d, c := range contributions {
			assert.Equal(t, d, c.Interval())
			assert.Equal(t, o.Profile.MustWeight(d), c.Weight())
			assert.Equal(t, float64(c.Count())*c.Weight(), c.Value())
			sum += c.Value()
			pairs += c.Count()
		}
		assert.Equal(t, len(ns)*(len(ns)-1)/2, pairs)
		assert.Equal(t, sum, entry.Score.Value())
		score += entry.Score.Value()
		if p+1 < len(row.Sonorities) {
			tr := row.Transitions[p]
			assert.Equal(t, p, tr.From)
			assert.Equal(t, p+1, tr.To)
			assert.Same(t, s, tr.Connection.From)
			assert.Same(t, row.Sonorities[p+1], tr.Connection.To)
			want, err := vl.Connect(s, row.Sonorities[p+1])
			require.NoError(t, err)
			hcConnection(t, want, tr.Connection)
			movement += tr.Connection.Total
		}
	}
	assert.Equal(t, movement, row.Totals.Movement)
	assert.Equal(t, score, row.Totals.Sonance)
	counts := map[vl.ScoreFindingKind]int{}
	for i, f := range row.Findings {
		place := f.Place
		require.GreaterOrEqual(t, place.From, 0)
		require.Less(t, place.From, len(row.Sonorities))
		require.GreaterOrEqual(t, place.To, 0)
		require.Less(t, place.To, len(row.Sonorities))
		assert.Same(t, row.Sonorities[place.From], f.From)
		assert.Same(t, row.Sonorities[place.To], f.To)
		require.GreaterOrEqual(t, place.Pair.First, 0)
		require.Greater(t, place.Pair.Second, place.Pair.First)
		require.Less(t, place.Pair.Second, f.From.MustLen())
		if place.Kind == vl.FindingCrossing {
			assert.Equal(t, place.From, place.To)
			assert.Equal(t, [2]vl.VoiceMove{}, f.Moves)
		} else {
			assert.Equal(t, place.From+1, place.To)
			for k, voice := range []int{place.Pair.First, place.Pair.Second} {
				hcMove(t, row.Transitions[place.From].Connection.Moves[voice], f.Moves[k])
			}
		}
		if place.Kind != vl.FindingOverlap {
			assert.Equal(t, vl.OverlapNone, place.Direction)
		} else {
			assert.Equal(t, place.Pair.First+1, place.Pair.Second)
		}
		if i > 0 {
			assert.True(t, hcPlaceLess(row.Findings[i-1].Place, place), "strict lexicographic order")
		}
		counts[place.Kind]++
	}
	assert.Equal(t, len(row.Findings), row.Totals.Findings)
	sum := 0
	for i, c := range row.Counts {
		if i > 0 {
			assert.Less(t, row.Counts[i-1].Kind, c.Kind)
		}
		assert.Equal(t, counts[c.Kind], c.Count)
		sum += c.Count
	}
	assert.Equal(t, row.Totals.Findings, sum)
}

func hcPlaceLess(a, b vl.HarmonizationFindingPlace) bool {
	aa := [6]int{a.From, a.To, a.Pair.First, a.Pair.Second, int(a.Kind), int(a.Direction)}
	bb := [6]int{b.From, b.To, b.Pair.First, b.Pair.Second, int(b.Kind), int(b.Direction)}
	for i := range aa {
		if aa[i] != bb[i] {
			return aa[i] < bb[i]
		}
	}
	return false
}

func hcMove(t *testing.T, want, got vl.VoiceMove) {
	t.Helper()
	assert.Equal(t, want.Voice, got.Voice)
	assert.True(t, want.From.Equal(got.From))
	assert.True(t, want.To.Equal(got.To))
	assert.True(t, want.Interval.Equal(got.Interval))
	assert.Equal(t, want.Chromatic, got.Chromatic)
}
func hcConnection(t *testing.T, want, got vl.Connection) {
	t.Helper()
	assert.Equal(t, want.Total, got.Total)
	assert.Equal(t, want.Kind, got.Kind)
	assert.Equal(t, want.Common, got.Common)
	require.Len(t, got.Moves, len(want.Moves))
	for i := range want.Moves {
		hcMove(t, want.Moves[i], got.Moves[i])
	}
}

func hcPlace(kind vl.ScoreFindingKind, from, to, first, second int, direction vl.OverlapDirection) vl.HarmonizationFindingPlace {
	return vl.HarmonizationFindingPlace{Kind: kind, From: from, To: to, Pair: vl.Pair{First: first, Second: second}, Direction: direction}
}
func hcPlaces(row vl.HarmonizationRow) []vl.HarmonizationFindingPlace {
	out := make([]vl.HarmonizationFindingPlace, len(row.Findings))
	for i, f := range row.Findings {
		out[i] = f.Place
	}
	return out
}

// Preserve the explicitly accepted 33.7/33.8 public adapter.
func hcFromChain(t *testing.T, id string, chain vl.ChordChain) vl.Harmonization {
	t.Helper()
	out := vl.Harmonization{ID: id}
	for _, s := range chain.Sonorities {
		ns, err := s.Notes()
		require.NoError(t, err)
		c, err := chord.New(ns...)
		require.NoError(t, err)
		out.Chords = append(out.Chords, c)
	}
	return out
}
