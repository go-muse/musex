package harmony_test

import (
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// K-9a: choices stay distinct by input index, including duplicate readings.
func TestAnalyzeProgressionBranching(t *testing.T) {
	t.Parallel()
	in := progressionCadence()
	in.Sections[1].Choices = append(in.Sections[1].Choices, progressionSupport("E", progressionMinor))
	got := progressionAnalyze(t, in)
	want := [][]harmony.ChoiceRef{
		{{Section: 0, Choice: 0}, {Section: 1, Choice: 0}},
		{{Section: 0, Choice: 0}, {Section: 1, Choice: 1}},
		{{Section: 1, Choice: 0}, {Section: 2, Choice: 0}},
		{{Section: 1, Choice: 1}, {Section: 2, Choice: 0}},
	}
	for _, school := range []string{"OMT", "AM"} {
		var paths [][]harmony.ChoiceRef
		for _, f := range progressionFindings(got, school, "transition", nil) {
			paths = append(paths, f.Path)
		}
		assert.ElementsMatch(t, want, paths, school)
	}

	in.Sections[1].Choices = nil
	got = progressionAnalyze(t, in)
	for _, school := range []string{"OMT", "AM"} {
		assert.Empty(t, progressionFindings(got, school, "transition", nil))
		missing := progressionFinding(t, got, school, "group", "", "insufficient", []harmony.ChoiceRef{{Section: 1, Choice: -1}})
		assert.Equal(t, "no-support", missing.Reason)
	}

	in.Sections[1].Choices = []harmony.HarmonicSupport{progressionSupport("G", progressionDominant), progressionSupport("G", progressionDominant)}
	got = progressionAnalyze(t, in)
	require.Len(t, got.Frames[1].Degrees, 2)
	assert.Equal(t, "V7", got.Frames[1].Degrees[0].Reading.Roman)
	assert.Equal(t, "V7", got.Frames[1].Degrees[1].Reading.Roman)
	for _, school := range []string{"OMT", "AM"} {
		for _, path := range want[2:] {
			progressionFinding(t, got, school, "transition", "resolve-tonic", "confirmed", path)
		}
	}
}

// K-9a: only the added-ninth interpretation contains written D.
func TestAnalyzeProgressionAlternativeMembership(t *testing.T) {
	t.Parallel()
	s, _ := progressionScore(progressionFourFour(), progressionQuarters("C4", "D4", "E4"))
	in := harmony.ProgressionRequest{Score: s, Sections: []harmony.HarmonicSection{progressionSection(0, 12,
		progressionSupport("C", progressionMajor), progressionSupport("C", "added-ninth"))}}
	got := progressionAnalyze(t, in)
	progressionMember(t, got, []harmony.ChoiceRef{{Choice: 0}}, 4, 8, 1, "nonmember", "confirmed", "")
	progressionMember(t, got, []harmony.ChoiceRef{{Choice: 1}}, 4, 8, 1, "member", "confirmed", "")
	progressionGesture(t, got, "passing", "confirmed", []harmony.ChoiceRef{{Choice: 0}}, 4, 8)
	assert.False(t, progressionHas(got, "OMT", "gesture", "passing", []harmony.ChoiceRef{{Choice: 1}}))

	in.Sections[0].Choices = nil
	got = progressionAnalyze(t, in)
	progressionMember(t, got, []harmony.ChoiceRef{{Choice: -1}}, 4, 8, 1, "", "insufficient", "no-support")
}

func TestAnalyzeProgressionKnownFormulaAndOpenSupport(t *testing.T) {
	t.Parallel()
	s, _ := progressionScore(progressionFourFour(), progressionQuarters("E4", "G4", "F#4", "Gb4"))
	short := progressionSupport("C", progressionMajor)
	partial := progressionSupport("C", progressionMajor)
	root := harmony.Member{Degree: 1, Name: spelling.MustParse("C")}
	partial.Reading.Present = []harmony.Member{root}
	partialOpen := partial
	partialOpen.Open = true
	detailed := progressionSupport("C", progressionMajor)
	detailed.Reading.Present = []harmony.Member{root}
	detailed.Reading.Missing = []harmony.Member{{Degree: 5, Name: spelling.MustParse("G")}}
	detailed.Names = []spelling.Spelling{spelling.MustParse("E")}
	detailed.Open = true
	custom := harmony.HarmonicSupport{Structure: &harmony.Structure{Kind: "component"}, Names: []spelling.Spelling{spelling.MustParse("E"), spelling.MustParse("F+1")}}
	open := custom
	open.Open = true
	in := harmony.ProgressionRequest{Score: s, Sections: []harmony.HarmonicSection{progressionSection(0, 16, short, partial, partialOpen, detailed, custom, open)}}
	got := progressionAnalyze(t, in)
	for choice := range 4 {
		path := []harmony.ChoiceRef{{Choice: choice}}
		progressionMember(t, got, path, 0, 4, 0, "member", "confirmed", "")
		progressionMember(t, got, path, 4, 8, 1, "member", "confirmed", "")
		progressionMember(t, got, path, 8, 12, 2, "nonmember", "confirmed", "")
	}
	for choice := 4; choice < 6; choice++ {
		path := []harmony.ChoiceRef{{Choice: choice}}
		progressionMember(t, got, path, 8, 12, 2, "member", "confirmed", "")
	}
	progressionMember(t, got, []harmony.ChoiceRef{{Choice: 4}}, 12, 16, 3, "nonmember", "confirmed", "")
	progressionMember(t, got, []harmony.ChoiceRef{{Choice: 5}}, 12, 16, 3, "", "insufficient", "incomplete-members")
	require.Len(t, got.Sections[0].Choices, 6)
	assert.Equal(t, partial.Reading.Present, got.Sections[0].Choices[1].Reading.Present)
	assert.Equal(t, partial.Reading.Present, got.Sections[0].Choices[2].Reading.Present)
	assert.Equal(t, detailed.Reading.Present, got.Sections[0].Choices[3].Reading.Present)
	assert.Equal(t, detailed.Reading.Missing, got.Sections[0].Choices[3].Reading.Missing)

	t.Run("name outside the formula", func(t *testing.T) {
		bad := progressionSupport("C", progressionMajor)
		bad.Names = []spelling.Spelling{spelling.MustParse("F+1")}
		req := harmony.ProgressionRequest{Sections: []harmony.HarmonicSection{progressionSection(0, 16, bad)}}
		invalid, err := harmony.AnalyzeProgression(system.Traditional(), req)
		require.ErrorIs(t, err, harmony.ErrInvalidProgression)
		assert.Nil(t, invalid)
	})
	t.Run("same member declared present and missing", func(t *testing.T) {
		bad := progressionSupport("C", progressionMajor)
		bad.Reading.Present = []harmony.Member{root}
		bad.Reading.Missing = []harmony.Member{root}
		req := harmony.ProgressionRequest{Sections: []harmony.HarmonicSection{progressionSection(0, 16, bad)}}
		invalid, err := harmony.AnalyzeProgression(system.Traditional(), req)
		require.ErrorIs(t, err, harmony.ErrInvalidProgression)
		assert.Nil(t, invalid)
	})
}

// K-9b: the presence of a root and a known inversion are independent.
func TestAnalyzeProgressionPartialReadings(t *testing.T) {
	t.Parallel()
	rootless := harmony.HarmonicSupport{
		Structure: &harmony.Structure{Kind: "component", Indices: []int{4, 5}, Gaps: []harmony.Gap{{Steps: 3, Semitones: 5}}},
		Names:     []spelling.Spelling{spelling.MustParse("C"), spelling.MustParse("F")},
	}
	g7 := progressionSupport("G", progressionDominant)
	g7.Reading.Inversion = -1
	g7.Reading.Bass = spelling.MustParse("C+1")
	in := progressionSequence("C", "ionian", rootless, g7)
	var ids []score.PartID
	in.Score, ids = progressionScore(progressionFourFour(), progressionQuarters("C4", "C#4"))
	voice := in.Score.MustPart(ids[0]).MustVoices()[0]
	source := harmony.NoteSource{Part: ids[0], Occurrence: track.Occurrence{Place: track.Place{Voice: voice, Bar: 1, Index: 0}}}
	in.Sections[0].Choices[0].Sources = []harmony.NoteSource{source}
	got := progressionAnalyze(t, in)
	require.Len(t, got.Sections, 2)
	require.Len(t, got.Sections[0].Choices, 1)
	choice := got.Sections[0].Choices[0]
	assert.Equal(t, rootless.Structure, choice.Structure)
	assert.Equal(t, rootless.Names, choice.Names)
	assert.Equal(t, []harmony.NoteSource{source}, choice.Sources)
	assert.Empty(t, got.Frames[0].Degrees[0].Roots)
	for _, school := range []string{"OMT", "AM"} {
		absent := progressionFinding(t, got, school, "group", "", "insufficient", progressionPath(0))
		assert.Equal(t, "no-root", absent.Reason)
		progressionFinding(t, got, school, "group", "D", "confirmed", progressionPath(1))
	}
	degree := got.Frames[1].Degrees[0].Reading
	assert.Equal(t, 5, degree.Degree.Number)
	assert.Zero(t, degree.Degree.Alter)
	assert.Empty(t, degree.Roman)
	assert.Equal(t, -1, degree.Reading.Inversion)
	progressionMember(t, got, progressionPath(1), 4, 8, 1, "nonmember", "confirmed", "")
}

// K-9c and GS-3: local musical facts survive missing tonality.
func TestAnalyzeProgressionLocalFactsWithoutTonality(t *testing.T) {
	t.Parallel()
	s, _ := progressionScore(progressionFourFour(), progressionQuarters("C4", "D4", "E4"))
	in := harmony.ProgressionRequest{Score: s, Sections: []harmony.HarmonicSection{progressionSection(0, 12, progressionSupport("C", progressionMajor))}}
	got := progressionAnalyze(t, in)
	require.Len(t, got.Frames, 1)
	assert.False(t, got.Frames[0].Context.IsValid())
	progressionMember(t, got, progressionPath(0), 0, 4, 0, "member", "confirmed", "")
	progressionMember(t, got, progressionPath(0), 4, 8, 1, "nonmember", "confirmed", "")
	progressionGesture(t, got, "passing", "confirmed", progressionPath(0), 4, 8)
	for _, school := range []string{"OMT", "AM"} {
		missing := progressionFinding(t, got, school, "group", "", "insufficient", progressionPath(0))
		assert.Equal(t, "no-context", missing.Reason)
	}
	out := progressionAnalyze(t, harmony.ProgressionRequest{})
	assert.Empty(t, out.Sections)
	assert.Empty(t, out.Frames)
	assert.Empty(t, out.Sounds)
	assert.Empty(t, out.Findings)
	assert.Equal(t, out, harmony.MustAnalyzeProgression(system.Traditional(), harmony.ProgressionRequest{}))
}

func TestAnalyzeProgressionContextBoundaryInsideSound(t *testing.T) {
	t.Parallel()
	in := progressionSequence("C", "ionian", progressionSupport("C", progressionMajor), progressionSupport("C", progressionMajor))
	in.Score, _ = progressionScore(progressionFourFour(), progressionQuarters("A3", "C4", "E4"))
	in.Sections[0].Start = progressionTick(4)
	in.Sections[0].End = progressionTick(8)
	in.Sections[1].Start = progressionTick(8)
	in.Sections[1].End = progressionTick(9)
	in.Contexts = append(in.Contexts, harmony.ContextSpan{Start: progressionTick(6), Context: progressionContext("F", "ionian")})
	got := progressionAnalyze(t, in)
	require.Len(t, got.Frames, 3)
	assert.Equal(t, 0, got.Frames[0].Section)
	assert.Equal(t, 0, got.Frames[1].Section)
	assert.True(t, got.Frames[0].End.Equal(progressionTick(6)))
	assert.True(t, got.Frames[1].Start.Equal(progressionTick(6)))
	assert.Equal(t, "I", got.Frames[0].Degrees[0].Reading.Roman)
	assert.Equal(t, "V", got.Frames[1].Degrees[0].Reading.Roman)
	assert.Equal(t, 1, got.Frames[2].Section)
	require.Len(t, got.Sounds, 2)
	assert.True(t, got.Sounds[0].Start.Equal(progressionTick(4)))
	assert.True(t, got.Sounds[0].End.Equal(progressionTick(8)))
	assert.True(t, got.Sounds[1].End.Equal(progressionTick(12)))
	progressionMember(t, got, progressionPath(0), 4, 8, 0, "member", "confirmed", "")
	progressionMember(t, got, progressionPath(1), 8, 9, 1, "member", "confirmed", "")
	for _, school := range []string{"OMT", "AM"} {
		gotPaths := progressionFindings(got, school, "transition", nil)
		require.Len(t, gotPaths, 1)
		assert.Equal(t, progressionPath(0, 1), gotPaths[0].Path)
	}

	in.Sections[1].Start = progressionTick(9)
	in.Sections[0].End = progressionTick(9)
	in.Sections[1].End = progressionTick(12)
	in.Contexts[1].Start = progressionTick(9)
	in.Sections[0].Choices[0] = progressionSupport("G", progressionDominant)
	got = progressionAnalyze(t, in)
	for _, school := range []string{"OMT", "AM"} {
		f := progressionFinding(t, got, school, "transition", "", "insufficient", progressionPath(0, 1))
		assert.Equal(t, "changed-context", f.Reason)
	}
}

func TestAnalyzeProgressionInvalidInputs(t *testing.T) {
	t.Parallel()
	type mutation func(*harmony.ProgressionRequest, score.PartID, track.VoiceID)
	tests := []struct {
		name     string
		edit     mutation
		category error
	}{
		{"unset start", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Sections[0].Start = duration.Position{}
		}, nil},
		{"empty section", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Sections[0].End = in.Sections[0].Start
		}, nil},
		{"section gap", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Sections[1].Start = progressionTick(5)
		}, nil},
		{"section overlap", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Sections[1].Start = progressionTick(3)
		}, nil},
		{"both reading and structure", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Sections[0].Choices[0].Structure = &harmony.Structure{Kind: "component"}
		}, nil},
		{"choice with no reading", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Sections[0].Choices[0] = harmony.HarmonicSupport{}
		}, nil},
		{"unknown part", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Selection = []score.Selection{{}}
		}, score.ErrPart},
		{"unknown voice", func(in *harmony.ProgressionRequest, p score.PartID, _ track.VoiceID) {
			in.Selection = []score.Selection{{Part: p, Voices: []track.VoiceID{{}}}}
		}, track.ErrVoice},
		{"duplicate part", func(in *harmony.ProgressionRequest, p score.PartID, _ track.VoiceID) {
			in.Selection = []score.Selection{{Part: p}, {Part: p}}
		}, score.ErrInvalidArgument},
		{"duplicate voice", func(in *harmony.ProgressionRequest, p score.PartID, v track.VoiceID) {
			in.Selection = []score.Selection{{Part: p, Voices: []track.VoiceID{v, v}}}
		}, score.ErrInvalidArgument},
		{"selection without score", func(in *harmony.ProgressionRequest, p score.PartID, _ track.VoiceID) {
			in.Score = nil
			in.Selection = []score.Selection{{Part: p}}
		}, nil},
		{"source without score", func(in *harmony.ProgressionRequest, p score.PartID, v track.VoiceID) {
			in.Score = nil
			in.Sections[0].Choices[0].Sources = []harmony.NoteSource{{Part: p, Occurrence: track.Occurrence{Place: track.Place{Voice: v, Bar: 1}}}}
		}, nil},
		{"unset score", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) { in.Score = &score.Score{} }, score.ErrUnset},
		{"invalid note occurrence", func(in *harmony.ProgressionRequest, p score.PartID, v track.VoiceID) {
			in.Sections[0].Choices[0].Sources = []harmony.NoteSource{{Part: p, Occurrence: track.Occurrence{Place: track.Place{Voice: v, Bar: 1}, NoteIndex: 1}}}
		}, nil},
		{"same position compared", func(in *harmony.ProgressionRequest, p score.PartID, _ track.VoiceID) {
			in.Metric = []harmony.MetricPair{{Part: p, A: progressionTick(1), B: progressionTick(1), Relation: "equal"}}
		}, nil},
		{"metric contradiction with grid", func(in *harmony.ProgressionRequest, p score.PartID, _ track.VoiceID) {
			in.Metric = []harmony.MetricPair{{Part: p, A: progressionTick(0), B: progressionTick(4), Relation: "weaker"}}
		}, nil},
		{"metric contradiction across reverse pair", func(in *harmony.ProgressionRequest, p score.PartID, _ track.VoiceID) {
			in.Metric = []harmony.MetricPair{{Part: p, A: progressionTick(1), B: progressionTick(2), Relation: "weaker"},
				{Part: p, A: progressionTick(2), B: progressionTick(1), Relation: "weaker"}}
		}, nil},
		{"cadential mark spans two sections", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Phrases = []harmony.PhraseMark{{Kind: "cadential-dominant", First: 0, Last: 1}}
		}, nil},
		{"different contexts overlap between attacks", func(in *harmony.ProgressionRequest, _ score.PartID, _ track.VoiceID) {
			in.Contexts[0].End = progressionTick(4)
			in.Contexts = append(in.Contexts, harmony.ContextSpan{Start: progressionTick(1), End: progressionTick(2), Context: progressionContext("F", "ionian")})
		}, harmony.ErrContextConflict},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := progressionCadence()
			var ids []score.PartID
			in.Score, ids = progressionScore(progressionFourFour(), progressionQuarters("F4", "G4", "C4"))
			tc.edit(&in, ids[0], in.Score.MustPart(ids[0]).MustVoices()[0])
			got, err := harmony.AnalyzeProgression(system.Traditional(), in)
			require.ErrorIs(t, err, harmony.ErrInvalidProgression)
			assert.Nil(t, got)
			if tc.category != nil {
				assert.ErrorIs(t, err, tc.category)
			}
			assert.PanicsWithError(t, err.Error(), func() { harmony.MustAnalyzeProgression(system.Traditional(), in) })
		})
	}
	got, err := harmony.AnalyzeProgression(nil, harmony.ProgressionRequest{})
	require.ErrorIs(t, err, harmony.ErrUnsupportedPitch)
	assert.Nil(t, got)
}

