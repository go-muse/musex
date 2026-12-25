package scalechoice_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pitch"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/template"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sectionSwitchSource struct {
	reads       atomic.Int64
	first, next *settings.Settings
}

func (s *sectionSwitchSource) Settings() *settings.Settings {
	if s.reads.Add(1) == 1 {
		return s.first
	}
	return s.next
}

func TestSectionsCaptureSourceUnionOnceAndSkipUnusedSounds(t *testing.T) {
	t.Parallel()
	first, next := source(system.Traditional()), source(system.Positions19())
	changing := &sectionSwitchSource{first: first.current.Load(), next: next.current.Load()}
	// Constructors may read settings. Reset only after the score is built.
	ns := pitched("C D E", 4, changing)
	unused := source(system.Traditional())
	ns = append(ns, pitched("F", 4, unused)...)
	s, _, _ := sectionSequence(ns)
	changing.reads.Store(0)
	unused.current.Store(nil)
	unused.reset()
	sections := []scalechoice.Section{sectionRange(1, 4, 3, 4), sectionRange(0, 1, 1, 2), sectionRange(1, 4, 3, 4)}
	o := positionOptions()
	o.System = nil
	empty, err := scalechoice.AnalyzeSections(s, nil, template.Catalog{}, o)
	require.NoError(t, err)
	assert.True(t, empty.IsValid())
	assert.Empty(t, empty.Rows())
	assert.Zero(t, changing.reads.Load())
	assert.Zero(t, unused.reads.Load())
	r, err := scalechoice.AnalyzeSections(s, sections, template.Catalog{}, o)
	require.NoError(t, err)
	assert.Equal(t, int64(1), changing.reads.Load())
	assert.Zero(t, unused.reads.Load())
	assert.Nil(t, r.Options().System)
	for _, row := range r.Rows() {
		require.NotNil(t, row.Analysis.Options().System)
		assert.True(t, row.Analysis.Options().System.Equal(system.Traditional()))
		for _, sound := range row.Sounds {
			assert.False(t, sound.Sound.Note.IsBound())
		}
		for _, n := range row.Analysis.Notes() {
			assert.False(t, n.IsBound())
		}
		change := row.Analysis.MustReplaceAll(spelling.C(), spelling.CSharp())
		assert.True(t, change.After.Options().System.Equal(system.Traditional()))
	}
	assert.Equal(t, int64(1), changing.reads.Load())
	assert.Zero(t, unused.reads.Load())
}

func TestSectionsExplicitSystemNeverReadsSourceAndCopiesOptions(t *testing.T) {
	t.Parallel()
	src := source(system.Positions19())
	ns := pitched("C D", 4, src)
	s, _, _ := sectionSequence(ns)
	src.current.Store(nil)
	src.reset()
	o := positionOptions()
	sys := system.MustNew(system.Traditional().Definition())
	o.System = sys
	r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 2), sectionRange(0, 1, 1, 2)}, template.Catalog{}, o)
	require.NoError(t, err)
	assert.Zero(t, src.reads.Load())
	*sys = *system.Positions19()
	require.NotNil(t, r.Options().System)
	assert.True(t, r.Options().System.Equal(system.Traditional()))
	returned := r.Options().System
	*returned = *system.QuarterTones24()
	assert.True(t, r.Options().System.Equal(system.Traditional()))
	rows := r.Rows()
	effective := rows[0].Analysis.Options().System
	*effective = *system.Positions19()
	assert.True(t, rows[1].Analysis.Options().System.Equal(system.Traditional()))
	for _, row := range r.Rows() {
		assert.True(t, row.Analysis.Options().System.Equal(system.Traditional()))
		ch := row.Analysis.MustReplaceAll(spelling.C(), spelling.CSharp())
		assert.Equal(t, 4, ch.After.Notes()[0].MustASPN())
	}
	assert.Zero(t, src.reads.Load())
}

