// Enumerate complete paths through supplied chord layers, without generating notes.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/chord-chains
// Output is one JSON object with scenario and result fields. Expected result strings:
// "indices=[1 0 0] sonorities=4 connections=3 totals=[9 3 4]"
// "empty=0"
// "start-only: chains=1 sonorities=1 connections=0 indices=[]"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func main() {
	sys := system.Traditional()
	req := voiceleading.ChordChainRequest{
		Start: chord.MustNew(n("C", 4), n("G", 4)),
		Layers: [][]chord.Chord{
			{chord.MustNew(n("D", 4), n("A", 4)), chord.MustNew(n("E", 4), n("C", 5))},
			{chord.MustNew(n("F", 4), n("D", 5))},
			{chord.MustNew(n("G", 4), n("E", 5))},
		},
		System: sys,
		Conditions: voiceleading.ChainConditions{
			NoCrossings: true,
			Parallels:   voiceleading.ParallelOptions{Perfect: voiceleading.PerfectBoth},
		},
	}
	var result []string
	for _, chain := range voiceleading.MustFindChordChains(req) {
		totals := make([]system.Step, len(chain.Connections))
		for i, c := range chain.Connections {
			totals[i] = c.Total
		}
		result = append(result, fmt.Sprintf("indices=%v sonorities=%d connections=%d totals=%v",
			chain.Indices, len(chain.Sonorities), len(chain.Connections), totals))
	}
	// Keeping only D4/A4 leaves no complete path under the same conditions.
	req.Layers[0] = req.Layers[0][:1]
	result = append(result, fmt.Sprintf("empty=%d", len(voiceleading.MustFindChordChains(req))))
	// No subsequent layers means one checked start, without any transitions.
	req.Start = chord.MustNew(n("C", 4), n("E", 4))
	req.Layers = nil
	chains := voiceleading.MustFindChordChains(req)
	start := chains[0]
	result = append(result, fmt.Sprintf("start-only: chains=%d sonorities=%d connections=%d indices=%v",
		len(chains), len(start.Sonorities), len(start.Connections), start.Indices))
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"chord-chains", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}
