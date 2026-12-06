package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The normalized signature can be unavailable while every original key field
// remains available through the typed KeyChange.Source boundary (§4.1).
func TestNotationReportUnavailableSignatureRetainsWholeKey(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		for _, report := range []bool{false, true} {
			t.Run(fmt.Sprintf("timewise=%t/report=%t", tw, report), func(t *testing.T) {
				t.Parallel()
				fixture := onePart(bar1(attributes(`<key><key-step>C</key-step></key>`), c4w()))
				r := notationImport(t, fixture, tw, musicxml.WithReport(report))
				require.NotNil(t, r.Report)
				require.Len(t, r.Parts, 1)
				require.Len(t, r.Parts[0].Keys, 1)
				key := r.Parts[0].Keys[0]
				signature, known := key.Signature()
				assert.False(t, known)
				assert.Zero(t, signature)
				source := key.Source()
				require.Len(t, source.Content, 1)
				require.NotNil(t, source.Content[0].KeyStep)
				assert.Equal(t, "C", string(*source.Content[0].KeyStep))
				assert.Equal(t, musicxml.KeyID{Part: 1, Measure: 1, Ordinal: 1}, key.ID())
				assert.Equal(t, duration.Origin(), key.Position())
				assert.Equal(t, m1("0"), key.Place())
				active, found, err := r.Parts[0].KeyAt(1, duration.Origin())
				require.NoError(t, err)
				require.True(t, found)
				assert.True(t, key.Equal(active))
				source.Content[0].KeyStep = nil
				require.NotNil(t, key.Source().Content[0].KeyStep, "typed source is independently owned")
				assertEntries(t, nil, r.Report)
				require.Len(t, notationSources(t, r.Notation, "key"), 1)
			})
		}
	}
}

func TestNotationReportSourceOnlyNotesLoseOnlyRealParts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		prefix     string
		note       xnote
		reason     musicxml.Reason
		components []musicxml.Component
	}{
		{"slash", attributes(`<measure-style><slash type="start"/></measure-style>`), c4w(), musicxml.ReasonConventionalPitch, []musicxml.Component{child("pitch"), child("duration"), child("type")}},
		{"missing chord head", rest("4", "whole").String(), c4w().withChord(), musicxml.ReasonNoChordFirstNote, []musicxml.Component{child("pitch"), child("duration"), child("type")}},
	} {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/timewise=%t/report=%t", tc.name, tw, report), func(t *testing.T) {
					t.Parallel()
					r := notationImport(t, onePart(bar1(tc.prefix, tc.note.withAttrs(` id="note"`))), tw, musicxml.WithReport(report))
					require.NotNil(t, r.Report)
					n := r.Notation
					id := notationID(t, n, "note")
					s := notationStructure(t, n)
					node, found, err := s.Node(id)
					require.NoError(t, err)
					require.True(t, found)
					assert.Equal(t, score.StructureEvent, node.Kind)
					occurrence := notationOccurrence(t, s, id)
					assert.Equal(t, notationID(t, n, "P1"), occurrence.Part)
					projections, err := n.Projections(id)
					require.NoError(t, err)
					assert.Empty(t, projections)
					if tc.name == "missing chord head" {
						assertNotationFirstChordPair(t, r)
					}
					if report {
						expected := []musicxml.Entry{loss("measure/note", v1("0"), tc.reason, tc.components...)}
						if tc.name == "slash" {
							// Saving measure-style does not save its slash child.
							expected = append([]musicxml.Entry{loss("measure-style/slash", m1("0"), 0)}, expected...)
						}
						assertEntries(t, expected, r.Report)
					} else {
						assertEntries(t, nil, r.Report)
					}
				})
			}
		}
	}
}

