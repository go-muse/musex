package musicxml_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This file reads import results through the public API of track, event,
// note and measure and turns them into plain values for comparison.

// importText parses the text and imports the document (О-1).
func importText(t *testing.T, text string, opts ...musicxml.Option) (*musicxml.Result, error) {
	t.Helper()
	return musicxml.Import(decodeText(t, text), opts...)
}

// mustImportText imports the text and requires a successful result with a
// report.
func mustImportText(t *testing.T, text string, opts ...musicxml.Option) *musicxml.Result {
	t.Helper()
	res, err := importText(t, text, opts...)
	require.NoError(t, err)
	requireResult(t, res)
	return res
}

// requireResult checks the invariants of a successful result: a report;
// a score exactly when there is a common tempo map, with the map as its
// clock and a key per part whose track equals the track of the part
// (П-27в7, architecture 4.2).
func requireResult(t *testing.T, res *musicxml.Result) {
	t.Helper()
	require.NotNil(t, res)
	require.NotNil(t, res.Report, "a successful import has a report")
	if res.TempoMap.IsSet() {
		require.NotNil(t, res.Score, "a result with a common tempo map has a score")
		clock, err := res.Score.Map()
		require.NoError(t, err)
		assert.True(t, clock.Equal(res.TempoMap), "the clock of the score is the common tempo map")
		ids, err := res.Score.Parts()
		require.NoError(t, err)
		require.Len(t, ids, len(res.Parts), "a key of the score per part of the result")
		for i, id := range ids {
			track, err := res.Score.Part(id)
			require.NoError(t, err)
			assert.True(t, track.Equal(res.Parts[i].Track), "key %d of the score is part %d", i, i)
		}
	} else {
		assert.Nil(t, res.Score, "no score without a common tempo map")
	}
	for i, p := range res.Parts {
		require.NotNil(t, p.Track, "part %d has a track", i)
		require.True(t, p.Track.IsSet(), "part %d has a set track", i)
	}
}

// onlyPart requires a result with exactly one part and returns it.
func onlyPart(t *testing.T, res *musicxml.Result) musicxml.Part {
	t.Helper()
	require.Len(t, res.Parts, 1)
	return res.Parts[0]
}

// requireRefusal checks that an import refused with exactly the kind and
// returns the refusal for checks of its place, setting and cause.
func requireRefusal(t *testing.T, res *musicxml.Result, err, kind error) *musicxml.Error {
	t.Helper()

	assert.Nil(t, res, "a refused import returns no result")
	require.Error(t, err)
	assert.IsType(t, (*musicxml.Error)(nil), err, "the refusal is a *musicxml.Error itself")
	refusal, ok := errors.AsType[*musicxml.Error](err)
	require.True(t, ok, "the refusal must be a *musicxml.Error")
	require.NotNil(t, refusal, "the refusal must not be a typed nil")
	require.True(t, refusal.Kind == kind, "kind: want %v, got %v (%v)", kind, refusal.Kind, err)
	assert.ErrorIs(t, err, kind)
	assert.NotErrorIs(t, err, musicxml.ErrNotImplemented, "Е-1 no longer occurs")
	for _, other := range refusalKinds() {
		if other.err != kind && other.err != musicxml.ErrNotImplemented {
			assert.NotErrorIs(t, err, other.err, "the refusal must not be %s", other.name)
		}
	}
	if kind != musicxml.ErrInvalidSetting {
		assert.Equal(t, musicxml.Setting(0), refusal.Setting, "only Е-12 names a setting")
	}
	return refusal
}

// ev is an event of a voice: its start from the beginning of the part, its
// content and its form of duration.
//
// What is "rest", a note such as "C4", "B(+1)3" or "C4{50}" (letter,
// alteration when not natural, written ASPN octave, correction in cents when
// not zero), or the notes of a chord joined by spaces. Dur is "w:" and the
// written duration, "v:" and the exact value, or "m:" and the number of
// measures.
//
// Marks lists the marks of the event: "grace", "ties=" and the indexes of
// the tied notes, "fermata", "arpeggio", separated by spaces; "" for none.
type ev struct {
	Start string
	What  string
	Dur   string
	Marks string
}

