package musicxml_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/spelling"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertChordSymbol(t *testing.T, comparison *musicxml.HarmonyComparison, symbol string) {
	t.Helper()

	require.NotNil(t, comparison.Analysis)
	assert.True(t, slices.ContainsFunc(comparison.Analysis.Readings, func(r harmony.Reading) bool {
		return r.Symbol == symbol && len(r.Missing) == 0
	}), "expected independent symbol %s, got %v", symbol, comparison.Analysis.Readings)
}

func chordDegree(degree int, alter, operation string) string {
	return fmt.Sprintf("<degree><degree-value>%d</degree-value><degree-alter>%s</degree-alter><degree-type>%s</degree-type></degree>",
		degree, alter, operation)
}

// The fixture notation uses the project's numeric spelling with one final ASPN digit.
func chordNoteList(pitches, dur, written string) []xnote {
	var notes []xnote
	for _, field := range strings.Fields(pitches) {
		octave, err := strconv.Atoi(field[len(field)-1:])
		if err != nil {
			panic(err)
		}
		n := pitched(field[:1], octave, dur, written)
		if len(field) > 2 {
			n = n.withAlter(field[1 : len(field)-1])
		}
		if len(notes) > 0 {
			n = n.withChord()
		}
		notes = append(notes, n)
	}
	return notes
}

func compareChordNotation(t *testing.T, mark, pitches string, options ...musicxml.Option) *musicxml.HarmonyComparison {
	t.Helper()

	items := []any{mark}
	for _, n := range chordNoteList(pitches, "4", "whole") {
		items = append(items, n)
	}
	if pitches == "" {
		items = append(items, rest("4", "whole"))
	}
	result := importChordDocument(t, onePart(bar1(items...)), options...)
	return compareChordMark(t, result, firstChordMarkID())
}

func comparisonMembers(members []harmony.Member) string {
	out := make([]string, 0, len(members))
	for _, m := range members {
		out = append(out, fmt.Sprintf("%d:%s", m.Degree, m.Name))
	}
	return strings.Join(out, " ")
}

func comparisonNames(members []spelling.Spelling) string {
	out := make([]string, 0, len(members))
	for _, m := range members {
		out = append(out, m.String())
	}
	return strings.Join(out, " ")
}

func TestCompareChordNotesAndAuthoredBass(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, pitches, bassXML, kind string
		wantStatus                   musicxml.HarmonyStatus
		missing, extra               string
		bass                         spelling.Spelling
		mismatch                     bool
		inversion                    int
		independent                  string
	}{
		{"unrestricted_inversion", "E3 G3 C4", "", "major", musicxml.HarmonyExact, "", "", spelling.Spelling{}, false, 1, "C/E"},
		{"required_bass_matches", "E3 G3 C4", eBass, "major", musicxml.HarmonyExact, "", "", spelling.E(), false, 1, "C/E"},
		{"required_bass_differs", "E3 G3 C4", gBass, "major", musicxml.HarmonyDifferent, "", "", spelling.G(), true, 2, "C/E"},
		{"kind_differs", "E3 G3 C4", eBass, "minor", musicxml.HarmonyDifferent, "3:E-1", "", spelling.E(), false, -1, "C/E"},
		{"external_bass_exact", "F+12 C4 E4 G4", fSharpBass, "major", musicxml.HarmonyExact, "", "", spelling.FSharp(), false, -1, ""},
		{"external_bass_octave_doubled", "F+12 F+13 C4 E4 G4", fSharpBass, "major", musicxml.HarmonyExact, "", "", spelling.FSharp(), false, -1, ""},
		{"external_bass_absent", "E2 C4 E4 G4", fSharpBass, "major", musicxml.HarmonyDifferent, "", "", spelling.FSharp(), true, -1, "C/E"},
		{"external_bass_wrong_spelling", "G-12 C4 E4 G4", fSharpBass, "major", musicxml.HarmonyDifferent, "", "G-1", spelling.FSharp(), true, -1, ""},
		{"spelling_and_order_of_extras", "E3 G3 C4 F-13 D5 D6", eBass, "major", musicxml.HarmonyDifferent, "", "D F-1", spelling.E(), false, 1, ""},
		{"inversion_with_matching_bass", "E3 G3 C4", firstInversion + eBass, "major", musicxml.HarmonyExact, "", "", spelling.E(), false, 1, "C/E"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := compareChordNotation(t, chordMark("", cRoot, tc.kind, tc.bassXML), tc.pitches)
			assert.Equal(t, tc.wantStatus, got.Status)
			assert.Empty(t, got.Reason)
			assert.Equal(t, spelling.C(), got.Root)
			wantThird := "3:E"
			if tc.kind == "minor" {
				wantThird = "3:E-1"
			}
			assert.Equal(t, "1:C "+wantThird+" 5:G", comparisonMembers(got.Expected))
			assert.Equal(t, tc.missing, comparisonMembers(got.Missing))
			assert.Equal(t, tc.extra, comparisonNames(got.Extra))
			assert.Equal(t, tc.bass, got.RequiredBass)
			assert.Equal(t, tc.mismatch, got.BassMismatch)
			assert.Equal(t, tc.inversion, got.Inversion)
			if tc.independent != "" {
				assertChordSymbol(t, got, tc.independent)
			} else if tc.wantStatus == musicxml.HarmonyExact {
				require.NotNil(t, got.Analysis)
				assert.False(t, slices.ContainsFunc(got.Analysis.Readings, func(r harmony.Reading) bool {
					return r.Symbol == "C/F♯"
				}))
				for _, tone := range got.Analysis.Tones {
					assert.False(t, tone.ExternalBass)
				}
			}
		})
	}
}

