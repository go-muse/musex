package event_test

import (
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertNoteLengths(t *testing.T, e *event.Event, want ...fraction.Fraction) {
	t.Helper()
	got, err := e.NoteLengths()
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Len(t, got, len(want))
	for i, f := range want {
		assertFraction(t, f, got[i])
	}
	assert.Equal(t, got, e.MustNoteLengths())
}

func TestNoteLengthsDefaultsAndUnset(t *testing.T) {
	t.Parallel()
	c := pitchNote("C4")
	for _, tc := range []struct {
		name string
		e    *event.Event
		want []fraction.Fraction
	}{
		{"note", event.MustNew(event.MustNoteContent(c), valueDuration(1, 4), event.Marks{}), []fraction.Fraction{fraction.MustNew(1, 4)}},
		{"duplicates", event.MustNew(chordContent(c, c), valueDuration(1, 4), event.Marks{}), []fraction.Fraction{fraction.MustNew(1, 4), fraction.MustNew(1, 4)}},
		{"rest", event.MustNew(event.RestContent(), valueDuration(1, 4), event.Marks{}), nil},
		{"measure rest", event.MustNew(event.RestContent(), event.MustMeasureDuration(2), event.Marks{}), nil},
		{"grace", event.MustNew(chordContent(c, c), writtenDuration(duration.Eighth), event.Marks{Grace: true}), []fraction.Fraction{fraction.Zero(), fraction.Zero()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertNoteLengths(t, tc.e, tc.want...)
			assert.True(t, tc.e.Equal(tc.e.MustWithNoteLengths()))
		})
	}
	for _, e := range []*event.Event{nil, new(event.Event)} {
		got, err := e.NoteLengths()
		require.ErrorIs(t, err, event.ErrUnset)
		assert.Nil(t, got)
		assert.Panics(t, func() { e.MustNoteLengths() })
		changed, err := e.WithNoteLengths()
		require.ErrorIs(t, err, event.ErrUnset)
		assert.Nil(t, changed)
		assert.Panics(t, func() { e.MustWithNoteLengths() })
	}
}

func TestNoteLengthsValidationNormalizationAndOwnership(t *testing.T) {
	t.Parallel()
	c := pitchNote("C4")
	base := event.MustNew(chordContent(c, pitchNote("E4"), c), valueDuration(1, 4), event.Marks{})
	q, e, s := duration.MustNew(1, 4), duration.MustNew(1, 8), duration.MustNew(1, 16)
	in := []duration.Duration{q, e, s}
	exact, err := base.WithNoteLengths(in...)
	require.NoError(t, err)
	require.NotNil(t, exact)
	assert.NotSame(t, base, exact)
	in[1] = q
	out := exact.MustNoteLengths()
	out[0] = fraction.MustNew(1, 16)
	copyValue := *exact
	for _, e := range []*event.Event{exact, &copyValue} {
		assertNoteLengths(t, e, fraction.MustNew(1, 4), fraction.MustNew(1, 8), fraction.MustNew(1, 16))
	}
	assertNoteLengths(t, base, fraction.MustNew(1, 4), fraction.MustNew(1, 4), fraction.MustNew(1, 4))
	assert.False(t, base.Equal(exact))
	assert.True(t, base.MustEqualLength(exact))
	assert.Zero(t, base.MustCompareLength(exact))
	assert.True(t, exact.Equal(base.MustWithNoteLengths(q, e, s)))
	for _, lengths := range [][]duration.Duration{nil, {}, {q, q, q}} {
		normal := exact.MustWithNoteLengths(lengths...)
		assert.True(t, base.Equal(normal))
		assertNoteLengths(t, normal, fraction.MustNew(1, 4), fraction.MustNew(1, 4), fraction.MustNew(1, 4))
		assert.Equal(t, event.KindNote, normal.MustWithContent(event.MustNoteContent(c)).Kind(), "full lengths normalize away the chord restriction")
	}
	for _, tc := range []struct {
		name    string
		e       *event.Event
		lengths []duration.Duration
		unset   bool
	}{
		{"wrong count", base, []duration.Duration{q}, false},
		{"unset member", base, []duration.Duration{q, {}, s}, true},
		{"too long", base, []duration.Duration{q, duration.MustNew(1, 2), s}, false},
		{"note", event.MustNew(event.MustNoteContent(c), valueDuration(1, 4), event.Marks{}), []duration.Duration{e}, false},
		{"rest", event.MustNew(event.RestContent(), valueDuration(1, 4), event.Marks{}), []duration.Duration{e}, false},
		{"grace", event.MustNew(chordContent(c), writtenDuration(duration.Quarter), event.Marks{Grace: true}), []duration.Duration{e}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next, err := tc.e.WithNoteLengths(tc.lengths...)
			require.ErrorIs(t, err, event.ErrNoteLengths)
			assert.Nil(t, next)
			if tc.unset {
				assert.ErrorIs(t, err, duration.ErrUnset)
			}
			panicErr := func() (caught any) {
				defer func() { caught = recover() }()
				tc.e.MustWithNoteLengths(tc.lengths...)
				return nil
			}()
			cause, ok := panicErr.(error)
			require.True(t, ok)
			assert.ErrorIs(t, cause, event.ErrNoteLengths)
		})
	}
	single := event.MustNew(chordContent(c), valueDuration(1, 4), event.Marks{}).MustWithNoteLengths(e)
	assertNoteLengths(t, single, fraction.MustNew(1, 8))
}

