package musicxml_test

import "strings"

// Documents for the rules of business-spec 36.2 beyond the control
// examples. Defaults as in documents_test.go.

func quarter(step string, octave int) xnote { return pitched(step, octave, "1", "quarter") }

// docTimeRepeats: 4/4; the same 4/4 again in measure 2; 3/4 in measure 3.
func docTimeRepeats() xdoc {
	return onePart(
		bar1(c4("4", "whole")),
		measureN("2", attributes(timeSig("4", "4")), c4("4", "whole").String()),
		measureN("3", attributes(timeSig("3", "4")), c4("3", "half").withDots(1).String()))
}

// docTimeMidBar: 3/4 at position 1/2 of measure 1; measure 2 in 3/4.
func docTimeMidBar() xdoc {
	return onePart(
		bar1(c4("2", "half"), attributes(timeSig("3", "4")), c4("2", "half")),
		meas("2", c4("3", "half").withDots(1)))
}

// docTimeMidLastBar: 3/4 at position 1/2 of the only measure.
func docTimeMidLastBar() xdoc {
	return onePart(bar1(c4("2", "half"), attributes(timeSig("3", "4")), c4("2", "half")))
}

// docTimeSymbols: common at 4/4, cut at 2/2, common at 3/4.
func docTimeSymbols() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), `<time symbol="common"><beats>4</beats><beat-type>4</beat-type></time>`),
			c4("4", "whole").String()),
		measureN("2", attributes(`<time symbol="cut"><beats>2</beats><beat-type>2</beat-type></time>`),
			c4("4", "whole").String()),
		measureN("3", attributes(`<time symbol="common"><beats>3</beats><beat-type>4</beat-type></time>`),
			c4("3", "half").withDots(1).String()))
}

// docTimeParts: single-number symbol at 4/4; 6/8 with interchangeable.
func docTimeParts() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), `<time symbol="single-number"><beats>4</beats><beat-type>4</beat-type></time>`),
			c4("4", "whole").String()),
		measureN("2", attributes(`<time><beats>6</beats><beat-type>8</beat-type>`+
			`<interchangeable><time-relation>parentheses</time-relation><beats>2</beats><beat-type>4</beat-type></interchangeable></time>`),
			c4("3", "half").withDots(1).String()))
}

// docCompositeMeter: divisions 2; 3+2/8, then 3/4 with 2/8 as a sum.
func docCompositeMeter() xdoc {
	return onePart(
		measureN("1", attributes(divisions("2"), timeSig("3+2", "8")),
			c4("3", "quarter").withDots(1).String(), c4("2", "quarter").String()),
		measureN("2", attributes(`<time><beats>3</beats><beat-type>4</beat-type><beats>2</beats><beat-type>8</beat-type></time>`),
			c4("8", "whole").String()))
}

// docTimeNumber: a time with number 2 equal to the meter of the part; in
// measure 2 a time with number 2 that differs.
func docTimeNumber() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), timeSig("4", "4"),
			`<time number="2"><beats>4</beats><beat-type>4</beat-type></time>`), c4("4", "whole").String()),
		measureN("2", attributes(`<time number="2"><beats>3</beats><beat-type>4</beat-type></time>`),
			c4("4", "whole").String()))
}

// docSenzaMisura: 4/4, then senza-misura in measure 2.
func docSenzaMisura() xdoc {
	return onePart(
		bar1(c4("4", "whole")),
		measureN("2", attributes(`<time><senza-misura/></time>`), c4("4", "whole").String()))
}

// docFallbackUntilTime: no time in measure 1; 4/4 from measure 2.
func docFallbackUntilTime() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1")), c4("3", "half").withDots(1).String()),
		measureN("2", attributes(timeSig("4", "4")), c4("4", "whole").String()))
}

// docMicrotoneSigns: alters −0.5, 1.5 and −1.5, then C4.
func docMicrotoneSigns() xdoc {
	return onePart(bar1(quarter("C", 4).withAlter("-0.5"), quarter("C", 4).withAlter("1.5"),
		quarter("C", 4).withAlter("-1.5"), quarter("C", 4)))
}

// docDecimalDurations: durations 0.1 and 3.9 without type.
func docDecimalDurations() xdoc {
	return onePart(bar1(c4("0.1", "").withoutType(), rest("3.9", "")))
}

// docDecimalDivisions: divisions 0.1; two halves of duration 0.2.
func docDecimalDivisions() xdoc {
	return onePart(measureN("1", attributes(divisions("0.1"), timeSig("4", "4")),
		c4("0.2", "half").String(), c4("0.2", "half").String()))
}

