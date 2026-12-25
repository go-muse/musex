package musicxml_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInput19PresenceAndDefaults(t *testing.T) {
	t.Parallel()
	text := onePart(materialBar(c4("4", "quarter").withAlter("0").withAttrs(` id="a" print-object="yes"`))).partwise()
	text = strings.Replace(text, ` version="4.0"`, "", 1)
	r := input19XML(t, text)
	for _, tc := range []struct {
		path, effective string
		def             musicxml.InputDefault
	}{
		{"/score-partwise/@version", "1.0", musicxml.DefaultSchema},
		{"/score-partwise/part/measure/@implicit", "no", musicxml.DefaultDescription},
		{"/score-partwise/part/measure/@non-controlling", "no", musicxml.DefaultDescription},
	} {
		f := input19Field(t, r.Input, "", tc.path)
		assert.Equal(t, musicxml.PresenceAbsent, f.Presence)
		assert.Equal(t, musicxml.OriginUnknown, f.Origin)
		assert.Equal(t, "absent", f.Reason)
		assert.Nil(t, f.Text)
		require.NotNil(t, f.EffectiveText)
		assert.Equal(t, tc.effective, *f.EffectiveText)
		assert.Equal(t, tc.def, f.Default)
	}
	path := "/score-partwise/part/measure/note/pitch/alter"
	f := input19Field(t, r.Input, "", path)
	input19Number(t, f, "0", "0")
	assert.Equal(t, musicxml.PresencePresent, f.Presence)
	assert.Equal(t, musicxml.OriginModel, f.Origin)
	assert.Equal(t, musicxml.DefaultNone, f.Default)
	for _, property := range []string{"content", "number", "presence", "origin", "occurrence"} {
		input19FidelityState(t, r.Input, "", path, property, musicxml.FidelityPreserved)
	}
	_, exists := r.Input.Field(musicxml.InputAddress{Path: "/score-partwise/part/measure/note/accidental/@cautionary"})
	assert.False(t, exists, "absent object has no invented nested fields")
	explicit := input19XML(t, strings.Replace(text, `<measure number="1"`, `<measure implicit="no" number="1"`, 1))
	f = input19Field(t, explicit.Input, "", "/score-partwise/part/measure/@implicit")
	assert.Equal(t, musicxml.PresencePresent, f.Presence)
	assert.Equal(t, musicxml.OriginModel, f.Origin)
	assert.Equal(t, musicxml.DefaultNone, f.Default)
	assert.False(t, explicit.Input.Equal(r.Input))
	for _, title := range []string{"", "<title/>"} {
		opus := input19XML(t, `<opus>`+title+`</opus>`)
		f = input19Field(t, opus.Input, "", "/opus/title")
		if title == "" {
			assert.Equal(t, musicxml.PresenceAbsent, f.Presence)
			assert.Nil(t, f.Text)
		} else {
			assert.Equal(t, musicxml.PresencePresent, f.Presence)
			require.NotNil(t, f.Text)
			assert.Empty(t, *f.Text)
		}
	}
}

func TestInput19CanonicalNamespaceAddressesAcrossPrefixesAndModel(t *testing.T) {
	t.Parallel()
	for _, prefix := range []string{"xlink", "q"} {
		t.Run(prefix, func(t *testing.T) {
			t.Parallel()
			text := `<opus xmlns:` + prefix + `="http://www.w3.org/1999/xlink"><score ` + prefix + `:href="a.xml#f" ` + prefix + `:show="replace"/><score ` + prefix + `:href="b.xml"/></opus>`
			input19Forms(t, text, func(t *testing.T, r *musicxml.Result, entry string) { input19CanonicalLinks(t, r.Input, entry) })
			model, err := musicxml.Import(decodeText(t, text))
			require.NoError(t, err)
			input19CanonicalLinks(t, model.Input, "")
		})
	}
}

