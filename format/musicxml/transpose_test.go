package musicxml_test

import (
	"math"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// modeOutcome is the expected outcome of an import in one pitch mode:
// either a refusal with its place, or the events and the applied pitch
// modes of the parts and the report.
type modeOutcome struct {
	events  [][][]ev // per part, per voice
	modes   []musicxml.PitchMode
	entries []musicxml.Entry
	refusal error
	place   musicxml.Place
}

// one is the outcome of a single part.
func one(mode musicxml.PitchMode, events [][]ev, entries ...musicxml.Entry) modeOutcome {
	return modeOutcome{events: [][][]ev{events}, modes: []musicxml.PitchMode{mode}, entries: entries}
}

func refused(kind error, place musicxml.Place) modeOutcome {
	return modeOutcome{refusal: kind, place: place}
}

// transposeCase imports one document in both pitch modes: without Н-а and
// with PitchSounding (sounding), and with PitchWritten (written).
type transposeCase struct {
	name     string
	doc      func(t *testing.T) gomusicxml.Document
	opts     func(t *testing.T) []musicxml.Option
	sounding modeOutcome
	written  modeOutcome
}

func fromDoc(d xdoc) func(t *testing.T) gomusicxml.Document {
	return func(t *testing.T) gomusicxml.Document {
		t.Helper()
		return decodeText(t, d.partwise())
	}
}

// withChromatic parses the document and sets the chromatic of its first
// transpose to a value that a text cannot carry.
func withChromatic(d xdoc, value float64) func(t *testing.T) gomusicxml.Document {
	return func(t *testing.T) gomusicxml.Document {
		t.Helper()
		doc, ok := gomusicxml.AsScorePartwise(decodeText(t, d.partwise()))
		require.True(t, ok)
		for _, content := range doc.Part[0].Measure[0].Content {
			if content.Attributes != nil && len(content.Attributes.Transpose) > 0 {
				content.Attributes.Transpose[0].Chromatic = gomusicxml.Semitones(value)
				return doc
			}
		}
		require.FailNow(t, "the document has no transpose in measure 1")
		return nil
	}
}

func runTransposeCases(t *testing.T, cases []transposeCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runs := []struct {
				name string
				opts []musicxml.Option
				want modeOutcome
			}{
				{"no pitch mode", nil, tc.sounding},
				{"sounding", []musicxml.Option{musicxml.WithPitchMode(musicxml.PitchSounding)}, tc.sounding},
				{"written", []musicxml.Option{musicxml.WithPitchMode(musicxml.PitchWritten)}, tc.written},
			}
			for _, run := range runs {
				t.Run(run.name, func(t *testing.T) {
					t.Parallel()
					opts := run.opts
					if tc.opts != nil {
						opts = append(append([]musicxml.Option(nil), opts...), tc.opts(t)...)
					}
					res, err := musicxml.Import(tc.doc(t), opts...)
					checkModeOutcome(t, run.want, res, err)
				})
			}
		})
	}
}

func checkModeOutcome(t *testing.T, want modeOutcome, res *musicxml.Result, err error) {
	t.Helper()
	if want.refusal != nil {
		refusal := requireRefusal(t, res, err, want.refusal)
		assert.Equal(t, want.place, refusal.Place)
		if want.refusal == musicxml.ErrNoteNotAdmitted {
			assert.Error(t, refusal.Cause, "Е-9 carries the original error")
		}
		return
	}
	require.NoError(t, err)
	requireResult(t, res)
	require.Len(t, res.Parts, len(want.modes))
	for i, p := range res.Parts {
		assert.Equal(t, want.modes[i], p.PitchMode, "applied pitch mode of part %s", p.File.ID)
		assert.Equal(t, want.events[i], allEvents(t, p), "events of part %s", p.File.ID)
		assertNoteSources(t, p)
	}
	// Exact residual fields are checked by TestNotationReportTransposeComponents.
	// These musical scenarios retain exact reasons, places, counts and order.
	actual := entriesOf(res.Report)
	for i := range actual {
		if actual[i].Element == element("attributes/transpose") {
			require.NotEmpty(t, actual[i].Components)
			assertCanonicalReportComponents(t, actual[i].Components)
			for _, c := range actual[i].Components {
				assert.False(t, c.Attribute)
				assert.False(t, c.Text)
				assert.Contains(t, []string{"diatonic", "chromatic", "octave-change", "double"}, c.Name)
			}
			actual[i].Components = nil
		}
	}
	expected := want.entries
	if expected == nil {
		expected = []musicxml.Entry{}
	}
	assert.Equal(t, expected, actual)
	assert.Equal(t, len(expected), res.Report.Len())
}

