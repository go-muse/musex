package sonance_test

import (
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTimelineNotationDoesNotCreateBoundaries(t *testing.T) {
	t.Parallel()
	// K10: the grace is written but does not sound; notation and clock are retained.
	grace := tlEvent(1, 8, n(spelling.D(), 4)).MustWithDuration(event.MustWrittenDuration(duration.MustParseWritten("8"))).MustWithMarks(event.Marks{Grace: true})
	held := event.MustNew(event.MustChordContent(chord.MustNew(n(spelling.C(), 4))), event.MustValueDuration(fraction.MustNew(1, 2)), event.Marks{Ties: []int{0}, Arpeggio: true})
	a, av := tlPart(t, 1, []*event.Event{grace, held, tlEvent(1, 2, n(spelling.C(), 4)).MustWithMarks(event.Marks{Fermata: true})})
	b, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 2, n(spelling.G(), 4)), tlEvent(1, 2, n(spelling.F(), 4))})
	s, ids := tlPiece(t, a, b)
	clock := tlClock().MustWithChange(tempomap.MustNewJump(tempomap.MustAt(tlPos(1, 4)), tempo.MustNew(duration.MustParseWritten("4"), fraction.MustNew(120, 1)))).MustWithExtension(tempomap.MustNewExtension(tempomap.MustAt(tlPos(3, 4)), tempo.MustNewSeconds(2, 1)))
	s, err := s.WithMap(clock)
	require.NoError(t, err)
	got := tlAnalyze(t, s, tlOpts())
	rows := tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 2), tlPos(1, 1)}, []float64{10, -3}, []int{2, 2})
	tlChanges(t, got, []duration.Position{tlPos(1, 2), tlPos(1, 1)}, []float64{-13, 3})
	for _, row := range rows {
		require.Len(t, row.State.Sounds[0].Sound.Parts, 2)
		assert.Equal(t, 1, row.State.Sounds[0].Sound.Parts[0].Place.Index)
		assert.Equal(t, 2, row.State.Sounds[0].Sound.Parts[1].Place.Index)
	}
	original, err := s.Part(ids[0])
	require.NoError(t, err)
	entries, err := original.Entries(av[0], 1)
	require.NoError(t, err)
	require.Len(t, entries, 3)
	assert.True(t, entries[0].Event.MustMarks().Grace)
	assert.True(t, entries[1].Event.MustMarks().Arpeggio)
	assert.True(t, entries[2].Event.MustMarks().Fermata)
	retained, err := s.Map()
	require.NoError(t, err)
	assert.True(t, clock.Equal(retained))
}

func TestTimelineEmptyMeasureGapsAndDifferentGrids(t *testing.T) {
	t.Parallel()
	// K6: a missing cell yields the same musical silence as an explicit rest.
	p, vs := tlPart(t, 1, nil)
	grid := measure.MustNew(meter.MustNew(1, 4)).MustWithBarCount(4)
	c, g := n(spelling.C(), 4), n(spelling.G(), 4)
	p, err := p.Edit(track.Edit{Grid: &grid, Bars: []track.BarEdit{
		{Voice: vs[0], Bar: 1, Events: []*event.Event{tlEvent(1, 4, c, g)}},
		{Voice: vs[0], Bar: 3, Events: []*event.Event{tlEvent(1, 4, c, g).MustWithMarks(event.Marks{Ties: []int{0, 1}})}},
		{Voice: vs[0], Bar: 4, Events: []*event.Event{tlEvent(1, 4, c, g)}},
	}})
	require.NoError(t, err)
	s, _ := tlPiece(t, p)
	got := tlAnalyze(t, s, tlOpts())
	tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 4), tlPos(1, 2), tlPos(1, 1)}, []float64{10, 0, 10}, []int{2, 0, 2})
	tlChanges(t, got, []duration.Position{tlPos(1, 4), tlPos(1, 2), tlPos(1, 1)}, []float64{-10, 10, -10})
	// K8: half-length measures do not add boundaries inside a held sound.
	short, sv := tlPart(t, 1, nil)
	halfGrid := measure.MustNew(meter.MustNew(2, 4)).MustWithBarCount(2)
	short, err = short.Edit(track.Edit{Grid: &halfGrid, Bars: []track.BarEdit{
		{Voice: sv[0], Bar: 1, Events: []*event.Event{tlEvent(1, 2, c).MustWithMarks(event.Marks{Ties: []int{0}})}},
		{Voice: sv[0], Bar: 2, Events: []*event.Event{tlEvent(1, 2, c)}},
	}})
	require.NoError(t, err)
	upper, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, g)})
	long, _ := tlPart(t, 2, nil)
	s, ids := tlPiece(t, short, upper, long)
	got = tlAnalyze(t, s, tlOpts(), score.Selection{Part: ids[1]}, score.Selection{Part: ids[0]})
	tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 1), tlPos(2, 1)}, []float64{10, 0}, []int{2, 0})
	tlChanges(t, got, []duration.Position{tlPos(1, 1)}, []float64{-10})
}
