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

func TestForm15SourcePresenceAndAddresses(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		for _, tc := range []struct {
			name, attrs string
			times       *uint64
			after       *string
		}{
			{"absent", "", nil, nil}, {"zero", ` times="0" after-jump="no"`, new(uint64(0)), new("no")}, {"one", ` times="1" after-jump="yes"`, new(uint64(1)), new("yes")},
		} {
			t.Run(fmt.Sprint(tw)+tc.name, func(t *testing.T) {
				t.Parallel()
				r, f := form15Read(t, form15Repeat(tc.attrs), tw)
				require.Len(t, f.Repeats, 2)
				assert.Equal(t, tc.times, f.Repeats[1].Times)
				assert.Equal(t, tc.after, f.Repeats[1].AfterJump)
				assert.Equal(t, "backward", f.Repeats[1].Direction)
				assert.Equal(t, f.Part, notationID(t, r.Notation, "P1"))
				require.Len(t, f.Measures, 3)
				for _, m := range f.Measures {
					form15Fraction(t, m.Length, 1, 4)
					form15Status(t, m.Timing, score.ResolutionResolved, "")
				}
				for _, m := range f.Repeats {
					require.NotNil(t, m.Position.Source)
					require.NotNil(t, m.Position.Boundary)
					assert.NotEqual(t, m.Node, m.Barline)
					assert.NotZero(t, m.Node)
					_, found, e := r.Notation.Source(m.Node)
					require.NoError(t, e)
					assert.True(t, found)
				}
				assert.Equal(t, "start", f.Repeats[0].Position.Boundary.Edge)
				assert.Equal(t, "end", f.Repeats[1].Position.Boundary.Edge)
			})
		}
	}
}

func TestForm15NavigationPreservesEveryFieldAndVisibleSign(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := onePart(form15Bar("same", `<barline location="left" segno="A" coda="B" divisions="4"><segno/><coda/></barline>`, direction(directionType(`<segno/><coda/>`)), form15Note("a"), `<sound segno="A" coda="B" dacapo="no" dalsegno="" tocoda="B" forward-repeat="no" fine="0" divisions="8" tempo="72"/>`, `<listening/>`))
			r, d := form15Read(t, f, tw)
			require.Len(t, d.Navigation, 13)
			var kinds []string
			var soundID score.StructureID
			for _, m := range d.Navigation {
				kinds = append(kinds, m.Kind)
				if m.Carrier == "sound" {
					if soundID == 0 {
						soundID = m.Node
					}
					assert.Equal(t, soundID, m.Node)
					assert.Equal(t, m.Node, m.Owner)
					assert.NotNil(t, m.Value)
					assert.Equal(t, new(float64(8)), m.Divisions)
				}
				_, found, e := r.Notation.Source(m.Node)
				require.NoError(t, e)
				assert.True(t, found)
			}
			assert.Equal(t, []string{"visible-segno", "visible-coda", "segno", "coda", "visible-segno", "visible-coda", "segno", "coda", "dacapo", "dalsegno", "tocoda", "forward-repeat", "fine"}, kinds)
			require.Len(t, d.Carriers, 3)
			assert.Equal(t, new(float64(4)), d.Carriers[0].Divisions)
			assert.Equal(t, new(float64(72)), d.Carriers[1].Tempo)
			assert.Equal(t, "listening", d.Carriers[2].Kind)
			assert.Nil(t, d.Carriers[2].Tempo)
			assert.Equal(t, new(""), d.Navigation[9].Value)
		})
	}
}

