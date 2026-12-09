package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

const (
	authoredCandidatePart uint8 = 1 << iota
	authoredCandidateVoice
	authoredCandidateStaff
	authoredCandidateNumber
	authoredCandidateMasks = 1 << iota
)

// A projection identifies exactly which selector dimensions the stored links
// know and which ones the query constrains. Four dimensions give at most 16
// projections per link; a query selects one projection of each known mask.
// This excludes disjoint parts, families, lines, voices, staves and numbers
// before visiting any candidate link, including queries with unknown selectors.
type authoredCandidateKey struct {
	kind, lineNumber, lineName string
	lineNumberSet, lineNameSet bool
	known, selected            uint8
	part, voice, staff         score.StructureID
	number                     uint64
}

func authoredCandidateMask(m authoredMarker) uint8 {
	var mask uint8
	if m.part != 0 {
		mask |= authoredCandidatePart
	}
	if m.voice != 0 {
		mask |= authoredCandidateVoice
	}
	if m.kind == "other-notation" {
		if m.staff != 0 {
			mask |= authoredCandidateStaff
		}
		if m.number != nil {
			mask |= authoredCandidateNumber
		}
	}
	return mask
}
func authoredCandidateProjection(m authoredMarker, known, selected uint8) authoredCandidateKey {
	key := authoredCandidateKey{kind: m.kind, known: known, selected: selected}
	if m.line != nil {
		if m.line.Number != nil {
			key.lineNumberSet = true
			key.lineNumber = *m.line.Number
		}
		if m.line.Name != nil {
			key.lineNameSet = true
			key.lineName = *m.line.Name
		}
	}
	if selected&authoredCandidatePart != 0 {
		key.part = m.part
	}
	if selected&authoredCandidateVoice != 0 {
		key.voice = m.voice
	}
	if selected&authoredCandidateStaff != 0 {
		key.staff = m.staff
	}
	if selected&authoredCandidateNumber != 0 {
		key.number = *m.number
	}
	return key
}

// Edge orders a whole-measure query before/after all exact offsets in that
// measure. It is not a fabricated musical point and never escapes this index.
type authoredCandidatePoint struct {
	measure int
	offset  fraction.Fraction
	edge    int
}

func authoredCandidateCompare(a, z authoredCandidatePoint) int {
	if c := cmp.Compare(a.measure, z.measure); c != 0 {
		return c
	}
	if c := cmp.Compare(a.edge, z.edge); c != 0 {
		return c
	}
	if a.edge != 0 {
		return 0
	}
	return a.offset.Compare(z.offset)
}

type authoredCandidateInterval struct {
	low, high authoredCandidatePoint
	link      int
}

// A centered interval tree reports overlapping intervals in O(log N + K),
// rather than scanning all intervals in a compatible selector bucket. Each
// interval is stored at one node, with its low and high endpoint orderings.
type authoredCandidateTree struct {
	center      authoredCandidatePoint
	low, high   []authoredCandidateInterval
	left, right *authoredCandidateTree
}

