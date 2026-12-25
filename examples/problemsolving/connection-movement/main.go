// Show every candidate and its signed voice moves and total movement.
// Results retain solver order by total chromatic movement; no candidate is truncated.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/connection-movement
// Output is one JSON object with scenario and result fields. Expected result strings:
// "F3 C4: moves=+5,+5; total=10"
// "F3 C3: moves=+5,-7; total=12"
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
	choices := voiceleading.MustChooseConnections(from, target, bass, voiceleading.ConnectionConditions{Complete: true})
	var result []string
	for _, choice := range choices {
		var moves []string
		for _, move := range choice.Moves {
			moves = append(moves, fmt.Sprintf("%+d", move.Chromatic))
		}
		result = append(result, fmt.Sprintf("%s: moves=%s; total=%v", sonorityNotes(choice.To), strings.Join(moves, ","), choice.Total))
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
	}{"connection-movement", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
