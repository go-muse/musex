package musicxml_test

import (
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/tempo"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// notImplementedText is the contract text of the refusal kind Е-1.
const notImplementedText = "format/musicxml: import is not implemented"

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

// assertNotImplemented checks the only outcome of an import in this version:
// no result and a new *musicxml.Error of kind ErrNotImplemented without a
// place, a setting or a cause (ТР-1, ТР-3).
func assertNotImplemented(t *testing.T, res *musicxml.Result, err error) {
	t.Helper()
	_ = requireNotImplemented(t, res, err)
}

// requireNotImplemented makes the checks of assertNotImplemented and
// returns the refusal for further checks of its identity.
func requireNotImplemented(t *testing.T, res *musicxml.Result, err error) *musicxml.Error {
	t.Helper()

	assert.Nil(t, res, "an import in this version returns no result")
	require.Error(t, err)
	assert.IsType(t, (*musicxml.Error)(nil), err, "the refusal is a *musicxml.Error itself")

	refusal, ok := errors.AsType[*musicxml.Error](err)
	require.True(t, ok, "the refusal must be a *musicxml.Error")
	require.NotNil(t, refusal, "the refusal must not be a typed nil")

	assert.True(t, refusal.Kind == musicxml.ErrNotImplemented,
		"the kind must be ErrNotImplemented, got %v", refusal.Kind)
	assert.Equal(t, musicxml.Place{}, refusal.Place, "Е-1 names no place")
	assert.False(t, refusal.Place.IsSet())
	assert.Equal(t, musicxml.Setting(0), refusal.Setting, "Е-1 names no setting")
	assert.Nil(t, refusal.Cause, "Е-1 has no original error")
	assert.Equal(t, notImplementedText, err.Error())

	for _, kind := range refusalKinds() {
		if kind.err == musicxml.ErrNotImplemented {
			assert.ErrorIs(t, err, kind.err)
			continue
		}
		assert.NotErrorIs(t, err, kind.err, "Е-1 must be distinguishable from %s", kind.name)
	}

	return refusal
}

// probeReader is a stream that records every call of its methods. A stub
// import must not call any of them.
type probeReader struct {
	mu    sync.Mutex
	data  []byte
	pos   int
	calls atomic.Int64
	bytes atomic.Int64
}

var (
	_ io.Reader   = (*probeReader)(nil)
	_ io.ReaderAt = (*probeReader)(nil)
	_ io.Seeker   = (*probeReader)(nil)
	_ io.Closer   = (*probeReader)(nil)
	_ io.WriterTo = (*probeReader)(nil)
)

func newProbeReader(data string) *probeReader {
	return &probeReader{data: []byte(data)}
}

func (r *probeReader) Read(p []byte) (int, error) {
	r.calls.Add(1)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	r.bytes.Add(int64(n))
	return n, nil
}

func (r *probeReader) ReadAt(p []byte, off int64) (int, error) {
	r.calls.Add(1)
	if off >= int64(len(r.data)) {
		return 0, io.EOF
	}
	n := copy(p, r.data[off:])
	r.bytes.Add(int64(n))
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (r *probeReader) Seek(offset int64, whence int) (int64, error) {
	r.calls.Add(1)
	r.mu.Lock()
	defer r.mu.Unlock()
	switch whence {
	case io.SeekStart:
		r.pos = int(offset)
	case io.SeekCurrent:
		r.pos += int(offset)
	case io.SeekEnd:
		r.pos = len(r.data) + int(offset)
	}
	return int64(r.pos), nil
}

func (r *probeReader) Close() error {
	r.calls.Add(1)
	return nil
}

func (r *probeReader) WriteTo(w io.Writer) (int64, error) {
	r.calls.Add(1)
	r.mu.Lock()
	defer r.mu.Unlock()
	n, err := w.Write(r.data[r.pos:])
	r.pos += n
	r.bytes.Add(int64(n))
	return int64(n), err
}

// assertUntouched checks that no method of the stream was called and no
// byte was read (ТР-2).
func (r *probeReader) assertUntouched(t *testing.T) {
	t.Helper()
	assert.Zero(t, r.calls.Load(), "no method of the stream may be called")
	assert.Zero(t, r.bytes.Load(), "no byte of the stream may be read")
}

// Inputs of the control examples КП-1…КП-10.
const (
	// notXML is a stream of 10 bytes that is not XML (КП-6).
	notXML = "not xml!!!"
	// opusXML is a stream with an opus document (КП-7).
	opusXML = `<?xml version="1.0" encoding="UTF-8"?>` +
		`<opus version="4.0"><title>Collected works</title></opus>`
)

// newPartwise builds the document of КП-1: score-partwise with one part P1
// and one note.
func newPartwise() *gomusicxml.ScorePartwise {
	doc := gomusicxml.NewScorePartwise(gomusicxml.PartDefinition{ID: "P1", Name: "Violin"})
	measure := gomusicxml.NewScorePartwiseMeasure("1")
	measure.AddAttributes(&gomusicxml.Attributes{
		Divisions: gomusicxml.Ptr(gomusicxml.PositiveDivisions(1)),
	})
	measure.AddNote(gomusicxml.NewPitchedNote(gomusicxml.StepC, 4, 1))
	doc.Part[0].AddMeasure(measure)
	return doc
}

// newTimewise builds the document of КП-4: score-timewise with one part and
// one measure.
func newTimewise() *gomusicxml.ScoreTimewise {
	doc := gomusicxml.NewScoreTimewise(gomusicxml.PartDefinition{ID: "P1", Name: "Violin"})
	measure := gomusicxml.NewScoreTimewiseMeasure("1", "P1")
	measure.Part[0].AddAttributes(&gomusicxml.Attributes{
		Divisions: gomusicxml.Ptr(gomusicxml.PositiveDivisions(1)),
	})
	measure.Part[0].AddNote(gomusicxml.NewPitchedNote(gomusicxml.StepC, 4, 1))
	doc.AddMeasure(measure)
	return doc
}

// encode returns the XML text of a document.
func encode(t *testing.T, doc gomusicxml.Document) string {
	t.Helper()
	var out strings.Builder
	require.NoError(t, gomusicxml.Encode(&out, doc))
	return out.String()
}

// countingRule is an instrument rule (Н-в) that counts its calls.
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

// optionSet is a named set of import settings. build receives the counting
// rule of the subtest so that the sets with Н-в use it.
type optionSet struct {
	name  string
	build func(rule musicxml.InstrumentRule) []musicxml.Option
}

func quarterTempo(bpm int) tempo.Tempo {
	return tempo.MustNewQuarter(fraction.MustNew(bpm, 1))
}

// allFive returns all five settings Н-а…Н-д with valid values (КП-2).
func allFive(rule musicxml.InstrumentRule) []musicxml.Option {
	return []musicxml.Option{
		musicxml.WithPitchMode(musicxml.PitchWritten),
		musicxml.WithMicrotones(musicxml.MicrotonesAlteration),
		musicxml.WithInstruments(rule),
		musicxml.WithInitialTempo(quarterTempo(96)),
		musicxml.WithFallbackMeter(meter.FourFour()),
	}
}

// optionSets covers no settings, every setting with every value of its list,
// all five together and invalid values (ТР-1, ТР-4, КП-1…КП-3).
func optionSets() []optionSet {
	one := func(opt musicxml.Option) func(musicxml.InstrumentRule) []musicxml.Option {
		return func(musicxml.InstrumentRule) []musicxml.Option { return []musicxml.Option{opt} }
	}
	return []optionSet{
		{"no settings", func(musicxml.InstrumentRule) []musicxml.Option { return nil }},
		{"empty settings slice", func(musicxml.InstrumentRule) []musicxml.Option { return []musicxml.Option{} }},
		{"pitch mode sounding", one(musicxml.WithPitchMode(musicxml.PitchSounding))},
		{"pitch mode written", one(musicxml.WithPitchMode(musicxml.PitchWritten))},
		{"microtones cents", one(musicxml.WithMicrotones(musicxml.MicrotonesCents))},
		{"microtones alteration", one(musicxml.WithMicrotones(musicxml.MicrotonesAlteration))},
		{"instruments rule", func(rule musicxml.InstrumentRule) []musicxml.Option {
			return []musicxml.Option{musicxml.WithInstruments(rule)}
		}},
		{"initial tempo", one(musicxml.WithInitialTempo(quarterTempo(96)))},
		{"fallback meter", one(musicxml.WithFallbackMeter(meter.ThreeFour()))},
		{"all five settings", allFive},
		{"all five settings repeated", func(rule musicxml.InstrumentRule) []musicxml.Option {
			return append(allFive(rule), allFive(rule)...)
		}},
		{"unset tempo", one(musicxml.WithInitialTempo(tempo.Tempo{}))},
		{"unset meter", one(musicxml.WithFallbackMeter(meter.Meter{}))},
		{"nil instrument rule", one(musicxml.WithInstruments(nil))},
		{"zero pitch mode", one(musicxml.WithPitchMode(musicxml.PitchMode(0)))},
		{"pitch mode out of list", one(musicxml.WithPitchMode(musicxml.PitchMode(255)))},
		{"zero microtone mode", one(musicxml.WithMicrotones(musicxml.MicrotoneMode(0)))},
		{"microtone mode out of list", one(musicxml.WithMicrotones(musicxml.MicrotoneMode(255)))},
		{"zero option", one(musicxml.Option{})},
		{"valid then invalid settings", func(rule musicxml.InstrumentRule) []musicxml.Option {
			return append(allFive(rule),
				musicxml.Option{},
				musicxml.WithPitchMode(musicxml.PitchMode(0)),
				musicxml.WithMicrotones(musicxml.MicrotoneMode(255)),
				musicxml.WithInstruments(nil),
				musicxml.WithInitialTempo(tempo.Tempo{}),
				musicxml.WithFallbackMeter(meter.Meter{}),
			)
		}},
	}
}

// recovered calls f and returns the value it panicked with, or nil.
func recovered(f func()) (value any) {
	defer func() { value = recover() }()
	f()
	return nil
}

// namedOptionSets returns the sets of optionSets with the given names.
func namedOptionSets(t *testing.T, names ...string) []optionSet {
	t.Helper()
	all := optionSets()
	sets := make([]optionSet, 0, len(names))
	for _, name := range names {
		found := false
		for _, set := range all {
			if set.name == name {
				sets = append(sets, set)
				found = true
				break
			}
		}
		require.True(t, found, "no option set %q", name)
	}
	return sets
}
