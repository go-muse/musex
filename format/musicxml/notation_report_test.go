package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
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
		{"MIDI reference without payload", func() xdoc {
			d := onePart(bar1(c4w()))
			d.scoreParts = []string{scorePart("P1", "Part", `<score-instrument id="I"><instrument-name>Instrument</instrument-name></score-instrument><midi-instrument id="I"/>`)}
			return d
		}(), []string{"score-part/midi-instrument"}},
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

func TestNotationReportInstrumentRetainsTimbrePayload(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, xml string
	}{
		{"instrument sound", "<instrument-sound>strings.violin</instrument-sound>"},
		{"solo", "<solo/>"},
		{"ensemble", "<ensemble>2</ensemble>"},
		{"virtual instrument", "<virtual-instrument><virtual-library>library</virtual-library><virtual-name>violin</virtual-name></virtual-instrument>"},
		{"several remaining fields", "<instrument-sound>strings.violin</instrument-sound><solo/><virtual-instrument><virtual-name>violin</virtual-name></virtual-instrument>"},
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
				// 36.14 retains every local timbre component in the profile.
				assertEntries(t, nil, r.Report)
				s := notationStructure(t, r.Notation)
				node, found, e := s.Node(owner)
				require.NoError(t, e)
				require.True(t, found)
				assert.Equal(t, score.StructureInstrument, node.Kind)
			})
		}
	}
}

// assertCanonicalReportComponents checks the public Import forms and ordering,
// independently of the payload classification implemented by the adapter.
func assertCanonicalReportComponents(t *testing.T, components []musicxml.Component) {
	t.Helper()
	seen := make(map[musicxml.Component]bool)
	stage := 0
	for _, c := range components {
		assert.False(t, seen[c], "duplicate component: %#v", c)
		seen[c] = true
		next := 2
		switch {
		case c.Text:
			assert.Empty(t, c.Name)
			assert.False(t, c.Attribute)
			next = 1
		case c.Attribute:
			assert.NotEmpty(t, c.Name)
			next = 0
		default:
			assert.NotEmpty(t, c.Name)
		}
		assert.NotContains(t, []string{"value", "#text", "Track", "projection"}, c.Name)
		assert.GreaterOrEqual(t, next, stage, "attributes, own text, then children")
		stage = next
	}
}

