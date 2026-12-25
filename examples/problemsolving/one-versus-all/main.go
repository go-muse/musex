// Compare replacing one occurrence with replacing every exact spelling.
// Both trials start from one immutable snapshot; neither edits a score.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/one-versus-all
// Output is one JSON object with scenario and result fields. Expected result strings:
// "one: matched=3; changed=3; notes=C4,D4,E4,F#4,G4,A4,B4,F4; readings=none"
// "all: matched=3,7; changed=3,7; notes=C4,D4,E4,F#4,G4,A4,B4,F#4; readings=C lydian"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strconv"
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
	original := phrase()
	changes := []struct {
		label  string
		change scalechoice.Change
	}{{"one", original.MustReplaceAt(3, n("F+1", 4))}, {"all", original.MustReplaceAll(spelling.F(), spelling.FSharp())}}
	var result []string
	for _, trial := range changes {
		var notes []string
		for _, value := range trial.change.After.Notes() {
			notes = append(notes, record(value))
		}
		result = append(result, fmt.Sprintf("%s: matched=%s; changed=%s; notes=%s; readings=%s", trial.label, indices(trial.change.Matched), indices(trial.change.Changed), strings.Join(notes, ","), joined(analysisNames(trial.change.After), ", ")))
	}
	emit(result)
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func record(n note.Note) string { return fmt.Sprintf("%s%d", name(n.Spelling()), n.MustASPN()) }

func analysisNames(a scalechoice.Analysis) []string {
	var readings []scalechoice.Reading
	for _, group := range a.Groups() {
		readings = append(readings, group.Readings...)
	}
	return readingNames(readings)
}

func joined(values []string, separator string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, separator)
}

func indices(values []int) string {
	var result []string
	for _, value := range values {
		result = append(result, strconv.Itoa(value))
	}
	return strings.Join(result, ",")
}

func phrase() scalechoice.Analysis {
	var notes []note.Note
	for _, s := range []string{"C", "D", "E", "F", "G", "A", "B", "F"} {
		notes = append(notes, n(s, 4))
	}
	return scalechoice.MustAnalyzePhrase(notes, scalechoice.Classical(), scalechoice.Options{Condition: search.FullMatch, Comparison: scalechoice.BySpelling, Center: spelling.C(), System: system.Traditional()})
}

func name(s spelling.Spelling) string {
	if s.Equal(spelling.FSharp()) {
		return "F#"
	}
	return s.String()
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

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"one-versus-all", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
