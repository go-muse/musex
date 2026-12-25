package musicxml

import (
	"bytes"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-muse/musex/common/fraction"

	gomusicxml "github.com/go-muse/musicxml"
)

type exactInput map[any]map[string]InputField

func (x exactInput) number(owner any, field string) (fraction.Fraction, error) {
	if f, ok := x[owner][field]; ok {
		if f.EffectiveNumber != nil && f.EffectiveNumber.Exact.IsValid() {
			return f.EffectiveNumber.Exact, nil
		}
		kind := ErrInconsistent
		reason := "model-number-unavailable"
		if f.Reason == "non-finite-model" {
			kind = ErrInconsistent
			reason = f.Reason
		}
		if f.Reason == "model-number-range" {
			if f.Number != nil {
				if r, ok := new(big.Rat).SetString(f.Number.Numerator + "/" + f.Number.Denominator); ok {
					if _, err := inputRat(r); err != nil {
						e := err.(*Error)
						e.Field = new(inputCopy(f))
						return fraction.Fraction{}, e
					}
				}
			}
			kind = ErrOutOfRange
			reason = "fraction-range"
		}
		return fraction.Fraction{}, &Error{Kind: kind, Reason: reason, Field: new(inputCopy(f))}
	}
	return fraction.Fraction{}, inputUnknown(owner, field)
}

// importDecoded reads once, then delegates parsing to the ordinary loader.
func importDecoded(r io.Reader, cfg config, kind InputKind) (*Result, error) {
	s := &inputState{kind: kind, checks: InputChecks{Musex: CheckNotPerformed}}
	in := &Input{state: s}
	defer func() { s.retention = nil }()
	data, err := io.ReadAll(io.LimitReader(r, (64<<20)+1))
	if err != nil {
		return nil, &Error{Kind: ErrNotRead, Input: in, Cause: err}
	}
	if len(data) > 64<<20 {
		return nil, &Error{Kind: ErrNotRead, Input: in, Reason: "input-resource-limit", Limit: "input-bytes=67108864"}
	}
	var doc gomusicxml.Document
	if kind == InputXML {
		doc, err = gomusicxml.Decode(bytes.NewReader(data))
	} else {
		var pkg *gomusicxml.MXLPackage
		pkg, err = gomusicxml.DecodeMXLPackage(bytes.NewReader(data))
		if err == nil && pkg != nil {
			doc = pkg.Document
			s.roots = pkg.RootFiles
			s.resources = pkg.Resources
			if len(s.roots) > 0 {
				s.entry = s.roots[0].FullPath
			}
		}
	}
	if err != nil {
		return nil, inputResourceFailure(in, err)
	}
	if err = s.retainIngress(in); err != nil {
		return nil, err
	}
	s.containerFields()
	return finishInput(doc, cfg, in)
}
func finishInput(doc gomusicxml.Document, cfg config, in *Input) (*Result, error) {
	s := in.state
	defer func() { s.interpretations = nil; s.retention = nil }()
	s.root = inputRoot(doc)
	if s.root == "" {
		return nil, &Error{Kind: ErrUnsupportedKind, Input: in}
	}
	slots, occurrences, err := catalogueInput(doc)
	if err != nil {
		e := err.(*Error)
		e.Input = in
		s.checks.Musex = CheckIncomplete
		return nil, e
	}
	bound := make([]InputField, len(slots))
	for j, slot := range slots {
		f := InputField{Address: InputAddress{Entry: s.entry, Path: slot.path}, OwnerType: reflect.TypeOf(slot.owner).Elem().Name(), Field: slot.field, Presence: PresencePresent, Origin: OriginModel, Default: DefaultNone}
		v := slot.value
		absent := v.Kind() == reflect.Pointer && v.IsNil()
		if absent {
			f.Presence = PresenceAbsent
			f.Origin = OriginUnknown
			f.Reason = "absent"
		} else {
			for v.Kind() == reflect.Pointer {
				v = v.Elem()
			}
			if slot.numeric {
				f.Number, f.Reason = modelInputNumber(v)
				f.EffectiveNumber = inputCopy(f.Number)
				if f.Reason == "non-finite-model" {
					f.Text = new(strconv.FormatFloat(v.Float(), 'g', -1, 64))
					f.EffectiveText = cloneOptional(f.Text)
				}
			} else {
				text := fmt.Sprint(v.Interface())
				f.Text = new(text)
				f.EffectiveText = new(text)
			}
		}
		if f.Presence == PresenceAbsent {
			if def, ok := inputDefaultValues[f.OwnerType+"."+f.Field]; ok {
				f.Default = DefaultSchema
				if slot.numeric {
					if rat, ok := new(big.Rat).SetString(def); ok {
						f.EffectiveNumber, _ = inputRat(rat)
					}
				} else {
					f.EffectiveText = new(def)
				}
			}
		}
		if f.Presence == PresenceAbsent && (slot.field == "Version" || slot.field == "Implicit" || slot.field == "NonControlling") {
			text := "no"
			if slot.field == "Version" {
				text = "1.0"
			}
			f.Default = DefaultDescription
			if slot.field == "Version" {
				f.Default = DefaultSchema
			}
			f.EffectiveText = new(text)
		}
		s.add(f)
		if err := s.retentionError(in); err != nil {
			return nil, err
		}
		bound[j] = f
	}
	if !s.retain(doc, InputAddress{Entry: s.entry}) {
		return nil, s.retentionError(in)
	}
	clone := inputCopy(doc)
	s.document = clone
	copied, _, err := catalogueInput(clone)
	if err != nil {
		return nil, err
	}
	// Charge the owned lookup tables before allocating their backing storage.
	if !s.retention.charge(int64(len(copied)), int64(len(copied))*256+256, InputAddress{Entry: s.entry}) {
		return nil, s.retentionError(in)
	}
	exact := make(exactInput)
	for j, slot := range copied {
		if exact[slot.owner] == nil {
			exact[slot.owner] = map[string]InputField{}
		}
		exact[slot.owner][slot.field] = bound[j]
	}
	cfg.snapshot = s
	cfg.exact = exact
	cfg.inputFields = make(map[string]InputField, len(s.fields))
	for _, f := range s.fields {
		if f.Address.Entry == s.entry {
			cfg.inputFields[f.Address.Path] = f
		}
	}
	s.links = nil
	s.buildLinks()
	// Material rows must exist when notation assigns the existing carriers.
	s.assessOccurrences(occurrences)
	if err := s.retentionError(in); err != nil {
		return nil, err
	}
	var res *Result
	if s.root == "opus" {
		res = &Result{Report: &Report{}}
	} else {
		res, err = importDocument(clone, cfg)
	}
	if err != nil {
		s.checks.Musex = CheckViolated
		if e, ok := err.(*Error); ok {
			e.Input = in

		}
		return nil, err
	}
	s.checks.Musex = CheckPassed
	s.documentAssessments()
	s.assessFields()
	s.orderFidelity(occurrences)
	if err := s.retentionError(in); err != nil {
		return nil, err
	}
	res.Input = in
	return res, nil
}
func (s *inputState) containerFields() {
	for j, r := range s.roots {
		path := "/container/rootfiles/" + inputOrdinal("rootfile", j+1)
		for _, name := range []string{"FullPath", "MediaType"} {
			p := path + "/@full-path"
			text := new(r.FullPath)
			def := DefaultNone
			if name == "MediaType" {
				p = path + "/@media-type"
				text = cloneOptional(r.MediaType)
			}
			f := InputField{Address: InputAddress{Entry: "META-INF/container.xml", Path: p}, OwnerType: "MXLRootFile", Field: name, Presence: PresencePresent, Origin: OriginModel, Default: def, Text: text, EffectiveText: cloneOptional(text)}
			if text == nil {
				f.Presence = PresenceAbsent
				f.Origin = OriginUnknown
				f.Reason = "absent"
				f.Default = DefaultDescription
				f.EffectiveText = new("application/vnd.recordare.musicxml+xml")
			}
			s.add(f)
		}
	}
}
func (s *inputState) assessFields() {
	for _, f := range s.fields {
		for _, p := range []InputProperty{"content", "number", "presence", "origin", "occurrence", "interpretation"} {
			if p == "number" && f.Number == nil && f.EffectiveNumber == nil && f.Reason != "non-finite-model" {
				continue
			}
			a := InputAssessment{Address: f.Address, Property: p, State: FidelityPreserved}
			if p == "number" && f.Number == nil {
				a.State = FidelityUnavailable
				a.Reason = f.Reason
				if a.Reason == "" {
					a.Reason = "number-unavailable"
				}
			}
			if p == "origin" && f.Origin == OriginUnknown {
				a.State = FidelityUnavailable
				a.Reason = f.Reason
				if a.Reason == "" {
					a.Reason = "source-origin-unavailable"
				}
			}
			if p == "presence" && f.Presence == PresenceUnknown {
				a.State = FidelityUnavailable
				a.Reason = f.Reason
			}
			if p == "interpretation" {
				a.State = FidelityNotPerformed
				a.Reason = "raw-field"
				if v, ok := s.interpretations[inputKey{f.Address.Entry, f.Address.Path}]; ok {
					a.State = v.State
					a.Reason = v.Reason
				}
			}
			s.assess(a)
		}
		if f.Number != nil && !f.Number.Exact.IsValid() {
			s.assess(InputAssessment{Address: f.Address, Property: "number-normalization", State: FidelityUnavailable, Reason: f.Reason})
		}
	}
}

