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
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHarmonyVerticals(t *testing.T) {
	t.Parallel()

	exampleDir := requireHarmonyVerticalsExampleDir(t)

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
			name     string
			input    string
			location string
		}{
			{name: "missing_file"},
			{name: "invalid_xml", input: "<score-partwise>"},
			{
				name:     "different_note_after_the_tie",
				input:    harmonyVerticalsScore("E", "1", true, false),
				location: "MusicXML @3/8",
			},
			{
				name:     "missing_tie_changes_first_address_list",
				input:    harmonyVerticalsScore("F", "1", false, false),
				location: "MusicXML @0",
			},
			{
				name:     "both_parts_rest_at_start",
				input:    harmonyVerticalsScore("F", "1", false, true),
				location: "MusicXML @0",
			},
			{
				name:     "different_voice_label_with_same_notes",
				input:    harmonyVerticalsScore("F", "2", true, false),
				location: "MusicXML @0",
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
				if tc.location == "" {
					assert.True(t, harmonyVerticalsHasDiagnostic(diagnostics, "MusicXML", path),
						"expected a MusicXML diagnostic for %q: stdout=%q stderr=%q", path, stdout, stderr)
					return
				}
				assert.True(t, harmonyVerticalsHasDiagnostic(diagnostics, tc.location, ""),
					"expected a diagnostic explaining the failure at %s: stdout=%q stderr=%q", tc.location, stdout, stderr)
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

func requireHarmonyVerticalsExampleDir(t *testing.T) string {
	t.Helper()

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

	return exampleDir
}

func TestExampleRefusalDiagnostic(t *testing.T) {
	t.Parallel()

	const observation = "MusicXML @3/8 | C4 [P1/1/1/0,P1/1/1/1] | E4 [P2/1/1/1] | major third | Series II 5 | root C4"
	cases := []struct {
		name     string
		output   string
		location string
		path     string
		want     bool
	}{
		{name: "observation_and_unlocated_error", output: observation + "\nmismatch\n", location: "MusicXML @3/8"},
		{name: "location_without_reason", output: "MusicXML @3/8:\n", location: "MusicXML @3/8"},
		{name: "generic_error_label_without_reason", output: "error at MusicXML @3/8\n", location: "MusicXML @3/8"},
		{name: "different_position", output: "MusicXML @3/80: unexpected pitch\n", location: "MusicXML @3/8"},
		{name: "location_with_reason", output: observation + "\nMusicXML @3/8: unexpected pitch\n", location: "MusicXML @3/8", want: true},
		{name: "reason_before_location", output: "unexpected pitch (MusicXML @3/8)\n", location: "MusicXML @3/8", want: true},
		{name: "diagnostic_with_pipe", output: "MusicXML @3/8 | unexpected pitch\n", location: "MusicXML @3/8", want: true},
		{name: "path_on_another_line", output: "MusicXML: cannot read score\ninput.musicxml\n", location: "MusicXML", path: "input.musicxml"},
		{name: "path_in_import_diagnostic", output: "MusicXML: cannot read \"input.musicxml\"\n", location: "MusicXML", path: "input.musicxml", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, harmonyVerticalsHasDiagnostic(tc.output, tc.location, tc.path))
		})
	}
}

var harmonyVerticalsObservation = regexp.MustCompile(`^\s*(?:MusicXML|Go) @[0-9]+(?:/[0-9]+)? \| [^|]+ \| [^|]+ \| [^|]+ \| Series II [0-9]+ \| root `)

func harmonyVerticalsHasDiagnostic(output, location, path string) bool {
	marker := regexp.MustCompile(`\b` + regexp.QuoteMeta(location) + `(?:[[:space:]:;,|)\]–—]|\.$|$)`)
	for line := range strings.Lines(output) {
		match := marker.FindStringIndex(line)
		if match == nil || harmonyVerticalsObservation.MatchString(line) {
			continue
		}
		if path != "" {
			if strings.Contains(line, path) {
				return true
			}
			continue
		}
		explanation := line[:match[0]] + " " + line[match[1]:]
		for _, word := range strings.FieldsFunc(explanation, func(r rune) bool { return !unicode.IsLetter(r) }) {
			switch strings.ToLower(word) {
			case "error", "failure", "failed", "at":
			default:
				return true
			}
		}
	}
	return false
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
		{name: "letter_in_prerelease_identifier", root: filepath.Join(expectedParent, "musex@v0.50.1-01rc"), want: true},
		{name: "higher_major_incompatible", root: filepath.Join(expectedParent, "musex@v2.0.0+incompatible"), want: true},
		{name: "ordinary_checkout", root: filepath.Join(tmp, "musex")},
		{name: "same_name_outside_cache", root: filepath.Join(tmp, "mod-cache-other", "github.com", "go-muse", "musex@v0.50.0")},
		{name: "other_module_in_cache", root: filepath.Join(expectedParent, "musex-example@v0.50.0")},
		{name: "same_name_nested_in_cache", root: filepath.Join(expectedParent, "extra", "musex@v0.50.0")},
		{name: "nonversion_suffix", root: filepath.Join(expectedParent, "musex@checkout")},
		{name: "leading_zero_in_major", root: filepath.Join(expectedParent, "musex@v01.2.3")},
		{name: "leading_zero_in_minor", root: filepath.Join(expectedParent, "musex@v1.02.3")},
		{name: "leading_zero_in_patch", root: filepath.Join(expectedParent, "musex@v1.2.03")},
		{name: "leading_zero_in_numeric_prerelease", root: filepath.Join(expectedParent, "musex@v1.2.3-01")},
		{name: "higher_major_requires_module_suffix", root: filepath.Join(expectedParent, "musex@v2.0.0")},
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

const (
	harmonyVerticalsVersionNumber = `(?:0|[1-9][0-9]*)`
	// Go represents uppercase letters as ! followed by lowercase in cache paths.
	harmonyVerticalsPrereleaseID = `(?:0|[1-9][0-9]*|[0-9]*(?:[a-z-]|![a-z])(?:[0-9a-z-]|![a-z])*)`
)

var harmonyVerticalsModuleVersion = regexp.MustCompile(`^v` + harmonyVerticalsVersionNumber +
	`\.` + harmonyVerticalsVersionNumber + `\.` + harmonyVerticalsVersionNumber +
	`(?:-` + harmonyVerticalsPrereleaseID + `(?:\.` + harmonyVerticalsPrereleaseID + `)*)?(?:\+incompatible)?$`)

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
	if !ok || !harmonyVerticalsModuleVersion.MatchString(version) {
		return false, nil
	}
	major, _, _ := strings.Cut(version, ".")
	return major == "v0" || major == "v1" || strings.HasSuffix(version, "+incompatible"), nil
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