func TestSectionsInferEachRowSeparatelyAndKeepWrittenPlaceContexts(t *testing.T) {
	t.Parallel()
	good, other := source(system.Traditional()), source(system.Positions19())
	ns := append(pitched("C", 4, good), pitched("E", 4, other)...)
	s, _, _ := sectionSequence(ns)
	good.reset()
	other.reset()
	o := positionOptions()
	o.System = nil
	r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(1, 4, 1, 2), sectionRange(0, 1, 1, 4)}, template.Catalog{}, o)
	require.NoError(t, err)
	assert.Nil(t, r.Options().System)
	assert.True(t, r.Rows()[0].Analysis.Options().System.Equal(system.Positions19()))
	assert.True(t, r.Rows()[1].Analysis.Options().System.Equal(system.Traditional()))
	assert.Equal(t, int64(1), good.reads.Load())
	assert.Equal(t, int64(1), other.reads.Load())
	r, err = scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(1, 4, 1, 2), sectionRange(0, 1, 1, 2), sectionRange(0, 1, 1, 2)}, template.Catalog{}, o)
	sectionError(t, r, err, 1, scalechoice.ErrDifferentSystems)
	for _, kind := range []string{"unbound", "failed", "different"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			known, bad := source(system.Traditional()), source(system.Positions19())
			firstNote := pitched("C", 4, bad)[0]
			if kind == "unbound" {
				firstNote = pitched("C", 4, nil)[0]
			}
			input := append([]note.Note{firstNote}, pitched("C E", 4, known)...)
			s, _, _ := sectionSequence(input)
			if kind == "failed" {
				bad.current.Store(nil)
			}
			known.reset()
			bad.reset()
			r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 3, 4), sectionRange(0, 1, 3, 4)}, template.Catalog{}, opts())
			require.NoError(t, err)
			assert.Nil(t, r.Rows()[0].Analysis.Options().System)
			known.current.Store(nil)
			bad.current.Store(nil)
			for _, row := range r.Rows() {
				change := row.Analysis.MustReplaceAll(spelling.C(), spelling.CSharp())
				assert.Equal(t, []int{0, 1}, change.Matched)
				assert.Equal(t, []int{0, 1}, change.Changed)
				assert.True(t, change.After.Notes()[1].HasOctave(), "known place retains its own context")
				if kind != "different" {
					assert.False(t, change.After.Notes()[0].HasOctave(), "unavailable context cannot invent a register")
				}
				assert.Empty(t, change.Neighbors, "a section is a set")
				// A second branch inherits the same per-place snapshots.
				again := change.After.MustReplaceAll(spelling.CSharp(), spelling.C())
				assert.True(t, again.After.Notes()[1].HasOctave())
			}
			assert.Equal(t, int64(1), known.reads.Load())
			if kind == "unbound" {
				assert.Zero(t, bad.reads.Load())
			} else {
				assert.Equal(t, int64(1), bad.reads.Load())
			}
		})
	}
}

func TestSectionsMusicalErrorsBelongToFirstFailingRow(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"unbound", "failed", "inadmissible", "center"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			good, bad := source(system.Traditional()), source(system.Traditional())
			second := pitched("E", 4, bad)[0]
			want, cause := scalechoice.ErrContext, error(note.ErrUnsetSettings)
			switch kind {
			case "unbound":
				second = pitched("E", 4, nil)[0]
				want = scalechoice.ErrNoSystem
				cause = nil
			case "inadmissible":
				second = note.MustFromSpelling(halfFlatE(), cents.Zero(), nil)
				want = scalechoice.ErrUninterpretableName
				cause = system.ErrInadmissible
			case "center":
				second = pitched("E", 4, source(system.QuarterTones24()))[0]
				want = scalechoice.ErrUninterpretableName
				cause = system.ErrInadmissible
			}
			input := append(pitched("C", 4, good), second)
			s, _, _ := sectionSequence(input)
			o := positionOptions()
			o.System = nil
			if kind == "failed" {
				bad.current.Store(nil)
			}
			if kind == "inadmissible" {
				o.System = system.Traditional()
			}
			sections := []scalechoice.Section{sectionRange(0, 1, 1, 4), sectionRange(1, 4, 1, 2), sectionRange(1, 4, 1, 2)}
			index := 1
			if kind == "center" {
				// The first row uses a quarter-tone system, the second the traditional
				// system; the same center is interpretable only in the first.
				o.Center = halfFlatE()
				sections = []scalechoice.Section{sectionRange(1, 4, 1, 2), sectionRange(0, 1, 1, 4)}
			}
			good.reset()
			bad.reset()
			r, err := scalechoice.AnalyzeSections(s, sections, template.Catalog{}, o)
			sectionError(t, r, err, index, want)
			if cause != nil {
				assert.ErrorIs(t, err, cause)
			}
			if kind == "failed" {
				assert.Equal(t, int64(1), bad.reads.Load())
			}
		})
	}
}

