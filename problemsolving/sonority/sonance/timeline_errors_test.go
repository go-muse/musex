package sonance_test

import (
	"errors"
	"math"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tlFailure(t *testing.T, s *score.Score, opts sonance.TimelineOptions, cause error, selection ...score.Selection) *sonance.TimelineError {
	t.Helper()
	got, err := sonance.AnalyzeTimeline(s, opts, selection...)
	require.ErrorIs(t, err, cause)
	assert.False(t, got.IsValid())
	assert.Nil(t, got.Segments())
	assert.Nil(t, got.Changes())
	assert.False(t, got.End().IsSet())
	assert.Equal(t, sonance.TimelineOptions{}, got.Options())
	assert.Nil(t, got.Terminal().Sounds)
	assert.Empty(t, got.Terminal().Score.Contributions())
	var detail *sonance.TimelineError
	require.ErrorAs(t, err, &detail)
	require.NotNil(t, detail)
	assert.ErrorIs(t, detail.Unwrap(), cause)
	assert.NotEmpty(t, detail.Error())
	return detail
}

func TestTimelineRequestValidation(t *testing.T) {
	t.Parallel()
	filled, _, _ := tlK1(t)
	empty, _ := tlPiece(t)
	p, vs := tlPart(t, 1, nil)
	silent, ids := tlPiece(t, p)
	foreignPart, _ := tlPart(t, 1, nil)
	_, foreignIDs := tlPiece(t, foreignPart)
	foreignVoices, err := foreignPart.Voices()
	require.NoError(t, err)
	removed, err := silent.Remove(ids[0])
	require.NoError(t, err)
	_, futureVoice, err := p.AddVoice()
	require.NoError(t, err)
	opts := tlOpts()
	set := tlSetOpts()
	unsupportedChromatic := system.MustNew(system.Definition{Name: "two-step chromatic", Classes: 12, Boundary: letter.C, Offsets: [letter.Count]int{0, 2, 4, 5, 7, 9, 11}, Chromatic: 2, Alterations: system.MustIntegerRange(-1, 1)})
	cases := []struct {
		name  string
		opts  sonance.TimelineOptions
		cause error
	}{
		{"zero mode", sonance.TimelineOptions{}, sonance.ErrInvalidArgument},
		{"unknown mode", sonance.TimelineOptions{Mode: 255}, sonance.ErrInvalidArgument},
		{"pairs without profile", sonance.TimelineOptions{Mode: sonance.TimelineNotePairs, System: system.Traditional()}, sonance.ErrUnset},
		{"classes without profile", sonance.TimelineOptions{Mode: sonance.TimelinePitchClasses, System: system.Traditional()}, sonance.ErrUnset},
		{"pairs with wrong profile", sonance.TimelineOptions{Mode: sonance.TimelineNotePairs, SetProfile: set.SetProfile}, sonance.ErrInvalidArgument},
		{"classes with wrong profile", sonance.TimelineOptions{Mode: sonance.TimelinePitchClasses, PairProfile: opts.PairProfile}, sonance.ErrInvalidArgument},
		{"both profiles pairs", sonance.TimelineOptions{Mode: sonance.TimelineNotePairs, PairProfile: opts.PairProfile, SetProfile: set.SetProfile}, sonance.ErrInvalidArgument},
		{"both profiles classes", sonance.TimelineOptions{Mode: sonance.TimelinePitchClasses, PairProfile: opts.PairProfile, SetProfile: set.SetProfile}, sonance.ErrInvalidArgument},
		{"nil system", sonance.TimelineOptions{Mode: sonance.TimelineNotePairs, PairProfile: opts.PairProfile}, sonance.ErrUnset},
		{"unset system", sonance.TimelineOptions{Mode: sonance.TimelineNotePairs, PairProfile: opts.PairProfile, System: &system.System{}}, sonance.ErrUnset},
		{"nil class system", sonance.TimelineOptions{Mode: sonance.TimelinePitchClasses, SetProfile: set.SetProfile}, sonance.ErrUnset},
		{"19 classes", sonance.TimelineOptions{Mode: sonance.TimelineNotePairs, PairProfile: opts.PairProfile, System: system.Positions19()}, sonance.ErrUnsupportedSystem},
		{"19 classes set", sonance.TimelineOptions{Mode: sonance.TimelinePitchClasses, SetProfile: set.SetProfile, System: system.Positions19()}, sonance.ErrUnsupportedSystem},
		{"chromatic unit", sonance.TimelineOptions{Mode: sonance.TimelineNotePairs, PairProfile: opts.PairProfile, System: unsupportedChromatic}, sonance.ErrUnsupportedSystem},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, s := range []*score.Score{filled, empty, silent} {
				d := tlFailure(t, s, tc.opts, tc.cause)
				assert.False(t, d.Position.IsSet())
				assert.Nil(t, d.Sounds)
			}
		})
	}
	for _, s := range []*score.Score{nil, {}} {
		d := tlFailure(t, s, sonance.TimelineOptions{}, sonance.ErrUnset)
		assert.ErrorIs(t, d, score.ErrUnset)
		assert.NotErrorIs(t, d, sonance.ErrInvalidArgument)
		assert.False(t, d.Position.IsSet())
		assert.Nil(t, d.Sounds)
	}
	selections := []struct {
		name       string
		s          *score.Score
		selection  []score.Selection
		dependency error
	}{
		{"zero part", silent, []score.Selection{{}}, score.ErrPart},
		{"foreign part", silent, []score.Selection{{Part: foreignIDs[0]}}, score.ErrPart},
		{"missing part", removed, []score.Selection{{Part: ids[0]}}, score.ErrPart},
		{"foreign part on empty", empty, []score.Selection{{Part: ids[0]}}, score.ErrPart},
		{"zero voice", silent, []score.Selection{{Part: ids[0], Voices: []track.VoiceID{{}}}}, score.ErrVoice},
		{"foreign voice", silent, []score.Selection{{Part: ids[0], Voices: foreignVoices}}, score.ErrVoice},
		{"missing voice", silent, []score.Selection{{Part: ids[0], Voices: []track.VoiceID{futureVoice}}}, score.ErrVoice},
		{"duplicate part", silent, []score.Selection{{Part: ids[0]}, {Part: ids[0], Voices: vs}}, score.ErrInvalidArgument},
		{"duplicate voice", silent, []score.Selection{{Part: ids[0], Voices: []track.VoiceID{vs[0], vs[0]}}}, nil},
	}
	for _, tc := range selections {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := tlFailure(t, tc.s, opts, sonance.ErrInvalidArgument, tc.selection...)
			if tc.dependency != nil {
				assert.ErrorIs(t, d, tc.dependency)
			} else {
				_, original := tc.s.Sounds(tc.selection...)
				require.Error(t, original)
				require.True(t, errors.Is(original, score.ErrInvalidArgument) || errors.Is(original, track.ErrInvalidArgument))
				assert.Equal(t, errors.Is(original, score.ErrInvalidArgument), errors.Is(d, score.ErrInvalidArgument))
				assert.Equal(t, errors.Is(original, track.ErrInvalidArgument), errors.Is(d, track.ErrInvalidArgument))
			}
			assert.False(t, d.Position.IsSet())
			assert.Nil(t, d.Sounds)
		})
	}
	// Every request is checked before a malformed selection.
	d := tlFailure(t, silent, sonance.TimelineOptions{}, sonance.ErrInvalidArgument, score.Selection{})
	assert.NotErrorIs(t, d, score.ErrPart)
}

