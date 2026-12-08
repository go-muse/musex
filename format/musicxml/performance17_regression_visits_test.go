package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance17ExplicitLocalApplicationKeepsItsOwnLastVisit(t *testing.T) {
	t.Parallel()
	f := onePart(form15Bar("1", form15Forward(), perf17Note("a", ` time-only="1"`, `<play><ipa>ɑ</ipa></play>`)), form15Bar("2", form15Note("b").withAttrs(` time-only="2"`), form15Backward(` times="2"`)))
	r, d := perf17Read(t, f, false)
	form, e := r.Notation.Form(d.Part)
	require.NoError(t, e)
	require.Len(t, form.Repeats, 2)
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	form15Route(t, r.Notation, local, "a", "b", "a", "b")
	ipa := perf17Only(t, d, "ipa")
	a := notationID(t, r.Notation, "a")
	for pass := range 2 {
		t.Run(fmt.Sprintf("pass%d", pass+1), func(t *testing.T) {
			own, other := local.Notes[2*pass], local.Notes[2*pass+1]
			assert.Equal(t, a, own.Note)
			assert.Equal(t, new(uint64(pass+1)), own.Condition.Pass)
			assert.Equal(t, new(uint64(pass+1)), other.Condition.Pass)
			assert.Equal(t, new(pass == 0), own.Condition.Matches)
			assert.Equal(t, new(pass == 1), other.Condition.Matches)
			for _, tc := range []struct {
				name   string
				target musicxml.NoteVisit
				scope  bool
			}{{"own", own, true}, {"other", other, false}} {
				t.Run(tc.name, func(t *testing.T) {
					app, e := p.PerformanceApplies(ipa.Node, tc.target.ID, musicxml.PlaybackSelection{})
					require.NoError(t, e)
					assert.Equal(t, musicxml.PlaybackEvidence{Node: ipa.Node, Step: own.Step, Visit: own.ID}, app.Evidence)
					assert.Equal(t, new(true), app.Reached)
					assert.Equal(t, new(tc.scope), app.Scope)
					assert.Equal(t, new(tc.scope && pass == 0), app.Active)
					tempo16Resolved(t, app.Reading)
					require.Len(t, app.Conditions, 1)
					condition := app.Conditions[0]
					assert.Equal(t, a, condition.Carrier)
					assert.Equal(t, form.Repeats[1].Node, condition.Scope)
					assert.Equal(t, new(uint64(pass+1)), condition.Pass)
					assert.Equal(t, "repeat", condition.Basis)
					assert.Equal(t, new(pass == 0), condition.Matches)
					assert.Equal(t, new(pass == 0), condition.Active)
					tempo16Resolved(t, condition.Reading)
				})
			}
			context, e := p.PlaybackForVisit(other.ID, musicxml.PlaybackSelection{})
			require.NoError(t, e)
			for _, app := range context.Encountered {
				assert.NotEqual(t, ipa.Node, app.Evidence.Node, "explicit historical applicability does not broaden note-local scope")
			}
		})
	}
}

func TestPerformance17BarlineMarkersFollowTheVisitedBoundaryPhase(t *testing.T) {
	t.Parallel()
	f := onePart(
		form15Bar("1", form15Forward(), form15Note("a"), `<barline location="right"><wavy-line type="continue" number="1"/><repeat direction="backward" times="2"/></barline>`),
		form15Bar("2", `<barline location="left"><wavy-line type="continue" number="2"/></barline>`, form15Note("b")))
	r, d := perf17Read(t, f, false)
	form, e := r.Notation.Form(d.Part)
	require.NoError(t, e)
	markers := perf17Kinds(d, "wavy-line")
	require.Len(t, markers, 2)
	for _, marker := range markers {
		field := perf17Field(t, marker, "@type")
		require.NotNil(t, field.Raw)
		assert.Equal(t, "continue", field.Raw.Text)
		perf17Text(t, field.Value, "token", "continue")
		var carriers []musicxml.FormCarrier
		for _, carrier := range form.Carriers {
			if carrier.Node == marker.Owner {
				carriers = append(carriers, carrier)
			}
		}
		require.Len(t, carriers, 1)
		assert.Equal(t, "barline", carriers[0].Kind)
		assert.Equal(t, carriers[0].Position, marker.Position)
	}
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	local := form15Local(t, pd)
	form15Route(t, r.Notation, local, "a", "a", "b")
	require.Len(t, local.Steps, 3)
	assert.Equal(t, "repeat", local.Steps[0].Transition)
	assert.Equal(t, "next", local.Steps[1].Transition)
	require.Len(t, form.Repeats, 2)
	assert.Equal(t, markers[0].Owner, form.Repeats[1].Barline)
	assert.Contains(t, local.Steps[0].Via, form.Repeats[1].Node)
	for i := range 2 {
		assert.Equal(t, []musicxml.PerformancePass{{Scope: form.Repeats[1].Node, Kind: "repeat", Pass: uint64(i + 1)}}, local.Steps[i].Passes)
		assert.Equal(t, new(uint64(i+1)), local.Notes[i].Condition.Pass)
	}
	require.NotNil(t, markers[0].Position.Boundary)
	require.NotNil(t, markers[1].Position.Boundary)
	assert.Equal(t, "end", markers[0].Position.Boundary.Edge)
	assert.Equal(t, "start", markers[1].Position.Boundary.Edge)
	assert.Equal(t, local.Steps[0].To, *markers[0].Position.Boundary)
	assert.Equal(t, local.Steps[1].To, *markers[0].Position.Boundary)
	assert.Equal(t, local.Steps[2].From, *markers[1].Position.Boundary)
	assert.Equal(t, local.Steps[0].End, local.Notes[1].Start, "repeat landing shares a number, not the next measure's entry phase")
	for i, visit := range local.Notes {
		t.Run(fmt.Sprintf("visit%d", i), func(t *testing.T) {
			context, e := p.PlaybackForVisit(visit.ID, musicxml.PlaybackSelection{})
			require.NoError(t, e)
			for j, marker := range markers {
				t.Run(fmt.Sprintf("marker%d", j), func(t *testing.T) {
					step := uint64(0)
					if j == 0 && i > 0 {
						step = local.Steps[i-1].ID
					}
					if j == 1 && i == 2 {
						step = local.Steps[2].ID
					}
					app, e := p.PerformanceApplies(marker.Node, visit.ID, musicxml.PlaybackSelection{})
					require.NoError(t, e)
					assert.Equal(t, new(step != 0), app.Reached)
					assert.Equal(t, new(step != 0), app.Active)
					assert.Equal(t, new(true), app.Scope)
					tempo16Resolved(t, app.Reading)
					var encountered []musicxml.PlaybackApplication
					for _, row := range context.Encountered {
						if row.Evidence.Node == marker.Node {
							encountered = append(encountered, row)
						}
					}
					if step == 0 {
						assert.Empty(t, encountered)
					} else {
						assert.Equal(t, musicxml.PlaybackEvidence{Node: marker.Node, Step: step}, app.Evidence)
						assert.Empty(t, app.Conditions, "barline is not a time-only carrier")
						require.NotEmpty(t, encountered)
						assert.Equal(t, app.Evidence, encountered[len(encountered)-1].Evidence)
					}
				})
			}
		})
	}
}
