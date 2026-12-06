package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/score"
)

func orderNotation[T any](items []T, rank func(score.StructureID) int, node func(T) score.StructureID) {
	slices.SortStableFunc(items, func(a, b T) int { return cmp.Compare(rank(node(a)), rank(node(b))) })
}
func (b *notationBuilder) orderLists(rank func(score.StructureID) int) {
	orderNotation(b.state.labels, rank, func(v StructureLabel) score.StructureID { return v.Node })
	orderNotation(b.state.prints, rank, func(v PrintContext) score.StructureID { return v.Node })
	orderNotation(b.state.declarations, rank, func(v StructureDeclaration) score.StructureID { return v.Node })
	orderNotation(b.state.directions, rank, func(v DirectionContext) score.StructureID { return v.Node })
	orderNotation(b.state.offsets, rank, func(v StructureOffset) score.StructureID { return v.Node })
	orderNotation(b.state.staffGroups, rank, func(v StaffGroup) score.StructureID { return v.Node })
	orderNotation(b.state.partGroups, rank, func(v PartGroupMarker) score.StructureID { return v.Node })
	orderNotation(b.state.groupNames, rank, func(v PartGroupName) score.StructureID { return v.Node })
	orderNotation(b.state.links, rank, func(v StructureLink) score.StructureID { return v.Node })
	orderNotation(b.state.bookmarks, rank, func(v StructureBookmark) score.StructureID { return v.Node })
	orderNotation(b.state.references, rank, func(v StructureReference) score.StructureID { return v.Node })
	orderNotation(b.state.resources, rank, func(v StructureResource) score.StructureID { return v.Node })
	orderNotation(b.state.groupings, rank, func(v StructureGrouping) score.StructureID { return v.Node })
	orderNotation(b.data.Occurrences, rank, func(v score.StructureOccurrence) score.StructureID { return v.Node })
}
