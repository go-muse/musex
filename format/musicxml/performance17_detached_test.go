package musicxml_test

import (
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance17InitialAndEventBranchesHaveExactOwners(t *testing.T) {
	t.Parallel()
	f := onePart(perf17Bar(`<sound pan="0"><instrument-change id="I1"><instrument-sound>strings.violin</instrument-sound><solo/><virtual-instrument><virtual-library>library</virtual-library><virtual-name>patch</virtual-name></virtual-instrument></instrument-change><midi-device id="I1">event</midi-device><midi-instrument id="I1"><pan>30</pan></midi-instrument></sound>`, form15Note("a")))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), `<midi-device id="I1">initial</midi-device><midi-instrument id="I1"><pan>10</pan></midi-instrument>`)}
	r, d := perf17Read(t, f, false)
	sound := perf17Only(t, d, "sound")
	var initialRoots []score.StructureID
	counts := map[string]int{}
	for _, decl := range d.Declarations {
		src, ok, e := r.Notation.Source(decl.Node)
		require.NoError(t, e)
		require.True(t, ok)
		initial := false
		family := ""
		for _, step := range src.Path {
			if step.Element == "score-part" {
				initial = true
			}
			switch step.Element {
			case "instrument-change", "midi-device", "midi-instrument":
				family = step.Element
			}
		}
		if family == "" {
			continue
		}
		counts[family]++
		assert.Equal(t, family, decl.Family)
		if initial {
			assert.Equal(t, d.Part, decl.Owner)
			assert.Nil(t, decl.Position.Source)
			assert.Nil(t, decl.Position.Boundary)
			assert.Empty(t, decl.Offsets)
			if decl.Kind == family {
				initialRoots = append(initialRoots, decl.Node)
			}
		} else {
			assert.Equal(t, sound.Node, decl.Owner)
			assert.Equal(t, sound.Position, decl.Position)
			assert.Equal(t, sound.Offsets, decl.Offsets)
		}
	}
	assert.GreaterOrEqual(t, counts["instrument-change"], 5)
	assert.GreaterOrEqual(t, counts["midi-device"], 2)
	assert.GreaterOrEqual(t, counts["midi-instrument"], 4)
	expectedRoots := append(initialRoots, sound.Node)
	assert.Equal(t, expectedRoots, d.Roots)
}
func TestPerformance17ValidSelectorsStillRejectKnownIncompatibility(t *testing.T) {
	t.Parallel()
	f := xdoc{parts: []xpart{{id: "P1", measures: []xmeasure{meas("1", attributes(divisions("4"), timeSig("4", "4"), `<staves>2</staves>`), pitch14NoteRef(form15Note("a").withStaff("1"), `<instrument id="I1"/>`), backup("4"), pitch14NoteRef(form15Note("b").withVoice("2").withStaff("2"), `<instrument id="I2"/>`))}}, {id: "P2", measures: []xmeasure{perf17Bar(form15Note("c"))}}}, scoreParts: []string{scorePart("P1", "Part", pitch14Instrument("I1"), pitch14Instrument("I2"), `<player id="R1"><player-name>One</player-name></player>`), scorePart("P2", "Other", pitch14Instrument("I3"), `<player id="R3"><player-name>Three</player-name></player>`)}}
	r, d := perf17Read(t, f, false)
	n := r.Notation
	structure := notationStructure(t, n)
	a := notationID(t, n, "a")
	b := notationID(t, n, "b")
	ao, bo := notationOccurrence(t, structure, a), notationOccurrence(t, structure, b)
	for _, tc := range []struct {
		name, field string
		selection   musicxml.PlaybackSelection
	}{{"other voice", "selection.voice", musicxml.PlaybackSelection{Voice: bo.Voice.Target}}, {"other staff", "selection.staff", musicxml.PlaybackSelection{Staff: bo.Staff.Target}}, {"other known instrument", "selection.instrument", musicxml.PlaybackSelection{Instrument: notationID(t, n, "I2")}}, {"foreign instrument", "selection.instrument", musicxml.PlaybackSelection{Instrument: notationID(t, n, "I3")}}, {"foreign player", "selection.player", musicxml.PlaybackSelection{Player: notationID(t, n, "R3")}}} {
		t.Run(tc.name, func(t *testing.T) {
			v, e := n.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: a, Selection: tc.selection})
			perf17Error(t, e, tc.field)
			assert.Equal(t, musicxml.PlaybackContext{}, v)
		})
	}
	_, e := n.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: a, Selection: musicxml.PlaybackSelection{Voice: ao.Voice.Target, Staff: ao.Staff.Target, Instrument: notationID(t, n, "I1"), Player: notationID(t, n, "R1")}})
	require.NoError(t, e)
}
func TestPerformance17DirectAndVisitAnswersDoNotAliasTheirSnapshot(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), `<sound pizzicato="yes" time-only="1"><play id="I1"><mute>cup</mute></play><offset>0</offset></sound>`, strings.Replace(perf17Note("a", ` end-dynamics="50" time-only="1"`, `<play id="I1"><ipa>ɑ</ipa></play><listen><assess type="no" player="R1" time-only="1"/></listen>`), "<voice>", `<instrument id="I1"/><voice>`, 1), form15Backward(` times="2"`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), `<player id="R1"><player-name>One</player-name></player>`)}
	r, d := perf17Read(t, f, false)
	n := r.Notation
	mute := perf17Only(t, d, "mute")
	before, e := n.PerformanceDeclaration(mute.Node)
	require.NoError(t, e)
	otherBefore := before
	before = perf17FreezeDTO(before)
	changed, e := n.PerformanceDeclaration(mute.Node)
	require.NoError(t, e)
	require.NotEmpty(t, changed.Address.Instruments)
	changed.Address.Instruments[0] = 0
	require.NotEmpty(t, changed.Conditions)
	require.NotNil(t, changed.Conditions[0].Raw)
	*changed.Conditions[0].Raw = "changed"
	require.NotEmpty(t, changed.Conditions[0].Passes)
	changed.Conditions[0].Passes[0] = 99
	require.NotNil(t, changed.Position.Boundary)
	changed.Position.Boundary.Measure = 0
	require.NotEmpty(t, changed.Offsets)
	changed.Offsets[0] = 0
	require.NotEmpty(t, changed.Fields)
	changed.Fields[0].Name = "changed"
	for i := range changed.Fields {
		if changed.Fields[i].Raw != nil {
			changed.Fields[i].Raw.Text = "changed"
		}
		if changed.Fields[i].Value != nil {
			changed.Fields[i].Value.Text = "changed"
		}
	}
	again, e := n.PerformanceDeclaration(mute.Node)
	require.NoError(t, e)
	assert.Equal(t, before, again)
	assert.Equal(t, before, otherBefore)
	assert.Equal(t, []score.StructureID{notationID(t, n, "I1")}, before.Address.Instruments)
	assert.Equal(t, new("1"), before.Conditions[0].Raw)
	assert.Equal(t, []uint64{1}, before.Conditions[0].Passes)
	perf17Text(t, perf17Field(t, before, "#text").Value, "token", "cup")
	p, pd := form15Performance(t, n, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.NotEmpty(t, local.Notes)
	visit := local.Notes[0].ID
	selection := musicxml.PlaybackSelection{Instrument: notationID(t, n, "I1"), Player: notationID(t, n, "R1")}
	expected, e := p.PlaybackForVisit(visit, selection)
	require.NoError(t, e)
	otherContext := expected
	expected = perf17FreezeDTO(expected)
	copy, e := p.PlaybackForVisit(visit, selection)
	require.NoError(t, e)
	assess := perf17Only(t, d, "assess")
	if perf17Slot(t, copy.Local, "play.ipa").Value == nil {
		perf17LogDTO(t, "PlaybackContext", copy)
	}
	perf17MutateRichContext(t, &copy, assess.Node)
	sourceQuery := musicxml.PlaybackQuery{Part: d.Part, Note: local.Notes[0].Note, Selection: selection, Pass: new(uint64(1))}
	sourceBefore, e := n.SourcePlayback(sourceQuery)
	require.NoError(t, e)
	otherSource := sourceBefore
	sourceBefore = perf17FreezeDTO(sourceBefore)
	sourceCopy, e := n.SourcePlayback(sourceQuery)
	require.NoError(t, e)
	perf17MutateRichContext(t, &sourceCopy, assess.Node)
	sourceAfter, e := n.SourcePlayback(sourceQuery)
	require.NoError(t, e)
	assert.Equal(t, sourceBefore, sourceAfter)
	assert.Equal(t, sourceBefore, otherSource)
	perf17AssertRichContextValues(t, sourceBefore)
	perf17AssertRichContextValues(t, sourceAfter)

	againContext, e := p.PlaybackForVisit(visit, selection)
	require.NoError(t, e)
	assert.Equal(t, expected, againContext)
	assert.Equal(t, expected, otherContext)
	perf17AssertRichContextValues(t, expected)
	perf17AssertRichContextValues(t, againContext)
	app, e := p.PerformanceApplies(assess.Node, visit, selection)
	require.NoError(t, e)
	appBefore, e := p.PerformanceApplies(assess.Node, visit, selection)
	require.NoError(t, e)
	otherApp := appBefore
	appBefore = perf17FreezeDTO(appBefore)
	perf17MutateApplication(t, &app)
	appAgain, e := p.PerformanceApplies(assess.Node, visit, selection)
	require.NoError(t, e)
	assert.Equal(t, appBefore, appAgain)
	assert.Equal(t, appBefore, otherApp)
	assert.Equal(t, []score.StructureID{notationID(t, n, "R1")}, appBefore.Address.Players)
	assert.Equal(t, new(true), appBefore.Active)
	assert.Equal(t, new(uint64(1)), appBefore.Conditions[0].Pass)
	sourceAppBefore, e := n.PerformanceApplies(assess.Node, sourceQuery)
	require.NoError(t, e)
	otherSourceApp := sourceAppBefore
	sourceAppBefore = perf17FreezeDTO(sourceAppBefore)
	sourceApp, e := n.PerformanceApplies(assess.Node, sourceQuery)
	require.NoError(t, e)
	perf17MutateApplication(t, &sourceApp)
	sourceAppAgain, e := n.PerformanceApplies(assess.Node, sourceQuery)
	require.NoError(t, e)
	assert.Equal(t, sourceAppBefore, sourceAppAgain)
	assert.Equal(t, sourceAppBefore, otherSourceApp)
	assert.Equal(t, new(true), sourceAppBefore.Active)
	assert.Equal(t, new(uint64(1)), sourceAppBefore.Conditions[0].Pass)

	time, e := p.NotePerformanceTime(visit)
	require.NoError(t, e)
	timeBefore, e := p.NotePerformanceTime(visit)
	require.NoError(t, e)
	otherTime := timeBefore
	timeBefore = perf17FreezeDTO(timeBefore)
	require.NotNil(t, time.Start)
	*time.Start = fraction.FromInt(999)
	timeAfter, e := p.NotePerformanceTime(visit)
	require.NoError(t, e)
	assert.Equal(t, timeBefore, timeAfter)
	assert.Equal(t, timeBefore, otherTime)
	tempo16Fraction(t, timeBefore.Start, 0, 1)
	tempo16Fraction(t, timeAfter.Start, 0, 1)
	data, e := p.Data()
	require.NoError(t, e)
	assert.Equal(t, pd, data)
	assert.Equal(t, before, again)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			c, e := p.PlaybackForVisit(visit, selection)
			assert.NoError(t, e)
			assert.Equal(t, expected, c)
			a, e := p.PerformanceApplies(assess.Node, visit, selection)
			assert.NoError(t, e)
			assert.Equal(t, appBefore, a)
			v, e := p.NotePerformanceTime(visit)
			assert.NoError(t, e)
			assert.Equal(t, timeBefore, v)
		})
	}
	wg.Wait()
}
func TestPerformance17SwingVisitResultPointersAreDetached(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, onePart(perf17Bar(`<sound><swing><first>2</first><second>1</second></swing></sound>`, c4("2", "eighth").withAttrs(` id="a"`), c4("2", "eighth").withAttrs(` id="b"`), rest("12", "half"))), false)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	notes := form15Local(t, pd).Notes
	require.GreaterOrEqual(t, len(notes), 2)
	decl := perf17Only(t, d, "swing")
	before, e := p.SwingPair(decl.Node, notes[0].ID, notes[1].ID)
	require.NoError(t, e)
	otherSwing := before
	before = perf17FreezeDTO(before)
	copy, e := p.SwingPair(decl.Node, notes[0].ID, notes[1].ID)
	require.NoError(t, e)
	tempo16Resolved(t, copy.Reading)
	require.NotNil(t, copy.FirstShare)
	*copy.FirstShare = fraction.FromInt(99)
	require.NotNil(t, copy.FirstTime.End)
	*copy.FirstTime.End = fraction.FromInt(99)
	require.NotNil(t, copy.SecondTime.WrittenStart)
	*copy.SecondTime.WrittenStart = fraction.FromInt(99)
	again, e := p.SwingPair(decl.Node, notes[0].ID, notes[1].ID)
	require.NoError(t, e)
	assert.Equal(t, before, again)
	assert.Equal(t, before, otherSwing)
	tempo16Fraction(t, before.FirstShare, 2, 3)
	tempo16Fraction(t, before.FirstTime.End, 1, 6)
	tempo16Fraction(t, before.SecondTime.WrittenStart, 1, 8)
}

