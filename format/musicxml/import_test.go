package musicxml_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubCase is one input of an import operation. run builds the input, calls
// the operation with the settings, checks the refusal and checks that the
// input was not used.
type stubCase struct {
	name string
	run  func(t *testing.T, opts []musicxml.Option)
}

// documentCases are the inputs of Import (О-1): КП-1, КП-4, КП-5 and further
// documents that the target import would refuse differently.
func documentCases() []stubCase {
	return []stubCase{
		{"КП-1 partwise document with one part and one note", func(t *testing.T, opts []musicxml.Option) {
			doc := newPartwise()
			before := encode(t, doc)

			res, err := musicxml.Import(doc, opts...)

			assertNotImplemented(t, res, err)
			assert.Equal(t, before, encode(t, doc), "the document must not change")
			assert.True(t, gomusicxml.Equal(newPartwise(), doc), "the document must equal an independent copy")
		}},
		{"КП-4 timewise document with one part and one measure", func(t *testing.T, opts []musicxml.Option) {
			doc := newTimewise()
			before := encode(t, doc)

			res, err := musicxml.Import(doc, opts...)

			assertNotImplemented(t, res, err)
			assert.Equal(t, before, encode(t, doc), "the document must not change")
			assert.True(t, gomusicxml.Equal(newTimewise(), doc), "the document must equal an independent copy")
		}},
		{"КП-5 nil document, Е-1 rather than Е-2", func(t *testing.T, opts []musicxml.Option) {
			res, err := musicxml.Import(nil, opts...)
			assertNotImplemented(t, res, err)
		}},
		{"typed nil partwise document", func(t *testing.T, opts []musicxml.Option) {
			var doc *gomusicxml.ScorePartwise
			res, err := musicxml.Import(doc, opts...)
			assertNotImplemented(t, res, err)
		}},
		{"opus document, Е-1 rather than Е-4", func(t *testing.T, opts []musicxml.Option) {
			doc := gomusicxml.NewOpusDocument()
			before := encode(t, doc)

			res, err := musicxml.Import(doc, opts...)

			assertNotImplemented(t, res, err)
			assert.Equal(t, before, encode(t, doc), "the document must not change")
		}},
		{"empty partwise document", func(t *testing.T, opts []musicxml.Option) {
			doc := gomusicxml.NewScorePartwise()
			before := encode(t, doc)

			res, err := musicxml.Import(doc, opts...)

			assertNotImplemented(t, res, err)
			assert.Equal(t, before, encode(t, doc), "the document must not change")
		}},
	}
}

// streamInput is a stream of КП-6…КП-9 shared by ImportXML and ImportMXL.
type streamInput struct {
	name string
	// data is the content of the stream; ignored when isNil.
	data  string
	isNil bool
}

func streamInputs() []streamInput {
	return []streamInput{
		{name: "КП-6 10 bytes that are not XML, Е-1 rather than Е-3", data: notXML},
		{name: "КП-7 opus document, Е-1 rather than Е-4", data: opusXML},
		{name: "КП-8 empty stream, Е-1 rather than Е-3", data: ""},
		{name: "КП-9 nil stream, Е-1 rather than Е-2", isNil: true},
		{name: "valid partwise document", data: partwiseXML()},
	}
}

func partwiseXML() string {
	var out bytes.Buffer
	if err := gomusicxml.Encode(&out, newPartwise()); err != nil {
		panic(err)
	}
	return out.String()
}

// streamCases are the inputs of ImportXML (О-2) and ImportMXL (О-3).
func streamCases(
	op string,
	call func(r io.Reader, opts ...musicxml.Option) (*musicxml.Result, error),
) []stubCase {
	inputs := streamInputs()
	cases := make([]stubCase, 0, len(inputs)+1)
	for _, in := range inputs {
		cases = append(cases, stubCase{op + " " + in.name, func(t *testing.T, opts []musicxml.Option) {
			if in.isNil {
				res, err := call(nil, opts...)
				assertNotImplemented(t, res, err)
				return
			}
			stream := newProbeReader(in.data)

			res, err := call(stream, opts...)

			assertNotImplemented(t, res, err)
			stream.assertUntouched(t)
		}})
	}
	cases = append(cases, stubCase{op + " typed nil stream", func(t *testing.T, opts []musicxml.Option) {
		var stream *probeReader
		res, err := call(stream, opts...)
		assertNotImplemented(t, res, err)
	}})
	return cases
}

