package musicxml_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/notation"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tuning"
	"github.com/go-muse/musex/tuning/temperament"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestControlExamples checks the control examples КП-11…КП-45 of
// business-spec 36.2, each in its own subtest (ТР-7…ТР-17).
func TestControlExamples(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"КП-11 four quarters and a lost sound with tempo", testKP11},
		{"КП-12 chord, two voices, empty report", testKP12},
		{"КП-13 КП-12 as score-timewise", testKP13},
		{"КП-14 implicit first measure is a pickup", testKP14},
		{"КП-15 triplet eighths", testKP15},
		{"КП-16 B sharp 3 by ASPN", testKP16},
		{"КП-17 forward becomes a rest", testKP17},
		{"КП-18 measure rest without type", testKP18},
		{"КП-19 unpitched note leaves a gap", testKP19},
		{"КП-20 losses in document order, layout without entries", testKP20},
		{"КП-21 long bar aligned in two parts", testKP21},
		{"КП-22 chord note duration replaced", testKP22},
		{"КП-23 quarter tone in three settings", testKP23},
		{"КП-24 notes without voice form layers", testKP24},
		{"КП-25 incomplete bar", testKP25},
		{"КП-26 ties are not yet imported", testKP26},
		{"КП-27 grace note is not yet imported", testKP27},
		{"КП-28 transposition is not applied", testKP28},
		{"КП-29 multiple rest is not yet imported", testKP29},
		{"КП-30 decimal durations", testKP30},
		{"КП-31 no time signature", testKP31},
		{"КП-32 overlap in a voice", testKP32},
		{"КП-33 score-part without part", testKP33},
		{"КП-34 refusals of the input", testKP34},
		{"КП-35 one instrument for both parts", testKP35},
		{"КП-36 part without notes", testKP36},
		{"КП-37 part not in the part-list", testKP37},
		{"КП-38 chord without a first note", testKP38},
		{"КП-39 instrument rule refuses", testKP39},
		{"КП-40 unset initial tempo", testKP40},
		{"КП-41 refusal of the earlier part", testKP41},
		{"КП-42 let-ring and slur", testKP42},
		{"КП-43 concert-score in defaults", testKP43},
		{"КП-44 single implicit measure", testKP44},
		{"КП-45 implicit measure before another meter", testKP45},
		{"КП-46 score-timewise score-part without part", testKP46},
		{"КП-47 measure rest after a gap is an ordinary rest", testKP47},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t)
		})
	}
}

// grid4 is the text of a 4/4 grid of n bars.
func grid4(n int) string { return measure.MustNew(meter.FourFour()).MustWithBarCount(n).String() }

func whole(n, d int) duration.Duration { return duration.MustNew(n, d) }

func p1() musicxml.FilePart { return musicxml.FilePart{ID: "P1", Name: "Part", Ordinal: 1} }

func testKP11(t *testing.T) {
	res := mustImportText(t, kp11().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, p1(), p.File)
	assert.Equal(t, musicxml.PitchSounding, p.PitchMode)
	assert.Equal(t, []musicxml.VoiceSource{fromFile("1")}, sources(t, p))
	assert.Equal(t, [][]ev{{
		at("0/1", "C4", "w:4"), at("1/4", "D4", "w:4"), at("1/2", "E4", "w:4"), at("3/4", "F4", "w:4"),
	}}, allEvents(t, p))
	assert.Equal(t, grid4(1), gridText(p))
	assert.Equal(t, []musicxml.MeasureSource{{Bar: 1, Ordinal: 1, Number: "1"}}, p.Measures)
	assertNoteSources(t, p)
	assertEntries(t, []musicxml.Entry{
		loss("measure/sound", m1("0"), musicxml.ReasonNotYetImported),
	}, res.Report)
}

// checkKP12 checks the result of КП-12 and КП-13.
func checkKP12(t *testing.T, res *musicxml.Result) {
	t.Helper()
	p := onlyPart(t, res)

	assert.Equal(t, p1(), p.File)
	assert.Equal(t, []musicxml.VoiceSource{fromFile("1"), fromFile("2")}, sources(t, p))
	assert.Equal(t, [][]ev{
		{at("0/1", "C4 E4", "w:4"), at("1/4", "D4", "w:4")},
		{at("0/1", "G3", "w:2")},
	}, allEvents(t, p))
	assert.Equal(t, measure.MustNew(meter.TwoFour()).MustWithBarCount(1).String(), gridText(p))
	assertNoteSources(t, p)
	assertEntries(t, nil, res.Report)
}

