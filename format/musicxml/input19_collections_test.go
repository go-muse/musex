package musicxml_test

import (
	"bytes"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	mx "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func input19OpusResult(t *testing.T, r *musicxml.Result) {
	t.Helper()
	require.NotNil(t, r.Input)
	assert.True(t, r.Input.IsSet())
	assert.Equal(t, "opus", r.Input.Root())
	assert.NotNil(t, r.Report)
	assert.Nil(t, r.Notation)
	assert.Nil(t, r.Parts)
	assert.Nil(t, r.Score)
	assert.Nil(t, r.Tracks())
	assert.False(t, r.TempoMap.IsSet())
	assert.Equal(t, musicxml.CheckPassed, r.Input.Checks().Musex)
	for _, a := range input19Assessment(t, r.Input, r.Input.Entry(), "", "interpretation") {
		assert.Equal(t, musicxml.FidelityNotApplicable, a.State)
	}
}

func TestInput19OpusAllEntryPoints(t *testing.T) {
	t.Parallel()
	for _, text := range []string{`<opus/>`, `<opus><title/></opus>`, `<opus version="3.1" xmlns:xlink="http://www.w3.org/1999/xlink"><title>Collection</title><opus><title>Nested</title><score xlink:href="a.xml#one" xlink:type="simple" xlink:role="urn:role" xlink:title="First" xlink:show="replace" xlink:actuate="onRequest" new-page="no"/></opus><score xlink:href="a.xml#one"/><score xlink:href="a.xml#two"/></opus>`} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			input19Forms(t, text, func(t *testing.T, r *musicxml.Result, _ string) {
				input19OpusResult(t, r)
				if strings.Contains(text, "Nested") {
					d, ok := mx.AsOpusDocument(r.Input.Document())
					require.True(t, ok)
					require.Len(t, d.Content, 3)
					require.NotNil(t, d.Content[0].Opus)
					assert.Equal(t, new("Nested"), d.Content[0].Opus.Title)
					assert.Equal(t, "a.xml#one", d.Content[0].Opus.Content[0].Score.Href)
					assert.Equal(t, new("3.1"), d.Version)
					links := r.Input.Links()
					require.Len(t, links, 3)
					assert.Equal(t, "one", links[0].Fragment)
					assert.Equal(t, "two", links[2].Fragment)
				}
			})
			r, err := musicxml.Import(decodeText(t, text))
			require.NoError(t, err)
			input19OpusResult(t, r)
			assert.Equal(t, musicxml.InputModel, r.Input.Kind())
			if strings.Contains(text, "Nested") {
				doc, ok := mx.AsOpusDocument(r.Input.Document())
				require.True(t, ok)
				require.Len(t, doc.Content, 3)
				require.NotNil(t, doc.Content[0].Opus)
				s := doc.Content[0].Opus.Content[0].Score
				require.NotNil(t, s)
				assert.Equal(t, "a.xml#one", s.Href)
				assert.Equal(t, new("First"), s.Title)
				assert.Equal(t, new("urn:role"), s.Role)
				assert.Equal(t, new("replace"), s.Show)
				assert.Equal(t, new("onRequest"), s.Actuate)
				links := r.Input.Links()
				require.Len(t, links, 3)
				assert.NotEqual(t, links[0].Address.Path, links[1].Address.Path)
				assert.Equal(t, "one", links[0].Fragment)
				assert.Equal(t, "two", links[2].Fragment)
			}
		})
	}
}