func input19CanonicalLinks(t *testing.T, in *musicxml.Input, entry string) {
	t.Helper()
	links := in.Links()
	require.Len(t, links, 2)
	for i, path := range []string{"/opus/score/@{http://www.w3.org/1999/xlink}href", "/opus/score[2]/@{http://www.w3.org/1999/xlink}href"} {
		assert.Equal(t, musicxml.InputAddress{Entry: entry, Path: path}, links[i].Address)
		field := input19Field(t, in, entry, path)
		assert.Equal(t, links[i].Href, *field.Text)
	}
	for _, prefix := range []string{"xlink", "q"} {
		_, found := in.Field(musicxml.InputAddress{Entry: entry, Path: "/opus/score/@" + prefix + ":href"})
		assert.False(t, found, "prefixed alias is not a canonical address")
	}
	show := input19Field(t, in, entry, "/opus/score/@{http://www.w3.org/1999/xlink}show")
	assert.Equal(t, musicxml.PresencePresent, show.Presence)
	assert.Equal(t, musicxml.DefaultNone, show.Default)
	if in.Kind() != musicxml.InputModel {
		assert.Equal(t, musicxml.OriginModel, show.Origin)
		assert.Nil(t, show.OriginEvidence)
	}
}

func TestInput19PartwiseTimewiseRepeatedPrintedNumbers(t *testing.T) {
	t.Parallel()
	bar := func(id, step string, octave int) xmeasure {
		return meas("A", attributes(divisions("1"), timeSig("1", "4")), pitched(step, octave, "1", "quarter").withAttrs(` id="`+id+`"`)).withAttrs(` id="m` + map[string]string{"c": "1", "d": "2", "g": "1b", "a": "2b"}[id] + `" implicit="no"`)
	}
	f := xdoc{parts: []xpart{{id: "P1", measures: []xmeasure{bar("c", "C", 4), bar("d", "D", 4)}}, {id: "P2", measures: []xmeasure{bar("g", "G", 3), bar("a", "A", 3)}}}}
	for _, tw := range []bool{false, true} {
		t.Run(map[bool]string{false: "partwise", true: "timewise"}[tw], func(t *testing.T) {
			t.Parallel()
			text, root := f.partwise(), "/score-partwise"
			if tw {
				text, root = f.timewise(), "/score-timewise"
			}
			r := input19XML(t, text)
			assert.Equal(t, strings.TrimPrefix(root, "/"), r.Input.Root())
			for i, tc := range []struct {
				id, step      string
				part, measure int
			}{{"c", "C", 1, 1}, {"d", "D", 1, 2}, {"g", "G", 2, 1}, {"a", "A", 2, 2}} {
				part, measure := "/part", "/measure"
				if tc.part > 1 {
					part += "[2]"
				}
				if tc.measure > 1 {
					measure += "[2]"
				}
				base := root + part + measure
				if tw {
					base = root + measure + part
				}
				got := input19Field(t, r.Input, "", base+"/note/pitch/step")
				require.NotNil(t, got.Text)
				assert.Equal(t, tc.step, *got.Text)
				input19Number(t, input19Field(t, r.Input, "", base+"/note/duration"), "1", "1")
				assert.Equal(t, notationID(t, r.Notation, tc.id), got.Address.Node)
				got.Address.Node = score.StructureID(999999 + i)
				found, ok := r.Input.Field(got.Address)
				require.True(t, ok)
				assert.Equal(t, tc.step, *found.Text)
			}
			for j, id := range []string{"m1", "m2"} {
				path := root + "/part/measure"
				if tw {
					path = root + "/measure"
				}
				if j > 0 {
					path += "[2]"
				}
				got := input19Field(t, r.Input, "", path+"/@id")
				require.NotNil(t, got.Text)
				assert.Equal(t, id, *got.Text)
				number := input19Field(t, r.Input, "", path+"/@number")
				assert.Equal(t, "A", *number.Text)
				if tw {
					assert.Zero(t, got.Address.Node, "outer measure has two normalized carriers")
				}
			}
			rows, err := r.Notation.Notes(score.StructureScope{})
			require.NoError(t, err)
			require.Len(t, rows, 4)
		})
	}
}

