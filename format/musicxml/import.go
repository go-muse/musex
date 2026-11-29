package musicxml

import (
	"io"

	gomusicxml "github.com/go-muse/musicxml"
)

// Import imports a parsed document of go-muse/musicxml with the options opts.
//
// In this version the import is not implemented: every call, with any
// arguments, returns a nil result and a new *Error of kind ErrNotImplemented
// with no place, setting or cause. The document and the options are not used.
func Import(doc gomusicxml.Document, opts ...Option) (*Result, error) {
	return nil, notImplemented()
}

// ImportXML imports a .musicxml stream, which go-muse/musicxml reads and
// parses, with the options opts.
//
// In this version the import is not implemented: every call, with any
// arguments, returns a nil result and a new *Error of kind ErrNotImplemented
// with no place, setting or cause. No method of r is called, and the options
// are not used.
func ImportXML(r io.Reader, opts ...Option) (*Result, error) {
	return nil, notImplemented()
}

// ImportMXL imports a compressed .mxl stream, which go-muse/musicxml reads and
// parses, with the options opts.
//
// In this version the import is not implemented: every call, with any
// arguments, returns a nil result and a new *Error of kind ErrNotImplemented
// with no place, setting or cause. No method of r is called, and the options
// are not used.
func ImportMXL(r io.Reader, opts ...Option) (*Result, error) {
	return nil, notImplemented()
}

// ImportFile imports the file at path with the options opts: a file with the
// extension .mxl in any letter case as ImportMXL, any other file as ImportXML.
// The package only opens and closes the file; go-muse/musicxml reads and
// parses it.
//
// In this version the import is not implemented: every call, with any
// arguments, returns a nil result and a new *Error of kind ErrNotImplemented
// with no place, setting or cause. The file system is not accessed, and the
// options are not used.
func ImportFile(path string, opts ...Option) (*Result, error) {
	return nil, notImplemented()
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
