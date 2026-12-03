package musicxml_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChordSymbolsExample(t *testing.T) {
	t.Parallel()

	exampleDir := requireHarmonyVerticalsExampleDir(t)
	binary := filepath.Join(t.TempDir(), "chord-symbols.exe")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", binary, "./cmd/chord-symbols")
	build.Dir = exampleDir
	build.Env = append(build.Environ(), "GOWORK=off")
	output, err := build.CombinedOutput()
	require.NoError(t, err, "building the chord-symbols example: %s", output)

	const offset = `<offset>2</offset>`
	exact := chordMark("", cRoot, "major", eBass, offset)
	different := chordMark("", cRoot, "major", gBass, offset)
	empty := chordMark("", cRoot, "none")
	for _, tc := range []struct {
		name  string
		marks []string
		want  []string
	}{
		{"exact", []string{exact}, []string{"1/1/1 C/E exact"}},
		{"different", []string{different}, []string{"1/1/1 C/E different"}},
		{"document_order_and_unavailable_symbol", []string{different, exact, empty},
			[]string{"1/1/1 C/E different", "1/1/2 C/E exact", "1/1/3 - unavailable"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			content := chordSymbolControl(tc.marks...).partwise()
			path := writeFile(t, "independent-control.musicxml", []byte(content))
			stdout, stderr, err := runHarmonyVerticalsExample(t, exampleDir, binary, path)
			require.NoError(t, err, "stdout=%q stderr=%q", stdout, stderr)
			assert.Empty(t, stderr)
			assert.Equal(t, tc.want, harmonyVerticalsOutputLines(stdout))
		})
	}
	t.Run("unreadable_file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "missing.musicxml")
		stdout, stderr := requireHarmonyVerticalsRefusal(t, exampleDir, binary, path)
		assert.Empty(t, stdout)
		assert.NotEmpty(t, stderr)
	})
}
