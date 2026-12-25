// Locate an entry beyond the previous height of a neighboring voice.
// The search uses explicit LowToHigh order; overlap is distinct from simultaneous crossing.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/voice-overlaps
// Output is one JSON object with scenario and result fields. Expected result strings:
// "pair=0,1; transition=0->1/4; next lower A4 above previous upper G4"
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
	analysis := voiceleading.MustAnalyze([]*voice.Line{line("C4", "A4"), line("G4", "B4")}, voiceleading.Options{System: system.Traditional(), Order: voiceleading.LowToHigh})
	var result []string
	for _, overlap := range analysis.MustFindOverlaps() {
		if overlap.FirstAbovePreviousSecond {
			t := overlap.Transition
			lower, _ := t.To.First.Element.MustNote()
			upper, _ := t.From.Second.Element.MustNote()
			result = append(result, fmt.Sprintf("pair=%d,%d; transition=%s->%s; next lower %s above previous upper %s", t.From.Pair.First, t.From.Pair.Second, position(t.From.Start), position(t.To.Start), record(lower), record(upper)))
		}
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
	}{"voice-overlaps", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}

// position keeps exact fractions but omits the denominator for whole positions.
func position(p duration.Position) string { return strings.TrimSuffix(p.MustFraction().String(), "/1") }
