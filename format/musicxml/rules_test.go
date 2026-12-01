package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/spelling"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// resultCase is an import of one document with the expected part of one
// part and the expected report. Fields left empty are not checked, except
// entries: nil means an empty report.
type resultCase struct {
	name    string
	doc     xdoc
	opts    []musicxml.Option
	grid    string
	events  [][]ev
	sources []musicxml.VoiceSource
	entries []musicxml.Entry
	extra   func(t *testing.T, res *musicxml.Result)
}

func runResultCases(t *testing.T, cases []resultCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res := mustImportText(t, tc.doc.partwise(), tc.opts...)
			if tc.grid != "" || tc.events != nil || tc.sources != nil {
				p := onlyPart(t, res)
				if tc.grid != "" {
					assert.Equal(t, tc.grid, gridText(p), "grid")
				}
				if tc.events != nil {
					assert.Equal(t, tc.events, allEvents(t, p), "events")
				}
				if tc.sources != nil {
					assert.Equal(t, tc.sources, sources(t, p), "voice sources")
				}
				assertNoteSources(t, p)
			}
			assertEntries(t, tc.entries, res.Report)
			if tc.extra != nil {
				tc.extra(t, res)
			}
		})
	}
}

func m2(offset string) musicxml.Place { return barPlace(2, "2", 2, offset) }

// TestMeters checks the time signatures of a part, their changes and the
// marks of the grid (П-10, П-11, 12.6).
func TestMeters(t *testing.T) {
	t.Parallel()

	four := measure.MustNew(meter.FourFour())
	runResultCases(t, []resultCase{
		{
			name: "every time gives a mark, a repeated one too",
			doc:  docTimeRepeats(),
			grid: four.MustWithMark(2, meter.FourFour()).MustWithMark(3, meter.ThreeFour()).MustWithBarCount(3).String(),
			events: [][]ev{{
				at("0/1", "C4", "w:1"), at("1/1", "C4", "w:1"), at("2/1", "C4", "w:2."),
			}},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Len(t, onlyPart(t, res).Track.MustGrid().MustMarks(), 3, "the marks of bars 1, 2, 3")
			},
		},
		{
			name: "time after the start acts from the next bar",
			doc:  docTimeMidBar(),
			grid: four.MustWithMark(2, meter.ThreeFour()).MustWithBarCount(2).String(),
			events: [][]ev{{
				at("0/1", "C4", "w:2"), at("1/2", "C4", "w:2"), at("1/1", "C4", "w:2."),
			}},
			entries: []musicxml.Entry{conv("attributes/time", musicxml.ConversionMeterMoved, m1("1/2"))},
		},
		{
			name:    "time after the start of the last bar is lost",
			doc:     docTimeMidLastBar(),
			grid:    grid4(1),
			events:  [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{loss("attributes/time", m1("1/2"), musicxml.ReasonNowhereToMove)},
		},
		{
			name: "common and cut symbols; common not at 4/4 is lost",
			doc:  docTimeSymbols(),
			grid: measure.MustNew(meter.CommonTime()).MustWithMark(2, meter.CutTime()).
				MustWithMark(3, meter.ThreeFour()).MustWithBarCount(3).String(),
			events: [][]ev{{at("0/1", "C4", "w:1"), at("1/1", "C4", "w:1"), at("2/1", "C4", "w:2.")}},
			entries: []musicxml.Entry{
				loss("attributes/time", barPlace(3, "3", 3, "0"), 0, attr("symbol")),
			},
		},
		{
			name:   "single-number symbol and interchangeable are lost parts",
			doc:    docTimeParts(),
			grid:   four.MustWithMark(2, meter.SixEight()).MustWithBarCount(2).String(),
			events: [][]ev{{at("0/1", "C4", "w:1"), at("1/1", "C4", "w:2.")}},
			entries: []musicxml.Entry{
				loss("attributes/time", m1("0"), 0, attr("symbol")),
				loss("attributes/time", m2("0"), 0, child("interchangeable")),
			},
		},
		{
			name: "composite numerator and a sum of meters",
			doc:  docCompositeMeter(),
			grid: measure.MustNew(meter.MustParse("(3+2)/8")).MustWithMark(2, meter.MustParse("3/4+2/8")).
				MustWithBarCount(2).String(),
			events: [][]ev{{at("0/1", "C4", "w:4."), at("3/8", "C4", "w:4"), at("5/8", "C4", "w:1")}},
		},
		{
			name:    "time with a number: equal gives no entry, another is lost",
			doc:     docTimeNumber(),
			grid:    grid4(2),
			events:  [][]ev{{at("0/1", "C4", "w:1"), at("1/1", "C4", "w:1")}},
			entries: []musicxml.Entry{loss("attributes/time", onStaff(m2("0"), 2), 0)},
		},
		{
			name:    "senza-misura is lost and keeps the meter",
			doc:     docSenzaMisura(),
			grid:    grid4(2),
			events:  [][]ev{{at("0/1", "C4", "w:1"), at("1/1", "C4", "w:1")}},
			entries: []musicxml.Entry{loss("attributes/time", m2("0"), 0)},
		},
		{
			name:   "fallback meter acts until the first time",
			doc:    docFallbackUntilTime(),
			opts:   []musicxml.Option{musicxml.WithFallbackMeter(meter.ThreeFour())},
			grid:   measure.MustNew(meter.ThreeFour()).MustWithMark(2, meter.FourFour()).MustWithBarCount(2).String(),
			events: [][]ev{{at("0/1", "C4", "w:2."), at("3/4", "C4", "w:1")}},
		},
		{
			name:    "fallback meter does not replace the time of the file",
			doc:     kp11(),
			opts:    []musicxml.Option{musicxml.WithFallbackMeter(meter.ThreeFour())},
			grid:    grid4(1),
			entries: []musicxml.Entry{loss("measure/sound", m1("0"), musicxml.ReasonNotYetImported)},
		},
		{
			name:   "decimal divisions by their shortest decimal text",
			doc:    docDecimalDivisions(),
			grid:   grid4(1),
			events: [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "C4", "w:2")}},
		},
		{
			name:   "change of divisions acts on the following elements",
			doc:    docDivisionsChange(),
			events: [][]ev{{at("0/1", "C4", "w:4"), at("1/4", "C4", "w:8"), at("3/8", "C4", "w:8"), at("1/2", "C4", "w:2")}},
		},
	})
}

