package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance15InternalCarriersDoNotCreateStepsOrFutureHistory(t *testing.T) {
	t.Parallel()
	for _, condition := range []string{"", ` time-only="2"`, ` time-only=""`} {
		t.Run(condition, func(t *testing.T) {
			t.Parallel()
			f := onePart(meas("1", attributes(divisions("4"), timeSig("3", "4")), form15Note("early"), `<sound tempo="61"`+condition+`/><listening><sync type="bar" time-only="1"/></listening>`, form15Note("late"), form15Note("last")))
			r, form := form15Read(t, f, false)
			sound := form15Sound(t, form, 61)
			p, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 1}})
			local := form15Local(t, d)
			require.True(t, local.Complete)
			require.Len(t, local.Steps, 1)
			require.Len(t, local.Notes, 3)
			rows := form15ContextByNode(local.Context, sound.Node)
			require.Len(t, rows, 1)
			assert.Equal(t, local.Steps[0].ID, rows[0].Step)
			form15Status(t, rows[0].Location, score.ResolutionResolved, "")
			form15Status(t, rows[0].Address, score.ResolutionResolved, "")
			early, e := p.Context(local.Notes[0].ID)
			require.NoError(t, e)
			assert.Empty(t, form15ContextByNode(early.Encountered, sound.Node))
			later, e := p.Context(local.Notes[1].ID)
			require.NoError(t, e)
			require.Len(t, form15ContextByNode(later.Encountered, sound.Node), 1)
			if condition == "" {
				assert.Len(t, form15ContextByNode(later.Applied, sound.Node), 1)
			} else {
				assert.Empty(t, form15ContextByNode(later.Applied, sound.Node))
				require.NotNil(t, rows[0].Condition)
				assert.Nil(t, rows[0].Condition.Active)
			}
			assert.Equal(t, new(float64(61)), rows[0].Tempo)
			source, e := r.Notation.PitchContextForNote(local.Notes[1].Note)
			require.NoError(t, e)
			assert.Equal(t, source, later.SourcePitch)
			// The internal carrier is atomic with its Step, so a one-visit budget
			// cannot return just the first note and omit later context.
			_, short := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: 1}})
			limited := form15Local(t, short)
			assert.False(t, limited.Complete)
			assert.Empty(t, limited.Notes)
			assert.Empty(t, limited.Steps)
			assert.Equal(t, "form-resource-limit", limited.Order.Reason)
		})
	}
}

func TestPerformance15RightAndNextLeftAreDifferentVisits(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), form15Note("a"), `<sound tempo="71" time-only="1,2"/>`, form15Backward(` times="2"`)), form15Bar("2", `<sound tempo="83"/>`, form15Note("b")))
	r, form := form15Read(t, f, false)
	right := form15Sound(t, form, 71)
	left := form15Sound(t, form, 83)
	p, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, d)
	require.True(t, local.Complete)
	form15Route(t, r.Notation, local, "a", "a", "b")
	rs := form15ContextByNode(local.Context, right.Node)
	ls := form15ContextByNode(local.Context, left.Node)
	require.Len(t, rs, 2)
	require.Len(t, ls, 1)
	assert.Equal(t, local.Notes[0].Step, rs[0].Step)
	assert.Equal(t, local.Notes[1].Step, rs[1].Step)
	assert.Equal(t, local.Notes[2].Step, ls[0].Step)
	for i, row := range rs {
		require.NotNil(t, row.Condition)
		assert.Equal(t, new(uint64(i+1)), row.Condition.Pass)
		assert.Equal(t, new(true), row.Condition.Active)
	}
	first, e := p.Context(local.Notes[0].ID)
	require.NoError(t, e)
	assert.Empty(t, form15ContextByNode(first.Encountered, right.Node))
	assert.Empty(t, form15ContextByNode(first.Encountered, left.Node))
	again, e := p.Context(local.Notes[1].ID)
	require.NoError(t, e)
	assert.Len(t, form15ContextByNode(again.Encountered, right.Node), 1)
	assert.Empty(t, form15ContextByNode(again.Encountered, left.Node))
	last, e := p.Context(local.Notes[2].ID)
	require.NoError(t, e)
	assert.Len(t, form15ContextByNode(last.Encountered, right.Node), 2)
	assert.Len(t, form15ContextByNode(last.Applied, left.Node), 1)
}

