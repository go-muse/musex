package musicxml_test

import (
	"fmt"
	"strings"
)

// Documents of task 36.3: ties, grace notes, fermatas, arpeggios and
// multimeasure rests. Defaults as in the control examples of business-spec
// 36.3, section 6: score-partwise, one part P1, one measure, divisions 1,
// 4/4, notes with a type equal to their duration and voice "1"; a grace
// note has no duration and the type named in the example.

// grace is a grace note of a step, an octave and a type ("" for none).
func grace(step string, octave int, typ string) xnote {
	return pitched(step, octave, "", typ).asGrace("<grace/>")
}

func halfNote(step string, octave int) xnote  { return pitched(step, octave, "2", "half") }
func wholeNote(step string, octave int) xnote { return pitched(step, octave, "4", "whole") }

// tied adds tie elements and tied notations of a type to a note.
func tied(n xnote, typ string) xnote {
	return n.withTie(typ).withNotations(`<tied type="` + typ + `"/>`)
}

// mrest is a rest with measure="yes" of a duration and voice "1".
func mrest(dur string) xnote { return measureRest(dur) }

// multipleRest is attributes with a measure-style of multiple-rest n.
func multipleRest(n string) string {
	return attributes(`<measure-style><multiple-rest>` + n + `</multiple-rest></measure-style>`)
}

// barsDoc is a document of one part of the measures 1, 2, … with the music
// data of each; measure 1 starts with divisions 1 and 4/4.
func barsDoc(measures ...[]any) xdoc {
	out := make([]xmeasure, 0, len(measures))
	for i, items := range measures {
		number := fmt.Sprint(i + 1)
		if i == 0 {
			out = append(out, bar1(items...))
			continue
		}
		out = append(out, meas(number, items...))
	}
	return onePart(out...)
}

func items(values ...any) []any { return values }

// Ties.

func kp26b1() xdoc {
	return barsDoc(
		items(tied(wholeNote("C", 4), "start")),
		items(tied(halfNote("C", 4), "stop"), rest("2", "half")))
}

func kp26b2() xdoc {
	return onePart(bar1(
		quarter("C", 4).withTie("start"),
		quarter("C", 4).withTie("stop").withTie("start"),
		quarter("C", 4).withTie("stop"),
		rest("1", "quarter")))
}

func kp26b3() xdoc {
	return onePart(bar1(
		halfNote("C", 4), halfNote("E", 4).withChord().withTie("start"),
		halfNote("C", 4), halfNote("E", 4).withChord().withTie("stop")))
}

func kp26b4() xdoc {
	return onePart(bar1(halfNote("C", 4).withAlter("1").withTie("start"), halfNote("D", 4).withAlter("-1").withTie("stop")))
}

func kp26b5a() xdoc { return onePart(bar1(halfNote("C", 4).withTie("start"), rest("2", "half"))) }
func kp26b5b() xdoc { return onePart(bar1(wholeNote("C", 4).withTie("start"))) }

func kp26b6() xdoc {
	return onePart(bar1(
		halfNote("C", 4).withTie("start"), rest("2", "half"), backup("4"),
		rest("2", "half").withVoice("2"), halfNote("C", 4).withVoice("2").withTie("stop")))
}

func kp26b7() xdoc {
	return onePart(bar1(quarter("C", 4).withTie("start"), forward("1", "1"), halfNote("C", 4).withTie("stop")))
}

func kp26b8() xdoc {
	return onePart(bar1(halfNote("C", 4).withTie("start"), grace("D", 4, "eighth"), halfNote("C", 4).withTie("stop")))
}

func kp26b9() xdoc {
	return onePart(bar1(halfNote("C", 4).withTieAttrs("start", ` time-only="1"`),
		halfNote("C", 4).withTie("stop").withNotations(`<tied type="continue"/>`)))
}

func kp26b35() xdoc {
	return onePart(bar1(halfNote("C", 5).withTie("start"), grace("C", 5, "eighth").withTie("start"), halfNote("C", 5).withTie("stop")))
}

func kp26b36() xdoc {
	return onePart(bar1(halfNote("C", 5).withTie("start"), attributes(tr("-1", "-2")), halfNote("C", 5).withTie("stop")))
}

