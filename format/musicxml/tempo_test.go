package musicxml_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This file checks the tempo and the score of task 36.4 (business-spec
// 36.4: П-27…П-27в9, КП-11в1…КП-11в29, ТР-7в, ТР-13в…ТР-15в, НФ-5) through
// the public API. Expected maps are built independently with tempomap and
// compared with Equal, which compares the designations by record.

// tq is the tempo ♩ = n.
func tq(n int) tempo.Tempo { return quarterTempo(n) }

// tw is the tempo of a written base with dots and num/den beats per minute.
func tw(base duration.Base, dots, num, den int) tempo.Tempo {
	return tempo.MustNew(duration.MustNewWritten(base, dots), fraction.MustNew(num, den))
}

// change is a new main tempo at a position "n/d" from the common start.
type change struct {
	at    string
	value tempo.Tempo
}

func chg(at string, value tempo.Tempo) change { return change{at: at, value: value} }

// tempoMap is the expected positional map: the initial tempo at 0, then a
// new main tempo per change.
func tempoMap(initial tempo.Tempo, changes ...change) tempomap.Map {
	m := tempomap.MustNew(initial)
	for _, c := range changes {
		m = m.MustWithChange(tempomap.MustNewMain(tempomap.MustAt(pos(c.at)), c.value))
	}
	return m
}

func secs(num, den int) tempo.Seconds { return tempo.MustNewSeconds(num, den) }

// noteTime is the expected start and end in seconds of the sound of a part
// (its index in Result.Parts) that starts at a position "n/d" from the
// common start. An unset value is not checked.
type noteTime struct {
	part  int
	start string
	from  tempo.Seconds
	to    tempo.Seconds
}

func startsAt(part int, start string, n, d int) noteTime {
	return noteTime{part: part, start: start, from: secs(n, d)}
}

func endsAt(part int, start string, n, d int) noteTime {
	return noteTime{part: part, start: start, to: secs(n, d)}
}

func lasts(part int, start string, fromN, fromD, toN, toD int) noteTime {
	return noteTime{part: part, start: start, from: secs(fromN, fromD), to: secs(toN, toD)}
}

// assertNoteTimes checks the seconds of the sounds of the score: a map of
// main tempos only gives exact values.
func assertNoteTimes(t *testing.T, res *musicxml.Result, want []noteTime) {
	t.Helper()
	if len(want) == 0 {
		return
	}
	require.NotNil(t, res.Score, "the seconds of the notes come from the score")
	ids, err := res.Score.Parts()
	require.NoError(t, err)
	timed, err := res.Score.SoundSeconds(3, rounding.HalfEven)
	require.NoError(t, err)
	for _, w := range want {
		require.Less(t, w.part, len(ids))
		found := 0
		for _, ts := range timed {
			if ts.Sound.Part != ids[w.part] || !ts.Sound.Sound.Time.Start.Equal(pos(w.start)) {
				continue
			}
			found++
			assertExactSeconds(t, w.from, ts.Start, "start of the sound of part %d at %s", w.part, w.start)
			assertExactSeconds(t, w.to, ts.End, "end of the sound of part %d at %s", w.part, w.start)
		}
		assert.Equal(t, 1, found, "one sound of part %d at %s", w.part, w.start)
	}
}

func assertExactSeconds(t *testing.T, want tempo.Seconds, got tempomap.SecondsResult, msg string, args ...any) {
	t.Helper()
	if !want.IsSet() {
		return
	}
	approximate, err := got.Approximate()
	require.NoError(t, err)
	assert.Falsef(t, approximate, msg, args...)
	value, err := got.Value()
	require.NoError(t, err)
	assert.Truef(t, want.Equal(value), "%s: want %v, got %v", append([]any{want, value}, args...)...)
}

// assertTempoMap checks the common tempo map and the presence of the score.
func assertTempoMap(t *testing.T, want tempomap.Map, res *musicxml.Result) {
	t.Helper()
	assert.Truef(t, want.Equal(res.TempoMap), "tempo map: want %v, got %v", want, res.TempoMap)
	if want.IsSet() {
		assert.NotNil(t, res.Score, "a score with the map (П-27в7)")
	} else {
		assert.Nil(t, res.Score, "no score without the map (П-27в7)")
	}
}

// tempoCase imports a document and checks the map, the score, the seconds
// of the notes and the report, or a refusal. The zero map means no map and
// no score; nil entries mean an empty report.
type tempoCase struct {
	name     string
	xd       xdoc
	timewise bool
	opts     []musicxml.Option
	tmap     tempomap.Map
	times    []noteTime
	entries  []musicxml.Entry
	refusal  error
	place    *musicxml.Place
	extra    func(t *testing.T, res *musicxml.Result)
}

func runTempoCases(t *testing.T, cases []tempoCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := tc.xd.partwise()
			if tc.timewise {
				text = tc.xd.timewise()
			}
			res, err := importText(t, text, tc.opts...)
			if tc.refusal != nil {
				refusal := requireRefusal(t, res, err, tc.refusal)
				if tc.place != nil {
					assert.Equal(t, *tc.place, refusal.Place)
				}
				return
			}
			require.NoError(t, err)
			requireResult(t, res)
			assertTempoMap(t, tc.tmap, res)
			assertNoteTimes(t, res, tc.times)
			assertEntries(t, tc.entries, res.Report)
			if tc.extra != nil {
				tc.extra(t, res)
			}
		})
	}
}

const (
	metronomeElement = "direction-type/metronome"
	measureSound     = "measure/sound"
	directionSound   = "direction/sound"
)

// p2 is a place in part P2 with ordinal 2.
func p2(p musicxml.Place) musicxml.Place { return inPart(p, "P2", 2) }

// m2p is the place in measure "2", bar 2 of part P1.
func m2p(offset string) musicxml.Place { return barPlace(2, "2", 2, offset) }

