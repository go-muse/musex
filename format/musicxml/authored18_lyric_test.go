package musicxml_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthored18ExactSyllablesAndElisionForms(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, content string
		texts         []string
		parts         []int
		form          string
		value         *string
	}{
		{"two parts one syllable", `<syllabic>single</syllabic><text>hal</text><text>le</text>`, []string{"halle"}, []int{2}, "", nil},
		{"explicit text wins", `<text>a</text><elision smufl="lyricsElision">‿</elision><text>men</text>`, []string{"a", "men"}, []int{1, 1}, "text", new("‿")},
		{"empty text uses glyph", `<text>a</text><elision smufl="lyricsElision"></elision><text>men</text>`, []string{"a", "men"}, []int{1, 1}, "smufl", new("lyricsElision")},
		{"application elision", `<text>a</text><elision/><text>men</text>`, []string{"a", "men"}, []int{1, 1}, "application", nil},
		{"exact Unicode and spaces", `<text>  É</text><text>é </text><text></text>`, []string{"  Éé "}, []int{3}, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := authored18Read(t, onePart(authored18Bar("1", authored18Note("n", "1", "1", authored18Lyric("", tc.content)))), false)
			require.Len(t, d.Lyrics, 1)
			l := d.Lyrics[0]
			require.Len(t, l.Syllables, len(tc.texts))
			for i, s := range l.Syllables {
				assert.Equal(t, tc.texts[i], s.Text)
				require.Len(t, s.Parts, tc.parts[i])
				assert.Equal(t, s.Parts[0], s.Key)
				var text strings.Builder
				for _, id := range s.Parts {
					decl := authored18Decl(t, r.Notation, id)
					assert.Equal(t, l.Node, decl.Parent)
					text.WriteString(authored18Field(t, decl, "#text").Value.Text)
				}
				assert.Equal(t, s.Text, text.String())
				if tc.name == "two parts one syllable" {
					assert.Equal(t, new("single"), s.Type)
					tempo16Resolved(t, s.SyllabicReading)
				} else {
					assert.Nil(t, s.Type)
					assert.Zero(t, s.Syllabic)
					perf17Status(t, s.SyllabicReading, score.ResolutionMissing, "authored-syllabic-missing")
				}
			}
			if tc.form == "" {
				assert.Empty(t, l.Elisions)
			} else {
				require.Len(t, l.Elisions, 1)
				e := l.Elisions[0]
				assert.Equal(t, tc.form, e.Form)
				assert.Equal(t, tc.value, e.Value)
				if tc.form == "application" {
					perf17Status(t, e.Reading, score.ResolutionUnavailable, "authored-elision-unspecified")
				} else {
					tempo16Resolved(t, e.Reading)
				}
				assert.Contains(t, l.Content, e.Node)
			}
		})
	}
}

func TestAuthored18LyricBranchesSelectorsAndCompetingSyllabic(t *testing.T) {
	t.Parallel()
	lyrics := authored18Lyric(` number="01" name="verse" print-object="no"`, `<humming/><end-line/><end-paragraph/>`) +
		authored18Lyric(` number="1" name="chorus"`, `<laughing/>`) +
		authored18Lyric(` number="verse" name="verse"`, `<extend type="stop"/>`) +
		authored18Lyric("", `<syllabic>begin</syllabic><syllabic>end</syllabic><text>la</text>`)
	r, d := authored18Read(t, onePart(authored18Bar("1", authored18Note("n", "1", "1", lyrics))), false)
	require.Len(t, d.Lyrics, 4)
	for i, line := range []musicxml.AuthoredLine{{Number: new("01"), Name: new("verse")}, {Number: new("1"), Name: new("chorus")}, {Number: new("verse"), Name: new("verse")}, {}} {
		assert.Equal(t, line, d.Lyrics[i].Line)
	}
	for i := range 3 {
		assert.Empty(t, d.Lyrics[i].Syllables)
	}
	assert.Len(t, d.Lyrics[0].Content, 3)
	for _, kind := range []string{"humming", "laughing", "end-line", "end-paragraph", "extend"} {
		assert.Len(t, authored18Kinds(d, kind), 1)
	}
	require.Len(t, d.Lyrics[3].Syllables, 1)
	s := d.Lyrics[3].Syllables[0]
	assert.Equal(t, "la", s.Text)
	assert.Nil(t, s.Type)
	assert.Zero(t, s.Syllabic)
	perf17Status(t, s.SyllabicReading, score.ResolutionAmbiguous, "authored-syllabic-ambiguous")
	authored18Flag(t, authored18Field(t, authored18Decl(t, r.Notation, d.Lyrics[0].Node), "@print-object"), false, "explicit")
}