// docTwoNominalLengths: P1 in 4/4 with five quarters in measure 2; P2 in
// 3/4.
func docTwoNominalLengths() xdoc {
	q := quarter("C", 4)
	threeFour := func(number string, withTime bool) xmeasure {
		n := c4("3", "half").withDots(1).String()
		if withTime {
			return measureN(number, attributes(divisions("1"), timeSig("3", "4")), n)
		}
		return measureN(number, n)
	}
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{bar1(c4("4", "whole")), meas("2", q, q, q, q, q)}},
		{id: "P2", measures: []xmeasure{threeFour("1", true), threeFour("2", false)}},
	}}
}

// docForwardOfAnotherVoice: a forward with voice "2" and staff 2 before a
// note of voice "1".
func docForwardOfAnotherVoice() xdoc {
	return onePart(bar1("<forward><duration>2</duration><voice>2</voice><staff>2</staff></forward>",
		c4("2", "half")))
}

// docDivisionsChange: divisions 1, then 2 after the first quarter.
func docDivisionsChange() xdoc {
	return onePart(bar1(quarter("C", 4), attributes(divisions("2")),
		c4("1", "eighth"), c4("1", "eighth"), c4("4", "half")))
}

// docDotted: a dotted half and a quarter.
func docDotted() xdoc {
	return onePart(bar1(c4("3", "half").withDots(1), quarter("C", 4)))
}

// docFlatOctave: C flat in octave 4, a whole.
func docFlatOctave() xdoc {
	return onePart(bar1(c4("4", "whole").withAlter("-1")))
}

// docWrittenMismatch: duration 2 with type quarter; then a half.
func docWrittenMismatch() xdoc {
	return onePart(bar1(c4("2", "quarter"), c4("2", "half")))
}

// docNoType: a whole without type.
func docNoType() xdoc { return onePart(bar1(c4("4", "").withoutType())) }

// docNormalType: divisions 6, 2/4; three eighths 3:2 with normal-type;
// then a quarter.
func docNormalType() xdoc {
	triplet := c4("2", "eighth").withTuplet(3, 2, "<normal-type>eighth</normal-type>")
	return onePart(measureN("1", attributes(divisions("6"), timeSig("2", "4")),
		triplet.String(), triplet.String(), triplet.String(), pitched("D", 4, "6", "quarter").String()))
}

// docTupletNotations: as КП-15; the first note has a tuplet without number,
// the second one a tuplet with number 2.
func docTupletNotations() xdoc {
	triplet := c4("8", "eighth").withTuplet(3, 2, "")
	return onePart(measureN("1",
		attributes(divisions("24"), timeSig("2", "4")),
		triplet.withNotations(`<tuplet type="start"/>`).String(),
		triplet.withNotations(`<tuplet type="start" number="2"/>`).String(),
		triplet.String(),
		pitched("D", 4, "24", "quarter").String()))
}

// docTremolo: a double tremolo of two halves with time-modification 2:1,
// then a half.
func docTremolo() xdoc {
	tremolo := func(step, typ string) xnote {
		return pitched(step, 4, "1", "half").withTuplet(2, 1, "").
			withNotations(`<ornaments><tremolo type="` + typ + `">3</tremolo></ornaments>`)
	}
	return onePart(bar1(tremolo("C", "start"), tremolo("E", "stop"), c4("2", "half")))
}

// docAccidentals: C sharp with a plain, a cautionary and a cue-size
// accidental; D with a parenthesized natural.
func docAccidentals() xdoc {
	sharp := quarter("C", 4).withAlter("1")
	return onePart(bar1(
		sharp.withAccidental("<accidental>sharp</accidental>"),
		sharp.withAccidental(`<accidental cautionary="yes">sharp</accidental>`),
		sharp.withAccidental(`<accidental size="cue">sharp</accidental>`),
		quarter("D", 4).withAccidental(`<accidental parentheses="yes">natural</accidental>`)))
}

// docNoteAttrs: notes with the attributes attack, release, dynamics,
// end-dynamics, pizzicato and time-only, one on each note.
func docNoteAttrs() xdoc {
	return onePart(bar1(
		quarter("C", 4).withAttrs(` attack="2"`),
		quarter("C", 4).withAttrs(` pizzicato="yes"`),
		quarter("C", 4).withAttrs(` dynamics="80"`),
		quarter("C", 4).withAttrs(` time-only="1"`)))
}

