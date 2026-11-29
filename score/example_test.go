package score_test

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

func examplePart(piano *instrument.Instrument, beats, unit, bars int, events ...*event.Event) *track.Track {
	part := track.MustNew(piano, measure.MustNew(meter.MustNew(beats, unit)).MustWithBarCount(bars))
	if len(events) == 0 {
		return part
	}
	return part.MustSplice(part.MustVoices()[0], 1, 0, 0, events...)
}

func exampleTone(piano *instrument.Instrument, pitch string, base duration.Base) *event.Event {
	d := event.MustWrittenDuration(duration.MustNewWritten(base, 0))
	return event.MustNew(event.MustNoteContent(note.MustParsePitch(piano, pitch)), d, event.Marks{})
}

func exampleClock(bpm int) tempomap.Map {
	return tempomap.MustNew(tempo.MustNewQuarter(fraction.MustNew(bpm, 1)))
}

// Adding the same track twice creates two participations with distinct keys
// and independent sounds; equality ignores the keys.
func ExampleScore_Add() {
	piano := instrument.MustNew(instrument.Piano())
	part := examplePart(piano, 4, 4, 1, exampleTone(piano, "C4", duration.Whole))

	ensemble := score.MustNew(exampleClock(60))
	ensemble, first, err := ensemble.Add(part)
	if err != nil {
		fmt.Println(err)
		return
	}
	ensemble, second := ensemble.MustAdd(part)

	fmt.Println(len(ensemble.MustParts()), first == second)
	fmt.Println(len(ensemble.MustSounds()))

	again := score.MustNew(exampleClock(60))
	again, _ = again.MustAdd(part)
	again, _ = again.MustAdd(part)
	fmt.Println(ensemble.Equal(again))
	// Output:
	// 2 false
	// 2
	// true
}

// A half-open slice returns the events that start at or continue through a
// position; an event ending exactly there is not returned.
func ExampleScore_At() {
	piano := instrument.MustNew(instrument.Piano())
	a := examplePart(piano, 4, 4, 1,
		exampleTone(piano, "C4", duration.Half), exampleTone(piano, "D4", duration.Half))
	b := examplePart(piano, 4, 4, 1,
		exampleTone(piano, "E4", duration.Quarter), exampleTone(piano, "F4", duration.Quarter),
		exampleTone(piano, "G4", duration.Quarter), exampleTone(piano, "A4", duration.Quarter))
	ensemble := score.MustNew(exampleClock(60))
	ensemble, _ = ensemble.MustAdd(a)
	ensemble, _ = ensemble.MustAdd(b)

	for _, at := range []duration.Position{duration.MustNewPosition(1, 4), duration.MustNewPosition(1, 2)} {
		slice, err := ensemble.At(at)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Print(at, ":")
		for _, part := range slice {
			for _, v := range part.Voices {
				fmt.Print(" ", v.Entry.Event.MustContent().MustNote().MustFormat())
			}
		}
		fmt.Println()
	}
	// Output:
	// 1/4: C4 F4
	// 1/2: D4 G4
}

// The shorter part has ended at 3/2 while the longer one is still read;
// empty record space is not an event.
func ExampleScore_At_ended() {
	piano := instrument.MustNew(instrument.Piano())
	a := examplePart(piano, 4, 4, 1)
	b := examplePart(piano, 4, 4, 2)
	ensemble := score.MustNew(exampleClock(60))
	ensemble, _ = ensemble.MustAdd(a)
	ensemble, _ = ensemble.MustAdd(b)

	for _, part := range ensemble.MustAt(duration.MustNewPosition(3, 2)) {
		fmt.Println(part.Ended, len(part.Voices) == 1 && part.Voices[0].Found)
	}
	fmt.Println(ensemble.MustEnd())
	// Output:
	// true false
	// false false
	// 2/1
}