func TestPerformance15JumpLandingAndFineKeepOwnPass(t *testing.T) {
	t.Parallel()
	f := form15DS(`<sound segno="S" tempo="52"/>`)
	f.parts[0].measures[2].content = append(f.parts[0].measures[2].content, `<sound tempo="74" time-only="2"/>`)
	r, form := form15Read(t, f, false)
	landing := form15Sound(t, form, 52)
	exit := form15Sound(t, form, 74)
	p, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, d)
	require.True(t, local.Complete)
	land := form15ContextByNode(local.Context, landing.Node)
	require.Len(t, land, 2)
	for i, row := range land {
		require.NotNil(t, row.Condition)
		assert.Equal(t, new(uint64(i+1)), row.Condition.Pass)
		assert.Equal(t, "jump-profile", row.Condition.Basis)
	}
	ex := form15ContextByNode(local.Context, exit.Node)
	require.Len(t, ex, 2)
	assert.Equal(t, new(false), ex[0].Condition.Active)
	assert.Equal(t, new(true), ex[1].Condition.Active)
	ctx, e := p.Context(local.Notes[4].ID)
	require.NoError(t, e)
	assert.Len(t, form15ContextByNode(ctx.Encountered, landing.Node), 2)
	assert.Len(t, form15ContextByNode(ctx.Applied, landing.Node), 2)
	assert.Len(t, form15ContextByNode(ctx.Encountered, exit.Node), 1)
	assert.Empty(t, form15ContextByNode(ctx.Applied, exit.Node))
	// Reaching a target whose own exit remains active must be processed,
	// including a zero-width landing; it is not suppressed to force progress.
	loop := onePart(form15Bar("1", `<sound segno="S" fine="yes" time-only="2" tempo="99"/>`, form15Note("a")), form15Bar("2", form15Note("b"), `<sound dalsegno="S"/>`))
	lr, lf := form15Read(t, loop, false)
	_, ld := form15Performance(t, lr.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 10}})
	lp := form15Local(t, ld)
	require.True(t, lp.Complete)
	form15Route(t, lr.Notation, lp, "a", "b")
	require.NotEmpty(t, lp.Steps)
	terminal := lp.Steps[len(lp.Steps)-1]
	assert.Equal(t, terminal.From, terminal.To)
	assert.Equal(t, "fine", terminal.Transition)
	landingRows := form15ContextByNode(lp.Context, form15Sound(t, lf, 99).Node)
	require.Len(t, landingRows, 2)
	assert.Equal(t, terminal.ID, landingRows[1].Step)
	assert.Equal(t, new(uint64(2)), landingRows[1].Condition.Pass)

}

func TestPerformance15ContextAddressIsIndependentOfLocationAndNoteAssignment(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, definitions, change, noteRef, staff string
		address                                   score.StructureResolution
		applied                                   bool
	}{
		{"known", pitch14Instrument("I1"), `<midi-instrument id="I1"><midi-program>2</midi-program></midi-instrument>`, `<instrument id="I1"/>`, "", score.ResolutionResolved, true},
		{"missing reference", pitch14Instrument("I1"), `<midi-instrument id="missing"><midi-program>2</midi-program></midi-instrument>`, `<instrument id="I1"/>`, "", score.ResolutionMissing, false},
		{"different instrument", pitch14Instrument("I1") + pitch14Instrument("I2"), `<midi-instrument id="I2"><midi-program>2</midi-program></midi-instrument>`, `<instrument id="I1"/>`, "", score.ResolutionResolved, false},
		{"unknown note assignment", pitch14Instrument("I1") + pitch14Instrument("I2"), `<midi-instrument id="I1"><midi-program>2</midi-program></midi-instrument>`, `<instrument id="missing"/>`, "", score.ResolutionResolved, false},
		{"empty device target set", "", `<midi-device>dev</midi-device>`, "", "", score.ResolutionResolved, false},
		{"unknown staff", pitch14Instrument("I1"), `<midi-instrument id="I1"><midi-program>2</midi-program></midi-instrument>`, `<instrument id="I1"/>`, `<staff>0</staff>`, score.ResolutionUnavailable, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := onePart(form15Bar("1", direction(directionType(`<words>x</words>`), tc.staff, `<sound tempo="66">`+tc.change+`</sound>`), pitch14NoteRef(form15Note("a"), tc.noteRef)))
			f.scoreParts = []string{scorePart("P1", "Part", tc.definitions)}
			r, form := form15Read(t, f, false)
			sound := form15Sound(t, form, 66)
			p, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			local := form15Local(t, d)
			require.Len(t, local.Notes, 1)
			ctx, e := p.Context(local.Notes[0].ID)
			require.NoError(t, e)
			var changes []musicxml.ContextVisit
			for _, row := range local.Context {
				if row.Owner == sound.Node && row.Kind == "instrument-state" {
					changes = append(changes, row)
				}
			}
			require.Len(t, changes, 1)
			row := changes[0]
			assert.Equal(t, tc.address, row.Address.Resolution)
			form15Status(t, row.Location, score.ResolutionResolved, "")
			applied := form15ContextByNode(ctx.Applied, row.Node)
			assert.Equal(t, tc.applied, len(applied) == 1)
			if tc.name != "different instrument" {
				assert.Len(t, form15ContextByNode(ctx.Encountered, row.Node), 1)
			}
			if tc.name == "unknown note assignment" {
				assert.Empty(t, ctx.SourceInstruments)
				assert.Len(t, form15ContextByNode(ctx.Applied, sound.Node), 1)
				assert.Contains(t, ctx.Composition.Related, local.Notes[0].Note)
			}
			if tc.name == "empty device target set" {
				assert.Empty(t, row.Instruments)
				assert.Len(t, form15ContextByNode(ctx.Applied, sound.Node), 1)
			}
			if tc.address != score.ResolutionResolved {
				assert.NotEmpty(t, row.Address.Related)
			}
		})
	}
}

