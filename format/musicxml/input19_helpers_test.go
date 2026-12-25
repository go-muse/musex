package musicxml_test

import (
	"archive/zip"
	"bytes"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type input19Entry struct{ name, data string }

func input19Archive(t *testing.T, container string, entries ...input19Entry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	// MXL requires an optional mimetype file to be the first, stored entry
	// with no extra field. Its special placement does not reorder resources.
	ordered := make([]input19Entry, 0, len(entries)+1)
	for _, e := range entries {
		if e.name == "mimetype" {
			ordered = append(ordered, e)
		}
	}
	for _, e := range entries {
		if e.name != "mimetype" {
			ordered = append(ordered, e)
		}
	}
	ordered = append(ordered, input19Entry{"META-INF/container.xml", container})
	for _, e := range ordered {
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.name == "mimetype" {
			header.Method = zip.Store
		}
		w, err := z.CreateHeader(header)
		require.NoError(t, err)
		_, err = w.Write([]byte(e.data))
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	return b.Bytes()
}

func input19Container(roots string) string {
	return `<container version="1.0"><rootfiles>` + roots + `</rootfiles></container>`
}

func input19XML(t *testing.T, text string, opts ...musicxml.Option) *musicxml.Result {
	t.Helper()
	r, err := musicxml.ImportXML(strings.NewReader(text), opts...)
	require.NoError(t, err)
	require.NotNil(t, r)
	require.NotNil(t, r.Input)
	require.True(t, r.Input.IsSet())
	require.NotNil(t, r.Report)
	return r
}

func input19Forms(t *testing.T, text string, check func(*testing.T, *musicxml.Result, string)) {
	t.Helper()
	for _, mxl := range []bool{false, true} {
		t.Run(map[bool]string{false: "xml", true: "mxl"}[mxl], func(t *testing.T) {
			var r *musicxml.Result
			entry := ""
			if mxl {
				entry = "scores/main.musicxml"
				b := input19Archive(t, input19Container(`<rootfile full-path="scores/main.musicxml" media-type="application/vnd.recordare.musicxml+xml"/>`), input19Entry{entry, text})
				var err error
				r, err = musicxml.ImportMXL(bytes.NewReader(b))
				require.NoError(t, err)
				require.NotNil(t, r)
				require.NotNil(t, r.Input)
				assert.Equal(t, musicxml.InputMXL, r.Input.Kind())
			} else {
				r = input19XML(t, text)
				assert.Equal(t, musicxml.InputXML, r.Input.Kind())
			}
			assert.Equal(t, entry, r.Input.Entry())
			check(t, r, entry)
		})
	}
}

func input19Field(t *testing.T, in *musicxml.Input, entry, path string) musicxml.InputField {
	t.Helper()
	f, ok := in.Field(musicxml.InputAddress{Entry: entry, Path: path})
	require.True(t, ok, "missing field %s:%s", entry, path)
	assert.Equal(t, entry, f.Address.Entry)
	assert.Equal(t, path, f.Address.Path)
	return f
}

func input19Number(t *testing.T, f musicxml.InputField, lexical, rational string) {
	t.Helper()
	require.NotNil(t, f.Number, "%s", f.Address.Path)
	assert.Nil(t, f.Text)
	assert.Nil(t, f.Lexical, "36.20 retains model values, not XML spelling")
	assert.Equal(t, musicxml.OriginModel, f.Origin)
	r, ok := new(big.Rat).SetString(rational)
	require.True(t, ok)
	assert.Equal(t, r.Num().String(), f.Number.Numerator)
	assert.Equal(t, r.Denom().String(), f.Number.Denominator)
	want, err := fraction.FromBigRat(r)
	require.NoError(t, err)
	assert.True(t, f.Number.Exact.Equal(want), "want %s, got %s", rational, f.Number.Exact.String())
}

func input19Assessment(t *testing.T, in *musicxml.Input, entry, path, property string) []musicxml.InputAssessment {
	t.Helper()
	var found []musicxml.InputAssessment
	for _, a := range in.Fidelity() {
		if a.State != musicxml.FidelityPreserved {
			assert.NotEmpty(t, a.Reason, "%s %s", a.Address.Path, a.Property)
		}
		if a.Address.Entry == entry && a.Address.Path == path && string(a.Property) == property {
			found = append(found, a)
		}
	}
	require.NotEmpty(t, found, "missing assessment %s:%s %s", entry, path, property)
	return found
}

func input19FidelityState(t *testing.T, in *musicxml.Input, entry, path, property string, want musicxml.FidelityState) musicxml.InputAssessment {
	t.Helper()
	rows := input19Assessment(t, in, entry, path, property)
	for _, row := range rows {
		assert.Equal(t, want, row.State, "%s:%s %s", entry, path, property)
		assert.Empty(t, row.Limit, "this property is not a resource refusal")
	}
	return rows[0]
}

// Mutate every populated exported branch, including nested interface payloads,
// map values, locations, evidence causes, slices and byte storage. This never
// reaches private implementation fields or synthesizes missing evidence.
func input19Damage(v reflect.Value) int {
	if !v.IsValid() {
		return 0
	}
	if v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return 0
		}
		return input19Damage(v.Elem())
	}
	n := 0
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				n += input19Damage(v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			n += input19Damage(v.Index(i))
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			v.SetMapIndex(key, reflect.Zero(v.Type().Elem()))
			n++
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString("caller mutation")
			n++
		}
	case reflect.Bool:
		if v.CanSet() {
			v.SetBool(!v.Bool())
			n++
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.CanSet() {
			v.SetInt(37)
			n++
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.CanSet() {
			v.SetUint(37)
			n++
		}
	case reflect.Float32, reflect.Float64:
		if v.CanSet() {
			v.SetFloat(37)
			n++
		}
	}
	return n
}
