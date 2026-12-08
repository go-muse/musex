package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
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

func TestTempo16NonlinearExitPrecedesLandingAndDoesNotReplaySkippedEnd(t *testing.T) {
	t.Parallel()
	fixture := onePart(
		form15Bar("1", `<sound tempo="120"/>`, form15Note("a"), `<sound tempo="60"/>`),
		meas("2", attributes(divisions("4"), timeSig("2", "4")), form15Note("b"), `<sound tempo="90" dacapo="yes"/>`, form15Note("c"), `<sound tempo="30"/>`))
	r, d := tempo16Read(t, fixture, false)
	require.Len(t, d.Declarations, 4)
	perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	form15Route(t, r.Notation, local, "a", "b", "a", "b", "c")
	tl, e := perf.Tempo(tempo16Options(d.Part))
	require.NoError(t, e)
	data, e := tl.Data()
	require.NoError(t, e)
	require.Len(t, data.Events, 7)
	for i, source := range []int{0, 1, 2, 0, 1, 2, 3} {
		assert.Equal(t, d.Declarations[source].Node, data.Events[i].Node, "event %d", i)
	}
	// 90 is reached at the jump's exit, whereas the old 30 right-end is
	// skipped. The landing replays only the destination's 120 entry.
	exit, landing := data.Events[2].Point, data.Events[3].Point
	assert.NotEqual(t, exit.Step, landing.Step)
	assert.NotEqual(t, exit.Boundary.Measure, landing.Boundary.Measure)
	tempo16Current(t, tempo16State(t, tl, exit), 90)
	tempo16Current(t, tempo16State(t, tl, landing), 120)
	tempo16Between(t, tl, exit, landing, "0/1", false)
	for i, want := range []struct {
		start, end string
		speed      int
	}{
		{"0/1", "1/2", 120}, {"1/2", "3/2", 60}, {"3/2", "2/1", 120}, {"2/1", "3/1", 60}, {"3/1", "11/3", 90},
	} {
		visit, e := tl.Visit(local.Notes[i].ID, 6, rounding.HalfEven)
		require.NoError(t, e)
		tempo16Current(t, visit.State, want.speed)
		tempo16Seconds(t, visit.Start, want.start, false, 0)
		tempo16Seconds(t, visit.End, want.end, false, 0)
	}
}

func TestTempo16VisitIntegratesTempoAfterOnsetAndPreservesUnknownTail(t *testing.T) {
	t.Parallel()
	for _, jump := range []bool{false, true} {
		t.Run(fmt.Sprint(jump), func(t *testing.T) {
			t.Parallel()
			attrs := ` tempo="60"`
			if jump {
				attrs += ` dacapo="yes"`
			}
			fixture := onePart(meas("1", attributes(divisions("4"), timeSig("2", "4")), c4("8", "half").withAttrs(` id="long"`), `<sound`+attrs+`><offset>-4</offset></sound>`))
			r, d := tempo16Read(t, fixture, false)
			o := tempo16Options(d.Part)
			o.Initial = quarterTempo(120)
			perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 12}})
			local := form15Local(t, pd)
			require.NotEmpty(t, local.Notes)
			assert.Equal(t, notationID(t, r.Notation, "long"), local.Notes[0].Note)
			tl, e := perf.Tempo(o)
			require.NoError(t, e)
			visit, e := tl.Visit(local.Notes[0].ID, 6, rounding.HalfEven)
			require.NoError(t, e)
			tempo16Current(t, visit.State, 120)
			tempo16Seconds(t, visit.Start, "0/1", false, 0)
			if jump {
				assert.Nil(t, local.Notes[0].End)
				assert.Equal(t, "form-crossing-duration-unavailable", local.Notes[0].Timing.Reason)
				assert.False(t, visit.End.Value.IsSet())
				tempo16Unavailable(t, visit.End.Reading, "form-crossing-duration-unavailable")
			} else {
				require.Len(t, local.Notes, 1, "a cut does not create another onset")
				// Half note: first quarter at120 (1/2s), second at60 (1s).
				tempo16Seconds(t, visit.End, "3/2", false, 0)
			}
		})
	}
}

func TestTempo16ConditionalNoteVisitsKeepTheirTimeAxis(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, raw string
		active    []*bool
	}{
		{"false on second pass", "1,3", []*bool{new(true), new(false), new(true)}},
		{"unknown on every pass", "", []*bool{nil, nil, nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixture := onePart(form15Bar("1", form15Forward(), `<sound tempo="120"/>`, form15Note("conditional").withAttrs(` time-only="`+tc.raw+`"`), form15Backward(` times="3"`)))
			r, d := tempo16Read(t, fixture, false)
			perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			form15Route(t, r.Notation, local, "conditional", "conditional", "conditional")
			tl, e := perf.Tempo(tempo16Options(d.Part))
			require.NoError(t, e)
			for i, note := range local.Notes {
				visit, e := tl.Visit(note.ID, 6, rounding.HalfEven)
				require.NoError(t, e)
				assert.Equal(t, note.ID, visit.Visit)
				assert.Equal(t, notationID(t, r.Notation, "conditional"), visit.Condition.Carrier)
				assert.Equal(t, new(uint64(i+1)), visit.Condition.Pass)
				assert.Equal(t, tc.active[i], visit.Condition.Active)
				assert.Equal(t, note.Condition, visit.Condition)
				tempo16Current(t, visit.State, 120)
				tempo16Seconds(t, visit.Start, fmt.Sprintf("%d/2", i), false, 0)
				tempo16Seconds(t, visit.End, fmt.Sprintf("%d/2", i+1), false, 0)
			}
			projection := tempo16Projection(t, tl)
			tempo16Fraction(t, projection.Duration, 3, 4)
			tempo16Resolved(t, projection.Coverage)
		})
	}
}

