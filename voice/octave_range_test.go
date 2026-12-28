package voice_test

import (
	"errors"
	"iter"
	"math"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/voice"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func octaveLine(names []spelling.Spelling, octaves ...int) *voice.Line {
	elements := make([]voice.Element, len(octaves))
	for i, o := range octaves {
		elements[i] = snd(free(names[i], o), q())
	}
	return line(elements...)
}

// collectOctaves bounds even small expected enumerations, so an extra or
// nonterminating result fails without allocating an unbounded slice.
func collectOctaves(t *testing.T, seq iter.Seq[*voice.Line], count int) []*voice.Line {
	t.Helper()
	require.NotNil(t, seq)
	got := make([]*voice.Line, 0, count)
	for l := range seq {
		require.NotNil(t, l)
		got = append(got, l)
		if len(got) > count {
			break
		}
	}
	require.Len(t, got, count)
	return got
}

// ОР-С1…С7, ОР-Т1/Т2: explicit complete expected lines, independent
// of Range.Fold and of the interval-intersection strategy.
func TestOctaveFoldsInScenarios(t *testing.T) {
	t.Parallel()
	ceg := []spelling.Spelling{spelling.C(), spelling.E(), spelling.G()}
	one := []spelling.Spelling{spelling.C()}
	tests := []struct {
		name  string
		input *voice.Line
		r     instrument.Range
		want  []*voice.Line
	}{
		{"C1 user example", octaveLine(ceg, 4, 4, 4), newRange(pt(spelling.C(), 3), pt(spelling.B(), 3)), []*voice.Line{octaveLine(ceg, 3, 3, 3)}},
		{"C2 ordered inclusive boundaries", octaveLine(ceg, 4, 4, 4), newRange(pt(spelling.C(), 3), pt(spelling.G(), 5)), []*voice.Line{octaveLine(ceg, 3, 3, 3), octaveLine(ceg, 4, 4, 4), octaveLine(ceg, 5, 5, 5)}},
		{"C3 individual placements do not imply common placement", octaveLine([]spelling.Spelling{spelling.C(), spelling.C()}, 4, 6), newRange(pt(spelling.C(), 3), pt(spelling.B(), 4)), nil},
		{"C4 single sound and zero exactly once", octaveLine(one, 4), newRange(pt(spelling.C(), 3), pt(spelling.C(), 5)), []*voice.Line{octaveLine(one, 3), octaveLine(one, 4), octaveLine(one, 5)}},
		{"C5 upward only", octaveLine(ceg, 2, 2, 2), newRange(pt(spelling.C(), 4), pt(spelling.B(), 4)), []*voice.Line{octaveLine(ceg, 4, 4, 4)}},
		// ASPN here denotes the position octave; written B sharp 3 is position octave 4.
		{"C6 enharmonic boundary preserves spelling", line(snd(written(spelling.BSharp(), 3), q())), newRange(pt(spelling.C(), 4), pt(spelling.C(), 4)), []*voice.Line{line(snd(written(spelling.BSharp(), 3), q()))}},
		{"C7 C flat cannot reach C", line(snd(written(spelling.CFlat(), 4), q())), newRange(pt(spelling.C(), 4), pt(spelling.C(), 4)), nil},
		{"repeated sounds and descending order", octaveLine([]spelling.Spelling{spelling.G(), spelling.C(), spelling.C()}, 4, 4, 4), newRange(pt(spelling.C(), 3), pt(spelling.G(), 4)), []*voice.Line{octaveLine([]spelling.Spelling{spelling.G(), spelling.C(), spelling.C()}, 3, 3, 3), octaveLine([]spelling.Spelling{spelling.G(), spelling.C(), spelling.C()}, 4, 4, 4)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			snapshot := *tt.input
			seq, err := tt.input.OctaveFoldsIn(traditional(), tt.r)
			require.NoError(t, err)
			for range 2 {
				got := collectOctaves(t, seq, len(tt.want))
				for i, want := range tt.want {
					assertLine(t, want, got[i])
				}
			}
			got := collectOctaves(t, tt.input.MustOctaveFoldsIn(traditional(), tt.r), len(tt.want))
			for i, want := range tt.want {
				assertLine(t, want, got[i])
			}
			assertLine(t, &snapshot, tt.input)
		})
	}
}

