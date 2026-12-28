package hindemith_test

import (
	"errors"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	hn "github.com/go-muse/musex/problemsolving/sonority/hindemith"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeTimelineInadmissibleAndChordFailureContext(t *testing.T) {
	t.Parallel()
	bad := note.MustFromASPN(spelling.MustParse("C+1/2"), 4, cents.Zero(), nil)
	e := event.MustNew(event.MustNoteContent(bad), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	s, _ := timelineScore(timelineTrack(e))
	got, err := hn.AnalyzeTimeline(s, system.Traditional())
	require.ErrorIs(t, err, hn.ErrInadmissible)
	assert.ErrorIs(t, err, system.ErrInadmissible)
	assert.False(t, got.IsValid())
	ctx, ok := errors.AsType[*hn.TimelineError](err)
	require.True(t, ok)
	require.Len(t, ctx.Sounds, 1)
	assert.True(t, bad.Equal(ctx.Sounds[0].Sound.Note))
	assert.True(t, duration.Origin().Equal(ctx.Position))
	hi := note.MustFromASPN(spelling.C(), math.MaxInt, cents.Zero(), nil)
	lo := note.MustFromASPN(spelling.C(), math.MinInt, cents.Zero(), nil)
	es := make([]*event.Event, 2)
	for i, n := range []note.Note{hi, lo} {
		es[i] = event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	}
	s, _ = timelineScore(timelineTrack(timelineEvent("", duration.Quarter, event.Marks{}), es[0]), timelineTrack(timelineEvent("", duration.Quarter, event.Marks{}), es[1]))
	got, err = hn.AnalyzeTimeline(s, system.Traditional())
	require.ErrorIs(t, err, hn.ErrOutOfRange)
	assert.ErrorIs(t, err, system.ErrOutOfRange)
	assert.False(t, got.IsValid())
	ctx, ok = errors.AsType[*hn.TimelineError](err)
	require.True(t, ok)
	assert.True(t, timelinePosition(1, 4).Equal(ctx.Position))
	require.Len(t, ctx.Sounds, 2)
	assert.True(t, hi.Equal(ctx.Sounds[0].Sound.Note))
	assert.True(t, lo.Equal(ctx.Sounds[1].Sound.Note))
	assert.True(t, timelinePosition(1, 4).Equal(ctx.Sounds[0].Sound.Time.Start))
	assert.True(t, timelinePosition(1, 2).Equal(ctx.Sounds[0].Sound.Time.End))
	assert.Equal(t, 1, ctx.Sounds[0].Sound.Parts[0].Place.Index)
}

func TestAnalyzeTimelineExactThirdsAndSimultaneousChanges(t *testing.T) {
	t.Parallel()
	events := make([]*event.Event, 3)
	for i, name := range []string{"C4", "D4", "E4"} {
		events[i] = event.MustNew(event.MustNoteContent(note.MustParsePitch(settings.Standard(), name)), event.MustValueDuration(fraction.MustNew(1, 3)), event.Marks{})
	}
	s, _ := timelineScore(timelineTrack(events...), timelineTrack(timelineEvent("G4", duration.Whole, event.Marks{})))
	got, err := hn.AnalyzeTimeline(s, system.Traditional())
	require.NoError(t, err)
	rows := got.Segments()
	require.Len(t, rows, 3)
	for i := range rows {
		assert.True(t, timelinePosition(i, 3).Equal(rows[i].Time.Start))
		assert.True(t, timelinePosition(i+1, 3).Equal(rows[i].Time.End))
		assert.Len(t, rows[i].State.Sounds, 2)
		assertTimelineChord(t, rows[i].State)
	}
}

type timelineSource struct{ calls int }

func (s *timelineSource) Settings() *settings.Settings { s.calls++; return settings.Standard() }

func TestAnalyzeTimelinePreservesSourceWithoutReading(t *testing.T) {
	t.Parallel()
	src := &timelineSource{}
	ns := make([]note.Note, 2)
	for i, name := range []string{"C4", "E4"} {
		base := note.MustParsePitch(settings.Standard(), name)
		ns[i] = note.MustFromPitch(base.MustPitch(), cents.Zero(), src)
	}
	s, _ := timelineScore(timelineTrack(event.MustNew(event.MustChordContent(chord.MustNew(ns...)), event.MustWrittenDuration(duration.MustNewWritten(duration.Whole, 0)), event.Marks{})))
	src.calls = 0
	got, err := hn.AnalyzeTimeline(s, system.Traditional())
	require.NoError(t, err)
	assert.Zero(t, src.calls)
	for _, sound := range got.Segments()[0].State.Sounds {
		assert.Same(t, src, sound.Sound.Note.Source())
	}
}

func TestAnalyzeTimelineSingleInvalidNoteAndTieError(t *testing.T) {
	t.Parallel()
	noOctave := note.MustFromSpelling(spelling.C(), cents.Zero(), nil)
	e := event.MustNew(event.MustNoteContent(noOctave), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	s, sel := timelineScore(timelineTrack(e), timelineTrack(timelineEvent("C4", duration.Whole, event.Marks{})), timelineTrack(timelineEvent("E4", duration.Whole, event.Marks{})))
	got, err := hn.AnalyzeTimeline(s, system.Traditional(), sel[0])
	require.ErrorIs(t, err, hn.ErrNoOctave)
	assert.False(t, got.IsValid())
	ctx, ok := errors.AsType[*hn.TimelineError](err)
	require.True(t, ok)
	require.Len(t, ctx.Sounds, 1)
	assert.True(t, duration.Origin().Equal(ctx.Position))
	assert.True(t, noOctave.Equal(ctx.Sounds[0].Sound.Note))
	_, err = hn.AnalyzeTimeline(s, system.Traditional(), sel[1], sel[2])
	require.NoError(t, err)
	// A short tied slot is a valid record, but its own end leaves a gap
	// before the structurally adjacent target (Track contract 36.11).
	tiedSlot, err := event.New(event.MustChordContent(chord.MustNew(note.MustParsePitch(settings.Standard(), "C4"))), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{Ties: []int{0}})
	require.NoError(t, err)
	tiedSlot, err = tiedSlot.WithNoteLengths(duration.MustNew(1, 8))
	require.NoError(t, err)
	part, err := track.New(instrument.MustNew(instrument.Piano()), measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1))
	require.NoError(t, err)
	part, err = part.Splice(part.MustVoices()[0], 1, 0, 0, tiedSlot, timelineEvent("C4", duration.Quarter, event.Marks{}))
	require.NoError(t, err)
	broken, _ := timelineScore(part)
	got, err = hn.AnalyzeTimeline(broken, system.Traditional())
	require.ErrorIs(t, err, track.ErrTieGap)
	assert.False(t, got.IsValid())
	_, ok = errors.AsType[*score.Problems](err)
	assert.True(t, ok)
	empty := score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(120))))
	_, err = hn.AnalyzeTimeline(empty, system.Positions19())
	assert.ErrorIs(t, err, hn.ErrUnsupportedSystem)
}

