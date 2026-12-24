package musicxml_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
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
	assert.Equal(t, musicxml.OriginWritten, f.Origin)
	assert.Equal(t, musicxml.DefaultNone, f.Default)
	for _, property := range []string{"content", "number", "presence", "origin", "occurrence"} {
		input19FidelityState(t, r.Input, "", path, property, musicxml.FidelityPreserved)
	}
	_, exists := r.Input.Field(musicxml.InputAddress{Path: "/score-partwise/part/measure/note/accidental/@cautionary"})
	assert.False(t, exists, "absent object has no invented nested fields")
	explicit := input19XML(t, strings.Replace(text, `<measure number="1"`, `<measure implicit="no" number="1"`, 1))
	f = input19Field(t, explicit.Input, "", "/score-partwise/part/measure/@implicit")
	assert.Equal(t, musicxml.PresencePresent, f.Presence)
	assert.Equal(t, musicxml.OriginWritten, f.Origin)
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

func TestInput19EntityAndDTDProvenance(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, path string
		origin           musicxml.InputOrigin
	}{
		{"DTD default", `<!DOCTYPE opus [<!ATTLIST score xlink:show CDATA "replace">]><opus xmlns:xlink="http://www.w3.org/1999/xlink"><score xlink:href="a.xml"/></opus>`, "/opus/score/@{http://www.w3.org/1999/xlink}show", musicxml.OriginDTDDefault},
		{"literal same DTD", `<!DOCTYPE opus [<!ENTITY target "a.xml">]><opus xmlns:xlink="http://www.w3.org/1999/xlink"><score xlink:href="a.xml"/></opus>`, "/opus/score/@{http://www.w3.org/1999/xlink}href", musicxml.OriginWritten},
		{"entity attribute", `<!DOCTYPE opus [<!ENTITY target "a.xml">]><opus xmlns:xlink="http://www.w3.org/1999/xlink"><score xlink:href="&target;"/></opus>`, "/opus/score/@{http://www.w3.org/1999/xlink}href", musicxml.OriginWritten},
		{"entity markup", `<!DOCTYPE opus [<!ENTITY child "<score xlink:href='a.xml'/>">]><opus xmlns:xlink="http://www.w3.org/1999/xlink">&child;</opus>`, "/opus/score/@{http://www.w3.org/1999/xlink}href", musicxml.OriginEntity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := input19XML(t, tc.text)
			// Use the pinned public origin Location spelling, including expanded
			// QNames, rather than inventing a prefix for the namespace.
			var f *musicxml.InputField
			for _, field := range r.Input.Fields() {
				slot := "Href"
				if tc.name == "DTD default" {
					slot = "Show"
				}
				if field.Field == slot && field.OwnerType == "OpusScore" {
					v := field
					f = &v
					break
				}
			}
			require.NotNil(t, f)
			assert.Equal(t, tc.path, f.Address.Path)
			assert.Equal(t, musicxml.PresencePresent, f.Presence)
			assert.Equal(t, tc.origin, f.Origin)
			require.NotNil(t, f.OriginEvidence)
			if tc.origin == musicxml.OriginEntity {
				assert.NotEmpty(t, f.OriginEvidence.Ancestry)
			}
			if tc.origin == musicxml.OriginWritten {
				assert.Equal(t, "physical", string(f.OriginEvidence.Kind))
				assert.Equal(t, "known", string(f.OriginEvidence.Specified.State))
				assert.True(t, f.OriginEvidence.Specified.Value)
				assert.Equal(t, "known", string(f.OriginEvidence.Physical.State))
				assert.Equal(t, "known", string(f.OriginEvidence.AncestryComplete.State))
				assert.True(t, f.OriginEvidence.AncestryComplete.Value)
				assert.Empty(t, f.OriginEvidence.Ancestry)
				assert.Equal(t, new("a.xml"), f.Text)
			}
			got := input19Field(t, r.Input, "", f.Address.Path)
			assert.Equal(t, f.Address.Path, got.Address.Path)
			assert.Contains(t, f.Address.Path, "/opus/score/@")
			matches := 0
			require.NotNil(t, f.OriginEvidence.Attribute)
			for _, context := range r.Input.Checks().SourceXML.Context {
				if context.SourceOrigin != nil && context.SourceOrigin.Attribute != nil && context.SourceOrigin.Subject == f.OriginEvidence.Subject && *context.SourceOrigin.Attribute == *f.OriginEvidence.Attribute {
					matches++
					assert.Equal(t, context.SourceOrigin, f.OriginEvidence, "the retained evidence must belong to this field occurrence")
				}
			}
			require.Equal(t, 1, matches)
		})
	}
	text := input19Width("&n;")
	text = `<!DOCTYPE score-partwise [<!ENTITY n "1.00000000000000000001">]>` + strings.TrimPrefix(text, xmlDeclaration)
	r := input19XML(t, text)
	f := input19Field(t, r.Input, "", "/score-partwise/part/measure/@width")
	input19Number(t, f, "1.00000000000000000001", "100000000000000000001/100000000000000000000")
	assert.Equal(t, musicxml.OriginWritten, f.Origin, "numeric entity changes value text, not the physical occurrence")
}

