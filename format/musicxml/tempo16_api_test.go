package musicxml_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempomap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tempo16Error(t *testing.T, e error, field string, node score.StructureID) {
	t.Helper()
	require.Error(t, e)
	assert.ErrorIs(t, e, musicxml.ErrTempo)
	detail, ok := errors.AsType[*musicxml.TempoError](e)
	require.True(t, ok)
	assert.Equal(t, field, detail.Field)
	assert.Equal(t, node, detail.Node)
}
func TestTempo16ZeroReceiversAndReaders(t *testing.T) {
	t.Parallel()
	for _, n := range []*musicxml.Notation{nil, {}} {
		d, e := n.Tempos(0)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		assert.Equal(t, musicxml.TempoData{}, d)
		_, e = n.TempoReading(0)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		tl, e := n.SourceTempo(musicxml.TempoOptions{})
		assert.Nil(t, tl)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		assert.ErrorIs(t, recovered(func() { n.MustSourceTempo(musicxml.TempoOptions{}) }).(error), musicxml.ErrNotation)
	}
	for _, p := range []*musicxml.Performance{nil, {}} {
		tl, e := p.Tempo(musicxml.TempoOptions{})
		assert.Nil(t, tl)
		assert.ErrorIs(t, e, musicxml.ErrPerformance)
		assert.ErrorIs(t, recovered(func() { p.MustTempo(musicxml.TempoOptions{}) }).(error), musicxml.ErrPerformance)
	}
	for _, tl := range []*musicxml.TempoTimeline{nil, {}} {
		assert.False(t, tl.IsSet())
		assert.True(t, tl.Equal(nil))
		_, e := tl.Data()
		tempo16Error(t, e, "timeline", 0)
		_, e = tl.StateAt(musicxml.TempoPoint{})
		tempo16Error(t, e, "timeline", 0)
		_, e = tl.Visit(1, 0, rounding.HalfEven)
		tempo16Error(t, e, "timeline", 0)
		_, e = tl.Start(musicxml.TempoPoint{}, 0, rounding.HalfEven)
		tempo16Error(t, e, "timeline", 0)
		_, e = tl.Between(musicxml.TempoPoint{}, musicxml.TempoPoint{}, 0, rounding.HalfEven)
		tempo16Error(t, e, "timeline", 0)
		_, e = tl.Projection()
		tempo16Error(t, e, "timeline", 0)
	}
	var nilErr *musicxml.TempoError
	assert.NotPanics(t, func() { _ = nilErr.Error() })
	assert.ErrorIs(t, nilErr.Unwrap(), musicxml.ErrTempo)
}
func TestTempo16InvalidArgumentsHaveDeterministicFields(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(tempo16Bar("1", `<sound tempo="120"/>`, tempo16Words("Allegro"), tempo16Words("ritardando"), c4w())), false)
	id := d.Declarations[0].Node
	word := d.Declarations[1].Node
	gradual := d.Declarations[2].Node
	base := tempo16Options(d.Part)
	for _, tc := range []struct {
		name, field string
		node        score.StructureID
		alter       func(*musicxml.TempoOptions)
	}{
		{"no parts", "parts", 0, func(o *musicxml.TempoOptions) { o.Scope.Parts = nil }},
		{"invalid part", "parts", 0, func(o *musicxml.TempoOptions) { o.Scope.Parts = []score.StructureID{0} }},
		{"duplicate parts", "parts", 0, func(o *musicxml.TempoOptions) { o.Scope.Parts = []score.StructureID{d.Part, d.Part} }},
		{"voice wrong kind", "voice", 0, func(o *musicxml.TempoOptions) { o.Scope.Voice = id }},
		{"staff wrong kind", "staff", 0, func(o *musicxml.TempoOptions) { o.Scope.Staff = id }},
		{"instrument wrong kind", "instrument", 0, func(o *musicxml.TempoOptions) { o.Scope.Instrument = id }},
		{"unknown absolute role", "absolute-role", 0, func(o *musicxml.TempoOptions) { o.AbsoluteRole = "default" }},
		{"common mode before selector", "scope", 0, func(o *musicxml.TempoOptions) { o.Scope.Common = true; o.Scope.Voice = id }},
		{"unknown number", "number", id, func(o *musicxml.TempoOptions) {
			o.Inputs = []musicxml.TempoInput{{Node: id, Number: "guessed", Basis: "caller"}}
		}},
		{"foreign node", "node", 999999, func(o *musicxml.TempoOptions) { o.Inputs = []musicxml.TempoInput{{Node: 999999, Basis: "caller"}} }},
		{"duplicate input", "input", id, func(o *musicxml.TempoOptions) {
			o.Inputs = []musicxml.TempoInput{{Node: id, Role: "main", Basis: "one"}, {Node: id, Role: "main", Basis: "two"}}
		}},
		{"blank basis", "basis", id, func(o *musicxml.TempoOptions) {
			o.Inputs = []musicxml.TempoInput{{Node: id, Role: "main", Basis: " \t"}}
		}},
		{"unknown role", "role", id, func(o *musicxml.TempoOptions) {
			o.Inputs = []musicxml.TempoInput{{Node: id, Role: "first", Basis: "caller"}}
		}},
		{"exact cannot be caller replaced", "number", id, func(o *musicxml.TempoOptions) {
			o.Inputs = []musicxml.TempoInput{{Node: id, Number: "caller", Value: quarterTempo(42), Basis: "caller"}}
		}},
		{"caller missing value", "value", word, func(o *musicxml.TempoOptions) {
			o.Inputs = []musicxml.TempoInput{{Node: word, Number: "caller", Basis: "caller"}}
		}},
		{"old side on absolute", "old-side", id, func(o *musicxml.TempoOptions) {
			o.Inputs = []musicxml.TempoInput{{Node: id, OldSide: "left", Basis: "caller"}}
		}},
		{"unknown law", "law", gradual, func(o *musicxml.TempoOptions) {
			o.Inputs = []musicxml.TempoInput{{Node: gradual, Law: tempomap.Law(255), Basis: "caller"}}
		}},
		{"max events overflow", "limits", 0, func(o *musicxml.TempoOptions) { o.MaxEvents = 1000001 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := base
			o.Scope.Parts = append([]score.StructureID(nil), base.Scope.Parts...)
			tc.alter(&o)
			tl, e := r.Notation.SourceTempo(o)
			assert.Nil(t, tl)
			tempo16Error(t, e, tc.field, tc.node)
			panicValue := recovered(func() { r.Notation.MustSourceTempo(o) })
			pe, ok := panicValue.(error)
			require.True(t, ok)
			assert.ErrorIs(t, pe, musicxml.ErrTempo)
		})
	}
	_, e := r.Notation.Tempos(id)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
	_, e = r.Notation.TempoReading(d.Part)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
}
func TestTempo16QueriesValidatePointsPrecisionAndModes(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(tempo16Bar("1", `<sound tempo="120"/>`, c4w())), false)
	tl, _ := tempo16Timeline(t, r.Notation, tempo16Options(d.Part))
	f := tempo16Form(t, r.Notation)
	a, b := tempo16Point(f, 0, "start"), tempo16Point(f, 0, "end")
	for _, tc := range []struct {
		name, field string
		from, to    musicxml.TempoPoint
		places      int
		mode        rounding.Mode
	}{{"point before places", "point", musicxml.TempoPoint{}, b, -1, 0}, {"reverse", "point", b, a, 6, rounding.HalfEven}, {"negative position", "point", musicxml.TempoPoint{Boundary: tempo16Boundary(f, 0, "point", new(fraction.MustNew(-1, 4)))}, b, 6, rounding.HalfEven}, {"places", "places", a, b, -1, rounding.HalfEven}, {"max places", "places", a, b, 1001, rounding.HalfEven}, {"rounding", "rounding", a, b, 6, 0}, {"unknown rounding", "rounding", a, b, 6, rounding.Mode(255)}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, e := tl.Between(tc.from, tc.to, tc.places, tc.mode)
			node := score.StructureID(0)
			if tc.field == "point" {
				node = tc.from.Boundary.Measure
				if tc.name == "reverse" {
					node = tc.to.Boundary.Measure
				}
			}
			tempo16Error(t, e, tc.field, node)
		})
	}
	_, e := tl.Visit(1, 6, rounding.HalfEven)
	tempo16Error(t, e, "visit", 0)
	for _, mode := range []rounding.Mode{rounding.Down, rounding.Up, rounding.TowardZero, rounding.AwayFromZero, rounding.HalfUp, rounding.HalfDown, rounding.HalfAwayFromZero, rounding.HalfTowardZero, rounding.HalfEven} {
		v, e := tl.Between(a, b, 1000, mode)
		require.NoError(t, e)
		tempo16Seconds(t, v, "2/1", false, 0)
	}
}
func TestTempo16AtomicBudgetAndFrontier(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(tempo16Bar("1", `<sound tempo="120"/><sound tempo="120"/>`, c4w()), tempo16Bar("2", `<sound tempo="90"/>`, c4w())), false)
	for _, tc := range []struct {
		limit    uint64
		events   int
		complete bool
		duration int
	}{{0, 3, true, 2}, {1, 0, false, 0}, {2, 2, false, 1}, {3, 3, true, 2}, {1000000, 3, true, 2}} {
		t.Run(fmt.Sprint(tc.limit), func(t *testing.T) {
			t.Parallel()
			o := tempo16Options(d.Part)
			o.Initial = quarterTempo(120)
			o.MaxEvents = tc.limit
			tl, data := tempo16Timeline(t, r.Notation, o)
			assert.Len(t, data.Events, tc.events)
			assert.Equal(t, tc.complete, data.Complete)
			if tc.limit == 0 {
				assert.Equal(t, uint64(100000), data.Options.MaxEvents)
			}
			tempo16Fraction(t, data.Duration, tc.duration, 1)
			if !tc.complete {
				assert.Equal(t, "tempo-resource-limit", data.Order.Reason)
				require.NotEmpty(t, data.Frontier)
				s, e := tl.StateAt(data.Frontier[0])
				require.NoError(t, e)
				assert.Nil(t, s.Current.QPM)
				assert.Equal(t, "tempo-resource-limit", s.Current.Reading.Reason)
				v, e := tl.Start(data.Frontier[0], 6, rounding.HalfEven)
				require.NoError(t, e)
				tempo16Seconds(t, v, fmt.Sprintf("%d/1", tc.duration*2), false, 0)
			}
		})
	}
}
func TestTempo16DetachedSnapshotsEqualityAndConcurrentReads(t *testing.T) {
	t.Parallel()
	fixture := onePart(tempo16Bar("1", tempo16Met(`<beat-unit>eighth</beat-unit><beat-unit-tied><beat-unit>eighth</beat-unit><beat-unit-dot/></beat-unit-tied><per-minute>120</per-minute>`), c4w()))
	doc := decodeText(t, fixture.partwise())
	r, e := musicxml.Import(doc, musicxml.WithReport(false))
	require.NoError(t, e)
	part := notationID(t, r.Notation, "P1")
	raw, e := r.Notation.Tempos(part)
	require.NoError(t, e)
	o := tempo16Options(part)
	o.Inputs = []musicxml.TempoInput{{Node: raw.Declarations[0].Node, Role: "main", Basis: "explicit snapshot origin"}}
	tl, before := tempo16Timeline(t, r.Notation, o)
	other, _ := tempo16Timeline(t, r.Notation, o)
	assert.True(t, tl.Equal(other))
	assert.False(t, tl.Equal(nil))
	o.Inputs[0].Basis = "mutated"
	o.Scope.Parts[0] = 0
	raw.Declarations[0].Metronome.Content[0].Text = new("whole")
	raw.Declarations[0].Metronome.Content[1].Children = nil
	raw.Readings[0].Sides[0].Values = nil
	before.Options.Inputs[0].Basis = "mutated return"
	before.Events[0].QPM = new(fraction.FromInt(1))
	before.Moments[0].After.Current.QPM = new(fraction.FromInt(2))
	after, e := tl.Data()
	require.NoError(t, e)
	assert.Equal(t, "explicit snapshot origin", after.Options.Inputs[0].Basis)
	tempo16Fraction(t, after.Events[0].QPM, 150, 1)
	again, e := r.Notation.Tempos(part)
	require.NoError(t, e)
	assert.Equal(t, new("eighth"), again.Declarations[0].Metronome.Content[0].Text)
	require.Len(t, again.Readings[0].Sides[0].Values, 2)
	assert.True(t, tl.Equal(other))
	different := tempo16Options(part)
	different.Inputs = []musicxml.TempoInput{{Node: again.Declarations[0].Node, Role: "main", Basis: "different provenance"}}
	dt, _ := tempo16Timeline(t, r.Notation, different)
	assert.False(t, tl.Equal(dt))
	f := tempo16Form(t, r.Notation)
	errs := make(chan error, 16)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			data, e := tl.Data()
			if e != nil {
				errs <- e
				return
			}
			data.Events = nil
			s, e := tl.StateAt(tempo16Point(f, 0, "start"))
			if e != nil {
				errs <- e
				return
			}
			if s.Current.QPM == nil || !s.Current.QPM.Equal(fraction.FromInt(150)) {
				errs <- fmt.Errorf("changed current")
				return // Each worker sends at most one error into the 16-slot channel.
			}
			_, e = tl.Between(tempo16Point(f, 0, "start"), tempo16Point(f, 0, "end"), 6, rounding.HalfEven)
			if e != nil {
				errs <- e
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		assert.NoError(t, err)
	}
	_ = doc
}
func TestTempo16ReadingLookupAndEmptyPart(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(tempo16Bar("1", tempo16Met(`<beat-unit>eighth</beat-unit><beat-unit-tied><beat-unit>eighth</beat-unit><beat-unit-dot/></beat-unit-tied><per-minute>120</per-minute>`), tempo16Met(tempo16Note("mystery", "")), c4w()))
			fixture.scoreParts = []string{scorePart("P1", "Part"), scorePart("silent", "Silent")}
			r, d := tempo16Read(t, fixture, tw)
			require.Len(t, d.Declarations, 2)
			exact, e := r.Notation.TempoReading(d.Declarations[0].Node)
			require.NoError(t, e)
			assert.Equal(t, d.Declarations[0].Node, exact.Node)
			assert.Equal(t, "absolute", exact.Form)
			require.True(t, exact.Exact.IsSet())
			assert.True(t, quarterTempo(150).MustEqualSpeed(exact.Exact))
			require.Len(t, exact.Sides, 1)
			require.Len(t, exact.Sides[0].Values, 2)
			tempo16Fraction(t, exact.Sides[0].Values[0].Value, 1, 8)
			tempo16Fraction(t, exact.Sides[0].Values[1].Value, 3, 16)
			tempo16Fraction(t, exact.Sides[0].Value, 5, 16)
			tempo16Resolved(t, exact.Reading)
			*exact.Sides[0].Value = fraction.FromInt(9)
			exact.Sides[0].Values[0].Node = 0
			exact.Sides[0].Components[0] = 0
			*exact.Number.Raw = "changed"
			fresh, e := r.Notation.TempoReading(d.Declarations[0].Node)
			require.NoError(t, e)
			tempo16Fraction(t, fresh.Sides[0].Value, 5, 16)
			assert.Equal(t, new("120"), fresh.Number.Raw)
			assert.NotZero(t, fresh.Sides[0].Values[0].Node)
			assert.NotZero(t, fresh.Sides[0].Components[0])
			unknown, e := r.Notation.TempoReading(d.Declarations[1].Node)
			require.NoError(t, e, "saved but semantically unresolved is a valid lookup")
			assert.Equal(t, d.Declarations[1].Node, unknown.Node)
			assert.Equal(t, "single-side", unknown.Form)
			assert.False(t, unknown.Exact.IsSet())
			require.Len(t, unknown.Sides, 1)
			require.Len(t, unknown.Sides[0].Values, 1)
			unit := unknown.Sides[0].Values[0]
			assert.False(t, unit.Written.IsSet())
			assert.Nil(t, unit.Value)
			assert.Nil(t, unknown.Sides[0].Value)
			tempo16Unavailable(t, unit.Reading, "tempo-unit-unknown")
			notes := tempo16Components(d.Declarations[1].Metronome.Content, "metronome-note")
			require.Len(t, notes, 1)
			assert.Equal(t, notes[0].Node, unit.Node)
			leaves := tempo16Components(d.Declarations[1].Metronome.Content, "metronome-type")
			require.Len(t, leaves, 1)
			assert.Equal(t, new("mystery"), leaves[0].Text)
			source, found, e := r.Notation.Source(leaves[0].Node)
			require.NoError(t, e)
			require.True(t, found)
			require.NotEmpty(t, source.Path)
			assert.Equal(t, "metronome-type", source.Path[len(source.Path)-1].Element)
			sources, e := r.Notation.Sources()
			require.NoError(t, e)
			previous := -1
			for _, related := range unit.Reading.Related {
				index := -1
				for i, candidate := range sources {
					if candidate.Node == related {
						index = i
						break
					}
				}
				assert.Greater(t, index, previous, "Related contains existing distinct IDs in source order")
				previous = index
			}
			empty, e := r.Notation.Tempos(notationID(t, r.Notation, "silent"))
			require.NoError(t, e)
			assert.Equal(t, notationID(t, r.Notation, "silent"), empty.Part)
			assert.Nil(t, empty.Declarations)
			assert.Nil(t, empty.Readings)
		})
	}
}
func TestTempo16FiniteArithmeticLimitKeepsRaw(t *testing.T) {
	t.Parallel()
	body := tempo16Note("quarter", strings.Repeat(`<metronome-dot/>`, 65537))
	_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(body), c4w())), false)
	r := tempo16Only(t, d)
	assert.False(t, r.Exact.IsSet())
	assert.Equal(t, "tempo-arithmetic-limit", r.Sides[0].Reading.Reason)
	assert.Len(t, d.Declarations[0].Metronome.Content[0].Children, 65538)
}
