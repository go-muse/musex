package musicxml_test

import (
	"math/big"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func input19Rat(t *testing.T, text string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(text)
	require.True(t, ok)
	return r
}

func input19Fraction(t *testing.T, actual fraction.Fraction, want *big.Rat) {
	t.Helper()
	f, err := fraction.FromBigRat(want)
	require.NoError(t, err)
	assert.True(t, actual.Equal(f), "want %s, got %s", want.RatString(), actual.String())
}

func TestInput19WithReportDoesNotChangeExactState(t *testing.T) {
	t.Parallel()
	text := onePart(materialBar(c4("4", "quarter").withAttrs(` id="a"`))).partwise()
	a := input19XML(t, text, musicxml.WithReport(true))
	b := input19XML(t, text, musicxml.WithReport(false))
	assert.True(t, a.Input.Equal(b.Input))
	assert.True(t, a.Notation.Equal(b.Notation))
	// IDs may differ; compare mathematical results and source paths instead.
	assert.Equal(t, material(t, a.Notation, "a").Time.Length.String(), material(t, b.Notation, "a").Time.Length.String())
}

func TestInput19ChordOwnEndsCueRestGraceAndCrossStaff(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>"),
		c4("1", "quarter").asCue().withStaff("1").withAttrs(` id="head"`),
		pitched("E", 4, "1", "quarter").asCue().withChord().withStaff("2").withAttrs(` id="peer"`),
		rest("1", "quarter").withStaff("1").withAttrs(` id="rest"`),
		c4("", "eighth").asGrace(`<grace/>`).withStaff("2").withoutVoice().withAttrs(` id="grace"`),
		c4("1", "quarter").withStaff("1").withAttrs(` id="ordinary"`)))
	input19Forms(t, f.partwise(), func(t *testing.T, r *musicxml.Result, _ string) {
		head, peer := material(t, r.Notation, "head"), material(t, r.Notation, "peer")
		assert.True(t, head.Cue)
		assert.True(t, peer.Cue)
		assert.True(t, peer.Chord)
		assert.Equal(t, head.Node, peer.Head)
		assert.Equal(t, "1/4", head.Time.End.String())
		assert.Equal(t, "1/4", peer.Time.End.String())
		assert.Equal(t, musicxml.MaterialRest, material(t, r.Notation, "rest").Kind)
		grace := material(t, r.Notation, "grace")
		assert.True(t, grace.Grace)
		assert.Nil(t, grace.Time.End)
		s := notationStructure(t, r.Notation)
		h, p, g := notationOccurrence(t, s, head.Node), notationOccurrence(t, s, peer.Node), notationOccurrence(t, s, grace.Node)
		assert.Equal(t, h.Voice.Target, p.Voice.Target)
		assert.NotEqual(t, h.Staff.Target, p.Staff.Target)
		assert.NotEqual(t, score.OriginExplicit, g.Voice.Origin)
		assert.NotEqual(t, h.Voice.Target, g.Voice.Target, "omitted voice is not an explicit voice inferred from staff")
	})
}

func TestInput19DivisionsCursorMovesAndDeferredOffsets(t *testing.T) {
	t.Parallel()
	const d = "1.25"
	text := onePart(meas("1", attributes(divisions(d), timeSig("4", "4")),
		c4("1", "quarter").withAttrs(` id="a"`), backup("1"), forward("0.5", "2"),
		pitched("E", 4, "0.5", "eighth").withVoice("2").withAttrs(` id="b" attack="0.1" release="0.2"`),
		attributes(divisions("2")), pitched("G", 4, "1", "eighth").withVoice("3").withAttrs(` id="c"`))).partwise()
	input19Forms(t, text, func(t *testing.T, r *musicxml.Result, _ string) {
		part := notationID(t, r.Notation, "P1")
		changes, err := r.Notation.DivisionsChanges(part)
		require.NoError(t, err)
		require.Len(t, changes, 2)
		input19Fraction(t, changes[0].Exact, input19Rat(t, d))
		scale := new(big.Rat).Mul(input19Rat(t, d), big.NewRat(4, 1))
		quarter := new(big.Rat).Inv(scale)
		input19Fraction(t, material(t, r.Notation, "a").Time.Length, quarter)
		moves, err := r.Notation.CursorMoves(score.StructureScope{Part: part})
		require.NoError(t, err)
		require.Len(t, moves, 2)
		input19Fraction(t, moves[0].Time.Length, quarter)
		input19Fraction(t, moves[1].Time.Length, new(big.Rat).Mul(quarter, big.NewRat(1, 2)))
		before := material(t, r.Notation, "b")
		v, err := r.Notation.NotePerformanceTime(before.Node)
		require.NoError(t, err)
		require.NotNil(t, v.Attack)
		require.NotNil(t, v.Release)
		input19Fraction(t, *v.Attack, new(big.Rat).Mul(quarter, input19Rat(t, "0.1")))
		input19Fraction(t, *v.Release, new(big.Rat).Mul(quarter, input19Rat(t, "0.2")))
		// Exact state must live in Notation, independently of editable Result.
		r.Input = nil
		r.Parts = nil
		r.Score = nil
		after, err := r.Notation.NotePerformanceTime(before.Node)
		require.NoError(t, err)
		assert.Equal(t, v, after)
	})
}

