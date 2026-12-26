# Sonance

`problemsolving/sonority/sonance` scores the tonal consonance of a pitch-class set or
of the actual pitch pairs of a voicing: the sum, over the counted intervals,
of the number of pairs times a consonance weight. A higher score means a more
consonant inventory under the chosen profile; a negative score means a
dissonant one. The score describes interval content under stated weights, not
heard pleasantness: timbre, register, and familiarity are outside the model.

## Profiles

`Profile` carries seven weights, one per interval class 0 to 6, for
pitch-class sets. `HuronProfile()` returns the published aggregate dyadic
consonance weights of Huron (1994): 0, -1.428, -0.582, +0.594, +0.386, +1.240,
-0.453. `NewProfile(weights)` accepts any seven finite weights.

`PairProfile` carries twelve weights, one per tempered distance modulo 12
(0 to 11 semitones), for pairs of actual pitches. Because it keeps an interval
apart from its inversion, a pair profile can distinguish a fourth from a
fifth. `HuronPairProfile()` spreads the published class weights over both
members of each class; `NewPairProfile(weights)` accepts any twelve finite
weights. Both profiles are immutable copies with `Weights`, `Weight`,
`IsValid`, and `Equal`; the zero value is unset. Two set profiles of one kind
are equal when their weights are equal; two unset profiles are equal, and an
unset profile equals no set profile, not even one of zero weights.

## Scores and contributions

`ScoreSet(set, profile)` counts the interval-class vector of a twelve-class
`pcset.Set`: one count per unordered pair of distinct pitch classes, so IC0
is always zero. `ScoreNotes(sys, notes, pairProfile)` counts every unordered
pair of note positions at its distance modulo 12, including unisons, octaves,
and doubled pitch classes; cents do not take part, and the system must have
twelve classes and chromatic unit 1.

`Score.Value()` is the sum; `Score.Contributions()` exposes one contribution
per interval (seven for a set score, twelve for a note-pair score) with
`Interval()`, `Count()`, `Weight()`, and `Value()`, including zero counts.

```go
s := sonance.MustScoreSet(pcset.MustNew(12, 0, 4, 7), sonance.HuronProfile())
// s.Value() == 2.220: one IC3, one IC4, one IC5.

weights := make([]float64, 12)
weights[5] = 1 // fourth
weights[7] = 2 // fifth
p := sonance.MustNewPairProfile(weights)
fourth := sonance.MustScoreNotes(sys, []note.Note{c4, f4}, p) // 1
fifth := sonance.MustScoreNotes(sys, []note.Note{c4, g4}, p)  // 2
```

## Where does the score change?

`AnalyzeTimeline(piece, options, selection...)` analyzes the entire musical
extent of a `score.Score`. Choose the mode, its matching profile, and the system
explicitly. A selection identifies actual participation and voice keys; no
selection means all parts and voices, and an empty voice list means all voices
of that part. The end always belongs to the entire original score, including
longer unselected parts. The analysis does not shorten it to the selection.

```go
weights := make([]float64, 12)
weights[7], weights[5] = 10, -3
profile, err := sonance.NewPairProfile(weights)
if err != nil {
    return err
}
timeline, err := sonance.AnalyzeTimeline(piece, sonance.TimelineOptions{
    System: system.Traditional(),
    Mode: sonance.TimelineNotePairs,
    PairProfile: profile,
}, score.Selection{Part: partA, Voices: []track.VoiceID{voiceA}},
   score.Selection{Part: partB, Voices: []track.VoiceID{voiceB}})
if err != nil {
    if detail, ok := errors.AsType[*sonance.TimelineError](err); ok {
        // Inspect detail.Position, detail.Sounds, and the preserved cause.
        _ = detail
    }
    return err
}
for _, change := range timeline.Changes() {
    fmt.Println(change.Position, change.Before.Score.Value(),
        change.After.Score.Value(), change.Delta)
}
```

In pair mode every unordered pair of simultaneous sounds counts, including
duplicates and octave doublings. Every selected sounding note needs an octave,
even alone or under zero weights. For pitch-class counting instead use
`Mode: sonance.TimelinePitchClasses, SetProfile: sonance.HuronProfile()` and
leave `PairProfile` unset. Set mode accepts notes without octaves and ignores
register; doubled classes disappear only from counting, while every original
sound remains in the result. `HuronPairProfile()` is also an explicit pair
profile choice. A profile containing zeros is valid; an unset profile is not.

