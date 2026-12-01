package musicxml_test

import (
	"strings"
)

// This file builds the documents of the control examples of business-spec
// 36.4, section 6, and the other documents of the tempo tests. Unless said
// otherwise: score-partwise, one part P1, one measure "1", divisions 1,
// 4/4, notes with a type equal to their duration and voice "1"; "at the
// start" is after the attributes and before the first note.

// soundEl is a sound element with attributes (each with a leading space)
// and children.
func soundEl(attrs string, children ...string) string {
	if len(children) == 0 {
		return "<sound" + attrs + "/>"
	}
	return "<sound" + attrs + ">" + strings.Join(children, "") + "</sound>"
}

// tempoSound is a sound with a tempo attribute and children.
func tempoSound(value string, children ...string) string {
	return soundEl(` tempo="`+value+`"`, children...)
}

// offsetEl is an offset element without the sound attribute.
func offsetEl(value string) string { return "<offset>" + value + "</offset>" }

// offsetWithSound is an offset element with its sound attribute.
func offsetWithSound(value, sound string) string {
	return `<offset sound="` + sound + `">` + value + "</offset>"
}

// metronome is a direction-type with a metronome of the attributes (each
// with a leading space) and the children.
func metronome(attrs string, children ...string) string {
	return directionType("<metronome" + attrs + ">" + strings.Join(children, "") + "</metronome>")
}

func beatUnit(value string) string { return "<beat-unit>" + value + "</beat-unit>" }

const beatUnitDot = "<beat-unit-dot/>"

func perMinute(text string) string { return "<per-minute>" + text + "</per-minute>" }

// metro is a direction-type with a metronome of one beat-unit, the number
// of beat-unit-dot and a per-minute text.
func metro(unit string, dots int, pm string) string {
	children := []string{beatUnit(unit)}
	for range dots {
		children = append(children, beatUnitDot)
	}
	return metronome("", append(children, perMinute(pm))...)
}

// metronomeNote is a metronome-note of a metronome-type.
func metronomeNote(typ string) string {
	return "<metronome-note><metronome-type>" + typ + "</metronome-type></metronome-note>"
}

// wordsType is a direction-type with words.
func wordsType(text string) string { return directionType("<words>" + text + "</words>") }

func noteD(dur, typ string) xnote { return pitched("D", 4, dur, typ) }
func noteE(dur, typ string) xnote { return pitched("E", 4, dur, typ) }
func noteF(dur, typ string) xnote { return pitched("F", 4, dur, typ) }

// c4w is C4 (4, whole).
func c4w() xnote { return c4("4", "whole") }

// zeros is a text of n zeros.
func zeros(n int) string { return strings.Repeat("0", n) }

// twoParts is a document of the parts P1 and P2 with their measures.
func twoParts(p1, p2 []xmeasure) xdoc {
	return xdoc{parts: []xpart{{id: "P1", measures: p1}, {id: "P2", measures: p2}}}
}

// fourQuarters are C4, D4, E4, F4, each (1, quarter).
func fourQuarters() []any {
	return []any{c4("1", "quarter"), noteD("1", "quarter"), noteE("1", "quarter"), noteF("1", "quarter")}
}

// kp11v1: КП-11 without the sound.
func kp11v1() xdoc { return onePart(bar1(fourQuarters()...)) }

// kp11v3: a metronome ♩. = 60 and a sound with tempo 90 in one direction.
func kp11v3() xdoc {
	return onePart(bar1(direction(metro("quarter", 1, "60"), tempoSound("90")), c4w()))
}

// kp11v4: a metronome ♪ "132-144" and a sound with tempo 69.
func kp11v4() xdoc {
	return onePart(bar1(direction(metro("eighth", 0, "132-144"), tempoSound("69")), c4w()))
}

// kp11v5: a metronome ♩ "c. 108" without sound.
func kp11v5() xdoc { return onePart(bar1(direction(metro("quarter", 0, "c. 108")), c4w())) }

// kp11v6: a metronome ♩ = 90 without sound.
func kp11v6() xdoc { return onePart(bar1(direction(metro("quarter", 0, "90")), c4w())) }

