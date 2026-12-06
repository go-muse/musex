package track_test

import (
	"testing"

	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func unequalChord() *event.Event {
	return chordEvent(written(duration.Quarter, 0), event.Marks{}, parsed("C4"), parsed("E4"), parsed("C4")).
		MustWithNoteLengths(length(1, 4), length(1, 8), length(1, 16))
}

func TestOwnNoteLengthsSoundsAndSeconds(t *testing.T) {
	t.Parallel()
	p, v := fixture(1)
	e := unequalChord()
	p = p.MustSplice(v, 1, 0, 0, e)
	assert.False(t, p.Equal(p.MustSplice(v, 1, 0, 1, e.MustWithNoteLengths())), "track equality includes effective note lengths")
	sounds, err := p.Sounds()
	require.NoError(t, err)
	require.Len(t, sounds, 3)
	for i, denominator := range []int{4, 8, 16} {
		assertSpan(t, sounds[i].Time, 0, 1, 1, denominator)
		assert.Equal(t, i, sounds[i].Parts[0].NoteIndex)
	}
	for _, tc := range []struct{ n, d, count int }{{0, 1, 3}, {1, 16, 2}, {1, 8, 1}, {1, 4, 0}} {
		assert.Len(t, p.MustSoundingAt(position(tc.n, tc.d), v), tc.count)
	}
	assertPosition(t, 1, 4, p.MustVoiceEnd(v))
	entry, found := p.MustAt(v, position(3, 16))
	require.True(t, found)
	assertEvent(t, e, entry.Event)
	timed, err := withClock(p, clockFor(p.MustGrid(), 60)).SoundSeconds(6, rounding.HalfEven)
	require.NoError(t, err)
	require.Len(t, timed, 3)
	for i, den := range []int{1, 2, 4} {
		assertSeconds(t, 0, 1, timed[i].Start)
		assertSeconds(t, 1, den, timed[i].End)
	}
	_, err = p.SoundSeconds(3, rounding.HalfEven)
	require.Error(t, err, "musical sounds do not require a clock, seconds do")
}

func TestOwnLengthsTieUsesSlotEndAndFailsOnlyOnRead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		tied  int
		valid bool
	}{{"full slot", 0, true}, {"short slot", 1, false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, v := fixture(1)
			first := chordEvent(written(duration.Quarter, 0), event.Marks{Ties: []int{tc.tied}}, parsed("C4"), parsed("E4")).MustWithNoteLengths(length(1, 4), length(1, 8))
			last := chordEvent(written(duration.Quarter, 0), event.Marks{}, parsed("C4"), parsed("E4")).MustWithNoteLengths(length(1, 8), length(1, 16))
			p, err := p.Splice(v, 1, 0, 0, first, last)
			require.NoError(t, err, "a short tie is still a valid written record")
			require.NotNil(t, p)
			assert.Equal(t, []int{tc.tied}, p.MustEntries(v, 1)[0].Event.MustMarks().Ties)
			if tc.valid {
				s := p.MustSounds(v)
				require.Len(t, s, 3)
				assertSpan(t, s[0].Time, 0, 1, 3, 8)
				assert.Len(t, s[0].Parts, 2)
				return
			}
			for _, call := range []func() error{
				func() error { s, e := p.Sounds(); assert.Nil(t, s); return e },
				func() error { s, e := p.SoundingAt(position(0, 1)); assert.Nil(t, s); return e },
				func() error {
					s, e := withClock(p, clockFor(p.MustGrid(), 60)).SoundSeconds(3, rounding.HalfEven)
					assert.Nil(t, s)
					return e
				},
			} {
				issue := issues(t, call(), track.ErrTieGap)[0]
				assertPlace(t, track.Place{Voice: v, Bar: 1, Index: 0}, issue.Place)
				assert.Equal(t, 1, issue.NoteIndex)
			}
		})
	}
}

