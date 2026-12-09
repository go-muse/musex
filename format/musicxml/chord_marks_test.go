package musicxml_test

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/track"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	cRoot          = `<root><root-step>C</root-step></root>`
	fRoot          = `<root><root-step>F</root-step></root>`
	gRoot          = `<root><root-step>G</root-step></root>`
	eBass          = `<bass><bass-step>E</bass-step></bass>`
	gBass          = `<bass><bass-step>G</bass-step></bass>`
	fSharpBass     = `<bass><bass-step>F</bass-step><bass-alter>1</bass-alter></bass>`
	firstInversion = `<inversion>1</inversion>`
)

func chordMark(attrs, root, kind string, elements ...string) string {
	return `<harmony` + attrs + `>` + root + "<kind>" + kind + "</kind>" + strings.Join(elements, "") + "</harmony>"
}

func cMajorInversionNotes(dur, written string) []xnote {
	return []xnote{
		pitched("E", 3, dur, written),
		pitched("G", 3, dur, written).withChord(),
		pitched("C", 4, dur, written).withChord(),
	}
}

func chordSymbolControl(marks ...string) xdoc {
	data := []string{attributes(divisions("2"), timeSig("2", "4"))}
	data = append(data, marks...)
	data = append(data, rest("2", "quarter").String())
	for _, n := range cMajorInversionNotes("2", "quarter") {
		data = append(data, n.String())
	}
	return onePart(measureN("1", data...))
}

func importChordDocument(t *testing.T, doc xdoc, opts ...musicxml.Option) *musicxml.Result {
	t.Helper()

	result, err := musicxml.ImportXML(strings.NewReader(doc.partwise()), opts...)
	require.NoError(t, err)
	require.NotNil(t, result)
	return result
}

func compareChordMark(t *testing.T, result *musicxml.Result, id musicxml.HarmonyID, selection ...musicxml.HarmonySelection) *musicxml.HarmonyComparison {
	t.Helper()

	comparison, err := result.CompareHarmony(id, selection...)
	require.NoError(t, err)
	require.NotNil(t, comparison)
	return comparison
}

func firstChordMarkID() musicxml.HarmonyID {
	return musicxml.HarmonyID{Part: 1, Measure: 1, Ordinal: 1}
}

func TestImportChordMarkAcrossEntrypoints(t *testing.T) {
	t.Parallel()

	const offset = `<offset sound="no">2</offset>`
	control := chordSymbolControl(chordMark(` default-x="70"`, cRoot, "major", eBass, offset))
	bare := importChordDocument(t, chordSymbolControl())
	mxl := mxlBytes(t, decodeText(t, control.timewise()))
	expectedSource := firstXMLHarmony(t, decodeText(t, control.partwise()))
	cases := []struct {
		name string
		load func(*testing.T) (*musicxml.Result, error)
	}{
		{"partwise_document", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.Import(decodeText(t, control.partwise()))
		}},
		{"timewise_document", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.Import(decodeText(t, control.timewise()))
		}},
		{"partwise_stream", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML(strings.NewReader(control.partwise()))
		}},
		{"timewise_stream", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML(strings.NewReader(control.timewise()))
		}},
		{"mxl_stream", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportMXL(bytes.NewReader(mxl))
		}},
		{"xml_file", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(writeFile(t, "control.xml", []byte(control.partwise())))
		}},
		{"mxl_file", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(writeFile(t, "control.mxl", mxl))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := tc.load(t)
			require.NoError(t, err)
			require.Len(t, got.Parts, 1)
			part := got.Parts[0]
			require.Len(t, part.Harmonies, 1)
			mark := part.Harmonies[0]
			assert.Equal(t, firstChordMarkID(), mark.ID())
			quarter := duration.MustNewPosition(1, 4)
			assert.True(t, mark.Place().Equal(musicxml.Place{
				Level: musicxml.LevelMeasure, PartID: "P1", PartOrdinal: 1,
				MeasureOrdinal: 1, MeasureNumber: "1", Bar: 1, Offset: quarter,
			}))
			assert.Equal(t, quarter, mark.Position())
			assert.Equal(t, *expectedSource, mark.Source())
			assert.Empty(t, bare.Parts[0].Harmonies)
			assert.Equal(t, viewOf(t, bare), viewOf(t, got))

			comparison := compareChordMark(t, got, mark.ID())
			assert.Equal(t, musicxml.HarmonyExact, comparison.Status)
			assert.Empty(t, comparison.Reason)
			assert.Equal(t, spelling.C(), comparison.Root)
			assert.Equal(t, spelling.E(), comparison.RequiredBass)
			assert.Equal(t, 1, comparison.Inversion)
			assert.False(t, comparison.BassMismatch)
			require.NotNil(t, comparison.Analysis)
			assertChordSymbol(t, comparison, "C/E")

			voice := part.Voices[0].Voice
			require.Len(t, comparison.Sounds, 3)
			require.Len(t, comparison.Analysis.Tones, 3)
			var noteIndices []int
			for i, sound := range comparison.Sounds {
				assert.Equal(t, 1, sound.Part)
				assert.True(t, sound.Sound.Note.Equal(comparison.Analysis.Tones[i].Note))
				require.Len(t, sound.Sound.Parts, 1)
				addr := sound.Sound.Parts[0]
				assert.Equal(t, track.Place{Voice: voice, Bar: 1, Index: 1}, addr.Place)
				noteIndices = append(noteIndices, addr.NoteIndex)
			}
			assert.ElementsMatch(t, []int{0, 1, 2}, noteIndices)
		})
	}
}