// ОР-А3: each failure is eager, yields a nil sequence, and preserves only
// its documented causes. Pauses count toward ItemError.Index.
func TestOctaveFoldsInErrors(t *testing.T) {
	t.Parallel()
	valid := line(snd(free(spelling.C(), 4), q()))
	good := newRange(pt(spelling.C(), 3), pt(spelling.C(), 5))
	badLower := newRange(pt(halfSharpName(), 6), pt(spelling.C(), 3))
	badUpper := newRange(pt(spelling.C(), 6), pt(halfSharpName(), 3))
	inverted := newRange(pt(spelling.C(), 5), pt(spelling.C(), 3))
	tests := []struct {
		name string
		l    *voice.Line
		sys  *system.System
		r    instrument.Range
		want want
	}{
		{"nil line precedes everything", nil, nil, instrument.Range{}, fails(voice.ErrUnset).only()},
		{"zero line", &voice.Line{}, traditional(), good, fails(voice.ErrUnset).only()},
		{"system before range", valid, nil, instrument.Range{}, fails(voice.ErrUnset, system.ErrInvalid).only()},
		{"zero system before no sounds", line(), &system.System{}, good, fails(voice.ErrUnset, system.ErrInvalid).only()},
		{"range before no sounds", line(), traditional(), instrument.Range{}, fails(voice.ErrNoRange).without(instrument.ErrNoRange).only()},
		{"C9 empty before invalid bounds", line(), traditional(), badLower, fails(voice.ErrNoSounds).only()},
		{"C9 rests before inverted range", line(rst(q()), rst(h())), traditional(), inverted, fails(voice.ErrNoSounds).only()},
		{"lower inadmissible before inversion", valid, traditional(), badLower, fails(instrument.ErrInadmissible, system.ErrInadmissible).only()},
		{"upper inadmissible before inversion", valid, traditional(), badUpper, fails(instrument.ErrInadmissible, system.ErrInadmissible).only()},
		{"bounds before sound", line(snd(halfSharpC(), q())), traditional(), inverted, fails(instrument.ErrInverted).only()},
		{"first sound", line(snd(halfSharpC(), q())), traditional(), good, failsAt(0, system.ErrInadmissible).only()},
		{"late sound after no possible placement", line(snd(free(spelling.D(), 4), q()), rst(q()), snd(halfSharpC(), q())), traditional(), newRange(pt(spelling.C(), 4), pt(spelling.C(), 4)), failsAt(2, system.ErrInadmissible).only()},
		{"first invalid sound index includes rests", line(rst(q()), snd(halfSharpC(), q()), snd(halfSharpC(), q())), traditional(), good, failsAt(1, system.ErrInadmissible).only()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var snapshot *voice.Line
			if tt.l != nil {
				value := *tt.l
				snapshot = &value
			}
			seq, err := tt.l.OctaveFoldsIn(tt.sys, tt.r)
			assert.Nil(t, seq)
			checkErr(t, err, tt.want)
			checkPanic(t, tt.want, func() { tt.l.MustOctaveFoldsIn(tt.sys, tt.r) })
			if tt.l != nil {
				assertLine(t, snapshot, tt.l)
			}
		})
	}
}

func TestOctaveFoldsInQuarterToneSystem(t *testing.T) {
	t.Parallel()
	names := []spelling.Spelling{halfSharpName(), spelling.D()}
	input := octaveLine(names, 4, 4)
	seq, err := input.OctaveFoldsIn(system.QuarterTones24(), newRange(pt(halfSharpName(), 3), pt(spelling.D(), 5)))
	require.NoError(t, err)
	got := collectOctaves(t, seq, 3)
	for i, o := range []int{3, 4, 5} {
		assertLine(t, octaveLine(names, o, o), got[i])
	}
}

// ОР-Т4/С8: all duration forms, fermatas on sounds and rests, roles,
// starts and end remain exactly the same.
func TestOctaveFoldsInPreservesLine(t *testing.T) {
	t.Parallel()
	makeLine := func(o int) *voice.Line {
		return named(line(rst(val(1, 7)).MustWithFermata(true), snd(free(spelling.C(), o), dq()).MustWithFermata(true), rst(e8()), snd(free(spelling.G(), o), qe())))
	}
	input := makeLine(4)
	seq, err := input.OctaveFoldsIn(traditional(), newRange(pt(spelling.C(), 3), pt(spelling.G(), 3)))
	require.NoError(t, err)
	got := collectOctaves(t, seq, 1)[0]
	assertLine(t, makeLine(3), got)
	before, end := input.MustStarts()
	after, gotEnd := got.MustStarts()
	assert.Equal(t, positionStrings(before), positionStrings(after))
	assert.True(t, end.Equal(gotEnd))
	assert.True(t, input.MustLength().Equal(got.MustLength()))
	assertLine(t, makeLine(4), input)

	// Large denominators exercise preservation without recomputing sums in
	// a different order; the original line is valid by its existing contract.
	original := overflowLine()
	moved := collectOctaves(t, original.MustOctaveFoldsIn(traditional(), newRange(pt(spelling.C(), 3), pt(spelling.C(), 3))), 1)[0]
	assertLine(t, original.MustWithNote(1, nt(spelling.C(), 3)), moved)
}

