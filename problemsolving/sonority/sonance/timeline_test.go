package sonance_test

import (
	"math"
	"sync"
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tlPos(num, den int) duration.Position { return duration.MustNewPosition(num, den) }

func tlEvent(num, den int, ns ...note.Note) *event.Event {
	c := event.RestContent()
	if len(ns) == 1 {
		c = event.MustNoteContent(ns[0])
	}
	if len(ns) > 1 {
		c = event.MustChordContent(chord.MustNew(ns...))
	}
	return event.MustNew(c, event.MustValueDuration(fraction.MustNew(num, den)), event.Marks{})
}

func tlClock() tempomap.Map {
	return tempomap.MustNew(tempo.MustNew(duration.MustParseWritten("4"), fraction.MustNew(60, 1)))
}

func tlPart(t *testing.T, bars int, voices ...[]*event.Event) (*track.Track, []track.VoiceID) {
	t.Helper()
	p, err := track.New(instrument.MustNew(instrument.Piano()), measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(bars))
	require.NoError(t, err)
	ids, err := p.Voices()
	require.NoError(t, err)
	for range len(voices) - 1 {
		var id track.VoiceID
		p, id, err = p.AddVoice()
		require.NoError(t, err)
		ids = append(ids, id)
	}
	edits := make([]track.BarEdit, len(voices))
	for i, events := range voices {
		edits[i] = track.BarEdit{Voice: ids[i], Bar: 1, Events: events}
	}
	p, err = p.Edit(track.Edit{Bars: edits})
	require.NoError(t, err)
	return p, ids
}

func tlPiece(t *testing.T, parts ...*track.Track) (*score.Score, []score.PartID) {
	t.Helper()
	s, err := score.New(tlClock())
	require.NoError(t, err)
	ids := make([]score.PartID, len(parts))
	for i, p := range parts {
		s, ids[i], err = s.Add(p)
		require.NoError(t, err)
	}
	return s, ids
}

func tlOpts() sonance.TimelineOptions {
	w := make([]float64, 12)
	w[7], w[5] = 10, -3
	return sonance.TimelineOptions{System: system.Traditional(), Mode: sonance.TimelineNotePairs, PairProfile: sonance.MustNewPairProfile(w)}
}

func tlSetOpts() sonance.TimelineOptions {
	return sonance.TimelineOptions{System: system.Traditional(), Mode: sonance.TimelinePitchClasses, SetProfile: sonance.HuronProfile()}
}

func tlK1(t *testing.T) (*score.Score, []score.PartID, []track.VoiceID) {
	t.Helper()
	a, av := tlPart(t, 1, []*event.Event{tlEvent(1, 2, n(spelling.C(), 4)).MustWithMarks(event.Marks{Ties: []int{0}}), tlEvent(1, 2, n(spelling.C(), 4))})
	b, bv := tlPart(t, 1, []*event.Event{tlEvent(1, 2, n(spelling.G(), 4)), tlEvent(1, 2, n(spelling.F(), 4))})
	s, ids := tlPiece(t, a, b)
	return s, ids, []track.VoiceID{av[0], bv[0]}
}

func tlAnalyze(t *testing.T, s *score.Score, opts sonance.TimelineOptions, selection ...score.Selection) sonance.Timeline {
	t.Helper()
	got, err := sonance.AnalyzeTimeline(s, opts, selection...)
	require.NoError(t, err)
	require.True(t, got.IsValid())
	return got
}

func tlContributions(t *testing.T, state sonance.TimelineState, weights []float64, counts map[int]int) {
	t.Helper()
	cs := state.Score.Contributions()
	require.Len(t, cs, len(weights))
	var sum float64
	for i, c := range cs {
		assert.Equal(t, i, c.Interval())
		assert.Equal(t, counts[i], c.Count(), "interval %d", i)
		assert.Equal(t, weights[i], c.Weight())
		assert.Equal(t, float64(counts[i])*weights[i], c.Value())
		sum += c.Value()
	}
	assert.Equal(t, sum, state.Score.Value())
}

func tlRows(t *testing.T, got sonance.Timeline, bounds []duration.Position, values []float64, counts []int) []sonance.TimelineSegment {
	t.Helper()
	rows := got.Segments()
	require.Len(t, rows, len(values))
	require.Len(t, bounds, len(values)+1)
	for i, row := range rows {
		assert.True(t, bounds[i].Equal(row.Time.Start))
		assert.True(t, bounds[i+1].Equal(row.Time.End))
		assert.Negative(t, row.Time.Start.Compare(row.Time.End))
		if values[i] == math.Trunc(values[i]) {
			assert.Equal(t, values[i], row.State.Score.Value())
		} else {
			assert.InDelta(t, values[i], row.State.Score.Value(), 1e-9)
		}
		assert.Len(t, row.State.Sounds, counts[i])
		if counts[i] == 0 {
			assert.Nil(t, row.State.Sounds)
		}
	}
	assert.True(t, bounds[len(bounds)-1].Equal(got.End()))
	terminal := got.Terminal()
	assert.Nil(t, terminal.Sounds)
	assert.Zero(t, terminal.Score.Value())
	weights := got.Options().PairProfile.Weights()
	if got.Options().Mode == sonance.TimelinePitchClasses {
		weights = got.Options().SetProfile.Weights()
	}
	tlContributions(t, terminal, weights, nil)
	for _, row := range rows {
		cs := row.State.Score.Contributions()
		require.Len(t, cs, len(weights))
		var sum float64
		for i, c := range cs {
			assert.Equal(t, i, c.Interval())
			assert.GreaterOrEqual(t, c.Count(), 0)
			assert.Equal(t, weights[i], c.Weight())
			assert.Equal(t, float64(c.Count())*weights[i], c.Value())
			assert.False(t, math.IsNaN(c.Value()) || math.IsInf(c.Value(), 0))
			sum += c.Value()
		}
		assert.Equal(t, sum, row.State.Score.Value())
	}
	return rows
}

func tlChanges(t *testing.T, got sonance.Timeline, at []duration.Position, deltas []float64) {
	t.Helper()
	changes := got.Changes()
	require.Len(t, changes, len(at))
	if len(at) == 0 {
		assert.Nil(t, changes)
	}
	rows := got.Segments()
	for i, c := range changes {
		assert.True(t, at[i].Equal(c.Position))
		if deltas[i] == math.Trunc(deltas[i]) {
			assert.Equal(t, deltas[i], c.Delta)
		} else {
			assert.InDelta(t, deltas[i], c.Delta, 1e-9)
		}
		assert.NotEqual(t, c.Before.Score.Value(), c.After.Score.Value())
		assert.Equal(t, c.After.Score.Value()-c.Before.Score.Value(), c.Delta)
		found := false
		for j, row := range rows {
			if row.Time.End.Equal(c.Position) {
				assert.Equal(t, row.State, c.Before)
				if j+1 < len(rows) {
					assert.Equal(t, rows[j+1].State, c.After)
				} else {
					assert.Equal(t, got.Terminal(), c.After)
				}
				found = true
			}
		}
		assert.True(t, found, "each transition belongs to a segment end")
	}
}

// K1, K15: full tied sources and partial chord ties have the same scores.
func TestTimelineTiedSources(t *testing.T) {
	t.Parallel()
	for _, partial := range []bool{false, true} {
		t.Run(map[bool]string{false: "K1 separate parts", true: "K15 partial chord tie"}[partial], func(t *testing.T) {
			t.Parallel()
			s, ids, voices := tlK1(t)
			if partial {
				p, vs := tlPart(t, 1, []*event.Event{tlEvent(1, 2, n(spelling.C(), 4), n(spelling.G(), 4)).MustWithMarks(event.Marks{Ties: []int{0}}), tlEvent(1, 2, n(spelling.C(), 4), n(spelling.F(), 4))})
				s, ids = tlPiece(t, p)
				voices = vs
			}
			opts := tlOpts()
			got := tlAnalyze(t, s, opts)
			rows := tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 2), tlPos(1, 1)}, []float64{10, -3}, []int{2, 2})
			tlChanges(t, got, []duration.Position{tlPos(1, 2), tlPos(1, 1)}, []float64{-13, 3})
			tlContributions(t, rows[0].State, opts.PairProfile.Weights(), map[int]int{7: 1})
			tlContributions(t, rows[1].State, opts.PairProfile.Weights(), map[int]int{5: 1})
			for i, row := range rows {
				held := row.State.Sounds[0]
				assert.Equal(t, ids[0], held.Part)
				assert.True(t, held.Sound.Note.Equal(n(spelling.C(), 4)))
				assert.True(t, held.Sound.Time.Start.Equal(tlPos(0, 1)))
				assert.True(t, held.Sound.Time.End.Equal(tlPos(1, 1)))
				require.Len(t, held.Sound.Parts, 2)
				for j, part := range held.Sound.Parts {
					assert.Equal(t, track.Place{Voice: voices[0], Bar: 1, Index: j}, part.Place)
					assert.Zero(t, part.NoteIndex)
				}
				upper := row.State.Sounds[1]
				require.Len(t, upper.Sound.Parts, 1)
				assert.Equal(t, i, upper.Sound.Parts[0].Place.Index)
				if partial {
					assert.Equal(t, ids[0], upper.Part)
					assert.Equal(t, 1, upper.Sound.Parts[0].NoteIndex)
				} else {
					assert.Equal(t, ids[1], upper.Part)
					assert.Zero(t, upper.Sound.Parts[0].NoteIndex)
				}
			}
			sounds, err := s.Sounds()
			require.NoError(t, err)
			assert.Equal(t, sounds[:2], rows[0].State.Sounds)
		})
	}
}

