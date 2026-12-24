package musicxml_test

import (
	"math"
	"strings"
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func firstSourceKey(t *testing.T, document mx.Document) *mx.Key {
	t.Helper()

	partwise, ok := mx.AsScorePartwise(document)
	require.True(t, ok)
	for _, entry := range partwise.Part[0].Measure[0].Content {
		if entry.Attributes != nil && len(entry.Attributes.Key) != 0 {
			return &entry.Attributes.Key[0]
		}
	}
	require.FailNow(t, "the fixture has no first key")
	return nil
}

func TestUnavailableKeyReplacesKnownSignatureUntilRecovery(t *testing.T) {
	t.Parallel()

	const parts = `<key-step>F</key-step><key-alter>`
	huge := "1" + strings.Repeat("0", 100)
	for _, tc := range []struct {
		name, scope           string
		staff                 int
		firstStaffUnavailable bool
	}{
		{"addressed_staff", ` number="2"`, 2, false},
		{"all_staves", "", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			bad := "<key" + tc.scope + ">" + parts + huge + "</key-alter></key>"
			fixture := onePart(meas("12", attributes(divisions("2"), timeSig("4", "4"), "<staves>2</staves>"),
				c4("2", "quarter"), attributes(traditionalKey(0, 0)),
				c4("2", "quarter"), attributes(bad),
				c4("2", "quarter"), attributes(traditionalKey(2, -1)), c4("2", "quarter")))
			for _, run := range []struct {
				name    string
				options []musicxml.Option
				report  bool
			}{
				{"default_report", nil, true},
				{"last_option_disables_report", []musicxml.Option{musicxml.WithReport(true), musicxml.WithReport(false)}, false},
				{"last_option_enables_report", []musicxml.Option{musicxml.WithReport(false), musicxml.WithReport(true)}, true},
			} {
				t.Run(run.name, func(t *testing.T) {
					t.Parallel()

					// A model may retain a raw key alteration outside Fraction, while
					// XML must pass the mandatory exact source-number gate.
					text := fixture.partwise()
					got, err := musicxml.Import(decodeText(t, text), run.options...)
					require.NoError(t, err)
					require.NotNil(t, got)
					refused, err := musicxml.ImportXML(strings.NewReader(text), run.options...)
					e := requireRefusal(t, refused, err, musicxml.ErrOutOfRange)
					assert.Equal(t, "fraction-range", e.Reason)
					require.NotNil(t, e.Field)
					assert.Equal(t, "/score-partwise/part/measure/attributes[3]/key/key-alter", e.Field.Address.Path)
					assert.Empty(t, e.Field.Address.Entry)
					assert.Equal(t, new(huge), e.Field.Lexical)
					require.NotNil(t, e.Field.Number)
					assert.Equal(t, huge, e.Field.Number.Numerator)
					assert.Equal(t, "1", e.Field.Number.Denominator)
					assert.False(t, e.Field.Number.Exact.IsValid())
					assert.Contains(t, e.Limit, "fraction-component")
					require.NotNil(t, e.Input)
					require.Len(t, got.Parts, 1)
					checkKeyAvailability(t, got.Parts[0], tc.firstStaffUnavailable)
					assert.Equal(t, tc.staff, got.Parts[0].Keys[1].Place().Staff)
					require.NotNil(t, got.Report)
					// §4.1: unavailability of Signature is not loss of the
					// fully retained typed KeyChange.Source.
					assertEmptyKeyReport(t, got.Report)
					// Keep the original last-option-wins check observable
					// through untransferred directive text, independently
					// of the fully retained key.
					signal := importChordDocument(t, onePart(bar1(attributes(`<directive>Untransferred directive</directive>`), c4w())), run.options...)
					if run.report {
						assertEntries(t, []musicxml.Entry{loss("attributes/directive", m1("0"), 0, musicxml.Component{Text: true})}, signal.Report)
					} else {
						assertEntries(t, nil, signal.Report)
					}
				})
			}
		})
	}
}

func checkKeyAvailability(t *testing.T, part musicxml.Part, firstStaffUnavailable bool) {
	t.Helper()

	quarter := duration.MustNewPosition(1, 4)
	half := duration.MustNewPosition(1, 2)
	threeQuarters := duration.MustNewPosition(3, 4)
	keys := part.Keys
	require.Len(t, keys, 3)
	assert.Equal(t, new(0), requireKnownKey(t, keys[0]).Fifths)
	assert.Equal(t, new(-1), requireKnownKey(t, keys[2]).Fifths)
	unavailable, known := keys[1].Signature()
	assert.False(t, known)
	assert.Zero(t, unavailable)
	assert.Equal(t, musicxml.KeyID{Part: 1, Measure: 1, Ordinal: 2}, keys[1].ID())
	assert.Equal(t, half, keys[1].Position())
	source := keys[1].Source()
	require.Len(t, source.Content, 2)
	require.NotNil(t, source.Content[1].KeyAlter)
	assert.Equal(t, mx.Semitones(1e100), *source.Content[1].KeyAlter)

	for staff := 1; staff <= 2; staff++ {
		requireNoActiveKey(t, part, staff, duration.Origin())
		requireActiveKey(t, part, staff, quarter, keys[0])
	}
	requireActiveKey(t, part, 2, half, keys[1])
	requireActiveKey(t, part, 2, threeQuarters, keys[2])
	firstStaff := keys[0]
	if firstStaffUnavailable {
		firstStaff = keys[1]
	}
	requireActiveKey(t, part, 1, half, firstStaff)
	requireActiveKey(t, part, 1, threeQuarters, firstStaff)
}

