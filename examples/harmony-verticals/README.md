# Analyze sounding verticals from MusicXML

From the root of a MuseX checkout, using the Go version in its `go.mod`:

```sh
go -C examples/harmony-verticals run -mod=readonly . fragment.musicxml
```

The command imports [fragment.musicxml](fragment.musicxml) and builds the
same written score separately using the Go API. Both paths use an initial
tempo of 120 quarter notes per minute and analyze the notes in the traditional
twelve-tone equal-tempered system.

The fragment has one measure of 2/4. Part P1 ties two quarter-note C4s.
Part P2 plays G4 followed by F4 in quarter notes. The position `0` is the
start of the measure, and `3/8` of a whole note is an eighth note past the
start of the second beat. At both positions, MuseX reports the two written
C4s as one sounding note with both source addresses.

Each address gives the part, voice, written measure number, and zero-based
event index within that voice and measure. In the MusicXML pass, the part,
voice, and measure labels come from the file. The Go pass resolves its own
part and voice keys to the corresponding labels from its written score.

```text
MusicXML @0 | C4 [P1/1/1/0,P1/1/1/1] | G4 [P2/1/1/0] | perfect fifth | Series II 3 | root C4
MusicXML @3/8 | C4 [P1/1/1/0,P1/1/1/1] | F4 [P2/1/1/1] | perfect fourth | Series II 4 | root F4
Go @0 | C4 [P1/1/1/0,P1/1/1/1] | G4 [P2/1/1/0] | perfect fifth | Series II 3 | root C4
Go @3/8 | C4 [P1/1/1/0,P1/1/1/1] | F4 [P2/1/1/1] | perfect fourth | Series II 4 | root F4
OK
```

The last fields give Hindemith's interval name, its place in Series II,
and its root. The command checks each pass against the expected notes, source
addresses, and analysis. Try changing the second note in P2 in a copy of the
file and passing that copy's path. The command reports a mismatch at position
`3/8` and exits with a nonzero status.

## Compare authored chord symbols

From the same checkout, pass a MusicXML or MXL file to the chord-symbol command:

```sh
go -C examples/harmony-verticals run -mod=readonly ./cmd/chord-symbols chord-symbols.musicxml
```

The example repeats the vertical E3–G3–C4. The first mark specifies E as
the bass and the second specifies G.

```text
1/1/1 C/E exact
1/1/2 C/E different
```

Each line gives the one-based part, measure and mark ordinals, the first
symbol found independently in the notes, and the comparison status. A
dash means no independent symbol is available. The [MusicXML guide](../../guide/packages/format/musicxml.md#authored-harmony)
describes the API for examining the observed notes and the differences.