// tlSource describes an original attack independently of the timeline result.
func tlSource(part score.PartID, voice track.VoiceID, value note.Note, start, end duration.Position, indexes ...int) score.Sound {
	parts := make([]track.Occurrence, len(indexes))
	for i, index := range indexes {
		parts[i] = track.Occurrence{Place: track.Place{Voice: voice, Bar: 1, Index: index}, NoteIndex: 0}
	}
	return score.Sound{Part: part, Sound: track.Sound{Note: value, Time: track.Span{Start: start, End: end}, Parts: parts}}
}

func tlAssertSources(t *testing.T, want []score.Sound, got []score.Sound) {
	t.Helper()
	require.Len(t, got, len(want))
	for i, source := range want {
		assert.Equal(t, source.Part, got[i].Part)
		assert.True(t, source.Sound.Note.Equal(got[i].Sound.Note), "sound %d note", i)
		assert.True(t, source.Sound.Time.Start.Equal(got[i].Sound.Time.Start), "sound %d full start", i)
		assert.True(t, source.Sound.Time.End.Equal(got[i].Sound.Time.End), "sound %d full end", i)
		assert.Equal(t, source.Sound.Parts, got[i].Sound.Parts, "sound %d occurrences", i)
	}
}

func TestTimelineControlCases(t *testing.T) {
	t.Parallel()
	c, g := n(spelling.C(), 4), n(spelling.G(), 4)
	cases := []struct {
		name    string
		a, b    []*event.Event
		bounds  []duration.Position
		values  []float64
		sounds  []int
		changes []duration.Position
		deltas  []float64
	}{
		{"K2 bass register and independent unison", []*event.Event{tlEvent(1, 4, n(spelling.G(), 3)), tlEvent(1, 4, c), tlEvent(1, 2, g)}, []*event.Event{tlEvent(1, 1, c)}, []duration.Position{tlPos(0, 1), tlPos(1, 4), tlPos(1, 2), tlPos(1, 1)}, []float64{-3, 0, 10}, []int{2, 2, 2}, []duration.Position{tlPos(1, 4), tlPos(1, 2), tlPos(1, 1)}, []float64{3, 10, -10}},
		{"K4 repeated attack", []*event.Event{tlEvent(1, 1, c)}, []*event.Event{tlEvent(1, 2, g), tlEvent(1, 2, g)}, []duration.Position{tlPos(0, 1), tlPos(1, 2), tlPos(1, 1)}, []float64{10, 10}, []int{2, 2}, []duration.Position{tlPos(1, 1)}, []float64{-10}},
		{"K4 tied attack", []*event.Event{tlEvent(1, 1, c)}, []*event.Event{tlEvent(1, 2, g).MustWithMarks(event.Marks{Ties: []int{0}}), tlEvent(1, 2, g)}, []duration.Position{tlPos(0, 1), tlPos(1, 1)}, []float64{10}, []int{2}, []duration.Position{tlPos(1, 1)}, []float64{-10}},
		{"K5 own chord ending", []*event.Event{tlEvent(1, 1, c)}, []*event.Event{tlEvent(1, 1, c, g).MustWithNoteLengths(duration.MustNew(1, 1), duration.MustNew(1, 4))}, []duration.Position{tlPos(0, 1), tlPos(1, 4), tlPos(1, 1)}, []float64{20, 0}, []int{3, 2}, []duration.Position{tlPos(1, 4)}, []float64{-20}},
		{"K6 explicit rests", []*event.Event{tlEvent(1, 4, c), tlEvent(1, 4), tlEvent(1, 2, c)}, []*event.Event{tlEvent(1, 4, g), tlEvent(1, 4), tlEvent(1, 2, g)}, []duration.Position{tlPos(0, 1), tlPos(1, 4), tlPos(1, 2), tlPos(1, 1)}, []float64{10, 0, 10}, []int{2, 0, 2}, []duration.Position{tlPos(1, 4), tlPos(1, 2), tlPos(1, 1)}, []float64{-10, 10, -10}},
		{"K7 exact thirds and sixths", []*event.Event{tlEvent(1, 1, c)}, []*event.Event{tlEvent(1, 6, g), tlEvent(1, 6, g), tlEvent(1, 6, g), tlEvent(1, 2)}, []duration.Position{tlPos(0, 1), tlPos(1, 6), tlPos(1, 3), tlPos(1, 2), tlPos(1, 1)}, []float64{10, 10, 10, 0}, []int{2, 2, 2, 1}, []duration.Position{tlPos(1, 2)}, []float64{-10}},
		{"K11 simultaneous replacement", []*event.Event{tlEvent(1, 2, c), tlEvent(1, 2, n(spelling.D(), 4))}, []*event.Event{tlEvent(1, 2, g), tlEvent(1, 2, n(spelling.A(), 4))}, []duration.Position{tlPos(0, 1), tlPos(1, 2), tlPos(1, 1)}, []float64{10, 10}, []int{2, 2}, []duration.Position{tlPos(1, 1)}, []float64{-10}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, av := tlPart(t, 1, tc.a)
			b, bv := tlPart(t, 1, tc.b)
			s, ids := tlPiece(t, a, b)
			opts := tlOpts()
			got := tlAnalyze(t, s, opts)
			rows := tlRows(t, got, tc.bounds, tc.values, tc.sounds)
			tlChanges(t, got, tc.changes, tc.deltas)
			// These expected attacks use fixture keys and contract times, never Timeline output.
			heldC := tlSource(ids[0], av[0], c, tlPos(0, 1), tlPos(1, 1), 0)
			var sources [][]score.Sound
			switch tc.name {
			case "K4 repeated attack":
				sources = [][]score.Sound{
					{heldC, tlSource(ids[1], bv[0], g, tlPos(0, 1), tlPos(1, 2), 0)},
					{heldC, tlSource(ids[1], bv[0], g, tlPos(1, 2), tlPos(1, 1), 1)},
				}
			case "K4 tied attack":
				sources = [][]score.Sound{{heldC, tlSource(ids[1], bv[0], g, tlPos(0, 1), tlPos(1, 1), 0, 1)}}
			case "K7 exact thirds and sixths":
				sources = [][]score.Sound{
					{heldC, tlSource(ids[1], bv[0], g, tlPos(0, 1), tlPos(1, 6), 0)},
					{heldC, tlSource(ids[1], bv[0], g, tlPos(1, 6), tlPos(1, 3), 1)},
					{heldC, tlSource(ids[1], bv[0], g, tlPos(1, 3), tlPos(1, 2), 2)},
					{heldC},
				}
			case "K11 simultaneous replacement":
				sources = [][]score.Sound{
					{tlSource(ids[0], av[0], c, tlPos(0, 1), tlPos(1, 2), 0), tlSource(ids[1], bv[0], g, tlPos(0, 1), tlPos(1, 2), 0)},
					{tlSource(ids[0], av[0], n(spelling.D(), 4), tlPos(1, 2), tlPos(1, 1), 1), tlSource(ids[1], bv[0], n(spelling.A(), 4), tlPos(1, 2), tlPos(1, 1), 1)},
				}
			}
			for i, want := range sources {
				tlAssertSources(t, want, rows[i].State.Sounds)
			}
			for _, row := range rows {
				ns := make([]note.Note, len(row.State.Sounds))
				for i, sound := range row.State.Sounds {
					ns[i] = sound.Sound.Note
				}
				separate, err := sonance.ScoreNotes(opts.System, ns, opts.PairProfile)
				require.NoError(t, err)
				assert.Equal(t, separate.Contributions(), row.State.Score.Contributions())
			}
			if tc.name == "K5 own chord ending" {
				tlContributions(t, rows[0].State, opts.PairProfile.Weights(), map[int]int{0: 1, 7: 2})
				tlContributions(t, rows[1].State, opts.PairProfile.Weights(), map[int]int{0: 1})
				assert.True(t, rows[0].State.Sounds[2].Sound.Time.End.Equal(tlPos(1, 4)))
			}
			if tc.name == "K2 bass register and independent unison" {
				tlContributions(t, rows[1].State, opts.PairProfile.Weights(), map[int]int{0: 1})
			}
			if sources != nil {
				opts.PairProfile = sonance.MustNewPairProfile(make([]float64, 12))
				zero := tlAnalyze(t, s, opts)
				zeroRows := tlRows(t, zero, tc.bounds, make([]float64, len(tc.values)), tc.sounds)
				for i, want := range sources {
					tlAssertSources(t, want, zeroRows[i].State.Sounds)
				}
				tlChanges(t, zero, nil, nil)
			}
		})
	}
}

