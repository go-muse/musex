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
	w.unplacedControls = make(map[score.StructureID][]NavigationMark)
	w.regionLookup = make(map[score.StructureID]int)
	w.repeatExits = make(map[performanceBoundaryKey][]performanceRepeatExit)
	w.endingEntries = make(map[performanceBoundaryKey][]performanceEndingEntry)
	w.navigationExits = make(map[performanceBoundaryKey][]NavigationMark)
	w.invalidRepeats = make(map[performanceBoundaryKey][]score.StructureID)
	repeats := make(map[score.StructureID]RepeatMark)
	for _, r := range w.f.Repeats {
		repeats[r.Node] = r
		if r.Position.Boundary == nil {
			w.addUnplacedControl(NavigationMark{Node: r.Node, Kind: "repeat", Position: r.Position})
		}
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
		if !slices.Contains([]string{"dacapo", "dalsegno", "tocoda", "fine", "forward-repeat"}, v.Kind) {
			continue
		}
		if v.Position.Boundary == nil {
			w.addUnplacedControl(v)
			continue
		}
		key := w.boundaryKey(*v.Position.Boundary)
		w.navigationExits[key] = append(w.navigationExits[key], v)
	}
}

func (w *performanceWalk) addUnplacedControl(v NavigationMark) {
	measure := score.StructureID(0)
	if v.Position.Source != nil {
		measure = v.Position.Source.Measure
	}
	if measure == 0 {
		for id := v.Node; id != 0; {
			nd, found, err := w.n.state.structure.Node(id)
			if err != nil || !found {
				break
			}
			if nd.Kind == score.StructureMeasure {
				measure = id
				break
			}
			id = nd.Parent
		}
	}
	if measure == 0 && len(w.f.Measures) > 0 {
		measure = w.f.Measures[0].Node
	}
	w.unplacedControls[measure] = append(w.unplacedControls[measure], v)
}
func (w *performanceWalk) unplacedOrder(measure score.StructureID) FormStatus {
	var ids []score.StructureID
	reason := ""
	for _, v := range w.unplacedControls[measure] {
		if v.Value != nil && (v.Kind == "dacapo" || v.Kind == "forward-repeat") && *v.Value == "no" {
			continue
		}
		c, hasCondition := w.n.state.formCondition(v.Node)
		if hasCondition && c.Raw == nil {
			if (v.Kind == "fine" || v.Kind == "tocoda") && w.jumpPass == 1 {
				continue
			}
			if (v.Kind == "dacapo" || v.Kind == "dalsegno") && w.jumpPass > 1 {
				continue
			}
		}
		if reason == "" {
			reason = v.Position.Reading.Reason
			if reason == "" {
				reason = "form-position-unavailable"
			}
		}
		ids = append(ids, v.Node)
		ids = append(ids, v.Position.Reading.Related...)
	}
	if len(ids) > 0 {
		return formUnavailable(reason, w.n.state.pitchIDs(ids)...)
	}
	return formResolved()
}
