package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type notationAliasInput struct {
	notes      []*mx.Note
	directions []*mx.Direction
	attributes []*mx.Attributes
	barlines   []*mx.Barline
}

// Read only the public dependency model to construct shared-pointer inputs.
func notationAliasCarriers(t *testing.T, doc mx.Document) notationAliasInput {
	t.Helper()
	var input notationAliasInput
	add := func(note *mx.Note, direction *mx.Direction, attributes *mx.Attributes, barline *mx.Barline) {
		if note != nil {
			input.notes = append(input.notes, note)
		}
		if direction != nil {
			input.directions = append(input.directions, direction)
		}
		if attributes != nil {
			input.attributes = append(input.attributes, attributes)
		}
		if barline != nil {
			input.barlines = append(input.barlines, barline)
		}
	}
	if pw, ok := mx.AsScorePartwise(doc); ok {
		for _, part := range pw.Part {
			for _, measure := range part.Measure {
				for _, item := range measure.Content {
					add(item.Note, item.Direction, item.Attributes, item.Barline)
				}
			}
		}
	} else {
		tw, ok := mx.AsScoreTimewise(doc)
		require.True(t, ok)
		for _, measure := range tw.Measure {
			for _, part := range measure.Part {
				for _, item := range part.Content {
					add(item.Note, item.Direction, item.Attributes, item.Barline)
				}
			}
		}
	}
	return input
}

