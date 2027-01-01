package voiceleading_test

import (
	"slices"
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// findingScores preserves PartID and VoiceID between immutable versions.
func findingScores(lines [][]string, changedVoice, changedIndex int, replacement string) (*score.Score, *score.Score, []vl.ScoreVoice) {
	parts := make([]*track.Track, len(lines))
	for i, line := range lines {
		events := make([]*event.Event, len(line))
		for j, name := range line {
			events[j] = findingTone(name, duration.Quarter, event.Marks{})
		}
		parts[i] = sourceTrack(events...)
	}
	before, voices := sourceScore(parts...)
	after := before
	if changedVoice >= 0 {
		after = replaceOperationEvent(before, voices[changedVoice], changedIndex, findingTone(replacement, duration.Quarter, event.Marks{}))
	}
	return before, after, voices
}

func findingTone(name string, base duration.Base, marks event.Marks) *event.Event {
	if name == "-" {
		return event.MustNew(event.RestContent(), event.MustWrittenDuration(duration.MustNewWritten(base, 0)), marks)
	}
	return sourceTone(name, base, marks)
}

// Both quarter links cross the 1/4 barline; the next attack starts at 1/2.
func findingTieScores(replacement string) (*score.Score, *score.Score, []vl.ScoreVoice) {
	parts := make([]*track.Track, 2)
	for i, names := range [][2]string{{"C4", "D4"}, {"G4", "A4"}} {
		grid := measure.MustNew(meter.MustNew(1, 4)).MustWithBarCount(3)
		p := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
		v := p.MustVoices()[0]
		parts[i] = p.MustEdit(track.Edit{Bars: []track.BarEdit{
			{Voice: v, Bar: 1, Events: []*event.Event{sourceTone(names[0], duration.Quarter, event.Marks{Ties: []int{0}})}},
			{Voice: v, Bar: 2, Events: []*event.Event{sourceTone(names[0], duration.Quarter, event.Marks{})}},
			{Voice: v, Bar: 3, Events: []*event.Event{sourceTone(names[1], duration.Quarter, event.Marks{})}},
		}})
	}
	before, voices := sourceScore(parts...)
	after := before
	if replacement != "" {
		p := before.MustPart(voices[0].Part)
		p = p.MustEdit(track.Edit{Bars: []track.BarEdit{
			{Voice: voices[0].Voice, Bar: 1, Events: []*event.Event{sourceTone(replacement, duration.Quarter, event.Marks{Ties: []int{0}})}},
			{Voice: voices[0].Voice, Bar: 2, Events: []*event.Event{sourceTone(replacement, duration.Quarter, event.Marks{})}},
		}})
		after = before.MustReplace(voices[0].Part, p)
	}
	return before, after, voices
}

func assertFindingSound(t *testing.T, want, got score.Sound) {
	t.Helper()
	assert.True(t, want.Part == got.Part, "source PartID must match by identity")
	assert.True(t, want.Sound.Note.Equal(got.Sound.Note))
	assertPosition(t, want.Sound.Time.Start, got.Sound.Time.Start)
	assertPosition(t, want.Sound.Time.End, got.Sound.Time.End)
	assert.True(t, slices.Equal(want.Sound.Parts, got.Sound.Parts), "source occurrences must match by comparable IDs and indices")
}

// This test runs without the new API and independently validates NR-C13 data.
func TestScoreFindingTieFixture(t *testing.T) {
	t.Parallel()
	before, after, voices := findingTieScores("E4")
	for side, s := range []*score.Score{before, after} {
		sounds := s.MustSounds(score.Selection{Part: voices[0].Part, Voices: []track.VoiceID{voices[0].Voice}})
		require.Len(t, sounds, 2)
		assertPosition(t, duration.Origin(), sounds[0].Sound.Time.Start)
		assertPosition(t, pos(1, 2), sounds[0].Sound.Time.End)
		require.Len(t, sounds[0].Sound.Parts, 2)
		for i, occurrence := range sounds[0].Sound.Parts {
			assert.True(t, track.Occurrence{Place: track.Place{Voice: voices[0].Voice, Bar: i + 1}, NoteIndex: 0} == occurrence)
		}
		analysis := vl.MustAnalyzeScore(s, voices, track.Exact, vl.Options{System: system.Traditional(), Order: vl.LowToHigh})
		fifths := analysis.MustFindParallels(vl.ParallelOptions{Perfect: vl.PerfectFifths})
		if side == 0 {
			require.Len(t, fifths, 1)
			assertPosition(t, pos(1, 2), fifths[0].To.Start)
		} else {
			assert.Empty(t, fifths)
		}
	}
}

// Counts are derived from NR-C1..7. Crossings count atomic verticals and
// overlaps count true directions, rather than the original combined records.
func TestScoreFindingControlFixtures(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		lines         [][]string
		voice, index  int
		replacement   string
		before, after [4]int
	}{
		{[][]string{{"C4", "D4"}, {"G4", "A4"}}, 1, 1, "B4", [4]int{1, 0, 0, 0}, [4]int{}},
		{[][]string{{"C4", "D4"}, {"C5", "E5"}}, 1, 1, "D5", [4]int{}, [4]int{0, 1, 0, 0}},
		{[][]string{{"C4", "E4"}, {"G4", "C5"}}, 0, 1, "A4", [4]int{}, [4]int{0, 0, 0, 1}},
		{[][]string{{"C4", "E4"}, {"G4", "C5"}}, 0, 1, "D5", [4]int{}, [4]int{0, 0, 1, 1}},
		{[][]string{{"G4", "A4", "B4"}, {"F4", "F4", "F4"}}, 0, 1, "E4", [4]int{0, 0, 3, 0}, [4]int{0, 0, 2, 1}},
		{[][]string{{"C4", "A4"}, {"G4", "B3"}}, 0, 1, "E4", [4]int{0, 0, 1, 2}, [4]int{0, 0, 1, 1}},
		{[][]string{{"C3", "D3"}, {"G3", "A3"}, {"D4", "E4"}}, 1, 1, "B3", [4]int{2, 0, 0, 0}, [4]int{}},
	} {
		b, a, v := findingScores(tc.lines, tc.voice, tc.index, tc.replacement)
		for i, s := range []*score.Score{b, a} {
			analysis := vl.MustAnalyzeScore(s, v, track.Exact, vl.Options{System: system.Traditional(), Order: vl.LowToHigh})
			counts := [4]int{len(analysis.MustFindParallels(vl.ParallelOptions{Perfect: vl.PerfectFifths})), len(analysis.MustFindParallels(vl.ParallelOptions{Perfect: vl.PerfectOctaves}))}
			for _, x := range analysis.MustFindCrossings() {
				counts[2] += len(x.Verticals)
			}
			for _, x := range analysis.MustFindOverlaps() {
				if x.FirstAbovePreviousSecond {
					counts[3]++
				}
				if x.SecondBelowPreviousFirst {
					counts[3]++
				}
			}
			want := tc.before
			if i == 1 {
				want = tc.after
			}
			assert.Equal(t, want, counts)
		}
	}
}

