package musicxml_test

import (
	"math"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRhythmNormalUnitsDoNotRewriteWrittenOrActualTime(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, extra, normal, reason, writtenReason, unit string
		dots                                             int
		resolution                                       score.StructureResolution
	}{
		{"absent unit", "", "", "unit-missing", "", "", 0, score.ResolutionMissing},
		{"normal dotted eighth", `<normal-type>eighth</normal-type><normal-dot/>`, "eighth", "", "written-normal-unit-uninterpreted", "3/16", 1, score.ResolutionResolved},
		{"normal dots without type", `<normal-dot/>`, "", "unit-unavailable", "written-normal-unit-uninterpreted", "", 1, score.ResolutionUnavailable},
		{"unknown normal", `<normal-type>alien</normal-type>`, "alien", "unit-unavailable", "written-normal-unit-uninterpreted", "", 0, score.ResolutionUnavailable},
		{"normal overflow", `<normal-type>quarter</normal-type>` + strings.Repeat(`<normal-dot/>`, 300), "quarter", "unit-unavailable", "written-normal-unit-uninterpreted", "", 300, score.ResolutionUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(c4("3", "quarter").withDots(1).withTuplet(3, 2, tc.extra).withAttrs(` id="subject"`))), func(t *testing.T, r *musicxml.Result) {
				m := material(t, r.Notation, "subject")
				assertMaterialTime(t, m, "0/1", "3/16", "3/16")
				assert.Equal(t, 1, m.Rhythm.Dots)
				assert.Equal(t, "1/4", m.Rhythm.Written.MustDuration().MustFraction().String())
				assert.Equal(t, tc.dots, m.Rhythm.NormalDots)
				if tc.normal == "" {
					assert.Nil(t, m.Rhythm.NormalType)
				} else {
					assert.Equal(t, new(tc.normal), m.Rhythm.NormalType)
				}
				rhythmStatus(t, m.Rhythm.NormalReading, tc.resolution, tc.reason)
				if tc.unit == "" {
					assert.False(t, m.Rhythm.NormalUnit.IsSet())
				} else {
					assert.Equal(t, tc.unit, m.Rhythm.NormalUnit.MustDuration().MustFraction().String())
				}
				status := score.ResolutionResolved
				if tc.writtenReason != "" {
					status = score.ResolutionUnavailable
				}
				rhythmStatus(t, m.Rhythm.WrittenReading, status, tc.writtenReason)
			})
		})
	}
	for _, tc := range []struct {
		name    string
		n       xnote
		present bool
	}{{"absent", c4("4", "quarter"), false}, {"explicit one to one", c4("4", "quarter").withTuplet(1, 1, ""), true}, {"zero count", c4("4", "quarter").asCue().withTuplet(0, 0, ""), true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(tc.n.withAttrs(` id="n"`))), func(t *testing.T, r *musicxml.Result) {
				m := material(t, r.Notation, "n")
				assert.Equal(t, tc.present, m.Rhythm.ActualNotes != nil)
				assert.Equal(t, tc.present, m.Rhythm.NormalNotes != nil)
				if tc.name == "zero count" {
					assert.Equal(t, new(uint64(0)), m.Rhythm.ActualNotes)
					assert.Equal(t, new(uint64(0)), m.Rhythm.NormalNotes)
					rhythmStatus(t, m.Rhythm.WrittenReading, score.ResolutionUnavailable, "written-unavailable")
				} else {
					rhythmStatus(t, m.Rhythm.WrittenReading, score.ResolutionResolved, "")
				}
			})
		})
	}
}

