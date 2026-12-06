package musicxml_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func notationLink(href, attrs string) string {
	return `<link xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="` + href + `"` + attrs + `/>`
}

func TestNotationLocalExternalAndAmbiguousLinks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, href string
		resolution score.StructureResolution
		want       []string
	}{
		{"local", "#target", score.ResolutionResolved, []string{"target"}}, {"percent decoded once", "#a%2520b", score.ResolutionResolved, []string{"a%20b"}},
		{"missing", "#missing", score.ResolutionMissing, nil}, {"ambiguous", "#duplicate", score.ResolutionAmbiguous, []string{"duplicate", "duplicate"}},
		{"external", "https://127.0.0.1:1/score.xml#target", score.ResolutionExternal, nil}, {"relative external", "other.musicxml#target", score.ResolutionExternal, nil},
		{"empty fragment", "#", score.ResolutionUnavailable, nil}, {"xpointer", "#xpointer(target)", score.ResolutionUnavailable, nil}, {"invalid URI", "%zz", score.ResolutionUnavailable, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(notationLink(tt.href, ` name="out"`), c4("1", "quarter").withAttrs(` id="target"`), c4("1", "quarter").withAttrs(` id="duplicate"`), c4("1", "quarter").withAttrs(` id="duplicate"`), c4("1", "quarter").withAttrs(` id="a%20b"`)))
			r := notationImport(t, fixture, false, musicxml.WithReport(false))
			n := r.Notation
			s := notationStructure(t, n)
			links, e := n.Links()
			require.NoError(t, e)
			require.Len(t, links, 1)
			assert.Equal(t, tt.href, links[0].Href)
			assert.Equal(t, new("out"), links[0].Name)
			reference := notationRelation(t, s, links[0].Node, score.RelationReference)
			assert.Equal(t, tt.resolution, reference.Resolution)
			var names []string
			for _, id := range reference.Targets {
				src, found, e := n.Source(id)
				require.NoError(t, e)
				require.True(t, found)
				require.NotNil(t, src.XMLID)
				names = append(names, *src.XMLID)
			}
			assert.Equal(t, tt.want, names)
			anchor := notationRelation(t, s, links[0].Node, score.RelationAnchor)
			assert.Equal(t, score.ResolutionResolved, anchor.Resolution)
			assert.Equal(t, []score.StructureID{notationID(t, n, "target")}, anchor.Targets)
			if tt.resolution == score.ResolutionMissing {
				notationProblem(t, n, links[0].Node, "reference-missing")
			}
			if tt.resolution == score.ResolutionAmbiguous {
				notationProblem(t, n, links[0].Node, "reference-ambiguous")
			}
		})
	}
}

func TestNotationBookmarkAndAnchorResolution(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, prefix, body string
		resolution         score.StructureResolution
		targetElement      string
	}{
		{"next sibling", `<bookmark id="mark" name="here"/>`, c4w().withAttrs(` id="target"`).String(), score.ResolutionResolved, "note"},
		{"position ignored without element", `<bookmark id="mark" position="9"/>`, c4w().String(), score.ResolutionResolved, "note"},
		{"immediate link unavailable", `<bookmark id="mark"/>`, notationLink("#mark", "") + c4w().String(), score.ResolutionUnavailable, ""},
		{"descendant", `<bookmark id="mark" element="pitch" position="1"/>`, c4w().String(), score.ResolutionResolved, "pitch"},
		{"descendant skips link", `<bookmark id="mark" element="pitch" position="1"/>`, notationLink("#mark", "") + c4w().String(), score.ResolutionResolved, "pitch"},
		{"missing position", `<bookmark id="mark" element="pitch"/>`, c4w().String(), score.ResolutionUnavailable, ""},
		{"zero position", `<bookmark id="mark" element="pitch" position="0"/>`, c4w().String(), score.ResolutionUnavailable, ""},
		{"outside descendants", `<bookmark id="mark" element="pitch" position="2"/>`, c4w().String(), score.ResolutionMissing, ""},
		{"no sibling", `<bookmark id="mark"/>`, "", score.ResolutionMissing, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(c4("1", "quarter"), tt.prefix, tt.body))
			r := notationImport(t, fixture, false)
			n := r.Notation
			s := notationStructure(t, n)
			id := notationID(t, n, "mark")
			marks, e := n.Bookmarks()
			require.NoError(t, e)
			require.Len(t, marks, 1)
			assert.Equal(t, id, marks[0].Node)
			relation := notationRelation(t, s, id, score.RelationAnchor)
			assert.Equal(t, tt.resolution, relation.Resolution)
			if tt.targetElement != "" {
				require.Len(t, relation.Targets, 1)
				src, found, e := n.Source(relation.Targets[0])
				require.NoError(t, e)
				require.True(t, found)
				assert.Equal(t, tt.targetElement, src.Path[len(src.Path)-1].Element)
			} else {
				assert.Nil(t, relation.Targets)
			}
		})
	}
}

