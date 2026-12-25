package scalechoice_test

import (
	"errors"
	"testing"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/search"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/template"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSectionsEmptyInputsZeroValuesAndMust(t *testing.T) {
	t.Parallel()
	var zero scalechoice.SectionReport
	assert.False(t, zero.IsValid())
	assert.Empty(t, zero.Rows())
	assert.Empty(t, zero.Scope().Entries())
	assert.Equal(t, scalechoice.Options{}, zero.Options())
	var row scalechoice.SectionResult
	assert.False(t, row.Analysis.IsValid())
	assert.Empty(t, row.Sounds)
	assert.Equal(t, scalechoice.Section{}, row.Section)
	empty, _ := sectionScore()
	for _, sections := range [][]scalechoice.Section{nil, {}} {
		r, err := scalechoice.AnalyzeSections(empty, sections, template.Catalog{}, opts())
		require.NoError(t, err)
		assert.True(t, r.IsValid())
		assert.Empty(t, r.Rows())
		must := scalechoice.MustAnalyzeSections(empty, sections, template.Catalog{}, opts())
		assert.True(t, must.IsValid())
		assert.Empty(t, must.Rows())
	}
	r, err := scalechoice.AnalyzeSections(empty, []scalechoice.Section{sectionRange(0, 1, 1, 4)}, template.Catalog{}, opts())
	sectionError(t, r, err, 0, scalechoice.ErrInvalidArgument, score.ErrPosition)
	s, _, _ := sectionSequence(notes("C"))
	sec := []scalechoice.Section{sectionRange(0, 1, 1, 4)}
	r, err = scalechoice.AnalyzeSections(s, sec, template.Catalog{}, opts())
	require.NoError(t, err)
	require.Len(t, r.Rows(), 1)
	assert.True(t, r.Rows()[0].Analysis.IsValid())
	assert.Empty(t, r.Rows()[0].Analysis.Groups())
	must := scalechoice.MustAnalyzeSections(s, sec, template.Catalog{}, opts())
	sectionAnalysisEqual(t, r.Rows()[0].Analysis, must.Rows()[0].Analysis)
	// Must preserves the typed diagnostic and its class, not a formatted string.
	func() {
		defer func() {
			v := recover()
			e, ok := v.(error)
			require.True(t, ok)
			var detail *scalechoice.SectionError
			require.ErrorAs(t, e, &detail)
			assert.Equal(t, 0, detail.Index)
			assert.ErrorIs(t, e, scalechoice.ErrInvalidArgument)
		}()
		scalechoice.MustAnalyzeSections(s, []scalechoice.Section{{}}, template.Catalog{}, opts())
	}()
	sectionKeys := map[scalechoice.Section]bool{sectionRange(0, 2, 1, 4): true}
	assert.True(t, sectionKeys[sectionRange(0, 1, 2, 8)], "exact normalized positions are comparable")
	copyReport := r
	assert.True(t, copyReport == r, "assignment preserves snapshot identity")
}

func TestSectionsRequestValidationEvenWithoutSections(t *testing.T) {
	t.Parallel()
	s, part, v := sectionSequence(notes("C"))
	foreign, foreignIDs := sectionScore(sectionTrack(4, 4, 1))
	foreignVoice := foreign.MustPart(foreignIDs[0]).MustVoices()[0]
	open := template.MustNewCatalog(template.MustNewEntry("open", []string{"open"}, template.MustOpenFromIntervals([]interval.Interval{interval.MajorSecond()})))
	nonOctave := customCatalog("two-octaves", []interval.Interval{interval.PerfectUnison()}, interval.PerfectFifteenth())
	magnitude := alteration.MaxMagnitude
	wide := template.MustClosedFromIntervals([]interval.Interval{
		interval.MustFromDeviation(2, alteration.MustFromInt(magnitude-1)), interval.MustFromDeviation(2, alteration.MustFromInt(magnitude)), interval.MustFromDeviation(2, alteration.MustFromInt(-magnitude)), interval.MustFromDeviation(5, alteration.MustFromInt(-magnitude)),
	})
	unrepresentable := template.MustNewCatalog(template.MustNewEntry("wide", []string{"wide"}, wide))
	invalidSystem := opts()
	invalidSystem.System = new(system.System)
	invalidPosition := positionOptions()
	invalidPosition.System = new(system.System)
	invalidCenter := positionOptions()
	invalidCenter.Center = halfFlatE()
	invalidCondition := opts()
	invalidCondition.Condition = search.Condition(99)
	unsetCondition := opts()
	unsetCondition.Condition = 0
	invalidComparison := opts()
	invalidComparison.Comparison = 99
	unsetComparison := opts()
	unsetComparison.Comparison = 0
	cases := []struct {
		name      string
		s         *score.Score
		scope     template.Catalog
		o         scalechoice.Options
		selection []score.Selection
		causes    []error
	}{
		{"nil source", nil, template.Catalog{}, opts(), nil, []error{scalechoice.ErrUnset, score.ErrUnset}},
		{"unset source", new(score.Score), template.Catalog{}, opts(), nil, []error{scalechoice.ErrUnset, score.ErrUnset}},
		{"unset condition", s, template.Catalog{}, unsetCondition, nil, []error{scalechoice.ErrInvalidArgument}},
		{"condition", s, template.Catalog{}, invalidCondition, nil, []error{scalechoice.ErrInvalidArgument}},
		{"unset comparison", s, template.Catalog{}, unsetComparison, nil, []error{scalechoice.ErrInvalidArgument}},
		{"comparison", s, template.Catalog{}, invalidComparison, nil, []error{scalechoice.ErrInvalidArgument}},
		{"system written", s, template.Catalog{}, invalidSystem, nil, []error{scalechoice.ErrUnset, system.ErrInvalid}},
		{"system position", s, template.Catalog{}, invalidPosition, nil, []error{scalechoice.ErrUnset, system.ErrInvalid}},
		{"center", s, template.Catalog{}, invalidCenter, nil, []error{scalechoice.ErrUninterpretableName, system.ErrInadmissible}},
		{"open catalog", s, open, opts(), nil, []error{scalechoice.ErrInvalidArgument}},
		{"non octave", s, nonOctave, opts(), nil, []error{scalechoice.ErrInvalidArgument}},
		{"unrepresentable mode", s, unrepresentable, opts(), nil, []error{scalechoice.ErrInvalidArgument}},
		{"zero part", s, template.Catalog{}, opts(), []score.Selection{{}}, []error{scalechoice.ErrInvalidArgument, score.ErrPart}},
		{"foreign part", s, template.Catalog{}, opts(), []score.Selection{{Part: foreignIDs[0]}}, []error{scalechoice.ErrInvalidArgument, score.ErrPart}},
		{"zero voice", s, template.Catalog{}, opts(), []score.Selection{{Part: part, Voices: []track.VoiceID{{}}}}, []error{scalechoice.ErrInvalidArgument, score.ErrVoice, track.ErrVoice}},
		{"foreign voice", s, template.Catalog{}, opts(), []score.Selection{{Part: part, Voices: []track.VoiceID{foreignVoice}}}, []error{scalechoice.ErrInvalidArgument, score.ErrVoice, track.ErrVoice}},
		{"duplicate part", s, template.Catalog{}, opts(), []score.Selection{{Part: part}, {Part: part, Voices: []track.VoiceID{v}}}, []error{scalechoice.ErrInvalidArgument, score.ErrInvalidArgument}},
		{"duplicate voice", s, template.Catalog{}, opts(), []score.Selection{{Part: part, Voices: []track.VoiceID{v, v}}}, []error{scalechoice.ErrInvalidArgument, score.ErrInvalidArgument}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, sections := range [][]scalechoice.Section{nil, {sectionRange(1, 2, 3, 4)}} {
				r, err := scalechoice.AnalyzeSections(tc.s, sections, tc.scope, tc.o, tc.selection...)
				sectionError(t, r, err, -1, tc.causes...)
			}
		})
	}
	// An uninterpretable center is harmless in spelling mode; without an
	// inferred system, an empty positional request defers its interpretation.
	for _, o := range []scalechoice.Options{{Condition: search.Containment, Comparison: scalechoice.BySpelling, Center: halfFlatE(), System: system.Traditional()}, {Condition: search.Containment, Comparison: scalechoice.ByPosition, Center: halfFlatE()}} {
		r, err := scalechoice.AnalyzeSections(s, nil, template.Catalog{}, o)
		require.NoError(t, err)
		assert.True(t, r.IsValid())
	}
}