func firstXMLHarmony(t *testing.T, document mx.Document) *mx.Harmony {
	t.Helper()

	partwise, ok := mx.AsScorePartwise(document)
	require.True(t, ok)
	for _, entry := range partwise.Part[0].Measure[0].Content {
		if entry.Harmony != nil {
			return entry.Harmony
		}
	}
	t.Fatal("expected a harmony in the test document")
	return nil
}

func TestChordMarkPlacesInPickupAndRepeatedMeasures(t *testing.T) {
	t.Parallel()

	doc := onePart(
		meas("0", attributes(divisions("2"), timeSig("2", "4")),
			chordMark("", cRoot, "major", `<offset>0.5</offset>`), pitched("C", 4, "1", "eighth")).implicit(),
		meas("5", pitched("C", 4, "2", "quarter"), chordMark("", cRoot, "major", `<offset>-1</offset>`),
			pitched("E", 4, "2", "quarter"), backup("4"),
			chordMark(` type="alternate"`, cRoot, "major", `<offset>1</offset>`),
			pitched("G", 4, "4", "half").withVoice("2")),
		meas("5", chordMark("", gRoot, "major"), rest("4", "half")),
	)
	marks := importChordDocument(t, doc).Parts[0].Harmonies
	require.Len(t, marks, 4)
	type location struct {
		id                 musicxml.HarmonyID
		number             string
		bar                int
		relative, absolute duration.Position
	}
	expected := []location{
		{firstChordMarkID(), "0", 0, duration.MustNewPosition(1, 16), duration.MustNewPosition(1, 16)},
		{musicxml.HarmonyID{Part: 1, Measure: 2, Ordinal: 1}, "5", 1, duration.MustNewPosition(1, 8), duration.MustNewPosition(1, 4)},
		{musicxml.HarmonyID{Part: 1, Measure: 2, Ordinal: 2}, "5", 1, duration.MustNewPosition(1, 8), duration.MustNewPosition(1, 4)},
		{musicxml.HarmonyID{Part: 1, Measure: 3, Ordinal: 1}, "5", 2, duration.Origin(), duration.MustNewPosition(5, 8)},
	}
	for i, want := range expected {
		assert.Equal(t, want.id, marks[i].ID())
		assert.Equal(t, want.number, marks[i].Place().MeasureNumber)
		assert.Equal(t, want.bar, marks[i].Place().Bar)
		assert.Equal(t, want.relative, marks[i].Place().Offset)
		assert.Equal(t, want.absolute, marks[i].Position())
	}
	assert.False(t, marks[1].Equal(marks[2]))
}

