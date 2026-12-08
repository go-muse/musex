package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTempo16PerformanceUsesRealPassAndDoesNotResetOnRepeat(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(form15Bar("1", form15Forward(), form15Note("a")), form15Bar("2", `<sound tempo="60" time-only="1"/>`, form15Note("b"), form15Backward(` times="3"`)))
			r, d := tempo16Read(t, fixture, tw)
			o := tempo16Options(d.Part)
			o.Initial = quarterTempo(120)
			perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			require.Len(t, local.Notes, 6)
			tl, e := perf.Tempo(o)
			require.NoError(t, e)
			data, e := tl.Data()
			require.NoError(t, e)
			require.Len(t, data.Events, 3)
			assert.Equal(t, d.Declarations[0].Node, data.Events[0].Node)
			for i, event := range data.Events {
				assert.Equal(t, d.Declarations[0].Node, event.Node)
				require.NotNil(t, event.Condition)
				assert.Equal(t, new(uint64(i+1)), event.Condition.Pass)
				assert.Equal(t, new(i == 0), event.Active)
			}
			for i, v := range local.Notes {
				got, e := tl.Visit(v.ID, 6, rounding.HalfEven)
				require.NoError(t, e)
				qpm := 60
				if i == 0 {
					qpm = 120
				}
				tempo16Current(t, got.State, qpm)
				wantStart := []string{"0/1", "1/2", "3/2", "5/2", "7/2", "9/2"}
				wantEnd := []string{"1/2", "3/2", "5/2", "7/2", "9/2", "11/2"}
				tempo16Seconds(t, got.Start, wantStart[i], false, 0)
				tempo16Seconds(t, got.End, wantEnd[i], false, 0)
			}
			source, _ := tempo16Timeline(t, r.Notation, o)
			ss := tempo16State(t, source, tempo16Point(tempo16Form(t, r.Notation), 1, "start"))
			assert.Nil(t, ss.Current.QPM)
		})
	}
}
func TestTempo16SoundConditionDoesNotBelongToVisualNeighbors(t *testing.T) {
	t.Parallel()
	fixture := onePart(form15Bar("1", form15Forward(), `<direction><direction-type><metronome><beat-unit>quarter</beat-unit><per-minute>90</per-minute></metronome><words>Allegro</words></direction-type><sound tempo="60" time-only="2"/></direction>`, form15Note("a"), form15Backward(` times="2"`)))
	r, d := tempo16Read(t, fixture, false)
	require.Len(t, d.Declarations, 3)
	for _, v := range d.Declarations {
		if v.Kind == "sound" {
			require.NotNil(t, v.Condition)
		} else {
			assert.Nil(t, v.Condition)
		}
	}
	o := tempo16Options(d.Part)
	for _, v := range d.Declarations {
		if v.Kind == "words" {
			o.Inputs = append(o.Inputs, musicxml.TempoInput{Node: v.Node, Role: "ignore", Basis: "do not choose word guide"})
		}
	}
	perf, _ := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	tl, e := perf.Tempo(o)
	require.NoError(t, e)
	data, e := tl.Data()
	require.NoError(t, e)
	var met, sound []musicxml.TempoEvent
	for _, event := range data.Events {
		for _, v := range d.Declarations {
			if v.Node == event.Node {
				if v.Kind == "metronome" {
					met = append(met, event)
				}
				if v.Kind == "sound" {
					sound = append(sound, event)
				}
			}
		}
	}
	require.Len(t, met, 2)
	require.Len(t, sound, 2)
	for _, event := range met {
		assert.Nil(t, event.Condition)
		assert.Equal(t, new(true), event.Active)
	}
	assert.Equal(t, new(false), sound[0].Active)
	assert.Equal(t, new(true), sound[1].Active)
}
func TestTempo16PerformanceReturnUsesEncounteredContext(t *testing.T) {
	t.Parallel()
	fixture := onePart(form15Bar("1", form15Forward(), tempo16Words("a tempo"), form15Note("a")), form15Bar("2", `<sound tempo="60"/>`, form15Note("b"), form15Backward(` times="2"`)))
	r, d := tempo16Read(t, fixture, false)
	o := tempo16Options(d.Part)
	o.Initial = quarterTempo(120)
	o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[1].Node, Role: "jump", Basis: "C16-21 deviation"}}
	perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	tl, e := perf.Tempo(o)
	require.NoError(t, e)
	notes := form15Local(t, pd).Notes
	require.Len(t, notes, 4)
	first, e := tl.Visit(notes[0].ID, 6, rounding.HalfEven)
	require.NoError(t, e)
	assert.Nil(t, first.State.Current.QPM)
	second, e := tl.Visit(notes[2].ID, 6, rounding.HalfEven)
	require.NoError(t, e)
	tempo16Current(t, second.State, 120)
	assert.Equal(t, new(false), second.State.Deviating)
	assert.False(t, second.Start.Value.IsSet(), "unknown earlier interval remains unknown even after recovery")
}
func TestTempo16IncompletePerformanceHasOnlyProvenFrontier(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(form15Bar("1", form15Forward(), `<sound tempo="120"/>`, form15Note("a")), form15Bar("2", form15Note("b"), form15Backward(""))), false)
	perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	assert.False(t, local.Complete)
	tl, e := perf.Tempo(tempo16Options(d.Part))
	require.NoError(t, e)
	data, e := tl.Data()
	require.NoError(t, e)
	assert.False(t, data.Complete)
	assert.Equal(t, local.Order.Reason, data.Order.Reason)
	assert.NotEmpty(t, data.Frontier)
	f := tempo16Form(t, r.Notation)
	_, e = tl.StateAt(musicxml.TempoPoint{Step: 999, Boundary: tempo16Boundary(f, 0, "start", nil)})
	assert.ErrorIs(t, e, musicxml.ErrTempo)
	assert.False(t, tempo16Projection(t, tl).Reading.Resolution == score.ResolutionResolved)
}