// C12-9/10: independent source notes, even where playback has no projection.
func TestRhythmNoteSymbolsAndOrderedHeadText(t *testing.T) {
	t.Parallel()
	text := `<notehead-text><display-text xml:lang="en" xml:space="preserve" dir="rtl" underline="1" overline="2" line-through="3" enclosure="circle"> Do </display-text><accidental-text smufl="accidentalSharp">sharp</accidental-text><display-text>tail</display-text></notehead-text>`
	a := c4("4", "quarter").withStem("up").withTuplet(3, 2, `<normal-type>eighth</normal-type><normal-dot/>`).withAttrs(` id="head"`)
	a.notehead = `<notehead filled="no" parentheses="yes" smufl="noteheadDiamondWhite">diamond</notehead>` + text
	b := pitched("E", 4, "2", "eighth").withChord().withDots(1).withStem("down").withAttrs(` id="member"`)
	b.notehead = `<notehead>alien</notehead>`
	f := onePart(materialBar(a, b, rest("4", "quarter").withStem("none").withAttrs(` id="rest"`), c4("4", "quarter").asCue().withStem("double").withAttrs(` id="cue"`), c4("", "eighth").asGrace(`<grace/>`).withAttrs(` id="grace"`), c4("4", "quarter").withAttrs(` id="empty-text"`).withNotehead("")))
	// The public decoder accepts a present empty head-text choice.
	f.parts[0].measures[0].content = append(f.parts[0].measures[0].content, `<note id="text-empty"><cue/><pitch><step>C</step><octave>4</octave></pitch><duration>4</duration><voice>1</voice><type>quarter</type><notehead-text/></note>`)
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		h := material(t, n, "head")
		m := material(t, n, "member")
		assert.Equal(t, new("up"), h.Notation.Stem)
		require.NotNil(t, h.Notation.Head)
		assert.Equal(t, "diamond", h.Notation.Head.Value)
		assert.Equal(t, new("no"), h.Notation.Head.Filled)
		assert.Equal(t, new("yes"), h.Notation.Head.Parentheses)
		assert.Equal(t, new("noteheadDiamondWhite"), h.Notation.Head.SMuFL)
		require.NotNil(t, h.Notation.HeadText)
		require.Len(t, h.Notation.HeadText.Tokens, 3)
		tokens := h.Notation.HeadText.Tokens
		assert.Equal(t, []musicxml.LabelTokenKind{musicxml.LabelText, musicxml.LabelAccidental, musicxml.LabelText}, []musicxml.LabelTokenKind{tokens[0].Kind, tokens[1].Kind, tokens[2].Kind})
		assert.Equal(t, " Do ", tokens[0].Text)
		assert.Equal(t, new("en"), tokens[0].Lang)
		assert.Equal(t, new("preserve"), tokens[0].Space)
		assert.Equal(t, new("rtl"), tokens[0].Direction)
		assert.Equal(t, new(uint64(1)), tokens[0].Underline)
		assert.Equal(t, new(uint64(2)), tokens[0].Overline)
		assert.Equal(t, new(uint64(3)), tokens[0].LineThrough)
		assert.Equal(t, new("circle"), tokens[0].Enclosure)
		assert.Equal(t, new("accidentalSharp"), tokens[1].SMuFL)
		assert.Equal(t, "sharp", tokens[1].Text)
		assert.Equal(t, "tail", tokens[2].Text)
		assert.Equal(t, new("down"), m.Notation.Stem)
		require.NotNil(t, m.Notation.Head)
		assert.Equal(t, "alien", m.Notation.Head.Value)
		assert.Nil(t, m.Notation.Head.Filled)
		assert.Nil(t, m.Notation.HeadText)
		assert.Equal(t, 1, m.Rhythm.Dots)
		assert.Nil(t, m.Rhythm.NormalType)
		assert.Equal(t, 0, m.Rhythm.NormalDots)
		assertMaterialTime(t, m, "0/1", "1/8", "1/8")
		assert.Equal(t, new("none"), material(t, n, "rest").Notation.Stem)
		assert.Equal(t, new("double"), material(t, n, "cue").Notation.Stem)
		assert.Nil(t, material(t, n, "grace").Notation.Stem)
		assert.Nil(t, material(t, n, "grace").Notation.Head)
		empty := material(t, n, "empty-text")
		require.NotNil(t, empty.Notation.Head)
		assert.Empty(t, empty.Notation.Head.Value)
		assert.Nil(t, empty.Notation.HeadText)
		txt := material(t, n, "text-empty")
		require.NotNil(t, txt.Notation.HeadText)
		assert.Empty(t, txt.Notation.HeadText.Tokens)
	})
}