func TestNotationSpecialLossUsesOccurrenceNotInputPointer(t *testing.T) {
	t.Parallel()
	bookmark := func(id, element string) string {
		return `<bookmark id="` + id + `" element="` + element + `" position="1"/>`
	}
	cases := []struct {
		name, carrier string
		fixture       xdoc
		share         func(*testing.T, notationAliasInput)
		entries       []musicxml.Entry
		events        [][]ev
		extra         func(*testing.T, *musicxml.Result)
	}{
		{
			name: "metronome", carrier: "metronome",
			fixture: onePart(bar1(bookmark("early", "metronome"), direction(metronome("", beatUnit("quarter"), perMinute("120"))), c4("2", "half"), tempoSound("90"), bookmark("late", "metronome"), direction(metronome("", beatUnit("quarter"), perMinute("120"))), c4("2", "half"))),
			share: func(t *testing.T, input notationAliasInput) {
				require.Len(t, input.directions, 2)
				for _, direction := range input.directions {
					require.Len(t, direction.DirectionType, 1)
				}
				first, last := &input.directions[0].DirectionType[0], &input.directions[1].DirectionType[0]
				require.NotNil(t, first.Metronome)
				last.Metronome = first.Metronome
				require.Same(t, first.Metronome, last.Metronome)
			},
			entries: []musicxml.Entry{loss(metronomeElement, m1("1/2"), musicxml.ReasonOtherTempoSamePosition, child("beat-unit"), child("per-minute"))},
			events:  [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "C4", "w:2")}},
			extra: func(t *testing.T, r *musicxml.Result) {
				assert.True(t, r.TempoMap.Equal(tempoMap(tq(120), chg("1/2", tq(90)))))
			},
		},
		{
			name: "tied", carrier: "tied",
			fixture: onePart(bar1(bookmark("early", "tied"), c4("2", "half").withNotations(`<tied type="start"/>`), c4("2", "half")), meas("2", bookmark("late", "tied"), c4w().withNotations(`<tied type="start"/>`))),
			share: func(t *testing.T, input notationAliasInput) {
				require.Len(t, input.notes, 3)
				first, last := input.notes[0], input.notes[2]
				require.Len(t, first.Notations, 1)
				require.Len(t, last.Notations, 1)
				require.Len(t, first.Notations[0].Content, 1)
				require.Len(t, last.Notations[0].Content, 1)
				require.NotNil(t, first.Notations[0].Content[0].Tied)
				last.Notations[0].Content[0].Tied = first.Notations[0].Content[0].Tied
				require.Same(t, first.Notations[0].Content[0].Tied, last.Notations[0].Content[0].Tied)
			},
			entries: []musicxml.Entry{loss("notations/tied", m2v1("0"), musicxml.ReasonNoNextNote, attr("type"))},
			events:  [][]ev{{atm("0/1", "C4", "w:2", "ties=0"), at("1/2", "C4", "w:2"), at("1/1", "C4", "w:1")}},
		},
		{
			name: "multiple rest", carrier: "multiple-rest",
			fixture: onePart(bar1(bookmark("early", "multiple-rest"), multipleRest("2"), mrest("4")), meas("2", mrest("4")), meas("3", bookmark("late", "multiple-rest"), multipleRest("2"), mrest("4"))),
			share: func(t *testing.T, input notationAliasInput) {
				var styles []*mx.MeasureStyle
				for _, attributes := range input.attributes {
					for i := range attributes.MeasureStyle {
						if attributes.MeasureStyle[i].MultipleRest != nil {
							styles = append(styles, &attributes.MeasureStyle[i])
						}
					}
				}
				require.Len(t, styles, 2)
				styles[1].MultipleRest = styles[0].MultipleRest
				require.Same(t, styles[0].MultipleRest, styles[1].MultipleRest)
			},
			entries: []musicxml.Entry{loss("measure-style/multiple-rest", barPlace(3, "3", 3, "0"), musicxml.ReasonNowhereToMove, musicxml.Component{Text: true})},
			events:  [][]ev{{at("0/1", "rest", "m:2"), at("2/1", "rest", "m:1")}},
		},
		{
			name: "fermata", carrier: "fermata",
			fixture: onePart(bar1(bookmark("early", "fermata"), c4("2", "half").withNotations(`<fermata>angled</fermata>`), bookmark("late", "fermata"), `<barline location="middle"><fermata>angled</fermata></barline>`, c4("2", "half"))),
			share: func(t *testing.T, input notationAliasInput) {
				require.Len(t, input.notes, 2)
				require.Len(t, input.barlines, 1)
				require.Len(t, input.notes[0].Notations, 1)
				require.Len(t, input.notes[0].Notations[0].Content, 1)
				require.Len(t, input.barlines[0].Fermata, 1)
				input.notes[0].Notations[0].Content[0].Fermata = &input.barlines[0].Fermata[0]
				require.Same(t, input.notes[0].Notations[0].Content[0].Fermata, &input.barlines[0].Fermata[0])
			},
			entries: []musicxml.Entry{conv("notations/fermata", musicxml.ConversionFermataShape, v1("0")), loss("barline/fermata", m1("1/2"), musicxml.ReasonNowhereToMove, musicxml.Component{Text: true})},
			events:  [][]ev{{atm("0/1", "C4", "w:2", "fermata"), at("1/2", "C4", "w:2")}},
		},
	}
	for _, tc := range cases {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/timewise=%t/report=%t", tc.name, tw, report), func(t *testing.T) {
					t.Parallel()
					text := tc.fixture.partwise()
					if tw {
						text = tc.fixture.timewise()
					}
					doc := decodeText(t, text)
					tc.share(t, notationAliasCarriers(t, doc))
					r, err := musicxml.Import(doc, musicxml.WithReport(report))
					require.NoError(t, err)
					require.NotNil(t, r)
					require.NotNil(t, r.Report)
					n := r.Notation
					s := notationStructure(t, n)
					sources := notationSources(t, n, tc.carrier)
					require.Len(t, sources, 2)
					assert.NotEqual(t, sources[0].Node, sources[1].Node)
					assert.NotEqual(t, sources[0].Path, sources[1].Path)
					for i, bookmark := range []string{"early", "late"} {
						anchor := notationRelation(t, s, notationID(t, n, bookmark), score.RelationAnchor)
						assert.Equal(t, score.ResolutionResolved, anchor.Resolution)
						assert.Equal(t, []score.StructureID{sources[i].Node}, anchor.Targets)
						occurrence := notationOccurrence(t, s, sources[i].Node)
						assert.Equal(t, notationID(t, n, "P1"), occurrence.Part)
					}
					assert.Equal(t, tc.events, allEvents(t, onlyPart(t, r)), "the first projection stays transferred")
					if tc.extra != nil {
						tc.extra(t, r)
					}
					if report {
						assertEntries(t, tc.entries, r.Report)
					} else {
						assertEntries(t, nil, r.Report)
					}
				})
			}
		}
	}
}