func assertEmptyKeyReport(t *testing.T, report *musicxml.Report) {
	t.Helper()

	require.NotNil(t, report)
	assert.Zero(t, report.Len())
	assert.Empty(t, report.Entries())
	assert.Empty(t, report.ByKind(musicxml.EntryLoss))
	assert.Empty(t, report.ByElement(attributesKey))
	assert.Empty(t, report.ByPart(1))
	assert.Empty(t, report.Header())
	assert.Empty(t, report.Totals())
	assert.Zero(t, report.Total(attributesKey))
}

func TestInvalidKeySignaturesKeepSourceAndAddress(t *testing.T) {
	t.Parallel()

	const fifths = "<fifths>-1</fifths>"
	const step = "<key-step>F</key-step>"
	const alter = "<key-alter>0.5</key-alter>"
	const accidental = "<key-accidental>quarter-sharp</key-accidental>"
	for _, tc := range []struct{ name, elements string }{
		{"step_without_alteration", step},
		{"alteration_without_step", alter},
		{"alteration_before_step", alter + step},
		{"two_steps_before_alteration", step + step + alter},
		{"two_alterations_for_step", step + alter + alter},
		{"accidental_before_alteration", step + accidental + alter},
		{"two_accidentals_for_step", step + alter + accidental + accidental},
		{"both_notation_forms", fifths + step + alter},
		{"mode_without_fifths", "<mode>none</mode>"},
		{"cancel_without_fifths", "<cancel>-2</cancel>"},
		{"cancellation_octave_without_cancel", fifths + `<key-octave number="1" cancel="yes">4</key-octave>`},
		{"cancellation_octave_beyond_cancel", "<cancel>-1</cancel>" + fifths + `<key-octave number="2" cancel="yes">4</key-octave>`},
		{"octave_below_range", fifths + `<key-octave number="1">-1</key-octave>`},
		{"octave_above_range", fifths + `<key-octave number="1">10</key-octave>`},
		{"octave_index_zero", fifths + `<key-octave number="0">4</key-octave>`},
		{"octave_index_above_int", "<fifths>-9223372036854775808</fifths>" + `<key-octave number="9223372036854775808">4</key-octave>`},
		{"octave_beyond_fifths", fifths + `<key-octave number="2">4</key-octave>`},
		{"octave_beyond_signs", step + alter + `<key-octave number="2">4</key-octave>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := keyFixture("<key>" + tc.elements + "</key>")
			document := decodeText(t, fixture.partwise())
			want := *firstSourceKey(t, document)
			got, err := musicxml.Import(document)
			require.NoError(t, err)
			checkUnavailableKey(t, got, want)
		})
	}
}

func checkUnavailableKey(t *testing.T, got *musicxml.Result, want mx.Key) {
	t.Helper()

	require.Len(t, got.Parts, 1)
	part := got.Parts[0]
	require.Len(t, part.Keys, 1)
	k := part.Keys[0]
	requireActiveKey(t, part, 1, duration.Origin(), k)
	assert.Equal(t, want, k.Source())
	signature, known := k.Signature()
	assert.False(t, known)
	assert.Zero(t, signature)
	assert.Equal(t, musicxml.KeyID{Part: 1, Measure: 1, Ordinal: 1}, k.ID())
	assert.Equal(t, barPlace(1, "9", 1, "0"), k.Place())
	assertEmptyKeyReport(t, got.Report)
	for _, entry := range got.Report.Entries() {
		if entry.Element != attributesKey {
			assert.Zero(t, entry.KeyOrdinal)
			assert.NotEqual(t, "key", entry.Element.Parent)
		}
	}
}

func TestInvalidKeyComponentsInParsedDocuments(t *testing.T) {
	t.Parallel()

	const fixtureKey = "<key><key-step>F</key-step><key-alter>0.5</key-alter></key>"
	for _, tc := range []struct {
		name   string
		change func(*mx.Key)
	}{
		{"invalid_letter", func(k *mx.Key) { *k.Content[0].KeyStep = mx.Step("H") }},
		{"infinite_alteration", func(k *mx.Key) { *k.Content[1].KeyAlter = mx.Semitones(math.Inf(1)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			document := decodeText(t, keyFixture(fixtureKey).partwise())
			source := firstSourceKey(t, document)
			tc.change(source)
			got, err := musicxml.Import(document)
			require.NoError(t, err)
			checkUnavailableKey(t, got, *source)
		})
	}

	t.Run("nan_keys_compare_by_value", func(t *testing.T) {
		t.Parallel()

		// Each read uses its own decoded document and its own NaN value.
		importNaN := func(t *testing.T) musicxml.KeyChange {
			t.Helper()

			document := decodeText(t, keyFixture(fixtureKey).partwise())
			*firstSourceKey(t, document).Content[1].KeyAlter = mx.Semitones(math.NaN())
			got, err := musicxml.Import(document)
			require.NoError(t, err)
			require.Len(t, got.Parts, 1)
			require.Len(t, got.Parts[0].Keys, 1)
			return got.Parts[0].Keys[0]
		}
		first, second := importNaN(t), importNaN(t)
		sig, known := first.Signature()
		assert.False(t, known)
		assert.Zero(t, sig)
		assert.True(t, first.Equal(second))
		source := first.Source()
		require.Len(t, source.Content, 2)
		require.NotNil(t, source.Content[1].KeyAlter)
		assert.True(t, math.IsNaN(float64(*source.Content[1].KeyAlter)))
	})
}

func TestUnavailableCoincidentKeysKeepDistinctSourceWithoutLoss(t *testing.T) {
	t.Parallel()

	bad := "<key><mode>none</mode></key>"
	got := importKeyFixture(t, bad+traditionalKey(0, 0)+bad)
	keys := got.Parts[0].Keys
	require.Len(t, keys, 3)
	assertEmptyKeyReport(t, got.Report)
	assert.NotEqual(t, keys[0].ID(), keys[2].ID())
	assert.False(t, keys[0].Equal(keys[2]))
	for _, key := range []musicxml.KeyChange{keys[0], keys[2]} {
		signature, known := key.Signature()
		assert.False(t, known)
		assert.Zero(t, signature)
		assert.Equal(t, new(mx.Mode("none")), key.Source().Mode)
	}
	requireActiveKey(t, got.Parts[0], 1, duration.Origin(), keys[2])
}

func TestKeyAtRejectsInvalidArguments(t *testing.T) {
	t.Parallel()

	var part musicxml.Part
	requireNoActiveKey(t, part, 1, duration.Origin())
	zero := musicxml.KeyChange{}
	assert.True(t, zero.Equal(musicxml.KeyChange{}))
	assert.Zero(t, zero.ID())
	assert.Zero(t, zero.Place())
	assert.Zero(t, zero.Source())
	assert.False(t, zero.Position().IsSet())
	sig, known := zero.Signature()
	assert.Zero(t, sig)
	assert.False(t, known)

	for _, tc := range []struct {
		name  string
		staff int
		at    duration.Position
	}{
		{"unset_position", 1, duration.Position{}},
		{"zero_staff", 0, duration.Origin()},
		{"negative_staff", -1, duration.Origin()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, found, err := part.KeyAt(tc.staff, tc.at)
			require.ErrorIs(t, err, musicxml.ErrKeyArgument)
			assert.False(t, found)
			assert.True(t, got.Equal(zero))
		})
	}
}

func TestKeyRefusalsAreIndependentOfReportOption(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		items []any
		staff *mx.StaffNumber
		want  error
	}{
		{"zero_staff", []any{attributes(traditionalKey(0, 0)), c4("4", "whole")}, new(mx.StaffNumber(0)), musicxml.ErrInconsistent},
		{"staff_above_int", []any{attributes(traditionalKey(0, 0)), c4("4", "whole")}, new(mx.StaffNumber(uint64(math.MaxInt) + 1)), musicxml.ErrOutOfRange},
		{"backup_before_measure", []any{backup("1"), attributes(traditionalKey(0, 0)), c4("4", "whole")}, nil, musicxml.ErrInconsistent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			doc := decodeText(t, onePart(bar1(tc.items...)).partwise())
			if tc.staff != nil {
				firstSourceKey(t, doc).Number = tc.staff
			}
			with, withErr := musicxml.Import(doc, musicxml.WithReport(true))
			without, withoutErr := musicxml.Import(doc, musicxml.WithReport(false))
			first := requireRefusal(t, with, withErr, tc.want)
			second := requireRefusal(t, without, withoutErr, tc.want)
			assert.Equal(t, "P1", first.Place.PartID)
			assert.Equal(t, 1, first.Place.MeasureOrdinal)
			assert.True(t, first.Place.Equal(second.Place))
		})
	}
}
