package musicxml_test

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestImportConcurrent runs the four operations at once with a shared
// document, shared streams and shared settings. The import has no shared
// mutable state: every call gets its own refusal, and changing one refusal
// does not affect the others. Run with -race (НФ-4, КР-MX-12).
func TestImportConcurrent(t *testing.T) {
	t.Parallel()

	const goroutines = 16

	doc := newPartwise()
	before := encode(t, doc)
	xmlStream := newProbeReader(partwiseXML())
	mxlStream := newProbeReader("")
	path := filepath.Join(t.TempDir(), "missing.mxl")
	rule := newCountingRule()
	opts := allFive(rule.rule())

	calls := []func() (*musicxml.Result, error){
		func() (*musicxml.Result, error) { return musicxml.Import(doc, opts...) },
		func() (*musicxml.Result, error) { return musicxml.ImportXML(xmlStream, opts...) },
		func() (*musicxml.Result, error) { return musicxml.ImportMXL(mxlStream, opts...) },
		func() (*musicxml.Result, error) { return musicxml.ImportFile(path, opts...) },
		func() (*musicxml.Result, error) { return musicxml.Import(nil, opts...) },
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

	refusals := make(map[*musicxml.Error]struct{}, len(outcomes))
	var all []*musicxml.Error
	for _, o := range outcomes {
		refusal := requireNotImplemented(t, o.res, o.err)
		refusals[refusal] = struct{}{}
		all = append(all, refusal)
	}
	assert.Len(t, refusals, len(outcomes), "every call returns its own *Error")

	require.NotEmpty(t, all)
	changed := all[0]
	changed.Kind = musicxml.ErrNoDocument
	changed.Cause = errors.New("changed by the caller")
	for _, refusal := range all[1:] {
		assertNotImplemented(t, nil, refusal)
	}

	assert.Equal(t, before, encode(t, doc), "the shared document must not change")
	assert.True(t, gomusicxml.Equal(newPartwise(), doc))
	xmlStream.assertUntouched(t)
	mxlStream.assertUntouched(t)
	assert.Zero(t, rule.calls.Load(), "the instrument rule must not be called")
}

// TestReadingConcurrent reads shared values of the package at once: the
// empty report, records and enumerations. Run with -race (НФ-4).
func TestReadingConcurrent(t *testing.T) {
	t.Parallel()

	const goroutines = 16

	report := &musicxml.Report{}
	element := musicxml.Element{Parent: "note", Name: "lyric"}
	place := measurePlace()
	refusal := &musicxml.Error{Kind: musicxml.ErrNotRead, Cause: errors.New("broken")}

	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			_ = report.Len()
			_ = report.Entries()
			_ = report.Totals()
			_ = report.Total(element)
			_ = report.Equal(nil)
			_ = element.String()
			_ = place.IsSet()
			_ = place.Equal(place)
			_ = musicxml.PitchWritten.String()
			_ = refusal.Error()
			_ = refusal.Unwrap()
			_ = errors.Is(refusal, musicxml.ErrNotRead)
		})
	}
	wg.Wait()

	assert.Zero(t, report.Len())
	assert.ErrorIs(t, refusal, musicxml.ErrNotRead)
}
