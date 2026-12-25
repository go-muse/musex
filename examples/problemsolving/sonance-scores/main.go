// Compare two sonorities under the same explicit pair weights.
// These user weights are an exercise, not a claim about perceived pleasantness.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/sonance-scores
// Output is one JSON object with scenario and result fields. Expected result strings:
// "fourth=1; fifth=2"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	sys := system.Traditional()
	profile := pairProfile()
	fourth := sonance.MustScoreNotes(sys, []note.Note{n("C", 4), n("F", 4)}, profile)
	fifth := sonance.MustScoreNotes(sys, []note.Note{n("C", 4), n("G", 4)}, profile)
	emit([]string{fmt.Sprintf("fourth=%g; fifth=%g", fourth.Value(), fifth.Value())})
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func pairProfile() sonance.PairProfile {
	weights := make([]float64, 12)
	weights[5], weights[7] = 1, 2
	return sonance.MustNewPairProfile(weights)
}

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"sonance-scores", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
