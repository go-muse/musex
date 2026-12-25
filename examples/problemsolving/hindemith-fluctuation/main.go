// Compare adjacent chord classifications in a constructed progression.
// Rise and fall describe this classification order, not a universal measure of heard tension.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/hindemith-fluctuation
// Output is one JSON object with scenario and result fields. Expected result strings:
// "0->1: rise; delta=+1"
// "1->2: fall; delta=-1"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/hindemith"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	chords := [][]note.Note{{n("C", 4), n("E", 4), n("G", 4)}, {n("E", 4), n("G", 4), n("C", 5)}, {n("C", 4), n("E", 4), n("G", 4)}}
	answer := hindemith.MustAnalyzeProgression(system.Traditional(), chords)
	var result []string
	for i, step := range answer.Steps() {
		result = append(result, fmt.Sprintf("%d->%d: %s; delta=%+d", i, i+1, step.Direction(), step.Delta()))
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
	}{"hindemith-fluctuation", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