func testKP12(t *testing.T) { checkKP12(t, mustImportText(t, kp12().partwise())) }

func testKP13(t *testing.T) {
	timewise := mustImportText(t, kp12().timewise())
	checkKP12(t, timewise)
	assert.Equal(t, viewOf(t, mustImportText(t, kp12().partwise())), viewOf(t, timewise))
}

func testKP14(t *testing.T) {
	res := mustImportText(t, kp14().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, measure.MustNew(meter.ThreeFour()).MustWithPickup(whole(1, 4)).MustWithBarCount(1).String(),
		gridText(p))
	assert.Equal(t, [][]ev{{at("0/1", "D4", "w:4"), at("1/4", "E4", "w:4"), at("1/2", "rest", "w:2")}},
		allEvents(t, p))
	assert.Equal(t, []ev{at("0/1", "D4", "w:4")}, barEvents(t, p, 0, 0), "D4 is in the pickup")
	assert.Equal(t, []musicxml.MeasureSource{{Bar: 0, Ordinal: 1, Number: "0"}, {Bar: 1, Ordinal: 2, Number: "1"}},
		p.Measures)
	assertEntries(t, nil, res.Report)
}

func testKP15(t *testing.T) {
	res := mustImportText(t, kp15().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{
		at("0/1", "C4", "w:8[3:2]"), at("1/12", "C4", "w:8[3:2]"), at("1/6", "C4", "w:8[3:2]"),
		at("1/4", "D4", "w:4"),
	}}, allEvents(t, p))
	assertEntries(t, nil, res.Report)
}

func testKP16(t *testing.T) {
	res := mustImportText(t, kp16().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "B(+1)3", "w:1")}}, allEvents(t, p))

	entries := p.Track.MustEntries(p.Track.MustVoices()[0], 1)
	require.Len(t, entries, 1)
	bSharp := entries[0].Event.MustContent().MustNote()
	assert.Equal(t, 3, bSharp.MustWrittenASPN(), "the octave number by ASPN")
	c4 := note.MustFromWrittenASPN(p.Track.MustInstrument(), spelling.C(), 4, cents.Cents{})
	assert.Zero(t, bSharp.MustComparePosition(c4), "B sharp 3 has the position of C4")
	assertEntries(t, nil, res.Report)
}

func testKP17(t *testing.T) {
	res := mustImportText(t, kp17().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "rest", "v:1/2"), at("1/2", "C4", "w:2")}}, allEvents(t, p))
	assertEntries(t, []musicxml.Entry{
		conv("measure/note", musicxml.ConversionGapRest, v1("0")),
	}, res.Report)
}

func testKP18(t *testing.T) {
	res := mustImportText(t, kp18().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "rest", "m:1")}}, allEvents(t, p))
	entries := p.Track.MustEntries(p.Track.MustVoices()[0], 1)
	require.Len(t, entries, 1)
	assert.Equal(t, "3/4", entries[0].Time.End.String(), "the measure rest lasts the bar of 3/4")
	assertEntries(t, nil, res.Report)
}

func testKP19(t *testing.T) {
	res := mustImportText(t, kp19().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{
		at("0/1", "C4", "w:4"), at("1/4", "rest", "v:1/4"), at("1/2", "E4", "w:4"), at("3/4", "F4", "w:4"),
	}}, allEvents(t, p))
	assertEntries(t, []musicxml.Entry{
		loss("note/unpitched", v1("1/4"), 0),
		conv("measure/note", musicxml.ConversionGapRest, v1("1/4")),
	}, res.Report)
}

func testKP20(t *testing.T) {
	res := mustImportText(t, kp20().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "C4", "w:1"), at("1/1", "D4", "w:1")}}, allEvents(t, p))
	m2 := barPlace(2, "2", 2, "0")
	assertEntries(t, []musicxml.Entry{
		loss("attributes/key", m1("0"), 0),
		loss("attributes/clef", m1("0"), 0),
		loss("note/lyric", v1("0"), 0),
		loss("direction-type/dynamics", m2, 0),
		loss("direction-type/words", m2, 0),
	}, res.Report)
}

