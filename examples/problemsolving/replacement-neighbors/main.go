// Measure both neighboring movements around one trial replacement.
// The trial retains the original phrase and its explicit system.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/replacement-neighbors
// Output is one JSON object with scenario and result fields. Expected result strings:
// "2->3: m2/1 -> M2/2"
// "3->4: M2/2 -> m2/1"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/search"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	change := phrase().MustReplaceAt(3, n("F+1", 4))
	var result []string
	for _, edge := range change.Neighbors {
		for _, err := range []error{edge.Before.NamedError, edge.Before.ChromaticError, edge.After.NamedError, edge.After.ChromaticError} {
			if err != nil {
				panic(err)
			}
		}
		result = append(result, fmt.Sprintf("%d->%d: %s/%v -> %s/%v", edge.From, edge.To, edge.Before.Named, edge.Before.Chromatic.Steps(), edge.After.Named, edge.After.Chromatic.Steps()))
	}
	emit(result)
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func phrase() scalechoice.Analysis {
	var notes []note.Note
	for _, s := range []string{"C", "D", "E", "F", "G", "A", "B", "F"} {
		notes = append(notes, n(s, 4))
	}
	return scalechoice.MustAnalyzePhrase(notes, scalechoice.Classical(), scalechoice.Options{Condition: search.FullMatch, Comparison: scalechoice.BySpelling, Center: spelling.C(), System: system.Traditional()})
}

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"replacement-neighbors", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
