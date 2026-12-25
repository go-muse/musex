// Compare readings before and after a trial replacement.
// The center C is chosen input; compatibility does not infer a heard tonic.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/replacement-readings
// Output is one JSON object with scenario and result fields. Expected result strings:
// "kept=none; removed=C ionian; added=C lydian"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/search"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/template"
)

func main() {
	change := phrase().MustReplaceAll(spelling.F(), spelling.FSharp())
	emit([]string{fmt.Sprintf("kept=%s; removed=%s; added=%s", joined(readingNames(change.Readings.Kept), ", "), joined(readingNames(change.Readings.Removed), ", "), joined(readingNames(change.Readings.Added), ", "))})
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

func joined(values []string, separator string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, separator)
}

func phrase() scalechoice.Analysis {
	var notes []note.Note
	for _, s := range []string{"C", "D", "E", "F", "G", "A", "B", "F"} {
		notes = append(notes, n(s, 4))
	}
	return scalechoice.MustAnalyzePhrase(notes, scalechoice.Classical(), scalechoice.Options{Condition: search.FullMatch, Comparison: scalechoice.BySpelling, Center: spelling.C(), System: system.Traditional()})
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
	}{"replacement-readings", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
