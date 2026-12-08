package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance17ReplayCarriesVisitedStateAcrossBackward(t *testing.T) {
	t.Parallel()
	for _, revisit := range []bool{false, true} {
		t.Run(map[bool]string{false: "outside repeat", true: "inside repeat"}[revisit], func(t *testing.T) {
			t.Parallel()
			var f xdoc
			if revisit {
				f = onePart(form15Bar("1", form15Forward(), `<sound pizzicato="yes"/>`, form15Note("a")), form15Bar("2", `<sound pizzicato="no"/>`, form15Note("b"), form15Backward(` times="2"`)))
			} else {
				f = onePart(form15Bar("0", `<sound pizzicato="yes"/>`, form15Note("lead")), form15Bar("1", form15Forward(), form15Note("a")), form15Bar("2", `<sound pizzicato="no"/>`, form15Note("b"), form15Backward(` times="2"`)))
			}
			r, d := perf17Read(t, f, false)
			p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, pd)
			if revisit {
				require.Len(t, local.Notes, 4)
			} else {
				require.Len(t, local.Notes, 5)
				local.Notes = local.Notes[1:]
			}
			source := perf17Context(t, r.Notation, "a")
			perf17Flag(t, perf17Slot(t, source.State, "pizzicato").Value, true)
			for i, v := range local.Notes {
				c, e := p.PlaybackForVisit(v.ID, musicxml.PlaybackSelection{})
				require.NoError(t, e)
				assert.Equal(t, "performance", c.Mode)
				assert.Equal(t, v.ID, c.Visit)
				assert.Equal(t, v.Note, c.Note)
				want := i == 0 || (i == 2 && revisit)
				perf17Flag(t, perf17Slot(t, c.State, "pizzicato").Value, want)
				for _, s := range c.State {
					for _, e := range s.Sources {
						assert.NotZero(t, e.Step)
					}
				}
			}
			assert.Equal(t, source, perf17Context(t, r.Notation, "a"))
			assert.NotEmpty(t, d.Declarations)
		})
	}
}
func TestPerformance17ReplayPassConditionsAndLocalEvidence(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), `<sound pizzicato="yes" time-only="2"/>`, perf17Direction(`<dynamics><p/></dynamics>`), perf17Note("a", "", `<play><ipa>ɑ</ipa></play><listen><assess type="no"/></listen>`), form15Backward(` times="3"`)))
	r, d := perf17Read(t, f, false)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.Len(t, local.Notes, 3)
	sound := perf17Only(t, d, "sound")
	visible := perf17Only(t, d, "p")
	for i, v := range local.Notes {
		c, e := p.PlaybackForVisit(v.ID, musicxml.PlaybackSelection{})
		require.NoError(t, e)
		s := perf17Slot(t, c.State, "pizzicato")
		if i == 0 {
			assert.Nil(t, s.Value)
			assert.Equal(t, "performance-state-absent", s.Reading.Reason)
		} else {
			perf17Flag(t, s.Value, true)
		}
		app, e := p.PerformanceApplies(sound.Node, v.ID, musicxml.PlaybackSelection{})
		require.NoError(t, e)
		assert.Equal(t, new(i == 1), app.Active)
		app, e = p.PerformanceApplies(visible.Node, v.ID, musicxml.PlaybackSelection{})
		require.NoError(t, e)
		assert.Equal(t, new(true), app.Active)
		assert.Empty(t, app.Conditions)
		for _, e := range perf17Slot(t, c.Local, "play.ipa").Sources {
			assert.Equal(t, v.ID, e.Visit)
			assert.Equal(t, v.Step, e.Step)
		}
		perf17Flag(t, c.Assessment.Value, false)
	}
}
func TestPerformance17ReplaySkippedSourcesAndPublishedPrefix(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", `<sound pizzicato="no"/>`, form15Note("a")), meas("2", attributes(divisions("4"), timeSig("2", "4")), form15Note("b"), `<sound dacapo="yes"/>`, form15Note("c"), `<sound pizzicato="yes"/>`))
	r, d := perf17Read(t, f, false)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 4}})
	local := form15Local(t, pd)
	require.NotEmpty(t, local.Notes)
	last := local.Notes[len(local.Notes)-1]
	c, e := p.PlaybackForVisit(last.ID, musicxml.PlaybackSelection{})
	require.NoError(t, e)
	perf17Flag(t, perf17Slot(t, c.State, "pizzicato").Value, false)
	sounds := perf17Kinds(d, "sound")
	require.Len(t, sounds, 2)
	app, e := p.PerformanceApplies(sounds[1].Node, last.ID, musicxml.PlaybackSelection{})
	require.NoError(t, e)
	assert.Equal(t, new(false), app.Reached)
	_, e = p.PlaybackForVisit(last.ID+1000, musicxml.PlaybackSelection{})
	assert.ErrorIs(t, e, musicxml.ErrPlayback)
	// A valid query into an incomplete prefix retains known state.
	assert.NotEqual(t, score.ResolutionUnavailable, c.Reading.Resolution)
}

