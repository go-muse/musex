package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func nrArps(t *testing.T, n *musicxml.Notation) []musicxml.ArpeggiationGroup {
	t.Helper()
	rows, err := n.Arpeggiations(score.StructureScope{})
	require.NoError(t, err)
	return rows
}
func nrArpNote(id, kind, attrs string) xnote {
	return c4("4", "quarter").withAttrs(" id=\"" + id + "\"").withNotations("<" + kind + attrs + "/>")
}
func nrArpIDs(ms []musicxml.ArpeggiationMarker) []score.StructureID {
	out := make([]score.StructureID, len(ms))
	for i, m := range ms {
		out[i] = m.Node
	}
	return out
}

// C13-13/14/20: grouping proves only explicitly marked simultaneous carriers.
func TestNoteRelationArpeggiationRawAndGrouping(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, kind, attrs                            string
		number, effective                            *uint64
		typ, direction, unbroken, effectiveDirection *string
	}{
		{"arpeggiate default", "arpeggiate", "", nil, new(uint64(1)), nil, nil, nil, new("up")},
		{"explicit up no", "arpeggiate", " direction=\"up\" unbroken=\"no\" number=\"1\"", new(uint64(1)), new(uint64(1)), nil, new("up"), new("no"), new("up")},
		{"down unbroken", "arpeggiate", " direction=\"down\" unbroken=\"yes\" number=\"2\"", new(uint64(2)), new(uint64(2)), nil, new("down"), new("yes"), new("down")},
		{"unknown direction", "arpeggiate", " direction=\"alien\" unbroken=\"maybe\"", nil, new(uint64(1)), nil, new("alien"), new("maybe"), new("alien")},
		{"zero number", "arpeggiate", " number=\"0\"", new(uint64(0)), nil, nil, nil, nil, new("up")},
		{"large number", "non-arpeggiate", " type=\"top\" number=\"17\"", new(uint64(17)), nil, new("top"), nil, nil, nil},
		{"non arpeggiate default", "non-arpeggiate", " type=\"bottom\"", nil, new(uint64(1)), new("bottom"), nil, nil, nil},
		{"non arpeggiate unknown", "non-arpeggiate", " type=\"alien\" number=\"16\"", new(uint64(16)), new(uint64(16)), new("alien"), nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(nrArpNote("n", tc.kind, tc.attrs))), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				ms, err := n.ArpeggiationMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, ms, 1)
				m := ms[0]
				assert.Equal(t, musicxml.ArpeggiationKind(tc.kind), m.Kind)
				assert.Equal(t, tc.number, m.Number)
				assert.Equal(t, tc.effective, m.EffectiveNumber)
				assert.Equal(t, tc.typ, m.Type)
				assert.Equal(t, tc.direction, m.Direction)
				assert.Equal(t, tc.unbroken, m.Unbroken)
				assert.Equal(t, tc.effectiveDirection, m.EffectiveDirection)
				assert.Equal(t, notationID(t, n, "n"), m.Note)
				ss := notationSources(t, n, tc.kind)
				require.Len(t, ss, 1)
				assert.Equal(t, ss[0].Node, m.Node)
				own, err := n.ArpeggiationMarkersForNote(m.Note)
				require.NoError(t, err)
				assert.Equal(t, ms, own)
				point, found, err := n.ArpeggiationMarker(m.Node)
				require.NoError(t, err)
				require.True(t, found)
				assert.Equal(t, m, point)
				gs := nrArps(t, n)
				require.Len(t, gs, 1)
				g := gs[0]
				assert.Equal(t, m.Node, g.Key)
				assert.Equal(t, []score.StructureID{m.Node}, g.Markers)
				assert.Equal(t, []score.StructureID{m.Note}, g.DeclaredMembers)
				assert.Equal(t, tc.effective, g.Number)
				nrStatus(t, g.Membership, score.ResolutionUnavailable, "arpeggiation-membership-unavailable", g.DeclaredMembers)
				if tc.effective == nil {
					nrStatus(t, g.Grouping, score.ResolutionUnavailable, "arpeggiation-number-unavailable", g.Markers)
					notationProblem(t, n, g.Key, "arpeggiation-number-unavailable")
				} else {
					nrStatus(t, g.Grouping, score.ResolutionResolved, "", nil)
				}
				if tc.kind == "arpeggiate" {
					assert.Equal(t, musicxml.NoteRelationStatus{}, g.Endpoints)
					assert.Zero(t, g.Top)
					assert.Zero(t, g.Bottom)
				}
			})
		})
	}
	f := onePart(materialBar(nrArpNote("a", "arpeggiate", " number=\"2\" direction=\"down\"").withStaff("1"), backup("4"), nrArpNote("b", "arpeggiate", " number=\"2\" unbroken=\"yes\"").withStaff("2").withVoice("2"),
		nrArpNote("c", "arpeggiate", " number=\"2\""), nrArpNote("d", "arpeggiate", " number=\"1\"").withChord(), nrArpNote("e", "non-arpeggiate", " type=\"top\" number=\"2\"").withChord()))
	f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{materialBar(nrArpNote("other", "arpeggiate", " number=\"2\""))}})
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		gs := nrArps(t, n)
		require.Len(t, gs, 5)
		g := gs[0]
		assert.Equal(t, nrMembers(t, n, "a", "b"), g.DeclaredMembers)
		assert.Len(t, g.Markers, 2)
		nrStatus(t, g.Grouping, score.ResolutionResolved, "", nil)
		for _, id := range []string{"a", "b"} {
			rows, err := n.Arpeggiations(rhythmScope(t, n, id))
			require.NoError(t, err)
			require.NotEmpty(t, rows)
			assert.Equal(t, g, rows[0])
			own, err := n.ArpeggiationsForNote(notationID(t, n, id))
			require.NoError(t, err)
			require.Len(t, own, 1)
			assert.Equal(t, g, own[0])
		}
		assert.Equal(t, notationID(t, n, "P2"), gs[4].Part)
	})
	for _, note := range []xnote{c4("4", "quarter"), rest("4", "quarter"), c4("", "eighth").asGrace("<grace/>")} {
		rhythmForms(t, onePart(materialBar(note.withAttrs(" id=\"single\"").withNotations("<arpeggiate/>"), c4("4", "quarter"))), func(t *testing.T, r *musicxml.Result) {
			gs := nrArps(t, r.Notation)
			require.Len(t, gs, 1)
			nrStatus(t, gs[0].Grouping, score.ResolutionResolved, "", nil)
		})
	}
}

