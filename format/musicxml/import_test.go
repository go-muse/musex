package musicxml_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// embeddedPartwise is another implementation of the closed interface
// gomusicxml.Document: a structure with an embedded *ScorePartwise.
type embeddedPartwise struct {
	*gomusicxml.ScorePartwise
}

// TestImportInputRefusals checks Е-2, Е-3 and Е-4 of the four operations
// (П-34, table 3.8, architecture 4.3, 12.2, КП-34).
func TestImportInputRefusals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		call func(t *testing.T) (*musicxml.Result, error)
		kind error
	}{
		{"Import nil", func(*testing.T) (*musicxml.Result, error) { return musicxml.Import(nil) }, musicxml.ErrNoDocument},
		{"Import typed nil score-partwise", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.Import((*gomusicxml.ScorePartwise)(nil))
		}, musicxml.ErrNoDocument},
		{"Import typed nil score-timewise", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.Import((*gomusicxml.ScoreTimewise)(nil))
		}, musicxml.ErrNoDocument},
		{"Import typed nil opus", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.Import((*gomusicxml.OpusDocument)(nil))
		}, musicxml.ErrNoDocument},
		{"Import structure with an embedded score-partwise", func(t *testing.T) (*musicxml.Result, error) {
			doc, ok := gomusicxml.AsScorePartwise(decodeText(t, kp11().partwise()))
			require.True(t, ok)
			return musicxml.Import(embeddedPartwise{doc})
		}, musicxml.ErrUnsupportedKind},
		{"ImportXML nil", func(*testing.T) (*musicxml.Result, error) { return musicxml.ImportXML(nil) }, musicxml.ErrNoDocument},
		{"ImportXML typed nil file", func(*testing.T) (*musicxml.Result, error) {
			var r io.Reader = (*os.File)(nil)
			return musicxml.ImportXML(r)
		}, musicxml.ErrNoDocument},
		{"ImportXML typed nil reader", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML((*bytes.Reader)(nil))
		}, musicxml.ErrNoDocument},
		{"ImportXML 10 bytes that are not XML", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML(strings.NewReader(notXML))
		}, musicxml.ErrNotRead},
		{"ImportXML empty stream", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML(strings.NewReader(""))
		}, musicxml.ErrNotRead},
		{"ImportXML MXL bytes", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML(bytes.NewReader(mxlBytes(t, decodeText(t, kp11().partwise()))))
		}, musicxml.ErrNotRead},
		{"ImportMXL nil", func(*testing.T) (*musicxml.Result, error) { return musicxml.ImportMXL(nil) }, musicxml.ErrNoDocument},
		{"ImportMXL typed nil file", func(*testing.T) (*musicxml.Result, error) {
			var r io.Reader = (*os.File)(nil)
			return musicxml.ImportMXL(r)
		}, musicxml.ErrNoDocument},
		{"ImportMXL empty stream", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportMXL(strings.NewReader(""))
		}, musicxml.ErrNotRead},
		{"ImportMXL 10 bytes that are not MXL", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportMXL(strings.NewReader(notXML))
		}, musicxml.ErrNotRead},
		{"ImportFile empty path", func(*testing.T) (*musicxml.Result, error) { return musicxml.ImportFile("") }, musicxml.ErrNoDocument},
		{"ImportFile missing .musicxml", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(filepath.Join(t.TempDir(), "missing.musicxml"))
		}, musicxml.ErrNotRead},
		{"ImportFile missing .mxl", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(filepath.Join(t.TempDir(), "missing.mxl"))
		}, musicxml.ErrNotRead},
		{"ImportFile .musicxml with MXL bytes", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(writeFile(t, "score.musicxml", mxlBytes(t, decodeText(t, kp11().partwise()))))
		}, musicxml.ErrNotRead},
		{"ImportFile .mxl with XML text", func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(writeFile(t, "score.mxl", []byte(kp11().partwise())))
		}, musicxml.ErrNotRead},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, err := tt.call(t)

			refusal := requireRefusal(t, res, err, tt.kind)
			assert.Equal(t, musicxml.Place{}, refusal.Place, "Е-2, Е-3 and Е-4 name no place")
			if tt.kind == musicxml.ErrNotRead {
				assert.Error(t, refusal.Cause, "Е-3 carries the original error")
			} else {
				assert.Nil(t, refusal.Cause)
			}
		})
	}
}