func timelinePosition(n, d int) duration.Position { return duration.MustNewPosition(n, d) }
func timelineEvent(name string, base duration.Base, marks event.Marks) *event.Event {
	d := event.MustWrittenDuration(duration.MustNewWritten(base, 0))
	if name == "" {
		return event.MustNew(event.RestContent(), d, marks)
	}
	return event.MustNew(event.MustNoteContent(note.MustParsePitch(settings.Standard(), name)), d, marks)
}
func timelineTrack(es ...*event.Event) *track.Track {
	p := track.MustNew(instrument.MustNew(instrument.Piano()), measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1))
	return p.MustSplice(p.MustVoices()[0], 1, 0, 0, es...)
}
func timelineScore(parts ...*track.Track) (*score.Score, []score.Selection) {
	s := score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(120))))
	sel := make([]score.Selection, len(parts))
	for i, p := range parts {
		var id score.PartID
		s, id = s.MustAdd(p)
		sel[i] = score.Selection{Part: id, Voices: p.MustVoices()}
	}
	return s, sel
}
func timelineTriad() (*score.Score, []score.Selection) {
	parts := make([]*track.Track, 0, 4)
	for _, name := range []string{"C4", "E4", "G4"} {
		parts = append(parts, timelineTrack(timelineEvent(name, duration.Whole, event.Marks{})))
	}
	bFlat := event.MustNew(event.MustNoteContent(note.MustFromASPN(spelling.BFlat(), 4, cents.Zero(), nil)), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	parts = append(parts, timelineTrack(timelineEvent("", duration.Quarter, event.Marks{}), bFlat))
	return timelineScore(parts...)
}
func assertTimelineChord(t *testing.T, state hn.TimelineState) {
	t.Helper()
	ns := make([]note.Note, len(state.Sounds))
	for i, s := range state.Sounds {
		ns[i] = s.Sound.Note
	}
	want, err := hn.AnalyzeChord(system.Traditional(), ns)
	require.NoError(t, err)
	assert.True(t, want.Equal(state.Chord))
	assert.Empty(t, state.Reason)
}

func TestAnalyzeTimelineAcceptance(t *testing.T) {
	t.Parallel()
	s, _ := timelineTriad()
	got, err := hn.AnalyzeTimeline(s, system.Traditional())
	require.NoError(t, err)
	require.True(t, got.IsValid())
	assert.True(t, timelinePosition(1, 1).Equal(got.End()))
	rows := got.Segments()
	require.Len(t, rows, 3)
	bounds := [][2]duration.Position{{timelinePosition(0, 1), timelinePosition(1, 4)}, {timelinePosition(1, 4), timelinePosition(1, 2)}, {timelinePosition(1, 2), timelinePosition(1, 1)}}
	for i, value := range []int{1, 3, 1} {
		assert.True(t, bounds[i][0].Equal(rows[i].Time.Start))
		assert.True(t, bounds[i][1].Equal(rows[i].Time.End))
		assert.Equal(t, value, rows[i].State.Chord.Value())
		assertTimelineChord(t, rows[i].State)
	}
	changes := got.Changes()
	require.Len(t, changes, 2)
	for i := range changes {
		assert.Equal(t, []int{2, -2}[i], changes[i].Step.Delta())
		assert.True(t, bounds[i+1][0].Equal(changes[i].Position))
		assert.Equal(t, rows[i].State.Chord.Value(), changes[i].Before.Chord.Value())
		assert.Equal(t, rows[i+1].State.Chord.Value(), changes[i].After.Chord.Value())
	}
	assert.Len(t, hn.MustAnalyzeTimeline(s, system.Traditional()).Segments(), 3)
}

func TestAnalyzeTimelineOwnSlotLengthsAndDuplicateNotes(t *testing.T) {
	t.Parallel()
	ns := []note.Note{note.MustParsePitch(settings.Standard(), "C4"), note.MustParsePitch(settings.Standard(), "E4"), note.MustParsePitch(settings.Standard(), "G4")}
	e := event.MustNew(event.MustChordContent(chord.MustNew(ns...)), event.MustWrittenDuration(duration.MustNewWritten(duration.Whole, 0)), event.Marks{}).MustWithNoteLengths(duration.MustNew(1, 1), duration.MustNew(1, 4), duration.MustNew(1, 2))
	s, _ := timelineScore(timelineTrack(e))
	got, err := hn.AnalyzeTimeline(s, system.Traditional())
	require.NoError(t, err)
	rows := got.Segments()
	require.Len(t, rows, 3)
	for i, count := range []int{3, 2, 1} {
		assert.Len(t, rows[i].State.Sounds, count)
	}
	assert.False(t, rows[2].State.Chord.IsValid())
	assert.Equal(t, hn.ReasonTooFewNotes, rows[2].State.Reason)
	s, _ = timelineScore(timelineTrack(timelineEvent("C4", duration.Whole, event.Marks{})), timelineTrack(timelineEvent("C4", duration.Whole, event.Marks{})))
	got, err = hn.AnalyzeTimeline(s, system.Traditional())
	require.NoError(t, err)
	rows = got.Segments()
	require.Len(t, rows, 1)
	assert.True(t, rows[0].State.Chord.IsValid())
	assert.Len(t, rows[0].State.Sounds, 2)
}

func TestAnalyzeTimelineMusicXMLIntegration(t *testing.T) {
	t.Parallel()
	xml := `<?xml version="1.0"?><score-partwise version="4.0"><part-list><score-part id="P1"><part-name>Piano</part-name></score-part></part-list><part id="P1"><measure number="1"><attributes><divisions>4</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes><note><pitch><step>C</step><octave>4</octave></pitch><duration>16</duration><type>whole</type></note><note><chord/><pitch><step>E</step><octave>4</octave></pitch><duration>16</duration><type>whole</type></note><note><chord/><pitch><step>G</step><octave>4</octave></pitch><duration>16</duration><type>whole</type></note></measure></part></score-partwise>`
	imported, err := musicxml.ImportXML(strings.NewReader(xml))
	require.NoError(t, err)
	direct, _ := timelineScore(timelineTrack(timelineEvent("C4", duration.Whole, event.Marks{})), timelineTrack(timelineEvent("E4", duration.Whole, event.Marks{})), timelineTrack(timelineEvent("G4", duration.Whole, event.Marks{})))
	importedScore, _ := timelineScore(imported.Tracks()...)
	a, err := hn.AnalyzeTimeline(importedScore, system.Traditional())
	require.NoError(t, err)
	b, err := hn.AnalyzeTimeline(direct, system.Traditional())
	require.NoError(t, err)
	aa, bb := a.Segments(), b.Segments()
	require.Len(t, aa, len(bb))
	for i := range aa {
		assert.True(t, aa[i].Time.Start.Equal(bb[i].Time.Start))
		assert.True(t, aa[i].Time.End.Equal(bb[i].Time.End))
		assert.True(t, aa[i].State.Chord.Equal(bb[i].State.Chord))
		require.Len(t, aa[i].State.Sounds, len(bb[i].State.Sounds))
		for j := range aa[i].State.Sounds {
			assert.True(t, aa[i].State.Sounds[j].Sound.Note.Equal(bb[i].State.Sounds[j].Sound.Note))
			assert.Equal(t, 1, aa[i].State.Sounds[j].Sound.Parts[0].Place.Bar)
		}
	}
}

func TestAnalyzeTimelineSelectionAndEmpty(t *testing.T) {
	t.Parallel()
	s, sel := timelineScore(timelineTrack(timelineEvent("C4", duration.Whole, event.Marks{})), timelineTrack(timelineEvent("E4", duration.Whole, event.Marks{})), timelineTrack(timelineEvent("G4", duration.Whole, event.Marks{})), timelineTrack())
	for _, selection := range [][]score.Selection{nil, {}, {{Part: sel[0].Part}, {Part: sel[1].Part}, {Part: sel[2].Part}}, {sel[2], sel[1], sel[0]}} {
		got, err := hn.AnalyzeTimeline(s, system.Traditional(), selection...)
		require.NoError(t, err)
		rows := got.Segments()
		require.Len(t, rows, 1)
		assert.Equal(t, 1, rows[0].State.Chord.Value())
		assert.Len(t, rows[0].State.Sounds, 3)
	}
	silent, err := hn.AnalyzeTimeline(s, system.Traditional(), sel[3])
	require.NoError(t, err)
	rows := silent.Segments()
	require.Len(t, rows, 1)
	assert.Empty(t, rows[0].State.Sounds)
	assert.False(t, rows[0].State.Chord.IsValid())
	assert.Equal(t, hn.ReasonTooFewNotes, rows[0].State.Reason)
	assert.Empty(t, silent.Changes())
	assert.True(t, timelinePosition(1, 1).Equal(silent.End()))
	zero := score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(120))))
	empty, err := hn.AnalyzeTimeline(zero, system.Traditional())
	require.NoError(t, err)
	assert.True(t, empty.IsValid())
	assert.True(t, duration.Origin().Equal(empty.End()))
	assert.Empty(t, empty.Segments())
	assert.Empty(t, empty.Changes())
	var unset hn.Timeline
	assert.False(t, unset.IsValid())
	assert.Empty(t, unset.Segments())
	assert.Empty(t, unset.Changes())
}