func TestNotationInstrumentReferenceRoles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, ref  string
		extra      string
		resolution score.StructureResolution
	}{
		{"valid", "I", "", score.ResolutionResolved}, {"missing", "missing", "", score.ResolutionMissing}, {"empty", "", "", score.ResolutionUnavailable},
		{"wrong kind", "player", "", score.ResolutionUnavailable}, {"ambiguous", "I", `<player id="I"><player-name>other</player-name></player>`, score.ResolutionAmbiguous},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(`<sound><play id="`+tt.ref+`"/></sound>`, c4w()))
			fixture.scoreParts = []string{scorePart("P1", "Part", `<score-instrument id="I"><instrument-name>Same</instrument-name></score-instrument><player id="player"><player-name>P</player-name></player>`+tt.extra)}
			r := notationImport(t, fixture, false)
			n := r.Notation
			s := notationStructure(t, n)
			sources := notationSources(t, n, "play")
			require.Len(t, sources, 1)
			assert.Nil(t, sources[0].XMLID, "IDREF is not an ID definition")
			refs, e := n.References()
			require.NoError(t, e)
			var selected []musicxml.StructureReference
			for _, ref := range refs {
				if ref.Node == sources[0].Node {
					selected = append(selected, ref)
				}
			}
			require.Len(t, selected, 1)
			assert.Equal(t, new(tt.ref), selected[0].Value)
			assert.Equal(t, "id", selected[0].Attribute)
			relation := notationRelation(t, s, sources[0].Node, score.RelationReference)
			assert.Equal(t, tt.resolution, relation.Resolution)
			assert.Equal(t, selected[0].Relation, relation.ID)
		})
	}
	t.Run("unqualified midi device references whole local instrument set", func(t *testing.T) {
		t.Parallel()
		fixture := onePart(bar1(`<sound><midi-device>dev</midi-device><play/></sound>`, c4w()))
		fixture.scoreParts = []string{scorePart("P1", "Part", `<score-instrument id="A"><instrument-name>Same</instrument-name></score-instrument><score-instrument id="B"><instrument-name>Same</instrument-name></score-instrument>`)}
		n := notationImport(t, fixture, false).Notation
		s := notationStructure(t, n)
		device := notationSources(t, n, "midi-device")
		require.Len(t, device, 1)
		relation := notationRelation(t, s, device[0].Node, score.RelationReference)
		assert.Equal(t, score.ResolutionResolved, relation.Resolution)
		assert.Equal(t, []score.StructureID{notationID(t, n, "A"), notationID(t, n, "B")}, relation.Targets)
		play := notationSources(t, n, "play")
		require.Len(t, play, 1)
		unknown := notationRelation(t, s, play[0].Node, score.RelationReference)
		assert.Equal(t, score.ResolutionUnavailable, unknown.Resolution)
	})
}

