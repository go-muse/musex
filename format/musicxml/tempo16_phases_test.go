package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/tempomap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tempo16Phases() xdoc {
	return onePart(
		tempo16Bar("1", tempo16Words("ritardando"), c4("16", "whole").withAttrs(` id="n1"`), `<sound tempo="60"/>`),
		tempo16Bar("2", `<sound tempo="90"/>`, c4("16", "whole").withAttrs(` id="n2"`)),
		tempo16Bar("3", tempo16Words("ritardando"), c4("16", "whole").withAttrs(` id="n3"`), `<sound tempo="45"/>`),
		tempo16Bar("4", `<sound tempo="120"/>`, c4("16", "whole").withAttrs(` id="n4"`)))
}
func tempo16PhaseOptions(d musicxml.TempoData) musicxml.TempoOptions {
	o := tempo16Options(d.Part)
	o.Initial = quarterTempo(120)
	for _, v := range d.Declarations {
		if v.Kind == "words" {
			o.Inputs = append(o.Inputs, musicxml.TempoInput{Node: v.Node, Law: tempomap.LinearSpeed, Basis: "F1-F3 linear speed"})
		}
	}
	return o
}
func TestTempo16PhasesKeepLeftLimitsAndRoundWholeQuery(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, tempo16Phases(), tw)
			o := tempo16PhaseOptions(d)
			tl, data := tempo16Timeline(t, r.Notation, o)
			f := tempo16Form(t, r.Notation)
			assert.True(t, data.Complete)
			require.Len(t, data.Graduals, 2)
			tempo16Fraction(t, data.Graduals[0].Target.QPM, 60, 1)
			tempo16Fraction(t, data.Graduals[1].Target.QPM, 45, 1)
			tempo16Between(t, tl, tempo16Point(f, 0, "start"), tempo16Point(f, 1, "end"), "5439255/1000000", true)
			tempo16Between(t, tl, tempo16Point(f, 0, "start"), tempo16Point(f, 3, "end"), "1392005/125000", true)
			half := musicxml.TempoPoint{Boundary: tempo16Boundary(f, 0, "point", new(fraction.MustNew(1, 2)))}
			otherHalf := musicxml.TempoPoint{Boundary: tempo16Boundary(f, 2, "point", new(fraction.MustNew(1, 2)))}
			tempo16Between(t, tl, half, otherHalf, "5822831/1000000", true)
			// Independent F2 subinterval: (16/3) ln 2, not a rescaled rounded total.
			tempo16Between(t, tl, tempo16Point(f, 2, "start"), tempo16Point(f, 2, "end"), "3696785/1000000", true)
			for _, i := range []int{0, 2} {
				a, b := tempo16Point(f, i, "end"), tempo16Point(f, i+1, "start")
				tempo16Between(t, tl, a, b, "0/1", false)
				left, right := tempo16State(t, tl, a), tempo16State(t, tl, b)
				if i == 0 {
					tempo16Current(t, left, 60)
					tempo16Current(t, right, 90)
				} else {
					tempo16Current(t, left, 45)
					tempo16Current(t, right, 120)
				}
			}
			start, e := tl.Start(tempo16Point(f, 1, "end"), 6, rounding.HalfEven)
			require.NoError(t, e)
			tempo16Seconds(t, start, "5439255/1000000", true, 6)
			projection := tempo16Projection(t, tl)
			tempo16Resolved(t, projection.Coverage)
			tempo16Resolved(t, projection.Reading)
			assert.False(t, projection.Map.IsSet())
			tempo16Unavailable(t, projection.MapReading, "tempo-map-unrepresentable")
			require.Len(t, projection.Intervals, 4)
			assert.True(t, projection.Intervals[0].Map.MustTempoAt(tempomap.MustAt(projection.Intervals[0].To), quarterTempo(60).MustUnit()).MustEqualSpeed(quarterTempo(60)))
			// The public interval decomposition itself is independently constrained.
			sum, e := tempomap.SumIntervals(projection.Intervals, 6, rounding.HalfEven)
			require.NoError(t, e)
			tempo16ResultValue(t, sum, "1392005/125000")
			perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			before, e := perf.Data()
			require.NoError(t, e)
			pt, e := perf.Tempo(o)
			require.NoError(t, e)
			require.Len(t, local.Notes, 4)
			for _, tc := range []struct {
				index      int
				start, end string
				sa, ea     bool
			}{{0, "0/1", "2772589/1000000", false, true}, {1, "2772589/1000000", "5439255/1000000", true, true}, {2, "5439255/1000000", "9136040/1000000", true, true}, {3, "9136040/1000000", "1392005/125000", true, true}} {
				v, e := pt.Visit(local.Notes[tc.index].ID, 6, rounding.HalfEven)
				require.NoError(t, e)
				tempo16Seconds(t, v.Start, tc.start, tc.sa, 6)
				tempo16Seconds(t, v.End, tc.end, tc.ea, 6)
			}
			after, e := perf.Data()
			require.NoError(t, e)
			assert.Equal(t, before, after)
		})
	}
}
func TestTempo16ExactEndpointWithUnknownRoleIsStillNumeric(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Words("ritardando"), c4("16", "whole"), `<sound tempo="60"/>`), tempo16Bar("2", c4("16", "whole")), tempo16Bar("3", tempo16Words("a tempo"), c4("16", "whole"))), false)
	o := tempo16Options(d.Part)
	o.AbsoluteRole = ""
	o.Initial = quarterTempo(120)
	o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[0].Node, Law: tempomap.LinearSpeed, Basis: "F4 exact endpoint"}}
	tl, data := tempo16Timeline(t, r.Notation, o)
	f := tempo16Form(t, r.Notation)
	require.Len(t, data.Graduals, 1)
	g := data.Graduals[0]
	require.NotNil(t, g.End)
	tempo16Fraction(t, g.Target.QPM, 60, 1)
	tempo16Resolved(t, g.Bounds)
	tempo16Resolved(t, g.Reading)
	tempo16Between(t, tl, tempo16Point(f, 0, "start"), tempo16Point(f, 0, "end"), "2772589/1000000", true)
	half := musicxml.TempoPoint{Boundary: tempo16Boundary(f, 0, "point", new(fraction.MustNew(1, 2)))}
	tempo16Current(t, tempo16State(t, tl, half), 90)
	tempo16Between(t, tl, tempo16Point(f, 0, "start"), half, "143841/125000", true)
	tempo16Between(t, tl, tempo16Point(f, 1, "start"), tempo16Point(f, 1, "end"), "4/1", false)
	s := tempo16State(t, tl, tempo16Point(f, 1, "start"))
	tempo16Current(t, s, 60)
	assert.Nil(t, s.Main.QPM)
	assert.Nil(t, s.Deviating)
	assert.Nil(t, tempo16State(t, tl, tempo16Point(f, 2, "start")).Current.QPM)
	p := tempo16Projection(t, tl)
	assert.NotEmpty(t, p.Intervals)
	assert.False(t, p.Map.IsSet())
	tempo16Unavailable(t, p.Reading, "")
}
func TestTempo16ZeroDurationNeverNeedsTempo(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(tempo16Bar("1", c4w())), false)
	o := tempo16Options(d.Part)
	tl, _ := tempo16Timeline(t, r.Notation, o)
	p := tempo16Point(tempo16Form(t, r.Notation), 0, "start")
	v, e := tl.Between(p, p, 1000, rounding.Down)
	require.NoError(t, e)
	tempo16Seconds(t, v, "0/1", false, 0)
	positive, e := tl.Between(p, tempo16Point(tempo16Form(t, r.Notation), 0, "end"), 6, rounding.HalfEven)
	require.NoError(t, e)
	assert.False(t, positive.Value.IsSet())
}
