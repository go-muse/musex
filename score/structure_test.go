package score_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func structureFixture() score.StructureData {
	point := score.StructurePoint{Measure: 5, Offset: fraction.MustNew(0, 1)}
	return score.StructureData{
		Nodes: []score.StructureNode{
			{ID: 90, Kind: score.StructureGroup}, {ID: 1, Kind: score.StructurePart},
			{ID: 2, Kind: score.StructureVoice, Parent: 1}, {ID: 3, Kind: score.StructureStaff, Parent: 1, StaffNumber: 2}, {ID: 4, Kind: score.StructureStaff, Parent: 1, StaffNumber: 1},
			{ID: 5, Kind: score.StructureMeasure, Parent: 1}, {ID: 6, Kind: score.StructureMeasure, Parent: 1},
			{ID: 7, Kind: score.StructureEvent, Parent: 5}, {ID: 8, Kind: score.StructureEvent, Parent: 5}, {ID: 9, Kind: score.StructureEvent, Parent: 5},
			{ID: 10, Kind: score.StructureAnnotation, Parent: 5}, {ID: 11, Kind: score.StructureAnnotation, Parent: 5}, {ID: 12, Kind: score.StructureAnnotation, Parent: 5}, {ID: 13, Kind: score.StructureAnnotation, Parent: 5},
			{ID: 14, Kind: score.StructurePrint, Parent: 5}, {ID: 15, Kind: score.StructureInstrument, Parent: 1}, {ID: 16, Kind: score.StructurePlayer, Parent: 1}, {ID: 17, Kind: score.StructureGroup, Parent: 1},
			{ID: 20, Kind: score.StructurePart}, {ID: 21, Kind: score.StructureVoice, Parent: 20}, {ID: 22, Kind: score.StructureStaff, Parent: 20, StaffNumber: 1}, {ID: 23, Kind: score.StructureMeasure, Parent: 20},
		},
		Occurrences: []score.StructureOccurrence{
			{Node: 7, Part: 1, Voice: score.StructureBinding{Target: 2, Origin: score.OriginExplicit}, Staff: score.StructureBinding{Target: 4, Origin: score.OriginExplicit}, Point: &point},
			{Node: 8, Part: 1, Voice: score.StructureBinding{Target: 2, Origin: score.OriginDerived, Rule: "voice", Evidence: []score.StructureID{7}}, Staff: score.StructureBinding{Target: 3, Origin: score.OriginDefault, Rule: "staff", Evidence: []score.StructureID{7}}, Point: new(point)},
			{Node: 9, Part: 1, Voice: score.StructureBinding{Origin: score.OriginUnavailable, Evidence: []score.StructureID{7}}},
		},
		Relations: []score.StructureRelation{
			{ID: 10, Kind: score.RelationMembership, From: 90, Targets: []score.StructureID{1, 20}, Resolution: score.ResolutionResolved},
			{ID: 11, Kind: score.RelationChord, From: 7, Targets: []score.StructureID{8}, Resolution: score.ResolutionResolved},
			{ID: 12, Kind: score.RelationReference, From: 7, Targets: []score.StructureID{7}, Resolution: score.ResolutionResolved},
			{ID: 13, Kind: score.RelationReference, From: 9, Targets: []score.StructureID{2, 21}, Resolution: score.ResolutionAmbiguous},
		},
	}
}

func structureSnapshot(t *testing.T, d score.StructureData) *score.Structure {
	t.Helper()
	s, e := score.NewStructure(d)
	require.NoError(t, e)
	require.NotNil(t, s)
	require.True(t, s.IsSet())
	return s
}
func structureIDs(ns []score.StructureNode) []score.StructureID {
	var ids []score.StructureID
	for _, n := range ns {
		ids = append(ids, n.ID)
	}
	return ids
}
func structureFailure(t *testing.T, e error) {
	t.Helper()
	require.ErrorIs(t, e, score.ErrStructure)
	typed, ok := errors.AsType[*score.StructureError](e)
	require.True(t, ok)
	require.NotNil(t, typed)
	assert.NotEmpty(t, typed.Field)
	assert.ErrorIs(t, typed.Cause, score.ErrStructure)
}

