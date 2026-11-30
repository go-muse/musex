package musicxml_test

import (
	"errors"
	"fmt"
	"strings"

	"github.com/go-muse/musex/format/musicxml"

	gomusicxml "github.com/go-muse/musicxml"
)

// exampleScore is a part of one measure in 2/4: a sound with a tempo and
// two quarters.
const exampleScore = `<?xml version="1.0" encoding="UTF-8"?>
<score-partwise version="4.0">
  <part-list><score-part id="P1"><part-name>Violin</part-name></score-part></part-list>
  <part id="P1"><measure number="1">
    <attributes><divisions>1</divisions><time><beats>2</beats><beat-type>4</beat-type></time></attributes>
    <sound tempo="96"/>
    <note><pitch><step>C</step><octave>4</octave></pitch><duration>1</duration><voice>1</voice><type>quarter</type></note>
    <note><pitch><step>E</step><octave>4</octave></pitch><duration>1</duration><voice>1</voice><type>quarter</type></note>
  </measure></part>
</score-partwise>`

// Import a document parsed by go-muse/musicxml and read the parts and the
// report. The tempo is not imported yet: it is in the report.
func ExampleImport() {
	doc, err := gomusicxml.Decode(strings.NewReader(exampleScore))
	if err != nil {
		fmt.Println(err)
		return
	}
	res, err := musicxml.Import(doc)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, p := range res.Parts {
		fmt.Println(p.File.ID, p.File.Name)
		voice := p.Track.MustVoices()[0]
		for _, e := range p.Track.MustEntries(voice, 1) {
			n := e.Event.MustContent().MustNote()
			fmt.Println(e.Time.Start, n.Letter(), n.MustWrittenASPN(), e.Event.MustDuration().MustWritten())
		}
	}
	for _, e := range res.Report.Entries() {
		fmt.Println(e.Kind, e.Element, e.Reason, e.Place.Bar, e.Place.Offset)
	}
	fmt.Println(res.TempoMap.IsSet(), res.Score == nil)
	// Output:
	// P1 Violin
	// 0/1 C 4 4
	// 1/4 E 4 4
	// loss measure/sound not-yet-imported 1 0/1
	// false true
}

// A refusal names its kind and place. The bar of the part is not known for
// a refusal found while reading the measures.
func ExampleImport_refusal() {
	text := strings.Replace(exampleScore,
		`<note><pitch><step>E</step>`,
		`<backup><duration>1</duration></backup><note><pitch><step>E</step>`, 1)
	doc, err := gomusicxml.Decode(strings.NewReader(text))
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = musicxml.Import(doc)
	refusal, ok := errors.AsType[*musicxml.Error](err)
	fmt.Println(ok, refusal.Kind == musicxml.ErrVoiceOverlap)
	fmt.Println(refusal.Place.PartID, refusal.Place.MeasureOrdinal, refusal.Place.Offset, refusal.Place.Voice, refusal.Place.Bar)

	_, err = musicxml.Import(nil)
	fmt.Println(err)
	// Output:
	// true true
	// P1 1 0/1 1 -1
	// format/musicxml: no document
}

// A refusal built by a program, as the import returns it for an unreadable
// file: both the kind and the original error are found.
func ExampleError() {
	var err error = &musicxml.Error{Kind: musicxml.ErrNotRead, Cause: errors.ErrUnsupported}
	fmt.Println(errors.Is(err, musicxml.ErrNotRead))
	fmt.Println(errors.Is(err, errors.ErrUnsupported))
	fmt.Println(errors.Is(err, musicxml.ErrNotImplemented))
	// Output:
	// true
	// true
	// false
}

// An empty report reads as no entries.
func ExampleReport() {
	var report *musicxml.Report
	fmt.Println(report.Len(), report.Entries() == nil)
	fmt.Println(report.Total(musicxml.Element{Parent: "note", Name: "lyric"}))
	fmt.Println(musicxml.Element{Parent: musicxml.ParentScore, Name: "work"})
	fmt.Println(musicxml.Component{Name: "segno", Attribute: true})
	// Output:
	// 0 true
	// 0
	// score/work
	// @segno
}
