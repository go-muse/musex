package musicxml_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