func TestNoteRelationNonArpeggiateEndpointsAreIndependent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		types  []string
		same   bool
		res    score.StructureResolution
		reason string
	}{
		{"two distinct endpoints", []string{"bottom", "top"}, false, score.ResolutionResolved, ""},
		{"missing top", []string{"bottom"}, false, score.ResolutionMissing, "arpeggiation-end-missing"},
		{"missing bottom", []string{"top"}, false, score.ResolutionMissing, "arpeggiation-end-missing"},
		{"competing top", []string{"bottom", "top", "top"}, false, score.ResolutionAmbiguous, "arpeggiation-endpoints-ambiguous"},
		{"competing bottom", []string{"bottom", "bottom", "top"}, false, score.ResolutionAmbiguous, "arpeggiation-endpoints-ambiguous"},
		{"unknown type has priority", []string{"alien", "top", "top"}, false, score.ResolutionUnavailable, "arpeggiation-endpoints-unavailable"},
		{"one note both edges", []string{"bottom", "top"}, true, score.ResolutionUnavailable, "arpeggiation-endpoints-unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := []any{}
			if tc.same {
				items = append(items, c4("4", "quarter").withAttrs(" id=\"n0\"").withNotations("<non-arpeggiate type=\"bottom\"/><non-arpeggiate type=\"top\"/>"))
			} else {
				for i, typ := range tc.types {
					note := nrArpNote(fmt.Sprintf("n%d", i), "non-arpeggiate", " type=\""+typ+"\"")
					if i > 0 {
						note = note.withChord()
					}
					items = append(items, note)
					if i == 0 {
						items = append(items, pitched("E", 4, "4", "quarter").withChord().withAttrs(" id=\"unmarked\""))
					}
				}
			}
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				gs := nrArps(t, n)
				require.Len(t, gs, 1)
				g := gs[0]
				nrStatus(t, g.Grouping, score.ResolutionResolved, "", nil)
				nrStatus(t, g.Membership, score.ResolutionUnavailable, "arpeggiation-membership-unavailable", g.DeclaredMembers)
				var related []score.StructureID
				if tc.reason != "" {
					related = g.Markers
				}
				nrStatus(t, g.Endpoints, tc.res, tc.reason, related)
				ms, err := n.ArpeggiationMarkers(score.StructureScope{})
				require.NoError(t, err)
				assert.Equal(t, nrArpIDs(ms), g.Markers)
				if tc.res == score.ResolutionResolved {
					assert.Equal(t, ms[0].Node, g.Bottom)
					assert.Equal(t, ms[1].Node, g.Top)
				} else {
					assert.Zero(t, g.Top)
					assert.Zero(t, g.Bottom)
					notationProblem(t, n, g.Key, tc.reason)
				}
				if tc.same {
					assert.Equal(t, nrMembers(t, n, "n0"), g.DeclaredMembers)
				} else {
					assert.NotContains(t, g.DeclaredMembers, notationID(t, n, "unmarked"))
				}
				got, found, err := n.Arpeggiation(g.Key)
				require.NoError(t, err)
				require.True(t, found)
				assert.Equal(t, g, got)
			})
		})
	}
}

