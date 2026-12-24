package tendency_test

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/problemsolving/modal/tendency"
)

var exampleKnowledge = map[tendency.Knowledge]string{
	tendency.KnowledgeUnset:  "unset",
	tendency.Known:           "known",
	tendency.Partial:         "partial",
	tendency.MissingRule:     "missing rule",
	tendency.MissingContext:  "missing context",
	tendency.OutsideScope:    "outside scope",
	tendency.UnsupportedTask: "unsupported task",
}

var exampleTargetKind = map[tendency.TargetKind]string{
	tendency.TargetUnset: "unset",
	tendency.Immediate:   "immediate",
	tendency.Ultimate:    "ultimate",
	tendency.Named:       "named",
}

var exampleMotion = map[tendency.Motion]string{
	tendency.MotionUnset: "unset",
	tendency.Stationary:  "stationary",
	tendency.Ascending:   "ascending",
	tendency.Descending:  "descending",
}

var exampleSupportKind = map[tendency.SupportKind]string{
	tendency.SupportUnset:    "unset",
	tendency.Unstable:        "unstable",
	tendency.RelativeSupport: "relative support",
	tendency.MainSupport:     "main support",
}

var exampleAcoustic = map[tendency.AcousticKind]string{
	tendency.AcousticUnset: "unset",
	tendency.Consonance:    "consonance",
	tendency.Dissonance:    "dissonance",
}

var exampleConsonance = map[tendency.ConsonanceKind]string{
	tendency.ConsonanceUnset:     "no subtype",
	tendency.AbsoluteConsonance:  "absolute",
	tendency.PerfectConsonance:   "perfect",
	tendency.ImperfectConsonance: "imperfect",
}

func exampleGoalText(g tendency.Goal) string {
	cycle := "unknown cycle"
	if g.Target.CycleKnown {
		cycle = fmt.Sprintf("cycle %d", g.Target.Cycle)
	}
	return fmt.Sprintf("%s degree %d, %s, preferred %t",
		exampleTargetKind[g.Target.Kind], g.Target.Degree, cycle, g.Preferred)
}

// The catalog lists every built-in scheme; a task filter keeps only the
// schemes answering that kind of question.
func ExampleCatalog() {
	fmt.Println(len(tendency.MustCatalog(tendency.CatalogQuery{})))
	for _, info := range tendency.MustCatalog(tendency.CatalogQuery{Task: tendency.ClassificationTask}) {
		fmt.Println(info.ID)
	}
	// Output:
	// 16
	// am-consonance
	// omt-harmonic
	// omt-melodic
	// omt-counterpoint
	// mt21-consonance
	// sereda-consonance
	// wp-consonance
}

// A scheme is always chosen explicitly: an unknown ID and an unset scheme are
// input errors, not empty answers.
func ExampleBuiltin() {
	_, err := tendency.Builtin("no-such-scheme")
	fmt.Println(errors.Is(err, tendency.ErrUnknownScheme))

	var unset *tendency.Scheme
	_, err = unset.Support(mode.MustFromCode("ionian"), 1)
	fmt.Println(errors.Is(err, tendency.ErrUnsetScheme))
	// Output:
	// true
	// true
}

// In natural minor, degree II tends to its neighboring supports I and III;
// the neighbor model prefers III, reached by the narrower minor second.
func ExampleScheme_Tendency() {
	m := mode.MustFromCode("aeolian")
	s := tendency.MustBuiltin(tendency.AMNeighborTargets)
	answer, err := s.Tendency(m, tendency.Place{Degree: 2})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(exampleKnowledge[answer.Knowledge])
	for _, goal := range answer.Goals {
		fmt.Println(exampleGoalText(goal), goal.Interval)
	}
	// Output:
	// known
	// immediate degree 1, cycle 0, preferred false -M2
	// immediate degree 3, cycle 0, preferred true m2
}

// The text table names goals without stating a direction or a direct move, so
// the answer is partial. In melodic minor, VI names V and the ultimate goal I,
// reached through VII.
func ExampleScheme_Tendency_textTable() {
	m := mode.MustFromCode("melodic-minor")
	s := tendency.MustBuiltin(tendency.AMTextTargets)
	answer := s.MustTendency(m, tendency.Place{Degree: 6})
	fmt.Println(exampleKnowledge[answer.Knowledge])
	fmt.Println(exampleKnowledge[answer.DirectionKnowledge],
		exampleKnowledge[answer.GoalKnowledge], exampleKnowledge[answer.DirectKnowledge])
	for _, goal := range answer.Goals {
		fmt.Println(exampleGoalText(goal))
	}
	check := s.MustCheckTransition(m, tendency.Place{Degree: 6}, tendency.Place{Degree: 1, Cycle: 1})
	fmt.Println(check.Decision == tendency.Undetermined)
	// Output:
	// partial
	// missing rule known missing rule
	// ultimate degree 1, unknown cycle, preferred true
	// named degree 5, unknown cycle, preferred false
	// true
}

