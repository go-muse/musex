package musicxml_test

import (
	"slices"
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func selectedChordScore(withTempo bool) xdoc {
	var first []any
	if withTempo {
		first = append(first, tempoSound("120"))
	}
	first = append(first, pitched("C", 4, "4", "whole").withTie("start"))

	return xdoc{parts: []xpart{
		{id: "P1", measures: []xmeasure{
			bar1(first...),
			meas("2", chordMark("", cRoot, "major", eBass),
				pitched("C", 4, "2", "half").withTie("stop"),
				chordMark("", cRoot, "major"),
				backup("2"), pitched("E", 3, "2", "half").withVoice("2"),
				rest("2", "half").withVoice("2")),
		}},
		{id: "P2", measures: []xmeasure{
			bar1(rest("4", "whole")), meas("2", pitched("G", 3, "2", "half"), rest("2", "half")),
		}},
		{id: "P3", measures: []xmeasure{
			bar1(pitched("F", 3, "4", "whole")),
		}},
	}}
}

func TestCompareSelectsSoundedPartsAndVoices(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		withTempo bool
	}{
		{"with_tempo_map", true}, {"without_tempo_map", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := importChordDocument(t, selectedChordScore(tc.withTempo))
			assert.Equal(t, tc.withTempo, got.Score != nil)
			p1, p2 := got.Parts[0], got.Parts[1]
			require.Len(t, p1.Voices, 2)
			require.Len(t, p2.Voices, 1)
			v1, v2, v3 := p1.Voices[0].Voice, p1.Voices[1].Voice, p2.Voices[0].Voice
			id := musicxml.HarmonyID{Part: 1, Measure: 2, Ordinal: 1}
			all := compareChordMark(t, got, id)
			reversed := compareChordMark(t, got, id,
				musicxml.HarmonySelection{Part: 2, Voices: []track.VoiceID{v3}},
				musicxml.HarmonySelection{Part: 1, Voices: []track.VoiceID{v2, v1}},
			)
			assert.Equal(t, musicxml.HarmonyExact, all.Status)
			assertChordSymbol(t, all, "C/E")
			assert.Equal(t, all, reversed)
			require.Len(t, all.Sounds, 3)
			assert.Equal(t, []int{1, 1, 2}, []int{all.Sounds[0].Part, all.Sounds[1].Part, all.Sounds[2].Part})
			require.NotNil(t, all.Analysis)
			require.Len(t, all.Analysis.Tones, 3)
			for i, sounding := range all.Sounds {
				assert.True(t, sounding.Sound.Note.Equal(all.Analysis.Tones[i].Note))
			}
			tied := slices.IndexFunc(all.Sounds, func(s musicxml.HarmonySound) bool {
				return s.Sound.Note.Spelling().Equal(spelling.C())
			})
			require.NotEqual(t, -1, tied)
			assert.Equal(t, []track.Occurrence{
				{Place: track.Place{Voice: v1, Bar: 1, Index: 0}, NoteIndex: 0},
				{Place: track.Place{Voice: v1, Bar: 2, Index: 0}, NoteIndex: 0},
			}, all.Sounds[tied].Sound.Parts)
			assert.Equal(t, duration.Origin(), all.Sounds[tied].Sound.Time.Start)
			assert.Equal(t, duration.MustNewPosition(3, 2), all.Sounds[tied].Sound.Time.End)

			p1Only := compareChordMark(t, got, id, musicxml.HarmonySelection{Part: 1})
			assert.Equal(t, musicxml.HarmonyDifferent, p1Only.Status)
			assert.Len(t, p1Only.Sounds, 2)
			assert.Equal(t, "5:G", comparisonMembers(p1Only.Missing))
			oneVoice := compareChordMark(t, got, id, musicxml.HarmonySelection{Part: 1, Voices: []track.VoiceID{v1}})
			assert.Len(t, oneVoice.Sounds, 1)
			assert.True(t, oneVoice.BassMismatch)
			ended := compareChordMark(t, got, id, musicxml.HarmonySelection{Part: 3})
			assert.Equal(t, "no-sounds", ended.Reason)
			assert.Empty(t, ended.Sounds)
			silence := compareChordMark(t, got, musicxml.HarmonyID{Part: 1, Measure: 2, Ordinal: 2})
			assert.Equal(t, musicxml.HarmonyUnavailable, silence.Status)
			assert.Equal(t, "no-sounds", silence.Reason)
			assert.Empty(t, silence.Sounds)
			require.NotNil(t, silence.Analysis)
			assert.Empty(t, silence.Analysis.Tones)

			for _, name := range []string{"first_reader", "second_reader"} {
				t.Run(name, func(t *testing.T) {
					t.Parallel()

					local := got.MustCompareHarmony(id)
					require.Equal(t, all, local)
					local.Sounds[tied].Sound.Parts[0] = track.Occurrence{}
					local.Sounds[0].Part = 9
					local.Analysis.Tones[0] = harmony.Tone{}
					local.Expected[0] = harmony.Member{}

					again := got.MustCompareHarmony(id)
					require.Len(t, again.Sounds, 3)
					assert.Equal(t, 1, again.Sounds[0].Part)
					assert.Equal(t, track.Occurrence{Place: track.Place{Voice: v1, Bar: 1, Index: 0}},
						again.Sounds[tied].Sound.Parts[0])
					require.NotNil(t, again.Analysis)
					assert.True(t, again.Analysis.Tones[0].Note.Equal(again.Sounds[0].Sound.Note))
					assert.Equal(t, "1:C 3:E 5:G", comparisonMembers(again.Expected))
				})
			}
		})
	}
}

