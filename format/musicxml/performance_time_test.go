package musicxml_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance15ConditionalNoteDoesNotShortenTimeOrMaskTiePredicate(t *testing.T) {
	t.Parallel()
	a := form15Note("a").withAttrs(` time-only="1,3"`).withTieAttrs("start", ` time-only="3"`)
	b := form15Note("b").withTieAttrs("stop", ` time-only="3"`)
	r, f := form15Read(t, onePart(form15Bar("1", form15Forward(), a), form15Bar("2", b, form15Backward(` times="3"`))), false)
	p, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, d)
	require.True(t, local.Complete)
	form15Route(t, r.Notation, local, "a", "b", "a", "b", "a", "b")
	form15Fraction(t, local.Duration, 6, 4)
	for i, v := range local.Notes {
		form15Fraction(t, v.Start, i, 4)
		form15Fraction(t, v.End, i+1, 4)
		assert.Equal(t, new(i != 2), v.Condition.Active)
	}
	tie := form15Condition(t, musicxml.FormData{Conditions: []musicxml.PassCondition{f.Conditions[1]}}, "tie")
	var evaluated []musicxml.PassEvaluation
	for _, v := range local.Conditions {
		if v.Evaluation.Carrier == tie.Node {
			evaluated = append(evaluated, v.Evaluation)
		}
	}
	require.Len(t, evaluated, 3)
	assert.Equal(t, new(false), evaluated[0].Matches)
	assert.Equal(t, new(false), evaluated[0].Active)
	assert.Equal(t, new(true), evaluated[2].Active)
	require.Len(t, local.Ties, 1)
	edge := local.Ties[0]
	form15Status(t, edge.Reading, score.ResolutionResolved, "")
	require.NotNil(t, edge.Start)
	require.NotNil(t, edge.Stop)
	assert.Equal(t, local.Notes[4].ID, edge.Start.Visit)
	assert.Equal(t, local.Notes[5].ID, edge.Stop.Visit)
	for _, v := range local.Notes {
		c, e := p.Context(v.ID)
		require.NoError(t, e)
		form15Status(t, c.Composition, score.ResolutionUnavailable, "form-context-composition-unavailable")
	}
}

func TestPerformance15TieUsesVisitEndpointsRatherThanRawStringEquality(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, start, stop string
		reason            string
		resolution        score.StructureResolution
	}{
		{"different strings same known pass", ` time-only="1,3"`, ` time-only="1"`, "", score.ResolutionResolved},
		{"unvisited stop", ` time-only="1"`, ` time-only="2"`, "form-tie-end-missing", score.ResolutionMissing},
		{"unknown predicate", ` time-only=""`, ` time-only="1"`, "form-tie-unavailable", score.ResolutionUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := form15Read(t, onePart(form15Bar("1", form15Forward(), form15Note("a").withTieAttrs("start", tc.start)), form15Bar("2", form15Note("b").withTieAttrs("stop", tc.stop), form15Backward(` times="1"`))), false)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			p := form15Local(t, d)
			require.True(t, p.Complete)
			require.NotEmpty(t, p.Ties)
			assert.Equal(t, tc.resolution, p.Ties[0].Reading.Resolution)
			assert.Equal(t, tc.reason, p.Ties[0].Reading.Reason)
			if tc.resolution == score.ResolutionResolved {
				require.NotNil(t, p.Ties[0].Start)
				require.NotNil(t, p.Ties[0].Stop)
				assert.NotEqual(t, p.Ties[0].Start.Visit, p.Ties[0].Stop.Visit)
			}
		})
	}
	t.Run("equal chord endpoints remain ambiguous", func(t *testing.T) {
		t.Parallel()
		r, _ := form15Read(t, onePart(form15Bar("1", form15Note("a").withTie("start"), form15Note("b").withChord().withTie("start")), form15Bar("2", form15Note("c").withTie("stop"))), false)
		_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
		p := form15Local(t, d)
		require.NotEmpty(t, p.Ties)
		form15Status(t, p.Ties[0].Reading, score.ResolutionAmbiguous, "form-tie-ambiguous")
		assert.Len(t, p.Ties[0].Candidates, 3)
		assert.Nil(t, p.Ties[0].Start)
		assert.Nil(t, p.Ties[0].Stop)
	})
}