func TestInput19AllNumericConsumerFamilies(t *testing.T) {
	t.Parallel()
	const v = "0.1"
	f := onePart(materialBar(
		`<attributes><key><key-step>C</key-step><key-alter>`+v+`</key-alter></key><transpose><diatonic>0</diatonic><chromatic>`+v+`</chromatic></transpose></attributes>`,
		`<direction><direction-type><words default-x="`+v+`">authored</words></direction-type><offset>`+v+`</offset><sound tempo="60.1" dynamics="`+v+`"/></direction>`,
		`<harmony><root><root-step>C</root-step><root-alter>`+v+`</root-alter></root><kind>major</kind><offset>`+v+`</offset></harmony>`,
		c4("4", "quarter").withAlter(v).withAttrs(` id="a" dynamics="`+v+`"`).withNotations(`<technical><bend><bend-alter>`+v+`</bend-alter></bend></technical>`)))
	input19Forms(t, f.partwise(), func(t *testing.T, r *musicxml.Result, entry string) {
		for _, suffix := range []string{"attributes[2]/key/key-alter", "attributes[2]/transpose/chromatic", "direction/offset", "harmony/root/root-alter", "harmony/offset", "note/pitch/alter", "note/@dynamics", "direction/sound/@dynamics", "direction/direction-type/words/@default-x", "note/notations/technical/bend/bend-alter"} {
			input19Number(t, input19Field(t, r.Input, entry, "/score-partwise/part/measure/"+suffix), v, "1/10")
		}
		data, err := r.Notation.Tempos(notationID(t, r.Notation, "P1"))
		require.NoError(t, err)
		require.Len(t, data.Readings, 1)
		require.NotNil(t, data.Readings[0].Number.Lower)
		input19Fraction(t, *data.Readings[0].Number.Lower, input19Rat(t, "60.1"))
		keys, err := r.Notation.Keys(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, keys, 1)
		require.NotNil(t, keys[0].Signature)
		require.Len(t, keys[0].Signature.Signs, 1)
		input19Fraction(t, keys[0].Signature.Signs[0].Alter, input19Rat(t, v))
		perf, err := r.Notation.PerformanceNotation(notationID(t, r.Notation, "P1"))
		require.NoError(t, err)
		checked := false
		for _, declaration := range perf.Declarations {
			if declaration.Kind == "bend-alter" {
				for _, field := range declaration.Fields {
					if field.Name == "#text" && field.Value != nil && field.Value.Number != nil {
						input19Fraction(t, *field.Value.Number, input19Rat(t, v))
						checked = true
					}
				}
			}
		}
		assert.True(t, checked, "deferred performance reader must consume the exact bend operand")
		dynamics := 0
		velocity := new(big.Rat).Mul(input19Rat(t, v), big.NewRat(9, 10))
		for _, declaration := range perf.Declarations {
			for _, field := range declaration.Fields {
				if field.Name == "@dynamics" && field.Value != nil && field.Value.Number != nil {
					assert.Equal(t, "number", field.Value.Kind)
					assert.Equal(t, "midi1-velocity", field.Value.Unit)
					input19Fraction(t, *field.Value.Number, velocity)
					dynamics++
				}
			}
		}
		assert.GreaterOrEqual(t, dynamics, 2, "note and sound dynamics are independent exact operands")
		authored, err := r.Notation.AuthoredNotation(notationID(t, r.Notation, "P1"))
		require.NoError(t, err)
		checked = false
		for _, declaration := range authored.Declarations {
			if declaration.Kind != "root-alter" {
				continue
			}
			for _, field := range declaration.Fields {
				if field.Name == "#text" && field.Value != nil && field.Value.Number != nil {
					assert.Equal(t, "number", field.Value.Kind)
					assert.Equal(t, "semitones", field.Value.Unit)
					input19Fraction(t, *field.Value.Number, input19Rat(t, v))
					checked = true
				}
			}
		}
		assert.True(t, checked, "authored root-alter normalization must consume the exact semitone scalar")
	})
}

