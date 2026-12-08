package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance17NoteOffsetsControlAndIndependentPresence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, attrs                 string
		attack, release, start, end *[2]int
	}{
		{"control", ` attack="-1" release="2"`, &[2]int{-1, 16}, &[2]int{1, 8}, &[2]int{3, 16}, &[2]int{5, 8}},
		{"absent", "", nil, nil, &[2]int{1, 4}, &[2]int{1, 2}},
		{"explicit zero", ` attack="0" release="0"`, &[2]int{0, 1}, &[2]int{0, 1}, &[2]int{1, 4}, &[2]int{1, 2}},
		{"independent attack", ` attack="1"`, &[2]int{1, 16}, nil, &[2]int{5, 16}, &[2]int{1, 2}},
		{"independent release", ` release="-1"`, nil, &[2]int{-1, 16}, &[2]int{1, 4}, &[2]int{7, 16}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := perf17Read(t, onePart(perf17Bar(form15Note("lead"), perf17Note("a", tc.attrs, ""))), false)
			id := notationID(t, r.Notation, "a")
			before := material(t, r.Notation, "a")
			got, e := r.Notation.NotePerformanceTime(id)
			require.NoError(t, e)
			tempo16Fraction(t, got.WrittenStart, 1, 4)
			tempo16Fraction(t, got.WrittenEnd, 1, 2)
			for _, v := range []struct {
				got   any
				want  *[2]int
				field string
			}{{got.Attack, tc.attack, "attack"}, {got.Release, tc.release, "release"}} {
				if v.want == nil {
					assert.Nil(t, v.got)
				}
			}
			if tc.attack != nil {
				tempo16Fraction(t, got.Attack, tc.attack[0], tc.attack[1])
				tempo16Resolved(t, got.AttackReading)
			} else {
				perf17Status(t, got.AttackReading, score.ResolutionMissing, "performance-field-absent")
			}
			if tc.release != nil {
				tempo16Fraction(t, got.Release, tc.release[0], tc.release[1])
				tempo16Resolved(t, got.ReleaseReading)
			} else {
				perf17Status(t, got.ReleaseReading, score.ResolutionMissing, "performance-field-absent")
			}
			tempo16Fraction(t, got.Start, tc.start[0], tc.start[1])
			tempo16Fraction(t, got.End, tc.end[0], tc.end[1])
			assert.Equal(t, before, material(t, r.Notation, "a"))
		})
	}
}
func TestPerformance17TieRestrictionsDoNotRequireResolvedPair(t *testing.T) {
	t.Parallel()
	for _, typ := range []string{"start", "stop", "future"} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			note := form15Note("a").withAttrs(` attack="-1" release="2"`).withTie(typ)
			r, _ := perf17Read(t, onePart(perf17Bar(note)), false)
			got, e := r.Notation.NotePerformanceTime(notationID(t, r.Notation, "a"))
			require.NoError(t, e)
			if typ == "start" {
				assert.Nil(t, got.End)
				assert.Equal(t, "performance-tie-parameter", got.ReleaseReading.Reason)
				tempo16Fraction(t, got.Release, 1, 8)
				tempo16Fraction(t, got.Start, -1, 16)
			}
			if typ == "stop" {
				assert.Nil(t, got.Start)
				assert.Equal(t, "performance-tie-parameter", got.AttackReading.Reason)
				tempo16Fraction(t, got.Attack, -1, 16)
				tempo16Fraction(t, got.End, 3, 8)
			}
			if typ == "future" {
				assert.Nil(t, got.Start)
				assert.Nil(t, got.End)
			}
		})
	}
	r, _ := perf17Read(t, onePart(perf17Bar(perf17Note("a", ` attack="8" release="-8"`, ""))), false)
	got, e := r.Notation.NotePerformanceTime(notationID(t, r.Notation, "a"))
	require.NoError(t, e)
	require.NotNil(t, got.Start)
	require.NotNil(t, got.End)
	assert.Equal(t, "performance-time-order", got.Bounds.Reason)
}
func TestPerformance17ChordParametersBelongToTheirOwnNote(t *testing.T) {
	t.Parallel()
	a := form15Note("a")
	b := pitched("E", 4, "4", "quarter").withChord().withAttrs(` id="b" attack="1" release="2" dynamics="50"`)
	c := pitched("G", 4, "4", "quarter").withChord().withAttrs(` id="c"`)
	r, d := perf17Read(t, onePart(perf17Bar(a, b, c)), false)
	require.Len(t, perf17Kinds(d, "note"), 1)
	for _, id := range []string{"a", "b", "c"} {
		v, e := r.Notation.NotePerformanceTime(notationID(t, r.Notation, id))
		require.NoError(t, e)
		tempo16Fraction(t, v.WrittenStart, 0, 1)
		tempo16Fraction(t, v.WrittenEnd, 1, 4)
		if id == "b" {
			tempo16Fraction(t, v.Start, 1, 16)
			tempo16Fraction(t, v.End, 3, 8)
		} else {
			assert.Nil(t, v.Attack)
			assert.Nil(t, v.Release)
			tempo16Fraction(t, v.Start, 0, 1)
			tempo16Fraction(t, v.End, 1, 4)
		}
	}
}
func TestPerformance17SwingControlStraightAndExcludedPairs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body    string
		first, second xnote
		tail          any
		reason        string
	}{
		{"ratio", `<first>2</first><second>1</second>`, c4("2", "eighth"), c4("2", "eighth"), rest("12", "half"), ""},
		{"straight", `<straight/>`, c4("2", "eighth"), c4("2", "eighth"), rest("12", "half"), ""},
		{"missing type", `<first>2</first><second>1</second>`, c4("2", "eighth").withoutType(), c4("2", "eighth"), rest("12", "half"), "performance-swing-inapplicable"},
		{"duration mismatch", `<first>2</first><second>1</second>`, c4("1", "eighth"), c4("2", "eighth"), rest("13", "half"), "performance-swing-inapplicable"},
		{"dots", `<first>2</first><second>1</second>`, c4("2", "eighth").withDots(1), c4("2", "eighth"), rest("12", "half"), "performance-swing-inapplicable"},
		{"grace", `<first>2</first><second>1</second>`, c4("2", "eighth").asGrace(`<grace/>`), c4("2", "eighth"), rest("14", "half"), "performance-swing-inapplicable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := perf17Read(t, onePart(perf17Bar(`<sound><swing>`+tc.body+`</swing></sound>`, tc.first.withAttrs(` id="a"`), tc.second.withAttrs(` id="b"`), tc.tail)), false)
			decl := perf17Only(t, d, "swing")
			a, b := notationID(t, r.Notation, "a"), notationID(t, r.Notation, "b")
			before := material(t, r.Notation, "a")
			got, e := r.Notation.SwingPair(decl.Node, a, b)
			require.NoError(t, e)
			shareN, shareD := 2, 3
			if tc.name == "straight" {
				shareN, shareD = 1, 2
			}
			tempo16Fraction(t, got.FirstShare, shareN, shareD)
			tempo16Fraction(t, got.SecondShare, 1, shareD)
			if tc.reason != "" {
				assert.Equal(t, tc.reason, got.Reading.Reason)
			} else {
				tempo16Resolved(t, got.Reading)
				if tc.name == "ratio" {
					tempo16Fraction(t, got.FirstTime.End, 1, 6)
					tempo16Fraction(t, got.SecondTime.Start, 1, 6)
				} else {
					tempo16Fraction(t, got.FirstTime.End, 1, 8)
					tempo16Fraction(t, got.SecondTime.Start, 1, 8)
				}
				tempo16Fraction(t, got.SecondTime.End, 1, 4)
			}
			assert.Equal(t, before, material(t, r.Notation, "a"))
		})
	}
}
func TestPerformance17SwingAppliesOffsetsAfterRedistribution(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, onePart(perf17Bar(`<sound><swing><first>2</first><second>1</second></swing></sound>`, c4("2", "eighth").withAttrs(` id="a" release="1"`), c4("2", "eighth").withAttrs(` id="b" attack="-1"`), rest("12", "half"))), false)
	decl := perf17Only(t, d, "swing")
	a, b := notationID(t, r.Notation, "a"), notationID(t, r.Notation, "b")
	v, e := r.Notation.SwingPair(decl.Node, a, b)
	require.NoError(t, e)
	tempo16Resolved(t, v.Reading)
	tempo16Fraction(t, v.FirstTime.End, 11, 48)
	tempo16Fraction(t, v.SecondTime.Start, 5, 48)
	tempo16Fraction(t, v.FirstTime.WrittenEnd, 1, 8)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.GreaterOrEqual(t, len(local.Notes), 2)
	v, e = p.SwingPair(decl.Node, local.Notes[0].ID, local.Notes[1].ID)
	require.NoError(t, e)
	tempo16Resolved(t, v.Reading)
	tempo16Fraction(t, v.SecondTime.Start, 5, 48)
}