// TestTempoControlExamples checks КП-11в1…КП-11в29 of business-spec 36.4,
// a subtest per example and per case (ТР-7в, ТР-13в, ТР-14в, ТР-15в). КП-11
// is in TestControlExamples.
func TestTempoControlExamples(t *testing.T) {
	t.Parallel()

	other := musicxml.ReasonOtherTempoSamePosition
	moved := musicxml.ConversionTempoMovedToStart
	dottedQuarter := func(n int) tempo.Tempo { return tw(duration.Quarter, 1, n, 1) }

	runTempoCases(t, []tempoCase{
		{
			name: "КП-11в1 without Н-г: the same part, no map, no score",
			xd:   kp11v1(),
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, [][]ev{{
					at("0/1", "C4", "w:4"), at("1/4", "D4", "w:4"), at("1/2", "E4", "w:4"), at("3/4", "F4", "w:4"),
				}}, allEvents(t, onlyPart(t, res)))
			},
		},
		{
			name:  "КП-11в1 with Н-г ♩ = 90",
			xd:    kp11v1(),
			opts:  []musicxml.Option{musicxml.WithInitialTempo(tq(90))},
			tmap:  tempoMap(tq(90)),
			times: []noteTime{startsAt(0, "1/4", 2, 3)},
		},
		{
			name:  "КП-11в2 the tempo of the document takes precedence over Н-г",
			xd:    kp11(),
			opts:  []musicxml.Option{musicxml.WithInitialTempo(tq(90))},
			tmap:  tempoMap(tq(120)),
			times: []noteTime{startsAt(0, "1/4", 1, 2)},
		},
		{
			name:  "КП-11в3 a dotted metronome designates the tempo of the sound",
			xd:    kp11v3(),
			tmap:  tempoMap(dottedQuarter(60)),
			times: []noteTime{endsAt(0, "0", 8, 3)},
		},
		{
			name:    "КП-11в4 a range per-minute is lost without a reason",
			xd:      kp11v4(),
			tmap:    tempoMap(tq(69)),
			times:   []noteTime{endsAt(0, "0", 80, 23)},
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		},
		{
			name:    "КП-11в5 an approximate metronome without Н-г",
			xd:      kp11v5(),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		},
		{
			name:    "КП-11в5 an approximate metronome with Н-г ♩ = 108",
			xd:      kp11v5(),
			opts:    []musicxml.Option{musicxml.WithInitialTempo(tq(108))},
			tmap:    tempoMap(tq(108)),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		},
		{
			name:  "КП-11в6 a metronome without sound",
			xd:    kp11v6(),
			tmap:  tempoMap(tq(90)),
			times: []noteTime{endsAt(0, "0", 8, 3)},
		},
		{
			name:    "КП-11в7 the sound tempo differs from the metronome",
			xd:      kp11v7(),
			tmap:    tempoMap(tq(100)),
			times:   []noteTime{endsAt(0, "0", 12, 5)},
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), other)},
		},
		{
			name:  "КП-11в8 a metronome, then a sound of the same speed",
			xd:    kp11v8(false),
			tmap:  tempoMap(dottedQuarter(80)),
			times: []noteTime{endsAt(0, "0", 2, 1)},
		},
		{
			name:  "КП-11в8 a sound, then a metronome of the same speed",
			xd:    kp11v8(true),
			tmap:  tempoMap(dottedQuarter(80)),
			times: []noteTime{endsAt(0, "0", 2, 1)},
		},
		{
			name:  "КП-11в9 a change at the start of measure 2",
			xd:    kp11v9(),
			tmap:  tempoMap(tq(120), chg("1", tq(60))),
			times: []noteTime{lasts(0, "1", 2, 1, 6, 1)},
		},
		{
			name:  "КП-11в10 case 1: the offset of the direction without sound yes does not shift the sound",
			xd:    kp11v10(1),
			tmap:  tempoMap(tq(120), chg("1/2", tq(60))),
			times: []noteTime{lasts(0, "1/2", 1, 1, 3, 1)},
		},
		{
			name:  "КП-11в10 case 2: the offset of the direction with sound yes shifts the sound",
			xd:    kp11v10(2),
			tmap:  tempoMap(tq(120), chg("1/4", tq(60))),
			times: []noteTime{lasts(0, "1/2", 3, 2, 7, 2)},
		},
		{
			name:  "КП-11в10 case 3: the offset inside the sound shifts it",
			xd:    kp11v10(3),
			tmap:  tempoMap(tq(120), chg("1/4", tq(60))),
			times: []noteTime{lasts(0, "1/2", 3, 2, 7, 2)},
		},
		{
			name:  "КП-11в11 a metronome without sound is at the position of its sign",
			xd:    kp11v11(),
			tmap:  tempoMap(tq(120), chg("1/4", tq(60))),
			times: []noteTime{startsAt(0, "1/2", 3, 2)},
		},
		{
			name:    "КП-11в12 a position before the common start is 0",
			xd:      kp11v12(),
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{conv(directionSound, moved, m1("0"))},
		},
		{
			name:    "КП-11в13 case 1: a sound with tempo 0",
			xd:      kp11v13(1),
			entries: []musicxml.Entry{loss(measureSound, m1("0"), musicxml.ReasonZeroTempo, attr("tempo"))},
		},
		{
			name:    "КП-11в13 case 2: a sound with tempo 0 beside a metronome",
			xd:      kp11v13(2),
			tmap:    tempoMap(tq(90)),
			entries: []musicxml.Entry{loss(directionSound, m1("0"), musicxml.ReasonZeroTempo, attr("tempo"))},
		},
		{
			name:    "КП-11в14 two parts: the first by traversal acts",
			xd:      kp11v14(),
			tmap:    tempoMap(tq(120), chg("1", tq(80))),
			times:   []noteTime{lasts(0, "1", 2, 1, 5, 1), lasts(1, "1", 2, 1, 5, 1)},
			entries: []musicxml.Entry{loss(measureSound, p2(m2p("0")), other, attr("tempo"))},
			extra: func(t *testing.T, res *musicxml.Result) {
				require.Len(t, res.Parts, 2)
				assert.Equal(t, "P1", res.Parts[0].File.ID)
				assert.Equal(t, "P2", res.Parts[1].File.ID)
			},
		},
		{
			name:     "КП-11в15 КП-11в14 as score-timewise",
			xd:       kp11v14(),
			timewise: true,
			tmap:     tempoMap(tq(120), chg("1", tq(80))),
			times:    []noteTime{lasts(0, "1", 2, 1, 5, 1), lasts(1, "1", 2, 1, 5, 1)},
			entries:  []musicxml.Entry{loss(measureSound, p2(m2p("0")), other, attr("tempo"))},
		},
		{
			name:  "КП-11в16 the tempo only in the second part",
			xd:    kp11v16(),
			tmap:  tempoMap(tq(100)),
			times: []noteTime{endsAt(0, "0", 12, 5), endsAt(1, "0", 12, 5)},
		},
		{
			name:    "КП-11в17 one speed in two records: the first metronome designates",
			xd:      kp11v17(),
			tmap:    tempoMap(dottedQuarter(80)),
			entries: []musicxml.Entry{loss(metronomeElement, p2(m1("0")), other)},
		},
		{
			name:    "КП-11в18 the tempo only after the start, without Н-г",
			xd:      kp11v18(),
			entries: []musicxml.Entry{loss(measureSound, m2p("0"), musicxml.ReasonNoInitialTempo, attr("tempo"))},
		},
		{
			name:  "КП-11в18 the tempo only after the start, with Н-г ♩ = 120",
			xd:    kp11v18(),
			opts:  []musicxml.Option{musicxml.WithInitialTempo(tq(120))},
			tmap:  tempoMap(tq(120), chg("1", tq(60))),
			times: []noteTime{startsAt(0, "1", 2, 1)},
		},
		{
			name:    "КП-11в19 case 1: the dynamics of a transferred sound are a loss of parts",
			xd:      kp11v19(1),
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{loss(measureSound, m1("0"), 0, attr("dynamics"))},
		},
		{
			name:    "КП-11в19 case 2: sound retains its source and loses dynamics",
			xd:      kp11v19(2),
			entries: []musicxml.Entry{loss(measureSound, m1("0"), 0, attr("dynamics"))},
		},
		{
			name:  "КП-11в20 a decimal tempo",
			xd:    kp11v20(),
			tmap:  tempoMap(tempo.MustNewQuarter(fraction.MustNew(185, 2))),
			times: []noteTime{endsAt(0, "0", 96, 37)},
		},
		{
			name:    "КП-11в21 a metronome of equal durations is not yet imported",
			xd:      kp11v21(),
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{loss(metronomeElement, m2p("0"), musicxml.ReasonNotYetImported)},
		},
		{
			name:    "КП-11в22 words beside a sound",
			xd:      kp11v22(),
			tmap:    tempoMap(tq(132)),
			times:   []noteTime{endsAt(0, "0", 20, 11)},
			entries: []musicxml.Entry{loss("direction-type/words", m1("0"), 0)},
		},
		{
			name:    "КП-11в23 case 1: a negative tempo",
			xd:      kp11v23(1),
			refusal: musicxml.ErrInconsistent,
			place:   placeOf(refusalPlace(1, "1", "0")),
		},
		{
			name:    "КП-11в23 case 2: a shifting offset before the divisions",
			xd:      kp11v23(2),
			refusal: musicxml.ErrInconsistent,
			place:   placeOf(refusalPlace(1, "1", "0")),
		},
		{
			name:  "КП-11в24 a change at the end of the part",
			xd:    kp11v24(),
			tmap:  tempoMap(tq(120), chg("1", tq(60))),
			times: []noteTime{endsAt(0, "0", 2, 1)},
		},
		{
			name:    "КП-11в25 case 1: moved to the start, another designation of the same speed",
			xd:      kp11v25(1),
			tmap:    tempoMap(tq(120)),
			times:   []noteTime{lasts(0, "1/4", 1, 2, 2, 1)},
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), other)},
		},
		{
			name:    "КП-11в25 case 2: moved to the start, the same designation",
			xd:      kp11v25(2),
			tmap:    tempoMap(tq(120)),
			times:   []noteTime{lasts(0, "1/4", 1, 2, 2, 1)},
			entries: []musicxml.Entry{conv(metronomeElement, moved, m1("0"))},
		},
		{
			name:    "КП-11в26 case 1: a metronome with per-minute 0",
			xd:      kp11v26(1),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), musicxml.ReasonZeroTempo)},
		},
		{
			name:    "КП-11в26 case 2: a metronome only after the start",
			xd:      kp11v26(2),
			entries: []musicxml.Entry{loss(metronomeElement, m2p("0"), musicxml.ReasonNoInitialTempo)},
		},
		{
			name:    "КП-11в27 case 1: a metronome with beat-unit-tied is lost without a reason",
			xd:      kp11v27(1),
			tmap:    tempoMap(tq(100)),
			times:   []noteTime{endsAt(0, "0", 12, 5)},
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		},
		{
			name:    "КП-11в27 case 2: a metronome-note is not yet imported",
			xd:      kp11v27(2),
			tmap:    tempoMap(tq(100)),
			times:   []noteTime{endsAt(0, "0", 12, 5)},
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), musicxml.ReasonNotYetImported)},
		},
		{
			name:    "КП-11в28 time-only is a loss of parts",
			xd:      kp11v28(),
			tmap:    tempoMap(tq(120)),
			times:   []noteTime{endsAt(0, "0", 2, 1)},
			entries: []musicxml.Entry{loss(measureSound, m1("0"), 0, attr("time-only"))},
		},
		{
			name:  "КП-11в29 the metronome of another part designates the tempo moved to the start",
			xd:    kp11v29(),
			tmap:  tempoMap(tw(duration.Eighth, 0, 200, 1)),
			times: []noteTime{endsAt(0, "0", 12, 5), endsAt(1, "0", 12, 5)},
			entries: []musicxml.Entry{
				conv(metronomeElement, moved, p2(m1("0"))),
				loss(directionSound, p2(m1("0")), other, attr("tempo")),
			},
		},
	})
}

