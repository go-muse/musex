// Complete five isolated educational sonorities in the traditional system.
// Every candidate is explicit; MT21 SATB limits tenor-alto and alto-soprano
// to P8, with no bass-tenor limit. The two-voice example disables distances.
// Inputs (bass to top):
//   - outer fixed: C3 / [E3,E4,G3] / [E4,G4] / C5; expected C E G.
//   - soprano fixed: [C3] / [E3,E4] / [G4] / C5; expected C E G.
//   - tenor+soprano fixed: [C3,G2] / E4 / [G4] / C5; expected C E G.
//   - none fixed: [C4,E4] / [E4,C4]; expected C E.
//   - all fixed: C3 E4 G4 C5; expected C E G.
//
// Run from the checkout root:
// GOWORK=off go run -mod=readonly ./examples/problemsolving/fill-voices
// Expected JSON (one object, without the indentation):
//
//	{
//	  "scenario":"fill-voices",
//	  "result":[
//	    "outer fixed: C3 E4 G4 C5; C3 G3 E4 C5",
//	    "soprano fixed: C3 E4 G4 C5",
//	    "tenor+soprano fixed: C3 E4 G4 C5; G2 E4 G4 C5",
//	    "none fixed: C4 E4",
//	    "all fixed: C3 E4 G4 C5"
//	  ]
//	}
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	c3, e3, g2, g3 := n("C", 3), n("E", 3), n("G", 2), n("G", 3)
	c4, e4, g4, c5 := n("C", 4), n("E", 4), n("G", 4), n("C", 5)
	expected := chord.MustNew(c4, e4, g4)
	satb := voiceleading.DistanceNorm{Rule: voiceleading.DistanceMT21SATB}
	scenarios := []struct {
		name     string
		voices   []voiceleading.VoiceDomain
		expected chord.Chord
		norm     voiceleading.DistanceNorm
	}{
		{"outer fixed", []voiceleading.VoiceDomain{
			{Fixed: true, Note: c3}, {Candidates: []note.Note{e3, e4, g3}},
			{Candidates: []note.Note{e4, g4}}, {Fixed: true, Note: c5},
		}, expected, satb},
		{"soprano fixed", []voiceleading.VoiceDomain{
			{Candidates: []note.Note{c3}}, {Candidates: []note.Note{e3, e4}},
			{Candidates: []note.Note{g4}}, {Fixed: true, Note: c5},
		}, expected, satb},
		{"tenor+soprano fixed", []voiceleading.VoiceDomain{
			{Candidates: []note.Note{c3, g2}}, {Fixed: true, Note: e4},
			{Candidates: []note.Note{g4}}, {Fixed: true, Note: c5},
		}, expected, satb},
		{"none fixed", []voiceleading.VoiceDomain{
			{Candidates: []note.Note{c4, e4}}, {Candidates: []note.Note{e4, c4}},
		}, chord.MustNew(c4, e4), voiceleading.DistanceNorm{}},
		{"all fixed", []voiceleading.VoiceDomain{
			{Fixed: true, Note: c3}, {Fixed: true, Note: e4},
			{Fixed: true, Note: g4}, {Fixed: true, Note: c5},
		}, expected, satb},
	}
	result := make([]string, 0, len(scenarios))
	for _, scenario := range scenarios {
		solutions, err := voiceleading.FillVoices(voiceleading.FillVoicesRequest{
			Voices: scenario.voices, Expected: scenario.expected,
			System: system.Traditional(), Distances: scenario.norm,
		})
		if err != nil {
			panic(err)
		}
		result = append(result, scenario.name+": "+formatSolutions(solutions))
	}
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"fill-voices", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func formatSolutions(solutions []voiceleading.SonorityCompletion) string {
	if len(solutions) == 0 {
		return "(none)"
	}
	rows := make([]string, len(solutions))
	for i, solution := range solutions {
		notes, err := solution.Sonority.Notes()
		if err != nil {
			panic(err)
		}
		names := make([]string, len(notes))
		for j, n := range notes {
			names[j] = fmt.Sprintf("%s%d", n.Spelling(), n.MustASPN())
		}
		rows[i] = strings.Join(names, " ")
	}
	return strings.Join(rows, "; ")
}
