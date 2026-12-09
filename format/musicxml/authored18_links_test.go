package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func authored18Word(typ, text string) string {
	return `<syllabic>` + typ + `</syllabic><text>` + text + `</text>`
}
func authored18Extend(typ string) string { return `<extend type="` + typ + `"/>` }

func TestAuthored18PositiveLyricRelationsAcrossMeasuresAndStaves(t *testing.T) {
	t.Parallel()
	line := ` number="1" name="verse"`
	f := onePart(
		authored18Bar("9", attributes(`<staves>2</staves>`),
			authored18Note("a", "1", "1", authored18Lyric(line, authored18Word("begin", "hal")+authored18Extend("start"))+authored18Lyric(` number="2"`, authored18Word("single", "other"))),
			authored18Note("b", "1", "2", authored18Lyric(line, authored18Word("middle", "le")+authored18Extend("continue")))),
		authored18Bar("9", authored18Note("c", "1", "2", authored18Lyric(line, authored18Word("end", "lu")+authored18Extend("stop")))))
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := authored18Read(t, f, tw)
			word := authored18Links(d, "lyric-word")
			require.Len(t, word, 2)
			var chain musicxml.AuthoredLink
			for _, v := range word {
				if len(v.Markers) == 3 {
					chain = v
				}
			}
			require.Len(t, chain.Markers, 3)
			var syllables, markers, extends []score.StructureID
			for _, note := range []string{"a", "b", "c"} {
				l := authored18LyricFor(t, r.Notation, d, note, 0)
				syllables = append(syllables, l.Syllables[0].Key)
				markers = append(markers, l.Syllables[0].Syllabic)
				extends = append(extends, authored18Child(t, r.Notation, l.Node, "extend", 0))
			}
			assert.Equal(t, syllables, chain.Members)
			assert.Equal(t, markers, chain.Markers)
			assert.Equal(t, markers[0], chain.Start)
			assert.Equal(t, markers[2], chain.Stop)
			assert.Equal(t, markers[0], chain.Key)
			assert.Equal(t, &musicxml.AuthoredLine{Number: new("1"), Name: new("verse")}, chain.Line)
			tempo16Resolved(t, chain.Reading)
			require.NotNil(t, chain.Scope)
			assert.Equal(t, notationID(t, r.Notation, "P1"), chain.Scope.Part)
			assert.NotZero(t, chain.Scope.Voice)
			assert.Zero(t, chain.Scope.Staff, "lyric profile intentionally crosses staff")
			melisma := authored18Links(d, "lyric-extend")
			require.Len(t, melisma, 1)
			assert.Equal(t, extends, melisma[0].Markers)
			assert.Equal(t, extends, melisma[0].Members)
			assert.Equal(t, chain.Scope, melisma[0].Scope)
			tempo16Resolved(t, melisma[0].Reading)
		})
	}
}

func TestAuthored18ExtendOnlyStopAndAbsentLinePair(t *testing.T) {
	t.Parallel()
	start := authored18Note("a", "1", "1", `<lyric><text>I</text><extend type="start"/></lyric>`)
	start.step = "F"
	stop := authored18Note("b", "1", "1", `<lyric><extend type="stop"/></lyric>`)
	stop.octave = "5"
	r, d := authored18Read(t, onePart(authored18Bar("1",
		start, stop)), false)
	links := authored18Links(d, "lyric-extend")
	require.Len(t, links, 1)
	l := links[0]
	tempo16Resolved(t, l.Reading)
	assert.Equal(t, &musicxml.AuthoredLine{}, l.Line)
	assert.Len(t, l.Members, 2)
	assert.Empty(t, authored18LyricFor(t, r.Notation, d, "b", 0).Syllables)
	assert.NotZero(t, l.Start)
	assert.NotZero(t, l.Stop)
}

