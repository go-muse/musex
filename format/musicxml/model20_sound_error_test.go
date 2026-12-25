package musicxml_test

import (
	"math"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/meter"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModel20SoundNumericSelectionPreservesPlace(t *testing.T) {
	t.Parallel()
	for _, nested := range []bool{false, true} {
		t.Run(map[bool]string{false: "standalone", true: "direction"}[nested], func(t *testing.T) {
			t.Parallel()
			base := "/score-partwise/part/measure/sound"
			if nested {
				base = "/score-partwise/part/measure/direction/sound"
			}
			for _, tc := range []struct {
				name          string
				tempo, offset float64
				kind          error
				path, reason  string
			}{
				{name: "valid baseline", tempo: 60, offset: 0},
				{name: "tempo alone", tempo: math.MaxFloat64, offset: 0, kind: musicxml.ErrOutOfRange, path: base + "/@tempo", reason: "fraction-range"},
				{name: "offset alone", tempo: 60, offset: math.NaN(), kind: musicxml.ErrInconsistent, path: base + "/offset", reason: "non-finite-model"},
				{name: "joint operands select tempo", tempo: math.MaxFloat64, offset: math.NaN(), kind: musicxml.ErrOutOfRange, path: base + "/@tempo", reason: "fraction-range"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					doc := decodeText(t, onePart(meas("7", attributes(divisions("1"), timeSig("4", "4")), c4("1", "quarter"), model20SoundXML(nested), c4("3", "half"))).partwise())
					pw, ok := mx.AsScorePartwise(doc)
					require.True(t, ok)
					found := false
					for _, item := range pw.Part[0].Measure[0].Content {
						sound := item.Sound
						if item.Direction != nil {
							sound = item.Direction.Sound
						}
						if sound != nil {
							require.NotNil(t, sound.Tempo)
							require.NotNil(t, sound.Offset)
							*sound.Tempo = mx.NonNegativeDecimal(tc.tempo)
							sound.Offset.Value = mx.Divisions(tc.offset)
							found = true
						}
					}
					require.True(t, found, "fixture has one sound")
					result, err := musicxml.Import(doc)
					if tc.kind == nil {
						require.NoError(t, err)
						require.NotNil(t, result)
						return
					}
					require.Error(t, err)
					assert.Nil(t, result)
					assert.ErrorIs(t, err, tc.kind)
					var failure *musicxml.Error
					require.ErrorAs(t, err, &failure)
					assert.Equal(t, refusalPlace(1, "7", "1/4"), failure.Place, "numeric selection preserves the sound's traversal context")
					assert.Equal(t, tc.reason, failure.Reason)
					require.NotNil(t, failure.Field)
					assert.Equal(t, tc.path, failure.Field.Address.Path)
					require.NotNil(t, failure.Input)
					ranks := map[string]int{}
					for i, f := range failure.Input.Fields() {
						ranks[f.Address.Path] = i
					}
					require.Contains(t, ranks, base+"/@tempo")
					require.Contains(t, ranks, base+"/offset")
					assert.Less(t, ranks[base+"/@tempo"], ranks[base+"/offset"], "attribute precedes the element operand in model Fields")
				})
			}
		})
	}
}

