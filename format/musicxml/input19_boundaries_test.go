package musicxml_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func input19Width(value string) string {
	return strings.Replace(onePart(materialBar(c4("4", "quarter"))).partwise(), `<measure number="1"`, `<measure width="`+value+`" number="1"`, 1)
}

func input19Failure(t *testing.T, text string, kind error, reason, path string) *musicxml.Error {
	t.Helper()
	r, err := musicxml.ImportXML(strings.NewReader(text))
	require.ErrorIs(t, err, kind)
	assert.Nil(t, r)
	var failure *musicxml.Error
	require.ErrorAs(t, err, &failure)
	require.NotNil(t, failure)
	assert.Equal(t, reason, failure.Reason)
	require.NotNil(t, failure.Input)
	if path != "" {
		require.NotNil(t, failure.Field)
		assert.Equal(t, path, failure.Field.Address.Path)
	}
	return failure
}

func TestInput19ReducedDecimalBoundaries(t *testing.T) {
	t.Parallel()
	max := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(1))
	for _, tc := range []struct {
		name, lexical, rational string
		accepted                bool
	}{
		{"max numerator", max.String(), max.String(), true},
		{"max plus one", new(big.Int).Add(new(big.Int).Set(max), big.NewInt(1)).String(), new(big.Int).Add(new(big.Int).Set(max), big.NewInt(1)).String(), false},
		{"large reducible intermediate", max.String() + ".0000000000000000000000000000000000000000", max.String(), true},
		{"denominator 2^254", new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Lsh(big.NewInt(1), 254)).FloatString(254), "1/" + new(big.Int).Lsh(big.NewInt(1), 254).String(), true},
		{"denominator 2^255", new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Lsh(big.NewInt(1), 255)).FloatString(255), "1/" + new(big.Int).Lsh(big.NewInt(1), 255).String(), false},
		{"long leading zeros", strings.Repeat("0", 4096) + "2.000", "2", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			const path = "/score-partwise/part/measure/@width"
			if tc.accepted {
				r := input19XML(t, input19Width(tc.lexical))
				input19Number(t, input19Field(t, r.Input, "", path), tc.lexical, tc.rational)
			} else {
				e := input19Failure(t, input19Width(tc.lexical), musicxml.ErrOutOfRange, "fraction-range", path)
				require.NotNil(t, e.Field.Lexical)
				assert.Equal(t, tc.lexical, *e.Field.Lexical)
				require.NotNil(t, e.Field.Number)
				r := input19Rat(t, tc.rational)
				assert.Equal(t, r.Num().String(), e.Field.Number.Numerator)
				assert.Equal(t, r.Denom().String(), e.Field.Number.Denominator)
				assert.False(t, e.Field.Number.Exact.IsValid())
				assert.Contains(t, e.Limit, "fraction-component")
				assert.True(t, strings.Contains(e.Limit, max.String()) || strings.Contains(e.Limit, "2^255-1"), "fraction component bound must be stated: %s", e.Limit)
			}
		})
	}
}

func TestInput19SignedUnsignedEndpoints(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, value      string
		signed, accepted bool
	}{
		{"signed min", "-9223372036854775808", true, true},
		{"signed max", "9223372036854775807", true, true},
		{"signed below", "-9223372036854775809", true, false},
		{"signed above", "9223372036854775808", true, false},
		{"unsigned zero", "0", false, true},
		{"unsigned max", "18446744073709551615", false, true},
		{"unsigned below", "-1", false, false},
		{"unsigned above", "18446744073709551616", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := "/score-partwise/part/measure/note/notations/technical/string"
			f := onePart(materialBar(c4("4", "quarter").withNotations(`<technical><string>` + tc.value + `</string></technical>`)))
			reason, limit := "unsigned-integer-range", "18446744073709551615"
			if tc.signed {
				f = onePart(materialBar(`<attributes><key><fifths>`+tc.value+`</fifths></key></attributes>`, c4("4", "quarter")))
				path = "/score-partwise/part/measure/attributes[2]/key/fifths"
				reason, limit = "signed-integer-range", "9223372036854775807"
			}
			if tc.accepted {
				r := input19XML(t, f.partwise())
				input19Number(t, input19Field(t, r.Input, "", path), tc.value, tc.value)
				if tc.value == "0" {
					assert.False(t, r.Input.Checks().SourceXML.Satisfied(), "XSD positive-integer facet is distinct from adapter uint overflow")
				}
			} else {
				e := input19Failure(t, f.partwise(), musicxml.ErrOutOfRange, reason, path)
				assert.Contains(t, e.Limit, limit)
				require.NotNil(t, e.Field.Lexical)
				assert.Equal(t, tc.value, *e.Field.Lexical)
				require.NotNil(t, e.Field.Number)
				assert.Equal(t, tc.value, e.Field.Number.Numerator)
				assert.Equal(t, "1", e.Field.Number.Denominator)
				var conversion *mx.ConversionError
				assert.ErrorAs(t, e, &conversion)
			}
		})
	}
}