// kp11v7: a metronome ♩ = 120 and a sound with tempo 100.
func kp11v7() xdoc {
	return onePart(bar1(direction(metro("quarter", 0, "120"), tempoSound("100")), c4w()))
}

// kp11v8: a metronome ♩. = 80 without sound and a sound in the measure
// with tempo 120; soundFirst swaps them.
func kp11v8(soundFirst bool) xdoc {
	dir := direction(metro("quarter", 1, "80"))
	if soundFirst {
		return onePart(bar1(tempoSound("120"), dir, c4w()))
	}
	return onePart(bar1(dir, tempoSound("120"), c4w()))
}

// kp11v9: two measures with sounds of tempo 120 and 60.
func kp11v9() xdoc {
	return onePart(bar1(tempoSound("120"), c4w()), meas("2", tempoSound("60"), noteD("4", "whole")))
}

// kp11v10: a sound 120; C4 half; a direction with a metronome ♩ = 60 and a
// sound with tempo 60; D4 half. Case 1: the direction has offset −1
// without the sound attribute; 2: offset −1 with sound yes; 3: the sound
// has the child offset −1.
func kp11v10(c int) xdoc {
	return onePart(bar1(tempoSound("120"), c4("2", "half"), kp11v10Direction(c), noteD("2", "half")))
}

func kp11v10Direction(c int) string {
	switch c {
	case 1:
		return direction(metro("quarter", 0, "60"), offsetEl("-1"), tempoSound("60"))
	case 2:
		return direction(metro("quarter", 0, "60"), offsetWithSound("-1", "yes"), tempoSound("60"))
	default:
		return direction(metro("quarter", 0, "60"), tempoSound("60", offsetEl("-1")))
	}
}

// kp11v11: a sound 120; C4 half; a metronome ♩ = 60 without sound in a
// direction with offset −1; D4 half.
func kp11v11() xdoc {
	return onePart(bar1(tempoSound("120"), c4("2", "half"),
		direction(metro("quarter", 0, "60"), offsetEl("-1")), noteD("2", "half")))
}

// kp11v12: a metronome ♩ = 120 and a sound 120 with the child offset −1.
func kp11v12() xdoc {
	return onePart(bar1(direction(metro("quarter", 0, "120"), tempoSound("120", offsetEl("-1"))), c4w()))
}

// kp11v13: case 1: a sound with tempo 0; case 2: a direction with a
// metronome ♩ = 90 and a sound with tempo 0.
func kp11v13(c int) xdoc {
	if c == 1 {
		return onePart(bar1(tempoSound("0"), c4w()))
	}
	return onePart(bar1(direction(metro("quarter", 0, "90"), tempoSound("0")), c4w()))
}

// kp11v14: two parts of two measures; P1 sounds 120 and 80, P2 sounds 120
// and 60.
func kp11v14() xdoc {
	return twoParts(
		[]xmeasure{bar1(tempoSound("120"), c4w()), meas("2", tempoSound("80"), noteD("4", "whole"))},
		[]xmeasure{bar1(tempoSound("120"), noteE("4", "whole")), meas("2", tempoSound("60"), noteF("4", "whole"))})
}

// kp11v16: P1 without tempo; P2 with a sound 100.
func kp11v16() xdoc {
	return twoParts([]xmeasure{bar1(c4w())}, []xmeasure{bar1(tempoSound("100"), noteE("4", "whole"))})
}

// kp11v17: P1 a metronome ♩. = 80 and a sound 120; P2 a metronome ♩ = 120
// and a sound 120.
func kp11v17() xdoc {
	return twoParts(
		[]xmeasure{bar1(direction(metro("quarter", 1, "80"), tempoSound("120")), c4w())},
		[]xmeasure{bar1(direction(metro("quarter", 0, "120"), tempoSound("120")), noteE("4", "whole"))})
}

// kp11v18: two measures; a sound 60 only at the start of measure 2.
func kp11v18() xdoc {
	return onePart(bar1(c4w()), meas("2", tempoSound("60"), noteD("4", "whole")))
}

// kp11v19: case 1: a sound with tempo 120 and dynamics 80; case 2: a sound
// with dynamics 80 only.
func kp11v19(c int) xdoc {
	if c == 1 {
		return onePart(bar1(soundEl(` tempo="120" dynamics="80"`), c4w()))
	}
	return onePart(bar1(soundEl(` dynamics="80"`), c4w()))
}

