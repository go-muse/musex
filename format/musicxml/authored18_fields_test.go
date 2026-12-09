package musicxml_test

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func authored18Harmony(body string) string { return `<harmony>` + body + `</harmony>` }

func authored18BasicHarmony(extra string) string {
	return authored18Harmony(`<root><root-step>C</root-step></root><kind>major</kind>` + extra)
}

// Every finite field family has an independently chosen positive example.
// The expected value never comes from Source serialization or a golden dump.
func TestAuthored18ExplicitScalarFamilies(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body, kind, field, value, valueKind string
		num, den                                  int
		unit                                      string
	}{
		{"root display", authored18Harmony(`<root><root-step text="Do">C</root-step><root-alter location="left" print-object="no">-0.5</root-alter></root><kind>major</kind>`), "root-step", "@text", "Do", "text", 0, 0, ""},
		{"step token", authored18BasicHarmony(""), "root-step", "#text", "C", "token", 0, 0, ""},
		{"root semitone", authored18Harmony(`<root><root-step>C</root-step><root-alter>-0.5</root-alter></root><kind>minor</kind>`), "root-alter", "#text", "", "number", -1, 2, "semitones"},
		{"bass semitone", authored18BasicHarmony(`<bass><bass-step>E</bass-step><bass-alter>0.25</bass-alter></bass>`), "bass-alter", "#text", "", "number", 1, 4, "semitones"},
		{"numeral", authored18Harmony(`<numeral><numeral-root text="V">5</numeral-root><numeral-alter>0.5</numeral-alter><numeral-key><numeral-fifths>-3</numeral-fifths><numeral-mode>minor</numeral-mode></numeral-key></numeral><kind>minor</kind>`), "numeral-root", "#text", "", "number", 5, 1, "count"},
		{"signed fifths", authored18Harmony(`<numeral><numeral-root>5</numeral-root><numeral-key><numeral-fifths>-3</numeral-fifths><numeral-mode>minor</numeral-mode></numeral-key></numeral><kind>major</kind>`), "numeral-fifths", "#text", "", "number", -3, 1, "count"},
		{"mode", authored18Harmony(`<numeral><numeral-root>5</numeral-root><numeral-key><numeral-fifths>0</numeral-fifths><numeral-mode>minor</numeral-mode></numeral-key></numeral><kind>major</kind>`), "numeral-mode", "#text", "minor", "token", 0, 0, ""},
		{"function exact", authored18Harmony(`<function font-style="italic">V / ii?</function><kind text="M">major</kind>`), "function", "#text", "V / ii?", "text", 0, 0, ""},
		{"kind display", authored18Harmony(`<root><root-step>C</root-step></root><kind text="M">major</kind>`), "kind", "@text", "M", "text", 0, 0, ""},
		{"inversion zero", authored18BasicHarmony(`<inversion text="first?">0</inversion>`), "inversion", "#text", "", "number", 0, 1, "count"},
		{"degree positive", authored18BasicHarmony(`<degree><degree-value text="ninth" symbol="major">9</degree-value><degree-alter plus-minus="yes">-0.5</degree-alter><degree-type text="added">add</degree-type></degree>`), "degree-value", "#text", "", "number", 9, 1, "count"},
		{"degree display", authored18BasicHarmony(`<degree><degree-value text="ninth">9</degree-value><degree-alter>0</degree-alter><degree-type text="added">add</degree-type></degree>`), "degree-type", "@text", "added", "text", 0, 0, ""},
		{"offset signed", authored18BasicHarmony(`<offset sound="no">-2</offset>`), "offset", "#text", "", "number", -2, 1, "divisions"},
		{"staff", authored18BasicHarmony(`<staff>1</staff>`), "staff", "#text", "", "number", 1, 1, "count"},
		{"figure open number", `<figured-bass><figure><figure-number>6+?</figure-number></figure><duration>2</duration></figured-bass>`, "figure-number", "#text", "6+?", "text", 0, 0, ""},
		{"figure duration", `<figured-bass><figure><prefix>flat</prefix><figure-number>7</figure-number><suffix>slash</suffix></figure><duration>2</duration></figured-bass>`, "duration", "#text", "", "number", 2, 1, "divisions"},
		{"other string", authored18Direction(`<other-direction smufl="customGlyph">  Ω </other-direction>`), "other-direction", "#text", "  Ω ", "text", 0, 0, ""},
		{"symbol open", authored18Direction(`<symbol>customGlyph</symbol>`), "symbol", "#text", "customGlyph", "text", 0, 0, ""},
		{"format counter", authored18Direction(`<words underline="3">under</words>`), "words", "@underline", "", "number", 3, 1, "count"},
		{"format zero", authored18Direction(`<words overline="0">over</words>`), "words", "@overline", "", "number", 0, 1, "count"},
		{"format style", authored18Direction(`<words font-family="Music, serif" font-style="italic" font-weight="bold" line-through="2" enclosure="circle">x</words>`), "words", "@font-family", "Music, serif", "text", 0, 0, ""},
		{"space", authored18Direction(`<words xml:space="preserve">  x  </words>`), "words", "@xml:space", "preserve", "token", 0, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := authored18Read(t, onePart(authored18Bar("1", tc.body, authored18Note("n", "1", "1", ""))), false)
			decl := authored18Only(t, d, tc.kind)
			f := authored18Field(t, decl, tc.field)
			wantRaw := musicxml.AuthoredScalar{Kind: "text", Text: tc.value}
			if tc.valueKind == "number" {
				wantRaw = musicxml.AuthoredScalar{Kind: "decimal", Decimal: float64(tc.num) / float64(tc.den)}
				if tc.kind == "numeral-fifths" {
					wantRaw = musicxml.AuthoredScalar{Kind: "integer", Integer: int64(tc.num)}
				} else if tc.unit == "count" {
					wantRaw = musicxml.AuthoredScalar{Kind: "unsigned", Unsigned: uint64(tc.num)}
				}
			}
			assert.Equal(t, &wantRaw, f.Raw)
			assert.Equal(t, "explicit", f.Basis)
			assert.Equal(t, []musicxml.AuthoredEvidence{{Node: decl.Node, Field: tc.field}}, f.From)
			if tc.valueKind == "number" {
				authored18Number(t, f, tc.num, tc.den, tc.unit)
			} else {
				authored18Text(t, f, tc.valueKind, tc.value, "explicit")
			}
			authored18Identity(t, r.Notation, d)
		})
	}
}