type octaveSource struct {
	current atomic.Pointer[settings.Settings]
	reads   atomic.Int64
}

func (s *octaveSource) Settings() *settings.Settings { s.reads.Add(1); return s.current.Load() }

func TestOctaveFoldsInSourcesAndCents(t *testing.T) {
	t.Parallel()
	a, b := &octaveSource{}, &octaveSource{}
	a.current.Store(settings.Standard())
	b.current.Store(settings19())
	first := note.MustFromASPN(spelling.C(), 4, cents.MustFromInt(1900), a)
	second := note.MustFromASPN(spelling.G(), 4, cents.MustFromInt(-1900), b)
	input := line(snd(first, q()), snd(second, q()))
	a.current.Store(nil)
	b.current.Store(nil)
	ar, br := a.reads.Load(), b.reads.Load()
	seq, err := input.OctaveFoldsIn(traditional(), newRange(pt(spelling.C(), 3), pt(spelling.G(), 4)))
	require.NoError(t, err)
	for range 2 {
		got := collectOctaves(t, seq, 2)
		for i, o := range []int{3, 4} {
			wantFirst, wantSecond := first, second
			require.NoError(t, wantFirst.SetASPN(o))
			require.NoError(t, wantSecond.SetASPN(o))
			assertLine(t, line(snd(wantFirst, q()), snd(wantSecond, q())), got[i])
			notes := got[i].MustNotes()
			assert.Same(t, a, notes[0].Source())
			assert.Same(t, b, notes[1].Source())
		}
	}
	assert.Equal(t, ar, a.reads.Load())
	assert.Equal(t, br, b.reads.Load())
	// The source itself remains live, rather than being captured as settings.
	live := settings.Standard()
	a.current.Store(live)
	retained := collectOctaves(t, seq, 2)[0].MustNotes()[0]
	assert.Same(t, a, retained.Source())
	assert.Same(t, live, retained.Source().Settings())
	assert.Equal(t, 3, retained.MustASPN())
}

// ОР-Т5: expected final octaves are constants, never a machine-int shift
// or an interval oracle. Both ends and differences larger than int matter.
func TestOctaveFoldsInExtremeOctaves(t *testing.T) {
	t.Parallel()
	c := []spelling.Spelling{spelling.C()}
	cc := []spelling.Spelling{spelling.C(), spelling.C()}
	tests := []struct {
		name   string
		input  *voice.Line
		lo, hi int
		want   []*voice.Line
	}{
		{"minimum to maximum", octaveLine(c, math.MinInt), math.MaxInt, math.MaxInt, []*voice.Line{octaveLine(c, math.MaxInt)}},
		{"maximum to minimum", octaveLine(c, math.MaxInt), math.MinInt, math.MinInt, []*voice.Line{octaveLine(c, math.MinInt)}},
		{"unrepresentable written register", octaveLine([]spelling.Spelling{spelling.BSharp()}, math.MaxInt), math.MinInt, math.MinInt, []*voice.Line{octaveLine([]spelling.Spelling{spelling.BSharp()}, math.MinInt)}},
		{"beyond interval size", octaveLine(c, 0), math.MaxInt / 4, math.MaxInt / 4, []*voice.Line{octaveLine(c, math.MaxInt/4)}},
		{"last two octaves", octaveLine(c, 4), math.MaxInt - 1, math.MaxInt, []*voice.Line{octaveLine(c, math.MaxInt-1), octaveLine(c, math.MaxInt)}},
		{"first two octaves", octaveLine(c, 4), math.MinInt, math.MinInt + 1, []*voice.Line{octaveLine(c, math.MinInt), octaveLine(c, math.MinInt+1)}},
		{"two sounds cross entire axis", octaveLine(cc, math.MinInt, math.MinInt+1), math.MaxInt - 1, math.MaxInt, []*voice.Line{octaveLine(cc, math.MaxInt-1, math.MaxInt)}},
		{"two sounds reverse axis", octaveLine(cc, math.MaxInt-1, math.MaxInt), math.MinInt, math.MinInt + 1, []*voice.Line{octaveLine(cc, math.MinInt, math.MinInt+1)}},
		{"empty near maximum", octaveLine(cc, math.MinInt, math.MinInt+2), math.MaxInt - 1, math.MaxInt, nil},
		{"both extremes fit only zero", octaveLine(cc, math.MinInt, math.MaxInt), math.MinInt, math.MaxInt, []*voice.Line{octaveLine(cc, math.MinInt, math.MaxInt)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			seq, err := tt.input.OctaveFoldsIn(traditional(), newRange(pt(spelling.C(), tt.lo), pt(spelling.C(), tt.hi)))
			require.NoError(t, err)
			got := collectOctaves(t, seq, len(tt.want))
			for i, w := range tt.want {
				assertLine(t, w, got[i])
			}
		})
	}
}