func TestPerformance17SwingRequiresMetricGridAndSameEffectiveDeclaration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		measure xmeasure
		reason  string
	}{
		{"implicit incomplete", meas("1", attributes(divisions("4"), timeSig("4", "4")), `<sound><swing><first>2</first><second>1</second></swing></sound>`, c4("2", "eighth").withAttrs(` id="a"`), c4("2", "eighth").withAttrs(` id="b"`)).implicit(), "performance-swing-metric-unavailable"},
		{"changed swing", perf17Bar(`<sound><swing><first>2</first><second>1</second></swing></sound>`, c4("2", "eighth").withAttrs(` id="a"`), `<sound><swing><straight/></swing></sound>`, c4("2", "eighth").withAttrs(` id="b"`), rest("12", "half")), "performance-swing-inapplicable"},
		{"off grid", perf17Bar(rest("2", "eighth"), `<sound><swing><first>2</first><second>1</second></swing></sound>`, c4("2", "eighth").withAttrs(` id="a"`), c4("2", "eighth").withAttrs(` id="b"`), rest("10", "half")), "performance-swing-metric-unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := perf17Read(t, onePart(tc.measure), false)
			decl := perf17Kinds(d, "swing")[0]
			v, e := r.Notation.SwingPair(decl.Node, notationID(t, r.Notation, "a"), notationID(t, r.Notation, "b"))
			require.NoError(t, e)
			assert.Equal(t, tc.reason, v.Reading.Reason)
			tempo16Fraction(t, v.FirstShare, 2, 3)
		})
	}
}

