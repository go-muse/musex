package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func nrMark(kind, typ, attrs, text string) string {
	return "<" + kind + " type=\"" + typ + "\"" + attrs + ">" + text + "</" + kind + ">"
}
func nrNote(id, kind, typ, attrs string) xnote {
	return c4("4", "quarter").withAttrs(" id=\"" + id + "\"").withNotations(nrMark(kind, typ, attrs, ""))
}
func nrStatus(t *testing.T, got musicxml.NoteRelationStatus, res score.StructureResolution, reason string, related []score.StructureID) {
	t.Helper()
	assert.Equal(t, res, got.Resolution)
	assert.Equal(t, reason, got.Reason)
	assert.Equal(t, len(related), len(got.Related))
	if len(related) > 0 {
		assert.Equal(t, related, got.Related)
	}
}
func nrRelations(t *testing.T, n *musicxml.Notation) []musicxml.NoteRelation {
	t.Helper()
	rows, err := n.NoteRelations(score.StructureScope{})
	require.NoError(t, err)
	return rows
}
func nrMarkers(t *testing.T, n *musicxml.Notation) []musicxml.NoteRelationMarker {
	t.Helper()
	rows, err := n.NoteRelationMarkers(score.StructureScope{})
	require.NoError(t, err)
	return rows
}
func nrIDs(ms []musicxml.NoteRelationMarker) []score.StructureID {
	out := make([]score.StructureID, len(ms))
	for i, m := range ms {
		out[i] = m.Node
	}
	return out
}
func nrMembers(t *testing.T, n *musicxml.Notation, names ...string) []score.StructureID {
	t.Helper()
	out := make([]score.StructureID, len(names))
	for i, name := range names {
		out[i] = notationID(t, n, name)
	}
	return out
}
func nrSpan(t *testing.T, n *musicxml.Notation, g musicxml.NoteRelation, start, stop string) {
	t.Helper()
	nrStatus(t, g.Endpoints, score.ResolutionResolved, "", nil)
	nrStatus(t, g.Connection, score.ResolutionResolved, "", nil)
	nrStatus(t, g.Membership, score.ResolutionUnavailable, "note-relation-membership-unavailable", g.DeclaredMembers)
	assert.Equal(t, musicxml.NoteRelationSpan, g.Form)
	for _, tc := range []struct {
		id        score.StructureID
		note, typ string
	}{{g.Start, start, "start"}, {g.Stop, stop, "stop"}} {
		m, ok, err := n.NoteRelationMarker(tc.id)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, notationID(t, n, tc.note), m.Note)
		assert.Equal(t, tc.typ, m.Type)
	}
}