func TestOwnLengthsSurviveRecordUpdatesAndWholePlacement(t *testing.T) {
	t.Parallel()
	p, v := fixture(2)
	e := unequalChord()
	for _, tc := range []struct {
		name string
		call func() (*track.Track, error)
	}{
		{"splice", func() (*track.Track, error) { return p.Splice(v, 1, 0, 0, e) }},
		{"edit", func() (*track.Track, error) {
			return p.Edit(track.Edit{Bars: []track.BarEdit{{Voice: v, Bar: 1, Events: []*event.Event{e}}}})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next, err := tc.call()
			require.NoError(t, err)
			assertEvent(t, e, next.MustEntries(v, 1)[0].Event)
			assert.Empty(t, p.MustEntries(v, 1))
		})
	}
	placed, err := p.WriteEvents(v, address(1, 1, 2), []*event.Event{e}, track.WriteOptions{})
	require.NoError(t, err)
	last := placed.Track.MustEntries(v, 1)
	assertEvent(t, e, last[len(last)-1].Event)
	sounds := placed.Track.MustSounds(v)
	require.Len(t, sounds, 3)
	assertSpan(t, sounds[1].Time, 1, 2, 5, 8)
	populated := p.MustSplice(v, 1, 0, 0, e)
	withVoice, otherVoice := populated.MustAddVoice()
	line := voice.MustFromEvents(tone("G4", duration.Quarter, event.Marks{}))
	writtenLine, err := withVoice.WriteLine(otherVoice, address(1, 0, 1), line, track.WriteOptions{})
	require.NoError(t, err)
	assertEvent(t, e, writtenLine.Track.MustEntries(v, 1)[0].Event)
	rebar, err := populated.Rebar(measure.MustNew(meter.MustNew(2, 4)).MustWithBarCount(4), track.KeepGroups)
	require.NoError(t, err)
	assertEvent(t, e, rebar.Track.MustEntries(v, 1)[0].Event)
	_, err = populated.ExtractLine(v, track.Exact)
	assert.ErrorIs(t, err, voice.ErrChord)
}

func TestOwnLengthsTransformRefusalsAreAtomic(t *testing.T) {
	t.Parallel()
	p, v := fixture(2)
	e := unequalChord()
	p = p.MustSplice(v, 1, 0, 0, e, e)
	before := p.MustSplice(v, 1, 0, 0)
	at := track.Place{Voice: v, Bar: 1, Index: 0}
	for _, tc := range []struct {
		name string
		call func() (track.Proposal, error)
	}{
		{"split", func() (track.Proposal, error) { return p.Split(at, length(1, 8), track.KeepGroups) }},
		{"merge", func() (track.Proposal, error) { return p.Merge(v, 1, 0, 2, track.KeepGroups) }},
		{"identity quantize", func() (track.Proposal, error) {
			return p.Quantize(v, 1, 1, length(1, 16), rounding.HalfEven, track.KeepGroups)
		}},
		{"rebar fragment", func() (track.Proposal, error) {
			return p.Rebar(measure.MustNew(meter.MustNew(1, 8)).MustWithBarCount(16), track.KeepGroups)
		}},
		{"write fragment", func() (track.Proposal, error) {
			empty := track.MustNew(piano(), grid(2))
			return empty.WriteEvents(empty.MustVoices()[0], address(1, 7, 8), []*event.Event{e}, track.WriteOptions{})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proposal, err := tc.call()
			found := noProposal(t, proposal, err, track.ErrWouldLoseMark)
			if tc.name != "write fragment" {
				assertPlace(t, at, found[0].Place)
			}
			assert.True(t, p.Equal(before))
			assertEvent(t, e, p.MustEntries(v, 1)[0].Event)
		})
	}
	normal := e.MustWithNoteLengths(length(1, 4), length(1, 4), length(1, 4))
	ordinary := track.MustNew(piano(), grid(1))
	w := ordinary.MustVoices()[0]
	ordinary = ordinary.MustSplice(w, 1, 0, 0, normal)
	proposal, err := ordinary.Split(track.Place{Voice: w, Bar: 1, Index: 0}, length(1, 8), track.KeepGroups)
	require.NoError(t, err, "normalization preserves old transformations")
	require.NotNil(t, proposal.Track)
}
