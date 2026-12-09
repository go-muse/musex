package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthored18QALyricProfileIncludesActualChildErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, content, kind, field, raw string }{
		{"text direction", `<text dir="sideways">la</text>`, "text", "@dir", "sideways"},
		{"syllabic token", `<syllabic>future</syllabic><text>la</text>`, "syllabic", "#text", "future"},
		{"extend token", `<text>la</text><extend type="future"/>`, "extend", "@type", "future"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, data := authored18Read(t, onePart(authored18Bar("1", authored18Note("n", "1", "1", authored18Lyric("", tc.content)))), false)
			require.Len(t, data.Lyrics, 1)
			lyric := data.Lyrics[0]
			decl := authored18Decl(t, r.Notation, lyric.Node)
			tempo16Resolved(t, decl.Reading)
			child := authored18Only(t, data, tc.kind)
			assert.Equal(t, lyric.Node, child.Owner)
			assert.Equal(t, decl.Note, child.Note)
			expected := musicxml.FormStatus{Resolution: score.ResolutionUnavailable, Reason: "authored-token-unknown", Related: []score.StructureID{child.Node}}
			assert.Equal(t, expected, child.Reading)
			assert.Equal(t, expected, lyric.Reading)
			field := authored18Field(t, child, tc.field)
			assert.Equal(t, &musicxml.AuthoredScalar{Kind: "text", Text: tc.raw}, field.Raw)
			assert.Nil(t, field.Value)
			assert.Equal(t, "explicit", field.Basis)
			assert.Equal(t, []musicxml.AuthoredEvidence{{Node: child.Node, Field: tc.field}}, field.From)
			assert.Equal(t, expected, field.Reading)
			assert.Equal(t, decl.Children, lyric.Content)
			require.Len(t, lyric.Syllables, 1)
			assert.Equal(t, "la", lyric.Syllables[0].Text)
			text := authored18Only(t, data, "text")
			authored18Text(t, authored18Field(t, text, "#text"), "text", "la", "explicit")
		})
	}
}

func TestAuthored18QALyricProfilePreservesOptionalUncertainty(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		content           string
		children, text    []string
		elisions, extends int
	}{
		{`<text>la</text>`, []string{"text"}, []string{"la"}, 0, 0},
		{`<text>a</text><elision/><text>b</text>`, []string{"text", "elision", "text"}, []string{"a", "b"}, 1, 0},
		{`<text>la</text><extend/>`, []string{"text", "extend"}, []string{"la"}, 0, 1},
	} {
		t.Run(tc.content, func(t *testing.T) {
			t.Parallel()
			r, data := authored18Read(t, onePart(authored18Bar("1", authored18Note("n", "1", "1", authored18Lyric("", tc.content)))), false)
			require.Len(t, data.Lyrics, 1)
			lyric := data.Lyrics[0]
			tempo16Resolved(t, authored18Decl(t, r.Notation, lyric.Node).Reading)
			tempo16Resolved(t, lyric.Reading)
			assert.Equal(t, authored18Children(t, r.Notation, lyric.Node, tc.children...), lyric.Content)
			require.Len(t, lyric.Syllables, len(tc.text))
			for i, syllable := range lyric.Syllables {
				assert.Equal(t, tc.text[i], syllable.Text)
				assert.Nil(t, syllable.Type)
				perf17Status(t, syllable.SyllabicReading, score.ResolutionMissing, "authored-syllabic-missing")
			}
			for _, text := range authored18Kinds(data, "text") {
				language := authored18Field(t, text, "@xml:lang")
				assert.Nil(t, language.Raw)
				assert.Nil(t, language.Value)
				perf17Status(t, language.Reading, score.ResolutionMissing, "authored-language-missing")
			}
			require.Len(t, lyric.Elisions, tc.elisions)
			assert.Len(t, authored18Kinds(data, "elision"), tc.elisions)
			if tc.elisions != 0 {
				assert.Equal(t, "application", lyric.Elisions[0].Form)
				assert.Nil(t, lyric.Elisions[0].Value)
				perf17Status(t, lyric.Elisions[0].Reading, score.ResolutionUnavailable, "authored-elision-unspecified")
			}
			extends := authored18Kinds(data, "extend")
			require.Len(t, extends, tc.extends)
			if tc.extends != 0 {
				field := authored18Field(t, extends[0], "@type")
				assert.Nil(t, field.Raw)
				assert.Nil(t, field.Value)
				perf17Status(t, field.Reading, score.ResolutionMissing, "authored-field-absent")
				links := authored18Links(data, "lyric-extend")
				require.Len(t, links, 1)
				perf17Status(t, links[0].Reading, score.ResolutionUnavailable, "authored-link-type-unavailable")
			}
		})
	}
}

