package musicxml

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-muse/musex/common/fraction"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
)

// A slot identifies the original generated owner until binding has completed.
// Pointer identity is never used to merge structural occurrences.
type inputSlot struct {
	owner   any
	field   string
	value   reflect.Value
	path    string
	numeric bool
}
type inputOccurrence struct {
	path          string
	material      bool
	presenceKnown bool
}
type inputCatalogue struct {
	occurrences    []inputOccurrence
	slots          []inputSlot
	stack          map[any]bool
	records, bytes int64
}

func inputRoot(doc gomusicxml.Document) string {
	switch doc.(type) {
	case *gomusicxml.ScorePartwise:
		return "score-partwise"
	case *gomusicxml.ScoreTimewise:
		return "score-timewise"
	case *gomusicxml.OpusDocument:
		return "opus"
	}
	return ""
}
func expandedInputPath(s string) string {
	s = strings.ReplaceAll(s, "@xlink:", "@{http://www.w3.org/1999/xlink}")
	return strings.ReplaceAll(s, "@xml:", "@{http://www.w3.org/XML/1998/namespace}")
}
func inputQName(s string) string {
	ns, local, ok := strings.Cut(s, " ")
	if ok {
		return "{" + ns + "}" + local
	}
	return s
}
func inputOrdinal(s string, n int) string {
	if n > 1 {
		return s + "[" + strconv.Itoa(n) + "]"
	}
	return s
}
func (c *inputCatalogue) charge(path string, n int64) error {
	c.records++
	c.bytes += n
	limit := ""
	if c.records > 1000000 {
		limit = "snapshot-records=1000000"
	}
	if c.bytes > 512<<20 {
		limit = "snapshot-bytes=536870912"
	}
	if limit != "" {
		return &Error{Kind: ErrNotRead, Reason: "snapshot-resource-limit", Limit: limit, Field: &InputField{Address: InputAddress{Path: path}}}
	}
	return nil
}
func (c *inputCatalogue) walk(v reflect.Value, path string, depth int, presenceKnown bool) error {
	if !v.IsValid() {
		return nil
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		key := v.Interface()
		if c.stack[key] {
			return &Error{Kind: ErrInconsistent, Reason: "cyclic-model", Field: &InputField{Address: InputAddress{Path: path}}}
		}
		c.stack[key] = true
		defer delete(c.stack, key)
		return c.walk(v.Elem(), path, depth, true)
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	if err := inputDepth(path, depth); err != nil {
		return err
	}
	if err := c.charge(path, int64(v.Type().Size())+int64(len(path))); err != nil {
		return err
	}
	c.occurrences = append(c.occurrences, inputOccurrence{path: path, material: true, presenceKnown: presenceKnown})
	counts := map[string]int{}
	var fields func(reflect.Value, int) error
	fields = func(obj reflect.Value, phase int) error {
		for j := range obj.NumField() {
			sf := obj.Type().Field(j)
			fv := obj.Field(j)
			tag, has := sf.Tag.Lookup("xml")
			if sf.Name == "XMLName" || tag == "-" || !sf.IsExported() {
				continue
			}
			if sf.Anonymous && !has {
				for fv.Kind() == reflect.Pointer {
					if fv.IsNil() {
						break
					}
					fv = fv.Elem()
				}
				if fv.Kind() == reflect.Struct {
					if err := fields(fv, phase); err != nil {
						return err
					}
				}
				continue
			}
			name, opts, _ := strings.Cut(tag, ",")
			category := 2
			if hasOption(opts, "attr") {
				category = 0
			} else if hasOption(opts, "chardata") {
				category = 1
			}
			if category != phase {
				continue
			}
			if hasOption(opts, "any") {
				for k := range fv.Len() {
					item := fv.Index(k)
					for m := range item.NumField() {
						branch := item.Field(m)
						if branch.Kind() == reflect.Pointer && branch.IsNil() {
							continue
						}
						bn := kebab(item.Type().Field(m).Name)
						counts[bn]++
						p := path + "/" + inputOrdinal(bn, counts[bn])
						x := branch
						for x.Kind() == reflect.Pointer && !x.IsNil() {
							x = x.Elem()
						}
						if inputScalar(x) {
							if err := inputDepth(p, depth+1); err != nil {
								return err
							}
							if err := c.slot(item, item.Type().Field(m).Name, branch, p); err != nil {
								return err
							}
						} else if err := c.walk(branch, p, depth+1, false); err != nil {
							return err
						}
					}
				}
				continue
			}
			if !has || (name == "" && !hasOption(opts, "chardata")) {
				continue
			}
			p := path
			if hasOption(opts, "attr") {
				p += "/@" + inputQName(name)
			} else if name != "" {
				counts[name]++
				p += "/" + inputOrdinal(name, counts[name])
			}
			x := fv
			for x.Kind() == reflect.Pointer {
				if x.IsNil() {
					x = reflect.New(x.Type().Elem()).Elem()
					break
				}
				x = x.Elem()
			}
			if inputScalar(x) {
				if category == 2 && (fv.Kind() != reflect.Pointer || !fv.IsNil()) {
					if err := inputDepth(p, depth+1); err != nil {
						return err
					}
				}
				if err := c.slot(v, sf.Name, fv, p); err != nil {
					return err
				}
				continue
			}
			if fv.Kind() == reflect.Slice {
				for k := range fv.Len() {
					pp := path + "/" + inputOrdinal(name, k+1)
					if err := c.walk(fv.Index(k), pp, depth+1, true); err != nil {
						return err
					}
				}
			} else if err := c.walk(fv, p, depth+1, false); err != nil {
				return err
			}
		}
		return nil
	}
	for phase := range 3 {
		if err := fields(v, phase); err != nil {
			return err
		}
	}
	return nil
}
func inputDepth(path string, depth int) error {
	if depth > 256 {
		return &Error{Kind: ErrNotRead, Reason: "snapshot-resource-limit", Limit: "snapshot-depth=256", Field: &InputField{Address: InputAddress{Path: path}}}
	}
	return nil
}
func inputScalar(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	switch v.Kind() {
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int64, reflect.Uint, reflect.Uint64, reflect.Float64, reflect.Float32:
		return true
	}
	return false
}
func (c *inputCatalogue) slot(owner reflect.Value, field string, v reflect.Value, path string) error {
	x := v
	for x.Kind() == reflect.Pointer {
		if x.IsNil() {
			x = reflect.New(x.Type().Elem()).Elem()
			break
		}
		x = x.Elem()
	}
	n := int64(len(path)) + 256
	if x.Kind() == reflect.String {
		n += int64(len(x.String()))
	}
	if err := c.charge(path, n); err != nil {
		return err
	}
	numeric := x.Kind() != reflect.String && x.Kind() != reflect.Bool
	var ptr any
	if owner.CanAddr() {
		ptr = owner.Addr().Interface()
	}
	c.slots = append(c.slots, inputSlot{ptr, field, v, path, numeric})
	c.occurrences = append(c.occurrences, inputOccurrence{path: path})
	return nil
}
func catalogueInput(doc gomusicxml.Document) ([]inputSlot, []inputOccurrence, error) {
	c := inputCatalogue{stack: make(map[any]bool)}
	err := c.walk(reflect.ValueOf(doc), "/"+inputRoot(doc), 1, true)
	return c.slots, c.occurrences, err
}

func inputAtomic(e validation.Evidence[validation.Atomic]) (*InputNumber, error) {
	if e.State != validation.EvidenceKnown {
		return nil, &Error{Kind: ErrNotRead, Reason: "incomplete-source-values"}
	}
	var r *big.Rat
	switch e.Value.Kind {
	case validation.AtomicDecimal:
		r = e.Value.Decimal.Value()
	case validation.AtomicInteger:
		if x := e.Value.Integer.Value(); x != nil {
			r = new(big.Rat).SetInt(x)
		}
	}
	if r == nil {
		return nil, &Error{Kind: ErrNotRead, Reason: "numeric-lexical"}
	}
	return inputRat(r)
}
func inputRat(r *big.Rat) (*InputNumber, error) {
	n := &InputNumber{Numerator: r.Num().String(), Denominator: r.Denom().String()}
	f, err := fraction.FromBigRat(r)
	if err != nil {
		return n, &Error{Kind: ErrOutOfRange, Reason: "fraction-range", Limit: "fraction-component=2^255-1", Cause: err}
	}
	n.Exact = f
	return n, nil
}
func modelInputNumber(v reflect.Value) (*InputNumber, string) {
	switch v.Kind() {
	case reflect.Float64, reflect.Float32:
		x := v.Float()
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, "non-finite-model"
		}
		r, _ := new(big.Rat).SetString(strconv.FormatFloat(x, 'g', -1, 64))
		n, err := inputRat(r)
		if err != nil {
			return n, "model-number-range"
		}
		return n, ""
	case reflect.Int, reflect.Int64:
		n, _ := inputRat(new(big.Rat).SetInt64(v.Int()))
		return n, ""
	case reflect.Uint, reflect.Uint64:
		n, _ := inputRat(new(big.Rat).SetInt(new(big.Int).SetUint64(v.Uint())))
		return n, ""
	}
	return nil, "unknown-numeric-type"
}
func inputNumberError(s gomusicxml.SourceValue) (*InputNumber, error) {
	digits := 0
	for _, ch := range s.Lexical {
		if ch >= '0' && ch <= '9' {
			digits++
		}
	}
	if digits > gomusicxml.SourceValueMaxDigits {
		return nil, &Error{Kind: ErrNotRead, Reason: string(gomusicxml.SourceValueTooLong), Limit: "source-digits=65536"}
	}
	if s.Value.State != validation.EvidenceKnown {
		reason := "incomplete-source-values"
		limit := ""
		switch s.Value.Reason {
		case gomusicxml.SourceValueNotDecimal, gomusicxml.SourceValueNotInteger:
			reason = "numeric-lexical"
		case gomusicxml.SourceValueTooLong:
			reason = string(s.Value.Reason)
			limit = "source-digits=65536"
		}
		return nil, &Error{Kind: ErrNotRead, Reason: reason, Limit: limit}
	}
	if s.Kind == validation.AtomicInteger {
		x := s.Value.Value.Integer.Value()
		if x == nil {
			return nil, &Error{Kind: ErrNotRead, Reason: "numeric-lexical"}
		}
		n := &InputNumber{Numerator: x.String(), Denominator: "1"}
		unsigned := false
		switch s.Type {
		case "AccordionMiddle", "BeamLevel", "MIDI128", "MIDI16", "MIDI16384", "Milliseconds", "NumberLevel", "NumberOfLines", "NumeralValue", "StaffLine", "StaffNumber", "StringNumber", "PositiveInteger", "NonNegativeInteger", "uint64":
			unsigned = true
		case "Integer", "Fifths", "Octave", "StaffLinePosition", "TremoloMarks", "int64":
			// These are the signed scalar families in the pinned generated model.
		default:
			return n, &Error{Kind: ErrNotRead, Reason: "unknown-numeric-type"}
		}
		if unsigned {
			if x.Sign() < 0 || x.BitLen() > 64 {
				return n, &Error{Kind: ErrOutOfRange, Reason: "unsigned-integer-range", Limit: "uint64=0..18446744073709551615"}
			}
		} else if !x.IsInt64() {
			return n, &Error{Kind: ErrOutOfRange, Reason: "signed-integer-range", Limit: "int64=-9223372036854775808..9223372036854775807"}
		}
	}
	n, err := inputAtomic(s.Value)
	if err != nil {
		return n, err
	}
	return n, nil
}
func inputSourceField(s gomusicxml.SourceValue) (InputField, error) {
	f := InputField{Address: InputAddress{Entry: s.Location.Entry, Path: expandedInputPath(s.Location.Path)}, Field: s.Field, Presence: PresencePresent, Origin: OriginUnknown, Default: DefaultNone, Lexical: new(s.Lexical), Model: s.Model, Location: new(inputCopy(s.Location))}
	if s.Owner != nil {
		t := reflect.TypeOf(s.Owner)
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		f.OwnerType = t.Name()
	} else {
		f.Reason = "source-owner-unavailable"
	}
	n, err := inputNumberError(s)
	f.Number = n
	f.EffectiveNumber = inputCopy(n)
	if err != nil {
		if e, ok := err.(*Error); ok {
			f.Reason = e.Reason
			e.Field = new(inputCopy(f))
		}
	}
	return f, err
}
func (s *inputState) add(f InputField) {
	if !s.retain(f, f.Address) {
		return
	}
	if !s.retention.charge(1, int64(128+len(f.Address.Entry)+len(f.Address.Path)), f.Address) {
		return
	}
	if s.index == nil {
		s.index = make(map[inputKey]int)
	}
	if !inputGrow(s, &s.fields, f.Address) {
		return
	}
	key := inputKey{f.Address.Entry, f.Address.Path}
	s.index[key] = len(s.fields)
	s.fields = append(s.fields, f)
}
func inputUnknown(owner any, field string) error {
	return &Error{Kind: ErrNotRead, Reason: "incomplete-source-values", Cause: fmt.Errorf("exact operand %T.%s unavailable", owner, field)}
}

func (e *sourceElement) inputField(name string) (InputField, bool) {
	if e == nil {
		return InputField{}, false
	}
	var b strings.Builder
	for _, p := range e.path {
		b.WriteByte('/')
		b.WriteString(inputOrdinal(p.Element, p.Ordinal))
	}
	if name != "#text" {
		b.WriteByte('/')
		if !strings.HasPrefix(name, "@") {
			b.WriteByte('@')
		}
		b.WriteString(name)
	}
	f, ok := e.inputFields[expandedInputPath(b.String())]
	return f, ok
}
func (e *sourceElement) exactNumber(name string) (fraction.Fraction, error) {
	f, ok := e.inputField(name)
	if !ok || f.EffectiveNumber == nil || !f.EffectiveNumber.Exact.IsValid() {
		return fraction.Fraction{}, ErrNotation
	}
	return f.EffectiveNumber.Exact, nil
}
