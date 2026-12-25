package musicxml_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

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

type input19Reader struct {
	text    string
	failure error
	closed  bool
}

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