// M13-1, C13-1/11/19: raw presence, defaults and distinct source occurrences.
func TestNoteRelationRawMarkers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, kind, attrs, text                  string
		number, effective                        *uint64
		line, effectiveLine, textValue, timeOnly *string
		slide                                    *musicxml.SlideSound
	}{
		{name: "tie time condition", kind: "tie", attrs: ` time-only="1, 3"`, timeOnly: new("1, 3")},
		{name: "implicit tied has no default number", kind: "tied"},
		{name: "tied explicit", kind: "tied", attrs: ` number="16" line-type="dashed"`, number: new(uint64(16)), effective: new(uint64(16)), line: new("dashed"), effectiveLine: new("dashed")},
		{name: "slur default", kind: "slur", effective: new(uint64(1))},
		{name: "slur explicit default", kind: "slur", attrs: ` number="1" line-type="solid"`, number: new(uint64(1)), effective: new(uint64(1)), line: new("solid"), effectiveLine: new("solid")},
		{name: "invalid zero number retained", kind: "slur", attrs: ` number="0"`, number: new(uint64(0))},
		{name: "invalid large number retained", kind: "tied", attrs: ` number="17"`, number: new(uint64(17))},
		{name: "glissando empty text", kind: "glissando", effective: new(uint64(1)), effectiveLine: new("wavy"), textValue: new("")},
		{name: "glissando own text", kind: "glissando", attrs: ` number="2" line-type="alien"`, text: " gliss. ", number: new(uint64(2)), effective: new(uint64(2)), line: new("alien"), effectiveLine: new("alien"), textValue: new(" gliss. ")},
		{name: "slide defaults", kind: "slide", effective: new(uint64(1)), effectiveLine: new("solid"), textValue: new(""), slide: &musicxml.SlideSound{EffectiveAccelerate: "no", EffectiveBeats: 4, EffectiveFirstBeat: 25, EffectiveLastBeat: 75}},
		{name: "slide explicit defaults", kind: "slide", attrs: ` accelerate="no" beats="4" first-beat="25" last-beat="75"`, effective: new(uint64(1)), effectiveLine: new("solid"), textValue: new(""), slide: &musicxml.SlideSound{Accelerate: new("no"), Beats: new(float64(4)), FirstBeat: new(float64(25)), LastBeat: new(float64(75)), EffectiveAccelerate: "no", EffectiveBeats: 4, EffectiveFirstBeat: 25, EffectiveLastBeat: 75}},
		{name: "slide fractional and zero", kind: "slide", attrs: ` accelerate="yes" beats="2.5" first-beat="0" last-beat="100" line-type="dotted"`, text: " port. ", effective: new(uint64(1)), line: new("dotted"), effectiveLine: new("dotted"), textValue: new(" port. "), slide: &musicxml.SlideSound{Accelerate: new("yes"), Beats: new(2.5), FirstBeat: new(float64(0)), LastBeat: new(float64(100)), EffectiveAccelerate: "yes", EffectiveBeats: 2.5, EffectiveFirstBeat: 0, EffectiveLastBeat: 100}},
		{name: "slide independent default", kind: "slide", attrs: ` beats="0"`, effective: new(uint64(1)), effectiveLine: new("solid"), textValue: new(""), slide: &musicxml.SlideSound{Beats: new(float64(0)), EffectiveAccelerate: "no", EffectiveBeats: 0, EffectiveFirstBeat: 25, EffectiveLastBeat: 75}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			note := c4("4", "quarter").withAttrs(` id="note"`)
			if tc.kind == "tie" {
				note = note.withTieAttrs("start", tc.attrs)
			} else {
				note = note.withNotations(nrMark(tc.kind, "start", tc.attrs, tc.text))
			}
			rhythmForms(t, onePart(materialBar(note)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				rows := nrMarkers(t, n)
				require.Len(t, rows, 1)
				m := rows[0]
				assert.Equal(t, musicxml.NoteRelationKind(tc.kind), m.Kind)
				assert.Equal(t, "start", m.Type)
				assert.Equal(t, notationID(t, n, "note"), m.Note)
				assert.Equal(t, tc.number, m.Number)
				assert.Equal(t, tc.effective, m.EffectiveNumber)
				assert.Equal(t, tc.line, m.LineType)
				assert.Equal(t, tc.effectiveLine, m.EffectiveLineType)
				assert.Equal(t, tc.timeOnly, m.TimeOnly)
				assert.Equal(t, tc.textValue, m.Text)
				assert.Equal(t, tc.slide, m.Slide)
				srcs := notationSources(t, n, tc.kind)
				require.Len(t, srcs, 1)
				assert.Equal(t, srcs[0].Node, m.Node)
				own, err := n.NoteRelationMarkersForNote(m.Note)
				require.NoError(t, err)
				assert.Equal(t, rows, own)
				one, found, err := n.NoteRelationMarker(m.Node)
				require.NoError(t, err)
				require.True(t, found)
				assert.Equal(t, m, one)
				s := notationStructure(t, n)
				node, found, err := s.Node(m.Node)
				require.NoError(t, err)
				require.True(t, found)
				assert.Equal(t, score.StructureAnnotation, node.Kind)
				o, owner := notationOccurrence(t, s, m.Node), notationOccurrence(t, s, m.Note)
				assert.Equal(t, owner.Part, o.Part)
				assert.Equal(t, owner.Point, o.Point)
				nrInheritedBinding(t, o.Voice, owner.Voice, m.Note)
				nrInheritedBinding(t, o.Staff, owner.Staff, m.Note)
				assert.Nil(t, srcs[0].Voice)
				assert.Nil(t, srcs[0].Staff)
			})
		})
	}
}

