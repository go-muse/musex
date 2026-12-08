package tempomap

import (
	"fmt"

	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/duration"
)

// PositionInterval selects one interval of an immutable positional map.
type PositionInterval struct {
	Map      Map
	From, To duration.Position
}

// IntervalError identifies the first invalid interval in an ordered request.
type IntervalError struct {
	Index int
	Err   error
}

func (e *IntervalError) Error() string {
	if e == nil {
		return "invalid tempo interval"
	}
	return fmt.Sprintf("tempo interval %d: %v", e.Index, e.Err)
}
func (e *IntervalError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// SumIntervals sums symbolic interval times before rounding the total once.
// It neither retains nor changes intervals; concurrent immutable reads are safe.
func SumIntervals(intervals []PositionInterval, places int, mode rounding.Mode) (SecondsResult, error) {
	const op = "SumIntervals"
	if err := checkPrecision(op, places, mode); err != nil {
		return SecondsResult{}, err
	}
	total := zeroLogForm()
	approximate := false
	for i, v := range intervals {
		var err error
		switch {
		case !v.Map.IsSet():
			err = simpleError(ErrUnset, op, "map")
		case v.Map.addressing != PositionAddressing:
			err = simpleError(ErrInvalidArgument, op, "positional map required")
		case !v.From.IsSet():
			err = dependencyArgumentError(op, duration.ErrUnset)
		case !v.To.IsSet():
			err = dependencyArgumentError(op, duration.ErrUnset)
		case v.From.Compare(v.To) > 0:
			err = simpleError(ErrInvalidArgument, op, "from follows to")
		}
		if err != nil {
			return SecondsResult{}, &IntervalError{Index: i, Err: err}
		}
		form, approx, err := v.Map.betweenForm(op, MustAt(v.From), MustAt(v.To), func() error { return nil }, nil)
		if err != nil {
			return SecondsResult{}, &IntervalError{Index: i, Err: err}
		}
		total.constant.Add(total.constant, form.constant)
		total.terms = append(total.terms, form.terms...)
		approximate = approximate || approx
	}
	return secondsResultFromLogForm(op, total, approximate, places, mode)
}

// MustSumIntervals is SumIntervals with a panic on error.
func MustSumIntervals(intervals []PositionInterval, places int, mode rounding.Mode) SecondsResult {
	return must(SumIntervals(intervals, places, mode))
}
