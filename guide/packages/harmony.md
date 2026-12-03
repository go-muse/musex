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
