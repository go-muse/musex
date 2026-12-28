// Demonstrate the five finite problem-solving operations on original exercises.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/simple-operations
package main

import (
	"fmt"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/problemsolving/sonority/hindemith"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

func main() {
	sys := system.Traditional()
	completions := voiceleading.MustFillVoice(voiceleading.FillRequest{
		Notes: []note.Note{tone("C3"), {}, tone("G4"), tone("C5")}, Voice: 1,
		Expected: harmony("C4", "E4", "G4"), Candidates: []note.Note{tone("E3"), tone("E4")},
		System: sys, Distances: voiceleading.DistanceNorm{Rule: voiceleading.DistanceMT21SATB},
	})
	for _, c := range completions {
		fmt.Printf("fill: candidate %d = %s\n", c.CandidateIndex, c.Note)
	}

	before, opts := pair([]string{"C4", "D4"}, []string{"G4", "A4"})
	part := before.MustPart(opts.Voices[1].Part)
	part = part.MustSplice(opts.Voices[1].Voice, 1, 1, 1, written(tone("F4"), duration.Quarter))
	after := before.MustReplace(opts.Voices[1].Part, part)
	diff := voiceleading.MustCompareScoreFifths(before, after, opts, false)
	fmt.Printf("fifths: appeared=%d disappeared=%d retained=%d\n", len(diff.Appeared), len(diff.Disappeared), len(diff.Retained))

	resolution, resolutionOpts := pair([]string{"B3", "C4"}, []string{"F4", "E4"})
	for _, c := range voiceleading.MustCheckScoreResolutions(resolution, resolutionOpts) {
		fmt.Printf("interval AM: decision=%v knowledge=%v reasons=%d\n", c.Check.Decision, c.Check.Knowledge, len(c.Check.Reasons))
	}
	repeated, repeatedOpts := pair([]string{"C4", "C4"}, []string{"E4", "E4"})
	for _, c := range voiceleading.MustCheckScoreResolutions(repeated, repeatedOpts) {
		fmt.Printf("repeated consonance AM: decision=%v knowledge=%v reasons=%+v\n", c.Check.Decision, c.Check.Knowledge, c.Check.Reasons)
	}
	chains := voiceleading.MustFindThreeChordChains(voiceleading.ChainRequest{
		Start:  harmony("C4", "G4"),
		First:  []chord.Chord{harmony("D4", "A4"), harmony("E4", "C5")},
		Second: []chord.Chord{harmony("F4", "D5")}, System: sys,
		Conditions: voiceleading.ChainConditions{NoCrossings: true,
			Parallels: voiceleading.ParallelOptions{Perfect: voiceleading.PerfectBoth}},
	})
	for _, c := range chains {
		fmt.Printf("chain: first=%d second=%d total moves=%d/%d\n", c.FirstIndex, c.SecondIndex, c.Connections[0].Total, c.Connections[1].Total)
	}

	for _, row := range hindemith.MustAnalyzeTimeline(tensionExercise(), sys).Segments() {
		if !row.State.Chord.IsValid() {
			fmt.Printf("tension %s..%s: %s\n", row.Time.Start, row.Time.End, row.State.Reason)
			continue
		}
		fmt.Printf("tension %s..%s: %s.%s value=%d sounds=%d\n", row.Time.Start, row.Time.End,
			row.State.Chord.Group(), row.State.Chord.Subgroup(), row.State.Chord.Value(), len(row.State.Sounds))
	}
}

func tone(text string) note.Note { return note.MustParsePitch(settings.Standard(), text) }

func harmony(names ...string) chord.Chord {
	ns := make([]note.Note, len(names))
	for i, name := range names {
		ns[i] = tone(name)
	}
	return chord.MustNew(ns...)
}

func written(n note.Note, base duration.Base) *event.Event {
	return event.MustNew(event.MustNoteContent(n), event.MustWrittenDuration(duration.MustNewWritten(base, 0)), event.Marks{})
}

func emptyPiece() *score.Score {
	return score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(120))))
}

func newPart(events ...*event.Event) (*track.Track, track.VoiceID) {
	g := measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1)
	t := track.MustNew(instrument.MustNew(instrument.Piano()), g)
	v := t.MustVoices()[0]
	return t.MustSplice(v, 1, 0, 0, events...), v
}

func pair(first, second []string) (*score.Score, voiceleading.ScorePairOptions) {
	s := emptyPiece()
	opts := voiceleading.ScorePairOptions{System: system.Traditional(), Mode: track.Exact}
	for i, names := range [][]string{first, second} {
		var events []*event.Event
		for _, name := range names {
			events = append(events, written(tone(name), duration.Quarter))
		}
		t, v := newPart(events...)
		var p score.PartID
		s, p = s.MustAdd(t)
		opts.Voices[i] = voiceleading.ScoreVoice{Part: p, Voice: v}
	}
	return s, opts
}

func tensionExercise() *score.Score {
	s := emptyPiece()
	for _, name := range []string{"C4", "E4", "G4"} {
		t, _ := newPart(written(tone(name), duration.Whole))
		s, _ = s.MustAdd(t)
	}
	bb := note.MustFromASPN(spelling.BFlat(), 4, cents.Zero(), nil)
	rest := event.MustNew(event.RestContent(), event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	t, _ := newPart(rest, written(bb, duration.Quarter))
	s, _ = s.MustAdd(t)
	return s
}
