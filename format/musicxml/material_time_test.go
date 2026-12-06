package musicxml_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// C11-5: divisions is state, not a cursor stack; every explicit declaration survives.
func TestMaterialDivisionsMovesAndCrossMeasureQueries(t *testing.T) {
	t.Parallel()
	fixture := onePart(materialBar(c4("4", "quarter").withAttrs(` id="c"`),
		attributes(divisions("8")), pitched("D", 4, "4", "eighth").withAttrs(` id="d"`),
		backup("4"), forward("2", "2"), pitched("G", 3, "2", "16th").withVoice("2").withAttrs(` id="g"`)),
		meas("2", attributes(divisions("8")), c4("4", "eighth").withAttrs(` id="second"`)))
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		part := notationID(t, n, "P1")
		c, d, g := material(t, n, "c"), material(t, n, "d"), material(t, n, "g")
		assertMaterialTime(t, c, "0/1", "1/4", "1/4")
		assertMaterialTime(t, d, "1/4", "1/8", "3/8")
		assertMaterialTime(t, g, "5/16", "1/16", "3/8")
		decl, err := n.DivisionsChanges(part)
		require.NoError(t, err)
		require.Len(t, decl, 3)
		for i, want := range []float64{4, 8, 8} {
			assert.Equal(t, want, decl[i].Value)
			assert.Equal(t, fraction.FromInt(int(want)), decl[i].Exact)
			_, found, err := n.Source(decl[i].Node)
			require.NoError(t, err)
			assert.True(t, found)
		}
		assert.Equal(t, decl[0].Node, c.Time.DivisionsNode)
		assert.Equal(t, decl[1].Node, d.Time.DivisionsNode)
		assert.Equal(t, decl[1].Node, g.Time.DivisionsNode)
		assert.Equal(t, decl[2].Node, material(t, n, "second").Time.DivisionsNode)
		moves, err := n.CursorMoves(score.StructureScope{Part: part})
		require.NoError(t, err)
		require.Len(t, moves, 2)
		assert.Equal(t, musicxml.CursorBackup, moves[0].Kind)
		assert.Equal(t, musicxml.CursorForward, moves[1].Kind)
		for i, tc := range []struct{ from, to, length string }{{"3/8", "1/4", "1/8"}, {"1/4", "5/16", "1/16"}} {
			m := moves[i]
			require.NotNil(t, m.Time.Start)
			require.NotNil(t, m.To)
			assert.Equal(t, tc.from, m.Time.Start.Offset.String())
			assert.Equal(t, tc.to, m.To.Offset.String())
			assert.Equal(t, tc.length, m.Time.Length.String())
			assert.Nil(t, m.Time.End)
			assert.Equal(t, new(float64(8)), m.Time.Divisions)
			assert.Equal(t, decl[1].Node, m.Time.DivisionsNode)
			source, found, err := n.Source(m.Node)
			require.NoError(t, err)
			require.True(t, found)
			assert.Equal(t, string(m.Kind), source.Path[len(source.Path)-1].Element)
		}
		moveID := moves[0].Node
		moveMeasure, moveOrder, toOrder := moves[0].Time.Start.Measure, moves[0].Time.Start.Order, moves[0].To.Order
		moves[0].Node = 0
		moves[0].Kind = musicxml.CursorForward
		moves[0].To.Measure = 0
		moves[0].To.Offset = fraction.FromInt(9)
		moves[0].To.Order = 0
		moves[0].Time.Start.Measure = 0
		moves[0].Time.Start.Offset = fraction.FromInt(9)
		moves[0].Time.Start.Order = 0
		*moves[0].Time.Divisions = 99
		*moves[0].Time.SourceDuration = 99
		moves[0].Time.DivisionsNode = 0
		moves[0].Time.Length = fraction.Zero()
		freshMoves, err := n.CursorMoves(score.StructureScope{Part: part})
		require.NoError(t, err)
		require.Len(t, freshMoves, 2)
		assert.Equal(t, moveID, freshMoves[0].Node)
		assert.Equal(t, musicxml.CursorBackup, freshMoves[0].Kind)
		assert.Equal(t, moveMeasure, freshMoves[0].To.Measure)
		assert.Equal(t, toOrder, freshMoves[0].To.Order)
		assert.Equal(t, "1/4", freshMoves[0].To.Offset.String())
		assert.Equal(t, moveMeasure, freshMoves[0].Time.Start.Measure)
		assert.Equal(t, moveOrder, freshMoves[0].Time.Start.Order)
		assert.Equal(t, "3/8", freshMoves[0].Time.Start.Offset.String())
		assert.Equal(t, new(float64(8)), freshMoves[0].Time.Divisions)
		assert.Equal(t, new(float64(4)), freshMoves[0].Time.SourceDuration)
		assert.Equal(t, decl[1].Node, freshMoves[0].Time.DivisionsNode)
		assert.Equal(t, "1/8", freshMoves[0].Time.Length.String())
		assert.Nil(t, freshMoves[0].Time.End)
		rows, err := n.Notes(score.StructureScope{})
		require.NoError(t, err)
		assert.Len(t, rows, 4, "forward and synthetic gap rests are not source notes")
		second := material(t, n, "second")
		assert.Equal(t, []score.StructureID{second.Node}, materialIDs(materialSlice(t, r, c.Time.Start.Measure, fraction.FromInt(1))))
		assert.Empty(t, materialSlice(t, r, second.Time.Start.Measure, fraction.MustNew(1, 8)))
		partial, err := n.MaterialAt(score.StructureScope{Part: part}, score.StructurePoint{Measure: second.Time.Start.Measure, Offset: fraction.MustParse(fraction.MaxComponentString)})
		assert.ErrorIs(t, err, musicxml.ErrMaterialTime)
		assert.Nil(t, partial, "an overflowing absolute query cannot return an incomplete slice")
		assert.Equal(t, []score.StructureID{d.Node, g.Node}, materialIDs(materialSlice(t, r, c.Time.Start.Measure, fraction.MustNew(5, 16))))
	})
}

