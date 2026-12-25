// Find the Series II root of a fully specified dyad.
// Hindemith classification applies in the explicitly chosen twelve-class system.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/hindemith-root
// Output is one JSON object with scenario and result fields. Expected result strings:
// "perfect fifth: series=3; root=C4"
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
	answer := hindemith.MustAnalyzeDyad(system.Traditional(), n("C", 4), n("G", 4))
	if !answer.HasRoot() {
		panic("the dyad has no root")
	}
	emit([]string{fmt.Sprintf("%s: series=%d; root=%s", answer.Name(), answer.Series(), record(answer.Root()))})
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
	}{"hindemith-root", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
