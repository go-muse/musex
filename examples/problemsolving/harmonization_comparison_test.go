package problemsolving_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// SG-C1 and the reviewed output protocol are the only numerical oracle.
// Generate the twelve explicit contribution lines from the independently
// specified single pair, without calling the operation under test.
func harmonizationComparisonOutput() []string {
	out := []string{}
	for _, row := range []struct {
		id, summary string
		transitions []string
		distances   []int
		finding     bool
	}{
		{"A", "variant=A movement=20 findings=1 sonance=5.000 delta=(0,0,0.000)", []string{"transition=0->1 total=4 moves=[2 2]", "transition=1->2 total=16 moves=[-7 -9]"}, []int{7, 7, 5}, true},
		{"B", "variant=B movement=12 findings=0 sonance=4.000 delta=(-8,-1,-1.000)", []string{"transition=0->1 total=8 moves=[-3 -5]", "transition=1->2 total=4 moves=[-2 -2]"}, []int{7, 5, 5}, false},
	} {
		out = append(out, row.summary)
		out = append(out, row.transitions...)
		if row.finding {
			out = append(out, "finding=1 positions=0->1 pair=(0,1) direction=0")
		}
		for p, distance := range row.distances {
			score := 1.
			if distance == 7 {
				score = 2
			}
			out = append(out, fmt.Sprintf("position=%d sonance=%.3f", p, score))
			for d := range 12 {
				weight := 0.
				if d == 5 {
					weight = 1
				}
				if d == 7 {
					weight = 2
				}
				count := 0
				if d == distance {
					count = 1
				}
				out = append(out, fmt.Sprintf("contribution=%d count=%d weight=%.3f value=%.3f", d, count, weight, float64(count)*weight))
			}
		}
	}
	return out
}

func TestHarmonizationComparisonGuideMaterials(t *testing.T) {
	t.Parallel()
	root := guideRoot(t)
	readme, err := os.ReadFile(filepath.Join(root, "examples/problemsolving/compare-harmonizations/README.md"))
	require.NoError(t, err)
	text := string(readme)
	// Flags and an environment prefix may accompany the required command.
	// Exact JSON output is checked by the executable guide harness, rather
	// than requiring the README to repeat all 85 output lines.
	assert.Regexp(t, "(?m)\\bgo[ \\t]+run[ \\t]+[^;\\r\\n&|`]*\\./examples/problemsolving/compare-harmonizations(?:[ \\t\\r\\n`]|$)", text)
	chapter, err := os.ReadFile(filepath.Join(root, "guide/packages/problemsolving/polyphony/voiceleading.md"))
	require.NoError(t, err)
	content := string(chapter)
	assert.Contains(t, content, "compare-harmonizations")
	for _, link := range guideLink.FindAllStringSubmatch(content, -1) {
		if strings.Contains(link[2], "compare-harmonizations") {
			guideTarget(t, root, filepath.Join(root, "guide/packages/problemsolving/polyphony"), link[2])
		}
	}
	// Exact output and link contracts are executable checks. The review of
	// the explanatory prose covers equal weighting, pins, error handling,
	// ownership and the absence of a combined ranking without prescribing
	// a language, paragraph layout or particular wording here.
	assert.Contains(t, content, "CompareHarmonizations")
	for _, private := range []string{"/Users/", "file://", "docs/", "domain-raw/", "_donotread/"} {
		assert.NotContains(t, text, private)
	}
}
