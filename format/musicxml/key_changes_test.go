package musicxml_test

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/spelling"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var attributesKey = musicxml.Element{Parent: "attributes", Name: "key"}

func traditionalKey(number, fifths int) string {
	scope := ""
	if number > 0 {
		scope = ` number="` + strconv.Itoa(number) + `"`
	}
	return "<key" + scope + "><fifths>" + strconv.Itoa(fifths) + "</fifths></key>"
}

func requireActiveKey(t *testing.T, part musicxml.Part, staff int, at duration.Position, want musicxml.KeyChange) {
	t.Helper()

	got, found, err := part.KeyAt(staff, at)
	require.NoError(t, err)
	require.True(t, found, "staff %d at %v", staff, at)
	assert.True(t, got.Equal(want), "staff %d at %v: got key %v, want %v", staff, at, got.ID(), want.ID())
}

func requireNoActiveKey(t *testing.T, part musicxml.Part, staff int, at duration.Position) {
	t.Helper()

	got, found, err := part.KeyAt(staff, at)
	require.NoError(t, err)
	assert.False(t, found, "staff %d at %v", staff, at)
	assert.True(t, got.Equal(musicxml.KeyChange{}))
}

func requireKnownKey(t *testing.T, change musicxml.KeyChange) musicxml.KeySignature {
	t.Helper()

	signature, known := change.Signature()
	require.True(t, known, "key %v", change.ID())
	return signature
}

func TestImportKeySignatureForms(t *testing.T) {
	t.Parallel()

	const extended = `<key id="expanded"><cancel location="left">-2</cancel><fifths>8</fifths><mode>none</mode><key-octave number="8">9</key-octave></key>`
	const custom = `<key><key-step>F</key-step><key-alter>0.1</key-alter><key-accidental smufl="accidentalQuarterToneSharpStein">quarter-sharp</key-accidental><key-step>B</key-step><key-alter>-1.25</key-alter><key-octave number="2" cancel="no">0</key-octave></key>`
	fixture := xdoc{parts: []xpart{
		{id: "A", measures: []xmeasure{meas("19",
			attributes(divisions("1"), traditionalKey(0, 0), extended, custom, "<key/>", timeSig("4", "4")),
			c4("4", "whole"))}},
		{id: "B", measures: []xmeasure{meas("19", attributes(divisions("1"), timeSig("4", "4")), c4("4", "whole"))}},
	}}
	result := mustImportText(t, fixture.partwise())
	require.Len(t, result.Parts, 2)
	keys := result.Parts[0].Keys
	require.Len(t, keys, 4)
	assert.Empty(t, result.Parts[1].Keys)
	requireNoActiveKey(t, result.Parts[1], 1, duration.Origin())
	assert.Empty(t, result.Report.ByElement(attributesKey))

	for i, k := range keys {
		assert.Equal(t, musicxml.KeyID{Part: 1, Measure: 1, Ordinal: i + 1}, k.ID())
		assert.Equal(t, duration.Origin(), k.Position())
		assert.True(t, k.Place().Equal(musicxml.Place{
			Level: musicxml.LevelMeasure, PartID: "A", PartOrdinal: 1,
			MeasureOrdinal: 1, MeasureNumber: "19", Bar: 1, Offset: duration.Origin(),
		}))
	}

	zero := requireKnownKey(t, keys[0])
	require.NotNil(t, zero.Fifths)
	assert.Zero(t, *zero.Fifths)
	assert.Nil(t, zero.Mode)
	assert.Nil(t, zero.Cancel)
	assert.Empty(t, zero.Signs)

	large := requireKnownKey(t, keys[1])
	assert.Equal(t, new(8), large.Fifths)
	assert.Equal(t, new("none"), large.Mode)
	assert.Equal(t, new(-2), large.Cancel)
	assert.Empty(t, large.Signs)
	assert.Equal(t, []musicxml.KeyOctave{{Number: 8, Octave: 9}}, large.Octaves)
	source := keys[1].Source()
	assert.Equal(t, new("expanded"), source.ID)
	require.NotNil(t, source.Cancel)
	assert.Equal(t, new(mx.CancelLocation("left")), source.Cancel.Location)

	nonTraditional := requireKnownKey(t, keys[2])
	assert.Nil(t, nonTraditional.Fifths)
	assert.Nil(t, nonTraditional.Mode)
	assert.Nil(t, nonTraditional.Cancel)
	require.Len(t, nonTraditional.Signs, 2)
	for i, want := range []musicxml.KeySign{
		{Step: letter.F, Alter: fraction.MustNewReduced(1, 10), Accidental: new("quarter-sharp")},
		{Step: letter.B, Alter: fraction.MustNewReduced(-5, 4)},
	} {
		sign := nonTraditional.Signs[i]
		assert.Equal(t, want.Step, sign.Step)
		assert.True(t, sign.Alter.Equal(want.Alter))
		assert.Equal(t, want.Accidental, sign.Accidental)
	}
	assert.Equal(t, []musicxml.KeyOctave{{Number: 2, Octave: 0}}, nonTraditional.Octaves)

	empty := requireKnownKey(t, keys[3])
	assert.Nil(t, empty.Fifths)
	assert.Nil(t, empty.Mode)
	assert.Nil(t, empty.Cancel)
	assert.Empty(t, empty.Signs)
	assert.Empty(t, empty.Octaves)
	requireActiveKey(t, result.Parts[0], 1, duration.Origin(), keys[3])
}