// TestTempoScore checks the score: its clock is the tempo map, it has a
// key per part in the order of the result, the tracks of the keys equal
// the tracks of the parts, and the parts do not depend on the tempo
// (П-27в7, architecture 4.2).
func TestTempoScore(t *testing.T) {
	t.Parallel()

	for _, nd := range []namedDocument{{"КП-11", kp11()}, {"КП-11в14", kp11v14()}, {"КП-11в29", kp11v29()}} {
		t.Run(nd.name+" score of all parts", func(t *testing.T) {
			t.Parallel()
			res := mustImportText(t, nd.doc.partwise())
			require.True(t, res.TempoMap.IsSet())
			require.NotNil(t, res.Score)
			clock, err := res.Score.Map()
			require.NoError(t, err)
			assert.True(t, clock.Equal(res.TempoMap), "the clock of the score is the tempo map")
			ids, err := res.Score.Parts()
			require.NoError(t, err)
			require.Len(t, ids, len(res.Parts))
			for i, id := range ids {
				track, err := res.Score.Part(id)
				require.NoError(t, err)
				assert.True(t, track.Equal(res.Parts[i].Track), "the key %d is the part %s", i, res.Parts[i].File.ID)
			}
		})
	}

	t.Run("without a map: no score", func(t *testing.T) {
		t.Parallel()
		res := mustImportText(t, kp11v1().partwise())
		assert.False(t, res.TempoMap.IsSet())
		assert.True(t, res.TempoMap.Equal(tempomap.Map{}), "the zero map")
		assert.Nil(t, res.Score)
	})

	t.Run("the parts do not depend on the tempo", func(t *testing.T) {
		t.Parallel()
		rule := newCountingRule()
		withTempo := mustImportText(t, kp11().partwise(), musicxml.WithInstruments(rule.rule()))
		without := mustImportText(t, kp11v1().partwise(), musicxml.WithInstruments(rule.rule()))
		withSetting := mustImportText(t, kp11v1().partwise(), musicxml.WithInstruments(rule.rule()),
			musicxml.WithInitialTempo(tq(90)))
		require.Len(t, withTempo.Parts, 1)
		require.Len(t, without.Parts, 1)
		require.Len(t, withSetting.Parts, 1)
		assert.True(t, withTempo.Parts[0].Equal(without.Parts[0]), "КП-11 and КП-11в1 have equal parts")
		assert.True(t, withSetting.Parts[0].Equal(without.Parts[0]), "Н-г does not change the parts")
	})

	t.Run("the score does not share the tracks of the parts", func(t *testing.T) {
		t.Parallel()
		res := mustImportText(t, kp11().partwise())
		ids, err := res.Score.Parts()
		require.NoError(t, err)
		require.Len(t, ids, 1)
		extracted, err := res.Score.Part(ids[0])
		require.NoError(t, err)
		assert.NotSame(t, res.Parts[0].Track, extracted, "the score owns its content")
	})
}

// TestTempoTimewise checks that score-timewise gives the same map, score
// and report as score-partwise, also with a shift and several parts
// (ТР-7в, П-27в4).
func TestTempoTimewise(t *testing.T) {
	t.Parallel()

	for _, nd := range []namedDocument{
		{"КП-11в14", kp11v14()}, {"КП-11в10 case 2 in two parts", kp11v10TwoParts()},
		{"КП-11в29", kp11v29()}, {"bars of different length", docTempoBars()},
	} {
		t.Run(nd.name, func(t *testing.T) {
			t.Parallel()
			rule := newCountingRule()
			partwise := mustImportText(t, nd.doc.partwise(), musicxml.WithInstruments(rule.rule()))
			timewise := mustImportText(t, nd.doc.timewise(), musicxml.WithInstruments(rule.rule()))
			require.True(t, partwise.TempoMap.IsSet())
			assert.True(t, partwise.TempoMap.Equal(timewise.TempoMap))
			assert.True(t, partwise.Score.Equal(timewise.Score))
			require.NotNil(t, partwise.Notation)
			require.NotNil(t, timewise.Notation)
			assert.False(t, partwise.Notation.Equal(timewise.Notation), "source roots remain distinct")
			assert.False(t, partwise.Equal(timewise), "Result.Equal includes source-root identity")
			assert.Equal(t, viewOf(t, partwise), viewOf(t, timewise))
		})
	}

	runTempoCases(t, []tempoCase{{
		name:     "КП-11в10 case 2 in two parts as score-timewise",
		xd:       kp11v10TwoParts(),
		timewise: true,
		tmap:     tempoMap(tq(120), chg("1/4", tq(60))),
		times:    []noteTime{lasts(0, "1/2", 3, 2, 7, 2), lasts(1, "1/2", 3, 2, 7, 2)},
	}})
}

// metronomeDoc is a document with one direction with the metronome at the
// start and no sound.
func metronomeDoc(m string) xdoc { return onePart(bar1(direction(m), c4w())) }