func TestAuthored18DefaultsAndAbsentApplicableFields(t *testing.T) {
	t.Parallel()
	fixture := onePart(authored18Bar("1",
		authored18Harmony(`<root><root-step>C</root-step><root-alter>0</root-alter></root><kind>major</kind><bass><bass-step>E</bass-step><bass-alter>0</bass-alter></bass><degree><degree-value>7</degree-value><degree-alter>0</degree-alter><degree-type>add</degree-type></degree><offset>0</offset>`),
		authored18Harmony(`<numeral><numeral-root>5</numeral-root><numeral-alter>0</numeral-alter></numeral><kind>major</kind>`),
		`<figured-bass><figure><figure-number>7</figure-number><extend/></figure></figured-bass>`,
		authored18Direction(`<words>x</words>`),
		authored18Direction(`<symbol>glyph</symbol>`),
		authored18Direction(`<rehearsal>A</rehearsal>`),
		authored18Direction(`<other-direction/>`),
		authored18Note("n", "1", "1", `<lyric><text>x</text><footnote>fn</footnote><level>ed</level></lyric>`).withNotations(`<other-notation type="single">custom</other-notation>`)))
	r, d := authored18Read(t, fixture, false)
	for _, tc := range []struct{ kind, name, value, basis string }{
		{"root-alter", "@location", "right", "text-default"}, {"bass-alter", "@location", "right", "text-default"}, {"numeral-alter", "@location", "left", "text-default"},
		{"words", "@xml:lang", "it", "text-default"}, {"words", "@dir", "ltr", "text-default"}, {"words", "@enclosure", "none", "text-default"},
		{"rehearsal", "@enclosure", "square", "text-default"}, {"symbol", "@dir", "ltr", "text-default"}, {"text", "@dir", "ltr", "text-default"},
		{"footnote", "@xml:lang", "it", "text-default"}, {"footnote", "@dir", "ltr", "text-default"}, {"level", "@type", "single", "text-default"},
	} {
		t.Run(tc.kind+tc.name, func(t *testing.T) {
			f := authored18Field(t, authored18Only(t, d, tc.kind), tc.name)
			assert.Nil(t, f.Raw)
			kind := "token"
			if tc.name == "@xml:lang" {
				kind = "text"
			}
			authored18Text(t, f, kind, tc.value, tc.basis)
			assert.Empty(t, f.From)
		})
	}
	for _, tc := range []struct {
		kind, name, basis string
		value             bool
	}{
		{"degree-alter", "@plus-minus", "text-default", false}, {"level", "@reference", "text-default", false},
		{"figured-bass", "@parentheses", "text-default", false}, {"figured-bass", "@print-object", "text-default", true},
		{"figured-bass", "@print-spacing", "text-default", true}, {"offset", "@sound", "text-default", true},
	} {
		f := authored18Field(t, authored18Only(t, d, tc.kind), tc.name)
		assert.Nil(t, f.Raw)
		authored18Flag(t, f, tc.value, tc.basis)
	}
	on := authored18Only(t, d, "other-notation")
	number := authored18Field(t, on, "@number")
	assert.Nil(t, number.Raw)
	assert.Equal(t, "xsd-default", number.Basis)
	authored18Number(t, number, 1, 1, "count")
	for _, kind := range []string{"harmony", "kind", "level", "footnote", "words"} {
		for _, decl := range authored18Kinds(d, kind) {
			for _, name := range map[string][]string{
				"harmony": {"@type", "@arrangement", "@system", "@print-frame"},
				"kind":    {"@use-symbols", "@stack-degrees", "@parentheses-degrees", "@bracket-degrees"},
				"level":   {"@bracket", "@parentheses", "@size"}, "footnote": {"@enclosure"},
				"words": {"@font-family", "@font-style", "@font-weight", "@underline", "@overline", "@line-through"},
			}[kind] {
				f := authored18Field(t, decl, name)
				assert.Nil(t, f.Raw)
				assert.Nil(t, f.Value)
				assert.Equal(t, "unavailable", f.Basis)
				perf17Status(t, f.Reading, score.ResolutionUnavailable, "authored-default-unspecified")
			}
		}
	}
	for _, tc := range []struct{ kind, name string }{{"extend", "@type"}, {"lyric", "@number"}, {"lyric", "@name"}, {"words", "@xml:space"}} {
		f := authored18Field(t, authored18Only(t, d, tc.kind), tc.name)
		assert.Nil(t, f.Raw)
		assert.Nil(t, f.Value)
		assert.Equal(t, "absent", f.Basis)
		perf17Status(t, f.Reading, score.ResolutionMissing, "authored-field-absent")
	}
	for _, tc := range []struct{ kind, name string }{{"other-direction", "@type"}, {"other-direction", "@number"}, {"symbol", "@xml:lang"}, {"symbol", "@xml:space"}, {"text", "@xml:space"}, {"text", "@enclosure"}, {"level", "@dir"}, {"level", "@xml:lang"}} {
		authored18NoField(t, authored18Only(t, d, tc.kind), tc.name)
	}
	textLang := authored18Field(t, authored18Only(t, d, "text"), "@xml:lang")
	assert.Nil(t, textLang.Value)
	perf17Status(t, textLang.Reading, score.ResolutionMissing, "authored-language-missing")
	authored18Identity(t, r.Notation, d)
}