func TestCompareHarmonyArguments(t *testing.T) {
	t.Parallel()

	result := importChordDocument(t, selectedChordScore(false))
	id := musicxml.HarmonyID{Part: 1, Measure: 2, Ordinal: 1}
	voice := result.Parts[0].Voices[0].Voice
	cases := []struct {
		name      string
		result    *musicxml.Result
		id        musicxml.HarmonyID
		selection []musicxml.HarmonySelection
	}{
		{"nil_result", nil, id, nil},
		{"empty_result", &musicxml.Result{}, id, nil},
		{"nonpositive_part", result, musicxml.HarmonyID{Part: 0, Measure: 1, Ordinal: 1}, nil},
		{"nonpositive_measure", result, musicxml.HarmonyID{Part: 1, Measure: -1, Ordinal: 1}, nil},
		{"nonpositive_ordinal", result, musicxml.HarmonyID{Part: 1, Measure: 1, Ordinal: 0}, nil},
		{"unknown_part", result, id, []musicxml.HarmonySelection{{Part: 9}}},
		{"foreign_voice", result, id, []musicxml.HarmonySelection{{Part: 2, Voices: []track.VoiceID{voice}}}},
		{"repeated_part", result, id, []musicxml.HarmonySelection{{Part: 1}, {Part: 1}}},
		{"repeated_voice", result, id, []musicxml.HarmonySelection{{Part: 1, Voices: []track.VoiceID{voice, voice}}}},
		{"invalid_selection_precedes_unknown_mark", result, firstChordMarkID(), []musicxml.HarmonySelection{{Part: 9}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := tc.result.CompareHarmony(tc.id, tc.selection...)
			assert.Nil(t, got)
			require.ErrorIs(t, err, musicxml.ErrHarmonyArgument)
			assert.PanicsWithError(t, err.Error(), func() { tc.result.MustCompareHarmony(tc.id, tc.selection...) })
		})
	}
	missing := compareChordMark(t, result, firstChordMarkID())
	assert.Equal(t, musicxml.HarmonyUnavailable, missing.Status)
	assert.Equal(t, "no-mark", missing.Reason)
	assert.Equal(t, -1, missing.Inversion)
	assert.Nil(t, missing.Analysis)
	assert.Empty(t, missing.Sounds)

	noMarks := importChordDocument(t, chordSymbolControl())
	assert.Empty(t, noMarks.Parts[0].Harmonies)
	assert.Equal(t, "no-mark", compareChordMark(t, noMarks, firstChordMarkID()).Reason)
}

func TestCompareHarmonyPitchModes(t *testing.T) {
	t.Parallel()

	doc := chordTransposedScore(tr("-1", "-2"), chordMark("", cRoot, "major", eBass))
	cases := []struct {
		name            string
		mode            musicxml.PitchMode
		root, bass      spelling.Spelling
		symbol, members string
	}{
		{"written", musicxml.PitchWritten, spelling.C(), spelling.E(), "C/E", "1:C 3:E 5:G"},
		{"sounding", musicxml.PitchSounding, spelling.BFlat(), spelling.D(), "B♭/D", "1:B-1 3:D 5:F"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := importChordDocument(t, doc, musicxml.WithPitchMode(tc.mode))
			mark := result.Parts[0].Harmonies[0]
			src := mark.Source()
			assert.Equal(t, "C", string(src.Content[0].Root.RootStep.Value))
			assert.Equal(t, "E", string(src.Content[2].Bass.BassStep.Value))
			got := compareChordMark(t, result, mark.ID())
			assert.Equal(t, musicxml.HarmonyExact, got.Status)
			assert.Equal(t, tc.root, got.Root)
			assert.Equal(t, tc.bass, got.RequiredBass)
			assert.Equal(t, tc.members, comparisonMembers(got.Expected))
			assertChordSymbol(t, got, tc.symbol)
		})
	}
}