// Unlike the both-anchor controls above, these inputs give only the rejected
// late occurrence its own Source. Looking up the shared pointer at the early
// occurrence would incorrectly turn its late partial loss into a whole loss.
func TestNotationLateOnlySpecialAliasRequiresOwnOccurrence(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, carrier string
		fixture       xdoc
		share         func(*testing.T, notationAliasInput)
		path          []musicxml.SourceStep
		entry         musicxml.Entry
		events        [][]ev
		extra         func(*testing.T, *musicxml.Result)
	}{
		{
			name: "metronome", carrier: "metronome",
			fixture: onePart(bar1(direction(metronome("", beatUnit("quarter"), perMinute("120"))), c4("2", "half"), tempoSound("90"), `<bookmark id="late" element="metronome" position="1"/>`, direction(metronome("", beatUnit("quarter"), perMinute("120"))), c4("2", "half"))),
			share: func(t *testing.T, input notationAliasInput) {
				require.Len(t, input.directions, 2)
				for _, direction := range input.directions {
					require.Len(t, direction.DirectionType, 1)
				}
				first, last := &input.directions[0].DirectionType[0], &input.directions[1].DirectionType[0]
				require.NotNil(t, first.Metronome)
				last.Metronome = first.Metronome
				require.Same(t, first.Metronome, last.Metronome)
			},
			path:   []musicxml.SourceStep{{Element: "direction", Ordinal: 2}, {Element: "direction-type", Ordinal: 1}, {Element: "metronome", Ordinal: 1}},
			entry:  loss(metronomeElement, m1("1/2"), musicxml.ReasonOtherTempoSamePosition, child("beat-unit"), child("per-minute")),
			events: [][]ev{{at("0/1", "C4", "w:2"), at("1/2", "C4", "w:2")}},
			extra: func(t *testing.T, r *musicxml.Result) {
				assert.True(t, r.TempoMap.Equal(tempoMap(tq(120), chg("1/2", tq(90)))))
			},
		},
		{
			name: "tied in one measure", carrier: "tied",
			fixture: onePart(bar1(c4("2", "half").withNotations(`<tied type="start"/>`), `<bookmark id="late" element="tied" position="1"/>`, c4("2", "half").withNotations(`<tied type="start"/>`))),
			share: func(t *testing.T, input notationAliasInput) {
				require.Len(t, input.notes, 2)
				for _, note := range input.notes {
					require.Len(t, note.Notations, 1)
					require.Len(t, note.Notations[0].Content, 1)
				}
				first, last := &input.notes[0].Notations[0].Content[0], &input.notes[1].Notations[0].Content[0]
				require.NotNil(t, first.Tied)
				last.Tied = first.Tied
				require.Same(t, first.Tied, last.Tied)
			},
			path:   []musicxml.SourceStep{{Element: "note", Ordinal: 2}, {Element: "notations", Ordinal: 1}, {Element: "tied", Ordinal: 1}},
			entry:  loss("notations/tied", v1("1/2"), musicxml.ReasonNoNextNote, attr("type")),
			events: [][]ev{{atm("0/1", "C4", "w:2", "ties=0"), at("1/2", "C4", "w:2")}},
		},
		{
			name: "fermata shared barline slice", carrier: "fermata",
			fixture: onePart(bar1(`<barline location="right"><fermata>normal</fermata></barline>`, `<bookmark id="late" element="fermata" position="1"/>`, `<barline location="left"><fermata>normal</fermata></barline>`, mrest("4"))),
			share: func(t *testing.T, input notationAliasInput) {
				require.Len(t, input.barlines, 2)
				require.Len(t, input.barlines[0].Fermata, 1)
				require.Len(t, input.barlines[1].Fermata, 1)
				input.barlines[1].Fermata = input.barlines[0].Fermata
				require.Same(t, &input.barlines[0].Fermata[0], &input.barlines[1].Fermata[0])
			},
			path:   []musicxml.SourceStep{{Element: "barline", Ordinal: 2}, {Element: "fermata", Ordinal: 1}},
			entry:  loss("barline/fermata", m1("0"), musicxml.ReasonNowhereToMove, musicxml.Component{Text: true}),
			events: [][]ev{{at("0/1", "rest", "m:1")}},
			extra: func(t *testing.T, r *musicxml.Result) {
				assert.Equal(t, []int{1}, fermataBars(t, onlyPart(t, r)), "the first right-barline fermata remains transferred")
			},
		},
		{
			name: "multiple rest repeated in one measure", carrier: "multiple-rest",
			fixture: onePart(bar1(multipleRest("1"), `<bookmark id="late" element="multiple-rest" position="1"/>`, multipleRest("1"), mrest("4"))),
			share: func(t *testing.T, input notationAliasInput) {
				var styles []*mx.MeasureStyle
				for _, attributes := range input.attributes {
					for i := range attributes.MeasureStyle {
						if attributes.MeasureStyle[i].MultipleRest != nil {
							styles = append(styles, &attributes.MeasureStyle[i])
						}
					}
				}
				require.Len(t, styles, 2)
				styles[1].MultipleRest = styles[0].MultipleRest
				require.Same(t, styles[0].MultipleRest, styles[1].MultipleRest)
			},
			path:   []musicxml.SourceStep{{Element: "attributes", Ordinal: 3}, {Element: "measure-style", Ordinal: 1}, {Element: "multiple-rest", Ordinal: 1}},
			entry:  loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNowhereToMove, musicxml.Component{Text: true}),
			events: [][]ev{{at("0/1", "rest", "m:1")}},
		},
	}
	for _, tc := range cases {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/timewise=%t/report=%t", tc.name, tw, report), func(t *testing.T) {
					t.Parallel()
					text, root := tc.fixture.partwise(), "score-partwise"
					if tw {
						text, root = tc.fixture.timewise(), "score-timewise"
					}
					doc := decodeText(t, text)
					tc.share(t, notationAliasCarriers(t, doc))
					r, err := musicxml.Import(doc, musicxml.WithReport(report))
					require.NoError(t, err)
					require.NotNil(t, r)
					require.NotNil(t, r.Report)
					n := r.Notation
					s := notationStructure(t, n)
					sources := notationSources(t, n, tc.carrier)
					require.Len(t, sources, 1, "the early transferred leaf has no own Source")
					path := []musicxml.SourceStep{{Element: root, Ordinal: 1}}
					if tw {
						path = append(path, musicxml.SourceStep{Element: "measure", Ordinal: 1}, musicxml.SourceStep{Element: "part", Ordinal: 1})
					} else {
						path = append(path, musicxml.SourceStep{Element: "part", Ordinal: 1}, musicxml.SourceStep{Element: "measure", Ordinal: 1})
					}
					path = append(path, tc.path...)
					assert.Equal(t, path, sources[0].Path, "the single Source is the later occurrence, not the shared pointer's first appearance")
					assert.Nil(t, sources[0].XMLID)
					anchor := notationRelation(t, s, notationID(t, n, "late"), score.RelationAnchor)
					assert.Equal(t, score.ResolutionResolved, anchor.Resolution)
					assert.Equal(t, []score.StructureID{sources[0].Node}, anchor.Targets)
					occurrence := notationOccurrence(t, s, sources[0].Node)
					assert.Equal(t, notationID(t, n, "P1"), occurrence.Part)
					assert.Equal(t, tc.events, allEvents(t, onlyPart(t, r)))
					if tc.extra != nil {
						tc.extra(t, r)
					}
					if report {
						assertEntries(t, []musicxml.Entry{tc.entry}, r.Report)
					} else {
						assertEntries(t, nil, r.Report)
					}
				})
			}
		}
	}
}