`Segments()` contains positive half-open intervals `[Start, End)` with exact
whole-note positions and constant sounding inventories. Attacks and own note
releases define boundaries, including triplet positions. Tied chains remain
one sound; a new untied attack remains a new segment even at the same pitch
and numerical score. At a shared boundary all releases and attacks take
effect together. Bar lines, tempo changes, fermatas, and rests do not create
boundaries unless the sounding inventory changes. Grace notes do not add
ordinary sounds; arpeggio signs do not stagger their attacks.

Each `State.Sounds` preserves `score.Sound.Part`, the note, the **full** sound
span, and **all** `Sound.Parts` of its tie, including occurrences outside the
current segment. Combine `Part` with an occurrence's `Place.Voice`, `Place.Bar`,
`Place.Index`, and `NoteIndex` to find the original note. Event and note indexes
start at zero. Keys address the original score snapshot. Equal notes in one
chord or different parts remain independent sources, in `Score.Sounds` order.

`Changes()` contains only boundaries whose computed `Score.Value()` differs
from the previous segment's value, using exact `float64` comparison without a
tolerance. Positive and negative zero compare equal. Both complete states and
their contributions are available; `Delta` is after minus before. There is no
imagined previous state at the origin. `Terminal()` is an empty, fully scored
state at `End()`: a nonzero final value produces a terminal change to zero.
Equal numerical values still retain their separate source segments.

Silence has nil sounds and a zero score with all 12 or 7 zero-count
contributions. A positive empty domain has one silent segment. A constructed score
without parts has no segments or changes, yet its terminal state is valid.
The zero `Timeline{}` is different: `IsValid()` is false, its end is unset,
its lists are nil, and its terminal score has no contributions.

The [complete executable example](../../../../examples/problemsolving/sonance-timeline/main.go)
builds an elementary exercise: tied C4 across two halves, G4 on the first half,
F4 on the second. With weights 7 = 10 and 5 = -3, its segments score 10 and -3.
The change at 1/2 is -13, and the final change at 1 is +3. C4 retains its full
`[0,1)` span and both original addresses in both segments. Run it from the
checkout root with `go run ./examples/problemsolving/sonance-timeline`.

Timeline values can be copied and read concurrently. Every getter returns
independent containers, including nested occurrences; editing a returned state
does not edit the timeline, another issued row, or the source. A manual DTO
assignment such as `b := a` still shares its slices under ordinary Go rules.
The analysis does not read note settings or recalculate from later changes to
an external settings source. It evaluates sounding inventories under fixed
weights, without time normalization, harmonic segmentation, or a claim about
heard pleasantness. Musical positions are not converted to seconds.

## Errors

Sentinels matched with `errors.Is`: `ErrUnset`, `ErrInvalidArgument`,
`ErrNoOctave`, `ErrUnsupportedSystem`, `ErrInadmissible` (wrapping
`system.ErrInadmissible`), and `ErrOutOfRange` (wrapping
`system.ErrOutOfRange`), in the documented order per operation. Every checked
operation has a `Must` variant that panics with the same error.

Every timeline failure is a `*TimelineError` and returns an invalid zero
timeline. Validation proceeds through source, mode/profile, system, selection
and sound interpretation, all notes in canonical order, and then segments in
time order. Invalid selections also match `ErrInvalidArgument` while retaining
the Score/Track cause. Interpretation failures preserve `*score.Problems`,
including its part, place, and track detail (such as `ErrTieGap` and note index).
Request and interpretation failures leave `TimelineError.Position` unset and
`Sounds` nil. An invalid note identifies its full sound at its attack; an
unrepresentable simultaneous pair identifies both sources at the first affected
segment. Non-finite contributions, totals, or deltas match `ErrOutOfRange` at
the affected segment or change boundary with nil `Sounds`; these arithmetic
failures do not add `system.ErrOutOfRange`. Errors outside the selection are
not interpreted. Compare causes with `errors.Is`/`errors.AsType`, not text.

Sources: Huron, "Interval-Class Content in Equally Tempered Pitch-Class Sets:
Common Scales Exhibit Optimum Tonal Consonance", *Music Perception* 11(3),
1994, doi:10.2307/40285624; the weights as quoted in Parncutt, "Consonance and
Dissonance of Simultaneous Trichords in Western Music" (2023),
https://hrcak.srce.hr/file/433486.

[Package reference](https://pkg.go.dev/github.com/go-muse/musex/problemsolving/sonority/sonance) · [Go examples](../../../../problemsolving/sonority/sonance/example_test.go) · [Roadmap](../../../../ROADMAP.md)