func TestInput19ServiceTargetsUseTheirOwnPackageEvidence(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(rest("4", "quarter")))
	f.scoreParts = []string{`<score-part id="P1"><part-link xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="mimetype#service"/><part-link xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="META-INF/container.xml#container"/><part-link xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="available.xml#bytes"/><part-link xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="missing.xml#missing"/><part-name>Part</part-name></score-part>`}
	for _, present := range []bool{false, true} {
		t.Run(map[bool]string{false: "no mimetype evidence", true: "present mimetype"}[present], func(t *testing.T) {
			t.Parallel()
			entries := []input19Entry{{"scores/main.xml", f.partwise()}, {"available.xml", `<opus/>`}}
			if present {
				entries = append(entries, input19Entry{"mimetype", "application/vnd.recordare.musicxml"})
			}
			b := input19Archive(t, input19Container(`<rootfile full-path="scores/main.xml"/>`), entries...)
			r, err := musicxml.ImportMXL(bytes.NewReader(b))
			require.NoError(t, err)
			opts := input19InspectionOptions()
			independent, err := mx.InspectMXL(t.Context(), bytes.NewReader(b), mx.MXLAssessmentOptions{Graph: mx.MXLGraphOptions{
				Profile: mx.ProfileMXLSourceSemantics, Context: opts.Context, Dictionaries: opts.Dictionaries,
			}})
			require.NoError(t, err)
			loaded, err := mx.DecodeMXLAssessed(t.Context(), bytes.NewReader(b), mx.DecodeMXLAssessmentOptions{SourceValues: true, Lenient: true})
			require.NoError(t, err)
			checks := r.Input.Checks()
			input19SameRawBundle(t, independent, checks.SourceMXL)
			input19SameRawBundle(t, loaded.SourceLine, checks.LoadingMXL)
			input19SameRawBundle(t, loaded.ModelLine, checks.ModelMXL)
			for _, pair := range []struct {
				want validation.AssessmentBundle
				got  *validation.AssessmentBundle
			}{{independent, checks.SourceMXL}, {loaded.SourceLine, checks.LoadingMXL}, {loaded.ModelLine, checks.ModelMXL}} {
				assert.Equal(t, pair.want.MimetypeCount(), pair.got.MimetypeCount())
				for i := range pair.want.MimetypeCount() {
					want, ok := pair.want.MimetypeAt(i)
					require.True(t, ok)
					got, ok := pair.got.MimetypeAt(i)
					require.True(t, ok)
					assert.Equal(t, want.Prefix, got.Prefix)
					assert.Equal(t, want.ByteLength, got.ByteLength)
					assert.Equal(t, want.ContentComplete, got.ContentComplete)
				}
			}
			if present {
				require.Positive(t, independent.MimetypeCount())
				observation, ok := independent.MimetypeAt(0)
				require.True(t, ok)
				assert.Equal(t, "application/vnd.recordare.musicxml", string(observation.Prefix))
				assert.Equal(t, "known", string(observation.ContentComplete.State))
				assert.True(t, observation.ContentComplete.Value)
			} else {
				assert.Zero(t, independent.MimetypeCount(), "no retained positive observation; not an absence proof")
			}
			links := r.Input.Links()
			require.Len(t, links, 4)
			for i, tc := range []struct {
				target, fragment string
				state            musicxml.InputLinkState
			}{
				{"mimetype", "service", map[bool]musicxml.InputLinkState{false: musicxml.LinkUnresolved, true: musicxml.LinkAvailable}[present]},
				{"META-INF/container.xml", "container", musicxml.LinkAvailable},
				{"available.xml", "bytes", musicxml.LinkAvailable},
				{"missing.xml", "missing", musicxml.LinkMissing},
			} {
				link := links[i]
				assert.Equal(t, tc.target+"#"+tc.fragment, link.Href)
				assert.Equal(t, tc.target, link.Target)
				assert.Equal(t, tc.fragment, link.Fragment)
				assert.Equal(t, tc.state, link.State)
				assert.Equal(t, musicxml.CheckNotPerformed, link.Interpretation)
				if tc.state == musicxml.LinkUnresolved {
					assert.NotEmpty(t, link.Reason)
				}
				field := input19Field(t, r.Input, link.Address.Entry, link.Address.Path)
				assert.Equal(t, new(link.Href), field.Text)
			}
			require.NotNil(t, loaded.SourceValues)
			require.Len(t, loaded.SourceValues.Links, 4)
			assert.Equal(t, "scores/mimetype", loaded.SourceValues.Links[0].Target, "wrong-base missing evidence cannot establish the ZIP-root target")
			assert.Equal(t, "missing", string(loaded.SourceValues.Links[0].State))
			resources := r.Input.Resources()
			require.Len(t, resources, 1)
			assert.Equal(t, "available.xml", resources[0].Path)
			assert.Equal(t, []byte(`<opus/>`), resources[0].Data)
		})
	}
}