func TestStructureUnsetAndEmpty(t *testing.T) {
	t.Parallel()
	var absent *score.Structure
	zero := &score.Structure{}
	assert.False(t, absent.IsSet())
	assert.False(t, zero.IsSet())
	assert.True(t, absent.Equal(zero))
	assert.True(t, zero.Equal(absent))
	for _, s := range []*score.Structure{absent, zero} {
		_, e := s.Data()
		assert.ErrorIs(t, e, score.ErrUnset)
		_, _, e = s.Node(1)
		assert.ErrorIs(t, e, score.ErrUnset)
		_, e = s.Children(0, 0)
		assert.ErrorIs(t, e, score.ErrUnset)
		_, e = s.Parts()
		assert.ErrorIs(t, e, score.ErrUnset)
		_, e = s.Voices(1)
		assert.ErrorIs(t, e, score.ErrUnset)
		_, e = s.Staves(1)
		assert.ErrorIs(t, e, score.ErrUnset)
		_, e = s.Occurrences(score.StructureScope{})
		assert.ErrorIs(t, e, score.ErrUnset)
		_, e = s.Relations(1)
		assert.ErrorIs(t, e, score.ErrUnset)
		_, e = s.History("key", score.StructureScope{})
		assert.ErrorIs(t, e, score.ErrUnset)
		_, _, e = s.ContextAt("key", score.StructureScope{}, score.StructurePoint{})
		assert.ErrorIs(t, e, score.ErrUnset)
	}
	empty := structureSnapshot(t, score.StructureData{})
	assert.False(t, empty.Equal(absent))
	assert.False(t, absent.Equal(empty))
	assert.True(t, empty.Equal(structureSnapshot(t, score.StructureData{Nodes: []score.StructureNode{}, Context: []score.ContextChange{}})))
	ns, e := empty.Parts()
	require.NoError(t, e)
	assert.Nil(t, ns)
	d, e := empty.Data()
	require.NoError(t, e)
	assert.Equal(t, score.StructureData{}, d)
}

func TestStructureMembershipAndQueries(t *testing.T) {
	t.Parallel()
	s := structureSnapshot(t, structureFixture())
	p, e := s.Parts()
	require.NoError(t, e)
	assert.Equal(t, []score.StructureID{1, 20}, structureIDs(p))
	roots, e := s.Children(0, 0)
	require.NoError(t, e)
	assert.Equal(t, []score.StructureID{90, 1, 20}, structureIDs(roots))
	voices, e := s.Voices(1)
	require.NoError(t, e)
	assert.Equal(t, []score.StructureID{2}, structureIDs(voices))
	staves, e := s.Staves(1)
	require.NoError(t, e)
	assert.Equal(t, []score.StructureID{4, 3}, structureIDs(staves))
	measures, e := s.Children(1, score.StructureMeasure)
	require.NoError(t, e)
	assert.Equal(t, []score.StructureID{5, 6}, structureIDs(measures))
	all, e := s.Occurrences(score.StructureScope{})
	require.NoError(t, e)
	require.Len(t, all, 3)
	v, e := s.Occurrences(score.StructureScope{Part: 1, Voice: 2})
	require.NoError(t, e)
	require.Len(t, v, 2)
	assert.Equal(t, score.StructureID(4), v[0].Staff.Target)
	assert.Equal(t, score.StructureID(3), v[1].Staff.Target)
	exact, e := s.Occurrences(score.StructureScope{Part: 1, Voice: 2, Staff: 3})
	require.NoError(t, e)
	require.Len(t, exact, 1)
	assert.Equal(t, score.StructureID(8), exact[0].Node)
	none, e := s.Occurrences(score.StructureScope{Part: 20})
	require.NoError(t, e)
	assert.Nil(t, none)
	node, found, e := s.Node(999)
	require.NoError(t, e)
	assert.False(t, found)
	assert.Equal(t, score.StructureNode{}, node)
	rel, e := s.Relations(7)
	require.NoError(t, e)
	require.Len(t, rel, 2)
	assert.Equal(t, score.StructureID(11), rel[0].ID)
	assert.Equal(t, score.StructureID(12), rel[1].ID)
	byID, e := s.Relations(11)
	require.NoError(t, e)
	require.Len(t, byID, 1)
	assert.Equal(t, rel[0], byID[0])
}