func TestAuthored18QALyricChildErrorsUseSourceThenNameOrder(t *testing.T) {
	t.Parallel()
	for _, numberFirst := range []bool{false, true} {
		t.Run(fmt.Sprint(numberFirst), func(t *testing.T) {
			t.Parallel()
			texts := []string{`<text underline="4" dir="sideways">A</text>`, `<text underline="4">B</text>`}
			if numberFirst {
				texts[0], texts[1] = texts[1], texts[0]
			}
			r, data := authored18Read(t, onePart(authored18Bar("1", authored18Note("n", "1", "1", authored18Lyric("", texts[0]+texts[1])))), false)
			require.Len(t, data.Lyrics, 1)
			lyric := data.Lyrics[0]
			tempo16Resolved(t, authored18Decl(t, r.Notation, lyric.Node).Reading)
			children := authored18Children(t, r.Notation, lyric.Node, "text", "text")
			assert.Equal(t, children, lyric.Content)
			require.Len(t, lyric.Syllables, 1)
			assert.Equal(t, children, lyric.Syllables[0].Parts)
			assert.Equal(t, map[bool]string{false: "AB", true: "BA"}[numberFirst], lyric.Syllables[0].Text)
			for i, id := range children {
				child := authored18Decl(t, r.Notation, id)
				isNumberOnly := (i == 0) == numberFirst
				reason := "authored-token-unknown"
				if isNumberOnly {
					reason = "authored-number-range"
				}
				expected := musicxml.FormStatus{Resolution: score.ResolutionUnavailable, Reason: reason, Related: []score.StructureID{id}}
				assert.Equal(t, expected, child.Reading)
				if i == 0 {
					assert.Equal(t, expected, lyric.Reading)
				}
				underline := authored18Field(t, child, "@underline")
				assert.Equal(t, &musicxml.AuthoredScalar{Kind: "unsigned", Unsigned: 4}, underline.Raw)
				assert.Nil(t, underline.Value)
				assert.Equal(t, "explicit", underline.Basis)
				assert.Equal(t, []musicxml.AuthoredEvidence{{Node: id, Field: "@underline"}}, underline.From)
				assert.Equal(t, musicxml.FormStatus{Resolution: score.ResolutionUnavailable, Reason: "authored-number-range", Related: []score.StructureID{id}}, underline.Reading)
				if !isNumberOnly {
					dir := authored18Field(t, child, "@dir")
					assert.Equal(t, &musicxml.AuthoredScalar{Kind: "text", Text: "sideways"}, dir.Raw)
					assert.Nil(t, dir.Value)
					assert.Equal(t, "explicit", dir.Basis)
					assert.Equal(t, []musicxml.AuthoredEvidence{{Node: id, Field: "@dir"}}, dir.From)
					assert.Equal(t, expected, dir.Reading)
				}
			}
		})
	}
}

