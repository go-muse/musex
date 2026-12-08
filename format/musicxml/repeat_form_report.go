package musicxml

import "slices"

// Retained form components are accounted for individually, so a time-only
// attribute never hides an unsupported sibling payload.
func formReportAttribute(e *sourceElement, attribute string) bool {
	switch e.name {
	case "repeat":
		return slices.Contains([]string{"direction", "times", "after-jump"}, attribute)
	case "ending":
		return attribute == "number" || attribute == "type"
	case "barline":
		return attribute == "segno" || attribute == "coda" || attribute == "divisions"
	case "sound":
		return slices.Contains([]string{"segno", "coda", "dacapo", "dalsegno", "tocoda", "forward-repeat", "fine", "divisions", "tempo", "time-only"}, attribute)
	case "note", "tie", "lyric", "assess", "wait", "other-listen", "sync", "other-listening":
		return attribute == "time-only"
	case "measure-repeat":
		return attribute == "type" || attribute == "slashes"
	case "beat-repeat":
		return attribute == "type" || attribute == "slashes" || attribute == "use-dots"
	}
	return false
}
func formReportText(e *sourceElement) bool {
	return e.name == "ending" || e.name == "measure-repeat" || e.parent != nil && e.parent.name == "beat-repeat" && (e.name == "slash-type" || e.name == "except-voice")
}
func formReportKept(parent, name string) bool {
	return (parent == "barline" || parent == "direction-type") && (name == "segno" || name == "coda") || parent == "beat-repeat" && (name == "slash-type" || name == "slash-dot" || name == "except-voice")
}