func (x exactInput) positive(owner any, field string) (fraction.Fraction, error) {
	f, err := x.number(owner, field)
	if err != nil {
		return f, err
	}
	if f.Sign() <= 0 {
		return fraction.Fraction{}, &Error{Kind: ErrInconsistent, Cause: errNotPositive, Field: new(inputCopy(x[owner][field]))}
	}
	return f, nil
}

func exactFractionInteger(f fraction.Fraction, err error) (*big.Int, bool) {
	if err != nil || !f.IsValid() || !f.IsInteger() {
		return nil, false
	}
	r, _ := f.BigRat()
	return new(big.Int).Set(r.Num()), true
}
func (x exactInput) integer(owner any, field string) (*big.Int, bool) {
	f, err := x.number(owner, field)
	return exactFractionInteger(f, err)
}
func (e *sourceElement) inputPath() string {
	var b strings.Builder
	for _, p := range e.path {
		b.WriteByte('/')
		b.WriteString(inputOrdinal(p.Element, p.Ordinal))
	}
	return b.String()
}

func (x exactInput) sign(owner any, field string) (int, error) {
	if f, ok := x[owner][field]; ok && f.EffectiveNumber != nil {
		if n, ok := new(big.Int).SetString(f.EffectiveNumber.Numerator, 10); ok {
			return n.Sign(), nil
		}
	}
	_, err := x.number(owner, field)
	return 0, err
}
