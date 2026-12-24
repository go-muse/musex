package musicxml_test

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func input19InspectionOptions() mx.SourceOptions {
	return mx.SourceOptions{
		Profile: mx.ProfileSourceSemantics, Context: validation.ContextFamilySourceOrigins,
		Dictionaries: &mx.DictionaryOptions{Source: mx.BundledDictionarySource(), Selections: []validation.DictionarySelection{
			{Manifest: validation.DictionaryManifestSMuFL14Canonical, Relations: []validation.DictionaryRelation{validation.DictionaryRelationCanonicalName}},
			{Manifest: validation.DictionaryManifestIPARepresentation2015Unicode13, Relations: []validation.DictionaryRelation{validation.DictionaryRelationIPARepresentation}},
		}},
	}
}

func TestInput19IndependentResourceFailureStillImports(t *testing.T) {
	// Fixed public upstream witness, measured on the pinned merge. No threshold
	// search, changed profile/budget, semantic surrogate, or Short skip.
	text := `<opus version="4.0" xmlns:xlink="http://www.w3.org/1999/xlink">` + strings.Repeat(`<score xlink:href="score.xml"/>`, 6000) + `</opus>`
	require.Len(t, text, 186070)
	inspected, inspectionErr := mx.InspectXML(t.Context(), strings.NewReader(text), input19InspectionOptions())
	var resource *validation.ResourceError
	require.ErrorAs(t, inspectionErr, &resource)
	assert.Equal(t, validation.BudgetKind("buffered-bytes"), resource.Kind)
	assert.Equal(t, int64(64<<20), resource.Limit)
	assert.Greater(t, resource.Used+resource.Requested, resource.Limit)
	assert.True(t, inspected.Requested)
	assert.False(t, inspected.AssessmentComplete)
	loaded, err := mx.DecodeAssessed(t.Context(), strings.NewReader(text), mx.DecodeAssessmentOptions{SourceValues: true, Lenient: true})
	require.NoError(t, err)
	require.NotNil(t, loaded.Document)
	assert.True(t, loaded.SourceLine.Satisfied())
	assert.True(t, loaded.ModelLine.Satisfied())
	require.NotNil(t, loaded.SourceValues)
	assert.True(t, loaded.SourceValues.Complete)
	r := input19XML(t, text)
	input19OpusResult(t, r)
	c := r.Input.Checks()
	require.NotNil(t, c.SourceXML)
	require.NotNil(t, c.LoadingXML)
	require.NotNil(t, c.ModelXML)
	assert.Nil(t, c.SourceMXL)
	assert.Nil(t, c.LoadingMXL)
	assert.Nil(t, c.ModelMXL)
	assert.Equal(t, inspected.Syntax, c.SourceXML.Syntax)
	assert.Equal(t, inspected.Conformance, c.SourceXML.Conformance)
	assert.Equal(t, inspected.Counts, c.SourceXML.Counts)
	assert.Equal(t, inspected.InputComplete, c.SourceXML.InputComplete)
	assert.Equal(t, inspected.DiagnosticsTruncated, c.SourceXML.DiagnosticsTruncated)
	assert.Equal(t, inspected.Terminal, c.SourceXML.Terminal)
	assert.Len(t, c.SourceXML.Context, len(inspected.Context))
	assert.True(t, c.LoadingXML.Satisfied())
	assert.True(t, c.ModelXML.Satisfied())
	assert.Equal(t, loaded.Conversion.State, c.Conversion.State)
	assert.Len(t, r.Input.Links(), 6000)
	assert.Equal(t, "/opus/score[6000]/@xlink:href", loaded.SourceValues.Links[5999].Location.Path)
	f := input19Field(t, r.Input, "", "/opus/score[6000]/@{http://www.w3.org/1999/xlink}href")
	if f.Origin == musicxml.OriginUnknown {
		assert.NotEmpty(t, f.Reason)
	}
	var limitations []musicxml.InputAssessment
	for _, a := range r.Input.Fidelity() {
		if a.Reason == "source-assessment-resource-limit" {
			limitations = append(limitations, a)
		}
	}
	require.NotEmpty(t, limitations)
	for _, a := range limitations {
		assert.Contains(t, a.Limit, "buffered-bytes")
		assert.Contains(t, a.Limit, "67108864")
		assert.Contains(t, a.Limit, strconv.FormatInt(resource.Used, 10))
		assert.Contains(t, a.Limit, strconv.FormatInt(resource.Requested, 10))
		assert.NotEqual(t, musicxml.FidelityPreserved, a.State)
	}
}

