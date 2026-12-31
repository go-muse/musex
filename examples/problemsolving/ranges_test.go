package problemsolving_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// RD-10/CR-T8: the executable protocol is exercised by the existing shared
// go-run harness using the six new analytical expectations in guideCases.
func TestRangeGuideExplainsTheContract(t *testing.T) {
	t.Parallel()
	root := guideRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "guide/packages/problemsolving/polyphony/voiceleading.md"))
	require.NoError(t, err)
	text := string(data)
	start := strings.Index(text, "FillVoicesInRanges")
	require.NotEqual(t, -1, start)
	text = text[start:]
	for _, name := range []string{"FillVoicesInRangesRequest", "VoiceRange", "Range", "Fixed", "Note", "Chord", "System", "Distances", "Choices", "CandidateIndex", "MustFillVoicesInRanges", "VoiceRangeError", "CompletionError", "FillVoices"} {
		assert.Contains(t, text, name)
	}
	lower := strings.ToLower(text)
	for _, group := range [][]string{
		{"inclusive"}, {"spelling"}, {"crossing"}, {"distance"}, {"source"}, {"correction", "cents"}, {"empty", "no solution"},
		{"lexicograph", "lower free voice", "lower free place"}, {"deduplic", "duplicates"}, {"maxint"}, {"combinator", "exponential", "product"},
		{"error"}, {"octave"}, {"candidate"},
	} {
		found := false
		for _, word := range group {
			found = found || strings.Contains(lower, word)
		}
		assert.True(t, found, "guide should discuss one of %v", group)
	}
	found := false
	for _, link := range guideLink.FindAllStringSubmatch(text, -1) {
		if strings.Contains(link[2], "fill-voices-in-ranges/main.go") {
			guideTarget(t, root, filepath.Join(root, "guide/packages/problemsolving/polyphony"), link[2])
			found = true
		}
	}
	assert.True(t, found, "guide must link the complete program")
	for _, tc := range guideCases {
		if tc.slug == "fill-voices-in-ranges" {
			for _, line := range tc.result {
				assert.Contains(t, text, line)
			}
		}
	}
}