// kp11v20: a sound with tempo 92.5.
func kp11v20() xdoc { return onePart(bar1(tempoSound("92.5"), c4w())) }

// kp11v21: measure 2 has a metronome ♩ = ♩. without per-minute.
func kp11v21() xdoc {
	return onePart(bar1(tempoSound("120"), c4w()),
		meas("2", direction(metronome("", beatUnit("quarter"), beatUnit("quarter"), beatUnitDot)), noteD("4", "whole")))
}

// kp11v22: words "Allegro" and a sound 132 in one direction.
func kp11v22() xdoc {
	return onePart(bar1(direction(wordsType("Allegro"), tempoSound("132")), c4w()))
}

// kp11v23: case 1: a sound with tempo −60; case 2: a sound 120 with the
// child offset 1 before the attributes.
func kp11v23(c int) xdoc {
	if c == 1 {
		return onePart(bar1(tempoSound("-60"), c4w()))
	}
	return onePart(measureN("1", tempoSound("120", offsetEl("1")),
		attributes(divisions("1"), timeSig("4", "4")), c4w().String()))
}

// kp11v24: a sound 120; C4 whole; a sound 60 after the note.
func kp11v24() xdoc { return onePart(bar1(tempoSound("120"), c4w(), tempoSound("60"))) }

// kp11v25: a metronome ♩ = 120 without sound; C4 quarter; a direction with
// offset −2 and a metronome without sound; D4 dotted half. Case 1: the
// second metronome is ♩. = 80; case 2: ♩ = 120.
func kp11v25(c int) xdoc {
	second := metro("quarter", 1, "80")
	if c == 2 {
		second = metro("quarter", 0, "120")
	}
	return onePart(bar1(direction(metro("quarter", 0, "120")), c4("1", "quarter"),
		direction(second, offsetEl("-2")), noteD("3", "half").withDots(1)))
}

// kp11v26: case 1: a metronome ♩ = "0" without sound; case 2: two measures,
// a metronome ♩ = 60 without sound at the start of measure 2.
func kp11v26(c int) xdoc {
	if c == 1 {
		return onePart(bar1(direction(metro("quarter", 0, "0")), c4w()))
	}
	return onePart(bar1(c4w()), meas("2", direction(metro("quarter", 0, "60")), noteD("4", "whole")))
}

// kp11v27: a sound 100, then a metronome without sound. Case 1: ♪ with
// beat-unit-tied ♪. and per-minute 120; case 2: metronome-note with
// metronome-relation.
func kp11v27(c int) xdoc {
	m := metronome("", beatUnit("eighth"),
		"<beat-unit-tied>"+beatUnit("eighth")+beatUnitDot+"</beat-unit-tied>", perMinute("120"))
	if c == 2 {
		m = metronome("", metronomeNote("quarter"), "<metronome-relation>equals</metronome-relation>",
			metronomeNote("eighth"))
	}
	return onePart(bar1(tempoSound("100"), direction(m), c4w()))
}

// kp11v28: a sound with tempo 120 and time-only "2".
func kp11v28() xdoc { return onePart(bar1(soundEl(` tempo="120" time-only="2"`), c4w())) }

// kp11v29: P1 a sound 100; P2 a metronome ♪ = 200 and a sound 120 with the
// child offset −1.
func kp11v29() xdoc {
	return twoParts(
		[]xmeasure{bar1(tempoSound("100"), c4w())},
		[]xmeasure{bar1(direction(metro("eighth", 0, "200"), tempoSound("120", offsetEl("-1"))), noteE("4", "whole"))})
}

// kp11v10TwoParts is КП-11в10, case 2, in the parts P1 and P2.
func kp11v10TwoParts() xdoc {
	d := kp11v10(2)
	return twoParts(d.parts[0].measures, d.parts[0].measures)
}

// docTempoRepeated: two measures, each with a sound 120 at the start.
func docTempoRepeated() xdoc {
	return onePart(bar1(tempoSound("120"), c4w()), meas("2", tempoSound("120"), noteD("4", "whole")))
}

