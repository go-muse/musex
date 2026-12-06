package musicxml_test

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/track"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func notationImport(t *testing.T, fixture xdoc, timewise bool, opts ...musicxml.Option) *musicxml.Result {
	t.Helper()
	text := fixture.partwise()
	if timewise {
		text = fixture.timewise()
	}
	result, err := musicxml.Import(decodeText(t, text), opts...)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Notation)
	require.True(t, result.Notation.IsSet())
	return result
}
func notationStructure(t *testing.T, n *musicxml.Notation) *score.Structure {
	t.Helper()
	s, err := n.Structure()
	require.NoError(t, err)
	require.NotNil(t, s)
	require.True(t, s.IsSet())
	return s
}
func notationID(t *testing.T, n *musicxml.Notation, id string) score.StructureID {
	t.Helper()
	ids, err := n.FindXMLID(id)
	require.NoError(t, err)
	require.Len(t, ids, 1, "source ID %q", id)
	return ids[0]
}
func notationSources(t *testing.T, n *musicxml.Notation, element string) []musicxml.StructureSource {
	t.Helper()
	sources, err := n.Sources()
	require.NoError(t, err)
	var out []musicxml.StructureSource
	for _, s := range sources {
		require.NotEmpty(t, s.Path)
		if s.Path[len(s.Path)-1].Element == element {
			out = append(out, s)
		}
	}
	return out
}
func notationOccurrence(t *testing.T, s *score.Structure, id score.StructureID) score.StructureOccurrence {
	t.Helper()
	rows, err := s.Occurrences(score.StructureScope{})
	require.NoError(t, err)
	for _, o := range rows {
		if o.Node == id {
			return o
		}
	}
	require.FailNow(t, "missing occurrence", "node %d", id)
	return score.StructureOccurrence{}
}
func notationRelation(t *testing.T, s *score.Structure, id score.StructureID, kind score.StructureRelationKind) score.StructureRelation {
	t.Helper()
	rows, err := s.Relations(id)
	require.NoError(t, err)
	var found []score.StructureRelation
	for _, r := range rows {
		if r.From == id && r.Kind == kind {
			found = append(found, r)
		}
	}
	require.Len(t, found, 1, "relation kind %v from node %v", kind, id)
	return found[0]
}
func notationProblem(t *testing.T, n *musicxml.Notation, id score.StructureID, code string) {
	t.Helper()
	rows, err := n.Problems()
	require.NoError(t, err)
	for _, p := range rows {
		if p.Node == id && p.Code == code {
			return
		}
	}
	assert.Fail(t, "missing structural problem", "%s on %d: %+v", code, id, rows)
}