// TestBarLengths checks the lengths of bars and the grids of parts (П-12,
// П-13, П-14).
func TestBarLengths(t *testing.T) {
	t.Parallel()

	runResultCases(t, []resultCase{
		{
			name: "implicit in one part sets the pickup of both",
			doc:  docImplicitTwoParts(),
			extra: func(t *testing.T, res *musicxml.Result) {
				require.Len(t, res.Parts, 2)
				want := measure.MustNew(meter.ThreeFour()).MustWithPickup(whole(1, 2)).MustWithBarCount(1).String()
				assert.Equal(t, want, gridText(res.Parts[0]))
				assert.Equal(t, want, gridText(res.Parts[1]))
				assert.Equal(t, [][]ev{{at("0/1", "D4", "w:4"), at("1/2", "E4", "w:2.")}}, allEvents(t, res.Parts[0]))
				assert.Equal(t, [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "C4", "w:2.")}}, allEvents(t, res.Parts[1]))
				for _, p := range res.Parts {
					assert.Equal(t, []musicxml.MeasureSource{
						{Bar: 0, Ordinal: 1, Number: "0"}, {Bar: 1, Ordinal: 2, Number: "1"},
					}, p.Measures)
				}
			},
		},
		{
			name:    "implicit without content has the nominal length",
			doc:     docImplicitEmpty(),
			grid:    grid4(2),
			events:  [][]ev{{at("1/1", "C4", "w:1")}},
			sources: []musicxml.VoiceSource{fromFile("1")},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, []musicxml.MeasureSource{
					{Bar: 1, Ordinal: 1, Number: "1"}, {Bar: 2, Ordinal: 2, Number: "2"},
				}, onlyPart(t, res).Measures)
			},
		},
		{
			name: "parts with different numbers of measures",
			doc:  docPartsOfDifferentLength(),
			extra: func(t *testing.T, res *musicxml.Result) {
				require.Len(t, res.Parts, 2)
				assert.Equal(t, grid4(2), gridText(res.Parts[0]))
				assert.Equal(t, grid4(1), gridText(res.Parts[1]))
			},
		},
		{
			name: "one length only for bars of the same nominal length",
			doc:  docTwoNominalLengths(),
			entries: []musicxml.Entry{
				conv("score/measure", musicxml.ConversionLongBar, m2("0")),
			},
			extra: func(t *testing.T, res *musicxml.Result) {
				require.Len(t, res.Parts, 2)
				assert.Equal(t, measure.MustNew(meter.FourFour()).MustWithLength(2, whole(5, 4), measure.AlignStart).
					MustWithBarCount(2).String(), gridText(res.Parts[0]))
				assert.Equal(t, measure.MustNew(meter.ThreeFour()).MustWithBarCount(2).String(), gridText(res.Parts[1]))
				assert.Equal(t, [][]ev{{at("0/1", "C4", "w:2."), at("3/4", "C4", "w:2.")}}, allEvents(t, res.Parts[1]))
			},
		},
		{
			name:    "non-controlling of a measure is a lost part",
			doc:     docNonControlling(),
			grid:    grid4(1),
			entries: []musicxml.Entry{loss("score/measure", m1("0"), 0, attr("non-controlling"))},
		},
		{
			name:   "text of a measure is lost; then the incomplete bar",
			doc:    docMeasureText(),
			grid:   grid4(1),
			events: [][]ev{{at("0/1", "C4", "w:4")}},
			entries: []musicxml.Entry{
				loss("score/measure", m1("0"), 0, attr("text")),
				conv("score/measure", musicxml.ConversionIncompleteBar, m1("0")),
			},
		},
	})
}

