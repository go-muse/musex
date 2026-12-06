package score_test

import (
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScoreOwnLengthsSnapshotsIntervalsAndSeconds(t *testing.T) {
	t.Parallel()
	p := emptyPart(4, 4, 1)
	e := event.MustNew(event.MustChordContent(chord.MustNew(note.MustParsePitch(p.MustInstrument(), "C4"), note.MustParsePitch(p.MustInstrument(), "E4"))), event.MustValueDuration(fraction.MustNew(1, 4)), event.Marks{}).MustWithNoteLengths(dur(1, 4), dur(1, 8))
	p = write(p, 1, e)
	s, ids := assemble(clock60(), p)
	v := p.MustVoices()[0]
	uniform := p.MustSplice(v, 1, 0, 1, e.MustWithNoteLengths())
	assert.False(t, s.Equal(s.MustReplace(ids[0], uniform)), "score equality includes effective note lengths")
	assertEvent(t, e, s.MustPart(ids[0]).MustEntries(v, 1)[0].Event)
	s = s.MustReplace(ids[0], s.MustPart(ids[0]))
	assertEvent(t, e, s.MustAt(pos(3, 16))[0].Voices[0].Entry.Event)
	views := s.MustBarView(ids[0], v, 1)
	require.Len(t, views, 1)
	assertEvent(t, e, views[0].Event)
	assertEvent(t, e, views[0].Source.Event)
	sounds := s.MustSounds()
	require.Len(t, sounds, 2)
	assertPos(t, pos(1, 4), sounds[0].Sound.Time.End)
	assertPos(t, pos(1, 8), sounds[1].Sound.Time.End)
	assert.Len(t, s.MustSoundingAt(pos(1, 8)), 1)
	assert.Empty(t, s.MustSoundingAt(pos(1, 4)))
	timed := s.MustSoundSeconds(6, rounding.HalfEven)
	require.Len(t, timed, 2)
	assertSeconds(t, timed[0].End, 1, 1)
	assertSeconds(t, timed[1].End, 1, 2)
	invalid, err := s.WithMap(tempomap.Map{})
	require.ErrorIs(t, err, score.ErrInvalidArgument)
	assert.Nil(t, invalid)
	assert.True(t, s.MustMap().Equal(clock60()), "a rejected map leaves the score's clock intact")
	assert.Len(t, s.MustSounds(), 2)
	changed := s.MustWithMap(tempomap.MustNew(bpm(120))).MustSoundSeconds(6, rounding.HalfEven)
	assertSeconds(t, changed[1].End, 1, 4)
	assert.True(t, e.Equal(s.MustPart(ids[0]).MustEntries(v, 1)[0].Event))
}

func TestScoreOwnLengthsTieAndMeterFailureAreAddressed(t *testing.T) {
	t.Parallel()
	p := emptyPart(4, 4, 1)
	c, e := note.MustParsePitch(p.MustInstrument(), "C4"), note.MustParsePitch(p.MustInstrument(), "E4")
	first := event.MustNew(event.MustChordContent(chord.MustNew(c, e)), event.MustValueDuration(fraction.MustNew(1, 4)), event.Marks{Ties: []int{1}}).MustWithNoteLengths(dur(1, 4), dur(1, 8))
	p = write(p, 1, first, tone(p, "E4", 1, 4, event.Marks{}))
	s, ids := assemble(clock60(), p)
	for _, call := range []func() error{
		func() error { got, err := s.Sounds(); assert.Nil(t, got); return err },
		func() error { got, err := s.SoundingAt(pos(0, 1)); assert.Nil(t, got); return err },
		func() error { got, err := s.SoundSeconds(3, rounding.HalfEven); assert.Nil(t, got); return err },
	} {
		err := call()
		require.ErrorIs(t, err, track.ErrTieGap)
		issue := problems(t, err).Issues[0]
		assertKey(t, ids[0], issue.Part)
		require.NotNil(t, issue.Detail)
		assert.Equal(t, 1, issue.Detail.NoteIndex)
	}
	// Remove ties so only the new fragmentation boundary causes rejection.
	p = write(emptyPart(4, 4, 1), 1, first.MustWithMarks(event.Marks{}))
	s, ids = assemble(clock60(), p)
	proposal, err := s.ChangeMeter(1, 1, meter.MustNew(1, 8))
	require.ErrorIs(t, err, track.ErrWouldLoseMark)
	assert.Nil(t, proposal.Score)
	assert.Empty(t, proposal.Parts)
	assertKey(t, ids[0], problems(t, err).Issues[0].Part)
	assertEvent(t, first.MustWithMarks(event.Marks{}), s.MustPart(ids[0]).MustEntries(p.MustVoices()[0], 1)[0].Event)
}