func TestNotationCrossStaffChordAndExactOrigins(t *testing.T) {
	t.Parallel()
	fixture := onePart(meas("A", attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>"),
		c4("1", "quarter").withAttrs(` id="low"`).withStaff("1"), c4("1", "quarter").withAttrs(` id="high"`).withStaff("2").withChord(),
		forward("1", "only-forward"), direction(wordsType(""), "<voice>only-direction</voice><staff>2</staff>"),
		pitched("D", 4, "1", "quarter").withAttrs(` id="last"`).withStaff("2")))
	for _, timewise := range []bool{false, true} {
		t.Run(fmt.Sprint(timewise), func(t *testing.T) {
			t.Parallel()
			r := notationImport(t, fixture, timewise)
			n := r.Notation
			s := notationStructure(t, n)
			part := notationID(t, n, "P1")
			voices, e := s.Voices(part)
			require.NoError(t, e)
			assert.Len(t, voices, 3, "forward and direction keep source-only voices")
			staves, e := s.Staves(part)
			require.NoError(t, e)
			require.Len(t, staves, 2)
			low, high := notationID(t, n, "low"), notationID(t, n, "high")
			a, b := notationOccurrence(t, s, low), notationOccurrence(t, s, high)
			assert.Equal(t, a.Voice.Target, b.Voice.Target)
			assert.Equal(t, score.OriginExplicit, a.Voice.Origin)
			assert.NotEqual(t, a.Staff.Target, b.Staff.Target)
			source, found, e := n.Source(high)
			require.NoError(t, e)
			require.True(t, found)
			assert.Equal(t, new(uint64(2)), source.Staff)
			assert.Equal(t, new("1"), source.Voice)
			chord := notationRelation(t, s, low, score.RelationChord)
			assert.Equal(t, []score.StructureID{high}, chord.Targets)
			lp, e := n.Projections(low)
			require.NoError(t, e)
			require.Len(t, lp, 1)
			hp, e := n.Projections(high)
			require.NoError(t, e)
			require.Len(t, hp, 1)
			assert.Equal(t, lp[0].Place, hp[0].Place)
			assert.NotEqual(t, lp[0].NoteIndex, hp[0].NoteIndex)
			all, e := n.Origins(lp[0].PartIndex, lp[0].Place, -1)
			require.NoError(t, e)
			assert.Equal(t, []score.StructureID{low, high}, all)
			for _, p := range []musicxml.EventProjection{lp[0], hp[0]} {
				ids, e := n.Origins(p.PartIndex, p.Place, p.NoteIndex)
				require.NoError(t, e)
				assert.Equal(t, []score.StructureID{p.Node}, ids)
			}
			projections, e := n.VoiceProjections()
			require.NoError(t, e)
			assert.Len(t, projections, 1)
			last, e := n.Projections(notationID(t, n, "last"))
			require.NoError(t, e)
			require.Len(t, last, 1)
			entries := r.Parts[0].Track.MustEntries(projections[0].Voice, 1)
			require.Len(t, entries, 3)
			gap, e := n.Origins(0, entries[1].Place, -1)
			require.NoError(t, e)
			assert.Nil(t, gap, "generated gap rest has no fabricated note")
		})
	}
}

func TestNotationEmptyPartsVoicesAndMeasureIdentity(t *testing.T) {
	t.Parallel()
	fixture := xdoc{scoreParts: []string{scorePart("P1", "Same"), scorePart("P2", "Same"), scorePart("P3", "Same")}, parts: []xpart{
		{id: "P1", measures: []xmeasure{meas("9", attributes(divisions("1"), timeSig("4", "4"), "<staves>3</staves>"), direction(wordsType(""), "<voice></voice>"), c4("4", "whole")), meas("9", measureRest("4")), meas("-2", measureRest("4"))}},
		{id: "P2", measures: []xmeasure{bar1(), meas("9"), meas("-2")}},
	}}
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r := notationImport(t, fixture, tw)
			n := r.Notation
			s := notationStructure(t, n)
			parts, e := s.Parts()
			require.NoError(t, e)
			require.Len(t, parts, 3)
			for i, id := range []string{"P1", "P2", "P3"} {
				assert.Equal(t, notationID(t, n, id), parts[i].ID)
			}
			require.Len(t, r.Parts, 2)
			projections, e := n.PartProjections()
			require.NoError(t, e)
			require.Len(t, projections, 2)
			assert.Equal(t, parts[0].ID, projections[0].Node)
			assert.Equal(t, 0, projections[0].PartIndex)
			staves, e := s.Staves(parts[0].ID)
			require.NoError(t, e)
			require.Len(t, staves, 3)
			voices, e := s.Voices(parts[1].ID)
			require.NoError(t, e)
			assert.Nil(t, voices, "empty Track voice does not invent an authored voice")
			empty, e := s.Children(parts[2].ID, score.StructureMeasure)
			require.NoError(t, e)
			assert.Nil(t, empty)
			measures, e := n.Measures(parts[0].ID)
			require.NoError(t, e)
			require.Len(t, measures, 3)
			assert.Equal(t, "9", measures[0].Number)
			assert.Equal(t, "9", measures[1].Number)
			assert.Equal(t, "-2", measures[2].Number)
			assert.NotEqual(t, measures[0].Node, measures[1].Node)
			sourceVoices, e := s.Voices(parts[0].ID)
			require.NoError(t, e)
			require.Len(t, sourceVoices, 2)
			assert.True(t, sourceVoices[0].ID != sourceVoices[1].ID)
		})
	}
}