// Grace notes.

func kp26b10() xdoc {
	return onePart(bar1(pitched("B", 4, "", "eighth").asGrace(`<grace slash="yes"/>`), wholeNote("C", 5)))
}

func kp26b11() xdoc { return onePart(bar1(grace("B", 4, ""), wholeNote("C", 5))) }
func kp26b12() xdoc { return onePart(bar1(grace("B", 4, "eighth"), rest("4", "whole"))) }

func kp26b13() xdoc {
	return barsDoc(items(wholeNote("C", 4), grace("D", 4, "eighth")), items(wholeNote("E", 4)))
}

func kp26b14() xdoc { return onePart(bar1(wholeNote("C", 4), grace("D", 4, "eighth"))) }

func kp26b15() xdoc {
	return onePart(bar1(grace("B", 4, "eighth"), grace("D", 5, "eighth").withChord(), wholeNote("C", 5)))
}

func kp26b16() xdoc {
	return onePart(bar1(grace("C", 5, "16th").withTie("start"), wholeNote("C", 5).withTie("stop")))
}

func kp26b17() xdoc {
	return onePart(bar1(grace("B", 4, "eighth").withoutVoice(), wholeNote("C", 5).withoutVoice()))
}

func kp26b18() xdoc {
	return onePart(bar1(
		grace("A", 4, "16th"),
		pitched("B", 4, "", "16th").asGrace(`<grace steal-time-following="20"/>`),
		wholeNote("C", 5)))
}

func kp26b37() xdoc {
	return onePart(bar1(
		grace("B", 4, "eighth").withNotations("<fermata/><arpeggiate/>"),
		grace("D", 5, "eighth").withChord(),
		wholeNote("C", 5)))
}

func kp26b38() xdoc {
	r := mrest("4")
	r.typ = "whole"
	return barsDoc(items(r, grace("D", 4, "eighth")), items(wholeNote("E", 4)))
}

// fiveQuarters is part P2 of КП-26б39: five quarters in measure 1 and a
// measure rest in measure 2.
func fiveQuarters() xpart {
	q := quarter("C", 4)
	return xpart{id: "P2", measures: []xmeasure{bar1(q, q, q, q, q), meas("2", mrest("4"))}}
}

func kp26b39() xdoc {
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{bar1(wholeNote("C", 4), grace("D", 4, "eighth")), meas("2", wholeNote("E", 4))}},
		fiveQuarters(),
	}}
}

func kp26b45() xdoc {
	r := mrest("4")
	r.typ = "whole"
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{bar1(r, grace("D", 4, "eighth")), meas("2", wholeNote("E", 4))}},
		fiveQuarters(),
	}}
}

// Fermatas.

func kp26b19() xdoc {
	return onePart(bar1(halfNote("C", 4).withNotations("<fermata/>"),
		rest("2", "half").withNotations(`<fermata type="inverted"/>`)))
}

func kp26b20() xdoc {
	return onePart(bar1(wholeNote("C", 4).withNotations("<fermata>angled</fermata>")))
}

func kp26b21() xdoc {
	return onePart(bar1(wholeNote("C", 4), wholeNote("E", 4).withChord().withNotations("<fermata/>")))
}

func kp26b22() xdoc {
	return barsDoc(
		items(wholeNote("C", 4), `<barline location="right"><fermata/><repeat direction="backward"/></barline>`),
		items(wholeNote("D", 4)))
}

func kp26b23a() xdoc {
	return barsDoc(items(wholeNote("C", 4)), items(`<barline location="left"><fermata/></barline>`, wholeNote("D", 4)))
}

func kp26b23b() xdoc {
	return barsDoc(items(`<barline location="left"><fermata/></barline>`, wholeNote("C", 4)), items(wholeNote("D", 4)))
}

func kp26b23c() xdoc {
	return onePart(bar1(halfNote("C", 4), `<barline location="middle"><fermata/></barline>`, halfNote("D", 4)))
}

// Arpeggios.

func kp26b24() xdoc {
	a := `<arpeggiate number="1"/>`
	return onePart(bar1(wholeNote("C", 4).withNotations(a), wholeNote("E", 4).withChord().withNotations(a),
		wholeNote("G", 4).withChord().withNotations(a)))
}