func TestInput19ArchiveDeclarationsResourcesAndFields(t *testing.T) {
	t.Parallel()
	const primary = `<opus xmlns:xlink="http://www.w3.org/1999/xlink"><score xlink:href="child.xml#one"/><score xlink:href="child.xml#one"/><score xlink:href="absent.xml"/><score xlink:href="../../escape.xml"/><score xlink:href="https://example.invalid/never-fetch.xml#f"/></opus>`
	container := input19Container(`<rootfile full-path="scores/main.xml"/><rootfile full-path="alternate.xml" media-type=""/><rootfile full-path="print.pdf" media-type="application/pdf"/><rootfile full-path="audio.ogg" media-type="audio/ogg"/>`)
	b := input19Archive(t, container, input19Entry{"audio.ogg", "audio\x00bytes"}, input19Entry{"alternate.xml", `<opus><title>Alternate</title></opus>`}, input19Entry{"print.pdf", "%PDF-\x00all bytes"}, input19Entry{"scores/child.xml", `<opus/>`}, input19Entry{"scores/main.xml", primary}, input19Entry{"mimetype", "application/vnd.recordare.musicxml"})
	r, err := musicxml.ImportMXL(bytes.NewReader(b))
	require.NoError(t, err)
	input19OpusResult(t, r)
	assert.Equal(t, "scores/main.xml", r.Input.Entry())
	roots := r.Input.RootFiles()
	require.Len(t, roots, 4)
	assert.Equal(t, "scores/main.xml", roots[0].FullPath)
	assert.Nil(t, roots[0].MediaType)
	require.NotNil(t, roots[1].MediaType)
	assert.Empty(t, *roots[1].MediaType)
	resources := r.Input.Resources()
	var names []string
	got := map[string]string{}
	for _, resource := range resources {
		names = append(names, resource.Path)
		got[resource.Path] = string(resource.Data)
	}
	assert.Equal(t, []string{"audio.ogg", "alternate.xml", "print.pdf", "scores/child.xml"}, names)
	assert.Equal(t, map[string]string{"audio.ogg": "audio\x00bytes", "alternate.xml": `<opus><title>Alternate</title></opus>`, "print.pdf": "%PDF-\x00all bytes", "scores/child.xml": `<opus/>`}, got)
	for i, root := range roots {
		path := "/container/rootfiles/rootfile"
		if i > 0 {
			path += "[" + string(rune('1'+i)) + "]"
		}
		for _, slot := range []string{"FullPath", "MediaType"} {
			attribute := "@full-path"
			if slot == "MediaType" {
				attribute = "@media-type"
			}
			f := input19Field(t, r.Input, "META-INF/container.xml", path+"/"+attribute)
			assert.Equal(t, "MXLRootFile", f.OwnerType)
			assert.Equal(t, slot, f.Field)
			assert.Zero(t, f.Address.Node)
			assert.Nil(t, f.Lexical)
			assert.Nil(t, f.Number)
			assert.Nil(t, f.EffectiveNumber)
			if slot == "FullPath" {
				require.NotNil(t, f.Text)
				assert.Equal(t, root.FullPath, *f.Text)
			} else if root.MediaType == nil {
				assert.Equal(t, musicxml.PresenceAbsent, f.Presence)
				assert.Nil(t, f.Text)
				assert.Equal(t, musicxml.OriginUnknown, f.Origin)
				assert.Equal(t, "absent", f.Reason)
				assert.Equal(t, musicxml.DefaultDescription, f.Default)
				assert.Equal(t, new("application/vnd.recordare.musicxml+xml"), f.EffectiveText)
			} else {
				assert.Equal(t, musicxml.PresencePresent, f.Presence)
				assert.Equal(t, root.MediaType, f.Text)
				assert.Equal(t, musicxml.DefaultNone, f.Default)
			}
			if f.Origin != musicxml.OriginUnknown {
				require.NotNil(t, f.OriginEvidence)
			}
			for _, property := range []string{"content", "presence", "origin", "occurrence"} {
				input19Assessment(t, r.Input, "META-INF/container.xml", path+"/"+attribute, property)
			}
		}
	}
	fields := r.Input.Fields()
	require.GreaterOrEqual(t, len(fields), 8)
	for i := 0; i < 8; i++ {
		assert.Equal(t, "META-INF/container.xml", fields[i].Address.Entry)
		assert.Equal(t, []string{"FullPath", "MediaType"}[i%2], fields[i].Field)
	}
	links := r.Input.Links()
	require.Len(t, links, 5)
	for i, state := range []musicxml.InputLinkState{musicxml.LinkAvailable, musicxml.LinkAvailable, musicxml.LinkMissing, musicxml.LinkInvalid, musicxml.LinkExternal} {
		assert.Equal(t, state, links[i].State)
		assert.NotEqual(t, musicxml.CheckPassed, links[i].Interpretation)
		if i < 2 {
			assert.Equal(t, "scores/child.xml", links[i].Target)
			assert.Equal(t, "one", links[i].Fragment)
		}
	}
	assert.NotEqual(t, links[0].Address, links[1].Address)
	_, ok := r.Input.Field(musicxml.InputAddress{Entry: "print.pdf"})
	assert.False(t, ok)
	input19Assessment(t, r.Input, "print.pdf", "", "content")
	// Envelope getters, container fields, and source evidence are all distinct.
	*roots[1].MediaType = "caller"
	roots[0].FullPath = "changed"
	*freshStringPointer(t, input19Field(t, r.Input, "META-INF/container.xml", "/container/rootfiles/rootfile[2]/@media-type").Text) = "field mutation"
	resources[0].Data[0] = 'X'
	assert.Equal(t, "scores/main.xml", r.Input.RootFiles()[0].FullPath)
	assert.Equal(t, "", *r.Input.RootFiles()[1].MediaType)
	assert.Equal(t, "", *input19Field(t, r.Input, "META-INF/container.xml", "/container/rootfiles/rootfile[2]/@media-type").Text)
	assert.Equal(t, byte('a'), r.Input.Resources()[0].Data[0])
	control, err := musicxml.ImportMXL(bytes.NewReader(b), musicxml.WithReport(false))
	require.NoError(t, err)
	assert.True(t, r.Input.Equal(control.Input), "WithReport does not affect the MXL snapshot")
	checks := r.Input.Checks()
	assert.Positive(t, input19Damage(reflect.ValueOf(&checks)))
	links = r.Input.Links()
	assert.Positive(t, input19Damage(reflect.ValueOf(links)))
	assert.True(t, r.Input.Equal(control.Input), "MXL bundles, nested evidence and links must be owned deeply")
}

