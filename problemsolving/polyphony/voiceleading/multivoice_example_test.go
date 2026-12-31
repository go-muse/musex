package voiceleading_test

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/system"
)

func ExampleFillVoices() {
	req := vl.FillVoicesRequest{
		Voices: []vl.VoiceDomain{
			{Fixed: true, Note: exampleNote("C", 3)},
			{Candidates: []note.Note{exampleNote("E", 3), exampleNote("E", 4), exampleNote("G", 3)}},
			{Candidates: []note.Note{exampleNote("E", 4), exampleNote("G", 4)}},
			{Fixed: true, Note: exampleNote("C", 5)},
		},
		Expected: chord.MustNew(exampleName("C"), exampleName("E"), exampleName("G")),
		System:   system.Traditional(), Distances: vl.DistanceNorm{Rule: vl.DistanceMT21SATB},
	}
	results, err := vl.FillVoices(req)
	if err != nil {
		panic(err)
	}
	for _, r := range results {
		fmt.Println(exampleNotes(r.Sonority.MustNotes()), r.Choices)
	}
	// An empty domain gives no solutions, but does not hide an invalid note.
	req.Voices[1].Candidates = nil
	req.Voices[2].Candidates = []note.Note{{}}
	_, err = vl.FillVoices(req)
	ce, ok := errors.AsType[*vl.ChordError](err)
	if !ok {
		panic("expected a ChordError")
	}
	fmt.Println(errors.Is(err, vl.ErrUnset), ok, ce.Chord, ce.Note)
	// Output:
	// C3 E4 G4 C5 [{1 1} {2 1}]
	// C3 G3 E4 C5 [{1 2} {2 0}]
	// true true 4 0
}

func ExampleMustFillVoices() {
	results := vl.MustFillVoices(vl.FillVoicesRequest{
		Voices:   []vl.VoiceDomain{{Candidates: []note.Note{exampleNote("C", 4), exampleNote("E", 4)}}, {Candidates: []note.Note{exampleNote("E", 4), exampleNote("C", 4)}}},
		Expected: chord.MustNew(exampleName("C"), exampleName("E")), System: system.Traditional(),
	})
	for _, r := range results {
		fmt.Println(exampleNotes(r.Sonority.MustNotes()))
	}
	// Output:
	// C4 E4
}