func TestInput19ActiveChoiceBijectionAndMissingOperands(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(`<attributes><key><key-step>C</key-step><key-alter>1.00000000000000000001</key-alter><key-step>D</key-step><key-alter>0.5</key-alter></key></attributes>`, c4("4", "quarter")))
	r := input19XML(t, f.partwise())
	base := "/score-partwise/part/measure/attributes[2]/key"
	seen := make(map[string]bool)
	for _, field := range r.Input.Fields() {
		assert.False(t, seen[field.Address.Entry+field.Address.Path], "duplicate address %s", field.Address.Path)
		seen[field.Address.Entry+field.Address.Path] = true
		if strings.HasPrefix(field.Address.Path, base+"/key-") {
			assert.Equal(t, musicxml.PresencePresent, field.Presence)
		}
	}
	for _, suffix := range []string{"/key-step", "/key-step[2]", "/key-alter", "/key-alter[2]"} {
		field := input19Field(t, r.Input, "", base+suffix)
		assert.Equal(t, "KeyContent", field.OwnerType)
	}
	input19Number(t, input19Field(t, r.Input, "", base+"/key-alter"), "1.00000000000000000001", "1")
	_, ok := r.Input.Field(musicxml.InputAddress{Path: base + "/key-accidental"})
	assert.False(t, ok)
	doc := decodeText(t, f.partwise())
	pw, _ := mx.AsScorePartwise(doc)
	key := &pw.Part[0].Measure[0].Content[1].Attributes.Key[0]
	key.Content = append(mx.KeyContents{{}}, key.Content...)
	model, err := musicxml.Import(doc)
	require.NoError(t, err)
	assert.Equal(t, 4, lenKeyChoiceFields(model.Input.Fields(), base))
	key.Content = mx.KeyContents{{KeyStep: new(mx.Step("C")), KeyAlter: new(mx.Semitones(0.5))}}
	multi, err := musicxml.Import(doc)
	require.NoError(t, err, "this raw key choice has no new mandatory shape rejection")
	assert.Equal(t, 2, lenKeyChoiceFields(multi.Input.Fields(), base))
	input19Number(t, input19Field(t, multi.Input, "", base+"/key-alter"), "", "1/2")
	// Required duration has no default, but grace deliberately has no operand.
	missing := onePart(materialBar(c4("", "quarter"))).partwise()
	refused, err := musicxml.ImportXML(strings.NewReader(missing))
	e := requireRefusal(t, refused, err, musicxml.ErrInconsistent)
	assert.NotErrorIs(t, err, musicxml.ErrNotRead)
	require.NotNil(t, e.Input)
	absent := input19Field(t, e.Input, "", "/score-partwise/part/measure/note/duration")
	assert.Equal(t, musicxml.PresenceAbsent, absent.Presence)
	assert.Nil(t, absent.Number)
	grace := input19XML(t, onePart(materialBar(c4("", "eighth").asGrace(`<grace/>`))).partwise())
	g := input19Field(t, grace.Input, "", "/score-partwise/part/measure/note/duration")
	assert.Equal(t, musicxml.PresenceAbsent, g.Presence)
	assert.Nil(t, g.Number)
}

func TestInput19MissingTimewisePartDoesNotInventFields(t *testing.T) {
	t.Parallel()
	f := xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{meas("A", attributes(divisions("1"), timeSig("1", "4")), c4("1", "quarter")), meas("A", c4("1", "quarter")), meas("A", c4("1", "quarter"))}},
		{id: "P2", measures: []xmeasure{meas("A", attributes(divisions("1"), timeSig("1", "4")), pitched("G", 3, "1", "quarter")), meas("A").absent(), meas("A", pitched("G", 3, "1", "quarter"))}},
	}}
	r := input19XML(t, f.timewise())
	_, ok := r.Input.Field(musicxml.InputAddress{Path: "/score-timewise/measure[2]/part[2]/note/duration"})
	assert.False(t, ok)
	input19Number(t, input19Field(t, r.Input, "", "/score-timewise/measure[3]/part[2]/note/duration"), "1", "1")
}

func lenKeyChoiceFields(fields []musicxml.InputField, base string) int {
	n := 0
	for _, f := range fields {
		if strings.HasPrefix(f.Address.Path, base+"/key-step") || strings.HasPrefix(f.Address.Path, base+"/key-alter") {
			n++
		}
	}
	return n
}