func TestTimelineSelectionOrderAndDefaults(t *testing.T) {
	t.Parallel()
	a, av := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4))}, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4))})
	b, bv := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.G(), 4))})
	s, ids := tlPiece(t, a, b)
	all := tlAnalyze(t, s, tlOpts())
	assert.Len(t, all.Segments()[0].State.Sounds, 3)
	assert.Equal(t, 20.0, all.Segments()[0].State.Score.Value())
	for _, selection := range [][]score.Selection{nil, {}, {{Part: ids[0]}, {Part: ids[1]}}, {{Part: ids[1], Voices: bv}, {Part: ids[0], Voices: []track.VoiceID{av[1], av[0]}}}} {
		got := tlAnalyze(t, s, tlOpts(), selection...)
		assert.Equal(t, all.Segments(), got.Segments())
		assert.Equal(t, all.Changes(), got.Changes())
	}
	got := tlAnalyze(t, s, tlOpts(), score.Selection{Part: ids[0], Voices: []track.VoiceID{av[1]}}, score.Selection{Part: ids[1]})
	rows := got.Segments()
	require.Len(t, rows, 1)
	assert.Len(t, rows[0].State.Sounds, 2)
	assert.Equal(t, 10.0, rows[0].State.Score.Value())
	assert.Equal(t, av[1], rows[0].State.Sounds[0].Sound.Parts[0].Place.Voice)
}