func TestAnalyzeProgressionDataOwnership(t *testing.T) {
	t.Parallel()
	cmaj := progressionSupport("C", progressionMajor)
	cmaj.Reading.Present = []harmony.Member{{Degree: 1, Name: spelling.MustParse("C")}}
	structure := &harmony.Structure{Kind: "component", Indices: []int{4}, Roots: []spelling.Spelling{spelling.MustParse("F")},
		Gaps: []harmony.Gap{{Steps: 3, Semitones: 5}}, Readings: []harmony.Reading{*cmaj.Reading}}
	in := harmony.ProgressionRequest{Sections: []harmony.HarmonicSection{progressionSection(0, 8, cmaj,
		harmony.HarmonicSupport{Structure: structure, Names: []spelling.Spelling{spelling.MustParse("F")}})}}
	var ids []score.PartID
	in.Score, ids = progressionScore(progressionFourFour(), progressionQuarters("C4", "E4"))
	voice := in.Score.MustPart(ids[0]).MustVoices()[0]
	in.Sections[0].Choices[0].Sources = []harmony.NoteSource{{Part: ids[0], Occurrence: track.Occurrence{Place: track.Place{Voice: voice, Bar: 1}}}}
	first := progressionAnalyze(t, in)
	second := progressionAnalyze(t, in)
	in.Sections[0].End = progressionTick(7)
	cmaj.Reading.Present[0].Degree = 3
	in.Sections[0].Choices[0].Sources[0].Occurrence.NoteIndex = 7
	structure.Indices[0] = 9
	structure.Gaps[0].Steps = 6
	assert.True(t, first.Sections[0].End.Equal(progressionTick(8)))
	assert.Equal(t, 1, first.Sections[0].Choices[0].Reading.Present[0].Degree)
	assert.Zero(t, first.Sections[0].Choices[0].Sources[0].Occurrence.NoteIndex)
	assert.Equal(t, 4, first.Sections[0].Choices[1].Structure.Indices[0])
	assert.Equal(t, 3, first.Sections[0].Choices[1].Structure.Gaps[0].Steps)
	assert.Equal(t, 1, first.Sections[0].Choices[1].Structure.Readings[0].Present[0].Degree)
	first.Sections[0].Choices[1].Structure.Roots[0] = spelling.MustParse("G")
	first.Sections[0].Choices[1].Names[0] = spelling.MustParse("B")
	first.Sounds[0].Sources[0].Source.Occurrence.NoteIndex = 5
	require.NotEmpty(t, first.Findings)
	for i, f := range first.Findings {
		if len(f.Rules) != 0 && len(f.Path) != 0 {
			originalRule := second.Findings[i].Rules[0]
			originalPath := second.Findings[i].Path[0]
			first.Findings[i].Rules[0] = "changed"
			first.Findings[i].Path[0].Choice = 9
			assert.Equal(t, originalRule, second.Findings[i].Rules[0])
			assert.Equal(t, originalPath, second.Findings[i].Path[0])
			break
		}
	}
	assert.True(t, spelling.MustParse("F").Equal(second.Sections[0].Choices[1].Structure.Roots[0]))
	assert.True(t, spelling.MustParse("F").Equal(second.Sections[0].Choices[1].Names[0]))
	assert.True(t, spelling.MustParse("F").Equal(structure.Roots[0]))
	assert.Zero(t, second.Sounds[0].Sources[0].Source.Occurrence.NoteIndex)
}

