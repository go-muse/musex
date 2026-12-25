// Query degree II under an explicit neighbor-target scheme.
// Targets belong to the selected educational scheme, not to a universal obligation.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/degree-targets
// Output is one JSON object with scenario and result fields. Expected result strings:
// "I(0): preferred=false"
// "III(0): preferred=true"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"

	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/problemsolving/modal/tendency"
)

func main() {
	m := mode.MustFromCode("aeolian")
	scheme := tendency.MustBuiltin(tendency.AMNeighborTargets)
	answer := scheme.MustTendency(m, tendency.Place{Degree: 2, Cycle: 0})
	var result []string
	for _, goal := range answer.Goals {
		result = append(result, fmt.Sprintf("%s(%d): preferred=%t", roman(goal.Target.Degree), goal.Target.Cycle, goal.Preferred))
	}
	emit(result)
}

func roman(degree int) string { return []string{"I", "II", "III", "IV", "V", "VI", "VII"}[degree-1] }

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"degree-targets", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
