package musicxml_test

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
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
	tempos, err := r.Notation.Tempos(notationID(t, r.Notation, "P1"))
	require.NoError(t, err)
	require.Len(t, tempos.Declarations, 1, "an Allegro phrase is not a tempo command")
	assert.Equal(t, words[2].Node, tempos.Declarations[0].Node)
	require.Len(t, tempos.Readings, 1)
	assert.Equal(t, words[2].Node, tempos.Readings[0].Node)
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
			note := authored18Note("n", "1", "1", authored18Lyric(attrs, `<text>la</text><level reference="yes">editor</level>`)).withNotations(`<other-notation type="single">independent</other-notation>`)
			if tc.noteTime != "" {
				note = note.withAttrs(` time-only="` + tc.noteTime + `"`)
			}
			rawNote := strings.Replace(note.String(), "<voice>", `<footnote>note fn</footnote><level>note ed</level><voice>`, 1)
			f := onePart(form15Bar("1", form15Forward(), authored18BasicHarmony(""),
				authored18Direction(`<words>source only</words>`),
				`<figured-bass><figure><figure-number>7</figure-number></figure></figured-bass>`, rawNote, form15Backward(` times="2"`)))
			r, d := authored18Read(t, f, false)
			sourceBefore, err := r.Notation.Sources()
			require.NoError(t, err)
			problemsBefore, err := r.Notation.Problems()
			require.NoError(t, err)
			p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			require.Len(t, local.Notes, 2)
			form, err := r.Notation.Form(notationID(t, r.Notation, "P1"))
			require.NoError(t, err)
			nc, lc := form15Condition(t, form, "note"), form15Condition(t, form, "lyric")
			noteID := notationID(t, r.Notation, "n")
			lyric := authored18LyricFor(t, r.Notation, d, "n", 0)
			assert.Equal(t, noteID, nc.Node)
			assert.Equal(t, noteID, nc.Owner)
			assert.Equal(t, "play-note", nc.Scope)
			assert.Equal(t, lyric.Node, lc.Node)
			assert.Equal(t, noteID, lc.Owner)
			assert.Equal(t, "sing-lyric", lc.Scope)
			for _, c := range []struct {
				condition musicxml.PassCondition
				raw       string
			}{{nc, tc.noteTime}, {lc, tc.lyricTime}} {
				if c.raw == "" {
					assert.Nil(t, c.condition.Raw)
					assert.Empty(t, c.condition.Passes)
					tempo16Resolved(t, c.condition.Reading)
				} else {
					assert.Equal(t, new(c.raw), c.condition.Raw)
					if c.raw == "2" {
						assert.Equal(t, []uint64{2}, c.condition.Passes)
						tempo16Resolved(t, c.condition.Reading)
					} else {
						assert.Empty(t, c.condition.Passes)
						perf17Status(t, c.condition.Reading, score.ResolutionUnavailable, "form-condition-invalid")
					}
				}
			}
			footnote := notationSources(t, r.Notation, "footnote")
			levels := notationSources(t, r.Notation, "level")
			others := notationSources(t, r.Notation, "other-notation")
			texts := notationSources(t, r.Notation, "text")
			require.Len(t, footnote, 1)
			require.Len(t, levels, 2)
			require.Len(t, others, 1)
			require.Len(t, texts, 1)
			expected := []score.StructureID{footnote[0].Node, levels[0].Node, others[0].Node, lyric.Node, texts[0].Node, levels[1].Node}
			for i, nv := range local.Notes {
				v, e := p.AuthoredForVisit(nv.ID)
				require.NoError(t, e)
				assert.Equal(t, nv.ID, v.Visit)
				assert.Equal(t, nv.Step, v.Step)
				assert.Equal(t, noteID, v.Note)
				require.Len(t, v.Applications, len(expected))
				require.NotNil(t, nv.Condition.Pass)
				assert.Equal(t, new(uint64(i+1)), nv.Condition.Pass)
				var lyricEvaluations []musicxml.PassEvaluation
				for _, cv := range local.Conditions {
					if cv.Step == nv.Step && cv.Evaluation.Carrier == lyric.Node {
						lyricEvaluations = append(lyricEvaluations, cv.Evaluation)
					}
				}
				require.Len(t, lyricEvaluations, 1)
				le := lyricEvaluations[0]
				assert.Equal(t, nv.Condition.Scope, le.Scope)
				assert.Equal(t, nv.Condition.Pass, le.Pass)
				assert.Equal(t, nv.Condition.Basis, le.Basis)
				if tc.lyricTime == "bad" {
					assert.Nil(t, le.Matches)
				} else {
					assert.Equal(t, new(tc.lyricTime == "" || i == 1), le.Matches)
				}
				assert.Equal(t, tc.want[i], le.Active)
				for j, app := range v.Applications {
					decl := authored18Decl(t, r.Notation, expected[j])
					assert.Equal(t, expected[j], app.Node)
					owner := noteID
					if j >= 3 {
						owner = lyric.Node
					}
					assert.Equal(t, owner, decl.Owner)
					assert.Equal(t, owner, app.Owner)
					assert.Equal(t, noteID, app.Note)
					wantConditions := []musicxml.PassEvaluation{nv.Condition}
					sourceConditions := []musicxml.PassCondition{nc}
					active := nv.Condition.Active
					if j >= 3 {
						wantConditions = append(wantConditions, le)
						sourceConditions = append(sourceConditions, lc)
						active = tc.want[i]
					}
					assert.Equal(t, sourceConditions, decl.Conditions)
					assert.Equal(t, wantConditions, app.Conditions)
					assert.Equal(t, active, app.Active)
					if active == nil {
						perf17Status(t, app.Reading, score.ResolutionUnavailable, "authored-pass-unavailable")
					} else {
						tempo16Resolved(t, app.Reading)
					}
					// false AND unknown must retain the separate unknown lyric predicate.
					if tc.name == "false dominates unknown" && i == 0 && j >= 3 {
						require.Len(t, app.Conditions, 2)
						assert.Equal(t, new(false), app.Conditions[0].Active)
						assert.Nil(t, app.Conditions[1].Matches)
						assert.NotEqual(t, score.ResolutionResolved, app.Conditions[1].Reading.Resolution)
					}
				}
				copyDTO, e := p.AuthoredForVisit(nv.ID)
				require.NoError(t, e)
				mutateNotationDTO(reflect.ValueOf(&copyDTO))
				again, e := p.AuthoredForVisit(nv.ID)
				require.NoError(t, e)
				assert.Equal(t, v, again)
			}
			after, err := r.Notation.AuthoredNotation(0)
			require.NoError(t, err)
			assert.Equal(t, d, after)
			afterPerformance, err := p.Data()
			require.NoError(t, err)
			assert.Equal(t, pd, afterPerformance)
			sources, err := r.Notation.Sources()
			require.NoError(t, err)
			assert.Equal(t, sourceBefore, sources)
			problemsAfter, err := r.Notation.Problems()
			require.NoError(t, err)
			assert.Equal(t, problemsBefore, problemsAfter)
			for _, decl := range d.Declarations {
				source, found, e := r.Notation.Source(decl.Node)
				require.NoError(t, e)
				require.True(t, found)
				assert.Contains(t, sources, source)
				assert.Equal(t, decl, authored18Decl(t, r.Notation, decl.Node))
			}
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					for _, nv := range local.Notes {
						v, e := p.AuthoredForVisit(nv.ID)
						assert.NoError(t, e)
						assert.Equal(t, noteID, v.Note)
						assert.Len(t, v.Applications, len(expected))
					}
				})
			}
			wg.Wait()
		})
	}
}