// docSlash: slash notation over the first two quarters; then a half.
func docSlash() xdoc {
	return onePart(measureN("1",
		attributes(divisions("1"), timeSig("4", "4"), `<measure-style><slash type="start"/></measure-style>`),
		quarter("C", 4).String(), quarter("D", 4).String(),
		attributes(`<measure-style><slash type="stop"/></measure-style>`),
		pitched("E", 4, "2", "half").String()))
}

// docNotehead: C4 whole with a diamond notehead.
func docNotehead() xdoc { return onePart(bar1(c4("4", "whole").withNotehead("diamond"))) }

// docCue: C4; a cue D4; E4 half.
func docCue() xdoc {
	return onePart(bar1(quarter("C", 4), quarter("D", 4).asCue(), pitched("E", 4, "2", "half")))
}

// docHidden: a hidden half note and a hidden half rest.
func docHidden() xdoc {
	return onePart(bar1(c4("2", "half").withAttrs(` print-object="no"`),
		rest("2", "half").withAttrs(` print-object="no"`)))
}

// docChordAfterCue: a cue C4 whole and E4 with chord.
func docChordAfterCue() xdoc {
	return onePart(bar1(c4("4", "whole").asCue(), pitched("E", 4, "4", "whole").withChord()))
}

// docChordAfterRest: a whole rest and E4 with chord.
func docChordAfterRest() xdoc {
	return onePart(bar1(rest("4", "whole"), pitched("E", 4, "4", "whole").withChord()))
}

// docCueInChord: C4 whole and a cue E4 with chord.
func docCueInChord() xdoc {
	return onePart(bar1(c4("4", "whole"), pitched("E", 4, "4", "whole").withChord().asCue()))
}

// docNotYetImported: a metronome of a metric modulation (♩ = ♩.) and a
// sound with tempo 60 in a direction; a fermata and an arpeggiate on the
// note; a fermata at the right barline.
func docNotYetImported() xdoc {
	return onePart(bar1(
		direction(directionType(`<metronome><beat-unit>quarter</beat-unit><beat-unit>quarter</beat-unit>`+
			`<beat-unit-dot/></metronome>`), `<sound tempo="60"/>`),
		c4("4", "whole").withNotations(`<fermata/><arpeggiate/>`),
		`<barline location="right"><fermata/></barline>`))
}

// docRepeats: repeats, endings, segno and coda signs, measure and beat
// repeats in four measures.
func docRepeats() xdoc {
	return onePart(
		bar1(`<barline location="left"><repeat direction="forward"/></barline>`,
			c4("4", "whole"),
			`<barline location="right"><ending number="1" type="stop"/><repeat direction="backward"/></barline>`),
		meas("2", direction(directionType("<segno/>")), direction(directionType("<coda/>")),
			c4("4", "whole"), `<barline location="right"><segno/><coda/></barline>`),
		measureN("3", attributes(`<measure-style><measure-repeat type="start">1</measure-repeat></measure-style>`),
			c4("4", "whole").String()),
		measureN("4", attributes(`<measure-style><beat-repeat type="start"/></measure-style>`),
			c4("4", "whole").String()))
}

// docStaffTuning: staff-details with staff-lines, staff-tuning and capo.
func docStaffTuning() xdoc {
	return onePart(measureN("1",
		attributes(divisions("1"), timeSig("4", "4"),
			`<staff-details><staff-lines>6</staff-lines>`+
				`<staff-tuning line="1"><tuning-step>E</tuning-step><tuning-octave>2</tuning-octave></staff-tuning>`+
				`<capo>2</capo></staff-details>`),
		c4("4", "whole").String()))
}

// docDirectionOffsets: words with offsets: +2 divisions with voice and
// staff at 0; −8 at 1/2; +8 at the end of the measure.
func docDirectionOffsets() xdoc {
	words := func(text, offset, extra string) string {
		return direction(directionType("<words>"+text+"</words>"), "<offset>"+offset+"</offset>"+extra)
	}
	return onePart(bar1(
		words("a", "2", "<voice>1</voice><staff>1</staff>"),
		c4("2", "half"),
		words("b", "-8", ""),
		c4("2", "half"),
		words("c", "8", "")))
}

// docMeasureText: a measure with the text attribute and only a quarter.
func docMeasureText() xdoc {
	return onePart(bar1(quarter("C", 4)).withAttrs(` text="1a"`))
}