func TestOctaveFoldsInLazyStopAndPanic(t *testing.T) {
	t.Parallel()
	input := octaveLine([]spelling.Spelling{spelling.C()}, math.MaxInt)
	seq, err := input.OctaveFoldsIn(traditional(), newRange(pt(spelling.C(), math.MinInt), pt(spelling.C(), math.MaxInt)))
	require.NoError(t, err)
	for range 2 {
		count := 0
		for l := range seq {
			assertLine(t, octaveLine([]spelling.Spelling{spelling.C()}, math.MinInt+count), l)
			count++
			if count == 3 {
				break
			}
		}
		assert.Equal(t, 3, count)
	}
	calls := 0
	seq(func(l *voice.Line) bool { calls++; assert.NotNil(t, l); return false })
	assert.Equal(t, 1, calls)
	marker := errors.New("callback panic")
	assert.PanicsWithValue(t, marker, func() { seq(func(*voice.Line) bool { panic(marker) }) })
	// A failed or interrupted traversal must not consume the sequence.
	calls = 0
	seq(func(l *voice.Line) bool {
		calls++
		assert.Equal(t, math.MinInt, l.MustNotes()[0].MustASPN())
		return false
	})
	assert.Equal(t, 1, calls)
	assertLine(t, octaveLine([]spelling.Spelling{spelling.C()}, math.MaxInt), input)
}

func TestOctaveFoldsInOwnershipAndSnapshot(t *testing.T) {
	t.Parallel()
	input := octaveLine([]spelling.Spelling{spelling.C()}, 4)
	original := *input
	r := newRange(pt(spelling.C(), 3), pt(spelling.C(), 5))
	seq, err := input.OctaveFoldsIn(traditional(), r)
	require.NoError(t, err)
	*input = *named(line(rst(h())))
	r = newRange(pt(spelling.C(), 8), pt(spelling.C(), 8))
	assert.True(t, r.IsValid())
	got := collectOctaves(t, seq, 3)
	notes := got[0].MustNotes()
	require.NoError(t, notes[0].SetASPN(9))
	elements := got[0].MustElements()
	n, ok := elements[0].MustNote()
	require.True(t, ok)
	require.NoError(t, n.SetASPN(8))
	elements[0] = elements[0].MustWithNote(n)
	changed := got[0].MustWithNote(0, n)
	assert.False(t, changed.Equal(got[0]))
	for i, o := range []int{3, 4, 5} {
		assertLine(t, octaveLine([]spelling.Spelling{spelling.C()}, o), got[i])
	}
	assertLine(t, octaveLine([]spelling.Spelling{spelling.C()}, 4), &original)
	assertLine(t, named(line(rst(h()))), input)
	again := collectOctaves(t, seq, 3)
	for i := range got {
		assertLine(t, got[i], again[i])
	}
}

// Reentrant and concurrent use is intentionally also exercised in -short.
func TestOctaveFoldsInIndependentTraversals(t *testing.T) {
	t.Parallel()
	seq := octaveLine([]spelling.Spelling{spelling.C()}, 4).MustOctaveFoldsIn(traditional(), newRange(pt(spelling.C(), 3), pt(spelling.C(), 5)))
	copySeq := seq
	outer := collectOctaves(t, func(yield func(*voice.Line) bool) {
		for l := range seq {
			nested := collectOctaves(t, copySeq, 3)
			for i, o := range []int{3, 4, 5} {
				assertLine(t, octaveLine([]spelling.Spelling{spelling.C()}, o), nested[i])
			}
			if !yield(l) {
				return
			}
		}
	}, 3)
	for i, o := range []int{3, 4, 5} {
		assert.Equal(t, o, outer[i].MustNotes()[0].MustASPN())
	}
	results := make([][]*voice.Line, 8)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			for range 3 {
				for l := range seq {
					results[i] = append(results[i], l)
					if len(results[i]) > 9 {
						break
					}
				}
			}
		})
	}
	wg.Wait()
	for _, got := range results {
		require.Len(t, got, 9)
		for i := range got {
			assertLine(t, octaveLine([]spelling.Spelling{spelling.C()}, 3+i%3), got[i])
		}
	}
}