func freshStringPointer(t *testing.T, p *string) *string { t.Helper(); require.NotNil(t, p); return p }

func TestInput19FirstRootRefusalHasNoFallback(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, root, attribute string }{
		{"missing", `full-path="missing.xml"`, "full-path"},
		{"unsafe", `full-path="../bad.xml"`, "full-path"},
		{"PDF primary", `full-path="print.pdf" media-type="application/pdf"`, "media-type"},
		{"empty media", `full-path="main.xml" media-type=""`, "media-type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := input19Archive(t, input19Container(`<rootfile `+tc.root+`/><rootfile full-path="valid.xml"/>`), input19Entry{"valid.xml", `<opus/>`}, input19Entry{"main.xml", `<opus/>`}, input19Entry{"print.pdf", "%PDF"})
			r, err := musicxml.ImportMXL(bytes.NewReader(b))
			require.ErrorIs(t, err, musicxml.ErrNotRead)
			assert.Nil(t, r)
			var e *musicxml.Error
			require.ErrorAs(t, err, &e)
			require.NotNil(t, e.Input)
			require.NotNil(t, e.Field)
			assert.Equal(t, "META-INF/container.xml", e.Field.Address.Entry)
			assert.Equal(t, "/container/rootfiles/rootfile/@"+tc.attribute, e.Field.Address.Path)
			assert.NotNil(t, e.Unwrap())
		})
	}
	broken := input19Archive(t, "not XML", input19Entry{"valid.xml", `<opus/>`})
	r, err := musicxml.ImportMXL(bytes.NewReader(broken))
	require.ErrorIs(t, err, musicxml.ErrNotRead)
	assert.Nil(t, r)
	var e *musicxml.Error
	require.ErrorAs(t, err, &e)
	if e.Field != nil {
		assert.NotContains(t, e.Field.Address.Path, "rootfile[", "whole-container failure has no invented index")
	}
}

