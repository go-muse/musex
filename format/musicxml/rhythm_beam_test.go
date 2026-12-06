package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func rhythmBeam(value, attrs string) string    { return `<beam` + attrs + `>` + value + `</beam>` }
func rhythmBeamed(n xnote, beams string) xnote { n.beam = beams; return n }

// C12-5/6: only explicit markers form members, across staff and bar boundaries.
func TestRhythmBeamsLevelsFanHooksAndCrossStaff(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(
		rhythmBeamed(c4("2", "eighth").withStaff("1").withAttrs(` id="a"`), rhythmBeam("begin", "")+rhythmBeam("begin", ` number="2" fan="accel" repeater="yes"`)),
		c4("2", "eighth").withChord().withAttrs(` id="unmarked-chord"`),
		c4("2", "eighth").withAttrs(` id="unmarked"`),
		rhythmBeamed(c4("2", "eighth").withStaff("2").withAttrs(` id="b"`), rhythmBeam("continue", ` fan="rit"`)+rhythmBeam("end", ` number="2"`))),
		meas("2", rhythmBeamed(c4("2", "eighth").withStaff("2").withAttrs(` id="c"`), rhythmBeam("end", "")),
			rhythmBeamed(c4("2", "eighth").withAttrs(` id="hook"`), rhythmBeam("forward hook", "")),
			rhythmBeamed(c4("2", "eighth").withAttrs(` id="next-a"`), rhythmBeam("begin", "")),
			rhythmBeamed(c4("2", "eighth").withAttrs(` id="next-b"`), rhythmBeam("end", ""))))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ms, err := n.BeamMarkers(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, ms, 8)
		assert.Nil(t, ms[0].Number)
		assert.Equal(t, uint64(1), ms[0].EffectiveNumber)
		assert.Nil(t, ms[0].Fan)
		assert.Equal(t, "none", ms[0].EffectiveFan)
		assert.Nil(t, ms[0].Repeater)
		assert.False(t, ms[0].EffectiveRepeater)
		assert.Equal(t, new(uint64(2)), ms[1].Number)
		assert.Equal(t, new("accel"), ms[1].Fan)
		assert.Equal(t, "accel", ms[1].EffectiveFan)
		assert.Equal(t, new("yes"), ms[1].Repeater)
		assert.True(t, ms[1].EffectiveRepeater)
		assert.Equal(t, "rit", ms[2].EffectiveFan)
		for _, m := range ms {
			rhythmStatus(t, m.Defaults, score.ResolutionResolved, "")
		}
		sources := notationSources(t, n, "beam")
		require.Len(t, sources, 8)
		for i, name := range []string{"a", "a", "b", "b", "c", "hook", "next-a", "next-b"} {
			assert.Equal(t, sources[i].Node, ms[i].Node)
			assert.Equal(t, notationID(t, n, name), ms[i].Note)
		}
		part, voice := notationID(t, n, "P1"), rhythmScope(t, n, "a").Voice
		a, b, c := notationID(t, n, "a"), notationID(t, n, "b"), notationID(t, n, "c")
		nextA, nextB := notationID(t, n, "next-a"), notationID(t, n, "next-b")
		want := []musicxml.BeamGroup{
			{Key: sources[0].Node, Part: part, Voice: voice, Level: 1, Start: a, Stop: c, Markers: []score.StructureID{sources[0].Node, sources[2].Node, sources[4].Node}, Members: []score.StructureID{a, b, c}},
			{Key: sources[1].Node, Part: part, Voice: voice, Level: 2, Start: a, Stop: b, Markers: []score.StructureID{sources[1].Node, sources[3].Node}, Members: []score.StructureID{a, b}},
			{Key: sources[5].Node, Part: part, Voice: voice, Level: 1, Hook: "forward hook", Markers: []score.StructureID{sources[5].Node}, Members: rhythmMembers(t, n, "hook")},
			{Key: sources[6].Node, Part: part, Voice: voice, Level: 1, Start: nextA, Stop: nextB, Markers: []score.StructureID{sources[6].Node, sources[7].Node}, Members: []score.StructureID{nextA, nextB}},
		}
		check := func(expected, got musicxml.BeamGroup) {
			t.Helper()
			rhythmStatus(t, got.Reading, score.ResolutionResolved, "")
			// Resolved Related permits nil or an empty slice. All group fields
			// below have exact, nonempty expected lists and source-derived IDs.
			got.Reading = musicxml.RhythmStatus{}
			assert.Equal(t, expected, got)
		}
		gs, err := n.Beams(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, gs, len(want))
		seen := map[score.StructureID]int{}
		for i, g := range gs {
			check(want[i], g)
			for _, id := range g.Markers {
				seen[id]++
			}
		}
		for _, source := range sources {
			assert.Equal(t, 1, seen[source.Node], "each raw beam belongs to exactly one expected group")
		}
		filtered, err := n.Beams(rhythmScope(t, n, "b"))
		require.NoError(t, err)
		require.Len(t, filtered, 2)
		check(want[0], filtered[0])
		check(want[1], filtered[1])
	})
}