func at(start, what, dur string) ev { return ev{Start: start, What: what, Dur: dur} }

// atm is an event with marks.
func atm(start, what, dur, marks string) ev {
	return ev{Start: start, What: what, Dur: dur, Marks: marks}
}

// noteText is the text of a note in ev.What.
func noteText(n note.Note) string {
	s := n.Letter().String()
	if a := n.Alteration(); !a.IsNatural() {
		s += "(" + a.String() + ")"
	}
	if aspn, err := n.WrittenASPN(); err == nil {
		s += strconv.Itoa(aspn)
	} else {
		s += "?"
	}
	if c := n.Cents().String(); c != "0" {
		s += "{" + c + "}"
	}
	return s
}

// eventView turns an entry of a track into an ev.
func eventView(t *testing.T, e track.Entry) ev {
	t.Helper()
	require.NotNil(t, e.Event)

	content := e.Event.MustContent()
	var what string
	switch content.Kind() {
	case event.KindNote:
		what = noteText(content.MustNote())
	case event.KindChord:
		notes := content.MustNotes()
		texts := make([]string, 0, len(notes))
		for _, n := range notes {
			texts = append(texts, noteText(n))
		}
		what = strings.Join(texts, " ")
	case event.KindRest:
		what = "rest"
	default:
		what = "unset"
	}
	m := e.Event.MustMarks()
	var marks []string
	if m.Grace {
		marks = append(marks, "grace")
		assert.True(t, e.Time.Start.Equal(e.Time.End), "a grace note has length 0")
	}
	if len(m.Ties) > 0 {
		ties := make([]string, 0, len(m.Ties))
		for _, i := range m.Ties {
			ties = append(ties, strconv.Itoa(i))
		}
		marks = append(marks, "ties="+strings.Join(ties, ","))
	}
	if m.Fermata {
		marks = append(marks, "fermata")
	}
	if m.Arpeggio {
		marks = append(marks, "arpeggio")
	}

	d := e.Event.MustDuration()
	var dur string
	switch d.Kind() {
	case event.DurationWritten:
		dur = "w:" + d.MustWritten().String()
	case event.DurationValue:
		dur = "v:" + d.MustValue().String()
	case event.DurationMeasures:
		dur = "m:" + strconv.Itoa(d.MustMeasureCount())
	default:
		dur = "unset"
	}
	return ev{Start: e.Time.Start.String(), What: what, Dur: dur, Marks: strings.Join(marks, " ")}
}

// soundsOf returns the sounds of the part as "note start-end", such as
// "C4 0/1-3/2": tied notes are one sound.
func soundsOf(t *testing.T, p musicxml.Part) []string {
	t.Helper()
	sounds := p.Track.MustSounds()
	out := make([]string, 0, len(sounds))
	for _, s := range sounds {
		out = append(out, noteText(s.Note)+" "+s.Time.Start.String()+"-"+s.Time.End.String())
	}
	return out
}

// fermataBars returns the bars after which the part has a fermata at the
// barline.
func fermataBars(t *testing.T, p musicxml.Part) []int {
	t.Helper()
	bars := p.Track.MustFermataBars()
	if len(bars) == 0 {
		return nil
	}
	return bars
}

// bars returns the bars of the part: from 0 or 1 to the last bar.
func bars(t *testing.T, p musicxml.Part) []int {
	t.Helper()
	grid := p.Track.MustGrid()
	n, finite := grid.MustBarCount()
	require.True(t, finite, "the grid of a part is finite")
	var out []int
	for bar := grid.MustFirstBar(); bar <= n; bar++ {
		out = append(out, bar)
	}
	return out
}

// voiceEvents returns the events of the voice with the index, bar by bar.
func voiceEvents(t *testing.T, p musicxml.Part, index int) []ev {
	t.Helper()
	voices := p.Track.MustVoices()
	require.Greater(t, len(voices), index, "the part has voice %d", index)
	var out []ev
	for _, bar := range bars(t, p) {
		for _, e := range p.Track.MustEntries(voices[index], bar) {
			out = append(out, eventView(t, e))
		}
	}
	return out
}