// docReportOrder: header, score-part children and a note with lost
// attribute, conversions and a lost child after a gap.
func docReportOrder() xdoc {
	return xdoc{
		header: `<work><work-title>Title</work-title></work>` +
			`<credit page="1"><credit-words>Title</credit-words></credit>`,
		scoreParts: []string{scorePart("P1", "Part",
			`<score-instrument id="P1-I1"><instrument-name>Violin</instrument-name><instrument-sound>strings.violin</instrument-sound></score-instrument>`,
			`<midi-instrument id="P1-I1"><midi-channel>1</midi-channel></midi-instrument>`)},
		parts: []xpart{{id: "P1", measures: []xmeasure{bar1(
			forward("1", "1"),
			c4("2", "quarter").withAttrs(` attack="2" print-object="no"`).withLyric("la"),
			rest("1", "quarter"),
		)}}},
	}
}

// docStaves: two staves; a grace on staff 1, C4 on staff 1, C3 on staff 2.
func docStaves() xdoc {
	return onePart(measureN("1",
		attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>"),
		pitched("B", 4, "", "eighth").asGrace("<grace/>").withStaff("1").String(),
		c4("4", "whole").withStaff("1").String(),
		backup("4"),
		pitched("C", 3, "4", "whole").withVoice("2").withStaff("2").String()))
}

// docPlaces: two staves; key and clef of staff 2; a chord with a lyric on
// its second note; a tied note; a note of voice "2" on staff 2 with a lyric.
func docPlaces() xdoc {
	return onePart(measureN("1",
		attributes(divisions("1"), `<key number="2"><fifths>0</fifths></key>`, timeSig("4", "4"),
			"<staves>2</staves>", `<clef number="2"><sign>F</sign><line>4</line></clef>`),
		c4("2", "half").withStaff("1").String(),
		pitched("E", 4, "2", "half").withChord().withStaff("1").withLyric("la").String(),
		pitched("D", 4, "2", "half").withStaff("1").withTie("start").String(),
		backup("4"),
		pitched("C", 3, "4", "whole").withVoice("2").withStaff("2").withLyric("lo").String()))
}

// docPartLevelOrder: a score-instrument, two staves and a note without
// voice: the entries of the part level in the order of П-31.
func docPartLevelOrder() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part",
			`<score-instrument id="P1-I1"><instrument-name>Piano</instrument-name></score-instrument>`)},
		parts: []xpart{{id: "P1", measures: []xmeasure{measureN("1",
			attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>"),
			c4("4", "whole").withStaff("1").String(),
			backup("4"),
			pitched("C", 3, "4", "whole").withoutVoice().withStaff("2").String())}}},
	}
}

// docContainers: a part-group around the part in the part-list and a
// barline with the segno attribute and a segno child.
func docContainers() xdoc {
	return xdoc{
		partList: `<part-group type="start" number="1"><group-name>Strings</group-name>` +
			`<group-symbol>bracket</group-symbol></part-group>` +
			scorePart("P1", "Part") +
			`<part-group type="stop" number="1"/>`,
		parts: []xpart{{id: "P1", measures: []xmeasure{bar1(
			c4("4", "whole"),
			`<barline location="right" segno="s1"><segno/></barline>`)}}},
	}
}

// docNonControlling: a measure with non-controlling="yes".
func docNonControlling() xdoc {
	return onePart(bar1(c4("4", "whole")).withAttrs(` non-controlling="yes"`))
}

// docOneStaff: a note with staff 1 in a part of one staff.
func docOneStaff() xdoc { return onePart(bar1(c4("4", "whole").withStaff("1"))) }

// docGraceWithoutVoice: a grace and C4, both without voice.
func docGraceWithoutVoice() xdoc {
	return onePart(bar1(pitched("B", 4, "", "eighth").asGrace("<grace/>").withoutVoice(),
		c4("4", "whole").withoutVoice()))
}

// docLayerSkipped: three notes without voice; the layer of the cue note
// has no event and becomes no voice.
func docLayerSkipped() xdoc {
	return onePart(bar1(c4("4", "whole").withoutVoice(), backup("4"),
		pitched("E", 4, "4", "whole").withoutVoice().asCue(), backup("4"),
		pitched("D", 4, "2", "half").withoutVoice()))
}

// docLayersAcrossMeasures: notes without voice in two measures; the second
// layer first appears in measure 2.
func docLayersAcrossMeasures() xdoc {
	return onePart(
		bar1(c4("4", "whole").withoutVoice()),
		meas("2", c4("4", "whole").withoutVoice(), backup("4"), pitched("E", 3, "4", "whole").withoutVoice()))
}