func TestNoteRelationUnknownArpeggiationPositionIsNotGroupedByXML(t *testing.T) {
	t.Parallel()
	f := nrUnknownOnsetFixture("slur", "start")
	// Replace only the test fixture text: local onsets remain valid and absolute u does not.
	for i := range f.parts[0].measures[1].content {
		if i == 2 {
			f.parts[0].measures[1].content[i] = unpitchedNote("1", "").withAttrs(" id=\"u\"").withNotations("<arpeggiate/>").String()
		}
		if i == 5 {
			f.parts[0].measures[1].content[i] = unpitchedNote("100000000000000030000000000000000000000000000000000000000000000000", "").withAttrs(" id=\"z\"").withNotations("<arpeggiate/>").String()
		}
	}
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		gs := nrArps(t, r.Notation)
		require.Len(t, gs, 2)
		g := gs[0]
		nrStatus(t, g.Grouping, score.ResolutionUnavailable, "arpeggiation-position-unavailable", g.Markers)
		assert.Equal(t, new(uint64(1)), g.Number)
		assert.Len(t, g.Markers, 1)
		nrStatus(t, gs[1].Grouping, score.ResolutionResolved, "", nil)
	})
}

func TestNoteRelationFermatasKeepEveryCarrierAndPresence(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar("<barline location=\"left\"><fermata/><fermata type=\"inverted\">angled</fermata></barline>",
		c4("", "eighth").asGrace("<grace/>").withAttrs(" id=\"grace\"").withNotations("<fermata>square</fermata>"),
		c4("4", "quarter").withAttrs(" id=\"head\"").withNotations("<fermata/><fermata type=\"upright\">normal</fermata>"),
		c4("4", "quarter").withChord().withAttrs(" id=\"member\"").withNotations("<fermata type=\"inverted\">double-angled</fermata>"),
		rest("4", "quarter").withAttrs(" id=\"rest\"").withNotations("<fermata type=\"alien\">unknown</fermata>"),
		"<barline location=\"middle\"><fermata type=\"inverted\"/></barline>", "<barline location=\"right\"><fermata>double-square</fermata></barline>"))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		rows, err := n.Fermatas(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, rows, 9)
		ss := notationSources(t, n, "fermata")
		require.Len(t, ss, len(rows))
		bars, err := n.Barlines(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, bars, 3)
		wantOwners := []score.StructureID{bars[0].Node, bars[0].Node, notationID(t, n, "grace"), notationID(t, n, "head"), notationID(t, n, "head"), notationID(t, n, "member"), notationID(t, n, "rest"), bars[1].Node, bars[2].Node}
		shapes := []string{"", "angled", "square", "", "normal", "double-angled", "unknown", "", "double-square"}
		types := []*string{nil, new("inverted"), nil, nil, new("upright"), new("inverted"), new("alien"), new("inverted"), nil}
		for i, g := range rows {
			assert.Equal(t, ss[i].Node, g.Node)
			assert.Equal(t, wantOwners[i], g.Owner)
			assert.Equal(t, shapes[i], g.Shape)
			assert.Equal(t, types[i], g.Type)
			shape := shapes[i]
			if shape == "" {
				shape = "normal"
			}
			typ := "upright"
			if types[i] != nil {
				typ = *types[i]
			}
			assert.Equal(t, shape, g.EffectiveShape)
			assert.Equal(t, typ, g.EffectiveType)
			got, found, err := n.Fermata(g.Node)
			require.NoError(t, err)
			require.True(t, found)
			assert.Equal(t, g, got)
			o, owner := notationOccurrence(t, notationStructure(t, n), g.Node), notationOccurrence(t, notationStructure(t, n), g.Owner)
			assert.Equal(t, owner.Part, o.Part)
			assert.Equal(t, owner.Point, o.Point)
			nrInheritedBinding(t, o.Voice, owner.Voice, g.Owner)
			nrInheritedBinding(t, o.Staff, owner.Staff, g.Owner)
		}
		for _, tc := range []struct {
			id    string
			count int
		}{{"head", 2}, {"member", 1}, {"grace", 1}, {"rest", 1}} {
			own, err := n.FermatasForNote(notationID(t, n, tc.id))
			require.NoError(t, err)
			assert.Len(t, own, tc.count)
			for _, g := range own {
				assert.Equal(t, notationID(t, n, tc.id), g.Owner)
			}
		}
		scoped, err := n.Fermatas(rhythmScope(t, n, "head"))
		require.NoError(t, err)
		for _, g := range scoped {
			assert.NotContains(t, []score.StructureID{bars[0].Node, bars[1].Node, bars[2].Node}, g.Owner)
		}
	})
}

