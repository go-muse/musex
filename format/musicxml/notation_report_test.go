package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotationReportPreservedStructureIsNotLost(t *testing.T) {
	t.Parallel()
	fixtures := []struct {
		name     string
		document xdoc
		elements []string
	}{
		{"note staff", onePart(bar1(attributes("<staves>2</staves>"), c4("2", "half").withStaff("1"), c4("2", "half").withStaff("2"))), []string{"note/staff", "attributes/staves"}},
		{"instrument count", onePart(bar1(attributes("<instruments>2</instruments>"), c4w())), []string{"attributes/instruments"}},
		{"grouping", onePart(bar1(`<grouping type="start" number="a" member-of="form"><feature type="shape">A</feature></grouping>`, c4w(), `<grouping type="stop" number="a" member-of="form"><feature type="end">B</feature></grouping>`)), []string{"measure/grouping", "grouping/feature"}},
		{"link and bookmark", onePart(bar1(`<bookmark id="mark" name="start"/>`, c4("2", "half"), notationLink("#mark", ` name="back"`), c4("2", "half"))), []string{"measure/link", "measure/bookmark"}},
		{"instrument identity and labels", func() xdoc {
			d := onePart(bar1(c4w()))
			d.scoreParts = []string{scorePart("P1", "Part", `<score-instrument id="I"><instrument-name>Instrument</instrument-name><instrument-abbreviation>Inst.</instrument-abbreviation></score-instrument>`)}
			return d
		}(), []string{"score-part/score-instrument"}},
		{"part group identity and labels", func() xdoc {
			d := onePart(bar1(c4w()))
			d.partList = `<part-group type="start" number="2"><group-name>Strings</group-name><group-abbreviation>Str.</group-abbreviation></part-group>` + scorePart("P1", "Part") + `<part-group type="stop" number="2"/>`
			return d
		}(), []string{"part-list/part-group", "part-group/group-name", "part-group/group-abbreviation"}},
	}
	for _, tt := range fixtures {
		for _, tw := range []bool{false, true} {
			t.Run(tt.name+"/"+fmt.Sprint(tw), func(t *testing.T) {
				t.Parallel()
				r := notationImport(t, tt.document, tw)
				for _, path := range tt.elements {
					assert.Empty(t, r.Report.ByElement(element(path)), "preserved structure is available in Notation: %s", path)
				}
				assertEntries(t, nil, r.Report)
			})
		}
	}
}

func TestNotationReportPartWithoutTrackRetainsStructure(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r := notationImport(t, kp33(), tw)
			require.Len(t, r.Parts, 1)
			s := notationStructure(t, r.Notation)
			parts, e := s.Parts()
			require.NoError(t, e)
			require.Len(t, parts, 2)
			assert.Equal(t, notationID(t, r.Notation, "P2"), parts[1].ID)
			projections, e := r.Notation.PartProjections()
			require.NoError(t, e)
			require.Len(t, projections, 1)
			assert.Equal(t, parts[0].ID, projections[0].Node)
			assert.Empty(t, r.Report.ByReason(musicxml.ReasonNoMeasures))
			assert.Empty(t, r.Report.ByElement(element("part-list/score-part")))
			assertEntries(t, nil, r.Report)
		})
	}
}

func TestNotationReportInstrumentRetainsOnlyUnimportedPayload(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, xml string
		children  []string
	}{
		{"instrument sound", "<instrument-sound>strings.violin</instrument-sound>", []string{"instrument-sound"}},
		{"solo", "<solo/>", []string{"solo"}},
		{"ensemble", "<ensemble>2</ensemble>", []string{"ensemble"}},
		{"virtual instrument", "<virtual-instrument><virtual-library>library</virtual-library><virtual-name>violin</virtual-name></virtual-instrument>", []string{"virtual-instrument"}},
		{"several remaining fields", "<instrument-sound>strings.violin</instrument-sound><solo/><virtual-instrument><virtual-name>violin</virtual-name></virtual-instrument>", []string{"instrument-sound", "solo", "virtual-instrument"}},
	}
	for _, tt := range tests {
		for _, tw := range []bool{false, true} {
			t.Run(tt.name+"/"+fmt.Sprint(tw), func(t *testing.T) {
				t.Parallel()
				fixture := onePart(bar1(c4w()))
				fixture.scoreParts = []string{scorePart("P1", "Part", `<score-instrument id="I"><instrument-name>Instrument</instrument-name><instrument-abbreviation>Inst.</instrument-abbreviation>`+tt.xml+`</score-instrument>`)}
				r := notationImport(t, fixture, tw)
				owner := notationID(t, r.Notation, "I")
				labels, e := r.Notation.Labels(owner)
				require.NoError(t, e)
				require.Len(t, labels, 2)
				assert.Equal(t, musicxml.LabelInstrumentName, labels[0].Role)
				require.NotEmpty(t, labels[0].Tokens)
				assert.Equal(t, "Instrument", labels[0].Tokens[0].Text)
				var components []musicxml.Component
				for _, name := range tt.children {
					components = append(components, child(name))
				}
				assertEntries(t, []musicxml.Entry{loss("score-part/score-instrument", partPlace("P1", 1), 0, components...)}, r.Report)
				for _, entry := range r.Report.Entries() {
					assert.NotEmpty(t, entry.Components, "retained instrument must not be reported as a whole-element loss")
					assert.NotContains(t, entry.Components, attr("id"))
					assert.NotContains(t, entry.Components, child("instrument-name"))
					assert.NotContains(t, entry.Components, child("instrument-abbreviation"))
				}
				s := notationStructure(t, r.Notation)
				node, found, e := s.Node(owner)
				require.NoError(t, e)
				require.True(t, found)
				assert.Equal(t, score.StructureInstrument, node.Kind)
			})
		}
	}
}