func TestModel20SoundDivisionsBarrierBeforeTempo(t *testing.T) {
	t.Parallel()
	for _, nested := range []bool{false, true} {
		t.Run(map[bool]string{false: "standalone", true: "direction"}[nested], func(t *testing.T) {
			t.Parallel()
			for _, tc := range []struct {
				name          string
				tempo, offset float64
				numeric       bool
			}{
				{name: "ordinary tempo and offset", tempo: 60, offset: 0},
				{name: "large tempo behind divisions barrier", tempo: math.MaxFloat64, offset: 0},
				{name: "numeric offset before barrier", tempo: 60, offset: math.NaN(), numeric: true},
				{name: "numeric offset precedes blocked large tempo", tempo: math.MaxFloat64, offset: math.NaN(), numeric: true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					doc := decodeText(t, onePart(meas("9", model20SoundXML(nested))).partwise())
					pw, ok := mx.AsScorePartwise(doc)
					require.True(t, ok)
					entry := pw.Part[0].Measure[0].Content[0]
					sound := entry.Sound
					if nested {
						require.NotNil(t, entry.Direction)
						sound = entry.Direction.Sound
					}
					require.NotNil(t, sound)
					require.NotNil(t, sound.Tempo)
					require.NotNil(t, sound.Offset)
					*sound.Tempo = mx.NonNegativeDecimal(tc.tempo)
					sound.Offset.Value = mx.Divisions(tc.offset)
					result, err := musicxml.Import(doc, musicxml.WithFallbackMeter(meter.FourFour()))
					require.Error(t, err)
					assert.Nil(t, result)
					assert.ErrorIs(t, err, musicxml.ErrInconsistent)
					assert.NotErrorIs(t, err, musicxml.ErrOutOfRange, "tempo conversion is not admitted across the divisions barrier")
					var failure *musicxml.Error
					require.ErrorAs(t, err, &failure)
					assert.Equal(t, refusalPlace(1, "9", "0"), failure.Place)
					if tc.numeric {
						assert.Equal(t, "non-finite-model", failure.Reason)
						require.NotNil(t, failure.Field)
						path := "/score-partwise/part/measure/sound/offset"
						if nested {
							path = "/score-partwise/part/measure/direction/sound/offset"
						}
						assert.Equal(t, path, failure.Field.Address.Path)
					} else {
						assert.NotEqual(t, "fraction-range", failure.Reason)
						assert.NotEqual(t, "non-finite-model", failure.Reason)
					}
				})
			}
		})
	}
}

func model20SoundXML(nested bool) string {
	const sound = `<sound tempo="60"><offset>0</offset></sound>`
	if nested {
		return `<direction><direction-type><words>Tempo</words></direction-type>` + sound + `</direction>`
	}
	return sound
}

func TestModel20DirectionPositionBarrierBeforeTempo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		tempo, offset float64
		numeric       bool
	}{
		{name: "derived position independently overflows", tempo: 60, offset: 0},
		{name: "derived position blocks large tempo", tempo: math.MaxFloat64, offset: 0},
		{name: "early sound offset precedes derived position", tempo: 60, offset: math.NaN(), numeric: true},
		{name: "early sound offset precedes blocked large tempo", tempo: math.MaxFloat64, offset: math.NaN(), numeric: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := onePart(meas("11", attributes(divisions("0.01"), timeSig("4", "4")), `<direction><direction-type><words>Tempo</words></direction-type><offset>1e76</offset><sound tempo="60"><offset>0</offset></sound></direction>`)).partwise()
			doc := decodeText(t, text)
			pw, ok := mx.AsScorePartwise(doc)
			require.True(t, ok)
			d := pw.Part[0].Measure[0].Content[1].Direction
			require.NotNil(t, d)
			require.NotNil(t, d.Sound)
			require.NotNil(t, d.Sound.Tempo)
			require.NotNil(t, d.Sound.Offset)
			*d.Sound.Tempo = mx.NonNegativeDecimal(tc.tempo)
			d.Sound.Offset.Value = mx.Divisions(tc.offset)
			result, err := musicxml.Import(doc)
			require.Error(t, err)
			assert.Nil(t, result)
			var failure *musicxml.Error
			require.ErrorAs(t, err, &failure)
			assert.Equal(t, refusalPlace(1, "11", "0"), failure.Place)
			if tc.numeric {
				assert.ErrorIs(t, err, musicxml.ErrInconsistent)
				assert.Equal(t, "non-finite-model", failure.Reason)
				require.NotNil(t, failure.Field)
				assert.Equal(t, "/score-partwise/part/measure/direction/sound/offset", failure.Field.Address.Path)
			} else {
				assert.ErrorIs(t, err, musicxml.ErrOutOfRange)
				// Derived overflow has no promised Field/Reason representation.
			}
			require.NotNil(t, failure.Input)
			own := input19Field(t, failure.Input, "", "/score-partwise/part/measure/direction/offset")
			require.NotNil(t, own.Number)
			assert.True(t, own.Number.Exact.IsValid(), "the scalar is representable; offset/(4*0.01) overflows")
		})
	}
}
