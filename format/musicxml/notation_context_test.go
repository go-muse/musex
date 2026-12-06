package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func declarationChange(t *testing.T, n *musicxml.Notation, key string) (musicxml.StructureDeclaration, score.ContextChange) {
	t.Helper()
	declarations, e := n.Declarations()
	require.NoError(t, e)
	var selected []musicxml.StructureDeclaration
	for _, d := range declarations {
		if d.Key == key {
			selected = append(selected, d)
		}
	}
	require.NotEmpty(t, selected, "declaration %s", key)
	d := selected[len(selected)-1]
	s := notationStructure(t, n)
	data, e := s.Data()
	require.NoError(t, e)
	for _, c := range data.Context {
		if c.Node == d.Node {
			return d, c
		}
	}
	require.FailNow(t, "missing declaration context", "%s node %d", key, d.Node)
	return d, score.ContextChange{}
}

func TestNotationDeclarationPresence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, key, body string
		presence        score.StructurePresence
		interpreted     bool
		count           *uint64
	}{
		{"staves positive", "staves", attributes("<staves>2</staves>"), score.PresenceValue, true, new(uint64(2))},
		{"staves explicit zero", "staves", attributes("<staves>0</staves>"), score.PresenceValue, false, new(uint64(0))},
		{"instruments positive", "instruments", attributes("<instruments>2</instruments>"), score.PresenceValue, true, new(uint64(2))},
		{"instruments explicit zero", "instruments", attributes("<instruments>0</instruments>"), score.PresenceValue, false, new(uint64(0))},
		{"key empty", "key", attributes(`<key id="carrier" number="1" color="#000000"/>`), score.PresenceEmpty, false, nil},
		{"key fifths zero", "key", attributes("<key><fifths>0</fifths></key>"), score.PresenceValue, false, nil},
		{"key mode empty pointer", "key", attributes("<key><mode></mode></key>"), score.PresenceValue, false, nil},
		{"time senza empty pointer", "time", attributes("<time><senza-misura></senza-misura></time>"), score.PresenceValue, false, nil},
		{"time ordinary", "time", attributes(timeSig("4", "4")), score.PresenceValue, false, nil},
		{"clef ID and selector only", "clef", attributes(`<clef id="carrier" number="1" color="#000000"/>`), score.PresenceEmpty, false, nil},
		{"clef sign", "clef", attributes("<clef><sign>G</sign></clef>"), score.PresenceValue, false, nil},
		{"clef line zero pointer", "clef", attributes("<clef><line>0</line></clef>"), score.PresenceValue, false, nil},
		{"clef octave zero pointer", "clef", attributes("<clef><clef-octave-change>0</clef-octave-change></clef>"), score.PresenceValue, false, nil},
		{"clef additional no pointer", "clef", attributes(`<clef additional="no"/>`), score.PresenceValue, false, nil},
		{"transpose mandatory zero", "transpose", attributes("<transpose><chromatic>0</chromatic></transpose>"), score.PresenceValue, false, nil},
		{"staff details empty", "staff-details", attributes(`<staff-details number="1" print-object="no"><staff-size>0</staff-size><line-detail line="1"/></staff-details>`), score.PresenceEmpty, false, nil},
		{"staff lines zero pointer", "staff-details", attributes("<staff-details><staff-lines>0</staff-lines></staff-details>"), score.PresenceValue, false, nil},
		{"staff capo zero pointer", "staff-details", attributes("<staff-details><capo>0</capo></staff-details>"), score.PresenceValue, false, nil},
		{"measure style empty", "measure-style", attributes(`<measure-style number="1" id="carrier" font-family="serif"/>`), score.PresenceEmpty, false, nil},
		{"measure style slash", "measure-style", attributes(`<measure-style><slash type="start"/></measure-style>`), score.PresenceValue, false, nil},
		{"direction only address", "direction", `<direction id="carrier" directive="no" system="only-top"><offset>0</offset><voice>1</voice><staff>1</staff></direction>`, score.PresenceEmpty, false, nil},
		{"direction empty words child", "direction", direction(wordsType("")), score.PresenceValue, false, nil},
		{"direction sound child", "direction", direction("<sound/>"), score.PresenceValue, false, nil},
		{"sound ID only", "sound", `<sound id="carrier" divisions="1"/>`, score.PresenceEmpty, false, nil},
		{"sound tempo without children", "sound", `<sound tempo="120"/>`, score.PresenceValue, false, nil},
		{"sound false pointer", "sound", `<sound pizzicato="no"/>`, score.PresenceValue, false, nil},
		{"sound zero pointer", "sound", `<sound pan="0"/>`, score.PresenceValue, false, nil},
		{"sound child", "sound", `<sound><midi-device>device</midi-device></sound>`, score.PresenceValue, false, nil},
		{"directive empty", "attributes-directive", attributes(`<directive xml:lang="en" color="#000000"></directive>`), score.PresenceEmpty, false, nil},
		{"directive whitespace", "attributes-directive", attributes("<directive> </directive>"), score.PresenceValue, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := notationImport(t, onePart(bar1(tt.body, c4w())), false)
			d, c := declarationChange(t, r.Notation, tt.key)
			assert.Equal(t, tt.presence, c.Presence)
			assert.Equal(t, tt.interpreted, c.Interpreted)
			assert.Equal(t, tt.count, d.Count)
			assert.Equal(t, tt.key, c.Key)
		})
	}
	t.Run("absent carriers create no declaration", func(t *testing.T) {
		t.Parallel()
		r := notationImport(t, onePart(bar1(c4w())), false)
		ds, e := r.Notation.Declarations()
		require.NoError(t, e)
		for _, d := range ds {
			assert.Equal(t, "time", d.Key)
		}
	})
}

