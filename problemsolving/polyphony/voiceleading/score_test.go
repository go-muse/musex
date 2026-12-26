package voiceleading_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sourceTone(name string, base duration.Base, marks event.Marks) *event.Event {
	n := note.MustParsePitch(settings.Standard(), name)
	return event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(base, 0)), marks)
}

func sourceTrack(events ...*event.Event) *track.Track {
	grid := measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(2)
	p := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
	if len(events) > 0 {
		p = p.MustSplice(p.MustVoices()[0], 1, 0, 0, events...)
	}
	return p
}

func sourceScore(parts ...*track.Track) (*score.Score, []vl.ScoreVoice) {
	s := score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(120))))
	var voices []vl.ScoreVoice
	for _, p := range parts {
		var id score.PartID
		s, id = s.MustAdd(p)
		for _, v := range p.MustVoices() {
			voices = append(voices, vl.ScoreVoice{Part: id, Voice: v})
		}
	}
	return s, voices
}

func fifthsScore() (*score.Score, []vl.ScoreVoice) {
	return sourceScore(
		sourceTrack(sourceTone("C4", duration.Quarter, event.Marks{Ties: []int{0}}), sourceTone("C4", duration.Quarter, event.Marks{}), sourceTone("D4", duration.Half, event.Marks{})),
		sourceTrack(sourceTone("G4", duration.Half, event.Marks{}), sourceTone("A4", duration.Half, event.Marks{})),
	)
}

func TestScoreParallelSources(t *testing.T) {
	t.Parallel()
	s, vs := fifthsScore()
	opts := vl.Options{System: system.Traditional(), Order: vl.LowToHigh}
	a, err := vl.AnalyzeScore(s, vs, track.Exact, opts)
	require.NoError(t, err)
	lines := make([]*voice.Line, len(vs))
	for i, v := range vs {
		lines[i] = s.MustPart(v.Part).MustExtractLine(v.Voice, track.Exact).Line
	}
	plain := vl.MustAnalyze(lines, opts)
	require.True(t, plain.Equal(a))
	findings := a.MustFindParallels(vl.ParallelOptions{Perfect: vl.PerfectFifths})
	require.Len(t, findings, 1)
	tr := findings[0]
	assert.True(t, tr.From.Start.Equal(duration.Origin()))
	assert.True(t, tr.To.Start.Equal(pos(1, 2)))
	lower, upper := a.MustVerticalSources(tr.From)
	nextLower, nextUpper := a.MustVerticalSources(tr.To)
	for _, tc := range []struct {
		got        score.Sound
		slot       int
		name       string
		start, end duration.Position
		events     []int
	}{
		{lower, 0, "C4", duration.Origin(), pos(1, 2), []int{0, 1}},
		{upper, 1, "G4", duration.Origin(), pos(1, 2), []int{0}},
		{nextLower, 0, "D4", pos(1, 2), pos(1, 1), []int{2}},
		{nextUpper, 1, "A4", pos(1, 2), pos(1, 1), []int{1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.True(t, vs[tc.slot].Part == tc.got.Part)
			got := tc.got.Sound
			assert.True(t, got.Note.Equal(note.MustParsePitch(settings.Standard(), tc.name)))
			assert.True(t, got.Time.Start.Equal(tc.start) && got.Time.End.Equal(tc.end))
			require.Len(t, got.Parts, len(tc.events))
			for j, index := range tc.events {
				want := track.Occurrence{Place: track.Place{Voice: vs[tc.slot].Voice, Bar: 1, Index: index}, NoteIndex: 0}
				assert.True(t, want == got.Parts[j])
			}
		})
	}
	lower.Sound.Parts[0].Place.Index = 71
	vs[0] = vl.ScoreVoice{}
	m := a.MustMelody(0)
	move := m.MustMoves()[0]
	src, ok := m.MustSource(move.From)
	require.True(t, ok)
	assert.Equal(t, 0, src.Sound.Parts[0].Place.Index)
	src.Sound.Parts[1].Place.Index = 83
	moment := a.MustSonorities()[0]
	src, ok = a.MustSource(0, moment.Elements[0])
	require.True(t, ok)
	assert.Equal(t, 1, src.Sound.Parts[1].Place.Index)
	_, _, err = plain.Source(0, tr.From.First)
	assert.ErrorIs(t, err, vl.ErrNoScore)
	_, _, err = plain.MustMelody(0).Source(move.From)
	assert.ErrorIs(t, err, vl.ErrNoScore)
}

