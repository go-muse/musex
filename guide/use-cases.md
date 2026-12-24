# Use cases

What you can do with `musex` today. Each use case links to the package guide chapters that describe the model; the Go examples of each package are linked from its chapter.

## Notes, pitch, and tuning

- **Spell, parse, and print note names** ([`letter`](packages/letter.md), [`alteration`](packages/alteration.md), [`spelling`](packages/spelling.md), [`notation`](packages/notation.md)). Build a name from one of the seven letters and an exact alteration, move letters in their cyclic order, and read and write names and written pitches in an explicitly chosen built-in or custom notation without losing the written letter, the alteration, or the octave designation.
- **Place written pitches in octaves and a musical system** ([`pitch`](packages/pitch.md), [`octave`](packages/octave.md), [`octave/number`](packages/octave/number.md), [`octave/naming`](packages/octave/naming.md), [`pitchclass`](packages/pitchclass.md), [`system`](packages/system.md)). Write a name in a positional octave, show that octave as a number of a chosen numbering scheme or as a name from a catalog, map pitches to position classes, and use a musical system for positions, steps, equivalence, and written-octave rules.
- **Tune and sound notes** ([`tuning`](packages/tuning.md), [`tuning/temperament`](packages/tuning/temperament.md), [`cents`](packages/cents.md), [`frequency`](packages/frequency.md), [`note`](packages/note.md)). Combine a temperament, the class it is rooted at, and a reference pitch with its frequency to get the exact cent height and the frequency of any written pitch, find a pitch from a frequency, give a note a cent correction that moves only its sound, and compare frequencies by an explicitly chosen criterion.
- **Give an instrument consistent settings and a range** ([`settings`](packages/settings.md), [`instrument`](packages/instrument.md)). Join a musical system, a tuning, and a notation into one compatible set, create an instrument from a ready-made preset, compare pitches with its reference range, including transposing instruments, and retune it after a compatibility check so that the notes bound to it follow.
- **Convert between the written model and MIDI note numbers** ([`midi`](packages/midi.md)). Create any of the 128 numbers, inspect its positional octave and class, enumerate the numbers of a positional octave, shift it without overflow, and convert written pitches and notes in a traditional C-layout system. Choose the return spelling explicitly with sharps, flats, or a custom rule, attach zero or a specific correction, and handle missing inputs, unsupported layouts, and out-of-range results as distinct errors.

## Intervals, chords, and pitch-class sets

- **Name, measure, and move by intervals** ([`interval`](packages/interval.md)). Get the direction, size, and quality of the interval between names, written pitches, or notes; transpose, invert, and add intervals, move along the line of fifths, measure the positional size of an interval in a musical system, and print the short notation and the English and Russian names.
- **Record and edit chords** ([`chord`](packages/chord.md)). Keep the notes of a chord in their order of record with repeats, compare chords by record, change notes in place on an independent copy, join, intersect, and subtract chords, sort their notes, and move all of them by octaves. Harmony is left to the analysis packages below.
- **Analyze pitch-class sets and set classes** ([`pcset`](packages/pcset.md), [`setclass`](packages/setclass.md), [`setclass/catalog`](packages/setclass-catalog.md)). Build sets in any modulus, apply set operations and transformations, read the normal form, interval content, and symmetry, find prime forms and orbits under transposition, inversion, or the affine group, and look up the Forte and Carter entries for twelve positions with their invariants and relations.
- **Work with twelve-tone rows** ([`pcseq`](packages/pcseq.md)). Transform ordered pitch-class sequences, build the row forms and the row matrix, compare row classes, study derivation and combinatoriality, and read and write rows as text.

## Modes and scales

