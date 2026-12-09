package musicxml_test

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthored18EditorialCarriersRetainExactOwner(t *testing.T) {
	t.Parallel()
	ed := `<footnote>same</footnote><level>same</level>`
	note := authored18Note("note", "1", "1", authored18Lyric("", `<text>la</text>`+ed)).withNotations(ed + `<other-notation type="single">custom</other-notation>`).String()
	note = strings.Replace(note, "<voice>", ed+"<voice>", 1)
	f := onePart(meas("1", attributes(ed, divisions("4"), timeSig("4", "4")),
		authored18Harmony(`<root><root-step>C</root-step></root><kind>major</kind>`+ed),
		`<figured-bass><figure><figure-number>7</figure-number>`+ed+`</figure>`+ed+`</figured-bass>`,
		`<direction><direction-type><words>instruction</words></direction-type>`+ed+`</direction>`,
		note, `<backup><duration>4</duration>`+ed+`</backup>`,
		`<forward><duration>4</duration>`+ed+`<voice>1</voice></forward>`,
		`<barline><bar-style>regular</bar-style>`+ed+`</barline>`))
	f.partList = `<part-group type="start" number="1">` + ed + `</part-group>` + scorePart("P1", "Part") + `<part-group type="stop" number="1"/>`
	r, d := authored18Read(t, f, false)
	for _, kind := range []string{"footnote", "level"} {
		rows := authored18Kinds(d, kind)
		require.Len(t, rows, 12)
		owners := map[score.StructureID]bool{}
		kinds := map[string]bool{}
		for _, v := range rows {
			assert.Equal(t, "editorial", v.Family)
			assert.Equal(t, v.Parent, v.Owner)
			assert.False(t, owners[v.Owner])
			owners[v.Owner] = true
			s, found, e := r.Notation.Source(v.Owner)
			require.NoError(t, e)
			require.True(t, found)
			kinds[s.Path[len(s.Path)-1].Element] = true
			authored18Text(t, authored18Field(t, v, "#text"), "text", "same", "explicit")
		}
		for _, owner := range []string{"attributes", "backup", "forward", "barline", "direction", "figure", "figured-bass", "harmony", "lyric", "notations", "note", "part-group"} {
			assert.True(t, kinds[owner], owner)
		}
	}
	levels := authored18Links(d, "editorial-level")
	require.Len(t, levels, 12)
	for _, l := range levels {
		tempo16Resolved(t, l.Reading)
		assert.Nil(t, l.Scope, "editorial status is not a whole-part musical scope")
		assert.Nil(t, l.Line)
		assert.Nil(t, l.Number)
		assert.Equal(t, l.Key, l.Start)
		assert.Equal(t, l.Key, l.Stop)
		assert.Equal(t, []score.StructureID{l.Key}, l.Markers)
		assert.Equal(t, l.Markers, l.Members)
	}
	authored18Identity(t, r.Notation, d)
}

func TestAuthored18EditorialStartStopAndReferenceNeverDisableParent(t *testing.T) {
	t.Parallel()
	note := authored18Note("n", "1", "1", "").String()
	note = strings.Replace(note, "<voice>", `<footnote>fn</footnote><level type="start" reference="yes">ed</level><voice>`, 1)
	_, d := authored18Read(t, onePart(authored18Bar("1", attributes(`<footnote>fn</footnote><level type="stop">ed</level>`), note)), false)
	ls := authored18Links(d, "editorial-level")
	require.Len(t, ls, 2)
	for _, l := range ls {
		assert.Len(t, l.Markers, 1)
		assert.Nil(t, l.Scope)
		perf17Status(t, l.Reading, score.ResolutionUnavailable, "authored-editorial-pairing-unspecified")
	}
}