func TestTimelineHuronDoubling(t *testing.T) {
	t.Parallel()
	a, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4))})
	b, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.G(), 4))})
	c, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 2), tlEvent(1, 2, n(spelling.C(), 5))})
	s, _ := tlPiece(t, a, b, c)
	for _, mode := range []sonance.TimelineMode{sonance.TimelineNotePairs, sonance.TimelinePitchClasses} {
		t.Run(map[sonance.TimelineMode]string{sonance.TimelineNotePairs: "K3 pairs", sonance.TimelinePitchClasses: "K3 set"}[mode], func(t *testing.T) {
			t.Parallel()
			opts := tlSetOpts()
			values := []float64{1.240, 1.240}
			counts := map[int]int{5: 1}
			if mode == sonance.TimelineNotePairs {
				opts = tlOpts()
				opts.PairProfile = sonance.HuronPairProfile()
				values[1] = 2.480
				counts = map[int]int{7: 1}
			}
			got := tlAnalyze(t, s, opts)
			rows := tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 2), tlPos(1, 1)}, values, []int{2, 3})
			weights := opts.SetProfile.Weights()
			if mode == sonance.TimelineNotePairs {
				weights = opts.PairProfile.Weights()
			}
			tlContributions(t, rows[0].State, weights, counts)
			if mode == sonance.TimelineNotePairs {
				tlContributions(t, rows[1].State, weights, map[int]int{0: 1, 5: 1, 7: 1})
				tlChanges(t, got, []duration.Position{tlPos(1, 2), tlPos(1, 1)}, []float64{1.240, -2.480})
			} else {
				tlContributions(t, rows[1].State, weights, counts)
				tlChanges(t, got, []duration.Position{tlPos(1, 1)}, []float64{-1.240})
			}
		})
	}
}