func TestAnalyzeTimelineTieAndRepeatedAttacks(t *testing.T) {
	t.Parallel()
	for _, tied := range []bool{false, true} {
		t.Run(map[bool]string{false: "repeated attacks", true: "one tied sound"}[tied], func(t *testing.T) {
			t.Parallel()
			marks := event.Marks{}
			if tied {
				marks.Ties = []int{0}
			}
			s, selection := timelineScore(timelineTrack(timelineEvent("C4", duration.Half, marks), timelineEvent("C4", duration.Half, event.Marks{})), timelineTrack(timelineEvent("E4", duration.Whole, event.Marks{})), timelineTrack(timelineEvent("G4", duration.Whole, event.Marks{})))
			got, err := hn.AnalyzeTimeline(s, system.Traditional())
			require.NoError(t, err)
			rows := got.Segments()
			if tied {
				require.Len(t, rows, 1)
				assert.Len(t, rows[0].State.Sounds[0].Sound.Parts, 2)
			} else {
				require.Len(t, rows, 2)
				assert.Zero(t, rows[0].State.Sounds[0].Sound.Parts[0].Place.Index)
				// Held E/G precede the new C attack in canonical Sounds order.
				for i, partIndex := range []int{1, 2, 0} {
					sound := rows[1].State.Sounds[i]
					assert.Equal(t, selection[partIndex].Part, sound.Part)
					assert.Equal(t, selection[partIndex].Voices[0], sound.Sound.Parts[0].Place.Voice)
					start, index := duration.Origin(), 0
					if partIndex == 0 {
						start, index = timelinePosition(1, 2), 1
					}
					assert.Equal(t, index, sound.Sound.Parts[0].Place.Index)
					assert.True(t, start.Equal(sound.Sound.Time.Start))
					assert.True(t, timelinePosition(1, 1).Equal(sound.Sound.Time.End))
				}
				for i, sound := range rows[0].State.Sounds {
					assert.Equal(t, selection[i].Part, sound.Part)
					assert.True(t, duration.Origin().Equal(sound.Sound.Time.Start))
					end := timelinePosition(1, 1)
					if i == 0 {
						end = timelinePosition(1, 2)
					}
					assert.True(t, end.Equal(sound.Sound.Time.End))
				}
			}
			assert.Empty(t, got.Changes())
		})
	}
}

