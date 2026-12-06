package musicxml

import "reflect"

// notationKept identifies values transferred in full by the structural view.
// A carrier alone does not make its musical payload available.
func notationKept(parent, name string) bool {
	if labelRole(name) != 0 {
		return true
	}
	switch name {
	case "grouping", "link", "bookmark", "part-link", "instrument", "instrument-link", "staves", "instruments", "offset":
		return true
	case "group":
		return parent == "score-part"
	case "group-link":
		return parent == "part-link"
	case "concert-score":
		return parent == "defaults"
	}
	return false
}
func notationAddressAttr(parent, name, attribute string) bool {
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
}

func (im *importer) structuralLoss(parent *block, e Element, v reflect.Value, w where, reasons ...Reason) {
	if notationKept(e.Parent, e.Name) {
		return
	}
	reason := Reason(0)
	if len(reasons) > 0 {
		reason = reasons[0]
	}
	r := loss(e, w, reason)
	r.structural = &structuralLossInput{element: e, value: v, where: w}
	parent.add(r)
}