func TestMaterialCueGraceChordCombination(t *testing.T) {
	t.Parallel()
	fixture := onePart(materialBar(c4("4", "quarter").asCue().withAttrs(` id="cue"`),
		unpitchedNote("2", "eighth").asCue().withChord().withAttrs(` id="member"`),
		pitched("D", 4, "", "eighth").asGrace("<grace/>").asCue().withAttrs(` id="grace"`),
		pitched("D", 4, "4", "quarter").withAttrs(` id="ordinary"`)))
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		rows, err := n.Notes(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, rows, 4)
		assertMaterialTime(t, rows[0], "0/1", "1/4", "1/4")
		assertMaterialTime(t, rows[1], "0/1", "1/8", "1/8")
		assertMaterialTime(t, rows[2], "1/4", "0/1", "")
		assertMaterialTime(t, rows[3], "1/4", "1/4", "1/2")
		assert.True(t, rows[0].Cue)
		assert.True(t, rows[1].Cue)
		assert.True(t, rows[1].Chord)
		assert.Equal(t, musicxml.MaterialUnpitched, rows[1].Kind)
		assert.True(t, rows[2].Cue)
		assert.True(t, rows[2].Grace)
		assert.Equal(t, musicxml.PlaybackSilent, rows[2].Playback)
		sounds := r.Parts[0].Track.MustSounds()
		require.Len(t, sounds, 1)
		assert.Equal(t, "1/4", sounds[0].Time.Start.String())
	})
}

func TestMaterialScopeFiltersAndSourceRestDistinction(t *testing.T) {
	t.Parallel()
	fixture := xdoc{parts: []xpart{{id: "P1", measures: []xmeasure{materialBar(rest("4", "quarter").withStaff("1").withAttrs(` id="rest"`),
		forward("4", "1"), pitched("E", 4, "4", "quarter").withStaff("2").withAttrs(` id="e"`), backup("12"),
		pitched("G", 3, "4", "quarter").withVoice("2").withStaff("1").withAttrs(` id="g"`))}},
		{id: "P2", measures: []xmeasure{materialBar(c4("4", "quarter").withAttrs(` id="other"`))}},
		{id: "P3", measures: []xmeasure{materialBar()}}}}
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		part := notationID(t, n, "P1")
		s := notationStructure(t, n)
		row := material(t, n, "rest")
		occ := notationOccurrence(t, s, row.Node)
		assert.Equal(t, musicxml.MaterialRest, row.Kind)
		assertMaterialTime(t, row, "0/1", "1/4", "1/4")
		rows, err := n.Notes(score.StructureScope{Part: part, Voice: occ.Voice.Target, Staff: occ.Staff.Target})
		require.NoError(t, err)
		assert.Equal(t, []score.StructureID{row.Node}, materialIDs(rows))
		rows, err = n.Notes(score.StructureScope{Part: part, Staff: occ.Staff.Target})
		require.NoError(t, err)
		assert.Len(t, rows, 2)
		rows, err = n.Notes(score.StructureScope{Part: notationID(t, n, "P3")})
		require.NoError(t, err)
		assert.Empty(t, rows)
		_, err = n.Notes(score.StructureScope{Part: notationID(t, n, "P2"), Voice: occ.Voice.Target})
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		got, err := n.MaterialAt(score.StructureScope{Part: notationID(t, n, "P2")}, *row.Time.Start)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		assert.Nil(t, got)
		assert.Empty(t, materialSlice(t, r, row.Time.Start.Measure, fraction.MustNew(3, 8)), "forward has no source note")
		rows, err = n.MaterialAt(score.StructureScope{Part: part, Voice: occ.Voice.Target}, score.StructurePoint{Measure: row.Time.Start.Measure, Offset: fraction.Zero()})
		require.NoError(t, err)
		assert.Equal(t, []score.StructureID{row.Node}, materialIDs(rows))
	})
}

