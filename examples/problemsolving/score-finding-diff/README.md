# Compare findings after one pitch replacement

Run from the checkout root:

```sh
go run ./examples/problemsolving/score-finding-diff
```

For an isolated module run with dependency changes disabled, use
`GOWORK=off go run -mod=readonly ./examples/problemsolving/score-finding-diff`.

The program constructs both score versions with the same part and voice keys,
uses the traditional system, `track.Exact`, and explicitly selects fifths,
octaves, crossings and overlaps. `Compound` and `Unisons` are false. Both
experiments contain two piano parts selected in nominal lower-to-upper order;
the actual notes are never sorted. Tempo is 120 quarter notes per minute, but
comparison uses exact written time, not seconds.

In `split`, a single 3/4 bar contains quarter-note attacks G4/F4, A4/F4,
B4/F4. Replacing the lower A4 with E4 removes the middle crossed vertical,
adds a lower-voice overlap on the following transition, and retains the
outer crossed verticals. Their original common region splits into two regions.
The retained places remain equal even though their region boundaries change.

In `tie`, three 1/4 bars contain C4/G4, C4/G4, D4/A4. Both notes in the first
bar tie to the corresponding notes in the second bar. Replacing both tied C4
occurrences with E4 counts as one full-sound replacement and removes the
parallel fifth. The source sounds retain both written addresses across the
barline and their full interval `[0,1/2)`.

Output is one JSON object; whitespace is shown expanded here:

```json
{
  "scenario": "score-finding-diff",
  "result": [
    "split change voice=0: A4->E4 [1/4,1/2); before=p1/v1/1/1/0; after=p1/v1/1/1/0",
    "split disappeared crossing pair=0,1 [1/4,1/2); A4/F4; region=[0,3/4)",
    "split appeared overlap lower-above-previous-upper pair=0,1 1/4->1/2; E4/F4 -> B4/F4",
    "split retained crossing pair=0,1 [0,1/4); G4/F4 -> G4/F4; region=[0,3/4) -> [0,1/4)",
    "split retained crossing pair=0,1 [1/2,3/4); B4/F4 -> B4/F4; region=[0,3/4) -> [1/2,3/4)",
    "tie change voice=0: C4->E4 [0,1/2); before=p1/v1/1/0/0,p1/v1/2/0/0; after=p1/v1/1/0/0,p1/v1/2/0/0",
    "tie disappeared fifths pair=0,1 0->1/2; C4/G4 -> D4/A4",
    "tie sources at 0: lower=C4 [0,1/2) p1/v1/1/0/0,p1/v1/2/0/0; upper=G4 [0,1/2) p2/v1/1/0/0,p2/v1/2/0/0"
  ]
}
```

Addresses have the form `pN/vN/bar/event-index/note-index`. Part and voice
labels start at 1 inside each experiment; bars start at 1; event and note
indices start at 0. The program maps opaque IDs to these stable labels.
`voice=0` and `pair=0,1` instead index the selected voice list from 0.

Every printed group, pitch, place, region and occurrence comes from
`CompareScoreFindings`. `Place.End` for a transition is its target vertical's
start; for a crossing it is the crossed vertical's end. These four explicitly
selected searches describe the effect of the replacement; they neither choose
a repair nor judge artistic quality. See the [voice-leading guide](../../../guide/packages/problemsolving/polyphony/voiceleading.md)
for errors, ownership and the older `CompareScoreFifths` operation.
