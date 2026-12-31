// Enumerate six isolated educational sonorities in the traditional system.
// Samples have no octave, correction or source. Ranges are inclusive:
// C E: [C4,E4]/[E4,C5], with no fixed voices, lower C4, upper C5,
// then both C4/E4 fixed. Distances are disabled for these four requests.
// C E G: [C3,C3]/[E3,E4]/[E4,G4]/[C5,C5], outer C3/C5 fixed,
// first with MT21 SATB distances, then with distances disabled.
// Run: GOWORK=off go run -mod=readonly ./examples/problemsolving/fill-voices-in-ranges
// Expected JSON (one object):
// {"scenario":"fill-voices-in-ranges","result":[
// "none fixed: C4 E4; E4 C5",
// "lower fixed: C4 E4",
// "upper fixed: E4 C5",
// "all fixed: C4 E4",
// "SATB distances: C3 E4 G4 C5; C3 G3 E4 C5",
// "distances off: C3 E3 G4 C5; C3 E4 G4 C5; C3 G3 E4 C5"]}
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	c3, e3 := n("C", 3), n("E", 3)
	c4, e4, g4, c5 := n("C", 4), n("E", 4), n("G", 4), n("C", 5)
	ce := chord.MustNew(sample("C"), sample("E"))
	ceg := chord.MustNew(sample("C"), sample("E"), sample("G"))
	pair := func() []voiceleading.VoiceRange {
		return []voiceleading.VoiceRange{{Range: r(c4, e4)}, {Range: r(e4, c5)}}
	}
	lower, upper, all := pair(), pair(), pair()
	lower[0].Fixed, lower[0].Note = true, c4
	upper[1].Fixed, upper[1].Note = true, c5
	all[0].Fixed, all[0].Note = true, c4
	all[1].Fixed, all[1].Note = true, e4
	four := []voiceleading.VoiceRange{
		{Range: r(c3, c3), Fixed: true, Note: c3}, {Range: r(e3, e4)},
		{Range: r(e4, g4)}, {Range: r(c5, c5), Fixed: true, Note: c5},
	}
	scenarios := []struct {
		name     string
		voices   []voiceleading.VoiceRange
		material chord.Chord
		norm     voiceleading.DistanceNorm
	}{
		{"none fixed", pair(), ce, voiceleading.DistanceNorm{}},
		{"lower fixed", lower, ce, voiceleading.DistanceNorm{}},
		{"upper fixed", upper, ce, voiceleading.DistanceNorm{}},
		{"all fixed", all, ce, voiceleading.DistanceNorm{}},
		{"SATB distances", four, ceg, voiceleading.DistanceNorm{Rule: voiceleading.DistanceMT21SATB}},
		{"distances off", four, ceg, voiceleading.DistanceNorm{}},
	}
	result := make([]string, 0, len(scenarios))
	for _, scenario := range scenarios {
		solutions, err := voiceleading.FillVoicesInRanges(voiceleading.FillVoicesInRangesRequest{
			Voices: scenario.voices, Chord: scenario.material, System: system.Traditional(), Distances: scenario.norm,
		})
		if err != nil {
			panic(err)
		}
		result = append(result, scenario.name+": "+formatSolutions(solutions))
	}
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"fill-voices-in-ranges", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}

func sample(name string) note.Note {
	return note.MustFromSpelling(spelling.MustParse(name), cents.Zero(), nil)
}
func r(low, high note.Note) instrument.Range {
	return instrument.MustNewRange(low.MustPitch(), high.MustPitch())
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
