// Check a constructed melody against the OMT leap-recovery rule.
// This checks only the chosen educational norm and does not judge artistic quality.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/leap-recovery
// Output is one JSON object with scenario and result fields. Expected result strings:
// "omt-leap-recovery: move=0; reason=no-step-back"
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
	melody := voiceleading.MustNewMelody(line("C4", "A4", "B4"), system.Traditional())
	assessment := melody.MustCheck(voiceleading.OMTLeapRecovery)
	var result []string
	for _, violation := range assessment.Violations {
		for _, reason := range violation.Reasons {
			result = append(result, fmt.Sprintf("%s: move=%d; reason=%s", assessment.Rule, violation.Index, reason))
		}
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
	}{"leap-recovery", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
