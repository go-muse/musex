package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotationForwardAndHarmonyWithoutID(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		staves        uint64
		harmonyStaff  string
		forwardStaff  uint64
		harmonyOrigin score.StructureOrigin
		wantStaff     uint64
	}{
		{"multiple staves without harmony selector", 2, "", 2, score.OriginUnavailable, 0},
		{"single staff default", 1, "", 1, score.OriginDefault, 1},
		{"explicit harmony selector", 2, "<staff>2</staff>", 2, score.OriginExplicit, 2},
	}
	for _, tc := range cases {
		for _, tw := range []bool{false, true} {
			t.Run(tc.name+"/"+fmt.Sprint(tw), func(t *testing.T) {
				t.Parallel()
				fixture := onePart(bar1(attributes(fmt.Sprintf("<staves>%d</staves>", tc.staves)),
					fmt.Sprintf(`<forward><duration>1</duration><voice>v</voice><staff>%d</staff></forward>`, tc.forwardStaff),
					`<harmony><root><root-step>C</root-step></root><kind>major</kind><frame id="frame"><frame-strings>6</frame-strings><frame-frets>4</frame-frets></frame>`+tc.harmonyStaff+`</harmony>`,
					rest("3", "").withVoice("v")))
				n := notationImport(t, fixture, tw).Notation
				s := notationStructure(t, n)
				part := notationID(t, n, "P1")
				forwards := notationSources(t, n, "forward")
				harmonies := notationSources(t, n, "harmony")
				hasForward := assert.Len(t, forwards, 1, "forward is an addressable carrier even without XML ID")
				hasHarmony := assert.Len(t, harmonies, 1, "harmony owns its scope without requiring XML ID")
				if !hasForward || !hasHarmony {
					return
				}
				assert.NotEqual(t, forwards[0].Node, harmonies[0].Node)
				assert.Nil(t, forwards[0].XMLID)
				assert.Equal(t, new("v"), forwards[0].Voice)
				assert.Equal(t, new(tc.forwardStaff), forwards[0].Staff)
				forward := notationOccurrence(t, s, forwards[0].Node)
				assert.Equal(t, part, forward.Part)
				assert.Equal(t, score.OriginExplicit, forward.Voice.Origin)
				assert.Empty(t, forward.Voice.Rule)
				voices, err := s.Voices(part)
				require.NoError(t, err)
				require.Len(t, voices, 1)
				assert.Equal(t, voices[0].ID, forward.Voice.Target)
				assert.Equal(t, score.OriginExplicit, forward.Staff.Origin)
				assert.Equal(t, tc.forwardStaff, notationBindingStaffNumber(t, s, forward.Staff.Target, part))
				assert.Nil(t, harmonies[0].XMLID)
				assert.Nil(t, harmonies[0].Voice)
				if tc.harmonyStaff == "" {
					assert.Nil(t, harmonies[0].Staff)
				} else {
					assert.Equal(t, new(tc.wantStaff), harmonies[0].Staff)
				}
				harmony := notationOccurrence(t, s, harmonies[0].Node)
				assert.Equal(t, part, harmony.Part)
				assert.Equal(t, tc.harmonyOrigin, harmony.Staff.Origin)
				frame := notationOccurrence(t, s, notationID(t, n, "frame"))
				assert.Equal(t, part, frame.Part)
				if tc.wantStaff == 0 {
					assert.Zero(t, harmony.Staff.Target)
					assert.Empty(t, harmony.Staff.Rule)
					notationProblem(t, n, harmony.Node, "staff-unavailable")
					assert.Equal(t, score.OriginUnavailable, frame.Staff.Origin)
					assert.Zero(t, frame.Staff.Target)
				} else {
					assert.Equal(t, tc.wantStaff, notationBindingStaffNumber(t, s, harmony.Staff.Target, part))
					assert.Equal(t, harmony.Staff.Target, frame.Staff.Target)
					assert.Equal(t, score.OriginDerived, frame.Staff.Origin)
					assert.Equal(t, "musicxml.scope.parent", frame.Staff.Rule)
					assert.Contains(t, frame.Staff.Evidence, harmony.Node)
					problems, err := n.Problems()
					require.NoError(t, err)
					for _, problem := range problems {
						if problem.Node == harmony.Node {
							assert.NotEqual(t, "staff-unavailable", problem.Code)
						}
					}
				}
				for _, source := range []musicxml.StructureSource{forwards[0], harmonies[0]} {
					projections, err := n.Projections(source.Node)
					require.NoError(t, err)
					assert.Empty(t, projections, "addressing these carriers does not create musical EventProjection")
				}
			})
		}
	}
}

func notationBindingStaffNumber(t *testing.T, s *score.Structure, id, part score.StructureID) uint64 {
	t.Helper()
	node, found, err := s.Node(id)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, score.StructureStaff, node.Kind)
	assert.Equal(t, part, node.Parent)
	return node.StaffNumber
}