func TestStructureInvalidGraph(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(*score.StructureData)
	}{
		{"zero ID", func(d *score.StructureData) { d.Nodes[0].ID = 0 }}, {"duplicate ID", func(d *score.StructureData) { d.Nodes[1].ID = 90 }}, {"invalid kind", func(d *score.StructureData) { d.Nodes[0].Kind = 255 }},
		{"missing parent", func(d *score.StructureData) { d.Nodes[2].Parent = 999 }}, {"later parent", func(d *score.StructureData) { d.Nodes[2].Parent = 20 }}, {"cycle", func(d *score.StructureData) { d.Nodes[1].Parent = 1 }}, {"part child", func(d *score.StructureData) { d.Nodes[18].Parent = 1 }},
		{"voice root", func(d *score.StructureData) { d.Nodes[2].Parent = 0 }}, {"event under part", func(d *score.StructureData) { d.Nodes[7].Parent = 1 }}, {"print under voice", func(d *score.StructureData) { d.Nodes[14].Parent = 2 }},
		{"staff zero", func(d *score.StructureData) { d.Nodes[3].StaffNumber = 0 }}, {"staff duplicate", func(d *score.StructureData) { d.Nodes[3].StaffNumber = 1 }}, {"nonstaff number", func(d *score.StructureData) { d.Nodes[2].StaffNumber = 1 }},
		{"occurrence unknown", func(d *score.StructureData) { d.Occurrences[0].Node = 999 }}, {"occurrence duplicate", func(d *score.StructureData) { d.Occurrences = append(d.Occurrences, d.Occurrences[0]) }}, {"foreign part", func(d *score.StructureData) { d.Occurrences[0].Part = 20 }},
		{"voice wrong kind", func(d *score.StructureData) { d.Occurrences[0].Voice.Target = 4 }}, {"voice foreign", func(d *score.StructureData) { d.Occurrences[0].Voice.Target = 21 }}, {"staff foreign", func(d *score.StructureData) { d.Occurrences[0].Staff.Target = 22 }},
		{"invalid origin", func(d *score.StructureData) { d.Occurrences[0].Voice.Origin = 255 }}, {"absent target", func(d *score.StructureData) { d.Occurrences[0].Voice.Origin = score.OriginAbsent }}, {"explicit zero", func(d *score.StructureData) { d.Occurrences[0].Voice.Target = 0 }}, {"explicit rule", func(d *score.StructureData) { d.Occurrences[0].Voice.Rule = "guessed" }},
		{"default blank rule", func(d *score.StructureData) { d.Occurrences[1].Staff.Rule = " \t" }}, {"derived missing rule", func(d *score.StructureData) { d.Occurrences[1].Voice.Rule = "" }}, {"unavailable target", func(d *score.StructureData) { d.Occurrences[2].Voice.Target = 2 }}, {"unavailable rule", func(d *score.StructureData) { d.Occurrences[2].Voice.Rule = "guessed" }}, {"absent evidence", func(d *score.StructureData) { d.Occurrences[2].Voice.Origin = score.OriginAbsent }},
		{"unknown evidence", func(d *score.StructureData) { d.Occurrences[1].Voice.Evidence[0] = 999 }}, {"duplicate evidence", func(d *score.StructureData) { d.Occurrences[1].Voice.Evidence = []score.StructureID{7, 7} }}, {"foreign measure", func(d *score.StructureData) { d.Occurrences[0].Point.Measure = 23 }}, {"invalid fraction", func(d *score.StructureData) { d.Occurrences[0].Point.Offset = fraction.Fraction{} }},
		{"relation wrong ID", func(d *score.StructureData) { d.Relations[0].ID = 1 }}, {"relation unknown from", func(d *score.StructureData) { d.Relations[0].From = 999 }}, {"relation kind", func(d *score.StructureData) { d.Relations[0].Kind = 255 }}, {"relation resolution", func(d *score.StructureData) { d.Relations[0].Resolution = 255 }}, {"relation target", func(d *score.StructureData) { d.Relations[0].Targets[0] = 999 }}, {"duplicate target", func(d *score.StructureData) { d.Relations[0].Targets[1] = 1 }},
		{"missing targets", func(d *score.StructureData) { d.Relations[0].Resolution = score.ResolutionMissing }}, {"external targets", func(d *score.StructureData) { d.Relations[0].Resolution = score.ResolutionExternal }}, {"unavailable targets", func(d *score.StructureData) { d.Relations[0].Resolution = score.ResolutionUnavailable }}, {"ambiguous single", func(d *score.StructureData) { d.Relations[3].Targets = []score.StructureID{2} }}, {"ambiguous order", func(d *score.StructureData) { d.Relations[3].Targets = []score.StructureID{21, 2} }},
		{"chord empty", func(d *score.StructureData) { d.Relations[1].Targets = nil }}, {"chord self", func(d *score.StructureData) { d.Relations[1].Targets = []score.StructureID{7} }}, {"chord wrong kind", func(d *score.StructureData) { d.Relations[1].Targets = []score.StructureID{2} }}, {"membership from", func(d *score.StructureData) { d.Relations[0].From = 1 }}, {"membership target", func(d *score.StructureData) { d.Relations[0].Targets = []score.StructureID{2} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := structureFixture()
			tt.change(&d)
			s, e := score.NewStructure(d)
			assert.Nil(t, s)
			structureFailure(t, e)
		})
	}
}

