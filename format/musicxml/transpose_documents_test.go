package musicxml_test

import "strings"

// Documents of task 36.5: transposing instruments. Defaults as in the
// control examples of business-spec 36.5, section 6: score-partwise, one
// part P1, one measure, divisions 1, 4/4, notes with a type equal to their
// duration and voice "1"; the transpose stands in the attributes at the
// start of the measure.

// transposeEl is a transpose element: number "" omits the attribute,
// diatonic and octaveChange "" omit the elements.
func transposeEl(number, diatonic, chromatic, octaveChange string) string {
	var b strings.Builder
	b.WriteString("<transpose")
	if number != "" {
		b.WriteString(` number="` + number + `"`)
	}
	b.WriteString(">")
	if diatonic != "" {
		b.WriteString("<diatonic>" + diatonic + "</diatonic>")
	}
	b.WriteString("<chromatic>" + chromatic + "</chromatic>")
	if octaveChange != "" {
		b.WriteString("<octave-change>" + octaveChange + "</octave-change>")
	}
	b.WriteString("</transpose>")
	return b.String()
}

// tr is a transpose without number.
func tr(diatonic, chromatic string) string { return transposeEl("", diatonic, chromatic, "") }

// c5 is C5 of a duration and a type.
func c5(dur, typ string) xnote { return pitched("C", 5, dur, typ) }

// transposed is a document of one measure with divisions 1, 4/4, the
// children of attributes after the time and the music data of items.
func transposed(attrs []string, items ...any) xdoc {
	children := append([]string{divisions("1"), timeSig("4", "4")}, attrs...)
	return onePart(measureN("1", append([]string{attributes(children...)}, stringify(items...)...)...))
}

// withConcertScore adds defaults with concert-score to the document.
func withConcertScore(d xdoc) xdoc {
	d.header = "<defaults><concert-score/></defaults>"
	return d
}

func kp28a() xdoc { return transposed([]string{transposeEl("", "-1", "-2", "-1")}, c5("4", "whole")) }

func kp28b() xdoc {
	return transposed([]string{tr("-4", "-7")}, c5("2", "half"), pitched("F", 5, "2", "half").withAlter("1"))
}

func kp28c() xdoc { return transposed([]string{tr("-5", "-9")}, c5("4", "whole")) }

// kp28d is КП-28г: chromatic −2 without diatonic.
func kp28d() xdoc { return transposed([]string{tr("", "-2")}, c5("4", "whole")) }

// kp28e is КП-28д: chromatic −12 without diatonic.
func kp28e() xdoc { return transposed([]string{tr("", "-12")}, c5("4", "whole")) }

// kp28f is КП-28е: (−1, −2) in measure 1, (0, 0) in measure 2.
func kp28f() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), timeSig("4", "4"), tr("-1", "-2")), c5("4", "whole").String()),
		measureN("2", attributes(tr("0", "0")), c5("4", "whole").String()))
}

// kp28g is КП-28ж: two staves, a transpose of staff 2.
func kp28g() xdoc {
	return transposed([]string{"<staves>2</staves>", transposeEl("2", "-1", "-2", "")},
		c5("4", "whole").withStaff("1"), backup("4"), c5("4", "whole").withStaff("2").withVoice("2"))
}

// kp28h is КП-28з: a chord C5–E5.
func kp28h() xdoc {
	return transposed([]string{tr("-1", "-2")}, c5("4", "whole"), pitched("E", 5, "4", "whole").withChord())
}

// kp28i is КП-28и: C4 with alter 0.5.
func kp28i() xdoc { return transposed([]string{tr("-1", "-2")}, c4("4", "whole").withAlter("0.5")) }

// kp28k is КП-28к: concert score with an octave transpose.
func kp28k() xdoc {
	return withConcertScore(transposed([]string{transposeEl("", "0", "0", "-1")}, c5("4", "whole")))
}