const (
	sounding = musicxml.PitchSounding
	written  = musicxml.PitchWritten
)

// trLoss specifies the transpose loss locus and reason; exact Components are
// checked independently by TestNotationReportTransposeComponents (36.10 §4.1).
func trLoss(place musicxml.Place, reason musicxml.Reason) musicxml.Entry {
	return loss("attributes/transpose", place, reason)
}

func notApplied(place musicxml.Place) musicxml.Entry {
	return trLoss(place, musicxml.ReasonTranspositionNotApplied)
}

func whole1(what string) [][]ev { return [][]ev{{at("0/1", what, "w:1")}} }

// TestTranspositionControlExamples checks КП-28, КП-28а…КП-28р and КП-43а
// of business-spec 36.5, each in both pitch modes (ТР-13а, ТР-16а).
func TestTranspositionControlExamples(t *testing.T) {
	t.Parallel()

	quarterTones := func(t *testing.T) []musicxml.Option {
		inst := quarterToneInstrument(t)
		return []musicxml.Option{
			musicxml.WithMicrotones(musicxml.MicrotonesAlteration),
			musicxml.WithInstruments(func(musicxml.FilePart) (*instrument.Instrument, error) { return inst, nil }),
		}
	}
	p2 := func(p musicxml.Place) musicxml.Place { return inPart(p, "P2", 2) }

	runTransposeCases(t, []transposeCase{
		{
			name:     "КП-28 (−1, −2): B flat 4 by sounding, C5 as written",
			doc:      fromDoc(kp28()),
			sounding: one(sounding, whole1("B(-1)4"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "КП-28а (−1, −2, −1): B flat 3",
			doc:      fromDoc(kp28a()),
			sounding: one(sounding, whole1("B(-1)3"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "КП-28б (−4, −7): F4 and B4",
			doc:      fromDoc(kp28b()),
			sounding: one(sounding, [][]ev{{at("0/1", "F4", "w:2"), at("1/2", "B4", "w:2")}}, trLoss(m1("0"), 0)),
			written:  one(written, [][]ev{{at("0/1", "C5", "w:2"), at("1/2", "F(+1)5", "w:2")}}, trLoss(m1("0"), 0)),
		},
		{
			name:     "КП-28в (−5, −9): E flat 4",
			doc:      fromDoc(kp28c()),
			sounding: one(sounding, whole1("E(-1)4"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "КП-28г chromatic −2 without diatonic: not applicable",
			doc:      fromDoc(kp28d()),
			sounding: one(written, whole1("C5"), notApplied(m1("0"))),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "КП-28д chromatic −12 without diatonic: an octave down",
			doc:      fromDoc(kp28e()),
			sounding: one(sounding, whole1("C4"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name: "КП-28е a change of transposition in measure 2",
			doc:  fromDoc(kp28f()),
			sounding: one(sounding, [][]ev{{at("0/1", "B(-1)4", "w:1"), at("1/1", "C5", "w:1")}},
				trLoss(m1("0"), 0), trLoss(m2("0"), 0)),
			written: one(written, [][]ev{{at("0/1", "C5", "w:1"), at("1/1", "C5", "w:1")}},
				trLoss(m1("0"), 0), trLoss(m2("0"), 0)),
		},
		{
			name: "КП-28ж a transposition of staff 2 only",
			doc:  fromDoc(kp28g()),
			sounding: one(sounding, [][]ev{{at("0/1", "C5", "w:1")}, {at("0/1", "B(-1)4", "w:1")}},
				trLoss(onStaff(m1("0"), 2), 0)),
			written: one(written, [][]ev{{at("0/1", "C5", "w:1")}, {at("0/1", "C5", "w:1")}},
				trLoss(onStaff(m1("0"), 2), 0)),
		},
		{
			name:     "КП-28з every note of a chord",
			doc:      fromDoc(kp28h()),
			sounding: one(sounding, whole1("B(-1)4 D5"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5 E5"), trLoss(m1("0"), 0)),
		},
		{
			name: "КП-28и correction in cents stays: B flat 3 +50, not B3 −50",
			doc:  fromDoc(kp28i()),
			sounding: one(sounding, whole1("B(-1)3{50}"),
				trLoss(m1("0"), 0), conv("note/pitch", musicxml.ConversionMicrotoneCents, v1("0"))),
			written: one(written, whole1("C4{50}"),
				trLoss(m1("0"), 0), conv("note/pitch", musicxml.ConversionMicrotoneCents, v1("0"))),
		},
		{
			name:     "КП-28и fractional alteration: B with −1/2 in octave 3",
			doc:      fromDoc(kp28i()),
			opts:     quarterTones,
			sounding: one(sounding, whole1("B(-1/2)3"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C(+1/2)4"), trLoss(m1("0"), 0)),
		},
		{
			name: "КП-28к concert score with an octave transposition",
			doc:  fromDoc(kp28k()),
			sounding: one(sounding, whole1("C4"),
				trLoss(m1("0"), 0)),
			written: one(written, whole1("C5"),
				trLoss(m1("0"), 0)),
		},
		{
			name:     "КП-28л concert score with (−1, −2): Е-5 in both modes",
			doc:      fromDoc(kp28l()),
			sounding: refused(musicxml.ErrInconsistent, refusalPlace(1, "1", "0")),
			written:  refused(musicxml.ErrInconsistent, refusalPlace(1, "1", "0")),
		},
		{
			name: "КП-28м an inapplicable transposition leaves only its part as written",
			doc:  fromDoc(kp28m()),
			sounding: modeOutcome{
				events:  [][][]ev{whole1("C5"), whole1("E(-1)4")},
				modes:   []musicxml.PitchMode{written, sounding},
				entries: []musicxml.Entry{notApplied(m1("0")), trLoss(p2(m1("0")), 0)},
			},
			written: modeOutcome{
				events:  [][][]ev{whole1("C5"), whole1("C5")},
				modes:   []musicxml.PitchMode{written, written},
				entries: []musicxml.Entry{trLoss(m1("0"), 0), trLoss(p2(m1("0")), 0)},
			},
		},
		{
			name:     "КП-28н no transpose",
			doc:      fromDoc(kp28n()),
			sounding: one(sounding, whole1("C5")),
			written:  one(written, whole1("C5")),
		},
		{
			name:     "КП-28о a transposition in the middle of the measure",
			doc:      fromDoc(kp28o()),
			sounding: one(sounding, [][]ev{{at("0/1", "C5", "w:2"), at("1/2", "B(-1)4", "w:2")}}, trLoss(m1("1/2"), 0)),
			written:  one(written, [][]ev{{at("0/1", "C5", "w:2"), at("1/2", "C5", "w:2")}}, trLoss(m1("1/2"), 0)),
		},
		{
			name:     "КП-28п (−1, −12): not applicable",
			doc:      fromDoc(kp28p()),
			sounding: one(written, whole1("C5"), notApplied(m1("0"))),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name: "КП-28р the pitch of a grace note is transposed too",
			doc:  fromDoc(kp28r()),
			sounding: one(sounding, [][]ev{{atm("0/1", "B(-1)4", "w:8", "grace"), at("0/1", "B(-1)4", "w:1")}},
				trLoss(m1("0"), 0)),
			written: one(written, [][]ev{{atm("0/1", "C5", "w:8", "grace"), at("0/1", "C5", "w:1")}},
				trLoss(m1("0"), 0)),
		},
		{
			name:     "КП-43а concert-score presence is retained",
			doc:      fromDoc(kp43()),
			sounding: one(sounding, whole1("C4")),
			written:  one(written, whole1("C4")),
		},
	})
}

// TestTranspositionRespelling checks the sounding note of П-26б: letters,
// octaves across B–C, alterations and corrections in cents.
func TestTranspositionRespelling(t *testing.T) {
	t.Parallel()

	letters := func(texts ...string) [][]ev {
		starts := []string{"0/1", "1/4", "1/2", "3/4", "1/1", "5/4", "3/2"}
		out := make([]ev, len(texts))
		for i, text := range texts {
			out[i] = at(starts[i], text, "w:4")
		}
		return [][]ev{out}
	}

	runTransposeCases(t, []transposeCase{
		{
			name:     "all seven letters up a major second, across B–C",
			doc:      fromDoc(docAllLettersUp()),
			sounding: one(sounding, letters("D4", "E4", "F(+1)4", "G4", "A4", "B4", "C(+1)5"), trLoss(m1("0"), 0)),
			written:  one(written, letters("C4", "D4", "E4", "F4", "G4", "A4", "B4"), trLoss(m1("0"), 0)),
		},
		{
			name:     "all seven letters down a major second, across C–B",
			doc:      fromDoc(docAllLettersDown()),
			sounding: one(sounding, letters("B(-1)4", "C5", "D5", "E(-1)5", "F5", "G5", "A5"), trLoss(m1("0"), 0)),
			written:  one(written, letters("C5", "D5", "E5", "F5", "G5", "A5", "B5"), trLoss(m1("0"), 0)),
		},
		{
			name: "double accidentals after respelling",
			doc:  fromDoc(docDoubleAccidentals()),
			sounding: one(sounding, [][]ev{{at("0/1", "B(-2)4", "w:2"), at("1/2", "C(+2)5", "w:2")}},
				trLoss(m1("0"), 0), trLoss(m1("1/2"), 0)),
			written: one(written, [][]ev{{at("0/1", "C(-1)5", "w:2"), at("1/2", "B(+1)4", "w:2")}},
				trLoss(m1("0"), 0), trLoss(m1("1/2"), 0)),
		},
		{
			name:     "two octaves and a second down",
			doc:      fromDoc(docOctavesDown()),
			sounding: one(sounding, whole1("B(-1)2"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "diminished second down: alteration changes by −2 at most, applicable",
			doc:      fromDoc(docDiminishedSecondDown()),
			sounding: one(sounding, whole1("B(-2)4"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "an octave and a second up",
			doc:      fromDoc(docOctavesUp()),
			sounding: one(sounding, whole1("D5"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C4"), trLoss(m1("0"), 0)),
		},
		{
			name:     "augmented second: alteration changes by 2 at most, applicable",
			doc:      fromDoc(docAugmentedSecond()),
			sounding: one(sounding, whole1("D(+1)5"), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
	})
}

// TestTranspositionInForce checks which transpose acts on a note (П-26а):
// order of the score, staves, several transposes at one position and the
// following measures.
func TestTranspositionInForce(t *testing.T) {
	t.Parallel()

	m3 := barPlace(3, "3", 3, "0")

	runTransposeCases(t, []transposeCase{
		{
			name:     "a transpose after a backup acts on an earlier note at the same position",
			doc:      fromDoc(docTransposeAfterBackup()),
			sounding: one(sounding, [][]ev{{at("0/1", "B(-1)4", "w:1")}, {at("0/1", "B(-1)4", "w:1")}}, trLoss(m1("0"), 0)),
			written:  one(written, [][]ev{{at("0/1", "C5", "w:1")}, {at("0/1", "C5", "w:1")}}, trLoss(m1("0"), 0)),
		},
		{
			name:     "two transposes in one attributes: the last acts",
			doc:      fromDoc(docTwoTransposesInOneAttributes()),
			sounding: one(sounding, whole1("E(-1)4"), trLoss(m1("0"), 0), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0), trLoss(m1("0"), 0)),
		},
		{
			name:     "two transposes at one position in two attributes: the last acts",
			doc:      fromDoc(docTwoTransposesAtOnePosition()),
			sounding: one(sounding, whole1("E(-1)4"), trLoss(m1("0"), 0), trLoss(m1("0"), 0)),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0), trLoss(m1("0"), 0)),
		},
		{
			name:     "a note without staff is on staff 1",
			doc:      fromDoc(docStaffOneWithoutStaff()),
			sounding: one(sounding, whole1("B(-1)4"), trLoss(onStaff(m1("0"), 1), 0)),
			written:  one(written, whole1("C5"), trLoss(onStaff(m1("0"), 1), 0)),
		},
		{
			name:     "a transpose of staff 2 does not act on a note without staff",
			doc:      fromDoc(docStaffTwoWithoutStaff()),
			sounding: one(sounding, whole1("C5"), trLoss(onStaff(m1("0"), 2), 0)),
			written:  one(written, whole1("C5"), trLoss(onStaff(m1("0"), 2), 0)),
		},
		{
			name: "a transpose without number replaces the transpose of a staff",
			doc:  fromDoc(docAllStavesAfterOne()),
			sounding: one(sounding, [][]ev{{at("0/1", "B(-1)4", "w:1")}, {at("0/1", "B(-1)4", "w:1")}},
				trLoss(onStaff(m1("0"), 2), 0), trLoss(m1("0"), 0)),
			written: one(written, [][]ev{{at("0/1", "C5", "w:1")}, {at("0/1", "C5", "w:1")}},
				trLoss(onStaff(m1("0"), 2), 0), trLoss(m1("0"), 0)),
		},
		{
			name: "a transpose of a staff after a transpose without number",
			doc:  fromDoc(docOneAfterAllStaves()),
			sounding: one(sounding, [][]ev{{at("0/1", "B(-1)4", "w:1")}, {at("0/1", "E(-1)4", "w:1")}},
				trLoss(m1("0"), 0), trLoss(onStaff(m1("0"), 2), 0)),
			written: one(written, [][]ev{{at("0/1", "C5", "w:1")}, {at("0/1", "C5", "w:1")}},
				trLoss(m1("0"), 0), trLoss(onStaff(m1("0"), 2), 0)),
		},
		{
			name: "a transposition acts in the following measures until the next",
			doc:  fromDoc(docTransposeContinues()),
			sounding: one(sounding, [][]ev{{at("0/1", "B(-1)4", "w:1"), at("1/1", "B(-1)4", "w:1"), at("2/1", "E(-1)4", "w:1")}},
				trLoss(m1("0"), 0), trLoss(m3, 0)),
			written: one(written, [][]ev{{at("0/1", "C5", "w:1"), at("1/1", "C5", "w:1"), at("2/1", "C5", "w:1")}},
				trLoss(m1("0"), 0), trLoss(m3, 0)),
		},
	})
}

// TestInapplicableTransposition checks П-26в, Р-24в, Р-24к and Т-1: the
// whole part stays as written, every transpose of it has the reason, and
// in the written mode no transpose has a reason.
func TestInapplicableTransposition(t *testing.T) {
	t.Parallel()

	m3 := barPlace(3, "3", 3, "0")
	allC5 := [][]ev{{at("0/1", "C5", "w:1"), at("1/1", "C5", "w:1"), at("2/1", "C5", "w:1")}}

	runTransposeCases(t, []transposeCase{
		{
			name:     "fractional chromatic",
			doc:      fromDoc(docFractionalChromatic()),
			sounding: one(written, whole1("C5"), notApplied(m1("0"))),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "chromatic NaN without concert-score: not applicable, not Е-5",
			doc:      withChromatic(kp28(), math.NaN()),
			sounding: one(written, whole1("C5"), notApplied(m1("0"))),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "chromatic +Inf without concert-score: not applicable, not Е-5",
			doc:      withChromatic(kp28(), math.Inf(1)),
			sounding: one(written, whole1("C5"), notApplied(m1("0"))),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "alteration would change by 3: not applicable",
			doc:      fromDoc(docSecondOfFour()),
			sounding: one(written, whole1("C5"), notApplied(m1("0"))),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "alteration would change by −3: not applicable",
			doc:      fromDoc(docSecondOfFourDown()),
			sounding: one(written, whole1("C5"), notApplied(m1("0"))),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "an inapplicable transpose in the last measure keeps the first measures as written",
			doc:      fromDoc(docLateInapplicable()),
			sounding: one(written, allC5, notApplied(m1("0")), notApplied(m3)),
			written:  one(written, allC5, trLoss(m1("0"), 0), trLoss(m3, 0)),
		},
		{
			name:     "an inapplicable transpose overridden at the same position still counts",
			doc:      fromDoc(docInapplicableOverridden()),
			sounding: one(written, whole1("C5"), notApplied(m1("0")), notApplied(m1("0"))),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0), trLoss(m1("0"), 0)),
		},
	})
}

// TestConcertScore checks П-26г, П-26е and Т-1 for concert scores.
func TestConcertScore(t *testing.T) {
	t.Parallel()

	runTransposeCases(t, []transposeCase{
		{
			name:     "Е-5 names the staff of the transpose",
			doc:      fromDoc(docConcertStaffTwo()),
			sounding: refused(musicxml.ErrInconsistent, onStaff(refusalPlace(1, "1", "0"), 2)),
			written:  refused(musicxml.ErrInconsistent, onStaff(refusalPlace(1, "1", "0"), 2)),
		},
		{
			// КП-28к has diatonic 0, so only the chromatic can be non-zero.
			name:     "chromatic NaN of an octave transposition is not zero: Е-5",
			doc:      withChromatic(kp28k(), math.NaN()),
			sounding: refused(musicxml.ErrInconsistent, refusalPlace(1, "1", "0")),
			written:  refused(musicxml.ErrInconsistent, refusalPlace(1, "1", "0")),
		},
		{
			name:     "chromatic +Inf of an octave transposition is not zero: Е-5",
			doc:      withChromatic(kp28k(), math.Inf(1)),
			sounding: refused(musicxml.ErrInconsistent, refusalPlace(1, "1", "0")),
			written:  refused(musicxml.ErrInconsistent, refusalPlace(1, "1", "0")),
		},
		{
			name:     "for-part is a loss without reason",
			doc:      fromDoc(docForPart()),
			sounding: one(sounding, whole1("C5"), loss("attributes/for-part", m1("0"), 0)),
			written:  one(written, whole1("C5"), loss("attributes/for-part", m1("0"), 0)),
		},
	})
}

// TestTranspositionRefusals checks П-26ж: Е-9 for the pitch that enters
// the part, Е-10 for the octave of the sounding note, and their order (П-34).
func TestTranspositionRefusals(t *testing.T) {
	t.Parallel()

	note0 := voiced(refusalPlace(1, "1", "0"), "1")
	runTransposeCases(t, []transposeCase{
		{
			name:     "only the written pitch is expressible: Е-9 by sounding",
			doc:      fromDoc(docSoundingNotExpressible()),
			sounding: refused(musicxml.ErrNoteNotAdmitted, note0),
			written:  one(written, whole1("C(+2)5"), trLoss(m1("0"), 0)),
		},
		{
			name:     "only the sounding pitch is expressible: Е-9 as written",
			doc:      fromDoc(docWrittenNotExpressible()),
			sounding: one(sounding, whole1("C(+1)5"), trLoss(m1("0"), 0)),
			written:  refused(musicxml.ErrNoteNotAdmitted, note0),
		},
		{
			name:     "Е-9 of a note before the refusal of the next element",
			doc:      fromDoc(docNotExpressibleBeforeMissingDuration()),
			sounding: refused(musicxml.ErrNoteNotAdmitted, note0),
			written:  refused(musicxml.ErrInconsistent, voiced(refusalPlace(1, "1", "1/2"), "1")),
		},
		{
			name:     "Е-9 of a note under a transpose later in the document",
			doc:      fromDoc(docNotExpressibleByLaterTranspose()),
			sounding: refused(musicxml.ErrNoteNotAdmitted, note0),
			written: one(written, [][]ev{{at("0/1", "C(+2)5", "w:1")}, {at("0/1", "rest", "w:1")}},
				trLoss(m1("0"), 0)),
		},
		{
			name:     "octave of the sounding note outside int: Е-10",
			doc:      fromDoc(docHugeOctaveChange()),
			sounding: refused(musicxml.ErrOutOfRange, note0),
			written:  one(written, whole1("C5"), trLoss(m1("0"), 0)),
		},
	})
}