func TestInput19RepeatedVisitsUseModelImmutableOperands(t *testing.T) {
	t.Parallel()
	const tiny = "0.125"
	const length = "1.25"
	f := onePart(form15Bar("A", form15Forward(), attributes(divisions("1")),
		c4(length, "quarter").withAttrs(` id="a" attack="`+tiny+`" release="`+tiny+`"`), form15Backward(` times="2"`)))
	r := input19XML(t, f.partwise())
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.Len(t, local.Notes, 2)
	assert.NotEqual(t, local.Notes[0].ID, local.Notes[1].ID)
	assert.Equal(t, local.Notes[0].Note, local.Notes[1].Note)
	// The slightly overfull source measure has this exact length; each pass
	// adds it again. The oracle uses decimal rational arithmetic, never floats.
	duration := new(big.Rat).Quo(input19Rat(t, length), big.NewRat(4, 1))
	adjustment := new(big.Rat).Quo(input19Rat(t, tiny), big.NewRat(4, 1))
	check := func() {
		t.Helper()
		fresh, err := p.Data()
		require.NoError(t, err)
		part := form15Local(t, fresh)
		require.True(t, part.Complete)
		require.NotNil(t, part.Duration)
		input19Fraction(t, *part.Duration, new(big.Rat).Mul(duration, big.NewRat(2, 1)))
		require.Len(t, part.Notes, 2)
		for i, visit := range part.Notes {
			start := new(big.Rat).Mul(duration, big.NewRat(int64(i), 1))
			end := new(big.Rat).Add(start, duration)
			require.NotNil(t, visit.Start)
			require.NotNil(t, visit.End)
			input19Fraction(t, *visit.Start, start)
			input19Fraction(t, *visit.End, end)
			assert.Equal(t, score.ResolutionResolved, visit.Timing.Resolution)
			v, err := p.NotePerformanceTime(visit.ID)
			require.NoError(t, err)
			for _, bound := range []struct {
				got  *fraction.Fraction
				want *big.Rat
			}{{v.WrittenStart, start}, {v.WrittenEnd, end}, {v.Attack, adjustment}, {v.Release, adjustment},
				{v.Start, new(big.Rat).Add(start, adjustment)}, {v.End, new(big.Rat).Add(end, adjustment)}} {
				require.NotNil(t, bound.got)
				input19Fraction(t, *bound.got, bound.want)
			}
			assert.Equal(t, score.ResolutionResolved, v.Bounds.Resolution)
		}
		require.NotEmpty(t, part.Steps)
		require.NotNil(t, part.Steps[0].Start)
		input19Fraction(t, *part.Steps[0].Start, big.NewRat(0, 1))
		elapsed := big.NewRat(0, 1)
		for _, step := range part.Steps {
			require.NotNil(t, step.Start)
			require.NotNil(t, step.End)
			input19Fraction(t, *step.Start, elapsed)
			assert.False(t, step.End.Less(*step.Start))
			elapsed = input19Rat(t, step.End.String())
		}
		assert.Zero(t, elapsed.Cmp(new(big.Rat).Mul(duration, big.NewRat(2, 1))))
	}
	check()
	r.Input = new(musicxml.Input)
	r.Parts = nil
	r.Score = nil
	local.Notes[0].Start = new(fraction.FromInt(99))
	local.Notes[1].End = new(fraction.FromInt(99))
	local.Duration = new(fraction.FromInt(99))
	check()
}