func TestInput19RequiredHrefZeroDoesNotInventSourcePresence(t *testing.T) {
	t.Parallel()
	const path = "/opus/score/@{http://www.w3.org/1999/xlink}href"
	for _, explicit := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing", true: "explicit empty"}[explicit], func(t *testing.T) {
			attribute := ""
			if explicit {
				attribute = ` xlink:href=""`
			}
			input19Forms(t, `<opus xmlns:xlink="http://www.w3.org/1999/xlink"><score`+attribute+`/></opus>`, func(t *testing.T, r *musicxml.Result, entry string) {
				f := input19Field(t, r.Input, entry, path)
				assert.Equal(t, new(""), f.Text, "decoded nonpointer zero remains available")
				if explicit {
					assert.Equal(t, musicxml.PresencePresent, f.Presence)
					assert.Equal(t, musicxml.OriginWritten, f.Origin)
					require.NotNil(t, f.OriginEvidence)
					assert.Equal(t, "physical", string(f.OriginEvidence.Kind))
					assert.Equal(t, "known", string(f.OriginEvidence.Specified.State))
					assert.True(t, f.OriginEvidence.Specified.Value)
					assert.Equal(t, "known", string(f.OriginEvidence.Physical.State))
					assert.Equal(t, path, f.OriginEvidence.Physical.Value.Path)
					assert.Equal(t, entry, f.OriginEvidence.Physical.Value.Entry)
					for _, property := range []string{"presence", "origin"} {
						input19FidelityState(t, r.Input, entry, path, property, musicxml.FidelityPreserved)
					}
				} else {
					assert.Equal(t, musicxml.PresenceUnknown, f.Presence)
					assert.Equal(t, musicxml.OriginUnknown, f.Origin)
					assert.NotEmpty(t, f.Reason)
					for _, a := range input19Assessment(t, r.Input, entry, path, "presence") {
						assert.Contains(t, []musicxml.FidelityState{musicxml.FidelityUnavailable, musicxml.FidelityLimited}, a.State)
						assert.NotEmpty(t, a.Reason)
					}
					input19FidelityState(t, r.Input, entry, path, "origin", musicxml.FidelityUnavailable)
				}
				optional := input19Field(t, r.Input, entry, "/opus/score/@{http://www.w3.org/1999/xlink}title")
				assert.Equal(t, musicxml.PresenceAbsent, optional.Presence)
				assert.Nil(t, optional.Text)
				assert.Equal(t, musicxml.OriginUnknown, optional.Origin)
				assert.Equal(t, "absent", optional.Reason)
				input19FidelityState(t, r.Input, entry, optional.Address.Path, "presence", musicxml.FidelityPreserved)
			})
		})
	}
	doc := &mx.OpusDocument{}
	doc.AddScore(&mx.OpusScore{})
	doc.AddScore(&mx.OpusScore{Title: new("")})
	r, err := musicxml.Import(doc)
	require.NoError(t, err)
	f := input19Field(t, r.Input, "", path)
	assert.Equal(t, musicxml.PresencePresent, f.Presence)
	assert.Equal(t, musicxml.OriginModel, f.Origin)
	assert.Equal(t, new(""), f.Text)
	assert.Nil(t, f.OriginEvidence)
	for _, property := range []string{"presence", "origin"} {
		a := input19FidelityState(t, r.Input, "", path, property, musicxml.FidelityPreserved)
		assert.Empty(t, a.Reason)
		assert.Empty(t, a.Limit)
	}
	optional := input19Field(t, r.Input, "", "/opus/score/@{http://www.w3.org/1999/xlink}title")
	assert.Equal(t, musicxml.PresenceAbsent, optional.Presence)
	assert.Nil(t, optional.Text)
	assert.Equal(t, musicxml.OriginUnknown, optional.Origin)
	assert.Equal(t, "absent", optional.Reason)
	a := input19FidelityState(t, r.Input, "", optional.Address.Path, "presence", musicxml.FidelityPreserved)
	assert.Empty(t, a.Limit)
	a = input19FidelityState(t, r.Input, "", optional.Address.Path, "origin", musicxml.FidelityUnavailable)
	assert.Equal(t, "absent", a.Reason)
	assert.Empty(t, a.Limit)
	optional = input19Field(t, r.Input, "", "/opus/score[2]/@{http://www.w3.org/1999/xlink}title")
	assert.Equal(t, musicxml.PresencePresent, optional.Presence)
	assert.Equal(t, musicxml.OriginModel, optional.Origin)
	assert.Equal(t, new(""), optional.Text)
	assert.Nil(t, optional.OriginEvidence)
	for _, property := range []string{"presence", "origin"} {
		a = input19FidelityState(t, r.Input, "", optional.Address.Path, property, musicxml.FidelityPreserved)
		assert.Empty(t, a.Reason)
		assert.Empty(t, a.Limit)
	}
}

