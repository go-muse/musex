package musicxml

import (
	"reflect"
	"strings"

	"github.com/go-muse/musicxml/validation"
)

// Snapshot admission counts logical retained storage rather than GC heap size.
// Inline scalar storage is included in its enclosing record; pointer targets,
// backing arrays, map overhead, strings, and independently owned copies are extra.
type inputRetention struct {
	records, bytes int64
	failure        *Error
}

func (b *inputRetention) charge(records, bytes int64, a InputAddress) bool {
	if b.failure != nil {
		return false
	}
	limit := ""
	if records < 0 || records > 1000000-b.records {
		limit = "snapshot-records=1000000"
	}
	if bytes < 0 || bytes > (512<<20)-b.bytes {
		limit = "snapshot-bytes=536870912"
	}
	if limit != "" {
		b.failure = &Error{Kind: ErrNotRead, Reason: "snapshot-resource-limit", Limit: limit, Field: &InputField{Address: a}}
		return false
	}
	b.records += records
	b.bytes += bytes
	return true
}
func inputRecord(t reflect.Type) bool {
	if t.PkgPath() == "github.com/go-muse/musicxml" {
		return !strings.HasSuffix(t.Name(), "Content")
	}
	switch t.Name() {
	case "InputField", "InputLink", "InputAssessment", "InputNumber", "Report", "ContextResult", "Finding", "RuleDefinition", "SourceOriginContextResult", "SourceOriginStep":
		return true
	}
	return false
}
func (b *inputRetention) admit(v reflect.Value, fixed bool, a InputAddress) bool {
	if !v.IsValid() || b.failure != nil {
		return b.failure == nil
	}
	if fixed && !b.charge(0, int64(v.Type().Size()), a) {
		return false
	}
	if v.CanInterface() {
		switch x := v.Interface().(type) {
		case validation.Integer:
			if n := x.Value(); n != nil {
				return b.charge(0, int64((n.BitLen()+7)/8), a)
			}
			return true
		case validation.Decimal:
			if r := x.Value(); r != nil {
				return b.charge(0, int64((r.Num().BitLen()+r.Denom().BitLen()+14)/8), a)
			}
			return true
		}
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			return b.admit(v.Elem(), true, a)
		}
	case reflect.String:
		return b.charge(0, int64(v.Len()), a)
	case reflect.Struct:
		if inputRecord(v.Type()) && !b.charge(1, 0, a) {
			return false
		}
		for j := range v.NumField() {
			if v.Type().Field(j).IsExported() && !b.admit(v.Field(j), false, a) {
				return false
			}
		}
	case reflect.Slice:
		size := int64(v.Type().Elem().Size())
		if size > 0 && int64(v.Len()) > (512<<20)/size {
			return b.charge(0, (512<<20)+1, a)
		}
		if !b.charge(0, int64(v.Len())*size, a) {
			return false
		}
		for j := range v.Len() {
			if !b.admit(v.Index(j), false, a) {
				return false
			}
		}
	case reflect.Array:
		for j := range v.Len() {
			if !b.admit(v.Index(j), false, a) {
				return false
			}
		}
	case reflect.Map:
		size := 64 + int64(v.Type().Key().Size()+v.Type().Elem().Size())
		if size <= 0 || int64(v.Len()) > (512<<20)/size {
			return b.charge(0, (512<<20)+1, a)
		}
		if !b.charge(int64(v.Len()), int64(v.Len())*size, a) {
			return false
		}
		it := v.MapRange()
		for it.Next() {
			if !b.admit(it.Key(), false, a) || !b.admit(it.Value(), false, a) {
				return false
			}
		}
	}
	return true
}
func (s *inputState) retain(value any, a InputAddress) bool {
	if s.retention == nil {
		s.retention = &inputRetention{}
	}
	return s.retention.admit(reflect.ValueOf(value), true, a)
}
func (s *inputState) retentionError(in *Input) error {
	if s.retention != nil && s.retention.failure != nil {
		s.checks.Musex = CheckIncomplete
		e := s.retention.failure
		e.Input = in
		return e
	}
	return nil
}
func (s *inputState) assess(a InputAssessment) {
	if s.retain(a, a.Address) {
		s.fidelity = append(s.fidelity, a)
	}
}
func (s *inputState) retainIngress(in *Input) error {
	// Bundles have immutable opaque storage and owned public projections. Account
	// their complete public payload, including adoptions and package diagnostics.
	for _, r := range s.inputReports() {
		if !s.retain(r, InputAddress{Entry: s.entry}) {
			return s.retentionError(in)
		}
	}
	for _, b := range []*validation.AssessmentBundle{s.checks.SourceMXL, s.checks.LoadingMXL, s.checks.ModelMXL} {
		if b == nil {
			continue
		}
		for a := range b.AdoptionContexts() {
			if !s.retain(a, InputAddress{Entry: s.entry}) {
				return s.retentionError(in)
			}
		}
		if f, ok := b.Failure(); ok {
			if !s.retain(f, InputAddress{Entry: s.entry}) {
				return s.retentionError(in)
			}
		}
		if r, ok := b.FailureReport(); ok {
			if !s.retain(r, InputAddress{Entry: s.entry}) {
				return s.retentionError(in)
			}
		}
		if d, ok := b.OmittedPackageDiagnostics(); ok {
			if !s.retain(d, InputAddress{Entry: s.entry}) {
				return s.retentionError(in)
			}
		}
		for j := range b.FileMetadataCount() {
			v, _ := b.FileMetadataAt(j)
			if !s.retain(v, InputAddress{Entry: s.entry}) {
				return s.retentionError(in)
			}
		}
		for j := range b.MimetypeCount() {
			v, _ := b.MimetypeAt(j)
			if !s.retain(v, InputAddress{Entry: s.entry}) {
				return s.retentionError(in)
			}
		}
		for j := range b.ImageAdviceCount() {
			v, _ := b.ImageAdviceAt(j)
			if !s.retain(v, InputAddress{Entry: s.entry}) {
				return s.retentionError(in)
			}
		}
	}
	for _, r := range s.resources {
		if !s.retain(r, InputAddress{Entry: r.Path}) {
			return s.retentionError(in)
		}
	}
	if !s.retain(s.roots, InputAddress{Entry: "META-INF/container.xml"}) || !s.retain(s.checks.Conversion, InputAddress{Entry: s.entry}) {
		return s.retentionError(in)
	}
	return nil
}
