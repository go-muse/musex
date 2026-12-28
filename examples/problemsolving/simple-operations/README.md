# Five finite operations

Run from the checkout root:

```sh
GOWORK=off go run -mod=readonly ./examples/problemsolving/simple-operations
```

The original exercises demonstrate:

- `FillVoice`: only E4 completes C3 / ? / G4 / C5 under the MT21 SATB distance norm.
- `CompareScoreFifths`: replacing A4 with F4 removes the C4/G4 → D4/A4 parallel fifth.
- `CheckScoreResolutions`: B3/F4 → C4/E4 is allowed by the interval AM scheme. The full decision, knowledge and reasons are preserved; the repeated-consonance example also displays the existing scheme's actual result.
- `FindThreeChordChains`: the accepted path uses the second first-layer candidate, rather than choosing a locally convenient first edge.
- `AnalyzeTimeline`: C4/E4/G4 with B♭4 only during [1/4, 1/2) yields values 1, 3, 1 and preserves complete sound sources.

Every operation takes an explicit system and preserves input notes. The search
domain is exactly the supplied finite lists. Empty solutions, invalid requests
and unknown rule coverage have distinct meanings. `Must` forms panic with the
ordinary operation's error. No example reconstructs a musical work.