func TestTimelineNoteErrorsAndClassOctaves(t *testing.T) {
	t.Parallel()
	noOctave := note.MustFromSpelling(spelling.C(), cents.Zero(), nil)
	for _, ns := range [][]note.Note{{noOctave}, {noOctave, note.MustFromSpelling(spelling.G(), cents.Zero(), nil)}} {
		t.Run(map[int]string{1: "single", 2: "pair"}[len(ns)], func(t *testing.T) {
			t.Parallel()
			p, vs := tlPart(t, 1, []*event.Event{tlEvent(1, 4), tlEvent(1, 2, ns...)})
			s, ids := tlPiece(t, p)
			d := tlFailure(t, s, tlOpts(), sonance.ErrNoOctave)
			assert.True(t, d.Position.Equal(tlPos(1, 4)))
			require.Len(t, d.Sounds, 1)
			assert.Equal(t, ids[0], d.Sounds[0].Part)
			assert.Equal(t, track.Place{Voice: vs[0], Bar: 1, Index: 1}, d.Sounds[0].Sound.Parts[0].Place)
			got := tlAnalyze(t, s, tlSetOpts())
			value := 0.0
			if len(ns) == 2 {
				value = 1.240
			}
			tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 4), tlPos(3, 4), tlPos(1, 1)}, []float64{0, value, 0}, []int{0, len(ns), 0})
			d.Sounds[0].Sound.Parts[0].NoteIndex = 100
			fresh := tlFailure(t, s, tlOpts(), sonance.ErrNoOctave)
			assert.Zero(t, fresh.Sounds[0].Sound.Parts[0].NoteIndex)
		})
	}
	for _, mode := range []sonance.TimelineMode{sonance.TimelineNotePairs, sonance.TimelinePitchClasses} {
		opts := tlOpts()
		opts.System = restricted()
		if mode == sonance.TimelinePitchClasses {
			opts = tlSetOpts()
			opts.System = restricted()
		}
		p, vs := tlPart(t, 1, []*event.Event{tlEvent(1, 2, n(spelling.CDoubleSharp(), 4))})
		s, ids := tlPiece(t, p)
		d := tlFailure(t, s, opts, sonance.ErrInadmissible)
		assert.ErrorIs(t, d, system.ErrInadmissible)
		assert.True(t, d.Position.Equal(tlPos(0, 1)))
		require.Len(t, d.Sounds, 1)
		assert.Equal(t, ids[0], d.Sounds[0].Part)
		assert.Equal(t, vs[0], d.Sounds[0].Sound.Parts[0].Place.Voice)
	}
	// Canonical first note error precedes scores; zero weights do not bypass it.
	p, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 2, noOctave), tlEvent(1, 2, n(spelling.CDoubleSharp(), 4))})
	s, _ := tlPiece(t, p)
	opts := tlOpts()
	opts.System = restricted()
	opts.PairProfile = sonance.MustNewPairProfile(make([]float64, 12))
	firstNote := tlFailure(t, s, opts, sonance.ErrNoOctave)
	assert.True(t, firstNote.Position.Equal(tlPos(0, 1)))
	// Register is irrelevant to pitch-class mode, including unrepresentable absolute positions.
	p, _ = tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), math.MaxInt), n(spelling.G(), math.MinInt))})
	s, _ = tlPiece(t, p)
	got := tlAnalyze(t, s, tlSetOpts())
	tlContributions(t, got.Segments()[0].State, sonance.HuronProfile().Weights(), map[int]int{5: 1})
	p, _ = tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), math.MaxInt))})
	s, _ = tlPiece(t, p)
	got = tlAnalyze(t, s, tlOpts())
	assert.Zero(t, got.Segments()[0].State.Score.Value())
}

