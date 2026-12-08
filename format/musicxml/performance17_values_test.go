package musicxml_test

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance17UnitsAndPresence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, xml, kind, field, schema, role, unit string
		num, den                                   int
	}{
		{"velocity forte50", `<sound dynamics="50"/>`, "sound", "@dynamics", "non-negative-decimal", "note-on-velocity", "midi1-velocity", 45, 1},
		{"velocity over byte", `<sound dynamics="200"/>`, "sound", "@dynamics", "non-negative-decimal", "note-on-velocity", "midi1-velocity", 180, 1},
		{"short decimal", `<sound dynamics="0.1"/>`, "sound", "@dynamics", "non-negative-decimal", "note-on-velocity", "midi1-velocity", 9, 100},
		{"damper no", `<sound damper-pedal="no"/>`, "sound", "@damper-pedal", "yes-no-number", "pedal-degree", "percent", 0, 1},
		{"soft half", `<sound soft-pedal="50"/>`, "sound", "@soft-pedal", "yes-no-number", "pedal-degree", "percent", 50, 1},
		{"sostenuto yes", `<sound sostenuto-pedal="yes"/>`, "sound", "@sostenuto-pedal", "yes-no-number", "pedal-degree", "percent", 100, 1},
		{"sound divisions", `<sound divisions="8"/>`, "sound", "@divisions", "divisions", "divisions", "divisions-per-quarter", 8, 1},
		{"latency", `<listening><sync type="tempo" latency="25"/></listening>`, "sync", "@latency", "milliseconds", "sync-latency", "seconds", 1, 40},
		{"latency zero", `<listening><sync type="tempo" latency="0"/></listening>`, "sync", "@latency", "milliseconds", "sync-latency", "seconds", 0, 1},
		{"pan", `<sound pan="-90"/>`, "sound", "@pan", "rotation-degrees", "pan", "degrees", -90, 1},
		{"elevation", `<sound elevation="90"/>`, "sound", "@elevation", "rotation-degrees", "elevation", "degrees", 90, 1},
		{"MIDI channel volume", `<sound><midi-instrument id="I1"><volume>50</volume></midi-instrument></sound>`, "volume", "#text", "percent", "channel-volume", "percent-of-channel-maximum", 50, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := onePart(perf17Bar(tc.xml, form15Note("a")))
			f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"))}
			_, d := perf17Read(t, f, false)
			v := perf17Field(t, perf17Only(t, d, tc.kind), tc.field)
			assert.Equal(t, tc.schema, v.SchemaType)
			assert.Equal(t, tc.role, v.Role)
			assert.Equal(t, "explicit", v.Basis)
			require.NotNil(t, v.Raw)
			tempo16Resolved(t, v.Reading)
			perf17Number(t, v.Value, tc.num, tc.den, tc.unit)
		})
	}
	r, d := perf17Read(t, onePart(perf17Bar(perf17Note("a", ` dynamics="50" end-dynamics="100" attack="-1" release="2" pizzicato="yes"`, ""))), false)
	n := perf17Only(t, d, "note")
	assert.Equal(t, notationID(t, r.Notation, "a"), n.Note)
	assert.Equal(t, "note-off-velocity", perf17Field(t, n, "@end-dynamics").Role)
	perf17Number(t, perf17Field(t, n, "@end-dynamics").Value, 90, 1, "midi1-velocity")
	perf17Number(t, perf17Field(t, n, "@attack").Value, -1, 1, "divisions")
	perf17Number(t, perf17Field(t, n, "@release").Value, 2, 1, "divisions")
}
func TestPerformance17DefaultsAndContextualFields(t *testing.T) {
	t.Parallel()
	_, d := perf17Read(t, onePart(perf17Bar(perf17Direction(`<wedge type="crescendo"/><pedal type="start"/>`), form15Note("a").withNotations(`<articulations><strong-accent/></articulations><ornaments><turn/><mordent/><trill-mark/><tremolo>3</tremolo><tremolo type="unmeasured">0</tremolo><tremolo type="single" smufl="customGlyph">1</tremolo></ornaments><technical><bend><bend-alter>1</bend-alter></bend><heel/><toe/><tap hand="left">T</tap><tap hand="right"/></technical>`))), false)
	for _, tc := range []struct {
		kind, field, basis, token string
		num, den                  int
		flag                      *bool
	}{
		{"strong-accent", "@type", "xsd-default", "up", 0, 0, nil},
		{"wedge", "@number", "text-default", "", 1, 1, nil},
		{"wedge", "@niente", "text-default", "", 0, 0, new(false)},
		{"wedge", "@line-type", "text-default", "solid", 0, 0, nil},
		{"turn", "@start-note", "text-default", "upper", 0, 0, nil},
		{"turn", "@trill-step", "text-default", "whole", 0, 0, nil},
		{"turn", "@two-note-turn", "text-default", "none", 0, 0, nil},
		{"turn", "@accelerate", "text-default", "", 0, 0, new(false)},
		{"turn", "@beats", "text-default", "", 4, 1, nil},
		{"turn", "@second-beat", "text-default", "", 25, 1, nil},
		{"turn", "@last-beat", "text-default", "", 75, 1, nil},
		{"turn", "@slash", "text-default", "", 0, 0, new(false)},
		{"mordent", "@start-note", "text-default", "main", 0, 0, nil},
		{"mordent", "@beats", "text-default", "", 3, 1, nil},
		{"mordent", "@second-beat", "text-default", "", 12, 1, nil},
		{"mordent", "@last-beat", "text-default", "", 24, 1, nil},
		{"mordent", "@long", "text-default", "", 0, 0, new(false)},
		{"bend", "@beats", "text-default", "", 4, 1, nil},
		{"bend", "@first-beat", "text-default", "", 25, 1, nil},
		{"bend", "@last-beat", "text-default", "", 75, 1, nil},
		{"bend", "@accelerate", "text-default", "", 0, 0, new(false)},
		{"heel", "@substitution", "text-default", "", 0, 0, new(false)},
		{"toe", "@substitution", "text-default", "", 0, 0, new(false)},
	} {
		t.Run(tc.kind+tc.field, func(t *testing.T) {
			f := perf17Field(t, perf17Only(t, d, tc.kind), tc.field)
			assert.Nil(t, f.Raw)
			assert.Equal(t, tc.basis, f.Basis)
			tempo16Resolved(t, f.Reading)
			require.NotNil(t, f.Value)
			if tc.token != "" {
				perf17Text(t, f.Value, "token", tc.token)
			}
			if tc.flag != nil {
				perf17Flag(t, f.Value, *tc.flag)
			}
			if tc.den != 0 {
				tempo16Fraction(t, f.Value.Number, tc.num, tc.den)
			}
		})
	}
	trill := perf17Only(t, d, "trill-mark")
	for _, name := range []string{"@start-note", "@beats", "@second-beat", "@last-beat"} {
		f := perf17Field(t, trill, name)
		assert.Nil(t, f.Raw)
		assert.Nil(t, f.Value)
		assert.Equal(t, "unavailable", f.Basis)
		perf17Status(t, f.Reading, score.ResolutionAmbiguous, "performance-default-conflict")
	}
	tempo16Resolved(t, perf17Field(t, trill, "@trill-step").Reading)
	trem := perf17Kinds(d, "tremolo")
	require.Len(t, trem, 3)
	assert.Equal(t, "xsd-default", perf17Field(t, trem[0], "@type").Basis)
	glyph := perf17Field(t, trem[1], "@smufl")
	assert.Nil(t, glyph.Raw)
	require.NotNil(t, glyph.Value)
	assert.Equal(t, "buzzRoll", glyph.Value.Text)
	glyph = perf17Field(t, trem[2], "@smufl")
	require.NotNil(t, glyph.Raw)
	assert.Nil(t, glyph.Value)
	assert.Equal(t, "performance-field-inapplicable", glyph.Reading.Reason)
	taps := perf17Kinds(d, "tap")
	require.Len(t, taps, 2)
	assert.Nil(t, perf17Field(t, taps[0], "@hand").Value)
	tempo16Resolved(t, perf17Field(t, taps[1], "@hand").Reading)
}
func TestPerformance17InvalidNumbersRetainRawAndIndependentFields(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ attr, value, reason string }{
		{"dynamics", "-1", "performance-number-range"}, {"damper-pedal", "-0.1", "performance-number-range"}, {"soft-pedal", "100.1", "performance-number-range"}, {"pan", "-180.1", "performance-number-range"}, {"elevation", "180.1", "performance-number-range"},
		{"dynamics", "1e100", "performance-number-unrepresentable"},
	} {
		t.Run(tc.attr+tc.value, func(t *testing.T) {
			t.Parallel()
			_, d := perf17Read(t, onePart(perf17Bar(fmt.Sprintf(`<sound %s="%s" pizzicato="yes"/>`, tc.attr, tc.value), form15Note("a"))), false)
			v := perf17Only(t, d, "sound")
			f := perf17Field(t, v, "@"+tc.attr)
			require.NotNil(t, f.Raw)
			assert.Nil(t, f.Value)
			assert.Equal(t, tc.reason, f.Reading.Reason)
			perf17Flag(t, perf17Field(t, v, "@pizzicato").Value, true)
		})
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		t.Run(fmt.Sprint(value), func(t *testing.T) {
			t.Parallel()
			doc := decodeText(t, onePart(perf17Bar(`<sound dynamics="50" pizzicato="yes"/>`, form15Note("a"))).partwise())
			pw, ok := mx.AsScorePartwise(doc)
			require.True(t, ok)
			changed := false
			for _, p := range pw.Part {
				for _, m := range p.Measure {
					for _, item := range m.Content {
						if item.Sound != nil {
							field := reflect.ValueOf(item.Sound).Elem().FieldByName("Dynamics")
							require.True(t, field.IsValid())
							if field.Kind() == reflect.Pointer {
								field = field.Elem()
							}
							require.True(t, field.CanSet())
							field.SetFloat(value)
							changed = true
						}
					}
				}
			}
			require.True(t, changed)
			r, e := musicxml.Import(doc)
			require.NoError(t, e)
			d, e := r.Notation.PerformanceNotation(notationID(t, r.Notation, "P1"))
			require.NoError(t, e)
			f := perf17Field(t, perf17Only(t, d, "sound"), "@dynamics")
			require.NotNil(t, f.Raw)
			assert.Nil(t, f.Value)
			assert.Equal(t, "performance-number-invalid", f.Reading.Reason)
		})
	}
}