func TestAuthored18ConditionalPrintDefaults(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, attrs        string
		object, dot, lyric bool
	}{
		{"visible", "", true, true, true},
		{"hidden", ` print-object="no"`, false, false, false},
		{"explicit override", ` print-object="no" print-dot="yes" print-lyric="yes"`, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := authored18Read(t, onePart(authored18Bar("1", `<figured-bass`+tc.attrs+`><figure><figure-number>7</figure-number></figure></figured-bass>`, authored18Note("n", "1", "1", ""))), false)
			decl := authored18Only(t, d, "figured-bass")
			for _, v := range []struct {
				name  string
				value bool
			}{{"@print-dot", tc.dot}, {"@print-lyric", tc.lyric}} {
				f := authored18Field(t, decl, v.name)
				basis := "text-default"
				if tc.name == "explicit override" {
					basis = "explicit"
				}
				authored18Flag(t, f, v.value, basis)
				if basis == "text-default" {
					assert.Equal(t, []musicxml.AuthoredEvidence{{Node: decl.Node, Field: "@print-object"}}, f.From)
				}
			}
			authored18Flag(t, authored18Field(t, decl, "@print-spacing"), true, "text-default")
			object := authored18Field(t, decl, "@print-object")
			require.NotNil(t, object.Value)
			require.NotNil(t, object.Value.Flag)
			assert.Equal(t, tc.object, *object.Value.Flag)
		})
	}
}

