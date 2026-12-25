# musex

<p align="center">
  <img src="musex-logo-readme.png" alt="musex logo" width="720">
</p>

[![Latest release](https://custom-icon-badges.demolab.com/github/v/release/go-muse/musex?style=flat&logo=tag&label=release)](https://github.com/go-muse/musex/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/go-muse/musex?style=flat&logo=go)](https://github.com/go-muse/musex/blob/main/go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/go-muse/musex.svg)](https://pkg.go.dev/github.com/go-muse/musex)
[![Roadmap](https://go-muse.github.io/musex/roadmap.svg)](ROADMAP.md)
[![Package map](https://custom-icon-badges.demolab.com/badge/package%20map-all%20packages-4f46e5?style=flat&logo=workflow&logoColor=white)](https://raw.githubusercontent.com/go-muse/musex/main/guide/package-map.excalidraw.svg)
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

Notes sound together as chords and are measured by intervals. Intervals describe a mode, and a mode built from a tonic gives a scale. An event gives a note, a chord, or a rest a duration; events form voices, voices are written in measures as tracks, and tracks play together as a score with one tempo map. Problem-solving packages analyze and choose on top of all this.

![musex concepts: pitch, harmony and melody, voices and scores, musical time, and problem solving, with an arrow from each concept to the concepts built on it](guide/concept.excalidraw.svg)

The diagram shows only the main ideas. The [package map](guide/package-map.excalidraw.svg) shows every package and its direct imports, and the [use cases](guide/use-cases.md) show what the library can do today.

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

**[MusicXML import](guide/packages/format/musicxml.md)** reads a MusicXML or compressed MXL file into tracks, one common tempo map, and a score, with a report of everything that was not transferred or was transferred in another form. Source form and a separate bounded performance route preserve repeats, endings, navigation, and conditions without expanding the imported tracks.

### Problem solving

The five packages are grouped by problem area. See the [import migration guide](guide/use-cases.md#problemsolving-import-migration) when updating existing imports.

#### Modal organization

**[Scale choice](guide/packages/problemsolving/modal/scalechoice.md)** supports a composer's choice of pitch collection: compatible modal readings, common and missing notes, possible continuations, and the consequences of one trial replacement. The caller chooses the scope, comparison, condition, and optional center. `AnalyzeSections` applies the same analysis to caller-defined score sections and selected parts or voices, retaining sustained notes and their original addresses. A valid row with no selected sounds has an unset analysis. Prepare written or sounding pitches before analysis; for MusicXML, check each imported part's reported pitch mode and any fallback.

**[Tendency and resolution](guide/packages/problemsolving/modal/tendency.md)** answers questions of support, degree role, direction, target, consonance, and two-voice resolution under explicit built-in or finite user rules. Explanations preserve missing context and uncertainty.

#### Polyphony

**[Voice leading](guide/packages/problemsolving/polyphony/voiceleading.md)** describes how voices move: the motion of two parts, perfect parallels, crossings and overlaps, the leaps of one voice, the spacing and doublings of a chord, and connections of two chords. Educational norms such as those of Open Music Theory, Fux, or MT21 apply only when chosen explicitly.

#### Sonority analysis

**[Hindemith analysis](guide/packages/problemsolving/sonority/hindemith.md)** reads dyads, voiced chords, and progressions through Hindemith's harmonic theory: Series II, interval roots, the chord groups I–VI, and harmonic fluctuation. It assumes twelve-tone equal temperament; the result is an analysis under stated rules, not a heard center.

**[Sonance](guide/packages/problemsolving/sonority/sonance.md)** scores the interval content of a pitch-class set or of actual pitch pairs under an explicit weight profile, such as Huron's published weights, and exposes every contribution.