func TestNotationTimeChildLossUsesLateSourceOccurrence(t *testing.T) {
	t.Parallel()
	for _, alias := range []bool{false, true} {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("alias=%t/timewise=%t/report=%t", alias, tw, report), func(t *testing.T) {
					t.Parallel()
					secondary := `<time number="2"><beats>4</beats><beat-type>4</beat-type></time>`
					fixture := onePart(measureN("1",
						attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>"),
						attributes(secondary), attributes(timeSig("3", "4")),
						`<bookmark id="late" element="beats" position="1"/>`,
						attributes(secondary), mrest("3").withVoice("v").String()))
					text, root := fixture.partwise(), "score-partwise"
					if tw {
						text, root = fixture.timewise(), "score-timewise"
					}
					doc := decodeText(t, text)
					input := notationAliasCarriers(t, doc)
					require.Len(t, input.attributes, 4)
					early, late := input.attributes[1], input.attributes[3]
					require.Len(t, early.Time, 1)
					require.Len(t, late.Time, 1)
					require.NotSame(t, &early.Time[0], &late.Time[0])
					if alias {
						late.Time = early.Time
						require.Same(t, &early.Time[0], &late.Time[0], "two attributes occurrences share the Time slice element")
					} else {
						require.NotSame(t, &early.Time[0], &late.Time[0], "distinct-object control")
					}
					r, err := musicxml.Import(doc, musicxml.WithReport(report))
					require.NoError(t, err)
					require.NotNil(t, r)
					require.NotNil(t, r.Report)
					n := r.Notation
					s := notationStructure(t, n)
					beats := notationSources(t, n, "beats")
					require.Len(t, beats, 1, "only the late child is individually addressed")
					path := []musicxml.SourceStep{{Element: root, Ordinal: 1}}
					if tw {
						path = append(path, musicxml.SourceStep{Element: "measure", Ordinal: 1}, musicxml.SourceStep{Element: "part", Ordinal: 1})
					} else {
						path = append(path, musicxml.SourceStep{Element: "part", Ordinal: 1}, musicxml.SourceStep{Element: "measure", Ordinal: 1})
					}
					path = append(path, musicxml.SourceStep{Element: "attributes", Ordinal: 4}, musicxml.SourceStep{Element: "time", Ordinal: 1}, musicxml.SourceStep{Element: "beats", Ordinal: 1})
					assert.Equal(t, path, beats[0].Path)
					assert.Nil(t, beats[0].XMLID)
					anchor := notationRelation(t, s, notationID(t, n, "late"), score.RelationAnchor)
					assert.Equal(t, score.ResolutionResolved, anchor.Resolution)
					assert.Equal(t, []score.StructureID{beats[0].Node}, anchor.Targets)
					occurrence := notationOccurrence(t, s, beats[0].Node)
					assert.Equal(t, notationID(t, n, "P1"), occurrence.Part)
					times := notationSources(t, n, "time")
					require.Len(t, times, 4)
					assert.NotEqual(t, times[1].Node, times[3].Node)
					part := onlyPart(t, r)
					assert.Equal(t, measure.MustNew(meter.ThreeFour()).MustWithBarCount(1).String(), gridText(part))
					assert.Equal(t, [][]ev{{at("0/1", "rest", "m:1")}}, allEvents(t, part))
					assert.Equal(t, []musicxml.VoiceSource{fromFile("v")}, sources(t, part))
					if report {
						assertEntries(t, []musicxml.Entry{
							loss("attributes/time", onStaff(m1("0"), 2), 0, child("beat-type")),
							loss("time/beats", onStaff(m1("0"), 2), 0, musicxml.Component{Text: true}),
						}, r.Report)
					} else {
						assertEntries(t, nil, r.Report)
					}
				})
			}
		}
	}
}