// docVoiceAndLayer: a note without voice first, then voice "2".
func docVoiceAndLayer() xdoc {
	return onePart(bar1(c4("4", "whole").withoutVoice(), backup("4"),
		pitched("G", 3, "4", "whole").withVoice("2")))
}

// docVoiceOrder: voice "2" appears before voice "1".
func docVoiceOrder() xdoc {
	return onePart(bar1(pitched("G", 3, "4", "whole").withVoice("2"), backup("4"), c4("4", "whole")))
}

// docMeasureRestNotAlone: a measure rest with a half and C4 half.
func docMeasureRestNotAlone() xdoc {
	r := measureRest("2")
	r.typ = "half"
	return onePart(bar1(r, c4("2", "half")))
}

// docMeasureRestWithType: 3/4; a measure rest with type whole and a dot.
func docMeasureRestWithType() xdoc {
	r := measureRest("3")
	r.typ = "whole"
	r.dots = 1
	return onePart(measureN("1", attributes(divisions("1"), timeSig("3", "4")), r.String()))
}

// docImplicitTwoParts: 3/4; P1 starts with an implicit measure of a
// quarter, P2 with a measure of a half without implicit.
func docImplicitTwoParts() xdoc {
	first := func(n xnote) xmeasure {
		return measureN("0", attributes(divisions("1"), timeSig("3", "4")), n.String())
	}
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{
			first(pitched("D", 4, "1", "quarter")).implicit(),
			meas("1", pitched("E", 4, "3", "half").withDots(1)),
		}},
		{id: "P2", measures: []xmeasure{
			first(c4("2", "half")),
			meas("1", c4("3", "half").withDots(1)),
		}},
	}}
}

// docImplicitEmpty: an implicit first measure without notes; C4 whole in
// measure 2.
func docImplicitEmpty() xdoc {
	return onePart(
		measureN("1", attributes(divisions("1"), timeSig("4", "4"))).implicit(),
		meas("2", c4("4", "whole")))
}

// docPartsOfDifferentLength: P1 of two measures, P2 of one.
func docPartsOfDifferentLength() xdoc {
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{bar1(c4("4", "whole")), meas("2", c4("4", "whole"))}},
		{id: "P2", measures: []xmeasure{bar1(pitched("E", 4, "4", "whole"))}},
	}}
}

// docLatePart: P2 first appears in measure 2: in score-partwise its
// measure 1 is empty, in score-timewise measure 1 has no part P2.
func docLatePart() xdoc {
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{bar1(c4("4", "whole")), meas("2", c4("4", "whole"))}},
		{id: "P2", measures: []xmeasure{
			meas("1").absent(),
			measureN("2", attributes(divisions("1"), timeSig("4", "4")), pitched("E", 4, "4", "whole").String()),
		}},
	}}
}

// docLayoutOnly: only transferred elements and layout (ТР-17).
func docLayoutOnly() xdoc {
	return xdoc{
		header: `<defaults><scaling><millimeters>7</millimeters><tenths>40</tenths></scaling>` +
			`<page-layout><page-height>1700</page-height><page-width>1200</page-width></page-layout></defaults>`,
		scoreParts: []string{scorePart("P1", "Part",
			`<part-name-display><display-text>Part</display-text></part-name-display>`)},
		parts: []xpart{{id: "P1", measures: []xmeasure{measureN("1",
			`<print new-system="yes"/>`,
			attributes(divisions("1"), `<time separator="none"><beats>4</beats><beat-type>4</beat-type></time>`,
				`<staff-details><staff-lines>5</staff-lines></staff-details>`),
			c4("2", "half").withAttrs(` default-x="10" color="#000000" print-leger="no" id="n1"`).
				withTypeAttrs(` size="full"`).withStem("up").withBeam("begin").String(),
			xnote{
				attrs:    ` print-object="yes"`,
				rest:     "<rest><display-step>B</display-step><display-octave>4</display-octave></rest>",
				duration: "2", voice: "1", typ: "half",
			}.String(),
			`<barline location="right" id="b1"><bar-style>light-heavy</bar-style></barline>`,
		).withAttrs(` width="200" id="m1"`)}}},
	}
}

// docAbbreviation: an empty part name and an abbreviation.
func docAbbreviation() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "", `<part-abbreviation>Vln.</part-abbreviation>`)},
		parts:      []xpart{{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}}},
	}
}

