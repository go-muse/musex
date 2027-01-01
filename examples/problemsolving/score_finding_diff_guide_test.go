package problemsolving_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// NR-C5 and NR-C13, fixed before the example implementation.
// pN/vN are ordinal labels, not the opaque PartID/VoiceID values.
// Bars start at 1; event and note indices start at 0.
var scoreFindingDiffOutput = []string{
	"split change voice=0: A4->E4 [1/4,1/2); before=p1/v1/1/1/0; after=p1/v1/1/1/0",
	"split disappeared crossing pair=0,1 [1/4,1/2); A4/F4; region=[0,3/4)",
	"split appeared overlap lower-above-previous-upper pair=0,1 1/4->1/2; E4/F4 -> B4/F4",
	"split retained crossing pair=0,1 [0,1/4); G4/F4 -> G4/F4; region=[0,3/4) -> [0,1/4)",
	"split retained crossing pair=0,1 [1/2,3/4); B4/F4 -> B4/F4; region=[0,3/4) -> [1/2,3/4)",
	"tie change voice=0: C4->E4 [0,1/2); before=p1/v1/1/0/0,p1/v1/2/0/0; after=p1/v1/1/0/0,p1/v1/2/0/0",
	"tie disappeared fifths pair=0,1 0->1/2; C4/G4 -> D4/A4",
	"tie sources at 0: lower=C4 [0,1/2) p1/v1/1/0/0,p1/v1/2/0/0; upper=G4 [0,1/2) p2/v1/1/0/0,p2/v1/2/0/0",
}

func TestScoreFindingDiffTutorial(t *testing.T) {
	t.Parallel()
	root := guideRoot(t)
	// Read public prose and output, never the independent program source.
	contents, err := os.ReadFile(filepath.Join(root, "examples/problemsolving/score-finding-diff/README.md"))
	require.NoError(t, err)
	text := string(contents)
	assert.Contains(t, text, "go run ./examples/problemsolving/score-finding-diff")
	for _, line := range scoreFindingDiffOutput {
		assert.Contains(t, text, line, "the full expected output must be available")
	}
	for _, private := range []string{"/Users/", "docs/tasks/", "domain-raw/", "_donotread/"} {
		assert.NotContains(t, text, private)
	}
	contents, err = os.ReadFile(filepath.Join(root, "guide/packages/problemsolving/polyphony/voiceleading.md"))
	require.NoError(t, err)
	text = string(contents)
	for _, term := range []string{"CompareScoreFindings", "CompareScoreFifths", "Checks", "Compound", "Unisons", "ErrIncomparable", "score-finding-diff"} {
		assert.Contains(t, text, term)
	}
}