// kp28l is КП-28л: concert score with (−1, −2).
func kp28l() xdoc { return withConcertScore(transposed([]string{tr("-1", "-2")}, c5("4", "whole"))) }

// kp28m is КП-28м: P1 with chromatic −2 without diatonic, P2 with (−5, −9).
func kp28m() xdoc {
	part := func(id, transpose string) xpart {
		return xpart{id: id, measures: []xmeasure{
			measureN("1", attributes(divisions("1"), timeSig("4", "4"), transpose), c5("4", "whole").String()),
		}}
	}
	return xdoc{parts: []xpart{part("P1", tr("", "-2")), part("P2", tr("-5", "-9"))}}
}

// kp28n is КП-28н: no transpose.
func kp28n() xdoc { return onePart(bar1(c5("4", "whole"))) }

// kp28o is КП-28о: the transpose in the middle of the measure.
func kp28o() xdoc {
	return onePart(bar1(c5("2", "half"), attributes(tr("-1", "-2")), c5("2", "half")))
}

// kp28p is КП-28п: (−1, −12).
func kp28p() xdoc { return transposed([]string{tr("-1", "-12")}, c5("4", "whole")) }

// kp28r is КП-28р: a grace C5 without duration, then C5 whole.
func kp28r() xdoc {
	return transposed([]string{tr("-1", "-2")}, c5("", "eighth").asGrace("<grace/>"), c5("4", "whole"))
}

// docAllLettersUp: 7/4, C4…B4 quarters under (+1, +2).
func docAllLettersUp() xdoc {
	return docAllLetters(tr("1", "2"), 4)
}

// docAllLettersDown: 7/4, C5…B5 quarters under (−1, −2).
func docAllLettersDown() xdoc {
	return docAllLetters(tr("-1", "-2"), 5)
}

func docAllLetters(transpose string, octave int) xdoc {
	items := []string{attributes(divisions("1"), timeSig("7", "4"), transpose)}
	for _, step := range []string{"C", "D", "E", "F", "G", "A", "B"} {
		items = append(items, pitched(step, octave, "1", "quarter").String())
	}
	return onePart(measureN("1", items...))
}

// docDoubleAccidentals: C flat 5 under (−1, −2), then B sharp 4 under
// (+1, +2) after a second transpose at position 1/2.
func docDoubleAccidentals() xdoc {
	return onePart(measureN("1",
		attributes(divisions("1"), timeSig("4", "4"), tr("-1", "-2")),
		c5("2", "half").withAlter("-1").String(),
		attributes(tr("1", "2")),
		pitched("B", 4, "2", "half").withAlter("1").String()))
}

// docOctavesDown: (−1, −2, −2) on C5.
func docOctavesDown() xdoc {
	return transposed([]string{transposeEl("", "-1", "-2", "-2")}, c5("4", "whole"))
}

// docOctavesUp: (+1, +2, +1) on C4.
func docOctavesUp() xdoc {
	return transposed([]string{transposeEl("", "1", "2", "1")}, c4("4", "whole"))
}

// docTransposeAfterBackup: C5 of voice "1"; backup to 0; a transpose; C5
// of voice "2".
func docTransposeAfterBackup() xdoc {
	return onePart(bar1(c5("4", "whole"), backup("4"), attributes(tr("-1", "-2")), c5("4", "whole").withVoice("2")))
}

// docTwoTransposesInOneAttributes: (−1, −2), then (−5, −9) in the same
// attributes.
func docTwoTransposesInOneAttributes() xdoc {
	return transposed([]string{tr("-1", "-2"), tr("-5", "-9")}, c5("4", "whole"))
}

// docTwoTransposesAtOnePosition: (−1, −2) and (−5, −9) in two attributes
// at position 0.
func docTwoTransposesAtOnePosition() xdoc {
	return onePart(bar1(attributes(tr("-1", "-2")), attributes(tr("-5", "-9")), c5("4", "whole")))
}