func TestPerformance17IntegerAndDecimalFacets(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, kind, field, xml string
		values                 []string
		min, max               int
	}{
		{"number-level", "wavy-line", "@number", `<note><pitch><step>C</step><octave>4</octave></pitch><duration>4</duration><voice>1</voice><type>quarter</type><notations><ornaments><wavy-line type="start" number="%s"/></ornaments></notations></note>`, []string{"0", "1", "16", "17"}, 1, 16},
		{"tremolo-marks", "tremolo", "#text", `<note><pitch><step>C</step><octave>4</octave></pitch><duration>4</duration><voice>1</voice><type>quarter</type><notations><ornaments><tremolo>%s</tremolo></ornaments></notations></note>`, []string{"-1", "0", "8", "9"}, 0, 8},
		{"accordion-middle", "accordion-middle", "#text", `<direction><direction-type><accordion-registration><accordion-middle>%s</accordion-middle></accordion-registration></direction-type></direction>`, []string{"0", "1", "3", "4"}, 1, 3},
		{"midi-16", "midi-channel", "#text", `<sound><midi-instrument id="I1"><midi-channel>%s</midi-channel></midi-instrument></sound>`, []string{"0", "1", "16", "17"}, 1, 16},
		{"midi-128", "midi-program", "#text", `<sound><midi-instrument id="I1"><midi-program>%s</midi-program></midi-instrument></sound>`, []string{"0", "1", "128", "129"}, 1, 128},
		{"midi-16384", "midi-bank", "#text", `<sound><midi-instrument id="I1"><midi-bank>%s</midi-bank></midi-instrument></sound>`, []string{"0", "1", "16384", "16385"}, 1, 16384},
	} {
		for _, raw := range tc.values {
			t.Run(tc.name+raw, func(t *testing.T) {
				t.Parallel()
				f := onePart(perf17Bar(fmt.Sprintf(tc.xml, raw)))
				f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"))}
				_, d := perf17Read(t, f, false)
				v := perf17Field(t, perf17Only(t, d, tc.kind), tc.field)
				require.NotNil(t, v.Raw)
				assert.Equal(t, tc.name, v.SchemaType)
				var number int
				_, e := fmt.Sscan(raw, &number)
				require.NoError(t, e)
				if number < tc.min || number > tc.max {
					assert.Nil(t, v.Value)
					assert.Equal(t, "performance-number-range", v.Reading.Reason)
				} else {
					perf17Number(t, v.Value, number, 1, "count")
					tempo16Resolved(t, v.Reading)
				}
			})
		}
	}
}