func TestNoteRelationNonArpeggiateUnknownGroupingAndReasonPriority(t *testing.T) {
	t.Parallel()
	for _, invalidNumber := range []bool{false, true} {
		t.Run(fmt.Sprint(invalidNumber), func(t *testing.T) {
			t.Parallel()
			f := nrUnknownOnsetFixture("slur", "start")
			number := ""
			reason := "arpeggiation-position-unavailable"
			effective := new(uint64(1))
			if invalidNumber {
				number = " number=\"17\""
				reason = "arpeggiation-number-unavailable"
				effective = nil
			}
			f.parts[0].measures[1].content[2] = unpitchedNote("1", "").withAttrs(" id=\"u\"").withNotations("<non-arpeggiate type=\"top\"" + number + "/>").String()
			f.parts[0].measures[1].content[5] = unpitchedNote("100000000000000030000000000000000000000000000000000000000000000000", "").withAttrs(" id=\"z\"").withNotations("<non-arpeggiate type=\"bottom\"/>").String()
			rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
				gs := nrArps(t, r.Notation)
				require.Len(t, gs, 2)
				g := gs[0]
				nrStatus(t, g.Grouping, score.ResolutionUnavailable, reason, g.Markers)
				assert.Equal(t, effective, g.Number)
				nrStatus(t, g.Endpoints, score.ResolutionUnavailable, "arpeggiation-group-unavailable", g.Markers)
				assert.Zero(t, g.Top)
				assert.Zero(t, g.Bottom)
				notationProblem(t, r.Notation, g.Key, reason)
			})
		})
	}
}