func TestNotationExactScopesOffsetsAndChangingStaves(t *testing.T) {
	t.Parallel()
	fixture := onePart(meas("17", attributes(divisions("2"), timeSig("4", "4"), "<staves>3</staves>"),
		c4("2", "quarter"), attributes(`<key id="all"><fifths>0</fifths></key><key number="2" id="staff"><fifths>-1</fifths></key><staff-details><staff-lines>5</staff-lines></staff-details><clef><sign>G</sign></clef>`),
		`<direction directive="no" system="only-top"><direction-type><words/></direction-type><offset sound="no">-4</offset><voice>1</voice><staff>2</staff><sound><offset>1</offset></sound></direction>`,
		attributes("<staves>1</staves>"), c4("6", "half")))
	r := notationImport(t, fixture, false)
	n := r.Notation
	s := notationStructure(t, n)
	p := notationID(t, n, "P1")
	staves, e := s.Staves(p)
	require.NoError(t, e)
	require.Len(t, staves, 3, "shrinking declaration keeps identities")
	h, e := s.History("key", score.StructureScope{Part: p})
	require.NoError(t, e)
	require.Len(t, h, 1)
	assert.Equal(t, notationID(t, n, "all"), h[0].Node)
	assert.True(t, h[0].Point.Offset.Equal(fraction.MustNew(1, 4)))
	staffHistory, e := s.History("key", score.StructureScope{Part: p, Staff: staves[1].ID})
	require.NoError(t, e)
	require.Len(t, staffHistory, 1)
	assert.Equal(t, notationID(t, n, "staff"), staffHistory[0].Node)
	other, e := s.History("key", score.StructureScope{Part: p, Staff: staves[2].ID})
	require.NoError(t, e)
	assert.Nil(t, other)
	_, clef := declarationChange(t, n, "clef")
	assert.Equal(t, staves[0].ID, clef.Scope.Staff)
	_, details := declarationChange(t, n, "staff-details")
	assert.Equal(t, staves[0].ID, details.Scope.Staff)
	dirs, e := n.Directions()
	require.NoError(t, e)
	require.Len(t, dirs, 1)
	assert.Equal(t, new(false), dirs[0].Directive)
	assert.Equal(t, new("only-top"), dirs[0].System)
	directionOccurrence := notationOccurrence(t, s, dirs[0].Node)
	require.NotNil(t, directionOccurrence.Point)
	assert.True(t, directionOccurrence.Point.Offset.Equal(fraction.MustNew(-1, 4)))
	_, sound := declarationChange(t, n, "sound")
	assert.True(t, sound.Point.Offset.Equal(fraction.MustNew(3, 8)), "sound own offset has precedence and is not direction display position")
	offsets, e := n.Offsets()
	require.NoError(t, e)
	require.Len(t, offsets, 2)
	require.NotNil(t, offsets[0].Value)
	assert.True(t, offsets[0].Value.Equal(fraction.MustNew(-1, 2)))
	assert.Equal(t, new(false), offsets[0].Sound)
	history, e := s.History("staves", score.StructureScope{Part: p})
	require.NoError(t, e)
	require.Len(t, history, 2)
	assert.True(t, history[0].Interpreted)
	assert.True(t, history[1].Interpreted)
}