func perf17MutateRichContext(t *testing.T, copy *musicxml.PlaybackContext, assess score.StructureID) {
	t.Helper()
	state := perf17Slot(t, copy.State, "pizzicato")
	require.NotNil(t, state.Value)
	require.NotNil(t, state.Value.Flag)
	*state.Value.Flag = false
	state.Sources[0].Node = 0
	localIPA := perf17Slot(t, copy.Local, "play.ipa")
	require.NotNil(t, localIPA.Value)
	localIPA.Value.Text = "changed"
	localIPA.Sources[0].Field = "changed"
	effective := perf17Slot(t, copy.Effective, "end-dynamics")
	require.NotNil(t, effective.Value)
	require.NotNil(t, effective.Value.Number)
	*effective.Value.Number = fraction.FromInt(999)
	require.NotNil(t, copy.Assessment.Value)
	require.NotNil(t, copy.Assessment.Value.Flag)
	*copy.Assessment.Value.Flag = true
	copy.Assessment.Sources[0].Node = 0
	found := false
	for i := range copy.Encountered {
		a := &copy.Encountered[i]
		if a.Evidence.Node != assess {
			continue
		}
		found = true
		require.NotEmpty(t, a.Address.Players)
		a.Address.Players[0] = 0
		require.NotEmpty(t, a.Conditions)
		require.NotNil(t, a.Conditions[0].Pass)
		*a.Conditions[0].Pass = 99
		require.NotNil(t, a.Conditions[0].Active)
		*a.Conditions[0].Active = false
		require.NotNil(t, a.Active)
		*a.Active = false
	}
	assert.True(t, found)
}

