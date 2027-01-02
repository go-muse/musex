package problemsolving_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/url"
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

var guideLink = regexp.MustCompile(`\[([^\]]*)\]\(([^)]+)\)`)
var guideSeparator = regexp.MustCompile(`^:?-+:?$`)

func guideRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(root, "go.mod"))
	require.NoError(t, err, "tests run from examples/problemsolving in the root module")
	return root
}

func guideCells(line string) []string {
	parts := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func guideLabel(text string) string {
	text = guideLink.ReplaceAllString(text, "$1")
	text = strings.ReplaceAll(text, "**", "")
	return strings.ReplaceAll(text, "`", "")
}

// Only link metadata is inspected. In particular this helper never opens
// a linked main.go, keeping program authorship independent of the oracle.
func guideTarget(t *testing.T, root, base, target string) {
	t.Helper()
	parsed, err := url.Parse(target)
	require.NoError(t, err)
	require.Empty(t, parsed.Scheme, "link must be relative: %s", target)
	require.Empty(t, parsed.Host)
	require.Empty(t, parsed.RawQuery)
	require.Empty(t, parsed.Fragment, "the table links to whole files")
	require.NotEmpty(t, parsed.Path)
	require.False(t, filepath.IsAbs(parsed.Path))
	require.NotContains(t, parsed.Path, `\`)
	path := filepath.Join(base, filepath.FromSlash(parsed.Path))
	rel, err := filepath.Rel(root, path)
	require.NoError(t, err)
	require.False(t, rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)), "link escapes checkout")
	require.False(t, rel == "docs" || strings.HasPrefix(rel, "docs"+string(filepath.Separator)), "link uses private materials")
	real, err := filepath.EvalSymlinks(path)
	require.NoError(t, err, "link target %s", target)
	realRel, err := filepath.Rel(root, real)
	require.NoError(t, err)
	require.False(t, realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)))
	require.False(t, realRel == "docs" || strings.HasPrefix(realRel, "docs"+string(filepath.Separator)))
	info, err := os.Stat(real)
	require.NoError(t, err)
	assert.True(t, info.Mode().IsRegular(), "link must identify a file")
}

func TestProblemSolvingGuideTable(t *testing.T) {
	t.Parallel()
	root := guideRoot(t)
	base := filepath.Join(root, "guide", "packages", "problemsolving")
	content, err := os.ReadFile(filepath.Join(base, "README.md"))
	require.NoError(t, err, "the public three-column guide must exist")
	text := string(content)
	for _, private := range []string{"/Users/", "file://", "docs/", "domain-raw/", "_donotread/"} {
		assert.NotContains(t, text, private)
	}
	lines := strings.Split(text, "\n")
	header := -1
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		cells := guideCells(line)
		if len(cells) > 0 && cells[0] == "Направление" {
			require.Equal(t, -1, header, "one questions table")
			require.Equal(t, []string{"Направление", "Подраздел — класс задач", "Задачи композитора"}, cells)
			header = i
		}
	}
	require.NotEqual(t, -1, header, "expected table header")
	require.Less(t, header+1, len(lines))
	separator := guideCells(lines[header+1])
	require.Len(t, separator, 3)
	for _, cell := range separator {
		require.Regexp(t, guideSeparator, cell)
	}
	var rows [][]string
	for _, line := range lines[header+2:] {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			break
		}
		cells := guideCells(line)
		require.Len(t, cells, 3, "one question and exactly three columns")
		rows = append(rows, cells)
	}
	require.Len(t, rows, 44)
	direction, group := "", ""
	solved, planned := 0, 0
	for i, want := range guideCases {
		t.Run(fmt.Sprintf("question-%02d", i+1), func(t *testing.T) {
			row := rows[i]
			if row[0] != "" {
				direction = row[0]
			}
			if row[1] != "" {
				group = guideLabel(row[1])
			}
			assert.Equal(t, want.direction, direction)
			assert.Equal(t, want.group, group)
			if row[1] != "" {
				links := guideLink.FindAllStringSubmatch(row[1], -1)
				require.Len(t, links, 1, "class must link to its package guide")
				assert.Equal(t, want.classPath, links[0][2])
				guideTarget(t, root, base, links[0][2])
			}
			if want.slug == "" {
				planned++
				assert.Equal(t, "☐ "+want.question, row[2], "planned rows contain only the unchecked question")
			} else {
				solved++
				target := "../../../examples/problemsolving/" + want.slug + "/main.go"
				expected := "☑ " + want.question + "<br>[Полный пример](" + target + ")"
				if want.slug == "score-finding-diff" {
					expected += "<br>[Голосоведение](polyphony/voiceleading.md)"
					guideTarget(t, root, base, "polyphony/voiceleading.md")
				}
				if want.slug == "compare-harmonizations" {
					explanation := "../../../examples/problemsolving/compare-harmonizations/README.md"
					expected += "<br>[Пояснение](" + explanation + ")"
					links := guideLink.FindAllStringSubmatch(row[2], -1)
					require.Len(t, links, 2)
					assert.Equal(t, target, links[0][2])
					assert.Equal(t, explanation, links[1][2])
					guideTarget(t, root, base, explanation)
				}
				assert.Equal(t, expected, row[2])
				guideTarget(t, root, base, target)
			}
		})
	}
	assert.Equal(t, 39, solved)
	assert.Equal(t, 5, planned)
	for _, link := range guideLink.FindAllStringSubmatch(text, -1) {
		guideTarget(t, root, base, link[2])
	}
}

type guideOutput struct {
	Scenario string   `json:"scenario"`
	Result   []string `json:"result"`
}

func decodeGuideOutput(data []byte) (guideOutput, error) {
	var output guideOutput
	if err := json.Unmarshal(data, &output, json.RejectUnknownMembers(true)); err != nil {
		return guideOutput{}, err
	}
	if output.Scenario == "" || len(output.Result) == 0 {
		return guideOutput{}, fmt.Errorf("scenario and nonempty result are required")
	}
	return output, nil
}

func TestProblemSolvingExamples(t *testing.T) {
	root := guideRoot(t)
	// No parallel subtests: the commands intentionally compile and
	// run in sequence. Parent race instrumentation does not instrument go run.
	for _, tc := range guideCases {
		if tc.slug == "" {
			continue
		}
		t.Run(tc.slug, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "go", "run", "-mod=readonly", "./examples/problemsolving/"+tc.slug)
			cmd.Dir = root
			for _, entry := range os.Environ() {
				if !strings.HasPrefix(entry, "GOWORK=") {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			cmd.Env = append(cmd.Env, "GOWORK=off")
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			require.NoError(t, err, "go run %s: %s", tc.slug, stderr.String())
			require.NoError(t, ctx.Err())
			assert.Empty(t, stderr.String())
			actual, err := decodeGuideOutput(stdout.Bytes())
			require.NoError(t, err, "stdout: %s", stdout.String())
			assert.Equal(t, tc.slug, actual.Scenario)
			if tc.slug == "single-note-repairs" {
				assertSingleNoteRepairExample(t, actual)
			} else {
				assert.Equal(t, tc.result, actual.Result)
			}
			for _, name := range []string{"go.mod", "go.sum"} {
				_, err := os.Stat(filepath.Join(root, "examples", "problemsolving", tc.slug, name))
				assert.ErrorIs(t, err, os.ErrNotExist, "examples must use the root module")
			}
		})
	}
}

func TestGuideOutputRejectsInvalidProtocol(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		`null`, `{}`, `[]`, `{"scenario":null,"result":["ok"]}`, `{"scenario":"x","result":null}`,
		`{"scenario":"x","result":[]}`, `{"scenario":42,"result":["ok"]}`, `{"scenario":"x","result":[42]}`,
		`{"scenario":"x","result":["ok"],"extra":true}`, `{"scenario":"x","scenario":"y","result":["ok"]}`,
		`{"scenario":"x","result":["ok"]} {}`, `{"scenario":"x","result":["ok"]} trailing`,
	} {
		t.Run(text, func(t *testing.T) { t.Parallel(); _, err := decodeGuideOutput([]byte(text)); assert.Error(t, err) })
	}
	output, err := decodeGuideOutput([]byte(" \n{\"result\":[\"line one\",\"line two\"],\"scenario\":\"x\"}\n"))
	require.NoError(t, err)
	assert.Equal(t, "x", output.Scenario)
	assert.Equal(t, []string{"line one", "line two"}, output.Result)
}