func TestAuthored18LanguageDefaultsPresenceAndAmbiguity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, defaults, line, texts, basis, reason string
		value                                      *string
		candidates                                 int
	}{
		{"exact and own", `<lyric-language number="1" name="verse" xml:lang="fr"/>`, ` number="1" name="verse"`, `<text xml:lang="de">eins</text><text>zwei</text>`, "lyric-language", "", new("fr"), 1},
		{"absent pair exact", `<lyric-language xml:lang="ja"/>`, ``, `<text>あ</text>`, "lyric-language", "", new("ja"), 1},
		{"empty distinct from absent", `<lyric-language number="" xml:lang="ja"/>`, ``, `<text>x</text>`, "unavailable", "authored-language-missing", nil, 0},
		{"string selector not integer", `<lyric-language number="1" xml:lang="fr"/>`, ` number="01"`, `<text>x</text>`, "unavailable", "authored-language-missing", nil, 0},
		{"no default", ``, ` number="1"`, `<text>x</text>`, "unavailable", "authored-language-missing", nil, 0},
		{"single partial", `<lyric-language number="1" xml:lang="fr"/>`, ` number="1" name="verse"`, `<text>x</text>`, "unavailable", "authored-language-selector-unavailable", nil, 1},
		{"duplicate exact even same language", `<lyric-language number="1" name="verse" xml:lang="fr"/><lyric-language number="1" name="verse" xml:lang="fr"/>`, ` number="1" name="verse"`, `<text>x</text>`, "unavailable", "authored-language-ambiguous", nil, 2},
		{"exact plus partial", `<lyric-language number="1" name="verse" xml:lang="fr"/><lyric-language number="1" xml:lang="en"/>`, ` number="1" name="verse"`, `<text>x</text>`, "unavailable", "authored-language-ambiguous", nil, 2},
		{"different name excluded", `<lyric-language number="1" name="chorus" xml:lang="fr"/>`, ` number="1" name="verse"`, `<text>x</text>`, "unavailable", "authored-language-missing", nil, 0},
		{"own empty language", `<lyric-language number="1" xml:lang="fr"/>`, ` number="1"`, `<text xml:lang="">x</text>`, "explicit", "", new(""), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixture := onePart(authored18Bar("1", authored18Note("n", "1", "1", authored18Lyric(tc.line, tc.texts))))
			header := ""
			if tc.defaults != "" {
				header = `<defaults>` + tc.defaults + `</defaults>`
			}
			r, err := musicxml.Import(decodeText(t, authored18Header(fixture, header)))
			require.NoError(t, err)
			d, err := r.Notation.AuthoredNotation(0)
			require.NoError(t, err)
			texts := authored18Kinds(d, "text")
			require.NotEmpty(t, texts)
			f := authored18Field(t, texts[len(texts)-1], "@xml:lang")
			assert.Equal(t, tc.basis, f.Basis)
			if tc.value == nil {
				assert.Nil(t, f.Value)
				assert.Equal(t, tc.reason, f.Reading.Reason)
			} else {
				authored18Text(t, f, "text", *tc.value, tc.basis)
			}
			assert.Len(t, f.From, tc.candidates+map[bool]int{true: 1}[tc.basis == "explicit"])
			for _, e := range f.From {
				assert.Equal(t, "@xml:lang", e.Field)
			}
			if tc.name == "exact and own" {
				own := authored18Field(t, texts[0], "@xml:lang")
				authored18Text(t, own, "text", "de", "explicit")
				assert.Equal(t, []musicxml.AuthoredEvidence{{Node: texts[0].Node, Field: "@xml:lang"}}, own.From)
			}
		})
	}
}

func TestAuthored18DirectionCarryoverAndBoundaryConsensus(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		values     []*string
		bases      []string
	}{
		{"C18_33", authored18Direction(`<words dir="rtl">a</words><words>b</words><words dir="ltr">c</words>`) + authored18Direction(`<words>d</words>`), []*string{new("rtl"), new("rtl"), new("ltr"), new("ltr")}, []string{"explicit", "inherited", "explicit", "text-default"}},
		{"unknown then recovered", authored18Direction(`<words dir="custom">a</words><words>b</words><words dir="rtl">c</words><words>d</words>`), []*string{nil, nil, new("rtl"), new("rtl")}, []string{"explicit", "inherited", "explicit", "inherited"}},
		{"different boundary", `<direction><direction-type><words dir="rtl">a</words></direction-type><direction-type><words>b</words></direction-type></direction>`, []*string{new("rtl"), nil}, []string{"explicit", "unavailable"}},
		{"equal boundary", `<direction><direction-type><words dir="ltr">a</words></direction-type><direction-type><words>b</words></direction-type></direction>`, []*string{new("ltr"), new("ltr")}, []string{"explicit", "boundary-consensus"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := authored18Read(t, onePart(authored18Bar("1", tc.body, authored18Note("n", "1", "1", ""))), false)
			words := authored18Kinds(d, "words")
			require.Len(t, words, len(tc.values))
			for i, w := range words {
				f := authored18Field(t, w, "@dir")
				assert.Equal(t, tc.bases[i], f.Basis)
				if tc.values[i] != nil {
					authored18Text(t, f, "token", *tc.values[i], tc.bases[i])
				} else {
					assert.Nil(t, f.Value)
					assert.NotEqual(t, score.ResolutionResolved, f.Reading.Resolution)
				}
				if tc.bases[i] == "inherited" || tc.bases[i] == "boundary-consensus" {
					require.NotEmpty(t, f.From)
					assert.Equal(t, words[i-1].Node, f.From[0].Node)
					assert.Nil(t, f.Raw)
				}
				if tc.bases[i] == "unavailable" {
					assert.Equal(t, "authored-text-boundary-unavailable", f.Reading.Reason)
				}
			}
		})
	}
	_, d := authored18Read(t, onePart(authored18Bar("1", authored18Direction(`<words xml:lang="de" dir="rtl">a</words><symbol>glyph</symbol><words>b</words>`), authored18Note("n", "1", "1", ""))), false)
	words := authored18Kinds(d, "words")
	require.Len(t, words, 2)
	authored18Text(t, authored18Field(t, words[1], "@xml:lang"), "text", "de", "inherited")
	authored18NoField(t, authored18Only(t, d, "symbol"), "@xml:lang")
}