// docThreeParts: P1, P2, P3 of one measure each.
func docThreeParts() xdoc {
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
		{id: "P2", measures: []xmeasure{bar1(c4("4", "whole"))}},
		{id: "P3", measures: []xmeasure{bar1(c4("4", "whole"))}},
	}}
}

// docMiddleWithoutPart: score-parts P1, P2, P3; parts P1 and P3.
func docMiddleWithoutPart() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part"), scorePart("P2", "Part"), scorePart("P3", "Part")},
		parts: []xpart{
			{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "P3", measures: []xmeasure{bar1(c4("4", "whole"))}},
		},
	}
}

// docOverlapFirst: P1 overlaps in measure 1 as in КП-32; P2 is fine.
func docOverlapFirst() xdoc {
	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{kp32().parts[0].measures[0]}},
		{id: "P2", measures: []xmeasure{bar1(c4("4", "whole"))}},
	}}
}

// Documents refused before the traversal (П-9, П-34).

// docDuplicateScorePart: score-parts P1, P2, P1; parts P1, P2 and an
// unknown PX.
func docDuplicateScorePart() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part"), scorePart("P2", "Part"), scorePart("P1", "Part")},
		parts: []xpart{
			{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "P2", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "PX", measures: []xmeasure{bar1(c4("4", "whole"))}},
		},
	}
}

// docUnknownAndDuplicatePart: score-part P1; parts P1, P1 and PX.
func docUnknownAndDuplicatePart() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part")},
		parts: []xpart{
			{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "PX", measures: []xmeasure{bar1(c4("4", "whole"))}},
		},
	}
}

// docTwoUnknownParts: score-part P1; parts P1, PY and PX.
func docTwoUnknownParts() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part")},
		parts: []xpart{
			{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "PY", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "PX", measures: []xmeasure{bar1(c4("4", "whole"))}},
		},
	}
}

// docOverlapThenUnknownPart: P1 overlaps in measure 1; PX is unknown.
func docOverlapThenUnknownPart() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part")},
		parts: []xpart{
			{id: "P1", measures: []xmeasure{kp32().parts[0].measures[0]}},
			{id: "PX", measures: []xmeasure{bar1(c4("4", "whole"))}},
		},
	}
}

// docDuplicatePart: score-part P1; two parts P1.
func docDuplicatePart() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("P1", "Part")},
		parts: []xpart{
			{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
			{id: "P1", measures: []xmeasure{bar1(c4("4", "whole"))}},
		},
	}
}

// docPartWithoutMeasures: P1 has no measures, P2 has one.
func docPartWithoutMeasures() xdoc {
	return xdoc{parts: []xpart{
		{id: "P1"},
		{id: "P2", measures: []xmeasure{bar1(c4("4", "whole"))}},
	}}
}

// docOnlyPartWithoutMeasures: the only part has no measures.
func docOnlyPartWithoutMeasures() xdoc { return xdoc{parts: []xpart{{id: "P1"}}} }

// Documents refused in the traversal.

// docOverlapBeforeMissingDuration: an overlap of voice "1", then a note
// without duration in the same measure.
func docOverlapBeforeMissingDuration() xdoc {
	return onePart(bar1(c4("2", "half"), backup("1"), pitched("D", 4, "1", "quarter"),
		pitched("E", 4, "1", "quarter").withoutDuration()))
}

// docMissingDurationBeforeOverlap: a note without duration, then an
// overlap of voice "1".
func docMissingDurationBeforeOverlap() xdoc {
	return onePart(bar1(pitched("E", 4, "1", "quarter").withoutDuration(),
		c4("2", "half"), backup("1"), pitched("D", 4, "1", "quarter")))
}

// docNoMeterAndMissingDuration: no time and a note without duration.
func docNoMeterAndMissingDuration() xdoc {
	return onePart(measureN("1", attributes(divisions("1")), c4("4", "whole").withoutDuration().String()))
}

// docTwoOverlapsReversed: 6/4, voice "1": C4 whole; D4 half; backup 6;
// F4 quarter, which overlaps C4 at 0; forward 4; E4 quarter, which
// overlaps D4 at 5/4 later in the document.
func docTwoOverlapsReversed() xdoc {
	return onePart(measureN("1", attributes(divisions("1"), timeSig("6", "4")),
		c4("4", "whole").String(), pitched("D", 4, "2", "half").String(), backup("6"),
		quarter("F", 4).String(), forward("4", ""), quarter("E", 4).String()))
}

