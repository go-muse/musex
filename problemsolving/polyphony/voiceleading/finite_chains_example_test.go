package voiceleading_test

import (
	"fmt"

	"github.com/go-muse/musex/chord"
	vl "github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/system"
)

func ExampleFindChordChains() {
	req := vl.ChordChainRequest{
		Start: chord.MustNew(exampleNote("C", 4), exampleNote("G", 4)),
		Layers: [][]chord.Chord{
			{chord.MustNew(exampleNote("D", 4), exampleNote("A", 4)), chord.MustNew(exampleNote("E", 4), exampleNote("C", 5))},
			{chord.MustNew(exampleNote("F", 4), exampleNote("D", 5))},
			{chord.MustNew(exampleNote("G", 4), exampleNote("E", 5))},
		},
		System:     system.Traditional(),
		Conditions: vl.ChainConditions{NoCrossings: true, Parallels: vl.ParallelOptions{Perfect: vl.PerfectBoth}},
	}
	rows, err := vl.FindChordChains(req)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, row := range rows {
		totals := make([]system.Step, len(row.Connections))
		for i, c := range row.Connections {
			totals[i] = c.Total
		}
		fmt.Println(row.Indices, totals)
	}
	req.Layers = nil
	row := vl.MustFindChordChains(req)[0]
	fmt.Println(len(row.Sonorities), len(row.Connections), len(row.Indices))
	// Output:
	// [1 0 0] [9 3 4]
	// 1 0 0
}
