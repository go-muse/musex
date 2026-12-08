package musicxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Catalog expectations come from the accepted shapes/values tables, not a
// serialized importer response. Every grammar alternative is a direct case.
func TestPerformance17Catalog(t *testing.T) {
	t.Parallel()
	groups := []struct {
		family   string
		children []string
	}{
		{"dynamics", strings.Fields("p pp ppp pppp ppppp pppppp f ff fff ffff fffff ffffff mp mf sf sfp sfpp fp rf rfz sfz sffz fz n pf sfzp")},
		{"articulations", strings.Fields("accent staccato tenuto detached-legato staccatissimo spiccato stress unstress soft-accent")},
		{"technical", strings.Fields("up-bow down-bow open-string thumb-position double-tongue triple-tongue stopped snap-pizzicato fingernails brass-bend flip smear open half-muted golpe")},
		{"ornaments", strings.Fields("trill-mark turn delayed-turn inverted-turn delayed-inverted-turn vertical-turn inverted-vertical-turn shake mordent inverted-mordent schleifer haydn")},
	}
	for _, g := range groups {
		for _, kind := range g.children {
			t.Run(g.family+"/"+kind, func(t *testing.T) {
				t.Parallel()
				body := `<` + g.family + `><` + kind + `/></` + g.family + `>`
				for _, tw := range []bool{false, true} {
					r, d := perf17Read(t, onePart(perf17Bar(form15Note("a").withNotations(body))), tw)
					parent := perf17Only(t, d, g.family)
					child := perf17Only(t, d, kind)
					assert.Equal(t, g.family, child.Family)
					assert.Equal(t, parent.Node, child.Parent)
					assert.Contains(t, parent.Children, child.Node)
					assert.Equal(t, notationID(t, r.Notation, "a"), child.Note)
					assert.Equal(t, child.Note, child.Owner)
					if kind != "trill-mark" {
						tempo16Resolved(t, child.Reading)
					}
					assert.Nil(t, func() *musicxml.PerformanceValue {
						for _, f := range child.Fields {
							if f.Role == "note-on-velocity" {
								return f.Value
							}
						}
						return nil
					}())
					perf17CheckIdentity(t, r.Notation, d)
				}
			})
		}
	}
}
func TestPerformance17StructuredAndOpenAlternatives(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		family, body string
		kinds        []string
	}{
		{"articulations", `<strong-accent type="down"/><scoop line-shape="curved" line-type="dashed" line-length="long"/><plop/><doit/><falloff/><breath-mark/><caesura/>`, strings.Fields("strong-accent scoop plop doit falloff breath-mark caesura")},
		{"ornaments", `<turn slash="yes" start-note="below" trill-step="half" two-note-turn="whole" accelerate="yes" beats="2.5" second-beat="30" last-beat="80"/><accidental-mark smufl="accidentalSharp" parentheses="yes" bracket="no" size="cue">sharp</accidental-mark><wavy-line type="continue" number="2" smufl="wiggleTrill"/><tremolo type="unmeasured">0</tremolo>`, strings.Fields("turn accidental-mark wavy-line tremolo")},
		{"technical", `<harmonic><natural/><touching-pitch/></harmonic><fingering substitution="yes" alternate="no">thumb</fingering><pluck>p</pluck><fret>2</fret><string>1</string><hammer-on type="start"/><pull-off type="start">P</pull-off><bend shape="angled" accelerate="yes" beats="2.5" first-beat="10" last-beat="90"><bend-alter>-0.5</bend-alter><pre-bend/><with-bar>bar</with-bar></bend><bend><bend-alter>-1</bend-alter><release offset="2"/></bend><tap hand="left"/><heel substitution="yes"/><toe/><hole><hole-type>covered</hole-type><hole-closed location="left">half</hole-closed><hole-shape>oval</hole-shape></hole><arrow smufl="arrowBlackUp"><arrow-direction>up</arrow-direction><arrow-style>filled</arrow-style><arrowhead/></arrow><arrow><circular-arrow>clockwise</circular-arrow></arrow><handbell>echo</handbell><harmon-mute><harmon-closed location="right">half</harmon-closed></harmon-mute>`, strings.Fields("harmonic natural touching-pitch fingering pluck fret string hammer-on pull-off bend bend-alter pre-bend with-bar release tap heel toe hole hole-type hole-closed hole-shape arrow arrow-direction arrow-style arrowhead circular-arrow handbell harmon-mute harmon-closed")},
	} {
		t.Run(tc.family, func(t *testing.T) {
			t.Parallel()
			r, d := perf17Read(t, onePart(perf17Bar(form15Note("a").withNotations(`<`+tc.family+`>`+tc.body+`</`+tc.family+`>`))), false)
			for _, kind := range tc.kinds {
				rows := perf17Kinds(d, kind)
				require.NotEmpty(t, rows, kind)
				for _, v := range rows {
					assert.Equal(t, tc.family, v.Family)
					assert.Equal(t, notationID(t, r.Notation, "a"), v.Owner)
				}
			}
			perf17CheckIdentity(t, r.Notation, d)
		})
	}
	for _, family := range []string{"dynamics", "articulations", "ornaments", "technical"} {
		t.Run("open/"+family, func(t *testing.T) {
			t.Parallel()
			kind := map[string]string{"dynamics": "other-dynamics", "articulations": "other-articulation", "ornaments": "other-ornament", "technical": "other-technical"}[family]
			for _, text := range []string{"", "author technique"} {
				_, d := perf17Read(t, onePart(perf17Bar(form15Note("a").withNotations(`<`+family+`><`+kind+` smufl="customGlyph">`+text+`</`+kind+`></`+family+`>`))), false)
				v := perf17Only(t, d, kind)
				f := perf17Field(t, v, "#text")
				require.NotNil(t, f.Raw)
				assert.Equal(t, text, f.Raw.Text)
				perf17Text(t, f.Value, "text", text)
				assert.Equal(t, "sign-text", f.Role)
				glyph := perf17Field(t, v, "@smufl")
				assert.Equal(t, "glyph", glyph.Role)
				require.NotNil(t, glyph.Value)
				assert.Equal(t, "customGlyph", glyph.Value.Text)
				perf17Status(t, v.Effect, score.ResolutionUnavailable, "performance-effect-unspecified")
			}
		})
	}
}
func TestPerformance17DirectionAndPlaybackCatalog(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ kind, body string }{
		{"harp-pedals", `<pedal-tuning><pedal-step>D</pedal-step><pedal-alter>-0.5</pedal-alter></pedal-tuning><pedal-tuning><pedal-step>C</pedal-step><pedal-alter>0</pedal-alter></pedal-tuning>`},
		{"damp", ""}, {"damp-all", ""}, {"string-mute", `@type="on"`},
		{"principal-voice", `@type="start" symbol="Hauptstimme"`},
		{"accordion-registration", `<accordion-high/><accordion-middle>3</accordion-middle><accordion-low/>`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()
			body := `<` + tc.kind + `>` + tc.body + `</` + tc.kind + `>`
			if strings.HasPrefix(tc.body, "@") {
				body = `<` + tc.kind + ` ` + tc.body[1:] + `/>`
			}
			_, d := perf17Read(t, onePart(perf17Bar(perf17Direction(body), form15Note("a"))), false)
			v := perf17Only(t, d, tc.kind)
			assert.Equal(t, tc.kind, v.Family)
			tempo16Resolved(t, v.Reading)
		})
	}
	for _, tc := range []struct{ kind, body string }{
		{"glass", "wind chimes"}, {"metal", "triangle"}, {"wood", "wood block"}, {"pitched", "xylophone"}, {"membrane", "snare drum"}, {"effect", "siren"}, {"timpani", ""}, {"beater", "hand"}, {"stick", `<stick-type>yarn</stick-type><stick-material>soft</stick-material>`}, {"stick-location", "rim"}, {"other-percussion", "author"},
	} {
		t.Run("percussion/"+tc.kind, func(t *testing.T) {
			t.Parallel()
			_, d := perf17Read(t, onePart(perf17Bar(perf17Direction(`<percussion><`+tc.kind+`>`+tc.body+`</`+tc.kind+`></percussion>`), form15Note("a"))), false)
			v := perf17Only(t, d, tc.kind)
			assert.Equal(t, "percussion", v.Family)
			tempo16Resolved(t, v.Reading)
		})
	}
	fixture := onePart(perf17Bar(`<sound dynamics="50"><play><ipa>ɑ</ipa><mute>cup</mute><semi-pitched>high</semi-pitched><other-play type="author">custom</other-play></play><swing><first>2</first><second>1</second><swing-style>laid back</swing-style></swing></sound>`, perf17Note("a", "", `<play><ipa/></play><listen><assess type="no"/><wait/><other-listen type="author">note</other-listen></listen>`), `<listening><sync type="tempo" latency="25"/><other-listening type="author">state</other-listening><offset>0</offset></listening>`))
	r, d := perf17Read(t, fixture, false)
	for _, kind := range strings.Fields("sound play ipa mute semi-pitched other-play swing first second swing-style listen assess wait other-listen listening sync other-listening") {
		assert.NotEmpty(t, perf17Kinds(d, kind), kind)
	}
	perf17CheckIdentity(t, r.Notation, d)
	assert.Equal(t, "eighth", perf17Field(t, perf17Only(t, d, "swing"), "$swing").Value.Swing.Type)
}
func TestPerformance17EmptyContainersAndRepeatedOccurrences(t *testing.T) {
	t.Parallel()
	for _, family := range []string{"dynamics", "articulations", "ornaments", "technical"} {
		t.Run(family, func(t *testing.T) {
			t.Parallel()
			_, d := perf17Read(t, onePart(perf17Bar(form15Note("a").withNotations(strings.Repeat(`<`+family+`/>`, 2)))), false)
			rows := perf17Kinds(d, family)
			require.Len(t, rows, 2)
			assert.NotEqual(t, rows[0].Node, rows[1].Node)
			assert.Empty(t, rows[0].Children)
			assert.Empty(t, rows[1].Children)
		})
	}
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := perf17Read(t, onePart(perf17Bar(perf17Note("a", ` dynamics="0" pizzicato="no"`, `<notations><technical><pluck>p</pluck></technical></notations><play/>`), form15Note("b"))), tw)
			note := perf17Only(t, d, "note")
			assert.Equal(t, notationID(t, r.Notation, "a"), note.Node)
			// The play container is a direct child; notations/technical is indirect.
			play := perf17Only(t, d, "play")
			assert.Contains(t, note.Children, play.Node)
			assert.NotContains(t, note.Children, perf17Only(t, d, "technical").Node)
			require.NotNil(t, perf17Field(t, note, "@dynamics").Raw)
			perf17Number(t, perf17Field(t, note, "@dynamics").Value, 0, 1, "midi1-velocity")
			perf17Flag(t, perf17Field(t, note, "@pizzicato").Value, false)
		})
	}
}