func TestCompareChordAuthoredTypesAndOmissions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, typeValue, root, pitches, inversion string
		status                                    musicxml.HarmonyStatus
		missing, extra                            string
		bassMismatch                              bool
	}{
		{"default_allows_optional_fifth", "", cRoot, "C3 E3 B-13", "", musicxml.HarmonyCompatible, "5:G", "", false},
		{"alternate_allows_optional_fifth", "alternate", cRoot, "C3 E3 B-13", "", musicxml.HarmonyCompatible, "5:G", "", false},
		{"explicit_requires_optional_fifth", "explicit", cRoot, "C3 E3 B-13", "", musicxml.HarmonyDifferent, "5:G", "", false},
		{"implied_allows_rootless", "implied", gRoot, "B3 D4 F4", "", musicxml.HarmonyCompatible, "1:G", "", false},
		{"alternate_requires_root", "alternate", gRoot, "B3 D4 F4", "", musicxml.HarmonyDifferent, "1:G", "", false},
		{"default_requires_root", "", gRoot, "B3 D4 F4", "", musicxml.HarmonyDifferent, "1:G", "", false},
		{"implied_one_note_does_not_suffice", "implied", gRoot, "B3", "", musicxml.HarmonyDifferent, "1:G 5:D 7:F", "", false},
		{"implied_extra_does_not_replace_seventh", "implied", gRoot, "B3 D4 F+14", "", musicxml.HarmonyDifferent, "1:G 7:F", "F+1", false},
		{"implied_matching_inversion", "implied", gRoot, "B3 D4 F4", firstInversion, musicxml.HarmonyCompatible, "1:G", "", false},
		{"implied_wrong_inversion", "implied", gRoot, "D3 F3 B3", firstInversion, musicxml.HarmonyDifferent, "1:G", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var attrs string
			if tc.typeValue != "" {
				attrs = ` type="` + tc.typeValue + `"`
			}
			got := compareChordNotation(t, chordMark(attrs, tc.root, "dominant", tc.inversion), tc.pitches)
			assert.Equal(t, tc.status, got.Status)
			assert.Empty(t, got.Reason)
			assert.Equal(t, tc.missing, comparisonMembers(got.Missing))
			assert.Equal(t, tc.extra, comparisonNames(got.Extra))
			assert.Equal(t, tc.bassMismatch, got.BassMismatch)
			if tc.inversion != "" {
				assert.Equal(t, 1, got.Inversion)
				assert.Equal(t, spelling.B(), got.RequiredBass)
			}
		})
	}
}

