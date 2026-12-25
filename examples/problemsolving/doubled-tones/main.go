// List doubled written classes and their original voice slots.
// Comparison is by spelling; octave doublings retain distinct input voice slots.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/doubled-tones
// Output is one JSON object with scenario and result fields. Expected result strings:
// "C: voices=0,1,3; kind=octave; bass-doubled=true"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strconv"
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
	var result []string
	for _, tone := range answer.Doubled() {
		result = append(result, fmt.Sprintf("%s: voices=%s; kind=%s; bass-doubled=%t", name(tone.Name), indices(tone.Voices), tone.Doubling, answer.BassDoubled))
	}
	emit(result)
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

func indices(values []int) string {
	var result []string
	for _, value := range values {
		result = append(result, strconv.Itoa(value))
	}
	return strings.Join(result, ",")
}

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"doubled-tones", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