// docTempoBars: P1 in 3/4 and P2 in 4/4, two measures each; sounds 120 in
// measure 1 of both, 60 in measure 2 of P1 and 90 in measure 2 of P2.
func docTempoBars() xdoc {
	dotted := c4("3", "half").withDots(1)
	return twoParts(
		[]xmeasure{
			measureN("1", attributes(divisions("1"), timeSig("3", "4")), tempoSound("120"), dotted.String()),
			meas("2", tempoSound("60"), noteD("3", "half").withDots(1)),
		},
		[]xmeasure{
			bar1(tempoSound("120"), noteE("4", "whole")),
			meas("2", tempoSound("90"), noteF("4", "whole")),
		})
}

// docHugeTempoPosition: measures 1–4 with C4 of duration 57·10^75 (bar
// length 1.425·10^76; the end of measure 4 is 5.7·10^76, in the range of
// exact arithmetic ±(2^255−1) ≈ ±5.79·10^76); a sound 120 at the start of
// measure 1; in measure 4 after the note: divisions 0.25, a sound 60 with
// the child offset 2·10^76, divisions 1 again. The position of that sound
// in its measure is 3.425·10^76, from the common start 7.7·10^76: out of
// range. With tail, measures 5 (the same C4) and 6 (E4 whole) follow: the
// start of bar 6 (7.125·10^76) is out of range as well.
func docHugeTempoPosition(tail bool) xdoc {
	long := c4("57"+zeros(75), "whole")
	measures := []xmeasure{
		bar1(tempoSound("120"), long),
		meas("2", long),
		meas("3", long),
		meas("4", long, attributes(divisions("0.25")), tempoSound("60", offsetEl("2e76")),
			attributes(divisions("1"))),
	}
	if tail {
		measures = append(measures, meas("5", long), meas("6", noteE("4", "whole")))
	}
	return onePart(measures...)
}

// tempoDocuments are the documents of the tempo tests that import.
func tempoDocuments() []namedDocument {
	return []namedDocument{
		{"КП-11в1", kp11v1()}, {"КП-11в3", kp11v3()}, {"КП-11в4", kp11v4()}, {"КП-11в5", kp11v5()},
		{"КП-11в6", kp11v6()}, {"КП-11в7", kp11v7()}, {"КП-11в8 metronome first", kp11v8(false)},
		{"КП-11в8 sound first", kp11v8(true)}, {"КП-11в9", kp11v9()},
		{"КП-11в10 case 1", kp11v10(1)}, {"КП-11в10 case 2", kp11v10(2)}, {"КП-11в10 case 3", kp11v10(3)},
		{"КП-11в11", kp11v11()}, {"КП-11в12", kp11v12()}, {"КП-11в13 case 1", kp11v13(1)},
		{"КП-11в13 case 2", kp11v13(2)}, {"КП-11в14", kp11v14()}, {"КП-11в16", kp11v16()},
		{"КП-11в17", kp11v17()}, {"КП-11в18", kp11v18()}, {"КП-11в19 case 1", kp11v19(1)},
		{"КП-11в19 case 2", kp11v19(2)}, {"КП-11в20", kp11v20()}, {"КП-11в21", kp11v21()},
		{"КП-11в22", kp11v22()}, {"КП-11в23 case 1", kp11v23(1)}, {"КП-11в23 case 2", kp11v23(2)},
		{"КП-11в24", kp11v24()}, {"КП-11в25 case 1", kp11v25(1)}, {"КП-11в25 case 2", kp11v25(2)},
		{"КП-11в26 case 1", kp11v26(1)}, {"КП-11в26 case 2", kp11v26(2)}, {"КП-11в27 case 1", kp11v27(1)},
		{"КП-11в27 case 2", kp11v27(2)}, {"КП-11в28", kp11v28()}, {"КП-11в29", kp11v29()},
		{"КП-11в10 in two parts", kp11v10TwoParts()}, {"tempo repeated", docTempoRepeated()},
		{"tempo in bars of different length", docTempoBars()},
		{"huge tempo position", docHugeTempoPosition(false)},
		{"huge tempo position and bar start", docHugeTempoPosition(true)},
	}
}