func testKP21(t *testing.T) {
	res := mustImportText(t, kp21().partwise())
	require.Len(t, res.Parts, 2)
	want := measure.MustNew(meter.FourFour()).MustWithLength(2, whole(5, 4), measure.AlignStart).
		MustWithBarCount(3).String()

	for _, p := range res.Parts {
		assert.Equal(t, want, gridText(p), "part %s", p.File.ID)
		assert.Equal(t, "9/4", p.Track.MustGrid().MustBarStart(3).String(), "bar 3 starts at 9/4")
	}
	assert.Equal(t, [][]ev{{
		at("0/1", "C4", "w:1"),
		at("1/1", "C4", "w:4"), at("5/4", "C4", "w:4"), at("3/2", "C4", "w:4"), at("7/4", "C4", "w:4"), at("2/1", "C4", "w:4"),
		at("9/4", "C4", "w:1"),
	}}, allEvents(t, res.Parts[0]))
	assert.Equal(t, [][]ev{{at("0/1", "rest", "m:1"), at("1/1", "rest", "m:1"), at("9/4", "rest", "m:1")}},
		allEvents(t, res.Parts[1]))
	entries := res.Parts[1].Track.MustEntries(res.Parts[1].Track.MustVoices()[0], 2)
	require.Len(t, entries, 1)
	assert.Equal(t, "9/4", entries[0].Time.End.String(), "the measure rest of P2 lasts 5/4")

	assertEntries(t, []musicxml.Entry{
		conv("score/measure", musicxml.ConversionLongBar, barPlace(2, "2", 2, "0")),
		conv("score/measure", musicxml.ConversionLongBar, inPart(barPlace(2, "2", 2, "0"), "P2", 2)),
	}, res.Report)
}

func testKP22(t *testing.T) {
	res := mustImportText(t, kp22().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "C4 E4", "w:2")}}, allEvents(t, p))
	assertEntries(t, []musicxml.Entry{
		conv("measure/note", musicxml.ConversionChordDuration, v1("0")),
	}, res.Report)
}

// quarterToneInstrument is an instrument of system 24-quarter-tone, 24-EDO,
// root C, A4 = 440 Hz, notation lilypond-english: C with alteration +1/2 in
// octave 4 is expressible in its settings.
func quarterToneInstrument(t *testing.T) *instrument.Instrument {
	t.Helper()
	t24 := tuning.MustNew(system.QuarterTones24(), temperament.Equal24(),
		tuning.RootFromName(spelling.C()), tuning.A4At440())
	set := settings.Standard().MustWithTuning(t24).MustWithNotation(notation.MustBuiltIn("lilypond-english"))
	return instrument.MustFromParts("Quarter tones", set, instrument.Range{})
}

func testKP23(t *testing.T) {
	t.Run("no settings: correction in cents", func(t *testing.T) {
		t.Parallel()
		res := mustImportText(t, kp23().partwise())
		p := onlyPart(t, res)

		assert.Equal(t, [][]ev{{at("0/1", "C4{50}", "w:1")}}, allEvents(t, p))
		assertEntries(t, []musicxml.Entry{
			conv("note/pitch", musicxml.ConversionMicrotoneCents, v1("0")),
		}, res.Report)
	})
	t.Run("fractional alteration in standard settings: Е-9", func(t *testing.T) {
		t.Parallel()
		res, err := importText(t, kp23().partwise(), musicxml.WithMicrotones(musicxml.MicrotonesAlteration))

		refusal := requireRefusal(t, res, err, musicxml.ErrNoteNotAdmitted)
		assert.Equal(t, voiced(refusalPlace(1, "1", "0"), "1"), refusal.Place)
		assert.Error(t, refusal.Cause, "Е-9 carries the original error of a musex package")
	})
	t.Run("fractional alteration in quarter-tone settings", func(t *testing.T) {
		t.Parallel()
		inst := quarterToneInstrument(t)
		res := mustImportText(t, kp23().partwise(),
			musicxml.WithMicrotones(musicxml.MicrotonesAlteration),
			musicxml.WithInstruments(func(musicxml.FilePart) (*instrument.Instrument, error) { return inst, nil }))
		p := onlyPart(t, res)

		assert.Same(t, inst, p.Track.MustInstrument())
		assert.Equal(t, [][]ev{{at("0/1", "C(+1/2)4", "w:1")}}, allEvents(t, p))
		assertNoteSources(t, p)
		assertEntries(t, nil, res.Report)
	})
}

func testKP24(t *testing.T) {
	res := mustImportText(t, kp24().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, []musicxml.VoiceSource{layer(1), layer(2)}, sources(t, p))
	assert.Equal(t, [][]ev{{at("0/1", "C4", "w:1")}, {at("0/1", "E3", "w:2")}}, allEvents(t, p))
	assertEntries(t, []musicxml.Entry{
		counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 2),
	}, res.Report)
}