// A neutral position of the Sereda scheme needs a companion-voice rule; this
// is missing context, not an error. A degree number outside the mode is an
// error before any musical answer.
func ExampleScheme_Tendency_missingContext() {
	m := mode.MustFromCode("ionian")
	s := tendency.MustBuiltin(tendency.SeredaTonal)
	answer := s.MustTendency(m, tendency.Place{Degree: 1})
	fmt.Println(exampleKnowledge[answer.Knowledge])

	_, err := s.Tendency(m, tendency.Place{Degree: 0})
	fmt.Println(errors.Is(err, tendency.ErrInvalidPlace))
	// Output:
	// missing context
	// true
}

// The AM supports of the major mode: I is the main support, III and V are
// relative supports, and the ranking is I > V > III.
func ExampleScheme_Supports() {
	m := mode.MustFromCode("ionian")
	analysis := tendency.MustBuiltin(tendency.AMSupports).MustSupports(m)
	for _, group := range analysis.Groups {
		fmt.Println(exampleSupportKind[group.Kind], group.Degrees)
	}
	for _, rank := range analysis.Order {
		fmt.Println("rank", rank.Rank, rank.Degrees)
	}
	// Output:
	// main support [1]
	// relative support [3 5]
	// unstable [2 4 6 7]
	// rank 1 [1]
	// rank 2 [5]
	// rank 3 [3]
}

// Degree labels follow the selected table: IV is S in natural major and s in
// natural minor, while II and VII carry no label.
func ExampleScheme_Role() {
	major := mode.MustFromCode("ionian")
	roles := tendency.MustBuiltin(tendency.AMMajorRoles)
	for _, n := range []int{2, 4, 7} {
		r := roles.MustRole(major, n)
		fmt.Printf("%d %q %s\n", n, r.Role, exampleKnowledge[r.Knowledge])
	}

	minor := mode.MustFromCode("aeolian")
	fmt.Printf("%q\n", tendency.MustBuiltin(tendency.AMMinorRoles).MustRole(minor, 4).Role)
	// Output:
	// 2 "" known
	// 4 "S" known
	// 7 "" known
	// "s"
}

// The same perfect fourth is classified differently by the AM table and by
// the OMT harmonic column; the comparison keeps both answers.
func ExampleCompareClassifications() {
	schemes := []*tendency.Scheme{
		tendency.MustBuiltin(tendency.AMConsonance),
		tendency.MustBuiltin(tendency.OMTHarmonic),
	}
	c := tendency.MustCompareClassifications(interval.MustParse("P4"), schemes)
	for _, answer := range c.Answers {
		fmt.Println(answer.Scheme, exampleAcoustic[answer.Value.Kind],
			exampleConsonance[answer.Value.Subtype], answer.Value.Caveat != "")
	}
	// Output:
	// am-consonance consonance perfect true
	// omt-harmonic dissonance no subtype false
}

// A minor second resolves by the lower voice moving down a major second while
// the upper voice stays, giving a minor third; a major seventh resolves by the
// upper voice moving down a major second, giving a major sixth.
func ExampleScheme_ResolveInterval() {
	s := tendency.MustBuiltin(tendency.AMIntervalResolution)
	for _, source := range []string{"m2", "M7"} {
		r := s.MustResolveInterval(interval.MustParse(source))
		for _, c := range r.Allowed {
			fmt.Println(source, "->", c.Motions.First, c.Motions.Second, c.Final)
		}
	}
	// Output:
	// m2 -> -M2 P1 m3
	// M7 -> P1 -M2 M6
}

