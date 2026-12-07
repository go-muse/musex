package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/require"
)

func pitch14Clef(attrs, sign, body string) string {
	return `<clef` + attrs + `><sign>` + sign + `</sign>` + body + `</clef>`
}
func pitch14Shift(typ, attrs, tail string) string {
	return direction(directionType(`<octave-shift type="`+typ+`"`+attrs+`/>`), tail)
}
func pitch14Technical(n xnote, body string) xnote {
	return n.withNotations(`<technical>` + body + `</technical>`)
}
func pitch14Instrument(id string) string {
	return `<score-instrument id="` + id + `"><instrument-name>Same</instrument-name><instrument-abbreviation>S</instrument-abbreviation><instrument-sound>strings.guitar</instrument-sound><solo/><ensemble/><virtual-instrument><virtual-library>library</virtual-library><virtual-name>patch</virtual-name></virtual-instrument></score-instrument>`
}
func pitch14NoteRef(n xnote, refs string) string {
	// instrument belongs after duration, before voice, in MusicXML's note model.
	text := n.String()
	for i := 0; i+7 <= len(text); i++ {
		if text[i:i+7] == "<voice>" {
			return text[:i] + refs + text[i:]
		}
	}
	return text
}
func pitch14Frame(first string) string {
	return `<harmony><kind>other</kind><frame><frame-strings>6</frame-strings><frame-frets>4</frame-frets>` + first + `<frame-note><string>5</string><fret>2</fret><fingering substitution="no" alternate="yes">2</fingering><barre type="start"/></frame-note><frame-note><string>1</string><fret>0</fret><fingering>thumb</fingering><barre type="stop"/></frame-note></frame></harmony>`
}
func pitch14Rich() xdoc {
	a := pitch14Technical(pitched("C", 5, "1", "quarter").withAttrs(` id="a"`).withStaff("1").withAccidental(`<accidental cautionary="no" editorial="yes" parentheses="yes" bracket="no" smufl="accidentalSharp">quarter-flat</accidental>`), `<string>1</string><fret>0</fret><fingering>1-2</fingering><fingering substitution="yes" alternate="no">thumb</fingering><harmonic print-object="no"><natural/><sounding-pitch/></harmonic>`)
	f := onePart(meas("1", attributes(divisions("1"), timeSig("4", "4"), `<staves>2</staves>`, `<key><cancel>-2</cancel><fifths>0</fifths><mode>none</mode><key-octave number="1" cancel="yes">3</key-octave></key>`, pitch14Clef("", "G", `<line>2</line><clef-octave-change>-1</clef-octave-change>`), pitch14Clef(` number="2" additional="yes"`, "F", `<line>4</line>`), `<transpose><diatonic>-1</diatonic><chromatic>-2</chromatic><double/></transpose>`, `<for-part id="extracted" number="9"><part-clef><sign>F</sign><line>4</line></part-clef><part-transpose><diatonic>1</diatonic><chromatic>2</chromatic><double above="yes"/></part-transpose></for-part>`, `<staff-details><staff-type>alternate</staff-type><staff-lines>6</staff-lines><staff-tuning line="1"><tuning-step>E</tuning-step><tuning-octave>4</tuning-octave></staff-tuning><staff-tuning line="6"><tuning-step>E</tuning-step><tuning-alter>0</tuning-alter><tuning-octave>2</tuning-octave></staff-tuning><capo>2</capo></staff-details>`),
		pitch14Shift("down", "", `<staff>1</staff>`), pitch14NoteRef(a, `<instrument id="I1"/><instrument id="I2"/>`),
		`<sound time-only="1,3"><instrument-change id="I2"><instrument-sound>strings.violin</instrument-sound><solo/><virtual-instrument/></instrument-change><midi-device port="0">device</midi-device><midi-instrument id="I2"><midi-channel>2</midi-channel><midi-name>Patch</midi-name><midi-bank>16384</midi-bank><midi-program>128</midi-program><midi-unpitched>128</midi-unpitched><volume>25.5</volume><pan>-45.25</pan><elevation>30.5</elevation></midi-instrument><offset>0</offset></sound>`,
		pitch14Shift("continue", ` number="1" size="15"`, `<staff>1</staff>`),
		direction(directionType(`<scordatura><accord string="1"><tuning-step>D</tuning-step><tuning-alter>0</tuning-alter><tuning-octave>4</tuning-octave></accord><accord><tuning-step>A</tuning-step><tuning-octave>3</tuning-octave></accord></scordatura>`), `<staff>1</staff>`),
		pitch14Frame(""), pitched("C", 4, "1", "quarter").withAttrs(` id="b"`).withStaff("1"), pitch14Shift("stop", ` number="1" size="8"`, `<staff>1</staff>`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), pitch14Instrument("I2"), `<midi-device>initial</midi-device><midi-instrument id="I1"><midi-channel>1</midi-channel><midi-program>1</midi-program></midi-instrument>`)}
	return f
}

