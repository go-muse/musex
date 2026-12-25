// Inspect the composition difference after replacing all F notes.
// The center C is chosen input; compatibility does not infer a heard tonic.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/replacement-tones
// Output is one JSON object with scenario and result fields. Expected result strings:
// "kept=A,B,C,D,E,G; removed=F; added=F#"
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
)

func main() {
	change := phrase().MustReplaceAll(spelling.F(), spelling.FSharp())
	tones := func(values []scalechoice.Tone) string {
		var names []string
		for _, tone := range values {
			for _, s := range tone.Names {
				names = append(names, name(s))
			}
		}
		slices.Sort(names)
		return joined(names, ",")
	}
	emit([]string{fmt.Sprintf("kept=%s; removed=%s; added=%s", tones(change.Tones.Kept), tones(change.Tones.Removed), tones(change.Tones.Added))})
}

func name(s spelling.Spelling) string {
	if s.Equal(spelling.FSharp()) {
		return "F#"
	}
	return s.String()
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

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"replacement-tones", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
