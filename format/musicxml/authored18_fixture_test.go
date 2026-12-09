package musicxml_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These fixtures encode the accepted M18/C18 examples. Source IDs are found
// through XML identity or exact parent/child membership, never ID arithmetic.
func authored18Note(id, voice, staff, lyric string) xnote {
	n := c4("4", "quarter").withAttrs(` id="` + id + `"`).withVoice(voice)
	if staff != "" {
		n = n.withStaff(staff)
	}
	n.lyric = lyric
	return n
}

func authored18Lyric(attrs, content string) string {
	return `<lyric` + attrs + `>` + content + `</lyric>`
}

func authored18Bar(number string, items ...any) xmeasure {
	return meas(number, append([]any{attributes(divisions("4"), timeSig("4", "4"))}, items...)...)
}

func authored18Direction(content string) string {
	return `<direction><direction-type>` + content + `</direction-type></direction>`
}

func authored18Read(t *testing.T, f xdoc, tw bool, opts ...musicxml.Option) (*musicxml.Result, musicxml.AuthoredNotationData) {
	t.Helper()
	r := notationImport(t, f, tw, opts...)
	d, err := r.Notation.AuthoredNotation(0)
	require.NoError(t, err)
	return r, d
}

func authored18Kinds(d musicxml.AuthoredNotationData, kind string) []musicxml.AuthoredDeclaration {
	var out []musicxml.AuthoredDeclaration
	for _, v := range d.Declarations {
		if v.Kind == kind {
			out = append(out, v)
		}
	}
	return out
}

func authored18Only(t *testing.T, d musicxml.AuthoredNotationData, kind string) musicxml.AuthoredDeclaration {
	t.Helper()
	rows := authored18Kinds(d, kind)
	require.Len(t, rows, 1, kind)
	return rows[0]
}

func authored18Decl(t *testing.T, n *musicxml.Notation, id score.StructureID) musicxml.AuthoredDeclaration {
	t.Helper()
	d, err := n.AuthoredDeclaration(id)
	require.NoError(t, err)
	return d
}

func authored18Field(t *testing.T, d musicxml.AuthoredDeclaration, name string) musicxml.AuthoredField {
	t.Helper()
	for _, f := range d.Fields {
		if f.Name == name {
			return f
		}
	}
	require.FailNow(t, "missing applicable authored field", "%s %s", d.Kind, name)
	return musicxml.AuthoredField{}
}

func authored18NoField(t *testing.T, d musicxml.AuthoredDeclaration, name string) {
	t.Helper()
	for _, f := range d.Fields {
		assert.NotEqual(t, name, f.Name, "%s does not declare %s", d.Kind, name)
	}
}

func authored18Text(t *testing.T, f musicxml.AuthoredField, kind, value, basis string) {
	t.Helper()
	require.NotNil(t, f.Value)
	assert.Equal(t, kind, f.Value.Kind)
	assert.Equal(t, value, f.Value.Text)
	assert.Empty(t, f.Value.Unit)
	assert.Nil(t, f.Value.Number)
	assert.Nil(t, f.Value.Flag)
	assert.Equal(t, basis, f.Basis)
	tempo16Resolved(t, f.Reading)
}

func authored18Flag(t *testing.T, f musicxml.AuthoredField, value bool, basis string) {
	t.Helper()
	require.NotNil(t, f.Value)
	assert.Equal(t, "flag", f.Value.Kind)
	require.NotNil(t, f.Value.Flag)
	assert.Equal(t, value, *f.Value.Flag)
	assert.Equal(t, basis, f.Basis)
	tempo16Resolved(t, f.Reading)
}

func authored18Number(t *testing.T, f musicxml.AuthoredField, num, den int, unit string) {
	t.Helper()
	require.NotNil(t, f.Value)
	assert.Equal(t, "number", f.Value.Kind)
	assert.Equal(t, unit, f.Value.Unit)
	tempo16Fraction(t, f.Value.Number, num, den)
	tempo16Resolved(t, f.Reading)
}

func authored18Links(d musicxml.AuthoredNotationData, kind string) []musicxml.AuthoredLink {
	var out []musicxml.AuthoredLink
	for _, v := range d.Links {
		if v.Kind == kind {
			out = append(out, v)
		}
	}
	return out
}

func authored18Child(t *testing.T, n *musicxml.Notation, parent score.StructureID, kind string, index int) score.StructureID {
	t.Helper()
	d := authored18Decl(t, n, parent)
	var children []score.StructureID
	for _, id := range d.Children {
		if authored18Decl(t, n, id).Kind == kind {
			children = append(children, id)
		}
	}
	require.Greater(t, len(children), index, "%s child %d of %d", kind, index, parent)
	return children[index]
}

func authored18Children(t *testing.T, n *musicxml.Notation, parent score.StructureID, kinds ...string) []score.StructureID {
	t.Helper()
	ids := authored18Decl(t, n, parent).Children
	var got []string
	for _, id := range ids {
		got = append(got, authored18Decl(t, n, id).Kind)
	}
	require.Equal(t, kinds, got, "complete ordered children of %d", parent)
	return ids
}

