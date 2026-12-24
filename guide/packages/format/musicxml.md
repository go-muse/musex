# Importing MusicXML

MusicXML is the common exchange format of notation programs. The musicxml package reads a MusicXML document into the library: every part of the file becomes a [track](../track.md) with its instrument, measures, and voices, the tempo of all parts becomes one [tempo map](../tempomap.md), and a [score](../score.md) holds the parts on that common timeline. A file always contains more than the library keeps, such as layout, lyrics, and dynamics, so every import also returns a report of what was not transferred and what was transferred in another form. An import either succeeds completely or is refused with a typed error; there is no partial result.

```go
start := tempo.MustNewQuarter(fraction.MustNew(96, 1))
res, err := musicxml.ImportFile("quartet.musicxml", musicxml.WithInitialTempo(start))
if err != nil {
	if e, ok := errors.AsType[*musicxml.Error](err); ok && e.Place.Level == musicxml.LevelMeasure {
		log.Fatalf("refused at bar %d: %v", e.Place.Bar, err)
	}
	log.Fatal(err)
}
for _, p := range res.Parts {
	fmt.Println(p.File.Name, len(p.Measures), "bars", p.PitchMode)
}
for _, e := range res.Report.ByKind(musicxml.EntryLoss) {
	fmt.Println(e.Element, e.Reason, e.Place.Level, e.Place.PartID)
}
```

## Input

