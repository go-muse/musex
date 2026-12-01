package musicxml_test

import (
	"bytes"
	"testing"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The documents of the tests. Unless a document says otherwise, it follows
// the defaults of the control examples of business-spec 36.2, section 6:
// score-partwise, one part P1 named "Part", one measure "1", divisions 1,
// 4/4, notes with a type equal to their duration and voice "1".

func c4(dur, typ string) xnote { return pitched("C", 4, dur, typ) }

// kp11: C4, D4, E4, F4 quarters; sound with tempo 120 at the start.
func kp11() xdoc {
	return onePart(bar1(`<sound tempo="120"/>`,
		c4("1", "quarter"), pitched("D", 4, "1", "quarter"),
		pitched("E", 4, "1", "quarter"), pitched("F", 4, "1", "quarter")))
}

// kp12: divisions 2, 2/4; voice "1": chord C4–E4 and D4; backup; voice
// "2": G3.
func kp12() xdoc {
	return onePart(measureN("1",
		attributes(divisions("2"), timeSig("2", "4")),
		c4("2", "quarter").String(),
		pitched("E", 4, "2", "quarter").withChord().String(),
		pitched("D", 4, "2", "quarter").String(),
		backup("4"),
		pitched("G", 3, "4", "half").withVoice("2").String()))
}

// kp14: 3/4; measure "0" implicit with D4; measure "1" with E4 and a half
// rest.
func kp14() xdoc {
	return onePart(
		measureN("0", attributes(divisions("1"), timeSig("3", "4")),
			pitched("D", 4, "1", "quarter").String()).implicit(),
		meas("1", pitched("E", 4, "1", "quarter"), rest("2", "half")))
}

// kp15: divisions 24, 2/4; three eighths in 3:2, then a quarter.
func kp15() xdoc {
	triplet := c4("8", "eighth").withTuplet(3, 2, "")
	return onePart(measureN("1",
		attributes(divisions("24"), timeSig("2", "4")),
		triplet.String(), triplet.String(), triplet.String(),
		pitched("D", 4, "24", "quarter").String()))
}

// kp16: B with alter 1 in octave 3, a whole.
func kp16() xdoc {
	return onePart(bar1(pitched("B", 3, "4", "whole").withAlter("1")))
}

// kp17: forward 2 with voice "1"; C4 half.
func kp17() xdoc { return onePart(bar1(forward("2", "1"), c4("2", "half"))) }

// kp18: divisions 24, 3/4; a measure rest of duration 72 without type.
func kp18() xdoc {
	return onePart(measureN("1", attributes(divisions("24"), timeSig("3", "4")), measureRest("72").String()))
}

// kp19: C4; an unpitched note; E4; F4 — all quarters.
func kp19() xdoc {
	return onePart(bar1(c4("1", "quarter"), unpitchedNote("1", "quarter"),
		pitched("E", 4, "1", "quarter"), pitched("F", 4, "1", "quarter")))
}

// kp20: measure 1 with key, clef, print and C4 with stem and lyric;
// measure 2 with a direction of dynamics and words and D4.
func kp20() xdoc {
	return onePart(
		measureN("1", `<print/>`,
			attributes(divisions("1"), `<key><fifths>-3</fifths></key>`, timeSig("4", "4"),
				`<clef><sign>G</sign><line>2</line></clef>`),
			c4("4", "whole").withStem("up").withLyric("la").String()),
		meas("2",
			direction(directionType(`<dynamics><p/></dynamics>`), directionType(`<words>dolce</words>`)),
			pitched("D", 4, "4", "whole")))
}

// kp21: two parts of three measures; P1 has five quarters in measure 2,
// P2 has a measure rest in every measure.
func kp21() xdoc {
	quarter := c4("1", "quarter")
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{
			bar1(c4("4", "whole")),
			meas("2", quarter, quarter, quarter, quarter, quarter),
			meas("3", c4("4", "whole")),
		}},
		{id: "P2", measures: []xmeasure{
			bar1(measureRest("4")),
			meas("2", measureRest("4")),
			meas("3", measureRest("4")),
		}},
	}}
}

// kp22: divisions 2, 2/4: C4 half and E4 quarter in a chord.
func kp22() xdoc {
	return onePart(measureN("1", attributes(divisions("2"), timeSig("2", "4")),
		c4("4", "half").String(), pitched("E", 4, "2", "quarter").withChord().String()))
}

