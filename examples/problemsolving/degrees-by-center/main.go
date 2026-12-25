// Compare the degree of F in two readings of the same collection.
// A pitch collection permits different explicitly compared centers.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/degrees-by-center
// Output is one JSON object with scenario and result fields. Expected result strings:
// "C ionian: F=4"
// "D dorian: F=3"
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
	a := scalechoice.MustAnalyzeSet(unregistered("C", "D", "E", "F", "G", "A", "B"), scalechoice.Classical(), scalechoice.Options{Condition: search.FullMatch, Comparison: scalechoice.BySpelling, System: system.Traditional()})
	var result []string
	for _, wanted := range []struct {
		tonic spelling.Spelling
		entry template.Entry
	}{{spelling.C(),
		template.IonianEntry()}, {spelling.D(),
		template.DorianEntry()}} {
		for _, group := range a.Groups() {
			for _, r := range group.Readings {
				if r.Tonic().Equal(wanted.tonic) && r.Entry().Code() == wanted.entry.Code() {
					for _, degree := range r.MustDegreesOf(spelling.F()) {
						result = append(result, fmt.Sprintf("%s: F=%d", readingNames([]scalechoice.Reading{r})[0], degree))
					}
				}
			}
		}
	}
	emit(result)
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
	}{"degrees-by-center", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
