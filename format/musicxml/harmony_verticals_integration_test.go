package musicxml_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHarmonyVerticals(t *testing.T) {
	t.Parallel()

	root, err := filepath.Abs("../..")
	require.NoError(t, err)
	exampleDir := filepath.Join(root, "examples", "harmony-verticals")
	info, err := os.Stat(exampleDir)
	if errors.Is(err, os.ErrNotExist) {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		modCache, envErr := exec.CommandContext(ctx, "go", "env", "GOMODCACHE").Output()
		require.NoError(t, envErr, "locating the Go module cache")
		cacheDir := strings.TrimSpace(string(modCache))
		require.NotEmpty(t, cacheDir, "go env GOMODCACHE returned no path")
		inCache, cacheErr := harmonyVerticalsInModuleCache(root, cacheDir)
		require.NoError(t, cacheErr, "determining the provenance of the MuseX module")
		if inCache {
			t.Skip("the Go module ZIP excludes the nested harmony-verticals example")
		}
	}
	require.NoError(t, err, "locating the example module")
	require.True(t, info.IsDir(), "%s must be a directory", exampleDir)

	binary := filepath.Join(t.TempDir(), "harmony-verticals.exe")
	buildContext, cancelBuild := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancelBuild()
	build := exec.CommandContext(buildContext, "go", "build", "-mod=readonly", "-o", binary, ".")
	build.Dir = exampleDir
	build.Env = append(build.Environ(), "GOWORK=off")
	buildOutput, err := build.CombinedOutput()
	require.NoError(t, err, "building the example: %s", buildOutput)

	t.Run("accepted_inputs", func(t *testing.T) {
		t.Parallel()

		want := []string{
			"MusicXML @0 | C4 [P1/1/1/0,P1/1/1/1] | G4 [P2/1/1/0] | perfect fifth | Series II 3 | root C4",
			"MusicXML @3/8 | C4 [P1/1/1/0,P1/1/1/1] | F4 [P2/1/1/1] | perfect fourth | Series II 4 | root F4",
			"Go @0 | C4 [P1/1/1/0,P1/1/1/1] | G4 [P2/1/1/0] | perfect fifth | Series II 3 | root C4",
			"Go @3/8 | C4 [P1/1/1/0,P1/1/1/1] | F4 [P2/1/1/1] | perfect fourth | Series II 4 | root F4",
			"OK",
		}
		cases := []struct {
			name  string
			input string
		}{
			{name: "included_fragment"},
			{name: "equivalent_xml", input: harmonyVerticalsScore("F", "1", true, false)},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				path := "fragment.musicxml"
				if tc.input != "" {
					path = filepath.Join(t.TempDir(), "equivalent.musicxml")
					require.NoError(t, os.WriteFile(path, []byte(tc.input), 0o600))
				}
				stdout, stderr, err := runHarmonyVerticalsExample(t, exampleDir, binary, path)
				require.NoError(t, err, "running the example: stdout=%q stderr=%q", stdout, stderr)
				assert.Empty(t, stderr)
				assert.Equal(t, want, harmonyVerticalsOutputLines(stdout))
			})
		}
	})

	t.Run("rejected_inputs", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name       string
			input      string
			diagnostic string
			withPath   bool
		}{
			{name: "missing_file", diagnostic: "MusicXML", withPath: true},
			{name: "invalid_xml", input: "<score-partwise>", diagnostic: "MusicXML", withPath: true},
			{
				name:       "different_note_after_the_tie",
				input:      harmonyVerticalsScore("E", "1", true, false),
				diagnostic: "MusicXML @3/8",
			},
			{
				name:       "missing_tie_changes_first_address_list",
				input:      harmonyVerticalsScore("F", "1", false, false),
				diagnostic: "MusicXML @0",
			},
			{
				name:       "both_parts_rest_at_start",
				input:      harmonyVerticalsScore("F", "1", false, true),
				diagnostic: "MusicXML @0",
			},
			{
				name:       "different_voice_label_with_same_notes",
				input:      harmonyVerticalsScore("F", "2", true, false),
				diagnostic: "MusicXML @0",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				path := filepath.Join(t.TempDir(), "input.musicxml")
				if tc.input != "" {
					require.NoError(t, os.WriteFile(path, []byte(tc.input), 0o600))
				}
				stdout, stderr := requireHarmonyVerticalsRefusal(t, exampleDir, binary, path)
				diagnostics := stdout + "\n" + stderr
				assert.Contains(t, diagnostics, tc.diagnostic)
				if tc.withPath {
					assert.Contains(t, diagnostics, path)
				}
			})
		}
	})

	t.Run("wrong_argument_count", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			args []string
		}{
			{name: "no_arguments"},
			{name: "two_arguments", args: []string{"fragment.musicxml", "extra"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				_, stderr := requireHarmonyVerticalsRefusal(t, exampleDir, binary, tc.args...)
				assert.Contains(t, stderr, "usage")
			})
		}
	})
}

