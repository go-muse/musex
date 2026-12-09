package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func authored18ShapeInvalid(t *testing.T, status musicxml.FormStatus, container score.StructureID) {
	t.Helper()
	assert.Equal(t, musicxml.FormStatus{
		Resolution: score.ResolutionUnavailable,
		Reason:     "authored-shape-invalid",
		Related:    []score.StructureID{container},
	}, status)
}

func TestAuthored18ShapeMissingKindKeepsIndependentHarmonyData(t *testing.T) {
	t.Parallel()
	frame := `<frame><frame-strings>6</frame-strings><frame-frets>4</frame-frets><frame-note><string>1</string><fret>0</fret></frame-note></frame>`
	f := onePart(authored18Bar("1", authored18Harmony(`<root><root-step text="Do">C</root-step></root><root><root-step>D</root-step></root><kind>minor</kind>`+frame), authored18Note("n", "1", "1", "")))
	for _, tw := range []bool{false, true} {
		t.Run(map[bool]string{false: "partwise", true: "timewise"}[tw], func(t *testing.T) {
			t.Parallel()
			r, data := authored18Read(t, f, tw)
			require.Len(t, data.Harmonies, 1)
			h := data.Harmonies[0]
			decl := authored18Decl(t, r.Notation, h.Node)
			authored18ShapeInvalid(t, decl.Reading, h.Node)
			authored18ShapeInvalid(t, h.Reading, h.Node)
			children := authored18Children(t, r.Notation, h.Node, "root", "root", "kind", "frame")
			require.Len(t, h.Groups, 2)
			first, second := h.Groups[0], h.Groups[1]
			authored18ShapeInvalid(t, first.Reading, h.Node)
			assert.Equal(t, "root", first.Form)
			assert.Equal(t, children[0], first.Key)
			assert.Equal(t, children[0], first.Root)
			assert.Equal(t, []score.StructureID{children[0]}, first.Members)
			assert.Zero(t, first.Kind)
			assert.Zero(t, first.Numeral)
			assert.Zero(t, first.Function)
			assert.Zero(t, first.Inversion)
			assert.Zero(t, first.Bass)
			assert.Empty(t, first.Degrees)
			root := authored18Decl(t, r.Notation, first.Root)
			tempo16Resolved(t, root.Reading)
			step := authored18Decl(t, r.Notation, authored18Children(t, r.Notation, root.Node, "root-step")[0])
			tempo16Resolved(t, step.Reading)
			value := authored18Field(t, step, "#text")
			assert.Equal(t, &musicxml.AuthoredScalar{Kind: "text", Text: "C"}, value.Raw)
			authored18Text(t, value, "token", "C", "explicit")
			assert.Equal(t, []musicxml.AuthoredEvidence{{Node: step.Node, Field: "#text"}}, value.From)
			authored18Text(t, authored18Field(t, step, "@text"), "text", "Do", "explicit")
			assert.Equal(t, children[1], second.Root)
			assert.Equal(t, children[2], second.Kind)
			assert.Equal(t, children[1:3], second.Members)
			tempo16Resolved(t, second.Reading)
			authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, second.Kind), "#text"), "token", "minor", "explicit")
			assert.Equal(t, children[3], h.Frame)
			fd, err := r.Notation.Frame(h.Frame)
			require.NoError(t, err)
			assert.Equal(t, h.Frame, fd.Node)
			require.NotNil(t, decl.Position.Boundary)
			tempo16Fraction(t, decl.Position.Boundary.Offset, 0, 1)
			tempo16Resolved(t, decl.Position.Reading)
		})
	}
}

func TestAuthored18ShapeLyricWithoutMainBranchKeepsEditorial(t *testing.T) {
	t.Parallel()
	for _, editorial := range []bool{false, true} {
		t.Run(map[bool]string{false: "empty", true: "editorial only"}[editorial], func(t *testing.T) {
			t.Parallel()
			content := ""
			if editorial {
				content = `<footnote>fn</footnote><level>ed</level>`
			}
			r, data := authored18Read(t, onePart(authored18Bar("1", authored18Note("n", "1", "1", authored18Lyric(` number="1"`, content)))), false)
			require.Len(t, data.Lyrics, 1)
			lyric := data.Lyrics[0]
			decl := authored18Decl(t, r.Notation, lyric.Node)
			authored18ShapeInvalid(t, decl.Reading, lyric.Node)
			authored18ShapeInvalid(t, lyric.Reading, lyric.Node)
			assert.Equal(t, notationID(t, r.Notation, "n"), lyric.Note)
			assert.Equal(t, lyric.Note, decl.Note)
			assert.Equal(t, lyric.Node, decl.Owner)
			assert.Equal(t, musicxml.AuthoredLine{Number: new("1")}, lyric.Line)
			authored18Text(t, authored18Field(t, decl, "@number"), "text", "1", "explicit")
			assert.Empty(t, lyric.Syllables)
			assert.Empty(t, lyric.Elisions)
			assert.Empty(t, authored18Kinds(data, "text"))
			if editorial {
				children := authored18Children(t, r.Notation, lyric.Node, "footnote", "level")
				assert.Equal(t, children, lyric.Content)
				for i, id := range children {
					child := authored18Decl(t, r.Notation, id)
					assert.Equal(t, lyric.Node, child.Owner)
					assert.Equal(t, lyric.Node, child.Parent)
					tempo16Resolved(t, child.Reading)
					authored18Text(t, authored18Field(t, child, "#text"), "text", []string{"fn", "ed"}[i], "explicit")
				}
			} else {
				assert.Empty(t, decl.Children)
				assert.Empty(t, lyric.Content)
			}
			tempo16Resolved(t, decl.Position.Reading)
		})
	}
}

