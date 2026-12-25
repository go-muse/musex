// Locate a crossing under an explicit nominal voice order.
// Lower and upper name the nominal parts, which may reverse their actual heights.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/voice-crossings
// Output is one JSON object with scenario and result fields. Expected result strings:
// "pair=0,1; span=[1/4,1/2); lower=D4; upper=C4"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/voice"
)

func main() {
	analysis := voiceleading.MustAnalyze([]*voice.Line{line("C4", "D4"), line("E4", "C4")}, voiceleading.Options{System: system.Traditional(), Order: voiceleading.LowToHigh})
	var result []string
	for _, crossing := range analysis.MustFindCrossings() {
		v := crossing.Verticals[0]
		lower, _ := v.First.Element.MustNote()
		upper, _ := v.Second.Element.MustNote()
		result = append(result, fmt.Sprintf("pair=%d,%d; span=[%s,%s); lower=%s; upper=%s", crossing.Pair.First, crossing.Pair.Second, position(crossing.Start), position(crossing.End), record(lower), record(upper)))
	}
	emit(result)
}

func record(n note.Note) string { return fmt.Sprintf("%s%d", name(n.Spelling()), n.MustASPN()) }

func line(names ...string) *voice.Line {
	quarter := voice.MustValueDuration(duration.MustNew(1, 4))
	elements := make([]voice.Element, 0, len(names))
	for _, value := range names {
		octave, err := strconv.Atoi(value[len(value)-1:])
		if err != nil {
			panic(err)
		}
		elements = append(elements, voice.MustNewSound(n(value[:len(value)-1], octave), quarter))
	}
	return voice.MustNew(elements...)
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func name(s spelling.Spelling) string {
	if s.Equal(spelling.FSharp()) {
		return "F#"
	}
	return s.String()
}

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"voice-crossings", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}

// position keeps exact fractions but omits the denominator for whole positions.
func position(p duration.Position) string { return strings.TrimSuffix(p.MustFraction().String(), "/1") }