func TestMaterialUnavailableTimeDoesNotReturnPartialSlice(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			fixture := onePart(materialBar(c4("4", "quarter").withAttrs(` id="good"`), c4("4", "quarter").asGrace("<grace/>").asCue().withAttrs(` id="unusual"`)))
			text := fixture.partwise()
			if tw {
				text = fixture.timewise()
			}
			doc := decodeText(t, text)
			input := notationAliasCarriers(t, doc)
			require.Len(t, input.notes, 2)
			// An ignored grace source duration is retained without becoming an
			// interval. It must not corrupt otherwise representable queries.
			input.notes[1].Duration = new(mx.PositiveDivisions(math.NaN()))
			r, err := musicxml.Import(doc, musicxml.WithReport(false))
			require.NoError(t, err)
			same, err := musicxml.Import(doc, musicxml.WithReport(true))
			require.NoError(t, err)
			assert.True(t, r.Notation.Equal(same.Notation), "NaN source values and Report settings do not break material equality")
			m := material(t, r.Notation, "unusual")
			require.NotNil(t, m.Time.SourceDuration)
			assert.True(t, math.IsNaN(*m.Time.SourceDuration))
			assert.Nil(t, m.Time.End)
			assert.Len(t, materialSlice(t, r, material(t, r.Notation, "good").Time.Start.Measure, fraction.Zero()), 1)
		})
	}
}

func TestMaterialGraceBeforeDivisionsKeepsAbsentScale(t *testing.T) {
	t.Parallel()
	fixture := onePart(meas("1", attributes(timeSig("4", "4")),
		c4("", "").asGrace("<grace/>").withAttrs(` id="grace"`),
		attributes(divisions("4")), c4("4", "quarter").withAttrs(` id="main"`)))
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		m := material(t, r.Notation, "grace")
		assertMaterialTime(t, m, "0/1", "0/1", "")
		assert.Nil(t, m.Time.Divisions)
		assert.Zero(t, m.Time.DivisionsNode)
		assert.Nil(t, m.Rhythm.Type)
		assert.Equal(t, []score.StructureID{material(t, r.Notation, "main").Node}, materialIDs(materialSlice(t, r, m.Time.Start.Measure, fraction.Zero())))
	})
}

func TestMaterialUnrepresentableAbsoluteEndNeverReturnsPartialSlice(t *testing.T) {
	t.Parallel()
	// This is the reviewed range control from architecture, MaterialAt. The
	// local boundaries and the projected track end L+1 are all representable.
	// Only the long member's absolute end 2L exceeds MaxComponent.
	const sourceLength = "4e76"
	const exactLength = "40000000000000000000000000000000000000000000000000000000000000000000000000000"
	fixture := onePart(
		meas("1", attributes(divisions("0.25"), timeSig("4", "4")), c4(sourceLength, "").withAttrs(` id="first"`)),
		meas("2", c4("1", "").withAttrs(` id="head"`), pitched("E", 4, sourceLength, "").withChord().withAttrs(` id="long"`)))
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		m := material(t, n, "long")
		assertMaterialTime(t, m, "0/1", exactLength+"/1", exactLength+"/1")
		assertMaterialTime(t, material(t, n, "head"), "0/1", "1/1", "1/1")
		assert.Equal(t, new(float64(4e76)), m.Time.SourceDuration)
		rows, err := n.Notes(score.StructureScope{})
		require.NoError(t, err)
		assert.Len(t, rows, 3, "the long source member remains available")
		got, err := n.MaterialAt(score.StructureScope{Part: notationID(t, n, "P1")}, *m.Time.Start)
		require.ErrorIs(t, err, musicxml.ErrMaterialTime)
		assert.ErrorIs(t, err, fraction.ErrOutOfRange)
		assert.ErrorContains(t, err, fmt.Sprint(m.Node))
		assert.Nil(t, got, "returning only the head would be an incomplete answer")
		notationProblem(t, n, m.Node, "material-time-unavailable")
	})
}
