package tendency_test

import (
	"math"
	"testing"

	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/problemsolving/modal/tendency"

	"github.com/stretchr/testify/require"
)

var (
	coordinateMovementSink   tendency.Movement
	coordinateResolutionSink tendency.IntervalResolutions
	coordinateCheckSink      tendency.CheckResult
	coordinateErrSink        error
)

func fixtureMode(tb testing.TB, name string) mode.Mode {
	tb.Helper()
	for _, fixture := range coordinateFixtures(tb) {
		if fixture.name == name {
			return fixture.m
		}
	}
	require.FailNow(tb, "unknown fixture", name)
	return mode.Mode{}
}

// BenchmarkTendencyCoordinates measures the exact place coordinates and
// interval resolution on a typical input (the built-in Ionian mode and the AM
// interval scheme) and on a heavy one (denominators near 2¹⁶, cycles near
// math.MaxInt/7 and sizes near interval.MaxSize).
func BenchmarkTendencyCoordinates(b *testing.B) {
	fractional := fixtureMode(b, "fractional degrees")
	am := built(tendency.AMIntervalResolution)
	custom, err := tendency.New(intervalDefinition(resolutionRows()))
	require.NoError(b, err)

	betweenCases := []struct {
		name     string
		m        mode.Mode
		from, to tendency.Place
	}{
		{"typical", ionian(), place(2, 0), place(6, 1)},
		// The letter distance is math.MaxInt−10, and the fractional
		// deviations cancel.
		{"heavy", fractional, place(2, -(math.MaxInt / 14)), place(6, math.MaxInt/14-1)},
	}
	for _, bc := range betweenCases {
		b.Run("Between/"+bc.name, func(b *testing.B) {
			_, err := tendency.Between(bc.m, bc.from, bc.to)
			require.NoError(b, err)
			for b.Loop() {
				coordinateMovementSink, coordinateErrSink = tendency.Between(bc.m, bc.from, bc.to)
			}
		})
	}

	validateCases := []struct {
		name string
		m    mode.Mode
		p    tendency.Place
	}{
		{"typical", ionian(), place(5, 1)},
		{"heavy", fractional, place(4, math.MaxInt/7-1)},
	}
	for _, bc := range validateCases {
		b.Run("ValidatePlace/"+bc.name, func(b *testing.B) {
			require.NoError(b, tendency.ValidatePlace(bc.m, bc.p))
			for b.Loop() {
				coordinateErrSink = tendency.ValidatePlace(bc.m, bc.p)
			}
		})
	}

	intervalCases := []struct {
		name   string
		s      *tendency.Scheme
		source interval.Interval
		moves  tendency.Motions
	}{
		{"typical", am, iv("m2"), tendency.Motions{First: iv("M2").MustDown(), Second: iv("P1")}},
		{"heavy", custom, fractionalFifth, tendency.Motions{First: secondPlusP, Second: secondPlusQ}},
		{"heavy widest", custom, widestInterval, tendency.Motions{First: iv("M2"), Second: iv("M2")}},
	}
	for _, bc := range intervalCases {
		b.Run("ResolveInterval/"+bc.name, func(b *testing.B) {
			_, err := bc.s.ResolveInterval(bc.source)
			require.NoError(b, err)
			for b.Loop() {
				coordinateResolutionSink, coordinateErrSink = bc.s.ResolveInterval(bc.source)
			}
		})
		b.Run("CheckInterval/"+bc.name, func(b *testing.B) {
			check, err := bc.s.CheckInterval(bc.source, bc.moves)
			require.NoError(b, err)
			require.Equal(b, tendency.Allowed, check.Decision)
			for b.Loop() {
				coordinateCheckSink, coordinateErrSink = bc.s.CheckInterval(bc.source, bc.moves)
			}
		})
	}
}