// docOverlapOnlyWithPrevious: voice "1": A4 whole; backup 1; C5 quarter
// at 3/4; backup 3; B4 quarter at 1/4. By start the events are A4, B4,
// C5: only B4 starts before the end of its previous event A4; C5 starts
// after the end of its previous event B4, although it stands earlier in
// the document and within A4.
func docOverlapOnlyWithPrevious() xdoc {
	return onePart(bar1(pitched("A", 4, "4", "whole"), backup("1"), quarter("C", 5), backup("3"), quarter("B", 4)))
}

// docOverlapsInTwoMeasures: an overlap at 1/4 in measure 1 and at 0 in
// measure 2, both of voice "1".
func docOverlapsInTwoMeasures() xdoc {
	return onePart(
		bar1(c4("2", "half"), backup("1"), quarter("D", 4)),
		meas("2", c4("4", "whole"), backup("4"), quarter("D", 4)))
}

// docOverlapsInTwoVoices: voice "1": C4 whole; voice "2": G3 half and A3
// at 1/4, which overlaps G3; then voice "1": D4 at 0, which overlaps C4
// later in the document.
func docOverlapsInTwoVoices() xdoc {
	return onePart(bar1(
		c4("4", "whole"), backup("4"),
		pitched("G", 3, "2", "half").withVoice("2"), backup("1"),
		pitched("A", 3, "1", "quarter").withVoice("2"), backup("2"),
		quarter("D", 4)))
}

// docNoDivisions: no divisions before the note.
func docNoDivisions() xdoc {
	return onePart(measureN("1", attributes(timeSig("4", "4")), c4("4", "whole").String()))
}

// docBackupBeforeStart: a backup of 2 after a quarter.
func docBackupBeforeStart() xdoc { return onePart(bar1(quarter("C", 4), backup("2"))) }

// docZeroDuration: a note of duration 0.
func docZeroDuration() xdoc { return onePart(bar1(c4("0", "whole"))) }

// docZeroDivisions: divisions 0.
func docZeroDivisions() xdoc {
	return onePart(measureN("1", attributes(divisions("0"), timeSig("4", "4")), c4("4", "whole").String()))
}

// docUnreadableBeats: beats "x".
func docUnreadableBeats() xdoc {
	return onePart(measureN("1", attributes(divisions("1"), timeSig("x", "4")), c4("4", "whole").String()))
}

// docHugeDuration: a duration of 10^80, beyond the range of exact
// arithmetic of common/fraction (components up to 2^255 - 1).
func docHugeDuration() xdoc {
	return onePart(bar1(c4("1"+strings.Repeat("0", 80), "whole")))
}

// docEmptyNameAndID: a part without name and with an empty id.
func docEmptyNameAndID() xdoc {
	return xdoc{
		scoreParts: []string{scorePart("", "")},
		parts:      []xpart{{id: "", measures: []xmeasure{bar1(c4("4", "whole"))}}},
	}
}