func TestInput19NumericLexicalAndSourceOrder(t *testing.T) {
	t.Parallel()
	for _, token := range []string{"", "1e0", "NaN", "INF", "+INF", "1 0", "1\u00a0", "1\u2003", "--1", "1/2"} {
		t.Run("token="+token, func(t *testing.T) {
			t.Parallel()
			e := input19Failure(t, input19Width(token), musicxml.ErrNotRead, "numeric-lexical", "/score-partwise/part/measure/@width")
			require.NotNil(t, e.Field.Lexical)
			assert.Equal(t, token, *e.Field.Lexical)
			assert.Nil(t, e.Field.Number)
		})
	}
	// Attribute declaration order differs from generated field order. The first
	// blocking SourceValue must win, even when conversion never returns a model.
	text := onePart(materialBar(c4("4", "quarter").withAttrs(` release="bad-release" attack="bad-attack"`))).partwise()
	e := input19Failure(t, text, musicxml.ErrNotRead, "numeric-lexical", "/score-partwise/part/measure/note/@release")
	require.NotNil(t, e.Field.Lexical)
	assert.Equal(t, "bad-release", *e.Field.Lexical)
	assert.Nil(t, e.Input.Document())
	for _, token := range []string{" \t\r\n+0002.00\n", ".5", "2."} {
		r := input19XML(t, input19Width(token))
		f := input19Field(t, r.Input, "", "/score-partwise/part/measure/@width")
		require.NotNil(t, f.Lexical)
		assert.Equal(t, strings.Trim(token, " \t\r\n"), *f.Lexical)
	}
}

type input19Reader struct {
	text    string
	failure error
	closed  bool
}

func (r *input19Reader) Read(p []byte) (int, error) {
	if r.text == "" {
		return 0, r.failure
	}
	n := copy(p, r.text)
	r.text = r.text[n:]
	if r.text == "" {
		return n, r.failure
	}
	return n, nil
}
func (r *input19Reader) Close() error { r.closed = true; return nil }

func TestInput19ReaderPriorityOwnershipAndWrappers(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("original reader failed")
	text := input19Width("NaN")
	reader := &input19Reader{text: text, failure: sentinel}
	r, err := musicxml.ImportXML(reader)
	require.ErrorIs(t, err, sentinel)
	assert.Nil(t, r)
	assert.False(t, reader.closed)
	for _, suffix := range []string{"<", "<second/>", " garbage"} {
		r, err = musicxml.ImportXML(strings.NewReader(`<opus/>` + suffix))
		assert.ErrorIs(t, err, musicxml.ErrNotRead)
		assert.Nil(t, r)
	}
	r, err = musicxml.ImportMXL(strings.NewReader("not a ZIP"))
	assert.ErrorIs(t, err, musicxml.ErrNotRead)
	assert.Nil(t, r)
	for _, name := range []string{"score.musicxml", "score.xml", "score.mxl"} {
		path := filepath.Join(t.TempDir(), name)
		b := []byte(`<opus/>`)
		if strings.HasSuffix(name, "mxl") {
			b = input19Archive(t, input19Container(`<rootfile full-path="main.xml"/>`), input19Entry{"main.xml", `<opus/>`})
		}
		require.NoError(t, os.WriteFile(path, b, 0o600))
		r, err = musicxml.ImportFile(path)
		require.NoError(t, err)
		require.NotNil(t, r.Input)
		// The wrapper has finished using its file when it returns.
		require.NoError(t, os.Remove(path))
	}
	reader = &input19Reader{text: `<opus/>`, failure: io.EOF}
	_, err = musicxml.ImportXML(reader)
	require.NoError(t, err)
	assert.False(t, reader.closed)
	archive := input19Archive(t, input19Container(`<rootfile full-path="main.xml"/>`), input19Entry{"main.xml", `<opus/>`})
	mxlReader := &input19Reader{text: string(archive), failure: io.EOF}
	_, err = musicxml.ImportMXL(mxlReader)
	require.NoError(t, err)
	assert.False(t, mxlReader.closed)
	mxlReader = &input19Reader{text: "not ZIP", failure: sentinel}
	_, err = musicxml.ImportMXL(mxlReader)
	require.ErrorIs(t, err, sentinel)
	assert.False(t, mxlReader.closed)
	var panicked error
	func() {
		defer func() {
			value := recover()
			if value != nil {
				var ok bool
				panicked, ok = value.(error)
				require.True(t, ok)
			}
		}()
		musicxml.MustImportXML(&input19Reader{failure: sentinel})
	}()
	require.ErrorIs(t, panicked, sentinel)
	assert.ErrorIs(t, panicked, musicxml.ErrNotRead)
}