func TestKeyOctavesAtCancellationAndSignedLimits(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		content string
		cancel  int
		fifths  int
		number  int
	}{
		{
			"ordinary_cancellation",
			`<key><cancel>-2</cancel><fifths>-1</fifths><key-octave number="1" cancel="yes">3</key-octave><key-octave number="1">4</key-octave></key>`,
			-2, -1, 1,
		},
		{
			"minimum_cancel_and_maximum_fifths",
			`<key><cancel>-9223372036854775808</cancel><fifths>9223372036854775807</fifths><key-octave number="9223372036854775807" cancel="yes">3</key-octave><key-octave number="9223372036854775807">4</key-octave></key>`,
			math.MinInt, math.MaxInt, math.MaxInt,
		},
		{
			"minimum_fifths_and_maximum_cancel",
			`<key><cancel>9223372036854775807</cancel><fifths>-9223372036854775808</fifths><key-octave number="9223372036854775807" cancel="yes">3</key-octave><key-octave number="9223372036854775807">4</key-octave></key>`,
			math.MaxInt, math.MinInt, math.MaxInt,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := importKeyFixture(t, tc.content)
			keys := got.Parts[0].Keys
			require.Len(t, keys, 1)
			signature := requireKnownKey(t, keys[0])
			assert.Equal(t, &tc.fifths, signature.Fifths)
			assert.Equal(t, &tc.cancel, signature.Cancel)
			assert.Equal(t, []musicxml.KeyOctave{
				{Number: tc.number, Octave: 3, Cancel: true},
				{Number: tc.number, Octave: 4},
			}, signature.Octaves)
			assert.Empty(t, got.Report.ByElement(attributesKey))
		})
	}
}

func keyFixture(content string) xdoc {
	return onePart(meas("9", attributes(divisions("1"), content, timeSig("4", "4")), c4("4", "whole")))
}

func importKeyFixture(t *testing.T, content string) *musicxml.Result {
	t.Helper()

	got := importChordDocument(t, keyFixture(content))
	require.Len(t, got.Parts, 1)
	return got
}

func TestKeyChangesUseMusicalOrderAndStaffScope(t *testing.T) {
	t.Parallel()

	fixture := xdoc{parts: []xpart{
		{id: "A", measures: []xmeasure{meas("1",
			attributes(divisions("2"), traditionalKey(0, 0), timeSig("4", "4"), "<staves>2</staves>"),
			pitched("C", 4, "2", "quarter").withVoice("1").withStaff("1"),
			attributes(traditionalKey(2, 1)),
			forward("2", "1"), attributes(traditionalKey(0, -1)),
			pitched("D", 4, "4", "half").withVoice("1").withStaff("1"), backup("8"),
			rest("2", "quarter").withVoice("2"),
			pitched("F", 3, "1", "eighth").withVoice("2").withStaff("2"),
			attributes(traditionalKey(2, -3)),
			forward("1", "2"), pitched("G", 3, "4", "half").withVoice("2").withStaff("2"))}},
		{id: "B", measures: []xmeasure{meas("1",
			attributes(divisions("2"), traditionalKey(0, 2), timeSig("4", "4")), c4("8", "whole"))}},
	}}
	result := mustImportText(t, fixture.partwise())
	require.Len(t, result.Parts, 2)
	a, b := result.Parts[0], result.Parts[1]
	require.Len(t, a.Keys, 4)
	require.Len(t, b.Keys, 1)

	for i, want := range []struct {
		offset        string
		staff, fifths int
	}{
		{"0", 0, 0}, {"1/4", 2, 1}, {"1/2", 0, -1}, {"3/8", 2, -3},
	} {
		k := a.Keys[i]
		assert.Equal(t, musicxml.KeyID{Part: 1, Measure: 1, Ordinal: i + 1}, k.ID())
		assert.Equal(t, want.staff, k.Place().Staff)
		assert.Equal(t, "A", k.Place().PartID)
		assert.Equal(t, k.Position(), k.Place().Offset)
		if want.offset != "0" {
			assert.Equal(t, want.offset, k.Position().String())
		} else {
			assert.Equal(t, duration.Origin(), k.Position())
		}
		assert.Equal(t, &want.fifths, requireKnownKey(t, k).Fifths)
	}

	for _, tc := range []struct{ num, den, staff1, staff2 int }{
		{0, 1, 0, 0}, {1, 4, 0, 1}, {3, 8, 0, 3}, {1, 2, 2, 2}, {3, 1, 2, 2},
	} {
		at := duration.MustNewPosition(tc.num, tc.den)
		requireActiveKey(t, a, 1, at, a.Keys[tc.staff1])
		requireActiveKey(t, a, 2, at, a.Keys[tc.staff2])
		requireActiveKey(t, b, 2, at, b.Keys[0])
	}
	assert.Equal(t, musicxml.KeyID{Part: 2, Measure: 1, Ordinal: 1}, b.Keys[0].ID())
	assert.Equal(t, "B", b.Keys[0].Place().PartID)
	atVoiceTwo := a.Track.MustSoundingAt(duration.MustNewPosition(1, 4), a.Voices[1].Voice)
	require.Len(t, atVoiceTwo, 1)
	assert.True(t, atVoiceTwo[0].Note.Spelling().Equal(spelling.F()))
}

