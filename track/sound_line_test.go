package track_test

import (
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractSoundLineValueTies(t *testing.T) {
	t.Parallel()
	p, v := fixture(2)
	tie := event.Marks{Ties: []int{0}}
	p = p.MustEdit(track.Edit{Bars: []track.BarEdit{
		{Voice: v, Bar: 1, Events: []*event.Event{
			rest(value(1, 2), false),
			sounded(parsed("C4"), value(1, 4), tie),
			tone("C4", duration.Quarter, tie),
		}},
		{Voice: v, Bar: 2, Events: []*event.Event{
			sounded(parsed("C4"), value(1, 4), event.Marks{Fermata: true}),
			tone("C4", duration.Quarter, event.Marks{}),
			tone("G4", duration.Quarter, tie),
			tone("G4", duration.Quarter, event.Marks{}),
		}},
	}})
	_, err := p.ExtractLine(v, track.Exact)
	require.ErrorIs(t, err, voice.ErrTiedValue)
	line, sounds := p.MustExtractSoundLine(v, track.Exact)
	require.Len(t, sounds, 3)
	require.Equal(t, 4, line.MustLen())
	assert.True(t, line.MustElement(0).IsRest())
	assert.True(t, line.MustElement(1).MustFermata())
	assertLength(t, 3, 4, line.MustElement(1).MustLength())
	assertPosition(t, 1, 2, sounds[0].Time.Start)
	assertPosition(t, 5, 4, sounds[0].Time.End)
	require.Len(t, sounds[0].Parts, 3)
	assert.True(t, sounds[0].Parts[2].Place == (track.Place{Voice: v, Bar: 2, Index: 0}))
	assert.Equal(t, 1, sounds[1].Parts[0].Place.Index)
	written := voice.MustFromEvents(tone("G4", duration.Quarter, tie), tone("G4", duration.Quarter, event.Marks{}))
	assert.True(t, line.MustElement(3).Equal(written.MustElement(0)))
	sounds[0].Parts[0].Place.Index = -1
	_, fresh := p.MustExtractSoundLine(v, track.Exact)
	assert.Equal(t, 1, fresh[0].Parts[0].Place.Index)
}

func TestExtractSoundLineInvalidAndEmpty(t *testing.T) {
	t.Parallel()
	p, v := fixture(1)
	empty, ss := p.MustExtractSoundLine(v, track.Exact)
	assert.Zero(t, empty.MustLen())
	assert.Empty(t, ss)
	p = p.MustSplice(v, 1, 0, 0,
		sounded(parsed("D4"), value(1, 4), event.Marks{Fermata: true, Ties: []int{0}}),
		tone("D4", duration.Quarter, event.Marks{}))
	line, ss, err := p.ExtractSoundLine(v, track.Exact)
	assert.ErrorIs(t, err, voice.ErrFermataInTie)
	assert.Nil(t, line)
	assert.Nil(t, ss)
	assert.Panics(t, func() { p.MustExtractSoundLine(v, track.Exact) })
}
