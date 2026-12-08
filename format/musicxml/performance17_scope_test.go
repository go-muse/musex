package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance17OwnInstrumentAndPlayerAreNotParentRestrictions(t *testing.T) {
	t.Parallel()
	f := onePart(perf17Bar(`<sound pan="0"><play id="I1"><mute>cup</mute></play></sound>`, pitch14NoteRef(form15Note("a"), `<instrument id="I1"/><instrument id="I2"/>`), perf17Note("b", "", `<listen><assess type="no" player="R1"/></listen>`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), pitch14Instrument("I2"), `<player id="R1"><player-name>One</player-name></player><player id="R2"><player-name>Two</player-name></player>`)}
	r, d := perf17Read(t, f, false)
	n := r.Notation
	play := perf17Only(t, d, "play")
	sound := perf17Only(t, d, "sound")
	assert.Empty(t, sound.Address.Instruments)
	assert.Equal(t, []score.StructureID{notationID(t, n, "I1")}, play.Address.Instruments)
	q := musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, n, "a")}
	a, e := n.PerformanceApplies(play.Node, q)
	require.NoError(t, e)
	assert.Nil(t, a.Scope, "partial overlap is not all instruments")
	q.Selection.Instrument = notationID(t, n, "I1")
	a, e = n.PerformanceApplies(play.Node, q)
	require.NoError(t, e)
	assert.Equal(t, new(true), a.Active)
	q.Selection.Instrument = notationID(t, n, "I2")
	a, e = n.PerformanceApplies(play.Node, q)
	require.NoError(t, e)
	assert.Equal(t, new(false), a.Scope)
	a, e = n.PerformanceApplies(sound.Node, q)
	require.NoError(t, e)
	assert.Equal(t, new(true), a.Scope)
	assess := perf17Only(t, d, "assess")
	q = musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, n, "b")}
	a, e = n.PerformanceApplies(assess.Node, q)
	require.NoError(t, e)
	assert.Nil(t, a.Scope)
	q.Selection.Player = notationID(t, n, "R1")
	a, e = n.PerformanceApplies(assess.Node, q)
	require.NoError(t, e)
	assert.Equal(t, new(true), a.Active)
	q.Selection.Player = notationID(t, n, "R2")
	a, e = n.PerformanceApplies(assess.Node, q)
	require.NoError(t, e)
	assert.Equal(t, new(false), a.Active)
}
func TestPerformance17UnknownReferencesAndPointSelectors(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, onePart(perf17Bar(`<sound pizzicato="yes"><play id="unknown"><mute>cup</mute></play></sound>`, form15Note("a"))), false)
	q := musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "a")}
	app, e := r.Notation.PerformanceApplies(perf17Only(t, d, "play").Node, q)
	require.NoError(t, e)
	assert.Nil(t, app.Scope)
	assert.Nil(t, app.Active)
	app, e = r.Notation.PerformanceApplies(perf17Only(t, d, "sound").Node, q)
	require.NoError(t, e)
	assert.Equal(t, new(true), app.Scope)
	r, d = perf17Read(t, onePart(perf17Bar(`<direction><direction-type><wedge type="crescendo"/></direction-type><voice>1</voice><staff>1</staff></direction>`, form15Note("a").withStaff("1"))), false)
	decl := perf17Only(t, d, "wedge")
	point := perf17Point(t, r.Notation, new(fraction.MustNew(0, 1)))
	app, e = r.Notation.PerformanceApplies(decl.Node, point)
	require.NoError(t, e)
	assert.Nil(t, app.Scope)
	point.Selection.Voice = decl.Address.Scope.Voice
	point.Selection.Staff = decl.Address.Scope.Staff
	app, e = r.Notation.PerformanceApplies(decl.Node, point)
	require.NoError(t, e)
	assert.Equal(t, new(true), app.Scope)
}
func TestPerformance17InitialInstrumentSubtreeHasStructuralOwner(t *testing.T) {
	t.Parallel()
	f := onePart(perf17Bar(`<sound dynamics="50"><instrument-change id="I1"><instrument-sound>strings.violin</instrument-sound><solo/><virtual-instrument><virtual-library>library</virtual-library><virtual-name>patch</virtual-name></virtual-instrument></instrument-change><midi-device id="I1" port="1">event</midi-device><midi-instrument id="I1"><midi-channel>2</midi-channel><pan>30</pan></midi-instrument></sound>`, form15Note("a")))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), `<midi-device id="I1" port="1">initial</midi-device><midi-instrument id="I1"><midi-channel>1</midi-channel><midi-name>name</midi-name><midi-bank>16384</midi-bank><midi-program>128</midi-program><midi-unpitched>128</midi-unpitched><volume>25.5</volume><pan>-45.25</pan><elevation>30.5</elevation></midi-instrument>`)}
	r, d := perf17Read(t, f, false)
	perf17CheckIdentity(t, r.Notation, d)
	for _, family := range []string{"midi-device", "midi-instrument"} {
		roots := perf17Kinds(d, family)
		require.Len(t, roots, 2)
		initial, event := roots[0], roots[1]
		assert.Equal(t, "InstrumentState", initial.Existing)
		assert.Equal(t, d.Part, initial.Owner)
		assert.Nil(t, initial.Position.Boundary)
		assert.Empty(t, initial.Offsets)
		assert.Equal(t, perf17Only(t, d, "sound").Node, event.Owner)
		for _, v := range d.Declarations {
			if v.Family == family {
				assert.Contains(t, []score.StructureID{d.Part, event.Owner}, v.Owner)
			}
		}
	}
	for _, v := range perf17Kinds(d, "pan") {
		assert.Equal(t, "midi-instrument", v.Family)
	}
}
func TestPerformance17VisibleAndPlaybackOffsetsAndUnavailableLocation(t *testing.T) {
	t.Parallel()
	for _, offset := range []string{"8", "-1", "20"} {
		t.Run(offset, func(t *testing.T) {
			t.Parallel()
			f := onePart(perf17Bar(`<direction><direction-type><wedge type="crescendo"/></direction-type><offset sound="no">4</offset><sound pizzicato="yes"><offset>`+offset+`</offset></sound></direction>`, c4("16", "whole").withAttrs(` id="a"`)))
			r, d := perf17Read(t, f, false)
			visible, sound := perf17Only(t, d, "wedge"), perf17Only(t, d, "sound")
			require.NotNil(t, visible.Position.Boundary)
			tempo16Fraction(t, visible.Position.Boundary.Offset, 1, 4)
			assert.NotEqual(t, visible.Offsets, sound.Offsets)
			if offset == "8" {
				require.NotNil(t, sound.Position.Boundary)
				tempo16Fraction(t, sound.Position.Boundary.Offset, 1, 2)
			} else {
				assert.Nil(t, sound.Position.Boundary)
				c := perf17Context(t, r.Notation, "a")
				assert.NotEmpty(t, c.Unplaced)
				s := perf17Slot(t, c.State, "pizzicato")
				assert.Nil(t, s.Value)
				assert.Equal(t, "performance-state-unknown", s.Reading.Reason)
			}
		})
	}
}