func TestCompareChordDegreeOperations(t *testing.T) {
	t.Parallel()

	const exact = musicxml.HarmonyExact
	const different = musicxml.HarmonyDifferent
	const unavailable = musicxml.HarmonyUnavailable
	cases := []struct {
		name, kind, pitches, modifiers string
		want                           musicxml.HarmonyStatus
		members, missing, extra        string
	}{
		{"add_ninth_without_seventh", "major", "C4 E4 G4 D5", chordDegree(9, "0", "add"), exact, "1:C 3:E 5:G 9:D", "", ""},
		{"add_member_mandatory", "major", "C4 E4 G4", chordDegree(9, "0", "add"), different, "1:C 3:E 5:G 9:D", "9:D", ""},
		{"add_uses_minor_seventh_base", "major", "C4 E4 G4 B4", chordDegree(7, "1", "add"), exact, "1:C 3:E 5:G 7:B", "", ""},
		{"add_sharp_ninth_inside_octave", "major", "C4 D+14 E4 G4", chordDegree(9, "1", "add"), exact, "1:C 3:E 5:G 9:D+1", "", ""},
		{"add_two_spellings_on_one_degree", "major", "C4 E4 G4 D-15 D+15", chordDegree(9, "1", "add") + chordDegree(9, "-1", "add"),
			exact, "1:C 3:E 5:G 9:D-1 9:D+1", "", ""},
		{"alter_relative_to_minor_third", "minor", "C4 E4 G4", chordDegree(3, "1", "alter"), exact, "1:C 3:E 5:G", "", ""},
		{"altered_fifth_is_mandatory", "dominant", "C4 E4 B-14", chordDegree(5, "-1", "alter"), different, "1:C 3:E 5:G-1 7:B-1", "5:G-1", ""},
		{"original_of_altered_member_is_extra", "minor", "C4 E-14 G4", chordDegree(3, "1", "alter"), different, "1:C 3:E 5:G", "3:E", "E-1"},
		{"subtract_fifth", "major", "C4 E4", chordDegree(5, "0", "subtract"), exact, "1:C 3:E", "", ""},
		{"removed_member_is_extra", "major", "C4 E4 G4", chordDegree(5, "0", "subtract"), different, "1:C 3:E", "", "G"},
		{"subtract_matches_the_minor_third", "minor", "C4 G4", chordDegree(3, "0", "subtract"), exact, "1:C 5:G", "", ""},
		{"other_explicit_root", "other", "C4 F+14 A4", chordDegree(6, "0", "add") + chordDegree(4, "1", "add") + chordDegree(1, "0", "add"),
			exact, "1:C 4:F+1 6:A", "", ""},
		{"other_has_no_implicit_root", "other", "E4 G4", chordDegree(3, "0", "add") + chordDegree(5, "0", "add"),
			exact, "3:E 5:G", "", ""},
		{"alter_target_absent", "major", "C4 E4 G4", chordDegree(7, "1", "alter"), unavailable, "", "", ""},
		{"subtract_target_absent", "major", "C4 E4 G4", chordDegree(9, "0", "subtract"), unavailable, "", "", ""},
		{"identical_add", "major", "C4 E4 G4", chordDegree(5, "0", "add"), unavailable, "", "", ""},
		{"conflicting_operations", "major", "C4 E4 G4", chordDegree(5, "0", "subtract") + chordDegree(5, "1", "alter"),
			unavailable, "", "", ""},
		{"subtract_then_add_same_member", "major", "C4 E4 G4", chordDegree(5, "0", "subtract") + chordDegree(5, "0", "add"),
			unavailable, "", "", ""},
		{"add_then_subtract_same_member", "major", "C4 E4 G4", chordDegree(5, "0", "add") + chordDegree(5, "0", "subtract"),
			unavailable, "", "", ""},
		{"subtract_and_add_differently_spelled_member", "major", "C4 E4 G+14", chordDegree(5, "0", "subtract") + chordDegree(5, "1", "add"),
			exact, "1:C 3:E 5:G+1", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := compareChordNotation(t, chordMark(` type="explicit"`, cRoot, tc.kind, tc.modifiers), tc.pitches)
			assert.Equal(t, tc.want, got.Status)
			require.NotNil(t, got.Analysis)
			if tc.want == unavailable {
				assert.Equal(t, "conflicting-spec", got.Reason)
				assert.Equal(t, -1, got.Inversion)
				assertChordSymbol(t, got, "C")
				return
			}
			assert.Empty(t, got.Reason)
			assert.Equal(t, tc.members, comparisonMembers(got.Expected))
			assert.Equal(t, tc.missing, comparisonMembers(got.Missing))
			assert.Equal(t, tc.extra, comparisonNames(got.Extra))
			if tc.name == "subtract_fifth" {
				assert.False(t, slices.ContainsFunc(got.Analysis.Readings, func(r harmony.Reading) bool {
					return r.Kind == "triad-major"
				}))
			}
		})
	}

	t.Run("modified_member_required_even_when_implied", func(t *testing.T) {
		t.Parallel()

		mark := chordMark(` type="implied"`, cRoot, "dominant", chordDegree(5, "-1", "alter"))
		got := compareChordNotation(t, mark, "C4 E4 B-14")
		assert.Equal(t, different, got.Status)
		assert.Equal(t, "5:G-1", comparisonMembers(got.Missing))
	})
	t.Run("inversion_uses_modified_order", func(t *testing.T) {
		t.Parallel()

		mark := chordMark("", cRoot, "dominant", `<inversion>2</inversion>`, chordDegree(5, "0", "subtract"))
		got := compareChordNotation(t, mark, "B-13 C4 E4")
		assert.Equal(t, exact, got.Status)
		assert.Equal(t, 2, got.Inversion)
		assert.Equal(t, spelling.BFlat(), got.RequiredBass)
	})
}