// TestMetronomeAndNumbers checks the exact and inexact metronomes, the
// numeric per-minute and the tempo of a sound (glossary 1.2, П-27в1,
// П-27в2, П-27в8; architecture 5.2).
func TestMetronomeAndNumbers(t *testing.T) {
	t.Parallel()

	var cases []tempoCase

	units := []struct {
		value string
		base  duration.Base
	}{
		{"maxima", duration.Maxima}, {"long", duration.Longa}, {"breve", duration.Breve},
		{"whole", duration.Whole}, {"half", duration.Half}, {"quarter", duration.Quarter},
		{"eighth", duration.Eighth}, {"16th", duration.Sixteenth}, {"32nd", duration.ThirtySecond},
		{"64th", duration.SixtyFourth}, {"128th", duration.HundredTwentyEighth},
		{"256th", duration.TwoHundredFiftySixth}, {"512th", duration.FiveHundredTwelfth},
		{"1024th", duration.ThousandTwentyFourth},
	}
	for _, u := range units {
		cases = append(cases, tempoCase{
			name: "beat-unit " + u.value,
			xd:   metronomeDoc(metro(u.value, 0, "60")),
			tmap: tempoMap(tw(u.base, 0, 60, 1)),
		})
	}
	for _, value := range []string{"2048th", "crotchet", "Quarter", ""} {
		cases = append(cases, tempoCase{
			name:    "beat-unit outside the 14 values " + `"` + value + `"`,
			xd:      metronomeDoc(metro(value, 0, "60")),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		})
	}
	for dots := range 4 {
		cases = append(cases, tempoCase{
			name: "quarter with beat-unit-dot " + string(rune('0'+dots)),
			xd:   metronomeDoc(metro("quarter", dots, "60")),
			tmap: tempoMap(tw(duration.Quarter, dots, 60, 1)),
		})
	}

	numeric := []struct {
		text     string
		num, den int
	}{
		{"60", 60, 1}, {"92.5", 185, 2}, {"060", 60, 1}, {"60.0", 60, 1},
		{"  60\n", 60, 1}, {"\t60&#13;", 60, 1}, {"0.5", 1, 2}, {"000.250", 1, 4},
	}
	for _, n := range numeric {
		cases = append(cases, tempoCase{
			name: "numeric per-minute " + `"` + n.text + `"`,
			xd:   metronomeDoc(metro("quarter", 0, n.text)),
			tmap: tempoMap(tw(duration.Quarter, 0, n.num, n.den)),
		})
	}
	for _, text := range []string{
		"c. 108", "132-144", "92,5", "+60", "-60", "1e2", "٦٠", "６０", ".5", "5.", "6 0", "", "60 bpm", "0x3C",
	} {
		cases = append(cases, tempoCase{
			name:    "non-numeric per-minute " + `"` + text + `"`,
			xd:      metronomeDoc(metro("quarter", 0, text)),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		})
	}
	for _, text := range []string{"0", "00", "0.0", " 0.000 "} {
		cases = append(cases, tempoCase{
			name:    "zero per-minute " + `"` + text + `"`,
			xd:      metronomeDoc(metro("quarter", 0, text)),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), musicxml.ReasonZeroTempo)},
		})
	}

	cases = append(cases,
		tempoCase{
			name:    "a second beat-unit with per-minute is not yet imported",
			xd:      metronomeDoc(metronome("", beatUnit("quarter"), beatUnit("half"), perMinute("60"))),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), musicxml.ReasonNotYetImported)},
		},
		tempoCase{
			name:    "a metronome-note is not yet imported",
			xd:      metronomeDoc(metronome("", metronomeNote("quarter"))),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), musicxml.ReasonNotYetImported)},
		},
		tempoCase{
			name: "beat-unit-tied is lost without a reason",
			xd: metronomeDoc(metronome("", beatUnit("quarter"),
				"<beat-unit-tied>"+beatUnit("eighth")+"</beat-unit-tied>", perMinute("60"))),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		},
		tempoCase{
			name:    "a metronome without per-minute and second beat-unit is lost without a reason",
			xd:      metronomeDoc(metronome("", beatUnit("quarter"))),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		},
		tempoCase{
			name:    "a transferred metronome with parentheses gives one loss of parts",
			xd:      metronomeDoc(metronome(` parentheses="yes"`, beatUnit("quarter"), perMinute("60"))),
			tmap:    tempoMap(tq(60)),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0, attr("parentheses"))},
		},
		tempoCase{
			name:  "sound tempo 92.5",
			xd:    onePart(bar1(tempoSound("92.5"), c4w())),
			tmap:  tempoMap(tempo.MustNewQuarter(fraction.MustNew(185, 2))),
			times: []noteTime{endsAt(0, "0", 96, 37)},
		},
		tempoCase{
			name: "sound tempo 0.1 by its shortest decimal text",
			xd:   onePart(bar1(tempoSound("0.1"), c4w())),
			tmap: tempoMap(tempo.MustNewQuarter(fraction.MustNew(1, 10))),
		},
		tempoCase{
			name:    "sound tempo -0 is a zero tempo",
			xd:      onePart(bar1(tempoSound("-0"), c4w())),
			entries: []musicxml.Entry{loss(measureSound, m1("0"), musicxml.ReasonZeroTempo, attr("tempo"))},
		},
		tempoCase{
			name:    "a sound in a direction without tempo is lost without a reason",
			xd:      onePart(bar1(direction(metro("quarter", 0, "60"), soundEl(` dynamics="80"`)), c4w())),
			tmap:    tempoMap(tq(60)),
			entries: []musicxml.Entry{loss(directionSound, m1("0"), 0, attr("dynamics"))},
		},
		tempoCase{
			name: "a transferred sound in a direction with other attributes gives one loss of parts",
			xd:   onePart(bar1(direction(wordsType("Lento"), soundEl(` tempo="50" dacapo="yes"`)), c4w())),
			tmap: tempoMap(tq(50)),
			entries: []musicxml.Entry{
				loss("direction-type/words", m1("0"), 0),
				loss(directionSound, m1("0"), 0, attr("dacapo")),
			},
		},
	)

	runTempoCases(t, cases)
}

