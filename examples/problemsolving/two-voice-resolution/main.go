// Resolve a minor second with one explicit interval scheme.
// This interval rule needs no inferred tonal center and preserves both voice identities.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/two-voice-resolution
// Output is one JSON object with scenario and result fields. Expected result strings:
// "AMIntervalResolution: lower -M2; upper P1; result m3"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/problemsolving/modal/tendency"
)

func main() {
	scheme := tendency.MustBuiltin(tendency.AMIntervalResolution)
	answer := scheme.MustResolveInterval(interval.MinorSecond())
	var result []string
	for _, candidate := range answer.Allowed {
		result = append(result, fmt.Sprintf("AMIntervalResolution: lower %s; upper %s; result %s", candidate.Motions.First, candidate.Motions.Second, candidate.Final))
	}
	emit(result)
}

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"two-voice-resolution", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
