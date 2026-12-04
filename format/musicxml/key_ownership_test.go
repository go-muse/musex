package musicxml_test

import (
	"slices"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeySnapshotsSeparateSourceAndSignatureOwnership(t *testing.T) {
	t.Parallel()

	const input = `<key id="signature"><key-step>F</key-step><key-alter>0.5</key-alter><key-accidental smufl="accidentalQuarterToneSharpStein">quarter-sharp</key-accidental><key-octave number="1" cancel="no">4</key-octave></key>`
	fixture := keyFixture(input)
	document := decodeText(t, fixture.partwise())
	referenceKeys := importKeyFixture(t, input).Parts[0].Keys
	require.Len(t, referenceKeys, 1)
	reference := referenceKeys[0]
	actual, err := musicxml.Import(document)
	require.NoError(t, err)
	require.Len(t, actual.Parts, 1)
	require.Len(t, actual.Parts[0].Keys, 1)
	change := actual.Parts[0].Keys[0]
	require.True(t, change.Equal(reference))

	replaceKeySourceValues(t, firstSourceKey(t, document))
	assert.True(t, change.Equal(reference))
	copy := change.Source()
	replaceKeySourceValues(t, &copy)
	assert.Equal(t, reference.Source(), change.Source())

	sig := requireKnownKey(t, change)
	require.Len(t, sig.Signs, 1)
	require.NotNil(t, sig.Signs[0].Accidental)
	require.Len(t, sig.Octaves, 1)
	*sig.Signs[0].Accidental = "natural"
	sig.Signs[0] = musicxml.KeySign{}
	sig.Octaves[0].Octave = 9
	assert.Equal(t, requireKnownKey(t, reference), requireKnownKey(t, change))
}

func replaceKeySourceValues(t *testing.T, src *mx.Key) {
	t.Helper()

	require.NotNil(t, src.ID)
	require.Len(t, src.Content, 3)
	require.NotNil(t, src.Content[0].KeyStep)
	require.NotNil(t, src.Content[1].KeyAlter)
	require.NotNil(t, src.Content[2].KeyAccidental)
	require.NotNil(t, src.Content[2].KeyAccidental.SMuFL)
	require.Len(t, src.KeyOctave, 1)
	require.NotNil(t, src.KeyOctave[0].Cancel)
	*src.ID = "changed"
	*src.Content[0].KeyStep = mx.Step("C")
	*src.Content[1].KeyAlter = 1
	*src.Content[2].KeyAccidental.SMuFL = "differentGlyph"
	src.Content[2].KeyAccidental.Value = "sharp"
	src.Content[0] = mx.KeyContent{}
	*src.KeyOctave[0].Cancel = mx.YesNo("yes")
	src.KeyOctave[0].Value = 9
}

func TestTraditionalKeyReturnsIndependentOptionalFields(t *testing.T) {
	t.Parallel()

	result := importKeyFixture(t, `<key><cancel location="left">-2</cancel><fifths>-1</fifths><mode>none</mode></key>`)
	require.Len(t, result.Parts[0].Keys, 1)
	key := result.Parts[0].Keys[0]
	normal := requireKnownKey(t, key)
	other := requireKnownKey(t, key)
	require.NotNil(t, normal.Fifths)
	require.NotNil(t, normal.Mode)
	require.NotNil(t, normal.Cancel)
	*normal.Fifths, *normal.Mode, *normal.Cancel = 2, "minor", 3
	assert.Equal(t, new(-1), other.Fifths)
	assert.Equal(t, new("none"), other.Mode)
	assert.Equal(t, new(-2), other.Cancel)
	assert.Equal(t, other, requireKnownKey(t, key))

	src := key.Source()
	require.NotNil(t, src.Fifths)
	require.NotNil(t, src.Mode)
	require.NotNil(t, src.Cancel)
	require.NotNil(t, src.Cancel.Location)
	*src.Fifths, *src.Mode, src.Cancel.Value, *src.Cancel.Location = 2, "minor", 3, "right"
	again := key.Source()
	assert.Equal(t, new(mx.Fifths(-1)), again.Fifths)
	assert.Equal(t, new(mx.Mode("none")), again.Mode)
	require.NotNil(t, again.Cancel)
	assert.Equal(t, mx.Fifths(-2), again.Cancel.Value)
	assert.Equal(t, new(mx.CancelLocation("left")), again.Cancel.Location)
}

func TestPartAndResultEqualityIncludeOrderedKeySources(t *testing.T) {
	t.Parallel()

	const sameFifthsNewSource = `<key id="source"><fifths>1</fifths></key>`
	base := traditionalKey(0, 1) + traditionalKey(0, 1)
	fixture := keyFixture(base)
	sharedInstrument := musicxml.WithInstruments(newCountingRule().rule())
	left := importChordDocument(t, fixture, sharedInstrument)
	right := importChordDocument(t, fixture, sharedInstrument)
	withSourceID := importChordDocument(t, keyFixture(sameFifthsNewSource+traditionalKey(0, 1)), sharedInstrument)
	require.Len(t, left.Parts[0].Keys, 2)
	require.Len(t, right.Parts[0].Keys, 2)
	require.Len(t, withSourceID.Parts[0].Keys, 2)

	require.True(t, left.Parts[0].Track.Equal(right.Parts[0].Track))
	require.True(t, left.Parts[0].Track.Equal(withSourceID.Parts[0].Track))
	require.True(t, left.Report.Equal(withSourceID.Report))
	assert.True(t, left.Parts[0].Keys[0].Equal(right.Parts[0].Keys[0]))
	assert.True(t, left.Equal(right))
	assert.True(t, left.Parts[0].Equal(right.Parts[0]))
	assert.False(t, left.Parts[0].Keys[0].Equal(left.Parts[0].Keys[1]), "source order is part of the address")
	assert.False(t, left.Parts[0].Keys[0].Equal(withSourceID.Parts[0].Keys[0]), "equal signatures with different XML IDs")
	assert.False(t, left.Parts[0].Equal(withSourceID.Parts[0]))
	assert.False(t, left.Equal(withSourceID))
	partCopy := right.Parts[0]
	slices.Reverse(partCopy.Keys)
	assert.True(t, partCopy.Keys[0].Equal(right.Parts[0].Keys[0]))
	assert.False(t, left.Parts[0].Equal(partCopy))
	assert.False(t, left.Equal(right))
}
