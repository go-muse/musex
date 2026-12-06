package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRhythmTupletChordEndpointRelatedNamesOnlyTheObstacle(t *testing.T) {
	t.Parallel()
	for _, chordStart := range []bool{false, true} {
		name := "stop"
		if chordStart {
			name = "start"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start := c4("4", "quarter").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", ""))
			stop := c4("4", "quarter").withAttrs(` id="z"`).withNotations(rhythmTuplet("stop", "1", ""))
			items := []any{}
			obstacle := "z"
			if chordStart {
				items = append(items, c4("4", "quarter"))
				start = start.withChord()
				obstacle = "a"
			}
			items = append(items, start)
			if !chordStart {
				items = append(items, c4("4", "quarter"))
				stop = stop.withChord()
			}
			items = append(items, stop)
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				g := rhythmGroup(t, n, "a", 1)
				rhythmStatus(t, g.Endpoints, score.ResolutionResolved, "")
				assert.Equal(t, notationID(t, n, "a"), g.Start)
				assert.Equal(t, notationID(t, n, "z"), g.Stop)
				rhythmStatus(t, g.Membership, score.ResolutionUnavailable, "tuplet-chord-membership-unavailable")
				assert.Empty(t, g.Members)
				assert.Equal(t, []score.StructureID{notationID(t, n, obstacle)}, g.Membership.Related)
			})
		})
	}
}

func TestRhythmTupletEndpointContextHasPriorityOverChord(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"different voice", "different cue", "grace endpoint"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			head := c4("4", "quarter")
			stop := c4("4", "quarter").withChord().withAttrs(` id="z"`).withNotations(rhythmTuplet("stop", "1", ""))
			switch kind {
			case "different voice":
				head = head.withVoice("2")
				stop = stop.withVoice("2")
			case "different cue":
				head = head.asCue()
				stop = stop.asCue()
			case "grace endpoint":
				head = head.asGrace(`<grace/>`)
				stop = stop.asGrace(`<grace/>`)
			}
			f := onePart(materialBar(c4("4", "quarter").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", "")), head, stop, c4("4", "quarter")))
			rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				g := rhythmGroup(t, n, "a", 1)
				require.True(t, material(t, n, "z").Chord)
				rhythmStatus(t, g.Endpoints, score.ResolutionResolved, "")
				assert.Equal(t, notationID(t, n, "a"), g.Start)
				assert.Equal(t, notationID(t, n, "z"), g.Stop)
				rhythmStatus(t, g.Membership, score.ResolutionUnavailable, "tuplet-context-unavailable")
				assert.Empty(t, g.Members)
			})
		})
	}
}

func TestRhythmTupletConflictRelatedUsesSourceOrderForReversedXMLPair(t *testing.T) {
	t.Parallel()
	for _, stopVoice := range []string{"1", "2"} {
		t.Run("stop voice "+stopVoice, func(t *testing.T) {
			t.Parallel()
			startPortions := rhythmPortion("actual", "3", "eighth", 0) + rhythmPortion("normal", "2", "eighth", 0)
			stopPortions := rhythmPortion("actual", "5", "eighth", 0) + rhythmPortion("normal", "2", "eighth", 0)
			f := onePart(materialBar(forward("4", "1"), c4("4", "quarter").withVoice(stopVoice).withAttrs(` id="z"`).withNotations(rhythmTuplet("stop", "1", stopPortions)), backup("8"), c4("4", "quarter").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "1", startPortions))))
			rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				sources := notationSources(t, n, "tuplet")
				require.Len(t, sources, 2)
				markers, err := n.TupletMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, markers, 2)
				assert.Equal(t, notationID(t, n, "z"), markers[0].Note)
				assert.Equal(t, notationID(t, n, "a"), markers[1].Note)
				g, found, err := n.Tuplet(sources[0].Node)
				require.NoError(t, err)
				require.True(t, found)
				rhythmStatus(t, g.Endpoints, score.ResolutionResolved, "")
				want := []score.StructureID{sources[0].Node, sources[1].Node}
				for _, status := range []musicxml.RhythmStatus{g.Reading.CountsReading, g.Reading.ScaleReading} {
					rhythmStatus(t, status, score.ResolutionAmbiguous, "tuplet-reading-conflict")
					assert.Equal(t, want, status.Related)
				}
				if stopVoice == "2" {
					rhythmStatus(t, g.Membership, score.ResolutionUnavailable, "tuplet-context-unavailable")
					assert.Equal(t, []score.StructureID{notationID(t, n, "z"), notationID(t, n, "a")}, g.Membership.Related)
				}
			})
		})
	}
}
