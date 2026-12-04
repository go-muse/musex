package musicxml_test

import (
	"slices"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExplicitTonalContextAcrossWrittenKeyChange(t *testing.T) {
	t.Parallel()

	const wholeNotes = "whole"
	fixture := onePart(
		meas("1", attributes(divisions("1"), traditionalKey(0, 0), timeSig("4", "4")),
			pitched("E", 3, "4", wholeNotes), pitched("G", 3, "4", wholeNotes).withChord(),
			pitched("C", 4, "4", wholeNotes).withChord()),
		meas("2", attributes(traditionalKey(0, -1)),
			pitched("E", 3, "4", wholeNotes), pitched("G", 3, "4", wholeNotes).withChord(),
			pitched("C", 4, "4", wholeNotes).withChord()),
	)
	result := importChordDocument(t, fixture)
	assert.Nil(t, result.Score)
	require.Len(t, result.Parts, 1)
	part := result.Parts[0]
	assert.Empty(t, part.Harmonies)
	require.Len(t, part.Keys, 2)
	require.Len(t, part.Voices, 1)

	boundary := duration.MustNewPosition(1, 1)
	require.Equal(t, duration.Origin(), part.Keys[0].Position())
	require.Equal(t, boundary, part.Keys[1].Position())
	major := mode.MustFromCode("ionian")
	cMajor := harmony.MustNewTonalContext(spelling.C(), major)
	fMajor := harmony.MustNewTonalContext(spelling.F(), major)
	aligned := []harmony.ContextSpan{{Start: duration.Origin(), Context: cMajor}, {Start: boundary, Context: fMajor}}
	delayed := []harmony.ContextSpan{
		{Start: duration.Origin(), Context: cMajor},
		{Start: duration.MustNewPosition(3, 2), Context: fMajor},
	}

	for _, tc := range []struct {
		name      string
		at        duration.Position
		bar       int
		keyFifths int
		aligned   string
		delayed   string
	}{
		{"before_written_change", duration.MustNewPosition(3, 4), 1, 0, "I6", "I6"},
		{"at_written_change", boundary, 2, -1, "V6", "I6"},
		{"at_later_context_change", duration.MustNewPosition(3, 2), 2, -1, "V6", "V6"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			written, found, err := part.KeyAt(1, tc.at)
			require.NoError(t, err)
			require.True(t, found)
			assert.Equal(t, &tc.keyFifths, requireKnownKey(t, written).Fifths)
			assert.Equal(t, tc.bar, written.ID().Measure)
			reading := analyzeImportedInversion(t, part, tc.at, tc.bar)
			checkImportedRoman(t, tc.at, reading, aligned, tc.aligned)
			checkImportedRoman(t, tc.at, reading, delayed, tc.delayed)

			ctx, err := harmony.ContextAt(tc.at)
			require.ErrorIs(t, err, harmony.ErrNoContext)
			got, err := ctx.Interpret(reading)
			require.ErrorIs(t, err, harmony.ErrNoContext)
			assert.Zero(t, got)
			requireActiveKey(t, part, 1, tc.at, written)
		})
	}
}

func analyzeImportedInversion(t *testing.T, part musicxml.Part, at duration.Position, bar int) harmony.Reading {
	t.Helper()

	sounds := part.Track.MustSoundingAt(at)
	require.Len(t, sounds, 3)
	tones := make([]harmony.Tone, len(sounds))
	addresses := make([]int, len(sounds))
	for i, sounding := range sounds {
		tones[i] = harmony.Tone{Note: sounding.Note}
		require.Len(t, sounding.Parts, 1)
		addr := sounding.Parts[0]
		assert.Equal(t, track.Place{Voice: part.Voices[0].Voice, Bar: bar, Index: 0}, addr.Place)
		addresses[i] = addr.NoteIndex
	}
	assert.ElementsMatch(t, []int{0, 1, 2}, addresses)

	analysis, err := harmony.Analyze(system.Traditional(), tones...)
	require.NoError(t, err)
	assert.Equal(t, tones, analysis.Tones)
	index := slices.IndexFunc(analysis.Readings, func(r harmony.Reading) bool {
		return r.Kind == "triad-major" && r.Root.Equal(spelling.C()) && r.Bass.Equal(spelling.E())
	})
	require.NotEqual(t, -1, index)
	reading := analysis.Readings[index]
	assert.Equal(t, "C/E", reading.Symbol)
	assert.Equal(t, 1, reading.Inversion)
	return reading
}

func checkImportedRoman(t *testing.T, at duration.Position, reading harmony.Reading, spans []harmony.ContextSpan, roman string) {
	t.Helper()

	ctx, err := harmony.ContextAt(at, spans...)
	require.NoError(t, err)
	got, err := ctx.Interpret(reading)
	require.NoError(t, err)
	assert.Equal(t, reading, got.Reading)
	assert.Equal(t, roman, got.Roman)
}

func TestCoincidentKeyChangesAreIndependentOfPitchMode(t *testing.T) {
	t.Parallel()

	fixture := onePart(meas("3",
		attributes(divisions("1"), traditionalKey(1, 2), timeSig("4", "4"), tr("-1", "-2")),
		attributes(traditionalKey(1, 1)),
		c4("4", "whole").withStaff("1").withVoice("1"),
	))
	written := importChordDocument(t, fixture, musicxml.WithPitchMode(musicxml.PitchWritten))
	sounding := importChordDocument(t, fixture, musicxml.WithPitchMode(musicxml.PitchSounding))
	require.Len(t, written.Parts, 1)
	require.Len(t, sounding.Parts, 1)
	w, s := written.Parts[0], sounding.Parts[0]
	require.Len(t, w.Keys, 2)
	require.Len(t, s.Keys, 2)
	origin := duration.Origin()
	for i, fifths := range []int{2, 1} {
		assert.Equal(t, musicxml.KeyID{Part: 1, Measure: 1, Ordinal: i + 1}, w.Keys[i].ID())
		assert.Equal(t, origin, w.Keys[i].Position())
		assert.Equal(t, &fifths, requireKnownKey(t, w.Keys[i]).Fifths)
		assert.Equal(t, 1, w.Keys[i].Place().Staff)
		assert.True(t, w.Keys[i].Equal(s.Keys[i]))
	}
	requireActiveKey(t, w, 1, origin, w.Keys[1])
	requireActiveKey(t, s, 1, origin, s.Keys[1])
	requireNoActiveKey(t, w, 2, origin)
	requireNoActiveKey(t, s, 2, origin)
	writtenSounds := w.Track.MustSoundingAt(origin)
	soundingSounds := s.Track.MustSoundingAt(origin)
	require.Len(t, writtenSounds, 1)
	require.Len(t, soundingSounds, 1)
	wantWritten := note.MustFromASPN(spelling.C(), 4, cents.Zero(), nil)
	wantSounding := note.MustFromASPN(spelling.BFlat(), 3, cents.Zero(), nil)
	assert.True(t, writtenSounds[0].Note.Equal(wantWritten), "written pitch: %v", writtenSounds[0].Note)
	assert.True(t, soundingSounds[0].Note.Equal(wantSounding), "sounding pitch: %v", soundingSounds[0].Note)
}