func TestNoteLengthsWithOperationsPreserveAbsoluteSlotValues(t *testing.T) {
	t.Parallel()
	c, e, g := pitchNote("C4"), pitchNote("E4"), pitchNote("G4")
	base := event.MustNew(chordContent(c, e), writtenDuration(duration.Quarter), event.Marks{}).
		MustWithNoteLengths(duration.MustNew(1, 4), duration.MustNew(1, 8))
	for _, tc := range []struct {
		name string
		call func() (*event.Event, error)
	}{
		{"content by index", func() (*event.Event, error) { return base.WithContent(chordContent(e, g)) }},
		{"content and marks", func() (*event.Event, error) {
			return base.WithContentAndMarks(chordContent(g, c), event.Marks{Ties: []int{1}, Fermata: true})
		}},
		{"longer occupying duration", func() (*event.Event, error) { return base.WithDuration(writtenDuration(duration.Half)) }},
		{"same occupying duration", func() (*event.Event, error) { return base.WithDuration(valueDuration(1, 4)) }},
		{"marks", func() (*event.Event, error) { return base.WithMarks(event.Marks{Arpeggio: true}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next, err := tc.call()
			require.NoError(t, err)
			assertNoteLengths(t, next, fraction.MustNew(1, 4), fraction.MustNew(1, 8))
			assertNoteLengths(t, base, fraction.MustNew(1, 4), fraction.MustNew(1, 8))
		})
	}
	for _, tc := range []struct {
		name string
		call func() (*event.Event, error)
	}{
		{"count", func() (*event.Event, error) { return base.WithContent(chordContent(c)) }},
		{"kind", func() (*event.Event, error) { return base.WithContent(event.RestContent()) }},
		{"content and marks kind", func() (*event.Event, error) { return base.WithContentAndMarks(event.MustNoteContent(c), event.Marks{}) }},
		{"shorter duration", func() (*event.Event, error) { return base.WithDuration(writtenDuration(duration.Eighth)) }},
		{"grace", func() (*event.Event, error) { return base.WithMarks(event.Marks{Grace: true}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next, err := tc.call()
			require.ErrorIs(t, err, event.ErrNoteLengths)
			assert.Nil(t, next)
			assertNoteLengths(t, base, fraction.MustNew(1, 4), fraction.MustNew(1, 8))
		})
	}
	tied := base.MustWithMarks(event.Marks{Ties: []int{0}})
	_, err := tied.WithContent(chordContent(g, e))
	assert.ErrorIs(t, err, event.ErrTiedNoteChanged, "the existing tie guard precedes new compatibility checks")
	assertNoteLengths(t, base.MustWithDuration(writtenDuration(duration.Half)).MustWithDuration(writtenDuration(duration.Quarter)), fraction.MustNew(1, 4), fraction.MustNew(1, 8))
}

func TestNoteLengthsConcurrentIndependentReads(t *testing.T) {
	t.Parallel()
	e := event.MustNew(chordContent(pitchNote("C4"), pitchNote("E4")), valueDuration(1, 4), event.Marks{}).
		MustWithNoteLengths(duration.MustNew(1, 4), duration.MustNew(1, 8))
	var wg sync.WaitGroup
	var results [8][]fraction.Fraction
	for i := range results {
		wg.Go(func() { results[i] = e.MustWithMarks(event.Marks{}).MustNoteLengths(); results[i][0] = fraction.Zero() })
	}
	wg.Wait()
	assertNoteLengths(t, e, fraction.MustNew(1, 4), fraction.MustNew(1, 8))
}
