package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var perf17Parameters = []string{"dynamics", "pizzicato", "damper-pedal", "soft-pedal", "sostenuto-pedal", "pan", "elevation", "swing", "play.ipa", "play.mute", "play.semi-pitched", "listening.sync"}

func TestPerformance17StateRetainsAndChangesEveryParameter(t *testing.T) {
	t.Parallel()
	fixture := onePart(perf17Bar(form15Note("before"), `<sound dynamics="50" pizzicato="yes" damper-pedal="yes" soft-pedal="50" sostenuto-pedal="no" pan="-90" elevation="30"><play><ipa>ɑ</ipa><mute>cup</mute><semi-pitched>high</semi-pitched></play><swing><first>2</first><second>1</second></swing></sound><listening><sync type="tempo" latency="25"/></listening>`, form15Note("a"), `<sound dynamics="100"/>`, form15Note("b"), `<sound pizzicato="no" damper-pedal="no" soft-pedal="no" sostenuto-pedal="yes" pan="90" elevation="-30"><play><ipa>i</ipa><mute>off</mute><semi-pitched>low</semi-pitched></play><swing><straight/></swing></sound><listening><sync type="event"/></listening>`, form15Note("c")))
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := perf17Read(t, fixture, tw)
			before := perf17Context(t, r.Notation, "before")
			a := perf17Context(t, r.Notation, "a")
			b := perf17Context(t, r.Notation, "b")
			c := perf17Context(t, r.Notation, "c")
			var names []string
			for _, s := range before.State {
				names = append(names, s.Parameter)
				assert.Nil(t, s.Value)
				assert.Nil(t, s.Sources)
				perf17Status(t, s.Reading, score.ResolutionMissing, "performance-state-absent")
			}
			assert.Equal(t, perf17Parameters, names)
			for _, name := range perf17Parameters {
				tempo16Resolved(t, perf17Slot(t, a.State, name).Reading)
				tempo16Resolved(t, perf17Slot(t, c.State, name).Reading)
				if name != "dynamics" {
					assert.Equal(t, perf17Slot(t, a.State, name), perf17Slot(t, b.State, name))
				}
			}
			perf17Number(t, perf17Slot(t, a.Effective, "dynamics").Value, 45, 1, "midi1-velocity")
			perf17Number(t, perf17Slot(t, b.Effective, "dynamics").Value, 90, 1, "midi1-velocity")
			perf17Flag(t, perf17Slot(t, a.Effective, "pizzicato").Value, true)
			perf17Flag(t, perf17Slot(t, c.Effective, "pizzicato").Value, false)
			for _, tc := range []struct{ name, kind, left, right string }{{"play.ipa", "text", "ɑ", "i"}, {"play.mute", "token", "cup", "off"}, {"play.semi-pitched", "token", "high", "low"}, {"listening.sync", "token", "tempo", "event"}} {
				perf17Text(t, perf17Slot(t, a.Effective, tc.name).Value, tc.kind, tc.left)
				perf17Text(t, perf17Slot(t, c.Effective, tc.name).Value, tc.kind, tc.right)
			}
			sync := perf17Kinds(d, "sync")
			require.Len(t, sync, 2)
			perf17Number(t, perf17Field(t, sync[0], "@latency").Value, 1, 40, "seconds")
			for _, f := range sync[1].Fields {
				assert.NotEqual(t, "@latency", f.Name)
			}
			assert.Equal(t, []score.StructureID{sync[1].Node}, perf17EvidenceIDs(perf17Slot(t, c.Effective, "listening.sync").Sources))
			for _, s := range a.State {
				for _, e := range s.Sources {
					assert.Zero(t, e.Visit)
					assert.Zero(t, e.Step)
				}
			}
		})
	}
}
func TestPerformance17LocalFieldsAndConflictsDoNotLeak(t *testing.T) {
	t.Parallel()
	r, d := perf17Read(t, onePart(perf17Bar(`<sound dynamics="50" pizzicato="yes"><play><mute>cup</mute></play></sound>`, perf17Note("a", ` dynamics="100" end-dynamics="50" pizzicato="no"`, `<play><ipa>ɑ</ipa><mute>off</mute></play>`), form15Note("b"))), false)
	a := perf17Context(t, r.Notation, "a")
	b := perf17Context(t, r.Notation, "b")
	for _, name := range []string{"dynamics", "pizzicato", "play.mute"} {
		s := perf17Slot(t, a.Effective, name)
		assert.Nil(t, s.Value)
		perf17Status(t, s.Reading, score.ResolutionAmbiguous, "performance-value-conflict")
		assert.GreaterOrEqual(t, len(s.Sources), 2)
	}
	perf17Text(t, perf17Slot(t, a.Effective, "play.ipa").Value, "text", "ɑ")
	perf17Number(t, perf17Slot(t, a.Effective, "end-dynamics").Value, 45, 1, "midi1-velocity")
	assert.Empty(t, b.Local)
	perf17Flag(t, perf17Slot(t, b.Effective, "pizzicato").Value, true)
	perf17Text(t, perf17Slot(t, b.Effective, "play.mute").Value, "token", "cup")
	perf17Status(t, perf17Slot(t, b.Effective, "play.ipa").Reading, score.ResolutionMissing, "performance-state-absent")
	for _, s := range b.Effective {
		assert.NotEqual(t, "end-dynamics", s.Parameter)
	}
	note := perf17Only(t, d, "note")
	app, e := r.Notation.PerformanceApplies(note.Node, musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "b")})
	require.NoError(t, e)
	assert.Equal(t, new(false), app.Scope)
	assert.Equal(t, new(false), app.Active)
}
func TestPerformance17SamePositionSoundCutoffAndInclusiveSync(t *testing.T) {
	t.Parallel()
	f := onePart(perf17Bar(form15Note("a"), backup("4"), `<sound pizzicato="yes"/><listening><sync type="event"/></listening>`, form15Note("chord-voice").withVoice("2")))
	r, d := perf17Read(t, f, false)
	a := perf17Context(t, r.Notation, "a")
	perf17Status(t, perf17Slot(t, a.State, "pizzicato").Reading, score.ResolutionMissing, "performance-state-absent")
	perf17Text(t, perf17Slot(t, a.State, "listening.sync").Value, "token", "event")
	q := perf17Point(t, r.Notation, new(fraction.MustNew(0, 1)))
	c, e := r.Notation.SourcePlayback(q)
	require.NoError(t, e)
	perf17Flag(t, perf17Slot(t, c.State, "pizzicato").Value, true)
	app, e := r.Notation.PerformanceApplies(perf17Only(t, d, "sound").Node, musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "a")})
	require.NoError(t, e)
	assert.Equal(t, new(false), app.Reached)
	assert.Equal(t, new(false), app.Active)
}
func TestPerformance17CoincidentValuesConflictAndUnknownRecovery(t *testing.T) {
	t.Parallel()
	for _, second := range []string{"yes", "no"} {
		t.Run(second, func(t *testing.T) {
			t.Parallel()
			r, _ := perf17Read(t, onePart(perf17Bar(`<sound pizzicato="yes"/><sound pizzicato="`+second+`"/>`, form15Note("a"))), false)
			s := perf17Slot(t, perf17Context(t, r.Notation, "a").State, "pizzicato")
			assert.Len(t, s.Sources, 2)
			if second == "yes" {
				perf17Flag(t, s.Value, true)
			} else {
				assert.Nil(t, s.Value)
				assert.Equal(t, "performance-value-conflict", s.Reading.Reason)
			}
		})
	}
	r, d := perf17Read(t, onePart(perf17Bar(`<sound pizzicato="yes" soft-pedal="50"/>`, form15Note("a"), `<sound pizzicato="no" time-only="2"/>`, form15Note("b"), `<sound pizzicato="yes"/>`, form15Note("c"))), false)
	b := perf17Context(t, r.Notation, "b")
	assert.Nil(t, perf17Slot(t, b.State, "pizzicato").Value)
	assert.Equal(t, "performance-state-unknown", perf17Slot(t, b.State, "pizzicato").Reading.Reason)
	c := perf17Context(t, r.Notation, "c")
	perf17Flag(t, perf17Slot(t, c.State, "pizzicato").Value, true)
	perf17Number(t, perf17Slot(t, c.State, "soft-pedal").Value, 50, 1, "percent")
	sounds := perf17Kinds(d, "sound")
	app, e := r.Notation.PerformanceApplies(sounds[1].Node, musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "b"), Pass: new(uint64(1))})
	require.NoError(t, e)
	assert.Equal(t, new(false), app.Active)
	app, e = r.Notation.PerformanceApplies(sounds[1].Node, musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "b"), Pass: new(uint64(2))})
	require.NoError(t, e)
	assert.Equal(t, new(true), app.Active)
}
func TestPerformance17ListenAssessmentDefaultsAndOwnPass(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, attrs, listen string
		cue                 bool
		want                *bool
	}{
		{"normal default", "", "", false, new(true)}, {"cue default", "", "", true, new(false)},
		{"explicit no", "", `<assess type="no"/><wait/><other-listen type="author">custom</other-listen>`, false, new(false)},
		{"inactive override", "", `<assess type="no" time-only="2"/>`, false, new(true)},
		{"unknown override", "", `<assess type="no" time-only=""/>`, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			note := form15Note("a")
			if tc.cue {
				note = note.asCue()
			}
			s := note.String()
			if tc.listen != "" {
				s = perf17Note("a", tc.attrs, `<listen>`+tc.listen+`</listen>`)
			}
			r, d := perf17Read(t, onePart(perf17Bar(s, form15Note("b"))), false)
			c, e := r.Notation.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "a"), Pass: new(uint64(1))})
			require.NoError(t, e)
			assert.Equal(t, "listen.assess", c.Assessment.Parameter)
			if tc.want == nil {
				assert.Nil(t, c.Assessment.Value)
				assert.NotEqual(t, score.ResolutionResolved, c.Assessment.Reading.Resolution)
			} else {
				perf17Flag(t, c.Assessment.Value, *tc.want)
			}
			perf17Flag(t, perf17Context(t, r.Notation, "b").Assessment.Value, true)
		})
	}
}
func TestPerformance17PanPriorityHasOnlyItsOwnSoundBoundary(t *testing.T) {
	t.Parallel()
	f := onePart(form15Measure("1", attributes(divisions("4"), timeSig("2", "4")), form15Forward(), `<sound pan="0" elevation="0"><midi-instrument id="I1"><pan>90</pan><elevation>30</elevation></midi-instrument></sound>`, pitch14NoteRef(form15Note("a"), `<instrument id="I1"/><instrument id="I2"/>`), `<sound pan="30" elevation="10"/>`, pitch14NoteRef(form15Note("b"), `<instrument id="I1"/><instrument id="I2"/>`), form15Backward(` times="2"`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), pitch14Instrument("I2"))}
	r, d := perf17Read(t, f, false)
	for _, note := range []string{"a", "b"} {
		for _, inst := range []string{"I1", "I2"} {
			q := musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, note), Selection: musicxml.PlaybackSelection{Instrument: notationID(t, r.Notation, inst)}}
			c, e := r.Notation.SourcePlayback(q)
			require.NoError(t, e)
			for _, parameter := range []string{"pan", "elevation"} {
				slot := perf17Slot(t, c.Effective, parameter)
				if note == "b" && inst == "I1" {
					assert.Nil(t, slot.Value)
					assert.Equal(t, "performance-value-conflict", slot.Reading.Reason)
				} else {
					want := 0
					if inst == "I1" {
						if parameter == "pan" {
							want = 90
						} else {
							want = 30
						}
					}
					if note == "b" {
						if parameter == "pan" {
							want = 30
						} else {
							want = 10
						}
					}
					perf17Number(t, slot.Value, want, 1, "degrees")
				}
			}
		}
	}
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.Len(t, local.Notes, 4)
	for _, inst := range []string{"I1", "I2"} {
		for i, v := range local.Notes {
			c, e := p.PlaybackForVisit(v.ID, musicxml.PlaybackSelection{Instrument: notationID(t, r.Notation, inst)})
			require.NoError(t, e)
			source, e := r.Notation.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: v.Note, Selection: c.Selection})
			require.NoError(t, e)
			for _, parameter := range []string{"pan", "elevation"} {
				a, b := perf17Slot(t, source.Effective, parameter), perf17Slot(t, c.Effective, parameter)
				assert.Equal(t, a.Value, b.Value)
				assert.Equal(t, a.Reading, b.Reading, "visit %d", i)
			}
		}
	}
}