func TestSectionsRowsDeepOwnershipAndConcurrentBranches(t *testing.T) {
	t.Parallel()
	src := source(system.Traditional())
	ns := pitched("C D E G A", 4, src)
	// A nonzero correction is retained, and octave-less records are allowed.
	ns[0] = note.MustFromPitch(pitch.MustFromASPN(spelling.C(), 4), cents.MustFromInt(17), src)
	s, part, v := sectionSequence(ns)
	beforeSource := s.MustSounds()
	sections := []scalechoice.Section{sectionRange(0, 1, 5, 4), sectionRange(0, 1, 5, 4)}
	voices := []track.VoiceID{v}
	selection := []score.Selection{{Part: part, Voices: voices}}
	src.reset()
	r, err := scalechoice.AnalyzeSections(s, sections, scalechoice.Classical(), opts(), selection...)
	require.NoError(t, err)
	assert.Equal(t, int64(1), src.reads.Load())
	expected := describe(r.Rows()[0].Analysis)
	copyReport := r
	sections[0] = scalechoice.Section{}
	voices[0] = track.VoiceID{}
	selection[0] = score.Selection{}
	src.current.Store(nil)
	// Reassigning the caller's score shell must not affect a finished report.
	empty, _ := sectionScore()
	*s = *empty
	rows := r.Rows()
	require.Len(t, rows, 2)
	rows[0].Section = scalechoice.Section{}
	rows[0].Sounds[0].Part = score.PartID{}
	rows[0].Sounds[0].Sound.Parts[0].NoteIndex = 999
	rows[0].Sounds[0].Sound.Time.Start = sectionPos(3, 4)
	rows[0].Sounds[0].Sound.Note = notes("F+1")[0]
	rows[0].Sounds[0].Sound.Parts = append(rows[0].Sounds[0].Sound.Parts, track.Occurrence{})
	rows[0].Analysis = scalechoice.Analysis{}
	assert.Equal(t, expected, describe(rows[1].Analysis))
	assert.Equal(t, 0, rows[1].Sounds[0].Sound.Parts[0].NoteIndex)
	assert.True(t, rows[1].Sounds[0].Sound.Note.Equal(ns[0]))
	rows[0] = scalechoice.SectionResult{}
	fresh := copyReport.Rows()
	require.Len(t, fresh, 2)
	assert.True(t, fresh[0].Section == sectionRange(0, 1, 5, 4))
	assert.Equal(t, expected, describe(fresh[0].Analysis))
	sectionSound(t, fresh[0].Sounds[0], part, v, 1, 0, 0, 0, 1, 1, 4, ns[0])
	assert.True(t, fresh[0].Sounds[0].Sound.Note.Cents().Equal(cents.MustFromInt(17)))
	assert.True(t, beforeSource[0].Sound.Note.Equal(fresh[0].Sounds[0].Sound.Note))
	// Mutating nested Analysis projections cannot penetrate the report.
	groups := fresh[0].Analysis.Groups()
	require.NotEmpty(t, groups)
	groups[0].Tones[0].Names[0] = spelling.FSharp()
	groups[0].Readings = nil
	projected := fresh[0].Analysis.Notes()
	projected[0] = notes("F+1")[0]
	assert.Equal(t, expected, describe(r.Rows()[0].Analysis))
	var wg sync.WaitGroup
	failures := make(chan error, 16)
	for range 16 {
		wg.Go(func() {
			for range 4 {
				local := r.Rows()
				a := local[0].Analysis
				if describe(a) != expected {
					failures <- scalechoice.ErrInvalidArgument
					return
				}
				_, err := a.AfterAdding(spelling.F())
				if err != nil {
					failures <- err
					return
				}
				ch, err := a.ReplaceAll(spelling.C(), spelling.CSharp())
				if err != nil {
					failures <- err
					return
				}
				if len(ch.Changed) != 1 || ch.After.Notes()[0].IsBound() {
					failures <- scalechoice.ErrInvalidArgument
					return
				}
				local[0].Sounds[0].Sound.Parts[0].NoteIndex = 999
			}
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		assert.NoError(t, err)
	}
	assert.Equal(t, expected, describe(r.Rows()[0].Analysis))
	assert.Equal(t, int64(1), src.reads.Load())
}

type sectionOrderedSource struct {
	sequence             *atomic.Int64
	ordinal              int64
	expected, unexpected *settings.Settings
}

func (s *sectionOrderedSource) Settings() *settings.Settings {
	if s.sequence.Add(1)-1 == s.ordinal {
		return s.expected
	}
	return s.unexpected
}

func TestSectionsSnapshotSourcesInScoreOrderRatherThanRowOrder(t *testing.T) {
	t.Parallel()
	traditional, other := source(system.Traditional()), source(system.Positions19())
	sequence := new(atomic.Int64)
	first := &sectionOrderedSource{sequence: sequence, ordinal: 0, expected: traditional.current.Load(), unexpected: other.current.Load()}
	second := &sectionOrderedSource{sequence: sequence, ordinal: 1, expected: traditional.current.Load(), unexpected: other.current.Load()}
	ns := append(pitched("C", 4, first), pitched("E", 4, second)...)
	s, _, _ := sectionSequence(ns)
	sequence.Store(0)
	o := positionOptions()
	o.System = nil
	r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(1, 4, 1, 2), sectionRange(0, 1, 1, 4)}, template.Catalog{}, o)
	require.NoError(t, err)
	assert.Equal(t, int64(2), sequence.Load())
	for _, row := range r.Rows() {
		require.NotNil(t, row.Analysis.Options().System)
		assert.True(t, row.Analysis.Options().System.Equal(system.Traditional()))
	}
}