func TestInput19UnresolvedLinksAndRootRelativePartLink(t *testing.T) {
	t.Parallel()
	opus := input19XML(t, `<opus xmlns:xlink="http://www.w3.org/1999/xlink"><score xlink:href="local.xml#f"/></opus>`)
	links := opus.Input.Links()
	require.Len(t, links, 1)
	assert.Equal(t, musicxml.LinkUnresolved, links[0].State)
	assert.Equal(t, "f", links[0].Fragment)
	assert.Equal(t, musicxml.CheckNotPerformed, links[0].Interpretation)
	f := onePart(materialBar(c4("4", "quarter")))
	f.scoreParts = []string{`<score-part id="P1"><part-link xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="parts/part.xml#solo"/><part-name>Part</part-name></score-part>`}
	// A relative part-link is based at the ZIP root, even though the pinned
	// loader's SourceLink currently resolves it against the primary directory.
	// Both files exist, so merely copying the upstream available state is not
	// sufficient: the target must identify the required root resource.
	const rootPart = `<opus><title>ZIP root part</title></opus>`
	const decoyPart = `<opus><title>Primary-directory decoy</title></opus>`
	for _, rootPresent := range []bool{true, false} {
		t.Run(map[bool]string{true: "root resource present", false: "root resource absent"}[rootPresent], func(t *testing.T) {
			t.Parallel()
			entries := []input19Entry{{"scores/main.xml", f.partwise()}, {"scores/parts/part.xml", decoyPart}}
			if rootPresent {
				entries = append(entries, input19Entry{"parts/part.xml", rootPart})
			}
			b := input19Archive(t, input19Container(`<rootfile full-path="scores/main.xml"/>`), entries...)
			r, err := musicxml.ImportMXL(bytes.NewReader(b))
			require.NoError(t, err)
			require.NotNil(t, r)
			require.NotNil(t, r.Input)
			links := r.Input.Links()
			require.Len(t, links, 1)
			assert.Equal(t, "part-link", links[0].Element)
			assert.Equal(t, "parts/part.xml#solo", links[0].Href)
			assert.Equal(t, "parts/part.xml", links[0].Target)
			assert.Equal(t, "solo", links[0].Fragment)
			if rootPresent {
				assert.Equal(t, musicxml.LinkAvailable, links[0].State)
			} else {
				assert.Equal(t, musicxml.LinkMissing, links[0].State, "an available primary-directory decoy cannot supply the ZIP-root target")
				assert.NotEmpty(t, links[0].Reason)
			}
			assert.Equal(t, musicxml.CheckNotPerformed, links[0].Interpretation)
			resources := map[string]string{}
			for _, resource := range r.Input.Resources() {
				resources[resource.Path] = string(resource.Data)
			}
			if rootPresent {
				assert.Equal(t, rootPart, resources["parts/part.xml"])
			} else {
				assert.NotContains(t, resources, "parts/part.xml")
			}
			assert.Equal(t, decoyPart, resources["scores/parts/part.xml"])
			if !rootPresent {
				// The loader's source-value target is different. Preserve its
				// original reports rather than editing them to fit our derivation.
				loaded, err := mx.DecodeMXLAssessed(t.Context(), bytes.NewReader(b), mx.DecodeMXLAssessmentOptions{SourceValues: true, Lenient: true})
				require.NoError(t, err)
				require.NotNil(t, loaded.SourceValues)
				require.Len(t, loaded.SourceValues.Links, 1)
				assert.Equal(t, "scores/parts/part.xml", loaded.SourceValues.Links[0].Target)
				assert.Equal(t, "archive-entry", string(loaded.SourceValues.Links[0].State))
				opts := input19InspectionOptions()
				independent, err := mx.InspectMXL(t.Context(), bytes.NewReader(b), mx.MXLAssessmentOptions{Graph: mx.MXLGraphOptions{
					Profile: mx.ProfileMXLSourceSemantics, Context: opts.Context, Dictionaries: opts.Dictionaries,
				}})
				require.NoError(t, err)
				checks := r.Input.Checks()
				input19SameRawBundle(t, independent, checks.SourceMXL)
				input19SameRawBundle(t, loaded.SourceLine, checks.LoadingMXL)
				input19SameRawBundle(t, loaded.ModelLine, checks.ModelMXL)
			}
		})
	}
}

func TestInput19MXLMetadataResourceBound(t *testing.T) {
	container := input19Container(`<rootfile full-path="main.xml"/>`) + strings.Repeat(" ", 1<<20)
	b := input19Archive(t, container, input19Entry{"main.xml", `<opus/>`})
	r, err := musicxml.ImportMXL(bytes.NewReader(b))
	require.ErrorIs(t, err, musicxml.ErrNotRead)
	assert.Nil(t, r)
	var e *musicxml.Error
	require.ErrorAs(t, err, &e)
	assert.NotEmpty(t, e.Reason)
	assert.Contains(t, e.Limit, "1048576")
}