func TestPerformance17ExistingTechnicalIdentityAndSourceOnlyPart(t *testing.T) {
	t.Parallel()
	f := onePart(perf17Bar(form15Note("a").withNotations(`<technical><harmonic><artificial/><sounding-pitch/></harmonic><string>1</string><fret>0</fret><fingering>2</fingering><pluck>p</pluck></technical>`)))
	f.scoreParts = []string{scorePart("P1", "Part"), scorePart("silent", "Silent", pitch14Instrument("silent-I"), `<midi-instrument id="silent-I"><midi-program>7</midi-program></midi-instrument>`)}
	r, d := perf17Read(t, f, false)
	n := r.Notation
	note := notationID(t, n, "a")
	harmonics, e := n.Harmonics(note)
	require.NoError(t, e)
	require.Len(t, harmonics, 1)
	assert.Equal(t, harmonics[0].Node, perf17Only(t, d, "harmonic").Node)
	assert.Equal(t, "Harmonics", perf17Only(t, d, "harmonic").Existing)
	positions, e := n.TechnicalPositions(note)
	require.NoError(t, e)
	for _, v := range positions {
		decl, e := n.PerformanceDeclaration(v.Node)
		require.NoError(t, e)
		assert.Equal(t, "TechnicalPositions", decl.Existing)
	}
	fingers, e := n.Fingerings(note)
	require.NoError(t, e)
	require.Len(t, fingers, 1)
	assert.Equal(t, fingers[0].Node, perf17Only(t, d, "fingering").Node)
	silent, e := n.PerformanceNotation(notationID(t, n, "silent"))
	require.NoError(t, e)
	require.NotEmpty(t, silent.Declarations)
	for _, v := range silent.Declarations {
		assert.Equal(t, silent.Part, v.Owner)
		assert.Nil(t, v.Position.Boundary)
	}
	for _, v := range silent.Declarations {
		if v.Existing == "InstrumentState" {
			state, e := n.InstrumentState(v.Node)
			require.NoError(t, e)
			assert.Equal(t, v.Node, state.Node)
		}
	}
}

