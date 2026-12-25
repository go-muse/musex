package musicxml

import (
	"math"
	"reflect"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
)

// Input is an immutable snapshot. Its zero value and nil receiver are unset.
type Input struct{ state *inputState }

// InputKind identifies a supplied model, XML stream, or MXL package.
type InputKind string

const (
	InputModel InputKind = "model"
	InputXML   InputKind = "xml"
	InputMXL   InputKind = "mxl"
)

// InputAddress identifies a canonical Entry and Path; Node is optional carrier metadata.
type InputAddress struct {
	Entry string
	Path  string
	Node  score.StructureID
}

// InputNumber retains a reduced exact rational; Exact is invalid when it exceeds Fraction bounds.
type InputNumber struct {
	Numerator   string
	Denominator string
	Exact       fraction.Fraction
}

// InputField separates supplied content, presence, origin, and effective defaults.
type InputField struct {
	Address         InputAddress
	OwnerType       string
	Field           string
	Presence        InputPresence
	Origin          InputOrigin
	Lexical         *string
	Text            *string
	Number          *InputNumber
	EffectiveText   *string
	EffectiveNumber *InputNumber
	Default         InputDefault
	Model           gomusicxml.ModelValueState
	Location        *validation.Location
	OriginEvidence  *validation.SourceOriginContextResult
	Reason          string
}

// InputPresence distinguishes absent, present, and unproved scalar slots.
type InputPresence string

const (
	PresencePresent InputPresence = "present"
	PresenceAbsent  InputPresence = "absent"
	PresenceUnknown InputPresence = "unknown"
)

// InputOrigin describes an occurrence, not per-character value history.
type InputOrigin string

const (
	OriginWritten    InputOrigin = "written"
	OriginEntity     InputOrigin = "entity"
	OriginDTDDefault InputOrigin = "dtd-default"
	OriginModel      InputOrigin = "model"
	OriginUnknown    InputOrigin = "unknown"
)

// InputDefault identifies the source of an effective default.
type InputDefault string

const (
	DefaultNone        InputDefault = "none"
	DefaultSchema      InputDefault = "schema"
	DefaultDescription InputDefault = "description"
	DefaultUnknown     InputDefault = "unknown"
)

// InputCheckState describes the completion of a particular check.
type InputCheckState string

const (
	CheckPassed        InputCheckState = "passed"
	CheckViolated      InputCheckState = "violated"
	CheckIncomplete    InputCheckState = "incomplete"
	CheckNotPerformed  InputCheckState = "not-performed"
	CheckNotApplicable InputCheckState = "not-applicable"
)

// InputChecks preserves compatibility report slots and the adapter conversion state.
// Ordinary imports do not request external assessments; their report slots are nil.
type InputChecks struct {
	SourceXML  *validation.Report
	SourceMXL  *validation.AssessmentBundle
	LoadingXML *validation.Report
	LoadingMXL *validation.AssessmentBundle
	ModelXML   *validation.Report
	ModelMXL   *validation.AssessmentBundle
	Conversion validation.ConversionResult
	Projection *gomusicxml.ProjectionError
	Musex      InputCheckState
}

// InputLinkState describes a target without fetching external resources.
type InputLinkState string

const (
	LinkUnresolved InputLinkState = "unresolved"
	LinkAvailable  InputLinkState = "available"
	LinkMissing    InputLinkState = "missing"
	LinkInvalid    InputLinkState = "invalid"
	LinkExternal   InputLinkState = "external"
)

// InputLink preserves one href occurrence and its independent resolution and interpretation.
type InputLink struct {
	Address        InputAddress
	Element        string
	Href           string
	Target         string
	Fragment       string
	State          InputLinkState
	Interpretation InputCheckState
	Reason         string
}

// InputProperty identifies an assessed property; additional string values are permitted.
type InputProperty string

// FidelityState describes how one applicable property was transferred.
type FidelityState string

const (
	FidelityPreserved     FidelityState = "preserved"
	FidelityTransformed   FidelityState = "transformed"
	FidelityLimited       FidelityState = "limited"
	FidelityUnavailable   FidelityState = "unavailable"
	FidelityNotPerformed  FidelityState = "not-performed"
	FidelityNotApplicable FidelityState = "not-applicable"
)

// InputAssessment reports one property at an address, with reasons and related occurrences.
type InputAssessment struct {
	Address  InputAddress
	Property InputProperty
	State    FidelityState
	Reason   string
	Limit    string
	Related  []InputAddress
}