func chordTransposedScore(transpose, mark string) xdoc {
	items := []any{attributes(divisions("1"), timeSig("4", "4"), transpose), mark}
	for _, n := range cMajorInversionNotes("4", "whole") {
		items = append(items, n)
	}
	return onePart(meas("1", items...))
}

func TestCompareHarmonyUsesPitchFrameAtMarkPosition(t *testing.T) {
	t.Parallel()

	var items []any
	items = append(items, attributes(divisions("1"), timeSig("4", "4"), tr("-1", "-2")),
		chordMark("", cRoot, "major", eBass), chordMark("", cRoot, "major", eBass, `<offset>2</offset>`))
	for _, n := range cMajorInversionNotes("2", "half") {
		items = append(items, n)
	}
	items = append(items, attributes(tr("0", "0")), chordMark("", cRoot, "major", eBass, `<offset>-1</offset>`))
	for _, n := range cMajorInversionNotes("2", "half") {
		items = append(items, n)
	}
	result := importChordDocument(t, onePart(meas("1", items...)), musicxml.WithPitchMode(musicxml.PitchSounding))
	marks := result.Parts[0].Harmonies
	require.Len(t, marks, 3)
	for i, want := range []struct {
		position duration.Position
		root     spelling.Spelling
		symbol   string
	}{
		{duration.Origin(), spelling.BFlat(), "B♭/D"},
		{duration.MustNewPosition(1, 2), spelling.C(), "C/E"},
		{duration.MustNewPosition(1, 4), spelling.BFlat(), "B♭/D"},
	} {
		assert.Equal(t, want.position, marks[i].Position())
		got := compareChordMark(t, result, marks[i].ID())
		assert.Equal(t, musicxml.HarmonyExact, got.Status)
		assert.Equal(t, want.root, got.Root)
		assertChordSymbol(t, got, want.symbol)
	}
}

func TestCompareHarmonyPitchFrameByStaff(t *testing.T) {
	t.Parallel()

	items := []any{attributes(divisions("1"), timeSig("4", "4"), "<staves>2</staves>", transposeEl("2", "-1", "-2", "")),
		chordMark("", cRoot, "major", eBass, "<staff>2</staff>"),
		chordMark("", cRoot, "major", eBass),
	}
	for _, n := range cMajorInversionNotes("4", "whole") {
		items = append(items, n.withStaff("2"))
	}
	result := importChordDocument(t, onePart(meas("1", items...)), musicxml.WithPitchMode(musicxml.PitchSounding))
	marks := result.Parts[0].Harmonies
	require.Len(t, marks, 2)
	explicit := compareChordMark(t, result, marks[0].ID())
	assert.Equal(t, musicxml.HarmonyExact, explicit.Status)
	assert.Equal(t, spelling.BFlat(), explicit.Root)
	assertChordSymbol(t, explicit, "B♭/D")
	unstaffed := compareChordMark(t, result, marks[1].ID())
	assert.Equal(t, musicxml.HarmonyUnavailable, unstaffed.Status)
	assert.Equal(t, "pitch-frame", unstaffed.Reason)
	assert.Equal(t, -1, unstaffed.Inversion)
	assertChordSymbol(t, unstaffed, "B♭/D")
}

func TestCompareHarmonyPitchFrameWithPartFallback(t *testing.T) {
	t.Parallel()

	written := chordTransposedScore(tr("1", "4"), chordMark("", cRoot, "major", eBass))
	for _, tc := range []struct {
		name, transpose, pitch string
		want                   musicxml.HarmonyStatus
		reason                 string
	}{
		{"neutral_transform", "", "C", musicxml.HarmonyExact, ""},
		{"different_coordinates", tr("-1", "-2"), "D", musicxml.HarmonyUnavailable, "pitch-frame"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			second := xpart{id: "P2", measures: []xmeasure{
				meas("1", attributes(divisions("1"), timeSig("4", "4"), tc.transpose),
					pitched(tc.pitch, 4, "4", "whole")),
			}}
			doc := xdoc{parts: []xpart{written.parts[0], second}}
			result := importChordDocument(t, doc, musicxml.WithPitchMode(musicxml.PitchSounding))
			assert.Equal(t, musicxml.PitchWritten, result.Parts[0].PitchMode)
			assert.Equal(t, musicxml.PitchSounding, result.Parts[1].PitchMode)
			samePart := compareChordMark(t, result, firstChordMarkID(), musicxml.HarmonySelection{Part: 1})
			assert.Equal(t, musicxml.HarmonyExact, samePart.Status)
			assertChordSymbol(t, samePart, "C/E")
			mixed := compareChordMark(t, result, firstChordMarkID())
			assert.Equal(t, tc.want, mixed.Status)
			assert.Equal(t, tc.reason, mixed.Reason)
			assert.Len(t, mixed.Sounds, 4)
			if tc.want == musicxml.HarmonyExact {
				assertChordSymbol(t, mixed, "C/E")
			} else {
				assert.Nil(t, mixed.Analysis)
			}
		})
	}
}