func findingSparseScores() (*score.Score, *score.Score, []vl.ScoreVoice) {
	const last = 1000000
	grid := measure.MustNew(meter.MustNew(1, 4)).MustWithBarCount(last)
	p := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
	v := p.MustVoices()[0]
	p = p.MustEdit(track.Edit{Bars: []track.BarEdit{
		{Voice: v, Bar: 1, Events: []*event.Event{sourceTone("C4", duration.Quarter, event.Marks{})}},
		{Voice: v, Bar: last, Events: []*event.Event{sourceTone("D4", duration.Quarter, event.Marks{})}},
	}})
	b, voices := sourceScore(p, sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{})))
	p = p.MustSplice(v, last, 0, 1, sourceTone("E4", duration.Quarter, event.Marks{}))
	return b, b.MustReplace(voices[0].Part, p), voices
}

func TestScoreFindingDependencyFixtures(t *testing.T) {
	t.Parallel()
	// Establish the dependency's error without relying on the new diff function.
	n := note.MustParsePitch(settings.Standard(), "C4")
	for _, e := range []*event.Event{
		event.MustNew(event.MustChordContent(chord.MustNew(n, n)), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{}),
		event.MustNew(event.MustChordContent(chord.MustNew(n)), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{}).MustWithNoteLengths(duration.MustNew(1, 8)),
	} {
		b, v := sourceScore(sourceTrack(e), sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{})))
		_, err := vl.AnalyzeScore(b, v, track.Exact, vl.Options{System: system.Traditional(), Order: vl.LowToHigh})
		require.ErrorIs(t, err, voice.ErrChord)
	}
	b, _, v := findingTieScores("")
	p := b.MustPart(v[0].Part)
	numeric := event.MustNew(event.MustNoteContent(n), event.MustValueDuration(fraction.MustNew(1, 4)), event.Marks{Ties: []int{0}, Fermata: true})
	a := b.MustReplace(v[0].Part, p.MustSplice(v[0].Voice, 1, 0, 1, numeric))
	_, err := vl.AnalyzeScore(a, v, track.Exact, vl.Options{System: system.Traditional(), Order: vl.LowToHigh})
	require.ErrorIs(t, err, voice.ErrFermataInTie)
	b, a, v = findingSparseScores()
	assert.Len(t, b.MustSounds(), 3)
	assert.Len(t, a.MustSounds(), 3)
	assert.Equal(t, 1000000, b.MustSounds(score.Selection{Part: v[0].Part, Voices: []track.VoiceID{v[0].Voice}})[1].Sound.Parts[0].Place.Bar)
}

// Compact ASCII fixture tokens are resolved as written pitches rather than
// being passed to the independently configured user-facing notation parser.
func findingEnharmonicScores(t *testing.T) (*score.Score, *score.Score, []vl.ScoreVoice) {
	t.Helper()
	tone := func(token string) *event.Event {
		return event.MustNew(event.MustNoteContent(noteOf(t, token, settings.Standard())), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	}
	before, voices := sourceScore(sourceTrack(tone("C#4"), tone("D4")), sourceTrack(tone("G#4"), tone("A4")))
	after := replaceOperationEvent(before, voices[0], 0, tone("Db4"))
	return before, after, voices
}

func TestScoreFindingEnharmonicFixture(t *testing.T) {
	t.Parallel()
	before, after, voices := findingEnharmonicScores(t)
	for side, s := range []*score.Score{before, after} {
		a := vl.MustAnalyzeScore(s, voices, track.Exact, vl.Options{System: system.Traditional(), Order: vl.LowToHigh})
		fifths := a.MustFindParallels(vl.ParallelOptions{Perfect: vl.PerfectFifths})
		assert.Equal(t, system.Step(7), a.MustVerticals(pair)[0].Chromatic)
		if side == 0 {
			assert.Len(t, fifths, 1)
		} else {
			assert.Empty(t, fifths)
		}
	}
	oldNote := before.MustSounds(score.Selection{Part: voices[0].Part})[0].Sound.Note
	newNote := after.MustSounds(score.Selection{Part: voices[0].Part})[0].Sound.Note
	assert.False(t, oldNote.Equal(newNote))
	assert.True(t, noteOf(t, "C#4", nil).Equal(oldNote))
	assert.True(t, noteOf(t, "Db4", nil).Equal(newNote))
}