func TestTimelineSilenceAndGlobalExtent(t *testing.T) {
	t.Parallel()
	for _, set := range []bool{false, true} {
		t.Run(map[bool]string{false: "pairs", true: "classes"}[set], func(t *testing.T) {
			t.Parallel()
			opts := tlOpts()
			if set {
				opts = tlSetOpts()
			}
			empty, _ := tlPiece(t)
			zero := tlAnalyze(t, empty, opts)
			assert.True(t, zero.End().Equal(tlPos(0, 1)))
			assert.Nil(t, zero.Segments())
			tlChanges(t, zero, nil, nil)
			tlContributions(t, zero.Terminal(), map[bool][]float64{false: opts.PairProfile.Weights(), true: opts.SetProfile.Weights()}[set], nil)
			p, vs := tlPart(t, 2, nil)
			s, ids := tlPiece(t, p)
			got := tlAnalyze(t, s, opts, score.Selection{Part: ids[0], Voices: vs})
			tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(2, 1)}, []float64{0}, []int{0})
			tlChanges(t, got, nil, nil)
		})
	}
	a, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4))})
	b, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.G(), 4))})
	long, _ := tlPart(t, 2, nil)
	s, ids := tlPiece(t, a, b, long)
	got := tlAnalyze(t, s, tlOpts(), score.Selection{Part: ids[1]}, score.Selection{Part: ids[0]})
	tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 1), tlPos(2, 1)}, []float64{10, 0}, []int{2, 0})
	tlChanges(t, got, []duration.Position{tlPos(1, 1)}, []float64{-10})
	// Leading silence and empty tails do not introduce notation boundaries.
	a, _ = tlPart(t, 1, []*event.Event{tlEvent(1, 4), tlEvent(1, 4, n(spelling.C(), 4), n(spelling.G(), 4))})
	s, _ = tlPiece(t, a)
	got = tlAnalyze(t, s, tlOpts())
	tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 4), tlPos(1, 2), tlPos(1, 1)}, []float64{0, 10, 0}, []int{0, 2, 0})
	tlChanges(t, got, []duration.Position{tlPos(1, 4), tlPos(1, 2)}, []float64{10, -10})
}