func TestKeyChangesAcrossEntryPointsAndBarline(t *testing.T) {
	t.Parallel()

	fixture := onePart(
		meas("0", attributes(divisions("4"), traditionalKey(0, -2), timeSig("2", "4")),
			c4("2", "eighth"), attributes(traditionalKey(0, -1))).implicit(),
		meas("7", attributes(divisions("2"), traditionalKey(0, 1)),
			attributes(traditionalKey(2, 2)), c4("2", "quarter"),
			attributes(traditionalKey(0, 3)), c4("2", "quarter")),
	)
	mxl := mxlBytes(t, decodeText(t, fixture.timewise()))
	for _, tc := range []struct {
		name string
		load func(*testing.T) (*musicxml.Result, error)
	}{
		{"partwise_stream", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML(strings.NewReader(fixture.partwise()), musicxml.WithReport(false))
		}},

		{"timewise_stream", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML(strings.NewReader(fixture.timewise()), musicxml.WithReport(false))
		}},
		{"timewise_document", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.Import(decodeText(t, fixture.timewise()), musicxml.WithReport(false))
		}},
		{"xml_file", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(writeFile(t, "keys.xml", []byte(fixture.partwise())), musicxml.WithReport(false))
		}},
		{"mxl_stream", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportMXL(bytes.NewReader(mxl), musicxml.WithReport(false))
		}},
		{"mxl_file", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(writeFile(t, "keys.mxl", mxl), musicxml.WithReport(false))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result, err := tc.load(t)
			require.NoError(t, err)
			require.Len(t, result.Parts, 1)
			assertEmptyKeyReport(t, result.Report)
			checkBarlineKeys(t, result.Parts[0])
		})
	}
}

func checkBarlineKeys(t *testing.T, part musicxml.Part) {
	t.Helper()

	require.Len(t, part.Keys, 5)
	eighth := duration.MustNewPosition(1, 8)
	quarter := duration.MustNewPosition(1, 4)
	threeEighths := duration.MustNewPosition(3, 8)
	for i, want := range []struct {
		measure, ordinal, bar, staff, fifths int
		number                               string
		offset, absolute                     duration.Position
	}{
		{1, 1, 0, 0, -2, "0", duration.Origin(), duration.Origin()},
		{1, 2, 0, 0, -1, "0", eighth, eighth},
		{2, 1, 1, 0, 1, "7", duration.Origin(), eighth},
		{2, 2, 1, 2, 2, "7", duration.Origin(), eighth},
		{2, 3, 1, 0, 3, "7", quarter, threeEighths},
	} {
		k := part.Keys[i]
		assert.Equal(t, musicxml.KeyID{Part: 1, Measure: want.measure, Ordinal: want.ordinal}, k.ID())
		assert.True(t, k.Place().Equal(musicxml.Place{
			Level: musicxml.LevelMeasure, PartID: "P1", PartOrdinal: 1,
			MeasureOrdinal: want.measure, MeasureNumber: want.number,
			Bar: want.bar, Offset: want.offset, Staff: want.staff,
		}))
		assert.Equal(t, want.absolute, k.Position())
		assert.Equal(t, &want.fifths, requireKnownKey(t, k).Fifths)
	}

	keys := slices.Clone(part.Keys)
	slices.Reverse(part.Keys)
	part.Keys = append(part.Keys, musicxml.KeyChange{})
	requireActiveKey(t, part, 1, eighth, keys[2])
	requireActiveKey(t, part, 2, eighth, keys[3])
	requireActiveKey(t, part, 2, threeEighths, keys[4])

	part.Keys = []musicxml.KeyChange{keys[1], {}, keys[0]}
	requireActiveKey(t, part, 2, eighth, keys[1])
}
