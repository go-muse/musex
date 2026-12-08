package musicxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTempo16VisitStatePreservesUnplacedCandidate(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(tempo16Bar("1", `<direction><direction-type><metronome><beat-unit>quarter</beat-unit><per-minute>90</per-minute></metronome></direction-type><offset>20</offset></direction>`, `<sound tempo="120"/>`, c4("16", "whole")))
			r, d := tempo16Read(t, fixture, tw)
			require.Len(t, d.Declarations, 2)
			require.Equal(t, "metronome", d.Declarations[0].Kind)
			perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			require.True(t, local.Complete)
			require.Len(t, local.Notes, 1)
			tl, e := perf.Tempo(tempo16Options(d.Part))
			require.NoError(t, e)
			before, e := tl.Data()
			require.NoError(t, e)
			assert.Contains(t, before.Unplaced, d.Declarations[0].Node)
			tempo16Unavailable(t, before.Order, "tempo-position-unavailable")
			f := tempo16Form(t, r.Notation)
			onset := musicxml.TempoPoint{Step: local.Notes[0].Step, Boundary: tempo16Boundary(f, 0, "start", nil)}
			state := tempo16State(t, tl, onset)
			assert.Nil(t, state.Current.QPM)
			tempo16Unavailable(t, state.Current.Reading, "tempo-position-unavailable")
			visit, e := tl.Visit(local.Notes[0].ID, 6, rounding.HalfEven)
			require.NoError(t, e)
			assert.Nil(t, visit.State.Current.QPM, "an unplaced candidate also affects the real note onset")
			tempo16Unavailable(t, visit.State.Current.Reading, "tempo-position-unavailable")
			after, e := tl.Data()
			require.NoError(t, e)
			assert.Equal(t, before, after)
			performanceAfter, e := perf.Data()
			require.NoError(t, e)
			assert.Equal(t, pd, performanceAfter)
		})
	}
}

func TestTempo16VisitAtEventFrontierKeepsUnavailableState(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(tempo16Bar("1", `<sound tempo="120"/>`, c4("8", "half"), `<sound tempo="60"/>`, c4("8", "half")))
			r, d := tempo16Read(t, fixture, tw)
			perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			require.True(t, local.Complete)
			require.Len(t, local.Notes, 2)
			tempo16Fraction(t, local.Notes[1].Start, 1, 2)
			o := tempo16Options(d.Part)
			o.MaxEvents = 1
			tl, e := perf.Tempo(o)
			require.NoError(t, e)
			data, e := tl.Data()
			require.NoError(t, e)
			assert.False(t, data.Complete)
			require.NotEmpty(t, data.Frontier)
			tempo16Fraction(t, data.Duration, 1, 2)
			tempo16Unavailable(t, data.Order, "tempo-resource-limit")
			f := tempo16Form(t, r.Notation)
			onset := musicxml.TempoPoint{Step: local.Notes[1].Step, Boundary: tempo16Boundary(f, 0, "point", new(fraction.MustNew(1, 2)))}
			state := tempo16State(t, tl, onset)
			assert.Nil(t, state.Current.QPM)
			tempo16Unavailable(t, state.Current.Reading, "tempo-resource-limit")
			visit, e := tl.Visit(local.Notes[1].ID, 6, rounding.HalfEven)
			require.NoError(t, e, "the existing note onset is exactly at the admitted frontier")
			assert.Nil(t, visit.State.Current.QPM)
			tempo16Unavailable(t, visit.State.Current.Reading, "tempo-resource-limit")
			tempo16Seconds(t, visit.Start, "1/1", false, 0)
			assert.False(t, visit.End.Value.IsSet())
			tempo16Unavailable(t, visit.End.Reading, "tempo-resource-limit")
		})
	}
}

