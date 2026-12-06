package musicxml_test

import (
	"math"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// markCase imports one document and checks a single part (events, sounds,
// fermatas at barlines) or the parts of several, and the report or a
// refusal. Fields left empty are not checked, except entries: nil means an
// empty report.
type markCase struct {
	name        string
	xd          xdoc
	doc         func(t *testing.T) gomusicxml.Document
	opts        []musicxml.Option
	events      [][]ev
	parts       [][][]ev
	sounds      []string
	fermataBars []int
	checkBars   bool
	entries     []musicxml.Entry
	refusal     error
	place       *musicxml.Place
	extra       func(t *testing.T, res *musicxml.Result)
}

func runMarkCases(t *testing.T, cases []markCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := tc.doc
			if doc == nil {
				doc = fromDoc(tc.xd)
			}
			res, err := musicxml.Import(doc(t), tc.opts...)
			if tc.refusal != nil {
				refusal := requireRefusal(t, res, err, tc.refusal)
				if tc.place != nil {
					assert.Equal(t, *tc.place, refusal.Place)
				}
				return
			}
			require.NoError(t, err)
			requireResult(t, res)
			if tc.events != nil || tc.sounds != nil || tc.checkBars {
				p := onlyPart(t, res)
				if tc.events != nil {
					assert.Equal(t, tc.events, allEvents(t, p), "events")
				}
				if tc.sounds != nil {
					assert.ElementsMatch(t, tc.sounds, soundsOf(t, p), "sounds")
				}
				if tc.checkBars {
					assert.Equal(t, tc.fermataBars, fermataBars(t, p), "fermatas at barlines")
				}
				assertNoteSources(t, p)
			}
			if tc.parts != nil {
				require.Len(t, res.Parts, len(tc.parts))
				for i, want := range tc.parts {
					if want == nil {
						continue // the events of this part are not checked
					}
					assert.Equal(t, want, allEvents(t, res.Parts[i]), "events of part %s", res.Parts[i].File.ID)
				}
			}
			assertEntries(t, tc.entries, res.Report)
			if tc.extra != nil {
				tc.extra(t, res)
			}
		})
	}
}

// withGraceAlter parses the document and sets the alter of its first grace
// note to a value that a text cannot carry.
func withGraceAlter(d xdoc, value float64) func(t *testing.T) gomusicxml.Document {
	return func(t *testing.T) gomusicxml.Document {
		t.Helper()
		doc, ok := gomusicxml.AsScorePartwise(decodeText(t, d.partwise()))
		require.True(t, ok)
		for _, content := range doc.Part[0].Measure[0].Content {
			if n := content.Note; n != nil && n.Grace != nil && n.Pitch != nil {
				n.Pitch.Alter = gomusicxml.Ptr(gomusicxml.Semitones(value))
				return doc
			}
		}
		require.FailNow(t, "the document has no grace note with a pitch in measure 1")
		return nil
	}
}

func g(start, what, dur string, marks ...string) ev {
	return atm(start, what, dur, strings.Join(append([]string{"grace"}, marks...), " "))
}

var fractional = []musicxml.Option{musicxml.WithMicrotones(musicxml.MicrotonesAlteration)}

func tieLoss(place musicxml.Place, reason musicxml.Reason) musicxml.Entry {
	return loss("note/tie", place, reason)
}

func graceLoss(place musicxml.Place, reason musicxml.Reason) musicxml.Entry {
	return loss("note/grace", place, reason)
}

func m2v1(offset string) musicxml.Place { return voiced(m2(offset), "1") }

func longBar(p musicxml.Place) musicxml.Entry {
	return conv("score/measure", musicxml.ConversionLongBar, p)
}

func inP2(p musicxml.Place) musicxml.Place { return inPart(p, "P2", 2) }

// fiveQuartersEvents are the events of the part of fiveQuarters: five
// quarters in bar 1 of 5/4, then a whole-measure rest in bar 2.
func fiveQuartersEvents() [][]ev {
	return [][]ev{{
		at("0/1", "C4", "w:4"), at("1/4", "C4", "w:4"), at("1/2", "C4", "w:4"), at("3/4", "C4", "w:4"),
		at("1/1", "C4", "w:4"), at("5/4", "rest", "m:1"),
	}}
}

// b1v1 is the place in bar 1 of P1, voice "1", of a refusal after the
// traversal: its bar is known (architecture 4.6).
func b1v1(offset string) *musicxml.Place {
	p := voiced(barPlace(1, "1", 1, offset), "1")
	return &p
}

// barlineEl is a barline with attributes and fermatas.
func barlineEl(attrs, fermatas string) string {
	return "<barline" + attrs + ">" + fermatas + "</barline>"
}

// TestMarksControlExamples checks КП-26б1…КП-26б46 of business-spec 36.3,
// each in its own subtest, and the empty report of ТР-17 on the examples
// that name it (ТР-13б, ТР-14б, ТР-15б, ТР-17).
func TestMarksControlExamples(t *testing.T) {
	t.Parallel()

	runMarkCases(t, markControlCases())
}

// TestTieRules checks the rules of ties beyond the control examples
// (П-25б1, П-25б2).
func TestTieRules(t *testing.T) {
	t.Parallel()

	runMarkCases(t, tieRuleCases())
}

// TestGraceNoteRules checks the rules of grace notes beyond the control
// examples (П-25б3…П-25б5).
func TestGraceNoteRules(t *testing.T) {
	t.Parallel()

	runMarkCases(t, graceNoteRuleCases())
}

// TestGraceChordAfterNote checks a note with grace and chord after a note
// that is not a grace note: a loss of note/grace with the reason "chord
// without first note" (П-25б5); the main events stay. The offset of its
// place is not checked: the requirements give the counter position, and
// the architecture gives the start of the chord for a note with chord.
func TestGraceChordAfterNote(t *testing.T) {
	t.Parallel()

	res := mustImportText(t, docGraceChordAfterNote().partwise())
	p := onlyPart(t, res)
	assert.Equal(t, [][]ev{{at("0/1", "C5", "w:2"), at("1/2", "D5", "w:2")}}, allEvents(t, p))

	entries := entriesOf(res.Report)
	require.Len(t, entries, 1)
	e := entries[0]
	assert.Equal(t, musicxml.EntryLoss, e.Kind)
	assert.Equal(t, element("note/grace"), e.Element)
	assert.Equal(t, musicxml.ReasonNoChordFirstNote, e.Reason)
	assert.Equal(t, musicxml.LevelMeasure, e.Place.Level)
	assert.Equal(t, 1, e.Place.Bar)
	assert.True(t, e.Place.HasVoice)
	assert.Equal(t, "1", e.Place.Voice)
}