type inputState struct {
	interpretations map[inputKey]InputAssessment
	retention       *inputRetention
	kind            InputKind
	root, entry     string
	document        gomusicxml.Document
	roots           []gomusicxml.MXLRootFile
	resources       []gomusicxml.MXLResource
	fields          []InputField
	index           map[inputKey]int
	links           []InputLink
	checks          InputChecks
	fidelity        []InputAssessment
}
type inputKey struct{ entry, path string }

// IsSet reports whether an import established a snapshot.
func (i *Input) IsSet() bool { return i != nil && i.state != nil }

// Kind returns the input kind, or an empty string when unset.
func (i *Input) Kind() InputKind {
	if !i.IsSet() {
		return ""
	}
	return i.state.kind
}

// Root returns the MusicXML root local name, or an empty string.
func (i *Input) Root() string {
	if !i.IsSet() {
		return ""
	}
	return i.state.root
}

// Entry returns the primary MXL path; XML and model inputs have no entry.
func (i *Input) Entry() string {
	if !i.IsSet() {
		return ""
	}
	return i.state.entry
}

// Document returns a deep independent copy of the converted model, when available.
func (i *Input) Document() gomusicxml.Document {
	if !i.IsSet() {
		return nil
	}
	return inputCopy(i.state.document)
}

// RootFiles returns independent rootfile declarations in container order.
func (i *Input) RootFiles() []gomusicxml.MXLRootFile {
	if !i.IsSet() {
		return nil
	}
	return inputCopy(i.state.roots)
}

// Resources returns independent ordinary non-primary resource bytes.
func (i *Input) Resources() []gomusicxml.MXLResource {
	if !i.IsSet() {
		return nil
	}
	return inputCopy(i.state.resources)
}

// Fields returns independent scalar facts in structural order.
func (i *Input) Fields() []InputField {
	if !i.IsSet() {
		return nil
	}
	return inputCopy(i.state.fields)
}

// Links returns independent href occurrences in model structural order.
func (i *Input) Links() []InputLink {
	if !i.IsSet() {
		return nil
	}
	return inputCopy(i.state.links)
}

// Checks returns independently editable copies of the retained reports.
func (i *Input) Checks() InputChecks {
	if !i.IsSet() {
		return InputChecks{}
	}
	return inputCopy(i.state.checks)
}

// Fidelity returns independent property assessments and related addresses.
func (i *Input) Fidelity() []InputAssessment {
	if !i.IsSet() {
		return nil
	}
	return inputCopy(i.state.fidelity)
}

// Field looks up Entry and canonical Path, ignoring the supplied Node.
func (i *Input) Field(a InputAddress) (InputField, bool) {
	if !i.IsSet() || a.Path == "" {
		return InputField{}, false
	}
	n, ok := i.state.index[inputKey{a.Entry, a.Path}]
	if !ok {
		return InputField{}, false
	}
	return inputCopy(i.state.fields[n]), true
}

// Equal compares snapshot contents, normalizing internal identities and nil/empty slices.
func (i *Input) Equal(other *Input) bool {
	if i == nil || other == nil {
		return i == nil && other == nil
	}
	if !i.IsSet() || !other.IsSet() {
		return i.IsSet() == other.IsSet()
	}
	normalize := func(s *inputState) []any {
		fields, links, fidelity := inputCopy(s.fields), inputCopy(s.links), inputCopy(s.fidelity)
		ids := make(map[score.StructureID]score.StructureID)
		node := func(id score.StructureID) score.StructureID {
			if id == 0 {
				return 0
			}
			if n, ok := ids[id]; ok {
				return n
			}
			n := score.StructureID(len(ids) + 1)
			ids[id] = n
			return n
		}
		for j := range fields {
			fields[j].Address.Node = node(fields[j].Address.Node)
		}
		for j := range links {
			links[j].Address.Node = node(links[j].Address.Node)
		}
		for j := range fidelity {
			fidelity[j].Address.Node = node(fidelity[j].Address.Node)
			for k := range fidelity[j].Related {
				fidelity[j].Related[k].Node = node(fidelity[j].Related[k].Node)
			}
		}
		return []any{s.kind, s.root, s.entry, s.document, s.roots, s.resources, fields, links, s.checks, fidelity}
	}
	return inputEquivalent(reflect.ValueOf(normalize(i.state)), reflect.ValueOf(normalize(other.state)))
}

