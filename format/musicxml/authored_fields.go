package musicxml

import (
	"cmp"
	"reflect"
	"slices"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

func authoredScalar(v reflect.Value) *AuthoredScalar {
	raw := performanceRaw(v)
	if raw == nil {
		return nil
	}
	return &AuthoredScalar{Kind: raw.Kind, Text: raw.Text, Decimal: raw.Decimal, Integer: raw.Integer, Unsigned: raw.Unsigned, Boolean: raw.Boolean}
}
func authoredType(e *sourceElement, name string) string {
	if name != "#text" {
		switch name {
		case "@print-object", "@print-frame", "@use-symbols", "@stack-degrees", "@parentheses-degrees", "@bracket-degrees", "@plus-minus", "@sound", "@parentheses", "@print-dot", "@print-lyric", "@print-spacing", "@reference", "@bracket":
			return "yes-no"
		case "@number":
			if e.name == "other-notation" {
				return "number-level"
			}
		case "@underline", "@overline", "@line-through":
			return "number-of-lines"
		case "@location":
			return "left-right"
		case "@dir":
			return "text-direction"
		case "@xml:space":
			return "xml-space"
		case "@font-style":
			return "font-style"
		case "@font-weight":
			return "font-weight"
		case "@enclosure":
			return "enclosure-shape"
		case "@size":
			return "symbol-size"
		case "@arrangement":
			return "harmony-arrangement"
		case "@system":
			return "system-relation"
		case "@symbol":
			return "degree-symbol-value"
		case "@type":
			switch e.name {
			case "harmony":
				return "harmony-type"
			case "extend":
				return "start-stop-continue"
			default:
				return "start-stop-single"
			}
		}
		return "xs:string"
	}
	switch e.name {
	case "root-step", "bass-step":
		return "step"
	case "root-alter", "bass-alter", "numeral-alter", "degree-alter":
		return "semitones"
	case "numeral-root":
		return "numeral-value"
	case "numeral-fifths":
		return "xs:integer"
	case "numeral-mode":
		return "numeral-mode"
	case "kind":
		return "kind-value"
	case "inversion":
		return "xs:nonNegativeInteger"
	case "degree-value", "staff":
		return "xs:positiveInteger"
	case "offset", "duration":
		return "divisions"
	case "syllabic":
		return "syllabic"
	case "degree-type":
		return "degree-type-value"
	}
	return "xs:string"
}
func authoredReadValue(e *sourceElement, name string, raw *AuthoredScalar) (*AuthoredValue, FormStatus) {
	typ := authoredType(e, name)
	r := &PerformanceScalar{Kind: raw.Kind, Text: raw.Text, Decimal: raw.Decimal, Integer: raw.Integer, Unsigned: raw.Unsigned, Boolean: raw.Boolean}
	text := performanceScalarText(r)
	if enum := authoredEnums[typ]; enum != "" {
		if !slices.Contains(strings.Split(enum, "|"), text) {
			return nil, formUnavailable("authored-token-unknown", e.id)
		}
		return &AuthoredValue{Kind: "token", Text: text}, formResolved()
	}
	if typ == "number-of-lines" || typ == "number-level" || typ == "numeral-value" {
		typ = "xs:integer"
	}
	v, st := performanceReadValue(e, name, typ, r)
	st.Reason = strings.Replace(st.Reason, "performance-", "authored-", 1)
	if v == nil {
		return nil, st
	}
	if v.Number != nil {
		low, high := int64(-1), int64(-1)
		switch authoredType(e, name) {
		case "number-of-lines":
			low, high = 0, 3
		case "number-level":
			low, high = 1, 16
		case "numeral-value":
			low, high = 1, 7
		}
		if low >= 0 && (v.Number.Less(fractionInt(low)) || v.Number.Greater(fractionInt(high))) || e.name == "duration" && v.Number.Sign() <= 0 {
			return nil, formUnavailable("authored-number-range", e.id)
		}
	}
	return &AuthoredValue{Kind: v.Kind, Text: v.Text, Number: v.Number, Flag: v.Flag, Unit: v.Unit}, st
}
func authoredAttrNames(e *sourceElement) []string {
	names := map[string][]string{
		"harmony":   {"type", "arrangement", "system", "print-object", "print-frame"},
		"root-step": {"text"}, "bass-step": {"text"}, "root-alter": {"location", "print-object"}, "bass-alter": {"location", "print-object"}, "numeral-alter": {"location", "print-object"}, "numeral-root": {"text"}, "numeral-key": {"print-object"},
		"kind": {"text", "use-symbols", "stack-degrees", "parentheses-degrees", "bracket-degrees"}, "inversion": {"text"}, "degree": {"print-object"}, "degree-value": {"text", "symbol"}, "degree-alter": {"plus-minus"}, "degree-type": {"text"}, "offset": {"sound"},
		"lyric": {"number", "name", "print-object", "time-only"}, "text": {"xml:lang", "dir"}, "extend": {"type"}, "elision": {"smufl"},
		"figured-bass": {"parentheses", "print-object", "print-dot", "print-lyric", "print-spacing"},
		"words":        {"xml:lang", "xml:space", "dir", "enclosure"}, "rehearsal": {"xml:lang", "xml:space", "dir", "enclosure"}, "symbol": {"dir"}, "other-direction": {"smufl", "print-object"}, "other-notation": {"smufl", "type", "number", "print-object"}, "lyric-language": {"number", "name", "xml:lang"}, "footnote": {"xml:lang", "xml:space", "dir", "enclosure"}, "level": {"reference", "bracket", "parentheses", "type", "size"},
	}
	out := slices.Clone(names[e.name])
	v := scalar(e.value)
	if v.IsValid() {
		if meta := metaOf(v.Type()); meta != nil {
			for _, a := range meta.attrs {
				if slices.Contains([]string{"font-family", "font-style", "font-weight", "underline", "overline", "line-through", "enclosure"}, a.name) && !slices.Contains(out, a.name) {
					out = append(out, a.name)
				}
			}
		}
	}
	return out
}
func authoredDefault(e *sourceElement, name string) (string, string) {
	if name == "print-object" || name == "print-spacing" || name == "sound" {
		return "yes", "text-default"
	}
	if e.name == "other-notation" && name == "number" {
		return "1", "xsd-default"
	}
	switch e.name + "/" + name {
	case "level/type":
		return "single", "text-default"
	case "level/reference", "figured-bass/parentheses", "degree-alter/plus-minus":
		return "no", "text-default"
	case "root-alter/location", "bass-alter/location":
		return "right", "text-default"
	case "numeral-alter/location":
		return "left", "text-default"
	case "words/xml:lang", "rehearsal/xml:lang", "footnote/xml:lang":
		return "it", "text-default"
	case "words/dir", "rehearsal/dir", "footnote/dir", "symbol/dir", "text/dir":
		return "ltr", "text-default"
	case "words/enclosure":
		return "none", "text-default"
	case "rehearsal/enclosure":
		return "square", "text-default"
	}
	return "", ""
}
func authoredUnspecified(e *sourceElement, name string) bool {
	return slices.Contains([]string{"font-family", "font-style", "font-weight", "underline", "overline", "line-through", "enclosure", "print-frame", "arrangement", "system", "use-symbols", "stack-degrees", "parentheses-degrees", "bracket-degrees", "bracket", "parentheses", "size"}, name) || e.name == "harmony" && name == "type"
}
func authoredFields(e *sourceElement) []AuthoredField {
	var out []AuthoredField
	read := func(name string, raw *AuthoredScalar) {
		f := AuthoredField{Name: name, Raw: raw, Basis: "explicit", Reading: formResolved()}
		input := raw
		if raw != nil {
			f.From = []AuthoredEvidence{{Node: e.id, Field: name}}
		} else {
			def, basis := authoredDefault(e, strings.TrimPrefix(name, "@"))
			if basis != "" {
				f.Basis = basis
				input = &AuthoredScalar{Kind: "text", Text: def}
			} else {
				f.Basis = "absent"
				f.Reading = formStatus(score.ResolutionMissing, "authored-field-absent", e.id)
				if authoredUnspecified(e, strings.TrimPrefix(name, "@")) {
					f.Basis = "unavailable"
					f.Reading = formUnavailable("authored-default-unspecified", e.id)
				}
			}
		}
		if input != nil {
			f.Value, f.Reading = authoredReadValue(e, name, input)
		}
		out = append(out, f)
	}
	v := scalar(e.value)
	for _, name := range authoredAttrNames(e) {
		var raw *AuthoredScalar
		if v.IsValid() {
			if meta := metaOf(v.Type()); meta != nil {
				for _, a := range meta.attrs {
					if a.name == name {
						raw = authoredScalar(v.FieldByIndex(a.index))
						break
					}
				}
			}
		}
		read("@"+name, raw)
	}
	if raw := authoredScalar(e.value); raw != nil {
		read("#text", raw)
	}
	slices.SortFunc(out, func(a, z AuthoredField) int { return cmp.Compare(a.Name, z.Name) })
	if e.name == "figured-bass" {
		d := AuthoredDeclaration{Fields: out}
		po := authoredField(&d, "@print-object")
		for _, name := range []string{"@print-dot", "@print-lyric"} {
			f := authoredField(&d, name)
			if f.Raw == nil {
				f.Basis = "text-default"
				f.From = []AuthoredEvidence{{Node: e.id, Field: "@print-object"}}
				f.Reading = po.Reading
				if po.Value == nil {
					f.Basis = "unavailable"
				} else {
					f.Value = &AuthoredValue{Kind: "flag", Flag: new(*po.Value.Flag)}
				}
			}
		}
	}
	return out
}

func fractionInt(v int64) fraction.Fraction { return fraction.FromInt(int(v)) }

var authoredEnums = map[string]string{
	"kind-value":          "major|minor|augmented|diminished|dominant|major-seventh|minor-seventh|diminished-seventh|augmented-seventh|half-diminished|major-minor|major-sixth|minor-sixth|dominant-ninth|major-ninth|minor-ninth|dominant-11th|major-11th|minor-11th|dominant-13th|major-13th|minor-13th|suspended-second|suspended-fourth|Neapolitan|Italian|French|German|pedal|power|Tristan|other|none",
	"harmony-type":        "explicit|implied|alternate",
	"harmony-arrangement": "vertical|horizontal|diagonal",
	"system-relation":     "only-top|also-top|none",
	"numeral-mode":        "major|minor|natural minor|melodic minor|harmonic minor",
	"degree-symbol-value": "major|minor|augmented|diminished|half-diminished",
	"step":                "A|B|C|D|E|F|G",
	"syllabic":            "single|begin|middle|end",
	"degree-type-value":   "add|alter|subtract",
	"left-right":          "left|right",
	"start-stop-continue": "start|stop|continue",
	"start-stop-single":   "start|stop|single",
	"text-direction":      "ltr|rtl|lro|rlo",
	"xml-space":           "default|preserve",
	"font-style":          "normal|italic",
	"font-weight":         "normal|bold",
	"symbol-size":         "full|cue|grace-cue|large",
	"enclosure-shape":     "rectangle|square|oval|circle|bracket|inverted-bracket|triangle|diamond|pentagon|hexagon|heptagon|octagon|nonagon|decagon|none",
}