A document can come in four forms: already parsed by [go-muse/musicxml](https://github.com/go-muse/musicxml), as an uncompressed `.musicxml` stream, as a compressed `.mxl` stream, or as a file path, where the extension `.mxl` in any letter case means a compressed file. Both kinds of MusicXML score are read: score-partwise, written part by part, and score-timewise, written measure by measure. Equivalent scores have the same executable projection while their source paths remain distinct. An Opus collection, including an empty one, returns Input and a non-nil Report without Notation, parts, a score, or a tempo map. The package never reads XML itself: parsing belongs to go-muse/musicxml, whose package is also named musicxml and is usually imported as `gomusicxml`.

### Exact source facts

Every success includes `Result.Input`, an immutable snapshot with independently
editable getter results. `Fields` and `Field` expose canonical entry/path
addresses, decoded text or exact rational numbers, source spelling when known,
presence, occurrence origin, and effective defaults. XML and MXL numbers are
bound before model copies and remain exact in musical arithmetic and deferred
readers. The existing raw MusicXML DTOs retain their generated numeric types.
A supplied model records its current values; its earlier XML spelling cannot be
recovered.

`Checks` keeps independent source inspection, assessed loading, model validation,
conversion, and projection evidence. `Fidelity` distinguishes preservation,
transformation, limitations, and unavailable or inapplicable interpretation.
An incomplete report does not prove validity. `WithReport(false)` leaves this
snapshot and exact musical state available. An import refusal may retain a
partial snapshot in `Error.Input`, with the implicated `Field`, `Reason`,
`Limit`, and related addresses.

For MXL, `RootFiles` preserves declaration order and `Resources` returns ordinary
non-primary resource bytes. The first declared rootfile is mandatory; the
adapter does not fall back to another rendition. `Links` distinguishes local,
missing, invalid, external, and unresolved targets without external fetching.
Local `part-link` paths resolve from the ZIP root.

## What becomes a track

Each part of the part-list that has measures in the file becomes one part of the result, in the order of the part-list. It carries its track, its name and abbreviation from the file, the pitch mode actually used, and the source of every voice and every bar, so a program can find the file's measure number for any bar of the track. The instrument of a part comes from a rule that the caller may set; by default every part gets a new instance of its own.

The import keeps the basis of the notation: measures with their time signatures and changes, pickups and bars longer or shorter than their time signature, voices and the positions of their events, notes, chords, rests, and whole-bar rests, written durations with dots and tuplets, and the exact values behind them. Voice numbers of the file become voices of the track. Notes without a voice number form their own voices by layer.

The marks of events are transferred too. A tie joins a note to the first free note of the same written pitch in the next main event of its voice, not a grace note, when that event starts where the note ends, also across a barline. A grace note becomes an event of length zero before its main note. Fermatas mark their events or the barline after a bar, an arpeggio marks its chord, and a multiple rest becomes one rest over all its measures in each voice that rests through them. A mark that the library cannot place where the document writes it is reported with a reason, and never refuses the import.

## Authored harmony

`Part.Harmonies` contains every MusicXML `harmony` mark in source order,
including hidden and alternative marks. A mark gives its one-based address,
exact musical position and an independent copy of the modeled MusicXML data.
Marks outside their local bar retain their addresses and source, with an
unset position and a report entry describing the placement conversion.

```go
id := imported.Parts[0].Harmonies[0].ID()
comparison, err := imported.CompareHarmony(id, musicxml.HarmonySelection{Part: 1})
if err != nil {
    return err
}
fmt.Println(comparison.Status, comparison.BassMismatch)
```

An empty selection includes all parts and voices. Comparison uses the sounds
at the mark, including tied notes, and works without a tempo map. It returns
the author's expected members, missing and extra tones, bass differences,
and the independent [harmony analysis](../harmony.md). Status is `exact`,
`compatible`, `different`, or `unavailable`. An unavailable comparison
carries a reason such as `no-mark`, `unknown-position`, or `pitch-frame`.
The original source keeps its written spelling in both pitch modes.

## Written key signatures

`Part.Keys` contains every written key change in source order. Each change
has a one-based `KeyID`, a source `Place`, an exact musical position in whole
notes, and an independent `Source()` copy. `Place.Staff == 0` means the
change applies to the whole part. `KeyAt` selects the latest change that
applies to the given staff. At equal positions, the last one written in the
document applies.

```go
key, found, err := imported.Parts[0].KeyAt(2, pos)
if err != nil {
    return err
}
if found {
    sig, known := key.Signature()
    switch {
    case !known:
        fmt.Println(key.ID(), "signature unavailable")
    case sig.Fifths != nil:
        fmt.Println(key.ID(), *sig.Fifths, "fifths")
    default:
        fmt.Println(key.ID(), sig.Signs)
    }
}
```

`found == false` means no key change applies yet, while an unavailable
signature has a known source and takes effect until the next applicable
change. A known signature can explicitly contain no signs. Traditional
signatures expose the number of fifths and optional mode and cancellation
values. Nontraditional signatures expose each step, exact alteration in
semitones, and optional accidental. Both forms can carry key octaves.

Key signatures keep their written values in both pitch modes and remain
available for lookup without a score or tempo map. Supply the tonal context
for chord analysis separately. [Chord degrees](../harmony.md#chord-degrees-in-a-tonal-context)

## Source pitch, instruments, and string notation

`Result.Notation` also retains the source declarations independently of their
track projection. `Clefs`, `Keys`, and `Transposes` enumerate declarations;
`PitchContextForNote` selects the clef, key, and transpose at a source note's
own staff and musical position. `PitchContextAt` accepts a known source part,
staff, measure, and whole-note offset. A resolved selection identifies its
source occurrence; the declaration separately reports whether its local
values can be interpreted. Optional fields preserve absence versus explicit
`no`, zero, or a default value.

```go
context, err := imported.Notation.PitchContextForNote(sourceNote)
if err != nil {
    return err
}
if context.Clef.Status.Resolution == score.ResolutionResolved {
    clef, err := imported.Notation.Clef(context.Clef.Node)
    if err != nil {
        return err
    }
    fmt.Println(clef.Values.Sign, clef.Values.Line)
}
```

The accidental on `NoteMaterial` is the displayed sign; it does not change
the authored pitch alteration. `ForParts` preserves extracted-part declarations.
`OctaveShifts` preserves all markers, and `OctaveShiftSpans` pairs supported
streams. Its applicability status remains unavailable even for paired ends:
the pair does not establish which notes sound an octave away.

`ScoreInstruments`, `NoteInstruments`, and `InstrumentStates` distinguish
source instrument definitions, note references, initial MIDI assignments,
and subsequent changes. `InstrumentAt` returns the addressed history and
unplaced or unresolved declarations. It does not merge partial assignments
into an effective MIDI device state.

`StaffDetails`, `Scordaturas`, `Frames`, `TechnicalPositions`, `Fingerings`,
and `Harmonics` retain local string notation and explicit harmonic roles.
Staff-tuning lines and string numbers remain distinct. Capo describes the
stated open tuning; no physical fret or retuning calculator is inferred.
All returned DTOs are detached copies. These reads remain available with
reporting disabled and without a tempo map.

## Repeat form and performance visits

`Notation.Form(partID)` preserves the written repeat/ending markers, visible
segno/coda signs, named navigation, measure-repeat/beat-repeat display styles,
and all nine `time-only` carriers. Use source part IDs from the structure or
`PartProjections`; the form also exists for source parts without a track.
`Position.Source` and `Position.Boundary` are independent optional readings.
A left barline after musical data, including `attributes`, has a retained source
point but a conflicting effective position. Display styles describe written
material; they never add copies of a missing sample.

`Performance` calculates an independent immutable route. The source tracks,
score, note identities, and notation are preserved. For example, to supply a
count that the source omits:

```go
form, err := imported.Notation.Form(partID)
if err != nil {
    return err
}
var inputs []musicxml.RepeatInput
for _, repeat := range form.Repeats {
    if repeat.Direction == "backward" && repeat.Times == nil {
        total := uint64(3) // The caller's interpretation, not a MusicXML default.
        inputs = append(inputs, musicxml.RepeatInput{Backward: repeat.Node, Total: &total})
    }
}
performance, err := imported.Notation.Performance(musicxml.PerformanceOptions{
    Parts: []score.StructureID{partID},
    Repeats: inputs,
})
if err != nil {
    return err
}
data, err := performance.Data()
if err != nil {
    return err
}
for _, part := range data.Parts {
    fmt.Println(part.Complete, part.Order.Reason, part.Duration)
}
```

A supplied count does not establish missing or ambiguous boundaries. Explicit
inputs may fill missing simple-repeat boundaries, but cannot override a
contradicting source value. Simple repeats, adjacent voltas with a known count,
and simple D.C./D.S./To Coda/Fine profiles are calculated where their prerequisites
are proven. Nested or conflicting forms retain their source and proven prefix
with an addressable reason. Missing `times` never silently means two passes.

Each `NoteVisit` has its own ID, source occurrence, projections, local pass
predicate, and exact whole-note time when known. Inactive and unknown conditions
retain visits; they do not shorten the source interval. `EvaluatePass` tests one
carrier at an explicitly supplied positive pass without asserting that it was
visited. `PerformanceTie` connects particular visits, independently of legacy
track ties. `Context(visitID)` separates source pitch/instrument readings,
encountered history, and proven individual applications; full state composition
and new tempo semantics remain unavailable.

`Complete`, `Order`, `Timing`, `Material`, and `Relations` describe independent
properties. An incomplete route is a successful query with explicit statuses,
while invalid options return `ErrPerformance` through `*PerformanceError`.
Zero limits select 10,000 steps, 100,000 distinct carrier visits, and 20,000
transitions, shared across selected parts. A whole step and its visits are
issued atomically; a resource limit leaves a proven prefix and preserves the
chosen count. `Common` maps existing steps only after source axes and routes
agree; matching measure labels alone are insufficient. Returned DTOs are detached,
and concurrent reads or independent calculations over one snapshot are safe.

## Pitch

Transposing instruments are written at a different pitch than they sound. By default, every pitch is recalculated to sounding pitch by the transposition in effect for its staff; the written pitch can be kept instead. A part whose transposition cannot be applied exactly stays as written, and its part says so. Quarter tones and other fractional alterations become cent offsets by default, or fractional alterations when the caller asks for them. The settings of the instrument of a part check every pitch that goes to it.

## Tempo and the score

A tempo change comes from a sound with a tempo or from a metronome mark that gives one beat unit and a number per minute. Its position follows the offset of the element, and a change written before the common start moves to the start. All parts share one tempo map with one change per position: the first change at a position decides its tempo, and the first metronome of that tempo, if any, decides its designation, such as a dotted quarter at 60. Metric modulations are not imported yet.

The initial tempo is the tempo at position zero, or the tempo given by the caller when the document has none there. Without either, the result has no tempo map and no score, because time in seconds cannot be known; the tracks are still complete. With a tempo map, the score gives seconds and vertical slices across all parts.

## The report

The report is an ordered list of entries. A loss names content of the document that is not transferred, and a conversion names content transferred in another form, such as a bar longer than its time signature or a fermata of an unusual shape. Every entry names the element, such as `direction-type/dynamics`, a reason or a conversion when there is one, and its place: the header, a part, or a measure with the bar of the track, the position in that bar, the voice, and the staff. A loss of part of an element also names the attributes and child elements that were not transferred. Layout is not reported. Entries can be selected by kind, element, conversion, part, header, and reason, and counted per element, so a program can decide whether an import is good enough for its purpose.

An unavailable signature adds one `attributes/key` loss. `Entry.KeyOrdinal`
identifies that key when multiple keys share the same position and staff.
`WithReport(false)` leaves `Result.Report` non-nil and empty. The importer
still validates the document and keeps the same key changes.

## Settings, errors, and concurrency

All settings are optional. They control the pitch mode, microtone mode,
instrument rule, initial tempo, fallback time signature, and report entries.
The import checks them and refuses the first invalid one.

Every refusal is a `*musicxml.Error` whose kind is exactly one of twelve error values: no document, a document not read, an unsupported kind, an inconsistent document, a missing time signature, overlapping events in a voice, an instrument not obtained, a note not admitted by the instrument, a value out of range, content rejected by a library package, and an invalid setting. The twelfth, not implemented, is kept only for compatibility and is no longer returned. A refusal names its place in the document where there is one, and keeps the original error as its cause when there is one.

The package has no mutable global state. Imports may run concurrently, also of one parsed document while nobody changes it, and each returns new values that belong to the caller.

[Package reference](https://pkg.go.dev/github.com/go-muse/musex/format/musicxml) · [Go examples](../../../format/musicxml/example_test.go) · [Roadmap](../../../ROADMAP.md)
