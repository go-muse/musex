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

// structuralLoss keeps one exact loss record for remaining values. Retained
// children are inspected at their own address instead of being called lost by
// an ancestor. No made-up XML field names are used for character data.
func (im *importer) structuralLoss(parent *block, e Element, v reflect.Value, w where, reasons ...Reason) {
	reason := Reason(0)
	if len(reasons) > 0 {
		reason = reasons[0]
	}
	raw := &sourceElement{name: e.Name, value: v, parent: &sourceElement{name: e.Parent}}
	if notationKept(e.Parent, e.Name) {
		return
	}
	n := node{value: v}
	children := n.children()
	saved := raw.carrier()
	if !saved {
		for _, c := range children {
			r := &sourceElement{name: c.name, value: c.value, parent: raw}
			if r.carrier() || notationKept(e.Name, c.name) {
				saved = true
				break
			}
		}
	}
	if !saved {
		parent.add(loss(e, w, reason))
		return
	}
	var parts []Component
	for _, a := range n.attrs() {
		if !layoutAttrs[a] && !notationAddressAttr(e.Parent, e.Name, a) {
			parts = append(parts, Component{Name: a, Attribute: true})
		}
	}
	if ownText(v) {
		parts = append(parts, Component{Text: true})
	}
	seen := make(map[string]bool)
	var retained []child
	for _, c := range children {
		ce := Element{e.Name, c.name}
		if layoutElements[ce] || notationKept(e.Name, c.name) {
			continue
		}
		r := &sourceElement{name: c.name, value: c.value, parent: raw}
		if r.carrier() {
			retained = append(retained, c)
			continue
		}
		if !seen[c.name] {
			seen[c.name] = true
			parts = append(parts, Component{Name: c.name})
		}
	}
	if r := partialLoss(e, w, parts); r != nil {
		r.entry.Reason = reason
		parent.add(r)
	}
	for _, c := range retained {
		im.structuralLoss(parent, Element{e.Name, c.name}, c.value, w)
	}
}
