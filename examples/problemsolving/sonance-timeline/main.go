// Analyze an elementary tied dyad exercise on the score's exact musical scale.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/sonance-timeline
// Output is one JSON object with scenario and result fields.
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	// These fixed, valid exercise inputs make the Must constructors convenient.
	clock := tempomap.MustNew(tempo.MustNewQuarter(fraction.MustNew(120, 1)))
	piece := score.MustNew(clock)
	grid := measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1)
	low := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
	high := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
	vLow, vHigh := low.MustVoices()[0], high.MustVoices()[0]
	half := event.MustValueDuration(fraction.MustNew(1, 2))
	low = low.MustSplice(vLow, 1, 0, 0,
		event.MustNew(event.MustNoteContent(n("C", 4)), half, event.Marks{Ties: []int{0}}),
		event.MustNew(event.MustNoteContent(n("C", 4)), half, event.Marks{}))
	high = high.MustSplice(vHigh, 1, 0, 0,
		event.MustNew(event.MustNoteContent(n("G", 4)), half, event.Marks{}),
		event.MustNew(event.MustNoteContent(n("F", 4)), half, event.Marks{}))
	piece, pLow := piece.MustAdd(low)
	piece, pHigh := piece.MustAdd(high)
	weights := make([]float64, 12)
	weights[7], weights[5] = 10, -3
	profile := sonance.MustNewPairProfile(weights)
	timeline, err := sonance.AnalyzeTimeline(piece, sonance.TimelineOptions{
		System: system.Traditional(), Mode: sonance.TimelineNotePairs, PairProfile: profile,
	}, score.Selection{Part: pLow, Voices: []track.VoiceID{vLow}},
		score.Selection{Part: pHigh, Voices: []track.VoiceID{vHigh}})
	if err != nil {
		return err
	}
	// Map actual keys to display labels; no generated identifier is assumed.
	partNames := map[score.PartID]string{pLow: "p1", pHigh: "p2"}
	voiceNames := map[track.VoiceID]string{vLow: "v1", vHigh: "v1"}
	var result []string
	for _, segment := range timeline.Segments() {
		var sounds []string
		for _, sound := range segment.State.Sounds {
			var addresses []string
			for _, occurrence := range sound.Sound.Parts {
				addresses = append(addresses, fmt.Sprintf("%s/%s/%d/%d/%d",
					partNames[sound.Part], voiceNames[occurrence.Place.Voice],
					occurrence.Place.Bar, occurrence.Place.Index, occurrence.NoteIndex))
			}
			n := sound.Sound.Note
			sounds = append(sounds, fmt.Sprintf("%s%d [%s,%s) %s", n.Spelling(), n.MustASPN(),
				position(sound.Sound.Time.Start), position(sound.Sound.Time.End), strings.Join(addresses, ",")))
		}
		result = append(result, fmt.Sprintf("[%s,%s): score=%g; %s", position(segment.Time.Start),
			position(segment.Time.End), segment.State.Score.Value(), strings.Join(sounds, "; ")))
	}
	for _, change := range timeline.Changes() {
		result = append(result, fmt.Sprintf("change at %s: before=%g; after=%g; delta=%g", position(change.Position),
			change.Before.Score.Value(), change.After.Score.Value(), change.Delta))
	}
	return json.MarshalWrite(os.Stdout, struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"sonance-timeline", result})
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}

func position(p duration.Position) string {
	return strings.TrimSuffix(p.MustFraction().String(), "/1")
}
