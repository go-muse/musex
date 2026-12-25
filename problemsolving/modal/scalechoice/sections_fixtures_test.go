package scalechoice_test

import (
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sectionPos(n, d int) duration.Position { return duration.MustNewPosition(n, d) }
func sectionRange(a, b, c, d int) scalechoice.Section {
	return scalechoice.Section{Start: sectionPos(a, b), End: sectionPos(c, d)}
}
func sectionTrack(n, d, bars int) *track.Track {
	return track.MustNew(instrument.MustNew(instrument.Piano()), measure.MustNew(meter.MustNew(n, d)).MustWithBarCount(bars))
}
func sectionEvent(ns []note.Note, n, d int, marks event.Marks) *event.Event {
	return event.MustNew(event.MustChordContent(chord.MustNew(ns...)), event.MustValueDuration(fraction.MustNew(n, d)), marks)
}
func sectionRest(n, d int) *event.Event {
	return event.MustNew(event.RestContent(), event.MustValueDuration(fraction.MustNew(n, d)), event.Marks{})
}
func sectionWrite(p *track.Track, bar int, es ...*event.Event) *track.Track {
	return p.MustSplice(p.MustVoices()[0], bar, 0, 0, es...)
}
func sectionScore(ps ...*track.Track) (*score.Score, []score.PartID) {
	s := score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.MustNew(60, 1))))
	ids := make([]score.PartID, len(ps))
	for i, p := range ps {
		s, ids[i] = s.MustAdd(p)
	}
	return s, ids
}
func sectionSequence(ns []note.Note) (*score.Score, score.PartID, track.VoiceID) {
	p := sectionTrack(4, 4, (len(ns)+3)/4)
	edits := make([]track.BarEdit, 0)
	v := p.MustVoices()[0]
	for i, n := range ns {
		if i%4 == 0 {
			edits = append(edits, track.BarEdit{Voice: v, Bar: i/4 + 1})
		}
		edits[len(edits)-1].Events = append(edits[len(edits)-1].Events, sectionEvent([]note.Note{n}, 1, 4, event.Marks{}))
	}
	p = p.MustEdit(track.Edit{Bars: edits})
	s, ids := sectionScore(p)
	return s, ids[0], v
}
func sectionError(t *testing.T, r scalechoice.SectionReport, err error, index int, causes ...error) {
	t.Helper()
	require.Error(t, err)
	var detail *scalechoice.SectionError
	require.ErrorAs(t, err, &detail)
	require.NotNil(t, detail)
	assert.Equal(t, index, detail.Index)
	require.NotNil(t, detail.Unwrap())
	for _, cause := range causes {
		assert.ErrorIs(t, err, cause)
	}
	assert.False(t, r.IsValid())
	assert.Empty(t, r.Rows())
	assert.Empty(t, r.Scope().Entries())
	assert.Equal(t, scalechoice.Options{}, r.Options())
}
func sectionSound(t *testing.T, got score.Sound, part score.PartID, v track.VoiceID, bar, index, slot int, a, b, c, d int, n note.Note) {
	t.Helper()
	assert.True(t, got.Part == part, "original participation")
	assert.True(t, got.Sound.Time.Start.Equal(sectionPos(a, b)))
	assert.True(t, got.Sound.Time.End.Equal(sectionPos(c, d)))
	require.NotEmpty(t, got.Sound.Parts)
	assert.True(t, got.Sound.Parts[0].Place.Voice == v)
	assert.Equal(t, bar, got.Sound.Parts[0].Place.Bar)
	assert.Equal(t, index, got.Sound.Parts[0].Place.Index)
	assert.Equal(t, slot, got.Sound.Parts[0].NoteIndex)
	assert.True(t, got.Sound.Note.Equal(n))
	assert.False(t, got.Sound.Note.IsBound())
}

// Compare musical values through the public projections; private snapshot
// identities are intentionally absent from this oracle.
func sectionAnalysisEqual(t *testing.T, want, got scalechoice.Analysis) {
	t.Helper()
	assert.Equal(t, want.IsValid(), got.IsValid())
	assert.False(t, got.IsPhrase())
	checkNotes(t, want.Notes(), got.Notes())
	assert.Equal(t, profileCodes(want.Scope()), profileCodes(got.Scope()))
	wo, goOpts := want.Options(), got.Options()
	assert.Equal(t, wo.Condition, goOpts.Condition)
	assert.Equal(t, wo.Comparison, goOpts.Comparison)
	assert.Equal(t, wo.Center.IsValid(), goOpts.Center.IsValid())
	if wo.Center.IsValid() && goOpts.Center.IsValid() {
		assert.True(t, wo.Center.Equal(goOpts.Center))
	}
	if wo.System == nil {
		assert.Nil(t, goOpts.System)
	} else {
		require.NotNil(t, goOpts.System)
		assert.True(t, wo.System.Equal(goOpts.System))
	}
	wg, gg := want.Groups(), got.Groups()
	require.Len(t, gg, len(wg))
	for i, w := range wg {
		assert.Equal(t, w.Tones, gg[i].Tones)
		assert.Equal(t, w.Missing, gg[i].Missing)
		wr, gr := w.Readings, gg[i].Readings
		require.Len(t, gr, len(wr))
		for j, r := range wr {
			assert.Equal(t, r.Entry().Code(), gr[j].Entry().Code())
			assert.Equal(t, r.Entry().Names(), gr[j].Entry().Names())
			assert.True(t, r.Entry().Template().Equal(gr[j].Entry().Template()))
			assert.True(t, r.Tonic().Equal(gr[j].Tonic()))
			assert.Equal(t, r.Degrees(), gr[j].Degrees())
			for _, n := range names("C C+1 D D-1 E F F+1 G G-1 A B B-1") {
				wd, we := r.DegreesOf(n)
				gd, ge := gr[j].DegreesOf(n)
				if we == nil {
					require.NoError(t, ge)
					assert.Equal(t, wd, gd)
				} else {
					assert.Error(t, ge)
				}
			}
		}
	}
	assert.Equal(t, want.Common(), got.Common())
	assert.Equal(t, want.Continuations(), got.Continuations())
	wp, we := want.AfterAdding(spelling.F(), spelling.B())
	gp, ge := got.AfterAdding(spelling.F(), spelling.B())
	require.NoError(t, we)
	require.NoError(t, ge)
	assert.Equal(t, wp, gp)
}
