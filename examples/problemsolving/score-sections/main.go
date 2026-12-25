// Build a score and analyze sections with original tie addresses.
// Input pitches are prepared in advance; analysis never transposes them.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/score-sections
// Output is one JSON object with scenario and result fields. Expected result strings:
// "[3/4,1): C4 [0,1) p1/v1/1/0/0,p1/v1/1/1/0; C aeolian, C dorian, C ionian, C locrian, C lydian, C mixolydian, C phrygian"
// "[1,3/2): D4 [1,3/2) p1/v1/1/2/0; C aeolian, C dorian, C ionian, C lydian, C mixolydian"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/search"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/template"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

func main() {
	clock := tempomap.MustNew(tempo.MustNewQuarter(fraction.MustNew(120, 1)))
	piece := score.MustNew(clock)
	grid := measure.MustNew(meter.MustNew(3, 2)).MustWithBarCount(1)
	part := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
	voiceID := part.MustVoices()[0]
	half := event.MustValueDuration(fraction.MustNew(1, 2))
	// Insert the whole bar at once so the tie continuation exists.
	events := []*event.Event{
		event.MustNew(event.MustNoteContent(n("C", 4)), half, event.Marks{Ties: []int{0}}),
		event.MustNew(event.MustNoteContent(n("C", 4)), half, event.Marks{}),
		event.MustNew(event.MustNoteContent(n("D", 4)), half, event.Marks{}),
	}
	part = part.MustSplice(voiceID, 1, 0, 0, events...)
	piece, partID := piece.MustAdd(part)
	sections := []scalechoice.Section{
		{Start: duration.MustNewPosition(3, 4), End: duration.MustNewPosition(1, 1)},
		{Start: duration.MustNewPosition(1, 1), End: duration.MustNewPosition(3, 2)},
	}
	// p1/v1 below label the actual IDs allocated by these constructors.
	report := scalechoice.MustAnalyzeSections(piece, sections, scalechoice.Classical(), scalechoice.Options{
		Condition: search.Containment, Comparison: scalechoice.BySpelling,
		Center: spelling.C(), System: system.Traditional(),
	}, score.Selection{Part: partID, Voices: []track.VoiceID{voiceID}})
	var result []string
	for _, row := range report.Rows() {
		var sounds []string
		for _, sound := range row.Sounds {
			if sound.Part != partID {
				panic("unexpected part")
			}
			var addresses []string
			for _, occurrence := range sound.Sound.Parts {
				if occurrence.Place.Voice != voiceID {
					panic("unexpected voice")
				}
				addresses = append(addresses, fmt.Sprintf("p1/v1/%d/%d/%d", occurrence.Place.Bar, occurrence.Place.Index, occurrence.NoteIndex))
			}
			sounds = append(sounds, fmt.Sprintf("%s [%s,%s) %s", record(sound.Sound.Note), position(sound.Sound.Time.Start), position(sound.Sound.Time.End), strings.Join(addresses, ",")))
		}
		result = append(result, fmt.Sprintf("[%s,%s): %s; %s", position(row.Section.Start), position(row.Section.End), strings.Join(sounds, "; "), joined(analysisNames(row.Analysis), ", ")))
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
	}{"score-sections", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}

// position keeps exact fractions but omits the denominator for whole positions.
func position(p duration.Position) string { return strings.TrimSuffix(p.MustFraction().String(), "/1") }
