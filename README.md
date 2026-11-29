# musex

<p align="center">
  <img src="musex-logo-readme.png" alt="musex logo" width="720">
</p>

[![Latest release](https://custom-icon-badges.demolab.com/github/v/release/go-muse/musex?style=flat&logo=tag&label=release)](https://github.com/go-muse/musex/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/go-muse/musex?style=flat&logo=go)](https://github.com/go-muse/musex/blob/main/go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/go-muse/musex.svg)](https://pkg.go.dev/github.com/go-muse/musex)
[![Roadmap](https://go-muse.github.io/musex/roadmap.svg)](ROADMAP.md)
<br>
[![CI](https://img.shields.io/github/actions/workflow/status/go-muse/musex/ci.yml?branch=main&style=flat&logo=github&label=CI)](https://github.com/go-muse/musex/actions/workflows/ci.yml?query=branch%3Amain)
[![coverage](https://go-muse.github.io/musex/coverage.svg)](https://go-muse.github.io/musex/)
[![lint](https://img.shields.io/github/check-runs/go-muse/musex/main?nameFilter=lint&style=flat&logo=go&label=lint)](https://github.com/go-muse/musex/actions/workflows/ci.yml?query=branch%3Amain)
[![govulncheck](https://img.shields.io/github/check-runs/go-muse/musex/main?nameFilter=vulnerabilities&style=flat&logo=go&label=govulncheck)](https://github.com/go-muse/musex/actions/workflows/ci.yml?query=branch%3Amain)
[![MIT License](https://custom-icon-badges.demolab.com/github/license/go-muse/musex?style=flat&logo=law&label=license)](LICENSE)

`musex` is a Go library for representing and working with musical concepts in software. It is intended to provide building blocks for music editors, analyzers, educational tools, and music generators.

> **Early development.** The library is not yet ready for production use. The public API may change before v1.0.

The [Roadmap and package guide](ROADMAP.md) lists the planned packages and links each implemented package to its chapter. For Go types and functions, see the [API reference](https://pkg.go.dev/github.com/go-muse/musex).

## Concept

`musex` keeps what is written apart from how it sounds. A note is a written record: a spelling such as C♯, usually placed in an octave, with a correction in cents that is zero unless given. It holds no musical system and no tuning. It reads them from a set of settings, for example the one an instrument owns, so retuning the instrument changes the sound of the notes bound to it without rewriting them. Time is kept apart in the same way: a note and a chord have no duration, and an event of a voice gives them one.

The packages build on each other in areas. Each area answers one kind of question:

- **Note names and octaves**: what is written. Letters, accidentals, spellings, octaves and their labels, and written pitches.
- **Pitch-class theory**: positions within an octave regardless of spelling. Pitch classes, their sets, set classes, and rows.
- **Musical system, tuning, and settings**: how a spelling becomes a position, a position becomes a frequency, and a record becomes text. An instrument owns one set of settings.
- **Notes and chords**: notes that read their settings, chords of notes that sound together, and MIDI note numbers.
- **Intervals, scales, and modes**: written intervals, mode templates, degrees, modes, scales, mode search, and modal positions.
- **Musical time**: durations and positions in whole notes, tuplets, time signatures, measure grids, tempo, and tempo maps.
- **Voices, parts, and scores**: events, melodic lines, parts written in measures, and ensembles on one timeline.
- **Problem solving**: analyses and choices built on the other areas. Scale choice, tendency and resolution, Hindemith analysis, sonance, and voice leading.

In the diagram an arrow leads from a package to a package that imports it directly. Every package may also use exact fractions and explicit rounding from `common/fraction` and `common/rounding`, and `format/ticks` translates musical time into the units of exchange formats. The diagram leaves these helpers out.

![musex packages grouped by area, with an arrow from each package to the packages that import it directly](guide/concept.excalidraw.svg)

## Definitions

Definitions may differ from conventional ones. Each linked term has a chapter in the package guide.

### Note names and octaves

**[Letter](guide/packages/letter.md)** is one of the seven places in the repeating sequence C D E F G A B. One step up from B reaches C.

**[Alteration](guide/packages/alteration.md)** is the change an accidental makes, counted in sharps: a flat is −1, a double sharp is +2, and +1/2 is half a sharp.

**[Spelling](guide/packages/spelling.md)** is the name of a note: a letter with an alteration. C♯ and D♭ are different spellings.

**[Octave](guide/packages/octave.md)** is a register on an ordered axis of registers that has no musical ends. The octave that contains middle C is the same octave whether it is numbered 4 in ASPN, numbered 3 in Franco-Belgian [numbering](guide/packages/octave/number.md), or called one-line in an English [naming catalog](guide/packages/octave/naming.md).

**[Written pitch](guide/packages/pitch.md)** is a spelling in a positional octave, such as C♯ in octave 4. The octave is the octave of positions that holds the pitch, not the number printed next to the letter: in the traditional system the record B♯3 is B♯ in octave 4. C♯ and D♭ in the same octave are different written pitches.

### Pitch-class theory

**[Pitch class](guide/packages/pitchclass.md)** is a position that repeats in every octave: a number from 0 to N − 1 in a system of N positions. Counting continues around the circle, so in twelve positions the class after 11 is 0.

**[Pitch-class set](guide/packages/pcset.md)** is an unordered collection of distinct pitch classes of one system size. Order and repeats do not matter.

**[Set class](guide/packages/setclass.md)** groups the pitch-class sets that map onto one another under a chosen group of operations: transposition, transposition and inversion, or the full affine group. For twelve positions the [set-class catalog](guide/packages/setclass-catalog.md) gives the Forte and Carter numbers.

**[Pitch-class sequence](guide/packages/pcseq.md)** is a finite ordered list of pitch classes in which position and repeats matter. A **row** contains every class exactly once.

### Musical system, tuning, and settings

**[Musical system](guide/packages/system.md)** is the set of rules that connects spellings to positions. It fixes how many positions an octave has and gives each spelling it admits a pitch class; a spelling can be admissible in one system and not in another. In the traditional system of twelve positions C♯ and D♭ share a pitch class; in the system of nineteen positions they do not. No system is assumed by default.

**[Cent](guide/packages/cents.md)** is one hundredth of an equal-tempered semitone, or 1/1200 of an octave. Cents measure frequency ratios on a logarithmic scale, so multiplying frequencies corresponds to adding cents.

**[Temperament](guide/packages/tuning/temperament.md)** fixes the height of every position of the octave in cents above position 0. It knows no note names and no frequency in hertz.

**[Tuning](guide/packages/tuning.md)** assigns a frequency to every written pitch. It combines four parts: a musical system, a temperament, the pitch class the temperament starts from, and a reference such as A4 at 440 Hz.

**[Frequency](guide/packages/frequency.md)** is a number of hertz. Two frequencies are compared by one explicit criterion: strict equality, or a tolerance in cents, in hertz, or relative to the greater frequency.

**[Notation](guide/packages/notation.md)** turns a spelling or a written pitch into text and reads the text back without losing the letter or its exact alteration. A notation is always chosen explicitly.

**[Settings](guide/packages/settings.md)** is one unchangeable value that joins a musical system, its tuning, and its **designations**: a notation for names and octave marks, an octave numbering, and a catalog of octave names. Replacing a part gives a new set of settings.

**[Instrument](guide/packages/instrument.md)** is the owner of a set of settings. It gives its current set to the notes that read it and replaces the set as a whole, after checking that the new set can stand in for the old one. It also has a name and an optional reference range of pitches.

### Notes and chords

**[Note](guide/packages/note.md)** is a written record, a spelling or a written pitch, with a **correction** in cents and an optional source of settings. The correction moves the sound and leaves the record as it is. A note has no duration and stores no settings: a bound note reads them from its source at each use, and an unbound note is given them for each operation.

**[Chord](guide/packages/chord.md)** is a group of notes that sound together. It keeps the notes in their order of record, repeats included, and has no duration and no harmonic name.

**[MIDI note number](guide/packages/midi.md)** is an integer position from 0 through 127 in the ordinary MIDI map. C4 is 60 and A4 is 69. The number depends on the positional octave, not the register digit: B♯3 and C4 both give 60, while C♭4 and B3 both give 59. Reverse conversion requires an explicit spelling rule; a correction in cents is passed separately and does not change the number.

### Intervals, scales, and modes

**[Interval](guide/packages/interval.md)** is the distance between two spellings, written pitches, or notes as they are written: a direction, a size counted in letters, and a quality such as major or augmented. It is neither a number of semitones nor a frequency ratio: B♯ to C is a diminished second. The **positional size** of an interval is the number of steps it spans in a musical system. English and Russian names of intervals are in `interval/naming`.

**[Mode template](guide/packages/template.md)** is an ordered record of the intervals between neighboring places of a mode. A closed template repeats after an arbitrary cycle; an open template ends after its last place. A template is not a mode and has no tonic, degrees, or musical system. Catalogs give templates codes and English and Russian names.

**[Degree](guide/packages/degree.md)** is an ordinal number with an optional note. It is not tied to a tonic or mode: its number can be formatted and parsed, and circular operations count positions with an explicit cycle count.

**[Mode](guide/packages/mode.md)** is a sequence of numbered degrees described by written intervals. It can be open or repeat after an arbitrary cycle. A mode holds no notes: a starting note gives the notes of its degrees and a scale, and a musical system gives the positional sizes between them.

**[Scale](guide/packages/scale.md)** is a finite ordered list of notes, repeats included. It is built directly or by a mode from a tonic, and is then edited independently of the mode.

**[Search](guide/packages/search.md)** finds mode-and-tonic hypotheses whose degree notes contain or exactly match a set of input notes, by exact spelling or by position. It does not rank the hypotheses by musical likelihood.

**[Modal positions](guide/packages/modal.md)** describe the degrees of a mode through their specific intervals. Relative analysis classifies the interval from the first degree as high, neutral, or low. Absolute analysis of a closed perfect-octave mode counts five quality families from each degree and orders equal-score groups from brightest to darkest.

### Musical time

**[Duration](guide/packages/duration.md)** is how long something lasts, as an exact fraction of a whole note: a quarter is 1/4, a dotted quarter 3/8, and an eighth of a triplet 1/12. A **position** is where something starts, counted in the same units from a chosen origin.

**[Tuplet](guide/packages/tuplet.md)** is a pair n:m: n equal notes sound in the time of m notes of the same written value. A triplet is 3:2.

**[Time signature](guide/packages/meter.md)** says how one full measure is built: its size, the note value its numerator counts, and how those values gather into beats and groups. `3/4`, `C`, and `(3+2+3)/8` are time signatures.

**[Measure grid](guide/packages/measure.md)** is the sequence of bars of a piece from its start: the time signature and length of each bar, an optional pickup, and where each bar begins.

**[Tempo marking](guide/packages/tempo.md)** is a note value, the unit, and a number of units per minute: ♩ = 60. A **[tempo term](guide/packages/tempo/term.md)** is a word such as Largo or Allegro with its place, group, and reference range of beats per minute in a chosen list.

**[Tempo map](guide/packages/tempomap.md)** is an immutable timeline of tempo changes and explicit fermata holds at positions or measure addresses. It distinguishes main and current tempo and converts seconds to and from positions and measures, with one explicitly selected rounding for the complete result.

**[Ticks](guide/packages/format/ticks.md)** are the whole-number units of exchange formats: MIDI ticks, MusicXML divisions, and MEI pulses per quarter. Durations, positions, tempo, and time signatures convert to them and back exactly; any rounding is explicit and happens once.

### Voices, parts, and scores

**[Event](guide/packages/event.md)** is one written element of a voice. It combines a note, chord, or rest with a duration and any ties, fermata, arpeggio, or grace sign.

**[Melodic line](guide/packages/voice.md)** is a voice as a line of the texture: sounds and rests that follow each other in time, with a name and roles. It sounds at most one pitch at a time and knows no measures.

**[Track](guide/packages/track.md)** is a part assigned to one live instrument: parallel voices written in a finite measure grid, with tied sounds, optional seconds, and conversion to and from melodic lines.

**[Score](guide/packages/score.md)** is an immutable ensemble of tracks with one common start and one tempo map, in which every track keeps its own measure grid.

### Problem solving

**[Scale choice](guide/packages/problemsolving/scalechoice.md)** supports a composer's choice of pitch collection: compatible modal readings, common and missing notes, possible continuations, and the consequences of one trial replacement. The caller chooses the scope, comparison, condition, and optional center.

**[Tendency and resolution](problemsolving/tendency/README.md)** answers questions of support, degree role, direction, target, consonance, and two-voice resolution under explicit built-in or finite user rules. Explanations preserve missing context and uncertainty.

**[Hindemith analysis](guide/packages/problemsolving/hindemith.md)** reads dyads, voiced chords, and progressions through Hindemith's harmonic theory: Series II, interval roots, the chord groups I–VI, and harmonic fluctuation. It assumes twelve-tone equal temperament; the result is an analysis under stated rules, not a heard center.

**[Sonance](guide/packages/problemsolving/sonance.md)** scores the interval content of a pitch-class set or of actual pitch pairs under an explicit weight profile, such as Huron's published weights, and exposes every contribution.

**[Voice leading](guide/packages/problemsolving/voiceleading.md)** describes how voices move: the motion of two parts, perfect parallels, crossings and overlaps, the leaps of one voice, the spacing and doublings of a chord, and connections of two chords. Educational norms such as those of Open Music Theory, Fux, or MT21 apply only when chosen explicitly.
## Use Cases

- **Convert between the written model and MIDI note numbers.** Create any of the 128 numbers, inspect its positional octave and class, enumerate the numbers of a positional octave, shift it without overflow, and convert written pitches and notes in a traditional C-layout system. Choose the return spelling explicitly with sharps, flats, or a custom rule, attach zero or a specific correction, and handle missing inputs, unsupported layouts, and out-of-range results as distinct errors.
- **Track positions in a caller-defined cycle.** Create numbered degrees with or without notes, move to neighboring positions or by an arbitrary shift, measure directed and shortest distances, and convert between continuous and normalized numbers while keeping cycle counts explicit.
- **Find modes from a set of notes.** Search an immutable built-in or custom catalog by exact spelling or pitch class, choose containment or full match, inspect every matching degree and compatible tonic spelling, and group hypotheses without treating them as musical recognition or ranking.
- **Analyze modal positions.** Pass a mode directly to `modal.Relative` or `modal.GroupRelative` to inspect its degrees. Use `modal.AnalyzeAbsolute` for quality counts, scores, and dense ranks in one complete analysis; equal scores share a rank. Relative analysis also supports open modes and arbitrary cycles. Use `modal.RelationsFrom`, `modal.RelationTo`, or `modal.RelationTable` for the relations from any degree, and `modal.CompareRelativePositions` or `modal.ComparePositions` to see what changes between two modes.

- **Choose a collection and try a change.** Use `problemsolving/scalechoice` to compare collection groups and readings, filter them by added notes, or branch into a replacement trial with observed-set differences and local written/chromatic motions. Analyses snapshot source contexts and preserve the original material.
- **Write and analyze a melodic line.** Use `voice` to build a monophonic line of sounds and rests with a name and roles, read positions and the element at a moment without measures, get seconds from a tempo map, melodic intervals, the range, the ambitus, and the tessitura against a singing voice or an instrument, and build transpositions, doublings, exact imitations, inversions, and retrogrades.
- **Inspect how parts move together.** Use `problemsolving/voiceleading` to analyze two or more existing lines on independent pairwise grids. Keep the original notes and element boundaries, choose interval-family filters explicitly, and supply nominal order when looking for crossings or overlaps.
- **Check leaps, spacing, and chord connections.** Use `problemsolving/voiceleading` to list the moves of a voice and runs of leaps under a chosen leap definition, apply OMT, Fux, or MT21 melodic norms, classify the spacing of a chord by three definitions, check distances between adjacent voices, read doublings and missing or extra chord members by spelling or by sound, split chord sequences into lines, and describe a connection, check it against the MT21 norm, or list every upper-voice choice toward a target chord under selected conditions.
- **Classify chords and progressions by Hindemith.** Use `problemsolving/hindemith` to read a dyad's Series II position and root, a voiced chord's group, subgroup, bass, and root with its intra-chord evidence, and a progression's harmonic fluctuation. A chord is classified by the lowest note of each pitch class, so higher doublings and the listing order never change the result; groups V and VI report no root in isolation.
- **Score consonance of sets and voicings.** Use `problemsolving/sonance` to score a pitch-class set's interval-class vector or the actual pitch pairs of a voicing under Huron's published weights or a caller-supplied profile, and inspect which intervals drive the value.
- **Write rhythms and import notated material.** Divide written durations into tuplet parts, build tuplet groups with contents and sounding spans, and find the exact rhythmic readings of a sequence of sounding durations under allowed ratios. Read and write ABC and LilyPond tuplet markers, group spellings into a keyboard palette by pitch class, and build scales from names or tokens with a chromatic spelling rule.

### Build a voice event

Given two `note.Note` values `c4` and `e4`, mark the second note of a chord for a tie into the next event. Copy the marks to add a fermata to a new event.

```go
content := event.MustChordContent(chord.MustNew(c4, e4))
written := event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 1))
entry := event.MustNew(content, written, event.Marks{Ties: []int{1}})
marks := entry.MustMarks()
marks.Fermata = true
held := entry.MustWithMarks(marks) // entry retains its original marks.
fmt.Println(held.MustMarks().Fermata) // true
```

To represent a three-measure rest, store the measure count. The caller uses its measure grid to find the corresponding length.

```go
rest := event.MustNew(event.RestContent(), event.MustMeasureDuration(3), event.Marks{})
_, err := rest.Length()
if errors.Is(err, event.ErrNeedsMeasureContext) {
    fmt.Println(rest.MustDuration().MustMeasureCount()) // 3
}
```

### Build a melodic line

Given `note.Note` values `c4`, `d4`, and `e4` bound to standard settings, build a subject, answer it at the fifth after a half rest, and measure its tessitura against the soprano range.

```go
q := voice.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0))
h := voice.MustWrittenDuration(duration.MustNewWritten(duration.Half, 0))
subject := voice.MustNew(
    voice.MustNewSound(c4, q),
    voice.MustNewSound(d4, q),
    voice.MustNewSound(e4, h),
).MustWithName("Subject").MustWithPlacement(voice.Soprano)
for _, m := range subject.MustIntervals() {
    fmt.Println(m.Interval) // M2, then M2
}
answer := subject.MustImitateAfter(interval.PerfectFifth(), h) // a half rest, then G4, A4, B4
fmt.Println(answer.MustThematic(), answer.MustLength())        // imitating 3/2
fmt.Println(answer.MustAt(duration.MustNewPosition(3, 4)))       // 2 true: A4 sounds at 3/4
t := subject.MustTessitura(voice.PlacementReference(voice.Soprano))
fmt.Println(t.Number, t.Kind) // 5/38 low
```

### Analyze voice leading

Given two set `voice.Line` values `bass` and `upper`, declare their nominal
order and choose a system explicitly. Input slots identify the parts; their
names may repeat. A later entry is represented by an initial rest.

```go
a, err := voiceleading.Analyze([]*voice.Line{bass, upper}, voiceleading.Options{
    System: system.Traditional(),
    Order:  voiceleading.LowToHigh,
})
if err != nil {
    return err
}
pair := voiceleading.Pair{First: 0, Second: 1}
v, ok := a.MustVerticalAt(pair, duration.Origin())
if ok && v.Sounding {
    fmt.Println(v.Specific, v.Specific.Size(), v.Chromatic)
}
parallels := a.MustFindParallels(voiceleading.ParallelOptions{
    Perfect: voiceleading.PerfectBoth,
})
for _, t := range parallels {
    fmt.Println(t.From.Start, t.To.Start, t.First, t.Second)
}
assessment := a.MustCheckOMTFirstSpecies(pair)
fmt.Println(assessment.Rule, assessment.Applicable, assessment.Issues, assessment.Violations)
```

Each pair ends at its shorter line and uses only the starts of its own
elements. Rests remain visible and break classified motion. `VerticalAt`
accepts a position inside a segment; `TransitionAt` requires two adjacent
increasing segment starts and otherwise returns `ErrTransition`.

Specific intervals preserve written direction, quality, and full generic size.
Chromatic distances count signed system positions; cents, tuning frequencies,
and performance timing do not change these measurements. `Options{}` is
valid: it leaves nominal order unspecified and reads a common system once per
participating sound element. An explicit system permits unbound notes and
avoids reading their sources. Subsequent source changes do not alter the
measured snapshot.

`FindMotion(MotionDirect)` includes parallel motion. Strict `FindParallels`
requires parallel written movement and equal full perfect sizes: normally P5
or P8, with explicit `Compound` and `Unisons` extensions. `FindConsecutive`
instead matches perfect families regardless of movement or octave extension.
`FindDirect` requires an explicit `AnyOrigin` or `DifferentFamily` choice.
Crossings inspect all pairs; overlaps inspect adjacent nominal parts. Both
require `LowToHigh` and compare positional heights.

The explicit OMT assessment checks consecutive perfect families only. Its
note-against-note scope requires equal original sounding-element starts and
ends. If that scope fails, issues explain the affected verticals and violations
are empty. It does not apply a general stylistic judgment or check every rule
of first-species counterpoint.

Analyses are immutable, safe to copy and read concurrently, and compared with
`Equal`. Every returned slice, including nested crossing and assessment
slices, is independent. For example, changing `a.MustVerticals(pair)[0]`
changes only that returned copy. Returned notes keep their original source
binding; returned systems are borrowed immutable values. Successful empty
collections are non-nil. Invalid inputs return zero results and errors
inspectable with `errors.Is` or contextual `PartError` and `MeasurementError`.
Every fallible operation has a `Must` wrapper that panics with its error.

Leaps in one voice, sonorities and spacing, doublings, decomposition of chord
sequences, and chord connections are described in the
[voice-leading guide](guide/packages/problemsolving/voiceleading.md).
