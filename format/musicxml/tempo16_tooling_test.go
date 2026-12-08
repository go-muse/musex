package musicxml_test

import (
	"encoding/xml"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Change the caller-owned parsed DTO after import, without depending on its
// private parser representation. The imported immutable snapshot must survive.
func tempo16ChangeStrings(v reflect.Value) {
	if !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			tempo16ChangeStrings(v.Elem())
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).CanSet() {
				tempo16ChangeStrings(v.Field(i))
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			tempo16ChangeStrings(v.Index(i))
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString("caller changed")
		}
	}
}
func TestTempo16InputMutationAndSourceOnlyPart(t *testing.T) {
	t.Parallel()
	fixture := onePart(tempo16Bar("1", tempo16Number("quarter", "120"), c4w()))
	doc := decodeText(t, fixture.partwise())
	r, e := musicxml.Import(doc)
	require.NoError(t, e)
	part := notationID(t, r.Notation, "P1")
	before, e := r.Notation.Tempos(part)
	require.NoError(t, e)
	tempo16ChangeStrings(reflect.ValueOf(doc))
	after, e := r.Notation.Tempos(part)
	require.NoError(t, e)
	assert.Equal(t, before, after)
	graceFixture := onePart(meas("1", attributes(timeSig("4", "4")), tempo16Number("quarter", "120"), c4("", "").asGrace(`<grace/>`)))
	g, d := tempo16Read(t, graceFixture, false)
	require.Len(t, d.Declarations, 1)
	assert.True(t, d.Readings[0].Exact.IsSet())
	assert.NotNil(t, g.Notation)
}
func TestTempo16AllSourceComponentsAndNormalFields(t *testing.T) {
	t.Parallel()
	normal := func(typ string) string {
		return `<metronome-tuplet type="` + typ + `" bracket="yes" show-number="both"><actual-notes>3</actual-notes><normal-notes>2</normal-notes><normal-type>eighth</normal-type><normal-dot/></metronome-tuplet>`
	}
	body := `<direction><direction-type><metronome parentheses="no" print-object="yes"><metronome-arrows/>` + tempo16Note("quarter", `<metronome-dot/><metronome-beam number="2">begin</metronome-beam><metronome-tied type="start"/>`+normal("start")) + tempo16Note("eighth", `<metronome-beam>end</metronome-beam><metronome-tied type="stop"/>`+normal("stop")) + `<metronome-relation/>` + tempo16Note("half", "") + `</metronome></direction-type><sound tempo="108" dynamics="80"/></direction>`
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, onePart(tempo16Bar("1", body, c4w())), tw)
			require.Len(t, d.Declarations, 2)
			raw := d.Declarations[0].Metronome
			require.NotNil(t, raw)
			assert.Equal(t, new("no"), raw.Parentheses)
			assert.Equal(t, new("yes"), raw.PrintObject)
			// These trees are the literal musical input, including order and
			// absence of fields unrelated to each kind, not computed values.
			normalTree := func(typ string) musicxml.TempoComponent {
				return musicxml.TempoComponent{Kind: "metronome-tuplet", Type: new(typ), Bracket: new("yes"), ShowNumber: new("both"), Children: []musicxml.TempoComponent{
					{Kind: "actual-notes", Value: new(uint64(3))},
					{Kind: "normal-notes", Value: new(uint64(2))},
					{Kind: "normal-type", Text: new("eighth")}, {Kind: "normal-dot"},
				}}
			}
			tempo16RawTree(t, r.Notation, d.Declarations[0], []musicxml.TempoComponent{
				{Kind: "metronome-arrows"},
				{Kind: "metronome-note", Children: []musicxml.TempoComponent{
					{Kind: "metronome-type", Text: new("quarter")}, {Kind: "metronome-dot"},
					{Kind: "metronome-beam", Text: new("begin"), Number: new(uint64(2))},
					{Kind: "metronome-tied", Type: new("start")}, normalTree("start"),
				}},
				{Kind: "metronome-note", Children: []musicxml.TempoComponent{
					{Kind: "metronome-type", Text: new("eighth")},
					{Kind: "metronome-beam", Text: new("end")},
					{Kind: "metronome-tied", Type: new("stop")}, normalTree("stop"),
				}},
				{Kind: "metronome-relation", Text: new("")},
				{Kind: "metronome-note", Children: []musicxml.TempoComponent{{Kind: "metronome-type", Text: new("half")}}},
			})
			for _, kind := range []string{"metronome-arrows", "metronome-note", "metronome-type", "metronome-dot", "metronome-beam", "metronome-tied", "metronome-tuplet", "actual-notes", "normal-notes", "normal-type", "normal-dot", "metronome-relation"} {
				assert.NotEmpty(t, tempo16Components(raw.Content, kind), kind)
			}
			for _, tc := range tempo16Components(raw.Content, "metronome-tuplet") {
				assert.Equal(t, new("yes"), tc.Bracket)
				assert.Equal(t, new("both"), tc.ShowNumber)
			}
			for _, v := range tempo16Components(raw.Content, "actual-notes") {
				assert.Equal(t, new(uint64(3)), v.Value)
			}
			for _, v := range tempo16Components(raw.Content, "normal-notes") {
				assert.Equal(t, new(uint64(2)), v.Value)
			}
			assert.Empty(t, r.Report.ByElement(element(metronomeElement)))
			assert.Empty(t, r.Report.ByElement(element("metronome-note/metronome-tuplet")))
			soundLoss := r.Report.ByElement(element(directionSound))
			require.Len(t, soundLoss, 1)
			assert.Equal(t, []musicxml.Component{attr("dynamics")}, soundLoss[0].Components)
			assert.Zero(t, soundLoss[0].Reason)
		})
	}
}
func FuzzTempo16NumberAndStructure(f *testing.F) {
	for _, s := range []string{"120", "c.108", "132–144", "", "0", "1e2", "≈ 50", "unknown"} {
		f.Add(s, uint8(0))
		f.Add(s, uint8(1))
	}
	f.Fuzz(func(t *testing.T, raw string, branch uint8) {
		if len(raw) > 1024 || !utf8.ValidString(raw) {
			return
		}
		for _, ch := range raw {
			if ch != 9 && ch != 10 && ch != 13 && (ch < 32 || ch == 0xfffe || ch == 0xffff) {
				return
			}
		}
		var text strings.Builder
		require.NoError(t, xml.EscapeText(&text, []byte(raw)))
		body := `<beat-unit>quarter</beat-unit><per-minute>` + text.String() + `</per-minute>`
		if branch%2 == 1 {
			body = tempo16Note("eighth", `<metronome-tied type="start"/>`) + `<metronome-relation>` + text.String() + `</metronome-relation>` + tempo16Note("quarter", `<metronome-tied type="stop"/>`)
		}
		doc, e := mx.Decode(strings.NewReader(onePart(tempo16Bar("1", tempo16Met(body), c4w())).partwise()))
		if e != nil {
			return
		}
		r, e := musicxml.Import(doc)
		if e != nil {
			return
		}
		part := notationID(t, r.Notation, "P1")
		d, e := r.Notation.Tempos(part)
		require.NoError(t, e)
		require.Len(t, d.Declarations, 1)
		var found bool
		for _, kind := range []string{"per-minute", "metronome-relation"} {
			for _, c := range tempo16Components(d.Declarations[0].Metronome.Content, kind) {
				require.NotNil(t, c.Text)
				assert.Equal(t, raw, *c.Text)
				found = true
			}
		}
		assert.True(t, found)
		again, e := r.Notation.Tempos(part)
		require.NoError(t, e)
		assert.Equal(t, d, again)
	})
}
func BenchmarkTempo16Timeline(b *testing.B) {
	for _, size := range []int{1, 16, 128} {
		fixture := onePart()
		for i := range size {
			items := []any{}
			if i == 0 {
				items = append(items, form15Forward())
			}
			items = append(items, `<sound tempo="120"/>`, form15Note(fmt.Sprint(i)))
			if i == size-1 {
				items = append(items, form15Backward(` times="3"`))
			}
			fixture.parts[0].measures = append(fixture.parts[0].measures, form15Bar(fmt.Sprint(i+1), items...))
		}
		doc, e := mx.Decode(strings.NewReader(fixture.partwise()))
		if e != nil {
			b.Fatal(e)
		}
		r, e := musicxml.Import(doc)
		if e != nil {
			b.Fatal(e)
		}
		pp, e := r.Notation.PartProjections()
		if e != nil || len(pp) != 1 {
			b.Fatal("missing source part", e)
		}
		part := pp[0].Node
		o := tempo16Options(part)
		perf, e := r.Notation.Performance(musicxml.PerformanceOptions{})
		if e != nil {
			b.Fatal(e)
		}
		form, e := r.Notation.Form(part)
		if e != nil {
			b.Fatal(e)
		}
		tl, e := r.Notation.SourceTempo(o)
		if e != nil {
			b.Fatal(e)
		}
		first, last := tempo16Point(form, 0, "start"), tempo16Point(form, len(form.Measures)-1, "end")
		for _, kind := range []string{"SourceTempo", "PerformanceTempo", "StateAt", "Between", "Projection", "Data"} {
			b.Run(fmt.Sprintf("%s/%d", kind, size), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					var err error
					switch kind {
					case "SourceTempo":
						_, err = r.Notation.SourceTempo(o)
					case "PerformanceTempo":
						_, err = perf.Tempo(o)
					case "StateAt":
						_, err = tl.StateAt(last)
					case "Between":
						_, err = tl.Between(first, last, 6, rounding.HalfEven)
					case "Projection":
						_, err = tl.Projection()
					case "Data":
						_, err = tl.Data()
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
func ExampleNotation_SourceTempo() {
	fixture := onePart(tempo16Bar("1", tempo16Number("quarter", "120"), c4w()))
	doc, err := mx.Decode(strings.NewReader(fixture.partwise()))
	if err != nil {
		panic(err)
	}
	r, err := musicxml.Import(doc)
	if err != nil {
		panic(err)
	}
	parts, err := r.Notation.PartProjections()
	if err != nil {
		panic(err)
	}
	part := parts[0].Node
	raw, err := r.Notation.Tempos(part)
	if err != nil {
		panic(err)
	}
	tl, err := r.Notation.SourceTempo(musicxml.TempoOptions{Scope: musicxml.TempoScope{Parts: []score.StructureID{part}}})
	if err != nil {
		panic(err)
	}
	projection, err := tl.Projection()
	if err != nil {
		panic(err)
	}
	fmt.Println(len(raw.Declarations), raw.Readings[0].Exact.MustQuartersPerMinute())
	fmt.Println(projection.Map.IsSet(), projection.Reading.Resolution == score.ResolutionResolved)
	chosen, err := r.Notation.SourceTempo(musicxml.TempoOptions{Scope: musicxml.TempoScope{Parts: []score.StructureID{part}}, AbsoluteRole: "main"})
	if err != nil {
		panic(err)
	}
	explicit, err := chosen.Projection()
	if err != nil {
		panic(err)
	}
	fmt.Println(explicit.Map.IsSet(), explicit.Reading.Resolution == score.ResolutionResolved)
	// Output:
	// 1 120/1
	// false false
	// true true
}
