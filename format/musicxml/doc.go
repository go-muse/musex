// Package musicxml imports MusicXML into the tracks of package track, a common
// tempo map of package tempomap and a score of package score, with a report of
// the content that is not transferred.
//
// # What is imported
//
// The import transfers the basis of the notation: the parts of the file with
// their instruments; the measures, the time signatures and their changes,
// pickups and measures whose length differs from their time signature; the
// voices and the positions of the events in the measures; notes, chords,
// rests and measure rests; the written durations with dots and tuplets, and
// the exact values. Both score-partwise and score-timewise documents are
// imported, with the same result for equal documents; an opus is not.
//
// Everything else in the document, except layout, is reported. Some of it
// the musex packages keep, but this version of the import does not transfer
// it yet: ties, grace notes, fermatas, arpeggios, multimeasure rests and
// tempo. Such losses have the reason ReasonNotYetImported. Pitches are
// imported as written; transpositions are reported with the reason
// ReasonTranspositionNotApplied. The result has no common tempo map and no
// score yet.
//
// # Input
//
// Four operations take the input in four forms: Import takes a document
// already parsed by go-muse/musicxml (score-partwise or score-timewise);
// ImportXML takes a .musicxml stream; ImportMXL takes a compressed .mxl
// stream; ImportFile takes a path and reads a file with the extension .mxl,
// in any letter case, as a compressed stream and any other file as a
// .musicxml stream. Each has a Must variant that panics with the *Error.
//
// The package does not read or parse XML, MusicXML or MXL itself: only
// github.com/go-muse/musicxml does. Its package name is also musicxml, so
// import it under another name, such as gomusicxml:
//
//	import gomusicxml "github.com/go-muse/musicxml"
//
// # Settings
//
// Settings are Option values made by the With functions; all are optional:
//
//   - WithPitchMode: sounding or written pitches; without it, sounding.
//   - WithMicrotones: a fractional alter value as a cent offset or as a
//     fractional alteration; without it, a cent offset.
//   - WithInstruments: a rule that returns the instrument instance of each
//     file part from its FilePart; without it, a new instance per part.
//   - WithInitialTempo: the initial tempo; without it, none.
//   - WithFallbackMeter: the time signature to use when the file has none;
//     without it, none.
//
// The With functions do not check their values; the import does, in argument
// order, and refuses the first invalid value with ErrInvalidSetting. When a
// setting is given more than once, the last value applies. The zero Option
// sets nothing. In this version WithPitchMode and WithInitialTempo are
// checked but do not change the result.
//
// # Result
//
// A Result holds one Part per imported file part, in the order of the
// part-list. A Part holds the track, the FilePart, the applied pitch mode,
// the source of each voice (VoiceSource) and of each bar (MeasureSource). The
// common tempo map is unset, and the score is nil, when the initial tempo is
// known neither from the document nor from WithInitialTempo. The Report is
// never nil after a successful import. There is no partial result: an import
// returns a complete result or a refusal.
//
// # Report
//
// A Report is an immutable ordered list of entries: losses, which name
// content of the document that is not transferred, and conversions, which
// name content transferred in another form. Layout is not reported. An entry
// names an Element, a pair of a parent and a name such as
// direction-type/dynamics; the header and the musical data of a measure have
// the parents ParentScore and ParentMeasure, so score-partwise and
// score-timewise give the same entries. A loss may name the Components, the
// attributes and child elements, that are not transferred. Every entry has a
// Place: the header, a part, or a measure with its position, voice and staff.
//
// The entries come in the order of the document: the header first, then the
// parts in the order of the part-list; in a part, its part-level entries,
// then the measures in order, and in a measure, its elements in document
// order. Within one element come the loss of its parts, then its
// conversions in the order of the Conversion values, then the entries of its
// children. A measure-level place names the bar of the part's track and the
// position in that bar. The methods of Report select entries by kind,
// element, conversion, part, header and reason, and count occurrences per
// element. A nil Report is empty.
//
// # Refusals
//
// Every refusal is an *Error. Its Kind is exactly one of the twelve Err
// values and names the refusal unambiguously; read it with
// errors.AsType[*Error] or test it with errors.Is. Depending on the kind, the
// refusal also names a Place, a Setting or the original error as its Cause,
// which errors.Is finds too.
//
// # Concurrency
//
// The package has no mutable global state or goroutines; the metadata of the
// document types is built once and never changed. All its functions and
// methods are safe to call concurrently. The instrument rule is called in
// the goroutine of the import. Concurrent imports of
// one document are safe while nobody changes it. Each call returns its own
// *Error; changing one does not affect another.
package musicxml