func TestAuthored18ExplicitTokensAndFlags(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body, kind, field, value string
		flag                           *bool
	}{
		{"harmony type", `<harmony type="alternate"><root><root-step>C</root-step></root><kind>major</kind></harmony>`, "harmony", "@type", "alternate", nil},
		{"harmony groups arrangement", `<harmony arrangement="vertical"><root><root-step>C</root-step></root><kind>major</kind></harmony>`, "harmony", "@arrangement", "vertical", nil},
		{"harmony system", `<harmony system="only-top"><root><root-step>C</root-step></root><kind>major</kind></harmony>`, "harmony", "@system", "only-top", nil},
		{"print frame explicit", `<harmony print-frame="no"><root><root-step>C</root-step></root><kind>major</kind></harmony>`, "harmony", "@print-frame", "", new(false)},
		{"kind use symbols", authored18Harmony(`<root><root-step>C</root-step></root><kind use-symbols="yes">major</kind>`), "kind", "@use-symbols", "", new(true)},
		{"kind stack", authored18Harmony(`<root><root-step>C</root-step></root><kind stack-degrees="no">major</kind>`), "kind", "@stack-degrees", "", new(false)},
		{"kind parentheses", authored18Harmony(`<root><root-step>C</root-step></root><kind parentheses-degrees="yes">major</kind>`), "kind", "@parentheses-degrees", "", new(true)},
		{"kind bracket", authored18Harmony(`<root><root-step>C</root-step></root><kind bracket-degrees="no">major</kind>`), "kind", "@bracket-degrees", "", new(false)},
		{"degree symbol", authored18BasicHarmony(`<degree><degree-value symbol="major">7</degree-value><degree-alter>0</degree-alter><degree-type>add</degree-type></degree>`), "degree-value", "@symbol", "major", nil},
		{"degree alteration print", authored18BasicHarmony(`<degree print-object="no"><degree-value>7</degree-value><degree-alter plus-minus="yes">0</degree-alter><degree-type>add</degree-type></degree>`), "degree-alter", "@plus-minus", "", new(true)},
		{"font style", authored18Direction(`<words font-style="italic">x</words>`), "words", "@font-style", "italic", nil},
		{"font weight", authored18Direction(`<words font-weight="bold">x</words>`), "words", "@font-weight", "bold", nil},
		{"enclosure", authored18Direction(`<words enclosure="circle">x</words>`), "words", "@enclosure", "circle", nil},
		{"level type", authored18Note("l", "1", "1", `<lyric><text>x</text><level type="stop" reference="yes" bracket="no" parentheses="yes" size="cue">ed</level></lyric>`).String(), "level", "@type", "stop", nil},
		{"level reference", authored18Note("l", "1", "1", `<lyric><text>x</text><level reference="yes">ed</level></lyric>`).String(), "level", "@reference", "", new(true)},
		{"level bracket", authored18Note("l", "1", "1", `<lyric><text>x</text><level bracket="no">ed</level></lyric>`).String(), "level", "@bracket", "", new(false)},
		{"level size", authored18Note("l", "1", "1", `<lyric><text>x</text><level size="cue">ed</level></lyric>`).String(), "level", "@size", "cue", nil},
		{"other glyph", authored18Direction(`<other-direction smufl="customGlyph">x</other-direction>`), "other-direction", "@smufl", "customGlyph", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := authored18Read(t, onePart(authored18Bar("1", tc.body, authored18Note("n", "1", "1", ""))), false)
			decl := authored18Only(t, d, tc.kind)
			f := authored18Field(t, decl, tc.field)
			raw := tc.value
			if tc.flag != nil {
				raw = "no"
				if *tc.flag {
					raw = "yes"
				}
			}
			assert.Equal(t, &musicxml.AuthoredScalar{Kind: "text", Text: raw}, f.Raw)
			assert.Equal(t, []musicxml.AuthoredEvidence{{Node: decl.Node, Field: tc.field}}, f.From)
			if tc.flag != nil {
				authored18Flag(t, f, *tc.flag, "explicit")
			} else {
				kind := "token"
				if tc.field == "@smufl" {
					kind = "text"
				}
				authored18Text(t, f, kind, tc.value, "explicit")
			}
		})
	}
}