func TestRhythmBarlinesAndMultipleRestSourceCoverage(t *testing.T) {
	t.Parallel()
	for _, count := range []string{"0", "2", "4", "18446744073709551615"} {
		for _, number := range []string{"", "1", "99"} {
			t.Run(count+"/"+number, func(t *testing.T) {
				t.Parallel()
				selector := ""
				if number != "" {
					selector = ` number="` + number + `"`
				}
				f := onePart(materialBar(attributes(`<measure-style`+selector+`><multiple-rest>`+count+`</multiple-rest></measure-style>`), c4("4", "quarter").withStaff("1").withAttrs(` id="n"`), `<barline location="middle"><bar-style>dashed</bar-style></barline>`, c4("4", "quarter"), `<barline><bar-style>alien</bar-style></barline>`).withAttrs(` implicit="yes" non-controlling="yes" text="pickup"`), meas("A", rest("4", "quarter")), meas("A", rest("4", "quarter")))
				rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
					n := r.Notation
					scope := rhythmStaffScope(t, n, "n")
					ms, err := n.Measures(scope.Part)
					require.NoError(t, err)
					require.Len(t, ms, 3)
					assert.Equal(t, "A", ms[1].Number)
					assert.Equal(t, "A", ms[2].Number)
					assert.Equal(t, new("pickup"), ms[0].Text)
					assert.Equal(t, new(true), ms[0].Implicit)
					assert.Equal(t, new(true), ms[0].NonControlling)
					bars, err := n.Barlines(scope)
					require.NoError(t, err)
					require.Len(t, bars, 2)
					assert.Equal(t, new("middle"), bars[0].Location)
					assert.Equal(t, new("dashed"), bars[0].Style)
					assert.Equal(t, "middle", bars[0].EffectiveLocation)
					require.NotNil(t, bars[0].Point)
					assert.Equal(t, "1/4", bars[0].Point.Offset.String())
					assert.Nil(t, bars[1].Location)
					assert.Equal(t, "right", bars[1].EffectiveLocation)
					assert.Equal(t, new("alien"), bars[1].Style)
					for _, b := range bars {
						rhythmStatus(t, b.Reading, score.ResolutionResolved, "")
					}
					rests, err := n.MultipleRests(score.StructureScope{})
					require.NoError(t, err)
					require.Len(t, rests, 1)
					v := rests[0]
					assert.Equal(t, ms[0].Node, v.Measure)
					assert.NotZero(t, v.Owner)
					if count == "18446744073709551615" {
						assert.Equal(t, uint64(math.MaxUint64), v.Count)
					}
					if number == "99" {
						rhythmStatus(t, v.ScopeReading, score.ResolutionUnavailable, "scope-unavailable")
						subset, err := n.MultipleRests(scope)
						require.NoError(t, err)
						assert.Empty(t, subset)
					} else {
						rhythmStatus(t, v.ScopeReading, score.ResolutionResolved, "")
					}
					if count == "2" {
						assert.Equal(t, []score.StructureID{ms[0].Node, ms[1].Node}, v.Measures)
						rhythmStatus(t, v.Coverage, score.ResolutionResolved, "")
					} else {
						assert.Empty(t, v.Measures)
						rhythmStatus(t, v.Coverage, score.ResolutionUnavailable, "multiple-rest-measures-unavailable")
					}
				})
			})
		}
	}
	rhythmForms(t, onePart(materialBar(`<barline location="alien"/>`, c4("4", "quarter"))), func(t *testing.T, r *musicxml.Result) {
		bs, err := r.Notation.Barlines(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, bs, 1)
		assert.Equal(t, new("alien"), bs[0].Location)
		assert.Nil(t, bs[0].Style)
		assert.Empty(t, bs[0].EffectiveLocation)
		rhythmStatus(t, bs[0].Reading, score.ResolutionUnavailable, "barline-location-unavailable")
	})
}