func TestForm15NineCarriersHaveOwnOwnersAndScopes(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, f := form15Read(t, form15Nine("1, 3"), tw)
			require.Len(t, f.Conditions, 9)
			note := notationID(t, r.Notation, "conditional")
			var ids []score.StructureID
			expected := map[string]string{"note": "play-note", "tie": "apply-tie", "sound": "apply-sound", "lyric": "sing-lyric", "assess": "note-listening", "wait": "note-listening", "other-listen": "note-listening", "sync": "listening-state", "other-listening": "listening-state"}
			for _, c := range f.Conditions {
				assert.NotContains(t, ids, c.Node)
				ids = append(ids, c.Node)
				assert.Equal(t, expected[c.Carrier], c.Scope)
				assert.Equal(t, new("1, 3"), c.Raw)
				assert.Equal(t, []uint64{1, 3}, c.Passes)
				form15Status(t, c.Reading, score.ResolutionResolved, "")
				if c.Carrier == "sound" {
					assert.Equal(t, c.Node, c.Owner)
				} else if c.Scope == "listening-state" {
					assert.NotEqual(t, note, c.Owner)
				} else {
					assert.Equal(t, note, c.Owner)
				}
				s, ok, e := r.Notation.Source(c.Node)
				require.NoError(t, e)
				require.True(t, ok)
				assert.Equal(t, c.Carrier, s.Path[len(s.Path)-1].Element)
				for pass := uint64(1); pass <= 3; pass++ {
					v, e := r.Notation.EvaluatePass(c.Node, pass)
					require.NoError(t, e)
					assert.Equal(t, c.Node, v.Carrier)
					assert.Equal(t, new(pass), v.Pass)
					assert.Zero(t, v.Scope)
					assert.Equal(t, "parameter", v.Basis)
					assert.Equal(t, new(pass != 2), v.Matches)
					assert.Equal(t, v.Matches, v.Active)
				}
			}
			assert.NotEqual(t, form15Condition(t, f, "other-listen").Node, form15Condition(t, f, "other-listening").Node)
		})
	}
}

func TestForm15PassGrammarAndUnknownContext(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		raw    *string
		passes []uint64
		valid  bool
	}{
		{"absent", nil, nil, true}, {"sparse", new("1, 18446744073709551615"), []uint64{1, ^uint64(0)}, true}, {"spaces", new(" 1 , 3 "), []uint64{1, 3}, true},
		{"empty", new(""), nil, false}, {"whitespace", new("  "), nil, false}, {"zero", new("0"), nil, false}, {"leading zero", new("01"), nil, false}, {"duplicate", new("1,1"), nil, false}, {"descending", new("3,1"), nil, false}, {"range", new("1-3"), nil, false}, {"negative", new("-1"), nil, false}, {"text", new("first"), nil, false}, {"overflow", new("18446744073709551616"), nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			attrs := ` id="a"`
			if tc.raw != nil {
				attrs += ` time-only="` + *tc.raw + `"`
			}
			r, f := form15Read(t, onePart(form15Bar("1", c4("4", "quarter").withAttrs(attrs))), false)
			c := form15Condition(t, f, "note")
			assert.Equal(t, tc.raw, c.Raw)
			assert.Equal(t, tc.passes, c.Passes)
			v, e := r.Notation.EvaluatePass(c.Node, 3)
			require.NoError(t, e)
			if tc.valid {
				form15Status(t, c.Reading, score.ResolutionResolved, "")
				require.NotNil(t, v.Matches)
				assert.Equal(t, new(tc.raw == nil || tc.name == "spaces"), v.Matches)
			} else {
				form15Status(t, c.Reading, score.ResolutionUnavailable, "form-condition-invalid")
				assert.Nil(t, v.Matches)
				notationProblem(t, r.Notation, c.Node, "form-condition-invalid")
			}
			_, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			p := form15Local(t, pd)
			require.Len(t, p.Notes, 1)
			assert.True(t, p.Complete, "unknown material does not erase established order")
			if tc.raw == nil {
				assert.Equal(t, "absent", p.Notes[0].Condition.Basis)
				assert.Equal(t, new(true), p.Notes[0].Condition.Active)
			} else if tc.valid {
				assert.Nil(t, p.Notes[0].Condition.Pass)
				assert.Nil(t, p.Notes[0].Condition.Active)
				form15Status(t, p.Material, score.ResolutionUnavailable, "form-pass-unavailable")
			} else {
				form15Status(t, p.Material, score.ResolutionUnavailable, "form-condition-invalid")
			}
		})
	}
}

func TestForm15PositionsDoNotMoveConflictingBarline(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		edge       string
		num        int
		reason     string
	}{
		{"middle", form15Note("a").String() + `<barline location="middle"><repeat direction="forward"/></barline>` + form15Note("b").String(), "point", 1, ""},
		{"left after note", form15Note("a").String() + `<barline location="left"><repeat direction="forward"/></barline>`, "", 0, "form-position-conflict"},
		{"right before note", `<barline location="right"><repeat direction="backward" times="1"/></barline>` + form15Note("a").String(), "", 0, "form-position-conflict"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, f := form15Read(t, onePart(form15Bar("1", tc.body)), false)
			require.Len(t, f.Repeats, 1)
			p := f.Repeats[0].Position
			require.NotNil(t, p.Source)
			if tc.reason != "" {
				assert.Nil(t, p.Boundary)
				form15Status(t, p.Reading, score.ResolutionUnavailable, tc.reason)
			} else {
				require.NotNil(t, p.Boundary)
				assert.Equal(t, tc.edge, p.Boundary.Edge)
				form15Fraction(t, p.Boundary.Offset, tc.num, 4)
			}
		})
	}
}

