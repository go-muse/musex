// Extract the counted interval contributions explaining a score difference.
// Both scores use exactly the same profile and pair-counting method.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/sonance-contributions
// Output is one JSON object with scenario and result fields. Expected result strings:
// "fourth: interval=5; count=1; weight=1; value=1"
// "fifth: interval=7; count=1; weight=2; value=2"
// "difference=1"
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
	var result []string
	for _, item := range []struct {
		label string
		score sonance.Score
	}{{"fourth", fourth}, {"fifth", fifth}} {
		for _, contribution := range item.score.Contributions() {
			if contribution.Count() != 0 {
				result = append(result, fmt.Sprintf("%s: interval=%d; count=%d; weight=%g; value=%g", item.label, contribution.Interval(), contribution.Count(), contribution.Weight(), contribution.Value()))
			}
		}
	}
	result = append(result, fmt.Sprintf("difference=%g", fifth.Value()-fourth.Value()))
	emit(result)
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
	}{"sonance-contributions", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
