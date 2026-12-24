# Tendency and resolution

`problemsolving/modal/tendency` answers questions about the tendency of mode degrees: which degrees are supports, which label a degree carries, where a degree tends and which goal is preferred, how an interval is classified, and how two voices resolve. Every answer comes from an explicitly chosen **scheme** of rules. The package uses existing [modes](../../mode.md) and specific [intervals](../../interval.md); it never infers a tonic, a voice context, or a musical style from notes.

## What a tendency is

The tendency of a degree is the direction of a move from that degree to another degree or to one of several possible goals, as a chosen musical model describes it. A **goal** is the degree the move is considered toward; the move itself is the **resolution** of the tendency. "A tone tends upward" names a relation in one model. It is not a physical force and not an obligation of the composer: in real music the continuation also depends on time, harmony, and the other voices.

Sources disagree, so there is no universal answer such as "this degree always goes up". Several schemes can give different answers for the same notes, and the claim of one scheme is never presented as the general truth of another. The scope of a scheme — which modes and situations it covers and which extra context it needs — belongs to that scheme, not to the mode.

A list of notes is not enough. A [scale](../../scale.md) does not say that its first note is the tonic or which degree a note is. To ask about tendencies, the caller gives the mode and the places of the degrees, or explicitly chooses a hypothesis found with [search](../../search.md).

## Questions and operations

| Question | Operations of a `Scheme` |
| --- | --- |
| Which degrees are supports, and how strong are they? | `Support`, `Supports`, `CompareSupport` |
| Which label does a degree carry? | `Role`, `Roles` |
| Where does a degree tend, and which goal is preferred? | `Tendency`, `Tendencies` |
| Does the scheme allow a given direct move? | `CheckTransition` |
| Is an interval consonant under a chosen table? | `Classify` |
| How do two voices of a mode resolve together? | `ResolveModal`, `CheckModal` |
| How does a specific interval resolve? | `ResolveInterval`, `CheckInterval` |
| Which of the allowed answers meet my conditions? | `SelectGoals`, `SelectModal`, `SelectInterval` |

`Between(m, from, to)` measures the exact interval and the direction of a move between two places of a mode. The package functions `CompareSupports`, `CompareRoles`, `CompareTendencies`, `CompareClassifications`, `CompareModalResolutions`, and `CompareIntervalResolutions` ask one question under several schemes.

## Schemes

`Catalog` describes the sixteen built-in schemes, their tasks, scope, required context, and references, and can filter them by task or by the mode they apply to. `Builtin(id)` returns one of them; `New` builds a finite scheme of the user's own.

| Task | Built-in schemes |
| --- | --- |
| Supports | `AMSupports` |
| Degree labels | `AMMajorRoles`, `AMMinorRoles` |
| Tendencies | `AMNeighborTargets`, `AMTextTargets`, `SeredaTonal`, `SeredaModal` |
| Consonance | `AMConsonance`, `OMTHarmonic`, `OMTMelodic`, `OMTCounterpoint`, `MT21Consonance`, `SeredaConsonance`, `WPConsonance` |
| Two voices in a mode | `AMModalResolution` |
| Interval resolution | `AMIntervalResolution` |

The abbreviations name the sources: AM is Alekseev and Myasoedov, *Elementary Music Theory*; Sereda names the rules built on Sereda's modal positions and Sereda's two-voice consonance table; OMT is Open Music Theory; MT21 is *Music Theory for the 21st-Century Classroom*; WP is the English Wikipedia article on consonance and dissonance.

The AM support, neighbor, text-target, and two-voice schemes apply to six closed seven-degree structures with a perfect-octave cycle: natural, harmonic, and melodic major and minor. The structure of the mode decides, not its catalog name, so an edited mode with the same intervals qualifies. These six are the scope of the named schemes, not a standard for other modes: the AM schemes do not apply to a pentatonic mode, and its supports are not assumed to be I, III, and V. The AM degree labels apply only to natural major and natural minor. The Sereda directions apply to any mode whose degree has a relative [modal position](../../modal.md).