func authored18RichExpectations(t *testing.T, n *musicxml.Notation, d musicxml.AuthoredNotationData) {
	t.Helper()
	require.Len(t, d.Declarations, 25)
	require.Len(t, d.Roots, 7)
	require.Len(t, d.Harmonies, 1)
	require.Len(t, d.Lyrics, 2)
	require.Len(t, d.Basses, 2)
	part := notationID(t, n, "P1")
	h := d.Harmonies[0]
	assert.Equal(t, notationID(t, n, "h"), h.Node)
	require.Len(t, h.Groups, 1)
	group := h.Groups[0]
	assert.Equal(t, "root", group.Form)
	root := authored18Children(t, n, group.Root, "root-step")
	authored18Text(t, authored18Field(t, authored18Decl(t, n, root[0]), "#text"), "token", "C", "explicit")
	authored18Text(t, authored18Field(t, authored18Decl(t, n, group.Kind), "#text"), "token", "major", "explicit")
	assert.Equal(t, []score.StructureID{group.Root, group.Kind}, group.Members)
	for i, note := range []string{"a", "b"} {
		id := notationID(t, n, note)
		lyric := d.Lyrics[i]
		assert.Equal(t, id, lyric.Note)
		assert.Equal(t, musicxml.AuthoredLine{Number: new("01"), Name: new("verse")}, lyric.Line)
		require.Len(t, lyric.Syllables, 1)
		assert.Equal(t, []string{"A", "B"}[i], lyric.Syllables[0].Text)
		assert.Equal(t, new([]string{"begin", "end"}[i]), lyric.Syllables[0].Type)
		decl := authored18Decl(t, n, lyric.Node)
		assert.Equal(t, lyric.Node, decl.Owner)
		assert.Equal(t, part, decl.Part)
		assert.Equal(t, id, decl.Note)
		require.NotNil(t, decl.Position.Boundary)
		tempo16Fraction(t, decl.Position.Boundary.Offset, i, 4)
		bass := d.Basses[i]
		assert.Equal(t, id, bass.Target)
		tempo16Resolved(t, bass.TargetReading)
		require.NotNil(t, bass.TargetOccurrence)
		assert.Equal(t, part, bass.TargetOccurrence.Part)
		assert.Equal(t, id, bass.TargetOccurrence.Node)
		bd := authored18Decl(t, n, bass.Node)
		assert.Zero(t, bd.Note)
		assert.Equal(t, bass.Node, bd.Owner)
		require.NotNil(t, bd.Position.Source)
		require.NotNil(t, bd.Position.Boundary)
		assert.True(t, bd.Position.Source.Offset.Equal(fraction.MustNew(i, 4)))
		tempo16Fraction(t, bd.Position.Boundary.Offset, i, 4)
	}
	tempo16Fraction(t, d.Basses[0].Duration, 1, 8)
	assert.Nil(t, d.Basses[1].Duration)
	for _, kind := range []string{"lyric-word", "lyric-extend", "figure-extend", "editorial-level"} {
		links := authored18Links(d, kind)
		require.Len(t, links, 1, kind)
		tempo16Resolved(t, links[0].Reading)
		assert.Equal(t, part, links[0].Part)
		if kind == "editorial-level" {
			assert.Len(t, links[0].Markers, 1)
			assert.Nil(t, links[0].Scope)
		} else {
			assert.Len(t, links[0].Markers, 2)
			require.NotNil(t, links[0].Scope)
			assert.Equal(t, part, links[0].Scope.Part)
			assert.Zero(t, links[0].Scope.Staff)
		}
	}
	require.Len(t, d.Links, 4)
	words := authored18Kinds(d, "words")
	require.Len(t, words, 2)
	for i, word := range words {
		authored18Text(t, authored18Field(t, word, "#text"), "text", []string{"x", "y"}[i], "explicit")
		require.NotNil(t, word.Position.Boundary)
		tempo16Fraction(t, word.Position.Boundary.Offset, 1, 2)
	}
	authored18Identity(t, n, d)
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
			authored18RichExpectations(t, base.Notation, want)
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
					authored18RichExpectations(t, r.Notation, d)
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
	f := onePart(meas("1", attributes(divisions("4"), timeSig("1", "4")), attributes(`<directive>Untransferred directive</directive>`), authored18Direction(`<other-direction smufl="customGlyph">open command?</other-direction><words>arbitrary prose</words>`), authored18Note("n", "1", "1", `<lyric><text>la</text><extend/></lyric>`)))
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
