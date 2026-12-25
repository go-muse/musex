package scalechoice_test

import (
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSectionsHalfOpenOrderDuplicatesAndExactFractions(t *testing.T) {
	t.Parallel()
	p := sectionTrack(4, 4, 2)
	ns := pitched("C D E", 4, nil)
	v := p.MustVoices()[0]
	p = sectionWrite(p, 1, sectionEvent(ns[:1], 1, 1, event.Marks{}))
	p = sectionWrite(p, 2, sectionEvent(ns[1:2], 1, 2, event.Marks{}), sectionEvent(ns[2:], 1, 2, event.Marks{}))
	s, ids := sectionScore(p)
	sections := []scalechoice.Section{sectionRange(1, 1, 3, 2), sectionRange(1, 2, 1, 1), sectionRange(0, 1, 1, 2), sectionRange(1, 2, 1, 1), sectionRange(1, 3, 2, 3)}
	r, err := scalechoice.AnalyzeSections(s, sections, scalechoice.Classical(), opts())
	require.NoError(t, err)
	require.True(t, r.IsValid())
	rows := r.Rows()
	require.Len(t, rows, len(sections))
	for i, row := range rows {
		assert.True(t, row.Section == sections[i])
		require.Len(t, row.Sounds, 1)
		which, bar, index, a, b, c, d := 0, 1, 0, 0, 1, 1, 1
		if i == 0 {
			which, bar, index, a, b, c, d = 1, 2, 0, 1, 1, 3, 2
		}
		sectionSound(t, row.Sounds[0], ids[0], v, bar, index, 0, a, b, c, d, ns[which])
		checkNotes(t, ns[which:which+1], row.Analysis.Notes())
	}
	assert.True(t, s.Equal(s.MustReplace(ids[0], p)), "analysis preserves the source")
}

func TestSectionsTieChainAndRepeatedAttack(t *testing.T) {
	t.Parallel()
	p := sectionTrack(4, 4, 2)
	v := p.MustVoices()[0]
	n := pitched("C", 4, nil)
	// The first link ends on a barline; the section contains neither its
	// original attack nor the final part of the second link.
	p = p.MustEdit(track.Edit{Bars: []track.BarEdit{
		{Voice: v, Bar: 1, Events: []*event.Event{sectionRest(1, 2), sectionEvent(n, 1, 2, event.Marks{Ties: []int{0}})}},
		{Voice: v, Bar: 2, Events: []*event.Event{sectionEvent(n, 1, 2, event.Marks{}), sectionEvent(n, 1, 2, event.Marks{})}},
	}})
	s, ids := sectionScore(p)
	for _, sec := range []scalechoice.Section{sectionRange(5, 4, 7, 4), sectionRange(3, 4, 5, 4)} {
		r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sec}, scalechoice.Classical(), opts())
		require.NoError(t, err)
		rows := r.Rows()
		require.Len(t, rows, 1)
		count := 1
		if sec.End.Equal(sectionPos(7, 4)) {
			count = 2
		}
		require.Len(t, rows[0].Sounds, count)
		sound := rows[0].Sounds[0]
		sectionSound(t, sound, ids[0], v, 1, 1, 0, 1, 2, 3, 2, n[0])
		require.Len(t, sound.Sound.Parts, 2)
		assert.Equal(t, track.Occurrence{Place: track.Place{Voice: v, Bar: 2, Index: 0}, NoteIndex: 0}, sound.Sound.Parts[1])
		if count == 2 {
			sectionSound(t, rows[0].Sounds[1], ids[0], v, 2, 1, 0, 3, 2, 2, 1, n[0])
		}
		assert.Len(t, rows[0].Analysis.Notes(), count)
		direct := scalechoice.MustAnalyzeSet(n, scalechoice.Classical(), opts())
		assert.Equal(t, allReadingKeys(direct), allReadingKeys(rows[0].Analysis))
	}
}

