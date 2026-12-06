package musicxml

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	gomusicxml "github.com/go-muse/musicxml"
)

// Import imports a parsed document of go-muse/musicxml with the options opts:
// a *ScorePartwise or a *ScoreTimewise. It returns the complete result or a
// refusal, a new *Error, and never a partial result.
//
// A nil document, and a nil pointer of any of the three document kinds, is
// refused with ErrNoDocument before the options are checked; then an invalid
// option is refused with ErrInvalidSetting; an opus, or any other
// implementation of Document, with ErrUnsupportedKind. The document is only
// read: the import does not change it, and the result does not refer to it.
func Import(doc gomusicxml.Document, opts ...Option) (*Result, error) {
	if noDocument(doc) {
		return nil, &Error{Kind: ErrNoDocument}
	}
	cfg, err := settingsOf(opts)
	if err != nil {
		return nil, err
	}
	return importDocument(doc, cfg)
}

// ImportXML imports a .musicxml stream, which go-muse/musicxml reads and
// parses, with the options opts. A nil reader, including a nil pointer or
// another nil value in the interface, is refused with ErrNoDocument; then the
// options are checked as by Import; an error of go-muse/musicxml is refused
// with ErrNotRead, which holds it as its Cause. Then the document is imported
// as by Import. The reader is not closed.
func ImportXML(r io.Reader, opts ...Option) (*Result, error) {
	return importStream(r, opts, gomusicxml.Decode)
}

// ImportMXL imports a compressed .mxl stream, which go-muse/musicxml reads and
// parses, with the options opts, as ImportXML does for a .musicxml stream.
func ImportMXL(r io.Reader, opts ...Option) (*Result, error) {
	return importStream(r, opts, gomusicxml.DecodeMXL)
}

// ImportFile imports the file at path with the options opts: a file with the
// extension .mxl in any letter case as ImportMXL, any other file as ImportXML.
// The package only opens and closes the file; go-muse/musicxml reads and
// parses it. An empty path is refused with ErrNoDocument; then the options are
// checked; a file that does not open is refused with ErrNotRead, which holds
// the error of the file system as its Cause. The file is closed before
// ImportFile returns.
func ImportFile(path string, opts ...Option) (*Result, error) {
	if path == "" {
		return nil, &Error{Kind: ErrNoDocument}
	}
	cfg, err := settingsOf(opts)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, &Error{Kind: ErrNotRead, Cause: err}
	}
	// The file is only read: an error of Close cannot change the result.
	defer func() { _ = f.Close() }()
	decode := gomusicxml.Decode
	if strings.EqualFold(filepath.Ext(path), ".mxl") {
		decode = gomusicxml.DecodeMXL
	}
	doc, err := decode(f)
	if err != nil {
		return nil, &Error{Kind: ErrNotRead, Cause: err}
	}
	return importDocument(doc, cfg)
}

// MustImport is like Import but panics with the *Error that Import returns.
func MustImport(doc gomusicxml.Document, opts ...Option) *Result {
	return must(Import(doc, opts...))
}

// MustImportXML is like ImportXML but panics with the *Error that ImportXML
// returns.
func MustImportXML(r io.Reader, opts ...Option) *Result {
	return must(ImportXML(r, opts...))
}

// MustImportMXL is like ImportMXL but panics with the *Error that ImportMXL
// returns.
func MustImportMXL(r io.Reader, opts ...Option) *Result {
	return must(ImportMXL(r, opts...))
}

// MustImportFile is like ImportFile but panics with the *Error that
// ImportFile returns.
func MustImportFile(path string, opts ...Option) *Result {
	return must(ImportFile(path, opts...))
}

// must returns res, or panics with err when it is not nil.
func must(res *Result, err error) *Result {
	if err != nil {
		panic(err)
	}
	return res
}

// noDocument reports whether doc is nil or a nil pointer of a document kind.
func noDocument(doc gomusicxml.Document) bool {
	switch d := doc.(type) {
	case nil:
		return true
	case *gomusicxml.ScorePartwise:
		return d == nil
	case *gomusicxml.ScoreTimewise:
		return d == nil
	case *gomusicxml.OpusDocument:
		return d == nil
	default:
		return false
	}
}

