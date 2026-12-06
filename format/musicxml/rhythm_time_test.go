package musicxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Exercise the decoded model and the reader independently, in both source forms.
func rhythmForms(t *testing.T, fixture xdoc, check func(*testing.T, *musicxml.Result)) {
	t.Helper()
	for _, tw := range []bool{false, true} {
		for _, reader := range []bool{false, true} {
			for _, report := range []bool{false, true} {
				t.Run(fmt.Sprintf("timewise=%t/reader=%t/report=%t", tw, reader, report), func(t *testing.T) {
					t.Parallel()
					text := fixture.partwise()
					if tw {
						text = fixture.timewise()
					}
					opts := []musicxml.Option{musicxml.WithReport(report), musicxml.WithFallbackMeter(meter.FourFour())}
					var r *musicxml.Result
					var err error
					if reader {
						r, err = musicxml.ImportXML(strings.NewReader(text), opts...)
					} else {
						r, err = musicxml.Import(decodeText(t, text), opts...)
					}
					require.NoError(t, err)
					require.NotNil(t, r)
					require.NotNil(t, r.Notation)
					check(t, r)
					if !report {
						assert.Empty(t, r.Report.Entries())
					}
				})
			}
		}
	}
}

func rhythmStatus(t *testing.T, got musicxml.RhythmStatus, resolution score.StructureResolution, reason string) {
	t.Helper()
	assert.Equal(t, resolution, got.Resolution)
	assert.Equal(t, reason, got.Reason)
	if resolution == score.ResolutionResolved {
		assert.Empty(t, got.Related)
	}
}
func rhythmScope(t *testing.T, n *musicxml.Notation, id string) score.StructureScope {
	t.Helper()
	o := notationOccurrence(t, notationStructure(t, n), notationID(t, n, id))
	return score.StructureScope{Part: o.Part, Voice: o.Voice.Target, Staff: o.Staff.Target}
}
func rhythmStaffScope(t *testing.T, n *musicxml.Notation, id string) score.StructureScope {
	t.Helper()
	s := rhythmScope(t, n, id)
	s.Voice = 0
	return s
}
func rhythmTime(attrs, children string) string { return `<time` + attrs + `>` + children + `</time>` }
func rhythmPair(beats, unit string) string {
	return `<beats>` + beats + `</beats><beat-type>` + unit + `</beat-type>`
}
func rhythmSelect(t *testing.T, n *musicxml.Notation, s score.StructureScope, at score.StructurePoint, want score.StructureID) {
	t.Helper()
	got, err := n.TimeAt(s, at)
	require.NoError(t, err)
	rhythmStatus(t, got.Status, score.ResolutionResolved, "")
	assert.Equal(t, want, got.Node)
	assert.Equal(t, []score.StructureID{want}, got.Candidates)
}

// C12-3/17: staff and global declarations share musical/source ordering.
func TestRhythmTimeSelectionUsesMusicalPositionAndStaff(t *testing.T) {
	t.Parallel()
	f := onePart(meas("A", attributes(divisions("4"), `<staves>2</staves>`, timeSig("4", "4"), rhythmTime(` number="1"`, rhythmPair("3", "4")), rhythmTime(` number="2"`, rhythmPair("6", "8"))),
		c4("4", "quarter").withStaff("1").withAttrs(` id="one"`), attributes(rhythmTime(` number="1"`, rhythmPair("2", "4"))),
		backup("4"), c4("4", "quarter").withStaff("2").withVoice("2").withAttrs(` id="two"`),
		attributes(timeSig("5", "8")), c4("4", "quarter").withStaff("2").withVoice("2")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		times, err := n.Times(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, times, 5)
		s1, s2 := rhythmStaffScope(t, n, "one"), rhythmStaffScope(t, n, "two")
		at := *material(t, n, "one").Time.Start
		rhythmSelect(t, n, s1, at, times[1].Node)
		rhythmSelect(t, n, s2, at, times[2].Node)
		at.Offset = fraction.MustNew(1, 4)
		at.Order = 0
		rhythmSelect(t, n, s1, at, times[4].Node)
		rhythmSelect(t, n, s2, at, times[4].Node)
		at.Offset = fraction.FromInt(9)
		rhythmSelect(t, n, s1, at, times[4].Node)
		subset, err := n.Times(s1)
		require.NoError(t, err)
		assert.Len(t, subset, 4)
		assert.Equal(t, []musicxml.TimeComponent{{Kind: "beats", Value: "3"}, {Kind: "beat-type", Value: "4"}}, times[1].Components)
		assert.Equal(t, new("1"), times[1].Number)
		assert.Equal(t, s1.Staff, times[1].Scope.Staff)
		for _, v := range times {
			rhythmStatus(t, v.ScopeReading, score.ResolutionResolved, "")
			require.NotNil(t, v.Point)
		}
	})
}