## Places

A `Place` is a degree number and a signed cycle. VII of the starting cycle and I of the next cycle are different places, and a place in cycle −1 stays distinct from the same degree in cycle 0: they are connected by the cycle, not by a unison. An open mode has only cycle zero, and its last degree has no next place. A degree number outside `1..m.Len()` is an error; `k+1` never silently becomes I of the next cycle.

## One degree, different models

Take A aeolian (A B C D E F G) and its VII, G. The interval from A up to G is a minor seventh, a low relative position.

| Scheme | Answer for VII | Why |
| --- | --- | --- |
| `SeredaTonal` | Down to VI, F | A low position goes down in the tonal model |
| `SeredaModal` | Up to I, A of the next cycle | A low position goes up in the modal model |
| `AMNeighborTargets` | Up to I | An unstable degree moves to a neighboring support |

The mode, the minor seventh, and the low position are the same in all three rows; only the chosen rules differ.

For II, B, both AM tendency schemes name I and III as goals, but they prefer different goals. `AMNeighborTargets` prefers III, because the minor second to C is narrower than the major second to A; `AMTextTargets` names I as preferred. Under `AMNeighborTargets` a support has no required move: its answer is known and empty. Under the same scheme, IV of natural minor has two goals, III and V, both a major second away and neither of them I, so no goal is preferred.

```go
m := mode.MustFromCode("aeolian")
s := tendency.MustBuiltin(tendency.AMNeighborTargets)
answer, err := s.Tendency(m, tendency.Place{Degree: 2})
if err != nil {
    return err
}
for _, goal := range answer.Goals {
    fmt.Println(goal.Target.Degree, goal.Target.Cycle, goal.Preferred)
}
// 1 0 false
// 3 0 true
```

## Known, unknown, and not covered

An answer always says how much the scheme knows. `Known` includes a known empty result, such as "no goals". `MissingRule` means the scheme has no row for this case, `MissingContext` that it needs more context, `OutsideScope` that the input is outside its scope, and `UnsupportedTask` that the scheme does not answer this kind of question. `Partial` keeps the known parts of an answer next to the missing ones. None of these is a Go error: an invalid place, an unset mode, or a broken scheme is an error of the request.

A neutral relative position, such as I or IV of ionian under a Sereda scheme, needs a rule for the companion voice; the answer is `MissingContext`, not a denial of a tendency. The last degree of the open structure P1 M2 is high, so the direction is up, but there is no next place: the set of direct goals is known and empty, and the move II → I is not allowed by that scheme.

A goal has a kind. `Immediate` is a direct move to an exact place. `Named` is a goal named by the source without a proved direct move. `Ultimate` is a final goal reached possibly through another degree. In melodic minor, the AM text table names V and I as goals of VI and prefers I, which is reached through the raised VII; `CheckTransition` does not confirm a direct move VI → I under that table. A goal whose cycle is unknown keeps it unknown and gets no invented interval or direction.

A check returns `Allowed`, `Denied`, or `Undetermined`. One proved violation denies a candidate even when another condition is unknown; when nothing is violated but a required check is undetermined, the candidate stays undetermined. Unknown is never turned into a dissonance or a ban.

## Consonance tables

The seven consonance schemes are separate columns of a reference table, each with its own coverage and subtypes. An empty cell means "not covered", not "dissonant". The perfect fourth shows why the choice matters: AM classifies it as a perfect consonance with a caveat about strict two-voice writing and the bass, while the OMT harmonic table classifies it as a dissonance. This is a difference between tables, not a calculation error. Only the OMT counterpoint, MT21, and Sereda tables reduce compound intervals to their simple part; the octave stays an octave.

## Two voices

A resolution of two voices is not two independent answers for one voice each. In natural minor, B–F, a diminished fifth, resolves to C–E: II goes up to III and VI goes down to V, although the AM tendency of II alone names I.