// TestTempoKindsAndPositions checks the three kinds of indications and the
// position of an indication: the shift by offset, positions beyond the end
// of the measure and of the part, a change of divisions, a position before
// the common start, time-only (П-27в1, П-27в3).
func TestTempoKindsAndPositions(t *testing.T) {
	t.Parallel()

	moved := musicxml.ConversionTempoMovedToStart
	// secondHalf is a document: a sound 120; C4 half; the item; D4 half.
	secondHalf := func(item string) xdoc {
		return onePart(bar1(tempoSound("120"), c4("2", "half"), item, noteD("2", "half")))
	}

	runTempoCases(t, []tempoCase{
		{
			name: "kind 3: the first exact metronome of several direction-types gives the speed",
			xd: onePart(bar1(direction(metro("quarter", 0, "c. 100"), metro("quarter", 1, "40"),
				metro("quarter", 0, "60")), c4w())),
			tmap: tempoMap(tw(duration.Quarter, 1, 40, 1)),
			entries: []musicxml.Entry{
				loss(metronomeElement, m1("0"), 0),
				loss(metronomeElement, m1("0"), musicxml.ReasonOtherTempoSamePosition),
			},
		},
		{
			name:    "kind 3: an inexact metronome before an exact one",
			xd:      onePart(bar1(direction(metro("quarter", 0, "132-144"), metro("half", 0, "45")), c4w())),
			tmap:    tempoMap(tw(duration.Half, 0, 45, 1)),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), 0)},
		},
		{
			name:    "kind 3: a sound with tempo 0 does not make the direction kind 2",
			xd:      onePart(bar1(direction(metro("quarter", 0, "72"), tempoSound("0")), c4w())),
			tmap:    tempoMap(tq(72)),
			entries: []musicxml.Entry{loss(directionSound, m1("0"), musicxml.ReasonZeroTempo, attr("tempo"))},
		},
		{
			name: "kind 2: the offset inside the sound takes precedence over the offset of the direction with sound yes",
			xd: secondHalf(direction(metro("quarter", 0, "60"), offsetWithSound("-2", "yes"),
				tempoSound("60", offsetEl("-1")))),
			tmap: tempoMap(tq(120), chg("1/4", tq(60))),
		},
		{
			name: "kind 2: the offset of the direction with sound no does not shift",
			xd:   secondHalf(direction(metro("quarter", 0, "60"), offsetWithSound("-1", "no"), tempoSound("60"))),
			tmap: tempoMap(tq(120), chg("1/2", tq(60))),
		},
		{
			name: "kind 3: the offset of the direction with sound no shifts",
			xd:   secondHalf(direction(metro("quarter", 0, "60"), offsetWithSound("-1", "no"))),
			tmap: tempoMap(tq(120), chg("1/4", tq(60))),
		},
		{
			name: "kind 3: the offset of the direction with sound yes shifts",
			xd:   secondHalf(direction(metro("quarter", 0, "60"), offsetWithSound("-1", "yes"))),
			tmap: tempoMap(tq(120), chg("1/4", tq(60))),
		},
		{
			name: "kind 1: the offset inside the sound shifts",
			xd:   secondHalf(tempoSound("60", offsetWithSound("1", "no"))),
			tmap: tempoMap(tq(120), chg("3/4", tq(60))),
		},
		{
			name:  "a position beyond the end of its measure is not clamped",
			xd:    onePart(bar1(tempoSound("120"), c4w(), tempoSound("60", offsetEl("2"))), meas("2", noteD("4", "whole"))),
			tmap:  tempoMap(tq(120), chg("3/2", tq(60))),
			times: []noteTime{lasts(0, "1", 2, 1, 5, 1)},
		},
		{
			name:  "a position beyond the end of the part stays",
			xd:    onePart(bar1(tempoSound("120"), c4w(), direction(metro("quarter", 0, "60"), offsetEl("6")))),
			tmap:  tempoMap(tq(120), chg("5/2", tq(60))),
			times: []noteTime{endsAt(0, "0", 2, 1)},
		},
		{
			name: "a change of divisions in the measure: the shift by the divisions in force",
			xd: onePart(bar1(tempoSound("120"), c4("2", "half"), attributes(divisions("2")),
				tempoSound("60", offsetEl("2")), noteD("4", "half"))),
			tmap:  tempoMap(tq(120), chg("3/4", tq(60))),
			times: []noteTime{lasts(0, "1/2", 1, 1, 5, 2)},
		},
		{
			name: "decimal divisions and offset",
			xd: onePart(measureN("1", attributes(divisions("0.5"), timeSig("4", "4")), tempoSound("120"),
				c4("1", "half").String(), tempoSound("60", offsetEl("0.25")), noteD("1", "half").String())),
			tmap: tempoMap(tq(120), chg("5/8", tq(60))),
		},
		{
			name:    "kind 1 before the common start",
			xd:      onePart(bar1(tempoSound("120", offsetEl("-3")), c4w())),
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{conv(measureSound, moved, m1("0"))},
		},
		{
			name:    "kind 3 before the common start",
			xd:      onePart(bar1(direction(metro("quarter", 0, "120"), offsetEl("-1")), c4w())),
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{conv(metronomeElement, moved, m1("0"))},
		},
		{
			name: "a position before the start of the measure but after the common start is not clamped",
			xd: onePart(bar1(tempoSound("120"), c4w()),
				meas("2", direction(metro("quarter", 0, "60"), offsetEl("-2")), noteD("4", "whole"))),
			tmap:  tempoMap(tq(120), chg("1/2", tq(60))),
			times: []noteTime{lasts(0, "1", 3, 1, 7, 1)},
		},
		{
			name:    "time-only does not change the position",
			xd:      onePart(bar1(tempoSound("120"), c4w()), meas("2", soundEl(` tempo="60" time-only="1"`), noteD("4", "whole"))),
			tmap:    tempoMap(tq(120), chg("1", tq(60))),
			entries: []musicxml.Entry{loss(measureSound, m2p("0"), 0, attr("time-only"))},
		},
	})
}

// TestOneChangePerPosition checks that the indications of all parts give
// one change per position: different bar lengths, different speeds, one
// speed in different records, a change equal to the tempo in force
// (П-27в4, П-27в6).
func TestOneChangePerPosition(t *testing.T) {
	t.Parallel()

	other := musicxml.ReasonOtherTempoSamePosition
	runTempoCases(t, []tempoCase{
		{
			name: "parts with bars of different length: two changes",
			xd:   docTempoBars(),
			tmap: tempoMap(tq(120), chg("3/4", tq(60)), chg("1", tq(90))),
		},
		{
			name:    "different speeds at one position of one part: the first by document order",
			xd:      onePart(bar1(tempoSound("120"), tempoSound("60"), c4w())),
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{loss(measureSound, m1("0"), other, attr("tempo"))},
		},
		{
			name: "one speed in different records: the first exact metronome with that speed",
			xd: twoParts(
				[]xmeasure{bar1(direction(metro("quarter", 0, "100"), tempoSound("90")), c4w())},
				[]xmeasure{bar1(direction(metro("quarter", 1, "60"), tempoSound("90")), noteE("4", "whole"))}),
			tmap:    tempoMap(tw(duration.Quarter, 1, 60, 1)),
			entries: []musicxml.Entry{loss(metronomeElement, m1("0"), other)},
		},
		{
			name: "one speed in different records: equal records are transferred",
			xd: twoParts(
				[]xmeasure{bar1(direction(metro("eighth", 0, "180")), c4w())},
				[]xmeasure{bar1(direction(metro("eighth", 0, "180"), metro("quarter", 0, "90")), noteE("4", "whole"))}),
			tmap:    tempoMap(tw(duration.Eighth, 0, 180, 1)),
			entries: []musicxml.Entry{loss(metronomeElement, p2(m1("0")), other)},
		},
		{
			name: "no exact metronome with the speed: ♩ = N",
			xd: twoParts(
				[]xmeasure{bar1(direction(wordsType("Andante"), tempoSound("76")), c4w())},
				[]xmeasure{bar1(direction(metro("quarter", 0, "80"), tempoSound("76")), noteE("4", "whole"))}),
			tmap: tempoMap(tq(76)),
			entries: []musicxml.Entry{
				loss("direction-type/words", m1("0"), 0),
				loss(metronomeElement, p2(m1("0")), other),
			},
		},
		{
			name: "a change equal to the tempo in force is kept",
			xd:   docTempoRepeated(),
			tmap: tempoMap(tq(120), chg("1", tq(120))),
		},
		{
			name: "the same speed of a later part at the same position gives no entry",
			xd: twoParts(
				[]xmeasure{bar1(tempoSound("120"), c4w())},
				[]xmeasure{bar1(tempoSound("120"), noteE("4", "whole"))}),
			tmap: tempoMap(tq(120)),
		},
	})

	t.Run("a map with a repeated designation differs from a map without it", func(t *testing.T) {
		t.Parallel()
		res := mustImportText(t, docTempoRepeated().partwise())
		assert.False(t, res.TempoMap.Equal(tempoMap(tq(120))))
	})
}

// TestInitialTempo checks П-27в5 and Н-г: a tempo of the document at 0
// takes precedence, Н-г is kept by record, and an unset Н-г is refused for
// any document (КП-40).
func TestInitialTempo(t *testing.T) {
	t.Parallel()

	eighth180 := tw(duration.Eighth, 0, 180, 1)
	runTempoCases(t, []tempoCase{
		{
			name:  "Н-г not in quarters is kept by record",
			xd:    kp11v1(),
			opts:  []musicxml.Option{musicxml.WithInitialTempo(eighth180)},
			tmap:  tempoMap(eighth180),
			times: []noteTime{startsAt(0, "1/4", 2, 3)},
		},
		{
			name: "Н-г before the changes of the document",
			xd:   kp11v26(2),
			opts: []musicxml.Option{musicxml.WithInitialTempo(eighth180)},
			tmap: tempoMap(eighth180, chg("1", tq(60))),
		},
		{
			name: "the last valid Н-г acts",
			xd:   kp11v1(),
			opts: []musicxml.Option{musicxml.WithInitialTempo(tq(60)), musicxml.WithInitialTempo(tq(90))},
			tmap: tempoMap(tq(90)),
		},
		{
			name:    "a tempo moved to 0 takes precedence over Н-г",
			xd:      kp11v12(),
			opts:    []musicxml.Option{musicxml.WithInitialTempo(tq(60))},
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{conv(directionSound, musicxml.ConversionTempoMovedToStart, m1("0"))},
		},
		{
			name:    "КП-40 an unset Н-г with a tempo in the document",
			xd:      kp11(),
			opts:    []musicxml.Option{musicxml.WithInitialTempo(tempo.Tempo{})},
			refusal: musicxml.ErrInvalidSetting,
			place:   placeOf(musicxml.Place{}),
		},
		{
			name:    "КП-40 an unset Н-г without a tempo in the document",
			xd:      kp11v1(),
			opts:    []musicxml.Option{musicxml.WithInitialTempo(tempo.Tempo{})},
			refusal: musicxml.ErrInvalidSetting,
			place:   placeOf(musicxml.Place{}),
		},
	})
}