func TestTimelineExactFloatChanges(t *testing.T) {
	t.Parallel()
	s, _, _ := tlK1(t)
	for _, tc := range []struct {
		name          string
		fifth, fourth float64
		changes       int
	}{
		{"adjacent representable weights", 1, math.Nextafter(1, 2), 2},
		{"signed zero", math.Copysign(0, -1), 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opts := tlOpts()
			w := make([]float64, 12)
			w[7], w[5] = tc.fifth, tc.fourth
			opts.PairProfile = sonance.MustNewPairProfile(w)
			got := tlAnalyze(t, s, opts)
			require.Len(t, got.Segments(), 2)
			changes := got.Changes()
			require.Len(t, changes, tc.changes)
			if tc.changes > 0 {
				assert.Equal(t, tc.fourth-tc.fifth, changes[0].Delta)
				assert.True(t, changes[0].Position.Equal(tlPos(1, 2)))
			}
		})
	}
}

func TestTimelineCopiesAndConcurrentReads(t *testing.T) {
	t.Parallel()
	s, ids, voices := tlK1(t)
	selection := []score.Selection{{Part: ids[0], Voices: []track.VoiceID{voices[0]}}, {Part: ids[1], Voices: []track.VoiceID{voices[1]}}}
	selectionBefore := []score.Selection{{Part: ids[0], Voices: []track.VoiceID{voices[0]}}, {Part: ids[1], Voices: []track.VoiceID{voices[1]}}}
	got := tlAnalyze(t, s, tlOpts(), selection...)
	assert.Equal(t, selectionBefore, selection)
	saved := got.Segments()
	changes := got.Changes()
	terminal := got.Terminal()
	copyValue := got
	selection[0].Voices[0] = track.VoiceID{}
	selection[0].Part = score.PartID{}
	rows := got.Segments()
	rows[0].State.Sounds[0].Sound.Parts[0].NoteIndex = 99
	assert.Zero(t, rows[1].State.Sounds[0].Sound.Parts[0].NoteIndex, "different rows own their nested parts")
	rows[0].State.Sounds[0].Sound.Note = note.Note{}
	rows[0].State.Sounds[0].Sound.Time = track.Span{}
	rows[0].State.Sounds[0].Part = score.PartID{}
	rows[0].State.Score = sonance.Score{}
	rows[0].Time = track.Span{}
	mutated := got.Changes()
	mutated[0].Before.Sounds[0].Sound.Parts[0].NoteIndex = 88
	assert.Zero(t, mutated[0].After.Sounds[0].Sound.Parts[0].NoteIndex, "both sides own containers")
	assert.Zero(t, mutated[1].Before.Sounds[0].Sound.Parts[0].NoteIndex, "different changes own containers")
	mutated[0].Before.Sounds = nil
	mutated[0].After.Score = sonance.Score{}
	mutated[0].Position = duration.Position{}
	mutated[0].Delta = 77
	cs := terminal.Score.Contributions()
	cs[0] = cs[7]
	terminal.Score = sonance.Score{}
	own := got.Options()
	own.Mode = 0
	own.System = nil
	own.PairProfile = sonance.PairProfile{}
	assert.Equal(t, saved, got.Segments())
	assert.Equal(t, saved, copyValue.Segments())
	assert.Equal(t, changes, got.Changes())
	assert.Len(t, got.Terminal().Score.Contributions(), 12)
	assert.Equal(t, tlOpts().Mode, got.Options().Mode)
	assert.True(t, tlOpts().PairProfile.Equal(got.Options().PairProfile))
	assert.Equal(t, saved, tlAnalyze(t, s, tlOpts()).Segments())
	// A caller's manual DTO assignment deliberately retains ordinary slice aliasing.
	dto := got.Segments()[0].State
	alias := dto
	alias.Sounds[0].Sound.Parts[0].NoteIndex = 42
	assert.Equal(t, 42, dto.Sounds[0].Sound.Parts[0].NoteIndex)
	assert.Equal(t, saved, got.Segments())
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			next, err := sonance.AnalyzeTimeline(s, tlOpts())
			assert.NoError(t, err)
			assert.Equal(t, saved, next.Segments())
			assert.Equal(t, changes, copyValue.Changes())
			assert.Nil(t, copyValue.Terminal().Sounds)
			local := copyValue.Segments()
			local[0].State.Sounds[0].Sound.Parts[0].NoteIndex = 99
			localChanges := copyValue.Changes()
			localChanges[0].Before.Sounds[0].Sound.Parts[0].NoteIndex = 98
		})
	}
	wg.Wait()
	assert.Equal(t, saved, got.Segments())
	// Replacing the caller's Score variable cannot invalidate the derived value.
	*s = score.Score{}
	assert.Equal(t, saved, got.Segments())
}