func TestNotationTimewiseInferredMeasure(t *testing.T) {
	t.Parallel()
	fixture := twoParts([]xmeasure{bar1(c4w()), meas("7", c4w())}, []xmeasure{bar1(c4w()), meas("7").absent()})
	r := notationImport(t, fixture, true)
	n := r.Notation
	s := notationStructure(t, n)
	p := notationID(t, n, "P2")
	measures, e := n.Measures(p)
	require.NoError(t, e)
	require.Len(t, measures, 2)
	assert.False(t, measures[0].Inferred)
	assert.True(t, measures[1].Inferred)
	source, found, e := n.Source(measures[1].Node)
	require.NoError(t, e)
	assert.False(t, found)
	assert.Equal(t, musicxml.StructureSource{}, source)
	data, e := s.Data()
	require.NoError(t, e)
	var general []score.StructureID
	for _, src := range notationSources(t, n, "measure") {
		node, _, e := s.Node(src.Node)
		require.NoError(t, e)
		if node.Parent == 0 {
			general = append(general, node.ID)
		}
	}
	require.Len(t, general, 2)
	relation := notationRelation(t, s, general[1], score.RelationReference)
	assert.Equal(t, score.ResolutionResolved, relation.Resolution)
	assert.Contains(t, relation.Targets, measures[1].Node)
	assert.NotEmpty(t, data.Nodes)
}

func TestNotationMissingAndDerivedMembership(t *testing.T) {
	t.Parallel()
	fixture := onePart(bar1(c4("1", "quarter").withoutVoice().withAttrs(` id="single"`), attributes("<staves>2</staves>"),
		c4("1", "quarter").withoutVoice().withAttrs(` id="assumed"`), c4("1", "quarter").withAttrs(` id="zero"`).withStaff("0"),
		direction(wordsType("")), c4("1", "quarter").withAttrs(` id="outside"`).withStaff("3")))
	r := notationImport(t, fixture, false, musicxml.WithReport(false))
	n := r.Notation
	s := notationStructure(t, n)
	single := notationOccurrence(t, s, notationID(t, n, "single"))
	assert.Equal(t, score.OriginDerived, single.Voice.Origin)
	assert.Equal(t, "musicxml.voice.p17", single.Voice.Rule)
	assert.Contains(t, single.Voice.Evidence, single.Node)
	assert.Equal(t, score.OriginDefault, single.Staff.Origin)
	assert.Equal(t, "musicxml.staff.single", single.Staff.Rule)
	assumed := notationOccurrence(t, s, notationID(t, n, "assumed"))
	assert.Equal(t, score.OriginDerived, assumed.Staff.Origin)
	assert.Equal(t, "musicxml.note-staff.r24i", assumed.Staff.Rule)
	assert.Contains(t, assumed.Staff.Evidence, assumed.Node)
	zero := notationID(t, n, "zero")
	z := notationOccurrence(t, s, zero)
	assert.Equal(t, score.OriginUnavailable, z.Staff.Origin)
	assert.Zero(t, z.Staff.Target)
	src, _, e := n.Source(zero)
	require.NoError(t, e)
	assert.Equal(t, new(uint64(0)), src.Staff)
	notationProblem(t, n, zero, "staff-unavailable")
	outside := notationID(t, n, "outside")
	notationProblem(t, n, outside, "staff-outside-declaration")
	directions := notationSources(t, n, "direction")
	require.Len(t, directions, 1)
	o := notationOccurrence(t, s, directions[0].Node)
	assert.Equal(t, score.OriginUnavailable, o.Staff.Origin)
	notationProblem(t, n, o.Node, "staff-unavailable")
}