func TestScorePartVoiceAndElementIdentity(t *testing.T) {
	t.Parallel()
	c := sourceTone("C4", duration.Quarter, event.Marks{})
	p := sourceTrack(c, c)
	p, other := p.MustAddVoice()
	p = p.MustSplice(other, 1, 0, 0, sourceTone("C4", duration.Half, event.Marks{}))
	s, all := sourceScore(p, p)
	selected := []vl.ScoreVoice{all[3], all[0], all[2]}
	a := vl.MustAnalyzeScore(s, selected, track.Exact, vl.Options{System: system.Traditional()})
	vs := a.MustVerticals(pair)
	require.Len(t, vs, 2)
	held, repeated := a.MustVerticalSources(vs[1])
	assert.True(t, all[3].Part == held.Part)
	assert.True(t, other == held.Sound.Parts[0].Place.Voice)
	assert.True(t, held.Sound.Time.Start.Equal(duration.Origin()))
	assert.True(t, all[0].Part == repeated.Part)
	assert.Equal(t, 1, repeated.Sound.Parts[0].Place.Index)
	sameVoice, found := a.MustSource(2, vs[1].Second)
	require.True(t, found)
	assert.True(t, all[2].Part == sameVoice.Part)
	assert.True(t, repeated.Part != sameVoice.Part)
}

func TestScoreGapsRestsAndMelodyTail(t *testing.T) {
	t.Parallel()
	p := sourceTrack(sourceTone("D4", duration.Quarter, event.Marks{}))
	v := p.MustVoices()[0]
	p = p.MustSplice(v, 2, 0, 0, sourceTone("G4", duration.Quarter, event.Marks{}), event.MustNew(event.RestContent(), event.MustValueDuration(fraction.MustNew(1, 4)), event.Marks{}), sourceTone("D4", duration.Quarter, event.Marks{}))
	s, vs := sourceScore(p, sourceTrack(sourceTone("G4", duration.Half, event.Marks{})))
	a := vl.MustAnalyzeScore(s, vs, track.Exact, vl.Options{System: system.Traditional()})
	verticals := a.MustVerticals(pair)
	require.Len(t, verticals, 2)
	silence, upper := a.MustVerticalSources(verticals[1])
	assert.Zero(t, silence)
	assert.Len(t, upper.Sound.Parts, 1)
	m := a.MustMelody(0)
	one := vl.MustNewScoreMelody(s, vs[0], track.Exact, system.Traditional())
	require.True(t, m.Equal(one))
	elements := one.MustElements()
	require.Len(t, elements, 5)
	for _, index := range []int{1, 3} {
		x, ok, err := one.Source(elements[index])
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Zero(t, x)
	}
	moves := m.MustMoves()
	require.Len(t, moves, 2)
	for i, move := range moves {
		assert.True(t, move.ThroughRest)
		src, ok := m.MustSource(move.To)
		require.True(t, ok)
		assert.True(t, src.Sound.Parts[0].Place == (track.Place{Voice: v, Bar: 2, Index: i * 2}))
	}
}

