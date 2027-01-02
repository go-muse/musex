// Compare complete educational chord chains with explicit conditions.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/compare-harmonizations
// The output is a single JSON object with scenario and result fields.
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	sys := system.Traditional()
	weights := make([]float64, 12)
	weights[5] = 1
	weights[7] = 2
	profile := sonance.MustNewPairProfile(weights)
	a := []chord.Chord{chord.MustNew(n("C", 4), n("G", 4)), chord.MustNew(n("D", 4), n("A", 4)), chord.MustNew(n("G", 3), n("C", 4))}
	b := []chord.Chord{a[0], chord.MustNew(n("A", 3), n("D", 4)), a[2]}
	comparison := voiceleading.MustCompareHarmonizations([]voiceleading.Harmonization{{ID: "A", Chords: a}, {ID: "B", Chords: b}}, voiceleading.HarmonizationOptions{
		System: sys, Order: voiceleading.LowToHigh, Checks: []voiceleading.ScoreFindingKind{voiceleading.FindingFifths}, Compound: false, Unisons: false, Profile: profile,
	})
	result := []string{}
	for _, row := range comparison.Rows() {
		result = append(result, fmt.Sprintf("variant=%s movement=%d findings=%d sonance=%.3f delta=(%d,%d,%.3f)", row.ID, row.Totals.Movement, row.Totals.Findings, row.Totals.Sonance, row.Delta.Movement, row.Delta.Findings, row.Delta.Sonance))
		for _, t := range row.Transitions {
			result = append(result, fmt.Sprintf("transition=%d->%d total=%d moves=[%d %d]", t.From, t.To, t.Connection.Total, t.Connection.Moves[0].Chromatic, t.Connection.Moves[1].Chromatic))
		}
		for _, f := range row.Findings {
			p := f.Place
			result = append(result, fmt.Sprintf("finding=%d positions=%d->%d pair=(%d,%d) direction=%d", p.Kind, p.From, p.To, p.Pair.First, p.Pair.Second, p.Direction))
		}
		for _, s := range row.Sonance {
			result = append(result, fmt.Sprintf("position=%d sonance=%.3f", s.Position, s.Score.Value()))
			for _, c := range s.Score.Contributions() {
				result = append(result, fmt.Sprintf("contribution=%d count=%d weight=%.3f value=%.3f", c.Interval(), c.Count(), c.Weight(), c.Value()))
			}
		}
	}
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"compare-harmonizations", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}