func TestPerformance15IntrameasureJumpSeparatesOnsetFromExitCarrier(t *testing.T) {
	t.Parallel()
	r, _ := form15Read(t, onePart(meas("1", attributes(divisions("4"), timeSig("2", "4")), form15Note("a"), `<sound fine="yes" tempo="63"/>`, form15Note("b")), form15Bar("2", form15Note("c"), `<sound dacapo="yes"/>`)), false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	require.True(t, p.Complete)
	form15Route(t, r.Notation, p, "a", "b", "c", "a")
	form15Fraction(t, p.Duration, 1, 1)
	assert.Equal(t, "fine", p.Steps[len(p.Steps)-1].Transition)
}

func TestPerformance15CrossingTailIsNotClippedOrRevisitedAtCut(t *testing.T) {
	t.Parallel()
	for _, jump := range []bool{false, true} {
		name := "next"
		if jump {
			name = "jump"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			marker := `<sound segno="S"><offset>-4</offset></sound>`
			if jump {
				marker = `<sound dacapo="yes"><offset>-4</offset></sound>`
			}
			r, _ := form15Read(t, onePart(meas("1", attributes(divisions("4"), timeSig("2", "4")), c4("8", "half").withAttrs(` id="long"`), marker)), false)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 12}})
			p := form15Local(t, d)
			require.NotEmpty(t, p.Notes)
			if jump {
				assert.Nil(t, p.Notes[0].End)
				form15Status(t, p.Notes[0].Timing, score.ResolutionUnavailable, "form-crossing-duration-unavailable")
			} else {
				require.Len(t, p.Notes, 1)
				form15Fraction(t, p.Notes[0].Start, 0, 1)
				form15Fraction(t, p.Notes[0].End, 1, 2)
			}
		})
	}
}

func TestPerformance15NumericFineSeparatesOrderAndTiming(t *testing.T) {
	t.Parallel()
	r, _ := form15Read(t, form15DC("2.5", `dacapo="yes"`), false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	assert.True(t, p.Complete)
	form15Route(t, r.Notation, p, "n1", "n2", "n3", "n4", "n5", "n6", "n1", "n2", "n3")
	form15Status(t, p.Order, score.ResolutionResolved, "")
	form15Status(t, p.Timing, score.ResolutionUnavailable, "form-fine-duration-unavailable")
	assert.Nil(t, p.Duration)
}

func TestPerformance15MultivoiceGridAndChordIdentity(t *testing.T) {
	t.Parallel()
	r, f := form15Read(t, onePart(meas("same", form15Forward(), attributes(divisions("4"), timeSig("4", "4"), `<staves>2</staves>`), c4("16", "whole").withAttrs(` id="a"`).withStaff("1"), c4("16", "whole").withAttrs(` id="b"`).withStaff("2").withChord(), backup("16"), form15Note("c").withVoice("2"), form15Backward(` times="2"`))), false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	require.True(t, p.Complete)
	form15Fraction(t, f.Measures[0].Length, 1, 1)
	form15Fraction(t, p.Duration, 2, 1)
	require.Len(t, p.Notes, 6)
	assert.NotEqual(t, p.Notes[0].Note, p.Notes[1].Note)
	assert.NotEqual(t, p.Notes[0].ID, p.Notes[3].ID)
	assert.Equal(t, p.Notes[0].Note, p.Notes[3].Note)
	for _, v := range p.Notes[:3] {
		form15Fraction(t, v.Start, 0, 1)
	}
	for _, v := range p.Notes[3:] {
		form15Fraction(t, v.Start, 1, 1)
	}
	assert.NotEqual(t, p.Notes[0].Occurrence.Staff.Target, p.Notes[1].Occurrence.Staff.Target)
}

func TestPerformance15CueGraceAndUnpitchedRemainSourceVisits(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", form15Forward(), attributes(divisions("4"), timeSig("2", "4")), form15Note("grace").asGrace(`<grace/>`), form15Note("cue").asCue(), unpitchedNote("4", "quarter").withAttrs(` id="unpitched"`), form15Backward(` times="2"`)))
	r, _ := form15Read(t, f, false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	form15Route(t, r.Notation, p, "grace", "cue", "unpitched", "grace", "cue", "unpitched")
	for _, v := range p.Notes {
		s, ok, e := r.Notation.Source(v.Note)
		require.NoError(t, e)
		require.True(t, ok)
		assert.NotNil(t, s.XMLID)
	}
}

func TestPerformance15ChildActiveUsesThreeValuedParentConjunction(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, note, tie string
		matches, active *bool
	}{
		{"false parent and unknown child", "2", "", nil, new(false)},
		{"unknown parent and false child", "", "2", new(false), new(false)},
		{"unknown parent and true child", "", "1", new(true), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, f := form15Read(t, onePart(form15Bar("1", form15Forward(), form15Note("a").withAttrs(` time-only="`+tc.note+`"`).withTieAttrs("start", ` time-only="`+tc.tie+`"`), form15Backward(` times="1"`))), false)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			p := form15Local(t, d)
			tie := form15Condition(t, f, "tie")
			var rows []musicxml.PassEvaluation
			for _, c := range p.Conditions {
				if c.Evaluation.Carrier == tie.Node {
					rows = append(rows, c.Evaluation)
				}
			}
			require.Len(t, rows, 1)
			assert.Equal(t, tc.matches, rows[0].Matches)
			assert.Equal(t, tc.active, rows[0].Active)
			assert.True(t, p.Complete)
		})
	}
}

func TestPerformance15TieCanConnectAcrossRepeatBoundaryWithoutChangingSource(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), form15Note("first").withTieAttrs("stop", ` time-only="2"`)), form15Bar("2", form15Note("last").withTieAttrs("start", ` time-only="1"`), form15Backward(` times="2"`)))
	r, _ := form15Read(t, f, false)
	source, e := r.Notation.NoteRelationsForNote(notationID(t, r.Notation, "first"))
	require.NoError(t, e)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	require.True(t, p.Complete)
	form15Route(t, r.Notation, p, "first", "last", "first", "last")
	require.Len(t, p.Ties, 1)
	link := p.Ties[0]
	form15Status(t, link.Reading, score.ResolutionResolved, "")
	require.NotNil(t, link.Start)
	require.NotNil(t, link.Stop)
	assert.Equal(t, p.Notes[1].ID, link.Start.Visit)
	assert.Equal(t, p.Notes[2].ID, link.Stop.Visit)
	after, e := r.Notation.NoteRelationsForNote(notationID(t, r.Notation, "first"))
	require.NoError(t, e)
	assert.Equal(t, source, after)
}