func TestNotationGroupingSourceOrderAndRawTokens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		content    []any
		resolution score.StructureResolution
	}{
		{"musical position reverses", []any{c4("2", "half"), `<grouping type="start" id="start"><feature type="purpose">A</feature></grouping>`, backup("2"), `<grouping type="stop" id="stop"><feature type="end">B</feature></grouping>`, c4("2", "half").withVoice("2")}, score.ResolutionResolved},
		{"source stop first", []any{`<grouping type="stop" id="stop"/>`, c4("1", "quarter"), `<grouping type="start" id="start"/>`}, score.ResolutionUnavailable},
		{"duplicate starts", []any{`<grouping type="start" id="start"/><grouping type="start"/><grouping type="stop" id="stop"/>`, c4w()}, score.ResolutionUnavailable},
		{"missing stop", []any{`<grouping type="start" id="start"/>`, c4w()}, score.ResolutionMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n := notationImport(t, onePart(bar1(tt.content...)), false).Notation
			s := notationStructure(t, n)
			start := notationID(t, n, "start")
			relation := notationRelation(t, s, start, score.RelationSpan)
			assert.Equal(t, tt.resolution, relation.Resolution)
			if tt.resolution == score.ResolutionResolved {
				stop := notationID(t, n, "stop")
				assert.Equal(t, []score.StructureID{stop}, relation.Targets)
				a, b := notationOccurrence(t, s, start), notationOccurrence(t, s, stop)
				require.NotNil(t, a.Point)
				require.NotNil(t, b.Point)
				assert.True(t, a.Point.Offset.Equal(fraction.MustNew(1, 2)))
				assert.True(t, b.Point.Offset.Equal(fraction.MustNew(0, 1)))
				groups, e := n.Groupings()
				require.NoError(t, e)
				require.Len(t, groups, 2)
				assert.Equal(t, new("end"), groups[1].Features[0].Type)
				assert.Equal(t, "B", groups[1].Features[0].Text)
			}
		})
	}
	t.Run("independent overlapping tokens", func(t *testing.T) {
		t.Parallel()
		n := notationImport(t, onePart(bar1(`<grouping type="start" id="a"/><grouping type="start" id="b" number="" member-of=""/><grouping type="single" number="1" member-of="g"/><grouping type="stop" number="1"/><grouping type="stop" number="" member-of=""/>`, c4w())), false).Notation
		s := notationStructure(t, n)
		for _, id := range []string{"a", "b"} {
			r := notationRelation(t, s, notationID(t, n, id), score.RelationSpan)
			assert.Equal(t, score.ResolutionResolved, r.Resolution)
		}
		groups, e := n.Groupings()
		require.NoError(t, e)
		require.Len(t, groups, 5)
		assert.Nil(t, groups[0].Number)
		assert.Equal(t, new(""), groups[1].Number)
		assert.Nil(t, groups[0].MemberOf)
		assert.Equal(t, new(""), groups[1].MemberOf)
	})
}

func TestNotationPartGroupsAndResources(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := twoParts([]xmeasure{bar1(direction(directionType(`<image source="http://127.0.0.1:1/image.svg" type="image/svg+xml"/>`)), c4w())}, []xmeasure{bar1(c4w())})
			fixture.partList = `<part-group type="start"><group-name>Same</group-name><group-abbreviation>G</group-abbreviation><group-name-display><display-text>Group</display-text></group-name-display><group-abbreviation-display><display-text>Gr.</display-text></group-abbreviation-display></part-group>` + scorePart("P1", "Same") + `<part-group type="start" number="2"/>` + scorePart("P2", "Same") + `<part-group type="stop"/><part-group type="stop" number="2"/>`
			n := notationImport(t, fixture, tw).Notation
			s := notationStructure(t, n)
			markers, e := n.PartGroupMarkers()
			require.NoError(t, e)
			require.Len(t, markers, 4)
			assert.Nil(t, markers[0].Number)
			assert.Equal(t, markers[0].Group, markers[2].Group)
			assert.Equal(t, markers[1].Group, markers[3].Group)
			assert.NotEqual(t, markers[0].Group, markers[1].Group)
			r1 := notationRelation(t, s, markers[0].Group, score.RelationMembership)
			assert.Equal(t, []score.StructureID{notationID(t, n, "P1"), notationID(t, n, "P2")}, r1.Targets)
			r2 := notationRelation(t, s, markers[1].Group, score.RelationMembership)
			assert.Equal(t, []score.StructureID{notationID(t, n, "P2")}, r2.Targets)
			labels, e := n.Labels(markers[0].Group)
			require.NoError(t, e)
			require.Len(t, labels, 4)
			resources, e := n.Resources()
			require.NoError(t, e)
			require.Len(t, resources, 1)
			assert.Equal(t, "http://127.0.0.1:1/image.svg", resources[0].Source)
			assert.Equal(t, "image/svg+xml", resources[0].Type)
			ref := notationRelation(t, s, resources[0].Node, score.RelationReference)
			assert.Equal(t, score.ResolutionExternal, ref.Resolution)
		})
	}
}

