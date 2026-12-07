package musicxml

// These are individual transferred values, not blanket exemptions for their
// parents. Unsupported siblings and the parent's remaining attributes still
// pass through the regular source-addressed loss accounting.
func pitchReportValue(parent, name string) bool {
	switch parent {
	case "clef", "part-clef":
		return name == "sign" || name == "line" || name == "clef-octave-change"
	case "transpose", "part-transpose":
		return name == "diatonic" || name == "chromatic" || name == "octave-change"
	case "score-instrument", "instrument-change":
		return name == "instrument-sound" || name == "solo" || name == "ensemble"
	case "virtual-instrument":
		return name == "virtual-library" || name == "virtual-name"
	case "midi-instrument":
		switch name {
		case "midi-channel", "midi-name", "midi-bank", "midi-program", "midi-unpitched", "volume", "pan", "elevation":
			return true
		}
	case "staff-details":
		return name == "staff-type" || name == "staff-lines" || name == "capo"
	case "staff-tuning", "accord":
		return name == "tuning-step" || name == "tuning-alter" || name == "tuning-octave"
	case "frame":
		return name == "frame-strings" || name == "frame-frets"
	case "harmonic":
		return name == "natural" || name == "artificial" || name == "base-pitch" || name == "touching-pitch" || name == "sounding-pitch"
	}
	return false
}
func pitchReportText(parent, name string) bool {
	switch name {
	case "accidental":
		return parent == "note"
	case "midi-device":
		return parent == "score-part" || parent == "sound"
	case "fingering":
		return parent == "technical" || parent == "frame-note"
	case "first-fret":
		return parent == "frame"
	case "string", "fret":
		return parent == "technical" || parent == "frame-note"
	}
	return false
}
func pitchReportAttr(parent, name, attribute string) bool {
	switch name {
	case "accidental":
		return parent == "note" && (attribute == "cautionary" || attribute == "editorial" || attribute == "parentheses" || attribute == "bracket" || attribute == "smufl" || attribute == "size")
	case "clef":
		return attribute == "additional"
	case "double":
		return attribute == "above"
	case "for-part":
		return attribute == "number"
	case "octave-shift":
		return attribute == "type" || attribute == "number" || attribute == "size"
	case "midi-device":
		return attribute == "port"
	case "staff-details":
		return attribute == "show-frets"
	case "staff-tuning":
		return attribute == "line"
	case "accord":
		return attribute == "string"
	case "fingering":
		return attribute == "substitution" || attribute == "alternate"
	case "barre":
		return parent == "frame-note" && attribute == "type"
	case "harmonic":
		return attribute == "print-object"
	case "first-fret":
		return parent == "frame" && (attribute == "text" || attribute == "location")
	}
	return false
}

func pitchReportContainer(e *sourceElement) bool {
	return e.name == "virtual-instrument" && e.parent != nil && (e.parent.name == "score-instrument" || e.parent.name == "instrument-change")
}
func (b *notationBuilder) pitchReportAttribute(e *sourceElement, parent, attribute string) bool {
	if notationAddressAttr(parent, e.name, attribute) {
		return true
	}
	return e.name == "sound" && attribute == "time-only" && (e.child("instrument-change") != nil || e.child("midi-instrument") != nil || e.child("midi-device") != nil)
}