func TestAuthored18ShapeBassWithoutFigureKeepsTargetAndDuration(t *testing.T) {
	t.Parallel()
	r, data := authored18Read(t, onePart(authored18Bar("1", `<figured-bass><duration>2</duration></figured-bass>`, authored18Note("n", "1", "1", ""))), false)
	require.Len(t, data.Basses, 1)
	bass := data.Basses[0]
	decl := authored18Decl(t, r.Notation, bass.Node)
	authored18ShapeInvalid(t, decl.Reading, bass.Node)
	assert.Empty(t, bass.Figures)
	assert.Empty(t, authored18Kinds(data, "figure"))
	assert.Equal(t, notationID(t, r.Notation, "n"), bass.Target)
	require.NotNil(t, bass.TargetOccurrence)
	assert.Equal(t, bass.Target, bass.TargetOccurrence.Node)
	assert.Equal(t, notationID(t, r.Notation, "P1"), bass.TargetOccurrence.Part)
	assert.NotZero(t, bass.TargetOccurrence.Voice.Target)
	tempo16Resolved(t, bass.TargetReading)
	assert.Equal(t, []score.StructureID{bass.DurationNode}, authored18Children(t, r.Notation, bass.Node, "duration"))
	tempo16Fraction(t, bass.Duration, 1, 8)
	tempo16Resolved(t, bass.DurationReading)
	duration := authored18Field(t, authored18Decl(t, r.Notation, bass.DurationNode), "#text")
	assert.Equal(t, &musicxml.AuthoredScalar{Kind: "decimal", Decimal: 2}, duration.Raw)
	authored18Number(t, duration, 2, 1, "divisions")
	tempo16Resolved(t, decl.Position.Reading)
}

func TestAuthored18ShapeEmptyPresentFigureIsValid(t *testing.T) {
	t.Parallel()
	r, data := authored18Read(t, onePart(authored18Bar("1", `<figured-bass><figure/></figured-bass>`, authored18Note("n", "1", "1", ""))), false)
	require.Len(t, data.Basses, 1)
	bass := data.Basses[0]
	tempo16Resolved(t, authored18Decl(t, r.Notation, bass.Node).Reading)
	require.Len(t, bass.Figures, 1)
	figure := authored18Decl(t, r.Notation, bass.Figures[0])
	tempo16Resolved(t, figure.Reading)
	assert.Empty(t, figure.Children)
	for _, kind := range []string{"prefix", "figure-number", "suffix", "extend"} {
		assert.Empty(t, authored18Kinds(data, kind), "optional %s is not synthesized", kind)
	}
	tempo16Resolved(t, bass.TargetReading)
	assert.Nil(t, bass.Duration)
	assert.Zero(t, bass.DurationNode)
	perf17Status(t, bass.DurationReading, score.ResolutionMissing, "authored-field-absent")
}

func TestAuthored18ShapePresentLyricBranchesAreValid(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"text", "extend", "laughing", "humming"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			r, data := authored18Read(t, onePart(authored18Bar("1", authored18Note("n", "1", "1", authored18Lyric("", "<"+kind+"/>")))), false)
			require.Len(t, data.Lyrics, 1)
			lyric := data.Lyrics[0]
			tempo16Resolved(t, lyric.Reading)
			decl := authored18Decl(t, r.Notation, lyric.Node)
			tempo16Resolved(t, decl.Reading)
			children := authored18Children(t, r.Notation, lyric.Node, kind)
			assert.Equal(t, children, lyric.Content)
			child := authored18Decl(t, r.Notation, children[0])
			tempo16Resolved(t, child.Reading)
			assert.Empty(t, child.Children)
			assert.Empty(t, lyric.Elisions)
			assert.Nil(t, lyric.Line.Number)
			assert.Nil(t, lyric.Line.Name)
			if kind == "text" {
				field := authored18Field(t, child, "#text")
				assert.Equal(t, &musicxml.AuthoredScalar{Kind: "text"}, field.Raw)
				authored18Text(t, field, "text", "", "explicit")
				require.Len(t, lyric.Syllables, 1)
				syllable := lyric.Syllables[0]
				assert.Equal(t, children[0], syllable.Key)
				assert.Equal(t, children, syllable.Parts)
				assert.Empty(t, syllable.Text)
				assert.Nil(t, syllable.Type)
				assert.Zero(t, syllable.Syllabic)
				perf17Status(t, syllable.SyllabicReading, score.ResolutionMissing, "authored-syllabic-missing")
				assert.Empty(t, authored18Kinds(data, "syllabic"))
			} else {
				assert.Empty(t, lyric.Syllables)
				assert.Empty(t, authored18Kinds(data, "text"))
				authored18NoField(t, child, "#text")
			}
			if kind == "extend" {
				field := authored18Field(t, child, "@type")
				assert.Nil(t, field.Raw)
				assert.Nil(t, field.Value)
				assert.Equal(t, "absent", field.Basis)
				perf17Status(t, field.Reading, score.ResolutionMissing, "authored-field-absent")
				links := authored18Links(data, "lyric-extend")
				require.Len(t, links, 1)
				perf17Status(t, links[0].Reading, score.ResolutionUnavailable, "authored-link-type-unavailable")
				assert.Equal(t, children, links[0].Markers)
				assert.Zero(t, links[0].Start)
				assert.Zero(t, links[0].Stop)
			}
		})
	}
}

