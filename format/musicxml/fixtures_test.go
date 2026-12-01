package musicxml_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/require"
)

// This file builds the MusicXML texts of the tests. It depends only on the
// standard library, go-muse/musicxml and Testify, so the documents can be
// checked against the library alone.

// xnote is a note element of MusicXML. Its fields hold the parts of the
// element; String writes them in the order of the schema.
type xnote struct {
	attrs      string // attributes of the note element, each with a leading space
	grace      string // the grace element, or ""
	cue        bool
	chord      bool
	step       string // "" unless the note has a pitch
	alter      string // "" for no alter
	octave     string
	rest       string // the rest element of a rest
	unpitched  bool
	duration   string // "" for no duration
	ties       []string
	tieAttrs   []string // attributes of each tie, each with a leading space
	voice      string   // "" for no voice
	typ        string   // "" for no type
	typAttrs   string
	dots       int
	accidental string // the whole accidental element
	timeMod    string // the whole time-modification element
	stem       string
	notehead   string
	staff      string
	beam       string
	notations  string // the content of one notations element
	lyric      string // the whole lyric element
}

// pitched is a note with a pitch, a duration, a type and voice "1".
func pitched(step string, octave int, dur, typ string) xnote {
	return xnote{step: step, octave: fmt.Sprint(octave), duration: dur, typ: typ, voice: "1"}
}

// rest is a rest with a duration and voice "1"; typ "" omits the type.
func rest(dur, typ string) xnote {
	return xnote{rest: "<rest/>", duration: dur, typ: typ, voice: "1"}
}

// measureRest is a rest with measure="yes", a duration, no type and voice "1".
func measureRest(dur string) xnote {
	return xnote{rest: `<rest measure="yes"/>`, duration: dur, voice: "1"}
}

// unpitchedNote is a note without pitch with a duration, a type and voice "1".
func unpitchedNote(dur, typ string) xnote {
	return xnote{unpitched: true, duration: dur, typ: typ, voice: "1"}
}

func (n xnote) withVoice(v string) xnote { n.voice = v; return n }
func (n xnote) withoutVoice() xnote      { n.voice = ""; return n }
func (n xnote) withChord() xnote         { n.chord = true; return n }
func (n xnote) withAlter(a string) xnote { n.alter = a; return n }
func (n xnote) withAttrs(a string) xnote { n.attrs += a; return n }
func (n xnote) withDots(d int) xnote     { n.dots = d; return n }
func (n xnote) withStaff(s string) xnote { n.staff = s; return n }
func (n xnote) withoutType() xnote       { n.typ = ""; return n }
func (n xnote) withoutDuration() xnote   { n.duration = ""; return n }
func (n xnote) withTypeAttrs(a string) xnote {
	n.typAttrs = a
	return n
}

func (n xnote) withTie(typ string) xnote { return n.withTieAttrs(typ, "") }

// withTieAttrs adds a tie of a type with attributes.
func (n xnote) withTieAttrs(typ, attrs string) xnote {
	n.ties = append(append([]string(nil), n.ties...), typ)
	n.tieAttrs = append(append([]string(nil), n.tieAttrs...), attrs)
	return n
}

// withTuplet adds a time-modification with actual and normal notes and the
// optional extra elements (normal-type, normal-dot).
func (n xnote) withTuplet(actual, normal int, extra string) xnote {
	n.timeMod = fmt.Sprintf("<time-modification><actual-notes>%d</actual-notes>"+
		"<normal-notes>%d</normal-notes>%s</time-modification>", actual, normal, extra)
	return n
}

func (n xnote) withAccidental(element string) xnote { n.accidental = element; return n }
func (n xnote) withNotations(content string) xnote  { n.notations = content; return n }
func (n xnote) withLyric(text string) xnote {
	n.lyric = "<lyric><syllabic>single</syllabic><text>" + text + "</text></lyric>"
	return n
}
func (n xnote) withStem(s string) xnote     { n.stem = "<stem>" + s + "</stem>"; return n }
func (n xnote) withBeam(s string) xnote     { n.beam = `<beam number="1">` + s + "</beam>"; return n }
func (n xnote) withNotehead(s string) xnote { n.notehead = "<notehead>" + s + "</notehead>"; return n }