func TestAuthored18QAFigureRelatedUsesSourcesWhileMarkersUseMusicalOrder(t *testing.T) {
	t.Parallel()
	for _, changedVoice := range []bool{false, true} {
		t.Run(fmt.Sprint(changedVoice), func(t *testing.T) {
			t.Parallel()
			stopVoice := "1"
			if changedVoice {
				stopVoice = "2"
			}
			f := onePart(meas("1", attributes(divisions("4"), timeSig("2", "4")), `<forward><duration>4</duration></forward>`,
				`<figured-bass><figure><extend type="stop"/></figure></figured-bass>`, authored18Note("stop", stopVoice, "1", ""),
				`<backup><duration>8</duration></backup>`, `<figured-bass><figure><extend type="start"/></figure></figured-bass>`, authored18Note("start", "1", "1", "")))
			r, data := authored18Read(t, f, false)
			require.Len(t, data.Basses, 2)
			stopBass, startBass := data.Basses[0], data.Basses[1]
			require.Len(t, stopBass.Figures, 1)
			require.Len(t, startBass.Figures, 1)
			require.NotNil(t, stopBass.TargetOccurrence)
			require.NotNil(t, startBass.TargetOccurrence)
			tempo16Resolved(t, stopBass.TargetReading)
			tempo16Resolved(t, startBass.TargetReading)
			assert.Equal(t, notationID(t, r.Notation, "stop"), stopBass.Target)
			assert.Equal(t, notationID(t, r.Notation, "start"), startBass.Target)
			stop := authored18Child(t, r.Notation, stopBass.Figures[0], "extend", 0)
			start := authored18Child(t, r.Notation, startBass.Figures[0], "extend", 0)
			links := authored18Links(data, "figure-extend")
			require.Len(t, links, 1)
			link := links[0]
			assert.Equal(t, stop, link.Key, "first source marker is still the key")
			assert.Equal(t, []score.StructureID{start, stop}, link.Markers)
			assert.Equal(t, link.Markers, link.Members)
			assert.Equal(t, notationID(t, r.Notation, "P1"), link.Part)
			assert.Empty(t, link.CandidateKeys)
			if changedVoice {
				assert.NotEqual(t, startBass.TargetOccurrence.Voice.Target, stopBass.TargetOccurrence.Voice.Target)
				assert.Nil(t, link.Scope)
				assert.Zero(t, link.Start)
				assert.Zero(t, link.Stop)
				assert.Equal(t, musicxml.FormStatus{Resolution: score.ResolutionUnavailable, Reason: "authored-link-scope-unavailable", Related: []score.StructureID{stop, start}}, link.Reading)
			} else {
				tempo16Resolved(t, link.Reading)
				assert.Equal(t, start, link.Start)
				assert.Equal(t, stop, link.Stop)
				assert.Equal(t, &score.StructureScope{Part: link.Part, Voice: startBass.TargetOccurrence.Voice.Target}, link.Scope)
			}
		})
	}
}

func TestAuthored18QAHarmonyOwnShapeDoesNotReorderEarlierChildError(t *testing.T) {
	t.Parallel()
	for _, hasKind := range []bool{false, true} {
		t.Run(fmt.Sprint(hasKind), func(t *testing.T) {
			t.Parallel()
			body := `<root><root-step text="unreadable">Q</root-step></root>`
			if hasKind {
				body += `<kind>major</kind>`
			}
			r, data := authored18Read(t, onePart(authored18Bar("1", authored18Harmony(body), authored18Note("n", "1", "1", ""))), false)
			require.Len(t, data.Harmonies, 1)
			harmony := data.Harmonies[0]
			decl := authored18Decl(t, r.Notation, harmony.Node)
			require.Len(t, harmony.Groups, 1)
			group := harmony.Groups[0]
			step := authored18Child(t, r.Notation, group.Root, "root-step", 0)
			expected := musicxml.FormStatus{Resolution: score.ResolutionUnavailable, Reason: "authored-token-unknown", Related: []score.StructureID{step}}
			assert.Equal(t, expected, group.Reading)
			assert.Equal(t, expected, harmony.Reading)
			field := authored18Field(t, authored18Decl(t, r.Notation, step), "#text")
			assert.Equal(t, &musicxml.AuthoredScalar{Kind: "text", Text: "Q"}, field.Raw)
			assert.Nil(t, field.Value)
			assert.Equal(t, "explicit", field.Basis)
			assert.Equal(t, []musicxml.AuthoredEvidence{{Node: step, Field: "#text"}}, field.From)
			assert.Equal(t, expected, field.Reading)
			authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, step), "@text"), "text", "unreadable", "explicit")
			if hasKind {
				tempo16Resolved(t, decl.Reading)
				assert.NotZero(t, group.Kind)
				authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, group.Kind), "#text"), "token", "major", "explicit")
			} else {
				authored18ShapeInvalid(t, decl.Reading, harmony.Node)
				assert.Zero(t, group.Kind)
				assert.Equal(t, []score.StructureID{group.Root}, decl.Children)
				assert.Equal(t, decl.Children, group.Members)
				assert.Empty(t, authored18Kinds(data, "kind"))
			}
		})
	}
}