// TestTempoReport checks the entries of the tempo: their order within an
// element and in the report, one conversion per indication, the reasons
// without a map, and the selection methods (П-27в8, architecture 5.4).
func TestTempoReport(t *testing.T) {
	t.Parallel()

	other := musicxml.ReasonOtherTempoSamePosition
	moved := musicxml.ConversionTempoMovedToStart
	noInitial := musicxml.ReasonNoInitialTempo
	runTempoCases(t, []tempoCase{
		{
			name: "the loss of parts comes before the conversion of one element",
			xd: onePart(bar1(direction(metro("quarter", 0, "120"),
				soundEl(` tempo="120" dynamics="80"`, offsetEl("-1"))), c4w())),
			tmap: tempoMap(tq(120)),
			entries: []musicxml.Entry{
				loss(directionSound, m1("0"), 0, attr("dynamics")),
				conv(directionSound, moved, m1("0")),
			},
		},
		{
			name: "the loss of parts of a measure sound comes before its conversion",
			xd:   onePart(bar1(soundEl(` tempo="120" dynamics="80"`, offsetEl("-1")), c4w())),
			tmap: tempoMap(tq(120)),
			entries: []musicxml.Entry{
				loss(measureSound, m1("0"), 0, attr("dynamics")),
				conv(measureSound, moved, m1("0")),
			},
		},
		{
			name: "tempo entries stand in traversal order among the other entries",
			xd: twoParts(
				[]xmeasure{bar1(tempoSound("120"), direction(wordsType("a")), tempoSound("60"),
					direction(wordsType("b")), c4w().withLyric("la"))},
				[]xmeasure{bar1(direction(wordsType("c")), direction(metro("quarter", 0, "100")), noteE("4", "whole"))}),
			tmap: tempoMap(tq(120)),
			entries: []musicxml.Entry{
				loss("direction-type/words", m1("0"), 0),
				loss(measureSound, m1("0"), other, attr("tempo")),
				loss("direction-type/words", m1("0"), 0),
				loss("note/lyric", v1("0"), 0),
				loss("direction-type/words", p2(m1("0")), 0),
				loss(metronomeElement, p2(m1("0")), other),
			},
		},
		{
			name:    "one conversion per indication of kind 3 with two transferred metronomes",
			xd:      onePart(bar1(direction(metro("quarter", 0, "120"), metro("quarter", 0, "120"), offsetEl("-1")), c4w())),
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{conv(metronomeElement, moved, m1("0"))},
		},
		{
			name:    "a transferred sound of kind 2 takes the conversion, not its metronome",
			xd:      onePart(bar1(direction(metro("quarter", 0, "120"), offsetWithSound("-1", "yes"), tempoSound("120")), c4w())),
			tmap:    tempoMap(tq(120)),
			entries: []musicxml.Entry{conv(directionSound, moved, m1("0"))},
		},
		{
			name: "no conversion without a transferred element of the indication",
			xd: twoParts(
				[]xmeasure{bar1(tempoSound("100"), c4w())},
				[]xmeasure{bar1(direction(metro("quarter", 0, "120"), offsetEl("-1")), noteE("4", "whole"))}),
			tmap:    tempoMap(tq(100)),
			entries: []musicxml.Entry{loss(metronomeElement, p2(m1("0")), other)},
		},
		{
			name: "without a map: the reasons of the indications are no initial tempo, the others do not change",
			xd: onePart(bar1(c4w()), meas("2",
				direction(metro("quarter", 0, "60"), metro("quarter", 0, "c. 90"), metro("quarter", 0, "0"),
					metro("quarter", 1, "40"), tempoSound("60")),
				tempoSound("0"), tempoSound("72"), soundEl(` dynamics="80"`), noteD("4", "whole"))),
			entries: []musicxml.Entry{
				loss(metronomeElement, m2p("0"), noInitial),
				loss(metronomeElement, m2p("0"), 0),
				loss(metronomeElement, m2p("0"), musicxml.ReasonZeroTempo),
				loss(metronomeElement, m2p("0"), noInitial),
				loss(directionSound, m2p("0"), noInitial, attr("tempo")),
				loss(measureSound, m2p("0"), musicxml.ReasonZeroTempo, attr("tempo")),
				loss(measureSound, m2p("0"), noInitial, attr("tempo")),
				loss(measureSound, m2p("0"), 0, attr("dynamics")),
			},
		},
		{
			name:    "an indication of a later measure moved before the common start gives the initial tempo",
			xd:      onePart(bar1(c4w()), meas("2", tempoSound("60", offsetEl("-8")), noteD("4", "whole"))),
			tmap:    tempoMap(tq(60)),
			entries: []musicxml.Entry{conv(measureSound, moved, m2p("0"))},
		},
		{
			name: "a document without indications has no entry about the map",
			xd:   kp11v1(),
		},
	})

	t.Run("the new values are found by the selection methods", func(t *testing.T) {
		t.Parallel()
		r := mustImportText(t, kp11v29().partwise()).Report
		assert.Equal(t, []musicxml.Entry{loss(directionSound, p2(m1("0")), musicxml.ReasonOtherTempoSamePosition, attr("tempo"))},
			withoutComments(r.ByReason(musicxml.ReasonOtherTempoSamePosition)))
		assert.Equal(t, []musicxml.Entry{conv(metronomeElement, moved, p2(m1("0")))},
			withoutComments(r.ByConversion(moved)))
		assert.Nil(t, r.ByReason(musicxml.ReasonNotYetImported))

		zero := mustImportText(t, kp11v13(1).partwise()).Report
		assert.Len(t, zero.ByReason(musicxml.ReasonZeroTempo), 1)
		none := mustImportText(t, kp11v18().partwise()).Report
		assert.Len(t, none.ByReason(musicxml.ReasonNoInitialTempo), 1)
	})
}

