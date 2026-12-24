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
// imported; their executable projections agree for equivalent documents,
// while their source structures remain distinct. An Opus collection retains
// its Input and Report without creating Notation, parts, or a score. The
// tempo of all parts becomes one common tempo map, and a score holds all
// parts with that map (see Tempo below).
//
// It also transfers the marks of events that package event and package track
// keep:
//
//   - a tie carries a note over to the first free note with the same written
//     pitch of the next main event of its voice, which starts where the note
//     ends, also across a barline;
//   - a grace note becomes an event of length 0 with its written duration
//     before its main note, the next note of its voice at the same position,
//     also across a barline; a grace chord is one such event;
//   - a fermata of a note, a chord, a rest or a grace note marks its event,
//     and a fermata of a barline marks the barline after a bar of the part;
//   - an arpeggiate of a note of a chord marks the chord;
//   - a multiple rest over N measures becomes one rest of N measures in each
//     voice that has a rest of the whole bar in each of them.
//
// Source marks remain available in Notation even without these executable
// projections. A special fermata shape projected to the legacy normal sign
// records ConversionFermataShape while retaining the authored shape. The marks
// never refuse an import, except that the pitch of a transferred grace note
// is checked like the pitch of any note.
//
// Everything else in the document, except layout, is reported. Content that
// the musex packages keep but this version of the import does not transfer
// yet, such as a metric modulation, is a loss with the reason
// ReasonNotYetImported.
//
// # Exact input snapshots
//
// Result.Input retains an immutable snapshot independently of executable music.
// XML and MXL use assessed loading and original SourceValues before model copies;
// source decimals and integers are validated and bound to their own occurrences.
// Exact operands also feed notation, tempo, performance, and deferred playback.
// Raw compatibility DTOs still expose the generated model's numeric fields.
// Import of a supplied model records its current values, using shortest-decimal
// float representations, and does not invent an earlier XML spelling or origin.
//
// Input getters return independent editable DTOs, documents, reports, and bytes.
// Fields have canonical Entry/Path addresses; Node is optional carrier metadata.
// Presence, occurrence origin, defaults, exact numbers, and assessment completion
// are separate facts. Checks preserves independent inspection, loading, model,
// conversion, projection, and MuseX evidence. Fidelity describes retained content
// and interpretation without treating an incomplete check as proof of validity.
// WithReport(false) does not suppress these facts. Refusals may expose a bounded
// partial Input through Error.Input, with Error.Field, Reason, Limit, and Related.
//
// MXL retains rootfile declarations, ordinary resource bytes, and href occurrences.
// Only its first declared rootfile selects the document. Linked references never
// fetch external content; a local part-link is resolved from the ZIP root.
//
// # Source structure
//
// Every successful score import provides Result.Notation, including imports without
// a tempo map. Notation preserves all source parts, voices, staves, individual
// note occurrences, labels, printing contexts, references, and structural
// grouping. Its score.Structure exposes musical addresses and exact-scope
// context history independently of the executable Score. Explicit bindings,
// defaults, inferred bindings, and unavailable interpretations remain distinct.
//
// Sources and projections connect parsed-document paths and XML IDs to track
// event slots. These are snapshot addresses: editing a returned track does not
// update them. Returned DTOs and the Structure shell are independent copies.
// Missing or ambiguous references are structural problems even with reporting
// disabled; external links and images are never fetched. Musical payload added
// by later import extensions is not implied by retaining its source carrier.
//
// # Source event material
//
// Notation.Notes and Note preserve every authored note occurrence, including
// cue, grace, unpitched, rest, and ambiguous payloads. Raw pitch and rhythmic
// spelling stay separate from a normalized note and its executable projection.
// MaterialAt reads their own half-open intervals without requiring tempo;
// it refuses an incomplete slice with ErrMaterialTime. CursorMoves and
// DivisionsChanges preserve the checked source timing operations. SlashMarkers
// and note associations record context without deciding slash visibility.
// These DTOs own their nested containers and remain available with reporting
// disabled. Problems records unavailable or disputed interpretations.
//
// A projected chord retains the head's occupied space and each playable
// occurrence's own length. A member longer than the head remains source
// material with an unavailable projection; other playable members survive.
// A short outgoing tie preserves its notation and makes sound reads refuse
// with track.ErrTieGap, rather than extending the short occurrence.
//
// # Source rhythm notation
//
// Times retains source time signatures, alternatives, and senza-misura. TimeAt
// selects declarations by musical position and source order for one staff;
// it never substitutes the executable grid's fallback meter. TupletMarkers and
// BeamMarkers retain each authored occurrence. Tuplets and Beams establish
// only conservative explicit groups, preserving unresolved evidence and reasons.
// Tuplet endpoints, full membership, and formal numerical readings are independent;
// TupletNesting establishes strict containment only for complete compatible groups.
//
// NoteMaterial retains normal-type/dots independently of its earlier Written
// reading, along with stem, head, and ordered head text. Barlines and MultipleRests
// preserve authored boundaries and real source-measure coverage. SlashExcludes
// checks explicit voice names; it does not decide slash applicability. New rhythm
// queries use ErrNotation for invalid addresses and RhythmStatus for missing,
// unavailable, or ambiguous readings. Returned DTOs own their mutable containers;
// concurrent reads and copying the immutable Notation snapshot are safe.
//
// # Source note relations and grace declarations
//
// NoteRelationMarkers preserves each tie, tied, slur, glissando, and slide,
// including raw presence, text, line style, and independent slide defaults.
// NoteRelations returns conservative pairs, local tied, let-ring, and unresolved
// records. Endpoints, Connection, and Membership are independent: a known pair
// does not promise all notes inside a phrase, and tie conditions remain explicit.
// Numbered streams may cross voices, staves, and measures; ambiguous duplicate
// pitches are never paired by an arbitrary chord-slot order. Legacy playback
// stays independent of these source relations.
//
// Fermatas retains individual note and barline shapes and orientations.
// ArpeggiationMarkers and Arpeggiations distinguish rolls from non-arpeggiate
// brackets, grouping only simultaneous explicit markers; unmarked internal
// notes are not inferred. Graces retains each declaration's optional slash,
// percentages, and make-time with its divisions context. Grace retrieves it
// by source-note ID, with a separately established following main note or an
// addressable attachment reason. A time donor does not designate that main note.
//
// These queries accept the same StructureScope as Structure.Occurrences and
// return complete records when any marker matches. ForNote queries select only
// signs authored on that exact note, including individual chord members. Nil
// or unset Notation and invalid addresses return ErrNotation; a valid empty
// selection is not an error. Point queries return false for an existing node
// of another kind or a nonkey marker. All nested DTO data is detached; concurrent
// snapshot reads are safe, including when reporting is disabled.
//
// For example, with a source note ID selected from Notation.Notes:
//
//	relations, err := result.Notation.NoteRelationsForNote(noteID)
//	if err != nil { /* handle an invalid query */ }
//	for _, relation := range relations {
//	    if relation.Connection.Resolution != score.ResolutionResolved {
//	        // Inspect relation.Connection.Reason and the retained Markers.
//	        continue
//	    }
//	    // A non-nil TimeOnly describes a conditional tie, not its execution.
//	}
//
// # Repeat form and performance visits
//
// Notation.Form retains repeat and ending markers, visible and named navigation,
// repeat-display styles, and all nine time-only carriers in each source part.
// A FormPosition separates the retained source point from the effective boundary;
// either can be unavailable independently. Repeat styles refer to written notes,
// without synthesizing copies of their samples.
//
// Notation.Performance calculates a separate immutable route. Explicit positive
// RepeatInput totals can fill missing counts; no implicit two-pass default is
// imposed. The supported simple repeat, volta, D.C., D.S., To Coda, and Fine
// profiles retain a proven prefix when a later choice is unavailable. Steps and
// note visits use exact whole-note time when known, independently of tempo maps
// and seconds. Complete, Order, Timing, Material, and Relations are independent.
//
// Data returns detached routes, evaluated conditions, visit-specific ties, and
// declaration history. Context separates each note visit's source readings from
// encountered declarations and proven applications; it does not merge them into
// a new instrument or tempo state. A false condition retains the written visit.
// Common relates existing steps only when the selected source axes and routes
// agree. Finite limits bound steps, distinct reached carriers, and transitions;
// exhausting a limit never changes the authored or supplied repeat count.
//
// Invalid options return PerformanceError wrapping ErrPerformance. A valid but
// incomplete route returns a Performance with nil error and explicit statuses.
// MustPerformance wraps that operation and panics only on a call error. Nil or
// unset Performance cannot be queried. Snapshot reads and independent calculations
// are safe concurrently; input options must not be mutated during the call.
//
// # Authored text and analytical layers
//
// Notation.AuthoredNotation reads the complete authored layer, including header
// lyric-language declarations, when its part argument is zero. A source part ID
// selects that part without duplicating document defaults. AuthoredDeclaration,
// AuthoredHarmony, AuthoredLyric, and AuthoredBass query exact source identities.
// Each returned field separates its raw presence, normalized value, provenance,
// and reading status. Text parts retain exact Unicode and whitespace; syllables
// concatenate only parts without an intervening elision. Harmony groups retain
// their written root, numeral, or function independently of CompareHarmony.
//
// Figured bass selects the next ordinary source note within its measure, while
// its duration uses its own divisions context. Links establish only the declared
// lyric-word, extension, and other-notation profiles; incomplete, ambiguous, and
// unavailable chains retain all their markers and candidate evidence. Editorial
// levels qualify their exact owners and never disable notes by reference alone.
// Performance.AuthoredForVisit evaluates applicable conditions on an existing
// visit without constructing another route or inferring speech or sound.
//
// Invalid receivers and query addresses return AuthoredError wrapping ErrAuthored;
// a valid source with unresolved meaning returns data and explicit statuses.
// All returned pointers and containers are detached. Repeated and concurrent
// snapshot reads are safe, independent of report collection and executable tracks.
//
// # Authored harmony
//
// Part.Harmonies preserves the MusicXML harmony marks in source order. Each
// mark gives its source address, its musical position when it falls within
// the measure, and a deep copy of its authored MusicXML content. Out-of-bar
// marks receive a conversion entry with their occurrence ordinal.
//
// Result.CompareHarmony compares one mark with the sounds of selected parts
// and voices. It reports the differences and an independent harmony analysis
// even for a mark with no interpretable chord, when the notes have a usable
// pitch frame. The comparison uses musical positions and can run without a
// tempo map.
//
// # Written key signatures
//
// Part.Keys preserves each attributes/key in source order. The change gives
// its source address, exact musical position, scope, and a deep copy of the
// parsed element. Part.KeyAt finds the latest applicable change for a staff.
// A found change with an unavailable signature still applies until the next
// change and has a report loss when reporting is enabled. Key signatures
// keep their written values in both pitch modes.
//
// # Tempo
//
// A tempo change comes from a sound with a tempo greater than 0, in a measure
// or in a direction, and from a direction without such a sound but with an
// exact metronome: one beat unit, with or without dots, and a numeric
// per-minute greater than 0. The tempo of a sound is in quarter notes per
// minute; a metronome also gives the designation of the tempo. A change is
// at the position of its element in the measure, moved by the offset of its
// sound, or of its direction when that offset applies to the sound or the
// direction has no sound with a tempo. A change before the common start is
// moved to position 0 with the conversion ConversionTempoMovedToStart.
//
// All parts share one tempo map with one change per position: the first
// change in the order of the parts, measures and elements gives the tempo,
// and the first exact metronome of that tempo, if any, gives its
// designation. A sound or metronome at that position that does not agree
// with the change is a loss with ReasonOtherTempoSamePosition. A change at a
// position after 0 is a new main tempo. The initial tempo is the change at
// position 0, else the tempo of WithInitialTempo. Without either, the result
// has no tempo map and no score, and the sounds and metronomes of the tempo
// changes are losses with ReasonNoInitialTempo. A sound or metronome with a
// tempo of 0 is a loss with ReasonZeroTempo, a metronome of a metric
// modulation is a loss with ReasonNotYetImported, and any other metronome is
// a loss without a reason.
// The times of the notes in seconds come from Result.Score.
//
// # Pitch mode
//
// WithPitchMode selects the pitches of the parts of transposing instruments.
// With PitchSounding, the default, every pitch that goes to a part is
// recalculated by the transposition in effect: the last transpose before the
// note in score order that applies to its staff (a transpose without number
// applies to all staves, a note without staff is on staff 1). The sounding
// letter follows the diatonic steps and the alteration the chromatic
// semitones of the transposition; the cent offset does not change. A part
// without a transpose element is already at sounding pitch. With
// PitchWritten, the pitches are as in the document.
//
// When a transpose of a part is not applicable, because its chromatic value is
// not an integer, a missing diatonic value leaves the letter undetermined or
// an alteration would change by more than two semitones, no note of that part
// is recalculated: the part stays as written. Part.PitchMode gives the mode in
// which the pitches of each part are actually written. The settings of the
// instrument of a part check the pitch that goes to the part.
//
// The track keeps the resulting pitches. For harmony comparisons, the
// importer also keeps the pitch context of the mark and notes. Every transpose
// is reported as a loss of attributes/transpose, in both modes. The
// loss has the reason ReasonTranspositionNotApplied only in a part that stays
// as written although PitchSounding was asked for. In a concert score, a
// transpose that is not an octave transposition is refused with
// ErrInconsistent.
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
//   - WithInitialTempo: the initial tempo when the document has none at
//     position 0; without it, none.
//   - WithFallbackMeter: the time signature to use when the file has none;
//     without it, none.
//   - WithReport: whether to return report entries. The default is true.
//     Disabling reporting leaves an empty report and preserves validation.
//
// The With functions do not check their values; the import does, in argument
// order, and refuses the first invalid value with ErrInvalidSetting. When a
// setting is given more than once, the last value applies. The zero Option
// sets nothing.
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
// # Source pitch and instrument notation
//
// Notation retains each clef, key, transpose, for-part and octave-shift
// occurrence independently of the track projection. PitchContextForNote uses
// the source note's own staff and musical position; PitchContextAt reads a
// known source staff at a musical point. Selection is distinct from the
// readability of the chosen declaration's payload. NoteMaterial.Accidental
// records the displayed sign without changing the note's authored alter.
//
// ScoreInstruments, NoteInstruments and InstrumentStates expose source
// definitions, references and partial changes. InstrumentAt returns their
// history, with an explicit unsupported composition status. StaffDetails,
// Scordaturas, Frames, TechnicalPositions, Fingerings and Harmonics preserve
// their own fields, presence and owners. They do not infer a physical tuning
// or acoustic harmonic. OctaveShiftSpans pairs supported marker streams but
// always leaves note applicability unavailable, including at a stop boundary.
// All profile reads return independent copies and work with Report disabled.
//
// # Tempo declarations and chosen histories
//
// Tempos and TempoReading expose each retained sound tempo, metronome
// construction and recognized complete tempo word independently of a map.
// Composite units, metric relations and alternative word dictionaries remain
// available even when no exact speed can be established. Snapshot containers
// belong to the caller; changing them does not change the Notation.
//
// SourceTempo chooses the written linear order. Performance.Tempo uses only
// the existing visited route. TempoOptions explicitly selects scope, initial
// tempo, absolute roles and any numerical or gradual-law interpretation.
// Unknown conditions, conflicts and missing roles remain FormStatus values;
// invalid requests return TempoError. Neither calculation changes the legacy
// Result.TempoMap or Score projection. Initial, Main and Current retain their
// separate origins, including across jumps and return commands.
//
// Between, Start and Visit compose known numerical regions and round the
// complete elapsed time once. Projection exposes those regions separately
// from whether one tempomap.Map can represent all boundary phases. An unknown
// earlier interval does not prevent later local elapsed-time calculations.
// TempoTimeline is immutable, has a useful IsSet/Equal on nil or zero values,
// and supports concurrent reads while callers keep their arguments stable.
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
