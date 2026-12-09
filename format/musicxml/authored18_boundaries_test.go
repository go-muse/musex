package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthored18WordIncompleteCollisionAndSingleRecovery(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		types       []string
		resolution  score.StructureResolution
		reason      string
		start, stop bool
	}{
		{"middle only", []string{"middle"}, score.ResolutionMissing, "authored-link-start-missing", false, false},
		{"end only", []string{"end"}, score.ResolutionMissing, "authored-link-start-missing", false, true},
		{"begin only", []string{"begin"}, score.ResolutionMissing, "authored-link-end-missing", true, false},
		{"single", []string{"single"}, score.ResolutionResolved, "", true, true},
		{"single inside open", []string{"begin", "single", "end"}, score.ResolutionAmbiguous, "authored-link-ambiguous", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var items []any
			for i, typ := range tc.types {
				items = append(items, authored18Note(fmt.Sprintf("n%d", i), "1", "1", authored18Lyric(` number="1"`, authored18Word(typ, "same"))))
			}
			_, d := authored18Read(t, onePart(authored18Bar("1", items...)), false)
			ls := authored18Links(d, "lyric-word")
			require.Len(t, ls, 1)
			l := ls[0]
			perf17Status(t, l.Reading, tc.resolution, tc.reason)
			assert.Equal(t, tc.start, l.Start != 0)
			assert.Equal(t, tc.stop, l.Stop != 0)
			assert.Len(t, l.Members, len(tc.types))
			require.NotNil(t, l.Scope)
			assert.Equal(t, &musicxml.AuthoredLine{Number: new("1")}, l.Line)
		})
	}
}

func TestAuthored18SameTimeAndDistinctSelectors(t *testing.T) {
	t.Parallel()
	// Same-position ordering is source order, not a reason to discard a pair.
	f := onePart(authored18Bar("1",
		authored18Note("a", "1", "1", authored18Lyric(` number="01"`, authored18Extend("start"))),
		authored18Note("b", "1", "1", authored18Lyric(` number="01"`, authored18Extend("stop"))).withChord(),
		authored18Note("c", "1", "1", authored18Lyric(` number="1"`, authored18Extend("stop")))))
	_, d := authored18Read(t, f, false)
	ls := authored18Links(d, "lyric-extend")
	require.Len(t, ls, 2)
	tempo16Resolved(t, ls[0].Reading)
	assert.Len(t, ls[0].Markers, 2)
	perf17Status(t, ls[1].Reading, score.ResolutionMissing, "authored-link-start-missing")
	assert.Equal(t, new("01"), ls[0].Line.Number)
	assert.Equal(t, new("1"), ls[1].Line.Number)
}

func TestAuthored18OtherNotationCollisionAndUncertainStaff(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, second string
		staff        string
		reason       string
	}{
		{"repeated start", `<other-notation type="start"/>`, "1", "authored-link-ambiguous"},
		{"unknown staff", `<other-notation type="stop"/>`, "0", "authored-link-scope-unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := authored18Read(t, onePart(authored18Bar("1", attributes(`<staves>2</staves>`),
				authored18Note("a", "1", "1", "").withNotations(`<other-notation type="start">x</other-notation>`),
				authored18Note("b", "1", tc.staff, "").withNotations(tc.second),
				authored18Note("c", "1", "1", "").withNotations(`<other-notation type="stop">x</other-notation>`))), false)
			ls := authored18Links(d, "other-notation")
			require.NotEmpty(t, ls)
			found := false
			for _, l := range ls {
				assert.NotEqual(t, score.ResolutionResolved, l.Reading.Resolution)
				if l.Reading.Reason == tc.reason {
					found = true
				}
				if tc.name == "unknown staff" && len(l.Markers) == 1 {
					assert.Nil(t, l.Scope)
				}
			}
			assert.True(t, found)
		})
	}
}

func TestAuthored18PrefixVisitWorksWithoutCompleteRouteOrClock(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), authored18Note("a", "1", "1", `<lyric><text>first</text></lyric>`)),
		form15Bar("2", authored18Note("b", "1", "1", `<lyric><text>second</text></lyric>`), form15Backward(` times="8"`)))
	r, _ := authored18Read(t, f, false)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 1}})
	local := form15Local(t, pd)
	assert.False(t, local.Complete)
	require.NotEmpty(t, local.Notes)
	v, err := p.AuthoredForVisit(local.Notes[0].ID)
	require.NoError(t, err)
	assert.Equal(t, notationID(t, r.Notation, "a"), v.Note)
	require.NotEmpty(t, v.Applications)
	for _, a := range v.Applications {
		assert.Equal(t, new(true), a.Active)
	}
}

func TestAuthored18ConditionalPrintUnknownAndExplicitRecovery(t *testing.T) {
	t.Parallel()
	_, d := authored18Read(t, onePart(authored18Bar("1", `<figured-bass print-object="unknown" print-dot="yes"><figure><figure-number>7</figure-number></figure></figured-bass>`, authored18Note("n", "1", "1", ""))), false)
	decl := authored18Only(t, d, "figured-bass")
	authored18Flag(t, authored18Field(t, decl, "@print-dot"), true, "explicit")
	lyric := authored18Field(t, decl, "@print-lyric")
	assert.Nil(t, lyric.Raw)
	assert.Nil(t, lyric.Value)
	assert.Equal(t, "unavailable", lyric.Basis)
	assert.Equal(t, "authored-token-unknown", lyric.Reading.Reason)
	assert.Equal(t, []musicxml.AuthoredEvidence{{Node: decl.Node, Field: "@print-object"}}, lyric.From)
	authored18Flag(t, authored18Field(t, decl, "@print-spacing"), true, "text-default")
}