func TestAuthored18IncompleteAndAmbiguousLyricRecovery(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		markers     []string
		resolution  score.StructureResolution
		reason      string
		start, stop bool
	}{
		{"start only", []string{`<extend type="start"/>`}, score.ResolutionMissing, "authored-link-end-missing", true, false},
		{"stop only", []string{`<extend type="stop"/>`}, score.ResolutionMissing, "authored-link-start-missing", false, true},
		{"continue only", []string{`<extend type="continue"/>`}, score.ResolutionMissing, "authored-link-start-missing", false, false},
		{"type absent", []string{`<extend/>`}, score.ResolutionUnavailable, "authored-link-type-unavailable", false, false},
		{"repeated start", []string{authored18Extend("start"), authored18Extend("start"), authored18Extend("stop")}, score.ResolutionAmbiguous, "authored-link-ambiguous", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var items []any
			for i, m := range tc.markers {
				items = append(items, authored18Note(fmt.Sprintf("n%d", i), "1", "1", authored18Lyric(` number="1"`, m)))
			}
			r, d := authored18Read(t, onePart(authored18Bar("1", items...)), false)
			ls := authored18Links(d, "lyric-extend")
			require.Len(t, ls, 1)
			l := ls[0]
			perf17Status(t, l.Reading, tc.resolution, tc.reason)
			assert.Equal(t, tc.start, l.Start != 0)
			assert.Equal(t, tc.stop, l.Stop != 0)
			assert.Len(t, l.Markers, len(tc.markers))
			assert.Equal(t, l.Markers, l.Members)
			assert.Equal(t, notationID(t, r.Notation, "P1"), l.Part)
			require.NotNil(t, l.Scope, "known scope survives incomplete or ambiguous relation")
			assert.NotZero(t, l.Scope.Voice)
			assert.Zero(t, l.Scope.Staff)
		})
	}
	// An ambiguous block closes at stop; the subsequent clean chain recovers.
	var items []any
	for i, typ := range []string{"start", "start", "stop", "start", "stop"} {
		items = append(items, authored18Note(fmt.Sprintf("n%d", i), "1", "1", authored18Lyric(` number="1"`, authored18Extend(typ))+authored18Lyric(` number="2"`, authored18Word("single", "independent"))))
	}
	_, d := authored18Read(t, onePart(authored18Bar("1", items...)), false)
	ls := authored18Links(d, "lyric-extend")
	require.Len(t, ls, 2)
	perf17Status(t, ls[0].Reading, score.ResolutionAmbiguous, "authored-link-ambiguous")
	assert.Len(t, ls[0].Markers, 3)
	tempo16Resolved(t, ls[1].Reading)
	assert.Len(t, ls[1].Markers, 2)
	for _, w := range authored18Links(d, "lyric-word") {
		tempo16Resolved(t, w.Reading)
	}
}

func TestAuthored18CompetingSameLineAndMusicalOrder(t *testing.T) {
	t.Parallel()
	// The stop occurs earlier in XML, after backup, but later in musical time.
	f := onePart(authored18Bar("1",
		`<forward><duration>4</duration></forward>`,
		authored18Note("late", "1", "1", authored18Lyric(` number="1"`, authored18Extend("stop"))),
		`<backup><duration>8</duration></backup>`,
		authored18Note("early", "1", "1", authored18Lyric(` number="1"`, authored18Extend("start")))))
	r, d := authored18Read(t, f, false)
	ls := authored18Links(d, "lyric-extend")
	require.Len(t, ls, 1)
	tempo16Resolved(t, ls[0].Reading)
	early := authored18Child(t, r.Notation, authored18LyricFor(t, r.Notation, d, "early", 0).Node, "extend", 0)
	late := authored18Child(t, r.Notation, authored18LyricFor(t, r.Notation, d, "late", 0).Node, "extend", 0)
	assert.Equal(t, []score.StructureID{early, late}, ls[0].Markers)
	assert.Equal(t, late, ls[0].Key, "key is first marker in source order")
	assert.Equal(t, early, ls[0].Start)
	assert.Equal(t, late, ls[0].Stop)
	_, ambiguous := authored18Read(t, onePart(authored18Bar("1",
		authored18Note("a", "1", "1", authored18Lyric(` number="1"`, authored18Extend("start"))+authored18Lyric(` number="1"`, authored18Extend("start"))),
		authored18Note("b", "1", "1", authored18Lyric(` number="1"`, authored18Extend("stop"))))), false)
	groups := authored18Links(ambiguous, "lyric-extend")
	require.Len(t, groups, 1)
	perf17Status(t, groups[0].Reading, score.ResolutionAmbiguous, "authored-link-ambiguous")
	assert.Zero(t, groups[0].Start)
	assert.Zero(t, groups[0].Stop)
	assert.Len(t, groups[0].Markers, 3)
}