func TestAnalyzeTimelineUnclassifiedBreaks(t *testing.T) {
	t.Parallel()
	for _, middle := range []string{"", "C4"} {
		t.Run("middle "+middle, func(t *testing.T) {
			t.Parallel()
			s, _ := timelineScore(timelineTrack(timelineEvent("C4", duration.Quarter, event.Marks{}), timelineEvent(middle, duration.Quarter, event.Marks{}), timelineEvent("C4", duration.Half, event.Marks{})), timelineTrack(timelineEvent("E4", duration.Quarter, event.Marks{}), timelineEvent("", duration.Quarter, event.Marks{}), timelineEvent("E4", duration.Half, event.Marks{})))
			got, err := hn.AnalyzeTimeline(s, system.Traditional())
			require.NoError(t, err)
			rows := got.Segments()
			require.Len(t, rows, 3)
			assert.True(t, rows[0].State.Chord.IsValid())
			assert.False(t, rows[1].State.Chord.IsValid())
			assert.Equal(t, hn.ReasonTooFewNotes, rows[1].State.Reason)
			assert.True(t, rows[2].State.Chord.IsValid())
			assert.Empty(t, got.Changes())
		})
	}
}

func TestAnalyzeTimelineOwnershipAndParallelRead(t *testing.T) {
	t.Parallel()
	s, sel := timelineTriad()
	got, err := hn.AnalyzeTimeline(s, system.Traditional(), sel...)
	require.NoError(t, err)
	sel[0].Voices[0] = track.VoiceID{}
	rows := got.Segments()
	rows[0].State.Sounds[0].Sound.Parts[0].Place.Index = 99
	rows[0].State.Sounds[0].Sound.Parts = nil
	rows[0].State.Reason = "changed"
	rows[0].Time = track.Span{}
	assert.Zero(t, rows[1].State.Sounds[0].Sound.Parts[0].Place.Index)
	fresh := got.Segments()
	assert.Empty(t, fresh[0].State.Reason)
	assert.Zero(t, fresh[0].State.Sounds[0].Sound.Parts[0].Place.Index)
	changes := got.Changes()
	changes[0].Before.Sounds[0].Sound.Parts[0].Place.Index = 99
	assert.Zero(t, changes[0].After.Sounds[0].Sound.Parts[0].Place.Index)
	assert.Zero(t, got.Changes()[0].Before.Sounds[0].Sound.Parts[0].Place.Index)
	copied := got
	var wg sync.WaitGroup
	results := make([][]hn.TimelineSegment, 8)
	for i := range results {
		wg.Go(func() { results[i] = copied.Segments() })
	}
	wg.Wait()
	for _, r := range results {
		require.Len(t, r, 3)
		assert.True(t, r[0].State.Chord.Equal(fresh[0].State.Chord))
	}
}