func TestSectionsOwnLengthsAndSilentMaterial(t *testing.T) {
	t.Parallel()
	p := sectionTrack(4, 4, 2)
	v := p.MustVoices()[0]
	ns := pitched("C E", 4, nil)
	p = sectionWrite(p, 1, sectionEvent(ns, 1, 1, event.Marks{}).MustWithNoteLengths(duration.MustNew(1, 4), duration.MustNew(1, 1)))
	// A grace event has a written length but no positive sound interval.
	grace := event.MustNew(event.MustNoteContent(pitched("F+1", 4, nil)[0]), event.MustWrittenDuration(duration.MustNewWritten(duration.Eighth, 0)), event.Marks{Grace: true})
	p = sectionWrite(p, 2, grace, sectionEvent(pitched("G", 4, nil), 1, 4, event.Marks{}), sectionRest(1, 4))
	s, ids := sectionScore(p)
	r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(1, 2, 3, 4), sectionRange(5, 4, 3, 2), sectionRange(3, 2, 2, 1), sectionRange(1, 1, 5, 4)}, scalechoice.Classical(), opts())
	require.NoError(t, err)
	rows := r.Rows()
	require.Len(t, rows, 4)
	require.Len(t, rows[0].Sounds, 1)
	sectionSound(t, rows[0].Sounds[0], ids[0], v, 1, 0, 1, 0, 1, 1, 1, ns[1])
	for _, i := range []int{1, 2} {
		assert.Empty(t, rows[i].Sounds)
		assert.False(t, rows[i].Analysis.IsValid())
		assert.Empty(t, rows[i].Analysis.Notes())
	}
	require.Len(t, rows[3].Sounds, 1)
	sectionSound(t, rows[3].Sounds[0], ids[0], v, 2, 1, 0, 1, 1, 5, 4, pitched("G", 4, nil)[0])
}

func TestSectionsSelectionSlotsVoicesPartsAndOrder(t *testing.T) {
	t.Parallel()
	p := sectionTrack(4, 4, 1)
	v := p.MustVoices()[0]
	p = sectionWrite(p, 1, sectionEvent(pitched("C C E", 4, nil), 1, 1, event.Marks{}))
	p, excluded := p.MustAddVoice()
	p = p.MustSplice(excluded, 1, 0, 0, sectionEvent(pitched("F+1", 4, nil), 1, 1, event.Marks{}))
	q := sectionTrack(4, 4, 2)
	w := q.MustVoices()[0]
	q = sectionWrite(q, 1, sectionEvent(pitched("C", 5, nil), 1, 1, event.Marks{}))
	s, ids := sectionScore(p, q)
	selection := []score.Selection{{Part: ids[1]}, {Part: ids[0], Voices: []track.VoiceID{v}}}
	r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 1)}, scalechoice.Classical(), opts(), selection...)
	require.NoError(t, err)
	row := r.Rows()[0]
	require.Len(t, row.Sounds, 4)
	for i, n := range pitched("C C E", 4, nil) {
		sectionSound(t, row.Sounds[i], ids[0], v, 1, 0, i, 0, 1, 1, 1, n)
	}
	sectionSound(t, row.Sounds[3], ids[1], w, 1, 0, 0, 0, 1, 1, 1, pitched("C", 5, nil)[0])
	assert.Equal(t, "C C E C", notesText(row.Analysis.Notes()))
	direct := scalechoice.MustAnalyzeSet(notes("C E"), scalechoice.Classical(), opts())
	assert.Equal(t, allReadingKeys(direct), allReadingKeys(row.Analysis))
	all := scalechoice.MustAnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 1)}, scalechoice.Classical(), opts())
	assert.Len(t, all.Rows()[0].Sounds, 5)
	reversed := scalechoice.MustAnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 1)}, scalechoice.Classical(), opts(), score.Selection{Part: ids[0], Voices: []track.VoiceID{excluded, v}})
	require.Len(t, reversed.Rows()[0].Sounds, 4)
	assert.True(t, reversed.Rows()[0].Sounds[0].Sound.Parts[0].Place.Voice == v)
	assert.True(t, reversed.Rows()[0].Sounds[3].Sound.Parts[0].Place.Voice == excluded)
	// Bounds use the global score, even when the selected part has ended.
	tail, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(3, 2, 2, 1)}, scalechoice.Classical(), opts(), score.Selection{Part: ids[0]})
	require.NoError(t, err)
	require.Len(t, tail.Rows(), 1)
	assert.Empty(t, tail.Rows()[0].Sounds)
	assert.False(t, tail.Rows()[0].Analysis.IsValid())
}