func TestNotationDoesNotFetchExternalResources(t *testing.T) {
	t.Parallel()
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(server.Close)
	fixture := onePart(bar1(notationLink(server.URL+"/score.musicxml#note", ""), direction(directionType(`<image source="`+server.URL+`/picture.svg" type="image/svg+xml"/>`)), c4w()))
	n := notationImport(t, fixture, false).Notation
	links, e := n.Links()
	require.NoError(t, e)
	require.Len(t, links, 1)
	resources, e := n.Resources()
	require.NoError(t, e)
	require.Len(t, resources, 1)
	server.Close()
	assert.Zero(t, calls.Load(), "structural import preserves URIs without fetching")
}

func TestNotationEveryInstrumentIDREFUsesItsLocalPart(t *testing.T) {
	t.Parallel()
	note := strings.Replace(c4w().String(), "<voice>", `<instrument id="I"/><voice>`, 1)
	fixture := twoParts([]xmeasure{bar1(`<sound><instrument-change id="I"/><midi-device id="I">device</midi-device><midi-instrument id="I"><midi-channel>1</midi-channel></midi-instrument><play id="I"/></sound>`, note)}, []xmeasure{bar1(`<sound><play id="I"/></sound>`, c4w())})
	fixture.scoreParts = []string{scorePart("P1", "Part", `<part-link xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="parts/part.musicxml" xlink:type="simple" xlink:role="part" xlink:title="Part" xlink:show="new" xlink:actuate="onRequest"><instrument-link id="I"/><group-link>sound</group-link></part-link><score-instrument id="I"><instrument-name>Instrument</instrument-name></score-instrument><midi-instrument id="I"><midi-channel>1</midi-channel></midi-instrument><group>sound</group>`), scorePart("P2", "Part")}
	n := notationImport(t, fixture, false).Notation
	s := notationStructure(t, n)
	instrument := notationID(t, n, "I")
	ownPart := notationID(t, n, "P1")
	for _, element := range []string{"instrument", "instrument-change", "midi-device", "midi-instrument", "instrument-link", "play"} {
		sources := notationSources(t, n, element)
		require.NotEmpty(t, sources, element)
		for _, src := range sources {
			assert.Nil(t, src.XMLID)
			r := notationRelation(t, s, src.Node, score.RelationReference)
			owner := src.Node
			for {
				node, found, err := s.Node(owner)
				require.NoError(t, err)
				require.True(t, found)
				if node.Kind == score.StructurePart {
					break
				}
				owner = node.Parent
				require.NotZero(t, owner)
			}
			if owner == ownPart {
				assert.Equal(t, score.ResolutionResolved, r.Resolution)
				assert.Equal(t, []score.StructureID{instrument}, r.Targets)
			} else {
				assert.Equal(t, "play", element)
				assert.Equal(t, score.ResolutionUnavailable, r.Resolution)
				assert.Nil(t, r.Targets)
			}
		}
	}
	links, e := n.Links()
	require.NoError(t, e)
	require.Len(t, links, 1)
	link := links[0]
	assert.Equal(t, "parts/part.musicxml", link.Href)
	assert.Equal(t, new("simple"), link.Type)
	assert.Equal(t, new("part"), link.Role)
	assert.Equal(t, new("Part"), link.Title)
	assert.Equal(t, new("new"), link.Show)
	assert.Equal(t, new("onRequest"), link.Actuate)
	assert.Equal(t, score.ResolutionExternal, notationRelation(t, s, link.Node, score.RelationReference).Resolution)
	groupNames, e := n.PartGroupNames()
	require.NoError(t, e)
	require.Len(t, groupNames, 2)
	for _, g := range groupNames {
		assert.Equal(t, "sound", g.Text)
	}
}
