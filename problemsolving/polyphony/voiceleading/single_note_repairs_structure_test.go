package voiceleading_test

import (
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pitch"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScoreNoteRepairsEveryTransitionSource(t *testing.T) {
	t.Parallel()
	// All four source addresses are legal; target disappearance is independent
	// of whether a candidate passes the other selected checks.
	for _, v := range []int{0, 1} {
		for _, index := range []int{0, 1} {
			r := repairBase(t, "E4")
			r.Edit = vl.ScoreNoteAddress{Part: r.Options.Voices[v].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: r.Options.Voices[v].Voice, Bar: 1, Index: index}}}
			got, err := vl.FindScoreNoteRepairs(r)
			require.NoError(t, err)
			assertRepairTrials(t, r, got)
			assert.Equal(t, v, got.Candidates[0].Trial.Diff.Change.Voice)
		}
	}
}

func TestScoreNoteRepairsPickupAddress(t *testing.T) {
	t.Parallel()
	var parts []*track.Track
	for _, names := range [][2]string{{"C4", "D4"}, {"G4", "A4"}} {
		grid := measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1).MustWithPickup(duration.MustNew(1, 4))
		p := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
		v := p.MustVoices()[0]
		p = p.MustEdit(track.Edit{Bars: []track.BarEdit{{Voice: v, Bar: 0, Events: []*event.Event{sourceTone(names[0], duration.Quarter, event.Marks{})}}, {Voice: v, Bar: 1, Events: []*event.Event{sourceTone(names[1], duration.Quarter, event.Marks{})}}}})
		parts = append(parts, p)
	}
	b, v := sourceScore(parts...)
	o := findingOptions(v)
	r := vl.ScoreNoteRepairRequest{Score: b, Options: o, Target: findingPlace(vl.FindingFifths, 0, 1, 0, 1, vl.OverlapNone), Edit: vl.ScoreNoteAddress{Part: v[1].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: v[1].Voice, Bar: 0}}}, Candidates: []pitch.Pitch{writtenPitch(t, "F4")}}
	got, err := vl.FindScoreNoteRepairs(r)
	require.NoError(t, err)
	assertRepairTrials(t, r, got)
	assert.Len(t, got.Solutions, 1)
	assert.Zero(t, got.Editable.Sound.Parts[0].Place.Bar)
}

func TestScoreNoteRepairsTieAtomicityAndSources(t *testing.T) {
	t.Parallel()
	b, _, voices := findingTieScores("")
	first := &testSource{current: settings.Standard()}
	last := &testSource{current: settings.Standard()}
	p := b.MustPart(voices[0].Part)
	var bars []track.BarEdit
	for i, src := range []*testSource{first, last} {
		n, err := note.FromPitch(writtenPitch(t, "C4"), cents.MustFromInt(13), src)
		require.NoError(t, err)
		marks := event.Marks{}
		if i == 0 {
			marks.Ties = []int{0}
		}
		e := event.MustNew(event.MustNoteContent(n), event.MustValueDuration(fraction.MustNew(1, 4)), marks)
		bars = append(bars, track.BarEdit{Voice: voices[0].Voice, Bar: i + 1, Events: []*event.Event{e}})
	}
	p = p.MustEdit(track.Edit{Bars: bars})
	b = b.MustReplace(voices[0].Part, p)
	o := findingOptions(voices)
	target := vl.MustCompareScoreFindings(b, b, o).Retained[0].Before.Place
	for _, bar := range []int{1, 2} {
		r := vl.ScoreNoteRepairRequest{Score: b, Options: o, Target: target, Edit: vl.ScoreNoteAddress{Part: voices[0].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: voices[0].Voice, Bar: bar}}}, Candidates: []pitch.Pitch{writtenPitch(t, "E4"), writtenPitch(t, "F4")}}
		got, err := vl.FindScoreNoteRepairs(r)
		require.NoError(t, err)
		require.Len(t, got.Editable.Sound.Parts, 2)
		assert.Equal(t, []int{0, 1}, repairIndices(got.Solutions))
		assert.Equal(t, []int{4, 5}, []int{int(got.Solutions[0].Shift), int(got.Solutions[1].Shift)})
		assertRepairTrials(t, r, got)
		for _, trial := range got.Solutions {
			after := repairAfter(t, r, got.Editable, trial.Pitch)
			for i, src := range []*testSource{first, last} {
				old := b.MustPart(voices[0].Part).MustEntries(voices[0].Voice, i+1)[0].Event
				e := after.MustPart(voices[0].Part).MustEntries(voices[0].Voice, i+1)[0].Event
				n := e.MustContent().MustNote()
				assert.True(t, n.MustPitch().Equal(trial.Pitch))
				assert.True(t, n.Cents().Equal(cents.MustFromInt(13)))
				assert.True(t, settings.SameSource(src, n.Source()))
				assert.Equal(t, old.MustMarks(), e.MustMarks())
				assert.Equal(t, old.Kind(), e.Kind())
				assert.True(t, old.MustDuration().Equal(e.MustDuration()))
			}
			// A following attack and the whole upper part remain pinned.
			assert.True(t, b.MustPart(voices[0].Part).MustEntries(voices[0].Voice, 3)[0].Event.Equal(after.MustPart(voices[0].Part).MustEntries(voices[0].Voice, 3)[0].Event))
			for bar := 1; bar <= 3; bar++ {
				assert.True(t, b.MustPart(voices[1].Part).MustEntries(voices[1].Voice, bar)[0].Event.Equal(after.MustPart(voices[1].Part).MustEntries(voices[1].Voice, bar)[0].Event))
			}
		}
	}
	// A broken Source on a later, value-equal link cannot be hidden by copying
	// the representative note from the first link.
	last.reset(nil)
	r := vl.ScoreNoteRepairRequest{Score: b, Options: o, Target: target, Edit: vl.ScoreNoteAddress{Part: voices[0].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: voices[0].Voice, Bar: 1}}}, Candidates: []pitch.Pitch{writtenPitch(t, "E4")}}
	require.Error(t, assertRepairError(t, r, note.ErrUnsetSettings, 0, vl.RepairCandidateTrial))
}

