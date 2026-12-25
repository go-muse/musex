// Compare a sonority with an explicitly expected chord composition.
// The expected composition is supplied by the caller, not inferred from the sonority.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/missing-tones
// Output is one JSON object with scenario and result fields. Expected result strings:
// "missing=G; extra=none; complete=false"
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
	sys := system.Traditional()
	sonority := voiceleading.MustNewSonority(chord.MustNew(n("C", 3), n("C", 4), n("E", 4), n("C", 5)), sys)
	expected := chord.MustNew(unregistered("C", "E", "G")...)
	answer := sonority.MustDoublings(voiceleading.BySpelling, expected)
	names := func(values []voiceleading.ToneClass) string {
		var result []string
		for _, tone := range values {
			result = append(result, name(tone.Name))
		}
		return joined(result, ",")
	}
	emit([]string{fmt.Sprintf("missing=%s; extra=%s; complete=%t", names(answer.Missing), names(answer.Extra), answer.Complete)})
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

func unregistered(names ...string) []note.Note {
	notes := make([]note.Note, len(names))
	for i, s := range names {
		notes[i] = note.MustFromSpelling(spelling.MustParse(s), cents.Zero(), nil)
	}
	return notes
}

func joined(values []string, separator string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, separator)
}

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"missing-tones", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