func TestStructureQueryErrors(t *testing.T) {
	t.Parallel()
	s := structureSnapshot(t, structureFixture())
	tests := []struct {
		name string
		call func() error
	}{
		{"zero node", func() error { _, _, e := s.Node(0); return e }}, {"unknown parent", func() error { _, e := s.Children(999, 0); return e }}, {"kind", func() error { _, e := s.Children(0, 255); return e }}, {"voices wrong kind", func() error { _, e := s.Voices(2); return e }}, {"staves zero", func() error { _, e := s.Staves(0); return e }},
		{"scope unknown", func() error { _, e := s.Occurrences(score.StructureScope{Part: 999}); return e }}, {"voice no part", func() error { _, e := s.Occurrences(score.StructureScope{Voice: 2}); return e }}, {"foreign voice", func() error { _, e := s.Occurrences(score.StructureScope{Part: 1, Voice: 21}); return e }}, {"foreign staff", func() error { _, e := s.Occurrences(score.StructureScope{Part: 1, Staff: 22}); return e }},
		{"unknown relation", func() error { _, e := s.Relations(999); return e }}, {"zero relation", func() error { _, e := s.Relations(0); return e }}, {"blank key", func() error { _, e := s.History(" \t", score.StructureScope{Part: 1}); return e }},
		{"document point", func() error {
			_, _, e := s.ContextAt("key", score.StructureScope{}, score.StructurePoint{Measure: 5, Offset: fraction.MustNew(0, 1)})
			return e
		}}, {"foreign point", func() error {
			_, _, e := s.ContextAt("key", score.StructureScope{Part: 1}, score.StructurePoint{Measure: 23, Offset: fraction.MustNew(0, 1)})
			return e
		}}, {"invalid point", func() error {
			_, _, e := s.ContextAt("key", score.StructureScope{Part: 1}, score.StructurePoint{Measure: 5})
			return e
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); structureFailure(t, tt.call()) })
	}
}