- **Describe and build modes** ([`template`](packages/template.md), [`mode`](packages/mode.md)). Describe closed and open structures by their adjacent intervals with built-in or custom catalogs, build modes from templates, intervals, or note spellings, get the notes and the scale from a tonic and the key signature, find the interval between two degrees, and walk offsets between degree places in a musical system.
- **Track positions in a caller-defined cycle** ([`degree`](packages/degree.md)). Create numbered degrees with or without notes, move to neighboring positions or by an arbitrary shift, measure directed and shortest distances, and convert between continuous and normalized numbers while keeping cycle counts explicit.
- **Build and transform scales** ([`scale`](packages/scale.md), [`system`](packages/system.md)). Build finite note lists from names or tokens with a chromatic spelling rule, traverse them circularly, compare and edit them, transform a melody, expand them over several octaves through a mode, and group spellings into a keyboard palette by pitch class.
- **Find modes from a set of notes** ([`search`](packages/search.md)). Search an immutable built-in or custom catalog by exact spelling or pitch class, choose containment or full match, inspect every matching degree and compatible tonic spelling, and group hypotheses without treating them as musical recognition or ranking.
- **Analyze modal positions** ([`modal`](packages/modal.md)). Pass a mode directly to `modal.Relative` or `modal.GroupRelative` to inspect its degrees. Use `modal.AnalyzeAbsolute` for quality counts, scores, and dense ranks in one complete analysis; equal scores share a rank. Relative analysis also supports open modes and arbitrary cycles. Use `modal.RelationsFrom`, `modal.RelationTo`, or `modal.RelationTable` for the relations from any degree, and `modal.CompareRelativePositions` or `modal.ComparePositions` to see what changes between two modes.

## Musical time

- **Count exact durations and positions** ([`duration`](packages/duration.md), [`common/fraction`](packages/common/fraction.md), [`common/rounding`](packages/common/rounding.md)). Write durations with note values from maxima to 1024th, dots, tuplets, and ties, compute positions from a chosen origin without drift, write a length as one note or as tied notes, and quantize to a grid with one of nine explicitly chosen rounding rules.
- **Write rhythms with tuplets** ([`tuplet`](packages/tuplet.md)). Divide written durations into tuplet parts, build tuplet groups with contents and sounding spans, find the exact rhythmic readings of a sequence of sounding durations under allowed ratios, and read and write ABC and LilyPond tuplet markers.
- **Build time signatures and measure grids** ([`meter`](packages/meter.md), [`measure`](packages/measure.md)). Read and write signatures such as `3/4`, `C`, and `(3+2+3)/8` and inspect their units, beats, groupings, kinds, and strong beats. Build a grid with a pickup, meter changes, and irregular bars, find where a bar starts and which bar and beat a moment falls on, split a long duration at bar lines, and insert or delete bars.
- **Turn music into seconds** ([`tempo`](packages/tempo.md), [`tempo/term`](packages/tempo/term.md), [`tempomap`](packages/tempomap.md)). Convert durations to exact seconds at a constant tempo marking, change the unit or perform a metric modulation, find the tempo terms such as Allegro that fit a number of beats, and build a tempo map with gradual changes, a tempo, Tempo I, and fermata holds that converts positions and measures to seconds and back with one explicitly chosen rounding.
- **Exchange time with MIDI, MusicXML, and MEI** ([`format/ticks`](packages/format/ticks.md)). Convert durations, positions, measure addresses, tempo maps, and time signatures to MIDI ticks, MusicXML divisions, and MEI pulses and back exactly, and convert clock time to SMPTE frames and MIDI clocks with explicit and correct rounding.

## Lines, parts, and scores

- **Write the elements of a voice** ([`event`](packages/event.md)). Combine a note, a chord, or a rest with a written or exact duration, write rests in measures, and add ties, fermatas, arpeggios, and grace signs.
- **Write and analyze a melodic line** ([`voice`](packages/voice.md)). Build a monophonic line of sounds and rests with a name and roles, read positions and the element at a moment without measures, get seconds from a tempo map, melodic intervals, the range, the ambitus, and the tessitura against a singing voice or an instrument, and build transpositions, doublings, exact imitations, inversions, and retrogrades.
- **Write a part in measures** ([`track`](packages/track.md)). Assign a part to an instrument, write parallel voices in a finite measure grid with atomic edits, read the entries of a bar and the tied sounds, lay out a sequence across bar lines with ties, pack and unpack bar rests, rebar or quantize a voice, get seconds with fermata holds from a measured clock, and convert voices to and from melodic lines.
- **Import a MusicXML file** ([`format/musicxml`](packages/format/musicxml.md)). Read a score-partwise or score-timewise document, a `.musicxml` or `.mxl` stream, or a file into tracks with their instruments, voices, measures, ties, grace notes, fermatas, and sounding or written pitches, build one tempo map and a score from its tempo marks, and inspect a report of every element that was lost or converted, by element, reason, and place.
- **Analyze sounding verticals from MusicXML** ([runnable example](../examples/harmony-verticals/README.md)). Find the notes and their written source addresses at two positions, analyze the dyads with Hindemith's Series II, and compare the results with an equivalent score built in Go.
- **Combine parts into a score** ([`score`](packages/score.md)). Put tracks on one timeline with one tempo map, read what is written and what sounds at a moment across the parts, get shared seconds, change the meter in every part at once with addressed conflicts, and find the common barlines of polymetric parts.