func TestRhythmBeamConservativeChainsAndDuplicateHooks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		rows       [][]string
		reason     string
		resolution score.StructureResolution
		groups     int
	}{
		{"orphan end", [][]string{{"end"}}, "beam-end-missing", score.ResolutionMissing, 1},
		{"orphan continue", [][]string{{"continue"}}, "beam-end-missing", score.ResolutionMissing, 1},
		{"open", [][]string{{"begin"}, {"continue"}}, "beam-end-missing", score.ResolutionMissing, 1},
		{"second begin", [][]string{{"begin"}, {"begin"}, {"end"}}, "beam-chain-ambiguous", score.ResolutionAmbiguous, 1},
		{"duplicate forward hooks", [][]string{{"forward hook", "forward hook"}}, "beam-chain-ambiguous", score.ResolutionAmbiguous, 1},
		{"duplicate opposing hooks", [][]string{{"forward hook", "backward hook"}}, "beam-chain-ambiguous", score.ResolutionAmbiguous, 1},
		{"hook and begin", [][]string{{"forward hook", "begin"}, {"continue"}, {"end"}}, "beam-chain-ambiguous", score.ResolutionAmbiguous, 1},
		{"duplicate hooks followed by end", [][]string{{"forward hook", "backward hook"}, {"continue"}, {"end"}}, "beam-chain-ambiguous", score.ResolutionAmbiguous, 1},
		{"duplicate end", [][]string{{"begin"}, {"end", "end"}}, "beam-chain-ambiguous", score.ResolutionAmbiguous, 1},
		{"unknown", [][]string{{"begin"}, {"invented"}, {"end"}}, "beam-value-unavailable", score.ResolutionUnavailable, 1},
		{"hook inside ambiguous region", [][]string{{"begin"}, {"begin"}, {"backward hook"}, {"end"}}, "beam-chain-ambiguous", score.ResolutionAmbiguous, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := []any{}
			count := 0
			for i, values := range tc.rows {
				bs := ""
				for _, v := range values {
					bs += rhythmBeam(v, "")
					count++
				}
				items = append(items, rhythmBeamed(c4("2", "eighth").withAttrs(fmt.Sprintf(` id="n%d"`, i)), bs))
			}
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				ms, err := n.BeamMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, ms, count)
				gs, err := n.Beams(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, gs, tc.groups)
				seen := map[score.StructureID]int{}
				for _, g := range gs {
					assert.NotZero(t, g.Key)
					require.NotEmpty(t, g.Markers)
					assert.Equal(t, g.Markers[0], g.Key)
					for _, id := range g.Markers {
						seen[id]++
					}
					if g.Hook != "" {
						assert.Equal(t, "hook inside ambiguous region", tc.name)
						assert.Equal(t, "backward hook", g.Hook)
						assert.Len(t, g.Members, 1)
						rhythmStatus(t, g.Reading, score.ResolutionResolved, "")
						continue
					}
					rhythmStatus(t, g.Reading, tc.resolution, tc.reason)
					assert.Zero(t, g.Start)
					assert.Zero(t, g.Stop)
					assert.Empty(t, g.Members)
					if tc.groups == 1 {
						assert.Len(t, g.Markers, count)
					} else {
						assert.Len(t, g.Markers, count-1)
					}
				}
				for _, m := range ms {
					assert.Equal(t, 1, seen[m.Node], "each marker belongs to exactly one nonempty record")
				}
			})
		})
	}
}

