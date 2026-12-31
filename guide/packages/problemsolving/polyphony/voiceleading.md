# Voice leading

`problemsolving/polyphony/voiceleading` describes how voices move: two or more existing
melodic lines against each other, the leaps of one voice, the spacing and
doublings of a chord, and the connection of two chords. It never changes the
music, never names a chord's root, quality, inversion, or function, and does
not judge artistic quality. Every educational norm is selected explicitly and
names its rule and source; without a norm a result is only a description.

In the examples below `sys` is `system.Traditional()`, notes such as `c3` or
`e4` are `note.Note` values with an octave, and `quarter` is a
`voice.Duration`.

## Find the original score notes

Pass at least two distinct `ScoreVoice` values to `AnalyzeScore` in the
order you want to analyze. A slot identifies both a score part and a
track voice. Reusing the same track in two parts is valid. For a single
voice use `NewScoreMelody`.

```go
voices := []voiceleading.ScoreVoice{
    {Part: bassID, Voice: lowerID},
    {Part: trebleID, Voice: upperID},
}
a := voiceleading.MustAnalyzeScore(piece, voices, track.Exact,
    voiceleading.Options{System: sys, Order: voiceleading.LowToHigh})
for _, t := range a.MustFindParallels(voiceleading.ParallelOptions{
    Perfect: voiceleading.PerfectFifths,
}) {
    for _, v := range []voiceleading.Vertical{t.From, t.To} {
        lower, upper := a.MustVerticalSources(v)
        fmt.Println(v.Start, lower.Sound.Parts, upper.Sound.Parts)
    }
}
```

The [complete example](../../../../examples/problemsolving/score-findings/main.go)
finds C4–G4 moving to D4–A4. The first C4 spans two written quarters.
Four sounds lead to five note occurrences. Each `score.Sound` has the
part ID, the full sounding interval and a fresh list of occurrences.
Each occurrence identifies the voice, bar, event index and note index.
The indices refer to this version of the score. A new attack on the
same pitch has its own occurrence.

| Finding | How to resolve it |
| --- | --- |
| Transition, overlap, or first-species violation | Pass each endpoint to `a.VerticalSources`. Keep the rule and reason from the original assessment. |
| Crossing or scope issue | Resolve each affected vertical. A silent slot gives a zero `score.Sound`. |
| Leap or melody violation | Call `m.Source(move.From)` and `m.Source(move.To)` on the selected melody. For a rule involving the next move, resolve that move too. |
| Doubling or distance in a part sonority | Use the sounding-slot mapping from `moment.Voices.Parts()`, then call `a.Source(slot, moment.Elements[slot])`. A missing tone has no note to locate. |

`Source` reports `found=false` for rests and gaps. `track.Exact` rejects
grace events. `track.PrincipalOnly` skips them and preserves the original
event indices. Both modes require a monophonic record. Ties with numeric
durations use their total length, retaining every original address.
Written time is independent of performance repeats.

Plain line analyses return `ErrNoScore` on source lookup. A record that
does not match the selected slot yields `ErrSourceMismatch`. Matching
uses musical data, so equal records from different snapshots resolve in
the receiving snapshot. Keep the score and the analysis together.
`Equal` compares the music independently of the addresses.

## Lines against each other

`Analyze` builds an immutable snapshot over every pair of `voice.Line` inputs.
Each pair has its own grid of element starts and ends at the shorter line.
Verticals keep the written interval with its direction and full size, the
signed chromatic distance in positions of the system, and the original
elements; transitions classify motion. The searches find motion kinds, strict
perfect parallels, consecutive perfect families, direct arrivals, crossings,
and overlaps; crossings and overlaps require the `LowToHigh` order.
`CheckOMTFirstSpecies` explicitly checks one Open Music Theory first-species
rule for one pair.

Given two set `voice.Line` values `bass` and `upper`, declare their nominal
order and choose a system explicitly. Input slots identify the parts; their
names may repeat. A later entry is represented by an initial rest.