func TestAuthored18UnknownScopeCannotBecomeWide(t *testing.T) {
	t.Parallel()
	f := onePart(authored18Bar("1", attributes(`<staves>2</staves>`),
		authored18Note("a", "1", "1", authored18Lyric(` number="1"`, authored18Extend("start"))),
		authored18Note("unknown", "", "0", authored18Lyric(` number="1"`, authored18Extend("continue"))).asGrace(`<grace/>`).withoutType(),
		authored18Note("b", "1", "1", authored18Lyric(` number="1"`, authored18Extend("stop"))),
		authored18Note("v2", "2", "2", authored18Lyric(` number="other"`, authored18Word("single", "safe")))))
	r, d := authored18Read(t, f, false)
	unknownLyric := authored18LyricFor(t, r.Notation, d, "unknown", 0)
	marker := authored18Child(t, r.Notation, unknownLyric.Node, "extend", 0)
	knownStart := authored18Child(t, r.Notation, authored18LyricFor(t, r.Notation, d, "a", 0).Node, "extend", 0)
	var unknown, blocked *musicxml.AuthoredLink
	for _, v := range authored18Links(d, "lyric-extend") {
		v := v
		for _, id := range v.Markers {
			if id == marker {
				unknown = &v
			}
			if id == knownStart {
				blocked = &v
			}
		}
	}
	require.NotNil(t, unknown)
	assert.Nil(t, unknown.Scope)
	assert.Equal(t, notationID(t, r.Notation, "P1"), unknown.Part)
	assert.NotEqual(t, score.ResolutionResolved, unknown.Reading.Resolution)
	require.NotNil(t, blocked)
	perf17Status(t, unknown.Reading, score.ResolutionUnavailable, "authored-link-scope-unavailable")
	perf17Status(t, blocked.Reading, score.ResolutionUnavailable, "authored-link-scope-unavailable")
	assert.Equal(t, []score.StructureID{unknown.Key}, blocked.CandidateKeys)
	require.NotNil(t, blocked.Scope)
	startOccurrence := authored18Decl(t, r.Notation, knownStart).Occurrence
	assert.Equal(t, &score.StructureScope{Part: startOccurrence.Part, Voice: startOccurrence.Voice.Target}, blocked.Scope, "candidate with unknown voice does not widen the known chain")
	words := authored18Links(d, "lyric-word")
	require.Len(t, words, 1)
	tempo16Resolved(t, words[0].Reading)
}

func TestAuthored18OtherNotationPartitionsAndIncompleteEndpoints(t *testing.T) {
	t.Parallel()
	note := func(id, body, voice, staff string) xnote {
		return authored18Note(id, voice, staff, "").withNotations(body)
	}
	f := onePart(authored18Bar("1", attributes(`<staves>2</staves>`),
		note("a", `<other-notation type="single">single</other-notation><other-notation type="start">open</other-notation><other-notation type="start" number="2">two</other-notation>`, "1", "1"),
		note("b", `<other-notation type="stop" number="1">close</other-notation><other-notation type="stop" number="2">two</other-notation>`, "1", "1"),
		note("c", `<other-notation type="stop" number="3">orphan</other-notation>`, "2", "2")))
	r, d := authored18Read(t, f, false)
	ls := authored18Links(d, "other-notation")
	require.Len(t, ls, 4)
	resolved, orphan := 0, 0
	for _, l := range ls {
		require.NotNil(t, l.Number)
		require.NotNil(t, l.Scope)
		assert.NotZero(t, l.Scope.Part)
		assert.NotZero(t, l.Scope.Voice)
		assert.NotZero(t, l.Scope.Staff)
		if *l.Number == 3 {
			orphan++
			assert.Zero(t, l.Start)
			assert.Equal(t, l.Markers[0], l.Stop)
			perf17Status(t, l.Reading, score.ResolutionMissing, "authored-link-start-missing")
		} else {
			resolved++
			tempo16Resolved(t, l.Reading)
			assert.Equal(t, l.Markers[0], l.Start)
			assert.Equal(t, l.Markers[len(l.Markers)-1], l.Stop)
		}
	}
	assert.Equal(t, 3, resolved)
	assert.Equal(t, 1, orphan)
	on := authored18Kinds(d, "other-notation")
	require.Len(t, on, 6)
	assert.Nil(t, authored18Field(t, on[1], "@number").Raw)
	assert.NotNil(t, authored18Field(t, on[3], "@number").Raw)
	_ = r
}
