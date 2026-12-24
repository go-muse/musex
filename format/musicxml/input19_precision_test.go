package musicxml_test

import (
	"math/big"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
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

func TestInput19PrecisionEndToEnd(t *testing.T) {
	t.Parallel()
	const long = "1.00000000000000000001"
	text := onePart(meas("1", attributes(divisions("1"), timeSig("4", "4")),
		c4("1", "quarter").withAttrs(` id="short"`), pitched("D", 4, long, "quarter").withAttrs(` id="long"`))).partwise()
	input19Forms(t, text, func(t *testing.T, r *musicxml.Result, entry string) {
		root := "/score-partwise/part/measure"
		input19Number(t, input19Field(t, r.Input, entry, root+"/note/duration"), "1", "1")
		field := input19Field(t, r.Input, entry, root+"/note[2]/duration")
		input19Number(t, field, long, "100000000000000000001/100000000000000000000")
		assert.Equal(t, mx.ModelValueRounded, field.Model)
		for _, property := range []string{"content", "number", "presence", "origin", "occurrence"} {
			input19FidelityState(t, r.Input, entry, field.Address.Path, property, musicxml.FidelityPreserved)
		}
		projection := input19FidelityState(t, r.Input, entry, field.Address.Path, "model-projection", musicxml.FidelityTransformed)
		assert.NotEmpty(t, projection.Reason)
		a, b := material(t, r.Notation, "short"), material(t, r.Notation, "long")
		assertMaterialTime(t, a, "0/1", "1/4", "1/4")
		assertMaterialTime(t, b, "1/4", "100000000000000000001/400000000000000000000", "200000000000000000001/400000000000000000000")
		assert.True(t, a.Time.Length.Less(b.Time.Length), "rounded float equality must not hide a strict duration order")
		sounds := r.Parts[0].Track.MustSounds()
		require.Len(t, sounds, 2)
		assert.Equal(t, "1/4", sounds[0].Time.End.String())
		assert.Equal(t, "200000000000000000001/400000000000000000000", sounds[1].Time.End.String())
		at, err := r.Notation.MaterialAt(score.StructureScope{Part: notationID(t, r.Notation, "P1")}, score.StructurePoint{Measure: b.Time.Start.Measure, Offset: fraction.MustNew(1, 2)})
		require.NoError(t, err)
		require.Len(t, at, 1, "long note remains active strictly after the rounded end")
		assert.Equal(t, b.Node, at[0].Node)
		checks := r.Input.Checks()
		require.NotNil(t, checks.Projection)
		assert.ErrorIs(t, checks.Projection, mx.ErrInexactProjection)
		assert.Equal(t, musicxml.CheckPassed, checks.Musex)
	})
}

func TestInput19MathematicalNotationEquality(t *testing.T) {
	t.Parallel()
	makeText := func(v string) string {
		return onePart(meas("1", attributes(divisions("1"), timeSig("4", "4")), c4(v, "half"))).partwise()
	}
	a := input19XML(t, makeText("+0002.00"))
	b := input19XML(t, makeText("2.0"))
	c := input19XML(t, makeText("2.00000000000000000001"))
	assert.False(t, a.Input.Equal(b.Input))
	assert.False(t, a.Equal(b))
	assert.True(t, a.Notation.Equal(b.Notation))
	assert.False(t, b.Notation.Equal(c.Notation), "different exact values with identical float projections are musical differences")
	for _, r := range []*musicxml.Result{a, b} {
		input19Number(t, input19Field(t, r.Input, "", "/score-partwise/part/measure/note/duration"), "", "2")
	}
}

func TestInput19DivisionsCursorMovesAndDeferredOffsets(t *testing.T) {
	t.Parallel()
	const d = "1.00000000000000000001"
	text := onePart(meas("1", attributes(divisions(d), timeSig("4", "4")),
		c4("1", "quarter").withAttrs(` id="a"`), backup("1"), forward("0.5", "2"),
		pitched("E", 4, "0.5", "eighth").withVoice("2").withAttrs(` id="b" attack="0.00000000000000000001" release="0.00000000000000000002"`),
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
		input19Fraction(t, *v.Attack, new(big.Rat).Mul(quarter, input19Rat(t, "0.00000000000000000001")))
		input19Fraction(t, *v.Release, new(big.Rat).Mul(quarter, input19Rat(t, "0.00000000000000000002")))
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
	const v = "0.50000000000000000001"
	f := onePart(materialBar(
		`<attributes><key><key-step>C</key-step><key-alter>`+v+`</key-alter></key><transpose><diatonic>0</diatonic><chromatic>`+v+`</chromatic></transpose></attributes>`,
		`<direction><direction-type><words default-x="`+v+`">authored</words></direction-type><offset>`+v+`</offset><sound tempo="60.00000000000000000001" dynamics="`+v+`"/></direction>`,
		`<harmony><root><root-step>C</root-step><root-alter>`+v+`</root-alter></root><kind>major</kind><offset>`+v+`</offset></harmony>`,
		c4("4", "quarter").withAlter(v).withAttrs(` id="a" dynamics="`+v+`"`).withNotations(`<technical><bend><bend-alter>`+v+`</bend-alter></bend></technical>`)))
	input19Forms(t, f.partwise(), func(t *testing.T, r *musicxml.Result, entry string) {
		for _, suffix := range []string{"attributes[2]/key/key-alter", "attributes[2]/transpose/chromatic", "direction/offset", "harmony/root/root-alter", "harmony/offset", "note/pitch/alter", "note/@dynamics", "direction/sound/@dynamics", "direction/direction-type/words/@default-x", "note/notations/technical/bend/bend-alter"} {
			input19Number(t, input19Field(t, r.Input, entry, "/score-partwise/part/measure/"+suffix), v, "50000000000000000001/100000000000000000000")
		}
		data, err := r.Notation.Tempos(notationID(t, r.Notation, "P1"))
		require.NoError(t, err)
		require.Len(t, data.Readings, 1)
		require.NotNil(t, data.Readings[0].Number.Lower)
		input19Fraction(t, *data.Readings[0].Number.Lower, input19Rat(t, "60.00000000000000000001"))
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

func TestInput19NotationEqualityIncludesExactPitchOperands(t *testing.T) {
	t.Parallel()
	makeText := func(alter string) string { return onePart(materialBar(c4("4", "quarter").withAlter(alter))).partwise() }
	a := input19XML(t, makeText("0.5"))
	b := input19XML(t, makeText("0.50000000000000000001"))
	assert.False(t, a.Notation.Equal(b.Notation), "identical raw float projections cannot hide different pitch operands")
}

func TestInput19RepeatedVisitsUseExactImmutableOperands(t *testing.T) {
	t.Parallel()
	const tiny = "0.00000000000000000001"
	const length = "1.00000000000000000001"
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

func TestInput19ExactPlaybackBoundaryChangesStateAndApplicability(t *testing.T) {
	t.Parallel()
	const offset = "1.00000000000000000001"
	f := onePart(meas("1", form15Forward(), attributes(divisions("1"), timeSig("4", "4")),
		`<direction><direction-type><words>initial</words></direction-type><staff>1</staff><sound pizzicato="no"/></direction>`,
		`<direction><direction-type><words>later</words></direction-type><staff>1</staff><sound pizzicato="yes"><offset>`+offset+`</offset></sound></direction>`,
		c4("1", "quarter").withAttrs(` id="a"`), pitched("E", 4, "1", "quarter").withAttrs(` id="b"`),
		pitched("G", 4, "1", "quarter").withAttrs(` id="c"`), form15Backward(` times="2"`)))
	input19Forms(t, f.partwise(), func(t *testing.T, r *musicxml.Result, _ string) {
		part := notationID(t, r.Notation, "P1")
		staff := rhythmStaffScope(t, r.Notation, "b").Staff
		require.NotZero(t, staff)
		data, err := r.Notation.PerformanceNotation(part)
		require.NoError(t, err)
		var future score.StructureID
		for _, declaration := range data.Declarations {
			for _, field := range declaration.Fields {
				if declaration.Kind == "sound" && field.Name == "@pizzicato" && field.Value != nil && field.Value.Flag != nil && *field.Value.Flag {
					future = declaration.Node
				}
			}
		}
		require.NotZero(t, future)
		p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
		require.Len(t, form15Local(t, pd).Notes, 6)
		check := func() {
			t.Helper()
			for _, tc := range []struct {
				id     string
				active bool
			}{{"b", false}, {"c", true}} {
				query := musicxml.PlaybackQuery{Part: part, Note: notationID(t, r.Notation, tc.id)}
				context, err := r.Notation.SourcePlayback(query)
				require.NoError(t, err)
				perf17Flag(t, perf17Slot(t, context.State, "pizzicato").Value, tc.active)
				app, err := r.Notation.PerformanceApplies(future, query)
				require.NoError(t, err)
				assert.Equal(t, new(tc.active), app.Reached)
				assert.Equal(t, new(tc.active), app.Active)
				for index, visit := range form15Local(t, pd).Notes {
					if visit.Note != query.Note {
						continue
					}
					replay, err := p.PlaybackForVisit(visit.ID, musicxml.PlaybackSelection{})
					require.NoError(t, err)
					perf17Flag(t, perf17Slot(t, replay.State, "pizzicato").Value, tc.active)
					app, err = p.PerformanceApplies(future, visit.ID, musicxml.PlaybackSelection{})
					require.NoError(t, err)
					// On the second pass the previous pass's future declaration
					// has been reached, even though the newly visited "no" reset
					// now controls State. Applicability is not effective state.
					reached := tc.active || index >= 3
					assert.Equal(t, new(reached), app.Reached)
					assert.Equal(t, new(reached), app.Active)
				}
			}
			at := *material(t, r.Notation, "b").Time.Start
			for _, tc := range []struct {
				at   *big.Rat
				want bool
			}{
				{big.NewRat(1, 4), false}, {new(big.Rat).Quo(input19Rat(t, offset), big.NewRat(4, 1)), true},
			} {
				x, err := fraction.FromBigRat(tc.at)
				require.NoError(t, err)
				q := musicxml.PlaybackQuery{Part: part, At: &musicxml.FormBoundary{Measure: at.Measure, Edge: "point", Offset: &x}, Selection: musicxml.PlaybackSelection{Staff: staff}}
				context, err := r.Notation.SourcePlayback(q)
				require.NoError(t, err)
				perf17Flag(t, perf17Slot(t, context.State, "pizzicato").Value, tc.want)
			}
		}
		check()
		r.Input = nil
		r.Parts = nil
		for i := range data.Declarations {
			data.Declarations[i].Fields = nil
			data.Declarations[i].Position.Boundary = nil
		}
		check()
	})
}

func TestInput19TieMatchingUsesExactPitchAndEnd(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		first, last xnote
		between     []any
	}{
		{"pitch", c4("1", "quarter").withAlter("0.5"), c4("1", "quarter").withAlter("0.50000000000000000001"), nil},
		{"time", c4("1", "quarter"), c4("1", "quarter"), []any{forward("0.00000000000000000001", "1")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := []any{attributes(divisions("1"), timeSig("4", "4")), tc.first.withTie("start").withAttrs(` id="a"`)}
			items = append(items, tc.between...)
			items = append(items, tc.last.withTie("stop").withAttrs(` id="b"`))
			input19Forms(t, onePart(meas("1", items...)).partwise(), func(t *testing.T, r *musicxml.Result, _ string) {
				relations := nrRelations(t, r.Notation)
				require.Len(t, relations, 2, "distinct exact operands cannot form a complete tie through float equality")
				for _, relation := range relations {
					assert.Equal(t, musicxml.NoteRelationUnresolved, relation.Form)
					assert.NotEqual(t, score.ResolutionResolved, relation.Endpoints.Resolution)
					assert.Zero(t, relation.Start)
					assert.Zero(t, relation.Stop)
				}
				_, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				for _, tie := range form15Local(t, pd).Ties {
					assert.NotEqual(t, score.ResolutionResolved, tie.Reading.Resolution)
					assert.Nil(t, tie.Start)
					assert.Nil(t, tie.Stop)
				}
			})
		})
	}
}

func TestInput19WithReportDoesNotChangeExactState(t *testing.T) {
	t.Parallel()
	text := onePart(materialBar(c4("4.00000000000000000001", "quarter").withAttrs(` id="a"`))).partwise()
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
		c4("1.00000000000000000001", "quarter").asCue().withStaff("1").withAttrs(` id="head"`),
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
		assert.Equal(t, "100000000000000000001/400000000000000000000", head.Time.End.String())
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

func TestInput19ExactIntegerComparisonsInTransposeAndHarmony(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(`<attributes><transpose><diatonic>1</diatonic><chromatic>2.00000000000000000001</chromatic></transpose></attributes>`,
		`<harmony><root><root-step>C</root-step><root-alter>1.00000000000000000001</root-alter></root><kind>major</kind></harmony>`,
		c4("4", "quarter").withAttrs(` id="a"`), pitched("E", 4, "4", "quarter").withChord(), pitched("G", 4, "4", "quarter").withChord()))
	input19Forms(t, f.partwise(), func(t *testing.T, r *musicxml.Result, entry string) {
		transposes, err := r.Notation.Transposes(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, transposes, 1)
		assert.Equal(t, score.ResolutionUnavailable, transposes[0].Applicability.Resolution)
		assert.Equal(t, "transpose-chromatic-unavailable", transposes[0].Applicability.Reason)
		assert.Equal(t, musicxml.PitchWritten, r.Parts[0].PitchMode, "fractional exact chromatic cannot become integral through float projection")
		require.Len(t, r.Parts[0].Harmonies, 1)
		comparison, err := r.CompareHarmony(r.Parts[0].Harmonies[0].ID())
		require.NoError(t, err)
		assert.Equal(t, musicxml.HarmonyUnavailable, comparison.Status)
		assert.Equal(t, "unsupported-pitch", comparison.Reason, "nonintegral exact root alteration cannot become an integral sharp")
		input19FidelityState(t, r.Input, entry, "/score-partwise/part/measure/harmony/root/root-alter", "interpretation", musicxml.FidelityUnavailable)
	})
}

func TestInput19DeferredTempoUsesExactSoundAndOffset(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("1"), timeSig("4", "4")),
		`<direction><direction-type><words>tempo</words></direction-type><offset sound="yes">0.00000000000000000001</offset><sound tempo="60.00000000000000000001"/></direction>`, c4("4", "whole")))
	input19Forms(t, f.partwise(), func(t *testing.T, r *musicxml.Result, _ string) {
		part := notationID(t, r.Notation, "P1")
		data, err := r.Notation.Tempos(part)
		require.NoError(t, err)
		require.Len(t, data.Declarations, 1, "generic words are not a second tempo declaration")
		timeline, err := r.Notation.SourceTempo(tempo16Options(part))
		require.NoError(t, err)
		td, err := timeline.Data()
		require.NoError(t, err)
		var found bool
		for _, event := range td.Events {
			if event.QPM != nil {
				found = true
				input19Fraction(t, *event.QPM, input19Rat(t, "60.00000000000000000001"))
				require.NotNil(t, event.Position)
				assert.Equal(t, "1/400000000000000000000", event.Position.String())
			}
		}
		assert.True(t, found)
		for i := range data.Declarations {
			if data.Declarations[i].Sound != nil {
				*data.Declarations[i].Sound = 999
			}
		}
		r.Input = nil
		fresh, err := r.Notation.SourceTempo(tempo16Options(part))
		require.NoError(t, err)
		assert.True(t, timeline.Equal(fresh))
	})
}
