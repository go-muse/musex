package musicxml

import (
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

type performanceBoundaryKey struct {
	measure score.StructureID
	offset  fraction.Fraction
	edge    string
}
type performanceRepeatExit struct {
	region int
	marker score.StructureID
}
type performanceEndingEntry struct{ region, alternative int }

func (w *performanceWalk) boundaryKey(at FormBoundary) performanceBoundaryKey {
	key := performanceBoundaryKey{measure: at.Measure}
	if offset := w.axis.offset(at); offset != nil {
		key.offset = offset.Reduce()
	} else {
		key.edge = at.Edge
	}
	return key
}
func (w *performanceWalk) prepareCommands() {
	w.regionLookup = make(map[score.StructureID]int)
	w.repeatExits = make(map[performanceBoundaryKey][]performanceRepeatExit)
	w.endingEntries = make(map[performanceBoundaryKey][]performanceEndingEntry)
	w.navigationExits = make(map[performanceBoundaryKey][]NavigationMark)
	w.invalidRepeats = make(map[performanceBoundaryKey][]score.StructureID)
	repeats := make(map[score.StructureID]RepeatMark)
	for _, r := range w.f.Repeats {
		repeats[r.Node] = r
		if r.Reading.Reason == "form-command-invalid" && r.Position.Boundary != nil {
			key := w.boundaryKey(*r.Position.Boundary)
			w.invalidRepeats[key] = append(w.invalidRepeats[key], r.Node)
		}
	}
	for i, r := range w.regions {
		w.regionLookup[r.decision.Backward] = i
		markers := append([]score.StructureID{r.backward.Node}, r.members...)
		for _, id := range markers {
			mark := repeats[id]
			if mark.Position.Boundary != nil {
				key := w.boundaryKey(*mark.Position.Boundary)
				w.repeatExits[key] = append(w.repeatExits[key], performanceRepeatExit{i, id})
			}
		}
		for j, e := range r.alternatives {
			if e.start.Position.Boundary != nil {
				key := w.boundaryKey(*e.start.Position.Boundary)
				w.endingEntries[key] = append(w.endingEntries[key], performanceEndingEntry{i, j})
			}
		}
	}
	for _, v := range w.f.Navigation {
		if v.Position.Boundary == nil || !slices.Contains([]string{"dacapo", "dalsegno", "tocoda", "fine", "forward-repeat"}, v.Kind) {
			continue
		}
		key := w.boundaryKey(*v.Position.Boundary)
		w.navigationExits[key] = append(w.navigationExits[key], v)
	}
}
