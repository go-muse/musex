package musicxml

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-muse/musex/common/fraction"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
)

type exactInput map[any]map[string]InputField

func (x exactInput) number(owner any, field string) (fraction.Fraction, error) {
	if f, ok := x[owner][field]; ok {
		if f.EffectiveNumber != nil && f.EffectiveNumber.Exact.IsValid() {
			return f.EffectiveNumber.Exact, nil
		}
		kind := ErrNotRead
		reason := "incomplete-source-values"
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
func inspectionDictionaries() *gomusicxml.DictionaryOptions {
	return &gomusicxml.DictionaryOptions{Source: gomusicxml.BundledDictionarySource(), Selections: []validation.DictionarySelection{
		{Manifest: validation.DictionaryManifestSMuFL14Canonical, Relations: []validation.DictionaryRelation{validation.DictionaryRelationCanonicalName}},
		{Manifest: validation.DictionaryManifestIPARepresentation2015Unicode13, Relations: []validation.DictionaryRelation{validation.DictionaryRelationIPARepresentation}},
	}}
}
func reportInput(r validation.Report) *validation.Report {
	if !r.Requested {
		return nil
	}
	return new(r)
}
func bundleInput(b validation.AssessmentBundle) *validation.AssessmentBundle {
	if b.PackageReport().Requested || b.ResourceCount() > 0 {
		return new(b)
	}
	return nil
}
func importAssessed(r io.Reader, cfg config, kind InputKind) (*Result, error) {
	s := &inputState{kind: kind, checks: InputChecks{Musex: CheckNotPerformed}}
	in := &Input{state: s}
	defer func() { s.retention = nil }()
	data, readErr := io.ReadAll(io.LimitReader(r, (64<<20)+1))
	if readErr != nil {
		return nil, &Error{Kind: ErrNotRead, Input: in, Cause: readErr}
	}
	if len(data) > 64<<20 {
		return nil, &Error{Kind: ErrNotRead, Input: in, Reason: "input-resource-limit", Limit: "input-bytes=67108864"}
	}
	var doc gomusicxml.Document
	var values *gomusicxml.SourceValues
	var loadErr, inspectErr error
	if kind == InputXML {
		report, e := gomusicxml.InspectXML(context.Background(), bytes.NewReader(data), gomusicxml.SourceOptions{Profile: gomusicxml.ProfileSourceSemantics, Context: validation.ContextFamilySourceOrigins, Dictionaries: inspectionDictionaries()})
		inspectErr = e
		s.checks.SourceXML = reportInput(report)
		loaded, e := gomusicxml.DecodeAssessed(context.Background(), bytes.NewReader(data), gomusicxml.DecodeAssessmentOptions{SourceValues: true, Lenient: true})
		loadErr = e
		doc = loaded.Document
		values = loaded.SourceValues
		s.checks.LoadingXML = reportInput(loaded.SourceLine)
		s.checks.ModelXML = reportInput(loaded.ModelLine)
		s.checks.Conversion = loaded.Conversion
	} else {
		report, e := gomusicxml.InspectMXL(context.Background(), bytes.NewReader(data), gomusicxml.MXLAssessmentOptions{Graph: gomusicxml.MXLGraphOptions{Profile: gomusicxml.ProfileMXLSourceSemantics, Context: validation.ContextFamilySourceOrigins, Dictionaries: inspectionDictionaries()}})
		inspectErr = e
		s.checks.SourceMXL = bundleInput(report)
		loaded, e := gomusicxml.DecodeMXLAssessed(context.Background(), bytes.NewReader(data), gomusicxml.DecodeMXLAssessmentOptions{SourceValues: true, Lenient: true})
		loadErr = e
		values = loaded.SourceValues
		s.checks.LoadingMXL = bundleInput(loaded.SourceLine)
		s.checks.ModelMXL = bundleInput(loaded.ModelLine)
		s.checks.Conversion = loaded.Conversion
		if loaded.Package != nil {
			doc = loaded.Package.Document
			s.roots = loaded.Package.RootFiles
			s.resources = loaded.Package.Resources
		}
	}
	if p, ok := errors.AsType[*gomusicxml.ProjectionError](loadErr); ok {
		s.checks.Projection = new(*p)
	}
	if values != nil {
		s.root = values.Root
		s.entry = values.Entry
		if len(s.roots) == 0 {
			s.roots = inputCopy(values.RootFiles)
		}
	}
	if inspectErr != nil {
		reason := "source-assessment-start-failed:" + inspectErr.Error()
		state := FidelityNotPerformed
		limit := ""
		if e, ok := errors.AsType[*validation.ResourceError](inspectErr); ok {
			reason = "source-assessment-resource-limit"
			state = FidelityLimited
			limit = fmt.Sprintf("%s=%d; used=%d; requested=%d", e.Kind, e.Limit, e.Used, e.Requested)
		}
		s.assess(InputAssessment{Address: InputAddress{Entry: s.entry}, Property: "source-semantics", State: state, Reason: reason, Limit: limit})
	}
	if err := s.retainIngress(in); err != nil {
		return nil, err
	}
	s.containerFields()
	// Numeric source order is authoritative, even if conversion failed.
	if values != nil {
		for _, sv := range values.Values {
			f, err := inputSourceField(sv)
			if err != nil {
				s.add(f)
				e := err.(*Error)
				e.Input = in
				e.Cause = joinInputCauses(e.Cause, loadErr)
				s.buildLinks(values)
				return nil, e
			}
		}
	}
	if noDocument(doc) {
		s.buildLinks(values)
		if values != nil {
			for _, v := range values.Values {
				f, _ := inputSourceField(v)
				s.add(f)
			}
		}
		s.checks.Musex = CheckIncomplete
		return nil, inputResourceFailure(in, loadErr)
	}
	if loadErr != nil && !onlyProjection(loadErr) {
		s.buildLinks(values)
		s.checks.Musex = CheckIncomplete
		return nil, inputResourceFailure(in, loadErr)
	}
	if len(s.roots) > 0 && s.roots[0].MediaType != nil && *s.roots[0].MediaType != "application/vnd.recordare.musicxml+xml" {
		f, _ := in.Field(InputAddress{Entry: "META-INF/container.xml", Path: "/container/rootfiles/rootfile/@media-type"})
		return nil, &Error{Kind: ErrNotRead, Input: in, Field: new(f), Reason: "primary-media-type"}
	}
	if values == nil || !values.Complete {
		return nil, &Error{Kind: ErrNotRead, Input: in, Reason: "incomplete-source-values", Cause: loadErr}
	}
	return finishInput(doc, cfg, in, values, loadErr)
}
func onlyProjection(err error) bool {
	if err == nil {
		return true
	}
	if _, ok := err.(*gomusicxml.ProjectionError); ok {
		return true
	}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range j.Unwrap() {
			if !onlyProjection(e) {
				return false
			}
		}
		return true
	}
	return false
}
func finishInput(doc gomusicxml.Document, cfg config, in *Input, values *gomusicxml.SourceValues, loadErr error) (*Result, error) {
	s := in.state
	defer func() { s.origins = nil; s.interpretations = nil; s.retention = nil }()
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
	catalogueOwners := make(map[any]map[string]int)
	for _, slot := range slots {
		if catalogueOwners[slot.owner] == nil {
			catalogueOwners[slot.owner] = map[string]int{}
		}
		catalogueOwners[slot.owner][slot.field]++
	}
	s.prepareOrigins(doc)
	// Binding is completed on original owners, before allocating the model clone.
	bound := make([]InputField, len(slots))
	seen := make(map[any]map[string]bool)
	if values != nil {
		for _, sv := range values.Values {
			f, _ := inputSourceField(sv)
			if sv.Owner == nil || sv.Model == gomusicxml.ModelValueUnlinked || catalogueOwners[sv.Owner][sv.Field] != 1 {
				return nil, &Error{Kind: ErrNotRead, Input: in, Field: new(f), Reason: "unlinked-source-value", Cause: loadErr}
			}
			if seen[sv.Owner] == nil {
				seen[sv.Owner] = map[string]bool{}
			}
			if seen[sv.Owner][sv.Field] {
				return nil, &Error{Kind: ErrNotRead, Input: in, Field: new(f), Reason: "unlinked-source-value", Cause: loadErr}
			}
			seen[sv.Owner][sv.Field] = true
		}
	}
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
		if values != nil {
			f.Origin = OriginUnknown
			if slot.numeric {
				sf := values.Lookup(slot.owner, slot.field)
				switch sf.Presence {
				case gomusicxml.SourcePresenceWritten, gomusicxml.SourcePresenceDTDDefault:
					if sf.Value == nil {
						return nil, &Error{Kind: ErrNotRead, Input: in, Field: new(f), Reason: "incomplete-source-values"}
					}
					source, _ := inputSourceField(*sf.Value)
					source.OwnerType = f.OwnerType
					source.Field = f.Field
					f = source
				case gomusicxml.SourcePresenceAbsent, gomusicxml.SourcePresenceSchemaDefault:
					f.Presence = PresenceAbsent
					f.Number = nil
					f.EffectiveNumber = nil
					f.Reason = "absent"
					if sf.Presence == gomusicxml.SourcePresenceSchemaDefault {
						f.Default = DefaultSchema
						f.EffectiveNumber, _ = inputAtomic(sf.Effective)
					}
				default:
					return nil, &Error{Kind: ErrNotRead, Input: in, Field: new(f), Reason: "incomplete-source-values", Cause: loadErr}
				}
			}
			if !slot.numeric && slot.value.Kind() != reflect.Pointer && !absent && v.IsZero() {
				f.Presence = PresenceUnknown
				f.Reason = "source-presence-unavailable"
			}
			s.sourceOrigin(&f)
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
	s.buildLinks(values)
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
			e.Cause = joinInputCauses(e.Cause, loadErr)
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
			f := InputField{Address: InputAddress{Entry: "META-INF/container.xml", Path: p}, OwnerType: "MXLRootFile", Field: name, Presence: PresencePresent, Origin: OriginUnknown, Default: def, Text: text, EffectiveText: cloneOptional(text), Reason: "source-origin-unavailable"}
			if text == nil {
				f.Presence = PresenceAbsent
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
			if p == "number" && (f.Number == nil || !f.Number.Exact.IsValid()) {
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
		if f.Model == gomusicxml.ModelValueRounded {
			s.assess(InputAssessment{Address: f.Address, Property: "model-projection", State: FidelityTransformed, Reason: "generated-model-rounded"})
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

func joinInputCauses(a, b error) error {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return errors.Join(a, b)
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
