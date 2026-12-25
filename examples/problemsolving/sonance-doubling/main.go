// Compare note-pair scoring and set scoring before and after doubling.
// Compare each method with itself; the two explicitly chosen profiles are not numerically interchangeable.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/sonance-doubling
// Output is one JSON object with scenario and result fields. Expected result strings:
// "note-pairs: original=2; doubled=3"
// "pitch-class-set: original=1; doubled=1"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pcset"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	sys := system.Traditional()
	profile := pairProfile()
	original := []note.Note{n("C", 4), n("G", 4)}
	doubled := append(slices.Clone(original), n("C", 5))
	before := sonance.MustScoreNotes(sys, original, profile)
	after := sonance.MustScoreNotes(sys, doubled, profile)
	weights := make([]float64, 7)
	weights[5] = 1
	setProfile := sonance.MustNewProfile(weights)
	asSet := func(notes []note.Note) pcset.Set {
		var classes []int
		for _, value := range notes {
			classes = append(classes, sys.MustClass(value.Spelling()).Number())
		}
		return pcset.MustNew(12, classes...)
	}
	setBefore := sonance.MustScoreSet(asSet(original), setProfile)
	setAfter := sonance.MustScoreSet(asSet(doubled), setProfile)
	emit([]string{fmt.Sprintf("note-pairs: original=%g; doubled=%g", before.Value(), after.Value()), fmt.Sprintf("pitch-class-set: original=%g; doubled=%g", setBefore.Value(), setAfter.Value())})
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
	}{"sonance-doubling", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