// Opus is a supported collection input under Issue 203 / M19-9. It has
// an immutable Input and report rather than a synthetic executable score.
func TestImportOpusInput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		kind musicxml.InputKind
		call func(*testing.T) (*musicxml.Result, error)
	}{
		{"model", musicxml.InputModel, func(*testing.T) (*musicxml.Result, error) { return musicxml.Import(gomusicxml.NewOpusDocument()) }},
		{"xml", musicxml.InputXML, func(*testing.T) (*musicxml.Result, error) { return musicxml.ImportXML(strings.NewReader(opusXML)) }},
		{"mxl", musicxml.InputMXL, func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportMXL(bytes.NewReader(mxlBytes(t, gomusicxml.NewOpusDocument())))
		}},
		{"file", musicxml.InputXML, func(t *testing.T) (*musicxml.Result, error) {
			return musicxml.ImportFile(writeFile(t, "opus.musicxml", []byte(opusXML)))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, err := tc.call(t)
			require.NoError(t, err)
			require.NotNil(t, r)
			input19OpusResult(t, r)
			assert.Equal(t, tc.kind, r.Input.Kind())
		})
	}
}

// writeFile writes data to a new file of the name in a temporary directory.
func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}

// TestImportOperationsAgree checks that the four operations give the same
// result for the same document: О-2…О-4 read through go-muse/musicxml and
// then do what О-1 does; О-4 chooses MXL by the extension .mxl in any case
// (П-1, О-4).
func TestImportOperationsAgree(t *testing.T) {
	t.Parallel()

	for _, nd := range []namedDocument{{"КП-11", kp11()}, {"КП-21", kp21()}, {"КП-20", kp20()}} {
		t.Run(nd.name, func(t *testing.T) {
			t.Parallel()
			text := nd.doc.partwise()
			doc := decodeText(t, text)
			mxl := mxlBytes(t, doc)
			want := viewOf(t, mustImport(t)(musicxml.Import(doc)))

			calls := []struct {
				name string
				call func(t *testing.T) (*musicxml.Result, error)
			}{
				{"ImportXML", func(*testing.T) (*musicxml.Result, error) { return musicxml.ImportXML(strings.NewReader(text)) }},
				{"ImportMXL", func(*testing.T) (*musicxml.Result, error) { return musicxml.ImportMXL(bytes.NewReader(mxl)) }},
				{"ImportFile .musicxml", func(t *testing.T) (*musicxml.Result, error) {
					return musicxml.ImportFile(writeFile(t, "score.musicxml", []byte(text)))
				}},
				{"ImportFile .xml", func(t *testing.T) (*musicxml.Result, error) {
					return musicxml.ImportFile(writeFile(t, "score.xml", []byte(text)))
				}},
				{"ImportFile without extension", func(t *testing.T) (*musicxml.Result, error) {
					return musicxml.ImportFile(writeFile(t, "score", []byte(text)))
				}},
				{"ImportFile .mxl", func(t *testing.T) (*musicxml.Result, error) {
					return musicxml.ImportFile(writeFile(t, "score.mxl", mxl))
				}},
				{"ImportFile .MXL", func(t *testing.T) (*musicxml.Result, error) {
					return musicxml.ImportFile(writeFile(t, "score.MXL", mxl))
				}},
				{"ImportFile .Mxl", func(t *testing.T) (*musicxml.Result, error) {
					return musicxml.ImportFile(writeFile(t, "score.Mxl", mxl))
				}},
			}
			for _, c := range calls {
				t.Run(c.name, func(t *testing.T) {
					t.Parallel()
					assert.Equal(t, want, viewOf(t, mustImport(t)(c.call(t))))
				})
			}
		})
	}
}