func structureHistoryFixture() score.StructureData {
	d := structureFixture()
	scope := score.StructureScope{Part: 1}
	d.Context = []score.ContextChange{
		{Node: 10, Key: "key", Scope: scope, Point: score.StructurePoint{Measure: 6, Offset: fraction.MustNew(0, 1)}, Presence: score.PresenceValue, Interpreted: true},
		{Node: 11, Key: "key", Scope: scope, Point: score.StructurePoint{Measure: 5, Offset: fraction.MustNew(-1, 4)}, Presence: score.PresenceValue, Interpreted: true},
		{Node: 12, Key: "key", Scope: scope, Point: score.StructurePoint{Measure: 5, Offset: fraction.MustNew(0, 1), Order: 1}, Presence: score.PresenceEmpty},
		{Node: 13, Key: "key", Scope: scope, Point: score.StructurePoint{Measure: 5, Offset: fraction.MustNew(0, 1), Order: 2}, Presence: score.PresenceValue},
		{Node: 14, Key: "key", Scope: score.StructureScope{Part: 1, Staff: 4}, Point: score.StructurePoint{Measure: 5, Offset: fraction.MustNew(0, 1)}, Presence: score.PresenceValue},
		{Node: 15, Key: "future", Scope: scope, Point: score.StructurePoint{Measure: 5, Offset: fraction.MustNew(0, 1)}, Presence: score.PresenceAbsent},
	}
	return d
}

func TestStructureHistory(t *testing.T) {
	t.Parallel()
	s := structureSnapshot(t, structureHistoryFixture())
	scope := score.StructureScope{Part: 1}
	h, e := s.History("key", scope)
	require.NoError(t, e)
	require.Len(t, h, 4)
	ids := []score.StructureID{}
	for _, c := range h {
		ids = append(ids, c.Node)
	}
	assert.Equal(t, []score.StructureID{11, 12, 13, 10}, ids)
	tests := []struct {
		name string
		at   score.StructurePoint
		want score.StructureID
	}{
		{"before", score.StructurePoint{Measure: 5, Offset: fraction.MustNew(-1, 2)}, 0}, {"negative exact", score.StructurePoint{Measure: 5, Offset: fraction.MustNew(-1, 4)}, 11},
		{"empty", score.StructurePoint{Measure: 5, Offset: fraction.MustNew(0, 1), Order: 1}, 12}, {"uninterpreted", score.StructurePoint{Measure: 5, Offset: fraction.MustNew(0, 1), Order: 2}, 13},
		{"absence no reset", score.StructurePoint{Measure: 5, Offset: fraction.MustNew(5, 1)}, 13}, {"next measure", score.StructurePoint{Measure: 6, Offset: fraction.MustNew(0, 1)}, 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c, found, e := s.ContextAt("key", scope, tt.at)
			require.NoError(t, e)
			assert.Equal(t, tt.want != 0, found)
			assert.Equal(t, tt.want, c.Node)
		})
	}
	exact, e := s.History("key", score.StructureScope{Part: 1, Staff: 4})
	require.NoError(t, e)
	require.Len(t, exact, 1)
	assert.Equal(t, score.StructureID(14), exact[0].Node)
	none, e := s.History("key", score.StructureScope{Part: 1, Staff: 3})
	require.NoError(t, e)
	assert.Nil(t, none)
	none, e = s.History("key", score.StructureScope{})
	require.NoError(t, e)
	assert.Nil(t, none)
}

func TestStructureInvalidHistory(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(*score.StructureData)
	}{
		{"duplicate node", func(d *score.StructureData) { d.Context[1].Node = 10 }}, {"unknown node", func(d *score.StructureData) { d.Context[0].Node = 999 }}, {"blank key", func(d *score.StructureData) { d.Context[0].Key = " " }}, {"document scope", func(d *score.StructureData) { d.Context[0].Scope = score.StructureScope{} }}, {"foreign scope", func(d *score.StructureData) { d.Context[0].Scope.Part = 20 }}, {"foreign staff", func(d *score.StructureData) { d.Context[0].Scope.Staff = 22 }}, {"foreign point", func(d *score.StructureData) { d.Context[0].Point.Measure = 23 }}, {"invalid fraction", func(d *score.StructureData) { d.Context[0].Point.Offset = fraction.Fraction{} }}, {"presence", func(d *score.StructureData) { d.Context[0].Presence = 255 }}, {"interpreted absent", func(d *score.StructureData) { d.Context[5].Interpreted = true }}, {"occurrence mismatch", func(d *score.StructureData) { d.Context[0].Node = 7 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := structureHistoryFixture()
			tt.change(&d)
			s, e := score.NewStructure(d)
			assert.Nil(t, s)
			structureFailure(t, e)
		})
	}
}

