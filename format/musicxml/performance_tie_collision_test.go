package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance15UnknownTieConditionCannotRemoveKnownPairCollision(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, predicate string
		active          *bool
	}{
		{"unknown competing start", "", nil},
		{"false competing start", "2", new(false)},
	} {
		for _, timewise := range []bool{false, true} {
			t.Run(tc.name+"/"+fmt.Sprint(timewise), func(t *testing.T) {
				t.Parallel()
				f := onePart(
					form15Bar("1", form15Forward(), form15Note("a").withTie("start"), form15Note("x").withChord().withTieAttrs("start", ` time-only="`+tc.predicate+`"`)),
					form15Bar("2", form15Note("b").withTie("stop"), form15Backward(` times="1"`)),
				)
				r, _ := form15Read(t, f, timewise)
				_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				p := form15Local(t, d)
				require.True(t, p.Complete)
				form15Route(t, r.Notation, p, "a", "x", "b")
				require.Len(t, p.Notes, 3)
				form15Fraction(t, p.Notes[0].End, 1, 4)
				form15Fraction(t, p.Notes[1].End, 1, 4)
				form15Fraction(t, p.Notes[2].Start, 1, 4)
				for _, n := range p.Notes {
					assert.Equal(t, new(true), n.Condition.Active)
					require.NotZero(t, n.Occurrence.Voice.Target)
					assert.Equal(t, p.Notes[0].Occurrence.Voice.Target, n.Occurrence.Voice.Target)
				}
				markers := nrMarkers(t, r.Notation)
				require.Len(t, markers, 3)
				for i, n := range p.Notes {
					assert.Equal(t, n.Note, markers[i].Note)
				}
				var conditions []musicxml.PassEvaluation
				for _, c := range p.Conditions {
					if c.Evaluation.Carrier == markers[1].Node {
						conditions = append(conditions, c.Evaluation)
						assert.Equal(t, p.Notes[1].Step, c.Step)
					}
				}
				require.Len(t, conditions, 1)
				assert.Equal(t, new(uint64(1)), conditions[0].Pass)
				assert.Equal(t, tc.active, conditions[0].Matches)
				assert.Equal(t, tc.active, conditions[0].Active)
				a := musicxml.VisitMarker{Visit: p.Notes[0].ID, Marker: markers[0].Node}
				x := musicxml.VisitMarker{Visit: p.Notes[1].ID, Marker: markers[1].Node}
				b := musicxml.VisitMarker{Visit: p.Notes[2].ID, Marker: markers[2].Node}
				require.Len(t, p.Ties, 1, "one potential collision component must not be split into a resolved pair and an unknown singleton")
				if tc.active == nil {
					form15Status(t, p.Ties[0].Reading, score.ResolutionUnavailable, "form-tie-unavailable")
					assert.Equal(t, []musicxml.VisitMarker{a, x, b}, p.Ties[0].Candidates)
					assert.Nil(t, p.Ties[0].Start)
					assert.Nil(t, p.Ties[0].Stop)
				} else {
					form15Status(t, p.Ties[0].Reading, score.ResolutionResolved, "")
					assert.Equal(t, []musicxml.VisitMarker{a, b}, p.Ties[0].Candidates)
					assert.Equal(t, &a, p.Ties[0].Start)
					assert.Equal(t, &b, p.Ties[0].Stop)
				}
			})
		}
	}
}

// A nongrace chord member keeps its own duration even when its unvoiced
// grace head has no following main note and therefore supplies no P17 layer.
func TestPerformance15UnknownVoiceTieCannotRemoveKnownPairCollision(t *testing.T) {
	t.Parallel()
	for _, timewise := range []bool{false, true} {
		t.Run(fmt.Sprint(timewise), func(t *testing.T) {
			t.Parallel()
			f := onePart(
				form15Bar("1", form15Note("a").withTie("start"), backup("4"), pitched("E", 4, "", "eighth").asGrace(`<grace/>`).withoutVoice().withAttrs(` id="head"`), form15Note("x").withChord().withoutVoice().withTie("start")),
				form15Bar("2", form15Note("b").withTie("stop")),
			)
			r, _ := form15Read(t, f, timewise)
			n := r.Notation
			x := material(t, n, "x")
			assert.False(t, x.Grace)
			assert.False(t, x.Cue)
			assert.True(t, x.Chord)
			assert.Equal(t, notationID(t, n, "head"), x.Head)
			assert.Equal(t, musicxml.MaterialPitch, x.Kind)
			require.NotNil(t, x.Pitch)
			assert.Equal(t, material(t, n, "a").Pitch, x.Pitch)
			assert.Equal(t, material(t, n, "b").Pitch, x.Pitch)
			require.NotNil(t, x.Time.Start)
			assert.True(t, x.Time.Start.Offset.IsZero())
			form15Fraction(t, x.Time.End, 1, 4)
			source, found, e := n.Source(x.Node)
			require.NoError(t, e)
			require.True(t, found)
			assert.Nil(t, source.Voice)
			o := notationOccurrence(t, notationStructure(t, n), x.Node)
			require.Zero(t, o.Voice.Target, "source-constructor prerequisite: missing raw voice alone is insufficient")
			assert.Equal(t, score.OriginAbsent, o.Voice.Origin)
			_, d := form15Performance(t, n, musicxml.PerformanceOptions{})
			p := form15Local(t, d)
			require.True(t, p.Complete)
			form15Route(t, n, p, "a", "head", "x", "b")
			require.Len(t, p.Notes, 4)
			form15Fraction(t, p.Notes[0].End, 1, 4)
			form15Fraction(t, p.Notes[2].End, 1, 4)
			form15Fraction(t, p.Notes[3].Start, 1, 4)
			require.NotZero(t, p.Notes[0].Occurrence.Voice.Target)
			assert.Equal(t, p.Notes[0].Occurrence.Voice.Target, p.Notes[3].Occurrence.Voice.Target)
			assert.Zero(t, p.Notes[2].Occurrence.Voice.Target)
			for _, i := range []int{0, 2, 3} {
				assert.Equal(t, new(true), p.Notes[i].Condition.Active)
			}
			markers := nrMarkers(t, n)
			require.Len(t, markers, 3)
			a := musicxml.VisitMarker{Visit: p.Notes[0].ID, Marker: markers[0].Node}
			potential := musicxml.VisitMarker{Visit: p.Notes[2].ID, Marker: markers[1].Node}
			b := musicxml.VisitMarker{Visit: p.Notes[3].ID, Marker: markers[2].Node}
			assert.Equal(t, p.Notes[0].Note, markers[0].Note)
			assert.Equal(t, x.Node, markers[1].Note)
			assert.Equal(t, p.Notes[3].Note, markers[2].Note)
			require.Len(t, p.Ties, 1, "unknown voice cannot isolate a potential endpoint from a known pair")
			form15Status(t, p.Ties[0].Reading, score.ResolutionUnavailable, "form-tie-unavailable")
			assert.Equal(t, []musicxml.VisitMarker{a, potential, b}, p.Ties[0].Candidates)
			assert.Nil(t, p.Ties[0].Start)
			assert.Nil(t, p.Ties[0].Stop)
		})
	}
}
