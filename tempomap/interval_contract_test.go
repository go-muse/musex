package tempomap_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/tempomap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 36.16 architecture, tempo-interval-composition: expectations are exact
// rational arithmetic or the independent integrals F1-F3, never API goldens.
func interval16Ramp(start, end int) tempomap.Map {
	return tempomap.MustNew(quarter(start)).
		MustWithChange(tempomap.MustNewGradual(at(0, 1), tempomap.LinearSpeed).MustWithSlot(tempomap.SlotSecond)).
		MustWithChange(tempomap.MustNewMain(at(1, 1), quarter(end)))
}
func interval16(m tempomap.Map, a, b duration.Position) tempomap.PositionInterval {
	return tempomap.PositionInterval{Map: m, From: a, To: b}
}
func TestSumIntervals16ExactComposition(t *testing.T) {
	t.Parallel()
	fast, slow := tempomap.MustNew(quarter(120)), tempomap.MustNew(quarter(60))
	for _, tc := range []struct {
		name  string
		input []tempomap.PositionInterval
		want  string
	}{
		{"nil", nil, "0/1"}, {"empty", []tempomap.PositionInterval{}, "0/1"},
		{"one", []tempomap.PositionInterval{interval16(fast, pos(0, 1), pos(1, 1))}, "2/1"},
		{"different maps", []tempomap.PositionInterval{interval16(fast, pos(0, 1), pos(1, 1)), interval16(slow, pos(0, 1), pos(1, 1))}, "6/1"},
		{"duplicates counted", []tempomap.PositionInterval{interval16(fast, pos(0, 1), pos(1, 1)), interval16(fast, pos(0, 1), pos(1, 1))}, "4/1"},
		{"overlap not merged", []tempomap.PositionInterval{interval16(fast, pos(0, 1), pos(1, 1)), interval16(fast, pos(1, 2), pos(3, 2))}, "4/1"},
		{"zero length", []tempomap.PositionInterval{interval16(fast, pos(1, 1), pos(1, 1))}, "0/1"},
		{"equal gradual endpoints exact", []tempomap.PositionInterval{interval16(interval16Ramp(60, 60), pos(0, 1), pos(1, 1))}, "4/1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, mode := range allRoundingModes {
				got, e := tempomap.SumIntervals(tc.input, 1000, mode)
				require.NoError(t, e)
				checkSecondsResult(t, got, tc.want, false, 0, "0/1")
			}
		})
	}
}
func TestSumIntervals16PhasesAndOneRounding(t *testing.T) {
	t.Parallel()
	a, b := interval16Ramp(120, 60), interval16Ramp(90, 45)
	constant := tempomap.MustNew(quarter(90))
	last := tempomap.MustNew(quarter(120))
	for _, tc := range []struct {
		name  string
		input []tempomap.PositionInterval
		want  string
	}{
		{"F1", []tempomap.PositionInterval{interval16(a, pos(0, 1), pos(1, 1)), interval16(constant, pos(0, 1), pos(1, 1))}, "5439255/1000000"},
		{"F2", []tempomap.PositionInterval{interval16(a, pos(0, 1), pos(1, 1)), interval16(constant, pos(0, 1), pos(1, 1)), interval16(b, pos(0, 1), pos(1, 1)), interval16(last, pos(0, 1), pos(1, 1))}, "1392005/125000"},
		{"F3", []tempomap.PositionInterval{interval16(a, pos(1, 2), pos(1, 1)), interval16(constant, pos(0, 1), pos(1, 1)), interval16(b, pos(0, 1), pos(1, 2))}, "5822831/1000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, e := tempomap.SumIntervals(tc.input, 6, rounding.HalfEven)
			require.NoError(t, e)
			checkSecondsResult(t, got, tc.want, true, 6, "1/2000000")
			reverse := append([]tempomap.PositionInterval(nil), tc.input...)
			for i, j := 0, len(reverse)-1; i < j; i, j = i+1, j-1 {
				reverse[i], reverse[j] = reverse[j], reverse[i]
			}
			reordered, e := tempomap.SumIntervals(reverse, 6, rounding.HalfEven)
			require.NoError(t, e)
			assert.True(t, got.Equal(reordered))
		})
	}
	// 4 ln 2 + 8/3 rounds to 5.439255, whereas adding rounded terms is 5.439256.
	for _, mode := range allRoundingModes {
		got, e := tempomap.SumIntervals([]tempomap.PositionInterval{interval16(a, pos(0, 1), pos(1, 1)), interval16(constant, pos(0, 1), pos(1, 1))}, 6, mode)
		require.NoError(t, e)
		want := "5439255/1000000"
		bound := "1/2000000"
		if mode == rounding.Up || mode == rounding.AwayFromZero {
			want = "679907/125000"
		}
		if mode == rounding.Up || mode == rounding.AwayFromZero || mode == rounding.Down || mode == rounding.TowardZero {
			bound = "1/1000000"
		}
		checkSecondsResult(t, got, want, true, 6, bound)
	}
}
func TestSumIntervals16HoldsAndUnfinished(t *testing.T) {
	t.Parallel()
	hold := newHoldMap()
	for _, tc := range []struct {
		a, b duration.Position
		want string
	}{{pos(0, 1), pos(1, 2), "2/1"}, {pos(1, 2), pos(3, 4), "2/1"}, {pos(1, 2), pos(1, 2), "0/1"}} {
		got, e := tempomap.SumIntervals([]tempomap.PositionInterval{interval16(hold, tc.a, tc.b)}, 0, rounding.HalfEven)
		require.NoError(t, e)
		checkSecondsResult(t, got, tc.want, false, 0, "0/1")
	}
	unfinished := tempomap.MustNew(quarter(60)).MustWithChange(tempomap.MustNewGradual(at(1, 1), tempomap.LinearSpeed))
	got, e := tempomap.SumIntervals([]tempomap.PositionInterval{interval16(unfinished, pos(0, 1), pos(1, 2))}, 6, rounding.HalfEven)
	require.NoError(t, e)
	checkSecondsResult(t, got, "2/1", false, 0, "0/1")
	for _, p := range []duration.Position{pos(1, 1), pos(2, 1)} {
		got, e = tempomap.SumIntervals([]tempomap.PositionInterval{interval16(unfinished, p, p)}, 6, rounding.HalfEven)
		assert.False(t, got.IsSet())
		assert.ErrorIs(t, e, tempomap.ErrUnfinished)
		detail, ok := errors.AsType[*tempomap.IntervalError](e)
		require.True(t, ok)
		assert.Zero(t, detail.Index)
	}
}
func TestSumIntervals16ErrorsAndPrecedence(t *testing.T) {
	t.Parallel()
	valid := interval16(tempomap.MustNew(quarter(60)), pos(0, 1), pos(1, 1))
	measured := interval16(tempomap.MustNewMeasured(grid34Pickup(), quarter(60)), pos(0, 1), pos(1, 1))
	for _, tc := range []struct {
		name       string
		input      []tempomap.PositionInterval
		places     int
		mode       rounding.Mode
		index      int
		own, cause error
	}{
		{"places before mode and entries", []tempomap.PositionInterval{{}}, -1, rounding.Mode(255), -1, tempomap.ErrInvalidArgument, nil},
		{"too many places", nil, 1001, rounding.HalfEven, -1, tempomap.ErrInvalidArgument, nil},
		{"unset rounding", nil, 0, rounding.Mode(0), -1, tempomap.ErrInvalidArgument, rounding.ErrUnset},
		{"unknown rounding", nil, 0, rounding.Mode(255), -1, tempomap.ErrInvalidArgument, rounding.ErrUnknownMode},
		{"unset map", []tempomap.PositionInterval{{}}, 6, rounding.HalfEven, 0, tempomap.ErrUnset, nil},
		{"measured before unset positions", []tempomap.PositionInterval{measured}, 6, rounding.HalfEven, 0, tempomap.ErrInvalidArgument, nil},
		{"from unset", []tempomap.PositionInterval{{Map: valid.Map, To: valid.To}}, 6, rounding.HalfEven, 0, tempomap.ErrInvalidArgument, duration.ErrUnset},
		{"to unset", []tempomap.PositionInterval{{Map: valid.Map, From: valid.From}}, 6, rounding.HalfEven, 0, tempomap.ErrInvalidArgument, duration.ErrUnset},
		{"reversed", []tempomap.PositionInterval{interval16(valid.Map, pos(1, 1), pos(0, 1))}, 6, rounding.HalfEven, 0, tempomap.ErrInvalidArgument, nil},
		{"first invalid index", []tempomap.PositionInterval{valid, {}, measured}, 6, rounding.HalfEven, 1, tempomap.ErrUnset, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, e := tempomap.SumIntervals(tc.input, tc.places, tc.mode)
			assert.False(t, got.IsSet())
			require.Error(t, e)
			assert.ErrorIs(t, e, tc.own)
			if tc.cause != nil {
				assert.ErrorIs(t, e, tc.cause)
			}
			detail, ok := errors.AsType[*tempomap.IntervalError](e)
			if tc.index < 0 {
				assert.False(t, ok)
			} else {
				require.True(t, ok)
				assert.Equal(t, tc.index, detail.Index)
				require.NotNil(t, detail.Err)
			}
			panicValue := recoveredInterval16(func() { tempomap.MustSumIntervals(tc.input, tc.places, tc.mode) })
			pe, ok := panicValue.(error)
			require.True(t, ok)
			assert.ErrorIs(t, pe, tc.own)
		})
	}
	var nilErr *tempomap.IntervalError
	assert.NotPanics(t, func() { _ = nilErr.Error() })
	assert.Nil(t, nilErr.Unwrap())
	zero := &tempomap.IntervalError{}
	assert.Nil(t, zero.Unwrap())
	assert.NotPanics(t, func() { _ = zero.Error() })
}
func recoveredInterval16(f func()) (v any) { defer func() { v = recover() }(); f(); return nil }
func TestSumIntervals16FinalRangeAndOwnership(t *testing.T) {
	t.Parallel()
	// Each term is representable, but their final exact sum is not.
	huge := interval16(tempomap.MustNew(quarter(240)), pos(0, 1), duration.MustParsePosition(fraction.MaxComponentBig().String()+"/1"))
	got, e := tempomap.SumIntervals([]tempomap.PositionInterval{huge, huge}, 0, rounding.HalfEven)
	assert.False(t, got.IsSet())
	assert.ErrorIs(t, e, tempomap.ErrOutOfRange)
	assert.ErrorIs(t, e, fraction.ErrOutOfRange)
	_, indexed := errors.AsType[*tempomap.IntervalError](e)
	assert.False(t, indexed)
	got, e = tempomap.SumIntervals([]tempomap.PositionInterval{interval16(interval16Ramp(120, 60), pos(0, 1), pos(1, 1))}, 1000, rounding.HalfEven)
	assert.False(t, got.IsSet())
	assert.ErrorIs(t, e, tempomap.ErrOutOfRange)
	_, indexed = errors.AsType[*tempomap.IntervalError](e)
	assert.False(t, indexed)
	input := []tempomap.PositionInterval{interval16(tempomap.MustNew(quarter(120)), pos(0, 1), pos(1, 1))}
	before := input[0]
	result := tempomap.MustSumIntervals(input, 6, rounding.HalfEven)
	assert.True(t, before.Map.Equal(input[0].Map))
	assert.True(t, before.From.Equal(input[0].From))
	assert.True(t, before.To.Equal(input[0].To))
	input[0] = tempomap.PositionInterval{}
	checkSecondsResult(t, result, "2/1", false, 0, "0/1")
}
func TestSumIntervals16ConcurrentReads(t *testing.T) {
	t.Parallel()
	input := []tempomap.PositionInterval{interval16(interval16Ramp(120, 60), pos(0, 1), pos(1, 1))}
	errs := make(chan error, 16)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			v, e := tempomap.SumIntervals(input, 6, rounding.HalfEven)
			if e != nil {
				errs <- e
				return
			}
			if !v.MustValue().Equal(sec(2772589, 1000000)) {
				errs <- fmt.Errorf("unexpected independent ramp value")
			}
		})
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		assert.NoError(t, e)
	}
}
func BenchmarkSumIntervals16(b *testing.B) {
	for _, kind := range []string{"constant", "gradual"} {
		for _, size := range []int{1, 16, 128} {
			b.Run(fmt.Sprintf("%s/%d", kind, size), func(b *testing.B) {
				m := tempomap.MustNew(quarter(120))
				if kind == "gradual" {
					m = interval16Ramp(120, 60)
				}
				input := make([]tempomap.PositionInterval, size)
				for i := range input {
					input[i] = interval16(m, pos(0, 1), pos(1, 1))
				}
				b.ReportAllocs()
				for b.Loop() {
					_, e := tempomap.SumIntervals(input, 6, rounding.HalfEven)
					if e != nil {
						b.Fatal(e)
					}
				}
			})
		}
	}
}
func ExampleSumIntervals() {
	m := tempomap.MustNew(quarter(120))
	v, e := tempomap.SumIntervals([]tempomap.PositionInterval{{Map: m, From: pos(0, 1), To: pos(1, 1)}}, 6, rounding.HalfEven)
	fmt.Println(v.MustValue(), e)
	_, e = tempomap.SumIntervals([]tempomap.PositionInterval{{}}, 6, rounding.HalfEven)
	detail, ok := errors.AsType[*tempomap.IntervalError](e)
	fmt.Println(ok, detail.Index, errors.Is(e, tempomap.ErrUnset))
	// Output:
	// 2/1 <nil>
	// true 0 true
}