// In natural major, the lower voice on II and the upper voice on IV resolve
// to I–III, I–V, or III–V; I–III is preferred. III–III stays undetermined
// because the source data leave that case open.
func ExampleScheme_ResolveModal() {
	m := mode.MustFromCode("ionian")
	s := tendency.MustBuiltin(tendency.AMModalResolution)
	r := s.MustResolveModal(m, tendency.Pair{
		First:  tendency.Place{Degree: 2},
		Second: tendency.Place{Degree: 4},
	})
	fmt.Println(exampleKnowledge[r.Knowledge])
	for _, c := range r.Allowed {
		fmt.Println("allowed", c.Target.First.Degree, c.Target.Second.Degree, c.Final, c.Preferred)
	}
	for _, c := range r.Undetermined {
		fmt.Println("undetermined", c.Target.First.Degree, c.Target.Second.Degree, c.Final)
	}
	// Output:
	// partial
	// allowed 1 3 M3 true
	// allowed 1 5 P5 false
	// allowed 3 5 m3 false
	// undetermined 3 3 P1
}

// The AM supports do not apply to a pentatonic structure, but a user may state
// own finite rules for it; their provenance stays visible.
func ExampleNew() {
	m := mode.MustFromCode("pentatonic-major")
	fmt.Println(exampleKnowledge[tendency.MustBuiltin(tendency.AMSupports).
		MustApplicability(m, tendency.SupportTask).Knowledge])

	basis := []tendency.Basis{{
		Rule: "my-neighbor", Explanation: "Use the next degree for this phrase.",
	}}
	s, err := tendency.New(tendency.Definition{
		ID: "user/phrase", Name: "Phrase rule", Description: "One explicit direct move.",
		Mode: m,
		Tendencies: []tendency.TendencyRule{{
			Degree: 2, DirectComplete: true, Bases: basis,
			Goals: []tendency.GoalRule{{
				Target: tendency.Target{Kind: tendency.Immediate, Degree: 3, CycleKnown: true},
				Bases:  basis,
			}},
		}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	answer := s.MustTendency(m, tendency.Place{Degree: 2})
	fmt.Println(answer.Scheme, exampleKnowledge[answer.Knowledge])
	goal := answer.Goals[0]
	fmt.Println(exampleGoalText(goal), exampleMotion[goal.Direction], goal.Interval)
	fmt.Println(goal.Reasons[0].Origin == tendency.UserRule)
	// Output:
	// outside scope
	// user/phrase known
	// immediate degree 3, cycle 0, preferred false ascending M2
	// true
}

// A filter keeps only the listed targets. It removes the preferred III here,
// and the remaining I does not become preferred.
func ExampleScheme_SelectGoals() {
	m := mode.MustFromCode("aeolian")
	s := tendency.MustBuiltin(tendency.AMNeighborTargets)
	sel := s.MustSelectGoals(m, tendency.Place{Degree: 2}, tendency.GoalFilter{
		Targets: []tendency.Place{{Degree: 1}},
	})
	for _, goal := range sel.Matched {
		fmt.Println("matched", exampleGoalText(goal))
	}
	for _, ex := range sel.Excluded {
		fmt.Println("excluded", exampleGoalText(ex.Value))
	}
	// Output:
	// matched immediate degree 1, cycle 0, preferred false
	// excluded immediate degree 3, cycle 0, preferred true
}

// The neighbor model and the text table agree that II of natural minor
// tends to I and III, but they prefer different goals.
func ExampleCompareTendencies() {
	m := mode.MustFromCode("aeolian")
	schemes := []*tendency.Scheme{
		tendency.MustBuiltin(tendency.AMNeighborTargets),
		tendency.MustBuiltin(tendency.AMTextTargets),
	}
	c := tendency.MustCompareTendencies(m, tendency.Place{Degree: 2}, schemes, tendency.DegreeGoal)
	for _, item := range c.Items {
		fmt.Println("degree", item.Value.Target.Degree, "present", item.Present, "preferred", item.Preferred)
	}
	// Output:
	// degree 1 present [0 1] preferred [1]
	// degree 3 present [0 1] preferred [0]
}

// Places in different cycles of a closed mode differ: I of cycle -1 and I of
// cycle 0 are an octave apart, not a unison.
func ExampleBetween() {
	m := mode.MustFromCode("ionian")
	fifth := tendency.MustBetween(m, tendency.Place{Degree: 1}, tendency.Place{Degree: 5})
	fmt.Println(fifth.Interval, exampleMotion[fifth.Direction])

	octave, err := tendency.Between(m, tendency.Place{Degree: 1, Cycle: -1}, tendency.Place{Degree: 1})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(octave.Interval, exampleMotion[octave.Direction])
	// Output:
	// P5 ascending
	// P8 ascending
}