func TestExampleModuleCachePath(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	modCache := filepath.Join(tmp, "mod-cache")
	expectedParent := filepath.Join(modCache, "github.com", "go-muse")
	cases := []struct {
		name string
		root string
		want bool
	}{
		{name: "downloaded_version", root: filepath.Join(expectedParent, "musex@v0.50.0"), want: true},
		{name: "downloaded_pseudo_version", root: filepath.Join(expectedParent, "musex@v0.50.1-0.20261203000000-0123456789ab"), want: true},
		{name: "escaped_prerelease", root: filepath.Join(expectedParent, "musex@v0.50.1-!r!c.1"), want: true},
		{name: "ordinary_checkout", root: filepath.Join(tmp, "musex")},
		{name: "same_name_outside_cache", root: filepath.Join(tmp, "mod-cache-other", "github.com", "go-muse", "musex@v0.50.0")},
		{name: "other_module_in_cache", root: filepath.Join(expectedParent, "musex-example@v0.50.0")},
		{name: "same_name_nested_in_cache", root: filepath.Join(expectedParent, "extra", "musex@v0.50.0")},
		{name: "nonversion_suffix", root: filepath.Join(expectedParent, "musex@checkout")},
	}
	require.NoError(t, os.MkdirAll(modCache, 0o700))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.NoError(t, os.MkdirAll(tc.root, 0o700))
			got, err := harmonyVerticalsInModuleCache(tc.root, modCache)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// Go escapes uppercase letters in a cached version as ! followed by lowercase.
var harmonyVerticalsModuleVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(?:-(?:[0-9a-z-]|![a-z])+(?:\.(?:[0-9a-z-]|![a-z])+)*)?(?:\+incompatible)?$`)

func harmonyVerticalsInModuleCache(root, modCache string) (bool, error) {
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false, err
	}
	canonicalCache, err := filepath.EvalSymlinks(modCache)
	if err != nil {
		return false, err
	}
	expectedParent := filepath.Join(canonicalCache, "github.com", "go-muse")
	if filepath.Dir(canonicalRoot) != expectedParent {
		return false, nil
	}
	version, ok := strings.CutPrefix(filepath.Base(canonicalRoot), "musex@")
	return ok && harmonyVerticalsModuleVersion.MatchString(version), nil
}

func runHarmonyVerticalsExample(t *testing.T, dir, binary string, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = dir
	var outBuffer, errBuffer bytes.Buffer
	cmd.Stdout = &outBuffer
	cmd.Stderr = &errBuffer
	err = cmd.Run()
	require.NoError(t, ctx.Err(), "waiting for the example to finish")
	return outBuffer.String(), errBuffer.String(), err
}

func requireHarmonyVerticalsRefusal(t *testing.T, dir, binary string, args ...string) (stdout, stderr string) {
	t.Helper()

	stdout, stderr, err := runHarmonyVerticalsExample(t, dir, binary, args...)
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr, "expected the example to reject the input: stdout=%q stderr=%q", stdout, stderr)
	assert.Positive(t, exitErr.ExitCode(), "expected an ordinary failure exit")
	assert.NotContains(t, harmonyVerticalsOutputLines(stdout), "OK")
	assert.NotContains(t, harmonyVerticalsOutputLines(stderr), "OK")
	return stdout, stderr
}

func harmonyVerticalsOutputLines(output string) []string {
	return strings.Split(strings.TrimSuffix(output, "\n"), "\n")
}

func harmonyVerticalsScore(lastStep, secondVoice string, tied, startsWithRests bool) string {
	firstC, secondC := harmonyVerticalsPitch("C"), harmonyVerticalsPitch("C")
	firstG := harmonyVerticalsPitch("G")
	var tieStart, tieStop string
	if tied {
		tieStart, tieStop = `<tie type="start"/>`, `<tie type="stop"/>`
	}
	if startsWithRests {
		firstC, firstG = "<rest/>", "<rest/>"
	}
	const score = `<?xml version="1.0" encoding="UTF-8"?>
<score-partwise version="4.0">
  <part-list>
    <score-part id="P1"><part-name>First</part-name></score-part>
    <score-part id="P2"><part-name>Second</part-name></score-part>
  </part-list>
  %s
  %s
</score-partwise>
`
	return fmt.Sprintf(score,
		harmonyVerticalsPart("P1", "1", firstC, secondC, tieStart, tieStop),
		harmonyVerticalsPart("P2", secondVoice, firstG, harmonyVerticalsPitch(lastStep), "", ""),
	)
}

func harmonyVerticalsPitch(step string) string {
	return fmt.Sprintf("<pitch><step>%s</step><octave>4</octave></pitch>", step)
}

func harmonyVerticalsPart(id, voice, first, second, firstTie, secondTie string) string {
	const part = `<part id="%s">
    <measure number="1">
      <attributes><divisions>1</divisions><time><beats>2</beats><beat-type>4</beat-type></time></attributes>
      <note>%s<duration>1</duration>%s<voice>%s</voice><type>quarter</type></note>
      <note>%s<duration>1</duration>%s<voice>%s</voice><type>quarter</type></note>
    </measure>
  </part>`
	return fmt.Sprintf(part, id, first, firstTie, voice, second, secondTie, voice)
}