func TestNotationStaffGroupRanges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, attrs string
		resolution  score.StructureResolution
		want        []uint64
	}{
		{"all absent", "", score.ResolutionResolved, []uint64{1, 2, 3}}, {"explicit", ` top-staff="1" bottom-staff="2"`, score.ResolutionResolved, []uint64{1, 2}},
		{"one boundary", ` top-staff="2"`, score.ResolutionUnavailable, nil}, {"reversed", ` top-staff="3" bottom-staff="1"`, score.ResolutionUnavailable, nil}, {"zero", ` top-staff="0" bottom-staff="2"`, score.ResolutionUnavailable, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(attributes(`<staves>3</staves><part-symbol`+tt.attrs+`>brace</part-symbol>`), c4w()))
			r := notationImport(t, fixture, false)
			n := r.Notation
			s := notationStructure(t, n)
			groups, e := n.StaffGroups()
			require.NoError(t, e)
			require.Len(t, groups, 1)
			relation := notationRelation(t, s, groups[0].Node, score.RelationMembership)
			assert.Equal(t, tt.resolution, relation.Resolution)
			var numbers []uint64
			for _, id := range relation.Targets {
				node, found, e := s.Node(id)
				require.NoError(t, e)
				require.True(t, found)
				numbers = append(numbers, node.StaffNumber)
			}
			assert.Equal(t, tt.want, numbers)
			if tt.attrs == "" {
				assert.Nil(t, groups[0].TopStaff)
				assert.Nil(t, groups[0].BottomStaff)
			}
			if tt.resolution == score.ResolutionUnavailable {
				notationProblem(t, n, groups[0].Node, "reference-unavailable")
			}
		})
	}
}

func TestNotationLabelsAndPrintingContext(t *testing.T) {
	t.Parallel()
	fixture := onePart(bar1(`<print id="printing" new-system="no" new-page="yes" blank-page="0" page-number=""><part-name-display print-object="no"><display-text xml:lang="fr" xml:space="preserve" dir="rtl"> Nom </display-text><accidental-text smufl="accidentalSharp">sharp</accidental-text><display-text></display-text></part-name-display><part-abbreviation-display><display-text>X</display-text></part-abbreviation-display></print>`, c4w()))
	fixture.scoreParts = []string{scorePart("P1", "Same", `<part-name-display><display-text>Same</display-text></part-name-display><part-abbreviation></part-abbreviation><part-abbreviation-display><display-text>S.</display-text></part-abbreviation-display><score-instrument id="I1"><instrument-name>Same</instrument-name><instrument-abbreviation>S.</instrument-abbreviation></score-instrument><score-instrument id="I2"><instrument-name>Same</instrument-name></score-instrument><player id="player"><player-name>Same</player-name></player><group>sound</group>`)}
	r := notationImport(t, fixture, false)
	n := r.Notation
	s := notationStructure(t, n)
	part := notationID(t, n, "P1")
	labels, e := n.Labels(part)
	require.NoError(t, e)
	require.Len(t, labels, 6)
	roles := map[musicxml.StructureLabelRole][]musicxml.StructureLabel{}
	for _, l := range labels {
		roles[l.Role] = append(roles[l.Role], l)
	}
	require.Len(t, roles[musicxml.LabelPartName], 1)
	require.Len(t, roles[musicxml.LabelPartAbbreviation], 1)
	require.Len(t, roles[musicxml.LabelPartNameDisplay], 2)
	var printed musicxml.StructureLabel
	for _, l := range roles[musicxml.LabelPartNameDisplay] {
		if l.PrintContext != 0 {
			printed = l
		}
	}
	require.NotZero(t, printed.PrintContext)
	require.Len(t, printed.Tokens, 3)
	assert.Equal(t, new(false), printed.PrintObject)
	assert.Equal(t, musicxml.LabelText, printed.Tokens[0].Kind)
	assert.Equal(t, " Nom ", printed.Tokens[0].Text)
	assert.Equal(t, new("fr"), printed.Tokens[0].Lang)
	assert.Equal(t, new("preserve"), printed.Tokens[0].Space)
	assert.Equal(t, new("rtl"), printed.Tokens[0].Direction)
	assert.Equal(t, musicxml.LabelAccidental, printed.Tokens[1].Kind)
	assert.Equal(t, new("accidentalSharp"), printed.Tokens[1].SMuFL)
	assert.Empty(t, printed.Tokens[2].Text)
	prints, e := n.Prints()
	require.NoError(t, e)
	require.Len(t, prints, 1)
	assert.Equal(t, notationID(t, n, "printing"), prints[0].Node)
	assert.Equal(t, new(false), prints[0].NewSystem)
	assert.Equal(t, new(true), prints[0].NewPage)
	assert.Equal(t, new(uint64(0)), prints[0].BlankPage)
	assert.Equal(t, new(""), prints[0].PageNumber)
	instruments, e := s.Children(part, score.StructureInstrument)
	require.NoError(t, e)
	require.Len(t, instruments, 2)
	assert.NotEqual(t, instruments[0].ID, instruments[1].ID)
	names, e := n.Labels(instruments[0].ID)
	require.NoError(t, e)
	require.Len(t, names, 2)
	assert.Equal(t, musicxml.LabelInstrumentName, names[0].Role)
	players, e := s.Children(part, score.StructurePlayer)
	require.NoError(t, e)
	require.Len(t, players, 1)
	playerLabels, e := n.Labels(players[0].ID)
	require.NoError(t, e)
	require.Len(t, playerLabels, 1)
	assert.Equal(t, musicxml.LabelPlayerName, playerLabels[0].Role)
	groupNames, e := n.PartGroupNames()
	require.NoError(t, e)
	require.Len(t, groupNames, 1)
	assert.Equal(t, "sound", groupNames[0].Text)
	assert.Equal(t, "Same", r.Parts[0].File.Name)
	for _, c := range []string{"part-name", "instrument"} {
		history, e := s.History(c, score.StructureScope{Part: part})
		require.NoError(t, e)
		assert.Nil(t, history, "Print does not invent temporal %s changes", c)
	}
}