func TestInput19SyntheticMXLOriginUsesPrimaryAdoption(t *testing.T) {
	t.Parallel()
	texts := map[string]string{
		"scores/first.xml":  `<!DOCTYPE opus [<!ENTITY first "<score xlink:href='first-child.xml'/>">]><opus xmlns:xlink="http://www.w3.org/1999/xlink">&first;</opus>`,
		"scores/second.xml": `<!DOCTYPE opus [<!ENTITY second "<score xlink:href='second-child.xml'/>">]><opus xmlns:xlink="http://www.w3.org/1999/xlink">&second;</opus>`,
	}
	for _, primary := range []string{"scores/first.xml", "scores/second.xml"} {
		t.Run(primary, func(t *testing.T) {
			t.Parallel()
			other, entity := "scores/second.xml", "first"
			if primary == other {
				other, entity = "scores/first.xml", "second"
			}
			b := input19Archive(t, input19Container(`<rootfile full-path="`+primary+`"/><rootfile full-path="`+other+`"/>`),
				input19Entry{other, texts[other]}, input19Entry{primary, texts[primary]})
			r, err := musicxml.ImportMXL(bytes.NewReader(b))
			require.NoError(t, err)
			assert.Equal(t, primary, r.Input.Entry())
			field := input19Field(t, r.Input, primary, "/opus/score/@{http://www.w3.org/1999/xlink}href")
			assert.Equal(t, new(entity+"-child.xml"), field.Text)
			assert.Equal(t, musicxml.OriginEntity, field.Origin)
			require.NotNil(t, field.OriginEvidence)
			require.Len(t, field.OriginEvidence.Ancestry, 1)
			assert.Equal(t, entity, field.OriginEvidence.Ancestry[0].Entity)
			primaryReport := input19PrimarySourceReport(t, r.Input)
			matches := 0
			for _, c := range primaryReport.Context {
				if o := c.SourceOrigin; o != nil && o.Attribute != nil && o.Attribute.Local == "href" && o.Attribute.Space == "http://www.w3.org/1999/xlink" {
					matches++
					assert.Equal(t, o, field.OriginEvidence)
				}
			}
			require.Equal(t, 1, matches)
			opts := input19InspectionOptions()
			independent, err := mx.InspectMXL(t.Context(), bytes.NewReader(b), mx.MXLAssessmentOptions{Graph: mx.MXLGraphOptions{
				Profile: mx.ProfileMXLSourceSemantics, Context: opts.Context, Dictionaries: opts.Dictionaries,
			}})
			require.NoError(t, err)
			input19SameRawBundle(t, independent, r.Input.Checks().SourceMXL)
			entries := map[string]bool{}
			for a := range independent.AdoptionContexts() {
				if a.ArchiveEntry != primary && a.ArchiveEntry != other {
					continue
				}
				entries[a.ArchiveEntry] = true
				for id, report := range independent.Resources() {
					if id != a.Assessment {
						continue
					}
					root := false
					for _, c := range report.Context {
						if o := c.SourceOrigin; o != nil && o.Attribute == nil && o.Physical.Value.Path == "/opus" {
							root = true
							assert.Equal(t, a.ArchiveEntry, o.Physical.Value.Entry)
						}
					}
					assert.True(t, root, "the competing report has its own physical root anchor")
				}
			}
			assert.Equal(t, map[string]bool{primary: true, other: true}, entries)
		})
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
		assert.Equal(t, musicxml.OriginWritten, show.Origin)
		require.NotNil(t, show.OriginEvidence)
		assert.Equal(t, "/opus/score/@{http://www.w3.org/1999/xlink}show", show.OriginEvidence.Physical.Value.Path)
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

func TestInput19UnknownSyntheticOriginDoesNotDiscardExactNumber(t *testing.T) {
	t.Parallel()
	// An unknown source child prevents a schema/structural prerequisite for
	// ordinal-only matching of this entity-created note to the model. Numeric
	// binding still comes directly from the original SourceValues owners.
	child := c4("1.00000000000000000001", "quarter").withAttrs(` id="a"`).String()
	child = strings.Replace(child, "</pitch>", "</pitch><future/>", 1)
	text := onePart(materialBar("&n;")).partwise()
	text = `<!DOCTYPE score-partwise [<!ENTITY n '` + child + `'>]>` + strings.TrimPrefix(text, xmlDeclaration)
	r := input19XML(t, text)
	f := input19Field(t, r.Input, "", "/score-partwise/part/measure/note/duration")
	input19Number(t, f, "1.00000000000000000001", "100000000000000000001/100000000000000000000")
	assert.Equal(t, musicxml.PresencePresent, f.Presence)
	assert.Equal(t, musicxml.OriginUnknown, f.Origin)
	assert.NotEmpty(t, f.Reason)
	for _, property := range []string{"content", "number", "presence"} {
		input19FidelityState(t, r.Input, "", f.Address.Path, property, musicxml.FidelityPreserved)
	}
	input19FidelityState(t, r.Input, "", f.Address.Path, "origin", musicxml.FidelityUnavailable)
	assert.Equal(t, "100000000000000000001/1600000000000000000000", material(t, r.Notation, "a").Time.Length.String())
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
	input19Number(t, input19Field(t, r.Input, "", base+"/key-alter"), "1.00000000000000000001", "100000000000000000001/100000000000000000000")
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
	e := input19Failure(t, missing, musicxml.ErrNotRead, "incomplete-source-values", "/score-partwise/part/measure/note/duration")
	assert.Equal(t, musicxml.PresenceAbsent, e.Field.Presence)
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

func input19PrimarySourceReport(t *testing.T, in *musicxml.Input) validation.Report {
	t.Helper()
	checks := in.Checks()
	if in.Kind() == musicxml.InputXML {
		require.NotNil(t, checks.SourceXML)
		return *checks.SourceXML
	}
	require.NotNil(t, checks.SourceMXL)
	for adoption := range checks.SourceMXL.AdoptionContexts() {
		if adoption.ArchiveEntry != in.Entry() {
			continue
		}
		for id, report := range checks.SourceMXL.Resources() {
			if id == adoption.Assessment {
				return report
			}
		}
	}
	require.FailNow(t, "missing primary source report", "%s", in.Entry())
	return validation.Report{}
}

func TestInput19SyntheticOriginsSurviveUnrelatedSemanticViolation(t *testing.T) {
	t.Parallel()
	first := c4("1.00000000000000000001", "quarter").withAttrs(` id="first"`).String()
	first = strings.Replace(first, "</note>", `<beam number="1">begin</beam><beam number="1">end</beam></note>`, 1)
	second := pitched("D", 4, "2", "half").withAttrs(` id="second"`).String()
	for _, dtd := range []bool{false, true} {
		t.Run(map[bool]string{false: "entity", true: "DTD attribute"}[dtd], func(t *testing.T) {
			t.Parallel()
			declarations := `<!ENTITY first '` + first + `'><!ENTITY second '` + second + `'>`
			body := "&first;&second;"
			if dtd {
				declarations = `<!ATTLIST note print-object CDATA "yes">`
				body = first + second
			}
			text := onePart(meas("1", attributes(divisions("1"), timeSig("4", "4")), body)).partwise()
			text = `<!DOCTYPE score-partwise [` + declarations + `]>` + strings.TrimPrefix(text, xmlDeclaration)
			input19Forms(t, text, func(t *testing.T, r *musicxml.Result, entry string) {
				report := input19PrimarySourceReport(t, r.Input)
				assert.True(t, report.Requested)
				assert.Equal(t, "well-formed", string(report.Syntax))
				assert.Equal(t, "violated", string(report.Conformance))
				assert.True(t, report.InputComplete)
				assert.True(t, report.AssessmentComplete)
				assert.False(t, report.DiagnosticsTruncated)
				semanticFailure := false
				for _, f := range report.Findings {
					assert.False(t, strings.HasPrefix(string(f.Rule.ID), "MX40-XSD-musicxml-"), "positive schema gate cannot contain a negative XSD finding")
					if f.Rule.ID == "MX40-LOCAL-beam-number-distinct" && f.Outcome == "fail" {
						semanticFailure = true
					}
				}
				require.True(t, semanticFailure)
				for _, suffix := range []string{"binding", "declaration", "attributes", "scalar", "content", "identity"} {
					key := validation.RuleKey{ID: validation.RuleID("MX40-XSD-musicxml-" + suffix), Revision: 2}
					assert.Contains(t, report.Profile.Required, key)
					matched := 0
					for _, support := range report.Profile.Support {
						if support.Rule == key {
							matched++
							assert.Equal(t, "available", string(support.State))
						}
					}
					assert.Equal(t, 1, matched, "active exact schema rule support must be explicit")
				}
				seen := map[validation.NodeRef]bool{}
				for i, entity := range []string{"first", "second"} {
					base := "/score-partwise/part/measure/note"
					if i > 0 {
						base += "[2]"
					}
					path := base + "/duration"
					origin := musicxml.OriginEntity
					if dtd {
						path = base + "/@print-object"
						origin = musicxml.OriginDTDDefault
					}
					field := input19Field(t, r.Input, entry, path)
					assert.Equal(t, musicxml.PresencePresent, field.Presence)
					assert.Equal(t, origin, field.Origin)
					require.NotNil(t, field.OriginEvidence)
					assert.False(t, seen[field.OriginEvidence.Subject], "synthetic siblings require distinct origin subjects")
					seen[field.OriginEvidence.Subject] = true
					assert.Equal(t, "known", string(field.OriginEvidence.Specified.State))
					assert.False(t, field.OriginEvidence.Specified.Value)
					assert.Equal(t, "known", string(field.OriginEvidence.AncestryComplete.State))
					assert.True(t, field.OriginEvidence.AncestryComplete.Value)
					assert.Equal(t, "absent", string(field.OriginEvidence.Physical.State))
					assert.Empty(t, field.OriginEvidence.Physical.Value.Path)
					assert.Nil(t, field.OriginEvidence.Physical.Value.Position)
					assert.Equal(t, "known", string(field.OriginEvidence.Declaration.State))
					if dtd {
						assert.Equal(t, "default", string(field.OriginEvidence.Kind))
						assert.Equal(t, new("yes"), field.Text)
						require.NotNil(t, field.OriginEvidence.Attribute)
						assert.Equal(t, "print-object", field.OriginEvidence.Attribute.Local)
					} else {
						assert.Equal(t, "entity", string(field.OriginEvidence.Kind))
						require.NotEmpty(t, field.OriginEvidence.Ancestry)
						assert.Equal(t, entity, field.OriginEvidence.Ancestry[0].Entity, "repeated synthetic occurrences must not borrow a sibling's evidence")
						assert.Equal(t, "known", string(field.OriginEvidence.Use.State))
					}
					input19FidelityState(t, r.Input, entry, path, "origin", musicxml.FidelityPreserved)
				}
				input19Number(t, input19Field(t, r.Input, entry, "/score-partwise/part/measure/note/duration"), "1.00000000000000000001", "100000000000000000001/100000000000000000000")
			})
		})
	}
}