`AMModalResolution` takes a `Pair` of two places. `First` and `Second` are fixed voice identities, first the lower voice; results never swap them. A support stays in place and an unstable voice moves to its neighboring supports; every combination is checked for crossing, a final consonance of two supports, seconds into unisons and sevenths into octaves, parallel perfect fifths and octaves, and the special outward and inward motions of A4 and d5. In natural major, D–F (II and IV) gives C–E, E–G, and C–G; C–E is preferred, because each moving voice reaches its own single preferred goal. Two moving voices meeting in a unison (E–E) stay undetermined, because the source does not settle that case. The scheme requires a simple initial interval up to an octave and does not fold a wider register.

`AMIntervalResolution` resolves a specific ascending interval without a mode. In a minor second the lower voice moves down a major second while the upper voice stays, giving a minor third; in a major seventh the upper voice moves down a major second, giving a major sixth. Different movements stay different candidates even when the final interval is the same. A consonance needs no resolution under this scheme, and other inputs are outside its scope.

## Your own rules

`New` accepts a finite `Definition` for an explicit structure: supports and their order, degree labels, tendency rows with goals and directions, two-voice moves of a mode, and interval movements without a mode. User IDs begin with `user/`, every row and option has at least one `Basis`, and every result shows the `UserRule` origin, so a user model is never mistaken for a rule of a source. A missing section means an unsupported task; a present empty section has no known rows. In a tendency row, nil goals mean unknown goals and an empty list means a known absence of goals.

```go
m := mode.MustFromCode("pentatonic-major")
basis := []tendency.Basis{{
    Rule: "my-neighbor", Explanation: "Use the next degree for this phrase.",
}}
s := tendency.MustNew(tendency.Definition{
    ID: "user/phrase", Name: "Phrase rule", Description: "One explicit direct move.",
    Mode: m,
    Tendencies: []tendency.TendencyRule{{
        Degree: 2, DirectComplete: true, Bases: basis,
        Goals: []tendency.GoalRule{{
            Target: tendency.Target{Kind: tendency.Immediate, Degree: 3, CycleKnown: true},
            Bases:  basis,
        }},
    }},
})
answer := s.MustTendency(m, tendency.Place{Degree: 2})
```

Definitions are copied and checked before analysis: conflicting values, invalid places, directions that contradict the computed move, and overlapping rows are rejected. `Definition()` returns an independent copy of a user definition.

## Filter and compare

Filters restrict an existing answer by target places, directions, a stationary voice, or a support result. They never add candidates, never turn uncertainty into a preference, and keep the original answer in `Selection.Original`. A filter that needs missing information leaves a candidate uncertain instead of excluding it.

Comparisons ask the same question under every listed scheme, in the given order. For each mentioned value they say which schemes include it, which exclude it, and which do not know. `ExactGoal` compares goals by kind and known place; `DegreeGoal` groups them only by degree number. Unknown is not a disagreement, and a scheme outside its scope differs in applicability, not in music.

```go
m := mode.MustFromCode("aeolian")
schemes := []*tendency.Scheme{
    tendency.MustBuiltin(tendency.SeredaTonal),
    tendency.MustBuiltin(tendency.SeredaModal),
}
c := tendency.MustCompareTendencies(m, tendency.Place{Degree: 7}, schemes, tendency.ExactGoal)
// c.Answers[0]: down to VI; c.Answers[1]: up to I of the next cycle.
```

## Errors and ownership

Errors are sentinels matched with `errors.Is`, such as `ErrInvalidPlace` and `ErrUnknownScheme`. Every operation returning an error has a `Must` variant that panics with that error. Schemes are immutable, safe for concurrent reads, and can be copied by assignment. Returned reports belong to the caller, and independent calls share no mutable data.

Included in v0.43.0.

Sources: Alekseev and Myasoedov, *Elementary Music Theory*; Sereda on modal positions; Open Music Theory; *Music Theory for the 21st-Century Classroom*; Wikipedia, "Consonance and dissonance".

[Package reference](https://pkg.go.dev/github.com/go-muse/musex/problemsolving/modal/tendency) · [Go examples](../../../../problemsolving/modal/tendency/example_test.go) · [Roadmap](../../../../ROADMAP.md)