func TestPerformance17ReplayBoundaryPhasesAndInternalCutoff(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", `<sound pan="0"/>`, form15Note("a"), `<sound pan="10"/>`), meas("2", attributes(divisions("4"), timeSig("2", "4")), form15Note("b"), `<sound pan="20" dacapo="yes"/>`, form15Note("c"), `<sound pan="30"/>`))
	r, _ := perf17Read(t, f, false)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	form15Route(t, r.Notation, local, "a", "b", "a", "b", "c")
	for i, v := range local.Notes {
		c, e := p.PlaybackForVisit(v.ID, musicxml.PlaybackSelection{})
		require.NoError(t, e)
		want := []int{0, 10, 0, 10, 20}[i]
		perf17Number(t, perf17Slot(t, c.State, "pan").Value, want, 1, "degrees")
	}
	// The right-end30 carrier was skipped at the jump and was never allowed
	// to act on an earlier note just because its numeric time met another phase.
	f = onePart(perf17Bar(form15Note("a"), backup("4"), `<sound pizzicato="yes"/>`, form15Note("b").withVoice("2")))
	r, d := perf17Read(t, f, false)
	p, pd = form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local = form15Local(t, pd)
	for _, v := range local.Notes {
		c, e := p.PlaybackForVisit(v.ID, musicxml.PlaybackSelection{})
		require.NoError(t, e)
		s := perf17Slot(t, c.State, "pizzicato")
		if v.Note == notationID(t, r.Notation, "a") {
			assert.Nil(t, s.Value)
			assert.Equal(t, "performance-state-absent", s.Reading.Reason)
		} else {
			perf17Flag(t, s.Value, true)
		}
	}
	assert.NotEmpty(t, d.Declarations)
}

func TestPerformance17UnknownReplayConditionPoisonsOnlyItsParameter(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", `<sound pizzicato="yes" soft-pedal="50"/>`, form15Note("a")), form15Bar("2", `<sound pizzicato="no" time-only=""/>`, form15Note("b")), form15Bar("3", `<sound pizzicato="yes"/>`, form15Note("c")))
	r, _ := perf17Read(t, f, false)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.Len(t, local.Notes, 3)
	for i, v := range local.Notes {
		c, e := p.PlaybackForVisit(v.ID, musicxml.PlaybackSelection{})
		require.NoError(t, e)
		perf17Number(t, perf17Slot(t, c.State, "soft-pedal").Value, 50, 1, "percent")
		s := perf17Slot(t, c.State, "pizzicato")
		if i == 1 {
			assert.Nil(t, s.Value)
			assert.Equal(t, "performance-state-unknown", s.Reading.Reason)
		} else {
			perf17Flag(t, s.Value, true)
		}
	}
}