func TestAuthored18QADisjointUnresolvedMarkersHaveNoCandidates(t *testing.T) {
	t.Parallel()
	const partitions = 8
	var first, second []xmeasure
	for i := range partitions {
		unknownLine, knownLine := fmt.Sprintf("U-%d", i), fmt.Sprintf("K-%d", i)
		lyric := func(line, typ string) string { return authored18Lyric(` number="`+line+`"`, authored18Extend(typ)) }
		other := func(number int, typ string) string {
			return fmt.Sprintf(`<other-notation number="%d" type="%s"/>`, number, typ)
		}
		first = append(first, meas(fmt.Sprint(i+1), attributes(divisions("4"), timeSig("2", "4"), `<staves>2</staves>`),
			authored18Note(fmt.Sprintf("p1-start-%d", i), "1", "1", lyric(knownLine, "start")).withNotations(other(i+9, "start")),
			authored18Note(fmt.Sprintf("p1-unknown-%d", i), "", "0", lyric(unknownLine, "continue")).asGrace(`<grace/>`).withoutType().withNotations(other(i+1, "single")),
			authored18Note(fmt.Sprintf("p1-stop-%d", i), "1", "1", lyric(knownLine, "stop")).withNotations(other(i+9, "stop"))))
		second = append(second, meas(fmt.Sprint(i+1), attributes(divisions("4"), timeSig("2", "4")),
			authored18Note(fmt.Sprintf("p2-start-%d", i), "1", "1", lyric(unknownLine, "start")).withNotations(other(i+1, "start")),
			authored18Note(fmt.Sprintf("p2-stop-%d", i), "1", "1", lyric(unknownLine, "stop")).withNotations(other(i+1, "stop"))))
	}
	r, data := authored18Read(t, twoParts(first, second), false)
	authored18Identity(t, r.Notation, data)
	assert.Len(t, data.Declarations, partitions*15)
	assert.Len(t, data.Lyrics, partitions*5)
	assert.Len(t, authored18Kinds(data, "extend"), partitions*5)
	assert.Len(t, authored18Kinds(data, "other-notation"), partitions*5)
	require.Len(t, data.Links, partitions*6)
	resolved, unresolved := 0, 0
	seen := map[score.StructureID]int{}
	for _, link := range data.Links {
		assert.Empty(t, link.CandidateKeys, "different Part/Line/Number excludes every unresolved candidate")
		for _, marker := range link.Markers {
			seen[marker]++
		}
		if link.Scope == nil {
			unresolved++
			assert.Equal(t, notationID(t, r.Notation, "P1"), link.Part)
			perf17Status(t, link.Reading, score.ResolutionUnavailable, "authored-link-scope-unavailable")
			assert.Len(t, link.Markers, 1)
		} else {
			resolved++
			tempo16Resolved(t, link.Reading)
			assert.Len(t, link.Markers, 2)
		}
	}
	assert.Equal(t, partitions*4, resolved)
	assert.Equal(t, partitions*2, unresolved)
	assert.Len(t, seen, partitions*10)
	for _, kind := range []string{"extend", "other-notation"} {
		for _, marker := range authored18Kinds(data, kind) {
			assert.Equal(t, 1, seen[marker.Node], "one primary Link for every actual source marker")
		}
	}
	for _, count := range seen {
		assert.Equal(t, 1, count)
	}
}