func TestStructureOwnershipAndEqual(t *testing.T) {
	t.Parallel()
	input := structureHistoryFixture()
	s := structureSnapshot(t, input)
	want := structureSnapshot(t, structureHistoryFixture())
	input.Nodes[0].ID = 999
	input.Occurrences[0].Point.Order = 999
	input.Occurrences[1].Staff.Evidence[0] = 999
	input.Relations[0].Targets[0] = 999
	input.Context[0].Key = "changed"
	assert.True(t, s.Equal(want))
	data, e := s.Data()
	require.NoError(t, e)
	data.Nodes[0].ID = 999
	data.Occurrences[0].Point.Order = 999
	data.Occurrences[1].Staff.Evidence[0] = 999
	data.Relations[0].Targets[0] = 999
	data.Context[0].Key = "changed"
	occ, e := s.Occurrences(score.StructureScope{})
	require.NoError(t, e)
	occ[0].Point.Order = 999
	occ[1].Staff.Evidence[0] = 999
	rel, e := s.Relations(90)
	require.NoError(t, e)
	rel[0].Targets[0] = 999
	h, e := s.History("key", score.StructureScope{Part: 1})
	require.NoError(t, e)
	h[0].Key = "changed"
	assert.True(t, s.Equal(want))
	copyValue := *s
	*s = score.Structure{}
	assert.True(t, copyValue.Equal(want))
	renamed := structureHistoryFixture()
	rename := func(id score.StructureID) score.StructureID {
		if id == 0 {
			return 0
		}
		return id + 1000
	}
	for i := range renamed.Nodes {
		n := &renamed.Nodes[i]
		n.ID = rename(n.ID)
		n.Parent = rename(n.Parent)
	}
	for i := range renamed.Occurrences {
		o := &renamed.Occurrences[i]
		o.Node = rename(o.Node)
		o.Part = rename(o.Part)
		for _, b := range []*score.StructureBinding{&o.Voice, &o.Staff} {
			b.Target = rename(b.Target)
			for j := range b.Evidence {
				b.Evidence[j] = rename(b.Evidence[j])
			}
		}
		if o.Point != nil {
			o.Point.Measure = rename(o.Point.Measure)
		}
	}
	for i := range renamed.Relations {
		r := &renamed.Relations[i]
		r.ID = rename(r.ID)
		r.From = rename(r.From)
		for j := range r.Targets {
			r.Targets[j] = rename(r.Targets[j])
		}
	}
	for i := range renamed.Context {
		c := &renamed.Context[i]
		c.Node = rename(c.Node)
		c.Scope.Part = rename(c.Scope.Part)
		c.Scope.Voice = rename(c.Scope.Voice)
		c.Scope.Staff = rename(c.Scope.Staff)
		c.Point.Measure = rename(c.Point.Measure)
	}
	assert.True(t, want.Equal(structureSnapshot(t, renamed)))
	changed := structureHistoryFixture()
	changed.Occurrences[1].Staff.Origin = score.OriginDerived
	assert.False(t, want.Equal(structureSnapshot(t, changed)))
	changed = structureHistoryFixture()
	changed.Context[0].Interpreted = false
	assert.False(t, want.Equal(structureSnapshot(t, changed)))
}