```go
a, err := voiceleading.Analyze([]*voice.Line{bass, upper}, voiceleading.Options{
    System: sys,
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

## Leaps in one voice

`NewMelody(line, sys)` measures one line; `Analysis.Melody(part)` measures a
part of an analysis in the system of the analysis, without reading sources.
`Moves()` lists every move between two consecutive sounds: both elements,
the written interval with its direction, the chromatic distance, and
`ThroughRest` for a move across a rest. A perfect unison is a repeat, a second
of any quality is a step, and a leap depends on the definition: from a third
(`LeapFromThird`, Wikipedia) or from a fourth (`LeapFromFourth`, Alekseev and
Myasoedov).

```go
m := voiceleading.MustNewMelody(line, sys) // C4 E4 G4 C5 B4
for _, mv := range m.MustMoves() {
    fmt.Println(mv.Interval, mv.Chromatic, mv.IsLeap(voiceleading.LeapFromThird))
}
// M3 4 true, m3 3 true, P4 5 true, -m2 -1 false
fmt.Println(m.MustLeapRuns(voiceleading.LeapFromThird, 2))  // [{0 2}]
fmt.Println(m.MustLeapRuns(voiceleading.LeapFromFourth, 2)) // []
```

`LeapRuns` reports maximal runs of leaps inside a fragment; a rest breaks a
run, and nested parts of a run are not reported. `Check` applies one melodic
norm to every move that is not through a rest:

| Rule | Requirement |
|---|---|
| `OMTLeapRecovery` | after a fourth or wider, a step in the opposite direction in the same fragment; the last leap is reported with `end-of-line` or `rest-follows` |
| `OMTMelodicIntervals` | no augmented, diminished, seventh, sixth other than an ascending minor sixth, or wider than an octave |
| `FuxAllowedMotions` | only P1, P4, P5, P8, minor and major seconds and thirds, and an ascending minor sixth followed by downward motion |
| `MT21ChoraleMelody` | no augmented intervals; after a leap wider than a fourth or a diminished interval, the next move changes direction |

```go
a := voiceleading.MustNewMelody(cab, sys).MustCheck(voiceleading.OMTLeapRecovery) // C4 A4 B4
fmt.Println(a.Rule, a.Violations[0].Index, a.Violations[0].Reasons)
// omt-leap-recovery 0 [no-step-back]
```

## Sonorities and spacing

`NewSonority(chord, sys)` names the notes of a `chord.Chord` by voice from the
bass upward in the order of record; the notes are never sorted. The sonorities
of all parts of an analysis come from `Analysis.Sonorities` and `SonorityAt`:
one per element start of any part before the joint end of all parts, with the
element of every part and the sounding voices in input-slot order.
`Analysis.Connections` and `ConnectionAt` connect adjacent moments in which
every part sounds.

`Spacing()` gives the intervals between adjacent voices, the span from the
bass to the top voice, and whether the span stays within a perfect octave by
writing: B♯3 to C5 is a diminished ninth of 12 positions, not within the
octave. `ClassifySpacing` applies one definition; a fourth or narrower is
narrow and a fifth or wider is wide.

| Sonority | `SpacingME` | `SpacingAM` | `SpacingOMT` |
|---|---|---|---|
| C3 E4 G4 C5 | close | mixed | omt-open |
| C4 E4 G4 C5 | close | close | omt-closed |
| C3 C4 G4 E5 | open | open | omt-open |
| C4 E4 G4 | voice-count | close | omt-closed |

`SpacingME` considers tenor-alto and alto-soprano of exactly four voices,
`SpacingAM` every adjacent pair including the bass, and `SpacingOMT` the span.
Crossed voices, a wrong number of voices, and silent parts make a definition
inapplicable; that is a result with a reason, not an error.

`CheckDistances` applies `DistanceOMTSATB`, `DistanceMT21SATB`,
`DistanceOMTFirstSpecies`, or the composer's limits with `DistanceCustom`.
A pair exceeds a limit when its size is larger, or the size is equal and the
quality larger: P8 does not exceed P8, an augmented octave or a diminished
ninth does.

```go
s := voiceleading.MustNewSonority(chord.MustNew(c3, g3, c4, e5), sys)
d := s.MustCheckDistances(voiceleading.DistanceNorm{Rule: voiceleading.DistanceOMTSATB})
fmt.Println(d.Violations[0].Pair.Interval) // M10, soprano-alto
```

## Doublings and chord members

`Doublings(reading, expected)` lists the tone classes of the voices, the voices
that take each class, and the kind of doubling: unison, octave, or both.
`BySpelling` reads written names, so C and B♯ differ; `BySound` reads the
pitch class in the system, so they coincide in the traditional system. With
an expected chord, the result adds missing and extra classes and whether the
chord is complete; octaves of the expected notes are ignored.

```go
s := voiceleading.MustNewSonority(chord.MustNew(c3, c4, e4, c5), sys)
d := s.MustDoublings(voiceleading.BySpelling, chord.MustNew(cName, eName, gName))
// C is taken by voices 0, 1, 3 (octave); G is missing; the bass is doubled.
fmt.Println(d.BassDoubled, d.Missing[0].Name, d.Complete) // true G false
```

Norms of doubling by harmonic function, such as the leading tone, need a
harmonic and tonal analysis and are not part of this package.

## Decomposing chords into lines

`Decompose` turns a sequence of `Simultaneity` values (a chord and a duration;
an empty chord is a rest in every voice) into lines from the bass upward: the
k-th line takes the k-th lowest note of every chord. It assumes that voices do
not cross and marks every chord where two voices have equal positions, since
membership does not follow from the notes there. Every chord attacks anew.
`DecomposeInOrder` keeps the order of record instead and needs no system.

```go
dec := voiceleading.MustDecompose([]voiceleading.Simultaneity{
    {Notes: chord.MustNew(c3, e4, g4, c5), Duration: quarter},
    {Notes: chord.MustNew(g2, d4, g4, b4), Duration: quarter},
}, sys)
// Bass C3 G2, tenor E4 D4, alto G4 G4, soprano C5 B4.
fifths := voiceleading.MustAnalyze(dec.Lines, voiceleading.Options{
    System: sys, Order: voiceleading.LowToHigh,
}).MustFindParallels(voiceleading.ParallelOptions{Perfect: voiceleading.PerfectBoth})
```

## Completing one sonority

`FillVoices` keeps any combination of fixed voices and fills every free place
from its own explicit finite list of complete notes. Voices stay in nominal
bass-to-top order; for SATB they are bass, tenor, alto, soprano. There may be
two or more voices, with none, some, or all fixed. A fixed `VoiceDomain` has
`Fixed: true`, one `Note`, and no candidates. A free domain has an unset
`Note` and its `Candidates`; a nil or empty list offers no choices.
Each returned `Sonority.Order()` is `LowToHigh`, preserving this nominal
order without sorting the notes.

```go
solutions, err := voiceleading.FillVoices(voiceleading.FillVoicesRequest{
    Voices: []voiceleading.VoiceDomain{
        {Fixed: true, Note: c3},
        {Candidates: []note.Note{e3, e4, g3}},
        {Candidates: []note.Note{e4, g4}},
        {Fixed: true, Note: c5},
    },
    Expected: chord.MustNew(c3, e4, g4),
    System: sys,
    Distances: voiceleading.DistanceNorm{Rule: voiceleading.DistanceMT21SATB},
})
if err != nil {
    return err
}
for _, solution := range solutions {
    fmt.Println(solution.Choices, solution.Sonority.MustNotes())
}
// Choices: [{1 1} {2 1}], then [{1 2} {2 0}].
// Sonorities: C3 E4 G4 C5, then C3 G3 E4 C5.
```

Every accepted sonority has exactly the expected written tone classes, no
crossings, and no violations of the explicitly selected distance norm.
Unisons are allowed; expected octaves and repeated classes do not prescribe
doubling. MT21 SATB limits tenor–alto and alto–soprano to P8 and leaves
bass–tenor unlimited. Named intervals matter: an augmented octave and a
diminished ninth exceed P8. `DistanceNorm{}` explicitly disables distances;
a selected norm must apply to the number of voices. Remarks alone do not
exclude a solution.

All distinct solutions are returned in lexicographic order of the free
voices' original candidate indices, with the lowest free voice changing
slowest. Each `VoiceChoice` has `Voice`, the zero-based nominal place in
`Voices`, and `CandidateIndex`, the index of the first equal candidate in
that place's original `Candidates` list. `Choices` contains only free places,
in increasing `Voice` order. Equal notes collapse to the first occurrence
and retain that note's source. Different spellings or cents remain distinct. The order is not an
artistic ranking. There is no hidden result limit; both time and output can
grow with the product of domain sizes. The operation generates no notes,
chooses no tonality, and checks no movement, parallels, or overlaps without
a second sonority.

A valid request with no solutions succeeds with an empty result. If all
voices are fixed, it checks that sonority once and returns zero or one
solution with no choices. `FillVoice` remains available for exactly one
missing voice; with equivalent inputs it returns the same sonorities in the
same order. `MustFillVoices` wraps `FillVoices` and panics with its error.

The [complete executable example](../../../../examples/problemsolving/fill-voices/main.go)
uses these independent inputs in the traditional system. All four-voice
cases expect C–E–G and use MT21 SATB; the two-voice case expects C–E and
disables distances:

| Scenario | Voices, from bass to top |
| --- | --- |
| outer fixed | C3 / [E3,E4,G3] / [E4,G4] / C5 |
| soprano fixed | [C3] / [E3,E4] / [G4] / C5 |
| tenor+soprano fixed | [C3,G2] / E4 / [G4] / C5 |
| none fixed | [C4,E4] / [E4,C4] |
| all fixed | C3 E4 G4 C5 |

Run `GOWORK=off go run -mod=readonly ./examples/problemsolving/fill-voices`
from the checkout root. It prints this JSON object (shown indented here):

```json
{
  "scenario": "fill-voices",
  "result": [
    "outer fixed: C3 E4 G4 C5; C3 G3 E4 C5",
    "soprano fixed: C3 E4 G4 C5",
    "tenor+soprano fixed: C3 E4 G4 C5; G2 E4 G4 C5",
    "none fixed: C4 E4",
    "all fixed: C3 E4 G4 C5"
  ]
}
```

Invalid shapes or norms give `ErrOption`; an explicit system is mandatory.
Unset notes, notes without octaves, and inadmissible spellings are errors,
even when another domain is empty. Validation checks the shape, system,
expected chord, norm, fixed notes, expected notes, then every original
candidate before removing duplicates. `ChordError` locates fixed notes at
container 0, expected notes at 1, and candidates of voice v at 2+v. For a
shape error its `Note` is the voice index. For a candidate error it is the
original candidate index. For an unset or empty expected chord it is -1.

Every complete combination is measured before filtering. A musical operation
failure returns a nil result, including after earlier successful choices;
`CompletionError.Choices` identifies the full combination, and its wrapped
error retains the operation's context and dependency cause. Use `errors.Is`
and `errors.AsType` for inspection. No partial solutions are returned.

Inputs are unchanged. Each result owns its choices, sonority wrapper and
snapshot of the system wrapper; replacing input elements or one result does
not alter other results. Ordinary assignment of these public structs shares
slices and pointers. Notes preserve their sources, which the search never
reads. Concurrent calls and reads are safe with unchanged input containers
and system; callers synchronize their own mutations.

## Connecting chords

`Connect` describes the connection of two sonorities with the same number of
sounding voices: the move of every voice, the classes common to both, the
voices that keep a common tone, and the total chromatic movement. A connection
is harmonic when a voice keeps a common tone and melodic otherwise.

`CheckMT21Connection` applies the MT21 norm for root-position triads with a
doubled bass; selecting it asserts that both chords are such triads. For a
bass moving by a fourth or fifth, one variant keeps the common tone in the
same upper voice and moves the two others by step, the other moves all three
upper voices in one direction; for a bass moving by a third or sixth, two
common tones stay and the third upper voice steps.

`ChooseConnections` lists every choice of upper voices toward a target chord
and a given bass that passes the selected conditions: completeness, common
tones, no crossings, no overlaps, a distance norm, no parallels, a doubled
bass, and the MT21 norm. Each upper voice may take every target class at the
nearest pitch not below its note or the nearest strictly below. The result is
ordered by total movement and equals a full enumeration; the number of
combinations grows exponentially with the number of voices.

```go
from := voiceleading.MustNewSonority(chord.MustNew(c3, e4, g4, c5), sys)
to := voiceleading.MustNewSonority(chord.MustNew(f3, f4, a4, c5), sys)
c := voiceleading.MustConnect(from, to)
fmt.Println(c.Kind, c.Total, c.Common) // harmonic 8 [C]
fmt.Println(voiceleading.MustCheckMT21Connection(from, to).Conforms) // true