func TestTimelineIndependentClassWeightsAndDuplicateSources(t *testing.T) {
	t.Parallel()
	// Identical slots and repeated participation remain separate sources.
	p, vs := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4), n(spelling.C(), 4), n(spelling.G(), 4))})
	s, ids := tlPiece(t, p, p)
	for _, zero := range []bool{false, true} {
		t.Run(map[bool]string{false: "custom IC weights", true: "valid zero IC weights"}[zero], func(t *testing.T) {
			t.Parallel()
			weights := []float64{1, 2, 3, 4, 5, 6, 7}
			value := 6.0
			if zero {
				weights = make([]float64, 7)
				value = 0
			}
			opts := tlSetOpts()
			opts.SetProfile = sonance.MustNewProfile(weights)
			got := tlAnalyze(t, s, opts)
			rows := tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 1)}, []float64{value}, []int{6})
			tlContributions(t, rows[0].State, weights, map[int]int{5: 1})
			for i, sound := range rows[0].State.Sounds {
				assert.Equal(t, ids[i/3], sound.Part)
				require.Len(t, sound.Sound.Parts, 1)
				assert.Equal(t, track.Place{Voice: vs[0], Bar: 1, Index: 0}, sound.Sound.Parts[0].Place)
				assert.Equal(t, i%3, sound.Sound.Parts[0].NoteIndex)
			}
			if zero {
				tlChanges(t, got, nil, nil)
			} else {
				tlChanges(t, got, []duration.Position{tlPos(1, 1)}, []float64{-6})
			}
			saved := got.Segments()
			rows[0].State.Sounds[0].Sound.Parts[0].NoteIndex = 100
			assert.Zero(t, rows[0].State.Sounds[3].Sound.Parts[0].NoteIndex)
			assert.Equal(t, saved, got.Segments())
		})
	}
}
