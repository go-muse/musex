// Classify a fully voiced chord and show its root and bass.
// This is a chord-group classification under Hindemith, not an inferred tonal function.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/hindemith-group
// Output is one JSON object with scenario and result fields. Expected result strings:
// "group=I; subgroup=1; bass=C4; root=C4"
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
	answer := hindemith.MustAnalyzeChord(system.Traditional(), []note.Note{n("C", 4), n("E", 4), n("G", 4)})
	if !answer.HasRoot() {
		panic("the chord has no root")
	}
	emit([]string{fmt.Sprintf("group=%s; subgroup=%s; bass=%s; root=%s", answer.Group(), answer.Subgroup(), record(answer.Bass()), record(answer.Root()))})
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func record(n note.Note) string { return fmt.Sprintf("%s%d", name(n.Spelling()), n.MustASPN()) }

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
	}{"hindemith-group", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