func TestInput19OptionalEmptyTitlePresenceSurvivesIncompleteOrigins(t *testing.T) {
	const path = "/opus/score/@{http://www.w3.org/1999/xlink}title"
	t.Run("physical empty", func(t *testing.T) {
		input19Forms(t, `<opus xmlns:xlink="http://www.w3.org/1999/xlink"><score xlink:href="score.xml" xlink:title=""/></opus>`, func(t *testing.T, r *musicxml.Result, entry string) {
			f := input19Field(t, r.Input, entry, path)
			assert.Equal(t, musicxml.PresencePresent, f.Presence)
			assert.Equal(t, new(""), f.Text)
			assert.Equal(t, new(""), f.EffectiveText)
			assert.Equal(t, musicxml.OriginWritten, f.Origin)
			require.NotNil(t, f.OriginEvidence)
			assert.Equal(t, "known", string(f.OriginEvidence.Physical.State))
			assert.Equal(t, path, f.OriginEvidence.Physical.Value.Path)
			assert.NotContains(t, f.Reason, "source-presence-unavailable")
			a := input19FidelityState(t, r.Input, entry, path, "presence", musicxml.FidelityPreserved)
			assert.NotContains(t, a.Reason, "source-presence-unavailable")
			assert.Empty(t, a.Limit)
		})
	})
	t.Run("synthetic after incomplete inspection", func(t *testing.T) {
		// Keep the original fixed resource witness unchanged. This separate
		// fixed variant tests presence independently of synthetic-origin proof.
		// It is sequential, with no threshold search or repeated upstream run.
		text := `<!DOCTYPE opus [<!ENTITY tail "<score xlink:href='score.xml' xlink:title=''/>">]><opus version="4.0" xmlns:xlink="http://www.w3.org/1999/xlink">` + strings.Repeat(`<score xlink:href="score.xml"/>`, 5999) + `&tail;</opus>`
		require.Len(t, text, 186126)
		r := input19XML(t, text)
		checks := r.Input.Checks()
		require.NotNil(t, checks.SourceXML)
		assert.True(t, checks.SourceXML.Requested)
		assert.False(t, checks.SourceXML.AssessmentComplete)
		assert.False(t, checks.SourceXML.InputComplete)
		resourceStop := false
		for _, a := range r.Input.Fidelity() {
			if a.Address.Path == "" && a.Reason == "source-assessment-resource-limit" {
				resourceStop = true
				assert.Contains(t, a.Limit, "buffered-bytes")
				assert.Contains(t, a.Limit, "67108864")
			}
		}
		require.True(t, resourceStop, "the independent inspection stopped at its real fixed budget")
		require.NotNil(t, checks.LoadingXML)
		require.NotNil(t, checks.ModelXML)
		assert.True(t, checks.LoadingXML.Satisfied())
		assert.True(t, checks.LoadingXML.AssessmentComplete)
		assert.True(t, checks.LoadingXML.InputComplete)
		assert.True(t, checks.ModelXML.Satisfied())
		assert.Equal(t, "converted", string(checks.Conversion.State))
		decoded, ok := mx.AsOpusDocument(r.Input.Document())
		require.True(t, ok)
		require.Len(t, decoded.Content, 6000)
		require.NotNil(t, decoded.Content[5999].Score)
		assert.Equal(t, new(""), decoded.Content[5999].Score.Title, "complete conversion retained a nonnil optional pointer")
		const last = "/opus/score[6000]/@{http://www.w3.org/1999/xlink}title"
		f := input19Field(t, r.Input, "", last)
		assert.Equal(t, musicxml.PresencePresent, f.Presence)
		assert.Equal(t, new(""), f.Text)
		assert.Equal(t, new(""), f.EffectiveText)
		assert.Equal(t, musicxml.OriginUnknown, f.Origin)
		assert.NotEmpty(t, f.Reason, "the missing synthetic origin proof must have a reason")
		assert.NotContains(t, f.Reason, "source-presence-unavailable")
		if f.OriginEvidence != nil {
			assert.NotEqual(t, "known", string(f.OriginEvidence.Physical.State), "synthetic title has no physical attribute occurrence")
		}
		a := input19FidelityState(t, r.Input, "", last, "presence", musicxml.FidelityPreserved)
		assert.NotContains(t, a.Reason, "source-presence-unavailable")
		assert.Empty(t, a.Limit)
		a = input19FidelityState(t, r.Input, "", last, "origin", musicxml.FidelityUnavailable)
		assert.NotEmpty(t, a.Reason)
		assert.Empty(t, a.Limit)
	})
}