// barEvents returns the events of the voice with the index in one bar.
func barEvents(t *testing.T, p musicxml.Part, index, bar int) []ev {
	t.Helper()
	voices := p.Track.MustVoices()
	require.Greater(t, len(voices), index)
	var out []ev
	for _, e := range p.Track.MustEntries(voices[index], bar) {
		out = append(out, eventView(t, e))
	}
	return out
}

// allEvents returns the events of every voice of the part.
func allEvents(t *testing.T, p musicxml.Part) [][]ev {
	t.Helper()
	voices := p.Track.MustVoices()
	out := make([][]ev, len(voices))
	for i := range voices {
		out[i] = voiceEvents(t, p, i)
	}
	return out
}

// sources returns the voice sources of the part without their keys and
// checks that the keys are the voices of the track in order (architecture
// 4.5).
func sources(t *testing.T, p musicxml.Part) []musicxml.VoiceSource {
	t.Helper()
	voices := p.Track.MustVoices()
	require.Len(t, p.Voices, len(voices), "one voice source per voice of the track")
	out := make([]musicxml.VoiceSource, len(p.Voices))
	for i, v := range p.Voices {
		assert.True(t, v.Voice == voices[i], "voice source %d has the key of voice %d", i, i)
		got, ok := p.Voice(voices[i])
		assert.True(t, ok)
		assert.Equal(t, v, got)
		v.Voice = track.VoiceID{}
		out[i] = v
	}
	return out
}

func fromFile(value string) musicxml.VoiceSource {
	return musicxml.VoiceSource{Kind: musicxml.VoiceFromFile, Value: value}
}

func layer(n int) musicxml.VoiceSource {
	return musicxml.VoiceSource{Kind: musicxml.VoiceUnlabeled, Layer: n}
}

func unmatched() musicxml.VoiceSource {
	return musicxml.VoiceSource{Kind: musicxml.VoiceUnmatched}
}

// gridText returns the canonical text of the grid of the part.
func gridText(p musicxml.Part) string { return p.Track.MustGrid().String() }

// assertNoteSources checks that every note of the part uses the instrument
// of the part as its source of settings (П-8).
func assertNoteSources(t *testing.T, p musicxml.Part) {
	t.Helper()
	inst := p.Track.MustInstrument()
	voices := p.Track.MustVoices()
	for _, v := range voices {
		for _, bar := range bars(t, p) {
			for _, e := range p.Track.MustEntries(v, bar) {
				content := e.Event.MustContent()
				if content.Kind() == event.KindRest {
					continue
				}
				for _, n := range content.MustNotes() {
					assert.True(t, n.Source() == settings.Source(inst),
						"note %s in bar %d uses the instrument of the part", noteText(n), bar)
				}
			}
		}
	}
}

// partView is a part as plain values: everything except the identity of
// the instrument and the keys of the voices.
type partView struct {
	File       musicxml.FilePart
	PitchMode  musicxml.PitchMode
	Voices     []musicxml.VoiceSource
	Measures   []musicxml.MeasureSource
	Grid       string
	Events     [][]ev
	Instrument string
}

// resultView is a result as plain values: the canonical text of the
// common tempo map, whether there is a score, the parts and the report.
type resultView struct {
	TempoMap string
	HasScore bool
	Parts    []partView
	Report   []musicxml.Entry
}

func viewOf(t *testing.T, res *musicxml.Result) resultView {
	t.Helper()
	requireResult(t, res)
	view := resultView{TempoMap: res.TempoMap.String(), HasScore: res.Score != nil, Report: entriesOf(res.Report)}
	for _, p := range res.Parts {
		view.Parts = append(view.Parts, partView{
			File:       p.File,
			PitchMode:  p.PitchMode,
			Voices:     sources(t, p),
			Measures:   p.Measures,
			Grid:       gridText(p),
			Events:     allEvents(t, p),
			Instrument: p.Track.MustInstrument().Name(),
		})
	}
	return view
}

