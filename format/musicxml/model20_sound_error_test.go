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
	const base = "/score-partwise/part/measure/sound"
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
			doc := decodeText(t, onePart(meas("7", attributes(divisions("1"), timeSig("4", "4")), c4("1", "quarter"), `<sound tempo="60"><offset>0</offset></sound>`, c4("3", "half"))).partwise())
			pw, ok := mx.AsScorePartwise(doc)
			require.True(t, ok)
			found := false
			for _, item := range pw.Part[0].Measure[0].Content {
				if item.Sound != nil {
					require.NotNil(t, item.Sound.Tempo)
					require.NotNil(t, item.Sound.Offset)
					*item.Sound.Tempo = mx.NonNegativeDecimal(tc.tempo)
					item.Sound.Offset.Value = mx.Divisions(tc.offset)
					found = true
				}
			}
			require.True(t, found, "fixture has one standalone sound")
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
}

func TestModel20SoundDivisionsBarrierBeforeTempo(t *testing.T) {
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
			doc := decodeText(t, onePart(meas("9", `<sound tempo="60"><offset>0</offset></sound>`)).partwise())
			pw, ok := mx.AsScorePartwise(doc)
			require.True(t, ok)
			sound := pw.Part[0].Measure[0].Content[0].Sound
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
				assert.Equal(t, "/score-partwise/part/measure/sound/offset", failure.Field.Address.Path)
			} else {
				assert.NotEqual(t, "fraction-range", failure.Reason)
				assert.NotEqual(t, "non-finite-model", failure.Reason)
			}
		})
	}
}