// asGrace turns the note into a grace note: a grace element, no duration.
func (n xnote) asGrace(grace string) xnote {
	n.grace = grace
	n.duration = ""
	return n
}

// asCue turns the note into a cue note.
func (n xnote) asCue() xnote { n.cue = true; return n }

func (n xnote) String() string {
	var b strings.Builder
	b.WriteString("<note" + n.attrs + ">")
	b.WriteString(n.grace)
	if n.cue {
		b.WriteString("<cue/>")
	}
	if n.chord {
		b.WriteString("<chord/>")
	}
	switch {
	case n.rest != "":
		b.WriteString(n.rest)
	case n.unpitched:
		b.WriteString("<unpitched><display-step>E</display-step><display-octave>4</display-octave></unpitched>")
	default:
		b.WriteString("<pitch><step>" + n.step + "</step>")
		if n.alter != "" {
			b.WriteString("<alter>" + n.alter + "</alter>")
		}
		b.WriteString("<octave>" + n.octave + "</octave></pitch>")
	}
	if n.duration != "" {
		b.WriteString("<duration>" + n.duration + "</duration>")
	}
	for i, typ := range n.ties {
		attrs := ""
		if i < len(n.tieAttrs) {
			attrs = n.tieAttrs[i]
		}
		b.WriteString(`<tie type="` + typ + `"` + attrs + `/>`)
	}
	if n.voice != "" {
		b.WriteString("<voice>" + n.voice + "</voice>")
	}
	if n.typ != "" {
		b.WriteString("<type" + n.typAttrs + ">" + n.typ + "</type>")
	}
	for range n.dots {
		b.WriteString("<dot/>")
	}
	b.WriteString(n.accidental)
	b.WriteString(n.timeMod)
	b.WriteString(n.stem)
	b.WriteString(n.notehead)
	if n.staff != "" {
		b.WriteString("<staff>" + n.staff + "</staff>")
	}
	b.WriteString(n.beam)
	if n.notations != "" {
		b.WriteString("<notations>" + n.notations + "</notations>")
	}
	b.WriteString(n.lyric)
	b.WriteString("</note>")
	return b.String()
}

// attributes is an attributes element with the given children.
func attributes(children ...string) string {
	return "<attributes>" + strings.Join(children, "") + "</attributes>"
}

func divisions(v string) string { return "<divisions>" + v + "</divisions>" }

// timeSig is a time element with one pair of beats and beat-type.
func timeSig(beats, beatType string) string {
	return "<time><beats>" + beats + "</beats><beat-type>" + beatType + "</beat-type></time>"
}

func backup(dur string) string { return "<backup><duration>" + dur + "</duration></backup>" }

// forward is a forward element; voice "" omits the voice.
func forward(dur, voice string) string {
	s := "<forward><duration>" + dur + "</duration>"
	if voice != "" {
		s += "<voice>" + voice + "</voice>"
	}
	return s + "</forward>"
}

// direction is a direction element with the given children.
func direction(children ...string) string {
	return "<direction>" + strings.Join(children, "") + "</direction>"
}

func directionType(child string) string { return "<direction-type>" + child + "</direction-type>" }

// xmeasure is one measure of a part: its attributes and its music data.
type xmeasure struct {
	attrs   string // attributes of the measure element, each with a leading space
	content []string
	// absentInTimewise leaves the part out of this measure of
	// score-timewise; score-partwise has the measure with its content.
	absentInTimewise bool
}

// measureN is a measure with the number attribute and music data.
func measureN(number string, content ...string) xmeasure {
	return xmeasure{attrs: ` number="` + number + `"`, content: content}
}

func (m xmeasure) withAttrs(a string) xmeasure {
	m.attrs += a
	return m
}

// implicit marks the measure implicit="yes".
func (m xmeasure) implicit() xmeasure { return m.withAttrs(` implicit="yes"`) }

// absent leaves the part out of this measure in score-timewise.
func (m xmeasure) absent() xmeasure {
	m.absentInTimewise = true
	return m
}