func kp26b25() xdoc {
	return onePart(bar1(wholeNote("C", 4).withNotations(`<arpeggiate direction="down"/>`), wholeNote("E", 4).withChord()))
}

func kp26b26() xdoc { return onePart(bar1(wholeNote("C", 4).withNotations("<arpeggiate/>"))) }

func kp26b27() xdoc {
	return onePart(bar1(wholeNote("C", 4).withNotations(`<non-arpeggiate type="bottom"/>`),
		wholeNote("E", 4).withChord().withNotations(`<non-arpeggiate type="top"/>`)))
}

// Multimeasure rests.

func kp26b28() xdoc { return kp29() }

func kp26b29() xdoc {
	return barsDoc(items(multipleRest("3"), mrest("4")), items(wholeNote("C", 4)), items(mrest("4")))
}

func kp26b30() xdoc {
	return onePart(
		bar1(multipleRest("2"), mrest("4")),
		measureN("2", attributes(timeSig("3", "4")), mrest("3").String()))
}

func kp26b31() xdoc { return barsDoc(items(multipleRest("3"), mrest("4")), items(mrest("4"))) }

func kp26b32a() xdoc {
	return barsDoc(items(multipleRest("2"), mrest("4")), items(mrest("4").withNotations("<fermata/>")))
}

func kp26b32b() xdoc {
	return barsDoc(items(multipleRest("2"), mrest("4").withNotations("<fermata/>")), items(mrest("4")))
}

func kp26b33() xdoc {
	return barsDoc(
		items(multipleRest("2"), mrest("4"), backup("4"), wholeNote("C", 4).withVoice("2")),
		items(mrest("4"), backup("4"), wholeNote("D", 4).withVoice("2")))
}

func kp26b34() xdoc {
	return barsDoc(items(multipleRest("2")), items(), items(wholeNote("C", 4)))
}

func kp26b40(number string) xdoc {
	return barsDoc(
		items(attributes(`<measure-style number="`+number+`"><multiple-rest>2</multiple-rest></measure-style>`), mrest("4")),
		items(mrest("4")))
}

func kp26b41() xdoc {
	return barsDoc(items(multipleRest("2"), mrest("4")), items(multipleRest("2"), mrest("4")), items(mrest("4")))
}

// Refusals about the pitch of a grace note: the documents are imported with
// the fractional alteration of Н-б.

func kp26b42a() xdoc {
	return onePart(bar1(grace("C", 5, "eighth").withAlter("0.5"), wholeNote("D", 5)))
}
func kp26b42b() xdoc {
	return onePart(bar1(grace("C", 5, "eighth").withAlter("0.5"), rest("4", "whole")))
}

func kp26b43a() xdoc {
	return onePart(bar1(grace("C", 5, "eighth").withAlter("0.5"),
		quarter("F", 4).withVoice("2").withoutDuration(), wholeNote("D", 5)))
}

func kp26b43b() xdoc {
	return onePart(bar1(grace("C", 5, "eighth").withAlter("0.5"), wholeNote("D", 5).withoutDuration()))
}

func kp26b44a() xdoc {
	return barsDoc(items(wholeNote("C", 4), grace("D", 4, "eighth").withAlter("0.5")), items(wholeNote("E", 4)))
}

func kp26b44b() xdoc {
	d := kp26b44a()
	d.parts = append(d.parts, xpart{id: "P2", measures: []xmeasure{
		bar1(mrest("4")), meas("2", quarter("C", 4).withoutDuration()),
	}})
	return d
}

// graceBeforeBarline is a part of two measures: C4 whole and a grace D4
// with the alter ("" for none) before the barline; E4 whole.
func graceBeforeBarline(id, alter string) xpart {
	g := grace("D", 4, "eighth")
	if alter != "" {
		g = g.withAlter(alter)
	}
	return xpart{id: id, measures: []xmeasure{bar1(wholeNote("C", 4), g), meas("2", wholeNote("E", 4))}}
}

func kp26b46a() xdoc {
	return xdoc{parts: []xpart{graceBeforeBarline("P1", ""), graceBeforeBarline("P2", "0.5")}}
}

