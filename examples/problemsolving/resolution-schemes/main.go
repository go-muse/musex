// Compare two explicit tendency schemes.
// Different selected schemes can legitimately give different directions.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/resolution-schemes
// Output is one JSON object with scenario and result fields. Expected result strings:
// "SeredaTonal: VII -> VI(0)"
// "SeredaModal: VII -> I(+1)"
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strconv"

	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/problemsolving/modal/tendency"
)

func main() {
	m := mode.MustFromCode("aeolian")
	comparison := tendency.MustCompareTendencies(m, tendency.Place{Degree: 7}, []*tendency.Scheme{tendency.MustBuiltin(tendency.SeredaTonal), tendency.MustBuiltin(tendency.SeredaModal)}, tendency.ExactGoal)
	labels := map[tendency.ID]string{tendency.SeredaTonal: "SeredaTonal", tendency.SeredaModal: "SeredaModal"}
	var result []string
	for _, answer := range comparison.Answers {
		for _, goal := range answer.Goals {
			cycle := strconv.Itoa(goal.Target.Cycle)
			if goal.Target.Cycle > 0 {
				cycle = "+" + cycle
			}
			result = append(result, fmt.Sprintf("%s: %s -> %s(%s)", labels[answer.Scheme], roman(answer.Source.Degree), roman(goal.Target.Degree), cycle))
		}
	}
	emit(result)
}

func roman(degree int) string { return []string{"I", "II", "III", "IV", "V", "VI", "VII"}[degree-1] }

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"resolution-schemes", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