func TestInput19MandatoryResourceFailures(t *testing.T) {
	// These are acceptance cases in short mode too; no timing or memory search.
	for _, tc := range []struct {
		name, text, limit string
		mxl               bool
	}{
		{"source digits", input19Width(strings.Repeat("0", 65536) + "1"), "source-digits", false},
		{"scalar bytes", input19Width(strings.Repeat("x", (1<<20)+1)), "1048576", false},
		{"XML depth", strings.Repeat("<opus>", 257) + strings.Repeat("</opus>", 257), "depth", false},
		{"input bytes", `<opus/>` + strings.Repeat(" ", 64<<20), "67108864", false},
		{"archive bytes", strings.Repeat("x", (64<<20)+1), "67108864", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := musicxml.ImportXML
			if tc.mxl {
				read = musicxml.ImportMXL
			}
			r, err := read(strings.NewReader(tc.text))
			require.ErrorIs(t, err, musicxml.ErrNotRead)
			assert.Nil(t, r)
			var e *musicxml.Error
			require.ErrorAs(t, err, &e)
			assert.NotEmpty(t, e.Reason)
			assert.Contains(t, e.Limit, tc.limit)
		})
	}
}

func TestInput19BoundedIngressSnapshotDoesNotRetainRejectedResources(t *testing.T) {
	// This fixed witness intentionally runs sequentially. The compressed input
	// is small; generating it never allocates either full-size binary body.
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	for _, entry := range []input19Entry{
		{"META-INF/container.xml", input19Container(`<rootfile full-path="scores/main.xml"/>`)},
		{"scores/main.xml", `<opus version="4.0"/>`},
	} {
		w, err := z.Create(entry.name)
		require.NoError(t, err)
		_, err = io.WriteString(w, entry.data)
		require.NoError(t, err)
	}
	const resourceBytes = 256 << 20
	var zero [64 << 10]byte
	for _, path := range []string{"one.bin", "two.bin"} {
		w, err := z.Create(path)
		require.NoError(t, err)
		for range resourceBytes / len(zero) {
			_, err = w.Write(zero[:])
			require.NoError(t, err)
		}
	}
	require.NoError(t, z.Close())
	r, err := musicxml.ImportMXL(bytes.NewReader(archive.Bytes()))
	require.ErrorIs(t, err, musicxml.ErrNotRead)
	assert.Nil(t, r)
	var e *musicxml.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "snapshot-resource-limit", e.Reason, "mandatory upstream loading must have reached snapshot admission")
	assert.Contains(t, e.Limit, "snapshot-bytes")
	assert.Contains(t, e.Limit, "536870912")
	require.NotNil(t, e.Input)
	// One getter is necessary to observe the retained public payload. Do not
	// clone its bytes again or prescribe how the private ledger batches work.
	resources := e.Input.Resources()
	var total uint64
	for _, resource := range resources {
		assert.Contains(t, []string{"one.bin", "two.bin"}, resource.Path)
		assert.Len(t, resource.Data, resourceBytes, "an unadmitted resource must not be represented by fabricated empty bytes")
		total += uint64(len(resource.Data))
	}
	// Both complete bodies alone exhaust the cap. Their nonempty paths and
	// other retained records make retaining both strictly exceed admission.
	assert.Less(t, total, uint64(512<<20), "partial error Input must not retain the entire rejected resource tail")
}
