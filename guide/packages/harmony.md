# Analyzing chords

Use `harmony.Analyze` with the pitches that sound in a verticality and a system
with the traditional twelve-semitone layout. The order and spelling of the
input notes, including doublings, remain in `Analysis.Tones`. Each entry in
`BassIndices` identifies an observation at the lowest sounding pitch.
`Classes` holds the corresponding pitch-class set.

```go
analysis, err := harmony.Analyze(system.Traditional(),
    harmony.Tone{Note: e3},
    harmony.Tone{Note: g3},
    harmony.Tone{Note: c4},
)
if err != nil {
    return err
}
for _, reading := range analysis.Readings {
    fmt.Println(reading.Kind, reading.Inversion, reading.Symbol)
}
```

For E3–G3–C4 this includes `triad-major 1 C/E`. Each reading identifies the
root, written bass, inversion, and present and missing degrees. Complete
readings come first. A pitch collection can have more than one reading, such
as a major-sixth chord and a minor seventh chord with different roots. A
reading may have an empty `Symbol` when no canonical notation is available.

An explicit `ExternalBass` flag allows additional upper-chord readings. The
marked spelling must occur at the lowest sounding height. Its doublings are
omitted from the upper-chord search, and the resulting readings have inversion
`-1` and the marked bass.

`Structures` describes registered intervals, stacks of fourths, fifths or
seconds, clusters and mirror symmetry. Positive `Tone.Group` values
identify explicit components. Two independently readable components yield a
polychord entry. The indices in each structure refer to the original input.

An empty input produces an empty analysis in the selected system. Unset
notes, notes without octaves, fractional alterations and cent corrections
return errors. Test error categories with `errors.Is`. Independently computed
results own separate slices.

Use [MusicXML harmony](format/musicxml.md#authored-harmony) to compare a
specific authored mark with an imported verticality.

## Chord degrees in a tonal context

Build a `TonalContext` from a written tonic and a seven-degree mode with an
octave cycle. The context records one reference spelling for each letter.
Interpret each selected reading to get the degree, the signed semitone
difference from its reference, and the Roman numeral when available.

```go
major := mode.MustFromCode("ionian")
cMajor := harmony.MustNewTonalContext(spelling.C(), major)
fMajor := harmony.MustNewTonalContext(spelling.F(), major)

ctx, err := harmony.ContextAt(pos,
    harmony.ContextSpan{Start: duration.Origin(), Context: cMajor},
    harmony.ContextSpan{Start: change, Context: fMajor},
)
if err != nil {
    return err
}
label, err := ctx.Interpret(reading) // the C/E reading from Analyze above
if err != nil {
    return err
}
fmt.Println(label.Roman) // I6 before change, V6 at and after change
```

An explicit `End` excludes that position. Without an `End`, the span lasts
until the next strictly later start or indefinitely. `ContextAt` reports
`ErrNoContext` in a gap and `ErrContextConflict` in an overlap with unequal
contexts. Interpret returns `Degree.Number == 0` for an unset root. A known
root can still have an empty `Roman`, for example when the inversion is
unknown. `StructureDegrees` returns the degrees of a structure's established
roots in order.

For imported music, obtain the notes at `pos` with `Track.SoundingAt` and
choose a context in the same pitch representation as those notes. Look up
the written key signature separately when needed.
[MusicXML written key signatures](format/musicxml.md#written-key-signatures)