func TestTempo16VisitEndBeyondEventFrontierIsNotPrefix(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(tempo16Bar("1", `<sound tempo="120"/>`, c4("16", "whole"), `<sound tempo="60"><offset>-8</offset></sound>`))
			r, d := tempo16Read(t, fixture, tw)
			perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			require.True(t, local.Complete)
			require.Len(t, local.Notes, 1)
			tempo16Fraction(t, local.Notes[0].Start, 0, 1)
			tempo16Fraction(t, local.Notes[0].End, 1, 1)
			o := tempo16Options(d.Part)
			o.MaxEvents = 1
			tl, e := perf.Tempo(o)
			require.NoError(t, e)
			before, e := tl.Data()
			require.NoError(t, e)
			assert.False(t, before.Complete)
			require.Len(t, before.Events, 1)
			require.NotEmpty(t, before.Frontier)
			tempo16Fraction(t, before.Duration, 1, 2)
			tempo16Unavailable(t, before.Order, "tempo-resource-limit")
			prefix, e := tl.Start(before.Frontier[0], 6, rounding.HalfEven)
			require.NoError(t, e)
			tempo16Seconds(t, prefix, "1/1", false, 0)
			visit, e := tl.Visit(local.Notes[0].ID, 6, rounding.HalfEven)
			require.NoError(t, e)
			tempo16Current(t, visit.State, 120)
			tempo16Seconds(t, visit.Start, "0/1", false, 0)
			// The exact one-second prefix stops halfway through this note;
			// it must not be reported as the note's complete end time.
			assert.False(t, visit.End.Value.IsSet())
			tempo16Unavailable(t, visit.End.Reading, "tempo-resource-limit")
			after, e := tl.Data()
			require.NoError(t, e)
			assert.Equal(t, before, after)
			performanceAfter, e := perf.Data()
			require.NoError(t, e)
			assert.Equal(t, pd, performanceAfter)
		})
	}
}

func BenchmarkTempo16SourceTempoInputs(b *testing.B) {
	for _, size := range []int{512, 2048, 8192} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			fixture := onePart(tempo16Bar("1", strings.Repeat(`<sound tempo="120"/>`, size), c4("16", "whole")))
			doc, e := mx.Decode(strings.NewReader(fixture.partwise()))
			if e != nil {
				b.Fatal(e)
			}
			r, e := musicxml.Import(doc)
			if e != nil {
				b.Fatal(e)
			}
			parts, e := r.Notation.PartProjections()
			if e != nil || len(parts) != 1 {
				b.Fatal("missing source part", e)
			}
			part := parts[0].Node
			data, e := r.Notation.Tempos(part)
			if e != nil || len(data.Declarations) != size {
				b.Fatal("missing tempo declarations", e)
			}
			o := tempo16Options(part)
			for _, declaration := range data.Declarations {
				o.Inputs = append(o.Inputs, musicxml.TempoInput{Node: declaration.Node, Role: "main", Basis: "explicit benchmark input"})
			}
			form, e := r.Notation.Form(part)
			if e != nil {
				b.Fatal(e)
			}
			b.ReportAllocs()
			var timeline *musicxml.TempoTimeline
			for b.Loop() {
				timeline, e = r.Notation.SourceTempo(o)
				if e != nil {
					b.Fatal(e)
				}
			}
			// b.Loop stops the timer before these checks and detached copies.
			if timeline == nil || !timeline.IsSet() {
				b.Fatal("missing timeline")
			}
			got, e := timeline.Data()
			if e != nil || !got.Complete || len(got.Events) != size || len(got.Options.Inputs) != size || got.Reading.Resolution != score.ResolutionResolved {
				b.Fatal("incomplete explicit-input timeline", e)
			}
			for i, event := range got.Events {
				if event.Node != data.Declarations[i].Node || event.Input == nil || *event.Input != i || event.Role != "main" || event.Reading.Resolution != score.ResolutionResolved {
					b.Fatalf("incorrect explicit input at event %d", i)
				}
			}
			state, e := timeline.StateAt(tempo16Point(form, 0, "start"))
			if e != nil || state.Current.QPM == nil || !state.Current.QPM.Equal(fraction.FromInt(120)) {
				b.Fatal("incorrect current speed", e)
			}
		})
	}
}