func TestCompareSupportedMusicXMLKinds(t *testing.T) {
	t.Parallel()

	cases := []struct{ kind, pitches, expected string }{
		{"major", "C4 E4 G4", "1:C 3:E 5:G"},
		{"minor", "C4 E-14 G4", "1:C 3:E-1 5:G"},
		{"augmented", "C4 E4 G+14", "1:C 3:E 5:G+1"},
		{"diminished", "C4 E-14 G-14", "1:C 3:E-1 5:G-1"},
		{"dominant", "C4 E4 G4 B-14", "1:C 3:E 5:G 7:B-1"},
		{"major-seventh", "C4 E4 G4 B4", "1:C 3:E 5:G 7:B"},
		{"minor-seventh", "C4 E-14 G4 B-14", "1:C 3:E-1 5:G 7:B-1"},
		{"diminished-seventh", "C4 E-14 G-14 B-24", "1:C 3:E-1 5:G-1 7:B-2"},
		{"augmented-seventh", "C4 E4 G+14 B-14", "1:C 3:E 5:G+1 7:B-1"},
		{"half-diminished", "C4 E-14 G-14 B-14", "1:C 3:E-1 5:G-1 7:B-1"},
		{"major-minor", "C4 E-14 G4 B4", "1:C 3:E-1 5:G 7:B"},
		{"major-sixth", "C4 E4 G4 A4", "1:C 3:E 5:G 6:A"},
		{"minor-sixth", "C4 E-14 G4 A4", "1:C 3:E-1 5:G 6:A"},
		{"dominant-ninth", "C4 E4 G4 B-14 D5", "1:C 3:E 5:G 7:B-1 9:D"},
		{"major-ninth", "C4 E4 G4 B4 D5", "1:C 3:E 5:G 7:B 9:D"},
		{"minor-ninth", "C4 E-14 G4 B-14 D5", "1:C 3:E-1 5:G 7:B-1 9:D"},
		{"dominant-11th", "C4 E4 G4 B-14 D5 F5", "1:C 3:E 5:G 7:B-1 9:D 11:F"},
		{"major-11th", "C4 E4 G4 B4 D5 F5", "1:C 3:E 5:G 7:B 9:D 11:F"},
		{"minor-11th", "C4 E-14 G4 B-14 D5 F5", "1:C 3:E-1 5:G 7:B-1 9:D 11:F"},
		{"dominant-13th", "C4 E4 G4 B-14 D5 F5 A5", "1:C 3:E 5:G 7:B-1 9:D 11:F 13:A"},
		{"major-13th", "C4 E4 G4 B4 D5 F5 A5", "1:C 3:E 5:G 7:B 9:D 11:F 13:A"},
		{"minor-13th", "C4 E-14 G4 B-14 D5 F5 A5", "1:C 3:E-1 5:G 7:B-1 9:D 11:F 13:A"},
		{"suspended-second", "C4 D4 G4", "1:C 2:D 5:G"},
		{"suspended-fourth", "C4 F4 G4", "1:C 4:F 5:G"},
		{"power", "C4 G4", "1:C 5:G"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()

			got := compareChordNotation(t, chordMark(` type="explicit"`, cRoot, tc.kind), tc.pitches)
			assert.Equal(t, musicxml.HarmonyExact, got.Status)
			assert.Equal(t, tc.expected, comparisonMembers(got.Expected))
			assert.Empty(t, got.Missing)
			assert.Empty(t, got.Extra)
		})
	}
}