func TestNotationReportSpecialAndDeferredLosses(t *testing.T) {
	t.Parallel()
	type specialCase struct {
		name, carrier string
		doc           xdoc
		entries       []musicxml.Entry
		anchor        bool
	}
	cases := []specialCase{
		{"measure sound without tempo", "sound", onePart(bar1(`<sound dynamics="60"/>`, c4w())), []musicxml.Entry{loss(measureSound, m1("0"), 0, attr("dynamics"))}, false},
		{"direction sound without tempo", "sound", onePart(bar1(`<direction><direction-type><words id="words">text</words></direction-type><sound dynamics="60"/></direction>`, c4w())), []musicxml.Entry{loss("direction-type/words", m1("0"), 0, musicxml.Component{Text: true}), loss(directionSound, m1("0"), 0, attr("dynamics"))}, false},
		{"zero sound tempo", "sound", onePart(bar1(`<sound tempo="0"/>`, c4w())), []musicxml.Entry{loss(measureSound, m1("0"), musicxml.ReasonZeroTempo, attr("tempo"))}, false},
		{"zero sound combines residual attributes once", "sound", onePart(bar1(`<sound tempo="0" dynamics="60"><offset>0</offset></sound>`, c4w())), []musicxml.Entry{loss(measureSound, m1("0"), musicxml.ReasonZeroTempo, attr("tempo"), attr("dynamics"))}, false},
		{"zero direction sound tempo", "sound", onePart(bar1(`<direction><direction-type><metronome><beat-unit>quarter</beat-unit><per-minute>120</per-minute></metronome></direction-type><sound tempo="0"/></direction>`, c4w())), []musicxml.Entry{loss(directionSound, m1("0"), musicxml.ReasonZeroTempo, attr("tempo"))}, false},
		{"no initial sound tempo", "sound", onePart(bar1(c4w()), meas("2", `<sound tempo="60"/>`, c4w())), []musicxml.Entry{loss(measureSound, m2("0"), musicxml.ReasonNoInitialTempo, attr("tempo"))}, false},
		{"unselected sound tempo", "sound", onePart(bar1(`<sound tempo="120"/><sound tempo="90"/>`, c4w())), []musicxml.Entry{loss(measureSound, m1("0"), musicxml.ReasonOtherTempoSamePosition, attr("tempo"))}, false},
		{"unselected sound combines residual attributes once", "sound", onePart(bar1(`<sound tempo="120"/><sound tempo="90" dynamics="60"/>`, c4w())), []musicxml.Entry{loss(measureSound, m1("0"), musicxml.ReasonOtherTempoSamePosition, attr("tempo"), attr("dynamics"))}, false},
		{"applied tempo excludes transferred tempo and offset", "sound", onePart(bar1(`<sound tempo="120" dynamics="60"><offset>0</offset></sound>`, c4w())), []musicxml.Entry{loss(measureSound, m1("0"), 0, attr("dynamics"))}, false},
		{"senza misura", "time", onePart(bar1(attributes(`<time><senza-misura/></time>`), c4w())), []musicxml.Entry{loss("attributes/time", m1("0"), 0, child("senza-misura"))}, false},
		{"time selector retained", "time", docTimeNumber(), []musicxml.Entry{loss("attributes/time", onStaff(m2("0"), 2), 0, child("beats"), child("beat-type"))}, false},
		{"time inside last measure", "time", onePart(bar1(c4("2", "half"), attributes(timeSig("3", "4")), c4("2", "half"))), []musicxml.Entry{loss("attributes/time", m1("1/2"), musicxml.ReasonNowhereToMove, child("beats"), child("beat-type"))}, false},
		{"time at end of last measure", "time", onePart(bar1(c4w(), attributes(timeSig("3", "4")))), []musicxml.Entry{loss("attributes/time", m1("1"), musicxml.ReasonNowhereToMove, child("beats"), child("beat-type"))}, false},
		{"moved time keeps conversion and residual order", "time", onePart(bar1(c4("2", "half"), attributes(`<time symbol="single-number"><beats>3</beats><beat-type>4</beat-type></time>`), c4("2", "half")), meas("2", c4("3", "half").withDots(1))), []musicxml.Entry{loss("attributes/time", m1("1/2"), 0, attr("symbol")), conv("attributes/time", musicxml.ConversionMeterMoved, m1("1/2"))}, false},
	}
	for _, anchored := range []bool{false, true} {
		prefix := func(element string) string {
			if !anchored {
				return ""
			}
			return `<bookmark id="mark" element="` + element + `" position="1"/>`
		}
		parts := func(real ...musicxml.Component) []musicxml.Component {
			if anchored {
				return real
			}
			return nil
		}
		for _, typ := range []string{"continue", "let-ring"} {
			cases = append(cases, specialCase{"tied " + typ + fmt.Sprint(anchored), "tied", onePart(bar1(prefix("tied"), c4w().withAttrs(` id="parent"`).withNotations(`<tied type="`+typ+`"/>`))), []musicxml.Entry{loss("notations/tied", v1("0"), 0, parts(attr("type"))...)}, anchored})
		}
		cases = append(cases,
			specialCase{"zero metronome" + fmt.Sprint(anchored), "metronome", onePart(bar1(prefix("metronome"), direction(metronome("", beatUnit("quarter"), perMinute("0"))), c4w())), []musicxml.Entry{loss(metronomeElement, m1("0"), musicxml.ReasonZeroTempo, parts(child("beat-unit"), child("per-minute"))...)}, anchored},
			specialCase{"late metronome without initial tempo" + fmt.Sprint(anchored), "metronome", onePart(bar1(c4w()), meas("2", prefix("metronome"), direction(metronome("", beatUnit("quarter"), perMinute("60"))), c4w())), []musicxml.Entry{loss(metronomeElement, m2("0"), musicxml.ReasonNoInitialTempo, parts(child("beat-unit"), child("per-minute"))...)}, anchored},
			specialCase{"unselected metronome" + fmt.Sprint(anchored), "metronome", onePart(bar1(tempoSound("120"), prefix("metronome"), direction(metronome("", beatUnit("quarter"), perMinute("90"))), c4w())), []musicxml.Entry{loss(metronomeElement, m1("0"), musicxml.ReasonOtherTempoSamePosition, parts(child("beat-unit"), child("per-minute"))...)}, anchored},
			specialCase{"unsupported lyric" + fmt.Sprint(anchored), "lyric", onePart(bar1(prefix("lyric"), c4w().withAttrs(` id="parent"`).withLyric("la"))), []musicxml.Entry{loss("note/lyric", v1("0"), 0, parts(child("syllabic"), child("text"))...)}, anchored},
			specialCase{"unresolved tie" + fmt.Sprint(anchored), "tie", onePart(bar1(prefix("tie"), c4w().withAttrs(` id="parent"`).withTie("start"))), []musicxml.Entry{loss("note/tie", v1("0"), musicxml.ReasonNoNextNote, parts(attr("type"))...)}, anchored},
			specialCase{"untransferred grace" + fmt.Sprint(anchored), "grace", onePart(bar1(prefix("grace"), c4("", "").asGrace(`<grace slash="yes"/>`).withAttrs(` id="parent"`), c4w())), []musicxml.Entry{loss("note/grace", v1("0"), musicxml.ReasonNoWrittenDuration, parts(attr("slash"))...)}, anchored},
			specialCase{"unapplied multiple rest" + fmt.Sprint(anchored), "multiple-rest", onePart(bar1(prefix("multiple-rest"), multipleRest("3"), mrest("4"))), []musicxml.Entry{loss("measure-style/multiple-rest", m1("0"), musicxml.ReasonNowhereToMove, parts(musicxml.Component{Text: true})...)}, anchored},
			specialCase{"applied multiple rest" + fmt.Sprint(anchored), "multiple-rest", onePart(bar1(prefix("multiple-rest"), multipleRest("2"), mrest("4")), meas("2", mrest("4"))), nil, anchored},
			specialCase{"applied tie" + fmt.Sprint(anchored), "tie", onePart(bar1(prefix("tie"), c4("2", "half").withTie("start"), c4("2", "half").withTie("stop"))), nil, anchored},
		)
	}
	for _, tc := range cases {
		for _, tw := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/timewise=%t/report=%t", tc.name, tw, report), func(t *testing.T) {
					t.Parallel()
					r := notationImport(t, tc.doc, tw, musicxml.WithReport(report))
					require.NotNil(t, r.Report)
					n := r.Notation
					if tc.anchor {
						s := notationStructure(t, n)
						anchor := notationRelation(t, s, notationID(t, n, "mark"), score.RelationAnchor)
						assert.Equal(t, score.ResolutionResolved, anchor.Resolution)
						require.Len(t, anchor.Targets, 1)
						source, found, err := n.Source(anchor.Targets[0])
						require.NoError(t, err)
						require.True(t, found)
						require.NotEmpty(t, source.Path)
						assert.Equal(t, tc.carrier, source.Path[len(source.Path)-1].Element)
					}
					if tc.carrier == "sound" || tc.carrier == "time" {
						assert.NotEmpty(t, notationSources(t, n, tc.carrier))
					}
					if report {
						assertEntries(t, tc.entries, r.Report)
						for _, entry := range r.Report.Entries() {
							assertCanonicalReportComponents(t, entry.Components)
						}
					} else {
						require.NotNil(t, r.Report)
						assertEntries(t, nil, r.Report)
					}
				})
			}
		}
	}
}

// These inputs already preserve the source chord membership independently of
// its unavailable musical projection. The empty chord marker is not a loss.
func assertNotationFirstChordPair(t *testing.T, r *musicxml.Result) {
	t.Helper()
	n := r.Notation
	notes := notationSources(t, n, "note")
	require.GreaterOrEqual(t, len(notes), 2)
	s := notationStructure(t, n)
	relation := notationRelation(t, s, notes[0].Node, score.RelationChord)
	assert.Equal(t, score.ResolutionResolved, relation.Resolution)
	assert.Equal(t, []score.StructureID{notes[1].Node}, relation.Targets)
	head := notationOccurrence(t, s, notes[0].Node)
	member := notationOccurrence(t, s, notes[1].Node)
	assert.Equal(t, head.Part, member.Part)
	for _, entry := range r.Report.ByElement(element("measure/note")) {
		assert.NotContains(t, entry.Components, child("chord"), "retained membership is not lost")
	}
}