func TestCompareHarmonyPitchFrameUsesActiveTieLink(t *testing.T) {
	t.Parallel()

	const dRoot = `<root><root-step>D</root-step></root>`
	const insideLink = `<offset>0.5</offset>`
	neutral := tr("0", "0")
	unknown := tr("", "1")
	cases := []struct {
		name, attack, continuation    string
		changeAfterContinuationStarts bool
		want                          musicxml.HarmonyStatus
	}{
		{"neutral_attack_unknown_continuation", neutral, unknown, false, musicxml.HarmonyUnavailable},
		{"unknown_attack_neutral_continuation", unknown, neutral, false, musicxml.HarmonyExact},
		{"unknown_change_after_continuation_starts", neutral, neutral, true, musicxml.HarmonyExact},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			continuation := []any{attributes(tc.continuation), pitched("C", 4, "1", "quarter").withTie("stop")}
			if tc.changeAfterContinuationStarts {
				continuation = append(continuation, backup("0.75"), attributes(unknown))
			}
			score := xdoc{parts: []xpart{
				{id: "P1", measures: []xmeasure{
					meas("1", attributes(divisions("1"), timeSig("1", "4"), tc.attack),
						pitched("C", 4, "1", "quarter").withTie("start")),
					meas("2", continuation...),
				}},
				{id: "P2", measures: []xmeasure{
					meas("1", attributes(divisions("1"), timeSig("1", "4"), tr("-1", "-2")), rest("1", "quarter")),
					meas("2", chordMark("", dRoot, "power"), chordMark("", dRoot, "power", insideLink),
						pitched("A", 4, "1", "quarter")),
				}},
			}}
			result := importChordDocument(t, score, musicxml.WithPitchMode(musicxml.PitchSounding))
			require.Equal(t, musicxml.PitchWritten, result.Parts[0].PitchMode)
			require.Equal(t, musicxml.PitchSounding, result.Parts[1].PitchMode)
			marks := result.Parts[1].Harmonies
			require.Len(t, marks, 2)
			p1Voice := result.Parts[0].Voices[0].Voice
			locations := []struct {
				name     string
				position duration.Position
			}{
				{"at_link_start", duration.MustNewPosition(1, 4)},
				{"inside_link", duration.MustNewPosition(3, 8)},
			}
			for i, location := range locations {
				t.Run(location.name, func(t *testing.T) {
					t.Parallel()

					mark := marks[i]
					assert.Equal(t, location.position, mark.Position())
					got := compareChordMark(t, result, mark.ID())
					assert.Equal(t, tc.want, got.Status)
					require.Len(t, got.Sounds, 2)
					assert.Equal(t, 1, got.Sounds[0].Part)
					assert.Equal(t, spelling.C(), got.Sounds[0].Sound.Note.Spelling())
					assert.Equal(t, []track.Occurrence{
						{Place: track.Place{Voice: p1Voice, Bar: 1, Index: 0}},
						{Place: track.Place{Voice: p1Voice, Bar: 2, Index: 0}},
					}, got.Sounds[0].Sound.Parts)
					assert.Equal(t, 2, got.Sounds[1].Part)
					assert.Equal(t, spelling.G(), got.Sounds[1].Sound.Note.Spelling())
					if tc.want == musicxml.HarmonyUnavailable {
						assert.Equal(t, "pitch-frame", got.Reason)
						assert.Equal(t, -1, got.Inversion)
						assert.Nil(t, got.Analysis)
					} else {
						assert.Empty(t, got.Reason)
						assert.Equal(t, "1:C 5:G", comparisonMembers(got.Expected))
						assertChordSymbol(t, got, "C5")
					}
				})
			}
		})
	}
}