func TestPerformance15EveryNoteChildConjoinsItsParentCondition(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, note, child   string
		own, active, parent *bool
	}{
		{"false parent true child", "2", "1", new(true), new(false), new(false)},
		{"false parent unknown child", "2", "", nil, new(false), new(false)},
		{"unknown parent false child", "", "2", new(false), new(false), nil},
		{"unknown parent true child", "", "1", new(true), nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := form15Nine(tc.child)
			for i, s := range f.parts[0].measures[0].content {
				s = strings.ReplaceAll(s, `id="conditional" time-only="`+tc.child+`"`, `id="conditional" time-only="`+tc.note+`"`)
				s = strings.ReplaceAll(s, `times="3"`, `times="1"`)
				f.parts[0].measures[0].content[i] = s
			}
			r, form := form15Read(t, f, false)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			p := form15Local(t, d)
			require.True(t, p.Complete)
			require.Len(t, p.Notes, 1)
			note := p.Notes[0]
			assert.Equal(t, tc.parent, note.Condition.Matches)
			for _, kind := range []string{"lyric", "assess", "wait", "other-listen"} {
				t.Run(kind, func(t *testing.T) {
					c := form15Condition(t, form, kind)
					assert.Equal(t, note.Note, c.Owner)
					var visits []musicxml.ConditionVisit
					for _, v := range p.Conditions {
						if v.Evaluation.Carrier == c.Node {
							visits = append(visits, v)
						}
					}
					require.Len(t, visits, 1)
					v := visits[0]
					assert.Equal(t, note.Step, v.Step)
					assert.Equal(t, new(uint64(1)), v.Evaluation.Pass)
					assert.Equal(t, tc.own, v.Evaluation.Matches, "own predicate must survive parent suppression")
					assert.Equal(t, tc.active, v.Evaluation.Active, "effective predicate is a three-valued conjunction")
				})
			}
			// A neighboring note never becomes the owner of sound or listening-state.
			for _, kind := range []string{"sound", "sync", "other-listening"} {
				c := form15Condition(t, form, kind)
				for _, v := range p.Conditions {
					if v.Evaluation.Carrier == c.Node {
						assert.Equal(t, tc.own, v.Evaluation.Matches)
						assert.Equal(t, tc.own, v.Evaluation.Active)
					}
				}
			}
		})
	}
}