func TestPerformance17SkippedInstrumentLineHasNoReplayState(t *testing.T) {
	t.Parallel()
	for _, interior := range []bool{false, true} {
		t.Run(fmt.Sprintf("interior=%t", interior), func(t *testing.T) {
			t.Parallel()
			// The returning endings occur in source order2,1. A boundary
			// is visited before its ending-skip; an interior sound is not.
			var before []any
			a := form15Note("a")
			if interior {
				before = append(before, forward("2", "1"))
				a = c4("2", "eighth").withAttrs(` id="a"`)
			}
			items := []any{`<barline location="left"><ending number="2" type="start"/></barline>`}
			items = append(items, before...)
			items = append(items, `<sound pan="0"><midi-instrument id="I1"><pan>90</pan></midi-instrument></sound>`, pitch14NoteRef(a, `<instrument id="I1"/>`), `<barline location="right"><ending number="2" type="stop"/><repeat direction="backward"/></barline>`)
			f := onePart(
				form15Bar("1", form15Forward(), form15Note("lead")),
				form15Bar("2", items...),
				form15Bar("3", `<barline location="left"><ending number="1" type="start"/></barline>`, `<sound pan="30"/>`, pitch14NoteRef(form15Note("b"), `<instrument id="I1"/>`), `<barline location="right"><ending number="1" type="stop"/><repeat direction="backward"/></barline>`),
				form15Bar("4", `<barline location="left"><ending number="3" type="start"/></barline>`, pitch14NoteRef(form15Note("last"), `<instrument id="I1"/>`), `<barline location="right"><ending number="3" type="stop"/></barline>`))
			f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"))}
			r, d := perf17Read(t, f, false)
			form, e := r.Notation.Form(d.Part)
			require.NoError(t, e)
			require.Len(t, form.Repeats, 3)
			p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: form.Repeats[1].Node, Total: new(uint64(3))}}})
			local := form15Local(t, pd)
			form15Route(t, r.Notation, local, "lead", "b", "lead", "a", "lead", "last")
			sounds := perf17Kinds(d, "sound")
			require.Len(t, sounds, 2)
			if interior {
				tempo16Fraction(t, sounds[0].Position.Boundary.Offset, 1, 8)
			} else {
				tempo16Fraction(t, sounds[0].Position.Boundary.Offset, 0, 1)
			}
			midi := perf17Only(t, d, "midi-instrument")
			pan := perf17Only(t, d, "pan")
			first, later := local.Notes[1], local.Notes[3]
			var skip musicxml.PerformanceStep
			for _, step := range local.Steps {
				if step.ID < first.Step && step.Transition == "ending-skip" {
					skip = step
				}
			}
			require.NotZero(t, skip.ID)
			assert.Equal(t, sounds[0].Position.Source.Measure, skip.From.Measure)
			assert.Equal(t, "start", skip.From.Edge)
			assert.Equal(t, skip.From, skip.To)
			assert.Equal(t, skip.Start, skip.End)
			ctx, e := p.Context(first.ID)
			require.NoError(t, e)
			var firstSoundSteps []uint64
			for _, encountered := range ctx.Encountered {
				if encountered.Node == sounds[0].Node {
					firstSoundSteps = append(firstSoundSteps, encountered.Step)
				}
			}
			if interior {
				assert.Empty(t, firstSoundSteps, "S1 is strictly inside the skipped ending")
			} else {
				assert.Equal(t, []uint64{skip.ID}, firstSoundSteps, "S1 is on the visited boundary")
			}
			selection := musicxml.PlaybackSelection{Instrument: notationID(t, r.Notation, "I1")}
			source, e := r.Notation.SourcePlayback(musicxml.PlaybackQuery{Part: d.Part, Note: notationID(t, r.Notation, "b"), Selection: selection})
			require.NoError(t, e)
			assert.Equal(t, "performance-value-conflict", perf17Slot(t, source.State, "pan").Reading.Reason)
			c, e := p.PlaybackForVisit(first.ID, selection)
			require.NoError(t, e)
			slot := perf17Slot(t, c.State, "pan")
			if interior {
				perf17Number(t, slot.Value, 30, 1, "degrees")
				assert.Equal(t, []musicxml.PlaybackEvidence{{Node: sounds[1].Node, Field: "@pan", Step: first.Step}}, slot.Sources)
				for _, app := range c.Encountered {
					assert.NotEqual(t, midi.Node, app.Evidence.Node)
				}
			} else {
				perf17Status(t, slot.Reading, score.ResolutionAmbiguous, "performance-value-conflict")
				assert.Nil(t, slot.Value)
				assert.Equal(t, []musicxml.PlaybackEvidence{{Node: pan.Node, Field: "#text", Step: skip.ID}, {Node: sounds[1].Node, Field: "@pan", Step: first.Step}}, slot.Sources)
			}
			ctx, e = p.Context(later.ID)
			require.NoError(t, e)
			var laterSoundSteps []uint64
			for _, encountered := range ctx.Encountered {
				if encountered.Node == sounds[0].Node && encountered.Step == later.Step {
					laterSoundSteps = append(laterSoundSteps, encountered.Step)
				}
			}
			assert.Equal(t, []uint64{later.Step}, laterSoundSteps, "S1 is reached before a")
			c, e = p.PlaybackForVisit(later.ID, selection)
			require.NoError(t, e)
			perf17Number(t, perf17Slot(t, c.State, "pan").Value, 90, 1, "degrees")
		})
	}
}

func TestPerformance17ReachedIsIndependentOfSelectedStaff(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("4"), timeSig("1", "4"), `<staves>2</staves>`), `<direction><direction-type><words>instruction</words></direction-type><staff>1</staff><sound pizzicato="yes"/></direction>`, form15Note("a").withStaff("1"), backup("4"), form15Note("b").withVoice("2").withStaff("2")))
	r, d := perf17Read(t, f, false)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	require.Len(t, local.Notes, 2)
	sound := perf17Only(t, d, "sound")
	visit := local.Notes[1]
	assert.Equal(t, notationID(t, r.Notation, "b"), visit.Note)
	var encountered []score.StructureID
	for _, item := range local.Context {
		if item.Step <= visit.Step {
			encountered = append(encountered, item.Node)
		}
	}
	require.Contains(t, encountered, sound.Node, "the carrier was actually visited")
	c, e := p.PlaybackForVisit(visit.ID, musicxml.PlaybackSelection{})
	require.NoError(t, e)
	for _, app := range c.Encountered {
		assert.NotEqual(t, sound.Node, app.Evidence.Node, "known incompatible carrier is filtered from this context")
	}
	app, e := p.PerformanceApplies(sound.Node, visit.ID, musicxml.PlaybackSelection{})
	require.NoError(t, e)
	if app.Reached == nil || !*app.Reached {
		perf17LogDTO(t, "IncompatibleStaffApplication", app)
	}
	assert.Equal(t, new(true), app.Reached)
	assert.Equal(t, new(false), app.Scope)
	assert.Equal(t, new(false), app.Active)
	tempo16Resolved(t, app.Reading)
}