func TestInput19AssessmentRequestedAxesAndFailures(t *testing.T) {
	t.Parallel()
	input19Forms(t, `<opus/>`, func(t *testing.T, r *musicxml.Result, entry string) {
		c := r.Input.Checks()
		if entry == "" {
			require.NotNil(t, c.SourceXML)
			require.NotNil(t, c.LoadingXML)
			require.NotNil(t, c.ModelXML)
			assert.True(t, c.SourceXML.Requested)
			assert.True(t, c.LoadingXML.Requested)
			assert.True(t, c.ModelXML.Requested)
			assert.Empty(t, c.SourceXML.Findings, "empty retained findings are still a requested report")
			assert.Nil(t, c.SourceMXL)
			assert.Nil(t, c.LoadingMXL)
			assert.Nil(t, c.ModelMXL)
		} else {
			assert.Nil(t, c.SourceXML)
			assert.Nil(t, c.LoadingXML)
			assert.Nil(t, c.ModelXML)
			require.NotNil(t, c.SourceMXL)
			require.NotNil(t, c.LoadingMXL)
			require.NotNil(t, c.ModelMXL)
		}
		assert.Nil(t, c.Projection)
		for _, p := range []string{"source-syntax", "source-schema", "source-semantics"} {
			input19Assessment(t, r.Input, entry, "", p)
		}
	})
	r, err := musicxml.Import(&mx.OpusDocument{})
	require.NoError(t, err)
	c := r.Input.Checks()
	assert.Nil(t, c.SourceXML)
	assert.Nil(t, c.SourceMXL)
	assert.Nil(t, c.LoadingXML)
	assert.Nil(t, c.LoadingMXL)
	assert.Nil(t, c.ModelXML)
	assert.Nil(t, c.ModelMXL)
	assert.Equal(t, validation.ConversionResult{}, c.Conversion)
	assert.Nil(t, c.Projection)
	for _, p := range []string{"source-syntax", "source-schema", "source-semantics"} {
		for _, a := range input19Assessment(t, r.Input, "", "", p) {
			assert.Equal(t, musicxml.FidelityNotPerformed, a.State)
			assert.Contains(t, a.Reason, "model-input")
		}
	}
	bad, err := musicxml.ImportXML(strings.NewReader(`<opus><score`))
	require.ErrorIs(t, err, musicxml.ErrNotRead)
	assert.Nil(t, bad)
	var e *musicxml.Error
	require.ErrorAs(t, err, &e)
	require.NotNil(t, e.Input)
	c = e.Input.Checks()
	require.NotNil(t, c.SourceXML)
	require.NotNil(t, c.LoadingXML)
	assert.True(t, c.SourceXML.Requested)
	assert.False(t, c.SourceXML.AssessmentComplete)
	assert.Nil(t, c.ModelXML, "conversion never reached model assessment")
	assert.NotEqual(t, musicxml.CheckPassed, c.Musex)
	assert.Nil(t, e.Input.Document())
}