func authored18LyricFor(t *testing.T, n *musicxml.Notation, data musicxml.AuthoredNotationData, note string, index int) musicxml.AuthoredLyricData {
	t.Helper()
	id := notationID(t, n, note)
	var matches []musicxml.AuthoredLyricData
	for _, row := range data.Lyrics {
		if row.Note == id {
			matches = append(matches, row)
		}
	}
	require.Greater(t, len(matches), index)
	return matches[index]
}

func authored18Identity(t *testing.T, n *musicxml.Notation, data musicxml.AuthoredNotationData) {
	t.Helper()
	sources, err := n.Sources()
	require.NoError(t, err)
	order := map[score.StructureID]int{}
	for i, s := range sources {
		order[s.Node] = i
	}
	seen := map[score.StructureID]bool{}
	last := -1
	for _, d := range data.Declarations {
		i, ok := order[d.Node]
		require.True(t, ok)
		assert.Greater(t, i, last)
		last = i
		assert.False(t, seen[d.Node], "one declaration per source occurrence")
		seen[d.Node] = true
		assert.Equal(t, d.Node, d.Occurrence.Node)
		assert.Equal(t, d.Part, d.Occurrence.Part)
		assert.Equal(t, d, authored18Decl(t, n, d.Node))
		if d.Parent != 0 {
			_, found, e := n.Source(d.Parent)
			require.NoError(t, e)
			assert.True(t, found)
		}
		names := make([]string, 0, len(d.Fields))
		for _, f := range d.Fields {
			names = append(names, f.Name)
			if f.Basis == "explicit" {
				assert.Equal(t, []musicxml.AuthoredEvidence{{Node: d.Node, Field: f.Name}}, f.From)
			}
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
					assert.Fail(t, "invalid scalar discriminator", raw.Kind)
				}
				raw.Kind = ""
				assert.Equal(t, musicxml.AuthoredScalar{}, raw)
			}
			if f.Value != nil {
				value := *f.Value
				switch value.Kind {
				case "text", "token":
					value.Text = ""
				case "number":
					require.NotNil(t, value.Number)
					value.Number = nil
					value.Unit = ""
				case "flag":
					require.NotNil(t, value.Flag)
					value.Flag = nil
				default:
					assert.Fail(t, "invalid value discriminator", value.Kind)
				}
				value.Kind = ""
				assert.Equal(t, musicxml.AuthoredValue{}, value)
			}
		}
		assert.True(t, slices.IsSorted(names))
		assert.Equal(t, len(names), len(slices.Compact(slices.Clone(names))))
		for _, child := range d.Children {
			assert.Equal(t, d.Node, authored18Decl(t, n, child).Parent)
		}
	}
	for _, root := range data.Roots {
		d := authored18Decl(t, n, root)
		assert.False(t, seen[d.Parent])
	}
}

func authored18Header(f xdoc, header string) string {
	return strings.Replace(f.partwise(), "<part-list>", header+"<part-list>", 1)
}

// Legacy Report assertions changed by M18-13 must prove that the formerly
// lost material has a public reading and the same exact source ownership.
func authored18RetainedTexts(t *testing.T, n *musicxml.Notation, kind string, want ...string) []musicxml.AuthoredDeclaration {
	t.Helper()
	data, err := n.AuthoredNotation(0)
	require.NoError(t, err)
	rows := authored18Kinds(data, kind)
	require.Len(t, rows, len(want), kind)
	structure := notationStructure(t, n)
	for i, row := range rows {
		assert.Equal(t, notationOccurrence(t, structure, row.Node), row.Occurrence)
		assert.NotZero(t, row.Owner)
		assert.NotZero(t, row.Part)
		owner, found, e := n.Source(row.Owner)
		require.NoError(t, e)
		require.True(t, found)
		if kind == "lyric" {
			lyric, e := n.AuthoredLyric(row.Node)
			require.NoError(t, e)
			assert.Equal(t, row.Node, row.Owner)
			assert.NotZero(t, row.Note)
			assert.Equal(t, row.Note, lyric.Note)
			var text strings.Builder
			for _, syllable := range lyric.Syllables {
				text.WriteString(syllable.Text)
			}
			assert.Equal(t, want[i], text.String())
			assert.Equal(t, "lyric", owner.Path[len(owner.Path)-1].Element)
		} else {
			authored18Text(t, authored18Field(t, row, "#text"), "text", want[i], "explicit")
			if kind == "words" {
				assert.Equal(t, "direction", owner.Path[len(owner.Path)-1].Element)
			}
			if kind == "other-notation" {
				assert.Equal(t, row.Note, row.Owner)
				assert.Equal(t, "note", owner.Path[len(owner.Path)-1].Element)
			}
		}
	}
	return rows
}

func authored18RetainedFixture(t *testing.T, f xdoc, kind string, want ...string) xdoc {
	t.Helper()
	r := notationImport(t, f, false)
	authored18RetainedTexts(t, r.Notation, kind, want...)
	return f
}