func TestTimelineTieGapAndUnselectedDefects(t *testing.T) {
	t.Parallel()
	short := tlEvent(1, 2, n(spelling.C(), 4), n(spelling.G(), 4)).MustWithMarks(event.Marks{Ties: []int{0}}).MustWithNoteLengths(duration.MustNew(1, 4), duration.MustNew(1, 2))
	p, vs := tlPart(t, 1, []*event.Event{short, tlEvent(1, 2, n(spelling.C(), 4))}, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4), n(spelling.G(), 4))})
	s, ids := tlPiece(t, p)
	d := tlFailure(t, s, tlOpts(), track.ErrTieGap)
	assert.False(t, d.Position.IsSet())
	assert.Nil(t, d.Sounds)
	assert.NotErrorIs(t, d, sonance.ErrInvalidArgument)
	var problems *score.Problems
	require.ErrorAs(t, d, &problems)
	require.NotEmpty(t, problems.Issues)
	issue := problems.Issues[0]
	assert.Equal(t, ids[0], issue.Part)
	assert.Equal(t, track.Place{Voice: vs[0], Bar: 1, Index: 0}, issue.Place)
	require.NotNil(t, issue.Detail)
	assert.Zero(t, issue.Detail.NoteIndex)
	got := tlAnalyze(t, s, tlOpts(), score.Selection{Part: ids[0], Voices: []track.VoiceID{vs[1]}})
	tlRows(t, got, []duration.Position{tlPos(0, 1), tlPos(1, 1)}, []float64{10}, []int{2})
	// An unselected invalid spelling is not inspected either.
	p, vs = tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.CDoubleSharp(), 4))}, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4), n(spelling.G(), 4))})
	s, ids = tlPiece(t, p)
	opts := tlOpts()
	opts.System = restricted()
	got = tlAnalyze(t, s, opts, score.Selection{Part: ids[0], Voices: []track.VoiceID{vs[1]}})
	assert.Equal(t, 10.0, got.Segments()[0].State.Score.Value())
}