func TestInput19DiagnosticsTruncationIsNotValidity(t *testing.T) {
	// A small source with 1100 invalid closed token fields exceeds the fixed
	// 1000-finding quota without a huge document or altered budget.
	text := `<!DOCTYPE opus [<!ENTITY first "<score xlink:href='first.xml'/>">]><opus xmlns:xlink="http://www.w3.org/1999/xlink">&first;` + strings.Repeat(`<score xlink:href="a.xml" new-page="future"/>`, 1100) + `</opus>`
	r := input19XML(t, text)
	c := r.Input.Checks()
	require.NotNil(t, c.SourceXML)
	assert.True(t, c.SourceXML.DiagnosticsTruncated)
	assert.False(t, c.SourceXML.Satisfied())
	var incomplete bool
	for _, a := range r.Input.Fidelity() {
		if a.Address.Path == "" && a.State == musicxml.FidelityLimited && a.Reason != "" {
			incomplete = true
		}
	}
	assert.True(t, incomplete, "truncation must have document-level incompleteness evidence")
	// Truncation does not license a synthetic ordinal join, while a separately
	// proved physical attribute still retains its own occurrence origin.
	synthetic := input19Field(t, r.Input, "", "/opus/score/@{http://www.w3.org/1999/xlink}href")
	assert.Equal(t, new("first.xml"), synthetic.Text)
	assert.Equal(t, musicxml.OriginUnknown, synthetic.Origin)
	assert.NotEmpty(t, synthetic.Reason)
	physical := input19Field(t, r.Input, "", "/opus/score[2]/@{http://www.w3.org/1999/xlink}href")
	assert.Equal(t, musicxml.OriginWritten, physical.Origin)
	require.NotNil(t, physical.OriginEvidence)
	assert.Equal(t, "known", string(physical.OriginEvidence.Physical.State))
	assert.Equal(t, physical.Address.Path, physical.OriginEvidence.Physical.Value.Path)

	// Fixed configuration cannot exercise a failed pre-start call through the
	// public Import API: it supplies neither caller cancellation nor options.
	// No fake report/hook asserts coverage of that untriggerable path.
}

func TestInput19MandatoryAssessmentFailurePreservesTypedCause(t *testing.T) {
	text := `<opus version="4.0" xmlns:xlink="http://www.w3.org/1999/xlink">` + strings.Repeat(`<score xlink:href="score.xml"/>`, 10000) + `</opus>`
	r, err := musicxml.ImportXML(strings.NewReader(text))
	require.ErrorIs(t, err, musicxml.ErrNotRead)
	assert.Nil(t, r)
	var resource *validation.ResourceError
	require.ErrorAs(t, err, &resource)
	assert.Equal(t, int64(64<<20), resource.Limit)
	assert.Greater(t, resource.Used+resource.Requested, resource.Limit)
	var e *musicxml.Error
	require.ErrorAs(t, err, &e)
	require.NotNil(t, e.Input)
	assert.Contains(t, e.Limit, string(resource.Kind))
	assert.NotEmpty(t, e.Reason)
	assert.NotEqual(t, musicxml.CheckPassed, e.Input.Checks().Musex)
	assert.True(t, errors.Is(err, musicxml.ErrNotRead))
}