func TestPerformance17StateDoesNotCrossPartsAndForeignSubjectsFail(t *testing.T) {
	t.Parallel()
	f := xdoc{parts: []xpart{{id: "P1", measures: []xmeasure{perf17Bar(`<sound pizzicato="yes"/>`, form15Note("a"))}}, {id: "P2", measures: []xmeasure{perf17Bar(form15Note("other"))}}}}
	r, d := perf17Read(t, f, false)
	n := r.Notation
	other := notationID(t, n, "other")
	part2 := notationID(t, n, "P2")
	c, e := n.SourcePlayback(musicxml.PlaybackQuery{Part: part2, Note: other})
	require.NoError(t, e)
	assert.Nil(t, perf17Slot(t, c.State, "pizzicato").Value)
	assert.Equal(t, "performance-state-absent", perf17Slot(t, c.State, "pizzicato").Reading.Reason)
	_, e = n.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: other})
	perf17Error(t, e, "note")
}

func TestPerformance17InstrumentSelectionDoesNotProveUnknownNoteAssignment(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), perf17Note("a", ` time-only="1"`, `<play id="I1"><ipa>ɑ</ipa></play>`), form15Backward(` times="2"`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"))}
	r, d := perf17Read(t, f, false)
	selection := musicxml.PlaybackSelection{Instrument: notationID(t, r.Notation, "I1")}
	q := musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "a"), Selection: selection, Pass: new(uint64(1))}
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	visit := form15Local(t, pd).Notes[0].ID
	for _, kind := range []string{"play", "ipa"} {
		t.Run(kind, func(t *testing.T) {
			decl := perf17Only(t, d, kind)
			source, e := r.Notation.PerformanceApplies(decl.Node, q)
			require.NoError(t, e)
			replay, e := p.PerformanceApplies(decl.Node, visit, selection)
			require.NoError(t, e)
			for _, app := range []musicxml.PlaybackApplication{source, replay} {
				assert.Equal(t, new(true), app.Reached)
				assert.Nil(t, app.Scope)
				assert.Nil(t, app.Active)
				perf17Status(t, app.Reading, score.ResolutionUnavailable, "performance-scope-unavailable")
			}
		})
	}
}

func TestPerformance17InstrumentAddressKeepsUnknownDirectionBinding(t *testing.T) {
	t.Parallel()
	f := onePart(perf17Bar(`<direction><direction-type><words>instruction</words></direction-type><staff>0</staff><sound><play id="I1"><mute>cup</mute></play></sound></direction>`, pitch14NoteRef(form15Note("a"), `<instrument id="I1"/>`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"))}
	r, d := perf17Read(t, f, false)
	directions, e := r.Notation.Directions()
	require.NoError(t, e)
	require.Len(t, directions, 1)
	occurrence := notationOccurrence(t, notationStructure(t, r.Notation), directions[0].Node)
	require.Equal(t, score.OriginUnavailable, occurrence.Staff.Origin)
	selection := musicxml.PlaybackSelection{Instrument: notationID(t, r.Notation, "I1")}
	q := musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "a"), Selection: selection}
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	visit := form15Local(t, pd).Notes[0].ID
	for _, kind := range []string{"play", "mute"} {
		t.Run(kind, func(t *testing.T) {
			decl := perf17Only(t, d, kind)
			assert.Equal(t, []score.StructureID{selection.Instrument}, decl.Address.Instruments)
			assert.NotEqual(t, score.ResolutionResolved, decl.Address.Reading.Resolution)
			source, e := r.Notation.PerformanceApplies(decl.Node, q)
			require.NoError(t, e)
			replay, e := p.PerformanceApplies(decl.Node, visit, selection)
			require.NoError(t, e)
			for _, app := range []musicxml.PlaybackApplication{source, replay} {
				if app.Scope != nil || app.Active != nil {
					perf17LogDTO(t, "UnknownDirectionApplication", app)
				}
				assert.Nil(t, app.Scope)
				assert.Nil(t, app.Active)
				assert.NotEqual(t, score.ResolutionResolved, app.Address.Reading.Resolution)
				perf17Status(t, app.Reading, score.ResolutionUnavailable, "performance-scope-unavailable")
			}
		})
	}
}