func TestRhythmBeamDefaultsAndContextIsolation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, attrs string
		number      uint64
		fan         string
		repeater    bool
		valid       bool
	}{
		{"explicit defaults", ` number="1" fan="none" repeater="no"`, 1, "none", false, true},
		{"max level", ` number="8" fan="rit" repeater="yes"`, 8, "rit", true, true},
		{"zero", ` number="0" fan="rit" repeater="yes"`, 0, "rit", true, false},
		{"above max", ` number="9" fan="accel" repeater="no"`, 0, "accel", false, false},
		{"huge number", ` number="18446744073709551615" fan="rit" repeater="yes"`, 0, "rit", true, false},
		{"unknown fan", ` fan="alien" repeater="yes"`, 1, "", true, false},
		{"unknown repeater", ` fan="rit" repeater="maybe"`, 1, "rit", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(rhythmBeamed(c4("2", "eighth"), rhythmBeam("begin", tc.attrs)), rhythmBeamed(c4("2", "eighth"), rhythmBeam("end", tc.attrs)))), func(t *testing.T, r *musicxml.Result) {
				ms, err := r.Notation.BeamMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, ms, 2)
				for _, m := range ms {
					assert.Equal(t, tc.number, m.EffectiveNumber)
					assert.Equal(t, tc.fan, m.EffectiveFan)
					assert.Equal(t, tc.repeater, m.EffectiveRepeater)
					switch tc.name {
					case "zero":
						assert.Equal(t, new(uint64(0)), m.Number)
					case "above max":
						assert.Equal(t, new(uint64(9)), m.Number)
					case "huge number":
						assert.Equal(t, new(^uint64(0)), m.Number)
					case "unknown fan":
						assert.Equal(t, new("alien"), m.Fan)
					case "unknown repeater":
						assert.Equal(t, new("maybe"), m.Repeater)
					}
					if tc.valid {
						rhythmStatus(t, m.Defaults, score.ResolutionResolved, "")
					} else {
						rhythmStatus(t, m.Defaults, score.ResolutionUnavailable, "beam-default-unavailable")
						assert.Equal(t, []score.StructureID{m.Node}, m.Defaults.Related)
					}
				}
				gs, err := r.Notation.Beams(score.StructureScope{})
				require.NoError(t, err)
				if tc.number == 0 {
					require.Len(t, gs, 2)
					for _, g := range gs {
						rhythmStatus(t, g.Reading, score.ResolutionUnavailable, "beam-context-unavailable")
						assert.Empty(t, g.Members)
					}
				} else {
					require.Len(t, gs, 1)
					rhythmStatus(t, gs[0].Reading, score.ResolutionResolved, "")
				}
			})
		})
	}
	// Equal level numbers in different voice/cue/grace contexts never pair.
	for _, kind := range []string{"voice", "cue", "grace"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			a, b := c4("2", "eighth"), c4("2", "eighth")
			switch kind {
			case "voice":
				b = b.withVoice("2")
			case "cue":
				b = b.asCue()
			case "grace":
				b = b.asGrace(`<grace/>`)
			}
			rhythmForms(t, onePart(materialBar(rhythmBeamed(a, rhythmBeam("begin", "")), rhythmBeamed(b, rhythmBeam("end", "")))), func(t *testing.T, r *musicxml.Result) {
				gs, err := r.Notation.Beams(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, gs, 2)
				for _, g := range gs {
					rhythmStatus(t, g.Reading, score.ResolutionMissing, "beam-end-missing")
					assert.Empty(t, g.Members)
				}
			})
		})
	}
}