func TestSectionsBoundaryErrorsKeepOriginalIndexAndNoPartialReport(t *testing.T) {
	t.Parallel()
	s, _, _ := sectionSequence(notes("C"))
	for _, tc := range []struct {
		name  string
		sec   scalechoice.Section
		cause error
	}{
		{"unset start", scalechoice.Section{End: sectionPos(1, 4)}, duration.ErrUnset},
		{"unset end", scalechoice.Section{Start: duration.Origin()}, duration.ErrUnset},
		{"both unset", scalechoice.Section{}, duration.ErrUnset},
		{"equal", sectionRange(1, 4, 1, 4), nil},
		{"reversed", sectionRange(1, 2, 1, 4), nil},
		{"beyond end", sectionRange(0, 1, 5, 4), score.ErrPosition},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 4), tc.sec}, template.Catalog{}, opts())
			sectionError(t, r, err, 1, scalechoice.ErrInvalidArgument)
			if tc.cause != nil {
				assert.ErrorIs(t, err, tc.cause)
			}
		})
	}
}

func TestSectionsProjectionErrorIsGlobalEvenOutsideSections(t *testing.T) {
	t.Parallel()
	p := sectionTrack(4, 4, 1)
	v := p.MustVoices()[0]
	first := sectionEvent(pitched("C E", 4, nil), 1, 4, event.Marks{Ties: []int{1}}).MustWithNoteLengths(duration.MustNew(1, 4), duration.MustNew(1, 8))
	p = sectionWrite(p, 1, first, sectionEvent(pitched("E", 4, nil), 1, 4, event.Marks{}))
	good := sectionWrite(sectionTrack(4, 4, 1), 1, sectionEvent(pitched("G", 4, nil), 1, 4, event.Marks{}))
	s, ids := sectionScore(good, p)
	for _, sections := range [][]scalechoice.Section{nil, {sectionRange(3, 4, 1, 1)}, {sectionRange(0, 1, 1, 4)}} {
		r, err := scalechoice.AnalyzeSections(s, sections, template.Catalog{}, opts())
		sectionError(t, r, err, -1, track.ErrTieGap)
		var problems *score.Problems
		require.ErrorAs(t, err, &problems)
		require.NotEmpty(t, problems.Issues)
		issue := problems.Issues[0]
		assert.True(t, ids[1] == issue.Part)
		require.NotNil(t, issue.Detail)
		assert.Equal(t, track.Place{Voice: v, Bar: 1, Index: 0}, issue.Detail.Place)
		assert.Equal(t, 1, issue.Detail.NoteIndex)
	}
	r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 4)}, template.Catalog{}, opts(), score.Selection{Part: ids[0]})
	require.NoError(t, err)
	assert.True(t, r.IsValid())
	require.Len(t, r.Rows()[0].Sounds, 1)
}

func TestSectionErrorNilUnwrapAndMultipleCauses(t *testing.T) {
	t.Parallel()
	for _, e := range []*scalechoice.SectionError{nil, {}, {Index: 3}} {
		assert.Empty(t, e.Error())
		assert.NoError(t, e.Unwrap())
	}
	e := &scalechoice.SectionError{Index: 3, Err: errors.Join(score.ErrPart, track.ErrVoice)}
	assert.NotEmpty(t, e.Error())
	assert.ErrorIs(t, e, score.ErrPart)
	assert.ErrorIs(t, e, track.ErrVoice)
	e.Index = 1
	e.Err = duration.ErrUnset
	assert.ErrorIs(t, e.Unwrap(), duration.ErrUnset)
}