func TestSectionsPentatonicIndependentOracleAndSetBranches(t *testing.T) {
	t.Parallel()
	ns := pitched("C D E G A", 4, nil)
	s, part, v := sectionSequence(ns)
	r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 5, 4)}, scalechoice.Classical(), opts())
	require.NoError(t, err)
	row := r.Rows()[0]
	require.Len(t, row.Sounds, 5)
	for i, n := range ns {
		sectionSound(t, row.Sounds[i], part, v, i/4+1, i%4, 0, i, 4, i+1, 4, n)
	}
	a := row.Analysis
	require.True(t, a.IsValid())
	assert.False(t, a.IsPhrase())
	groups := a.Groups()
	require.Len(t, groups, 3)
	for i, w := range []struct{ tones, missing string }{{"C D E F G A B", "F B"}, {"C D E F G A B-1", "F B-1"}, {"C D E F+1 G A B", "F+1 B"}} {
		assert.Equal(t, w.tones, toneText(groups[i].Tones))
		assert.Equal(t, w.missing, toneText(groups[i].Missing))
		assert.Len(t, groups[i].Readings, 7)
	}
	wantReadings := [][]string{
		{"ionian/C", "dorian/D", "phrygian/E", "lydian/F", "mixolydian/G", "aeolian/A", "locrian/B"},
		{"ionian/F", "dorian/G", "phrygian/A", "lydian/B-1", "mixolydian/C", "aeolian/D", "locrian/E"},
		{"ionian/G", "dorian/A", "phrygian/B", "lydian/C", "mixolydian/D", "aeolian/E", "locrian/F+1"},
	}
	for i, keys := range wantReadings {
		assert.Equal(t, keys, readingKeys(groups[i].Readings))
	}
	assert.Equal(t, "C D E G A", toneText(a.Common()))
	cs := a.Continuations()
	require.Len(t, cs, 4)
	for i, w := range []struct {
		name          string
		kept, dropped []int
	}{{"F", []int{0, 1}, []int{2}}, {"F+1", []int{2}, []int{0, 1}}, {"B-1", []int{1}, []int{0, 2}}, {"B", []int{0, 2}, []int{1}}} {
		assert.Equal(t, w.name, nameText(cs[i].Tone.Names))
		checkPartition(t, cs[i].Groups, w.kept, w.dropped)
	}
	checkPartition(t, a.MustAfterAdding(spelling.F(), spelling.B()), []int{0}, []int{1, 2})
	change := a.MustReplaceAll(spelling.C(), spelling.CSharp())
	assert.Equal(t, []int{0}, change.Matched)
	assert.Equal(t, []int{0}, change.Changed)
	assert.Empty(t, change.Neighbors)
	assert.Equal(t, "C+1 D E G A", notesText(change.After.Notes()))
	_, err = a.ReplaceAt(0, notes("D")[0])
	assert.ErrorIs(t, err, scalechoice.ErrInvalidArgument)
	checkNotes(t, ns, r.Rows()[0].Analysis.Notes())
	assert.Len(t, s.MustSounds(), 5)
	exact := scalechoice.MustAnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 5, 4)}, scalechoice.Classical(), full())
	assert.True(t, exact.Rows()[0].Analysis.IsValid())
	assert.Empty(t, exact.Rows()[0].Analysis.Groups())
}

func TestSectionsDoNotTruncateRepeatedRequests(t *testing.T) {
	t.Parallel()
	s, _, _ := sectionSequence(notes("C"))
	sections := make([]scalechoice.Section, 257)
	for i := range sections {
		sections[i] = sectionRange(0, 1, 1, 4)
	}
	report, err := scalechoice.AnalyzeSections(s, sections, oneToneCatalog(), full())
	require.NoError(t, err)
	rows := report.Rows()
	require.Len(t, rows, len(sections))
	for _, row := range rows {
		require.Len(t, row.Sounds, 1)
		require.Len(t, row.Analysis.Groups(), 1)
		assert.Equal(t, []string{"one/C"}, allReadingKeys(row.Analysis))
	}
}