// TestVoicesAndLayers checks the voices of a part, the layers of notes
// without voice and the staff numbers (П-16, П-17).
func TestVoicesAndLayers(t *testing.T) {
	t.Parallel()

	runResultCases(t, []resultCase{
		{
			name:    "voice values in the order of their first appearance",
			doc:     docVoiceOrder(),
			sources: []musicxml.VoiceSource{fromFile("2"), fromFile("1")},
			events:  [][]ev{{at("0/1", "G3", "w:1")}, {at("0/1", "C4", "w:1")}},
		},
		{
			name:    "layers follow the voice values",
			doc:     docVoiceAndLayer(),
			sources: []musicxml.VoiceSource{fromFile("2"), layer(1)},
			events:  [][]ev{{at("0/1", "G3", "w:1")}, {at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{
				counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 1),
			},
		},
		{
			name:    "layer numbers act on the whole part",
			doc:     docLayersAcrossMeasures(),
			sources: []musicxml.VoiceSource{layer(1), layer(2)},
			events: [][]ev{
				{at("0/1", "C4", "w:1"), at("1/1", "C4", "w:1")},
				{at("1/1", "E3", "w:1")},
			},
			entries: []musicxml.Entry{
				counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 3),
			},
		},
		{
			name:    "layer without events becomes no voice",
			doc:     docLayerSkipped(),
			sources: []musicxml.VoiceSource{layer(1), layer(3)},
			events:  [][]ev{{at("0/1", "C4", "w:1")}, {at("0/1", "D4", "w:2")}},
			entries: []musicxml.Entry{
				counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 3),
				loss("note/cue", m1("0"), 0),
			},
		},
		{
			name:    "voice and staff of a forward are not used",
			doc:     docForwardOfAnotherVoice(),
			sources: []musicxml.VoiceSource{fromFile("1")},
			events:  [][]ev{{at("0/1", "rest", "v:1/2"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{conv("measure/note", musicxml.ConversionGapRest, v1("0"))},
		},
		{
			name:    "an imported grace note without voice is in the layer of its main note",
			doc:     docGraceWithoutVoice(),
			sources: []musicxml.VoiceSource{layer(1)},
			events:  [][]ev{{atm("0/1", "B4", "w:8", "grace"), at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{
				counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 2),
			},
		},
		{
			name:    "staff numbers of a part of two staves give one summary loss",
			doc:     docStaves(),
			sources: []musicxml.VoiceSource{fromFile("1"), fromFile("2")},
			events:  [][]ev{{atm("0/1", "B4", "w:8", "grace"), at("0/1", "C4", "w:1")}, {at("0/1", "C3", "w:1")}},
			entries: []musicxml.Entry{
				counted(loss("note/staff", partPlace("P1", 1), 0), 3),
				loss("attributes/staves", m1("0"), 0),
			},
		},
		{
			name:   "staff number of a part of one staff gives no entry",
			doc:    docOneStaff(),
			events: [][]ev{{at("0/1", "C4", "w:1")}},
		},
	})
}

// TestMeasurePlaces checks the voice, the staff and the offset in places of
// the measure level: they come from the nearest element that has them, the
// children of a note from the note, the children of a chord note at the
// start of the chord; the number of clef and key is the staff (П-31, 4.6).
func TestMeasurePlaces(t *testing.T) {
	t.Parallel()

	runResultCases(t, []resultCase{
		{
			name:    "voice, staff and offset of measure-level places",
			doc:     docPlaces(),
			sources: []musicxml.VoiceSource{fromFile("1"), fromFile("2")},
			events:  [][]ev{{at("0/1", "C4 E4", "w:2"), at("1/2", "D4", "w:2")}, {at("0/1", "C3", "w:1")}},
			entries: []musicxml.Entry{
				counted(loss("note/staff", partPlace("P1", 1), 0), 4),
				loss("attributes/key", onStaff(m1("0"), 2), 0),
				loss("attributes/staves", m1("0"), 0),
				loss("attributes/clef", onStaff(m1("0"), 2), 0),
				loss("note/lyric", onStaff(v1("0"), 1), 0),
				loss("note/tie", onStaff(v1("1/2"), 1), musicxml.ReasonNoNextNote),
				loss("note/lyric", onStaff(voiced(m1("0"), "2"), 2), 0),
			},
		},
	})
}

// TestPartLevelOrderAndContainers checks the order of the part level
// (entries of score-part, then the summary loss of note/staff, then the
// summary conversion of notes without voice) and the containers of П-31:
// part-group at the header level and barline, whose attributes that are
// not layout give one loss of parts before the entries of their children.
func TestPartLevelOrderAndContainers(t *testing.T) {
	t.Parallel()

	runResultCases(t, []resultCase{
		{
			name:    "entries of the part level",
			doc:     docPartLevelOrder(),
			sources: []musicxml.VoiceSource{fromFile("1"), layer(1)},
			events:  [][]ev{{at("0/1", "C4", "w:1")}, {at("0/1", "C3", "w:1")}},
			entries: []musicxml.Entry{
				loss("score-part/score-instrument", partPlace("P1", 1), 0),
				counted(loss("note/staff", partPlace("P1", 1), 0), 2),
				counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 1),
				loss("attributes/staves", m1("0"), 0),
			},
		},
		{
			name:   "part-group and barline as containers",
			doc:    docContainers(),
			events: [][]ev{{at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{
				loss("part-list/part-group", headerPlace(), 0, attr("type"), attr("number")),
				loss("part-group/group-name", headerPlace(), 0),
				loss("part-list/part-group", headerPlace(), 0, attr("type"), attr("number")),
				loss("measure/barline", m1("1"), 0, attr("segno")),
				loss("barline/segno", m1("1"), 0),
			},
		},
	})
}

// TestNotesAndDurations checks notes, pitches, durations and rests (П-20,
// П-21, П-23).
func TestNotesAndDurations(t *testing.T) {
	t.Parallel()

	runResultCases(t, []resultCase{
		{
			name: "fractional alter: integer part toward zero, correction with the same sign",
			doc:  docMicrotoneSigns(),
			events: [][]ev{{
				at("0/1", "C4{-50}", "w:4"), at("1/4", "C(+1)4{50}", "w:4"), at("1/2", "C(-1)4{-50}", "w:4"),
				at("3/4", "C4", "w:4"),
			}},
			entries: []musicxml.Entry{
				conv("note/pitch", musicxml.ConversionMicrotoneCents, v1("0")),
				conv("note/pitch", musicxml.ConversionMicrotoneCents, v1("1/4")),
				conv("note/pitch", musicxml.ConversionMicrotoneCents, v1("1/2")),
			},
		},
		{
			name:   "decimal durations by their shortest decimal text",
			doc:    docDecimalDurations(),
			grid:   grid4(1),
			events: [][]ev{{at("0/1", "C4", "v:1/40"), at("1/40", "rest", "v:39/40")}},
		},
		{
			name:   "dotted value",
			doc:    docDotted(),
			events: [][]ev{{at("0/1", "C4", "w:2."), at("3/4", "C4", "w:4")}},
		},
		{
			name:   "C flat 4 has the position of B3",
			doc:    docFlatOctave(),
			events: [][]ev{{at("0/1", "C(-1)4", "w:1")}},
			extra: func(t *testing.T, res *musicxml.Result) {
				p := onlyPart(t, res)
				entries := p.Track.MustEntries(p.Track.MustVoices()[0], 1)
				require.Len(t, entries, 1)
				cFlat := entries[0].Event.MustContent().MustNote()
				b3 := note.MustFromWrittenASPN(p.Track.MustInstrument(), spelling.B(), 3, cents.Cents{})
				assert.Zero(t, cFlat.MustComparePosition(b3))
			},
		},
		{
			name:    "type not equal to the duration",
			doc:     docWrittenMismatch(),
			events:  [][]ev{{at("0/1", "C4", "v:1/2"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{conv("measure/note", musicxml.ConversionWrittenMismatch, v1("0"))},
		},
		{
			name:   "no type: exact value without an entry",
			doc:    docNoType(),
			events: [][]ev{{at("0/1", "C4", "v:1/1")}},
		},
		{
			name: "normal-type of time-modification is a lost part",
			doc:  docNormalType(),
			events: [][]ev{{
				at("0/1", "C4", "w:8[3:2]"), at("1/12", "C4", "w:8[3:2]"), at("1/6", "C4", "w:8[3:2]"),
				at("1/4", "D4", "w:4"),
			}},
			entries: []musicxml.Entry{
				loss("note/time-modification", v1("0"), 0, child("normal-type")),
				loss("note/time-modification", v1("1/12"), 0, child("normal-type")),
				loss("note/time-modification", v1("1/6"), 0, child("normal-type")),
			},
		},
		{
			name: "tuplet with number 2 is lost, without number gives no entry",
			doc:  docTupletNotations(),
			events: [][]ev{{
				at("0/1", "C4", "w:8[3:2]"), at("1/12", "C4", "w:8[3:2]"), at("1/6", "C4", "w:8[3:2]"),
				at("1/4", "D4", "w:4"),
			}},
			entries: []musicxml.Entry{loss("notations/tuplet", v1("1/12"), 0)},
		},
		{
			name:   "double tremolo has exact values without record",
			doc:    docTremolo(),
			events: [][]ev{{at("0/1", "C4", "v:1/4"), at("1/4", "E4", "v:1/4"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{
				conv("measure/note", musicxml.ConversionTremoloValue, v1("0")),
				loss("ornaments/tremolo", v1("0"), 0),
				conv("measure/note", musicxml.ConversionTremoloValue, v1("1/4")),
				loss("ornaments/tremolo", v1("1/4"), 0),
			},
		},
		{
			name: "accidentals: only editorial ones are lost",
			doc:  docAccidentals(),
			events: [][]ev{{
				at("0/1", "C(+1)4", "w:4"), at("1/4", "C(+1)4", "w:4"), at("1/2", "C(+1)4", "w:4"), at("3/4", "D4", "w:4"),
			}},
			entries: []musicxml.Entry{
				loss("note/accidental", v1("1/4"), 0),
				loss("note/accidental", v1("3/4"), 0),
			},
		},
		{
			name: "attributes of a note are lost parts",
			doc:  docNoteAttrs(),
			events: [][]ev{{
				at("0/1", "C4", "w:4"), at("1/4", "C4", "w:4"), at("1/2", "C4", "w:4"), at("3/4", "C4", "w:4"),
			}},
			entries: []musicxml.Entry{
				loss("measure/note", v1("0"), 0, attr("attack")),
				loss("measure/note", v1("1/4"), 0, attr("pizzicato")),
				loss("measure/note", v1("1/2"), 0, attr("dynamics")),
				loss("measure/note", v1("3/4"), 0, attr("time-only")),
			},
		},
		{
			name:    "measure rest that is not alone becomes an ordinary rest",
			doc:     docMeasureRestNotAlone(),
			events:  [][]ev{{at("0/1", "rest", "w:2"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{conv("note/rest", musicxml.ConversionMeasureRest, v1("0"))},
		},
		{
			name:   "type and dot of a measure rest give no entry",
			doc:    docMeasureRestWithType(),
			events: [][]ev{{at("0/1", "rest", "m:1")}},
		},
		{
			name:   "hidden note sounds, hidden rest is imported",
			doc:    docHidden(),
			events: [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "rest", "w:2")}},
			entries: []musicxml.Entry{
				conv("measure/note", musicxml.ConversionHiddenNote, v1("0")),
				conv("note/rest", musicxml.ConversionHiddenRest, v1("1/2")),
			},
		},
	})
}

// TestNotesThatAreNotEvents checks cue notes, slash notation and chords
// without a first note (П-19, П-22, П-24).
func TestNotesThatAreNotEvents(t *testing.T) {
	t.Parallel()

	runResultCases(t, []resultCase{
		{
			name:   "slash notation: conventional pitch, the time is a gap",
			doc:    docSlash(),
			events: [][]ev{{at("0/1", "rest", "v:1/2"), at("1/2", "E4", "w:2")}},
			entries: []musicxml.Entry{
				loss("measure-style/slash", m1("0"), 0),
				loss("measure/note", v1("0"), musicxml.ReasonConventionalPitch),
				loss("measure/note", v1("1/4"), musicxml.ReasonConventionalPitch),
				loss("measure-style/slash", m1("1/2"), 0),
				conv("measure/note", musicxml.ConversionGapRest, v1("0")),
			},
		},
		{
			name:   "cue note: the time is a gap",
			doc:    docCue(),
			events: [][]ev{{at("0/1", "C4", "w:4"), at("1/4", "rest", "v:1/4"), at("1/2", "E4", "w:2")}},
			entries: []musicxml.Entry{
				loss("note/cue", v1("1/4"), 0),
				conv("measure/note", musicxml.ConversionGapRest, v1("1/4")),
			},
		},
		{
			name:    "chord after a cue note has no first note",
			doc:     docChordAfterCue(),
			sources: []musicxml.VoiceSource{unmatched()},
			events:  [][]ev{nil},
			entries: []musicxml.Entry{
				loss("note/cue", v1("0"), 0),
				loss("measure/note", v1("0"), musicxml.ReasonNoChordFirstNote),
			},
		},
		{
			name:    "chord after a rest has no first note",
			doc:     docChordAfterRest(),
			events:  [][]ev{{at("0/1", "rest", "w:1")}},
			entries: []musicxml.Entry{loss("measure/note", v1("0"), musicxml.ReasonNoChordFirstNote)},
		},
		{
			name:    "cue note with chord is not in the chord",
			doc:     docCueInChord(),
			events:  [][]ev{{at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{loss("note/cue", v1("0"), 0)},
		},
	})
}

// TestNotYetImportedAndRepeats checks the losses of what tasks 36.3…36.5
// import, repeats and other content (П-25…П-28, П-30, П-31).
func TestNotYetImportedAndRepeats(t *testing.T) {
	t.Parallel()

	m3 := barPlace(3, "3", 3, "0")
	m4 := barPlace(4, "4", 4, "0")
	runResultCases(t, []resultCase{
		{
			name:   "metronome and sound tempo are not yet imported; fermatas are, arpeggiate of a single note is lost",
			doc:    docNotYetImported(),
			events: [][]ev{{atm("0/1", "C4", "w:1", "fermata")}},
			entries: []musicxml.Entry{
				loss("direction-type/metronome", m1("0"), musicxml.ReasonNotYetImported),
				loss("direction/sound", m1("0"), musicxml.ReasonNotYetImported),
				loss("notations/arpeggiate", v1("0"), musicxml.ReasonNowhereToMove),
			},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, []int{1}, fermataBars(t, onlyPart(t, res)), "the fermata at the right barline")
			},
		},
		{
			name: "repeats, endings, segno, coda: measures in the order of the file",
			doc:  docRepeats(),
			grid: grid4(4),
			events: [][]ev{{
				at("0/1", "C4", "w:1"), at("1/1", "C4", "w:1"), at("2/1", "C4", "w:1"), at("3/1", "C4", "w:1"),
			}},
			entries: []musicxml.Entry{
				loss("barline/repeat", m1("0"), 0),
				loss("barline/ending", m1("1"), 0),
				loss("barline/repeat", m1("1"), 0),
				loss("direction-type/segno", m2("0"), 0),
				loss("direction-type/coda", m2("0"), 0),
				loss("barline/segno", m2("1"), 0),
				loss("barline/coda", m2("1"), 0),
				loss("measure-style/measure-repeat", m3, 0),
				loss("measure-style/beat-repeat", m4, 0),
			},
		},
		{
			name: "staff-tuning and capo inside staff-details",
			doc:  docStaffTuning(),
			entries: []musicxml.Entry{
				loss("staff-details/staff-tuning", m1("0"), 0),
				loss("staff-details/capo", m1("0"), 0),
			},
		},
		{
			name: "offset, voice and staff of a direction give the place of its children",
			doc:  docDirectionOffsets(),
			entries: []musicxml.Entry{
				loss("direction-type/words", onStaff(v1("1/2"), 1), 0),
				loss("direction-type/words", m1("0"), 0),
				loss("direction-type/words", m1("1"), 0),
			},
		},
	})
}

// TestLayoutGivesNoEntries checks that layout gives no entries and that a
// document of transferred elements and layout gives an empty report
// (П-30, ТР-17).
func TestLayoutGivesNoEntries(t *testing.T) {
	t.Parallel()

	runResultCases(t, []resultCase{
		{
			name:    "notehead is not layout",
			doc:     docNotehead(),
			events:  [][]ev{{at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{loss("note/notehead", v1("0"), 0)},
		},
		{
			name:   "layout elements and attributes",
			doc:    docLayoutOnly(),
			events: [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "rest", "w:2")}},
		},
		{"КП-12", kp12(), nil, "", nil, nil, nil, nil},
		{"КП-14", kp14(), nil, "", nil, nil, nil, nil},
		{"КП-15", kp15(), nil, "", nil, nil, nil, nil},
		{"КП-36", kp36(), nil, "", nil, nil, nil, nil},
	})
}