// Unknown prose keeps these generic loss tests independent of tempo words36.16.
func TestNotationReportPartialCarriers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, partXML, data string
		entry               musicxml.Entry
	}{
		{"MIDI instrument reference", `<midi-instrument id="I"><midi-channel>1</midi-channel></midi-instrument>`, "", musicxml.Entry{}},
		{"MIDI instrument children", `<midi-instrument id="I"><midi-channel>1</midi-channel><midi-name>Piano</midi-name><midi-bank>2</midi-bank><midi-program>3</midi-program></midi-instrument>`, "", musicxml.Entry{}},
		{"MIDI device name", `<midi-device id="I">Device</midi-device>`, "", musicxml.Entry{}},
		{"MIDI device empty required name", `<midi-device id="I"/>`, "", musicxml.Entry{}},
		{"MIDI device whitespace name", "<midi-device id=\"I\"> </midi-device>", "", musicxml.Entry{}},
		{"MIDI device port before text", `<midi-device id="I" port="2">Device</midi-device>`, "", musicxml.Entry{}},
		{"clef real fields", "", attributes(`<clef id="clef"><sign>G</sign><line>2</line></clef>`), musicxml.Entry{}},
		{"clef optional zero", "", attributes(`<clef id="clef"><sign>G</sign><line>2</line><clef-octave-change>0</clef-octave-change></clef>`), musicxml.Entry{}},
		{"words own ID", "", `<direction><direction-type><words id="words">Unrecognized prose</words></direction-type></direction>`, musicxml.Entry{}},
		{"words own ID empty", "", `<direction><direction-type><words id="words"/></direction-type></direction>`, musicxml.Entry{}},
		{"words own ID whitespace", "", `<direction><direction-type><words id="words"> </words></direction-type></direction>`, musicxml.Entry{}},
		{"words only parent retained", "", `<direction id="direction"><direction-type><words>Unrecognized prose</words></direction-type></direction>`, musicxml.Entry{}},
		{"empty words only parent retained", "", `<direction id="direction"><direction-type><words/></direction-type></direction>`, musicxml.Entry{}},
		{"cue material retained", "", c4w().String() + c4w().withChord().asCue().withAttrs(` id="note"`).String(), musicxml.Entry{}},
	}
	for _, tt := range tests {
		for _, tw := range []bool{false, true} {
			t.Run(tt.name+"/"+fmt.Sprint(tw), func(t *testing.T) {
				t.Parallel()
				data := []any{tt.data, c4w()}
				if tt.name == "cue material retained" {
					data = []any{tt.data}
				}
				fixture := onePart(bar1(data...))
				fixture.scoreParts = []string{scorePart("P1", "Part", `<score-instrument id="I"><instrument-name>Instrument</instrument-name></score-instrument>`+tt.partXML)}
				r := notationImport(t, fixture, tw)
				switch tt.name {
				case "words own ID", "words only parent retained":
					authored18RetainedTexts(t, r.Notation, "words", "Unrecognized prose")
				case "words own ID empty", "empty words only parent retained":
					authored18RetainedTexts(t, r.Notation, "words", "")
				case "words own ID whitespace":
					authored18RetainedTexts(t, r.Notation, "words", " ")
				}
				if tt.name == "cue material retained" {
					assertEntries(t, nil, r.Report)
					m := material(t, r.Notation, "note")
					assert.True(t, m.Cue)
					assert.Equal(t, musicxml.MaterialPitch, m.Kind)
				} else {
					if tt.entry.Kind == 0 {
						assertEntries(t, nil, r.Report)
					} else {
						assertEntries(t, []musicxml.Entry{tt.entry}, r.Report)
					}
				}
				for _, e := range r.Report.Entries() {
					assertCanonicalReportComponents(t, e.Components)
				}
			})
		}
	}
}

func TestNotationReportTransposeComponents(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, payload string
	}{
		{"required chromatic zero", `<chromatic>0</chromatic>`},
		{"required chromatic value", `<chromatic>-2</chromatic>`},
		{"optional diatonic zero", `<diatonic>0</diatonic><chromatic>0</chromatic>`},
		{"optional octave zero", `<chromatic>0</chromatic><octave-change>0</octave-change>`},
		{"double presence", `<chromatic>0</chromatic><double/>`},
		{"all remaining fields", `<diatonic>-1</diatonic><chromatic>-2</chromatic><octave-change>-1</octave-change><double above="no"/>`},
	}
	for _, tt := range tests {
		for _, tw := range []bool{false, true} {
			t.Run(tt.name+"/"+fmt.Sprint(tw), func(t *testing.T) {
				t.Parallel()
				fixture := transposed([]string{`<transpose id="transpose" number="1">` + tt.payload + `</transpose>`}, c4w().withStaff("1"))
				r := notationImport(t, fixture, tw, musicxml.WithPitchMode(musicxml.PitchWritten))
				// Applicability restrictions do not lose the retained raw declaration.
				assertEntries(t, nil, r.Report)
				notationID(t, r.Notation, "transpose")
			})
		}
	}
}