func TestChordMarkUnplacedConversionIsLocalAndAddressed(t *testing.T) {
	t.Parallel()

	beforeBar := chordMark("", cRoot, "major", `<offset>-2</offset><staff>1</staff>`)
	document := onePart(meas("9", attributes(divisions("2"), timeSig("2", "4")),
		chordMark("", cRoot, "major"), pitched("C", 4, "1", "eighth"),
		beforeBar, beforeBar,
		rest("3", "quarter").withDots(1),
		chordMark("", gRoot, "major", `<offset>0</offset><staff>1</staff>`),
	))
	result := importChordDocument(t, document)
	marks := result.Parts[0].Harmonies
	require.Len(t, marks, 4)
	element := musicxml.Element{Parent: musicxml.ParentMeasure, Name: "harmony"}
	entries := result.Report.ByElement(element)
	want := []struct {
		conversion musicxml.Conversion
		name       string
		cursor     duration.Position
	}{
		{musicxml.ConversionHarmonyBeforeBar, "harmony-before-bar", duration.MustNewPosition(1, 8)},
		{musicxml.ConversionHarmonyBeforeBar, "harmony-before-bar", duration.MustNewPosition(1, 8)},
		{musicxml.ConversionHarmonyAtOrAfterBar, "harmony-at-or-after-bar", duration.MustNewPosition(1, 2)},
	}
	require.Len(t, entries, len(want), "identical conversions must keep their separate harmony ordinals")
	for i, expected := range want {
		mark, entry := marks[i+1], entries[i]
		assert.Equal(t, i+2, mark.ID().Ordinal)
		assert.Equal(t, mark.ID().Ordinal, entry.HarmonyOrdinal)
		assert.False(t, mark.Position().IsSet())
		assert.False(t, mark.Place().Offset.IsSet())
		assert.NotEmpty(t, mark.Source().Content)
		assert.Equal(t, musicxml.EntryConversion, entry.Kind)
		assert.Equal(t, element, entry.Element)
		assert.Equal(t, expected.conversion, entry.Conversion)
		assert.True(t, entry.Conversion.IsValid())
		assert.Equal(t, expected.name, entry.Conversion.String())
		assert.Equal(t, 1, entry.Count)
		assert.Zero(t, entry.Reason)
		assert.Empty(t, entry.Components)
		assert.True(t, entry.Place.Equal(musicxml.Place{
			Level: musicxml.LevelMeasure, PartID: "P1", PartOrdinal: 1,
			MeasureOrdinal: 1, MeasureNumber: "9", Bar: 1, Offset: expected.cursor, Staff: 1,
		}))
		anotherOrdinal := entry
		anotherOrdinal.HarmonyOrdinal++
		assert.False(t, entry.Equal(anotherOrdinal))
		comparison := compareChordMark(t, result, mark.ID())
		assert.Equal(t, musicxml.HarmonyUnavailable, comparison.Status)
		assert.Equal(t, "unknown-position", comparison.Reason)
		assert.Equal(t, -1, comparison.Inversion)
		assert.Nil(t, comparison.Analysis)
	}
}