func TestRhythmTimeRawGrammarAlternativesAndDefaults(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, attrs, body, reason string
		resolution                score.StructureResolution
		want                      meter.Meter
	}{
		{"additive", "", rhythmPair("03+02", "08"), "", score.ResolutionResolved, meter.MustNewAdditive([]int{3, 2}, 8)},
		{"sum", "", rhythmPair("2", "4") + rhythmPair("3", "8"), "", score.ResolutionResolved, meter.MustNewSum(meter.TwoFour(), meter.MustNew(3, 8))},
		{"spaces", "", rhythmPair("3 +2", "8"), "meter-form-unsupported", score.ResolutionUnavailable, meter.Meter{}},
		{"empty addend", "", rhythmPair("3++2", "8"), "meter-form-unsupported", score.ResolutionUnavailable, meter.Meter{}},
		{"signed", "", rhythmPair("+3", "8"), "meter-form-unsupported", score.ResolutionUnavailable, meter.Meter{}},
		{"unicode", "", rhythmPair("٣", "8"), "meter-form-unsupported", score.ResolutionUnavailable, meter.Meter{}},
		{"zero", "", rhythmPair("0", "4"), "meter-form-unsupported", score.ResolutionUnavailable, meter.Meter{}},
		{"overflow", "", rhythmPair("18446744073709551616", "4"), "numeric-unavailable", score.ResolutionUnavailable, meter.Meter{}},
		{"too many units", "", rhythmPair(fmt.Sprint(meter.MaxUnits+1), "4"), "numeric-unavailable", score.ResolutionUnavailable, meter.Meter{}},
		{"missing", "", "", "meter-components-missing", score.ResolutionMissing, meter.Meter{}},
		{"senza", "", `<senza-misura>freely</senza-misura>`, "meter-senza-misura", score.ResolutionUnavailable, meter.Meter{}},
		{"conflict", "", rhythmPair("4", "4") + `<senza-misura/>`, "meter-conflict", score.ResolutionAmbiguous, meter.Meter{}},
		{"unknown symbols", ` symbol="invented" separator="alien" print-object="maybe"`, rhythmPair("3", "4"), "", score.ResolutionResolved, meter.ThreeFour()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// Legacy parsing still rejects malformed main indicators. The ignored
			// alternative permits testing their independently preserved reading.
			alternative := tc.reason == "meter-form-unsupported" || tc.reason == "numeric-unavailable" || tc.reason == "meter-components-missing"
			body := tc.body
			if alternative {
				body = rhythmPair("4", "4") + `<interchangeable>` + body + `</interchangeable>`
			}
			rhythmForms(t, onePart(meas("1", attributes(divisions("4"), rhythmTime(tc.attrs, body)), c4("4", "quarter").withAttrs(` id="n"`))), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				ts, err := n.Times(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, ts, 1)
				v := ts[0]
				if alternative {
					require.NotNil(t, v.Interchangeable)
					rhythmStatus(t, v.Interchangeable.Reading, tc.resolution, tc.reason)
					assert.True(t, v.Interchangeable.Meter.Equal(tc.want))
					rhythmStatus(t, v.Reading, score.ResolutionResolved, "")
					assert.True(t, v.Meter.Equal(meter.FourFour()))
				} else {
					rhythmStatus(t, v.Reading, tc.resolution, tc.reason)
					assert.True(t, v.Meter.Equal(tc.want))
				}
				assert.Nil(t, v.Number)
				if tc.name == "unknown symbols" {
					assert.Equal(t, new("invented"), v.Symbol)
					assert.Empty(t, v.EffectiveSymbol)
					assert.Empty(t, v.EffectiveSeparator)
					rhythmStatus(t, v.Defaults, score.ResolutionUnavailable, "time-default-unavailable")
				} else {
					rhythmStatus(t, v.Defaults, score.ResolutionResolved, "")
					assert.Equal(t, "none", v.EffectiveSeparator)
					assert.True(t, v.EffectivePrintObject)
					if v.SenzaMisura == nil {
						assert.Equal(t, "normal", v.EffectiveSymbol)
					} else {
						assert.Empty(t, v.EffectiveSymbol)
					}
				}
				if tc.reason != "" && !alternative {
					assert.Contains(t, v.Reading.Related, v.Node)
				}
				rhythmSelect(t, n, rhythmStaffScope(t, n, "n"), *material(t, n, "n").Time.Start, v.Node)
			})
		})
	}

	f := onePart(meas("1", attributes(divisions("4"), rhythmTime(` symbol="common" separator="diagonal" print-object="no"`, rhythmPair("3", "4")+`<interchangeable symbol="cut" separator="adjacent"><time-relation>equals</time-relation>`+rhythmPair("6", "8")+`</interchangeable>`)), c4("4", "quarter")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		ts, err := r.Notation.Times(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, ts, 1)
		v := ts[0]
		assert.Equal(t, new("common"), v.Symbol)
		assert.Equal(t, "common", v.EffectiveSymbol)
		assert.Equal(t, "diagonal", v.EffectiveSeparator)
		assert.False(t, v.EffectivePrintObject)
		require.NotNil(t, v.Interchangeable)
		a := v.Interchangeable
		assert.Equal(t, new("equals"), a.Relation)
		assert.True(t, a.Meter.Equal(meter.SixEight()))
		assert.Equal(t, "cut", a.EffectiveSymbol)
		assert.Equal(t, "adjacent", a.EffectiveSeparator)
		rhythmStatus(t, a.Reading, score.ResolutionResolved, "")
	})
}