func ruleDocuments() []namedDocument {
	return []namedDocument{
		{"time repeats", docTimeRepeats()},
		{"time mid bar", docTimeMidBar()},
		{"time mid last bar", docTimeMidLastBar()},
		{"time symbols", docTimeSymbols()},
		{"time parts", docTimeParts()},
		{"composite meter", docCompositeMeter()},
		{"time number", docTimeNumber()},
		{"senza misura", docSenzaMisura()},
		{"fallback until time", docFallbackUntilTime()},
		{"microtone signs", docMicrotoneSigns()},
		{"decimal durations", docDecimalDurations()},
		{"decimal divisions", docDecimalDivisions()},
		{"two nominal lengths", docTwoNominalLengths()},
		{"forward of another voice", docForwardOfAnotherVoice()},
		{"divisions change", docDivisionsChange()},
		{"dotted", docDotted()},
		{"flat octave", docFlatOctave()},
		{"written mismatch", docWrittenMismatch()},
		{"no type", docNoType()},
		{"normal type", docNormalType()},
		{"tuplet notations", docTupletNotations()},
		{"tremolo", docTremolo()},
		{"accidentals", docAccidentals()},
		{"note attributes", docNoteAttrs()},
		{"slash", docSlash()},
		{"notehead", docNotehead()},
		{"cue", docCue()},
		{"hidden", docHidden()},
		{"chord after cue", docChordAfterCue()},
		{"chord after rest", docChordAfterRest()},
		{"cue in chord", docCueInChord()},
		{"not yet imported", docNotYetImported()},
		{"repeats", docRepeats()},
		{"staff tuning", docStaffTuning()},
		{"direction offsets", docDirectionOffsets()},
		{"measure text", docMeasureText()},
		{"report order", docReportOrder()},
		{"staves", docStaves()},
		{"places", docPlaces()},
		{"part level order", docPartLevelOrder()},
		{"containers", docContainers()},
		{"non-controlling", docNonControlling()},
		{"one staff", docOneStaff()},
		{"grace without voice", docGraceWithoutVoice()},
		{"layer skipped", docLayerSkipped()},
		{"layers across measures", docLayersAcrossMeasures()},
		{"voice and layer", docVoiceAndLayer()},
		{"voice order", docVoiceOrder()},
		{"measure rest not alone", docMeasureRestNotAlone()},
		{"measure rest with type", docMeasureRestWithType()},
		{"implicit two parts", docImplicitTwoParts()},
		{"implicit empty", docImplicitEmpty()},
		{"parts of different length", docPartsOfDifferentLength()},
		{"late part", docLatePart()},
		{"layout only", docLayoutOnly()},
		{"abbreviation", docAbbreviation()},
		{"three parts", docThreeParts()},
		{"middle without part", docMiddleWithoutPart()},
		{"overlap first", docOverlapFirst()},
		{"duplicate score-part", docDuplicateScorePart()},
		{"unknown and duplicate part", docUnknownAndDuplicatePart()},
		{"two unknown parts", docTwoUnknownParts()},
		{"overlap then unknown part", docOverlapThenUnknownPart()},
		{"duplicate part", docDuplicatePart()},
		{"part without measures", docPartWithoutMeasures()},
		{"only part without measures", docOnlyPartWithoutMeasures()},
		{"overlap before missing duration", docOverlapBeforeMissingDuration()},
		{"missing duration before overlap", docMissingDurationBeforeOverlap()},
		{"no meter and missing duration", docNoMeterAndMissingDuration()},
		{"two overlaps reversed", docTwoOverlapsReversed()},
		{"overlap only with the previous event", docOverlapOnlyWithPrevious()},
		{"overlaps in two measures", docOverlapsInTwoMeasures()},
		{"overlaps in two voices", docOverlapsInTwoVoices()},
		{"no divisions", docNoDivisions()},
		{"backup before start", docBackupBeforeStart()},
		{"zero duration", docZeroDuration()},
		{"zero divisions", docZeroDivisions()},
		{"unreadable beats", docUnreadableBeats()},
		{"huge duration", docHugeDuration()},
		{"empty name and id", docEmptyNameAndID()},
	}
}

// rawDocument is a document whose text the builders cannot produce.
type rawDocument struct {
	name string
	text string
}

// timewiseWithoutMeasures is score-timewise with a part-list and no
// measures (П-9).
const timewiseWithoutMeasures = xmlDeclaration + `<score-timewise version="4.0">` +
	`<part-list><score-part id="P1"><part-name>Part</part-name></score-part></part-list>` +
	`</score-timewise>`

// timewiseDuplicateInMeasure is score-timewise with two parts P1 in its
// only measure (П-9).
const timewiseDuplicateInMeasure = xmlDeclaration + `<score-timewise version="4.0">` +
	`<part-list><score-part id="P1"><part-name>Part</part-name></score-part></part-list>` +
	`<measure number="1">` +
	`<part id="P1"><attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>` +
	`<note><pitch><step>C</step><octave>4</octave></pitch><duration>4</duration><voice>1</voice><type>whole</type></note></part>` +
	`<part id="P1"><note><pitch><step>C</step><octave>4</octave></pitch><duration>4</duration><voice>1</voice><type>whole</type></note></part>` +
	`</measure></score-timewise>`

// noteWithoutContent is a document with a note that has no pitch, rest or
// unpitched.
const noteWithoutContent = xmlDeclaration + `<score-partwise version="4.0">` +
	`<part-list><score-part id="P1"><part-name>Part</part-name></score-part></part-list>` +
	`<part id="P1"><measure number="1"><attributes><divisions>1</divisions>` +
	`<time><beats>4</beats><beat-type>4</beat-type></time></attributes>` +
	`<note><duration>4</duration><voice>1</voice><type>whole</type></note>` +
	`</measure></part></score-partwise>`

func rawDocuments() []rawDocument {
	return []rawDocument{
		{"timewise without measures", timewiseWithoutMeasures},
		{"timewise duplicate in measure", timewiseDuplicateInMeasure},
		{"note without content", noteWithoutContent},
	}
}
