package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tuplet"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func rhythmTuplet(typ, number, body string) string {
	attr := ""
	if number != "" {
		attr = ` number="` + number + `"`
	}
	return `<tuplet type="` + typ + `"` + attr + ` bracket="no">` + body + `</tuplet>`
}
func rhythmPortion(kind, number, typ string, dots int) string {
	body := ""
	if number != "" {
		body += `<tuplet-number>` + number + `</tuplet-number>`
	}
	if typ != "" {
		body += `<tuplet-type>` + typ + `</tuplet-type>`
	}
	for range dots {
		body += `<tuplet-dot/>`
	}
	return `<tuplet-` + kind + `>` + body + `</tuplet-` + kind + `>`
}
func rhythmGroup(t *testing.T, n *musicxml.Notation, note string, number uint64) musicxml.TupletGroup {
	t.Helper()
	ms, err := n.TupletMarkers(score.StructureScope{})
	require.NoError(t, err)
	for _, m := range ms {
		if m.Note == notationID(t, n, note) && m.EffectiveNumber == number {
			g, found, err := n.Tuplet(m.Node)
			require.NoError(t, err)
			require.True(t, found)
			return g
		}
	}
	require.FailNow(t, "missing group", "%s level %d", note, number)
	return musicxml.TupletGroup{}
}
func rhythmMembers(t *testing.T, n *musicxml.Notation, names ...string) []score.StructureID {
	t.Helper()
	out := make([]score.StructureID, len(names))
	for i, s := range names {
		out[i] = notationID(t, n, s)
	}
	return out
}

// C12-1/2: an explicit nested structure is not one aggregate time-modification.
func TestRhythmTupletNestedGroupsKeepIndependentCountsAndMembers(t *testing.T) {
	t.Parallel()
	p := rhythmPortion("actual", "3", "eighth", 0) + rhythmPortion("normal", "2", "eighth", 0)
	f := onePart(meas("1", attributes(divisions("18"), timeSig("4", "4")),
		c4("12", "quarter").withNotations(rhythmTuplet("start", "9", p)).withAttrs(` id="c"`),
		pitched("D", 4, "4", "eighth").withNotations(rhythmTuplet("start", "2", p)).withAttrs(` id="d"`),
		pitched("E", 4, "4", "eighth").withAttrs(` id="e"`),
		pitched("F", 4, "4", "eighth").withNotations(rhythmTuplet("stop", "2", "")).withAttrs(` id="f"`),
		pitched("G", 4, "12", "quarter").withNotations(rhythmTuplet("stop", "9", "")).withAttrs(` id="g"`)))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		outer, inner := rhythmGroup(t, n, "c", 9), rhythmGroup(t, n, "d", 2)
		for _, tc := range []struct {
			g           musicxml.TupletGroup
			start, stop string
			names       []string
		}{{outer, "c", "g", []string{"c", "d", "e", "f", "g"}}, {inner, "d", "f", []string{"d", "e", "f"}}} {
			rhythmStatus(t, tc.g.Endpoints, score.ResolutionResolved, "")
			rhythmStatus(t, tc.g.Membership, score.ResolutionResolved, "")
			assert.Equal(t, notationID(t, n, tc.start), tc.g.Start)
			assert.Equal(t, notationID(t, n, tc.stop), tc.g.Stop)
			assert.Equal(t, rhythmMembers(t, n, tc.names...), tc.g.Members)
			assert.True(t, tc.g.Reading.Counts.Equal(tuplet.MustNew(3, 2)))
			rhythmStatus(t, tc.g.Reading.CountsReading, score.ResolutionResolved, "")
			rhythmStatus(t, tc.g.Reading.ScaleReading, score.ResolutionResolved, "")
			assert.Equal(t, "2/3", tc.g.Reading.Scale.MustCoefficient().String())
			assert.Equal(t, "1/8", tc.g.Reading.ActualUnit.MustDuration().MustFraction().String())
		}
		nested, status, err := n.TupletNesting(inner.Key, outer.Key)
		require.NoError(t, err)
		assert.True(t, nested)
		rhythmStatus(t, status, score.ResolutionResolved, "")
		nested, status, err = n.TupletNesting(outer.Key, inner.Key)
		require.NoError(t, err)
		assert.False(t, nested)
		rhythmStatus(t, status, score.ResolutionResolved, "")
		nested, status, err = n.TupletNesting(inner.Key, inner.Key)
		require.NoError(t, err)
		assert.False(t, nested)
		rhythmStatus(t, status, score.ResolutionResolved, "")
		ms, err := n.TupletMarkers(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, ms, 4)
		missing, found, err := n.Tuplet(ms[3].Node)
		require.NoError(t, err)
		assert.False(t, found)
		assert.Equal(t, musicxml.TupletGroup{}, missing)
		assertMaterialTime(t, material(t, n, "d"), "1/6", "1/18", "2/9")
		assertMaterialTime(t, material(t, n, "g"), "1/3", "1/6", "1/2")
	})
}