// TestFermataRules checks fermatas of events and of barlines beyond the
// control examples (П-25б6, П-25б7, Д-7б3).
func TestFermataRules(t *testing.T) {
	t.Parallel()

	runMarkCases(t, fermataRuleCases())
}

// TestArpeggioRules checks arpeggios beyond the control examples (П-25б8).
func TestArpeggioRules(t *testing.T) {
	t.Parallel()

	runMarkCases(t, arpeggioRuleCases())
}

// TestMultimeasureRestRules checks rests of N measures beyond the control
// examples (П-25б9, Т-б3, Д-7б3).
func TestMultimeasureRestRules(t *testing.T) {
	t.Parallel()

	runMarkCases(t, multimeasureRestRuleCases())
}

// TestMarkRefusals checks the refusals about grace notes and their order
// (П-25б11, Т-б1, Т-б2).
func TestMarkRefusals(t *testing.T) {
	t.Parallel()

	runMarkCases(t, markRefusalCases())

	t.Run("Е-10 of the end of a part names its last measure", func(t *testing.T) {
		t.Parallel()
		res, err := importText(t, docHugePartBeforeGrace().partwise(), fractional...)
		refusal := requireRefusal(t, res, err, musicxml.ErrOutOfRange)
		assert.Equal(t, musicxml.LevelMeasure, refusal.Place.Level)
		assert.Equal(t, "P1", refusal.Place.PartID)
		assert.Equal(t, 5, refusal.Place.MeasureOrdinal)

		res, err = importText(t, docHugePartBeforeGrace().partwise())
		_ = requireRefusal(t, res, err, musicxml.ErrOutOfRange)
	})
	t.Run("without the long part the grace note of P2 refuses", func(t *testing.T) {
		t.Parallel()
		d := docHugePartBeforeGrace()
		d.parts[0].measures = d.parts[0].measures[:1]
		d.parts[0].measures[0] = bar1(wholeNote("C", 4))
		res, err := importText(t, d.partwise(), fractional...)
		refusal := requireRefusal(t, res, err, musicxml.ErrNoteNotAdmitted)
		assert.Equal(t, "P2", refusal.Place.PartID)
	})
	t.Run("Е-10 of the start of a bar belongs to that bar", func(t *testing.T) {
		t.Parallel()
		res, err := importText(t, hugeBars(false).partwise())
		refusal := requireRefusal(t, res, err, musicxml.ErrOutOfRange)
		assert.Equal(t, musicxml.LevelMeasure, refusal.Place.Level)
		assert.Equal(t, "P1", refusal.Place.PartID)
		assert.Equal(t, 6, refusal.Place.MeasureOrdinal, "the start of bar 6 is out of range")
	})
	t.Run("a grace note before the barline of a bar comes before Е-10 of the start of the next bar", func(t *testing.T) {
		t.Parallel()
		res, err := importText(t, hugeBars(true).partwise(), fractional...)
		refusal := requireRefusal(t, res, err, musicxml.ErrNoteNotAdmitted)
		p := refusal.Place
		assert.Equal(t, musicxml.LevelMeasure, p.Level)
		assert.Equal(t, "P1", p.PartID)
		assert.Equal(t, 1, p.PartOrdinal)
		assert.Equal(t, 5, p.MeasureOrdinal)
		assert.Equal(t, "5", p.MeasureNumber)
		assert.Equal(t, 5, p.Bar, "a refusal after the traversal knows its bar")
		assert.Equal(t, "1425"+strings.Repeat("0", 73)+"/1", p.Offset.String(), "the grace note stands at the end of bar 5")
		assert.True(t, p.HasVoice)
		assert.Equal(t, "1", p.Voice)
		assert.Zero(t, p.Staff)
	})
	t.Run("grace notes of two main notes: the refusal of the earlier main note", func(t *testing.T) {
		t.Parallel()
		res, err := importText(t, docGracesOfTwoMainNotes().partwise(), fractional...)
		refusal := requireRefusal(t, res, err, musicxml.ErrNoteNotAdmitted)
		assert.Equal(t, voiced(refusalPlace(1, "1", "0"), "2"), refusal.Place,
			"the main note E4 of the grace note of voice 2 stands before F4")
	})
}

// TestMarkEnumerations checks the values of Conversion and Reason added by
// 36.3: names, texts, validity and their order within the task; their
// numbers are not the contract (4.2).
func TestMarkEnumerations(t *testing.T) {
	t.Parallel()

	assert.True(t, musicxml.ConversionFermataShape.IsValid())
	assert.Equal(t, "fermata-shape-to-normal", musicxml.ConversionFermataShape.String())
	assert.Greater(t, musicxml.ConversionFermataShape, musicxml.ConversionHiddenRest)

	reasons := []struct {
		value musicxml.Reason
		text  string
	}{
		{musicxml.ReasonNoFreeEqualNote, "no-free-equal-note"},
		{musicxml.ReasonNoNextNote, "no-next-note"},
		{musicxml.ReasonTieWithoutStart, "tie-without-start"},
		{musicxml.ReasonNoWrittenDuration, "no-written-duration"},
	}
	previous := musicxml.ReasonNowhereToMove
	for _, r := range reasons {
		assert.True(t, r.value.IsValid(), r.text)
		assert.Equal(t, r.text, r.value.String())
		assert.Greater(t, r.value, previous, "the values of 36.3 follow in their order")
		previous = r.value
	}

	assert.False(t, musicxml.Conversion(200).IsValid())
	assert.Equal(t, "Conversion(invalid)", musicxml.Conversion(200).String())
	assert.False(t, musicxml.Reason(200).IsValid())
	assert.Equal(t, "Reason(invalid)", musicxml.Reason(200).String())
	assert.Equal(t, "not-yet-imported", musicxml.ReasonNotYetImported.String())
}

