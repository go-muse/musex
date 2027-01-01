package voiceleading_test

import (
	"math"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pitch"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func repairScoreAfter(t *testing.T, original *score.Score, partID score.PartID, editable score.Sound, p pitch.Pitch) *score.Score {
	t.Helper()
	part := original.MustPart(partID)
	type cell struct {
		voice track.VoiceID
		bar   int
	}
	var cells []cell
	events := make(map[cell][]*event.Event)
	for _, occurrence := range editable.Sound.Parts {
		key := cell{occurrence.Place.Voice, occurrence.Place.Bar}
		if _, ok := events[key]; !ok {
			entries := part.MustEntries(key.voice, key.bar)
			for _, entry := range entries {
				events[key] = append(events[key], entry.Event)
			}
			cells = append(cells, key)
		}
		old := events[key][occurrence.Place.Index]
		n := old.MustContent().MustNote()
		require.NoError(t, n.ReplaceWithPitch(p))
		events[key][occurrence.Place.Index] = old.MustWithContentAndMarks(event.MustNoteContent(n), old.MustMarks())
	}
	var bars []track.BarEdit
	for _, key := range cells {
		bars = append(bars, track.BarEdit{Voice: key.voice, Bar: key.bar, Events: events[key]})
	}
	after, err := part.Edit(track.Edit{Bars: bars})
	require.NoError(t, err)
	return original.MustReplace(partID, after)
}

// This prerequisite test uses only the published base APIs. It can be run as
// a command-line test-file package before the repair symbols exist, without
// substituting an implementation of the feature under test.
func TestScoreNoteRepairPublicPrerequisites(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                            string
		lines                           [][]string
		v, index                        int
		candidate                       string
		shift                           system.Step
		disappeared, appeared, retained int
	}{
		{"IZ-C1 B", [][]string{{"C4", "D4"}, {"G4", "A4"}}, 1, 1, "B4", 2, 1, 0, 0},
		{"IZ-C1 C", [][]string{{"C4", "D4"}, {"G4", "A4"}}, 1, 1, "C4", -9, 1, 1, 0},
		{"IZ-C1 E", [][]string{{"C4", "D4"}, {"G4", "A4"}}, 1, 1, "E4", -5, 1, 0, 0},
		{"IZ-C3", [][]string{{"C4", "D4", "E4"}, {"G4", "A4", "E5"}}, 1, 1, "D5", 5, 1, 1, 0},
		{"IZ-C5", [][]string{{"C4", "D4"}, {"G4", "A4"}}, 1, 1, "Bbb4", 0, 1, 0, 0},
		{"IZ-C6", [][]string{{"G4", "A4", "B4"}, {"F4", "F4", "F4"}}, 0, 1, "E4", -5, 1, 1, 2},
		{"IZ-C7", [][]string{{"C4", "A4"}, {"G4", "F4"}}, 1, 1, "B3", -6, 0, 1, 2},
		{"IZ-C8", [][]string{{"C4", "D4"}, {"G4", "A4"}}, 1, 0, "F4", -2, 1, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b, _, v := findingScores(tc.lines, -1, 0, "")
			sound := b.MustSounds(score.Selection{Part: v[tc.v].Part, Voices: []track.VoiceID{v[tc.v].Voice}})[tc.index]
			candidate := writtenPitch(t, tc.candidate)
			assert.Equal(t, tc.shift, system.Traditional().MustDistance(sound.Sound.Note.MustPitch(), candidate))
			after := repairScoreAfter(t, b, v[tc.v].Part, sound, candidate)
			d, err := vl.CompareScoreFindings(b, after, findingOptions(v))
			require.NoError(t, err)
			assert.Len(t, d.Disappeared, tc.disappeared)
			assert.Len(t, d.Appeared, tc.appeared)
			assert.Len(t, d.Retained, tc.retained)
			assertFindingPartition(t, b, after, findingOptions(v), d)
		})
	}
	// Validate the exact public construction and distances used in SR-E1/2/3.
	q := math.MaxInt / 12
	original := pitch.MustFromASPN(spelling.C(), 0)
	for _, tc := range []struct {
		name     string
		octave   int
		shift    system.Step
		overflow bool
	}{
		{"E", -q - 1, math.MinInt, false}, {"F", -q - 1, -math.MaxInt, false}, {"D", -q - 1, 0, true}, {"G", q, math.MaxInt, false},
	} {
		p, err := pitch.FromASPN(spelling.MustParse(tc.name), tc.octave)
		require.NoError(t, err)
		_, err = note.FromPitch(p, cents.Zero(), nil)
		require.NoError(t, err)
		shift, err := system.Traditional().Distance(original, p)
		if tc.overflow {
			assert.ErrorIs(t, err, system.ErrOutOfRange)
		} else {
			require.NoError(t, err)
			assert.Equal(t, tc.shift, shift)
		}
	}
	tone := func(n note.Note) *event.Event {
		return event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	}
	for _, tc := range []struct {
		upper     string
		candidate note.Note
		failure   bool
	}{
		{"B", aspnNote(t, "E", -q-1), false}, {"B", aspnNote(t, "F", -q-1), false}, {"B-1", aspnNote(t, "G", q), true},
	} {
		b, v := sourceScore(sourceTrack(tone(aspnNote(t, "C", 0))), sourceTrack(tone(aspnNote(t, tc.upper, -1))))
		after := replaceOperationEvent(b, v[0], 0, tone(tc.candidate))
		o := findingOptions(v)
		o.Checks = []vl.ScoreFindingKind{vl.FindingCrossing}
		d, err := vl.CompareScoreFindings(b, after, o)
		if tc.failure {
			require.ErrorIs(t, err, system.ErrOutOfRange)
		} else {
			require.NoError(t, err)
			assert.Len(t, d.Disappeared, 1)
			assert.Empty(t, d.Appeared)
		}
	}
	// Equal tie notes can retain distinct Source identities and correction.
	b, _, v := findingTieScores("")
	srcs := []*testSource{{current: settings.Standard()}, {current: settings.Standard()}}
	var bars []track.BarEdit
	for i, src := range srcs {
		n, err := note.FromPitch(writtenPitch(t, "C4"), cents.MustFromInt(13), src)
		require.NoError(t, err)
		marks := event.Marks{}
		if i == 0 {
			marks.Ties = []int{0}
		}
		e := event.MustNew(event.MustNoteContent(n), event.MustValueDuration(fraction.MustNew(1, 4)), marks)
		bars = append(bars, track.BarEdit{Voice: v[0].Voice, Bar: i + 1, Events: []*event.Event{e}})
	}
	b = b.MustReplace(v[0].Part, b.MustPart(v[0].Part).MustEdit(track.Edit{Bars: bars}))
	editable := b.MustSounds(score.Selection{Part: v[0].Part})[0]
	require.Len(t, editable.Sound.Parts, 2)
	after := repairScoreAfter(t, b, v[0].Part, editable, writtenPitch(t, "E4"))
	for i, src := range srcs {
		n := after.MustPart(v[0].Part).MustEntries(v[0].Voice, i+1)[0].Event.MustContent().MustNote()
		assert.True(t, settings.SameSource(src, n.Source()))
		assert.True(t, n.Cents().Equal(cents.MustFromInt(13)))
	}
	d, err := vl.CompareScoreFindings(b, after, findingOptions(v))
	require.NoError(t, err)
	assert.Len(t, d.Disappeared, 1)
}