func TestNoteRelationMarkersBelongToTheirOwnChordSlot(t *testing.T) {
	t.Parallel()
	for _, member := range []bool{false, true} {
		t.Run(fmt.Sprint(member), func(t *testing.T) {
			t.Parallel()
			a := c4("4", "quarter").withAttrs(` id="head"`)
			b := c4("4", "quarter").withChord().withAttrs(` id="member"`)
			marked, empty := "head", "member"
			if member {
				b = b.withNotations("<tied type=\"let-ring\"/>")
				marked, empty = empty, marked
			} else {
				a = a.withNotations("<tied type=\"let-ring\"/>")
			}
			rhythmForms(t, onePart(materialBar(a, b)), func(t *testing.T, r *musicxml.Result) {
				rows, err := r.Notation.NoteRelationMarkersForNote(notationID(t, r.Notation, marked))
				require.NoError(t, err)
				require.Len(t, rows, 1)
				none, err := r.Notation.NoteRelationMarkersForNote(notationID(t, r.Notation, empty))
				require.NoError(t, err)
				assert.Empty(t, none)
				groups, err := r.Notation.NoteRelationsForNote(notationID(t, r.Notation, empty))
				require.NoError(t, err)
				assert.Empty(t, groups)
				assert.Equal(t, nrMembers(t, r.Notation, marked), nrRelations(t, r.Notation)[0].DeclaredMembers)
			})
		})
	}
}

func TestNoteRelationNumberedPairingProfiles(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"tied", "slur", "glissando", "slide"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			for _, tc := range []struct {
				name        string
				notes       []any
				start, stop string
			}{
				{"ordinary", []any{nrNote("a", kind, "start", " number=\"2\""), nrNote("z", kind, "stop", " number=\"2\"")}, "a", "z"},
				{"XML reverse with direct music order", []any{forward("8", "1"), nrNote("z", kind, "stop", " number=\"2\"").withStaff("2").withVoice("2"), backup("12"), nrNote("a", kind, "start", " number=\"2\"").withStaff("1")}, "a", "z"},
				{"equal onset", []any{nrNote("a", kind, "start", " number=\"2\""), nrNote("z", kind, "stop", " number=\"2\"").withChord().withAlter("1")}, "a", "z"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					rhythmForms(t, onePart(materialBar(tc.notes...)), func(t *testing.T, r *musicxml.Result) {
						n := r.Notation
						gs := nrRelations(t, n)
						require.Len(t, gs, 1)
						g := gs[0]
						nrSpan(t, n, g, tc.start, tc.stop)
						assert.Equal(t, musicxml.NoteRelationKind(kind), g.Kind)
						assert.Equal(t, nrIDs(nrMarkers(t, n)), g.Markers)
						assert.Equal(t, g.Markers[0], g.Key)
						got, found, err := n.NoteRelation(g.Key)
						require.NoError(t, err)
						require.True(t, found)
						assert.Equal(t, g, got)
						scope := rhythmScope(t, n, "z")
						rows, err := n.NoteRelations(scope)
						require.NoError(t, err)
						assert.Equal(t, gs, rows, "filter returns the whole record")
					})
				})
			}
		})
	}
}