func TestPerformance17DefaultsDoNotEraseExplicitEqualValues(t *testing.T) {
	t.Parallel()
	_, d := perf17Read(t, onePart(perf17Bar(perf17Direction(`<percussion><stick><stick-type>yarn</stick-type><stick-material>soft</stick-material></stick></percussion>`), form15Note("a").withNotations(`<ornaments><tremolo type="unmeasured">0</tremolo><tremolo type="unmeasured" smufl="buzzRoll">0</tremolo></ornaments><articulations><strong-accent type="up"/></articulations>`))), false)
	for _, name := range []string{"@parentheses", "@dashed-circle"} {
		f := perf17Field(t, perf17Only(t, d, "stick"), name)
		assert.Nil(t, f.Raw)
		assert.Equal(t, "text-default", f.Basis)
		perf17Flag(t, f.Value, false)
	}
	trem := perf17Kinds(d, "tremolo")
	a, b := perf17Field(t, trem[0], "@smufl"), perf17Field(t, trem[1], "@smufl")
	assert.Nil(t, a.Raw)
	require.NotNil(t, b.Raw)
	assert.Equal(t, a.Value, b.Value)
	assert.Equal(t, "explicit", b.Basis)
	f := perf17Field(t, perf17Only(t, d, "strong-accent"), "@type")
	require.NotNil(t, f.Raw)
	assert.Equal(t, "explicit", f.Basis)
	perf17Text(t, f.Value, "token", "up")
}
func TestPerformance17UnknownTokensAndInvalidShapesKeepTheirSiblings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, kind, field, xml string }{
		{"unknown pizzicato", "sound", "@pizzicato", `<sound pizzicato="future" dynamics="50"/>`},
		{"unknown mute", "mute", "#text", `<sound><play><mute>future</mute><ipa>ɑ</ipa></play></sound>`},
		{"unknown sync", "sync", "@type", `<listening><sync type="future" latency="25"/></listening>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := perf17Read(t, onePart(perf17Bar(tc.xml, form15Note("a"))), false)
			v := perf17Field(t, perf17Only(t, d, tc.kind), tc.field)
			require.NotNil(t, v.Raw)
			assert.Nil(t, v.Value)
			assert.Equal(t, "performance-token-unknown", v.Reading.Reason)
		})
	}
	_, d := perf17Read(t, onePart(perf17Bar(perf17Note("a", "", `<play><ipa>ɑ</ipa></play><listen/>`))), false)
	listen := perf17Only(t, d, "listen")
	assert.Equal(t, "performance-shape-invalid", listen.Reading.Reason)
	assert.Empty(t, listen.Children)
	tempo16Resolved(t, perf17Only(t, d, "ipa").Reading)
}