func TestAuthored18ShapeActualFieldErrorsUseNamePriority(t *testing.T) {
	t.Parallel()
	_, data := authored18Read(t, onePart(authored18Bar("1", authored18Direction(`<words underline="4" dir="sideways">x</words>`), authored18Note("n", "1", "1", ""))), false)
	words := authored18Only(t, data, "words")
	assert.Equal(t, musicxml.FormStatus{Resolution: score.ResolutionUnavailable, Reason: "authored-token-unknown", Related: []score.StructureID{words.Node}}, words.Reading)
	for _, tc := range []struct {
		name, reason string
		raw          musicxml.AuthoredScalar
	}{
		{"@dir", "authored-token-unknown", musicxml.AuthoredScalar{Kind: "text", Text: "sideways"}},
		{"@underline", "authored-number-range", musicxml.AuthoredScalar{Kind: "unsigned", Unsigned: 4}},
	} {
		field := authored18Field(t, words, tc.name)
		assert.Equal(t, &tc.raw, field.Raw)
		assert.Nil(t, field.Value)
		assert.Equal(t, "explicit", field.Basis)
		assert.Equal(t, []musicxml.AuthoredEvidence{{Node: words.Node, Field: tc.name}}, field.From)
		assert.Equal(t, musicxml.FormStatus{Resolution: score.ResolutionUnavailable, Reason: tc.reason, Related: []score.StructureID{words.Node}}, field.Reading)
	}
}

func TestAuthored18ShapeHarmonyActualErrorsUseSourcePriority(t *testing.T) {
	t.Parallel()
	badKind := `<root><root-step>C</root-step></root><kind>custom-kind</kind>`
	badDegree := `<root><root-step>D</root-step></root><kind>major</kind><degree><degree-value>0</degree-value><degree-alter>0</degree-alter><degree-type>add</degree-type></degree>`
	for _, kindFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "number first", true: "token first"}[kindFirst], func(t *testing.T) {
			t.Parallel()
			body := badDegree + badKind
			if kindFirst {
				body = badKind + badDegree
			}
			r, data := authored18Read(t, onePart(authored18Bar("1", authored18Harmony(body), authored18Note("n", "1", "1", ""))), false)
			require.Len(t, data.Harmonies, 1)
			harmony := data.Harmonies[0]
			require.Len(t, harmony.Groups, 2)
			var expected []musicxml.FormStatus
			for i, group := range harmony.Groups {
				isKind := (i == 0) == kindFirst
				node, reason := group.Kind, "authored-token-unknown"
				if !isKind {
					require.Len(t, group.Degrees, 1)
					node = authored18Child(t, r.Notation, group.Degrees[0], "degree-value", 0)
					reason = "authored-number-range"
				}
				status := musicxml.FormStatus{Resolution: score.ResolutionUnavailable, Reason: reason, Related: []score.StructureID{node}}
				expected = append(expected, status)
				assert.Equal(t, status, group.Reading)
				field := authored18Field(t, authored18Decl(t, r.Notation, node), "#text")
				assert.Equal(t, status, field.Reading)
				assert.Nil(t, field.Value)
				assert.Equal(t, "explicit", field.Basis)
				assert.Equal(t, []musicxml.AuthoredEvidence{{Node: node, Field: "#text"}}, field.From)
				if isKind {
					assert.Equal(t, &musicxml.AuthoredScalar{Kind: "text", Text: "custom-kind"}, field.Raw)
				} else {
					assert.Equal(t, &musicxml.AuthoredScalar{Kind: "unsigned"}, field.Raw)
				}
			}
			assert.Equal(t, expected[0], harmony.Reading)
		})
	}
}