func TestNotationTempoIndependenceAndImportEntrypoints(t *testing.T) {
	t.Parallel()
	fixture := onePart(bar1(c4w().withAttrs(` id="note"`)))
	doc := decodeText(t, fixture.partwise())
	direct, e := musicxml.Import(doc)
	require.NoError(t, e)
	require.NotNil(t, direct.Notation)
	assert.Nil(t, direct.Score)
	assert.False(t, direct.TempoMap.IsSet())
	_, clockError := direct.Parts[0].Track.SoundSeconds(3, rounding.HalfEven)
	assert.ErrorIs(t, clockError, track.ErrNoClock)
	timed, e := musicxml.Import(doc, musicxml.WithInitialTempo(quarterTempo(120)))
	require.NoError(t, e)
	require.NotNil(t, timed.Score)
	assert.True(t, direct.Notation.Equal(timed.Notation), "external initial tempo does not invent source structure")
	calls := []struct {
		name string
		call func() (*musicxml.Result, error)
	}{
		{"XML", func() (*musicxml.Result, error) { return musicxml.ImportXML(strings.NewReader(fixture.partwise())) }},
		{"MXL", func() (*musicxml.Result, error) { return musicxml.ImportMXL(bytes.NewReader(mxlBytes(t, doc))) }},
		{"file", func() (*musicxml.Result, error) {
			return musicxml.ImportFile(writeFile(t, "notation.musicxml", []byte(fixture.partwise())))
		}},
	}
	for _, tt := range calls {
		t.Run(tt.name, func(t *testing.T) {
			r, e := tt.call()
			require.NoError(t, e)
			require.NotNil(t, r.Notation)
			assert.True(t, r.Notation.Equal(direct.Notation))
		})
	}
}

func TestNotationUnsetAndQueryErrors(t *testing.T) {
	t.Parallel()
	var absent *musicxml.Notation
	zero := &musicxml.Notation{}
	assert.False(t, absent.IsSet())
	assert.True(t, absent.Equal(zero))
	assert.True(t, zero.Equal(absent))
	for _, n := range []*musicxml.Notation{absent, zero} {
		for _, call := range notationReadCalls(1) {
			_, e := call(n)
			assert.ErrorIs(t, e, musicxml.ErrNotation)
		}
	}
	r := notationImport(t, onePart(bar1(c4w().withAttrs(` id="n"`))), false)
	n := r.Notation
	s := notationStructure(t, n)
	p := notationID(t, n, "P1")
	note := notationID(t, n, "n")
	assert.False(t, n.Equal(absent))
	assert.False(t, absent.Equal(n))
	tests := []struct {
		name string
		call func() error
	}{
		{"source zero", func() error { _, _, e := n.Source(0); return e }}, {"source missing", func() error { _, _, e := n.Source(^score.StructureID(0)); return e }},
		{"projections missing", func() error { _, e := n.Projections(0); return e }}, {"labels missing", func() error { _, e := n.Labels(^score.StructureID(0)); return e }}, {"measures wrong kind", func() error { _, e := n.Measures(note); return e }},
		{"origins part", func() error { _, e := n.Origins(-1, track.Place{}, -1); return e }}, {"origins place", func() error { _, e := n.Origins(0, track.Place{}, -1); return e }},
	}
	projections, e := n.Projections(note)
	require.NoError(t, e)
	require.NotEmpty(t, projections)
	tests = append(tests, struct {
		name string
		call func() error
	}{"origins negative slot", func() error { _, e := n.Origins(0, projections[0].Place, -2); return e }}, struct {
		name string
		call func() error
	}{"origins excessive slot", func() error { _, e := n.Origins(0, projections[0].Place, 100); return e }})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.ErrorIs(t, tt.call(), musicxml.ErrNotation) })
	}
	labels, e := n.Labels(0)
	require.NoError(t, e)
	assert.NotEmpty(t, labels)
	ids, e := n.FindXMLID("")
	require.NoError(t, e)
	assert.Nil(t, ids)
	staves, e := s.Staves(p)
	require.NoError(t, e)
	require.NotEmpty(t, staves)
	_, found, e := n.Source(staves[0].ID)
	require.NoError(t, e)
	assert.False(t, found, "default staff is not a real source element")
}