func TestScoreNoteRepairsGraceFermataAndPinnedChord(t *testing.T) {
	t.Parallel()
	grace := sourceTone("E4", duration.Eighth, event.Marks{Grace: true, Fermata: true})
	low := sourceTrack(grace, sourceTone("C4", duration.Quarter, event.Marks{}), sourceTone("D4", duration.Quarter, event.Marks{Fermata: true}))
	upper := sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{}), sourceTone("A4", duration.Quarter, event.Marks{}))
	ns := []note.Note{noteOf(t, "C5", nil), noteOf(t, "E5", nil)}
	ch := event.MustNew(event.MustChordContent(chord.MustNew(ns...)), event.MustWrittenDuration(duration.MustNewWritten(duration.Half, 0)), event.Marks{Fermata: true}).MustWithNoteLengths(duration.MustNew(1, 8), duration.MustNew(3, 8))
	b, v := sourceScore(low, upper, sourceTrack(ch))
	o := findingOptions(v[:2])
	o.Mode = track.PrincipalOnly
	r := vl.ScoreNoteRepairRequest{Score: b, Options: o, Target: findingPlace(vl.FindingFifths, 0, 1, 0, 1, vl.OverlapNone), Edit: vl.ScoreNoteAddress{Part: v[0].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: v[0].Voice, Bar: 1, Index: 2}}}, Candidates: []pitch.Pitch{writtenPitch(t, "E4")}}
	got, err := vl.FindScoreNoteRepairs(r)
	require.NoError(t, err)
	assertRepairTrials(t, r, got)
	after := repairAfter(t, r, got.Editable, r.Candidates[0])
	assert.True(t, grace.Equal(after.MustPart(v[0].Part).MustEntries(v[0].Voice, 1)[0].Event))
	assert.True(t, ch.Equal(after.MustPart(v[2].Part).MustEntries(v[2].Voice, 1)[0].Event))
	assert.True(t, after.MustPart(v[0].Part).MustEntries(v[0].Voice, 1)[2].Event.MustMarks().Fermata)
	assert.True(t, b.MustMap().Equal(after.MustMap()))
	r.Edit.Occurrence.Place.Index = 0
	require.Error(t, assertRepairError(t, r, vl.ErrRepairAddress, -1, 0))
	r.Options.Mode = track.Exact
	require.Error(t, assertRepairError(t, r, voice.ErrGrace, -1, 0))
}