func TestRhythmTupletPairingStreamAndReusedNumbers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		types      []string
		reason     string
		resolution score.StructureResolution
		groups     int
	}{
		{"orphan", []string{"stop"}, "tuplet-end-missing", score.ResolutionMissing, 1},
		{"repeated start", []string{"start", "start", "stop", "stop"}, "tuplet-pairing-ambiguous", score.ResolutionAmbiguous, 1},
		{"odd stream", []string{"start", "stop", "start"}, "tuplet-pairing-ambiguous", score.ResolutionAmbiguous, 1},
		{"unknown", []string{"start", "invented"}, "tuplet-type-unavailable", score.ResolutionUnavailable, 1},
		{"valid repeated pairs", []string{"start", "stop", "start", "stop"}, "", score.ResolutionResolved, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := []any{}
			for i, typ := range tc.types {
				items = append(items, c4("4", "quarter").withAttrs(fmt.Sprintf(` id="n%d"`, i)).withNotations(rhythmTuplet(typ, "", "")))
			}
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				gs, err := n.Tuplets(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, gs, tc.groups)
				ms, err := n.TupletMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, ms, len(tc.types))
				all := []score.StructureID{}
				for _, m := range ms {
					assert.Nil(t, m.Number)
					assert.Equal(t, uint64(1), m.EffectiveNumber)
				}
				for _, g := range gs {
					rhythmStatus(t, g.Endpoints, tc.resolution, tc.reason)
					all = append(all, g.Markers...)
					if tc.reason != "" {
						assert.Zero(t, g.Start)
						assert.Zero(t, g.Stop)
						assert.Empty(t, g.Members)
						rhythmStatus(t, g.Membership, score.ResolutionUnavailable, "tuplet-endpoints-unavailable")
					}
				}
				want := make([]score.StructureID, len(ms))
				for i, m := range ms {
					want[i] = m.Node
				}
				assert.Equal(t, want, all)
			})
		})
	}
	// Source order stop/start is valid when source cursor order is reversed.
	f := onePart(materialBar(forward("4", "1"), c4("4", "quarter").withNotations(rhythmTuplet("stop", "1", "")).withAttrs(` id="stop"`), backup("8"),
		c4("4", "quarter").withNotations(rhythmTuplet("start", "1", "")).withAttrs(` id="start"`)),
		meas("2", c4("4", "quarter").withNotations(rhythmTuplet("start", "1", "")).withAttrs(` id="next"`)),
		meas("3", rest("4", "quarter").withNotations(rhythmTuplet("stop", "1", "")).withAttrs(` id="last"`)))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		gs, err := n.Tuplets(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, gs, 2)
		for _, tc := range []struct {
			index       int
			start, stop string
		}{{0, "start", "stop"}, {1, "next", "last"}} {
			g := gs[tc.index]
			rhythmStatus(t, g.Endpoints, score.ResolutionResolved, "")
			assert.Equal(t, notationID(t, n, tc.start), g.Start)
			assert.Equal(t, notationID(t, n, tc.stop), g.Stop)
			rhythmStatus(t, g.Membership, score.ResolutionResolved, "")
		}
		ms, err := n.TupletMarkers(score.StructureScope{})
		require.NoError(t, err)
		assert.Equal(t, ms[0].Node, gs[0].Key)
		assert.Equal(t, "stop", ms[0].Type)
	})
}