// Validate every reusable rich fixture through the public dependency parser,
// independently of the adapter and of its as-yet unavailable profile API.
func TestPitch14FixtureDocumentsDecode(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := pitch14Rich()
			text := f.partwise()
			if tw {
				text = f.timewise()
			}
			doc := decodeText(t, text)
			require.NotNil(t, doc)
			shifts, scordaturas := pitch14DecodedDirectionCounts(t, doc)
			require.Equal(t, 3, shifts, "fixture must retain the intended octave-shift payload")
			require.Equal(t, 1, scordaturas, "fixture must retain the intended scordatura payload")
			_, err := musicxml.Import(doc)
			require.NoError(t, err)
		})
	}
}

func pitch14SourceOnlyFixture() xdoc {
	f := pitch14Rich()
	f.scoreParts = append(f.scoreParts, scorePart("silent", "Silent", pitch14Instrument("silent-I"), `<midi-instrument id="silent-I"><midi-program>7</midi-program></midi-instrument>`))
	return f
}

func pitch14GraceOnlyFixture() xdoc {
	f := pitch14Rich()
	f.parts = append(f.parts, xpart{id: "grace-only", measures: []xmeasure{meas("1", attributes(`<time><beats>4</beats><beat-type>4</beat-type></time>`, `<key><fifths>0</fifths></key>`, pitch14Clef("", "G", ""), `<for-part id="unlocated-part" number="9"><part-transpose><chromatic>0</chromatic></part-transpose></for-part>`), pitch14Technical(pitched("C", 4, "", "eighth").asGrace(`<grace/>`).withStaff("0").withAttrs(` id="only"`), `<string>1</string><fret>0</fret><harmonic/>`))}})
	f.scoreParts = append(f.scoreParts, scorePart("grace-only", "Grace only"))
	return f
}

func TestPitch14FixtureSourceOnlyPart(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := pitch14SourceOnlyFixture()
			text := f.partwise()
			if tw {
				text = f.timewise()
			}
			r, e := musicxml.Import(decodeText(t, text))
			require.NoError(t, e)
			require.Len(t, r.Parts, 1)
			rows, e := r.Notation.PartProjections()
			require.NoError(t, e)
			require.Len(t, rows, 1)
			f = pitch14GraceOnlyFixture()
			text = f.partwise()
			if tw {
				text = f.timewise()
			}
			_, e = musicxml.Import(decodeText(t, text))
			require.NoError(t, e)
		})
	}
}

func pitch14DecodedDirectionCounts(t *testing.T, doc mx.Document) (int, int) {
	t.Helper()
	shifts, scordaturas := 0, 0
	add := func(d *mx.Direction) {
		if d == nil {
			return
		}
		for _, dt := range d.DirectionType {
			if dt.OctaveShift != nil {
				shifts++
			}
			if dt.Scordatura != nil {
				scordaturas++
			}
		}
	}
	if pw, ok := mx.AsScorePartwise(doc); ok {
		for _, p := range pw.Part {
			for _, m := range p.Measure {
				for _, item := range m.Content {
					add(item.Direction)
				}
			}
		}
	} else {
		tw, ok := mx.AsScoreTimewise(doc)
		require.True(t, ok)
		for _, m := range tw.Measure {
			for _, p := range m.Part {
				for _, item := range p.Content {
					add(item.Direction)
				}
			}
		}
	}
	return shifts, scordaturas
}
