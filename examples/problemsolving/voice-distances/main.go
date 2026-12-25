// Check the distances of four explicit voices under OMT SATB.
// The explicit SATB norm has a defined applicability scope; unknown is not a violation.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/voice-distances
// Output is one JSON object with scenario and result fields. Expected result strings:
// "DistanceOMTSATB: applicable=true; pair=2,3; M10 exceeds P8"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	sonority := voiceleading.MustNewSonority(chord.MustNew(n("C", 3), n("G", 3), n("C", 4), n("E", 5)), system.Traditional())
	assessment := sonority.MustCheckDistances(voiceleading.DistanceNorm{Rule: voiceleading.DistanceOMTSATB})
	var result []string
	for _, violation := range assessment.Violations {
		result = append(result, fmt.Sprintf("DistanceOMTSATB: applicable=%t; pair=%d,%d; %s exceeds %s", assessment.Applicable, violation.Pair.Lower, violation.Pair.Upper, violation.Pair.Interval, violation.Limit))
	}
	emit(result)
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"voice-distances", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