func TestInput19EmptyCueAndChordHaveOwnFidelity(t *testing.T) {
	t.Parallel()
	text := onePart(materialBar(c4("4", "quarter").asCue(), c4("4", "quarter").withChord())).partwise()
	without := input19XML(t, text, musicxml.WithReport(false))
	with := input19XML(t, text, musicxml.WithReport(true))
	assert.Empty(t, without.Report.Entries())
	assert.True(t, without.Input.Equal(with.Input), "optional diagnostics do not remove occurrence fidelity")
	model, err := musicxml.Import(decodeText(t, text))
	require.NoError(t, err)
	for _, r := range []*musicxml.Result{without, with, model} {
		rows, err := r.Notation.Notes(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, rows, 2)
		assert.True(t, rows[0].Cue)
		assert.True(t, rows[1].Chord)
		doc, ok := mx.AsScorePartwise(r.Input.Document())
		require.True(t, ok)
		assert.NotNil(t, doc.Part[0].Measure[0].Content[1].Note.Cue)
		assert.NotNil(t, doc.Part[0].Measure[0].Content[2].Note.Chord)
		assessments := r.Input.Fidelity()
		for _, a := range assessments {
			if a.Address.Entry == "" && a.Address.Path == "" {
				assert.Zero(t, a.Address.Node, "document scope has no notation carrier")
			}
		}
		for i, path := range []string{"/score-partwise/part/measure/note/cue", "/score-partwise/part/measure/note[2]/chord"} {
			require.NotZero(t, rows[i].Node)
			_, found := r.Input.Field(musicxml.InputAddress{Path: path})
			assert.False(t, found, "an empty element has no invented scalar field")
			for _, field := range r.Input.Fields() {
				assert.False(t, field.Address.Path == path || strings.HasPrefix(field.Address.Path, path+"/"), "no invented scalar/provenance payload under %s", path)
			}
			for _, property := range []string{"content", "presence", "origin", "occurrence"} {
				found := false
				for _, a := range assessments {
					if a.Address.Entry == "" && a.Address.Path == path && string(a.Property) == property {
						found = true
						assert.Equal(t, rows[i].Node, a.Address.Node, "nearest existing note carrier for %s %s", path, property)
						assert.Equal(t, musicxml.FidelityPreserved, a.State)
						assert.Empty(t, a.Limit)
					}
				}
				assert.True(t, found, "own empty-element assessment %s %s", path, property)
			}
		}
	}
}