func TestScoreSelectionAndExtractionErrors(t *testing.T) {
	t.Parallel()
	s, vs := fifthsScore()
	for _, tc := range []struct {
		name   string
		voices []vl.ScoreVoice
		want   error
	}{
		{"single", vs[:1], vl.ErrPartCount},
		{"duplicate", []vl.ScoreVoice{vs[0], vs[0]}, vl.ErrPart},
		{"part", []vl.ScoreVoice{vs[0], {}}, score.ErrPart},
		{"voice", []vl.ScoreVoice{vs[0], {Part: vs[1].Part, Voice: vs[0].Voice}}, track.ErrVoice},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := vl.AnalyzeScore(s, tc.voices, track.Exact, vl.Options{})
			assert.Nil(t, got)
			require.ErrorIs(t, err, tc.want)
			if len(tc.voices) == 2 {
				var part *vl.PartError
				require.ErrorAs(t, err, &part)
				assert.Equal(t, 1, part.Part)
			}
		})
	}
	_, err := vl.AnalyzeScore(nil, vs, track.Exact, vl.Options{})
	assert.ErrorIs(t, err, score.ErrUnset)
	_, err = vl.NewScoreMelody(s, vs[0], track.LineMode(99), nil)
	assert.ErrorIs(t, err, track.ErrInvalidArgument)
	n := note.MustParsePitch(settings.Standard(), "C4")
	ch := event.MustNew(event.MustChordContent(chord.MustNew(n, n)), event.MustValueDuration(fraction.MustNew(1, 4)), event.Marks{})
	s, vs = sourceScore(sourceTrack(sourceTone("E4", duration.Eighth, event.Marks{Grace: true}), sourceTone("G4", duration.Quarter, event.Marks{})), sourceTrack(ch))
	_, err = vl.NewScoreMelody(s, vs[0], track.Exact, nil)
	assert.ErrorIs(t, err, voice.ErrGrace)
	m := vl.MustNewScoreMelody(s, vs[0], track.PrincipalOnly, nil)
	src, found := m.MustSource(m.MustElements()[0])
	require.True(t, found)
	assert.Equal(t, 1, src.Sound.Parts[0].Place.Index)
	a, err := vl.AnalyzeScore(s, vs, track.PrincipalOnly, vl.Options{})
	assert.Nil(t, a)
	assert.ErrorIs(t, err, voice.ErrChord)
}

func TestScoreInvalidFindings(t *testing.T) {
	t.Parallel()
	s, vs := fifthsScore()
	a := vl.MustAnalyzeScore(s, vs, track.Exact, vl.Options{System: system.Traditional()})
	v := a.MustVerticals(pair)[0]
	_, _, err := a.Source(-1, v.First)
	assert.ErrorIs(t, err, vl.ErrPart)
	for _, index := range []int{-1, 1, 2} {
		elem := v.First
		elem.Index = index
		_, _, err = a.Source(0, elem)
		assert.ErrorIs(t, err, vl.ErrSourceMismatch)
	}
	v.End = pos(1, 4)
	x, y, err := a.VerticalSources(v)
	assert.ErrorIs(t, err, vl.ErrSourceMismatch)
	assert.Zero(t, x)
	assert.Zero(t, y)
	assert.Panics(t, func() { a.MustVerticalSources(v) })
	_, _, err = (*vl.Analysis)(nil).Source(0, vl.ElementAt{})
	assert.ErrorIs(t, err, vl.ErrUnset)
	_, _, err = (*vl.Melody)(nil).Source(v.First)
	assert.ErrorIs(t, err, vl.ErrUnset)
}

func TestScoreMusicXMLAndGo(t *testing.T) {
	t.Parallel()
	const input = `<score-partwise version="4.0">
 <part-list><score-part id="P1"><part-name>Bass</part-name></score-part><score-part id="P2"><part-name>Upper</part-name></score-part></part-list>
 <part id="P1"><measure number="1">
 <attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>
 <note><pitch><step>C</step><octave>4</octave></pitch><duration>1</duration><tie type="start"/><voice>1</voice><type>quarter</type></note>
 <note><pitch><step>C</step><octave>4</octave></pitch><duration>1</duration><tie type="stop"/><voice>1</voice><type>quarter</type></note>
 <note><pitch><step>D</step><octave>4</octave></pitch><duration>2</duration><voice>1</voice><type>half</type></note>
 </measure></part>
 <part id="P2"><measure number="1">
 <attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>
 <note><pitch><step>G</step><octave>4</octave></pitch><duration>2</duration><voice>1</voice><type>half</type></note>
 <note><pitch><step>A</step><octave>4</octave></pitch><duration>2</duration><voice>1</voice><type>half</type></note>
 </measure></part></score-partwise>`
	imported := musicxml.MustImportXML(strings.NewReader(input), musicxml.WithInitialTempo(tempo.MustNewQuarter(fraction.FromInt(120)))).Score
	var ids []vl.ScoreVoice
	for _, p := range imported.MustParts() {
		ids = append(ids, vl.ScoreVoice{Part: p, Voice: imported.MustPart(p).MustVoices()[0]})
	}
	native, voices := fifthsScore()
	analyze := func(s *score.Score, v []vl.ScoreVoice) []score.Sound {
		a := vl.MustAnalyzeScore(s, v, track.Exact, vl.Options{System: system.Traditional()})
		parallels := a.MustFindParallels(vl.ParallelOptions{Perfect: vl.PerfectFifths})
		require.Len(t, parallels, 1)
		x, y := a.MustVerticalSources(parallels[0].From)
		u, w := a.MustVerticalSources(parallels[0].To)
		return []score.Sound{x, y, u, w}
	}
	want := analyze(native, voices)
	for i, x := range analyze(imported, ids) {
		assert.True(t, ids[i%2].Part == x.Part)
		assert.True(t, x.Sound.Note.Equal(want[i].Sound.Note))
		assert.True(t, x.Sound.Time.Start.Equal(want[i].Sound.Time.Start) && x.Sound.Time.End.Equal(want[i].Sound.Time.End))
		require.Len(t, x.Sound.Parts, len(want[i].Sound.Parts))
		for j, occ := range x.Sound.Parts {
			expected := want[i].Sound.Parts[j]
			expected.Place.Voice = ids[i%2].Voice
			assert.True(t, expected == occ)
		}
	}
}