// fileCases are the inputs of ImportFile (О-4): КП-10 and further paths.
func fileCases() []stubCase {
	missing := func(name string) stubCase {
		return stubCase{"КП-10 missing file " + name + ", Е-1 rather than Е-3", func(t *testing.T, opts []musicxml.Option) {
			path := filepath.Join(t.TempDir(), name)

			res, err := musicxml.ImportFile(path, opts...)

			assertNotImplemented(t, res, err)
			_, statErr := os.Stat(path)
			assert.ErrorIs(t, statErr, os.ErrNotExist, "the import must not create the file")
		}}
	}
	return []stubCase{
		missing("missing.musicxml"),
		missing("missing.mxl"),
		missing("missing.MXL"),
		missing("missing"),
		{"КП-10 empty path, Е-1 rather than Е-2", func(t *testing.T, opts []musicxml.Option) {
			res, err := musicxml.ImportFile("", opts...)
			assertNotImplemented(t, res, err)
		}},
		{"existing file with a valid document", func(t *testing.T, opts []musicxml.Option) {
			path := filepath.Join(t.TempDir(), "score.musicxml")
			content := partwiseXML()
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

			res, err := musicxml.ImportFile(path, opts...)

			assertNotImplemented(t, res, err)
			got, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, content, string(got), "the file must not change")
		}},
		{"existing file with 10 bytes that are not XML", func(t *testing.T, opts []musicxml.Option) {
			path := filepath.Join(t.TempDir(), "broken.mxl")
			require.NoError(t, os.WriteFile(path, []byte(notXML), 0o600))

			res, err := musicxml.ImportFile(path, opts...)

			assertNotImplemented(t, res, err)
		}},
	}
}

func allStubCases() []stubCase {
	var cases []stubCase
	cases = append(cases, documentCases()...)
	cases = append(cases, streamCases("ImportXML", musicxml.ImportXML)...)
	cases = append(cases, streamCases("ImportMXL", musicxml.ImportMXL)...)
	cases = append(cases, fileCases()...)
	return cases
}

// TestImportStubs checks that every import operation with every input of
// КП-1…КП-10 and every set of settings returns only Е-1 and does not use
// its input (ТР-1, ТР-2, ТР-3, ТР-4, П-6).
func TestImportStubs(t *testing.T) {
	t.Parallel()

	for _, tc := range allStubCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, set := range optionSets() {
				t.Run(set.name, func(t *testing.T) {
					t.Parallel()
					rule := newCountingRule()

					tc.run(t, set.build(rule.rule()))

					assert.Zero(t, rule.calls.Load(), "the instrument rule must not be called")
				})
			}
		})
	}
}

// TestImportInputPreconditions checks that the inputs of КП-6…КП-8 are what
// the examples say, by the library itself, so that Е-1 there indeed stands
// for Е-3 and Е-4.
func TestImportInputPreconditions(t *testing.T) {
	t.Parallel()

	t.Run("КП-6 stream has 10 bytes and is not XML", func(t *testing.T) {
		t.Parallel()
		assert.Len(t, notXML, 10)
		_, err := gomusicxml.Decode(bytes.NewReader([]byte(notXML)))
		assert.Error(t, err)
	})
	t.Run("КП-7 stream is an opus", func(t *testing.T) {
		t.Parallel()
		doc, err := gomusicxml.Decode(bytes.NewReader([]byte(opusXML)))
		require.NoError(t, err)
		_, ok := gomusicxml.AsOpusDocument(doc)
		assert.True(t, ok)
	})
	t.Run("КП-8 empty stream is not MXL", func(t *testing.T) {
		t.Parallel()
		_, err := gomusicxml.DecodeMXL(bytes.NewReader(nil))
		assert.Error(t, err)
	})
	t.Run("valid partwise stream is a partwise document", func(t *testing.T) {
		t.Parallel()
		doc, err := gomusicxml.Decode(bytes.NewReader([]byte(partwiseXML())))
		require.NoError(t, err)
		_, ok := gomusicxml.AsScorePartwise(doc)
		assert.True(t, ok)
	})
}