func perf17MutateApplication(t *testing.T, app *musicxml.PlaybackApplication) {
	t.Helper()
	require.NotEmpty(t, app.Address.Players)
	app.Address.Players[0] = 0
	require.NotEmpty(t, app.Conditions)
	app.Conditions[0].Carrier = 0
	require.NotNil(t, app.Conditions[0].Pass)
	*app.Conditions[0].Pass = 99
	require.NotNil(t, app.Conditions[0].Active)
	*app.Conditions[0].Active = false
	require.NotNil(t, app.Conditions[0].Matches)
	*app.Conditions[0].Matches = false
	require.NotNil(t, app.Scope)
	*app.Scope = false
	require.NotNil(t, app.Reached)
	*app.Reached = false
	require.NotNil(t, app.Active)
	*app.Active = false
}
func perf17AssertRichContextValues(t *testing.T, c musicxml.PlaybackContext) {
	t.Helper()
	perf17Flag(t, perf17Slot(t, c.State, "pizzicato").Value, true)
	perf17Text(t, perf17Slot(t, c.Local, "play.ipa").Value, "text", "ɑ")
	perf17Number(t, perf17Slot(t, c.Effective, "end-dynamics").Value, 45, 1, "midi1-velocity")
	perf17Flag(t, c.Assessment.Value, false)
}

