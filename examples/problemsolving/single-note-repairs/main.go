// Demonstrate a finite single-note repair exercise, without applying solutions.
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pitch"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

type input struct {
	score  *score.Score
	voices []voiceleading.ScoreVoice
}

func main() {
	x := build(measure.MustNew(meter.MustNew(2, 4)).MustWithBarCount(1), [][][]*event.Event{
		{{tone("C4", false), tone("D4", false)}},
		{{tone("G4", false), tone("A4", false)}},
	})
	opts := voiceleading.ScoreFindingOptions{Voices: x.voices, System: system.Traditional(), Checks: []voiceleading.ScoreFindingKind{voiceleading.FindingFifths, voiceleading.FindingOctaves, voiceleading.FindingCrossing, voiceleading.FindingOverlap}}
	initial := voiceleading.MustCompareScoreFindings(x.score, x.score, opts)
	target := initial.Retained[0].Before
	edit := voiceleading.ScoreNoteAddress{Part: x.voices[1].Part, Occurrence: target.Transition.To[1].Sound.Parts[0]}
	names := []string{"A4", "B4", "B4", "C4", "E4"}
	candidates := make([]pitch.Pitch, len(names))
	for i, name := range names {
		candidates[i] = note.MustParsePitch(settings.Standard(), name).MustPitch()
	}
	result := []string{"input C4/G4 -> D4/A4, quarter-note attacks; target fifths pair=0,1 time=0->1/4; edit=p2/v1/bar1/index1/note0"}
	for _, mode := range []string{"all", "fifths"} {
		if mode == "fifths" {
			opts.Checks = []voiceleading.ScoreFindingKind{voiceleading.FindingFifths}
		}
		report := voiceleading.MustFindScoreNoteRepairs(voiceleading.ScoreNoteRepairRequest{Score: x.score, Options: opts, Target: target.Place, Edit: edit, Candidates: candidates})
		for _, c := range report.Candidates {
			status := map[voiceleading.ScoreRepairStatus]string{voiceleading.RepairUnchanged: "unchanged", voiceleading.RepairDuplicate: "duplicate", voiceleading.RepairRejected: "rejected", voiceleading.RepairSolution: "solution"}[c.Status]
			reasons := make([]string, len(c.Reasons))
			for i, r := range c.Reasons {
				reasons[i] = map[voiceleading.ScoreRepairReason]string{voiceleading.RepairNoChange: "no-change", voiceleading.RepairTargetRetained: "target-retained", voiceleading.RepairNewFindings: "new-findings"}[r]
			}
			line := fmt.Sprintf("checks=%s index=%d first=%d status=%s %s reasons=%v", mode, c.Index, c.FirstIndex, status, names[c.Index], reasons)
			if t := c.Trial; t != nil {
				line += fmt.Sprintf(" shift=%+d disappeared=%d appeared=%d retained=%d", t.Shift, len(t.Diff.Disappeared), len(t.Diff.Appeared), len(t.Diff.Retained))
			}
			result = append(result, line)
		}
		indices := make([]int, len(report.Solutions))
		for i, s := range report.Solutions {
			indices[i] = s.Index
		}
		result = append(result, fmt.Sprintf("checks=%s solutions=%v", mode, indices))
	}
	output := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"single-note-repairs", result}
	if err := json.MarshalWrite(os.Stdout, output); err != nil {
		panic(err)
	}
}
func build(grid measure.Grid, bars [][][]*event.Event) input {
	out := input{
		score: score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(120)))),
	}
	for _, record := range bars {
		part := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
		v := part.MustVoices()[0]
		var edits []track.BarEdit
		for j, events := range record {
			edits = append(edits, track.BarEdit{Voice: v, Bar: j + 1, Events: events})
		}
		part = part.MustEdit(track.Edit{Bars: edits})
		var id score.PartID
		out.score, id = out.score.MustAdd(part)
		selected := voiceleading.ScoreVoice{Part: id, Voice: v}
		out.voices = append(out.voices, selected)
	}
	return out
}

func tone(text string, tied bool) *event.Event {
	marks := event.Marks{}
	if tied {
		marks.Ties = []int{0}
	}
	return event.MustNew(event.MustNoteContent(note.MustParsePitch(settings.Standard(), text)),
		event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), marks)
}
