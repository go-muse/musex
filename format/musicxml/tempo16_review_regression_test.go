package musicxml_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/tempomap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTempo16InactiveMomentRetainsResolvedGradual(t *testing.T) {
	t.Parallel()
	for _, performance := range []bool{false, true} {
		for _, tw := range []bool{false, true} {
			t.Run(fmt.Sprintf("performance=%t/timewise=%t", performance, tw), func(t *testing.T) {
				t.Parallel()
				middle := `<sound tempo="100"/>`
				if performance {
					middle = `<sound tempo="100" time-only="2"/>`
				}
				items := []any{tempo16Words("ritardando"), c4("8", "half"), middle, c4("8", "half"), `<sound tempo="60"/>`}
				if performance {
					items = append([]any{form15Forward()}, items...)
					items = append(items, form15Backward(` times="1"`))
				}
				fixture := onePart(form15Measure("1", attributes(divisions("4"), timeSig("4", "4")), items...))
				r, d := tempo16Read(t, fixture, tw)
				require.Len(t, d.Declarations, 3)
				o := tempo16Options(d.Part)
				o.Initial = quarterTempo(120)
				o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[0].Node, Law: tempomap.LinearSpeed, Basis: "R1 explicit linear speed"}}
				var tl *musicxml.TempoTimeline
				if performance {
					p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
					require.True(t, form15Local(t, pd).Complete)
					var e error
					tl, e = p.Tempo(o)
					require.NoError(t, e)
				} else {
					o.Inputs = append(o.Inputs, musicxml.TempoInput{Node: d.Declarations[1].Node, Role: "ignore", Basis: "R1 explicit exclusion"})
					tl, _ = tempo16Timeline(t, r.Notation, o)
				}
				data, e := tl.Data()
				require.NoError(t, e)
				require.Len(t, data.Events, 3)
				require.Len(t, data.Moments, 3)
				require.Len(t, data.Graduals, 1)
				assert.Equal(t, d.Declarations[1].Node, data.Events[1].Node)
				assert.Equal(t, new(false), data.Events[1].Active)
				if performance {
					require.NotNil(t, data.Events[1].Condition)
					assert.Equal(t, new(uint64(1)), data.Events[1].Condition.Pass)
					assert.Equal(t, new(false), data.Events[1].Condition.Active)
				} else {
					assert.Equal(t, "ignore", data.Events[1].Role)
				}
				moment := data.Moments[1]
				assert.Contains(t, moment.Events, data.Events[1].ID)
				tempo16Fraction(t, moment.Position, 1, 2)
				for _, sample := range []struct {
					name  string
					state musicxml.TempoState
				}{{"before", moment.Before}, {"after", moment.After}, {"state-at", tempo16State(t, tl, data.Events[1].Point)}} {
					t.Run(sample.name, func(t *testing.T) {
						state := sample.state
						tempo16Current(t, state, 90)
						tempo16Fraction(t, state.Main.QPM, 120, 1)
						tempo16Fraction(t, state.Initial.QPM, 120, 1)
						assert.Equal(t, new(true), state.Deviating)
						require.NotNil(t, state.Current.Origin)
						assert.Equal(t, data.Graduals[0].Start, state.Current.Origin.Moment)
						assert.False(t, state.Current.Origin.Parameter)
					})
				}
				tempo16Resolved(t, data.Reading)
				from, to := data.Moments[0].Points[0], data.Moments[2].Points[0]
				tempo16Between(t, tl, from, to, "2772589/1000000", true)
				projection := tempo16Projection(t, tl)
				tempo16Resolved(t, projection.Reading)
				tempo16Resolved(t, projection.Coverage)
				tempo16Resolved(t, projection.MapReading)
				require.Len(t, projection.Intervals, 2)
				assert.True(t, projection.Intervals[0].From.MustFraction().Equal(fraction.FromInt(0)))
				assert.True(t, projection.Intervals[0].To.MustFraction().Equal(fraction.MustNew(1, 2)))
				assert.True(t, projection.Intervals[1].From.MustFraction().Equal(fraction.MustNew(1, 2)))
				assert.True(t, projection.Intervals[1].To.MustFraction().Equal(fraction.FromInt(1)))
				assert.True(t, projection.Intervals[0].Map.Equal(projection.Intervals[1].Map), "both slices retain the full original curve")
				require.True(t, projection.Map.IsSet())
				seconds, e := projection.Map.Between(tempomap.MustAt(projection.Intervals[0].From), tempomap.MustAt(projection.Intervals[1].To), 6, rounding.HalfEven)
				require.NoError(t, e)
				tempo16Seconds(t, musicxml.TempoElapsed{Value: seconds, Reading: projection.MapReading}, "2772589/1000000", true, 6)
			})
		}
	}
}

