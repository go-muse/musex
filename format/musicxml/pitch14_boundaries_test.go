package musicxml_test

import (
	"fmt"
	"math"
	"math/big"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPitch14OctaveUnknownPositionAndSelector(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, staff, reason string }{{"unknown number", "1", "octave-shift-number-unavailable"}, {"unknown staff", "0", "octave-shift-context-unavailable"}, {"unknown time", "1", "octave-shift-position-unavailable"}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			number := "1"
			if tt.name == "unknown number" {
				number = "0"
			}
			f := onePart(bar1(pitch14Shift("down", ` number="`+number+`"`, `<staff>`+tt.staff+`</staff>`), c4("1", "quarter"), pitch14Shift("stop", ` number="`+number+`"`, `<staff>`+tt.staff+`</staff>`)))
			if tt.name == "unknown time" {
				f = onePart(meas("1", attributes(timeSig("4", "4")), pitch14Shift("down", ` number="1"`, `<offset>1</offset><staff>1</staff>`), pitch14Shift("stop", ` number="1"`, `<offset>1</offset><staff>1</staff>`), c4("", "eighth").asGrace(`<grace/>`)))
			}
			pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				ms, e := n.OctaveShifts(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, ms, 2)
				ss, e := n.OctaveShiftSpans(score.StructureScope{})
				require.NoError(t, e)
				expected := 2
				if tt.name == "unknown time" {
					expected = 1
				}
				require.Len(t, ss, expected)
				for _, span := range ss {
					assert.Zero(t, span.Start)
					assert.Zero(t, span.Stop)
					assert.Empty(t, span.Continues)
					pitch14Status(t, span.Endpoints, score.ResolutionUnavailable, tt.reason, span.Markers...)
					pitch14Status(t, span.Applicability, score.ResolutionUnavailable, "octave-shift-applicability-not-supported", span.Markers...)
				}
			})
		})
	}
}

func TestPitch14OctaveUsesMusicalOrderButReturnsSourceOrder(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(c4("2", "half"), pitch14Shift("stop", "", `<staff>1</staff>`), backup("2"), pitch14Shift("down", "", `<staff>1</staff>`), c4("2", "half").withVoice("2"), pitch14Shift("down", "", `<staff>1</staff>`), c4("1", "quarter").withVoice("2"), pitch14Shift("stop", "", `<staff>1</staff>`)))
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ms, e := n.OctaveShifts(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, ms, 4)
		ss, e := n.OctaveShiftSpans(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, ss, 2)
		assert.Equal(t, ms[0].Node, ss[0].Key)
		assert.Equal(t, ms[1].Node, ss[0].Start)
		assert.Equal(t, ms[0].Node, ss[0].Stop)
		assert.Equal(t, []score.StructureID{ms[0].Node, ms[1].Node}, ss[0].Markers)
		assert.Equal(t, ms[2].Node, ss[1].Start)
		assert.Equal(t, ms[3].Node, ss[1].Stop)
		for _, s := range ss {
			pitch14Status(t, s.Endpoints, score.ResolutionResolved, "")
		}
		o := notationOccurrence(t, notationStructure(t, n), ms[0].Node)
		scope := score.StructureScope{Part: o.Part, Staff: o.Staff.Target}
		filtered, e := n.OctaveShiftSpans(scope)
		require.NoError(t, e)
		assert.Equal(t, ss, filtered)
	})
}

func TestPitch14UnknownSoundTimeIsUnplacedNotTimeZero(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(direction(wordsType(""), `<sound><midi-instrument id="I1"><midi-program>2</midi-program></midi-instrument><offset>0</offset></sound>`), c4w().withAttrs(` id="a"`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"))}
	graceMaterialForms(t, f, func(t *testing.T, doc mx.Document) {
		in := notationAliasCarriers(t, doc)
		require.NotNil(t, in.directions[0].Sound.Offset)
		in.directions[0].Sound.Offset.Value = mx.Divisions(math.NaN())
	}, func(t *testing.T, r *musicxml.Result, _ bool) {
		n := r.Notation
		part := notationID(t, n, "P1")
		defs, e := n.ScoreInstruments(part)
		require.NoError(t, e)
		states, e := n.InstrumentStates(part)
		require.NoError(t, e)
		require.Len(t, states, 1)
		assert.Nil(t, states[0].Point)
		at := *material(t, n, "a").Time.Start
		ctx, e := n.InstrumentAt(defs[0].Node, at)
		require.NoError(t, e)
		assert.Equal(t, []score.StructureID{defs[0].Node}, ctx.Declarations)
		assert.Equal(t, []score.StructureID{states[0].Node}, ctx.Unplaced)
		assert.Empty(t, ctx.Unresolved)
		assert.Equal(t, new(uint64(2)), states[0].MIDI.Program)
	})
}

func TestPitch14ContextOverflowAndQueryOrder(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(attributes(pitch14Clef("", "G", "")), c4w()), meas("2", c4w().withAttrs(` id="a"`)))
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ctx, e := n.PitchContextForNote(notationID(t, n, "a"))
		require.NoError(t, e)
		scope := pitch14Scope(t, n, "a")
		point := *ctx.Point
		point.Order = math.MaxInt
		got, e := n.PitchContextAt(scope, point)
		require.NoError(t, e)
		assert.Equal(t, ctx.Clef, got.Clef)
		point.Offset = fraction.MustFromBigInt(fraction.MaxComponentBig(), big.NewInt(1))
		overflow, e := n.PitchContextAt(scope, point)
		require.NoError(t, e)
		assert.Equal(t, score.ResolutionUnavailable, overflow.Location.Resolution)
		assert.Equal(t, "position-unavailable", overflow.Location.Reason)
		assert.Zero(t, overflow.Clef.Node)
		assert.Equal(t, "pitch-selection-unavailable", overflow.Clef.Status.Reason)
	})
}