func TestAuthored18OpenTextOrderAndExistingTempoShareSource(t *testing.T) {
	t.Parallel()
	f := onePart(authored18Bar("1", authored18Direction(`<words>senza</words><symbol>keyboardPedalPed</symbol><words>sim.</words>`),
		authored18Direction(`<rehearsal>A</rehearsal><rehearsal>A</rehearsal>`),
		authored18Direction(`<words>Allegro</words>`),
		authored18Direction(`<words>an Allegro word inside prose</words>`),
		authored18Note("n", "1", "1", "")))
	r, d := authored18Read(t, f, false)
	words := authored18Kinds(d, "words")
	require.Len(t, words, 4)
	symbol := authored18Only(t, d, "symbol")
	assert.Equal(t, words[0].Owner, symbol.Owner)
	assert.Equal(t, words[1].Owner, symbol.Owner)
	assert.Contains(t, authored18Field(t, symbol, "#text").Value.Text, "keyboardPedalPed")
	rehearsal := authored18Kinds(d, "rehearsal")
	require.Len(t, rehearsal, 2)
	assert.NotEqual(t, rehearsal[0].Node, rehearsal[1].Node)
	assert.Contains(t, words[2].Existing, "TempoReading")
	tr, err := r.Notation.TempoReading(words[2].Node)
	require.NoError(t, err)
	assert.Equal(t, words[2].Node, tr.Node)
	// Unrecognized prose may have an unavailable tempo reading; the authored
	// field still retains every character and creates no playback declaration.
	authored18Text(t, authored18Field(t, words[3], "#text"), "text", "an Allegro word inside prose", "explicit")
	perf, err := r.Notation.PerformanceNotation(notationID(t, r.Notation, "P1"))
	require.NoError(t, err)
	for _, decl := range perf.Declarations {
		assert.NotEqual(t, symbol.Node, decl.Node)
	}
	var mixed []score.StructureID
	for _, decl := range d.Declarations {
		if decl.Owner == symbol.Owner {
			mixed = append(mixed, decl.Node)
		}
	}
	assert.Equal(t, []score.StructureID{words[0].Node, symbol.Node, words[1].Node}, mixed)
}

func TestAuthored18VisitApplicationsAndThreeValuedConditions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, noteTime, lyricTime string
		want                      []*bool
	}{
		{"second pass", "", "2", []*bool{new(false), new(true)}},
		{"unknown predicate", "", "bad", []*bool{nil, nil}},
		{"false dominates unknown", "2", "bad", []*bool{new(false), nil}},
		{"unconditional hidden", "", "", []*bool{new(true), new(true)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			attrs := ` print-object="no"`
			if tc.lyricTime != "" {
				attrs += ` time-only="` + tc.lyricTime + `"`
			}
			note := authored18Note("n", "1", "1", authored18Lyric(attrs, `<text>la</text><level reference="yes">editor</level>`))
			if tc.noteTime != "" {
				note = note.withAttrs(` time-only="` + tc.noteTime + `"`)
			}
			f := onePart(form15Bar("1", form15Forward(), note, form15Backward(` times="2"`)))
			r, d := authored18Read(t, f, false)
			p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			require.Len(t, local.Notes, 2)
			original, err := r.Notation.AuthoredNotation(0)
			require.NoError(t, err)
			var appNodes []score.StructureID
			for i, noteVisit := range local.Notes {
				v, err := p.AuthoredForVisit(noteVisit.ID)
				require.NoError(t, err)
				assert.Equal(t, noteVisit.ID, v.Visit)
				assert.Equal(t, noteVisit.Step, v.Step)
				assert.Equal(t, noteVisit.Note, v.Note)
				require.NotEmpty(t, v.Applications)
				var nodes []score.StructureID
				for _, app := range v.Applications {
					nodes = append(nodes, app.Node)
					assert.Equal(t, v.Note, app.Note)
					assert.Equal(t, tc.want[i], app.Active)
					if tc.want[i] == nil {
						perf17Status(t, app.Reading, score.ResolutionUnavailable, "authored-pass-unavailable")
					} else {
						tempo16Resolved(t, app.Reading)
					}
					seen := map[score.StructureID]bool{}
					for _, c := range app.Conditions {
						assert.False(t, seen[c.Carrier])
						seen[c.Carrier] = true
					}
				}
				if i == 0 {
					appNodes = nodes
				} else {
					assert.Equal(t, appNodes, nodes)
				}
				copyDTO, err := p.AuthoredForVisit(noteVisit.ID)
				require.NoError(t, err)
				mutateNotationDTO(reflect.ValueOf(&copyDTO))
				again, err := p.AuthoredForVisit(noteVisit.ID)
				require.NoError(t, err)
				assert.Equal(t, v, again)
			}
			after, err := r.Notation.AuthoredNotation(0)
			require.NoError(t, err)
			assert.Equal(t, original, after)
			assert.Equal(t, d, after)
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					for _, nv := range local.Notes {
						v, e := p.AuthoredForVisit(nv.ID)
						assert.NoError(t, e)
						assert.Equal(t, nv.Note, v.Note)
					}
				})
			}
			wg.Wait()
		})
	}
}