func TestSumIntervals16ExactReductionAndZeroPlaces(t *testing.T) {
	t.Parallel()
	m := tempomap.MustNew(quarter(480))
	maximum := fraction.MaxComponentBig().String()
	tiny := duration.MustParsePosition("1/" + maximum)
	rest := duration.MustPositionFromFraction(fraction.FromInt(1).MustSub(tiny.MustFraction()))
	v, e := tempomap.SumIntervals([]tempomap.PositionInterval{interval16(m, pos(0, 1), tiny), interval16(m, pos(0, 1), rest)}, 1000, rounding.HalfEven)
	require.NoError(t, e)
	// Each exact time has denominator 2*M, outside Fraction's range. Only
	// the final rational sum may be converted: 1/(2*M)+(M-1)/(2*M)=1/2.
	checkSecondsResult(t, v, "1/2", false, 0, "0/1")
	for _, tc := range []struct {
		mode        rounding.Mode
		want, bound string
	}{{rounding.Down, "2/1", "1/1"}, {rounding.Up, "3/1", "1/1"}, {rounding.HalfEven, "3/1", "1/2"}} {
		v, e := tempomap.SumIntervals([]tempomap.PositionInterval{interval16(interval16Ramp(120, 60), pos(0, 1), pos(1, 1))}, 0, tc.mode)
		require.NoError(t, e)
		checkSecondsResult(t, v, tc.want, true, 0, tc.bound)
	}
}
