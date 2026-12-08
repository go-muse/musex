package musicxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func perf17Marker(family, typ, attrs string) string {
	body := `<` + family + ` type="` + typ + `"` + attrs + `/>`
	if family == "tremolo" {
		body = `<tremolo type="` + typ + `"` + attrs + `>2</tremolo>`
	}
	if family == "principal-voice" {
		symbol := "plain"
		if typ == "start" {
			symbol = "Hauptstimme"
		}
		body = `<principal-voice type="` + typ + `" symbol="` + symbol + `"` + attrs + `/>`
	}
	return body
}
func perf17LinkNote(family, typ, attrs, id string) any {
	marker := perf17Marker(family, typ, attrs)
	switch family {
	case "wedge", "pedal", "principal-voice":
		return perf17Direction(marker) + form15Note(id).String()
	case "wavy-line", "tremolo":
		return form15Note(id).withNotations(`<ornaments>` + marker + `</ornaments>`)
	default:
		return form15Note(id).withNotations(`<technical>` + marker + `</technical>`)
	}
}
func perf17Start(family string) string {
	if family == "wedge" {
		return "crescendo"
	}
	return "start"
}
func TestPerformance17EveryLinkFamilyAndDeclaredMembership(t *testing.T) {
	t.Parallel()
	for _, family := range []string{"wedge", "pedal", "wavy-line", "hammer-on", "pull-off", "tremolo", "principal-voice"} {
		t.Run(family, func(t *testing.T) {
			t.Parallel()
			for _, tw := range []bool{false, true} {
				r, d := perf17Read(t, onePart(perf17Bar(perf17LinkNote(family, perf17Start(family), "", "a"), form15Note("inner"), perf17LinkNote(family, "stop", "", "b"))), tw)
				require.Len(t, d.Links, 1)
				link := d.Links[0]
				assert.Equal(t, family, link.Kind)
				markers := perf17Kinds(d, family)
				require.Len(t, markers, 2)
				assert.Equal(t, markers[0].Node, link.Start)
				assert.Equal(t, markers[1].Node, link.Stop)
				assert.Equal(t, []score.StructureID{markers[0].Node, markers[1].Node}, link.Markers)
				members := form15IDs(t, r.Notation, "a", "b")
				if family == "wedge" || family == "pedal" || family == "principal-voice" {
					directions := notationSources(t, r.Notation, "direction")
					require.Len(t, directions, 2)
					members = []score.StructureID{directions[0].Node, directions[1].Node}
				}
				assert.Equal(t, members, link.DeclaredMembers)
				if family == "principal-voice" {
					perf17Text(t, perf17Field(t, markers[0], "@symbol").Value, "token", "Hauptstimme")
					perf17Text(t, perf17Field(t, markers[1], "@symbol").Value, "token", "plain")
				}

				tempo16Resolved(t, link.Endpoints)
				tempo16Resolved(t, link.Continuation)
				assert.NotZero(t, link.Start)
				assert.NotZero(t, link.Stop)
				assert.NotEqual(t, link.Start, link.Stop)
				assert.Contains(t, link.Markers, link.Start)
				assert.Contains(t, link.Markers, link.Stop)
				assert.Equal(t, link.Markers[0], link.Key)
				perf17Status(t, link.Membership, score.ResolutionUnavailable, "performance-membership-not-inferred")
				assert.NotContains(t, link.DeclaredMembers, notationID(t, r.Notation, "inner"))
				if family == "tremolo" || family == "principal-voice" {
					assert.Nil(t, link.Number)
				} else {
					require.NotNil(t, link.Number)
					assert.Equal(t, uint64(1), *link.Number)
				}
				perf17CheckIdentity(t, r.Notation, d)
			}
		})
	}
}
func TestPerformance17NumberedReuseReverseXMLAndCrossStaff(t *testing.T) {
	t.Parallel()
	// Stop is serialized first at1/4; backup establishes start at0 in a
	// different voice/staff. Pairing is by source blocks, musical order checked.
	for _, family := range []string{"wedge", "pedal", "wavy-line", "hammer-on", "pull-off"} {
		t.Run(family, func(t *testing.T) {
			t.Parallel()
			marker := func(typ, attrs string) string {
				m := perf17Marker(family, typ, attrs)
				if family == "wedge" || family == "pedal" {
					return perf17Direction(m)
				}
				container := "technical"
				if family == "wavy-line" {
					container = "ornaments"
				}
				return `<notations><` + container + `>` + m + `</` + container + `></notations>`
			}
			var items []any
			if family == "wedge" || family == "pedal" {
				items = []any{form15Note("lead"), marker("stop", ""), backup("4"), marker(perf17Start(family), ""), form15Note("a").withVoice("2").withStaff("2"), perf17LinkNote(family, perf17Start(family), "", "reuse-a"), perf17LinkNote(family, "stop", "", "reuse-b")}
			} else {
				items = []any{form15Note("lead"), perf17Note("stop", "", marker("stop", "")), backup("8"), strings.TrimSuffix(form15Note("start").withVoice("2").withStaff("2").String(), "</note>") + marker(perf17Start(family), "") + `</note>`, `<forward><duration>4</duration></forward>`, perf17LinkNote(family, perf17Start(family), "", "reuse-a"), perf17LinkNote(family, "stop", "", "reuse-b")}
			}
			f := onePart(meas("1", append([]any{attributes(divisions("4"), timeSig("4", "4"), `<staves>2</staves>`)}, items...)...))
			r, d := perf17Read(t, f, false)
			require.Len(t, d.Links, 2)
			for _, l := range d.Links {
				tempo16Resolved(t, l.Endpoints)
			}
			markers := perf17Kinds(d, family)
			require.Len(t, markers, 4)
			assert.Equal(t, markers[0].Node, d.Links[0].Key)
			assert.Equal(t, markers[1].Node, d.Links[0].Start)
			assert.Equal(t, markers[0].Node, d.Links[0].Stop)
			assert.Equal(t, []score.StructureID{markers[0].Node, markers[1].Node}, d.Links[0].Markers)
			assert.Equal(t, markers[2].Node, d.Links[1].Start)
			assert.Equal(t, markers[3].Node, d.Links[1].Stop)
			assert.Equal(t, []score.StructureID{markers[2].Node, markers[3].Node}, d.Links[1].Markers)
			if family == "wedge" || family == "pedal" {
				directions := notationSources(t, r.Notation, "direction")
				require.Len(t, directions, 4)
				assert.Equal(t, []score.StructureID{directions[0].Node, directions[1].Node}, d.Links[0].DeclaredMembers)
				assert.Equal(t, []score.StructureID{directions[2].Node, directions[3].Node}, d.Links[1].DeclaredMembers)
			} else {
				assert.Equal(t, form15IDs(t, r.Notation, "stop", "start"), d.Links[0].DeclaredMembers)
				assert.Equal(t, form15IDs(t, r.Notation, "reuse-a", "reuse-b"), d.Links[1].DeclaredMembers)
			}

		})
	}
}
func TestPerformance17LinkFailuresDoNotInventPartners(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		types      []string
		attrs      string
		resolution score.StructureResolution
		reason     string
	}{
		{"orphan", []string{"stop"}, "", score.ResolutionMissing, "performance-link-end-missing"},
		{"two starts two stops", []string{"crescendo", "crescendo", "stop", "stop"}, "", score.ResolutionAmbiguous, "performance-link-ambiguous"},
		{"unknown type poisons its key", []string{"crescendo", "future", "stop"}, "", score.ResolutionUnavailable, "performance-link-unavailable"},
		{"invalid number poisons family", []string{"crescendo", "stop"}, ` number="0"`, score.ResolutionUnavailable, "performance-link-unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var items []any
			for i, typ := range tc.types {
				items = append(items, perf17LinkNote("wedge", typ, tc.attrs, fmt.Sprintf("n%d", i)))
			}
			_, d := perf17Read(t, onePart(perf17Bar(items...)), false)
			require.Len(t, d.Links, 1)
			l := d.Links[0]
			perf17Status(t, l.Endpoints, tc.resolution, tc.reason)
			assert.Zero(t, l.Start)
			assert.Zero(t, l.Stop)
			assert.Len(t, l.Markers, len(tc.types))
			assert.Empty(t, l.CandidateKeys)
		})
	}
	for _, family := range []string{"hammer-on", "pull-off", "tremolo"} {
		t.Run("same note/"+family, func(t *testing.T) {
			t.Parallel()
			container := "technical"
			if family == "tremolo" {
				container = "ornaments"
			}
			_, d := perf17Read(t, onePart(perf17Bar(form15Note("a").withNotations(`<`+container+`>`+perf17Marker(family, "start", "")+perf17Marker(family, "stop", "")+`</`+container+`>`))), false)
			require.Len(t, d.Links, 1)
			assert.Equal(t, "performance-link-same-note", d.Links[0].Endpoints.Reason)
		})
	}
	_, d := perf17Read(t, onePart(perf17Bar(form15Note("a"), perf17Direction(`<wedge type="crescendo"/>`), backup("4"), perf17Direction(`<wedge type="stop"/>`))), false)
	require.Len(t, d.Links, 1)
	assert.Equal(t, "performance-link-order", d.Links[0].Endpoints.Reason)
}
func TestPerformance17ContinuationAndSharedBoundary(t *testing.T) {
	t.Parallel()
	for _, family := range []string{"wedge", "pedal", "wavy-line"} {
		t.Run(family, func(t *testing.T) {
			t.Parallel()
			var items []any
			types := []string{perf17Start(family), "continue", "stop"}
			if family == "pedal" {
				types = []string{"sostenuto", "change", "discontinue", "resume", "continue", "stop"}
			}
			for i, typ := range types {
				items = append(items, perf17LinkNote(family, typ, "", fmt.Sprintf("a%d", i)))
			}
			_, d := perf17Read(t, onePart(perf17Bar(items...)), false)
			require.Len(t, d.Links, 1)
			l := d.Links[0]
			tempo16Resolved(t, l.Endpoints)
			tempo16Resolved(t, l.Continuation)
			assert.Len(t, l.Continues, len(types)-2)
			assert.Len(t, l.Markers, len(types))
		})
	}
	f := onePart(perf17Bar(perf17Direction(`<wedge type="crescendo"/>`), form15Note("a"), perf17Direction(`<wedge type="stop"/>`), perf17Direction(`<wedge type="crescendo"/>`), perf17Direction(`<wedge type="continue"/>`), form15Note("b"), perf17Direction(`<wedge type="stop"/>`)))
	_, d := perf17Read(t, f, false)
	require.Len(t, d.Links, 3)
	var pairs []score.StructureID
	var internal musicxml.PerformanceLink
	for _, l := range d.Links {
		if l.Start != 0 {
			tempo16Resolved(t, l.Endpoints)
			assert.Equal(t, score.ResolutionAmbiguous, l.Continuation.Resolution)
			assert.Empty(t, l.Continues)
			pairs = append(pairs, l.Key)
		} else {
			internal = l
		}
	}
	require.Len(t, pairs, 2)
	assert.Equal(t, pairs, internal.CandidateKeys)
	assert.Equal(t, score.ResolutionAmbiguous, internal.Continuation.Resolution)
}
func TestPerformance17LinkPartitionsAndFiniteCollisionGroup(t *testing.T) {
	t.Parallel()
	_, d := perf17Read(t, onePart(perf17Bar(perf17Direction(`<wedge type="crescendo" number="1"/>`), perf17Direction(`<wedge type="diminuendo" number="2"/>`), form15Note("a"), perf17Direction(`<wedge type="stop" number="1"/>`), perf17Direction(`<wedge type="stop" number="2"/>`))), false)
	require.Len(t, d.Links, 2)
	for _, l := range d.Links {
		tempo16Resolved(t, l.Endpoints)
	}
	var items []any
	for i := range 64 {
		items = append(items, perf17Direction(`<wedge type="crescendo"/>`), form15Note(fmt.Sprintf("start%d", i)))
	}
	for i := range 64 {
		items = append(items, perf17Direction(`<wedge type="stop"/>`), form15Note(fmt.Sprintf("stop%d", i)))
	}
	_, d = perf17Read(t, onePart(perf17Bar(items...)), false)
	require.Len(t, d.Links, 1)
	assert.Len(t, d.Links[0].Markers, 128)
	assert.Empty(t, d.Links[0].CandidateKeys)
}