func TestTempo16OpposingGradualCandidatesAreOrderIndependent(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		for _, tw := range []bool{false, true} {
			t.Run(fmt.Sprintf("reverse=%t/timewise=%t", reverse, tw), func(t *testing.T) {
				t.Parallel()
				words := []string{"ritardando", "accelerando"}
				if reverse {
					slices.Reverse(words)
				}
				r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Words(words[0]), tempo16Words(words[1]), c4("16", "whole"), `<sound tempo="60"/>`)), tw)
				require.Len(t, d.Declarations, 3)
				f := tempo16Form(t, r.Notation)
				for _, ignored := range []string{"", "accelerando", "ritardando"} {
					t.Run("ignore="+ignored, func(t *testing.T) {
						o := tempo16Options(d.Part)
						o.Initial = quarterTempo(120)
						for i, word := range words {
							input := musicxml.TempoInput{Node: d.Declarations[i].Node, Law: tempomap.LinearSpeed, Basis: "R2 explicit linear speed"}
							if word == ignored {
								input.Role, input.Law = "ignore", 0
							}
							o.Inputs = append(o.Inputs, input)
						}
						tl, data := tempo16Timeline(t, r.Notation, o)
						require.Len(t, data.Events, 3)
						for i, event := range data.Events {
							assert.Equal(t, d.Declarations[i].Node, event.Node)
						}
						elapsed, e := tl.Between(tempo16Point(f, 0, "start"), tempo16Point(f, 0, "end"), 6, rounding.HalfEven)
						require.NoError(t, e)
						switch ignored {
						case "accelerando":
							tempo16Seconds(t, elapsed, "2772589/1000000", true, 6)
						case "ritardando":
							assert.False(t, elapsed.Value.IsSet())
							tempo16Unavailable(t, elapsed.Reading, "tempo-gradual-direction-conflict")
						default:
							tempo16Unavailable(t, data.Moments[0].Reading, "tempo-candidate-conflict")
							tempo16Unavailable(t, data.Reading, "tempo-candidate-conflict")
							assert.False(t, elapsed.Value.IsSet(), "conflicting simultaneous directions cannot select a curve")
							tempo16Unavailable(t, elapsed.Reading, "tempo-candidate-conflict")
						}
					})
				}
			})
		}
	}
}

func TestTempo16DotsDistinguishRangeFromArithmeticLimit(t *testing.T) {
	// Process these large raw inputs sequentially. The independent bound for
	// a whole note is (2^(dots+1)-1)/2^dots, with dots+1 bits per component.
	// The test counts source dots; it does not construct either large power.
	for _, tc := range []struct {
		dots   int
		reason string
	}{{65531, "tempo-number-range"}, {65535, "tempo-number-range"}, {65536, "tempo-arithmetic-limit"}, {65537, "tempo-arithmetic-limit"}} {
		for _, tw := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/timewise=%t", tc.dots, tw), func(t *testing.T) {
				body := tempo16Note("whole", strings.Repeat(`<metronome-dot/>`, tc.dots))
				_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(body), c4("16", "whole"))), tw)
				reading := tempo16Only(t, d)
				assert.Equal(t, "single-side", reading.Form)
				assert.False(t, reading.Exact.IsSet())
				tempo16Unavailable(t, reading.RelationReading, "tempo-relation-missing")
				require.Len(t, reading.Sides, 1)
				side := reading.Sides[0]
				tempo16Unavailable(t, side.Reading, tc.reason)
				assert.Nil(t, side.Value)
				require.Len(t, side.Values, 1)
				assert.False(t, side.Values[0].Written.IsSet())
				assert.Nil(t, side.Values[0].Value)
				tempo16Unavailable(t, side.Values[0].Reading, tc.reason)
				raw := d.Declarations[0].Metronome.Content
				require.Len(t, raw, 1)
				assert.Equal(t, "metronome-note", raw[0].Kind)
				require.Len(t, raw[0].Children, tc.dots+1)
				assert.Equal(t, new("whole"), raw[0].Children[0].Text)
				allDots := true
				for _, dot := range raw[0].Children[1:] {
					if dot.Kind != "metronome-dot" {
						allDots = false
						break
					}
				}
				assert.True(t, allDots, "all original dots remain source components")
			})
		}
	}
}

func TestTempo16TupletPresentationHasAddressedSourceProblem(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, attrs   string
		bracket, show *string
		problem       bool
	}{
		{"absent", "", nil, nil, false},
		{"known explicit", ` bracket="yes" show-number="both"`, new("yes"), new("both"), false},
		{"unknown bracket", ` bracket="mystery"`, new("mystery"), nil, true},
		{"unknown show-number", ` show-number="mystery"`, nil, new("mystery"), true},
		{"both unknown", ` bracket="mystery" show-number="mystery"`, new("mystery"), new("mystery"), true},
	} {
		for _, tw := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/timewise=%t", tc.name, tw), func(t *testing.T) {
				t.Parallel()
				body := tempo16Note("eighth", tempo16Tuplet("start", "3", "2", tc.attrs)) + tempo16Note("eighth", tempo16Tuplet("stop", "3", "2", ""))
				r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(body), c4("16", "whole"))), tw)
				reading := tempo16Only(t, d)
				assert.Equal(t, "single-side", reading.Form)
				tempo16Unavailable(t, reading.RelationReading, "tempo-relation-missing")
				require.Len(t, reading.Sides, 1)
				side := reading.Sides[0]
				tempo16Resolved(t, side.Reading)
				tempo16Fraction(t, side.Value, 1, 6)
				require.Len(t, side.Links, 1)
				assert.Equal(t, "tuplet", side.Links[0].Kind)
				tempo16Resolved(t, side.Links[0].Reading)
				tempo16Fraction(t, side.Links[0].Ratio, 2, 3)
				raw := tempo16Components(d.Declarations[0].Metronome.Content, "metronome-tuplet")
				require.Len(t, raw, 2)
				assert.Equal(t, tc.bracket, raw[0].Bracket)
				assert.Equal(t, tc.show, raw[0].ShowNumber)
				assert.Nil(t, raw[1].Bracket)
				assert.Nil(t, raw[1].ShowNumber)
				problems, e := r.Notation.Problems()
				require.NoError(t, e)
				found := false
				for _, problem := range problems {
					if problem.Code != "tempo-structure-invalid" {
						continue
					}
					assert.True(t, tc.problem, "known or absent presentation must not produce a source problem")
					if problem.Node == raw[0].Node || (problem.Node == d.Declarations[0].Node && slices.Contains(problem.Related, raw[0].Node)) {
						found = true
					}
				}
				assert.Equal(t, tc.problem, found, "problem must address the offending marker directly or through its declaration")
			})
		}
	}
}
