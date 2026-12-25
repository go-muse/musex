// Build a user rule and inspect the basis of its direction.
// This finite user rule is not a published universal tendency model.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/tendency-basis
// Output is one JSON object with scenario and result fields. Expected result strings:
// "user/next-degree: II -> III upward; basis=next-degree; Move to the next degree in this example."
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/problemsolving/modal/tendency"
)

func main() {
	m := mode.MustFromCode("pentatonic-major")
	basis := []tendency.Basis{{Rule: "next-degree", Explanation: "Move to the next degree in this example."}}
	scheme := tendency.MustNew(tendency.Definition{
		ID: "user/next-degree", Name: "Next degree",
		Description: "One explicit neighboring move.", Mode: m,
		Tendencies: []tendency.TendencyRule{{
			Degree: 2, DirectComplete: true, Bases: basis,
			Goals: []tendency.GoalRule{{
				Target: tendency.Target{Kind: tendency.Immediate, Degree: 3, Cycle: 0, CycleKnown: true},
				Bases:  basis,
			}},
		}},
	})
	answer := scheme.MustTendency(m, tendency.Place{Degree: 2})
	var result []string
	for _, goal := range answer.Goals {
		direction := map[tendency.Motion]string{tendency.Ascending: "upward", tendency.Descending: "downward", tendency.Stationary: "stationary"}[goal.Direction]
		// Display the local basis name beside the fully qualified user scheme ID.
		for _, reason := range goal.Reasons {
			result = append(result, fmt.Sprintf("%s: %s -> %s %s; basis=%s; %s", answer.Scheme, roman(answer.Source.Degree), roman(goal.Target.Degree), direction, strings.TrimPrefix(reason.Rule, "user/"), reason.Explanation))
		}
	}
	emit(result)
}

func roman(degree int) string { return []string{"I", "II", "III", "IV", "V", "VI", "VII"}[degree-1] }

func emit(result []string) {
	value := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"tendency-basis", result}
	if err := json.MarshalWrite(os.Stdout, value); err != nil {
		panic(err)
	}
}