// stringify turns notes and other values into the strings of content.
func stringify(items ...any) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, fmt.Sprint(item))
	}
	return out
}

// bar1 is measure "1" of the control examples: divisions 1, 4/4, then the
// music data.
func bar1(items ...any) xmeasure {
	return measureN("1", append([]string{attributes(divisions("1"), timeSig("4", "4"))}, stringify(items...)...)...)
}

// meas is a measure with the number and the music data of items.
func meas(number string, items ...any) xmeasure {
	return measureN(number, stringify(items...)...)
}

// xpart is a part of a document.
type xpart struct {
	id       string
	measures []xmeasure
}

// xdoc is a document that can be written as score-partwise and as
// score-timewise with the same content.
type xdoc struct {
	header string // elements of the header before the part-list
	// scoreParts are the score-part elements; nil means one score-part named
	// "Part" for every part.
	scoreParts []string
	// partList replaces the whole content of the part-list when not empty.
	partList string
	parts    []xpart
}

// scorePart is a score-part with an id and a part name.
func scorePart(id, name string, children ...string) string {
	return `<score-part id="` + id + `"><part-name>` + name + `</part-name>` +
		strings.Join(children, "") + `</score-part>`
}

// onePart is a document of one part P1 with the measures.
func onePart(measures ...xmeasure) xdoc {
	return xdoc{parts: []xpart{{id: "P1", measures: measures}}}
}

func (d xdoc) partListText() string {
	if d.partList != "" {
		return "<part-list>" + d.partList + "</part-list>"
	}
	if d.scoreParts != nil {
		return "<part-list>" + strings.Join(d.scoreParts, "") + "</part-list>"
	}
	var b strings.Builder
	b.WriteString("<part-list>")
	for _, p := range d.parts {
		b.WriteString(scorePart(p.id, "Part"))
	}
	b.WriteString("</part-list>")
	return b.String()
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// partwise is the score-partwise text of the document.
func (d xdoc) partwise() string {
	var b strings.Builder
	b.WriteString(xmlDeclaration + `<score-partwise version="4.0">`)
	b.WriteString(d.header)
	b.WriteString(d.partListText())
	for _, p := range d.parts {
		b.WriteString(`<part id="` + p.id + `">`)
		for _, m := range p.measures {
			b.WriteString("<measure" + m.attrs + ">" + strings.Join(m.content, "") + "</measure>")
		}
		b.WriteString("</part>")
	}
	b.WriteString("</score-partwise>")
	return b.String()
}

// timewise is the score-timewise text of the same document: measure i
// holds the i-th measure of every part that has one, and takes its
// attributes from the first such part.
func (d xdoc) timewise() string {
	count := 0
	for _, p := range d.parts {
		count = max(count, len(p.measures))
	}
	var b strings.Builder
	b.WriteString(xmlDeclaration + `<score-timewise version="4.0">`)
	b.WriteString(d.header)
	b.WriteString(d.partListText())
	for i := range count {
		attrs := ""
		for _, p := range d.parts {
			if i < len(p.measures) {
				attrs = p.measures[i].attrs
				break
			}
		}
		b.WriteString("<measure" + attrs + ">")
		for _, p := range d.parts {
			if i < len(p.measures) && !p.measures[i].absentInTimewise {
				b.WriteString(`<part id="` + p.id + `">` + strings.Join(p.measures[i].content, "") + "</part>")
			}
		}
		b.WriteString("</measure>")
	}
	b.WriteString("</score-timewise>")
	return b.String()
}

// decodeText parses a MusicXML text with go-muse/musicxml.
func decodeText(t *testing.T, text string) gomusicxml.Document {
	t.Helper()
	doc, err := gomusicxml.Decode(strings.NewReader(text))
	require.NoError(t, err, "the test document must parse:\n%s", text)
	return doc
}

// mxlBytes encodes a document as MXL with go-muse/musicxml.
func mxlBytes(t *testing.T, doc gomusicxml.Document) []byte {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, gomusicxml.EncodeMXL(&out, doc))
	return out.Bytes()
}
