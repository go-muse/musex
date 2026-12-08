package musicxml

import "reflect"

// notationKept identifies values transferred in full by the structural view.
// A carrier alone does not make its musical payload available.
func notationKept(parent, name string) bool {
	if pitchReportValue(parent, name) || formReportKept(parent, name) {
		return true
	}
	if labelRole(name) != 0 {
		return true
	}
	switch name {
	case "time":
		return parent == "attributes"
	case "time-modification", "stem", "notehead", "notehead-text", "beam":
		return parent == "note"
	case "tuplet":
		return parent == "notations"
	case "bar-style":
		return parent == "barline"
	case "multiple-rest", "slash":
		return parent == "measure-style"
	case "divisions":
		return parent == "attributes"
	case "duration":
		return parent == "note" || parent == "backup" || parent == "forward"
	case "pitch", "unpitched", "rest", "cue":
		return parent == "note"
	case "actual-notes", "normal-notes":
		return parent == "time-modification"

	case "grouping", "link", "bookmark", "part-link", "instrument", "instrument-link", "staves", "instruments", "offset":
		return true
	case "group":
		return parent == "score-part"
	case "group-link":
		return parent == "part-link"
	case "concert-score":
		return parent == "defaults"
	case "key":
		return parent == "attributes"
	case "voice", "staff":
		return parent == "note" || parent == "forward" || parent == "direction" || parent == "harmony"
	}
	return false
}
func notationAddressAttr(parent, name, attribute string) bool {
	if pitchReportAttr(parent, name, attribute) || noteRelationsReportAttr(parent, name, attribute) {
		return true
	}
	if name == "barline" && attribute == "location" {
		return true
	}
	if name == "note" && attribute == "print-object" {
		return true
	}
	if name == "slash" && attribute == "type" {
		return true
	}
	if attribute == "id" {
		return true
	}
	if name == "part-group" && (attribute == "type" || attribute == "number") {
		return true
	}
	if name == "direction" && (attribute == "directive" || attribute == "system") {
		return true
	}
	if (name == "key" || name == "time" || name == "clef" || name == "transpose" || name == "staff-details" || name == "measure-style") && attribute == "number" {
		return true
	}
	return false
}
func ownText(v reflect.Value) bool {
	v = scalar(v)
	if !v.IsValid() {
		return false
	}
	if v.Kind() != reflect.Struct {
		return true
	}
	for i := range v.NumField() {
		f := v.Type().Field(i)
		tag := f.Tag.Get("xml")
		if hasOption(tag, "chardata") {
			fv := v.Field(i)
			return fv.Kind() != reflect.Pointer || !fv.IsNil()
		}
		if f.Anonymous && tag == "" && ownText(v.Field(i)) {
			return true
		}
	}
	return false
}

// A structural loss is finalized after anchors have selected their exact
// source occurrences. Retaining an ancestor or an equal input pointer does
// not establish that this particular occurrence was retained.
type structuralLossInput struct {
	element Element
	value   reflect.Value
	where   where
	partial bool
}

func (im *importer) structuralLoss(parent *block, e Element, v reflect.Value, w where, reasons ...Reason) {
	if notationKept(e.Parent, e.Name) {
		return
	}
	reason := Reason(0)
	if len(reasons) > 0 {
		reason = reasons[0]
	}
	parent.add(sourceLoss(e, w, reason, v))
}

// sourceLoss keeps the identity of a rejected source unit until all typed
// projections and anchor targets are known, including for deferred records.
func sourceLoss(e Element, w where, reason Reason, v reflect.Value) *rec {
	r := loss(e, w, reason)
	r.structural = &structuralLossInput{element: e, value: v, where: w}
	return r
}

// A transferred unit reserves its source occurrence even with no remaining
// loss. This distinguishes later occurrences that reuse the same input object.
func sourcePartialLoss(e Element, w where, components []Component, v reflect.Value) *rec {
	r := partialLoss(e, w, components)
	if r == nil {
		r = newRec(EntryLoss, e, w)
	}
	r.structural = &structuralLossInput{element: e, value: v, where: w, partial: true}
	return r
}

// Retaining a marker does not retain its arbitrary descendants or attributes.
// This profile consumes only the source components exposed by its DTOs.
func noteRelationsReportAttr(parent, name, attribute string) bool {
	switch {
	case parent == "note" && name == "tie":
		return attribute == "type" || attribute == "time-only"
	case parent == "notations" && (name == "tied" || name == "slur" || name == "glissando" || name == "slide"):
		switch attribute {
		case "type", "number", "line-type":
			return true
		case "accelerate", "beats", "first-beat", "last-beat":
			return name == "slide"
		}
	case (parent == "notations" || parent == "barline") && name == "fermata":
		return attribute == "type"
	case parent == "notations" && name == "arpeggiate":
		return attribute == "number" || attribute == "direction" || attribute == "unbroken"
	case parent == "notations" && name == "non-arpeggiate":
		return attribute == "number" || attribute == "type"
	case parent == "note" && name == "grace":
		return attribute == "slash" || attribute == "steal-time-previous" || attribute == "steal-time-following" || attribute == "make-time"
	}
	return false
}
func noteRelationsReportText(parent, name string) bool {
	return parent == "notations" && (name == "glissando" || name == "slide" || name == "fermata") || parent == "barline" && name == "fermata"
}