func TestRhythmTupletExplicitReadingsAreIndependent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, start, stop, counts, actual, normal, scale string
		cr, ar, nr, sr                                   score.StructureResolution
	}{
		{"different units", rhythmPortion("actual", "6", "eighth", 0) + rhythmPortion("normal", "4", "quarter", 0), "", "", "", "", "", score.ResolutionResolved, score.ResolutionResolved, score.ResolutionResolved, score.ResolutionResolved},
		{"empty portions", `<tuplet-actual/><tuplet-normal/>`, "", "tuplet-counts-missing", "unit-missing", "unit-missing", "tuplet-scale-unavailable", score.ResolutionMissing, score.ResolutionMissing, score.ResolutionMissing, score.ResolutionUnavailable},
		{"counts only", rhythmPortion("actual", "3", "", 0) + rhythmPortion("normal", "2", "", 0), "", "", "unit-missing", "unit-missing", "tuplet-scale-unavailable", score.ResolutionResolved, score.ResolutionMissing, score.ResolutionMissing, score.ResolutionUnavailable},
		{"unknown actual", rhythmPortion("actual", "3", "alien", 0) + rhythmPortion("normal", "2", "eighth", 0), "", "", "unit-unavailable", "", "tuplet-scale-unavailable", score.ResolutionResolved, score.ResolutionUnavailable, score.ResolutionResolved, score.ResolutionUnavailable},
		{"dots without type", rhythmPortion("actual", "3", "", 1) + rhythmPortion("normal", "2", "eighth", 0), "", "", "unit-unavailable", "", "tuplet-scale-unavailable", score.ResolutionResolved, score.ResolutionUnavailable, score.ResolutionResolved, score.ResolutionUnavailable},
		{"zero count", rhythmPortion("actual", "0", "eighth", 0) + rhythmPortion("normal", "2", "eighth", 0), "", "numeric-unavailable", "", "", "tuplet-scale-unavailable", score.ResolutionUnavailable, score.ResolutionResolved, score.ResolutionResolved, score.ResolutionUnavailable},
		{"count overflow", rhythmPortion("actual", "18446744073709551615", "eighth", 0) + rhythmPortion("normal", "2", "eighth", 0), "", "numeric-unavailable", "", "", "tuplet-scale-unavailable", score.ResolutionUnavailable, score.ResolutionResolved, score.ResolutionResolved, score.ResolutionUnavailable},
		{"counts conflict", rhythmPortion("actual", "3", "eighth", 0) + rhythmPortion("normal", "2", "eighth", 0), rhythmPortion("actual", "5", "eighth", 0), "tuplet-reading-conflict", "", "", "tuplet-reading-conflict", score.ResolutionAmbiguous, score.ResolutionResolved, score.ResolutionResolved, score.ResolutionAmbiguous},
		{"unit conflict", rhythmPortion("actual", "3", "eighth", 0) + rhythmPortion("normal", "2", "eighth", 0), rhythmPortion("actual", "3", "quarter", 0), "", "tuplet-reading-conflict", "", "tuplet-reading-conflict", score.ResolutionResolved, score.ResolutionAmbiguous, score.ResolutionResolved, score.ResolutionAmbiguous},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(c4("4", "quarter").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "", tc.start)), c4("4", "quarter").withAttrs(` id="b"`).withNotations(rhythmTuplet("stop", "", tc.stop)))), func(t *testing.T, r *musicxml.Result) {
				g := rhythmGroup(t, r.Notation, "a", 1)
				rhythmStatus(t, g.Endpoints, score.ResolutionResolved, "")
				rhythmStatus(t, g.Reading.CountsReading, tc.cr, tc.counts)
				rhythmStatus(t, g.Reading.ActualReading, tc.ar, tc.actual)
				rhythmStatus(t, g.Reading.NormalReading, tc.nr, tc.normal)
				rhythmStatus(t, g.Reading.ScaleReading, tc.sr, tc.scale)
				assert.Equal(t, tc.cr == score.ResolutionResolved, g.Reading.Counts.IsSet())
				assert.Equal(t, tc.ar == score.ResolutionResolved, g.Reading.ActualUnit.IsSet())
				assert.Equal(t, tc.sr == score.ResolutionResolved, g.Reading.Scale.IsSet())
				if tc.name == "different units" {
					assert.True(t, g.Reading.Counts.Equal(tuplet.MustNew(6, 4)))
					assert.True(t, g.Reading.Scale.Equal(tuplet.MustNew(3, 4)))
					assert.Equal(t, "4/3", g.Reading.Scale.MustCoefficient().String())
				}
				ms, err := r.Notation.TupletMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.NotNil(t, ms[0].Actual)
				require.NotNil(t, ms[0].Normal)
			})
		})
	}
	// A missing endpoint must not suppress readable counts and units.
	rhythmForms(t, onePart(materialBar(c4("4", "quarter").withNotations(rhythmTuplet("start", "16", rhythmPortion("actual", "9", "eighth", 0)+rhythmPortion("normal", "4", "eighth", 0))))), func(t *testing.T, r *musicxml.Result) {
		gs, err := r.Notation.Tuplets(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, gs, 1)
		rhythmStatus(t, gs[0].Endpoints, score.ResolutionMissing, "tuplet-end-missing")
		assert.True(t, gs[0].Reading.Counts.Equal(tuplet.MustNew(9, 4)))
		assert.Equal(t, "4/9", gs[0].Reading.Scale.MustCoefficient().String())
	})
	for _, number := range []string{"0", "17", "18446744073709551615"} {
		t.Run(number, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(c4("4", "quarter").withNotations(rhythmTuplet("start", number, "")))), func(t *testing.T, r *musicxml.Result) {
				ms, err := r.Notation.TupletMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, ms, 1)
				assert.Zero(t, ms[0].EffectiveNumber)
				require.NotNil(t, ms[0].Number)
				wantNumber := uint64(0)
				if number == "17" {
					wantNumber = 17
				}
				if number == "18446744073709551615" {
					wantNumber = ^uint64(0)
				}
				assert.Equal(t, new(wantNumber), ms[0].Number)
				gs, err := r.Notation.Tuplets(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, gs, 1)
				rhythmStatus(t, gs[0].Endpoints, score.ResolutionUnavailable, "tuplet-number-unavailable")
			})
		})
	}
}

func TestRhythmTupletMembershipAndNestingBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		middle xnote
		end    xnote
		reason string
	}{
		{"rest is a member", rest("4", "quarter"), c4("4", "quarter"), ""},
		{"cross staff", c4("4", "quarter").withStaff("2"), c4("4", "quarter").withStaff("2"), ""},
		{"other voice excluded", c4("4", "quarter").withVoice("2"), c4("4", "quarter"), ""},
		{"other cue excluded", c4("4", "quarter").asCue(), c4("4", "quarter"), ""},
		{"grace excluded", c4("", "eighth").asGrace(`<grace/>`), c4("4", "quarter"), ""},
		{"chord endpoint", c4("4", "quarter"), c4("4", "quarter").withChord(), "tuplet-chord-membership-unavailable"},
		{"chord inside", c4("4", "quarter").withChord(), c4("4", "quarter"), "tuplet-chord-membership-unavailable"},
		{"different endpoint voices", c4("4", "quarter"), c4("4", "quarter").withVoice("2"), "tuplet-context-unavailable"},
		{"different endpoint cue", c4("4", "quarter"), c4("4", "quarter").asCue(), "tuplet-context-unavailable"},
		{"grace endpoint", c4("4", "quarter"), c4("", "eighth").asGrace(`<grace/>`), "tuplet-context-unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(c4("4", "quarter").withStaff("1").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", "")), tc.middle.withAttrs(` id="m"`), tc.end.withAttrs(` id="z"`).withNotations(rhythmTuplet("stop", "1", "")))), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				g := rhythmGroup(t, n, "a", 1)
				rhythmStatus(t, g.Endpoints, score.ResolutionResolved, "")
				assert.Equal(t, notationID(t, n, "z"), g.Stop)
				if tc.reason != "" {
					rhythmStatus(t, g.Membership, score.ResolutionUnavailable, tc.reason)
					assert.Empty(t, g.Members)
				} else {
					rhythmStatus(t, g.Membership, score.ResolutionResolved, "")
					names := []string{"a", "m", "z"}
					if tc.name == "other voice excluded" || tc.name == "other cue excluded" || tc.name == "grace excluded" {
						names = []string{"a", "z"}
					}
					assert.Equal(t, rhythmMembers(t, n, names...), g.Members)
				}
			})
		})
	}
	for _, tc := range []struct {
		name                  string
		voice                 string
		innerStart, innerStop int
		status                score.StructureResolution
		reason                string
	}{
		{"strict", "1", 1, 3, score.ResolutionResolved, ""},
		{"independent voices", "2", 1, 3, score.ResolutionResolved, ""},
		{"equal starts", "1", 0, 3, score.ResolutionUnavailable, "tuplet-nesting-order-unavailable"},
		{"equal stops", "1", 1, 4, score.ResolutionUnavailable, "tuplet-nesting-order-unavailable"},
		{"crossing", "1", 2, 5, score.ResolutionResolved, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := []any{}
			for i := range 6 {
				markers := ""
				if i == 0 {
					markers += rhythmTuplet("start", "9", "")
				}
				if i == 4 {
					markers += rhythmTuplet("stop", "9", "")
				}
				if tc.voice == "1" {
					if i == tc.innerStart {
						markers += rhythmTuplet("start", "2", "")
					}
					if i == tc.innerStop {
						markers += rhythmTuplet("stop", "2", "")
					}
				}
				items = append(items, c4("2", "eighth").withNotations(markers).withAttrs(fmt.Sprintf(` id="n%d"`, i)))
			}
			if tc.voice == "2" {
				items = append(items, backup("12"), forward("2", "2"), c4("2", "eighth").withVoice("2").withNotations(rhythmTuplet("start", "2", "")).withAttrs(` id="i0"`), c4("2", "eighth").withVoice("2"), c4("2", "eighth").withVoice("2").withNotations(rhythmTuplet("stop", "2", "")).withAttrs(` id="i1"`))
			}
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				outer := rhythmGroup(t, r.Notation, "n0", 9)
				name := fmt.Sprintf("n%d", tc.innerStart)
				if tc.voice == "2" {
					name = "i0"
				}
				inner := rhythmGroup(t, r.Notation, name, 2)
				got, status, err := r.Notation.TupletNesting(inner.Key, outer.Key)
				require.NoError(t, err)
				rhythmStatus(t, status, tc.status, tc.reason)
				assert.Equal(t, tc.name == "strict", got)
			})
		})
	}
}