// mustImport returns a function that requires a successful import.
func mustImport(t *testing.T) func(*musicxml.Result, error) *musicxml.Result {
	t.Helper()
	return func(res *musicxml.Result, err error) *musicxml.Result {
		t.Helper()
		require.NoError(t, err)
		requireResult(t, res)
		return res
	}
}

// TestImportDoesNotChangeInput checks П-3: the document, the file, the
// stream and the instrument of the rule do not change, and the stream is
// not closed (architecture 3.2).
func TestImportDoesNotChangeInput(t *testing.T) {
	t.Parallel()

	t.Run("document", func(t *testing.T) {
		t.Parallel()
		for _, nd := range []namedDocument{
			{"КП-20", kp20()}, {"КП-21", kp21()}, {"report order", docReportOrder()},
			{"КП-11в10 case 2", kp11v10(2)}, {"КП-11в29", kp11v29()}, {"КП-11в14", kp11v14()},
			{"КП-11в25 case 2", kp11v25(2)}, {"КП-11в19 case 1", kp11v19(1)},
		} {
			doc := decodeText(t, nd.doc.partwise())
			before := encode(t, doc)

			mustImport(t)(musicxml.Import(doc))

			assert.Equal(t, before, encode(t, doc), "%s: the document must not change", nd.name)
			assert.True(t, gomusicxml.Equal(decodeText(t, nd.doc.partwise()), doc), nd.name)
		}
	})
	t.Run("timewise document", func(t *testing.T) {
		t.Parallel()
		doc := decodeText(t, kp21().timewise())
		before := encode(t, doc)
		mustImport(t)(musicxml.Import(doc))
		assert.Equal(t, before, encode(t, doc))
	})
	t.Run("file", func(t *testing.T) {
		t.Parallel()
		text := kp11().partwise()
		path := writeFile(t, "score.musicxml", []byte(text))
		mustImport(t)(musicxml.ImportFile(path))
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, text, string(got))
	})
	t.Run("stream is not closed", func(t *testing.T) {
		t.Parallel()
		xml := newCloseCounter(strings.NewReader(kp11().partwise()))
		mustImport(t)(musicxml.ImportXML(xml))
		assert.Zero(t, xml.closes.Load())

		mxl := newCloseCounter(bytes.NewReader(mxlBytes(t, decodeText(t, kp11().partwise()))))
		mustImport(t)(musicxml.ImportMXL(mxl))
		assert.Zero(t, mxl.closes.Load())
	})
	t.Run("instrument of the rule", func(t *testing.T) {
		t.Parallel()
		rule := newCountingRule()
		mustImport(t)(musicxml.Import(decodeText(t, kp21().partwise()), musicxml.WithInstruments(rule.rule())))
		assert.True(t, rule.inst.Equal(instrument.MustNew(instrument.Violin())), "the instrument must not change")
	})
}

// TestImportNewRefusalPerCall checks that every call returns its own
// *Error, so changing one refusal does not affect another (КР-MX-12).
func TestImportNewRefusalPerCall(t *testing.T) {
	t.Parallel()

	calls := []struct {
		name string
		call func(t *testing.T) (*musicxml.Result, error)
		kind error
	}{
		{"Import", func(*testing.T) (*musicxml.Result, error) { return musicxml.Import(nil) }, musicxml.ErrNoDocument},
		{"ImportXML", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportXML(strings.NewReader(notXML))
		}, musicxml.ErrNotRead},
		{"ImportMXL", func(*testing.T) (*musicxml.Result, error) {
			return musicxml.ImportMXL(strings.NewReader(""))
		}, musicxml.ErrNotRead},
		{"ImportFile", func(*testing.T) (*musicxml.Result, error) { return musicxml.ImportFile("") }, musicxml.ErrNoDocument},
		{"traversal", func(t *testing.T) (*musicxml.Result, error) {
			return importText(t, kp32().partwise())
		}, musicxml.ErrVoiceOverlap},
	}

	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res1, err1 := tc.call(t)
			first := requireRefusal(t, res1, err1, tc.kind)
			res2, err2 := tc.call(t)
			second := requireRefusal(t, res2, err2, tc.kind)
			assert.NotSame(t, first, second, "each call must return a new *Error")

			place := second.Place
			first.Kind = musicxml.ErrNotImplemented
			first.Setting = musicxml.SettingPitchMode
			first.Cause = os.ErrNotExist
			first.Place = musicxml.Place{Level: musicxml.LevelHeader}

			assert.True(t, second.Kind == tc.kind)
			assert.Equal(t, place, second.Place)
			res3, err3 := tc.call(t)
			_ = requireRefusal(t, res3, err3, tc.kind)
		})
	}
}