func TestNoteRelationNumberedReuseOverlapAndIsolation(t *testing.T) {
	t.Parallel()
	bar := materialBar(nrNote("a", "slur", "start", " number=\"1\""), nrNote("b", "slur", "start", " number=\"2\""), c4("4", "quarter"), nrNote("c", "slur", "stop", " number=\"1\""))
	second := meas("2", nrNote("d", "slur", "stop", " number=\"2\""), nrNote("e", "slur", "start", " number=\"1\""), nrNote("f", "slur", "stop", " number=\"1\""))
	f := onePart(bar, second)
	f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{materialBar(nrNote("otherA", "slur", "start", " number=\"1\""), nrNote("otherZ", "slur", "stop", " number=\"1\""))}})
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		gs := nrRelations(t, r.Notation)
		require.Len(t, gs, 4)
		type expectedPair struct {
			a, z, part string
			key        score.StructureID
		}
		want := []expectedPair{{a: "a", z: "c", part: "P1"}, {a: "b", z: "d", part: "P1"}, {a: "e", z: "f", part: "P1"}, {a: "otherA", z: "otherZ", part: "P2"}}
		for i := range want {
			markers, err := r.Notation.NoteRelationMarkersForNote(notationID(t, r.Notation, want[i].a))
			require.NoError(t, err)
			require.Len(t, markers, 1)
			want[i].key = markers[0].Node
		}
		// Timewise interleaves parts by measure. Expected pair membership is
		// fixed by the fixture; only its delivery order follows source keys.
		sources, err := r.Notation.Sources()
		require.NoError(t, err)
		i := 0
		for _, source := range sources {
			for _, pair := range want {
				if source.Node == pair.key {
					require.Less(t, i, len(gs))
					nrSpan(t, r.Notation, gs[i], pair.a, pair.z)
					assert.Equal(t, pair.key, gs[i].Key)
					assert.Equal(t, notationID(t, r.Notation, pair.part), gs[i].Part)
					assert.Equal(t, nrMembers(t, r.Notation, pair.a, pair.z), gs[i].DeclaredMembers)
					i++
				}
			}
		}
		assert.Equal(t, len(want), i)
		all := nrMarkers(t, r.Notation)
		var seen []score.StructureID
		for _, g := range gs {
			seen = append(seen, g.Markers...)
		}
		assert.ElementsMatch(t, nrIDs(all), seen)
	})
}

func TestNoteRelationNumberedErrorsDoNotInventEndpoints(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		types  []string
		attrs  string
		res    score.StructureResolution
		reason string
	}{
		{"start only", []string{"start"}, " number=\"1\"", score.ResolutionMissing, "note-relation-end-missing"},
		{"stop only", []string{"stop"}, " number=\"1\"", score.ResolutionMissing, "note-relation-end-missing"},
		{"repeated start", []string{"start", "start", "stop", "stop"}, " number=\"1\"", score.ResolutionAmbiguous, "note-relation-pairing-ambiguous"},
		{"odd stream", []string{"start", "stop", "start"}, " number=\"1\"", score.ResolutionAmbiguous, "note-relation-pairing-ambiguous"},
		{"unknown type", []string{"alien", "stop"}, " number=\"1\"", score.ResolutionUnavailable, "note-relation-type-unavailable"},
		{"invalid number", []string{"start"}, " number=\"17\"", score.ResolutionUnavailable, "note-relation-number-unavailable"},
		{"reversed musical order", []string{"stop", "start"}, " number=\"1\"", score.ResolutionUnavailable, "note-relation-order-unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := make([]any, len(tc.types))
			for i, typ := range tc.types {
				items[i] = nrNote(fmt.Sprintf("n%d", i), "slur", typ, tc.attrs)
			}
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				gs := nrRelations(t, n)
				require.Len(t, gs, 1)
				g := gs[0]
				assert.Equal(t, musicxml.NoteRelationUnresolved, g.Form)
				assert.Zero(t, g.Start)
				assert.Zero(t, g.Stop)
				assert.Equal(t, nrIDs(nrMarkers(t, n)), g.Markers)
				nrStatus(t, g.Endpoints, tc.res, tc.reason, g.Markers)
				nrStatus(t, g.Connection, score.ResolutionUnavailable, "note-relation-endpoints-unavailable", g.Markers)
				notationProblem(t, n, g.Key, tc.reason)
			})
		})
	}
}