// docStaffOneWithoutStaff: two staves; a transpose of staff 1; a note
// without staff.
func docStaffOneWithoutStaff() xdoc {
	return transposed([]string{"<staves>2</staves>", transposeEl("1", "-1", "-2", "")}, c5("4", "whole"))
}

// docStaffTwoWithoutStaff: two staves; a transpose of staff 2; a note
// without staff.
func docStaffTwoWithoutStaff() xdoc {
	return transposed([]string{"<staves>2</staves>", transposeEl("2", "-1", "-2", "")}, c5("4", "whole"))
}

// docAllStavesAfterOne: two staves; a transpose of staff 2, then a
// transpose without number; notes on both staves.
func docAllStavesAfterOne() xdoc {
	return transposed([]string{"<staves>2</staves>", transposeEl("2", "-5", "-9", ""), tr("-1", "-2")},
		c5("4", "whole").withStaff("1"), backup("4"), c5("4", "whole").withStaff("2").withVoice("2"))
}

// docOneAfterAllStaves: two staves; a transpose without number, then a
// transpose of staff 2; notes on both staves.
func docOneAfterAllStaves() xdoc {
	return transposed([]string{"<staves>2</staves>", tr("-1", "-2"), transposeEl("2", "-5", "-9", "")},
		c5("4", "whole").withStaff("1"), backup("4"), c5("4", "whole").withStaff("2").withVoice("2"))
}

// docTransposeContinues: (−1, −2) in measure 1, none in measure 2,
// (−5, −9) in measure 3.
func docTransposeContinues() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), timeSig("4", "4"), tr("-1", "-2")), c5("4", "whole").String()),
		meas("2", c5("4", "whole")),
		measureN("3", attributes(tr("-5", "-9")), c5("4", "whole").String()))
}

// docFractionalChromatic: (−1, −1.5).
func docFractionalChromatic() xdoc { return transposed([]string{tr("-1", "-1.5")}, c5("4", "whole")) }

// docAugmentedSecond: (1, 3), k = 2 at E and B: applicable.
func docAugmentedSecond() xdoc { return transposed([]string{tr("1", "3")}, c5("4", "whole")) }

// docSecondOfFour: (1, 4), k = 3 at E: not applicable.
func docSecondOfFour() xdoc { return transposed([]string{tr("1", "4")}, c5("4", "whole")) }

// docDiminishedSecondDown: (−1, −3), k = −2 at C and F: applicable.
func docDiminishedSecondDown() xdoc { return transposed([]string{tr("-1", "-3")}, c5("4", "whole")) }

// docSecondOfFourDown: (−1, −4), k = −3 at C: not applicable.
func docSecondOfFourDown() xdoc { return transposed([]string{tr("-1", "-4")}, c5("4", "whole")) }

// docLateInapplicable: (−1, −2) in measure 1; measure 2; chromatic −2
// without diatonic in measure 3.
func docLateInapplicable() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), timeSig("4", "4"), tr("-1", "-2")), c5("4", "whole").String()),
		meas("2", c5("4", "whole")),
		measureN("3", attributes(tr("", "-2")), c5("4", "whole").String()))
}

// docInapplicableOverridden: chromatic −2 without diatonic, then (−1, −2)
// in the same attributes: the first acts on no note.
func docInapplicableOverridden() xdoc {
	return transposed([]string{tr("", "-2"), tr("-1", "-2")}, c5("4", "whole"))
}

// docConcertStaffTwo: concert score; two staves; (−1, −2) of staff 2.
func docConcertStaffTwo() xdoc {
	return withConcertScore(transposed([]string{"<staves>2</staves>", transposeEl("2", "-1", "-2", "")},
		c5("4", "whole")))
}

// docForPart: concert score; a for-part with a part-transpose.
func docForPart() xdoc {
	return withConcertScore(transposed([]string{
		`<for-part><part-clef><sign>G</sign><line>2</line></part-clef>` +
			`<part-transpose><diatonic>-1</diatonic><chromatic>-2</chromatic></part-transpose></for-part>`,
	}, c5("4", "whole")))
}