func TestAnalyzeProgressionScopeSelection(t *testing.T) {
	t.Parallel()
	s, ids := progressionScore(progressionFourFour(), progressionQuarters("C4", "D4", "E4"), progressionQuarters("G3", "A3", "B3"))
	in := harmony.ProgressionRequest{
		Score:     s,
		Selection: []score.Selection{{Part: ids[1]}, {Part: ids[0]}},
		Sections:  []harmony.HarmonicSection{progressionSection(0, 12, progressionSupport("C", progressionMajor))},
	}
	got := progressionAnalyze(t, in)
	require.Len(t, got.Sounds, 6)
	assert.Equal(t, ids[0], got.Sounds[0].Sources[0].Source.Part)
	assert.Equal(t, ids[1], got.Sounds[1].Sources[0].Source.Part)
	progressionGesture(t, got, "passing", "confirmed", progressionPath(0), 4, 8)

	voice := s.MustPart(ids[0]).MustVoices()[0]
	in.Selection = []score.Selection{{Part: ids[0], Voices: []track.VoiceID{voice}}}
	in.Sections[0].Start = progressionTick(4)
	in.Sections[0].End = progressionTick(8)
	got = progressionAnalyze(t, in)
	require.Len(t, got.Sounds, 1)
	assert.Equal(t, ids[0], got.Sounds[0].Sources[0].Source.Part)
	progressionMember(t, got, progressionPath(0), 4, 8, 0, "nonmember", "confirmed", "")
	assert.False(t, progressionHas(got, "OMT", "gesture", "passing", nil))
}