func kp26b46b() xdoc {
	return xdoc{parts: []xpart{graceBeforeBarline("P1", "0.5"), graceBeforeBarline("P2", "0.5")}}
}

func marksControlDocuments() []namedDocument {
	return []namedDocument{
		{"КП-26б1", kp26b1()}, {"КП-26б2", kp26b2()}, {"КП-26б3", kp26b3()}, {"КП-26б4", kp26b4()},
		{"КП-26б5 rest", kp26b5a()}, {"КП-26б5 end", kp26b5b()}, {"КП-26б6", kp26b6()},
		{"КП-26б7", kp26b7()}, {"КП-26б8", kp26b8()}, {"КП-26б9", kp26b9()}, {"КП-26б35", kp26b35()},
		{"КП-26б36", kp26b36()},
		{"КП-26б10", kp26b10()}, {"КП-26б11", kp26b11()}, {"КП-26б12", kp26b12()}, {"КП-26б13", kp26b13()},
		{"КП-26б14", kp26b14()}, {"КП-26б15", kp26b15()}, {"КП-26б16", kp26b16()}, {"КП-26б17", kp26b17()},
		{"КП-26б18", kp26b18()}, {"КП-26б37", kp26b37()}, {"КП-26б38", kp26b38()}, {"КП-26б39", kp26b39()},
		{"КП-26б45", kp26b45()},
		{"КП-26б19", kp26b19()}, {"КП-26б20", kp26b20()}, {"КП-26б21", kp26b21()}, {"КП-26б22", kp26b22()},
		{"КП-26б23 left", kp26b23a()}, {"КП-26б23 left of measure 1", kp26b23b()}, {"КП-26б23 middle", kp26b23c()},
		{"КП-26б24", kp26b24()}, {"КП-26б25", kp26b25()}, {"КП-26б26", kp26b26()}, {"КП-26б27", kp26b27()},
		{"КП-26б29", kp26b29()}, {"КП-26б30", kp26b30()}, {"КП-26б31", kp26b31()},
		{"КП-26б32 last", kp26b32a()}, {"КП-26б32 first", kp26b32b()}, {"КП-26б33", kp26b33()},
		{"КП-26б34", kp26b34()}, {"КП-26б40 number 1", kp26b40("1")}, {"КП-26б40 number 2", kp26b40("2")},
		{"КП-26б41", kp26b41()},
		{"КП-26б42 main note", kp26b42a()}, {"КП-26б42 rest", kp26b42b()},
		{"КП-26б43 other voice", kp26b43a()}, {"КП-26б43 main note", kp26b43b()},
		{"КП-26б44 one part", kp26b44a()}, {"КП-26б44 two parts", kp26b44b()},
		{"КП-26б46 P2", kp26b46a()}, {"КП-26б46 both", kp26b46b()},
	}
}

// Documents of the rules beyond the control examples.

// docTieLongBar: a tie across the barline of a bar lengthened to 5/4 by
// P2.
func docTieLongBar() xdoc {
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{
			bar1(wholeNote("C", 4).withTie("start")), meas("2", wholeNote("C", 4).withTie("stop")),
		}},
		fiveQuarters(),
	}}
}

// docTieRepeatedNote: a chord C4–C4 with two tie starts into a chord C4–E4.
func docTieRepeatedNote() xdoc {
	return onePart(bar1(halfNote("C", 4).withTie("start"), halfNote("C", 4).withChord().withTie("start"),
		halfNote("C", 4), halfNote("E", 4).withChord()))
}

// docTieAndTiedLost: tie and tied start into a rest.
func docTieAndTiedLost() xdoc {
	return onePart(bar1(tied(halfNote("C", 4), "start"), rest("2", "half")))
}

// docTieIntoEmptyMeasure: a tie into a measure without notes.
func docTieIntoEmptyMeasure() xdoc {
	return barsDoc(items(wholeNote("C", 4).withTie("start")), items())
}

// docTieIntoMultiRest: a tie into a rest of two measures.
func docTieIntoMultiRest() xdoc {
	return barsDoc(items(wholeNote("C", 4).withTie("start")), items(multipleRest("2"), mrest("4")), items(mrest("4")))
}