// Freeze only public query DTOs. Fractions are immutable values: copying the
// value preserves their private representation while each outer pointer is new.
// Other domain values with private fields are also copied as whole values.
// This keeps the oracle independent even if two library replies share memory.
func perf17FreezeDTO[T any](value T) T {
	var clone func(reflect.Value) reflect.Value
	clone = func(v reflect.Value) reflect.Value {
		if v.Type() == reflect.TypeFor[fraction.Fraction]() {
			return v
		}
		switch v.Kind() {
		case reflect.Pointer:
			if v.IsNil() {
				return reflect.Zero(v.Type())
			}
			out := reflect.New(v.Type().Elem())
			out.Elem().Set(clone(v.Elem()))
			return out
		case reflect.Slice:
			if v.IsNil() {
				return reflect.Zero(v.Type())
			}
			out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			for i := range v.Len() {
				out.Index(i).Set(clone(v.Index(i)))
			}
			return out
		case reflect.Struct:
			for i := range v.NumField() {
				if v.Type().Field(i).PkgPath != "" {
					return v
				}
			}
			out := reflect.New(v.Type()).Elem()
			for i := range v.NumField() {
				out.Field(i).Set(clone(v.Field(i)))
			}
			return out
		default:
			return v
		}
	}
	return clone(reflect.ValueOf(value)).Interface().(T)
}