func TestImportChordMarkOffsetErrorsPrecedeLocalPlacement(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		value float64
		want  error
	}{
		{"non_finite", math.Inf(1), musicxml.ErrInconsistent},
		{"nan", math.NaN(), musicxml.ErrInconsistent},
		{"outside_exact_fraction_range", math.MaxFloat64, musicxml.ErrOutOfRange},
		{"fraction_division_overflow", 1e-76, musicxml.ErrOutOfRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result, err := musicxml.Import(documentWithChordOffset(t, "4", tc.value))
			assert.Nil(t, result)
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func documentWithChordOffset(t *testing.T, divisionCount string, offset float64) mx.Document {
	t.Helper()

	fixture := onePart(meas("1", attributes(divisions(divisionCount), timeSig("1", "4")),
		chordMark("", cRoot, "major", `<offset>0</offset>`), pitched("C", 4, divisionCount, "quarter")))
	doc := decodeText(t, fixture.partwise())
	firstXMLHarmony(t, doc).Offset.Value = mx.Divisions(offset)
	return doc
}

func TestImportChordMarkRepresentableOffsets(t *testing.T) {
	t.Parallel()

	t.Run("large_offset_remains_a_local_conversion", func(t *testing.T) {
		t.Parallel()

		result, err := musicxml.Import(documentWithChordOffset(t, "4", math.Exp2(100)))
		require.NoError(t, err)
		marks := result.Parts[0].Harmonies
		require.Len(t, marks, 1)
		assert.False(t, marks[0].Position().IsSet())
		assert.False(t, marks[0].Place().Offset.IsSet())
		assert.Equal(t, mx.Divisions(math.Exp2(100)), marks[0].Source().Offset.Value)

		entry := result.Report.ByConversion(musicxml.ConversionHarmonyAtOrAfterBar)
		require.Len(t, entry, 1)
		assert.Equal(t, marks[0].ID().Ordinal, entry[0].HarmonyOrdinal)
		assert.True(t, entry[0].Place.Offset.Equal(duration.Origin()))
	})

	cases := []struct {
		name, divisions, position string
		offset                    float64
	}{
		{"position_with_wide_denominator", "4", "1/16000000000000000000", 1e-18},
		// 10^76 fits before scaling. Division by four still fits, while
		// division by sixteen in the error test exceeds the fraction range.
		{"position_near_denominator_limit", "1", "1/4" + strings.Repeat("0", 76), 1e-76},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result, err := musicxml.Import(documentWithChordOffset(t, tc.divisions, tc.offset))
			require.NoError(t, err)
			marks := result.Parts[0].Harmonies
			require.Len(t, marks, 1)
			want := duration.MustParsePosition(tc.position)
			assert.True(t, marks[0].Position().Equal(want))
			assert.True(t, marks[0].Place().Offset.Equal(want))
			assert.Empty(t, result.Report.ByElement(musicxml.Element{Parent: musicxml.ParentMeasure, Name: "harmony"}))
		})
	}
}