// markControlCases are the cases of TestMarksControlExamples.
func markControlCases() []markCase {
	return []markCase{
		// Ties.
		{
			name:   "КП-26б1 tie and tied across the barline",
			xd:     kp26b1(),
			events: [][]ev{{atm("0/1", "C4", "w:1", "ties=0"), at("1/1", "C4", "w:2"), at("3/2", "rest", "w:2")}},
			sounds: []string{"C4 0/1-3/2"},
		},
		{
			name:   "КП-26б2 chain of ties",
			xd:     kp26b2(),
			events: [][]ev{{atm("0/1", "C4", "w:4", "ties=0"), atm("1/4", "C4", "w:4", "ties=0"), at("1/2", "C4", "w:4"), at("3/4", "rest", "w:4")}},
			sounds: []string{"C4 0/1-3/4"},
		},
		{
			name:   "КП-26б3 tie of one note of a chord",
			xd:     kp26b3(),
			events: [][]ev{{atm("0/1", "C4 E4", "w:2", "ties=1"), at("1/2", "C4 E4", "w:2")}},
			sounds: []string{"E4 0/1-1/1", "C4 0/1-1/2", "C4 1/2-1/1"},
		},
		{
			name:   "КП-26б4 C sharp and D flat are not equal by record",
			xd:     kp26b4(),
			events: [][]ev{{at("0/1", "C(+1)4", "w:2"), at("1/2", "D(-1)4", "w:2")}},
			entries: []musicxml.Entry{
				tieLoss(v1("0"), musicxml.ReasonNoFreeEqualNote),
				tieLoss(v1("1/2"), musicxml.ReasonTieWithoutStart),
			},
		},
		{
			name:    "КП-26б5 tie into a rest",
			xd:      kp26b5a(),
			events:  [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "rest", "w:2")}},
			entries: []musicxml.Entry{tieLoss(v1("0"), musicxml.ReasonNoNextNote)},
		},
		{
			name:    "КП-26б5 tie at the end of the part",
			xd:      kp26b5b(),
			events:  [][]ev{{at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{tieLoss(v1("0"), musicxml.ReasonNoNextNote)},
		},
		{
			name: "КП-26б6 no tie between voices",
			xd:   kp26b6(),
			entries: []musicxml.Entry{
				tieLoss(v1("0"), musicxml.ReasonNoNextNote),
				tieLoss(voiced(m1("1/2"), "2"), musicxml.ReasonTieWithoutStart),
			},
		},
		{
			name:   "КП-26б7 tie into a gap",
			xd:     kp26b7(),
			events: [][]ev{{at("0/1", "C4", "w:4"), at("1/4", "rest", "v:1/4"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{
				tieLoss(v1("0"), musicxml.ReasonNoNextNote),
				conv("measure/note", musicxml.ConversionGapRest, v1("1/4")),
				tieLoss(v1("1/2"), musicxml.ReasonTieWithoutStart),
			},
		},
		{
			name:   "КП-26б8 tie past a grace note",
			xd:     kp26b8(),
			events: [][]ev{{atm("0/1", "C4", "w:2", "ties=0"), g("1/2", "D4", "w:8"), at("1/2", "C4", "w:2")}},
			sounds: []string{"C4 0/1-1/1"},
		},
		{
			name:   "КП-26б9 time-only of a tie and tied continue",
			xd:     kp26b9(),
			events: [][]ev{{atm("0/1", "C4", "w:2", "ties=0"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{
				loss("note/tie", v1("0"), 0, attr("time-only")),
				loss("notations/tied", v1("1/2"), 0),
			},
		},
		{
			name:    "КП-26б35 the tie of the main event takes the note before the tie of the grace note",
			xd:      kp26b35(),
			events:  [][]ev{{atm("0/1", "C5", "w:2", "ties=0"), g("1/2", "C5", "w:8"), at("1/2", "C5", "w:2")}},
			sounds:  []string{"C5 0/1-1/1"},
			entries: []musicxml.Entry{tieLoss(v1("1/2"), musicxml.ReasonNoFreeEqualNote)},
		},
		{
			name:   "КП-26б36 tie across a change of transposition, sounding",
			xd:     kp26b36(),
			events: [][]ev{{at("0/1", "C5", "w:2"), at("1/2", "B(-1)4", "w:2")}},
			entries: []musicxml.Entry{
				tieLoss(v1("0"), musicxml.ReasonNoFreeEqualNote),
				loss("attributes/transpose", m1("1/2"), 0, child("diatonic"), child("chromatic")),
				tieLoss(v1("1/2"), musicxml.ReasonTieWithoutStart),
			},
		},
		{
			name:    "КП-26б36 tie across a change of transposition, written",
			xd:      kp26b36(),
			opts:    []musicxml.Option{musicxml.WithPitchMode(musicxml.PitchWritten)},
			events:  [][]ev{{atm("0/1", "C5", "w:2", "ties=0"), at("1/2", "C5", "w:2")}},
			entries: []musicxml.Entry{loss("attributes/transpose", m1("1/2"), 0, child("diatonic"), child("chromatic"))},
		},

		// Grace notes.
		{
			name:    "КП-26б10 grace note with slash",
			xd:      kp26b10(),
			events:  [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{loss("note/grace", v1("0"), 0, attr("slash"))},
		},
		{
			name:    "КП-26б11 grace note without type",
			xd:      kp26b11(),
			events:  [][]ev{{at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), musicxml.ReasonNoWrittenDuration)},
		},
		{
			name:    "КП-26б12 grace note before a rest",
			xd:      kp26b12(),
			events:  [][]ev{{at("0/1", "rest", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), musicxml.ReasonNoNextNote)},
		},
		{
			name:   "КП-26б13 grace note before the barline",
			xd:     kp26b13(),
			events: [][]ev{{at("0/1", "C4", "w:1"), g("1/1", "D4", "w:8"), at("1/1", "E4", "w:1")}},
			extra: func(t *testing.T, res *musicxml.Result) {
				p := onlyPart(t, res)
				assert.Equal(t, []ev{at("0/1", "C4", "w:1"), g("1/1", "D4", "w:8")}, barEvents(t, p, 0, 1),
					"the grace note is written in bar 1")
				assert.Equal(t, []ev{at("1/1", "E4", "w:1")}, barEvents(t, p, 0, 2))
			},
		},
		{
			name:    "КП-26б14 grace note at the end of the part",
			xd:      kp26b14(),
			events:  [][]ev{{at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("1"), musicxml.ReasonNoNextNote)},
		},
		{
			name:   "КП-26б15 grace chord",
			xd:     kp26b15(),
			events: [][]ev{{g("0/1", "B4 D5", "w:8"), at("0/1", "C5", "w:1")}},
		},
		{
			name:   "КП-26б16 tie of a grace note",
			xd:     kp26b16(),
			events: [][]ev{{g("0/1", "C5", "w:16", "ties=0"), at("0/1", "C5", "w:1")}},
			sounds: []string{"C5 0/1-1/1"},
		},
		{
			name:   "КП-26б17 grace note without voice",
			xd:     kp26b17(),
			events: [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{
				counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 2),
			},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, []musicxml.VoiceSource{layer(1)}, sources(t, onlyPart(t, res)))
			},
		},
		{
			name:    "КП-26б18 two grace notes before one main note",
			xd:      kp26b18(),
			events:  [][]ev{{g("0/1", "A4", "w:16"), g("0/1", "B4", "w:16"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{loss("note/grace", v1("0"), 0, attr("steal-time-following"))},
		},
		{
			name:   "КП-26б37 fermata and arpeggio of a grace chord",
			xd:     kp26b37(),
			events: [][]ev{{g("0/1", "B4 D5", "w:8", "fermata", "arpeggio"), at("0/1", "C5", "w:1")}},
		},
		{
			name:    "КП-26б38 measure rest beside a grace note before the barline",
			xd:      kp26b38(),
			events:  [][]ev{{at("0/1", "rest", "w:1"), g("1/1", "D4", "w:8"), at("1/1", "E4", "w:1")}},
			entries: []musicxml.Entry{conv("note/rest", musicxml.ConversionMeasureRest, v1("0"))},
		},
		{
			name:  "КП-26б39 a longer bar of another part moves the main note",
			xd:    kp26b39(),
			parts: [][][]ev{{{at("0/1", "C4", "w:1"), at("5/4", "E4", "w:1")}}, fiveQuartersEvents()},
			entries: []musicxml.Entry{
				longBar(m1("0")),
				conv("score/measure", musicxml.ConversionIncompleteBar, m1("0")),
				graceLoss(v1("1"), musicxml.ReasonNoNextNote),
				longBar(inP2(m1("0"))),
			},
			extra: func(t *testing.T, res *musicxml.Result) {
				want := measure.MustNew(meter.FourFour()).MustWithLength(1, whole(5, 4), measure.AlignStart).
					MustWithBarCount(2).String()
				for _, p := range res.Parts {
					assert.Equal(t, want, gridText(p))
				}
			},
		},
		{
			name:  "КП-26б45 the measure rest stays a whole-measure rest when the grace note is not imported",
			xd:    kp26b45(),
			parts: [][][]ev{{{at("0/1", "rest", "m:1"), at("5/4", "E4", "w:1")}}, fiveQuartersEvents()},
			entries: []musicxml.Entry{
				longBar(m1("0")),
				graceLoss(v1("1"), musicxml.ReasonNoNextNote),
				longBar(inP2(m1("0"))),
			},
		},

		// Fermatas.
		{
			name:   "КП-26б19 fermata of a note and of a rest",
			xd:     kp26b19(),
			events: [][]ev{{atm("0/1", "C4", "w:2", "fermata"), atm("1/2", "rest", "w:2", "fermata")}},
		},
		{
			name:    "КП-26б20 fermata of another shape",
			xd:      kp26b20(),
			events:  [][]ev{{atm("0/1", "C4", "w:1", "fermata")}},
			entries: []musicxml.Entry{conv("notations/fermata", musicxml.ConversionFermataShape, v1("0"))},
		},
		{
			name:   "КП-26б21 fermata of a chord",
			xd:     kp26b21(),
			events: [][]ev{{atm("0/1", "C4 E4", "w:1", "fermata")}},
		},
		{
			name:        "КП-26б22 fermata at the right barline",
			xd:          kp26b22(),
			events:      [][]ev{{at("0/1", "C4", "w:1"), at("1/1", "D4", "w:1")}},
			checkBars:   true,
			fermataBars: []int{1},
			entries:     []musicxml.Entry{loss("barline/repeat", m1("1"), 0)},
		},
		{
			name:        "КП-26б23 fermata at the left barline of measure 2",
			xd:          kp26b23a(),
			checkBars:   true,
			fermataBars: []int{1},
		},
		{
			name:      "КП-26б23 fermata at the left barline of measure 1",
			xd:        kp26b23b(),
			checkBars: true,
			entries:   []musicxml.Entry{loss("barline/fermata", m1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name:      "КП-26б23 fermata at a middle barline",
			xd:        kp26b23c(),
			checkBars: true,
			entries:   []musicxml.Entry{loss("barline/fermata", m1("1/2"), musicxml.ReasonNowhereToMove)},
		},

		// Arpeggios.
		{
			name:   "КП-26б24 arpeggiate at every note of a chord",
			xd:     kp26b24(),
			events: [][]ev{{atm("0/1", "C4 E4 G4", "w:1", "arpeggio")}},
		},
		{
			name:    "КП-26б25 arpeggiate down at one note of a chord",
			xd:      kp26b25(),
			events:  [][]ev{{atm("0/1", "C4 E4", "w:1", "arpeggio")}},
			entries: []musicxml.Entry{loss("notations/arpeggiate", v1("0"), 0, attr("direction"))},
		},
		{
			name:    "КП-26б26 arpeggiate at a single note",
			xd:      kp26b26(),
			events:  [][]ev{{at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{loss("notations/arpeggiate", v1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name:   "КП-26б27 non-arpeggiate",
			xd:     kp26b27(),
			events: [][]ev{{at("0/1", "C4 E4", "w:1")}},
			entries: []musicxml.Entry{
				loss("notations/non-arpeggiate", v1("0"), 0),
				loss("notations/non-arpeggiate", v1("0"), 0),
			},
		},

		// Multimeasure rests.
		{
			name:   "КП-26б28 rest of three measures",
			xd:     kp26b28(),
			events: [][]ev{{at("0/1", "rest", "m:3"), at("3/1", "C4", "w:1")}},
			extra: func(t *testing.T, res *musicxml.Result) {
				p := onlyPart(t, res)
				assert.Empty(t, barEvents(t, p, 0, 2), "the bars of the span are empty")
				assert.Empty(t, barEvents(t, p, 0, 3))
			},
		},
		{
			name:    "КП-26б29 a note in the span",
			xd:      kp26b29(),
			events:  [][]ev{{at("0/1", "rest", "m:1"), at("1/1", "C4", "w:1"), at("2/1", "rest", "m:1")}},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name:    "КП-26б30 a change of meter in the span",
			xd:      kp26b30(),
			events:  [][]ev{{at("0/1", "rest", "m:1"), at("1/1", "rest", "m:1")}},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name:    "КП-26б31 not enough measures",
			xd:      kp26b31(),
			events:  [][]ev{{at("0/1", "rest", "m:1"), at("1/1", "rest", "m:1")}},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name:   "КП-26б32 fermata of the last rest",
			xd:     kp26b32a(),
			events: [][]ev{{atm("0/1", "rest", "m:2", "fermata")}},
		},
		{
			name:    "КП-26б32 fermata of the first rest",
			xd:      kp26b32b(),
			events:  [][]ev{{atm("0/1", "rest", "m:1", "fermata"), at("1/1", "rest", "m:1")}},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name:   "КП-26б33 notes in another voice",
			xd:     kp26b33(),
			events: [][]ev{{at("0/1", "rest", "m:2")}, {at("0/1", "C4", "w:1"), at("1/1", "D4", "w:1")}},
		},
		{
			name:    "КП-26б34 empty measures",
			xd:      kp26b34(),
			events:  [][]ev{{at("2/1", "C4", "w:1")}},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name:   "КП-26б40 number 1 and rests without staff",
			xd:     kp26b40("1"),
			events: [][]ev{{at("0/1", "rest", "m:2")}},
		},
		{
			name:    "КП-26б40 number 2 and rests without staff",
			xd:      kp26b40("2"),
			events:  [][]ev{{at("0/1", "rest", "m:1"), at("1/1", "rest", "m:1")}},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", onStaff(m1("0"), 2), musicxml.ReasonNowhereToMove)},
		},
		{
			name:    "КП-26б41 overlapping spans",
			xd:      kp26b41(),
			events:  [][]ev{{at("0/1", "rest", "m:2"), at("2/1", "rest", "m:1")}},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", m2("0"), musicxml.ReasonNowhereToMove)},
		},

		// Refusals about the pitch of a grace note.
		{
			name:    "КП-26б42 imported grace note not admitted: Е-9",
			xd:      kp26b42a(),
			opts:    fractional,
			refusal: musicxml.ErrNoteNotAdmitted,
			place:   placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:    "КП-26б42 grace note not imported: no refusal",
			xd:      kp26b42b(),
			opts:    fractional,
			events:  [][]ev{{at("0/1", "rest", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), musicxml.ReasonNoNextNote)},
		},
		{
			name:    "КП-26б43 a note of another voice earlier in the traversal: Е-5",
			xd:      kp26b43a(),
			opts:    fractional,
			refusal: musicxml.ErrInconsistent,
			place:   placeOf(voiced(refusalPlace(1, "1", "0"), "2")),
		},
		{
			name:    "КП-26б43 the grace note before the refusal of its main note: Е-9",
			xd:      kp26b43b(),
			opts:    fractional,
			refusal: musicxml.ErrNoteNotAdmitted,
			place:   placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:    "КП-26б44 grace note before the barline: Е-9 after the traversal",
			xd:      kp26b44a(),
			opts:    fractional,
			refusal: musicxml.ErrNoteNotAdmitted,
			place:   b1v1("1"),
		},
		{
			name:    "КП-26б44 a refusal of the traversal comes first",
			xd:      kp26b44b(),
			opts:    fractional,
			refusal: musicxml.ErrInconsistent,
			place:   placeOf(inPart(voiced(refusalPlace(2, "2", "0"), "1"), "P2", 2)),
		},
		{
			name:    "КП-26б46 only P2",
			xd:      kp26b46a(),
			opts:    fractional,
			refusal: musicxml.ErrNoteNotAdmitted,
			place:   placeOf(inPart(*b1v1("1"), "P2", 2)),
		},
		{
			name:    "КП-26б46 both parts: by parts",
			xd:      kp26b46b(),
			opts:    fractional,
			refusal: musicxml.ErrNoteNotAdmitted,
			place:   b1v1("1"),
		},
	}
}

// tieRuleCases are the cases of TestTieRules.
func tieRuleCases() []markCase {
	return []markCase{
		{
			name: "a bar lengthened by another part: the next event does not start at the end",
			xd:   docTieLongBar(),
			parts: [][][]ev{
				{{at("0/1", "C4", "w:1"), at("5/4", "C4", "w:1")}},
				fiveQuartersEvents(),
			},
			entries: []musicxml.Entry{
				conv("score/measure", musicxml.ConversionLongBar, m1("0")),
				conv("score/measure", musicxml.ConversionIncompleteBar, m1("0")),
				tieLoss(v1("0"), musicxml.ReasonNoNextNote),
				tieLoss(m2v1("0"), musicxml.ReasonTieWithoutStart),
				conv("score/measure", musicxml.ConversionLongBar, inPart(m1("0"), "P2", 2)),
			},
		},
		{
			name:    "a chord with a repeated note: the first free note is taken",
			xd:      docTieRepeatedNote(),
			events:  [][]ev{{atm("0/1", "C4 C4", "w:2", "ties=0"), at("1/2", "C4 E4", "w:2")}},
			entries: []musicxml.Entry{tieLoss(v1("0"), musicxml.ReasonNoFreeEqualNote)},
		},
		{
			name:   "tie and tied of one note: one tie, two losses",
			xd:     docTieAndTiedLost(),
			events: [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "rest", "w:2")}},
			entries: []musicxml.Entry{
				tieLoss(v1("0"), musicxml.ReasonNoNextNote),
				loss("notations/tied", v1("0"), musicxml.ReasonNoNextNote),
			},
		},
		{
			name:    "a tie into an empty measure",
			xd:      docTieIntoEmptyMeasure(),
			events:  [][]ev{{at("0/1", "C4", "w:1")}},
			entries: []musicxml.Entry{tieLoss(v1("0"), musicxml.ReasonNoNextNote)},
		},
		{
			name:    "a tie into a multimeasure rest",
			xd:      docTieIntoMultiRest(),
			events:  [][]ev{{at("0/1", "C4", "w:1"), at("1/1", "rest", "m:2")}},
			entries: []musicxml.Entry{tieLoss(v1("0"), musicxml.ReasonNoNextNote)},
		},
		{
			name:    "time-only at a taken end",
			xd:      docTimeOnlyAtEnd(),
			events:  [][]ev{{atm("0/1", "C4", "w:2", "ties=0"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{loss("note/tie", v1("1/2"), 0, attr("time-only"))},
		},
		{
			name:    "an end at the note of a grace note",
			xd:      docTieEndAtGrace(),
			events:  [][]ev{{at("0/1", "C4", "w:2"), g("1/2", "D4", "w:8"), at("1/2", "D4", "w:2")}},
			entries: []musicxml.Entry{tieLoss(v1("1/2"), musicxml.ReasonTieWithoutStart)},
		},
		{
			name:   "tie and tied of a rest",
			xd:     docTieOfRest(),
			events: [][]ev{{at("0/1", "rest", "w:2"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{
				tieLoss(v1("0"), 0),
				loss("notations/tied", v1("0"), 0),
			},
		},
	}
}

// graceNoteRuleCases are the cases of TestGraceNoteRules.
func graceNoteRuleCases() []markCase {
	return []markCase{
		{
			name:    "a single grace note with cue",
			xd:      docGraceCue(),
			events:  [][]ev{{at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), 0)},
		},
		{
			name:    "a single grace note without pitch",
			xd:      docGraceUnpitched(),
			events:  [][]ev{{at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), 0)},
		},
		{
			name:    "a single grace rest",
			xd:      docGraceRest(),
			events:  [][]ev{{at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), 0)},
		},
		{
			name:   "a grace note inside slash notation",
			xd:     docGraceInSlash(false),
			events: [][]ev{{at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{
				loss("measure-style/slash", m1("0"), 0),
				graceLoss(v1("0"), musicxml.ReasonConventionalPitch),
				loss("measure-style/slash", m1("0"), 0),
			},
		},
		{
			name:   "a grace chord inside slash notation",
			xd:     docGraceInSlash(true),
			events: [][]ev{{at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{
				loss("measure-style/slash", m1("0"), 0),
				graceLoss(v1("0"), musicxml.ReasonConventionalPitch),
				graceLoss(v1("0"), musicxml.ReasonConventionalPitch),
				loss("measure-style/slash", m1("0"), 0),
			},
		},
		{
			name: "the main note across the barline is found by voice, after another voice",
			xd:   docGraceAcrossOtherVoice(true),
			events: [][]ev{
				{at("0/1", "C4", "w:1"), g("1/1", "D4", "w:8"), at("1/1", "E4", "w:1")},
				{at("1/1", "G3", "w:1")},
			},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, []musicxml.VoiceSource{fromFile("1"), fromFile("2")}, sources(t, onlyPart(t, res)))
			},
		},
		{
			name: "the main note across the barline of its voice is not at the start of the bar",
			xd:   docGraceAcrossOtherVoice(false),
			events: [][]ev{
				{at("0/1", "C4", "w:1"), at("1/1", "rest", "v:1/4"), at("5/4", "E4", "w:2.")},
				{at("1/1", "G3", "w:1")},
			},
			entries: []musicxml.Entry{
				graceLoss(v1("1"), musicxml.ReasonNoNextNote),
				conv("measure/note", musicxml.ConversionGapRest, m2v1("0")),
			},
		},
		{
			name: "before the barline when the bar length is the same in two parts",
			xd:   xdoc{parts: []xpart{graceBeforeBarline("P1", ""), graceBeforeBarline("P2", "")}},
			parts: [][][]ev{
				{{at("0/1", "C4", "w:1"), g("1/1", "D4", "w:8"), at("1/1", "E4", "w:1")}},
				{{at("0/1", "C4", "w:1"), g("1/1", "D4", "w:8"), at("1/1", "E4", "w:1")}},
			},
		},
		{
			name:   "a note of a grace chord without type",
			xd:     onePart(bar1(grace("B", 4, "eighth"), grace("D", 5, "").withChord(), wholeNote("C", 5))),
			events: [][]ev{{g("0/1", "B4 D5", "w:8"), at("0/1", "C5", "w:1")}},
		},
		{
			name:    "a cue note of a grace chord",
			xd:      onePart(bar1(grace("B", 4, "eighth"), grace("D", 5, "eighth").withChord().asCue(), wholeNote("C", 5))),
			events:  [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), 0)},
		},
		{
			name: "a rest in a grace chord",
			xd: onePart(bar1(grace("B", 4, "eighth"),
				xnote{grace: "<grace/>", chord: true, rest: "<rest/>", typ: "eighth", voice: "1"}, wholeNote("C", 5))),
			events:  [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), 0)},
		},
		{
			name:   "a grace chord whose first note has no type",
			xd:     onePart(bar1(grace("B", 4, ""), grace("D", 5, "eighth").withChord(), wholeNote("C", 5))),
			events: [][]ev{{at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{
				graceLoss(v1("0"), musicxml.ReasonNoWrittenDuration),
				graceLoss(v1("0"), musicxml.ReasonNoWrittenDuration),
			},
		},
		{
			name:    "a note with chord without grace after a grace note",
			xd:      onePart(bar1(grace("B", 4, "eighth"), wholeNote("D", 5).withChord(), wholeNote("C", 5))),
			events:  [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{loss("measure/note", v1("0"), musicxml.ReasonNoChordFirstNote, child("pitch"), child("duration"), child("type"))},
			extra:   assertNotationFirstChordPair,
		},
		{
			name: "the main note is a cue note",
			xd:   onePart(bar1(grace("B", 4, "eighth"), wholeNote("C", 5).asCue())),
			entries: []musicxml.Entry{
				graceLoss(v1("0"), musicxml.ReasonNoNextNote),
				loss("note/cue", v1("0"), 0),
			},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, []musicxml.VoiceSource{unmatched()}, sources(t, onlyPart(t, res)))
			},
		},
		{
			name:    "the main note is in another voice",
			xd:      onePart(bar1(grace("B", 4, "eighth"), wholeNote("C", 5).withVoice("2"))),
			events:  [][]ev{{at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), musicxml.ReasonNoNextNote)},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, []musicxml.VoiceSource{fromFile("2")}, sources(t, onlyPart(t, res)))
			},
		},
		{
			name: "without voice before the barline: layer 1",
			xd: barsDoc(
				items(wholeNote("C", 4).withoutVoice(), grace("D", 4, "eighth").withoutVoice()),
				items(wholeNote("E", 4).withoutVoice())),
			events: [][]ev{{at("0/1", "C4", "w:1"), g("1/1", "D4", "w:8"), at("1/1", "E4", "w:1")}},
			entries: []musicxml.Entry{
				counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 3),
			},
		},
		{
			name: "every note of a grace chord without voice is counted",
			xd: onePart(bar1(grace("B", 4, "eighth").withoutVoice(),
				grace("D", 5, "eighth").withChord().withoutVoice(), wholeNote("C", 5).withoutVoice())),
			events: [][]ev{{g("0/1", "B4 D5", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{
				counted(conv("measure/note", musicxml.ConversionVoiceNotGiven, partPlace("P1", 1)), 3),
			},
		},
		{
			name:    "a gap before a grace note",
			xd:      onePart(bar1(forward("2", "1"), grace("D", 4, "eighth"), halfNote("C", 4))),
			events:  [][]ev{{at("0/1", "rest", "v:1/2"), g("1/2", "D4", "w:8"), at("1/2", "C4", "w:2")}},
			entries: []musicxml.Entry{conv("measure/note", musicxml.ConversionGapRest, v1("0"))},
		},
		{
			name: "the first appearance of a voice value is at a grace note",
			xd: onePart(bar1(grace("B", 4, "eighth").withVoice("2"), wholeNote("G", 3), backup("4"),
				wholeNote("C", 5).withVoice("2"))),
			events: [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}, {at("0/1", "G3", "w:1")}},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, []musicxml.VoiceSource{fromFile("2"), fromFile("1")}, sources(t, onlyPart(t, res)))
			},
		},
		{
			name:    "a hidden grace note",
			xd:      onePart(bar1(grace("B", 4, "eighth").withAttrs(` print-object="no"`), wholeNote("C", 5))),
			events:  [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{conv("measure/note", musicxml.ConversionHiddenNote, v1("0"))},
		},
		{
			name: "a duration of a grace note",
			xd: onePart(bar1(func() xnote {
				n := grace("B", 4, "eighth")
				n.duration = "1"
				return n
			}(), wholeNote("C", 5))),
			events:  [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{loss("note/duration", v1("0"), 0)},
		},
		{
			name:    "make-time of a grace note",
			xd:      onePart(bar1(pitched("B", 4, "", "eighth").asGrace(`<grace make-time="10"/>`), wholeNote("C", 5))),
			events:  [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{loss("note/grace", v1("0"), 0, attr("make-time"))},
		},
		{
			name:   "slash no of a grace note",
			xd:     onePart(bar1(pitched("B", 4, "", "eighth").asGrace(`<grace slash="no"/>`), wholeNote("C", 5))),
			events: [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
		},
		{
			name:   "a dotted grace note in a tuplet",
			xd:     onePart(bar1(grace("B", 4, "eighth").withDots(1).withTuplet(3, 2, ""), wholeNote("C", 5))),
			events: [][]ev{{g("0/1", "B4", "w:8.[3:2]"), at("0/1", "C5", "w:1")}},
		},
	}
}

// fermataRuleCases are the cases of TestFermataRules.
func fermataRuleCases() []markCase {
	return []markCase{
		{
			name:   "fermata of a whole-measure rest",
			xd:     onePart(bar1(mrest("4").withNotations("<fermata/>"))),
			events: [][]ev{{atm("0/1", "rest", "m:1", "fermata")}},
		},
		{
			name:   "two fermatas of one chord give one mark",
			xd:     onePart(bar1(wholeNote("C", 4).withNotations("<fermata/>"), wholeNote("E", 4).withChord().withNotations("<fermata/>"))),
			events: [][]ev{{atm("0/1", "C4 E4", "w:1", "fermata")}},
		},
		{
			name:   "normal shape gives no entry",
			xd:     onePart(bar1(wholeNote("C", 4).withNotations("<fermata>normal</fermata>"))),
			events: [][]ev{{atm("0/1", "C4", "w:1", "fermata")}},
		},
		{
			name:        "barline without location",
			xd:          barsDoc(items(wholeNote("C", 4), barlineEl("", "<fermata/>")), items(wholeNote("D", 4))),
			checkBars:   true,
			fermataBars: []int{1},
		},
		{
			name:        "two fermatas in one barline",
			xd:          barsDoc(items(wholeNote("C", 4), barlineEl(` location="right"`, `<fermata/><fermata type="inverted"/>`)), items(wholeNote("D", 4))),
			checkBars:   true,
			fermataBars: []int{1},
		},
		{
			name: "right and left barlines of one barline",
			xd: barsDoc(items(wholeNote("C", 4), barlineEl(` location="right"`, "<fermata/>")),
				items(barlineEl(` location="left"`, "<fermata/>"), wholeNote("D", 4))),
			checkBars:   true,
			fermataBars: []int{1},
		},
		{
			name: "after a pickup",
			xd: onePart(
				measureN("0", attributes(divisions("1"), timeSig("4", "4")), quarter("C", 4).String(),
					barlineEl(` location="right"`, "<fermata/>")).implicit(),
				meas("1", wholeNote("D", 4))),
			checkBars:   true,
			fermataBars: []int{0},
		},
		{
			name:        "at the last barline",
			xd:          onePart(bar1(wholeNote("C", 4), barlineEl(` location="right"`, "<fermata/>"))),
			checkBars:   true,
			fermataBars: []int{1},
		},
		{
			name:        "another shape at a barline",
			xd:          onePart(bar1(wholeNote("C", 4), barlineEl(` location="right"`, "<fermata>angled</fermata>"))),
			checkBars:   true,
			fermataBars: []int{1},
			entries:     []musicxml.Entry{conv("barline/fermata", musicxml.ConversionFermataShape, m1("1"))},
		},
	}
}

// arpeggioRuleCases are the cases of TestArpeggioRules.
func arpeggioRuleCases() []markCase {
	return []markCase{
		{
			name:    "arpeggiate at a single grace note",
			xd:      onePart(bar1(grace("B", 4, "eighth").withNotations("<arpeggiate/>"), wholeNote("C", 5))),
			events:  [][]ev{{g("0/1", "B4", "w:8"), at("0/1", "C5", "w:1")}},
			entries: []musicxml.Entry{loss("notations/arpeggiate", v1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name:    "arpeggiate at a rest",
			xd:      onePart(bar1(rest("4", "whole").withNotations("<arpeggiate/>"))),
			events:  [][]ev{{at("0/1", "rest", "w:1")}},
			entries: []musicxml.Entry{loss("notations/arpeggiate", v1("0"), 0)},
		},
		{
			name:   "direction up gives no entry",
			xd:     onePart(bar1(wholeNote("C", 4).withNotations(`<arpeggiate direction="up"/>`), wholeNote("E", 4).withChord())),
			events: [][]ev{{atm("0/1", "C4 E4", "w:1", "arpeggio")}},
		},
		{
			name:    "unbroken is a lost part",
			xd:      onePart(bar1(wholeNote("C", 4).withNotations(`<arpeggiate unbroken="yes"/>`), wholeNote("E", 4).withChord())),
			events:  [][]ev{{atm("0/1", "C4 E4", "w:1", "arpeggio")}},
			entries: []musicxml.Entry{loss("notations/arpeggiate", v1("0"), 0, attr("unbroken"))},
		},
	}
}

// multimeasureRestRuleCases are the cases of TestMultimeasureRestRules.
func multimeasureRestRuleCases() []markCase {
	return []markCase{
		{
			name:   "N = 1",
			xd:     onePart(bar1(multipleRest("1"), mrest("4"))),
			events: [][]ev{{at("0/1", "rest", "m:1")}},
		},
		{
			name: "a pickup in the span",
			xd: onePart(
				measureN("0", attributes(divisions("1"), timeSig("4", "4")), multipleRest("2"), mrest("1").String()).implicit(),
				meas("1", mrest("4"))),
			events: [][]ev{{at("0/1", "rest", "m:2")}},
			extra: func(t *testing.T, res *musicxml.Result) {
				assert.Equal(t, measure.MustNew(meter.FourFour()).MustWithPickup(whole(1, 4)).MustWithBarCount(1).String(),
					gridText(onlyPart(t, res)))
			},
		},
		{
			name:    "a bar of explicit length in the span",
			xd:      barsDoc(items(multipleRest("2"), mrest("4")), items(mrest("5"))),
			events:  [][]ev{{at("0/1", "rest", "m:2")}},
			entries: []musicxml.Entry{conv("score/measure", musicxml.ConversionLongBar, m2("0"))},
		},
		{
			name: "C and 4/4 are different meters",
			xd: onePart(
				bar1(multipleRest("2"), mrest("4")),
				measureN("2", attributes(`<time symbol="common"><beats>4</beats><beat-type>4</beat-type></time>`), mrest("4").String())),
			events:  [][]ev{{at("0/1", "rest", "m:1"), at("1/1", "rest", "m:1")}},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNowhereToMove)},
		},
		{
			name: "number and the staff of the rests",
			xd: onePart(
				measureN("1", attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>",
					`<measure-style number="2"><multiple-rest>2</multiple-rest></measure-style>`), mrest("4").withStaff("2").String()),
				meas("2", mrest("4").withStaff("2"))),
			events: [][]ev{{at("0/1", "rest", "m:2")}},
		},
	}
}

// markRefusalCases are the cases of TestMarkRefusals.
func markRefusalCases() []markCase {
	return []markCase{
		{
			name:    "Е-11 of the tuplet of an imported grace note",
			xd:      docGraceWrongTuplet(),
			refusal: musicxml.ErrRejected,
			place:   placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:    "Е-10 of the end of a part before the refusals of grace notes of later parts",
			xd:      docHugePartBeforeGrace(),
			opts:    fractional,
			refusal: musicxml.ErrOutOfRange,
		},
		{
			// Only staff 2 of the grace note is transposed: the main note on
			// staff 1 cannot give the refusal.
			name:    "Е-10 of an imported grace note in the bar of its main note",
			xd:      docHugeGraceSameBar(),
			refusal: musicxml.ErrOutOfRange,
			place:   placeOf(onStaff(voiced(refusalPlace(1, "1", "0"), "1"), 2)),
		},
		{
			name:    "Е-10 of an imported grace note before the barline",
			xd:      docHugeGraceBeforeBarline(),
			refusal: musicxml.ErrOutOfRange,
			place:   placeOf(onStaff(voiced(barPlace(1, "1", 1, "1"), "1"), 2)),
		},
		{
			name:    "no refusal of a grace note that is not imported: non-finite alter",
			doc:     withGraceAlter(kp26b42b(), math.NaN()),
			events:  [][]ev{{at("0/1", "rest", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), musicxml.ReasonNoNextNote)},
		},
		{
			name:    "no refusal of a grace note that is not imported: a wrong tuplet",
			xd:      onePart(bar1(grace("C", 5, "eighth").withTuplet(0, 1, ""), rest("4", "whole"))),
			events:  [][]ev{{at("0/1", "rest", "w:1")}},
			entries: []musicxml.Entry{graceLoss(v1("0"), musicxml.ReasonNoNextNote)},
		},
		{
			name:    "Е-5 of a non-finite alter of an imported grace note at its main note",
			doc:     withGraceAlter(onePart(bar1(grace("C", 5, "eighth"), wholeNote("D", 5))), math.NaN()),
			refusal: musicxml.ErrInconsistent,
			place:   placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:    "a measure rest made ordinary by a grace note before the barline: refusal of its written value",
			xd:      docOrdinaryRestWithWrongTuplet(),
			refusal: musicxml.ErrRejected,
			place:   placeOf(voiced(barPlace(1, "1", 1, "0"), "1")),
		},
	}
}

// markCaseDocuments are the documents given in the case tables of the
// marks tests, so that TestFixturesDecode and TestDeterminism check them.
func markCaseDocuments() []namedDocument {
	tables := []struct {
		name  string
		cases []markCase
	}{
		{"marks", markControlCases()},
		{"ties", tieRuleCases()},
		{"grace notes", graceNoteRuleCases()},
		{"fermatas", fermataRuleCases()},
		{"arpeggios", arpeggioRuleCases()},
		{"multimeasure rests", multimeasureRestRuleCases()},
		{"mark refusals", markRefusalCases()},
	}
	var docs []namedDocument
	for _, table := range tables {
		for _, tc := range table.cases {
			if len(tc.xd.parts) > 0 {
				docs = append(docs, namedDocument{name: table.name + ": " + tc.name, doc: tc.xd})
			}
		}
	}
	return docs
}
