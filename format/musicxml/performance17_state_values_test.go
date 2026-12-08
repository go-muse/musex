package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func perf17AllStateFixture() xdoc {
	return onePart(
		form15Bar("1", form15Forward(), `<sound dynamics="50" pizzicato="yes" damper-pedal="yes" soft-pedal="50" sostenuto-pedal="no" pan="-90" elevation="30"><play><ipa>ɑ</ipa><mute>cup</mute><semi-pitched>high</semi-pitched></play><swing><first>2</first><second>1</second></swing></sound><listening><sync type="tempo" latency="25"/></listening>`, form15Note("a")),
		form15Bar("2", `<sound dynamics="100" pizzicato="no" damper-pedal="no" soft-pedal="0" sostenuto-pedal="yes" pan="90" elevation="-30"><play><ipa>i</ipa><mute>off</mute><semi-pitched>low</semi-pitched></play><swing><first>3</first><second>1</second></swing></sound><listening><sync type="event" latency="0"/></listening>`, form15Note("b"), form15Backward(` times="2"`)))
}
func perf17ExpectedSlots(t *testing.T, d musicxml.PerformanceNotationData, index int) []musicxml.PlaybackSlot {
	t.Helper()
	sound := perf17Kinds(d, "sound")[index].Node
	number := func(n int, unit string) *musicxml.PerformanceValue {
		return &musicxml.PerformanceValue{Kind: "number", Number: new(fraction.MustNew(n, 1)), Unit: unit}
	}
	values := []*musicxml.PerformanceValue{number([]int{45, 90}[index], "midi1-velocity"), {Kind: "flag", Flag: new(index == 0)}, number([]int{100, 0}[index], "percent"), number([]int{50, 0}[index], "percent"), number([]int{0, 100}[index], "percent"), number([]int{-90, 90}[index], "degrees"), number([]int{30, -30}[index], "degrees"), {Kind: "swing", Swing: &musicxml.SwingDeclaration{Form: "ratio", First: new(fraction.MustNew([]int{2, 3}[index], 1)), Second: new(fraction.MustNew(1, 1)), Type: "eighth"}}, {Kind: "text", Text: []string{"ɑ", "i"}[index]}, {Kind: "token", Text: []string{"cup", "off"}[index]}, {Kind: "token", Text: []string{"high", "low"}[index]}, {Kind: "token", Text: []string{"tempo", "event"}[index]}}
	var out []musicxml.PlaybackSlot
	for i, name := range perf17Parameters {
		node, field := sound, "@"+name
		switch name {
		case "swing":
			node = perf17Kinds(d, "swing")[index].Node
			field = "$swing"
		case "play.ipa":
			node = perf17Kinds(d, "ipa")[index].Node
			field = "#text"
		case "play.mute":
			node = perf17Kinds(d, "mute")[index].Node
			field = "#text"
		case "play.semi-pitched":
			node = perf17Kinds(d, "semi-pitched")[index].Node
			field = "#text"
		case "listening.sync":
			node = perf17Kinds(d, "sync")[index].Node
			field = "@type"
		}
		out = append(out, musicxml.PlaybackSlot{Parameter: name, Value: values[i], Sources: []musicxml.PlaybackEvidence{{Node: node, Field: field}}, Reading: musicxml.FormStatus{Resolution: score.ResolutionResolved}})
	}
	return out
}
func TestPerformance17EveryStateValueAndEvidenceAcrossRepeat(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, perf17AllStateFixture(), false)
	for index, note := range []string{"a", "b"} {
		c := perf17Context(t, r.Notation, note)
		expected := perf17ExpectedSlots(t, d, index)
		assert.Equal(t, expected, c.State)
		assert.Equal(t, expected, c.Effective)
	}
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	form15Route(t, r.Notation, local, "a", "b", "a", "b")
	for i, v := range local.Notes {
		c, e := p.PlaybackForVisit(v.ID, musicxml.PlaybackSelection{})
		require.NoError(t, e)
		expected := perf17ExpectedSlots(t, d, i%2)
		for j := range expected {
			node := expected[j].Sources[0].Node
			decl, e := r.Notation.PerformanceDeclaration(node)
			require.NoError(t, e)
			// Playback evidence uses the existing owner visit, not a synthesized visit.
			var steps []uint64
			for _, ctx := range local.Context {
				if ctx.Node == decl.Owner {
					steps = append(steps, ctx.Step)
				}
			}
			require.Len(t, steps, 2)
			expected[j].Sources[0].Step = steps[i/2]
		}
		assert.Equal(t, expected, c.State)
		assert.Equal(t, expected, c.Effective)
	}
}
func TestPerformance17ReplaySyncIncludesEqualNoteBoundary(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, onePart(perf17Bar(form15Note("a"), backup("4"), `<listening><sync type="event" latency="25"/></listening>`, form15Note("b").withVoice("2"))), false)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.Len(t, local.Notes, 2)
	for _, v := range local.Notes {
		c, e := p.PlaybackForVisit(v.ID, musicxml.PlaybackSelection{})
		require.NoError(t, e)
		s := perf17Slot(t, c.State, "listening.sync")
		perf17Text(t, s.Value, "token", "event")
		require.Len(t, s.Sources, 1)
		assert.Equal(t, perf17Only(t, d, "sync").Node, s.Sources[0].Node)
		assert.Equal(t, "@type", s.Sources[0].Field)
		assert.NotZero(t, s.Sources[0].Step)
	}
}
func TestPerformance17ElevationPriorityRequiresProvenChildAddress(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"I1", "I2", "missing"} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			f := onePart(perf17Bar(`<sound elevation="10"><midi-instrument id="`+target+`"><elevation>30</elevation></midi-instrument></sound>`, pitch14NoteRef(form15Note("a"), `<instrument id="I1"/>`)))
			f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), pitch14Instrument("I2"))}
			r, d := perf17Read(t, f, false)
			q := musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "a"), Selection: musicxml.PlaybackSelection{Instrument: notationID(t, r.Notation, "I1")}}
			c, e := r.Notation.SourcePlayback(q)
			require.NoError(t, e)
			s := perf17Slot(t, c.State, "elevation")
			if target == "missing" {
				assert.Nil(t, s.Value)
				assert.Equal(t, "performance-state-unknown", s.Reading.Reason)
				assert.Contains(t, perf17EvidenceIDs(s.Sources), perf17Only(t, d, "sound").Node)
			} else {
				want := 10
				if target == "I1" {
					want = 30
				}
				perf17Number(t, s.Value, want, 1, "degrees")
				assert.Contains(t, perf17EvidenceIDs(s.Sources), perf17Only(t, d, "sound").Node)
			}
		})
	}
}