func TestPerformance15UnplacedContextHasNoInventedVisit(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(timeSig("4", "4")), direction(directionType(`<words>unplaced</words>`), `<offset sound="yes">1</offset><sound time-only="1"><midi-instrument id="I"><midi-program>2</midi-program></midi-instrument></sound>`), form15Note("grace").asGrace(`<grace/>`)))
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I"))}
	r, form := form15Read(t, f, false)
	require.Len(t, form.Carriers, 1)
	sound := form.Carriers[0]
	p, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, d)
	assert.Contains(t, local.Unplaced, sound.Node)
	assert.Empty(t, form15ContextByNode(local.Context, sound.Node))
	require.NotEmpty(t, local.Notes)
	ctx, e := p.Context(local.Notes[0].ID)
	require.NoError(t, e)
	rows := form15ContextByNode(ctx.Unplaced, sound.Node)
	require.Len(t, rows, 1)
	assert.Zero(t, rows[0].Step)
	form15Status(t, rows[0].Location, score.ResolutionUnavailable, "form-position-unavailable")
	form15Status(t, rows[0].Address, score.ResolutionResolved, "")
	require.NotNil(t, rows[0].Condition)
	assert.Nil(t, rows[0].Condition.Pass)
	assert.Nil(t, rows[0].Condition.Active)
	assert.Empty(t, form15ContextByNode(ctx.Applied, sound.Node))
}

func TestPerformance15InitialStateDoesNotResetOnRepeat(t *testing.T) {
	t.Parallel()
	f := form15Repeat(` times="2"`)
	f.scoreParts = []string{scorePart("P1", "Part", pitch14Instrument("I1"), `<midi-instrument id="I1"><midi-program>1</midi-program></midi-instrument>`)}
	r, _ := form15Read(t, f, false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	var initial []musicxml.ContextVisit
	for _, row := range p.Context {
		if row.Step == 0 {
			initial = append(initial, row)
		}
	}
	require.NotEmpty(t, initial)
	seen := map[score.StructureID]bool{}
	for _, row := range initial {
		assert.False(t, seen[row.Node])
		seen[row.Node] = true
		form15Status(t, row.Location, score.ResolutionResolved, "")
	}
	_, short := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxVisits: 1}})
	q := form15Local(t, short)
	assert.False(t, q.Complete)
	assert.Empty(t, q.Steps)
	assert.Empty(t, q.Notes)
	assert.Empty(t, q.Context, "initial group is indivisible")
}

func TestPerformance15NineConditionVisitsRetainParentPredicate(t *testing.T) {
	t.Parallel()
	r, f := form15Read(t, form15Nine("1,3"), false)
	_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, d)
	require.True(t, p.Complete)
	counts := map[score.StructureID]int{}
	for _, v := range p.Conditions {
		counts[v.Evaluation.Carrier]++
		require.NotNil(t, v.Evaluation.Pass)
		assert.Equal(t, new(*v.Evaluation.Pass != 2), v.Evaluation.Matches)
		assert.Equal(t, v.Evaluation.Matches, v.Evaluation.Active)
	}
	for _, c := range f.Conditions {
		assert.Equal(t, 3, counts[c.Node], fmt.Sprint(c.Carrier))
	}
}