// kp23: C4 with alter 0.5, a whole.
func kp23() xdoc { return onePart(bar1(c4("4", "whole").withAlter("0.5"))) }

// kp24: notes without voice: C4 whole; backup 4; E3 half.
func kp24() xdoc {
	return onePart(bar1(c4("4", "whole").withoutVoice(), backup("4"),
		pitched("E", 3, "2", "half").withoutVoice()))
}

// kp25: C4 quarter, the rest of the measure not written.
func kp25() xdoc { return onePart(bar1(c4("1", "quarter"))) }

// kp26: C4 whole with tie start; C4 half with tie stop and a half rest.
func kp26() xdoc {
	return onePart(
		bar1(c4("4", "whole").withTie("start")),
		meas("2", c4("2", "half").withTie("stop"), rest("2", "half")))
}

// kp27: a grace B4 eighth with slash, then C5 whole.
func kp27() xdoc {
	return onePart(bar1(pitched("B", 4, "", "eighth").asGrace(`<grace slash="yes"/>`),
		pitched("C", 5, "4", "whole")))
}

// kp28: transpose diatonic −1, chromatic −2; C5 whole (КП-28 of 36.5).
func kp28() xdoc {
	return onePart(measureN("1",
		attributes(divisions("1"), timeSig("4", "4"),
			`<transpose><diatonic>-1</diatonic><chromatic>-2</chromatic></transpose>`),
		pitched("C", 5, "4", "whole").String()))
}

// kp29: multiple-rest 3 in measure 1; measure rests in measures 1–3; C4
// whole in measure 4.
func kp29() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), timeSig("4", "4"),
			`<measure-style><multiple-rest>3</multiple-rest></measure-style>`), measureRest("4").String()),
		meas("2", measureRest("4")),
		meas("3", measureRest("4")),
		meas("4", c4("4", "whole")))
}

// kp30: C4 with duration 0.5 and type eighth; a rest of duration 3.5
// without type.
func kp30() xdoc { return onePart(bar1(c4("0.5", "eighth"), rest("3.5", ""))) }

// kp31: no time in the document; C4 whole.
func kp31() xdoc {
	return onePart(measureN("1", attributes(divisions("1")), c4("4", "whole").String()))
}

// kp32: voice "1": C4 half; backup 1; voice "1": D4 quarter.
func kp32() xdoc {
	return onePart(bar1(c4("2", "half"), backup("1"), pitched("D", 4, "1", "quarter")))
}

// kp32a: 6/4, voice "1": C4 whole; D4 half; backup 1; E4 quarter; backup
// 6; F4 quarter. E4 overlaps D4 at 5/4, then F4 overlaps C4 at 0.
func kp32a() xdoc {
	return onePart(measureN("1", attributes(divisions("1"), timeSig("6", "4")),
		c4("4", "whole").String(), pitched("D", 4, "2", "half").String(), backup("1"),
		quarter("E", 4).String(), backup("6"), quarter("F", 4).String()))
}

// kp33: score-parts P1 and P2; only P1 has a part.
func kp33() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part"), scorePart("P2", "Part 2")},
		parts:      []xpart{{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}}},
	}
}

// kp36: one measure with attributes and no notes.
func kp36() xdoc {
	return onePart(measureN("1", attributes(divisions("1"), timeSig("4", "4"))))
}

// kp37: the part-list has only P1; the document has parts P1 and PX.
func kp37() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part")},
		parts: []xpart{
			{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "PX", measures: []xmeasure{bar1(c4("4", "whole"))}},
		},
	}
}

// kp38: the first note of the measure is E4 with chord.
func kp38() xdoc { return onePart(bar1(pitched("E", 4, "4", "whole").withChord())) }

// kp41: P1 overlaps in measure 2 as in КП-32; in P2 a note has no duration.
func kp41() xdoc {
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{
			bar1(c4("4", "whole")),
			meas("2", c4("2", "half"), backup("1"), pitched("D", 4, "1", "quarter")),
		}},
		{id: "P2", measures: []xmeasure{bar1(c4("4", "whole").withoutDuration())}},
	}}
}

// kp42: C4 whole with notations: tied let-ring and slur start.
func kp42() xdoc {
	return onePart(bar1(c4("4", "whole").withNotations(`<tied type="let-ring"/><slur type="start" number="1"/>`)))
}