// TestImportNewRefusalPerCall checks that every call returns its own
// *Error, so changing one refusal does not affect another (КР-MX-12).
func TestImportNewRefusalPerCall(t *testing.T) {
	t.Parallel()

	calls := []struct {
		name string
		call func() (*musicxml.Result, error)
	}{
		{"Import", func() (*musicxml.Result, error) { return musicxml.Import(newPartwise()) }},
		{"ImportXML", func() (*musicxml.Result, error) { return musicxml.ImportXML(newProbeReader(notXML)) }},
		{"ImportMXL", func() (*musicxml.Result, error) { return musicxml.ImportMXL(newProbeReader("")) }},
		{"ImportFile", func() (*musicxml.Result, error) { return musicxml.ImportFile("") }},
	}

	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res1, err1 := tc.call()
			first := requireNotImplemented(t, res1, err1)
			res2, err2 := tc.call()
			second := requireNotImplemented(t, res2, err2)

			assert.NotSame(t, first, second, "each call must return a new *Error")

			first.Kind = musicxml.ErrNoDocument
			first.Setting = musicxml.SettingPitchMode
			first.Cause = os.ErrNotExist
			first.Place = musicxml.Place{Level: musicxml.LevelHeader}

			assertNotImplemented(t, res2, second)
			res3, err3 := tc.call()
			assertNotImplemented(t, res3, err3)
		})
	}
}

// TestMustImport checks that the four Must variants panic with the
// *Error of kind ErrNotImplemented (dev.md, «Must»).
func TestMustImport(t *testing.T) {
	t.Parallel()

	calls := []struct {
		name string
		call func(t *testing.T, opts ...musicxml.Option) *musicxml.Result
	}{
		{"MustImport partwise", func(t *testing.T, opts ...musicxml.Option) *musicxml.Result {
			return musicxml.MustImport(newPartwise(), opts...)
		}},
		{"MustImport nil", func(t *testing.T, opts ...musicxml.Option) *musicxml.Result {
			return musicxml.MustImport(nil, opts...)
		}},
		{"MustImportXML", func(t *testing.T, opts ...musicxml.Option) *musicxml.Result {
			return musicxml.MustImportXML(newProbeReader(partwiseXML()), opts...)
		}},
		{"MustImportXML nil", func(t *testing.T, opts ...musicxml.Option) *musicxml.Result {
			return musicxml.MustImportXML(nil, opts...)
		}},
		{"MustImportMXL", func(t *testing.T, opts ...musicxml.Option) *musicxml.Result {
			return musicxml.MustImportMXL(newProbeReader(""), opts...)
		}},
		{"MustImportMXL nil", func(t *testing.T, opts ...musicxml.Option) *musicxml.Result {
			return musicxml.MustImportMXL(nil, opts...)
		}},
		{"MustImportFile", func(t *testing.T, opts ...musicxml.Option) *musicxml.Result {
			return musicxml.MustImportFile(filepath.Join(t.TempDir(), "missing.musicxml"), opts...)
		}},
		{"MustImportFile empty path", func(t *testing.T, opts ...musicxml.Option) *musicxml.Result {
			return musicxml.MustImportFile("", opts...)
		}},
	}

	for _, tc := range calls {
		for _, set := range namedOptionSets(t, "no settings", "all five settings") {
			t.Run(tc.name+"/"+set.name, func(t *testing.T) {
				t.Parallel()
				rule := newCountingRule()

				var res *musicxml.Result
				value := recovered(func() { res = tc.call(t, set.build(rule.rule())...) })

				require.NotNil(t, value, "a Must variant must panic")
				assert.Nil(t, res)
				err, ok := value.(error)
				require.True(t, ok, "the panic value must be an error, got %T", value)
				_, isRefusal := value.(*musicxml.Error)
				assert.True(t, isRefusal, "the panic value must be a *musicxml.Error, got %T", value)
				assertNotImplemented(t, nil, err)
				assert.Zero(t, rule.calls.Load(), "the instrument rule must not be called")
			})
		}
	}
}
