// This disposable feasibility helper uses only the pinned public upstream API.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"

	x "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
)

func main() {
	for _, arg := range os.Args[1:] {
		n, err := strconv.Atoi(arg)
		if err != nil {
			panic(err)
		}
		input := `<opus version="4.0" xmlns:xlink="http://www.w3.org/1999/xlink">` + strings.Repeat(`<score xlink:href="score.xml"/>`, n) + `</opus>`
		opts := x.SourceOptions{
			Profile: x.ProfileSourceSemantics,
			Context: validation.ContextFamilySourceOrigins,
			Dictionaries: &x.DictionaryOptions{
				Source: x.BundledDictionarySource(),
				Selections: []validation.DictionarySelection{
					{Manifest: validation.DictionaryManifestSMuFL14Canonical, Relations: []validation.DictionaryRelation{validation.DictionaryRelationCanonicalName}},
					{Manifest: validation.DictionaryManifestIPARepresentation2015Unicode13, Relations: []validation.DictionaryRelation{validation.DictionaryRelationIPARepresentation}},
				},
			},
		}
		r, err := x.InspectXML(context.Background(), strings.NewReader(input), opts)
		var resource *validation.ResourceError
		_ = errors.As(err, &resource)
		fmt.Printf("n=%d bytes=%d inspect.error=%v resource=%+v requested=%t syntax=%s conformance=%s complete=%t inputComplete=%t origins=%d counts=%+v truncated=%t terminal=%+v\n", n, len(input), err, resource, r.Requested, r.Syntax, r.Conformance, r.AssessmentComplete, r.InputComplete, len(r.Context), r.Counts, r.DiagnosticsTruncated, r.Terminal)
		loaded, loadErr := x.DecodeAssessed(context.Background(), strings.NewReader(input), x.DecodeAssessmentOptions{SourceValues: true, Lenient: true})
		var loadResource *validation.ResourceError
		_ = errors.As(loadErr, &loadResource)
		fmt.Printf("n=%d loader.error=%v resource=%+v document=%t accepted=%t source=[requested:%t complete:%t satisfied:%t] model=[requested:%t complete:%t satisfied:%t] conversion=%s sourceValues=%t\n", n, loadErr, loadResource, loaded.Document != nil, loaded.Accepted, loaded.SourceLine.Requested, loaded.SourceLine.AssessmentComplete, loaded.SourceLine.Satisfied(), loaded.ModelLine.Requested, loaded.ModelLine.AssessmentComplete, loaded.ModelLine.Satisfied(), loaded.Conversion.State, loaded.SourceValues != nil && loaded.SourceValues.Complete)
		if resource != nil && loadErr == nil {
			// Every exported retained struct is charged as a record. Fixed
			// layouts are deliberately counted at both parent and child level;
			// all backing capacities and string bytes are counted as well.
			var total storage
			for _, payload := range []any{r, loaded.SourceLine, loaded.ModelLine, loaded.Conversion, loaded.Document, loaded.SourceValues} {
				s := retained(reflect.ValueOf(payload))
				fmt.Printf("payload=%T records=%d bytes=%d\n", payload, s.records, s.bytes)
				total.records += s.records
				total.bytes += s.bytes
			}
			// All seven OpusScore scalar slots and title/version. Textual
			// fields receive eight properties (more than applicable: no number
			// or source-check properties). All ten are reserved for each
			// element/link/document scope.
			fields, elements, links := int64(7*n+2), int64(n+1), int64(n)
			assessments := 8*fields + 10*(elements+links+1)
			// 512 bytes per generated public DTO plus 512 per ordered-index
			// record conservatively exceeds its declared fixed layout and
			// short strings/paths; dynamic provenance is counted separately.
			reserveRecords := fields + elements + links + assessments
			reserveBytes := reserveRecords*512 + (fields+elements+links)*512
			// Only present scalar slots have origin evidence. Charge whole
			// ContextResult records for every attribute origin, including
			// xmlns (which does not even become an InputField). Also reserve
			// a second independent Location per such field.
			var origins storage
			var attributeOrigins int
			for _, c := range r.Context {
				if c.SourceOrigin != nil && c.SourceOrigin.Attribute != nil {
					attributeOrigins++
					s := retained(reflect.ValueOf(c))
					origins.records += s.records + 2
					origins.bytes += s.bytes + 512
				}
			}
			total.records += reserveRecords + origins.records
			total.bytes += reserveBytes + origins.bytes
			fmt.Printf("field.evidence attribute.origins=%d records=%d bytes=%d\n", attributeOrigins, origins.records, origins.bytes)
			fmt.Printf("admission conservative.records=%d cap=1000000 conservative.bytes=%d cap=536870912 fields=%d elements=%d links=%d assessments=%d\n", total.records, total.bytes, fields, elements, links, assessments)
		}
	}
}

type storage struct{ records, bytes int64 }

func retained(v reflect.Value) storage {
	if !v.IsValid() {
		return storage{}
	}
	s := storage{bytes: int64(v.Type().Size())}
	add := func(c storage) { s.records += c.records; s.bytes += c.bytes }
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			add(retained(v.Elem()))
		}
	case reflect.Struct:
		s.records++
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				add(retained(v.Field(i)))
			}
		}
	case reflect.Slice:
		// In addition to traversing elements, charge the full backing store.
		s.bytes += int64(v.Cap()) * int64(v.Type().Elem().Size())
		for i := 0; i < v.Len(); i++ {
			add(retained(v.Index(i)))
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			add(retained(v.Index(i)))
		}
	case reflect.Map:
		s.bytes += int64(v.Len()) * (128 + int64(v.Type().Key().Size()) + int64(v.Type().Elem().Size()))
		iter := v.MapRange()
		for iter.Next() {
			add(retained(iter.Key()))
			add(retained(iter.Value()))
		}
	case reflect.String:
		s.bytes += int64(v.Len())
	}
	return s
}