func testKP25(t *testing.T) {
	res := mustImportText(t, kp25().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "C4", "w:4")}}, allEvents(t, p))
	assert.Equal(t, grid4(1), gridText(p), "the bar keeps the length of 4/4")
	assertEntries(t, []musicxml.Entry{
		conv("score/measure", musicxml.ConversionIncompleteBar, m1("0")),
	}, res.Report)
}

func testKP26(t *testing.T) {
	res := mustImportText(t, kp26().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "C4", "w:1"), at("1/1", "C4", "w:2"), at("3/2", "rest", "w:2")}},
		allEvents(t, p))
	assertEntries(t, []musicxml.Entry{
		loss("note/tie", v1("0"), musicxml.ReasonNotYetImported),
		loss("note/tie", voiced(barPlace(2, "2", 2, "0"), "1"), musicxml.ReasonNotYetImported),
	}, res.Report)
}

func testKP27(t *testing.T) {
	res := mustImportText(t, kp27().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "C5", "w:1")}}, allEvents(t, p))
	assertEntries(t, []musicxml.Entry{
		loss("note/grace", v1("0"), musicxml.ReasonNotYetImported),
	}, res.Report)
}

func testKP28(t *testing.T) {
	sets := []struct {
		name string
		opts []musicxml.Option
	}{
		{"pitch mode not set", nil},
		{"pitch mode written", []musicxml.Option{musicxml.WithPitchMode(musicxml.PitchWritten)}},
		{"pitch mode sounding", []musicxml.Option{musicxml.WithPitchMode(musicxml.PitchSounding)}},
	}
	for _, set := range sets {
		t.Run(set.name, func(t *testing.T) {
			t.Parallel()
			res := mustImportText(t, kp28().partwise(), set.opts...)
			p := onlyPart(t, res)

			assert.Equal(t, [][]ev{{at("0/1", "C5", "w:1")}}, allEvents(t, p), "the pitch as written")
			assert.Equal(t, musicxml.PitchWritten, p.PitchMode, "the applied pitch mode")
			assertEntries(t, []musicxml.Entry{
				loss("attributes/transpose", m1("0"), musicxml.ReasonTranspositionNotApplied),
			}, res.Report)
		})
	}
}

func testKP29(t *testing.T) {
	res := mustImportText(t, kp29().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{
		at("0/1", "rest", "m:1"), at("1/1", "rest", "m:1"), at("2/1", "rest", "m:1"), at("3/1", "C4", "w:1"),
	}}, allEvents(t, p))
	assertEntries(t, []musicxml.Entry{
		loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNotYetImported),
	}, res.Report)
}

func testKP30(t *testing.T) {
	res := mustImportText(t, kp30().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "C4", "w:8"), at("1/8", "rest", "v:7/8")}}, allEvents(t, p))
	assertEntries(t, nil, res.Report)
}

func testKP31(t *testing.T) {
	t.Run("without a fallback meter: Е-6", func(t *testing.T) {
		t.Parallel()
		res, err := importText(t, kp31().partwise())

		refusal := requireRefusal(t, res, err, musicxml.ErrNoMeter)
		assert.Equal(t, refusalPlace(1, "1", "0"), refusal.Place)
		assert.Nil(t, refusal.Cause)
		assert.NotContains(t, err.Error(), "bar", "the bar of the track is not known")
	})
	t.Run("with fallback meter 3/4", func(t *testing.T) {
		t.Parallel()
		res := mustImportText(t, kp31().partwise(), musicxml.WithFallbackMeter(meter.ThreeFour()))
		p := onlyPart(t, res)

		assert.Equal(t, measure.MustNew(meter.ThreeFour()).MustWithLength(1, whole(1, 1), measure.AlignStart).
			MustWithBarCount(1).String(), gridText(p))
		assert.Equal(t, [][]ev{{at("0/1", "C4", "w:1")}}, allEvents(t, p))
		assertEntries(t, []musicxml.Entry{
			conv("score/measure", musicxml.ConversionLongBar, m1("0")),
		}, res.Report)
	})
}

func testKP32(t *testing.T) {
	res, err := importText(t, kp32().partwise())

	refusal := requireRefusal(t, res, err, musicxml.ErrVoiceOverlap)
	assert.Equal(t, voiced(refusalPlace(1, "1", "1/4"), "1"), refusal.Place)
	assert.NotContains(t, err.Error(), "bar")
}

