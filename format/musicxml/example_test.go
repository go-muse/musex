package musicxml_test

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/meter"

	gomusicxml "github.com/go-muse/musicxml"
)

// In this version every import refuses with ErrNotImplemented and does not
// use its arguments.
func ExampleImport() {
	doc := gomusicxml.NewScorePartwise(gomusicxml.PartDefinition{ID: "P1", Name: "Violin"})

	res, err := musicxml.Import(doc, musicxml.WithFallbackMeter(meter.FourFour()))
	fmt.Println(res == nil)
	fmt.Println(errors.Is(err, musicxml.ErrNotImplemented))
	fmt.Println(errors.Is(err, musicxml.ErrNoDocument))

	refusal, ok := errors.AsType[*musicxml.Error](err)
	fmt.Println(ok, refusal.Place.IsSet(), refusal.Setting, refusal.Cause)
	fmt.Println(err)
	// Output:
	// true
	// true
	// false
	// true false Setting(none) <nil>
	// format/musicxml: import is not implemented
}

// A refusal built by a program, as the import will return it for an
// unreadable file: both the kind and the original error are found.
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
