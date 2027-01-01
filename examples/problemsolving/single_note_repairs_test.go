package problemsolving_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Only the reviewed SR-A10 markers have a fixed syntax. Prose and field
// order remain free, and all musical values come from IZ-C1/2/17.
var repairOutputMarker = regexp.MustCompile(`(?:^| )([a-z]+)=(\[[^]]*\]|[^ ]+)`)

func assertSingleNoteRepairExample(t *testing.T, output guideOutput) {
	t.Helper()
	assert.Equal(t, "single-note-repairs", output.Scenario)
	text := strings.Join(output.Result, "\n")
	for _, p := range []string{"C4", "G4", "D4", "A4", "B4", "E4"} {
		assert.Contains(t, text, p)
	}
	assert.Contains(t, text, "1/4")
	next := map[string]int{"all": 0, "fifths": 0}
	final := map[string]bool{}
	for _, line := range output.Result {
		fields := map[string]string{}
		for _, match := range repairOutputMarker.FindAllStringSubmatch(line, -1) {
			_, duplicate := fields[match[1]]
			require.False(t, duplicate, "duplicate marker %s", match[1])
			fields[match[1]] = match[2]
		}
		_, candidate := fields["index"]
		_, summary := fields["solutions"]
		if !candidate && !summary {
			continue
		}
		mode := fields["checks"]
		require.Contains(t, next, mode)
		if summary {
			require.False(t, candidate, "the final list has a separate line")
			assert.False(t, final[mode], "one final list per mode")
			assert.Equal(t, 5, next[mode], "all five rows precede the final list")
			want := "[1 4]"
			if mode == "fifths" {
				want = "[1 4 3]"
			}
			assert.Equal(t, want, fields["solutions"])
			final[mode] = true
			continue
		}
		require.False(t, final[mode], "candidate after the final list")
		index, err := strconv.Atoi(fields["index"])
		require.NoError(t, err)
		require.Equal(t, next[mode], index)
		require.Less(t, index, 5)
		next[mode]++
		assert.Regexp(t, `\b`+[]string{"A4", "B4", "B4", "C4", "E4"}[index]+`\b`, line)
		first := []int{0, 1, 1, 3, 4}[index]
		assert.Equal(t, strconv.Itoa(first), fields["first"])
		status := []string{"unchanged", "solution", "duplicate", "rejected", "solution"}[index]
		reasons := "[]"
		if index == 0 {
			reasons = "[no-change]"
		}
		if index == 3 {
			if mode == "all" {
				reasons = "[new-findings]"
			} else {
				status = "solution"
			}
		}
		assert.Equal(t, status, fields["status"])
		assert.Equal(t, reasons, fields["reasons"])
		if index == 0 || index == 2 {
			for _, field := range []string{"shift", "disappeared", "appeared", "retained"} {
				assert.NotContains(t, fields, field)
			}
			continue
		}
		shift, err := strconv.Atoi(fields["shift"])
		require.NoError(t, err)
		assert.Equal(t, map[int]int{1: 2, 3: -9, 4: -5}[index], shift)
		for key, want := range map[string]int{"disappeared": 1, "appeared": 0, "retained": 0} {
			if key == "appeared" && index == 3 && mode == "all" {
				want = 1
			}
			actual, err := strconv.Atoi(fields[key])
			require.NoError(t, err)
			assert.Equal(t, want, actual, key)
		}
	}
	assert.Equal(t, map[string]int{"all": 5, "fifths": 5}, next)
	assert.Equal(t, map[string]bool{"all": true, "fifths": true}, final)
	root := guideRoot(t)
	readme, err := os.ReadFile(filepath.Join(root, "examples/problemsolving/single-note-repairs/README.md"))
	require.NoError(t, err)
	var documented []string
	for _, block := range regexp.MustCompile("(?s)```json\\s*(.*?)```").FindAllStringSubmatch(string(readme), -1) {
		if expected, err := decodeGuideOutput([]byte(block[1])); err == nil && expected.Scenario == output.Scenario {
			documented = append(documented, expected.Result...)
		}
	}
	for _, line := range output.Result {
		assert.True(t, strings.Contains(string(readme), line) || slices.Contains(documented, line), "the README must include each expected output line")
	}
}

func TestSingleNoteRepairsGuideLinks(t *testing.T) {
	t.Parallel()
	root := guideRoot(t)
	for _, path := range []string{"guide/packages/problemsolving/README.md", "guide/packages/problemsolving/polyphony/voiceleading.md"} {
		data, err := os.ReadFile(filepath.Join(root, path))
		require.NoError(t, err)
		assert.True(t, strings.Contains(string(data), "single-note-repairs"), "%s must link to the example", path)
		for _, link := range guideLink.FindAllStringSubmatch(string(data), -1) {
			if strings.Contains(link[2], "single-note-repairs") {
				guideTarget(t, root, filepath.Dir(filepath.Join(root, path)), link[2])
			}
		}
	}
	readme, err := os.ReadFile(filepath.Join(root, "examples/problemsolving/single-note-repairs/README.md"))
	require.NoError(t, err)
	assert.Contains(t, string(readme), "go run ./examples/problemsolving/single-note-repairs")
}
