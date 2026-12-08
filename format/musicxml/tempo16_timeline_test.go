package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTempo16ExplicitNumberChoicesAndRelations(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body, choice string
		qpm                int
	}{
		{"C16-8 range lower", `<beat-unit>eighth</beat-unit><per-minute>132–144</per-minute>`, "lower", 66},
		{"C16-8 range middle", `<beat-unit>eighth</beat-unit><per-minute>132–144</per-minute>`, "middle", 69},
		{"C16-8 range upper", `<beat-unit>eighth</beat-unit><per-minute>132–144</per-minute>`, "upper", 72},
		{"C16-7 nominal", `<beat-unit>quarter</beat-unit><per-minute>c.108</per-minute>`, "nominal", 108},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(tc.body), c4w())), false)
			o := tempo16Options(d.Part)
			base, _ := tempo16Timeline(t, r.Notation, o)
			raw := tempo16State(t, base, tempo16Point(tempo16Form(t, r.Notation), 0, "start"))
			assert.Nil(t, raw.Current.QPM)
			o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[0].Node, Number: tc.choice, Basis: "C16 explicit numeric choice"}}
			tl, data := tempo16Timeline(t, r.Notation, o)
			tempo16Current(t, tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start")), tc.qpm)
			require.Len(t, data.Events, 1)
			assert.Equal(t, "parameter", data.Events[0].NumberBasis)
			assert.Equal(t, new(0), data.Events[0].Input)
			assert.False(t, d.Readings[0].Exact.IsSet())
		})
	}
	body := `<beat-unit>quarter</beat-unit><beat-unit>quarter</beat-unit><beat-unit-dot/>`
	r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(body), c4w())), false)
	rd := tempo16Only(t, d)
	assert.Nil(t, rd.Relation)
	assert.Equal(t, "beat-pair", rd.RelationBasis)
	tempo16Resolved(t, rd.RelationReading)
	for _, tc := range []struct {
		old string
		qpm int
	}{{"left", 180}, {"right", 80}} {
		t.Run(tc.old, func(t *testing.T) {
			o := tempo16Options(d.Part)
			o.Initial = quarterTempo(120)
			o.Inputs = []musicxml.TempoInput{{Node: rd.Node, Role: "modulation", OldSide: tc.old, Basis: "C16-3 explicit direction"}}
			tl, data := tempo16Timeline(t, r.Notation, o)
			tempo16Current(t, tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start")), tc.qpm)
			assert.Equal(t, "parameter", data.Events[0].RelationBasis)
		})
	}
	o := tempo16Options(d.Part)
	o.Initial = quarterTempo(120)
	tl, _ := tempo16Timeline(t, r.Notation, o)
	assert.Nil(t, tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start")).Current.QPM)
	o.Inputs = []musicxml.TempoInput{{Node: rd.Node, Role: "modulation", OldSide: "left", Basis: "no old tempo"}}
	o.Initial = tempo.Tempo{}
	tl, _ = tempo16Timeline(t, r.Notation, o)
	assert.Nil(t, tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start")).Current.QPM)
}
func TestTempo16InitialMainJumpAndReturns(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(tempo16Bar("1", `<sound tempo="120"/>`, c4w()), tempo16Bar("2", `<sound tempo="60"/>`, c4w()), tempo16Bar("3", tempo16Words("a tempo"), c4w()), tempo16Bar("4", tempo16Words("a tempo"), c4w()), tempo16Bar("5", `<sound tempo="90"/>`, c4w()), tempo16Bar("6", tempo16Words("Tempo I"), c4w())), false)
	o := tempo16Options(d.Part)
	o.Initial = quarterTempo(75)
	o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[1].Node, Role: "jump", Basis: "C16-14 deviation"}}
	tl, data := tempo16Timeline(t, r.Notation, o)
	f := tempo16Form(t, r.Notation)
	s0 := tempo16State(t, tl, tempo16Point(f, 0, "start"))
	tempo16Current(t, s0, 120)
	tempo16Fraction(t, s0.Initial.QPM, 120, 1)
	require.NotNil(t, s0.Initial.Origin)
	assert.False(t, s0.Initial.Origin.Parameter)
	assert.True(t, data.Options.Initial.Equal(quarterTempo(75)))
	s1 := tempo16State(t, tl, tempo16Point(f, 1, "start"))
	tempo16Current(t, s1, 60)
	tempo16Fraction(t, s1.Main.QPM, 120, 1)
	assert.Equal(t, new(true), s1.Deviating)
	s2 := tempo16State(t, tl, tempo16Point(f, 2, "start"))
	tempo16Current(t, s2, 120)
	assert.Equal(t, s0.Main.Origin, s2.Current.Origin)
	assert.Equal(t, new(false), s2.Deviating)
	s3 := tempo16State(t, tl, tempo16Point(f, 3, "start"))
	assert.Nil(t, s3.Current.QPM)
	assert.Equal(t, "tempo-return-unavailable", s3.Current.Reading.Reason)
	s4 := tempo16State(t, tl, tempo16Point(f, 4, "start"))
	tempo16Current(t, s4, 90)
	tempo16Fraction(t, s4.Initial.QPM, 120, 1)
	s5 := tempo16State(t, tl, tempo16Point(f, 5, "start"))
	tempo16Current(t, s5, 120)
	tempo16Fraction(t, s5.Main.QPM, 120, 1)
	assert.Equal(t, s0.Initial.Origin, s5.Current.Origin)
}
func TestTempo16LateExactAndUnknownRolesKeepLocalTime(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(tempo16Bar("1", c4w()), tempo16Bar("2", `<sound tempo="60"/>`, c4w()), tempo16Bar("3", tempo16Words("a tempo"), c4w())), false)
	o := tempo16Options(d.Part)
	o.AbsoluteRole = ""
	tl, _ := tempo16Timeline(t, r.Notation, o)
	f := tempo16Form(t, r.Notation)
	early := tempo16State(t, tl, tempo16Point(f, 0, "start"))
	assert.Nil(t, early.Current.QPM)
	late := tempo16State(t, tl, tempo16Point(f, 1, "start"))
	tempo16Current(t, late, 60)
	assert.Nil(t, late.Main.QPM)
	assert.Nil(t, late.Initial.QPM)
	assert.Nil(t, late.Deviating)
	tempo16Between(t, tl, tempo16Point(f, 1, "start"), tempo16Point(f, 1, "end"), "4/1", false)
	start, e := tl.Start(tempo16Point(f, 1, "end"), 6, rounding.HalfEven)
	require.NoError(t, e)
	assert.False(t, start.Value.IsSet())
	p := tempo16Projection(t, tl)
	assert.False(t, p.Map.IsSet())
	tempo16Unavailable(t, p.Reading, "")
	assert.Nil(t, tempo16State(t, tl, tempo16Point(f, 2, "start")).Current.QPM)
}
func TestTempo16CandidateConflictsAndExplicitIgnore(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		second     int
		secondRole string
		known      bool
	}{{"equal main", 120, "main", true}, {"different speed", 90, "main", false}, {"same speed different action", 120, "jump", false}, {"equal unknown role", 120, "", true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, onePart(tempo16Bar("1", `<sound tempo="120"/><sound tempo="`+fmt.Sprint(tc.second)+`"/>`, c4w())), false)
			o := tempo16Options(d.Part)
			if tc.secondRole == "" {
				o.AbsoluteRole = ""
			} else {
				o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[1].Node, Role: tc.secondRole, Basis: "explicit action"}}
			}
			tl, data := tempo16Timeline(t, r.Notation, o)
			require.Len(t, data.Events, 2)
			require.Len(t, data.Moments, 1)
			s := tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start"))
			if tc.known {
				tempo16Current(t, s, 120)
				if tc.secondRole == "" {
					assert.Nil(t, s.Main.QPM)
				}
			} else {
				assert.Nil(t, s.Current.QPM)
			}
			o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[1].Node, Role: "ignore", Basis: "choose the first retained source"}}
			o.AbsoluteRole = "main"
			chosen, cd := tempo16Timeline(t, r.Notation, o)
			tempo16Current(t, tempo16State(t, chosen, tempo16Point(tempo16Form(t, r.Notation), 0, "start")), 120)
			require.Len(t, cd.Events, 2)
			assert.Equal(t, new(false), cd.Events[1].Active)
			assert.Len(t, d.Declarations, 2)
		})
	}
}
func TestTempo16WordsCallerAndRitenutoInterpretations(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, word, role, number string
		value                    tempo.Tempo
		law                      tempomap.Law
		known                    bool
	}{{"word caller", "Allegro", "main", "caller", quarterTempo(137), 0, true}, {"ritenuto jump", "ritenuto", "jump", "caller", quarterTempo(60), 0, true}, {"ritenuto gradual", "ritenuto", "gradual", "", tempo.Tempo{}, tempomap.LinearSpeed, true}, {"ritenuto no guess", "ritenuto", "", "", tempo.Tempo{}, 0, false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Words(tc.word), c4w()), tempo16Bar("2", `<sound tempo="60"/>`, c4w())), false)
			o := tempo16Options(d.Part)
			o.Initial = quarterTempo(120)
			if tc.known {
				o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[0].Node, Role: tc.role, Number: tc.number, Value: tc.value, Law: tc.law, Basis: "C16 explicit interpretation"}}
			}
			tl, data := tempo16Timeline(t, r.Notation, o)
			if tc.role == "gradual" {
				require.Len(t, data.Graduals, 1)
				assert.Equal(t, "slower", data.Graduals[0].Direction)
				tempo16Current(t, tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start")), 120)
			} else if tc.known {
				s := tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start"))
				require.NotNil(t, s.Current.QPM)
				assert.True(t, tc.value.MustQuartersPerMinute().Equal(*s.Current.QPM))
			} else {
				assert.Nil(t, tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start")).Current.QPM)
			}
		})
	}
}
func TestTempo16GradualLawEndpointsAndFailures(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, word, end string
		law             tempomap.Law
		wantReason      string
		closed          bool
	}{{"no law", "ritardando", `<sound tempo="60"/>`, 0, "tempo-law-missing", true}, {"linear", "ritardando", `<sound tempo="60"/>`, tempomap.LinearSpeed, "", true}, {"equal endpoints", "ritardando", `<sound tempo="120"/>`, tempomap.LinearSpeed, "", true}, {"wrong direction", "ritardando", `<sound tempo="180"/>`, tempomap.LinearSpeed, "tempo-gradual-direction-conflict", true}, {"no end", "ritardando", "", tempomap.LinearSpeed, "tempo-gradual-end-unavailable", false}, {"another gradual", "ritardando", tempo16Words("accelerando"), tempomap.LinearSpeed, "tempo-gradual-end-unavailable", false}, {"conflict blocks later target", "ritardando", `<sound tempo="60"/><sound tempo="90"/>`, tempomap.LinearSpeed, "", false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Words(tc.word), c4("16", "whole"), tc.end), tempo16Bar("2", c4("16", "whole"))), false)
			o := tempo16Options(d.Part)
			o.Initial = quarterTempo(120)
			if tc.law != 0 {
				o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[0].Node, Law: tc.law, Basis: "linear chosen"}}
			}
			tl, data := tempo16Timeline(t, r.Notation, o)
			require.NotEmpty(t, data.Graduals)
			g := data.Graduals[0]
			if tc.closed {
				require.NotNil(t, g.End)
			}
			f := tempo16Form(t, r.Notation)
			v, e := tl.Between(tempo16Point(f, 0, "start"), tempo16Point(f, 0, "end"), 6, rounding.HalfEven)
			require.NoError(t, e)
			if tc.wantReason == "" && tc.name == "linear" {
				tempo16Seconds(t, v, "2772589/1000000", true, 6)
			} else if tc.name == "equal endpoints" {
				tempo16Seconds(t, v, "2/1", false, 0)
			} else {
				assert.False(t, v.Value.IsSet())
				if tc.wantReason != "" {
					assert.Equal(t, tc.wantReason, v.Reading.Reason)
				}
			}
		})
	}
}
func TestTempo16UnknownConditionPreservesIndependentSpeed(t *testing.T) {
	t.Parallel()
	for _, qpm := range []int{120, 60} {
		t.Run(fmt.Sprint(qpm), func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, onePart(tempo16Bar("1", `<sound tempo="`+fmt.Sprint(qpm)+`" time-only="2"/>`, c4w())), false)
			o := tempo16Options(d.Part)
			o.Initial = quarterTempo(120)
			tl, data := tempo16Timeline(t, r.Notation, o)
			require.Len(t, data.Events, 1)
			assert.Nil(t, data.Events[0].Active)
			require.NotNil(t, data.Events[0].Condition)
			s := tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start"))
			if qpm == 120 {
				tempo16Current(t, s, 120)
				assert.Nil(t, s.Current.Origin)
			} else {
				assert.Nil(t, s.Current.QPM)
			}
			tempo16Unavailable(t, s.Reading, "tempo-condition-unavailable")
		})
	}
}