func TestScoreNoteRepairsAllPairsHeldAndSharedTracks(t *testing.T) {
	t.Parallel()
	for _, shared := range []bool{false, true} {
		var b *score.Score
		var v []vl.ScoreVoice
		if shared {
			p := sourceTrack(sourceTone("C4", duration.Quarter, event.Marks{}), sourceTone("D4", duration.Quarter, event.Marks{}))
			b, v = sourceScore(p, p)
		} else {
			b, _, v = findingScores([][]string{{"C3", "D3"}, {"G3", "A3"}, {"D4", "E4"}}, -1, 0, "")
			// The unrelated third voice has its own finer grid. Pair (0,1)
			// must retain exactly its 0 -> 1/4 target key.
			b = replaceOperationEvent(b, v[2], 0, sourceTone("D4", duration.Eighth, event.Marks{}))
		}
		o := findingOptions(v)
		if shared {
			o.Unisons = true
		}
		kind := vl.FindingFifths
		if shared {
			kind = vl.FindingOctaves
		}
		r := vl.ScoreNoteRepairRequest{Score: b, Options: o, Target: findingPlace(kind, 0, 1, 0, 1, vl.OverlapNone), Edit: vl.ScoreNoteAddress{Part: v[0].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: v[0].Voice, Bar: 1, Index: 1}}}, Candidates: []pitch.Pitch{writtenPitch(t, "E4"), writtenPitch(t, "B3")}}
		got, err := vl.FindScoreNoteRepairs(r)
		require.NoError(t, err)
		assertRepairTrials(t, r, got)
		for _, row := range got.Candidates {
			after := repairAfter(t, r, got.Editable, row.Pitch)
			for _, other := range v[1:] {
				old := b.MustPart(other.Part).MustEntries(other.Voice, 1)
				fresh := after.MustPart(other.Part).MustEntries(other.Voice, 1)
				require.Len(t, fresh, len(old))
				for i := range old {
					assert.True(t, old[i].Event.Equal(fresh[i].Event))
				}
			}
		}
	}
	// One long lower sound is held on both transition sides. The selected
	// upper attack moves below it; editing that held sound remains one edit.
	b, v := sourceScore(sourceTrack(sourceTone("G4", duration.Half, event.Marks{})), sourceTrack(sourceTone("A4", duration.Quarter, event.Marks{}), sourceTone("F4", duration.Quarter, event.Marks{})))
	o := findingOptions(v)
	r := vl.ScoreNoteRepairRequest{Score: b, Options: o, Target: findingPlace(vl.FindingOverlap, 0, 1, 0, 1, vl.UpperBelowPreviousLower), Edit: vl.ScoreNoteAddress{Part: v[0].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: v[0].Voice, Bar: 1}}}, Candidates: []pitch.Pitch{writtenPitch(t, "E4")}}
	got, err := vl.FindScoreNoteRepairs(r)
	require.NoError(t, err)
	assertRepairTrials(t, r, got)
	require.Len(t, got.Solutions, 1)
}

func TestScoreNoteRepairsTieTailBeyondTarget(t *testing.T) {
	t.Parallel()
	b, _, v := findingTieScores("")
	// The second part ends before the tied lower sound. Its crossing target
	// covers only the first quarter, while Editable must retain both links.
	p := b.MustPart(v[1].Part).MustEdit(track.Edit{Bars: []track.BarEdit{{Voice: v[1].Voice, Bar: 1, Events: []*event.Event{sourceTone("B3", duration.Quarter, event.Marks{})}}, {Voice: v[1].Voice, Bar: 2}, {Voice: v[1].Voice, Bar: 3}}})
	b = b.MustReplace(v[1].Part, p)
	o := findingOptions(v)
	o.Checks = []vl.ScoreFindingKind{vl.FindingCrossing}
	r := vl.ScoreNoteRepairRequest{Score: b, Options: o, Target: findingPlace(vl.FindingCrossing, 0, 1, 0, 1, vl.OverlapNone), Edit: vl.ScoreNoteAddress{Part: v[0].Part, Occurrence: track.Occurrence{Place: track.Place{Voice: v[0].Voice, Bar: 2}}}, Candidates: []pitch.Pitch{writtenPitch(t, "A3")}}
	got, err := vl.FindScoreNoteRepairs(r)
	require.NoError(t, err)
	assertRepairTrials(t, r, got)
	require.Len(t, got.Solutions, 1)
	assertPosition(t, pos(1, 2), got.Editable.Sound.Time.End)
	require.Len(t, got.Editable.Sound.Parts, 2)
	assertPosition(t, pos(1, 2), got.Solutions[0].Diff.Change.After.Sound.Time.End)
}