func testKP33(t *testing.T) {
	res := mustImportText(t, kp33().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, p1(), p.File)
	assertEntries(t, []musicxml.Entry{
		loss("part-list/score-part", partPlace("P2", 2), musicxml.ReasonNoMeasures),
	}, res.Report)
	byPart := res.Report.ByPart(2)
	require.Len(t, byPart, 1)
	assert.Equal(t, musicxml.ReasonNoMeasures, byPart[0].Reason)
	assert.Nil(t, res.Report.ByPart(1))
}

func testKP34(t *testing.T) {
	t.Run("О-1 document not set: Е-2", func(t *testing.T) {
		t.Parallel()
		res, err := musicxml.Import(nil)
		refusal := requireRefusal(t, res, err, musicxml.ErrNoDocument)
		assert.Equal(t, musicxml.Place{}, refusal.Place)
		assert.Nil(t, refusal.Cause)
	})
	t.Run("О-2 10 bytes that are not XML: Е-3 with the error of the library", func(t *testing.T) {
		t.Parallel()
		_, libErr := gomusicxml.Decode(strings.NewReader(notXML))
		require.Error(t, libErr)

		res, err := musicxml.ImportXML(strings.NewReader(notXML))

		refusal := requireRefusal(t, res, err, musicxml.ErrNotRead)
		assert.Equal(t, musicxml.Place{}, refusal.Place)
		require.Error(t, refusal.Cause)
		assert.Equal(t, libErr.Error(), refusal.Cause.Error())
		assert.ErrorIs(t, err, refusal.Cause)
	})
	t.Run("О-2 opus: Е-4", func(t *testing.T) {
		t.Parallel()
		res, err := musicxml.ImportXML(strings.NewReader(opusXML))
		refusal := requireRefusal(t, res, err, musicxml.ErrUnsupportedKind)
		assert.Equal(t, musicxml.Place{}, refusal.Place)
		assert.Nil(t, refusal.Cause)
	})
	t.Run("О-4 missing file: Е-3 with the error of opening", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "missing.musicxml")

		res, err := musicxml.ImportFile(path)

		refusal := requireRefusal(t, res, err, musicxml.ErrNotRead)
		assert.ErrorIs(t, err, os.ErrNotExist)
		_, isPathError := errors.AsType[*fs.PathError](refusal.Cause)
		assert.True(t, isPathError, "the cause is the error of opening the file, got %T", refusal.Cause)
	})
}

func testKP35(t *testing.T) {
	rule := newCountingRule()
	res := mustImportText(t, kp21().partwise(), musicxml.WithInstruments(rule.rule()))

	require.Len(t, res.Parts, 2)
	for _, p := range res.Parts {
		assert.Same(t, rule.inst, p.Track.MustInstrument(), "part %s", p.File.ID)
		assertNoteSources(t, p)
	}
	assert.Equal(t, int64(2), rule.calls.Load())
}

func testKP36(t *testing.T) {
	res := mustImportText(t, kp36().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, grid4(1), gridText(p))
	assert.Equal(t, []musicxml.VoiceSource{unmatched()}, sources(t, p))
	assert.Equal(t, [][]ev{nil}, allEvents(t, p))
	assertEntries(t, nil, res.Report)
}

func testKP37(t *testing.T) {
	res, err := importText(t, kp37().partwise())
	refusal := requireRefusal(t, res, err, musicxml.ErrInconsistent)
	assert.Equal(t, partPlace("PX", 0), refusal.Place)
}

func testKP38(t *testing.T) {
	res, err := importText(t, kp38().partwise())
	refusal := requireRefusal(t, res, err, musicxml.ErrInconsistent)
	assert.Equal(t, voiced(refusalPlace(1, "1", "0"), "1"), refusal.Place)
}

func testKP39(t *testing.T) {
	ruleErr := errors.New("no instrument for P1")
	calls := 0
	rule := func(musicxml.FilePart) (*instrument.Instrument, error) {
		calls++
		return nil, ruleErr
	}

	res, err := importText(t, kp21().partwise(), musicxml.WithInstruments(rule))

	refusal := requireRefusal(t, res, err, musicxml.ErrNoInstrument)
	assert.Equal(t, partPlace("P1", 1), refusal.Place)
	assert.True(t, refusal.Cause == ruleErr, "the cause is the error of the rule")
	assert.ErrorIs(t, err, ruleErr)
	assert.Equal(t, 1, calls, "the rule is called once")
}