func TestTempo16UnknownSoundConditionIsNeitherAppliedNorIgnored(t *testing.T) {
	t.Parallel()
	fixture := onePart(form15Bar("1", form15Forward(), `<sound tempo="60" time-only=""/>`, form15Note("a"), form15Backward(` times="2"`)))
	r, d := tempo16Read(t, fixture, false)
	o := tempo16Options(d.Part)
	o.Initial = quarterTempo(120)
	perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.Len(t, local.Notes, 2)
	tl, e := perf.Tempo(o)
	require.NoError(t, e)
	data, e := tl.Data()
	require.NoError(t, e)
	require.Len(t, data.Events, 2)
	for i, event := range data.Events {
		assert.Equal(t, d.Declarations[0].Node, event.Node)
		require.NotNil(t, event.Condition)
		assert.Equal(t, new(uint64(i+1)), event.Condition.Pass)
		assert.Nil(t, event.Condition.Active)
		assert.Nil(t, event.Active)
		tempo16Unavailable(t, event.Reading, "tempo-condition-unavailable")
		visit, e := tl.Visit(local.Notes[i].ID, 6, rounding.HalfEven)
		require.NoError(t, e)
		assert.Nil(t, visit.State.Current.QPM, "neither unconditional60 nor ignored/fallback120")
		assert.False(t, visit.End.Value.IsSet())
	}
	projection := tempo16Projection(t, tl)
	assert.Empty(t, projection.Intervals)
	assert.False(t, projection.Map.IsSet())
	tempo16Fraction(t, data.Duration, 1, 2)
	// The unknown predicate affects tempo, not the known musical axis.
	tempo16Resolved(t, data.Timing)
	assert.True(t, fraction.MustNew(1, 2).Equal(*projection.Duration))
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

func TestTempo16LocalTimeSurvivesGlobalAxisOverflow(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, tempo16OverflowFixture(), tw)
			f := tempo16Form(t, r.Notation)
			require.Len(t, f.Measures, 3)
			for _, measure := range f.Measures {
				require.NotNil(t, measure.Length)
				tempo16Resolved(t, measure.Timing)
			}
			tempo16Fraction(t, f.Measures[1].Length, 1, 4)
			tempo16Fraction(t, f.Measures[2].Length, 1, 4)
			perf, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			require.True(t, local.Complete)
			tempo16Resolved(t, local.Order)
			assert.Nil(t, local.Duration)
			tempo16Unavailable(t, local.Timing, "form-time-overflow")
			require.Len(t, local.Steps, 102)
			require.Len(t, local.Notes, 2)
			form15Route(t, r.Notation, local, "late-a", "late-b")
			late := local.Steps[100:]
			for i, step := range late {
				assert.Equal(t, tempo16Boundary(f, i+1, "start", nil), step.From)
				assert.Equal(t, tempo16Boundary(f, i+1, "end", nil), step.To)
				assert.Nil(t, step.Start)
				assert.Nil(t, step.End)
			}
			tl, e := perf.Tempo(tempo16Options(d.Part))
			require.NoError(t, e)
			data, e := tl.Data()
			require.NoError(t, e)
			assert.True(t, data.Complete)
			tempo16Resolved(t, data.Order)
			assert.Nil(t, data.Duration)
			tempo16Unavailable(t, data.Timing, "form-time-overflow")
			require.Len(t, data.Events, 1)
			assert.Equal(t, d.Declarations[0].Node, data.Events[0].Node)
			assert.Nil(t, data.Events[0].Position)
			from := musicxml.TempoPoint{Step: late[0].ID, Boundary: late[0].From}
			middle := musicxml.TempoPoint{Step: late[1].ID, Boundary: late[1].From}
			to := musicxml.TempoPoint{Step: late[1].ID, Boundary: late[1].To}
			for _, point := range []musicxml.TempoPoint{from, middle, to} {
				tempo16Current(t, tempo16State(t, tl, point), 120)
				start, e := tl.Start(point, 6, rounding.HalfEven)
				require.NoError(t, e)
				assert.False(t, start.Value.IsSet(), "unknown global start is not zero")
				tempo16Unavailable(t, start.Reading, "")
				assert.NotEmpty(t, start.Reading.Reason)
			}
			// These exact differences use known local quarter lengths, even
			// though none of the late absolute coordinates can be represented.
			tempo16Between(t, tl, from, middle, "1/2", false)
			tempo16Between(t, tl, middle, to, "1/2", false)
			tempo16Between(t, tl, from, to, "1/1", false)
			for _, note := range local.Notes {
				assert.Nil(t, note.Start)
				assert.Nil(t, note.End)
				visit, e := tl.Visit(note.ID, 6, rounding.HalfEven)
				require.NoError(t, e)
				tempo16Current(t, visit.State, 120)
				assert.False(t, visit.Start.Value.IsSet())
				assert.False(t, visit.End.Value.IsSet())
			}
			projection := tempo16Projection(t, tl)
			assert.Nil(t, projection.Duration)
			assert.Empty(t, projection.Intervals, "late locally known time has no absolute interval")
			assert.False(t, projection.Map.IsSet())
			tempo16Unavailable(t, projection.Coverage, "")
		})
	}
}