func TestScoreConcurrentSourceCopies(t *testing.T) {
	t.Parallel()
	s, vs := fifthsScore()
	a := vl.MustAnalyzeScore(s, vs, track.Exact, vl.Options{System: system.Traditional()})
	v := a.MustVerticals(pair)[0]
	m := a.MustMelody(0)
	for _, read := range []struct {
		name   string
		source func() score.Sound
	}{
		{"analysis", func() score.Sound { x, _ := a.MustSource(0, v.First); return x }},
		{"vertical", func() score.Sound { x, _ := a.MustVerticalSources(v); return x }},
		{"melody", func() score.Sound { x, _ := m.MustSource(v.First); return x }},
	} {
		t.Run(read.name, func(t *testing.T) {
			t.Parallel()
			got := read.source()
			got.Sound.Parts[0] = track.Occurrence{}
			fresh := read.source()
			assert.True(t, fresh.Sound.Parts[0].Place.Voice == vs[0].Voice)
		})
	}
}

func TestScoreValueTiesAcrossBars(t *testing.T) {
	t.Parallel()
	p := sourceTrack()
	v := p.MustVoices()[0]
	content := event.MustNoteContent(note.MustParsePitch(settings.Standard(), "C4"))
	whole := event.MustValueDuration(fraction.FromInt(1))
	p = p.MustEdit(track.Edit{Bars: []track.BarEdit{
		{Voice: v, Bar: 1, Events: []*event.Event{event.MustNew(content, whole, event.Marks{Ties: []int{0}})}},
		{Voice: v, Bar: 2, Events: []*event.Event{event.MustNew(content, whole, event.Marks{})}},
	}})
	s, vs := sourceScore(p, sourceTrack(sourceTone("G4", duration.Quarter, event.Marks{})))
	a := vl.MustAnalyzeScore(s, vs, track.Exact, vl.Options{System: system.Traditional()})
	lower, _ := a.MustVerticalSources(a.MustVerticals(pair)[0])
	assert.True(t, lower.Sound.Time.End.Equal(pos(2, 1)))
	require.Len(t, lower.Sound.Parts, 2)
	for i, occ := range lower.Sound.Parts {
		assert.True(t, occ.Place == (track.Place{Voice: v, Bar: i + 1}))
	}
}

func TestScoreMissingSourceAndEmptyLine(t *testing.T) {
	t.Parallel()
	s, vs := sourceScore(sourceTrack(), sourceTrack())
	a := vl.MustAnalyzeScore(s, vs, track.Exact, vl.Options{})
	assert.Empty(t, a.MustVerticals(pair))
	_, _, err := a.Source(0, vl.ElementAt{})
	assert.ErrorIs(t, err, vl.ErrSourceMismatch)
	_, _, err = a.MustMelody(0).Source(vl.ElementAt{})
	assert.ErrorIs(t, err, vl.ErrSourceMismatch)
	_, _, err = a.VerticalSources(vl.Vertical{})
	assert.ErrorIs(t, err, vl.ErrPart)
	_, err = vl.NewScoreMelody(nil, vs[0], track.Exact, nil)
	assert.ErrorIs(t, err, score.ErrUnset)
	_, err = vl.AnalyzeScore(s, vs, track.Exact, vl.Options{Order: vl.Order(255)})
	assert.ErrorIs(t, err, vl.ErrOption)
	_, err = vl.NewScoreMelody(s, vs[0], track.Exact, &system.System{})
	assert.ErrorIs(t, err, vl.ErrUnset)
}
