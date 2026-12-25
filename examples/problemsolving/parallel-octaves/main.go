// Locate strict perfect parallels in two fully constructed lines.
// Only the explicitly selected perfect family is searched; compound intervals and unisons are excluded.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/parallel-octaves
// Output is one JSON object with scenario and result fields. Expected result strings:
// "pair=0,1; transition=0->1/4; P8->P8"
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
	lower := line("C4", "D4")
	upper := line("C5", "D5")
	analysis := voiceleading.MustAnalyze([]*voice.Line{lower, upper}, voiceleading.Options{System: system.Traditional(), Order: voiceleading.LowToHigh})
	transitions := analysis.MustFindParallels(voiceleading.ParallelOptions{Perfect: voiceleading.PerfectOctaves})
	var result []string
	for _, t := range transitions {
		result = append(result, fmt.Sprintf("pair=%d,%d; transition=%s->%s; %s->%s", t.From.Pair.First, t.From.Pair.Second, position(t.From.Start), position(t.To.Start), t.From.Specific, t.To.Specific))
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
	}{"parallel-octaves", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}

// position keeps exact fractions but omits the denominator for whole positions.
func position(p duration.Position) string { return strings.TrimSuffix(p.MustFraction().String(), "/1") }