// Each function returns a caller-owned DTO. Reflection mutates only these
// exported test values, exercising nested slices and pointers uniformly.
func notationReadCalls(part score.StructureID) []func(*musicxml.Notation) (any, error) {
	return []func(*musicxml.Notation) (any, error){
		func(n *musicxml.Notation) (any, error) { return n.Structure() }, func(n *musicxml.Notation) (any, error) { return n.Sources() },
		func(n *musicxml.Notation) (any, error) { return n.PartProjections() }, func(n *musicxml.Notation) (any, error) { return n.VoiceProjections() },
		func(n *musicxml.Notation) (any, error) { return n.Labels(0) }, func(n *musicxml.Notation) (any, error) { return n.Prints() }, func(n *musicxml.Notation) (any, error) { return n.Declarations() }, func(n *musicxml.Notation) (any, error) { return n.Directions() }, func(n *musicxml.Notation) (any, error) { return n.Offsets() }, func(n *musicxml.Notation) (any, error) { return n.StaffGroups() }, func(n *musicxml.Notation) (any, error) { return n.PartGroupMarkers() }, func(n *musicxml.Notation) (any, error) { return n.PartGroupNames() }, func(n *musicxml.Notation) (any, error) { return n.Measures(part) }, func(n *musicxml.Notation) (any, error) { return n.Links() }, func(n *musicxml.Notation) (any, error) { return n.Bookmarks() }, func(n *musicxml.Notation) (any, error) { return n.References() }, func(n *musicxml.Notation) (any, error) { return n.Resources() }, func(n *musicxml.Notation) (any, error) { return n.Groupings() }, func(n *musicxml.Notation) (any, error) { return n.Problems() },
		func(n *musicxml.Notation) (any, error) { _, _, e := n.Source(part); return nil, e }, func(n *musicxml.Notation) (any, error) { return n.Projections(part) }, func(n *musicxml.Notation) (any, error) { return n.FindXMLID("") }, func(n *musicxml.Notation) (any, error) { return n.Origins(0, track.Place{}, -1) },
	}
}

func mutateNotationDTO(v reflect.Value) {
	if !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			mutateNotationDTO(v.Elem())
		}
	case reflect.Interface:
		if !v.IsNil() {
			mutateNotationDTO(v.Elem())
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			mutateNotationDTO(v.Index(i))
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).CanSet() {
				mutateNotationDTO(v.Field(i))
			}
		}
	default:
		if v.CanSet() {
			v.SetZero()
		}
	}
}