func TestAnalyzeProgressionKeepsSourceOutsideExcerpt(t *testing.T) {
	t.Parallel()
	line := progressionLine{{{pitch: "C4", base: duration.Quarter, tie: true}, {pitch: "C4", base: duration.Quarter, tie: true},
		{pitch: "C4", base: duration.Quarter}, {pitch: "E4", base: duration.Quarter}}}
	s, ids := progressionScore(progressionFourFour(), line)
	voice := s.MustPart(ids[0]).MustVoices()[0]
	support := progressionSupport("C", progressionMajor)
	support.Sources = []harmony.NoteSource{{Part: ids[0], Occurrence: track.Occurrence{Place: track.Place{Voice: voice, Bar: 1, Index: 0}}}}
	in := harmony.ProgressionRequest{Score: s, Sections: []harmony.HarmonicSection{progressionSection(5, 7, support)}}
	got := progressionAnalyze(t, in)
	require.Len(t, got.Sounds, 1)
	assert.True(t, got.Sounds[0].Start.Equal(progressionTick(0)))
	assert.True(t, got.Sounds[0].End.Equal(progressionTick(12)))
	require.Len(t, got.Sounds[0].Sources, 3)
	for i, src := range got.Sounds[0].Sources {
		assert.Equal(t, i, src.Source.Occurrence.Place.Index)
		assert.True(t, src.Start.Equal(progressionTick(4*i)))
	}
	progressionMember(t, got, progressionPath(0), 5, 7, 0, "member", "confirmed", "")
}