func TestCompareTristanSpelling(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, pitches  string
		status         musicxml.HarmonyStatus
		missing, extra string
	}{
		{"exact", "F3 B3 D+14 G+14", musicxml.HarmonyExact, "", ""},
		{"enharmonic_substitute", "F3 B3 E-14 G+14", musicxml.HarmonyDifferent, "6:D+1", "E-1"},
		{"extra_tone", "F3 B3 D+14 G+14 C5", musicxml.HarmonyDifferent, "", "C"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := compareChordNotation(t, chordMark("", fRoot, "Tristan"), tc.pitches)
			assert.Equal(t, tc.status, got.Status)
			assert.Empty(t, got.Reason)
			assert.Equal(t, "1:F 4:B 6:D+1 9:G+1", comparisonMembers(got.Expected))
			assert.Equal(t, tc.missing, comparisonMembers(got.Missing))
			assert.Equal(t, tc.extra, comparisonNames(got.Extra))
			require.NotNil(t, got.Analysis)
		})
	}
}

func TestCompareUnavailablePreservesIndependentAnalysis(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, mark, pitches, reason string
		wantAnalysis                bool
	}{
		{"none", chordMark("", cRoot, "none"), "C4 E4 G4", "no-chord", true},
		{"none_with_numeral_wins", chordMark("", `<numeral><numeral-root>5</numeral-root></numeral>`, "none"), "C4 E4 G4", "no-chord", true},
		{"numeral", chordMark("", `<numeral><numeral-root text="V">5</numeral-root></numeral>`, "major"), "C4 E4 G4", "unsupported-form", true},
		{"function", chordMark("", `<function>ii</function>`, "minor"), "C4 E4 G4", "unsupported-form", true},
		{"pedal", chordMark("", cRoot, "pedal"), "C4 E4 G4", "unsupported-form", true},
		{"ambiguous_other", chordMark("", cRoot, "other"), "C4 E4 G4", "unsupported-form", true},
		{"contradictory_bass_inversion", chordMark("", cRoot, "major", firstInversion, gBass), "C4 E4 G4", "conflicting-spec", true},
		{"inversion_out_of_bounds", chordMark("", cRoot, "major", `<inversion>3</inversion>`), "C4 E4 G4", "conflicting-spec", true},
		{"empty_sounds", chordMark("", cRoot, "major"), "", "no-sounds", true},
		{"microtone", chordMark("", cRoot, "major"), "C0.54 E4 G4", "unsupported-pitch", false},
		{"no_chord_precedes_microtone", chordMark("", cRoot, "none"), "C0.54 E4 G4", "no-chord", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := compareChordNotation(t, tc.mark, tc.pitches)
			assert.Equal(t, musicxml.HarmonyUnavailable, got.Status)
			assert.Equal(t, tc.reason, got.Reason)
			assert.Equal(t, -1, got.Inversion)
			assert.Len(t, got.Sounds, len(strings.Fields(tc.pitches)))
			if !tc.wantAnalysis {
				assert.Nil(t, got.Analysis)
			} else if tc.pitches == "" {
				require.NotNil(t, got.Analysis)
				assert.Empty(t, got.Analysis.Tones)
				assert.Empty(t, got.Analysis.Readings)
			} else {
				assertChordSymbol(t, got, "C")
			}
		})
	}
}