// docSoundingNotExpressible: (0, 2) on C double sharp 5: the sounding
// C with alteration +4 is not expressible in the standard settings.
func docSoundingNotExpressible() xdoc {
	return transposed([]string{tr("0", "2")}, c5("4", "whole").withAlter("2"))
}

// docWrittenNotExpressible: (0, −2) on C with alteration +3: only the
// sounding C sharp 5 is expressible.
func docWrittenNotExpressible() xdoc {
	return transposed([]string{tr("0", "-2")}, c5("4", "whole").withAlter("3"))
}

// docNotExpressibleBeforeMissingDuration: as docSoundingNotExpressible,
// then a note without duration.
func docNotExpressibleBeforeMissingDuration() xdoc {
	return transposed([]string{tr("0", "2")}, c5("2", "half").withAlter("2"), c5("2", "half").withoutDuration())
}

// docNotExpressibleByLaterTranspose: C double sharp 5 of voice "1"; backup
// to 0; the transpose (0, 2); a rest of voice "2".
func docNotExpressibleByLaterTranspose() xdoc {
	return onePart(bar1(c5("4", "whole").withAlter("2"), backup("4"), attributes(tr("0", "2")),
		rest("4", "whole").withVoice("2")))
}

// docHugeOctaveChange: an octave-change of the largest int64 on C5.
func docHugeOctaveChange() xdoc {
	return transposed([]string{transposeEl("", "0", "0", "9223372036854775807")}, c5("4", "whole"))
}

func transposeDocuments() []namedDocument {
	return []namedDocument{
		{"КП-28а", kp28a()}, {"КП-28б", kp28b()}, {"КП-28в", kp28c()}, {"КП-28г", kp28d()},
		{"КП-28д", kp28e()}, {"КП-28е", kp28f()}, {"КП-28ж", kp28g()}, {"КП-28з", kp28h()},
		{"КП-28и", kp28i()}, {"КП-28к", kp28k()}, {"КП-28л", kp28l()}, {"КП-28м", kp28m()},
		{"КП-28н", kp28n()}, {"КП-28о", kp28o()}, {"КП-28п", kp28p()}, {"КП-28р", kp28r()},
		{"all letters up", docAllLettersUp()},
		{"all letters down", docAllLettersDown()},
		{"double accidentals", docDoubleAccidentals()},
		{"octaves down", docOctavesDown()},
		{"octaves up", docOctavesUp()},
		{"transpose after backup", docTransposeAfterBackup()},
		{"two transposes in one attributes", docTwoTransposesInOneAttributes()},
		{"two transposes at one position", docTwoTransposesAtOnePosition()},
		{"staff one without staff", docStaffOneWithoutStaff()},
		{"staff two without staff", docStaffTwoWithoutStaff()},
		{"all staves after one", docAllStavesAfterOne()},
		{"one after all staves", docOneAfterAllStaves()},
		{"transpose continues", docTransposeContinues()},
		{"fractional chromatic", docFractionalChromatic()},
		{"augmented second", docAugmentedSecond()},
		{"second of four semitones", docSecondOfFour()},
		{"diminished second down", docDiminishedSecondDown()},
		{"second of four semitones down", docSecondOfFourDown()},
		{"late inapplicable", docLateInapplicable()},
		{"inapplicable overridden", docInapplicableOverridden()},
		{"concert staff two", docConcertStaffTwo()},
		{"for-part", docForPart()},
		{"sounding not expressible", docSoundingNotExpressible()},
		{"written not expressible", docWrittenNotExpressible()},
		{"not expressible before missing duration", docNotExpressibleBeforeMissingDuration()},
		{"not expressible by later transpose", docNotExpressibleByLaterTranspose()},
		{"huge octave-change", docHugeOctaveChange()},
	}
}