func TestTimelineRangeErrors(t *testing.T) {
	t.Parallel()
	low := n(spelling.C(), edgeOctave)
	gSharp := n(spelling.GSharp(), 4)
	g := n(spelling.G(), 4)
	for _, tc := range []struct {
		name string
		ns   []note.Note
		bad  bool
	}{
		{"MinInt distance", []note.Note{gSharp, low}, true}, {"reversed MinInt distance", []note.Note{low, gSharp}, true}, {"MaxInt distance", []note.Note{low, g}, false}, {"MinInt plus one distance", []note.Note{g, low}, false}, {"octave overflow", []note.Note{n(spelling.C(), math.MaxInt), n(spelling.C(), math.MinInt)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 4), tlEvent(1, 2, tc.ns...)})
			s, _ := tlPiece(t, p)
			opts := tlOpts()
			opts.PairProfile = sonance.HuronPairProfile()
			if !tc.bad {
				got := tlAnalyze(t, s, opts)
				assert.InDelta(t, 1.240, got.Segments()[1].State.Score.Value(), 1e-9)
				return
			}
			d := tlFailure(t, s, opts, sonance.ErrOutOfRange)
			assert.ErrorIs(t, d, system.ErrOutOfRange)
			assert.True(t, d.Position.Equal(tlPos(1, 4)))
			require.Len(t, d.Sounds, 2)
			for i, sound := range d.Sounds {
				assert.True(t, sound.Sound.Note.Equal(tc.ns[i]))
				assert.Equal(t, i, sound.Sound.Parts[0].NoteIndex)
			}
		})
	}
	// Non-overlapping extreme notes never form a pair.
	p, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 2, n(spelling.C(), math.MaxInt)), tlEvent(1, 2, n(spelling.C(), math.MinInt))})
	s, _ := tlPiece(t, p)
	got := tlAnalyze(t, s, tlOpts())
	assert.Nil(t, got.Changes())
	// K14: score overflow differs from a transition overflow in both address and cause.
	for _, delta := range []bool{false, true} {
		t.Run(map[bool]string{false: "K14 score", true: "K14 delta"}[delta], func(t *testing.T) {
			t.Parallel()
			opts := tlOpts()
			w := make([]float64, 12)
			w[7] = math.MaxFloat64
			p, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4), n(spelling.G(), 4), n(spelling.G(), 4))})
			s, _ := tlPiece(t, p)
			at := tlPos(0, 1)
			if delta {
				s, _, _ = tlK1(t)
				w[7], w[5] = .75*math.MaxFloat64, -.75*math.MaxFloat64
				at = tlPos(1, 2)
			}
			opts.PairProfile = sonance.MustNewPairProfile(w)
			d := tlFailure(t, s, opts, sonance.ErrOutOfRange)
			assert.NotErrorIs(t, d, system.ErrOutOfRange)
			assert.True(t, d.Position.Equal(at))
			assert.Nil(t, d.Sounds)
		})
	}
	// The first failing pair is (0,1), regardless of later failing pairs.
	p, _ = tlPart(t, 1, []*event.Event{tlEvent(1, 1, gSharp, low, n(spelling.C(), math.MaxInt))})
	s, _ = tlPiece(t, p)
	d := tlFailure(t, s, tlOpts(), sonance.ErrOutOfRange)
	require.Len(t, d.Sounds, 2)
	assert.True(t, d.Sounds[0].Sound.Note.Equal(gSharp))
	assert.True(t, d.Sounds[1].Sound.Note.Equal(low))
	// All notes are validated before any segment can produce a range error.
	p, _ = tlPart(t, 1, []*event.Event{tlEvent(1, 2, gSharp, low), tlEvent(1, 2, note.MustFromSpelling(spelling.C(), cents.Zero(), nil))})
	s, _ = tlPiece(t, p)
	d = tlFailure(t, s, tlOpts(), sonance.ErrNoOctave)
	assert.True(t, d.Position.Equal(tlPos(1, 2)))
}

func TestTimelineZeroAndMust(t *testing.T) {
	t.Parallel()
	var zero sonance.Timeline
	assert.False(t, zero.IsValid())
	assert.False(t, zero.End().IsSet())
	assert.Nil(t, zero.Segments())
	assert.Nil(t, zero.Changes())
	assert.Equal(t, sonance.TimelineState{}, zero.Terminal())
	assert.Equal(t, sonance.TimelineOptions{}, zero.Options())
	var nilErr *sonance.TimelineError
	assert.Empty(t, nilErr.Error())
	assert.NoError(t, nilErr.Unwrap())
	emptyErr := &sonance.TimelineError{}
	assert.Empty(t, emptyErr.Error())
	assert.NoError(t, emptyErr.Unwrap())
	sentinel := errors.New("test cause")
	wrapped := &sonance.TimelineError{Err: sentinel}
	assert.ErrorIs(t, wrapped, sentinel)
	assert.Same(t, sentinel, wrapped.Unwrap())
	assert.NotEmpty(t, wrapped.Error())
	s, _, _ := tlK1(t)
	want := tlAnalyze(t, s, tlOpts())
	got := sonance.MustAnalyzeTimeline(s, tlOpts())
	assert.Equal(t, want.Segments(), got.Segments())
	assert.Equal(t, want.Changes(), got.Changes())
	panicErr, ok := panicValue(func() { sonance.MustAnalyzeTimeline(nil, tlOpts()) }).(error)
	require.True(t, ok)
	assert.ErrorIs(t, panicErr, sonance.ErrUnset)
	assert.ErrorIs(t, panicErr, score.ErrUnset)
	var detail *sonance.TimelineError
	assert.ErrorAs(t, panicErr, &detail)
	assert.Equal(t, sonance.TimelineMode(1), sonance.TimelineNotePairs)
	assert.Equal(t, sonance.TimelineMode(2), sonance.TimelinePitchClasses)
	opts := tlOpts()
	copyOpts := opts
	assert.Equal(t, opts, copyOpts)
	copyOpts.Mode = sonance.TimelinePitchClasses
	assert.NotEqual(t, opts, copyOpts)
}