func TestRhythmTupletGroupFiltersUseFullMembersAndKeepWholeGroup(t *testing.T) {
	t.Parallel()
	rhythmForms(t, onePart(materialBar(c4("4", "quarter").withStaff("1").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", "")), c4("4", "quarter").withStaff("2").withAttrs(` id="middle"`), c4("4", "quarter").withStaff("1").withAttrs(` id="z"`).withNotations(rhythmTuplet("stop", "1", "")))), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		s := rhythmScope(t, n, "middle")
		markers, err := n.TupletMarkers(s)
		require.NoError(t, err)
		assert.Empty(t, markers)
		groups, err := n.Tuplets(s)
		require.NoError(t, err)
		require.Len(t, groups, 1)
		assert.Equal(t, rhythmMembers(t, n, "a", "middle", "z"), groups[0].Members)
		assert.Len(t, groups[0].Markers, 2)
	})
}

func TestRhythmTupletNeverInfersPortionsFromAggregateTimeModification(t *testing.T) {
	t.Parallel()
	rhythmForms(t, onePart(materialBar(c4("4", "eighth").withTuplet(9, 4, "").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", "")), c4("4", "eighth").withTuplet(9, 4, "").withNotations(rhythmTuplet("stop", "1", "")))), func(t *testing.T, r *musicxml.Result) {
		g := rhythmGroup(t, r.Notation, "a", 1)
		rhythmStatus(t, g.Endpoints, score.ResolutionResolved, "")
		rhythmStatus(t, g.Membership, score.ResolutionResolved, "")
		rhythmStatus(t, g.Reading.CountsReading, score.ResolutionMissing, "tuplet-counts-missing")
		rhythmStatus(t, g.Reading.ActualReading, score.ResolutionMissing, "unit-missing")
		rhythmStatus(t, g.Reading.NormalReading, score.ResolutionMissing, "unit-missing")
		rhythmStatus(t, g.Reading.ScaleReading, score.ResolutionUnavailable, "tuplet-scale-unavailable")
		assert.False(t, g.Reading.Counts.IsSet())
	})
}