func newAuthoredCandidateTree(items []authoredCandidateInterval) *authoredCandidateTree {
	slices.SortFunc(items, func(a, z authoredCandidateInterval) int { return authoredCandidateCompare(a.low, z.low) })
	return buildAuthoredCandidateTree(items)
}
func buildAuthoredCandidateTree(items []authoredCandidateInterval) *authoredCandidateTree {
	if len(items) == 0 {
		return nil
	}
	tree := &authoredCandidateTree{center: items[len(items)/2].low}
	var left, right []authoredCandidateInterval
	for _, item := range items {
		switch {
		case authoredCandidateCompare(item.high, tree.center) < 0:
			left = append(left, item)
		case authoredCandidateCompare(item.low, tree.center) > 0:
			right = append(right, item)
		default:
			tree.low = append(tree.low, item)
		}
	}
	tree.high = slices.Clone(tree.low)
	slices.SortFunc(tree.high, func(a, z authoredCandidateInterval) int { return authoredCandidateCompare(z.high, a.high) })
	tree.left = buildAuthoredCandidateTree(left)
	tree.right = buildAuthoredCandidateTree(right)
	return tree
}
func (t *authoredCandidateTree) query(low, high authoredCandidatePoint, visit func(int)) {
	if t == nil {
		return
	}
	switch {
	case authoredCandidateCompare(high, t.center) < 0:
		for _, item := range t.low {
			if authoredCandidateCompare(item.low, high) > 0 {
				break
			}
			visit(item.link)
		}
		t.left.query(low, high, visit)
	case authoredCandidateCompare(low, t.center) > 0:
		for _, item := range t.high {
			if authoredCandidateCompare(item.high, low) < 0 {
				break
			}
			visit(item.link)
		}
		t.right.query(low, high, visit)
	default:
		for _, item := range t.low {
			visit(item.link)
		}
		t.left.query(low, high, visit)
		t.right.query(low, high, visit)
	}
}
func (b *notationBuilder) authoredCandidatePoint(d *AuthoredDeclaration) (authoredCandidatePoint, bool) {
	if boundary := d.Position.Boundary; boundary != nil && boundary.Edge == "point" && boundary.Offset != nil {
		if e := b.byNode[boundary.Measure]; e != nil && e.measure > 0 {
			return authoredCandidatePoint{measure: e.measure, offset: *boundary.Offset}, true
		}
	}
	return authoredCandidatePoint{}, false
}
func authoredCandidateMeasureRange(low, high int) (authoredCandidatePoint, authoredCandidatePoint) {
	if low <= 0 || high <= 0 {
		low = 0
		high = int(^uint(0) >> 1)
	}
	return authoredCandidatePoint{measure: low, edge: -1}, authoredCandidatePoint{measure: high, edge: 1}
}
func (b *notationBuilder) authoredCandidateRange(l AuthoredLink) (authoredCandidatePoint, authoredCandidatePoint) {
	first, last := b.state.authoredDeclaration(l.Markers[0]), b.state.authoredDeclaration(l.Markers[len(l.Markers)-1])
	low, lowOK := b.authoredCandidatePoint(first)
	high, highOK := b.authoredCandidatePoint(last)
	if lowOK && highOK {
		return low, high
	}
	return authoredCandidateMeasureRange(b.byNode[first.Node].measure, b.byNode[last.Node].measure)
}
func (b *notationBuilder) authoredCandidates(unresolved []AuthoredLink) {
	if len(unresolved) == 0 {
		return
	}
	buckets := make(map[authoredCandidateKey][]authoredCandidateInterval)
	for i, l := range b.state.authored.Links {
		if l.Kind == "editorial-level" {
			continue
		}
		facts := b.authoredLinkMarkerFacts(l)
		known := authoredCandidateMask(facts)
		low, high := b.authoredCandidateRange(l)
		item := authoredCandidateInterval{low: low, high: high, link: i}
		for selected := known; ; selected = (selected - 1) & known {
			key := authoredCandidateProjection(facts, known, selected)
			buckets[key] = append(buckets[key], item)
			if selected == 0 {
				break
			}
		}
	}
	index := make(map[authoredCandidateKey]*authoredCandidateTree, len(buckets))
	for key, items := range buckets {
		index[key] = newAuthoredCandidateTree(items)
	}
	for _, u := range unresolved {
		facts := b.authoredLinkMarkerFacts(u)
		mask := authoredCandidateMask(facts)
		point, located := b.authoredCandidatePoint(b.state.authoredDeclaration(u.Markers[0]))
		low, high := point, point
		if !located {
			at := b.byNode[u.Markers[0]].measure
			low, high = authoredCandidateMeasureRange(at, at)
		}
		for known := uint8(0); known < authoredCandidateMasks; known++ {
			key := authoredCandidateProjection(facts, known, known&mask)
			index[key].query(low, high, func(i int) {
				l := &b.state.authored.Links[i]
				l.CandidateKeys = append(l.CandidateKeys, u.Key)
				if l.Reading.Resolution == score.ResolutionResolved {
					l.Start = 0
					l.Stop = 0
					l.Reading = formUnavailable(u.Reading.Reason, u.Key)
				}
			})
		}
	}
}