// withoutComments returns the entries without their free-text comments.
func withoutComments(entries []musicxml.Entry) []musicxml.Entry {
	if entries == nil {
		return nil
	}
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

// TestTempoRefusals checks the refusals Е-5 and Е-10 of tempo indications,
// their places and their order (П-27в9, architecture 4.4, 5.2, 5.5). Е-11
// is not reachable (Р-MX-27в6).
func TestTempoRefusals(t *testing.T) {
	t.Parallel()

	inconsistent := musicxml.ErrInconsistent
	outOfRange := musicxml.ErrOutOfRange
	atStart := placeOf(refusalPlace(1, "1", "0"))
	beforeAttributes := func(items ...string) xdoc {
		return onePart(measureN("1", append(items, attributes(divisions("1"), timeSig("4", "4")), c4w().String())...))
	}

	cases := []tempoCase{}
	for _, value := range []string{"-60", "NaN", "INF", "-INF", "-0.5"} {
		cases = append(cases,
			tempoCase{
				name:    "Е-5 sound tempo " + value + " in the measure",
				xd:      onePart(bar1(tempoSound(value), c4w())),
				refusal: inconsistent, place: atStart,
			},
			tempoCase{
				name:    "Е-5 sound tempo " + value + " in a direction",
				xd:      onePart(bar1(direction(metro("quarter", 0, "60"), tempoSound(value)), c4w())),
				refusal: inconsistent, place: atStart,
			})
	}
	cases = append(cases,
		tempoCase{
			name:    "Е-5 the place has the counter before the sound",
			xd:      onePart(bar1(c4("1", "quarter"), tempoSound("-60"), noteD("3", "half").withDots(1))),
			refusal: inconsistent, place: placeOf(refusalPlace(1, "1", "1/4")),
		},
		tempoCase{
			name:    "Е-5 in measure 2",
			xd:      onePart(bar1(tempoSound("120"), c4w()), meas("2", direction(wordsType("x"), tempoSound("-1")), noteD("4", "whole"))),
			refusal: inconsistent, place: placeOf(refusalPlace(2, "2", "0")),
		},
		tempoCase{
			name:    "Е-5 kind 1: the offset inside the sound without divisions",
			xd:      beforeAttributes(tempoSound("120", offsetEl("1"))),
			refusal: inconsistent, place: atStart,
		},
		tempoCase{
			name:    "Е-5 kind 2: the offset of the direction with sound yes without divisions",
			xd:      beforeAttributes(direction(wordsType("x"), offsetWithSound("1", "yes"), tempoSound("120"))),
			refusal: inconsistent, place: atStart,
		},
		tempoCase{
			name:    "Е-5 kind 2: the offset inside the sound of the direction without divisions",
			xd:      beforeAttributes(direction(wordsType("x"), tempoSound("120", offsetEl("1")))),
			refusal: inconsistent, place: atStart,
		},
		tempoCase{
			name:    "Е-5 kind 3: the offset of the direction without divisions",
			xd:      beforeAttributes(direction(metro("quarter", 0, "60"), offsetEl("1"))),
			refusal: inconsistent, place: atStart,
		},
		tempoCase{
			name:    "Е-5 kind 3: the offset of the direction with sound no without divisions",
			xd:      beforeAttributes(direction(metro("quarter", 0, "60"), offsetWithSound("1", "no"))),
			refusal: inconsistent, place: atStart,
		},
		tempoCase{
			name: "no refusal: kind 2 with a non-shifting offset of the direction without divisions",
			xd:   beforeAttributes(direction(metro("quarter", 0, "120"), offsetEl("1"), tempoSound("120"))),
			tmap: tempoMap(tq(120)),
		},
		tempoCase{
			name: "no refusal: kind 1 without offset before the divisions",
			xd:   beforeAttributes(tempoSound("120")),
			tmap: tempoMap(tq(120)),
		},
		tempoCase{
			name:    "no refusal: a direction without an indication with offset before the divisions",
			xd:      beforeAttributes(direction(wordsType("x"), offsetEl("1"))),
			entries: []musicxml.Entry{loss("direction-type/words", m1("0"), 0)},
		},
		tempoCase{
			name:    "Е-10 per-minute beyond exact arithmetic",
			xd:      metronomeDoc(metro("quarter", 0, "1"+zeros(80))),
			refusal: outOfRange, place: atStart,
		},
		tempoCase{
			name:    "Е-10 per-minute with a denominator beyond exact arithmetic",
			xd:      metronomeDoc(metro("quarter", 0, "0."+zeros(79)+"1")),
			refusal: outOfRange, place: atStart,
		},
		tempoCase{
			name:    "Е-10 a designation beyond exact arithmetic: a quarter with 253 dots",
			xd:      metronomeDoc(metro("quarter", 253, "60")),
			refusal: outOfRange, place: atStart,
		},
		tempoCase{
			name:    "Е-10 the speed in quarters beyond exact arithmetic: 4·1/2·5·10^76",
			xd:      metronomeDoc(metro("half", 0, "5"+zeros(76))),
			refusal: outOfRange, place: atStart,
		},
		tempoCase{
			name:    "Е-10 sound tempo beyond exact arithmetic",
			xd:      onePart(bar1(tempoSound("1e300"), c4w())),
			refusal: outOfRange, place: atStart,
		},
		tempoCase{
			name: "Е-10 the shift beyond exact arithmetic",
			xd: onePart(measureN("1", attributes(divisions("0.1"), timeSig("4", "4")),
				tempoSound("120", offsetEl("3e76")), c4("0.4", "whole").String())),
			refusal: outOfRange, place: atStart,
		},
		tempoCase{
			name: "Е-10 the shift of a metronome beyond exact arithmetic",
			xd: onePart(measureN("1", attributes(divisions("0.1"), timeSig("4", "4")),
				direction(metro("quarter", 0, "60"), offsetEl("3e76")), c4("0.4", "whole").String())),
			refusal: outOfRange, place: atStart,
		},
		tempoCase{
			name:    "Е-5 comes before Е-10 in one element",
			xd:      onePart(bar1(direction(metro("quarter", 0, "1"+zeros(80)), tempoSound("-60")), c4w())),
			refusal: inconsistent, place: atStart,
		},
		tempoCase{
			name:    "Е-5 of a shifting offset without divisions comes before Е-10 of the tempo",
			xd:      beforeAttributes(tempoSound("1e300", offsetEl("1"))),
			refusal: inconsistent, place: atStart,
		},
		tempoCase{
			name:    "the first refusal by traversal: Е-10 of an earlier element before Е-5 of a later one",
			xd:      onePart(bar1(tempoSound("1e300"), tempoSound("-60"), c4w())),
			refusal: outOfRange, place: atStart,
		},
		tempoCase{
			name: "the first refusal by traversal: a refusal of P1 before a refusal of P2",
			xd: twoParts(
				[]xmeasure{bar1(c4w()), meas("2", tempoSound("-60"), noteD("4", "whole"))},
				[]xmeasure{bar1(tempoSound("1e300"), noteE("4", "whole"))}),
			refusal: inconsistent, place: placeOf(refusalPlace(2, "2", "0")),
		},
		tempoCase{
			name:    "Е-10 the position from the common start, found after the traversal",
			xd:      docHugeTempoPosition(false),
			refusal: outOfRange,
			place:   placeOf(barPlace(4, "4", 4, "0")),
		},
		tempoCase{
			name:    "the refusal of the traversal comes before Е-10 of the position from the common start",
			xd:      withMeasureItem(docHugeTempoPosition(false), 1, tempoSound("-60")),
			refusal: inconsistent,
			place:   placeOf(refusalPlace(2, "2", "0")),
		},
	)
	runTempoCases(t, cases)

	t.Run("Е-10 the position in the measure: the counter plus the shift", func(t *testing.T) {
		t.Parallel()
		long := c4("57"+zeros(75), "whole")
		doc := onePart(bar1(long, attributes(divisions("0.25")), tempoSound("60", offsetEl("4.5e76"))))
		res, err := importText(t, doc.partwise())
		refusal := requireRefusal(t, res, err, outOfRange)
		assert.Equal(t, musicxml.LevelMeasure, refusal.Place.Level)
		assert.Equal(t, "P1", refusal.Place.PartID)
		assert.Equal(t, 1, refusal.Place.MeasureOrdinal)
		assert.Equal(t, -1, refusal.Place.Bar, "a refusal of the traversal")
		assert.Equal(t, "1425"+zeros(73)+"/1", refusal.Place.Offset.String(), "the counter before the sound")
	})

	t.Run("the refusal of the assembly of the parts comes before Е-10 of the position from the common start", func(t *testing.T) {
		t.Parallel()
		res, err := importText(t, docHugeTempoPosition(true).partwise())
		refusal := requireRefusal(t, res, err, outOfRange)
		assert.Equal(t, musicxml.LevelMeasure, refusal.Place.Level)
		assert.Equal(t, "P1", refusal.Place.PartID)
		assert.Equal(t, 6, refusal.Place.MeasureOrdinal, "the start of bar 6, not the tempo of measure 4")
	})

	t.Run("Е-10 of the positions from the common start: the first in traversal order", func(t *testing.T) {
		t.Parallel()
		first := docHugeTempoPosition(false).parts[0].measures
		second := append([]xmeasure(nil), first[:3]...)
		second[2] = meas("3", c4("57"+zeros(75), "whole"), attributes(divisions("0.25")),
			tempoSound("60", offsetEl("2e76")), attributes(divisions("1")))
		second = append(second, meas("4", c4("57"+zeros(75), "whole")))
		res, err := importText(t, twoParts(first, second).partwise())
		refusal := requireRefusal(t, res, err, outOfRange)
		assert.Equal(t, barPlace(4, "4", 4, "0"), refusal.Place, "P1 before P2, though P2 overflows in an earlier measure")
	})

	t.Run("without a map the position from the common start is still checked", func(t *testing.T) {
		t.Parallel()
		d := docHugeTempoPosition(false)
		d.parts[0].measures[0] = bar1(c4("57"+zeros(75), "whole"))
		res, err := importText(t, d.partwise())
		refusal := requireRefusal(t, res, err, outOfRange)
		assert.Equal(t, barPlace(4, "4", 4, "0"), refusal.Place)
	})
}

// withMeasureItem returns the document with the item put first in the
// measure of index i > 0 of its first part.
func withMeasureItem(d xdoc, i int, item string) xdoc {
	measures := append([]xmeasure(nil), d.parts[0].measures...)
	m := measures[i]
	m.content = append([]string{item}, m.content...)
	measures[i] = m
	d.parts = append([]xpart(nil), d.parts...)
	d.parts[0].measures = measures
	return d
}

// TestTempoEnumerations checks the complete lists, validity, and order of
// conversions and reasons, including the harmony conversions added after 36.4.
func TestTempoEnumerations(t *testing.T) {
	t.Parallel()

	conversions := []struct {
		value musicxml.Conversion
		text  string
	}{
		{musicxml.ConversionMeterMoved, "meter-moved-to-barline"},
		{musicxml.ConversionLongBar, "bar-longer-than-meter"},
		{musicxml.ConversionIncompleteBar, "incomplete-bar"},
		{musicxml.ConversionVoiceNotGiven, "voice-not-given"},
		{musicxml.ConversionGapRest, "gap-to-rest"},
		{musicxml.ConversionWrittenMismatch, "written-duration-mismatch"},
		{musicxml.ConversionTremoloValue, "tremolo-duration-unwritten"},
		{musicxml.ConversionMicrotoneCents, "microtone-to-cents"},
		{musicxml.ConversionChordDuration, "chord-note-duration-replaced"},
		{musicxml.ConversionMeasureRest, "measure-rest-to-rest"},
		{musicxml.ConversionHiddenNote, "hidden-note"},
		{musicxml.ConversionHiddenRest, "hidden-rest"},
		{musicxml.ConversionFermataShape, "fermata-shape-to-normal"},
		{musicxml.ConversionTempoMovedToStart, "tempo-moved-to-start"},
		{musicxml.ConversionHarmonyBeforeBar, "harmony-before-bar"},
		{musicxml.ConversionHarmonyAtOrAfterBar, "harmony-at-or-after-bar"},
	}
	reasons := []struct {
		value musicxml.Reason
		text  string
	}{
		{musicxml.ReasonNotYetImported, "not-yet-imported"},
		{musicxml.ReasonTranspositionNotApplied, "transposition-not-applied"},
		{musicxml.ReasonNoMeasures, "part-without-measures"},
		{musicxml.ReasonConventionalPitch, "conventional-pitch"},
		{musicxml.ReasonNoChordFirstNote, "chord-without-first-note"},
		{musicxml.ReasonNowhereToMove, "nowhere-to-move"},
		{musicxml.ReasonNoFreeEqualNote, "no-free-equal-note"},
		{musicxml.ReasonNoNextNote, "no-next-note"},
		{musicxml.ReasonTieWithoutStart, "tie-without-start"},
		{musicxml.ReasonNoWrittenDuration, "no-written-duration"},
		{musicxml.ReasonZeroTempo, "zero-tempo"},
		{musicxml.ReasonOtherTempoSamePosition, "other-tempo-same-position"},
		{musicxml.ReasonNoInitialTempo, "no-initial-tempo"},
	}

	t.Run("Conversion", func(t *testing.T) {
		t.Parallel()
		require.Len(t, conversions, 16)
		assert.False(t, musicxml.Conversion(0).IsValid())
		assert.Equal(t, "Conversion(none)", musicxml.Conversion(0).String())
		previous := musicxml.Conversion(0)
		for _, c := range conversions {
			assert.True(t, c.value.IsValid(), c.text)
			assert.Equal(t, c.text, c.value.String())
			assert.Greater(t, c.value, previous, "%s follows in the order of the list", c.text)
			previous = c.value
		}
		last := musicxml.ConversionHarmonyAtOrAfterBar
		next := last + 1
		assert.False(t, next.IsValid(), "the value after the last one")
		assert.Equal(t, "Conversion(invalid)", next.String())
		for v := range 256 {
			c := musicxml.Conversion(v)
			want := v > 0 && c <= last
			assert.Equal(t, want, c.IsValid(), "Conversion(%d)", v)
		}
	})
	t.Run("Reason", func(t *testing.T) {
		t.Parallel()
		require.Len(t, reasons, 13)
		assert.False(t, musicxml.Reason(0).IsValid())
		assert.Equal(t, "Reason(none)", musicxml.Reason(0).String())
		previous := musicxml.Reason(0)
		for _, r := range reasons {
			assert.True(t, r.value.IsValid(), r.text)
			assert.Equal(t, r.text, r.value.String())
			assert.Greater(t, r.value, previous, "%s follows in the order of the list", r.text)
			previous = r.value
		}
		next := musicxml.ReasonNoInitialTempo + 1
		assert.False(t, next.IsValid(), "the value after the last one")
		assert.Equal(t, "Reason(invalid)", next.String())
		for v := range 256 {
			r := musicxml.Reason(v)
			want := v > 0 && r <= musicxml.ReasonNoInitialTempo
			assert.Equal(t, want, r.IsValid(), "Reason(%d)", v)
		}
	})
}

// TestTempoRepeatability checks НФ-5: two imports of one document with the
// same settings and a rule Н-в that returns one instance give equal maps,
// scores and results.
func TestTempoRepeatability(t *testing.T) {
	t.Parallel()

	for _, nd := range []namedDocument{
		{"КП-11в14", kp11v14()}, {"КП-11в17", kp11v17()}, {"КП-11в29", kp11v29()}, {"КП-11в18 with Н-г", kp11v18()},
	} {
		t.Run(nd.name, func(t *testing.T) {
			t.Parallel()
			rule := newCountingRule()
			opts := []musicxml.Option{musicxml.WithInstruments(rule.rule()), musicxml.WithInitialTempo(tq(100))}
			first := mustImportText(t, nd.doc.partwise(), opts...)
			second := mustImportText(t, nd.doc.partwise(), opts...)
			require.True(t, first.TempoMap.IsSet())
			assert.True(t, first.TempoMap.Equal(second.TempoMap))
			assert.True(t, first.Score.Equal(second.Score))
			assert.True(t, first.Equal(second))
			assert.NotSame(t, first.Score, second.Score, "a new score per import")
		})
	}
}

// TestDocumentsWithoutTempo checks that the documents of the earlier tasks
// without tempo indications have no map and no score (П-27в5).
func TestDocumentsWithoutTempo(t *testing.T) {
	t.Parallel()

	for _, nd := range allDocuments() {
		text := nd.doc.partwise()
		if hasTempoIndication(text) {
			continue
		}
		t.Run(nd.name, func(t *testing.T) {
			t.Parallel()
			res, err := importText(t, text)
			if err != nil {
				return
			}
			assert.False(t, res.TempoMap.IsSet())
			assert.Nil(t, res.Score)
		})
	}
}

// hasTempoIndication reports whether a text may hold a tempo indication: a
// sound with a tempo or a metronome.
func hasTempoIndication(text string) bool {
	return strings.Contains(text, `tempo="`) || strings.Contains(text, "<metronome")
}