func TestInput19FidelityRelationshipsUseRealMarkersAndOwnedRelated(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(c4("4", "quarter").withTie("start"), c4("4", "quarter").withTie("stop"),
		c4("4", "quarter").withNotations(`<tied type="let-ring"/>`)))
	check := func(t *testing.T, r *musicxml.Result, entry string) {
		input19FidelityOrder(t, r.Input)
		relations := nrRelations(t, r.Notation)
		require.Len(t, relations, 2)
		assert.Equal(t, score.ResolutionResolved, relations[0].Endpoints.Resolution)
		assert.Equal(t, score.ResolutionResolved, relations[0].Connection.Resolution)
		assert.Equal(t, score.ResolutionUnavailable, relations[0].Membership.Resolution)
		markers := nrMarkers(t, r.Notation)
		require.Len(t, markers, 3)
		want := []musicxml.InputAddress{
			{Entry: entry, Path: "/score-partwise/part/measure/note/tie", Node: markers[0].Node},
			{Entry: entry, Path: "/score-partwise/part/measure/note[2]/tie", Node: markers[1].Node},
		}
		for _, address := range want {
			a := input19FidelityState(t, r.Input, entry, address.Path, "relationship", musicxml.FidelityLimited)
			assert.Equal(t, address, a.Address)
			assert.Equal(t, "note-relation-membership-unavailable", a.Reason)
			assert.Equal(t, want, a.Related)
			for _, property := range []string{"content", "presence", "origin", "occurrence"} {
				own := input19FidelityState(t, r.Input, entry, address.Path, property, musicxml.FidelityPreserved)
				assert.Equal(t, a.Address, own.Address, "own and relationship rows use the same existing marker carrier")
			}
		}
		ring := musicxml.InputAddress{Entry: entry, Path: "/score-partwise/part/measure/note[3]/notations/tied", Node: markers[2].Node}
		a := input19FidelityState(t, r.Input, entry, ring.Path, "relationship", musicxml.FidelityPreserved)
		assert.Equal(t, []musicxml.InputAddress{ring}, a.Related)
		assert.Empty(t, a.Reason)
		assert.Equal(t, score.ResolutionResolved, relations[1].Connection.Resolution)
		assert.Equal(t, score.ResolutionResolved, relations[1].Membership.Resolution)
		before := r.Input.Fidelity()
		rows := r.Input.Fidelity()
		var paired []int
		for i, row := range rows {
			if row.Property == "relationship" && (row.Address.Path == want[0].Path || row.Address.Path == want[1].Path) {
				paired = append(paired, i)
			}
		}
		require.Len(t, paired, 2)
		require.Len(t, rows[paired[0]].Related, 2)
		rows[paired[0]].Related[0].Path = "/caller"
		rows[paired[0]].Related[1].Entry = "caller.xml"
		rows[paired[0]].Related[1].Node = 999
		assert.Equal(t, want, rows[paired[1]].Related, "assessments returned together must not alias each other's populated Related")
		assert.Equal(t, before, r.Input.Fidelity(), "mutation of existing Related elements must not affect later getters")
	}
	input19Forms(t, f.partwise(), check)
	model, err := musicxml.Import(decodeText(t, f.partwise()))
	require.NoError(t, err)
	check(t, model, "")
}

func input19FidelityOrder(t *testing.T, in *musicxml.Input) {
	t.Helper()
	propertyOrder := map[musicxml.InputProperty]int{}
	for i, p := range []musicxml.InputProperty{"content", "number", "presence", "origin", "occurrence", "relationship", "interpretation", "source-syntax", "source-schema", "source-semantics"} {
		propertyOrder[p] = i
	}
	lastProperty := map[musicxml.InputAddress]int{}
	lastScope := -1
	docRows := 0
	for _, a := range in.Fidelity() {
		scope := 3
		switch {
		case a.Address.Entry == in.Entry() && a.Address.Path == "":
			scope = 0
			docRows++
		case a.Address.Entry == "META-INF/container.xml":
			scope = 1
		case a.Address.Entry != in.Entry() && a.Address.Path == "":
			scope = 2
		}
		assert.GreaterOrEqual(t, scope, lastScope, "document/container/resource/material order at %+v", a.Address)
		lastScope = scope
		if rank, ok := propertyOrder[a.Property]; ok {
			address := musicxml.InputAddress{Entry: a.Address.Entry, Path: a.Address.Path}
			if before, seen := lastProperty[address]; seen {
				assert.GreaterOrEqual(t, rank, before, "property order at %+v: %s", a.Address, a.Property)
			}
			lastProperty[address] = rank
		}
	}
	assert.Positive(t, docRows, "document assessments must actually be present")
}

