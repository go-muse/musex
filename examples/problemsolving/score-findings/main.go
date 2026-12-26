// Trace a pair of parallel fifths back to four sounds and five written notes.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/score-findings
// Each address lists the part, voice, bar, event index, and note index.
// Expected result strings:
// "P5 at 0: C4 p1/v1/1/0/0,p1/v1/1/1/0 + G4 p2/v1/1/0/0"
// "P5 at 1/2: D4 p1/v1/1/2/0 + A4 p2/v1/1/1/0"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

func main() {
	piece := score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(120))))
	grid := measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1)
	var voices []voiceleading.ScoreVoice
	labels := map[voiceleading.ScoreVoice]string{}
	for i, events := range [][]*event.Event{
		{tone("C4", duration.Quarter, event.Marks{Ties: []int{0}}), tone("C4", duration.Quarter, event.Marks{}), tone("D4", duration.Half, event.Marks{})},
		{tone("G4", duration.Half, event.Marks{}), tone("A4", duration.Half, event.Marks{})},
	} {
		part := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
		id := part.MustVoices()[0]
		part = part.MustSplice(id, 1, 0, 0, events...)
		var participation score.PartID
		piece, participation = piece.MustAdd(part)
		selected := voiceleading.ScoreVoice{Part: participation, Voice: id}
		voices = append(voices, selected)
		labels[selected] = fmt.Sprintf("p%d/v1", i+1)
	}
	analysis := voiceleading.MustAnalyzeScore(piece, voices, track.Exact, voiceleading.Options{System: system.Traditional(), Order: voiceleading.LowToHigh})
	findings := analysis.MustFindParallels(voiceleading.ParallelOptions{Perfect: voiceleading.PerfectFifths})
	var result []string
	for _, transition := range findings {
		for _, v := range []voiceleading.Vertical{transition.From, transition.To} {
			first, second := analysis.MustVerticalSources(v)
			at := strings.TrimSuffix(v.Start.MustFraction().String(), "/1")
			result = append(result, fmt.Sprintf("%s at %s: %s + %s", v.Specific, at, describe(first, labels), describe(second, labels)))
		}
	}
	output := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"score-findings", result}
	if err := json.MarshalWrite(os.Stdout, output); err != nil {
		panic(err)
	}
}

func tone(text string, base duration.Base, marks event.Marks) *event.Event {
	n := note.MustParsePitch(settings.Standard(), text)
	length := event.MustWrittenDuration(duration.MustNewWritten(base, 0))
	return event.MustNew(event.MustNoteContent(n), length, marks)
}

func describe(s score.Sound, labels map[voiceleading.ScoreVoice]string) string {
	var locations []string
	for _, occ := range s.Sound.Parts {
		p := occ.Place
		label := labels[voiceleading.ScoreVoice{Part: s.Part, Voice: p.Voice}]
		locations = append(locations, fmt.Sprintf("%s/%d/%d/%d", label, p.Bar, p.Index, occ.NoteIndex))
	}
	n := s.Sound.Note
	return fmt.Sprintf("%s%d %s", n.Spelling(), n.MustASPN(), strings.Join(locations, ","))
}