func TestChordMarkSourceCopiesAndReport(t *testing.T) {
	t.Parallel()

	const mixed = `<harmony type="alternate" print-object="no" default-x="70" placement="above" arrangement="vertical" color="#FF0000">
		<root><root-step text="Do">C</root-step></root><kind text="" use-symbols="yes">major</kind>
		<inversion>1</inversion><bass><bass-step text="Mi">E</bass-step></bass>
		<degree print-object="no"><degree-value text="ninth">9</degree-value><degree-alter>0</degree-alter><degree-type>add</degree-type></degree>
		<numeral><numeral-root text="V">5</numeral-root></numeral><kind text="dominant">dominant</kind>
		<function font-style="italic">ii</function><kind>minor</kind>
		<offset sound="no">2</offset><staff>1</staff></harmony>`
	xmlDoc := chordSymbolControl(mixed)
	doc := decodeText(t, xmlDoc.partwise())
	input := firstXMLHarmony(t, doc)
	want := firstXMLHarmony(t, decodeText(t, xmlDoc.partwise()))
	result, err := musicxml.Import(doc)
	require.NoError(t, err)
	require.Len(t, result.Parts, 1)
	require.Len(t, result.Parts[0].Harmonies, 1)
	mark := result.Parts[0].Harmonies[0]
	assert.Equal(t, encode(t, decodeText(t, xmlDoc.partwise())), encode(t, doc))
	assert.Equal(t, *want, mark.Source())
	assert.Equal(t, 1, mark.Place().Staff)
	var order []string
	for _, child := range mark.Source().Content {
		order = append(order, child.ElementName())
	}
	require.Equal(t, []string{"root", "kind", "inversion", "bass", "degree", "numeral", "kind", "function", "kind"}, order)

	readback := mark.Source()
	require.NotNil(t, readback.Content[1].Kind.Text)
	assert.Empty(t, *readback.Content[1].Kind.Text)
	*input.DefaultX = 0
	*input.Content[0].Root.RootStep.Text = "changed input"
	*readback.Content[1].Kind.Text = "changed output"
	readback.Content[4].Degree = nil
	*readback.Type = "explicit"
	assert.Equal(t, *want, mark.Source())
	comparison := compareChordMark(t, result, mark.ID())
	assert.Equal(t, musicxml.HarmonyUnavailable, comparison.Status)
	assert.Equal(t, "unsupported-form", comparison.Reason)
	assert.Equal(t, -1, comparison.Inversion)
	assertChordSymbol(t, comparison, "C/E")

	normalized := importChordDocument(t, xmlDoc)
	assert.True(t, mark.Equal(normalized.Parts[0].Harmonies[0]))
	edited := importChordDocument(t, chordSymbolControl(strings.Replace(mixed, `text=""`, "", 1)))
	assert.False(t, mark.Equal(edited.Parts[0].Harmonies[0]))
	changedPart := result.Parts[0]
	changedPart.Harmonies = edited.Parts[0].Harmonies
	assert.False(t, result.Parts[0].Equal(changedPart))
	changedResult := *result
	changedResult.Parts = []musicxml.Part{changedPart}
	assert.False(t, result.Equal(&changedResult))
	var zero musicxml.HarmonyMark
	assert.Equal(t, musicxml.HarmonyID{}, zero.ID())
	assert.False(t, zero.Place().IsSet())
	assert.False(t, zero.Position().IsSet())
	assert.Equal(t, mx.Harmony{}, zero.Source())
	assert.True(t, zero.Equal(musicxml.HarmonyMark{}))
	assert.False(t, zero.Equal(mark))

	const offset = `<offset>2</offset>`
	implicitType := importChordDocument(t, chordSymbolControl(chordMark("", cRoot, "major", offset))).Parts[0].Harmonies[0]
	explicitType := importChordDocument(t, chordSymbolControl(chordMark(` type="explicit"`, cRoot, "major", offset))).Parts[0].Harmonies[0]
	assert.Nil(t, implicitType.Source().Type)
	require.NotNil(t, explicitType.Source().Type)
	assert.Equal(t, mx.HarmonyType("explicit"), *explicitType.Source().Type)
	assert.False(t, implicitType.Equal(explicitType))

	lyric := pitched("C", 4, "4", "whole").withLyric("word")
	const residual = `<directive>Untransferred directive</directive>`
	withLoss := importChordDocument(t, onePart(bar1(attributes(residual), lyric)))
	withMarkAndLoss := importChordDocument(t, onePart(bar1(attributes(residual), chordMark("", cRoot, "major"), lyric)))
	assert.Equal(t, viewOf(t, withLoss), viewOf(t, withMarkAndLoss))
	authored18RetainedTexts(t, withLoss.Notation, "lyric", "word")
	authored18RetainedTexts(t, withMarkAndLoss.Notation, "lyric", "word")
	assert.Empty(t, withMarkAndLoss.Report.ByElement(element("note/lyric")))
	entries := withMarkAndLoss.Report.ByElement(element("attributes/directive"))
	require.Len(t, entries, 1)
	assert.Equal(t, musicxml.EntryLoss, entries[0].Kind)
	assert.Equal(t, []musicxml.Component{{Text: true}}, entries[0].Components)
	assert.Zero(t, entries[0].HarmonyOrdinal)
}

func TestImportChordMarkRejectsInvalidDivisions(t *testing.T) {
	t.Parallel()

	doc := decodeText(t, chordSymbolControl(chordMark("", cRoot, "major", `<offset>2</offset>`)).partwise())
	partwise, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	attrs := partwise.Part[0].Measure[0].Content[0].Attributes
	require.NotNil(t, attrs)
	*attrs.Divisions = 0
	got, err := musicxml.Import(doc)
	assert.Nil(t, got)
	require.ErrorIs(t, err, musicxml.ErrInconsistent)
}