func TestStructureMustAndErrorMethods(t *testing.T) {
	t.Parallel()
	assert.True(t, score.MustNewStructure(score.StructureData{}).IsSet())
	var got any
	func() {
		defer func() { got = recover() }()
		score.MustNewStructure(score.StructureData{Nodes: []score.StructureNode{{ID: 0, Kind: score.StructurePart}}})
	}()
	e, ok := got.(error)
	require.True(t, ok)
	structureFailure(t, e)
	var absent *score.StructureError
	assert.Equal(t, "<nil>", absent.Error())
	assert.NoError(t, absent.Unwrap())
	noCause := &score.StructureError{Node: 1, Field: "node"}
	assert.NotEmpty(t, noCause.Error())
	assert.NoError(t, noCause.Unwrap())
	cause := errors.New("cause")
	assert.ErrorIs(t, &score.StructureError{Node: 1, Field: "node", Cause: cause}, cause)
}

func TestStructureConcurrentReads(t *testing.T) {
	t.Parallel()
	s := structureSnapshot(t, structureHistoryFixture())
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for range 20 {
				d, e := s.Data()
				assert.NoError(t, e)
				derived, e := score.NewStructure(d)
				assert.NoError(t, e)
				assert.True(t, s.Equal(derived))
				if len(d.Relations) > 0 {
					d.Relations[0].Targets[0] = 999
				}
				_, e = s.History("key", score.StructureScope{Part: 1})
				assert.NoError(t, e)
			}
		})
	}
	workers.Wait()
}

func TestStructureEmptyMembershipAndReferenceCycles(t *testing.T) {
	t.Parallel()
	d := structureFixture()
	d.Relations[0].Targets = nil
	d.Relations[1] = score.StructureRelation{ID: 11, Kind: score.RelationReference, From: 7, Targets: []score.StructureID{8}, Resolution: score.ResolutionResolved}
	d.Relations[2] = score.StructureRelation{ID: 12, Kind: score.RelationReference, From: 8, Targets: []score.StructureID{7}, Resolution: score.ResolutionResolved}
	d.Relations[3] = score.StructureRelation{ID: 13, Kind: score.RelationReference, From: 9, Resolution: score.ResolutionResolved}
	s := structureSnapshot(t, d)
	r, e := s.Relations(7)
	require.NoError(t, e)
	assert.Len(t, r, 2)
	empty, e := s.Relations(90)
	require.NoError(t, e)
	require.Len(t, empty, 1)
	assert.Nil(t, empty[0].Targets)
}

func TestStructureAdditionalRelationAndOriginInvariants(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(*score.StructureData)
	}{
		{"zero kind", func(d *score.StructureData) { d.Nodes[0].Kind = 0 }},
		{"zero resolution", func(d *score.StructureData) { d.Relations[0].Resolution = 0 }},
		{"duplicate relation identity", func(d *score.StructureData) { d.Relations[1].ID = d.Relations[0].ID }},
		{"absent rule", func(d *score.StructureData) {
			d.Occurrences[2].Voice = score.StructureBinding{Origin: score.OriginAbsent, Rule: "invented"}
		}},
		{"default without target", func(d *score.StructureData) { d.Occurrences[1].Staff.Target = 0 }},
		{"derived without target", func(d *score.StructureData) { d.Occurrences[1].Voice.Target = 0 }},
		{"anchor self", func(d *score.StructureData) {
			d.Relations[1].Kind = score.RelationAnchor
			d.Relations[1].Targets = []score.StructureID{7}
		}},
		{"span self", func(d *score.StructureData) {
			d.Relations[1].Kind = score.RelationSpan
			d.Relations[1].Targets = []score.StructureID{7}
		}},
		{"anchor empty", func(d *score.StructureData) { d.Relations[1].Kind = score.RelationAnchor; d.Relations[1].Targets = nil }},
		{"span empty", func(d *score.StructureData) { d.Relations[1].Kind = score.RelationSpan; d.Relations[1].Targets = nil }},
		{"chord different measure", func(d *score.StructureData) { d.Nodes[9].Parent = 6; d.Relations[1].Targets = []score.StructureID{9} }},
		{"staff group foreign member", func(d *score.StructureData) {
			d.Relations[0].From = 17
			d.Relations[0].Targets = []score.StructureID{22}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := structureFixture()
			tt.change(&d)
			s, e := score.NewStructure(d)
			assert.Nil(t, s)
			structureFailure(t, e)
		})
	}
}