func testKP40(t *testing.T) {
	res, err := importText(t, kp11().partwise(), musicxml.WithInitialTempo(tempo.Tempo{}))
	refusal := requireRefusal(t, res, err, musicxml.ErrInvalidSetting)
	assert.Equal(t, musicxml.SettingInitialTempo, refusal.Setting)
	assert.Equal(t, musicxml.Place{}, refusal.Place)
	assert.Nil(t, refusal.Cause)
}

func testKP41(t *testing.T) {
	res, err := importText(t, kp41().partwise())
	refusal := requireRefusal(t, res, err, musicxml.ErrVoiceOverlap)
	assert.Equal(t, voiced(refusalPlace(2, "2", "1/4"), "1"), refusal.Place)
}

func testKP42(t *testing.T) {
	res := mustImportText(t, kp42().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "C4", "w:1")}}, allEvents(t, p))
	assertEntries(t, []musicxml.Entry{
		loss("notations/tied", v1("0"), 0),
		loss("notations/slur", v1("0"), 0),
	}, res.Report)
}

func testKP43(t *testing.T) {
	res := mustImportText(t, kp43().partwise())
	assertEntries(t, []musicxml.Entry{
		loss("defaults/concert-score", headerPlace(), musicxml.ReasonTranspositionNotApplied),
	}, res.Report)
}

func testKP44(t *testing.T) {
	res := mustImportText(t, kp44().partwise())
	p := onlyPart(t, res)

	g := p.Track.MustGrid()
	assert.Equal(t, measure.MustNew(meter.ThreeFour()).MustWithLength(1, whole(1, 4), measure.AlignEnd).
		MustWithBarCount(1).String(), g.String())
	assert.Equal(t, 1, g.MustFirstBar(), "no pickup")
	assert.Equal(t, [][]ev{{at("0/1", "D4", "w:4")}}, allEvents(t, p))
	_, u := g.MustMetricPlace(measure.MustNewAddress(1, pos("0")))
	assert.Equal(t, "1/2", u.String(), "D4 is on the third beat of 3/4")
	assert.Equal(t, []musicxml.MeasureSource{{Bar: 1, Ordinal: 1, Number: "0"}}, p.Measures)
	assertEntries(t, nil, res.Report)
}

func testKP45(t *testing.T) {
	res := mustImportText(t, kp45().partwise())
	p := onlyPart(t, res)

	g := p.Track.MustGrid()
	assert.Equal(t, measure.MustNew(meter.ThreeFour()).MustWithLength(1, whole(1, 4), measure.AlignEnd).
		MustWithMark(2, meter.FourFour()).MustWithBarCount(2).String(), g.String())
	assert.True(t, meter.ThreeFour().Equal(g.MustBarMeter(1)))
	assert.True(t, meter.FourFour().Equal(g.MustBarMeter(2)))
	assert.Equal(t, [][]ev{{at("0/1", "D4", "w:4"), at("1/4", "C4", "w:1")}}, allEvents(t, p))
	_, u := g.MustMetricPlace(measure.MustNewAddress(1, pos("0")))
	assert.Equal(t, "1/2", u.String(), "D4 is on the third beat of 3/4")
	assert.Equal(t, []musicxml.MeasureSource{{Bar: 1, Ordinal: 1, Number: "0"}, {Bar: 2, Ordinal: 2, Number: "1"}},
		p.Measures)
	assertEntries(t, nil, res.Report)
}

func testKP46(t *testing.T) {
	res := mustImportText(t, kp33().timewise())
	p := onlyPart(t, res)

	assert.Equal(t, p1(), p.File)
	assertEntries(t, []musicxml.Entry{
		loss("part-list/score-part", partPlace("P2", 2), musicxml.ReasonNoMeasures),
	}, res.Report)
	assert.Equal(t, viewOf(t, mustImportText(t, kp33().partwise())), viewOf(t, res), "the result of КП-33")
}

func testKP47(t *testing.T) {
	res := mustImportText(t, kp47().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "rest", "v:1/2"), at("1/2", "rest", "v:1/2")}}, allEvents(t, p))
	assert.Equal(t, grid4(1), gridText(p))
	assertEntries(t, []musicxml.Entry{
		conv("measure/note", musicxml.ConversionGapRest, v1("0")),
		conv("note/rest", musicxml.ConversionMeasureRest, v1("1/2")),
	}, res.Report)
}