// docTimeOnlyAtEnd: time-only at the tie stop of a taken note.
func docTimeOnlyAtEnd() xdoc {
	return onePart(bar1(halfNote("C", 4).withTie("start"), halfNote("C", 4).withTieAttrs("stop", ` time-only="1"`)))
}

// docTieEndAtGrace: a tie stop at the note of a grace note.
func docTieEndAtGrace() xdoc {
	return onePart(bar1(halfNote("C", 4), grace("D", 4, "eighth").withTie("stop"), halfNote("D", 4)))
}

// docTieOfRest: tie and tied start of a rest.
func docTieOfRest() xdoc { return onePart(bar1(tied(rest("2", "half"), "start"), halfNote("C", 4))) }

// docHugePartBeforeGrace: P1 in 4/4 of five measures with notes of duration
// 5.7·10^76, so that the end of the part is beyond the range of exact
// arithmetic; P2 in 3/4 with a grace D4 with alter 0.5 before the barline.
func docHugePartBeforeGrace() xdoc {
	long := c4("57"+strings.Repeat("0", 75), "whole")
	measures := []xmeasure{bar1(long)}
	for i := 2; i <= 5; i++ {
		measures = append(measures, meas(fmt.Sprint(i), long))
	}
	dotted := c4("3", "half").withDots(1)
	return xdoc{parts: []xpart{
		{id: "P1", measures: measures},
		{id: "P2", measures: []xmeasure{
			measureN("1", attributes(divisions("1"), timeSig("3", "4")), dotted.String(),
				grace("D", 4, "eighth").withAlter("0.5").String()),
			meas("2", dotted),
		}},
	}}
}

// docHugeGraceBeforeBarline: two staves; a transposition of staff 2 by an
// octave-change of the largest int64 at position 1; a grace D4 on staff 2
// before the barline; E4 on staff 1 in measure 2.
func docHugeGraceBeforeBarline() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>"),
			wholeNote("C", 4).withStaff("1").String(),
			attributes(transposeEl("2", "0", "0", "9223372036854775807")),
			grace("D", 4, "eighth").withStaff("2").String()),
		meas("2", wholeNote("E", 4).withStaff("1")))
}

// docHugeGraceSameBar: two staves; a transposition of staff 2 by an
// octave-change of the largest int64; a grace C5 on staff 2 and its main
// note D5 of the same voice on staff 1 at the same position.
func docHugeGraceSameBar() xdoc {
	return onePart(measureN("1",
		attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>",
			transposeEl("2", "0", "0", "9223372036854775807")),
		grace("C", 5, "eighth").withStaff("2").String(),
		wholeNote("D", 5).withStaff("1").String()))
}

// docOrdinaryRestWithWrongTuplet: a measure rest with type whole and a
// tuplet 0:1, then a grace note before the barline.
func docOrdinaryRestWithWrongTuplet() xdoc {
	r := mrest("4")
	r.typ = "whole"
	return barsDoc(items(r.withTuplet(0, 1, ""), grace("D", 4, "eighth")), items(wholeNote("E", 4)))
}

// hugeBars is a part P1 in 4/4 of six measures: measures 1–5 with C4 of
// duration 57·10^75 (bar length 1.425·10^76), measure 6 with E4 whole. The
// starts of bars 2–5 are in the range of exact arithmetic (±(2^255−1)),
// the start of bar 6 (7.125·10^76) is not. With grace, measure 5 ends with
// a grace D4 with alter 0.5 before the barline.
func hugeBars(withGrace bool) xdoc {
	long := c4("57"+strings.Repeat("0", 75), "whole")
	measures := []xmeasure{bar1(long)}
	for i := 2; i <= 5; i++ {
		content := []any{long}
		if i == 5 && withGrace {
			content = append(content, grace("D", 4, "eighth").withAlter("0.5"))
		}
		measures = append(measures, meas(fmt.Sprint(i), content...))
	}
	measures = append(measures, meas("6", wholeNote("E", 4)))
	return onePart(measures...)
}