func TestAuthored18InvalidTokensAndNumberRanges(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body, kind, field, reason string
		raw                             musicxml.AuthoredScalar
	}{
		{"unknown kind", authored18Harmony(`<root><root-step>C</root-step></root><kind>custom-kind</kind>`), "kind", "#text", "authored-token-unknown", musicxml.AuthoredScalar{Kind: "text", Text: "custom-kind"}},
		{"unknown direction", authored18Direction(`<words dir="sideways">x</words>`), "words", "@dir", "authored-token-unknown", musicxml.AuthoredScalar{Kind: "text", Text: "sideways"}},
		{"invalid flag", `<figured-bass print-object="maybe"><figure><figure-number>7</figure-number></figure></figured-bass>`, "figured-bass", "@print-object", "authored-token-unknown", musicxml.AuthoredScalar{Kind: "text", Text: "maybe"}},
		{"zero degree", authored18BasicHarmony(`<degree><degree-value>0</degree-value><degree-alter>0</degree-alter><degree-type>add</degree-type></degree>`), "degree-value", "#text", "authored-number-range", musicxml.AuthoredScalar{Kind: "unsigned", Unsigned: 0}},
		{"numeral eight", authored18Harmony(`<numeral><numeral-root>8</numeral-root></numeral><kind>major</kind>`), "numeral-root", "#text", "authored-number-range", musicxml.AuthoredScalar{Kind: "unsigned", Unsigned: 8}},
		{"decoration four", authored18Direction(`<words underline="4">x</words>`), "words", "@underline", "authored-number-range", musicxml.AuthoredScalar{Kind: "unsigned", Unsigned: 4}},
		{"zero duration", `<figured-bass><figure><figure-number>7</figure-number></figure><duration>0</duration></figured-bass>`, "duration", "#text", "authored-number-range", musicxml.AuthoredScalar{Kind: "decimal", Decimal: 0}},
		{"notation number zero", authored18Note("marked", "1", "1", "").withNotations(`<other-notation type="single" number="0">x</other-notation>`).String(), "other-notation", "@number", "authored-number-range", musicxml.AuthoredScalar{Kind: "unsigned", Unsigned: 0}},
		{"notation number seventeen", authored18Note("marked", "1", "1", "").withNotations(`<other-notation type="single" number="17">x</other-notation>`).String(), "other-notation", "@number", "authored-number-range", musicxml.AuthoredScalar{Kind: "unsigned", Unsigned: 17}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := authored18Read(t, onePart(authored18Bar("1", tc.body, authored18Note("n", "1", "1", ""))), false)
			decl := authored18Only(t, d, tc.kind)
			f := authored18Field(t, decl, tc.field)
			assert.Equal(t, &tc.raw, f.Raw)
			assert.Nil(t, f.Value)
			assert.Equal(t, "explicit", f.Basis)
			assert.Equal(t, []musicxml.AuthoredEvidence{{Node: decl.Node, Field: tc.field}}, f.From)
			perf17Status(t, f.Reading, score.ResolutionUnavailable, tc.reason)
		})
	}
}

// This changes only exported fields of the caller-created go-muse Document.
// No adapter implementation or dependency source is opened.
func authored18SetModelScalar(t *testing.T, model any, typeName, fieldName string, value any) {
	t.Helper()
	matches := 0
	var visit func(reflect.Value)
	visit = func(v reflect.Value) {
		if !v.IsValid() {
			return
		}
		if v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
			if !v.IsNil() {
				visit(v.Elem())
			}
			return
		}
		if v.Kind() == reflect.Struct {
			if v.Type().Name() == typeName {
				f := v.FieldByName(fieldName)
				require.True(t, f.IsValid() && f.CanSet(), "%s.%s", typeName, fieldName)
				x := reflect.ValueOf(value)
				require.True(t, x.Type().ConvertibleTo(f.Type()))
				f.Set(x.Convert(f.Type()))
				matches++
				return
			}
			for i := 0; i < v.NumField(); i++ {
				visit(v.Field(i))
			}
		} else if v.Kind() == reflect.Slice {
			for i := 0; i < v.Len(); i++ {
				visit(v.Index(i))
			}
		}
	}
	visit(reflect.ValueOf(model))
	require.Equal(t, 1, matches, "unique external model %s", typeName)
}

