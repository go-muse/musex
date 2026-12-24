package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Both local positions fit fraction. Adding the pickup length to u's local
// onset requires an 82-digit denominator, beyond fraction's 77-digit limit.
// This exercises unknown absolute onset without an invalid source duration.
func rhythmUnrepresentableOnsetFixture(voice string, cue, beam bool) xdoc {
	u := unpitchedNote("1", "").withVoice(voice).withAttrs(` id="u"`)
	if cue {
		u = u.asCue()
	}
	if beam {
		u = rhythmBeamed(u, rhythmBeam("continue", ""))
	}
	return onePart(meas("1", attributes(divisions("100000000000000010000000000000000000000000000000000000000000000000"), timeSig("4", "4")), c4("1", "").withAttrs(` id="pickup"`)).implicit(),
		meas("2", attributes(divisions("100000000000000030000000000000000000000000000000000000000000000000")), rhythmBeamed(unpitchedNote("1", "").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", "")), rhythmBeam("begin", "")), u, backup("2"), forward("100000000000000030000000000000000000000000000000000000000000000000", "1"),
			rhythmBeamed(unpitchedNote("100000000000000030000000000000000000000000000000000000000000000000", "").withAttrs(` id="z"`).withNotations(rhythmTuplet("stop", "1", "")), rhythmBeam("end", ""))))
}

func TestRhythmUnrepresentablePotentialMemberIsNotSilentlyOmitted(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, voice       string
		cue, beam, blocks bool
	}{{"potential marked", "1", false, true, true}, {"potential unmarked", "1", false, false, true}, {"known other voice excluded first", "2", false, true, false}, {"known other cue excluded first", "1", true, true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, rhythmUnrepresentableOnsetFixture(tc.voice, tc.cue, tc.beam), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				u := material(t, n, "u")
				require.NotNil(t, u.Time.Start)
				assert.Equal(t, "1/400000000000000120000000000000000000000000000000000000000000000000", u.Time.Start.Offset.String())
				g := rhythmGroup(t, n, "a", 1)
				rhythmStatus(t, g.Endpoints, score.ResolutionResolved, "")
				assert.Equal(t, notationID(t, n, "a"), g.Start)
				assert.Equal(t, notationID(t, n, "z"), g.Stop)
				if tc.blocks {
					rhythmStatus(t, g.Membership, score.ResolutionUnavailable, "tuplet-membership-unavailable")
					assert.Empty(t, g.Members)
					assert.Contains(t, g.Membership.Related, u.Node)
				} else {
					rhythmStatus(t, g.Membership, score.ResolutionResolved, "")
					assert.Equal(t, rhythmMembers(t, n, "a", "z"), g.Members)
				}
				groups, err := n.Beams(score.StructureScope{})
				require.NoError(t, err)
				count := 1
				if tc.beam {
					count = 2
				}
				require.Len(t, groups, count)
				for _, b := range groups {
					if len(b.Markers) == 1 {
						rhythmStatus(t, b.Reading, score.ResolutionUnavailable, "beam-context-unavailable")
						assert.Empty(t, b.Members)
						continue
					}
					if tc.blocks && tc.beam {
						rhythmStatus(t, b.Reading, score.ResolutionUnavailable, "beam-context-unavailable")
						assert.Empty(t, b.Members)
					} else {
						rhythmStatus(t, b.Reading, score.ResolutionResolved, "")
						assert.Equal(t, rhythmMembers(t, n, "a", "z"), b.Members)
					}
				}
			})
		})
	}
}

func TestRhythmTupletUnavailableEndpointAndReversedMusicalOrder(t *testing.T) {
	t.Parallel()
	f := rhythmUnrepresentableOnsetFixture("1", false, false)
	// Move the stop marker to the note with an unavailable absolute onset.
	u := unpitchedNote("1", "").withAttrs(` id="u"`).withNotations(rhythmTuplet("stop", "1", ""))
	f.parts[0].measures[1] = meas("2", attributes(divisions("100000000000000030000000000000000000000000000000000000000000000000")), unpitchedNote("1", "").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", "")), u)
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		g := rhythmGroup(t, r.Notation, "a", 1)
		rhythmStatus(t, g.Endpoints, score.ResolutionUnavailable, "position-unavailable")
		assert.Zero(t, g.Start)
		assert.Zero(t, g.Stop)
		assert.Empty(t, g.Members)
		rhythmStatus(t, g.Membership, score.ResolutionUnavailable, "tuplet-endpoints-unavailable")
	})
	rhythmForms(t, onePart(materialBar(c4("4", "quarter").withNotations(rhythmTuplet("stop", "1", "")), c4("4", "quarter").withNotations(rhythmTuplet("start", "1", "")))), func(t *testing.T, r *musicxml.Result) {
		gs, err := r.Notation.Tuplets(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, gs, 1)
		rhythmStatus(t, gs[0].Endpoints, score.ResolutionUnavailable, "tuplet-order-unavailable")
		assert.Zero(t, gs[0].Start)
		assert.Empty(t, gs[0].Members)
	})
}

func TestRhythmTupletAcceptsEstablishedDerivedVoice(t *testing.T) {
	t.Parallel()
	rhythmForms(t, onePart(materialBar(c4("4", "quarter").withoutVoice().withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", "")), rest("4", "quarter").withoutVoice().withAttrs(` id="middle"`), c4("4", "quarter").withoutVoice().withAttrs(` id="z"`).withNotations(rhythmTuplet("stop", "1", "")))), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		binding := notationOccurrence(t, notationStructure(t, n), notationID(t, n, "a")).Voice
		assert.Equal(t, score.OriginDerived, binding.Origin)
		assert.NotZero(t, binding.Target)
		g := rhythmGroup(t, n, "a", 1)
		rhythmStatus(t, g.Membership, score.ResolutionResolved, "")
		assert.Equal(t, rhythmMembers(t, n, "a", "middle", "z"), g.Members)
	})
}

func TestRhythmTupletNestingDoesNotInventMembersForAnUnavailableGroup(t *testing.T) {
	t.Parallel()
	f := rhythmUnrepresentableOnsetFixture("1", false, false)
	f.parts[0].measures[0] = meas("1", attributes(divisions("100000000000000010000000000000000000000000000000000000000000000000"), timeSig("4", "4")), c4("1", "").withAttrs(` id="pickup"`).withNotations(rhythmTuplet("start", "2", ""))).implicit()
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		inner, outer := rhythmGroup(t, n, "a", 1), rhythmGroup(t, n, "pickup", 2)
		got, status, err := n.TupletNesting(inner.Key, outer.Key)
		require.NoError(t, err)
		assert.False(t, got)
		rhythmStatus(t, status, score.ResolutionUnavailable, "tuplet-nesting-unavailable")
		assert.Equal(t, []score.StructureID{outer.Key, inner.Key}, status.Related, "source order is independent of query argument order")
		reverse, reverseStatus, err := n.TupletNesting(outer.Key, inner.Key)
		require.NoError(t, err)
		assert.False(t, reverse)
		rhythmStatus(t, reverseStatus, score.ResolutionUnavailable, "tuplet-nesting-unavailable")
		assert.Equal(t, []score.StructureID{outer.Key, inner.Key}, reverseStatus.Related)
	})
}