func TestCompareHarmonyConflictingDegreePrecedesUnsupportedPitch(t *testing.T) {
	t.Parallel()

	addFractionalNinth := chordDegree(9, "0.5", "add")
	removeAbsentThirteenth := chordDegree(13, "0", "subtract")
	cases := []struct {
		name, first, second string
	}{
		{"fractional_degree_first", addFractionalNinth, removeAbsentThirteenth},
		{"conflicting_degree_first", removeAbsentThirteenth, addFractionalNinth},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mark := chordMark("", cRoot, "major", tc.first, tc.second)
			got := compareChordNotation(t, mark, "C4 E4 G4")
			assert.Equal(t, musicxml.HarmonyUnavailable, got.Status)
			assert.Equal(t, "conflicting-spec", got.Reason)
			assert.Equal(t, -1, got.Inversion)
			assertChordSymbol(t, got, "C")
		})
	}
}

func TestCompareHarmonyConflictingBassPrecedesUnsupportedPitch(t *testing.T) {
	t.Parallel()

	const thirdInversion = `<inversion>3</inversion>`
	addFractionalSecond := chordDegree(2, "0.5", "add")
	cases := []struct {
		name, bass, reason string
	}{
		{"bass_conflicts_with_inversion", eBass, "conflicting-spec"},
		{"bass_matches_inversion", gBass, "unsupported-pitch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// The added second puts G at index three in the order C, D, E, G.
			mark := chordMark("", cRoot, "major", thirdInversion, tc.bass, addFractionalSecond)
			got := compareChordNotation(t, mark, "C4 E4 G4")
			assert.Equal(t, musicxml.HarmonyUnavailable, got.Status)
			assert.Equal(t, tc.reason, got.Reason)
			assert.Equal(t, -1, got.Inversion)
			assertChordSymbol(t, got, "C")
		})
	}
}

func TestCompareUnknownTypeAndUnsupportedSystem(t *testing.T) {
	t.Parallel()

	const offset = `<offset>2</offset>`
	doc := chordSymbolControl(chordMark("", cRoot, "major", eBass, offset))
	t.Run("unknown_type_in_prebuilt_document", func(t *testing.T) {
		t.Parallel()

		input := decodeText(t, doc.partwise())
		firstXMLHarmony(t, input).Type = new(mx.HarmonyType("unspecified-by-schema"))
		result, err := musicxml.Import(input)
		require.NoError(t, err)
		got := compareChordMark(t, result, firstChordMarkID())
		assert.Equal(t, musicxml.HarmonyUnavailable, got.Status)
		assert.Equal(t, "unsupported-form", got.Reason)
		assert.Equal(t, -1, got.Inversion)
		assertChordSymbol(t, got, "C/E")
	})
	t.Run("nontraditional_instrument", func(t *testing.T) {
		t.Parallel()

		inst := quarterToneInstrument(t)
		result := importChordDocument(t, doc, musicxml.WithInstruments(func(musicxml.FilePart) (*instrument.Instrument, error) {
			return inst, nil
		}))
		got := compareChordMark(t, result, firstChordMarkID())
		assert.Equal(t, musicxml.HarmonyUnavailable, got.Status)
		assert.Equal(t, "unsupported-pitch", got.Reason)
		assert.Equal(t, -1, got.Inversion)
		assert.Len(t, got.Sounds, 3)
		assert.Nil(t, got.Analysis)
	})
}
