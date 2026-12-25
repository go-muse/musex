// Find compatible readings in an explicit classical catalog.
// The center C is chosen input; compatibility does not infer a heard tonic.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/compatible-modes
// Output is one JSON object with scenario and result fields. Expected result strings:
// "C ionian"
// "C lydian"
// "C mixolydian"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/search"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/template"
)

func main() {
	a := setAnalysis()
	emit(analysisNames(a))
}

func analysisNames(a scalechoice.Analysis) []string {
	var readings []scalechoice.Reading
	for _, group := range a.Groups() {
		readings = append(readings, group.Readings...)
	}
	return readingNames(readings)
}

func setAnalysis() scalechoice.Analysis {
	return scalechoice.MustAnalyzeSet(unregistered("C", "D", "E", "G", "A"), scalechoice.Classical(), scalechoice.Options{Condition: search.Containment, Comparison: scalechoice.BySpelling, Center: spelling.C(), System: system.Traditional()})
}

func unregistered(names ...string) []note.Note {
	notes := make([]note.Note, len(names))
	for i, s := range names {
		notes[i] = note.MustFromSpelling(spelling.MustParse(s), cents.Zero(), nil)
	}
	return notes
}

func readingNames(readings []scalechoice.Reading) []string {
	// Match public entries rather than assuming canonical codes equal aliases.
	display := map[string]string{
		template.IonianEntry().Code():     "ionian",
		template.DorianEntry().Code():     "dorian",
		template.PhrygianEntry().Code():   "phrygian",
		template.LydianEntry().Code():     "lydian",
		template.MixolydianEntry().Code(): "mixolydian",
		template.AeolianEntry().Code():    "aeolian",
		template.LocrianEntry().Code():    "locrian",
	}
	result := make([]string, 0, len(readings))
	for _, r := range readings {
		label, ok := display[r.Entry().Code()]
		if !ok {
			panic("unexpected catalog entry")
		}
		result = append(result, fmt.Sprintf("%s %s", name(r.Tonic()), label))
	}
	slices.Sort(result)
	return result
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
	}{"compatible-modes", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
