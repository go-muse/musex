package problemsolving_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Guide prose is checked semantically with a small set of public API names and
// topic groups, allowing wording and Markdown structure to evolve.
func TestMultivoiceGuideExplainsTheContract(t *testing.T) {
	t.Parallel()
	root := guideRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "guide/packages/problemsolving/polyphony/voiceleading.md"))
	require.NoError(t, err)
	text := string(data)
	start := strings.Index(text, "FillVoices")
	require.NotEqual(t, -1, start, "guide must explain the public multivoice API")
	// Only the addition can satisfy the new contract, not an unrelated old section.
	text = text[start:]
	for _, name := range []string{"FillVoicesRequest", "VoiceDomain", "Fixed", "Candidates", "Expected", "System", "Distances", "Choices", "CandidateIndex", "MustFillVoices", "CompletionError", "ChordError", "FillVoice"} {
		assert.Contains(t, text, name)
	}
	lower := strings.ToLower(text)
	for _, group := range [][]string{
		{"finite"}, {"lowtohigh", "low to high", "bottom to top", "bass first", "bass-first"},
		{"crossing"}, {"spelling"}, {"distance"}, {"lexicograph", "lower free voice", "lower free place"},
		{"rank", "quality"}, {"empty", "no solution"}, {"error"},
		{"source"}, {"octave"},
	} {
		found := false
		for _, word := range group {
			found = found || strings.Contains(lower, word)
		}
		assert.True(t, found, "guide should discuss one of %v", group)
	}
	// The full program is linked and its five expected outputs are visible.
	var foundLink bool
	for _, link := range guideLink.FindAllStringSubmatch(text, -1) {
		if strings.Contains(link[2], "fill-voices/main.go") {
			guideTarget(t, root, filepath.Join(root, "guide/packages/problemsolving/polyphony"), link[2])
			foundLink = true
		}
	}
	assert.True(t, foundLink, "guide links to the full runnable example")
	for _, tc := range guideCases {
		if tc.slug == "fill-voices" {
			for _, line := range tc.result {
				assert.Contains(t, text, line)
			}
		}
	}
}