## Problem solving

### Modal organization

- **Choose a collection and try a change** ([`problemsolving/modal/scalechoice`](packages/problemsolving/modal/scalechoice.md)). Compare collection groups and readings, filter them by added notes, or branch into a replacement trial with observed-set differences and local written/chromatic motions. Analyses snapshot source contexts and preserve the original material.
- **Ask where a degree tends and how two voices resolve** ([`problemsolving/modal/tendency`](packages/problemsolving/modal/tendency.md)). Choose a built-in or a user scheme explicitly to read supports, degree labels, tendencies, and preferred goals, classify an interval under one of seven consonance tables, resolve two voices of a mode or a specific interval, check a proposed move, filter the answers, and compare the same question under several schemes. Missing context and uncertainty stay visible instead of being guessed.

### Polyphony

- **Inspect how parts move together** ([`problemsolving/polyphony/voiceleading`](packages/problemsolving/polyphony/voiceleading.md)). Analyze two or more existing lines on independent pairwise grids. Keep the original notes and element boundaries, choose interval-family filters explicitly, and supply nominal order when looking for crossings or overlaps.
- **Check leaps, spacing, and chord connections** ([`problemsolving/polyphony/voiceleading`](packages/problemsolving/polyphony/voiceleading.md)). List the moves of a voice and runs of leaps under a chosen leap definition, apply OMT, Fux, or MT21 melodic norms, classify the spacing of a chord by three definitions, check distances between adjacent voices, read doublings and missing or extra chord members by spelling or by sound, split chord sequences into lines, and describe a connection, check it against the MT21 norm, or list every upper-voice choice toward a target chord under selected conditions.

### Sonority analysis

- **Classify chords and progressions by Hindemith** ([`problemsolving/sonority/hindemith`](packages/problemsolving/sonority/hindemith.md)). Read a dyad's Series II position and root, a voiced chord's group, subgroup, bass, and root with its intra-chord evidence, and a progression's harmonic fluctuation. A chord is classified by the lowest note of each pitch class, so higher doublings and the listing order never change the result; groups V and VI report no root in isolation.
- **Score consonance of sets and voicings** ([`problemsolving/sonority/sonance`](packages/problemsolving/sonority/sonance.md)). Score a pitch-class set's interval-class vector or the actual pitch pairs of a voicing under Huron's published weights or a caller-supplied profile, and inspect which intervals drive the value.

<a id="problemsolving-import-migration"></a>

### Problem-solving import migration

Update each import using the table below. The five packages moved intact: package names, exported symbols, behavior, errors, ordering, ownership, and concurrency guarantees remain the same. The old locations have no compatibility packages. The three area directories provide no Go API. The top-level `modal` and `search` packages remain in place.

Paths below are relative to `github.com/go-muse/musex/`.

| Previous import | Current import |
|---|---|
| `problemsolving/scalechoice` | `problemsolving/modal/scalechoice` |
| `problemsolving/tendency` | `problemsolving/modal/tendency` |
| `problemsolving/voiceleading` | `problemsolving/polyphony/voiceleading` |
| `problemsolving/hindemith` | `problemsolving/sonority/hindemith` |
| `problemsolving/sonance` | `problemsolving/sonority/sonance` |