// kp43: defaults with concert-score and scaling; C4 whole (КП-43а).
func kp43() xdoc {
	d := onePart(bar1(c4("4", "whole")))
	d.header = `<defaults><scaling><millimeters>7</millimeters><tenths>40</tenths></scaling><concert-score/></defaults>`
	return d
}

// kp44: 3/4; the only measure "0", implicit, with D4 quarter.
func kp44() xdoc {
	return onePart(measureN("0", attributes(divisions("1"), timeSig("3", "4")),
		pitched("D", 4, "1", "quarter").String()).implicit())
}

// kp45: measure "0", implicit, 3/4 with D4 quarter; measure "1" with 4/4
// and C4 whole.
func kp45() xdoc {
	return onePart(
		measureN("0", attributes(divisions("1"), timeSig("3", "4")),
			pitched("D", 4, "1", "quarter").String()).implicit(),
		measureN("1", attributes(timeSig("4", "4")), c4("4", "whole").String()))
}

// kp47: forward 2 with voice "1"; a measure rest of duration 2 without
// type.
func kp47() xdoc { return onePart(bar1(forward("2", "1"), measureRest("2"))) }

// namedDocument is a document of the tests with its name.
type namedDocument struct {
	name string
	doc  xdoc
}

// controlDocuments are the documents of КП-11…КП-45 that are documents.
func controlDocuments() []namedDocument {
	return []namedDocument{
		{"КП-11", kp11()}, {"КП-12", kp12()}, {"КП-14", kp14()}, {"КП-15", kp15()},
		{"КП-16", kp16()}, {"КП-17", kp17()}, {"КП-18", kp18()}, {"КП-19", kp19()},
		{"КП-20", kp20()}, {"КП-21", kp21()}, {"КП-22", kp22()}, {"КП-23", kp23()},
		{"КП-24", kp24()}, {"КП-25", kp25()}, {"КП-26", kp26()}, {"КП-27", kp27()},
		{"КП-28", kp28()}, {"КП-29", kp29()}, {"КП-30", kp30()}, {"КП-31", kp31()},
		{"КП-32", kp32()}, {"КП-32а", kp32a()}, {"КП-33", kp33()}, {"КП-36", kp36()}, {"КП-37", kp37()},
		{"КП-38", kp38()}, {"КП-41", kp41()}, {"КП-42", kp42()}, {"КП-43", kp43()},
		{"КП-44", kp44()}, {"КП-45", kp45()}, {"КП-47", kp47()},
	}
}

// allDocuments are all documents built by functions of the tests.
func allDocuments() []namedDocument {
	docs := controlDocuments()
	docs = append(docs, ruleDocuments()...)
	docs = append(docs, transposeDocuments()...)
	docs = append(docs, marksControlDocuments()...)
	docs = append(docs, markRuleDocuments()...)
	docs = append(docs, tempoDocuments()...)
	return docs
}

// TestFixturesDecode checks the test documents themselves: go-muse/musicxml
// parses both forms of each into the expected kind and writes them back.
// It does not call the import.
func TestFixturesDecode(t *testing.T) {
	t.Parallel()

	for _, nd := range allDocuments() {
		t.Run(nd.name, func(t *testing.T) {
			t.Parallel()
			must := require.New(t)

			partwise, err := gomusicxml.Decode(bytes.NewReader([]byte(nd.doc.partwise())))
			must.NoError(err, "score-partwise:\n%s", nd.doc.partwise())
			_, ok := gomusicxml.AsScorePartwise(partwise)
			assert.True(t, ok)

			timewise, err := gomusicxml.Decode(bytes.NewReader([]byte(nd.doc.timewise())))
			must.NoError(err, "score-timewise:\n%s", nd.doc.timewise())
			_, ok = gomusicxml.AsScoreTimewise(timewise)
			assert.True(t, ok)

			var out bytes.Buffer
			assert.NoError(t, gomusicxml.Encode(&out, partwise))
		})
	}

	for _, raw := range rawDocuments() {
		t.Run(raw.name, func(t *testing.T) {
			t.Parallel()
			_, err := gomusicxml.Decode(bytes.NewReader([]byte(raw.text)))
			assert.NoError(t, err, "%s", raw.text)
		})
	}

	t.Run("opus", func(t *testing.T) {
		t.Parallel()
		doc, err := gomusicxml.Decode(bytes.NewReader([]byte(opusXML)))
		require.NoError(t, err)
		_, ok := gomusicxml.AsOpusDocument(doc)
		assert.True(t, ok)
	})
}