func TestNoteRelationLocalAndLetRing(t *testing.T) {
	t.Parallel()
	for _, number := range []string{"", " number=\"2\""} {
		t.Run(number, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(rest("4", "quarter").withoutVoice().withAttrs(" id=\"local\"").withNotations(nrMark("tied", "stop", number, "")+nrMark("tied", "start", number, "")), nrNote("ring", "tied", "let-ring", " number=\"17\""))), func(t *testing.T, r *musicxml.Result) {
				gs := nrRelations(t, r.Notation)
				require.Len(t, gs, 2)
				g := gs[0]
				assert.Equal(t, musicxml.NoteRelationLocal, g.Form)
				assert.Equal(t, g.Markers[1], g.Start)
				assert.Equal(t, g.Markers[0], g.Stop)
				nrStatus(t, g.Endpoints, score.ResolutionResolved, "", nil)
				nrStatus(t, g.Connection, score.ResolutionResolved, "", nil)
				nrStatus(t, g.Membership, score.ResolutionResolved, "", nil)
				assert.Equal(t, nrMembers(t, r.Notation, "local"), g.DeclaredMembers)
				g = gs[1]
				assert.Equal(t, musicxml.NoteRelationLetRing, g.Form)
				assert.Zero(t, g.Start)
				assert.Zero(t, g.Stop)
				assert.Empty(t, g.Continues)
				assert.Equal(t, musicxml.NoteRelationStatus{}, g.Endpoints)
				nrStatus(t, g.Connection, score.ResolutionResolved, "", nil)
				nrStatus(t, g.Membership, score.ResolutionResolved, "", nil)
				notationProblem(t, r.Notation, g.Key, "note-relation-number-unavailable")
			})
		})
	}
}

func TestNoteRelationContinueHasIndependentMembership(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"tied", "slur"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			for _, tc := range []struct {
				name   string
				items  []any
				groups int
				reason string
				res    score.StructureResolution
			}{
				{"unique", []any{nrNote("a", kind, "start", " number=\"1\""), nrNote("c", kind, "continue", " number=\"1\""), nrNote("z", kind, "stop", " number=\"1\"")}, 1, "", score.ResolutionResolved},
				{"orphan", []any{nrNote("c", kind, "continue", " number=\"1\"")}, 1, "note-relation-end-missing", score.ResolutionMissing},
				{"outside", []any{nrNote("a", kind, "start", " number=\"1\""), nrNote("z", kind, "stop", " number=\"1\""), nrNote("c", kind, "continue", " number=\"1\"")}, 2, "note-relation-order-unavailable", score.ResolutionUnavailable},
				{"shared boundary", []any{nrNote("a", kind, "start", " number=\"1\""), nrNote("z", kind, "stop", " number=\"1\""), backup("4"), nrNote("c", kind, "continue", " number=\"1\"").withVoice("2"), backup("4"), nrNote("b", kind, "start", " number=\"1\"").withVoice("3"), nrNote("d", kind, "stop", " number=\"1\"")}, 3, "note-relation-continuation-ambiguous", score.ResolutionAmbiguous},
				{"colliding stream", []any{nrNote("a", kind, "start", " number=\"1\""), nrNote("b", kind, "start", " number=\"1\""), nrNote("c", kind, "continue", " number=\"1\""), nrNote("z", kind, "stop", " number=\"1\"")}, 2, "note-relation-pairing-ambiguous", score.ResolutionAmbiguous},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					rhythmForms(t, onePart(materialBar(tc.items...)), func(t *testing.T, r *musicxml.Result) {
						n := r.Notation
						gs := nrRelations(t, n)
						require.Len(t, gs, tc.groups)
						own, err := n.NoteRelationMarkersForNote(notationID(t, n, "c"))
						require.NoError(t, err)
						require.Len(t, own, 1)
						cont := own[0].Node
						matches, err := n.NoteRelationsForNote(own[0].Note)
						require.NoError(t, err)
						require.Len(t, matches, 1)
						g := matches[0]
						if tc.reason == "" {
							nrSpan(t, n, g, "a", "z")
							assert.Equal(t, []score.StructureID{cont}, g.Continues)
							assert.Equal(t, nrMembers(t, n, "a", "c", "z"), g.DeclaredMembers)
						} else {
							assert.Equal(t, musicxml.NoteRelationUnresolved, g.Form)
							assert.Zero(t, g.Start)
							assert.Zero(t, g.Stop)
							assert.Empty(t, g.Continues)
							assert.Equal(t, tc.res, g.Endpoints.Resolution)
							assert.Equal(t, tc.reason, g.Endpoints.Reason)
							assert.Contains(t, g.Endpoints.Related, cont)
							notationProblem(t, n, g.Key, tc.reason)
							if tc.name == "shared boundary" || tc.name == "colliding stream" {
								assert.Equal(t, nrIDs(nrMarkers(t, n)), g.Endpoints.Related)
							}
						}
					})
				})
			}
		})
	}
}

