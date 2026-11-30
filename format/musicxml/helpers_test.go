package musicxml_test

import (
	"io"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/tempo"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/require"
)

// refusalKind is one of the twelve refusal kinds with its contract text.
type refusalKind struct {
	name string
	err  error
	text string
}

// refusalKinds lists the twelve refusal kinds Е-1…Е-12 in the order of the
// contract, with the texts of their Error methods.
func refusalKinds() []refusalKind {
	return []refusalKind{
		{"ErrNotImplemented", musicxml.ErrNotImplemented, "format/musicxml: import is not implemented"},
		{"ErrNoDocument", musicxml.ErrNoDocument, "format/musicxml: no document"},
		{"ErrNotRead", musicxml.ErrNotRead, "format/musicxml: document not read"},
		{"ErrUnsupportedKind", musicxml.ErrUnsupportedKind, "format/musicxml: unsupported document kind"},
		{"ErrInconsistent", musicxml.ErrInconsistent, "format/musicxml: inconsistent document"},
		{"ErrNoMeter", musicxml.ErrNoMeter, "format/musicxml: time signature not defined"},
		{"ErrVoiceOverlap", musicxml.ErrVoiceOverlap, "format/musicxml: events of a voice overlap"},
		{"ErrNoInstrument", musicxml.ErrNoInstrument, "format/musicxml: instrument not obtained"},
		{"ErrNoteNotAdmitted", musicxml.ErrNoteNotAdmitted, "format/musicxml: note not admitted by the instrument settings"},
		{"ErrOutOfRange", musicxml.ErrOutOfRange, "format/musicxml: value out of range"},
		{"ErrRejected", musicxml.ErrRejected, "format/musicxml: rejected by a musex package"},
		{"ErrInvalidSetting", musicxml.ErrInvalidSetting, "format/musicxml: invalid setting"},
	}
}

// Streams of КП-34 and of the checks of the input.
const (
	// notXML is a stream of 10 bytes that is not XML.
	notXML = "not xml!!!"
	// opusXML is a stream with an opus document.
	opusXML = `<?xml version="1.0" encoding="UTF-8"?>` +
		`<opus version="4.0"><title>Collected works</title></opus>`
)

// encode returns the XML text of a document.
func encode(t *testing.T, doc gomusicxml.Document) string {
	t.Helper()
	var out strings.Builder
	require.NoError(t, gomusicxml.Encode(&out, doc))
	return out.String()
}

// countingRule is an instrument rule (Н-в) that counts its calls and
// returns one instance for every part.
type countingRule struct {
	calls atomic.Int64
	inst  *instrument.Instrument
}

func newCountingRule() *countingRule {
	return &countingRule{inst: instrument.MustNew(instrument.Violin())}
}

func (r *countingRule) rule() musicxml.InstrumentRule {
	return func(musicxml.FilePart) (*instrument.Instrument, error) {
		r.calls.Add(1)
		return r.inst, nil
	}
}

func quarterTempo(bpm int) tempo.Tempo {
	return tempo.MustNewQuarter(fraction.MustNew(bpm, 1))
}

// recovered calls f and returns the value it panicked with, or nil.
func recovered(f func()) (value any) {
	defer func() { value = recover() }()
	f()
	return nil
}

// closeCounter is a stream that counts the calls of Close. The import does
// not close the streams it receives (architecture 3.2).
type closeCounter struct {
	io.Reader
	closes atomic.Int64
}

var _ io.ReadCloser = (*closeCounter)(nil)

func newCloseCounter(r io.Reader) *closeCounter { return &closeCounter{Reader: r} }

func (c *closeCounter) Close() error {
	c.closes.Add(1)
	return nil
}