func TestRhythmSlashProfilesDefaultsAndExactVoiceExclusions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, attrs, body, reason string
		stems, dots               bool
		unit                      string
	}{
		{"implicit", "", "", "", false, false, ""},
		{"explicit", ` use-stems="no" use-dots="yes"`, `<slash-type>eighth</slash-type><slash-dot/>`, "", false, true, "3/16"},
		{"stems suppress dots", ` use-stems="yes" use-dots="yes"`, `<slash-type>quarter</slash-type>`, "", true, false, "1/4"},
		{"unknown stems", ` use-stems="maybe" use-dots="yes"`, "", "slash-default-unavailable", false, false, ""},
		{"unknown dots", ` use-dots="maybe"`, "", "slash-default-unavailable", false, false, ""},
		{"unknown type", "", `<slash-type>alien</slash-type>`, "", false, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := onePart(materialBar(attributes(`<measure-style><slash type="start"`+tc.attrs+`>`+tc.body+`<except-voice>1</except-voice><except-voice>02</except-voice><except-voice>1</except-voice></slash></measure-style>`), c4("4", "quarter").withAttrs(` id="named"`), materialSlash("stop", "", ""), c4("4", "quarter").withVoice("2").withAttrs(` id="other"`)))
			rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				ms, err := n.SlashMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, ms, 2)
				p := ms[0].Profile
				assert.Equal(t, []string{"1", "02", "1"}, p.ExceptVoices)
				if tc.reason == "" {
					rhythmStatus(t, p.Defaults, score.ResolutionResolved, "")
					assert.Equal(t, tc.stems, p.EffectiveUseStems)
					assert.Equal(t, tc.dots, p.EffectiveUseDots)
				} else {
					rhythmStatus(t, p.Defaults, score.ResolutionUnavailable, tc.reason)
				}
				if tc.unit != "" {
					rhythmStatus(t, p.DisplayReading, score.ResolutionResolved, "")
					assert.Equal(t, tc.unit, p.DisplayUnit.MustDuration().MustFraction().String())
				} else {
					reason := "slash-unit-meter-dependent"
					if tc.name == "unknown type" {
						reason = "unit-unavailable"
					}
					rhythmStatus(t, p.DisplayReading, score.ResolutionUnavailable, reason)
					assert.False(t, p.DisplayUnit.IsSet())
				}
				for _, id := range []string{"named", "other"} {
					s := rhythmScope(t, n, id)
					excluded, status, err := n.SlashExcludes(ms[0].Node, s.Voice)
					require.NoError(t, err)
					assert.Equal(t, id == "named", excluded)
					rhythmStatus(t, status, score.ResolutionResolved, "")
				}
				assert.Nil(t, ms[1].Profile.UseStems)
				assert.Nil(t, ms[1].Profile.UseDots)
				assert.Empty(t, ms[1].Profile.ExceptVoices)
				assert.Empty(t, material(t, n, "other").Slash)
			})
		})
	}
	f := onePart(materialBar(materialSlash("start", "", `<except-voice>1</except-voice>`), c4("4", "quarter").withoutVoice().withAttrs(` id="unnamed"`)))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		ms, err := r.Notation.SlashMarkers(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, ms, 1)
		v := rhythmScope(t, r.Notation, "unnamed").Voice
		require.NotZero(t, v)
		got, status, err := r.Notation.SlashExcludes(ms[0].Node, v)
		require.NoError(t, err)
		assert.False(t, got)
		rhythmStatus(t, status, score.ResolutionUnavailable, "voice-name-unavailable")
	})
}

func TestRhythmNormalUnitsAreOwnFieldsOfEverySourceNoteKind(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"pitch", "unpitched", "rest", "cue", "grace", "chord"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			n := c4("4", "quarter")
			items := []any{}
			switch kind {
			case "unpitched":
				n = unpitchedNote("4", "quarter")
			case "rest":
				n = rest("4", "quarter")
			case "cue":
				n = n.asCue()
			case "grace":
				n = n.asGrace(`<grace/>`)
			case "chord":
				items = append(items, c4("4", "quarter"))
				n = n.withChord()
			}
			n = n.withTuplet(3, 2, `<normal-type>16th</normal-type><normal-dot/><normal-dot/>`).withStem("none").withAttrs(` id="own"`)
			items = append(items, n)
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				m := material(t, r.Notation, "own")
				assert.Equal(t, new("16th"), m.Rhythm.NormalType)
				assert.Equal(t, 2, m.Rhythm.NormalDots)
				assert.Equal(t, 0, m.Rhythm.Dots)
				assert.Equal(t, "7/64", m.Rhythm.NormalUnit.MustDuration().MustFraction().String())
				rhythmStatus(t, m.Rhythm.NormalReading, score.ResolutionResolved, "")
				rhythmStatus(t, m.Rhythm.WrittenReading, score.ResolutionUnavailable, "written-normal-unit-uninterpreted")
				assert.Equal(t, new("none"), m.Notation.Stem)
			})
		})
	}
}