func TestRhythmTimeUnknownScopeAndMissingSource(t *testing.T) {
	t.Parallel()
	for _, late := range []bool{false, true} {
		t.Run(fmt.Sprint(late), func(t *testing.T) {
			t.Parallel()
			items := []any{attributes(divisions("4"), `<staves>2</staves>`, timeSig("4", "4")), c4("4", "quarter").withAttrs(` id="n"`)}
			if late {
				items = append(items, attributes(rhythmTime(` number="99"`, rhythmPair("3", "4"))))
			} else {
				items = append([]any{attributes(rhythmTime(` number="99"`, rhythmPair("3", "4")))}, items...)
			}
			rhythmForms(t, onePart(meas("1", items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				all, err := n.Times(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, all, 2)
				idx := 0
				if late {
					idx = 1
				}
				unknown := all[idx]
				assert.Zero(t, unknown.Scope.Staff)
				rhythmStatus(t, unknown.ScopeReading, score.ResolutionUnavailable, "scope-unavailable")
				s := rhythmStaffScope(t, n, "n")
				subset, err := n.Times(s)
				require.NoError(t, err)
				require.Len(t, subset, 1)
				at := *material(t, n, "n").Time.Start
				sel, err := n.TimeAt(s, at)
				require.NoError(t, err)
				assert.Equal(t, subset[0].Node, sel.Node)
				if late {
					at.Offset = fraction.MustNew(1, 4)
					sel, err = n.TimeAt(s, at)
					require.NoError(t, err)
					rhythmStatus(t, sel.Status, score.ResolutionUnavailable, "time-selection-unavailable")
					assert.Zero(t, sel.Node)
					assert.Equal(t, []score.StructureID{all[0].Node, all[1].Node}, sel.Candidates)
					assert.Equal(t, sel.Candidates, sel.Status.Related)
				} else {
					rhythmStatus(t, sel.Status, score.ResolutionResolved, "")
				}
			})
		})
	}
	rhythmForms(t, onePart(meas("1", attributes(divisions("4")), c4("4", "quarter").withAttrs(` id="n"`))), func(t *testing.T, r *musicxml.Result) {
		ts, err := r.Notation.Times(score.StructureScope{})
		require.NoError(t, err)
		assert.Empty(t, ts)
		sel, err := r.Notation.TimeAt(rhythmStaffScope(t, r.Notation, "n"), *material(t, r.Notation, "n").Time.Start)
		require.NoError(t, err)
		rhythmStatus(t, sel.Status, score.ResolutionMissing, "time-missing")
		assert.Zero(t, sel.Node)
		assert.Empty(t, sel.Candidates)
		assert.Empty(t, sel.Status.Related)
	})
}

func TestRhythmTimeDefaultEnumsAndIndependentAlternativeStatus(t *testing.T) {
	t.Parallel()
	for _, symbol := range []string{"normal", "common", "cut", "single-number", "note", "dotted-note"} {
		for _, separator := range []string{"none", "adjacent", "horizontal", "diagonal", "vertical"} {
			t.Run(symbol+"/"+separator, func(t *testing.T) {
				t.Parallel()
				rhythmForms(t, onePart(meas("1", attributes(divisions("4"), rhythmTime(` symbol="`+symbol+`" separator="`+separator+`"`, rhythmPair("4", "4"))), c4("4", "quarter"))), func(t *testing.T, r *musicxml.Result) {
					ts, err := r.Notation.Times(score.StructureScope{})
					require.NoError(t, err)
					require.Len(t, ts, 1)
					assert.Equal(t, symbol, ts[0].EffectiveSymbol)
					assert.Equal(t, separator, ts[0].EffectiveSeparator)
					rhythmStatus(t, ts[0].Defaults, score.ResolutionResolved, "")
				})
			})
		}
	}
	rhythmForms(t, onePart(meas("1", attributes(divisions("4"), rhythmTime("", rhythmPair("4", "4")+`<interchangeable symbol="alien"><beats>2++3</beats><beat-type>8</beat-type></interchangeable>`)), c4("4", "quarter"))), func(t *testing.T, r *musicxml.Result) {
		ts, err := r.Notation.Times(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, ts, 1)
		v := ts[0]
		rhythmStatus(t, v.Reading, score.ResolutionResolved, "")
		rhythmStatus(t, v.Defaults, score.ResolutionResolved, "")
		require.NotNil(t, v.Interchangeable)
		rhythmStatus(t, v.Interchangeable.Reading, score.ResolutionUnavailable, "meter-form-unsupported")
		rhythmStatus(t, v.Interchangeable.Defaults, score.ResolutionUnavailable, "time-default-unavailable")
		assert.Equal(t, []musicxml.TimeComponent{{Kind: "beats", Value: "2++3"}, {Kind: "beat-type", Value: "8"}}, v.Interchangeable.Components)
	})
}

func TestRhythmTimeAtUnrepresentableAbsoluteQueryPreservesCandidates(t *testing.T) {
	t.Parallel()
	rhythmForms(t, onePart(materialBar(c4("4", "quarter")), meas("2", attributes(timeSig("3", "4")), c4("4", "quarter").withAttrs(` id="second"`))), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		at := *material(t, n, "second").Time.Start
		at.Offset = fraction.MustParse(fraction.MaxComponentString)
		sel, err := n.TimeAt(rhythmStaffScope(t, n, "second"), at)
		require.NoError(t, err)
		assert.Zero(t, sel.Node)
		rhythmStatus(t, sel.Status, score.ResolutionUnavailable, "position-unavailable")
		ts, err := n.Times(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, ts, 2)
		assert.Equal(t, []score.StructureID{ts[0].Node, ts[1].Node}, sel.Candidates)
	})
}