// With quarter = 60 and a change to quarter = 120 at position 1, a whole note
// in the first bar ends at 4 seconds and one in the second bar at 6 seconds.
func ExampleScore_SoundSeconds() {
	piano := instrument.MustNew(instrument.Piano())
	part := examplePart(piano, 4, 4, 2)
	upper := part.MustVoices()[0]
	part = part.MustSplice(upper, 1, 0, 0, exampleTone(piano, "C4", duration.Whole))
	part = part.MustSplice(upper, 2, 0, 0, exampleTone(piano, "D4", duration.Whole))

	clock := exampleClock(60).MustWithChange(tempomap.MustNewMain(
		tempomap.MustAt(duration.MustNewPosition(1, 1)),
		tempo.MustNewQuarter(fraction.MustNew(120, 1)),
	))
	ensemble, _ := score.MustNew(clock).MustAdd(part)

	sounds, err := ensemble.SoundSeconds(3, rounding.HalfUp)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, s := range sounds {
		fmt.Println(s.Sound.Sound.Note.MustFormat(), s.Start.MustValue(), s.End.MustValue())
	}
	// Output:
	// C4 0/1 4/1
	// D4 4/1 6/1
}

// Four bars of 3/4 and three bars of 4/4 share only their outer barlines in
// [0, 3]; their constant full bars repeat a common barline every 3 whole notes.
func ExampleScore_CommonBarlines() {
	piano := instrument.MustNew(instrument.Piano())
	ensemble := score.MustNew(exampleClock(60))
	ensemble, a := ensemble.MustAdd(examplePart(piano, 3, 4, 4))
	ensemble, b := ensemble.MustAdd(examplePart(piano, 4, 4, 3))

	barlines, err := ensemble.CommonBarlines(duration.MustNewPosition(0, 1), duration.MustNewPosition(3, 1), a, b)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, line := range barlines {
		fmt.Print(line.Position)
		for _, boundary := range line.Boundaries {
			if boundary.PreviousBar != nil {
				fmt.Print(" after bar ", *boundary.PreviousBar)
			} else {
				fmt.Print(" before bar ", *boundary.NextBar)
			}
		}
		fmt.Println()
	}
	fmt.Println(ensemble.MustBarlinePeriod(a, b))
	// Output:
	// 0/1 before bar 1 before bar 1
	// 3/1 after bar 4 after bar 3
	// 3/1
}

// A meter change applies to every part at once. The report lists every
// common-map mark: the initial tempo stays at 0, and the change at the start
// of bar 2 moves with that bar to 3/4. Notes stay in their bars, so an
// overflowing bar rejects the whole proposal.
func ExampleScore_ChangeMeter() {
	piano := instrument.MustNew(instrument.Piano())
	clock := exampleClock(60).MustWithChange(tempomap.MustNewMain(
		tempomap.MustAt(duration.MustNewPosition(1, 1)),
		tempo.MustNewQuarter(fraction.MustNew(120, 1)),
	))
	ensemble := score.MustNew(clock)
	ensemble, _ = ensemble.MustAdd(examplePart(piano, 4, 4, 2))
	ensemble, _ = ensemble.MustAdd(examplePart(piano, 4, 4, 2))

	proposal, err := ensemble.ChangeMeter(1, 1, meter.MustNew(3, 4))
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, move := range proposal.Marks {
		fmt.Println(move.From, "->", move.To)
	}
	fmt.Println(proposal.Score.MustEnd(), ensemble.MustEnd())

	full := examplePart(piano, 4, 4, 2,
		exampleTone(piano, "C4", duration.Quarter), exampleTone(piano, "D4", duration.Quarter),
		exampleTone(piano, "E4", duration.Quarter), exampleTone(piano, "F4", duration.Quarter))
	crowded, _ := score.MustNew(clock).MustAdd(full)
	_, err = crowded.ChangeMeter(1, 1, meter.MustNew(3, 4))
	fmt.Println(errors.Is(err, track.ErrOverflow))
	// Output:
	// 0/1 -> 0/1
	// 1/1 -> 3/4
	// 7/4 2/1
	// true
}
