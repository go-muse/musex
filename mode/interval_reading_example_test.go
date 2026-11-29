package mode_test

import (
	"fmt"

	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/pitch"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

func ExampleMode_ResolveRole() {
	major := mode.MustFromCode("ionian")
	tonic := pitch.MustFromASPN(spelling.C(), 4)
	shift := interval.MustNewChromatic(system.Traditional(), 3)
	result := major.MustResolveRole(tonic, mode.DegreePlace{Number: 1}, mode.DegreePlace{Number: 3}, shift, mode.AllowTargetAlteration)
	fmt.Println(result.Status == mode.RoleMismatch, result.HasCandidate)
	fmt.Println(result.Expected.Interval, result.Expected.Shift)
	fmt.Println(result.Candidate.Pitch.Spelling(), result.Candidate.Interval, result.Candidate.Shift)
	// Output:
	// true true
	// M3 +4
	// E-1 m3 +3
}

func ExampleMode_ResolveRole_needContext() {
	var unknown mode.Mode
	result := unknown.MustResolveRole(pitch.Pitch{}, mode.DegreePlace{Number: 1}, mode.DegreePlace{Number: 3}, interval.Chromatic{}, mode.StrictRole)
	fmt.Println(result.Status == mode.NeedContext, result.HasCandidate)
	// Output:
	// true false
}

// The ascending augmented fifth needs four whole tones in a row. Rotation 0 of
// family II is the melodic minor, C D E♭ F G A B, where it lies only between
// III and VII; each further rotation starts one degree later and moves the
// same span. Rotation 0 of family III is the Neapolitan major,
// C D♭ E♭ F G A B, with two spans: II to VI and III to VII.
func ExampleFindInterval() {
	witnesses := mode.MustFindInterval(interval.AugmentedFifth(), mode.IntervalScope{
		Families: []mode.IntervalFamily{mode.FamilyII, mode.FamilyIII},
	})
	for _, w := range witnesses {
		fmt.Printf("family %d rotation %d: %d -> %d (cycle %d) %s\n",
			w.Family, w.Rotation, w.From.Number, w.To.Number, w.To.Cycle, w.Interval)
	}
	// Output:
	// family 2 rotation 0: 3 -> 7 (cycle 0) A5
	// family 2 rotation 1: 2 -> 6 (cycle 0) A5
	// family 2 rotation 2: 1 -> 5 (cycle 0) A5
	// family 2 rotation 3: 7 -> 4 (cycle 1) A5
	// family 2 rotation 4: 6 -> 3 (cycle 1) A5
	// family 2 rotation 5: 5 -> 2 (cycle 1) A5
	// family 2 rotation 6: 4 -> 1 (cycle 1) A5
	// family 3 rotation 0: 2 -> 6 (cycle 0) A5
	// family 3 rotation 0: 3 -> 7 (cycle 0) A5
	// family 3 rotation 1: 1 -> 5 (cycle 0) A5
	// family 3 rotation 1: 2 -> 6 (cycle 0) A5
	// family 3 rotation 2: 1 -> 5 (cycle 0) A5
	// family 3 rotation 2: 7 -> 4 (cycle 1) A5
	// family 3 rotation 3: 6 -> 3 (cycle 1) A5
	// family 3 rotation 3: 7 -> 4 (cycle 1) A5
	// family 3 rotation 4: 5 -> 2 (cycle 1) A5
	// family 3 rotation 4: 6 -> 3 (cycle 1) A5
	// family 3 rotation 5: 4 -> 1 (cycle 1) A5
	// family 3 rotation 5: 5 -> 2 (cycle 1) A5
	// family 3 rotation 6: 3 -> 7 (cycle 0) A5
	// family 3 rotation 6: 4 -> 1 (cycle 1) A5
}