func TestNotationOwnershipEqualAndConcurrentReads(t *testing.T) {
	t.Parallel()
	fixture := onePart(bar1(`<print id="pr" new-system="yes"/>`, attributes("<staves>2</staves><part-symbol top-staff=\"1\" bottom-staff=\"2\">brace</part-symbol>"),
		`<bookmark id="b" name="mark"/><direction directive="yes" system="only-top"><direction-type><words>word</words></direction-type><direction-type><image source="images/note.svg" type="image/svg+xml"/></direction-type><offset sound="no">-1</offset><sound><play id="I"/></sound></direction>`,
		c4w().withAttrs(` id="n"`).withStaff("1"), notationLink("#missing", ` name="L"`)+`<grouping type="single" member-of="g"><feature type="t">feature</feature></grouping>`))
	fixture.partList = `<part-group type="start" number="1"/>` + scorePart("P1", "Part",
		`<part-name-display><display-text xml:lang="en">Original</display-text><accidental-text>sharp</accidental-text></part-name-display><score-instrument id="I"><instrument-name>Instrument</instrument-name></score-instrument><group>sound</group>`) + `<part-group type="stop" number="1"/>`
	doc := decodeText(t, fixture.partwise())
	rule := newCountingRule()
	a, e := musicxml.Import(doc, musicxml.WithInstruments(rule.rule()))
	require.NoError(t, e)
	b, e := musicxml.Import(decodeText(t, fixture.partwise()), musicxml.WithInstruments(rule.rule()))
	require.NoError(t, e)
	require.NotNil(t, a.Notation)
	require.NotNil(t, b.Notation)
	assert.True(t, a.Equal(b))
	assert.True(t, a.Notation.Equal(b.Notation))
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	pw.Part[0].ID = "changed-input"
	for i := range pw.Part[0].Measure[0].Content {
		entry := &pw.Part[0].Measure[0].Content[i]
		if entry.Note != nil {
			require.NotNil(t, entry.Note.ID)
			require.NotNil(t, entry.Note.Voice)
			require.NotNil(t, entry.Note.Staff)
			*entry.Note.ID = "changed-note"
			*entry.Note.Voice = "changed-voice"
			*entry.Note.Staff = 2
		}
	}
	require.Len(t, pw.PartList.Content, 3)
	display := pw.PartList.Content[1].ScorePart.PartNameDisplay
	require.NotNil(t, display)
	require.Len(t, display.Content, 2)
	display.Content[0].DisplayText.Value = "Changed"
	*display.Content[0].DisplayText.Lang = "fr"
	display.Content[1] = mx.NameDisplayContent{}
	assert.True(t, a.Notation.Equal(b.Notation), "the reference came from an independently decoded Document")
	p := notationID(t, a.Notation, "P1")
	inputSource, found, e := a.Notation.Source(notationID(t, a.Notation, "n"))
	require.NoError(t, e)
	require.True(t, found)
	assert.Equal(t, new("n"), inputSource.XMLID)
	assert.Equal(t, new("1"), inputSource.Voice)
	assert.Equal(t, new(uint64(1)), inputSource.Staff)
	inputLabels, e := a.Notation.Labels(p)
	require.NoError(t, e)
	var inputDisplay []musicxml.StructureLabel
	for _, label := range inputLabels {
		if label.Role == musicxml.LabelPartNameDisplay {
			inputDisplay = append(inputDisplay, label)
		}
	}
	require.Len(t, inputDisplay, 1)
	require.Len(t, inputDisplay[0].Tokens, 2)
	assert.Equal(t, "Original", inputDisplay[0].Tokens[0].Text)
	assert.Equal(t, new("en"), inputDisplay[0].Tokens[0].Lang)
	assert.Equal(t, musicxml.LabelAccidental, inputDisplay[0].Tokens[1].Kind)
	assert.Equal(t, "sharp", inputDisplay[0].Tokens[1].Text)
	refs, e := a.Notation.References()
	require.NoError(t, e)
	require.NotEmpty(t, refs)
	resources, e := a.Notation.Resources()
	require.NoError(t, e)
	require.NotEmpty(t, resources)
	markers, e := a.Notation.PartGroupMarkers()
	require.NoError(t, e)
	require.Len(t, markers, 2)
	groupNames, e := a.Notation.PartGroupNames()
	require.NoError(t, e)
	require.NotEmpty(t, groupNames)
	for i, call := range notationReadCalls(p) {
		if i >= 19 {
			continue
		}
		value, e := call(a.Notation)
		require.NoError(t, e)
		mutateNotationDTO(reflect.ValueOf(value))
		assert.True(t, a.Notation.Equal(b.Notation), "DTO method %d", i)
	}
	structure, e := a.Notation.Structure()
	require.NoError(t, e)
	*structure = score.Structure{}
	assert.True(t, a.Notation.Equal(b.Notation))
	src, found, e := a.Notation.Source(notationID(t, a.Notation, "n"))
	require.NoError(t, e)
	require.True(t, found)
	src.Path[0].Element = "mutated"
	*src.XMLID = "mutated"
	assert.True(t, a.Notation.Equal(b.Notation))
	a.Parts[0].File.Name = "new"
	a.Parts = nil
	assert.True(t, a.Notation.Equal(b.Notation), "notation is a snapshot, independent from public Result containers")
	replacement := *b
	replacement.Notation = nil
	assert.False(t, b.Equal(&replacement), "Result.Equal includes notation")
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for range 20 {
				assert.True(t, b.Notation.Equal(a.Notation))
				rows, e := b.Notation.Sources()
				assert.NoError(t, e)
				if len(rows) > 0 {
					rows[0].Path[0].Element = "worker"
				}
			}
		})
	}
	workers.Wait()
}