// inputCopy recursively owns exported DTO payload. Opaque immutable values,
// including upstream exact numbers and bundles, retain their public value semantics.
func inputCopy[T any](v T) T {
	r := inputCopyValue(reflect.ValueOf(v))
	if !r.IsValid() {
		return v
	}
	return r.Interface().(T)
}
func inputCopyValue(v reflect.Value) reflect.Value {
	if !v.IsValid() {
		return v
	}
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		r := reflect.New(v.Type()).Elem()
		r.Set(inputCopyValue(v.Elem()))
		return r
	case reflect.Pointer:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		r := reflect.New(v.Type().Elem())
		r.Elem().Set(inputCopyValue(v.Elem()))
		return r
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		r := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for j := range v.Len() {
			r.Index(j).Set(inputCopyValue(v.Index(j)))
		}
		return r
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		r := reflect.MakeMapWithSize(v.Type(), v.Len())
		it := v.MapRange()
		for it.Next() {
			r.SetMapIndex(inputCopyValue(it.Key()), inputCopyValue(it.Value()))
		}
		return r
	case reflect.Struct:
		r := reflect.New(v.Type()).Elem()
		r.Set(v)
		for j := range v.NumField() {
			if v.Type().Field(j).IsExported() {
				r.Field(j).Set(inputCopyValue(v.Field(j)))
			}
		}
		return r
	case reflect.Array:
		r := reflect.New(v.Type()).Elem()
		for j := range v.Len() {
			r.Index(j).Set(inputCopyValue(v.Index(j)))
		}
		return r
	default:
		return v
	}
}

// Each retained inspection/loading run owns a distinct ID namespace. Preserve
// references within a run while comparing corresponding namespaces bijectively.
func inputEquivalent(a, b reflect.Value) bool {
	forward, reverse := map[string]string{}, map[string]string{}
	var equal func(reflect.Value, reflect.Value, bool) bool
	equal = func(a, b reflect.Value, identity bool) bool {
		if !a.IsValid() || !b.IsValid() {
			return a.IsValid() == b.IsValid()
		}
		if a.Type() != b.Type() {
			return false
		}
		if a.CanInterface() && b.CanInterface() {
			switch x := a.Interface().(type) {
			case fraction.Fraction:
				y := b.Interface().(fraction.Fraction)
				return !x.IsValid() && !y.IsValid() || x.Equal(y)
			case validation.Decimal:
				return x.Equal(b.Interface().(validation.Decimal))
			case validation.Integer:
				return x.Equal(b.Interface().(validation.Integer))
			}
		}
		switch a.Kind() {
		case reflect.Interface, reflect.Pointer:
			if a.IsNil() || b.IsNil() {
				return a.IsNil() == b.IsNil()
			}
			return equal(a.Elem(), b.Elem(), identity)
		case reflect.Struct:
			for j := range a.NumField() {
				name := a.Type().Field(j).Name
				if name == "XMLName" {
					continue
				}
				id := name == "DocumentID" || name == "documentID" || name == "CanonicalID" || name == "SnapshotID"
				if !equal(a.Field(j), b.Field(j), id) {
					return false
				}
			}
			return true
		case reflect.Slice, reflect.Array:
			if a.Len() != b.Len() {
				return false
			}
			for j := range a.Len() {
				if !equal(a.Index(j), b.Index(j), identity) {
					return false
				}
			}
			return true
		case reflect.Map:
			if a.Len() != b.Len() {
				return false
			}
			it := a.MapRange()
			for it.Next() {
				if !equal(it.Value(), b.MapIndex(it.Key()), identity) {
					return false
				}
			}
			return true
		case reflect.String:
			x, y := a.String(), b.String()
			if x == y {
				return true
			}
			if identity || a.Type().PkgPath() == "github.com/go-muse/musicxml/validation" {
				if strings.HasPrefix(x, "mxl-entry-") && strings.HasPrefix(y, "mxl-entry-") && len(x) == len("mxl-entry-")+64 && len(y) == len(x) {
					if v, ok := forward[x]; ok {
						return v == y
					}
					if _, ok := reverse[y]; ok {
						return false
					}
					forward[x] = y
					reverse[y] = x
					return true
				}
				const prefix = "resource-run-"
				const end = len(prefix) + 32
				if len(x) > end && len(y) > end && strings.HasPrefix(x, prefix) && strings.HasPrefix(y, prefix) && x[end:] == y[end:] {
					px, py := x[:end], y[:end]
					if v, ok := forward[px]; ok {
						return v == py
					}
					if _, ok := reverse[py]; ok {
						return false
					}
					forward[px] = py
					reverse[py] = px
					return true
				}
			}
			return false
		case reflect.Bool:
			return a.Bool() == b.Bool()
		case reflect.Float32, reflect.Float64:
			return a.Float() == b.Float() || math.IsNaN(a.Float()) && math.IsNaN(b.Float())
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return a.Int() == b.Int()
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return a.Uint() == b.Uint()
		default:
			return a.IsZero() && b.IsZero()
		}
	}
	return equal(a, b, false)
}