choices := voiceleading.MustChooseConnections(from, chord.MustNew(fName, aName, cName), f3,
    voiceleading.ConnectionConditions{
        Complete: true, CommonTones: true, NoCrossings: true,
        Parallels: voiceleading.ParallelOptions{Perfect: voiceleading.PerfectBoth},
    })
// F3 F4 A4 C5 (8), F3 C4 A4 C5 (11), F3 A4 A4 C5 (12), F3 A3 F4 C5 (14), ...
```

The choices are possibilities under stated conditions, not a harmonization or
an artistic recommendation.

## Errors, equality, and ownership

Sentinels are matched with `errors.Is`; `PartError` and `ChordError` locate a
part element or a chord note, and every checked operation has a `Must` variant
that panics with the same error. Analyses, melodies, and sonorities are
immutable snapshots, safe to copy and to read concurrently, and compared with
`Equal`. `Analysis.Equal` compares pairwise verticals and transitions only, so
two equal analyses can differ in the tail of a part, which `Melody.Equal`
compares. Every returned slice, including nested crossing and assessment
slices, is independent; returned notes keep their source binding, and returned
systems are borrowed immutable values. Successful empty collections from
analyses, melodies, and sonorities are non-nil; `FillVoices` promises an empty
length without specifying nil versus non-nil. `MeasurementError` identifies
the pair and the vertical of a failed measurement.

Sources: Open Music Theory; Wikipedia, Counterpoint; Music Theory for the
21st-Century Classroom, 26.5-26.7; Alekseev and Myasoedov, Elementary Music
Theory; Muzykalnaya entsiklopediya, Akkord.

[Package reference](https://pkg.go.dev/github.com/go-muse/musex/problemsolving/polyphony/voiceleading) · [Go examples](../../../../problemsolving/polyphony/voiceleading/example_test.go) · [Roadmap](../../../../ROADMAP.md)

## Fill chord notes within voice ranges

`FillVoicesInRanges` generates candidates from an explicit `Chord`, rather
than accepting the explicit `Candidates` lists used by `FillVoices`. Supply
at least two `VoiceRange` values, in bass-to-top order, and an explicit
`System`. Every voice needs a valid `instrument.Range`, including a fixed
voice. Both bounds are inclusive; a single-point range is valid. Ranges may
overlap. They do not change the declared voice order or choose SATB registers.

```go
req := voiceleading.FillVoicesInRangesRequest{
    Voices: []voiceleading.VoiceRange{{Range: low}, {Range: high}},
    Chord: material,
    System: sys,
}
solutions, err := voiceleading.FillVoicesInRanges(req)
if err != nil {
    return err
}
for _, solution := range solutions {
    notes, err := solution.Sonority.Notes()
    if err != nil {
        return err
    }
    consume(notes, solution.Choices)
}
```

Here `low` and `high` are previously constructed ranges, `material` is the
source chord, and `consume` is caller-defined. Fix a voice by setting both
`Fixed: true` and its complete `Note`; its range remains mandatory. A free
voice must have an unset Note. Samples may omit their octave: the operation
finds every octave position within each free voice's range. Original sample
octaves do not constrain the search. Spelling, correction and the original
settings source are preserved; sources are never read.

A solution must satisfy all four conditions: each note belongs to its range,
its exact set of spellings matches the chord, there are no voice crossings:
positions never decrease from bass to top (unisons are allowed), and an enabled distance norm has no
violations. Corrections distinguish notes but do not affect positional
membership or order. An unset `Distances` norm with empty Limits disables distances;
a nonzero norm must apply to the number of voices. Remarks alone do not
exclude a solution. Fixed notes are never moved or replaced.

Within each free domain, samples follow chord order and each sample's octave
positions ascend. Equal notes collapse to the first occurrence, preserving
its source. `Choices` lists free voices in increasing order; `CandidateIndex`
is the dense index in that canonical domain, including candidates that do
not occur in any final solution. It is neither a chord-sample index nor an
octave number. Enumeration is lexicographic: the lower free voice changes slowest. All-fixed requests
check one combination with empty Choices. Valid requests with no solutions
return `err == nil` and `len(solutions) == 0`.

Invalid shapes, unset required inputs, inadmissible spellings, inverted ranges
and invalid or inapplicable norms return errors. `VoiceRangeError` identifies
a voice/sample before completion (`-1` means not applicable); dependency
causes remain available through `errors.Is`. Errors while measuring a full
combination carry `CompletionError` and its independent Choices vector.
`MustFillVoicesInRanges` panics with the same error. No partial results are
returned on error. All inputs and exact domain sizes are checked even if
another domain is empty or a fixed note is outside its range; musical
measurement errors are not hidden by a failed constraint.

Each domain must contain at most `math.MaxInt` candidates after deduplication. Exact size checks happen
before materialization and return `system.ErrOutOfRange` when exceeded.
Extreme representable octaves do not require an absolute position or a shift
from the sample's original octave to fit in an int. There is no hidden search
limit: large domains and their Cartesian product can consume considerable
time and memory. Choose finite ranges suitable for your application.

Inputs are unchanged. Each result owns its Choices and Sonority/System
wrappers; `Notes()` returns a separate slice. Mutating one solution does not
change another. Assignment of a result still shares its slices and pointers.
Note settings sources intentionally remain shared. Concurrent independent
calls are safe when callers do not modify the input containers or System.

The complete [range example](../../../../examples/problemsolving/fill-voices-in-ranges/main.go)
uses the traditional system, unbound samples with zero correction and
inclusive ranges. Its first four requests use C–E and ranges [C4,E4]/[E4,C5]:
no fixed notes, lower C4 fixed, upper C5 fixed, then both C4/E4 fixed.
The last two use C–E–G and ranges [C3,C3]/[E3,E4]/[E4,G4]/[C5,C5],
with C3/C5 fixed, first with MT21 SATB distances, then with distances off.
Run from the repository root:

```sh
GOWORK=off go run -mod=readonly ./examples/problemsolving/fill-voices-in-ranges
```

Expected JSON:

```json
{"scenario":"fill-voices-in-ranges","result":["none fixed: C4 E4; E4 C5","lower fixed: C4 E4","upper fixed: E4 C5","all fixed: C4 E4","SATB distances: C3 E4 G4 C5; C3 G3 E4 C5","distances off: C3 E3 G4 C5; C3 E4 G4 C5; C3 G3 E4 C5"]}
```

These are isolated teaching sonorities. The operation does not harmonize a
sequence, choose a chord or rank musical quality.