// docGracesOfTwoMainNotes: a grace C5 of voice "1" and a grace D5 of voice
// "2", both with alter 0.5; E4 of voice "2"; backup; F4 of voice "1". The
// main note E4 of the second grace note stands before the main note F4 of
// the first one.
func docGracesOfTwoMainNotes() xdoc {
	return onePart(bar1(
		grace("C", 5, "eighth").withAlter("0.5"),
		grace("D", 5, "eighth").withAlter("0.5").withVoice("2"),
		wholeNote("E", 4).withVoice("2"),
		backup("4"),
		wholeNote("F", 4)))
}

// docGraceCue, docGraceUnpitched, docGraceRest: a single grace note with
// cue, without pitch, or a rest; then C5 whole.
func docGraceCue() xdoc { return onePart(bar1(grace("B", 4, "eighth").asCue(), wholeNote("C", 5))) }

func docGraceUnpitched() xdoc {
	return onePart(bar1(xnote{grace: "<grace/>", unpitched: true, typ: "eighth", voice: "1"}, wholeNote("C", 5)))
}

func docGraceRest() xdoc {
	return onePart(bar1(xnote{grace: "<grace/>", rest: "<rest/>", typ: "eighth", voice: "1"}, wholeNote("C", 5)))
}

// docGraceInSlash: a grace B4 (and with chord a grace chord B4–D5) inside
// slash notation; the slash stops before C5.
func docGraceInSlash(chord bool) xdoc {
	content := []string{
		attributes(divisions("1"), timeSig("4", "4"), `<measure-style><slash type="start"/></measure-style>`),
		grace("B", 4, "eighth").String(),
	}
	if chord {
		content = append(content, grace("D", 5, "eighth").withChord().String())
	}
	content = append(content, attributes(`<measure-style><slash type="stop"/></measure-style>`), wholeNote("C", 5).String())
	return onePart(measureN("1", content...))
}

// docGraceChordAfterNote: C5 half; E5 with grace and chord; D5 half.
func docGraceChordAfterNote() xdoc {
	return onePart(bar1(halfNote("C", 5), grace("E", 5, "eighth").withChord(), halfNote("D", 5)))
}

// docGraceAcrossOtherVoice: a grace D4 of voice "1" before the barline;
// measure 2 starts with G3 of voice "2", then after a backup the note E4 of
// voice "1": at position 0, or after a forward at 1/4.
func docGraceAcrossOtherVoice(atZero bool) xdoc {
	m2 := []any{wholeNote("G", 3).withVoice("2"), backup("4")}
	if atZero {
		m2 = append(m2, wholeNote("E", 4))
	} else {
		m2 = append(m2, forward("1", "1"), pitched("E", 4, "3", "half").withDots(1))
	}
	return barsDoc(items(wholeNote("C", 4), grace("D", 4, "eighth")), m2)
}

// docGraceWrongTuplet: an imported grace C5 with a tuplet 0:1, then C5.
func docGraceWrongTuplet() xdoc {
	return onePart(bar1(grace("C", 5, "eighth").withTuplet(0, 1, ""), wholeNote("C", 5)))
}

func markRuleDocuments() []namedDocument {
	return append(markCaseDocuments(), []namedDocument{
		{"tie long bar", docTieLongBar()},
		{"tie repeated note", docTieRepeatedNote()},
		{"tie and tied lost", docTieAndTiedLost()},
		{"tie into empty measure", docTieIntoEmptyMeasure()},
		{"tie into multimeasure rest", docTieIntoMultiRest()},
		{"time-only at the end", docTimeOnlyAtEnd()},
		{"tie end at grace", docTieEndAtGrace()},
		{"tie of rest", docTieOfRest()},
		{"huge part before grace", docHugePartBeforeGrace()},
		{"huge grace before barline", docHugeGraceBeforeBarline()},
		{"huge grace in the bar of its main note", docHugeGraceSameBar()},
		{"ordinary rest with wrong tuplet", docOrdinaryRestWithWrongTuplet()},
		{"start of bar 6 out of range", hugeBars(false)},
		{"start of bar 6 out of range after a grace note", hugeBars(true)},
		{"grace notes of two main notes", docGracesOfTwoMainNotes()},
		{"grace chord after a note", docGraceChordAfterNote()},
	}...)
}