// noReader reports whether r is nil or holds a nil value of a pointer, slice,
// map, channel or function.
func noReader(r io.Reader) bool {
	if r == nil {
		return true
	}
	v := reflect.ValueOf(r)
	switch v.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func:
		return v.IsNil()
	default:
		return false
	}
}

// importStream imports the stream r, which decode reads and parses.
func importStream(r io.Reader, opts []Option, decode func(io.Reader) (gomusicxml.Document, error)) (*Result, error) {
	if noReader(r) {
		return nil, &Error{Kind: ErrNoDocument}
	}
	cfg, err := settingsOf(opts)
	if err != nil {
		return nil, err
	}
	doc, err := decode(r)
	if err != nil {
		return nil, &Error{Kind: ErrNotRead, Cause: err}
	}
	return importDocument(doc, cfg)
}

// settingsOf checks the options in argument order and returns the applied
// settings: the last value of each setting, or its default (4.3, 4.4).
func settingsOf(opts []Option) (config, error) {
	cfg := config{pitchMode: PitchSounding, microtones: MicrotonesCents, report: true}
	for _, o := range opts {
		valid := true
		switch o.setting {
		case 0:
			continue
		case SettingPitchMode:
			valid = o.pitchMode.IsValid()
		case SettingMicrotones:
			valid = o.microtones.IsValid()
		case SettingInstruments:
			valid = o.instruments != nil
		case SettingInitialTempo:
			valid = o.tempo.IsSet()
		case SettingFallbackMeter:
			valid = o.meter.IsSet()
		}
		if !valid {
			return config{}, &Error{Kind: ErrInvalidSetting, Setting: o.setting}
		}
	}
	for _, o := range opts {
		switch o.setting {
		case 0:
			if o.report != nil {
				cfg.report = *o.report
			}
		case SettingPitchMode:
			cfg.pitchMode = o.pitchMode
		case SettingMicrotones:
			cfg.microtones = o.microtones
		case SettingInstruments:
			cfg.rule = o.instruments
		case SettingFallbackMeter:
			cfg.fallback = o.meter
		case SettingInitialTempo:
			cfg.initial = o.tempo
		}
	}
	return cfg, nil
}

// importDocument imports the document doc, which is not nil, with the
// settings cfg (12.1).
func importDocument(doc gomusicxml.Document, cfg config) (*Result, error) {
	var in *docInput
	var err error
	switch d := doc.(type) {
	case *gomusicxml.ScorePartwise:
		in, err = partwiseInput(d)
	case *gomusicxml.ScoreTimewise:
		in, err = timewiseInput(d)
	default:
		return nil, &Error{Kind: ErrUnsupportedKind}
	}
	if err != nil {
		return nil, err
	}
	im := &importer{cfg: cfg, doc: in}
	im.walkHeader()
	if err := im.walkParts(); err != nil {
		return nil, err
	}
	if err := im.lengths(); err != nil {
		return nil, err
	}
	res := &Result{}
	var imported []*partState
	for _, p := range im.parts {
		if !p.in.hasPart {
			continue
		}
		if err := p.decideBars(); err != nil {
			return nil, err
		}
		part, err := p.build()
		if err != nil {
			return nil, err
		}
		res.Parts = append(res.Parts, part)
		imported = append(imported, p)
	}
	if err := im.tempoMap(res); err != nil {
		return nil, err
	}
	for i, p := range imported {
		marks, err := p.harmonyMarks(i + 1)
		if err != nil {
			return nil, err
		}
		res.Parts[i].Harmonies = marks
		keys, err := p.keyChanges(i + 1)
		if err != nil {
			return nil, err
		}
		res.Parts[i].Keys = keys
	}
	var nb notationBuilder
	res.Notation, err = nb.finish(doc, im, res)
	if err != nil {
		return nil, err
	}
	rep, err := im.report(&nb)
	if err != nil {
		return nil, err
	}
	res.Report = rep
	return res, nil
}