func TestInput19EveryHrefFamilyUsesCanonicalOccurrenceAndURIBase(t *testing.T) {
	t.Parallel()
	type linkWant struct{ element, path, href, target, fragment string }
	f := onePart(materialBar(`<link xmlns:q="http://www.w3.org/1999/xlink" q:href="/assets/./target.xml#first"/>`, c4("4", "quarter"),
		`<link xmlns:q="http://www.w3.org/1999/xlink" q:href="../assets/target.xml#second"/>`))
	f.header = `<work><opus xmlns:q="http://www.w3.org/1999/xlink" q:href="../collections/catalog.xml#work"/></work>`
	f.scoreParts = []string{`<score-part id="P1"><part-link xmlns:q="http://www.w3.org/1999/xlink" q:href="parts/part.xml#solo"/><part-link xmlns:q="http://www.w3.org/1999/xlink" q:href="/parts/part.xml#absolute"/><part-name>Part</part-name></score-part>`}
	for _, tc := range []struct {
		name, text string
		links      []linkWant
	}{
		{"score", f.partwise(), []linkWant{
			{"opus", "/score-partwise/work/opus", "../collections/catalog.xml#work", "collections/catalog.xml", "work"},
			{"part-link", "/score-partwise/part-list/score-part/part-link", "parts/part.xml#solo", "parts/part.xml", "solo"},
			{"part-link", "/score-partwise/part-list/score-part/part-link[2]", "/parts/part.xml#absolute", "parts/part.xml", "absolute"},
			{"link", "/score-partwise/part/measure/link", "/assets/./target.xml#first", "assets/target.xml", "first"},
			{"link", "/score-partwise/part/measure/link[2]", "../assets/target.xml#second", "assets/target.xml", "second"},
		}},
		{"nested opus", `<opus xmlns:q="http://www.w3.org/1999/xlink"><opus-link q:href="../collections/catalog.xml#outer"/><opus><opus-link q:href="../collections/catalog.xml#nested"/><opus-link q:href="../collections/./catalog.xml#again"/><score q:href="child.xml#score"/></opus><opus><opus-link q:href="../collections/catalog.xml#last"/></opus></opus>`, []linkWant{
			{"opus-link", "/opus/opus-link", "../collections/catalog.xml#outer", "collections/catalog.xml", "outer"},
			{"opus-link", "/opus/opus/opus-link", "../collections/catalog.xml#nested", "collections/catalog.xml", "nested"},
			{"opus-link", "/opus/opus/opus-link[2]", "../collections/./catalog.xml#again", "collections/catalog.xml", "again"},
			{"score", "/opus/opus/score", "child.xml#score", "scores/child.xml", "score"},
			{"opus-link", "/opus/opus[2]/opus-link", "../collections/catalog.xml#last", "collections/catalog.xml", "last"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, kind := range []musicxml.InputKind{musicxml.InputXML, musicxml.InputMXL, musicxml.InputModel} {
				t.Run(string(kind), func(t *testing.T) {
					t.Parallel()
					var r *musicxml.Result
					var err error
					entry := ""
					switch kind {
					case musicxml.InputXML:
						r = input19XML(t, tc.text)
					case musicxml.InputModel:
						r, err = musicxml.Import(decodeText(t, tc.text))
					case musicxml.InputMXL:
						entry = "scores/main.xml"
						b := input19Archive(t, input19Container(`<rootfile full-path="scores/main.xml"/>`), input19Entry{entry, tc.text},
							input19Entry{"collections/catalog.xml", `<opus><title>Linked only</title></opus>`}, input19Entry{"parts/part.xml", `<opus><title>ZIP root part</title></opus>`},
							input19Entry{"assets/target.xml", `<opus/>`}, input19Entry{"scores/child.xml", `<opus/>`},
							input19Entry{"scores/assets/target.xml", `<opus><title>Wrong base</title></opus>`}, input19Entry{"scores/parts/part.xml", `<opus><title>Primary-directory decoy</title></opus>`})
						r, err = musicxml.ImportMXL(bytes.NewReader(b))
					}
					require.NoError(t, err)
					require.NotNil(t, r)
					require.NotNil(t, r.Input)
					assert.Equal(t, kind, r.Input.Kind())
					links := r.Input.Links()
					require.Len(t, links, len(tc.links))
					for i, want := range tc.links {
						got := links[i]
						path := want.path + "/@{http://www.w3.org/1999/xlink}href"
						assert.Equal(t, entry, got.Address.Entry)
						assert.Equal(t, path, got.Address.Path)
						assert.Equal(t, want.element, got.Element)
						assert.Equal(t, want.href, got.Href)
						assert.Equal(t, want.fragment, got.Fragment)
						field := input19Field(t, r.Input, entry, path)
						assert.Equal(t, got.Address, field.Address)
						assert.Equal(t, new(want.href), field.Text)
						assert.Equal(t, musicxml.PresencePresent, field.Presence)
						for _, prefix := range []string{"xlink", "q"} {
							_, ok := r.Input.Field(musicxml.InputAddress{Entry: entry, Path: want.path + "/@" + prefix + ":href"})
							assert.False(t, ok, "lookup must not admit prefix aliases")
						}
						if kind == musicxml.InputMXL {
							assert.Equal(t, musicxml.LinkAvailable, got.State)
							assert.Equal(t, want.target, got.Target)
						} else {
							assert.Equal(t, musicxml.LinkUnresolved, got.State)
						}
						assert.Equal(t, musicxml.CheckNotPerformed, got.Interpretation, "available bytes do not imply musical interpretation")
						input19FidelityState(t, r.Input, entry, path, "interpretation", musicxml.FidelityNotPerformed)
					}
					if tc.name == "score" {
						require.Len(t, r.Parts, 1, "linked resources must not be imported as additional parts")
						assert.NotNil(t, r.Notation)
					} else {
						input19OpusResult(t, r)
					}
				})
			}
		})
	}
}

func TestInput19PartLinkRejectsDirectoryAndNULTargets(t *testing.T) {
	t.Parallel()
	type linkCase struct {
		href, target, fragment string
		state                  musicxml.InputLinkState
	}
	var cases []linkCase
	for _, href := range []string{"parts/.", ".", "parts/..", "parts/../.", "%00.xml"} {
		for _, suffix := range []string{"", "#section"} {
			cases = append(cases, linkCase{href: href + suffix, state: musicxml.LinkInvalid})
		}
	}
	for _, fragment := range []string{"", "section"} {
		href := "part.xml"
		if fragment != "" {
			href += "#" + fragment
		}
		cases = append(cases, linkCase{href, "part.xml", fragment, musicxml.LinkAvailable})
	}
	var links strings.Builder
	links.WriteString(`<score-part id="P1">`)
	for _, tc := range cases {
		links.WriteString(`<part-link xmlns:q="http://www.w3.org/1999/xlink" q:href="` + tc.href + `"/>`)
	}
	links.WriteString(`<part-name>Part</part-name></score-part>`)
	f := onePart(materialBar(rest("4", "quarter")))
	f.scoreParts = []string{links.String()}
	// Both entries are regular files. In particular, cleaning a directory
	// reference to "parts" must not make it an alias of these available bytes.
	const data = `<opus/>`
	b := input19Archive(t, input19Container(`<rootfile full-path="scores/main.xml"/>`),
		input19Entry{"scores/main.xml", f.partwise()}, input19Entry{"parts", data}, input19Entry{"part.xml", data})
	r, err := musicxml.ImportMXL(bytes.NewReader(b))
	require.NoError(t, err)
	require.NotNil(t, r)
	got := r.Input.Links()
	require.Len(t, got, len(cases))
	for i, tc := range cases {
		path := "/score-partwise/part-list/score-part/part-link"
		if i > 0 {
			path += "[" + strconv.Itoa(i+1) + "]"
		}
		path += "/@{http://www.w3.org/1999/xlink}href"
		assert.Equal(t, "part-link", got[i].Element)
		assert.Equal(t, "scores/main.xml", got[i].Address.Entry)
		assert.Equal(t, path, got[i].Address.Path)
		assert.Equal(t, tc.href, got[i].Href)
		assert.Equal(t, tc.state, got[i].State, "href %q", tc.href)
		assert.Equal(t, tc.target, got[i].Target, "href %q", tc.href)
		assert.Equal(t, tc.fragment, got[i].Fragment, "href %q", tc.href)
		assert.Equal(t, musicxml.CheckNotPerformed, got[i].Interpretation)
		if tc.state == musicxml.LinkInvalid {
			assert.NotEmpty(t, got[i].Reason)
		}
		field := input19Field(t, r.Input, "scores/main.xml", path)
		assert.Equal(t, got[i].Address, field.Address)
		assert.Equal(t, new(tc.href), field.Text, "invalid resolution must preserve the exact decoded Href")
		assert.Equal(t, musicxml.PresencePresent, field.Presence)
	}
	resources := map[string]string{}
	for _, resource := range r.Input.Resources() {
		resources[resource.Path] = string(resource.Data)
	}
	assert.Equal(t, map[string]string{"parts": data, "part.xml": data}, resources)
}

func TestInput19PartLinkRootBasePreservesURISafetyAndSingleDecoding(t *testing.T) {
	t.Parallel()
	cases := []struct {
		href, target, fragment string
		state                  musicxml.InputLinkState
	}{
		{"parts/a%20b.xml#s", "parts/a b.xml", "s", musicxml.LinkAvailable},
		{"parts/a%2Fb.xml#s", "parts/a/b.xml", "s", musicxml.LinkAvailable},
		{"parts/a%252Fb.xml", "parts/a%2Fb.xml", "", musicxml.LinkAvailable},
		{"parts/%2e%2e/part.xml#s", "part.xml", "s", musicxml.LinkAvailable},
		{"parts/a b.xml", "parts/a b.xml", "", musicxml.LinkAvailable},
		{"../part.xml", "", "", musicxml.LinkInvalid},
		{"parts/../../part.xml", "", "", musicxml.LinkInvalid},
		{"/../part.xml", "", "", musicxml.LinkInvalid},
		{`parts\a.xml`, "", "", musicxml.LinkInvalid},
		{"parts/", "", "", musicxml.LinkInvalid},
		{"parts/a%20b.xml?edition=1#s", "", "", musicxml.LinkInvalid},
		{"#solo", "scores/main.xml", "solo", musicxml.LinkAvailable},
		{"", "scores/main.xml", "", musicxml.LinkAvailable},
	}
	var links strings.Builder
	links.WriteString(`<score-part id="P1">`)
	for _, tc := range cases {
		links.WriteString(`<part-link xmlns:q="http://www.w3.org/1999/xlink" q:href="` + tc.href + `"/>`)
	}
	links.WriteString(`<part-name>Part</part-name></score-part>`)
	f := onePart(materialBar(c4("4", "quarter")))
	f.scoreParts = []string{links.String()}
	resources := []input19Entry{
		{"parts/a b.xml", `<opus><title>Decoded space</title></opus>`},
		{"parts/a%20b.xml", `<opus><title>Literal percent20</title></opus>`},
		{"parts/a/b.xml", `<opus><title>Decoded slash</title></opus>`},
		{"parts/a%2Fb.xml", `<opus><title>Literal percent2F</title></opus>`},
		{"part.xml", `<opus><title>Root part</title></opus>`},
		{"parts", "regular file is not a directory reference"},
		{"scores/parts/a b.xml", `<opus><title>Wrong primary directory</title></opus>`},
		{"scores/part.xml", `<opus><title>Wrong encoded-dot base</title></opus>`},
	}
	entries := append([]input19Entry{{"scores/main.xml", f.partwise()}}, resources...)
	b := input19Archive(t, input19Container(`<rootfile full-path="scores/main.xml"/>`), entries...)
	r, err := musicxml.ImportMXL(bytes.NewReader(b))
	require.NoError(t, err)
	require.NotNil(t, r)
	require.NotNil(t, r.Input)
	got := r.Input.Links()
	require.Len(t, got, len(cases))
	for i, tc := range cases {
		path := "/score-partwise/part-list/score-part/part-link"
		if i > 0 {
			path += "[" + strconv.Itoa(i+1) + "]"
		}
		path += "/@{http://www.w3.org/1999/xlink}href"
		assert.Equal(t, "scores/main.xml", got[i].Address.Entry)
		assert.Equal(t, path, got[i].Address.Path)
		assert.Equal(t, tc.href, got[i].Href)
		assert.Equal(t, tc.target, got[i].Target, "href %q", tc.href)
		assert.Equal(t, tc.fragment, got[i].Fragment)
		assert.Equal(t, tc.state, got[i].State, "href %q", tc.href)
		assert.Equal(t, musicxml.CheckNotPerformed, got[i].Interpretation)
		field := input19Field(t, r.Input, "scores/main.xml", path)
		assert.Equal(t, new(tc.href), field.Text, "resolution must not rewrite the decoded source href")
		assert.Equal(t, musicxml.PresencePresent, field.Presence)
		if tc.state == musicxml.LinkInvalid {
			assert.NotEmpty(t, got[i].Reason)
		}
	}
	retained := map[string]string{}
	for _, resource := range r.Input.Resources() {
		retained[resource.Path] = string(resource.Data)
	}
	for _, want := range resources {
		assert.Equal(t, want.data, retained[want.name], "literal resource names/bytes must not be URI-decoded or renamed")
	}
}