func TestAuthored18ProgrammaticNonfiniteDecimals(t *testing.T) {
	t.Parallel()
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		t.Run(fmt.Sprint(v), func(t *testing.T) {
			t.Parallel()
			doc := decodeText(t, onePart(authored18Bar("1", authored18Harmony(`<root><root-step>C</root-step><root-alter>0</root-alter></root><kind>major</kind>`), authored18Note("n", "1", "1", ""))).partwise())
			authored18SetModelScalar(t, firstXMLHarmony(t, doc), "HarmonyAlter", "Value", v)
			r, err := musicxml.Import(doc)
			require.NoError(t, err)
			repeated, err := musicxml.Import(doc)
			require.NoError(t, err)
			assert.True(t, r.Notation.Equal(repeated.Notation), "identical raw nonfinite bits remain equal")
			d, err := r.Notation.AuthoredNotation(0)
			require.NoError(t, err)
			f := authored18Field(t, authored18Only(t, d, "root-alter"), "#text")
			require.NotNil(t, f.Raw)
			assert.Equal(t, "decimal", f.Raw.Kind)
			assert.Equal(t, math.Float64bits(v), math.Float64bits(f.Raw.Decimal))
			assert.Nil(t, f.Value)
			assert.Equal(t, "authored-number-invalid", f.Reading.Reason)
		})
	}
}

func TestAuthored18NaNPayloadEqualityAndRawPresence(t *testing.T) {
	t.Parallel()
	importWith := func(bits uint64) *musicxml.Notation {
		doc := decodeText(t, onePart(authored18Bar("1", authored18Harmony(`<root><root-step>C</root-step><root-alter>0</root-alter></root><kind>major</kind>`), authored18Note("n", "1", "1", ""))).partwise())
		authored18SetModelScalar(t, firstXMLHarmony(t, doc), "HarmonyAlter", "Value", math.Float64frombits(bits))
		r, err := musicxml.Import(doc)
		require.NoError(t, err)
		return r.Notation
	}
	a := importWith(0x7ff8000000000001)
	b := importWith(0x7ff8000000000002)
	assert.False(t, a.Equal(b), "different preserved NaN payloads are different snapshots")
	assert.True(t, a.Equal(importWith(0x7ff8000000000001)))
	implicit, _ := authored18Read(t, onePart(authored18Bar("1", authored18Direction(`<words>x</words>`), authored18Note("n", "1", "1", ""))), false)
	explicit, _ := authored18Read(t, onePart(authored18Bar("1", authored18Direction(`<words dir="ltr">x</words>`), authored18Note("n", "1", "1", ""))), false)
	assert.False(t, implicit.Notation.Equal(explicit.Notation), "equal effective defaults do not erase raw presence")
}

func TestAuthored18RoundTripDecimalAndFractionLimits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value    float64
		reason   string
		num, den int
	}{
		{0.1, "", 1, 10}, {2.5, "", 5, 2}, {-0.5, "", -1, 2},
		{math.SmallestNonzeroFloat64, "authored-number-unrepresentable", 0, 0},
		{math.MaxFloat64, "authored-number-unrepresentable", 0, 0},
	} {
		t.Run(fmt.Sprint(tc.value), func(t *testing.T) {
			t.Parallel()
			doc := decodeText(t, onePart(authored18Bar("1", authored18Harmony(`<root><root-step>C</root-step><root-alter>0</root-alter></root><kind>major</kind>`), authored18Note("n", "1", "1", ""))).partwise())
			authored18SetModelScalar(t, firstXMLHarmony(t, doc), "HarmonyAlter", "Value", tc.value)
			r, err := musicxml.Import(doc)
			require.NoError(t, err)
			d, err := r.Notation.AuthoredNotation(0)
			require.NoError(t, err)
			f := authored18Field(t, authored18Only(t, d, "root-alter"), "#text")
			require.NotNil(t, f.Raw)
			assert.Equal(t, tc.value, f.Raw.Decimal)
			if tc.reason != "" {
				assert.Nil(t, f.Value)
				assert.Equal(t, tc.reason, f.Reading.Reason)
				return
			}
			authored18Number(t, f, tc.num, tc.den, "semitones")
		})
	}
}