func TestNotationLateAnchorInheritsEstablishedVoice(t *testing.T) {
	t.Parallel()
	for _, explicit := range []bool{false, true} {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("explicit=%t/timewise=%t/report=%t", explicit, tw, report), func(t *testing.T) {
					t.Parallel()
					note := c4w().withoutVoice().withAttrs(` id="note"`).withNotations(`<technical><hammer-on type="start" number="1">H</hammer-on></technical>`)
					if explicit {
						note = note.withVoice("v")
					}
					fixture := onePart(bar1(attributes("<staves>2</staves>"), `<bookmark id="mark" element="hammer-on" position="1"/>`, note))
					r := notationImport(t, fixture, tw, musicxml.WithReport(report))
					n := r.Notation
					s := notationStructure(t, n)
					parent := notationOccurrence(t, s, notationID(t, n, "note"))
					if explicit {
						assert.Equal(t, score.OriginExplicit, parent.Voice.Origin)
					} else {
						assert.Equal(t, score.OriginDerived, parent.Voice.Origin)
						assert.Equal(t, "musicxml.voice.p17", parent.Voice.Rule)
						assert.Contains(t, parent.Voice.Evidence, parent.Node)
						_, found, err := n.Source(parent.Voice.Target)
						require.NoError(t, err)
						assert.False(t, found, "no invented Source for the derived synthetic voice")
					}
					require.NotZero(t, parent.Voice.Target)
					anchor := notationRelation(t, s, notationID(t, n, "mark"), score.RelationAnchor)
					assert.Equal(t, score.ResolutionResolved, anchor.Resolution)
					require.Len(t, anchor.Targets, 1)
					child := notationOccurrence(t, s, anchor.Targets[0])
					assert.Equal(t, parent.Part, child.Part)
					assert.Equal(t, parent.Voice.Target, child.Voice.Target)
					assert.Equal(t, score.OriginDerived, child.Voice.Origin)
					assert.Equal(t, "musicxml.scope.parent", child.Voice.Rule)
					assert.Contains(t, child.Voice.Evidence, parent.Node)
					assert.Equal(t, parent.Staff.Target, child.Staff.Target)
					assert.Equal(t, score.OriginDerived, child.Staff.Origin)
					assert.Equal(t, "musicxml.scope.parent", child.Staff.Rule)
					assert.Contains(t, child.Staff.Evidence, parent.Node)
					source, found, err := n.Source(child.Node)
					require.NoError(t, err)
					require.True(t, found)
					require.NotEmpty(t, source.Path)
					assert.Equal(t, musicxml.SourceStep{Element: "hammer-on", Ordinal: 1}, source.Path[len(source.Path)-1])
					assert.Nil(t, source.Voice)
					assert.Nil(t, source.Staff)
					if !report {
						require.NotNil(t, r.Report)
						assertEntries(t, nil, r.Report)
					}
				})
			}
		}
	}
}

func TestNotationAmbiguityRelatedUsesSourceOrder(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprint(reverse), func(t *testing.T) {
			t.Parallel()
			first, second := "P1", "P2"
			if reverse {
				first, second = second, first
			}
			part := func(id string) xpart {
				items := []any{measureRest("4").withAttrs(` id="dup"`)}
				if id == "P1" {
					items = append(items, notationLink("#dup", ""))
				}
				return xpart{id: id, measures: []xmeasure{bar1(items...)}}
			}
			fixture := xdoc{scoreParts: []string{scorePart("P1", "Part"), scorePart("P2", "Part")}, parts: []xpart{part(first), part(second)}}
			n := notationImport(t, fixture, true).Notation
			s := notationStructure(t, n)
			candidates, err := n.FindXMLID("dup")
			require.NoError(t, err)
			require.Len(t, candidates, 2)
			assert.Equal(t, notationID(t, n, first), notationOccurrence(t, s, candidates[0]).Part)
			assert.Equal(t, notationID(t, n, second), notationOccurrence(t, s, candidates[1]).Part)
			links := notationSources(t, n, "link")
			require.Len(t, links, 1)
			relation := notationRelation(t, s, links[0].Node, score.RelationReference)
			assert.Equal(t, score.ResolutionAmbiguous, relation.Resolution)
			data, err := s.Data()
			require.NoError(t, err)
			var nodeOrder []score.StructureID
			for _, node := range data.Nodes {
				if node.ID == candidates[0] || node.ID == candidates[1] {
					nodeOrder = append(nodeOrder, node.ID)
				}
			}
			require.Len(t, nodeOrder, 2)
			assert.Equal(t, nodeOrder, relation.Targets, "Relation targets follow public Nodes order")
			problems, err := n.Problems()
			require.NoError(t, err)
			var related [][]score.StructureID
			for _, problem := range problems {
				if problem.Node == links[0].Node && problem.Code == "reference-ambiguous" {
					related = append(related, problem.Related)
				}
			}
			require.Len(t, related, 1)
			assert.Equal(t, candidates, related[0], "Problem candidates follow FindXMLID source order")
		})
	}
}