func TestAuthored18EntrypointsRetainEquivalentReadings(t *testing.T) {
	t.Parallel()
	f := authored18RichFixture()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			xml := f.partwise()
			if tw {
				xml = f.timewise()
			}
			doc := decodeText(t, xml)
			base, err := musicxml.Import(doc)
			require.NoError(t, err)
			want, err := base.Notation.AuthoredNotation(0)
			require.NoError(t, err)
			for _, tc := range []struct {
				name string
				call func() (*musicxml.Result, error)
			}{
				{"XML", func() (*musicxml.Result, error) { return musicxml.ImportXML(strings.NewReader(xml)) }},
				{"MXL", func() (*musicxml.Result, error) { return musicxml.ImportMXL(bytes.NewReader(mxlBytes(t, doc))) }},
				{"XML file", func() (*musicxml.Result, error) {
					return musicxml.ImportFile(writeFile(t, "authored.musicxml", []byte(xml)))
				}},
				{"MXL file", func() (*musicxml.Result, error) {
					return musicxml.ImportFile(writeFile(t, "authored.mxl", mxlBytes(t, doc)))
				}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					r, e := tc.call()
					require.NoError(t, e)
					d, e := r.Notation.AuthoredNotation(0)
					require.NoError(t, e)
					assert.Equal(t, want, d)
					assert.True(t, base.Notation.Equal(r.Notation))
				})
			}
			assert.Len(t, want.Harmonies, 1)
			assert.Len(t, want.Lyrics, 2)
			assert.Len(t, want.Basses, 2)
		})
	}
}

func TestAuthored18ReportRetainsUnknownAuthoredMeaningAndOneRealResidual(t *testing.T) {
	t.Parallel()
	f := onePart(authored18Bar("1", attributes(`<directive>Untransferred directive</directive>`), authored18Direction(`<other-direction smufl="customGlyph">open command?</other-direction><words>arbitrary prose</words>`), authored18Note("n", "1", "1", `<lyric><text>la</text><extend/></lyric>`)))
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := authored18Read(t, f, tw)
			assertEntries(t, []musicxml.Entry{loss("attributes/directive", m1("0"), 0, musicxml.Component{Text: true})}, r.Report)
			authored18RetainedTexts(t, r.Notation, "words", "arbitrary prose")
			authored18RetainedTexts(t, r.Notation, "other-direction", "open command?")
			authored18RetainedTexts(t, r.Notation, "lyric", "la")
			for _, path := range []string{"direction-type/other-direction", "direction-type/words", "note/lyric", "lyric/extend"} {
				for _, entry := range r.Report.ByElement(element(path)) {
					assert.NotEqual(t, musicxml.EntryLoss, entry.Kind)
				}
			}
			off, without := authored18Read(t, f, tw, musicxml.WithReport(false))
			assert.Empty(t, off.Report.Entries())
			assert.Equal(t, d, without)
			assert.True(t, r.Notation.Equal(off.Notation))
		})
	}
}
