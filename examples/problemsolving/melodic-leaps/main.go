// Measure each consecutive melodic movement and identify leaps.
// LeapFromThird is selected explicitly; signed chromatic distances are not frequencies.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/melodic-leaps
// Output is one JSON object with scenario and result fields. Expected result strings:
// "0: M3; chromatic=4; leap=true"
// "1: m3; chromatic=3; leap=true"
// "2: P4; chromatic=5; leap=true"
// "3: -m2; chromatic=-1; leap=false"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strconv"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/voice"
)

func main() {
	melody := voiceleading.MustNewMelody(line("C4", "E4", "G4", "C5", "B4"), system.Traditional())
	var result []string
	for i, move := range melody.MustMoves() {
		result = append(result, fmt.Sprintf("%d: %s; chromatic=%v; leap=%t", i, move.Interval, move.Chromatic, move.IsLeap(voiceleading.LeapFromThird)))
	}
	emit(result)
}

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

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"melodic-leaps", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