func TestPitch14ForPartTargetZeroAndMissingClef(t *testing.T) {
	t.Parallel()
	for _, number := range []string{"", "0", "1"} {
		t.Run(number, func(t *testing.T) {
			t.Parallel()
			attr := ""
			if number != "" {
				attr = ` number="` + number + `"`
			}
			pitch14Forms(t, onePart(bar1(attributes(`<for-part`+attr+`><part-transpose><chromatic>0</chromatic></part-transpose></for-part>`), c4w())), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				rows, e := n.ForParts(notationID(t, n, "P1"))
				require.NoError(t, e)
				require.Len(t, rows, 1)
				v := rows[0]
				assert.Nil(t, v.Clef)
				assert.Zero(t, v.ClefNode)
				assert.NotZero(t, v.TransposeNode)
				assert.Nil(t, v.Transpose.Double)
				if number == "0" {
					pitch14Status(t, v.TargetReading, score.ResolutionUnavailable, "for-part-target-unavailable", v.Node)
				} else {
					pitch14Status(t, v.TargetReading, score.ResolutionResolved, "")
				}
				if number == "" {
					assert.Nil(t, v.Number)
				}
				active, e := n.Transposes(score.StructureScope{})
				require.NoError(t, e)
				assert.Empty(t, active)
			})
		})
	}
}

func TestPitch14UnplacedTuningDoesNotInventEffectiveState(t *testing.T) {
	t.Parallel()
	for _, unknownTime := range []bool{false, true} {
		t.Run(fmt.Sprint(unknownTime), func(t *testing.T) {
			t.Parallel()
			scord := directionType(`<scordatura><accord><tuning-step>E</tuning-step><tuning-octave>4</tuning-octave></accord></scordatura>`)
			details := `<staff-details number="0"><capo>0</capo></staff-details>`
			f := onePart(bar1(attributes(details), direction(scord, `<staff>0</staff>`), c4w().withAttrs(` id="a"`)))
			if unknownTime {
				f = onePart(meas("1", attributes(timeSig("4", "4"), details), direction(scord, `<offset>1</offset><staff>1</staff>`), c4("", "eighth").asGrace(`<grace/>`).withAttrs(` id="a"`)))
			}
			pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				ds, e := n.StaffDetails(score.StructureScope{})
				require.NoError(t, e)
				sc, e := n.Scordaturas(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, ds, 1)
				require.Len(t, sc, 1)
				pitch14Status(t, ds[0].ScopeReading, score.ResolutionUnavailable, "staff-unavailable", ds[0].Node)
				ctx, e := n.PitchContextForNote(notationID(t, n, "a"))
				require.NoError(t, e)
				assert.Empty(t, ctx.Tuning.StaffDetails)
				assert.Empty(t, ctx.Tuning.Scordaturas)
				assert.Equal(t, []score.StructureID{ds[0].Node, sc[0].Node}, ctx.Tuning.Unplaced)
				pitch14Status(t, ctx.Tuning.Composition, score.ResolutionUnavailable, "tuning-composition-not-supported", ctx.Tuning.Unplaced...)
			})
		})
	}
}

func TestPitch14PartFallbackIncludesOverriddenInvalidTranspose(t *testing.T) {
	t.Parallel()
	for _, mode := range []musicxml.PitchMode{musicxml.PitchWritten, musicxml.PitchSounding} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			t.Parallel()
			f := transposed([]string{tr("", "-2"), tr("-1", "-2"), tr("1", "1.5")}, c5("4", "whole").withAttrs(` id="a"`))
			n := notationImport(t, f, false, musicxml.WithPitchMode(mode), musicxml.WithReport(false)).Notation
			ts, e := n.Transposes(score.StructureScope{})
			require.NoError(t, e)
			require.Len(t, ts, 3)
			part, e := n.PitchModeForPart(notationID(t, n, "P1"))
			require.NoError(t, e)
			assert.Equal(t, []score.StructureID{ts[0].Node, ts[2].Node}, part.Blockers)
			assert.Equal(t, musicxml.PitchWritten, part.Applied)
			pitch14Status(t, part.Applicability, score.ResolutionUnavailable, "transpose-part-unavailable", part.Blockers...)
			assert.Equal(t, "C5", noteText(material(t, n, "a").Note))
		})
	}
}

func TestPitch14StaffOnlyScopeRequiresPart(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(attributes(`<key><fifths>0</fifths></key>`, tr("0", "0")), c4w().withStaff("1").withAttrs(` id="local-note"`)))
	f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{bar1(attributes(`<key><fifths>2</fifths></key>`, tr("-1", "-2")), c4w().withStaff("1").withAttrs(` id="foreign-note"`))}})
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		for _, id := range []string{"local-note", "foreign-note"} {
			scope := pitch14Scope(t, n, id)
			ks, e := n.Keys(scope)
			require.NoError(t, e)
			require.Len(t, ks, 1)
			ts, e := n.Transposes(scope)
			require.NoError(t, e)
			require.Len(t, ts, 1)
			assert.Equal(t, scope.Part, ks[0].Scope.Part)
			assert.Equal(t, scope.Part, ts[0].Scope.Part)
			_, e = n.Keys(score.StructureScope{Staff: scope.Staff})
			assert.ErrorIs(t, e, musicxml.ErrNotation)
			_, e = n.Transposes(score.StructureScope{Staff: scope.Staff})
			assert.ErrorIs(t, e, musicxml.ErrNotation)
		}
	})
}
