package sonance_test

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
)

func ExampleAnalyzeTimeline() {
	piece, err := score.New(tlClock())
	if err != nil {
		fmt.Println(err)
		return
	}
	timeline, err := sonance.AnalyzeTimeline(piece, sonance.TimelineOptions{System: system.Traditional(), Mode: sonance.TimelinePitchClasses, SetProfile: sonance.HuronProfile()})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(timeline.IsValid(), timeline.End(), len(timeline.Segments()), len(timeline.Changes()))
	fmt.Println(timeline.Terminal().Score.Value(), len(timeline.Terminal().Score.Contributions()))
	// Output:
	// true 0/1 0 0
	// 0 7
}

func ExampleTimelineError() {
	_, err := sonance.AnalyzeTimeline(nil, sonance.TimelineOptions{})
	var detail *sonance.TimelineError
	fmt.Println(errors.Is(err, sonance.ErrUnset), errors.As(err, &detail))
	fmt.Println(detail.Position.IsSet(), len(detail.Sounds))
	// Output:
	// true true
	// false 0
}

func ExampleMustAnalyzeTimeline() {
	piece, err := score.New(tlClock())
	if err != nil {
		fmt.Println(err)
		return
	}
	timeline := sonance.MustAnalyzeTimeline(piece, sonance.TimelineOptions{System: system.Traditional(), Mode: sonance.TimelineNotePairs, PairProfile: sonance.HuronPairProfile()})
	fmt.Println(timeline.IsValid(), timeline.Terminal().Score.Value())
	// Output:
	// true 0
}

func ExampleTimeline_Changes() {
	part, err := track.New(instrument.MustNew(instrument.Piano()), measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1))
	if err != nil {
		fmt.Println(err)
		return
	}
	voices, err := part.Voices()
	if err != nil {
		fmt.Println(err)
		return
	}
	part, err = part.Splice(voices[0], 1, 0, 0, tlEvent(1, 1, n(spelling.C(), 4), n(spelling.G(), 4)))
	if err != nil {
		fmt.Println(err)
		return
	}
	piece, err := score.New(tlClock())
	if err != nil {
		fmt.Println(err)
		return
	}
	piece, partID, err := piece.Add(part)
	if err != nil {
		fmt.Println(err)
		return
	}
	timeline, err := sonance.AnalyzeTimeline(piece, sonance.TimelineOptions{System: system.Traditional(), Mode: sonance.TimelineNotePairs, PairProfile: sonance.HuronPairProfile()}, score.Selection{Part: partID, Voices: voices})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(timeline.Segments()), len(timeline.Segments()[0].State.Sounds))
	for _, change := range timeline.Changes() {
		fmt.Printf("at %s: %.3f -> %.3f; delta=%.3f\n", change.Position, change.Before.Score.Value(), change.After.Score.Value(), change.Delta)
	}
	// Output:
	// 1 2
	// at 1/1: 1.240 -> 0.000; delta=-1.240
}