func TestNotationReportTextEqualityAndOwnership(t *testing.T) {
	t.Parallel()
	makeReport := func(text string) *musicxml.Report {
		t.Helper()
		return notationImport(t, onePart(bar1(attributes(`<directive>`+text+`</directive>`), c4w())), false).Report
	}
	a := makeReport("Untransferred directive")
	b := makeReport("")
	fullFixture := onePart(bar1(c4w()))
	fullFixture.header = `<credit><credit-words>Untransferred title</credit-words></credit>`
	full := notationImport(t, fullFixture, false).Report
	assertEntries(t, []musicxml.Entry{loss("attributes/directive", m1("0"), 0, musicxml.Component{Text: true})}, a)
	assertEntries(t, []musicxml.Entry{loss("attributes/directive", m1("0"), 0, musicxml.Component{Text: true})}, b)
	assertEntries(t, []musicxml.Entry{loss("score/credit", headerPlace(), 0)}, full)
	require.Equal(t, []musicxml.Component{{Text: true}}, a.Entries()[0].Components)
	assert.True(t, a.Equal(b), "Report identifies the lost part, not its text payload")
	assert.True(t, b.Equal(a))
	assert.False(t, a.Equal(full), "partial own-text loss differs from whole child loss")
	partial, whole := a.Entries()[0], a.Entries()[0]
	whole.Components = nil
	assert.False(t, partial.Equal(whole), "Components alone distinguishes a partial loss from a whole loss")
	assert.False(t, whole.Equal(partial))
	for _, entries := range [][]musicxml.Entry{a.Entries(), a.ByKind(musicxml.EntryLoss), a.ByElement(element("attributes/directive")), a.ByPart(1)} {
		require.Len(t, entries, 1)
		entries[0].Components[0].Text = false
		entries[0].Components[0].Name = "changed"
		assert.Equal(t, []musicxml.Component{{Text: true}}, a.Entries()[0].Components)
		assert.True(t, a.Equal(b), "mutating returned DTOs does not change Report")
	}
}

func TestNotationReportDisabledKeepsStructureProblems(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(attributes(`<directive>Untransferred directive</directive>`), `<direction><direction-type><words id="words">Unrecognized prose</words></direction-type></direction>`, notationLink("#missing", ""), c4w()))
			enabled := notationImport(t, fixture, tw)
			disabled := notationImport(t, fixture, tw, musicxml.WithReport(false))
			assertEntries(t, []musicxml.Entry{loss("attributes/directive", m1("0"), 0, musicxml.Component{Text: true})}, enabled.Report)
			require.NotNil(t, disabled.Report)
			assertEntries(t, nil, disabled.Report)
			assert.True(t, enabled.Notation.Equal(disabled.Notation), "WithReport does not change structure or its problems")
			assert.True(t, disabled.Notation.Equal(enabled.Notation))
			for _, n := range []*musicxml.Notation{enabled.Notation, disabled.Notation} {
				authored18RetainedTexts(t, n, "words", "Unrecognized prose")
				problems, e := n.Problems()
				require.NoError(t, e)
				require.NotEmpty(t, problems)
				links := notationSources(t, n, "link")
				require.Len(t, links, 1)
				notationProblem(t, n, links[0].Node, "reference-missing")
			}
		})
	}
}

func TestNotationReportRetainedTextAndLayout(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(`<grouping type="single"><feature type="shape"> A </feature></grouping>`, c4w()))
			fixture.scoreParts = []string{scorePart("P1", " Part ", `<part-name-display><display-text font-size="12" color="#000000"> Display </display-text></part-name-display>`)}
			r := notationImport(t, fixture, tw)
			assertEntries(t, nil, r.Report)
			labels, e := r.Notation.Labels(notationID(t, r.Notation, "P1"))
			require.NoError(t, e)
			require.Len(t, labels, 2)
			require.NotEmpty(t, labels[0].Tokens)
			require.NotEmpty(t, labels[1].Tokens)
			assert.Equal(t, " Part ", labels[0].Tokens[0].Text)
			assert.Equal(t, " Display ", labels[1].Tokens[0].Text)
			groups, e := r.Notation.Groupings()
			require.NoError(t, e)
			require.Len(t, groups, 1)
			require.Len(t, groups[0].Features, 1)
			assert.Equal(t, " A ", groups[0].Features[0].Text)
			assertEntries(t, nil, notationImport(t, docLayoutOnly(), tw).Report)
		})
	}
}

