package musicxml_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestImportConcurrent runs the four operations at once on real documents,
// one of them with tempo indications, with a shared document, shared
// settings and a shared instrument rule. The
// import has no shared mutable state: every call gives the same result as a
// sequential one, every refusal is a new *Error, and the shared document
// does not change. Run with -race (НФ-4, КР-MX-12).
func TestImportConcurrent(t *testing.T) {
	t.Parallel()

	const goroutines = 8

	text := kp21().partwise()
	doc := decodeText(t, text)
	before := encode(t, doc)
	mxl := mxlBytes(t, doc)
	path := filepath.Join(t.TempDir(), "score.mxl")
	require.NoError(t, os.WriteFile(path, mxl, 0o600))
	rule := newCountingRule()
	opts := []musicxml.Option{
		musicxml.WithInstruments(rule.rule()),
		musicxml.WithMicrotones(musicxml.MicrotonesCents),
	}
	want := viewOf(t, mustImport(t)(musicxml.Import(doc, opts...)))
	overlap := decodeText(t, kp32().partwise())
	tempoDoc := decodeText(t, kp11v29().partwise())
	tempoBefore := encode(t, tempoDoc)
	wantTempo := viewOf(t, mustImport(t)(musicxml.Import(tempoDoc, opts...)))
	require.NotEqual(t, "Map(unset)", wantTempo.TempoMap, "the document has a common tempo map")

	calls := []func() (*musicxml.Result, error){
		func() (*musicxml.Result, error) { return musicxml.Import(doc, opts...) },
		func() (*musicxml.Result, error) { return musicxml.ImportXML(strings.NewReader(text), opts...) },
		func() (*musicxml.Result, error) { return musicxml.ImportMXL(bytes.NewReader(mxl), opts...) },
		func() (*musicxml.Result, error) { return musicxml.ImportFile(path, opts...) },
		func() (*musicxml.Result, error) { return musicxml.Import(overlap, opts...) },
		func() (*musicxml.Result, error) { return musicxml.Import(nil, opts...) },
		func() (*musicxml.Result, error) { return musicxml.Import(tempoDoc, opts...) },
	}

	type outcome struct {
		res *musicxml.Result
		err error
	}
	outcomes := make([]outcome, goroutines*len(calls))

	var wg sync.WaitGroup
	for g := range goroutines {
		for c, call := range calls {
			index := g*len(calls) + c
			wg.Go(func() {
				res, err := call()
				outcomes[index] = outcome{res: res, err: err}
			})
		}
	}
	wg.Wait()

	refusals := make(map[*musicxml.Error]struct{})
	var all []*musicxml.Error
	for i, o := range outcomes {
		switch i % len(calls) {
		case 4:
			refusal := requireRefusal(t, o.res, o.err, musicxml.ErrVoiceOverlap)
			refusals[refusal] = struct{}{}
			all = append(all, refusal)
		case 5:
			refusal := requireRefusal(t, o.res, o.err, musicxml.ErrNoDocument)
			refusals[refusal] = struct{}{}
			all = append(all, refusal)
		case 6:
			require.NoError(t, o.err)
			assert.Equal(t, wantTempo, viewOf(t, o.res), "a document with tempo indications")
		default:
			require.NoError(t, o.err)
			assert.Equal(t, want, viewOf(t, o.res))
			for _, p := range o.res.Parts {
				assert.Same(t, rule.inst, p.Track.MustInstrument())
			}
		}
	}
	assert.Len(t, refusals, len(all), "every refusal is a new *Error")

	require.NotEmpty(t, all)
	changed := all[0]
	changed.Kind = musicxml.ErrNoDocument
	changed.Cause = errors.New("changed by the caller")
	for _, refusal := range all[1:] {
		assert.Nil(t, refusal.Cause)
	}

	assert.Equal(t, before, encode(t, doc), "the shared document must not change")
	assert.Equal(t, tempoBefore, encode(t, tempoDoc), "the shared document with tempo must not change")
}

// TestReadingConcurrent reads shared values at once: a real report, a
// result, records and enumerations. Run with -race (НФ-4).
func TestReadingConcurrent(t *testing.T) {
	t.Parallel()

	const goroutines = 16

	res := mustImportText(t, docReportOrder().partwise())
	report := res.Report
	element := musicxml.Element{Parent: "note", Name: "lyric"}
	place := measurePlace()
	refusal := &musicxml.Error{Kind: musicxml.ErrNotRead, Cause: errors.New("broken")}
	want := entriesOf(report)

	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			_ = report.Len()
			_ = report.Entries()
			_ = report.ByPart(1)
			_ = report.Totals()
			_ = report.Total(element)
			_ = report.Equal(report)
			_ = res.Tracks()
			_ = res.Parts[0].Track.MustEntries(res.Parts[0].Track.MustVoices()[0], 1)
			_ = element.String()
			_ = place.IsSet()
			_ = place.Equal(place)
			_ = musicxml.ConversionGapRest.String()
			_ = refusal.Error()
			_ = refusal.Unwrap()
			_ = errors.Is(refusal, musicxml.ErrNotRead)
		})
	}
	wg.Wait()

	assert.Equal(t, want, entriesOf(report))
	assert.ErrorIs(t, refusal, musicxml.ErrNotRead)
}
