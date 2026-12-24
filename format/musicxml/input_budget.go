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
	if t.PkgPath() == "github.com/go-muse/musicxml/validation" && (strings.HasSuffix(t.Name(), "Observation") || strings.HasSuffix(t.Name(), "Summary") || t.Name() == "packageDiagnosticSummaryData") {
		return true
	}
	switch t.Name() {
	case "assessmentBundleData", "bundleResource", "bundleAdoption", "packageImageAdvice", "ProjectionError", "InputField", "InputLink", "InputAssessment", "InputNumber", "Report", "ContextResult", "Finding", "RuleDefinition", "SourceOriginContextResult", "SourceOriginStep":
		return true
	}
	return false
}
func (b *inputRetention) admit(v reflect.Value, fixed bool, a InputAddress) bool {
	records, bytes := b.records, b.bytes
	ok := b.walk(v, fixed, a, make(map[uintptr]bool), 0)
	if !ok {
		b.records, b.bytes = records, bytes
	}
	return ok
}
func (b *inputRetention) walk(v reflect.Value, fixed bool, a InputAddress, stack map[uintptr]bool, depth int) bool {
	if depth > 4096 {
		return b.unavailable(a)
	}
	if !v.IsValid() || b.failure != nil {
		return b.failure == nil
	}
	if fixed && !b.charge(0, int64(v.Type().Size()), a) {
		return false
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			if v.Kind() == reflect.Pointer {
				ptr := v.Pointer()
				if stack[ptr] {
					return b.unavailable(a)
				}
				stack[ptr] = true
				defer delete(stack, ptr)
			}
			return b.walk(v.Elem(), true, a, stack, depth+1)
		}
	case reflect.String:
		return b.charge(0, int64(v.Len()), a)
	case reflect.Struct:
		if inputRecord(v.Type()) && !b.charge(1, 0, a) {
			return false
		}
		for j := range v.NumField() {
			if !b.walk(v.Field(j), false, a, stack, depth+1) {
				return false
			}
		}
	case reflect.Slice:
		size := int64(v.Type().Elem().Size())
		if size > 0 && int64(v.Cap()) > (512<<20)/size {
			return b.charge(0, (512<<20)+1, a)
		}
		if !b.charge(0, int64(v.Cap())*size, a) {
			return false
		}
		if !inputHasReferents(v.Type().Elem()) {
			return true
		}
		v = v.Slice(0, v.Cap())
		for j := range v.Len() {
			if !b.walk(v.Index(j), false, a, stack, depth+1) {
				return false
			}
		}
	case reflect.Array:
		for j := range v.Len() {
			if !b.walk(v.Index(j), false, a, stack, depth+1) {
				return false
			}
		}
	case reflect.Map:
		// The pinned generated document and immutable bundle layouts contain
		// no maps. A future opaque map cannot be bounded from Len alone.
		return b.unavailable(a)
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64, reflect.Complex64, reflect.Complex128:
	default:
		return b.unavailable(a)
	}
	return true
}
func (b *inputRetention) unavailable(a InputAddress) bool {
	b.failure = &Error{Kind: ErrNotRead, Reason: "snapshot-accounting-unavailable", Field: &InputField{Address: a}}
	return false
}
func inputHasReferents(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.String, reflect.Struct, reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Array:
		return true
	}
	return false
}
func (s *inputState) retain(value any, a InputAddress) bool {
	if s.retention == nil {
		s.retention = &inputRetention{records: 4, bytes: 2048}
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
	if s.retain(a, a.Address) && inputGrow(s, &s.fidelity, a.Address) {
		s.fidelity = append(s.fidelity, a)
	}
}

// Ingress is staged locally. Only an atomically admitted unit becomes reachable
// from Input; a refused unit and every later unit remain outside the snapshot.
func (s *inputState) retainIngress(in *Input) error {
	pending := *s
	s.checks = InputChecks{Musex: CheckNotPerformed}
	s.roots, s.resources = nil, nil
	if !s.retain([]string{s.root, s.entry}, InputAddress{Entry: s.entry}) {
		return s.retentionError(in)
	}
	for _, pair := range []struct {
		src **validation.Report
		dst **validation.Report
	}{
		{&pending.checks.SourceXML, &s.checks.SourceXML}, {&pending.checks.LoadingXML, &s.checks.LoadingXML}, {&pending.checks.ModelXML, &s.checks.ModelXML},
	} {
		if *pair.src == nil {
			continue
		}
		if !s.retain(*pair.src, InputAddress{Entry: s.entry}) {
			return s.retentionError(in)
		}
		*pair.dst = *pair.src
	}
	for _, pair := range []struct {
		src **validation.AssessmentBundle
		dst **validation.AssessmentBundle
	}{
		{&pending.checks.SourceMXL, &s.checks.SourceMXL}, {&pending.checks.LoadingMXL, &s.checks.LoadingMXL}, {&pending.checks.ModelMXL, &s.checks.ModelMXL},
	} {
		if *pair.src == nil {
			continue
		}
		if !s.retain(*pair.src, InputAddress{Entry: s.entry}) {
			return s.retentionError(in)
		}
		*pair.dst = *pair.src
	}
	if !s.retain(pending.checks.Conversion, InputAddress{Entry: s.entry}) || !s.retain(pending.checks.Projection, InputAddress{Entry: s.entry}) {
		return s.retentionError(in)
	}
	s.checks.Conversion, s.checks.Projection = pending.checks.Conversion, pending.checks.Projection
	for _, root := range pending.roots {
		if !s.retain(root, InputAddress{Entry: "META-INF/container.xml"}) || !inputGrow(s, &s.roots, InputAddress{Entry: "META-INF/container.xml"}) {
			return s.retentionError(in)
		}
		s.roots = append(s.roots, root)
	}
	for _, resource := range pending.resources {
		a := InputAddress{Entry: resource.Path}
		if !s.retain(resource, a) || !inputGrow(s, &s.resources, a) {
			return s.retentionError(in)
		}
		s.resources = append(s.resources, resource)
	}
	return nil
}

// Reserve the entire new backing array before allocation. Already charged
// per-record storage and abandoned arrays make this deliberately conservative.
func inputGrow[T any](s *inputState, dst *[]T, a InputAddress) bool {
	if len(*dst) < cap(*dst) {
		return true
	}
	capacity := max(4, 2*cap(*dst))
	size := int64(reflect.TypeFor[T]().Size())
	if size > 0 && int64(capacity) > (512<<20)/size {
		return s.retention.charge(0, (512<<20)+1, a)
	}
	if !s.retention.charge(0, int64(capacity)*size, a) {
		return false
	}
	next := make([]T, len(*dst), capacity)
	copy(next, *dst)
	*dst = next
	return true
}