func TestRhythmLegacyInvalidMainTimeRefusalsArePreserved(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, beats string
		want        error
	}{{"signed", "+3", musicxml.ErrNoMeter}, {"empty addend", "3++2", musicxml.ErrNoMeter}, {"zero", "0", musicxml.ErrNoMeter}, {"overflow", "18446744073709551616", musicxml.ErrOutOfRange}, {"too many units", fmt.Sprint(meter.MaxUnits + 1), musicxml.ErrNoMeter}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := onePart(meas("1", attributes(divisions("4"), timeSig(tc.beats, "4")), c4("4", "quarter")))
			_, err := musicxml.ImportXML(strings.NewReader(f.partwise()), musicxml.WithFallbackMeter(meter.FourFour()))
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestRhythmStaffTimeChangeActsInsideItsSourceMeasure(t *testing.T) {
	t.Parallel()
	rhythmForms(t, onePart(meas("1", attributes(divisions("4"), `<staves>2</staves>`, rhythmTime(` number="1"`, rhythmPair("3", "4")), rhythmTime(` number="2"`, rhythmPair("6", "8"))), c4("4", "quarter").withStaff("1").withAttrs(` id="one"`), attributes(rhythmTime(` number="1"`, rhythmPair("2", "4"))), backup("4"), c4("4", "quarter").withVoice("2").withStaff("2").withAttrs(` id="two"`))), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ts, err := n.Times(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, ts, 3)
		at := *material(t, n, "one").Time.Start
		rhythmSelect(t, n, rhythmStaffScope(t, n, "one"), at, ts[0].Node)
		rhythmSelect(t, n, rhythmStaffScope(t, n, "two"), at, ts[1].Node)
		at.Offset = fraction.MustNew(1, 4)
		rhythmSelect(t, n, rhythmStaffScope(t, n, "one"), at, ts[2].Node)
		rhythmSelect(t, n, rhythmStaffScope(t, n, "two"), at, ts[1].Node)
		require.NotNil(t, ts[2].Point)
		assert.Equal(t, at.Measure, ts[2].Point.Measure)
	})
}
