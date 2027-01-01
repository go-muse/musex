// Find the complete chord chain with minimum total voice movement.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/minimum-movement
// Output is one JSON object with scenario and result fields. Expected result strings:
// "indices=[1 0] total=12 other-minimum=false"
// "transition=0 total=8 moves=[-3 -5]"
// "transition=1 total=4 moves=[-2 -2]"
// "tie: indices=[0 0] total=8 other-minimum=true"
// "start-only: sonorities=1 connections=0 indices=[] total=0 other-minimum=false"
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
			{chord.MustNew(n("D", 4), n("A", 4)), chord.MustNew(n("A", 3), n("D", 4))},
			{chord.MustNew(n("G", 3), n("C", 4))},
		},
		System: sys,
	}
	// The locally cheaper first transition costs four, but its full path
	// costs twenty. The global minimum instead costs eight plus four.
	minimum := voiceleading.MustFindMinimumMovementChain(req)
	result := []string{fmt.Sprintf("indices=%v total=%d other-minimum=%t",
		minimum.Chain.Indices, minimum.Total, minimum.HasOtherMinimum)}
	for i, connection := range minimum.Chain.Connections {
		moves := make([]system.Step, len(connection.Moves))
		for j, move := range connection.Moves {
			moves[j] = move.Chromatic
		}
		result = append(result, fmt.Sprintf("transition=%d total=%d moves=%v", i, connection.Total, moves))
	}
	// Two different paths have the same total; original indices break ties.
	req.Layers = [][]chord.Chord{
		{chord.MustNew(n("D", 4), n("A", 4)), chord.MustNew(n("B-1", 3), n("F", 4))},
		{req.Start},
	}
	minimum = voiceleading.MustFindMinimumMovementChain(req)
	result = append(result, fmt.Sprintf("tie: indices=%v total=%d other-minimum=%t",
		minimum.Chain.Indices, minimum.Total, minimum.HasOtherMinimum))
	req.Start = chord.MustNew(n("C", 4))
	req.Layers = nil
	minimum = voiceleading.MustFindMinimumMovementChain(req)
	result = append(result, fmt.Sprintf("start-only: sonorities=%d connections=%d indices=%v total=%d other-minimum=%t",
		len(minimum.Chain.Sonorities), len(minimum.Chain.Connections), minimum.Chain.Indices,
		minimum.Total, minimum.HasOtherMinimum))
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"minimum-movement", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}

func n(name string, octave int) note.Note {
	return note.MustFromASPN(spelling.MustParse(name), octave, cents.Zero(), nil)
}