func TestInput19FidelityOrderIncludesContainerResourcesAndRelationships(t *testing.T) {
	t.Parallel()
	text := onePart(materialBar(c4("4", "quarter").withTie("start"), c4("4", "quarter").withTie("stop"),
		`<link xlink:href="../resources/first.txt"/>`)).partwise()
	text = strings.Replace(text, "<score-partwise", `<score-partwise xmlns:xlink="http://www.w3.org/1999/xlink"`, 1)
	const primary = "scores/main.xml"
	b := input19Archive(t, input19Container(`<rootfile full-path="scores/main.xml"/><rootfile full-path="resources/second.txt" media-type="text/plain"/>`),
		input19Entry{"resources/first.txt", "first"}, input19Entry{primary, text}, input19Entry{"resources/second.txt", "second"})
	r, err := musicxml.ImportMXL(bytes.NewReader(b))
	require.NoError(t, err)
	require.NotNil(t, r)
	input19FidelityOrder(t, r.Input)
	want := []musicxml.InputAddress{
		{Entry: "META-INF/container.xml", Path: "/container/rootfiles/rootfile/@full-path"},
		{Entry: "META-INF/container.xml", Path: "/container/rootfiles/rootfile/@media-type"},
		{Entry: "META-INF/container.xml", Path: "/container/rootfiles/rootfile[2]/@full-path"},
		{Entry: "META-INF/container.xml", Path: "/container/rootfiles/rootfile[2]/@media-type"},
		{Entry: "resources/first.txt"}, {Entry: "resources/second.txt"},
		{Entry: primary, Path: "/score-partwise/part/measure/note/duration"},
		{Entry: primary, Path: "/score-partwise/part/measure/note/tie"},
		{Entry: primary, Path: "/score-partwise/part/measure/note[2]/duration"},
		{Entry: primary, Path: "/score-partwise/part/measure/note[2]/tie"},
		{Entry: primary, Path: "/score-partwise/part/measure/link/@{http://www.w3.org/1999/xlink}href"},
	}
	ranks := map[musicxml.InputAddress]int{}
	for i, a := range want {
		ranks[a] = i
	}
	seen := map[musicxml.InputAddress]bool{}
	last := -1
	relationships := 0
	for _, a := range r.Input.Fidelity() {
		address := musicxml.InputAddress{Entry: a.Address.Entry, Path: a.Address.Path}
		if rank, ok := ranks[address]; ok {
			assert.GreaterOrEqual(t, rank, last, "assessment traversal order at %+v", address)
			last = rank
			seen[address] = true
		}
		if a.Property == "relationship" {
			relationships++
		}
	}
	assert.Len(t, seen, len(want), "all ordered witness scopes must have assessments")
	assert.GreaterOrEqual(t, relationships, 2, "order witness must include actual relationship rows")
}

// Compare public report facts without treating per-run subject/document IDs as
// semantic values. In particular URI derivation must not rewrite raw verdicts,
// findings, counts or locations to agree with the adapter's own InputLink.
func input19SameRawBundle(t *testing.T, want validation.AssessmentBundle, got *validation.AssessmentBundle) {
	t.Helper()
	require.NotNil(t, got)
	assert.Equal(t, want.ResourceCount(), got.ResourceCount())
	assert.Equal(t, want.AdoptionCount(), got.AdoptionCount())
	assert.Equal(t, want.EnumerationComplete(), got.EnumerationComplete())
	report := func(want, got validation.Report) {
		t.Helper()
		axes := func(r validation.Report) []any {
			return []any{r.Requested, r.Profile, r.Target, r.Syntax, r.Conformance, r.AssessmentComplete, r.Counts,
				r.BlockingProblems, r.ModelFailures, r.DiagnosticsTruncated, r.InputComplete, r.Rules}
		}
		assert.Equal(t, axes(want), axes(got))
		assert.Len(t, got.Context, len(want.Context))
		require.Len(t, got.Findings, len(want.Findings))
		facts := func(f validation.Finding) []any {
			var related []string
			for _, location := range f.Related {
				related = append(related, location.Entry+"\x00"+location.Path)
			}
			return []any{f.Rule, f.Category, f.Outcome, f.Reason, f.Expected, f.Actual, f.Location.Entry, f.Location.Path, f.Location.Position, related}
		}
		for i, finding := range want.Findings {
			assert.Equal(t, facts(finding), facts(got.Findings[i]))
		}
	}
	report(want.PackageReport(), got.PackageReport())
	for i := range want.ResourceCount() {
		_, w, wok := want.ResourceReport(i)
		_, g, gok := got.ResourceReport(i)
		require.True(t, wok)
		require.True(t, gok)
		report(w, g)
	}
}