func TestAnalyzeTimelineErrors(t *testing.T) {
	t.Parallel()
	s, sel := timelineTriad()
	for _, tc := range []struct {
		name      string
		source    *score.Score
		sys       *system.System
		selection []score.Selection
		cause     error
	}{
		{"nil score", nil, system.Traditional(), nil, score.ErrUnset},
		{"nil system", s, nil, nil, hn.ErrUnset},
		{"unsupported", s, system.Positions19(), nil, hn.ErrUnsupportedSystem},
		{"duplicate selection", s, system.Traditional(), []score.Selection{sel[0], sel[0]}, nil},
		{"unknown part", s, system.Traditional(), []score.Selection{{}}, nil},
		{"unknown voice", s, system.Traditional(), []score.Selection{{Part: sel[0].Part, Voices: []track.VoiceID{{}}}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := hn.AnalyzeTimeline(tc.source, tc.sys, tc.selection...)
			require.Error(t, err)
			if tc.cause != nil {
				assert.ErrorIs(t, err, tc.cause)
			}
			assert.False(t, got.IsValid())
			assert.Empty(t, got.Segments())
			ctx, ok := errors.AsType[*hn.TimelineError](err)
			require.True(t, ok)
			require.NotNil(t, ctx)
			assert.Empty(t, ctx.Sounds)
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				hn.MustAnalyzeTimeline(tc.source, tc.sys, tc.selection...)
			}()
			panicErr, ok := recovered.(error)
			require.True(t, ok)
			assert.Equal(t, err.Error(), panicErr.Error())
		})
	}
	var noError *hn.TimelineError
	assert.Empty(t, noError.Error())
	assert.NoError(t, noError.Unwrap())
	noError = &hn.TimelineError{}
	assert.Empty(t, noError.Error())
	assert.NoError(t, noError.Unwrap())
}