func TestPerformance17UnknownDivisionsNeverMeansZeroCorrection(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, onePart(meas("1", attributes(timeSig("4", "4")), c4("", "eighth").asGrace(`<grace/>`).withAttrs(` id="a" attack="1" release="-1"`))), false)
	note := perf17Only(t, d, "note")
	for _, tc := range []struct {
		field  string
		number int
	}{{"@attack", 1}, {"@release", -1}} {
		t.Run(tc.field, func(t *testing.T) {
			field := perf17Field(t, note, tc.field)
			perf17RawNumber(t, field.Raw, float64(tc.number))
			perf17Number(t, field.Value, tc.number, 1, "divisions")
		})
	}
	v, e := r.Notation.NotePerformanceTime(note.Node)
	require.NoError(t, e)
	assert.Nil(t, v.Attack)
	assert.Nil(t, v.Release)
	assert.Nil(t, v.Start)
	assert.Nil(t, v.End)
	assert.NotEqual(t, score.ResolutionResolved, v.AttackReading.Resolution)
	assert.NotEmpty(t, v.AttackReading.Reason)
}

func TestPerformance17VisitTimesUsePerformanceAxisAndKeepOwnRestrictions(t *testing.T) {
	t.Parallel()
	for _, tie := range []string{"", "start", "stop"} {
		t.Run("tie="+tie, func(t *testing.T) {
			t.Parallel()
			note := form15Note("a").withAttrs(` attack="-1" release="2"`)
			if tie != "" {
				note = note.withTie(tie)
			}
			r, _ := perf17Read(t, onePart(form15Bar("1", form15Forward(), note, form15Backward(` times="2"`))), false)
			p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			require.Len(t, local.Notes, 2)
			materialBefore := material(t, r.Notation, "a")
			for i, v := range local.Notes {
				got, e := p.NotePerformanceTime(v.ID)
				require.NoError(t, e)
				assert.Equal(t, v.ID, got.Visit)
				assert.Equal(t, v.Note, got.Note)
				tempo16Fraction(t, got.WrittenStart, i, 4)
				tempo16Fraction(t, got.WrittenEnd, i+1, 4)
				tempo16Fraction(t, got.Attack, -1, 16)
				tempo16Fraction(t, got.Release, 1, 8)
				if tie == "stop" {
					assert.Nil(t, got.Start)
					assert.Equal(t, "performance-tie-parameter", got.AttackReading.Reason)
				} else {
					tempo16Fraction(t, got.Start, 4*i-1, 16)
					tempo16Resolved(t, got.AttackReading)
				}
				if tie == "start" {
					assert.Nil(t, got.End)
					assert.Equal(t, "performance-tie-parameter", got.ReleaseReading.Reason)
				} else {
					tempo16Fraction(t, got.End, 2*i+3, 8)
					tempo16Resolved(t, got.ReleaseReading)
				}
			}
			assert.Equal(t, materialBefore, material(t, r.Notation, "a"))
			after, e := p.Data()
			require.NoError(t, e)
			assert.Equal(t, pd, after)
		})
	}
}
func TestPerformance17SwingPairGuardsAndSixteenths(t *testing.T) {
	t.Parallel()
	ratio := `<sound><swing><first>2</first><second>1</second></swing></sound>`
	for _, tc := range []struct {
		name   string
		bar    xmeasure
		reason string
	}{
		{"grouped meter", meas("1", attributes(divisions("4"), timeSig("3+2", "8")), ratio, c4("2", "eighth").withAttrs(` id="a"`), c4("2", "eighth").withAttrs(` id="b"`), rest("6", "quarter")), "performance-swing-metric-unavailable"},
		{"unresolved interchangeable meter", meas("1", attributes(divisions("4"), `<time><beats>4</beats><beat-type>4</beat-type><interchangeable><time-relation>equals</time-relation><beats>3</beats><beat-type>8</beat-type></interchangeable></time>`), ratio, c4("2", "eighth").withAttrs(` id="a"`), c4("2", "eighth").withAttrs(` id="b"`), rest("12", "half")), "performance-swing-metric-unavailable"},
		{"time modification", perf17Bar(ratio, c4("2", "eighth").withAttrs(` id="a"`).withTuplet(3, 2, ""), c4("2", "eighth").withAttrs(` id="b"`), rest("12", "half")), "performance-swing-inapplicable"},
		{"different voices", perf17Bar(ratio, c4("2", "eighth").withAttrs(` id="a"`), c4("2", "eighth").withAttrs(` id="b"`).withVoice("2"), rest("12", "half")), "performance-swing-inapplicable"},
		{"intermediate onset", perf17Bar(ratio, c4("2", "eighth").withAttrs(` id="a"`), backup("1"), c4("", "16th").asGrace(`<grace/>`).withAttrs(` id="between"`), `<forward><duration>1</duration></forward>`, c4("2", "eighth").withAttrs(` id="b"`), rest("12", "half")), "performance-swing-inapplicable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := perf17Read(t, onePart(tc.bar), false)
			decl := perf17Only(t, d, "swing")
			v, e := r.Notation.SwingPair(decl.Node, notationID(t, r.Notation, "a"), notationID(t, r.Notation, "b"))
			require.NoError(t, e)
			assert.Equal(t, tc.reason, v.Reading.Reason)
			tempo16Fraction(t, v.FirstShare, 2, 3)
			tempo16Fraction(t, v.SecondShare, 1, 3)
		})
	}
	for _, sixteenth := range []bool{false, true} {
		t.Run(map[bool]string{false: "eighth chord peers", true: "sixteenth chord peers"}[sixteenth], func(t *testing.T) {
			t.Parallel()
			typ, dur, tail := "eighth", "2", "12"
			sound := ratio
			endDen := 4
			firstDen := 6
			if sixteenth {
				typ, dur, tail = "16th", "1", "14"
				sound = `<sound><swing><first>2</first><second>1</second><swing-type>16th</swing-type></swing></sound>`
				endDen = 8
				firstDen = 12
			}
			f := onePart(perf17Bar(sound, c4(dur, typ).withAttrs(` id="a"`), pitched("E", 4, dur, typ).withChord().withAttrs(` id="a-peer"`), c4(dur, typ).withAttrs(` id="b"`), pitched("G", 4, dur, typ).withChord().withAttrs(` id="b-peer"`), rest(tail, "half")))
			r, d := perf17Read(t, f, false)
			v, e := r.Notation.SwingPair(perf17Only(t, d, "swing").Node, notationID(t, r.Notation, "a"), notationID(t, r.Notation, "b"))
			require.NoError(t, e)
			tempo16Resolved(t, v.Reading)
			tempo16Fraction(t, v.FirstTime.End, 1, firstDen)
			tempo16Fraction(t, v.SecondTime.Start, 1, firstDen)
			tempo16Fraction(t, v.SecondTime.End, 1, endDen)
			assert.Equal(t, notationID(t, r.Notation, "a"), v.FirstTime.Note)
			assert.Equal(t, notationID(t, r.Notation, "b"), v.SecondTime.Note)
		})
	}
}

func TestPerformance17DoesNotBypassMandatoryMissingMeterRefusal(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("4"), `<time><senza-misura/></time>`), `<sound><swing><first>2</first><second>1</second></swing></sound>`, c4("2", "eighth"), c4("2", "eighth")))
	_, e := musicxml.Import(decodeText(t, f.partwise()))
	assert.ErrorIs(t, e, musicxml.ErrNoMeter)
}