func TestRhythmBeamUnknownVoiceMarkerBlocksPotentialGraceChain(t *testing.T) {
	t.Parallel()
	for _, withMarker := range []bool{false, true} {
		t.Run(fmt.Sprint(withMarker), func(t *testing.T) {
			t.Parallel()
			first := rhythmBeamed(c4("", "eighth").asGrace(`<grace/>`).withAttrs(` id="a"`), rhythmBeam("begin", ""))
			middle := c4("", "eighth").asGrace(`<grace/>`).withoutVoice().withAttrs(` id="unknown"`)
			if withMarker {
				middle = rhythmBeamed(middle, rhythmBeam("continue", ""))
			}
			last := rhythmBeamed(c4("", "eighth").asGrace(`<grace/>`).withAttrs(` id="z"`), rhythmBeam("end", ""))
			rhythmForms(t, onePart(materialBar(c4("4", "quarter"), first, middle, last)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				o := notationOccurrence(t, notationStructure(t, n), notationID(t, n, "unknown"))
				assert.Zero(t, o.Voice.Target, "orphan grace has no established derived voice")
				gs, err := n.Beams(score.StructureScope{})
				require.NoError(t, err)
				if !withMarker {
					require.Len(t, gs, 1)
					rhythmStatus(t, gs[0].Reading, score.ResolutionResolved, "")
					assert.Equal(t, rhythmMembers(t, n, "a", "z"), gs[0].Members)
				} else {
					require.Len(t, gs, 2)
					for _, g := range gs {
						rhythmStatus(t, g.Reading, score.ResolutionUnavailable, "beam-context-unavailable")
						assert.Empty(t, g.Members)
						assert.Zero(t, g.Start)
						assert.Zero(t, g.Stop)
					}
				}
			})
		})
	}
}

func TestRhythmBeamMusicalMemberOrderDiffersFromSourceMarkerOrder(t *testing.T) {
	t.Parallel()
	rhythmForms(t, onePart(materialBar(forward("4", "1"), rhythmBeamed(c4("2", "eighth").withAttrs(` id="stop"`), rhythmBeam("end", "")), backup("6"), rhythmBeamed(c4("2", "eighth").withAttrs(` id="start"`), rhythmBeam("begin", "")))), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ms, err := n.BeamMarkers(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, ms, 2)
		gs, err := n.Beams(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, gs, 1)
		g := gs[0]
		rhythmStatus(t, g.Reading, score.ResolutionResolved, "")
		assert.Equal(t, ms[0].Node, g.Key)
		assert.Equal(t, []score.StructureID{ms[0].Node, ms[1].Node}, g.Markers)
		assert.Equal(t, rhythmMembers(t, n, "start", "stop"), g.Members)
		assert.Equal(t, notationID(t, n, "start"), g.Start)
		assert.Equal(t, notationID(t, n, "stop"), g.Stop)
	})
}

func TestRhythmLocalHookInterruptsAnOpenChainWithoutClosingIt(t *testing.T) {
	t.Parallel()
	rhythmForms(t, onePart(materialBar(rhythmBeamed(c4("2", "eighth"), rhythmBeam("begin", "")), rhythmBeamed(c4("2", "eighth").withAttrs(` id="hook"`), rhythmBeam("backward hook", "")), rhythmBeamed(c4("2", "eighth"), rhythmBeam("end", "")))), func(t *testing.T, r *musicxml.Result) {
		gs, err := r.Notation.Beams(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, gs, 3)
		for i, g := range gs {
			assert.Len(t, g.Markers, 1)
			assert.Zero(t, g.Start)
			assert.Zero(t, g.Stop)
			if i == 1 {
				assert.Equal(t, "backward hook", g.Hook)
				assert.Equal(t, rhythmMembers(t, r.Notation, "hook"), g.Members)
				rhythmStatus(t, g.Reading, score.ResolutionResolved, "")
			} else {
				assert.Empty(t, g.Hook)
				assert.Empty(t, g.Members)
				rhythmStatus(t, g.Reading, score.ResolutionMissing, "beam-end-missing")
			}
		}
	})
}