func TestTimelineClassRangeErrors(t *testing.T) {
	t.Parallel()
	for _, delta := range []bool{false, true} {
		t.Run(map[bool]string{false: "IC contribution overflow", true: "IC transition overflow"}[delta], func(t *testing.T) {
			t.Parallel()
			opts := tlSetOpts()
			weights := make([]float64, 7)
			weights[5] = math.MaxFloat64
			p, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4), n(spelling.F(), 4), n(spelling.G(), 4))})
			s, _ := tlPiece(t, p)
			at := tlPos(0, 1)
			if delta {
				a, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4))})
				b, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 2, n(spelling.G(), 4)), tlEvent(1, 2, n(spelling.CSharp(), 4))})
				s, _ = tlPiece(t, a, b)
				weights[5], weights[1] = .75*math.MaxFloat64, -.75*math.MaxFloat64
				at = tlPos(1, 2)
			}
			opts.SetProfile = sonance.MustNewProfile(weights)
			detail := tlFailure(t, s, opts, sonance.ErrOutOfRange)
			assert.True(t, detail.Position.Equal(at))
			assert.Nil(t, detail.Sounds)
			assert.NotErrorIs(t, detail, system.ErrOutOfRange)
		})
	}
}

func TestTimelineSumOfFiniteContributionsOverflow(t *testing.T) {
	t.Parallel()
	for _, mode := range []sonance.TimelineMode{sonance.TimelineNotePairs, sonance.TimelinePitchClasses} {
		t.Run(map[sonance.TimelineMode]string{sonance.TimelineNotePairs: "pairs", sonance.TimelinePitchClasses: "classes"}[mode], func(t *testing.T) {
			t.Parallel()
			// C-E-G has one interval each of 3, 4 and 7 (IC5 in set mode).
			// Each nonzero contribution fits float64; only their sum overflows.
			weight := .75 * math.MaxFloat64
			require.False(t, math.IsInf(weight, 0) || math.IsNaN(weight))
			require.True(t, math.IsInf(weight+weight, 1))
			p, _ := tlPart(t, 1, []*event.Event{tlEvent(1, 1, n(spelling.C(), 4), n(spelling.E(), 4), n(spelling.G(), 4))})
			piece, _ := tlPiece(t, p)
			opts := tlOpts()
			size := 12
			if mode == sonance.TimelinePitchClasses {
				opts = tlSetOpts()
				size = 7
			}
			weights := make([]float64, size)
			weights[3], weights[4] = weight, weight
			if mode == sonance.TimelineNotePairs {
				opts.PairProfile = sonance.MustNewPairProfile(weights)
			} else {
				opts.SetProfile = sonance.MustNewProfile(weights)
			}
			detail := tlFailure(t, piece, opts, sonance.ErrOutOfRange)
			assert.NotErrorIs(t, detail, system.ErrOutOfRange)
			assert.True(t, detail.Position.Equal(tlPos(0, 1)), "the first Value must fail before any transition exists")
			assert.Nil(t, detail.Sounds)
		})
	}
}
