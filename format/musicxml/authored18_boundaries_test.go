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

func TestAuthored18KnownVoiceAndStaffPartitionsStayIndependent(t *testing.T) {
	t.Parallel()
	// An unknown staff in V1 may block S1, but cannot contaminate V2/S2
	// even though every other-notation has the same effective Number=1.
	f := onePart(authored18Bar("1", attributes(`<staves>2</staves>`),
		authored18Note("a", "1", "1", "").withNotations(`<other-notation type="start"/>`),
		authored18Note("u", "1", "0", "").withNotations(`<other-notation type="stop"/>`),
		authored18Note("b", "1", "1", "").withNotations(`<other-notation type="stop"/>`),
		authored18Note("c", "2", "2", "").withNotations(`<other-notation type="start"/>`),
		authored18Note("d", "2", "2", "").withNotations(`<other-notation type="stop"/>`)))
	r, data := authored18Read(t, f, false)
	markers := authored18Kinds(data, "other-notation")
	require.Len(t, markers, 5)
	links := authored18Links(data, "other-notation")
	require.Len(t, links, 3)
	assert.Equal(t, []score.StructureID{markers[0].Node, markers[2].Node}, links[0].Markers)
	assert.Equal(t, []score.StructureID{markers[1].Node}, links[1].Markers)
	assert.Equal(t, []score.StructureID{markers[3].Node, markers[4].Node}, links[2].Markers)
	assert.Nil(t, links[1].Scope)
	perf17Status(t, links[0].Reading, score.ResolutionUnavailable, "authored-link-scope-unavailable")
	perf17Status(t, links[1].Reading, score.ResolutionUnavailable, "authored-link-scope-unavailable")
	assert.Equal(t, []score.StructureID{links[1].Key}, links[0].CandidateKeys)
	for _, i := range []int{0, 2} {
		require.NotNil(t, links[i].Scope)
		markerIndex := 0
		if i == 2 {
			markerIndex = 3
		}
		occ := markers[markerIndex].Occurrence
		assert.Equal(t, &score.StructureScope{Part: occ.Part, Voice: occ.Voice.Target, Staff: occ.Staff.Target}, links[i].Scope)
		assert.Equal(t, new(uint64(1)), links[i].Number)
	}
	tempo16Resolved(t, links[2].Reading)
	assert.Empty(t, links[2].CandidateKeys)
	assert.Equal(t, notationID(t, r.Notation, "P1"), links[0].Scope.Part)
	// A collision in one known voice also cannot break the same lyric Line
	// in a different known voice. Staff intentionally does not partition lyrics.
	_, lyrics := authored18Read(t, onePart(authored18Bar("1", attributes(`<staves>2</staves>`),
		authored18Note("a", "1", "1", `<lyric number="1"><extend type="start"/></lyric>`),
		authored18Note("b", "1", "1", `<lyric number="1"><extend type="start"/></lyric>`),
		authored18Note("c", "1", "1", `<lyric number="1"><extend type="stop"/></lyric>`),
		authored18Note("d", "2", "2", `<lyric number="1"><extend type="start"/></lyric>`),
		authored18Note("e", "2", "2", `<lyric number="1"><extend type="stop"/></lyric>`))), false)
	ls := authored18Links(lyrics, "lyric-extend")
	require.Len(t, ls, 2)
	perf17Status(t, ls[0].Reading, score.ResolutionAmbiguous, "authored-link-ambiguous")
	tempo16Resolved(t, ls[1].Reading)
	assert.Equal(t, ls[0].Line, ls[1].Line)
	require.NotNil(t, ls[0].Scope)
	require.NotNil(t, ls[1].Scope)
	assert.NotEqual(t, ls[0].Scope.Voice, ls[1].Scope.Voice)
}

func TestAuthored18ManyCollisionsRecoverWithoutPairMultiplication(t *testing.T) {
	t.Parallel()
	const blocks = 32
	var bars []xmeasure
	for i := range blocks {
		var notes []any
		for j, typ := range []string{"start", "start", "stop", "start", "stop"} {
			notes = append(notes, authored18Note(fmt.Sprintf("n-%d-%d", i, j), "1", "1",
				authored18Lyric(` number="1"`, authored18Extend(typ))+authored18Lyric(` number="2"`, authored18Word("single", "safe"))))
		}
		bars = append(bars, meas(fmt.Sprint(i+1), append([]any{attributes(divisions("4"), timeSig("5", "4"))}, notes...)...))
	}
	r, d := authored18Read(t, onePart(bars...), false)
	authored18Identity(t, r.Notation, d)
	assert.Len(t, d.Lyrics, blocks*10)
	assert.Len(t, authored18Kinds(d, "extend"), blocks*5)
	assert.Len(t, authored18Kinds(d, "syllabic"), blocks*5)
	assert.Len(t, d.Declarations, blocks*25)
	assert.Len(t, d.Links, blocks*7)
	ls := authored18Links(d, "lyric-extend")
	require.Len(t, ls, blocks*2)
	markers := authored18Kinds(d, "extend")
	seen := map[score.StructureID]int{}
	for i, l := range ls {
		start := i / 2 * 5
		end := start + 3
		if i%2 == 1 {
			start += 3
			end += 2
		}
		var want []score.StructureID
		for _, m := range markers[start:end] {
			want = append(want, m.Node)
		}
		assert.Equal(t, want, l.Markers)
		assert.Equal(t, want, l.Members)
		assert.Equal(t, want[0], l.Key)
		assert.Empty(t, l.CandidateKeys)
		require.NotNil(t, l.Scope)
		if i%2 == 0 {
			perf17Status(t, l.Reading, score.ResolutionAmbiguous, "authored-link-ambiguous")
			assert.Zero(t, l.Start)
			assert.Zero(t, l.Stop)
		} else {
			tempo16Resolved(t, l.Reading)
			assert.Equal(t, want[0], l.Start)
			assert.Equal(t, want[1], l.Stop)
		}
		for _, m := range l.Markers {
			seen[m]++
		}
	}
	assert.Len(t, seen, blocks*5)
	for _, count := range seen {
		assert.Equal(t, 1, count, "one primary Link per own marker")
	}
	words := authored18Links(d, "lyric-word")
	require.Len(t, words, blocks*5)
	syllabics := authored18Kinds(d, "syllabic")
	for i, l := range words {
		tempo16Resolved(t, l.Reading)
		assert.Equal(t, []score.StructureID{syllabics[i].Node}, l.Markers)
		assert.Equal(t, syllabics[i].Node, l.Key)
		assert.Empty(t, l.CandidateKeys)
	}
}