func TestPerformance17UnknownTimeAndBarlineCannotManufactureEndpoints(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, first, last string
		reason            string
	}{
		{"unknown start", `<direction><direction-type><wedge type="crescendo"/></direction-type><offset>100</offset></direction>`, perf17Direction(`<wedge type="stop"/>`), "performance-link-unavailable"},
		{"barline wavy start", `<barline><wavy-line type="start"/></barline>`, `<barline><wavy-line type="continue"/></barline>`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := perf17Read(t, onePart(perf17Bar(tc.first, form15Note("a"), tc.last)), false)
			for _, l := range d.Links {
				assert.NotEqual(t, score.ResolutionResolved, l.Endpoints.Resolution)
				if tc.reason != "" {
					assert.Equal(t, tc.reason, l.Endpoints.Reason)
				}
			}
			if tc.name == "unknown start" {
				require.Len(t, d.Links, 1)
			} else {
				markers := perf17Kinds(d, "wavy-line")
				require.Len(t, markers, 2)
				assert.Equal(t, "performance-shape-invalid", markers[0].Reading.Reason)
			}
		})
	}
	for _, family := range []string{"tremolo", "principal-voice"} {
		t.Run("multiple unnumbered/"+family, func(t *testing.T) {
			t.Parallel()
			_, d := perf17Read(t, onePart(perf17Bar(perf17LinkNote(family, "start", "", "a"), perf17LinkNote(family, "stop", "", "b"), perf17LinkNote(family, "start", "", "c"), perf17LinkNote(family, "stop", "", "d"))), false)
			require.Len(t, d.Links, 1)
			markers := perf17Kinds(d, family)
			require.Len(t, markers, 4)
			var ids []score.StructureID
			for _, m := range markers {
				ids = append(ids, m.Node)
			}
			link := d.Links[0]
			assert.Nil(t, link.Number)
			assert.Equal(t, ids, link.Markers)
			assert.Zero(t, link.Start)
			assert.Zero(t, link.Stop)
			assert.Equal(t, score.ResolutionAmbiguous, link.Endpoints.Resolution)

		})
	}
}

