package score

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
)

var ErrStructure = errors.New("invalid score structure")

type StructureError struct {
	Node  StructureID
	Field string
	Cause error
}

func (e *StructureError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("score structure: node %d, %s: %v", e.Node, e.Field, e.Cause)
}
func (e *StructureError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
func structureError(id StructureID, field string) error {
	return &StructureError{Node: id, Field: field, Cause: ErrStructure}
}

type structureChildKey struct {
	parent StructureID
	kind   StructureKind
}
type structureHistoryKey struct {
	key   string
	scope StructureScope
}
type structureStaffKey struct {
	part   StructureID
	number uint64
}
type structureState struct {
	children        map[structureChildKey][]StructureNode
	occurrenceIndex map[StructureScope][]StructureOccurrence
	relationIndex   map[StructureID][]StructureRelation
	historyIndex    map[structureHistoryKey][]ContextChange
	data            StructureData
	nodes           map[StructureID]StructureNode
	ranks           map[StructureID]int
	parts           map[StructureID]StructureID
	occurrences     map[StructureID]StructureOccurrence
}

func NewStructure(data StructureData) (*Structure, error) {
	s := &Structure{state: &structureState{nodes: make(map[StructureID]StructureNode), ranks: make(map[StructureID]int), parts: make(map[StructureID]StructureID), occurrences: make(map[StructureID]StructureOccurrence)}}
	st := s.state
	seenStaff := make(map[structureStaffKey]bool)
	for i, n := range data.Nodes {
		if n.ID == 0 {
			return nil, structureError(n.ID, "id")
		}
		if _, ok := st.nodes[n.ID]; ok {
			return nil, structureError(n.ID, "id")
		}
		if n.Kind < StructurePart || n.Kind > StructurePrint {
			return nil, structureError(n.ID, "kind")
		}
		p, ok := st.nodes[n.Parent]
		if n.Parent != 0 && !ok {
			return nil, structureError(n.ID, "parent")
		}
		valid := false
		switch n.Kind {
		case StructurePart:
			valid = n.Parent == 0
		case StructureVoice, StructureStaff, StructureMeasure, StructureInstrument, StructurePlayer:
			valid = p.Kind == StructurePart
		case StructureEvent, StructurePrint:
			valid = p.Kind == StructureMeasure
		case StructureGroup:
			valid = n.Parent == 0 || p.Kind == StructurePart
		case StructureAnnotation:
			valid = true
		}
		if !valid {
			return nil, structureError(n.ID, "parent")
		}
		if n.Kind == StructureStaff {
			if n.StaffNumber == 0 {
				return nil, structureError(n.ID, "staff-number")
			}
			key := structureStaffKey{n.Parent, n.StaffNumber}
			if seenStaff[key] {
				return nil, structureError(n.ID, "staff-number")
			}
			seenStaff[key] = true
		} else if n.StaffNumber != 0 {
			return nil, structureError(n.ID, "staff-number")
		}
		st.nodes[n.ID] = n
		st.ranks[n.ID] = i
		if n.Kind == StructurePart {
			st.parts[n.ID] = n.ID
		} else {
			st.parts[n.ID] = st.parts[n.Parent]
		}
	}
	for _, o := range data.Occurrences {
		if _, ok := st.nodes[o.Node]; !ok {
			return nil, structureError(o.Node, "node")
		}
		if _, ok := st.occurrences[o.Node]; ok {
			return nil, structureError(o.Node, "node")
		}
		if st.parts[o.Node] != o.Part {
			return nil, structureError(o.Node, "part")
		}
		if err := s.binding(o.Node, o.Part, o.Voice, StructureVoice); err != nil {
			return nil, err
		}
		if err := s.binding(o.Node, o.Part, o.Staff, StructureStaff); err != nil {
			return nil, err
		}
		if o.Point != nil {
			if err := s.point(o.Part, *o.Point); err != nil {
				return nil, structureError(o.Node, "point."+err.(*StructureError).Field)
			}
		}
		st.occurrences[o.Node] = o
	}
	relations := make(map[StructureID]bool)
	for _, r := range data.Relations {
		if st.nodes[r.ID].Kind != StructureAnnotation || relations[r.ID] {
			return nil, structureError(r.ID, "id")
		}
		relations[r.ID] = true
		from, ok := st.nodes[r.From]
		if !ok {
			return nil, structureError(r.ID, "from")
		}
		if r.Kind < RelationMembership || r.Kind > RelationSpan {
			return nil, structureError(r.ID, "kind")
		}
		if r.Resolution < ResolutionResolved || r.Resolution > ResolutionUnavailable {
			return nil, structureError(r.ID, "resolution")
		}
		if err := s.ids(r.Targets); err != nil {
			return nil, structureError(r.ID, "targets")
		}
		switch r.Resolution {
		case ResolutionResolved:
			if len(r.Targets) == 0 && r.Kind != RelationMembership && r.Kind != RelationReference {
				return nil, structureError(r.ID, "targets")
			}
		case ResolutionAmbiguous:
			if len(r.Targets) < 2 {
				return nil, structureError(r.ID, "targets")
			}
			for i := 1; i < len(r.Targets); i++ {
				if st.ranks[r.Targets[i-1]] >= st.ranks[r.Targets[i]] {
					return nil, structureError(r.ID, "targets")
				}
			}
		default:
			if len(r.Targets) > 0 {
				return nil, structureError(r.ID, "targets")
			}
		}
		if r.Kind == RelationMembership && from.Kind != StructureGroup {
			return nil, structureError(r.ID, "from")
		}
		if r.Kind == RelationChord && from.Kind != StructureEvent {
			return nil, structureError(r.ID, "from")
		}
		for _, id := range r.Targets {
			target := st.nodes[id]
			if id == r.From && r.Kind != RelationReference {
				return nil, structureError(r.ID, "targets")
			}
			if r.Kind == RelationMembership && ((from.Parent == 0 && target.Kind != StructurePart) || (from.Parent != 0 && (target.Kind != StructureStaff || target.Parent != from.Parent))) {
				return nil, structureError(r.ID, "targets")
			}
			if r.Kind == RelationChord && (target.Kind != StructureEvent || target.Parent != from.Parent) {
				return nil, structureError(r.ID, "targets")
			}
		}
	}
	seen := make(map[StructureID]bool)
	for _, c := range data.Context {
		if _, ok := st.nodes[c.Node]; !ok || seen[c.Node] {
			return nil, structureError(c.Node, "node")
		}
		seen[c.Node] = true
		if strings.TrimSpace(c.Key) == "" {
			return nil, structureError(c.Node, "key")
		}
		if err := s.scope(c.Scope); err != nil || c.Scope.Part == 0 || st.parts[c.Node] != c.Scope.Part {
			return nil, structureError(c.Node, "scope")
		}
		if err := s.point(c.Scope.Part, c.Point); err != nil {
			return nil, structureError(c.Node, "point."+err.(*StructureError).Field)
		}
		if c.Presence > PresenceValue || (c.Presence == PresenceAbsent && c.Interpreted) {
			return nil, structureError(c.Node, "presence")
		}
		if o, ok := st.occurrences[c.Node]; ok && (o.Part != c.Scope.Part || o.Point == nil || s.comparePoint(*o.Point, c.Point) != 0) {
			return nil, structureError(c.Node, "point")
		}
	}
	st.data = cloneStructureData(data)
	s.index()
	return s, nil
}
func MustNewStructure(data StructureData) *Structure { return must(NewStructure(data)) }
func (s *Structure) IsSet() bool                     { return s != nil && s.state != nil }
func (s *Structure) ids(ids []StructureID) error {
	seen := make(map[StructureID]bool)
	for _, id := range ids {
		if _, ok := s.state.nodes[id]; !ok || seen[id] {
			return ErrStructure
		}
		seen[id] = true
	}
	return nil
}
func (s *Structure) binding(node, part StructureID, b StructureBinding, kind StructureKind) error {
	if b.Origin > OriginUnavailable {
		return structureError(node, "origin")
	}
	n := s.state.nodes[b.Target]
	switch b.Origin {
	case OriginAbsent:
		if b.Target != 0 || b.Rule != "" || len(b.Evidence) > 0 {
			return structureError(node, "binding")
		}
	case OriginUnavailable:
		if b.Target != 0 || b.Rule != "" {
			return structureError(node, "binding")
		}
	default:
		if b.Target == 0 || n.Kind != kind || n.Parent != part {
			return structureError(node, "binding")
		}
		if (b.Origin == OriginExplicit && b.Rule != "") || (b.Origin != OriginExplicit && strings.TrimSpace(b.Rule) == "") {
			return structureError(node, "rule")
		}
	}
	if err := s.ids(b.Evidence); err != nil {
		return structureError(node, "evidence")
	}
	return nil
}
func (s *Structure) scope(scope StructureScope) error {
	if scope.Part == 0 {
		if scope.Voice != 0 || scope.Staff != 0 {
			return structureError(0, "scope")
		}
		return nil
	}
	if s.state.nodes[scope.Part].Kind != StructurePart {
		return structureError(scope.Part, "part")
	}
	for _, x := range []struct {
		id   StructureID
		kind StructureKind
	}{{scope.Voice, StructureVoice}, {scope.Staff, StructureStaff}} {
		if x.id != 0 {
			n := s.state.nodes[x.id]
			if n.Kind != x.kind || n.Parent != scope.Part {
				return structureError(x.id, "scope")
			}
		}
	}
	return nil
}
func (s *Structure) point(part StructureID, p StructurePoint) error {
	n := s.state.nodes[p.Measure]
	if part == 0 || n.Kind != StructureMeasure || n.Parent != part {
		return structureError(p.Measure, "measure")
	}
	if !p.Offset.IsValid() {
		return structureError(p.Measure, "offset")
	}
	return nil
}
func (s *Structure) comparePoint(a, b StructurePoint) int {
	if c := cmp.Compare(s.state.ranks[a.Measure], s.state.ranks[b.Measure]); c != 0 {
		return c
	}
	if c := a.Offset.Compare(b.Offset); c != 0 {
		return c
	}
	return cmp.Compare(a.Order, b.Order)
}
func cloneBinding(b StructureBinding) StructureBinding {
	b.Evidence = slices.Clone(b.Evidence)
	if len(b.Evidence) == 0 {
		b.Evidence = nil
	}
	return b
}
func cloneOccurrence(o StructureOccurrence) StructureOccurrence {
	o.Voice = cloneBinding(o.Voice)
	o.Staff = cloneBinding(o.Staff)
	if o.Point != nil {
		o.Point = new(*o.Point)
	}
	return o
}
func cloneStructureData(d StructureData) StructureData {
	out := StructureData{}
	out.Nodes = append(out.Nodes, d.Nodes...)
	for _, o := range d.Occurrences {
		out.Occurrences = append(out.Occurrences, cloneOccurrence(o))
	}
	for _, r := range d.Relations {
		r.Targets = slices.Clone(r.Targets)
		if len(r.Targets) == 0 {
			r.Targets = nil
		}
		out.Relations = append(out.Relations, r)
	}
	out.Context = append(out.Context, d.Context...)
	return out
}
func (s *Structure) Data() (StructureData, error) {
	if !s.IsSet() {
		return StructureData{}, ErrUnset
	}
	return cloneStructureData(s.state.data), nil
}
func (s *Structure) Node(id StructureID) (StructureNode, bool, error) {
	if !s.IsSet() {
		return StructureNode{}, false, ErrUnset
	}
	if id == 0 {
		return StructureNode{}, false, structureError(id, "id")
	}
	n, ok := s.state.nodes[id]
	return n, ok, nil
}
func (s *Structure) index() {
	st := s.state
	st.children = make(map[structureChildKey][]StructureNode)
	st.occurrenceIndex = make(map[StructureScope][]StructureOccurrence)
	st.relationIndex = make(map[StructureID][]StructureRelation)
	st.historyIndex = make(map[structureHistoryKey][]ContextChange)
	st.occurrences = make(map[StructureID]StructureOccurrence)
	for _, n := range st.data.Nodes {
		for _, k := range []StructureKind{0, n.Kind} {
			key := structureChildKey{n.Parent, k}
			st.children[key] = append(st.children[key], n)
		}
	}
	for key, nodes := range st.children {
		if key.kind == StructureStaff {
			slices.SortFunc(nodes, func(a, b StructureNode) int { return cmp.Compare(a.StaffNumber, b.StaffNumber) })
		}
	}
	for _, o := range st.data.Occurrences {
		st.occurrences[o.Node] = o
		keys := []StructureScope{{}}
		if o.Part != 0 {
			keys = append(keys, StructureScope{Part: o.Part})
			if o.Voice.Target != 0 {
				keys = append(keys, StructureScope{Part: o.Part, Voice: o.Voice.Target})
			}
			if o.Staff.Target != 0 {
				keys = append(keys, StructureScope{Part: o.Part, Staff: o.Staff.Target})
			}
			if o.Voice.Target != 0 && o.Staff.Target != 0 {
				keys = append(keys, StructureScope{Part: o.Part, Voice: o.Voice.Target, Staff: o.Staff.Target})
			}
		}
		for _, key := range keys {
			st.occurrenceIndex[key] = append(st.occurrenceIndex[key], o)
		}
	}
	for _, r := range st.data.Relations {
		ids := []StructureID{r.ID}
		seen := map[StructureID]bool{r.ID: true}
		for _, id := range append([]StructureID{r.From}, r.Targets...) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		for _, id := range ids {
			st.relationIndex[id] = append(st.relationIndex[id], r)
		}
	}
	for _, c := range st.data.Context {
		key := structureHistoryKey{c.Key, c.Scope}
		st.historyIndex[key] = append(st.historyIndex[key], c)
	}
	for _, cs := range st.historyIndex {
		slices.SortStableFunc(cs, func(a, b ContextChange) int { return s.comparePoint(a.Point, b.Point) })
	}
}
func (s *Structure) Children(parent StructureID, kind StructureKind) ([]StructureNode, error) {
	if !s.IsSet() {
		return nil, ErrUnset
	}
	if parent != 0 {
		if _, ok := s.state.nodes[parent]; !ok {
			return nil, structureError(parent, "parent")
		}
	}
	if kind > StructurePrint {
		return nil, structureError(parent, "kind")
	}
	return slices.Clone(s.state.children[structureChildKey{parent, kind}]), nil
}
func (s *Structure) Parts() ([]StructureNode, error) { return s.Children(0, StructurePart) }
func (s *Structure) Voices(part StructureID) ([]StructureNode, error) {
	if !s.IsSet() {
		return nil, ErrUnset
	}
	if s.state.nodes[part].Kind != StructurePart {
		return nil, structureError(part, "part")
	}
	return s.Children(part, StructureVoice)
}
func (s *Structure) Staves(part StructureID) ([]StructureNode, error) {
	if !s.IsSet() {
		return nil, ErrUnset
	}
	if s.state.nodes[part].Kind != StructurePart {
		return nil, structureError(part, "part")
	}
	return s.Children(part, StructureStaff)
}
func (s *Structure) Occurrences(scope StructureScope) ([]StructureOccurrence, error) {
	if !s.IsSet() {
		return nil, ErrUnset
	}
	if err := s.scope(scope); err != nil {
		return nil, err
	}
	var out []StructureOccurrence
	for _, o := range s.state.occurrenceIndex[scope] {
		out = append(out, cloneOccurrence(o))
	}
	return out, nil
}
func (s *Structure) Relations(node StructureID) ([]StructureRelation, error) {
	if !s.IsSet() {
		return nil, ErrUnset
	}
	if _, ok := s.state.nodes[node]; !ok {
		return nil, structureError(node, "node")
	}
	out := slices.Clone(s.state.relationIndex[node])
	for i := range out {
		out[i].Targets = slices.Clone(out[i].Targets)
	}
	return out, nil
}
func (s *Structure) History(key string, scope StructureScope) ([]ContextChange, error) {
	if !s.IsSet() {
		return nil, ErrUnset
	}
	if strings.TrimSpace(key) == "" {
		return nil, structureError(0, "key")
	}
	if err := s.scope(scope); err != nil {
		return nil, err
	}
	return slices.Clone(s.state.historyIndex[structureHistoryKey{key, scope}]), nil
}
func (s *Structure) ContextAt(key string, scope StructureScope, at StructurePoint) (ContextChange, bool, error) {
	if !s.IsSet() {
		return ContextChange{}, false, ErrUnset
	}
	if err := s.point(scope.Part, at); err != nil {
		return ContextChange{}, false, err
	}
	if strings.TrimSpace(key) == "" {
		return ContextChange{}, false, structureError(0, "key")
	}
	if err := s.scope(scope); err != nil {
		return ContextChange{}, false, err
	}
	cs := s.state.historyIndex[structureHistoryKey{key, scope}]
	i := sort.Search(len(cs), func(i int) bool { return s.comparePoint(cs[i].Point, at) > 0 })
	if i == 0 {
		return ContextChange{}, false, nil
	}
	return cs[i-1], true, nil
}
func (s *Structure) Equal(other *Structure) bool {
	if !s.IsSet() || !other.IsSet() {
		return s.IsSet() == other.IsSet()
	}
	if len(s.state.data.Nodes) != len(other.state.data.Nodes) {
		return false
	}
	canonical := func(x *Structure) StructureData {
		d := cloneStructureData(x.state.data)
		ids := map[StructureID]StructureID{0: 0}
		for i, n := range d.Nodes {
			ids[n.ID] = StructureID(i + 1)
		}
		for i := range d.Nodes {
			n := &d.Nodes[i]
			n.ID = ids[n.ID]
			n.Parent = ids[n.Parent]
		}
		remap := func(xs []StructureID) {
			for i := range xs {
				xs[i] = ids[xs[i]]
			}
		}
		for i := range d.Occurrences {
			o := &d.Occurrences[i]
			o.Node = ids[o.Node]
			o.Part = ids[o.Part]
			o.Voice.Target = ids[o.Voice.Target]
			o.Staff.Target = ids[o.Staff.Target]
			remap(o.Voice.Evidence)
			remap(o.Staff.Evidence)
			if o.Point != nil {
				o.Point.Measure = ids[o.Point.Measure]
				o.Point.Offset = o.Point.Offset.Reduce()
			}
		}
		for i := range d.Relations {
			r := &d.Relations[i]
			r.ID = ids[r.ID]
			r.From = ids[r.From]
			remap(r.Targets)
		}
		for i := range d.Context {
			c := &d.Context[i]
			c.Node = ids[c.Node]
			c.Scope.Part = ids[c.Scope.Part]
			c.Scope.Voice = ids[c.Scope.Voice]
			c.Scope.Staff = ids[c.Scope.Staff]
			c.Point.Measure = ids[c.Point.Measure]
			c.Point.Offset = c.Point.Offset.Reduce()
		}
		return d
	}
	return reflect.DeepEqual(canonical(s), canonical(other))
}