func TestNotationReportWordsAddressedByAnchor(t *testing.T) {
	t.Parallel()
	for _, anchored := range []bool{false, true} {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("anchor=%t/timewise=%t/report=%t", anchored, tw, report), func(t *testing.T) {
					t.Parallel()
					prefix := ""
					if anchored {
						prefix = `<bookmark id="mark" element="words" position="1"/>`
					}
					fixture := onePart(bar1(prefix, `<direction><direction-type><words>Hello</words></direction-type></direction>`, measureRest("4")))
					r := notationImport(t, fixture, tw, musicxml.WithReport(report))
					if anchored {
						n := r.Notation
						s := notationStructure(t, n)
						anchor := notationRelation(t, s, notationID(t, n, "mark"), score.RelationAnchor)
						assert.Equal(t, score.ResolutionResolved, anchor.Resolution)
						require.Len(t, anchor.Targets, 1)
						words := notationSources(t, n, "words")
						require.Len(t, words, 1)
						assert.Equal(t, words[0].Node, anchor.Targets[0])
						assert.Nil(t, words[0].XMLID, "the anchor preserves its own words source without an XML ID")
						source, found, err := n.Source(anchor.Targets[0])
						require.NoError(t, err)
						require.True(t, found)
						assert.Equal(t, words[0], source)
					}
					require.NotNil(t, r.Report)
					authored18RetainedTexts(t, r.Notation, "words", "Hello")
					if !report {
						assertEntries(t, nil, r.Report)
						return
					}
					assertEntries(t, nil, r.Report)
				})
			}
		}
	}
}

func TestNotationReportAnchorSelectsOccurrenceWithSharedWords(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		for _, report := range []bool{false, true} {
			t.Run(fmt.Sprintf("timewise=%t/report=%t", tw, report), func(t *testing.T) {
				t.Parallel()
				fixture := onePart(bar1(`<bookmark id="mark" element="words" position="2"/>`,
					`<direction><direction-type><words>Hello</words><words>Hello</words></direction-type></direction>`, measureRest("4")))
				text := fixture.partwise()
				if tw {
					text = fixture.timewise()
				}
				doc := decodeText(t, text)
				var directions []*mx.Direction
				if tw {
					input, ok := mx.AsScoreTimewise(doc)
					require.True(t, ok)
					for _, item := range input.Measure[0].Part[0].Content {
						if item.Direction != nil {
							directions = append(directions, item.Direction)
						}
					}
				} else {
					input, ok := mx.AsScorePartwise(doc)
					require.True(t, ok)
					for _, item := range input.Part[0].Measure[0].Content {
						if item.Direction != nil {
							directions = append(directions, item.Direction)
						}
					}
				}
				require.Len(t, directions, 1)
				require.Len(t, directions[0].DirectionType, 1)
				content := directions[0].DirectionType[0].Content
				require.Len(t, content, 2)
				require.NotNil(t, content[0].Words)
				content[1].Words = content[0].Words
				require.Same(t, content[0].Words, content[1].Words, "separate source occurrences may share their input pointer")
				r, err := musicxml.Import(doc, musicxml.WithReport(report))
				require.NoError(t, err)
				require.NotNil(t, r)
				n := r.Notation
				s := notationStructure(t, n)
				anchor := notationRelation(t, s, notationID(t, n, "mark"), score.RelationAnchor)
				assert.Equal(t, score.ResolutionResolved, anchor.Resolution)
				require.Len(t, anchor.Targets, 1)
				words := notationSources(t, n, "words")
				require.Len(t, words, 2, "M18-1 retains both source occurrences")
				assert.NotEqual(t, words[0].Node, words[1].Node)
				assert.Equal(t, anchor.Targets[0], words[1].Node)
				require.NotEmpty(t, words[1].Path)
				assert.Equal(t, musicxml.SourceStep{Element: "words", Ordinal: 2}, words[1].Path[len(words[1].Path)-1])
				require.NotNil(t, r.Report)
				authored18RetainedTexts(t, r.Notation, "words", "Hello", "Hello")
				if !report {
					assertEntries(t, nil, r.Report)
					return
				}
				assertEntries(t, nil, r.Report)
			})
		}
	}
}
