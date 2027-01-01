package problemsolving_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The shared guide harness runs the complete JSON example and checks all five
// analytically derived lines registered before the example implementation.
func TestMinimumMovementGuideExplainsTheContract(t *testing.T) {
	t.Parallel()
	root := guideRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "guide/packages/problemsolving/polyphony/voiceleading.md"))
	require.NoError(t, err)
	text := string(data)
	start := strings.Index(text, "FindMinimumMovementChain")
	require.NotEqual(t, -1, start)
	text = text[start:]
	for _, name := range []string{"MinimumMovementResult", "MustFindMinimumMovementChain", "ChordChainRequest", "FindChordChains", "HasOtherMinimum", "Total", "Chain", "ErrChainCostOutOfRange", "ChainChordError", "ChainConnectionError"} {
		assert.Contains(t, text, name)
	}
	lower := strings.ToLower(text)
	for _, group := range [][]string{{"global"}, {"step", "semitone"}, {"transition"}, {"voice"}, {"lexicograph"}, {"duplicate", "deduplic"}, {"nil", "no solution"}, {"zero", "0"}, {"source"}, {"ownership", "own", "independent"}, {"overflow", "maxint", "range"}, {"artistic", "quality"}, {"condition", "constraint"}, {"ready", "supplied", "given", "finite"}} {
		found := false
		for _, word := range group {
			found = found || strings.Contains(lower, word)
		}
		assert.True(t, found, "guide should discuss one of %v", group)
	}
	found := false
	for _, link := range guideLink.FindAllStringSubmatch(text, -1) {
		if strings.Contains(link[2], "minimum-movement/main.go") {
			guideTarget(t, root, filepath.Join(root, "guide/packages/problemsolving/polyphony"), link[2])
			found = true
		}
	}
	assert.True(t, found, "guide must link the complete program")
	for _, tc := range guideCases {
		if tc.slug == "minimum-movement" {
			for _, line := range tc.result {
				assert.Contains(t, text, line)
			}
		}
	}
}
