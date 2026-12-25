// Compare finite connection choices before and after a no-crossing condition.
// Both comparisons use the same initial sonority, target classes and explicit bass.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/connection-constraints
// Output is one JSON object with scenario and result fields. Expected result strings:
// "complete: F3 C4; F3 C3"
// "complete+no-crossings: F3 C4"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	from, target, bass := setupChoices()
	var result []string
	for _, condition := range []struct {
		label       string
		noCrossings bool
	}{{"complete", false}, {"complete+no-crossings", true}} {
		choices := voiceleading.MustChooseConnections(from, target, bass, voiceleading.ConnectionConditions{Complete: true, NoCrossings: condition.noCrossings})
		var endings []string
		for _, choice := range choices {
			endings = append(endings, sonorityNotes(choice.To))
		}
		result = append(result, fmt.Sprintf("%s: %s", condition.label, strings.Join(endings, "; ")))
	}
	emit(result)
}

func sonorityNotes(s *voiceleading.Sonority) string {
	var result []string
	for _, v := range s.MustNotes() {
		result = append(result, record(v))
	}
	return strings.Join(result, " ")
}

func setupChoices() (*voiceleading.Sonority, chord.Chord, note.Note) {
	sys := system.Traditional()
	from := voiceleading.MustNewSonority(chord.MustNew(n("C", 3), n("G", 3)), sys)
	target := chord.MustNew(unregistered("F", "C")...)
	return from, target, n("F", 3)
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func record(n note.Note) string { return fmt.Sprintf("%s%d", name(n.Spelling()), n.MustASPN()) }

func unregistered(names ...string) []note.Note {
	notes := make([]note.Note, len(names))
	for i, s := range names {
		notes[i] = note.MustFromSpelling(spelling.MustParse(s), cents.Zero(), nil)
	}
	return notes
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
	}{"connection-constraints", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