func TestPerformance17NumberedLinksCrossMeasuresAndDistinctSimultaneousNotes(t *testing.T) {
	t.Parallel()
	for _, family := range []string{"wedge", "pedal", "wavy-line", "hammer-on", "pull-off"} {
		t.Run(family, func(t *testing.T) {
			t.Parallel()
			_, d := perf17Read(t, onePart(form15Bar("1", perf17LinkNote(family, perf17Start(family), ` number="16"`, "a")), form15Bar("2", perf17LinkNote(family, "stop", ` number="16"`, "b"))), false)
			require.Len(t, d.Links, 1)
			tempo16Resolved(t, d.Links[0].Endpoints)
			require.NotNil(t, d.Links[0].Number)
			assert.Equal(t, uint64(16), *d.Links[0].Number)
		})
	}
	for _, family := range []string{"hammer-on", "pull-off", "tremolo"} {
		t.Run("same onset distinct notes/"+family, func(t *testing.T) {
			t.Parallel()
			container := "technical"
			if family == "tremolo" {
				container = "ornaments"
			}
			a := form15Note("a").withNotations(`<` + container + `>` + perf17Marker(family, "start", "") + `</` + container + `>`)
			b := pitched("E", 4, "4", "quarter").withChord().withAttrs(` id="b"`).withNotations(`<` + container + `>` + perf17Marker(family, "stop", "") + `</` + container + `>`)
			_, d := perf17Read(t, onePart(perf17Bar(a, b)), false)
			require.Len(t, d.Links, 1)
			tempo16Resolved(t, d.Links[0].Endpoints)
		})
	}
}

func TestPerformance17PedalLineBreakWithoutEndpointsRemainsUnpaired(t *testing.T) {
	t.Parallel()
	_, d := perf17Read(t, onePart(perf17Bar(perf17Direction(`<pedal type="discontinue" line="yes"/>`), form15Note("a"), perf17Direction(`<pedal type="resume" line="yes"/>`))), false)
	markers := perf17Kinds(d, "pedal")
	require.Len(t, markers, 2)
	require.Len(t, d.Links, 2)
	for i, l := range d.Links {
		assert.Equal(t, markers[i].Node, l.Key)
		assert.Equal(t, []score.StructureID{markers[i].Node}, l.Markers)
		assert.Empty(t, l.CandidateKeys)
		assert.Zero(t, l.Start)
		assert.Zero(t, l.Stop)
		assert.Equal(t, "performance-link-end-missing", l.Endpoints.Reason)
		perf17Text(t, perf17Field(t, markers[i], "@type").Value, "token", []string{"discontinue", "resume"}[i])
	}
}