// entriesOf returns the entries of the report without their comments, which
// are free text (architecture 4.6), and with empty components as nil.
func entriesOf(r *musicxml.Report) []musicxml.Entry {
	entries := r.Entries()
	out := make([]musicxml.Entry, 0, len(entries))
	for _, e := range entries {
		e.Comment = ""
		if len(e.Components) == 0 {
			e.Components = nil
		}
		out = append(out, e)
	}
	return out
}

// assertEntries compares the entries of the report with the expected ones.
func assertEntries(t *testing.T, want []musicxml.Entry, r *musicxml.Report) {
	t.Helper()
	if want == nil {
		want = []musicxml.Entry{}
	}
	assert.Equal(t, want, entriesOf(r))
	assert.Equal(t, len(want), r.Len())
}

// element is the element of the text "parent/name".
func element(text string) musicxml.Element {
	parent, name, ok := strings.Cut(text, "/")
	if !ok {
		panic("element text without a slash: " + text)
	}
	return musicxml.Element{Parent: parent, Name: name}
}

func attr(name string) musicxml.Component  { return musicxml.Component{Name: name, Attribute: true} }
func child(name string) musicxml.Component { return musicxml.Component{Name: name} }

// loss is an entry about an element that is not imported whole or, with
// components, about its untransferred parts.
func loss(el string, place musicxml.Place, reason musicxml.Reason, components ...musicxml.Component) musicxml.Entry {
	if len(components) == 0 {
		components = nil
	}
	return musicxml.Entry{
		Kind:       musicxml.EntryLoss,
		Element:    element(el),
		Components: components,
		Reason:     reason,
		Count:      1,
		Place:      place,
	}
}

// conv is a conversion entry.
func conv(el string, c musicxml.Conversion, place musicxml.Place) musicxml.Entry {
	return musicxml.Entry{
		Kind:       musicxml.EntryConversion,
		Element:    element(el),
		Conversion: c,
		Count:      1,
		Place:      place,
	}
}

// counted sets the number of occurrences of a summary entry.
func counted(e musicxml.Entry, count int) musicxml.Entry {
	e.Count = count
	return e
}

// pos is the position of a text "n/d" or "n".
func pos(text string) duration.Position {
	num, den, ok := strings.Cut(text, "/")
	if !ok {
		den = "1"
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		panic(err)
	}
	d, err := strconv.Atoi(den)
	if err != nil {
		panic(err)
	}
	return duration.MustNewPosition(n, d)
}

func headerPlace() musicxml.Place { return musicxml.Place{Level: musicxml.LevelHeader} }

func partPlace(id string, ordinal int) musicxml.Place {
	return musicxml.Place{Level: musicxml.LevelPart, PartID: id, PartOrdinal: ordinal}
}

// barPlace is a place of the measure level in part P1 with ordinal 1: the
// ordinal and number of the measure of the file, the bar of the track and
// the offset in the bar, without voice and staff.
func barPlace(measureOrdinal int, number string, bar int, offset string) musicxml.Place {
	return musicxml.Place{
		Level:          musicxml.LevelMeasure,
		PartID:         "P1",
		PartOrdinal:    1,
		MeasureOrdinal: measureOrdinal,
		MeasureNumber:  number,
		Bar:            bar,
		Offset:         pos(offset),
	}
}

// m1 is the place in measure "1", the first measure and bar 1 of part P1.
func m1(offset string) musicxml.Place { return barPlace(1, "1", 1, offset) }

// refusalPlace is the place of a refusal of the traversal: the bar of the
// track is not known (architecture 4.6, КР-MX-18).
func refusalPlace(measureOrdinal int, number, offset string) musicxml.Place {
	return barPlace(measureOrdinal, number, -1, offset)
}

func voiced(p musicxml.Place, voice string) musicxml.Place {
	p.Voice = voice
	p.HasVoice = true
	return p
}

func onStaff(p musicxml.Place, staff int) musicxml.Place {
	p.Staff = staff
	return p
}

func inPart(p musicxml.Place, id string, ordinal int) musicxml.Place {
	p.PartID = id
	p.PartOrdinal = ordinal
	return p
}

// v1 is the place in measure "1" with voice "1".
func v1(offset string) musicxml.Place { return voiced(m1(offset), "1") }