// The marker inherits context from its actual note, not from an intermediate
// notations carrier. This is the clarified 36.10 binding rule in architecture §2.
func nrInheritedBinding(t *testing.T, got, parent score.StructureBinding, note score.StructureID) {
	t.Helper()
	if parent.Target != 0 {
		assert.Equal(t, parent.Target, got.Target)
		assert.Equal(t, score.OriginDerived, got.Origin)
		assert.Equal(t, "musicxml.scope.parent", got.Rule)
		assert.Equal(t, []score.StructureID{note}, got.Evidence)
	} else if parent.Origin == score.OriginAbsent {
		assert.Equal(t, score.StructureBinding{}, got)
	} else {
		assert.Zero(t, got.Target)
		assert.Equal(t, score.OriginUnavailable, got.Origin)
		assert.Empty(t, got.Rule)
		assert.Equal(t, []score.StructureID{note}, got.Evidence)
	}
}

func TestNoteRelationUnknownBindingsRemainUnknownAndDoNotMatchConcreteScope(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(nrNote("unbound", "slur", "start", "").asGrace("<grace/>").withoutType().withoutVoice().withStaff("0"), c4("4", "quarter").withAttrs(" id=\"known\"")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ms := nrMarkers(t, n)
		require.Len(t, ms, 1)
		owner := notationOccurrence(t, notationStructure(t, n), ms[0].Note)
		marker := notationOccurrence(t, notationStructure(t, n), ms[0].Node)
		assert.Zero(t, owner.Voice.Target)
		assert.Equal(t, score.OriginAbsent, owner.Voice.Origin)
		assert.Zero(t, owner.Staff.Target)
		assert.Equal(t, score.OriginUnavailable, owner.Staff.Origin)
		nrInheritedBinding(t, marker.Voice, owner.Voice, ms[0].Note)
		nrInheritedBinding(t, marker.Staff, owner.Staff, ms[0].Note)
		scope := rhythmScope(t, n, "known")
		for _, s := range []score.StructureScope{{Part: scope.Part, Voice: scope.Voice}, {Part: scope.Part, Staff: scope.Staff}, scope} {
			rows, err := n.NoteRelationMarkers(s)
			require.NoError(t, err)
			assert.Empty(t, rows)
		}
	})
}

func TestNoteRelationContinueBeforeBothEndpointsRecomputesKey(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"slur", "tied"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			// Source order is c,a,z; musical order is a,c,z with no overlap.
			f := onePart(materialBar(forward("4", "1"), nrNote("c", kind, "continue", " number=\"3\""), backup("8"), nrNote("a", kind, "start", " number=\"3\""), forward("4", "1"), nrNote("z", kind, "stop", " number=\"3\"")))
			rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				gs := nrRelations(t, n)
				require.Len(t, gs, 1)
				g := gs[0]
				nrSpan(t, n, g, "a", "z")
				ms := nrMarkers(t, n)
				require.Len(t, ms, 3)
				assert.Equal(t, "continue", ms[0].Type)
				assert.Equal(t, "start", ms[1].Type)
				assert.Equal(t, "stop", ms[2].Type)
				assert.Equal(t, ms[0].Node, g.Key)
				assert.Equal(t, ms[1].Node, g.Start)
				assert.Equal(t, ms[2].Node, g.Stop)
				assert.Equal(t, nrIDs(ms), g.Markers)
				assert.Equal(t, []score.StructureID{ms[0].Node}, g.Continues)
				assert.Equal(t, nrMembers(t, n, "c", "a", "z"), g.DeclaredMembers)
				got, found, err := n.NoteRelation(g.Key)
				require.NoError(t, err)
				require.True(t, found)
				assert.Equal(t, g, got)
				missing, found, err := n.NoteRelation(g.Start)
				require.NoError(t, err)
				assert.False(t, found)
				assert.Equal(t, musicxml.NoteRelation{}, missing)
			})
		})
	}
}