func TestNotationEverySoundAttributeCountsAsContent(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, value string }{
		{"tempo", "120"}, {"dynamics", "0"}, {"dacapo", "no"}, {"segno", ""}, {"dalsegno", ""}, {"coda", ""}, {"tocoda", ""}, {"forward-repeat", "no"}, {"fine", ""}, {"time-only", ""}, {"pizzicato", "no"}, {"pan", "0"}, {"elevation", "0"}, {"damper-pedal", "0"}, {"soft-pedal", "no"}, {"sostenuto-pedal", "no"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := notationImport(t, onePart(bar1(`<sound `+tt.name+`="`+tt.value+`"/>`, c4w())), false)
			_, c := declarationChange(t, r.Notation, "sound")
			assert.Equal(t, score.PresenceValue, c.Presence)
			assert.False(t, c.Interpreted)
		})
	}
}

func TestNotationDirectionOffsetPropagationToSound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, attribute string
		soundNumerator  int
	}{
		{"sound yes", ` sound="yes"`, 2},
		{"sound no", ` sound="no"`, 1},
		{"sound absent", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fixture := onePart(meas("17", attributes(divisions("2"), timeSig("4", "4"), "<staves>2</staves>"),
				c4("2", "quarter"), `<direction><direction-type><words/></direction-type><offset`+tt.attribute+`>2</offset><voice>1</voice><staff>2</staff><sound/></direction>`, c4("6", "half")))
			n := notationImport(t, fixture, false).Notation
			s := notationStructure(t, n)
			part := notationID(t, n, "P1")
			staves, e := s.Staves(part)
			require.NoError(t, e)
			require.Len(t, staves, 2)
			voices, e := s.Voices(part)
			require.NoError(t, e)
			require.Len(t, voices, 1)
			expectedScope := score.StructureScope{Part: part, Voice: voices[0].ID, Staff: staves[1].ID}
			_, directionChange := declarationChange(t, n, "direction")
			_, soundChange := declarationChange(t, n, "sound")
			assert.Equal(t, expectedScope, directionChange.Scope)
			assert.Equal(t, expectedScope, soundChange.Scope)
			assert.True(t, directionChange.Point.Offset.Equal(fraction.MustNew(1, 2)), "direction keeps its own displayed position")
			assert.True(t, soundChange.Point.Offset.Equal(fraction.MustNew(tt.soundNumerator, 4)), "only sound=yes propagates the direction offset")
			assert.Equal(t, directionChange.Point.Measure, soundChange.Point.Measure)
			for _, change := range []score.ContextChange{directionChange, soundChange} {
				occurrence := notationOccurrence(t, s, change.Node)
				require.NotNil(t, occurrence.Point)
				assert.Equal(t, expectedScope.Part, occurrence.Part)
				assert.Equal(t, expectedScope.Voice, occurrence.Voice.Target)
				assert.Equal(t, expectedScope.Staff, occurrence.Staff.Target)
				assert.Equal(t, change.Point.Measure, occurrence.Point.Measure)
				assert.True(t, change.Point.Offset.Equal(occurrence.Point.Offset))
				history, e := s.History(change.Key, expectedScope)
				require.NoError(t, e)
				require.Len(t, history, 1)
				assert.Equal(t, change.Node, history[0].Node)
			}
		})
	}
}
