package musicxml_test

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func perf17Direction(body string) string {
	return `<direction><direction-type>` + body + `</direction-type></direction>`
}
func perf17Bar(items ...any) xmeasure {
	return meas("1", append([]any{attributes(divisions("4"), timeSig("4", "4"))}, items...)...)
}
func perf17Note(id, attrs, body string) string {
	return strings.TrimSuffix(form15Note(id).withAttrs(attrs).String(), "</note>") + body + `</note>`
}
func perf17Read(t *testing.T, f xdoc, tw bool, opts ...musicxml.Option) (*musicxml.Result, musicxml.PerformanceNotationData) {
	t.Helper()
	r := notationImport(t, f, tw, opts...)
	d, e := r.Notation.PerformanceNotation(notationID(t, r.Notation, "P1"))
	require.NoError(t, e)
	return r, d
}
func perf17Kinds(d musicxml.PerformanceNotationData, kind string) []musicxml.PerformanceDeclaration {
	var out []musicxml.PerformanceDeclaration
	for _, v := range d.Declarations {
		if v.Kind == kind {
			out = append(out, v)
		}
	}
	return out
}
func perf17Only(t *testing.T, d musicxml.PerformanceNotationData, kind string) musicxml.PerformanceDeclaration {
	t.Helper()
	rows := perf17Kinds(d, kind)
	require.Len(t, rows, 1, kind)
	return rows[0]
}
func perf17Field(t *testing.T, d musicxml.PerformanceDeclaration, name string) musicxml.PerformanceField {
	t.Helper()
	for _, f := range d.Fields {
		if f.Name == name {
			return f
		}
	}
	require.FailNow(t, "missing performance field", "%s %s", d.Kind, name)
	return musicxml.PerformanceField{}
}
func perf17Slot(t *testing.T, slots []musicxml.PlaybackSlot, name string) musicxml.PlaybackSlot {
	t.Helper()
	for _, s := range slots {
		if s.Parameter == name {
			return s
		}
	}
	require.FailNow(t, "missing playback slot", name)
	return musicxml.PlaybackSlot{}
}
func perf17Context(t *testing.T, n *musicxml.Notation, note string) musicxml.PlaybackContext {
	t.Helper()
	c, e := n.SourcePlayback(musicxml.PlaybackQuery{Part: notationID(t, n, "P1"), Note: notationID(t, n, note)})
	require.NoError(t, e)
	assert.Equal(t, "source", c.Mode)
	return c
}
func perf17Number(t *testing.T, v *musicxml.PerformanceValue, n, d int, unit string) {
	t.Helper()
	require.NotNil(t, v)
	assert.Equal(t, "number", v.Kind)
	assert.Equal(t, unit, v.Unit)
	tempo16Fraction(t, v.Number, n, d)
}
func perf17Flag(t *testing.T, v *musicxml.PerformanceValue, want bool) {
	t.Helper()
	require.NotNil(t, v)
	assert.Equal(t, "flag", v.Kind)
	require.NotNil(t, v.Flag)
	assert.Equal(t, want, *v.Flag)
}
func perf17Text(t *testing.T, v *musicxml.PerformanceValue, kind, text string) {
	t.Helper()
	require.NotNil(t, v)
	assert.Equal(t, kind, v.Kind)
	assert.Equal(t, text, v.Text)
}
func perf17Status(t *testing.T, s musicxml.FormStatus, res score.StructureResolution, reason string) {
	t.Helper()
	assert.Equal(t, res, s.Resolution)
	assert.Equal(t, reason, s.Reason)
}
func perf17Point(t *testing.T, n *musicxml.Notation, offset *fraction.Fraction) musicxml.PlaybackQuery {
	t.Helper()
	f, e := n.Form(notationID(t, n, "P1"))
	require.NoError(t, e)
	return musicxml.PlaybackQuery{Part: f.Part, At: new(tempo16Boundary(f, 0, "point", offset))}
}
func perf17EvidenceIDs(es []musicxml.PlaybackEvidence) []score.StructureID {
	out := make([]score.StructureID, 0, len(es))
	for _, e := range es {
		out = append(out, e.Node)
	}
	return out
}
func perf17CheckIdentity(t *testing.T, n *musicxml.Notation, d musicxml.PerformanceNotationData) {
	t.Helper()
	seen := map[score.StructureID]bool{}
	src, e := n.Sources()
	require.NoError(t, e)
	order := map[score.StructureID]int{}
	for i, s := range src {
		order[s.Node] = i
	}
	last := -1
	for _, v := range d.Declarations {
		require.NotZero(t, v.Node)
		assert.False(t, seen[v.Node])
		seen[v.Node] = true
		i, ok := order[v.Node]
		require.True(t, ok)
		assert.Greater(t, i, last)
		last = i
		assert.Equal(t, d.Part, v.Part)
		_, ok, e := n.Source(v.Parent)
		require.NoError(t, e)
		assert.True(t, ok, "parent %d", v.Parent)
		same, e := n.PerformanceDeclaration(v.Node)
		require.NoError(t, e)
		assert.Equal(t, v, same)
		names := make([]string, 0, len(v.Fields))
		for _, f := range v.Fields {
			names = append(names, f.Name)
			if f.Raw != nil {
				raw := *f.Raw
				switch raw.Kind {
				case "text":
					raw.Text = ""
				case "decimal":
					raw.Decimal = 0
				case "integer":
					raw.Integer = 0
				case "unsigned":
					raw.Unsigned = 0
				case "boolean":
					raw.Boolean = false
				default:
					assert.Fail(t, "unknown raw discriminator", raw.Kind)
				}
				raw.Kind = ""
				assert.Equal(t, musicxml.PerformanceScalar{}, raw, "unselected raw fields must be zero")
			}
			if f.Value != nil {
				value := *f.Value
				switch value.Kind {
				case "text", "token":
					value.Text = ""
				case "number":
					require.NotNil(t, value.Number)
					assert.True(t, value.Number.IsValid())
					value.Number = nil
					value.Unit = ""
				case "flag":
					require.NotNil(t, value.Flag)
					value.Flag = nil
				case "swing":
					require.NotNil(t, value.Swing)
					value.Swing = nil
				default:
					assert.Fail(t, "unknown value discriminator", value.Kind)
				}
				value.Kind = ""
				assert.Equal(t, musicxml.PerformanceValue{}, value, "unselected value fields must be zero")
			}
		}
		assert.IsIncreasing(t, names)
	}
	for _, v := range d.Declarations {
		for _, child := range v.Children {
			c, e := n.PerformanceDeclaration(child)
			require.NoError(t, e)
			assert.Equal(t, v.Node, c.Parent)
		}
	}
}

// perf17LogDTO keeps failed public reads addressable without exposing
// private implementation details in the diagnostic output.
func perf17LogDTO[T any](t *testing.T, name string, value T) {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	t.Logf("%s: %s", name, data)
}