func TestForm15SoundAndListeningUseOwnOffset(t *testing.T) {
	t.Parallel()
	for _, own := range []string{`<offset>1</offset>`, `<offset sound="no">1</offset>`} {
		t.Run(own, func(t *testing.T) {
			t.Parallel()
			_, f := form15Read(t, onePart(form15Bar("1", direction(directionType(`<words>x</words>`), `<offset sound="yes">3</offset><sound tempo="77">`+own+`</sound><listening>`+own+`</listening>`), form15Note("a"))), false)
			for _, c := range f.Carriers {
				if c.Kind == "sound" || c.Kind == "listening" {
					require.NotNil(t, c.Position.Boundary)
					assert.Equal(t, "point", c.Position.Boundary.Edge)
					form15Fraction(t, c.Position.Boundary.Offset, 1, 16)
				}
			}
		})
	}
}

func TestForm15ReportOnlyTransferredComponentsAreKept(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), form15Note("a"), `<sound dacapo="no" time-only="1"/>`, form15Backward(` times="0" after-jump="no"`)))
	a, fa := form15Read(t, f, false)
	b, fb := form15Read(t, f, false, musicxml.WithReport(false))
	assert.True(t, a.Notation.Equal(b.Notation))
	assert.Len(t, fb.Repeats, len(fa.Repeats))
	assert.Equal(t, fa.Repeats[1].Times, fb.Repeats[1].Times)
	assert.Equal(t, fa.Repeats[1].AfterJump, fb.Repeats[1].AfterJump)
	assert.Zero(t, b.Report.Len())
	for _, e := range a.Report.ByKind(musicxml.EntryLoss) {
		assert.NotEqual(t, "repeat", e.Element.Name)
		assert.NotEqual(t, "sound", e.Element.Name, "navigation/time-only-only sound has no lost future payload")
	}
	// The completed authored/listening layers retain these payloads as well
	// as the previously retained pass conditions.
	r, _ := form15Read(t, form15Nine("1"), false)
	authored18RetainedTexts(t, r.Notation, "lyric", "la")
	assert.Empty(t, r.Report.ByKind(musicxml.EntryLoss))
	cosmetic := f
	cosmetic.parts = append([]xpart(nil), f.parts...)
	cosmetic.parts[0].measures = append([]xmeasure(nil), f.parts[0].measures...)
	cosmetic.parts[0].measures[0].content = append([]string(nil), f.parts[0].measures[0].content...)
	for i, s := range cosmetic.parts[0].measures[0].content {
		cosmetic.parts[0].measures[0].content[i] = strings.ReplaceAll(s, `direction="backward"`, `direction="backward" winged="curved"`)
	}
	c, _ := form15Read(t, cosmetic, false)
	assert.True(t, a.Notation.Equal(c.Notation))
}

func TestForm15AttributesBeforeLeftBarlineRemainAConflict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, left string }{
		{"repeat", form15Forward()},
		{"named segno", `<barline location="left" segno="S"><segno/></barline>`},
	} {
		for _, tw := range []bool{false, true} {
			t.Run(tc.name+fmt.Sprint(tw), func(t *testing.T) {
				t.Parallel()
				// This intentionally bypasses the positive fixture builder: attributes
				// is musical data even at zero offset and cannot precede a left barline.
				f := onePart(meas("1", attributes(divisions("4"), timeSig("1", "4")), tc.left, form15Note("a")))
				r, form := form15Read(t, f, tw)
				require.Len(t, form.Carriers, 1)
				position := form.Carriers[0].Position
				require.NotNil(t, position.Source)
				assert.Nil(t, position.Boundary)
				form15Status(t, position.Reading, score.ResolutionUnavailable, "form-position-conflict")
				bars, e := r.Notation.Barlines(score.StructureScope{Part: form.Part})
				require.NoError(t, e)
				require.Len(t, bars, 1)
				assert.Equal(t, form.Carriers[0].Node, bars[0].Node)
				assert.Equal(t, new("left"), bars[0].Location)
				if tc.name == "repeat" {
					require.Len(t, form.Repeats, 1)
					assert.Nil(t, form.Repeats[0].Position.Boundary)
				} else {
					require.Len(t, form.Navigation, 2)
					for _, nav := range form.Navigation {
						assert.Nil(t, nav.Position.Boundary)
					}
				}
			})
		}
	}
}