// TestMustImport checks the four Must variants: the same result on success,
// a panic with the *Error on refusal (dev.md, «Must», architecture 4.2).
func TestMustImport(t *testing.T) {
	t.Parallel()

	text := kp11().partwise()
	mxl := mxlBytes(t, decodeText(t, text))
	want := viewOf(t, mustImportText(t, text))

	successes := []struct {
		name string
		call func(t *testing.T) *musicxml.Result
	}{
		{"MustImport", func(t *testing.T) *musicxml.Result { return musicxml.MustImport(decodeText(t, text)) }},
		{"MustImportXML", func(*testing.T) *musicxml.Result { return musicxml.MustImportXML(strings.NewReader(text)) }},
		{"MustImportMXL", func(*testing.T) *musicxml.Result { return musicxml.MustImportMXL(bytes.NewReader(mxl)) }},
		{"MustImportFile", func(t *testing.T) *musicxml.Result {
			return musicxml.MustImportFile(writeFile(t, "score.mxl", mxl))
		}},
	}
	for _, tc := range successes {
		t.Run(tc.name+" success", func(t *testing.T) {
			t.Parallel()
			var res *musicxml.Result
			assert.NotPanics(t, func() { res = tc.call(t) })
			assert.Equal(t, want, viewOf(t, res))
		})
	}

	refusals := []struct {
		name string
		call func(t *testing.T) *musicxml.Result
		kind error
	}{
		{"MustImport nil", func(*testing.T) *musicxml.Result { return musicxml.MustImport(nil) }, musicxml.ErrNoDocument},
		{"MustImport overlap", func(t *testing.T) *musicxml.Result {
			return musicxml.MustImport(decodeText(t, kp32().partwise()))
		}, musicxml.ErrVoiceOverlap},
		{"MustImportXML not XML", func(*testing.T) *musicxml.Result {
			return musicxml.MustImportXML(strings.NewReader(notXML))
		}, musicxml.ErrNotRead},
		{"MustImportMXL nil", func(*testing.T) *musicxml.Result { return musicxml.MustImportMXL(nil) }, musicxml.ErrNoDocument},
		{"MustImportFile empty path", func(*testing.T) *musicxml.Result { return musicxml.MustImportFile("") }, musicxml.ErrNoDocument},
		{"MustImportFile invalid setting", func(t *testing.T) *musicxml.Result {
			return musicxml.MustImportFile(writeFile(t, "score.musicxml", []byte(text)), musicxml.WithMicrotones(0))
		}, musicxml.ErrInvalidSetting},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var res *musicxml.Result
			value := recovered(func() { res = tc.call(t) })

			require.NotNil(t, value, "a Must variant must panic")
			assert.Nil(t, res)
			refusal, ok := value.(*musicxml.Error)
			require.True(t, ok, "the panic value must be a *musicxml.Error, got %T", value)
			assert.True(t, refusal.Kind == tc.kind, "kind %v", refusal.Kind)
			assert.True(t, errors.Is(refusal, tc.kind))
		})
	}
}
