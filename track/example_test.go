package track_test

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
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

func exampleNote(piano *instrument.Instrument, pitch string, base duration.Base, marks event.Marks) *event.Event {
	d := event.MustWrittenDuration(duration.MustNewWritten(base, 0))
	return event.MustNew(event.MustNoteContent(note.MustParsePitch(piano, pitch)), d, marks)
}

func exampleEntryText(e track.Entry) string {
	name := "rest"
	if e.Event.Kind() == event.KindNote {
		name = e.Event.MustContent().MustNote().MustFormat()
	}
	return fmt.Sprintf("%s [%s, %s) tied %t", name, e.Time.Start, e.Time.End, len(e.Event.MustMarks().Ties) > 0)
}

// At finds a positive event, including an explicit rest, in its half-open
// interval; the unrecorded remainder of the bar has no event.
func ExampleTrack_At() {
	piano := instrument.MustNew(instrument.Piano())
	part := track.MustNew(piano, measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1))
	upper := part.MustVoices()[0]
	quarterRest := event.MustNew(event.RestContent(),
		event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), event.Marks{})
	part = part.MustSplice(upper, 1, 0, 0, exampleNote(piano, "C4", duration.Quarter, event.Marks{}), quarterRest)

	for _, at := range []duration.Position{
		duration.MustNewPosition(1, 8), duration.MustNewPosition(1, 4), duration.MustNewPosition(3, 4),
	} {
		entry, found, err := part.At(upper, at)
		if err != nil {
			fmt.Println(err)
			return
		}
		if !found {
			fmt.Println(at, "empty")
			continue
		}
		fmt.Println(at, exampleEntryText(entry))
	}
	// Output:
	// 1/8 C4 [0/1, 1/4) tied false
	// 1/4 rest [1/4, 1/2) tied false
	// 3/4 empty
}

// Two tied half notes are two written entries but one sound that keeps both
// original occurrences.
func ExampleTrack_Sounds() {
	piano := instrument.MustNew(instrument.Piano())
	part := track.MustNew(piano, measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1))
	upper := part.MustVoices()[0]
	part = part.MustSplice(upper, 1, 0, 0,
		exampleNote(piano, "C4", duration.Half, event.Marks{Ties: []int{0}}),
		exampleNote(piano, "C4", duration.Half, event.Marks{}))

	sounds, err := part.Sounds()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(part.MustEntries(upper, 1)), len(sounds))
	s := sounds[0]
	fmt.Println(s.Note.MustFormat(), s.Time.Start, s.Time.End, len(s.Parts))
	// Output:
	// 2 1
	// C4 0/1 1/1 2
}

// Three quarters and a half do not fit one bar of 4/4. WriteEvents divides the
// half at the barline and ties its parts; a plain Splice reports the overflow.
func ExampleTrack_WriteEvents() {
	piano := instrument.MustNew(instrument.Piano())
	part := track.MustNew(piano, measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(2))
	upper := part.MustVoices()[0]
	events := []*event.Event{
		exampleNote(piano, "C4", duration.Quarter, event.Marks{}),
		exampleNote(piano, "D4", duration.Quarter, event.Marks{}),
		exampleNote(piano, "E4", duration.Quarter, event.Marks{}),
		exampleNote(piano, "F4", duration.Half, event.Marks{}),
	}

	_, err := part.Splice(upper, 1, 0, 0, events...)
	fmt.Println(errors.Is(err, track.ErrOverflow))

	start := measure.MustNewAddress(1, duration.MustNewPosition(0, 1))
	proposal, err := part.WriteEvents(upper, start, events, track.WriteOptions{})
	if err != nil {
		fmt.Println(err)
		return
	}
	for bar := 1; bar <= 2; bar++ {
		for _, entry := range proposal.Track.MustEntries(upper, bar) {
			fmt.Println(bar, exampleEntryText(entry))
		}
	}
	// Output:
	// true
	// 1 C4 [0/1, 1/4) tied false
	// 1 D4 [1/4, 1/2) tied false
	// 1 E4 [1/2, 3/4) tied false
	// 1 F4 [3/4, 1/1) tied true
	// 2 F4 [1/1, 5/4) tied false
}

// With quarter = 120, a quarter note at the start of bar 25 of 4/4 begins at
// position 24 and 48 seconds and ends at position 97/4 and 48.5 seconds.
func ExampleTrack_SoundSeconds() {
	piano := instrument.MustNew(instrument.Piano())
	grid := measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(25)
	part := track.MustNew(piano, grid)
	upper := part.MustVoices()[0]
	part = part.MustSplice(upper, 25, 0, 0, exampleNote(piano, "C4", duration.Quarter, event.Marks{}))
	clock := track.Clock{Map: tempomap.MustNewMeasured(grid, tempo.MustNewQuarter(fraction.MustNew(120, 1)))}
	part = part.MustEdit(track.Edit{Clock: &clock})

	sounds, err := part.SoundSeconds(3, rounding.HalfUp)
	if err != nil {
		fmt.Println(err)
		return
	}
	s := sounds[0]
	fmt.Println(s.Sound.Time.Start, s.Sound.Time.End)
	fmt.Println(s.Start.MustValue(), s.End.MustValue())
	// Output:
	// 24/1 97/4
	// 48/1 97/2
}

// A one-second hold after the final bar sustains the ending whole note: with
// quarter = 60 it ends at 5 seconds, while the record still ends at position 1.
// The fermata sign alone would add no seconds.
func ExampleTrack_SoundSeconds_finalHold() {
	piano := instrument.MustNew(instrument.Piano())
	grid := measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(1)
	part := track.MustNew(piano, grid)
	upper := part.MustVoices()[0]
	part = part.MustSplice(upper, 1, 0, 0, exampleNote(piano, "C4", duration.Whole, event.Marks{}))
	clock := track.Clock{
		Map:      tempomap.MustNewMeasured(grid, tempo.MustNewQuarter(fraction.MustNew(60, 1))),
		BarHolds: []track.BarHold{{AfterBar: 1, Seconds: tempo.MustNewSeconds(1, 1)}},
	}
	part = part.MustEdit(track.Edit{Clock: &clock})

	s := part.MustSoundSeconds(0, rounding.HalfUp)[0]
	fmt.Println(s.End.MustValue(), part.MustVoiceEnd(upper))
	// Output:
	// 5/1 1/1
}

// Two explicit one-bar rests become one measured rest over two bars, keeping
// the fermata of the second at its end; UnpackRest restores the bar rests.
func ExampleTrack_PackRests() {
	piano := instrument.MustNew(instrument.Piano())
	part := track.MustNew(piano, measure.MustNew(meter.MustNew(4, 4)).MustWithBarCount(2))
	upper := part.MustVoices()[0]
	barRest := func(fermata bool) *event.Event {
		return event.MustNew(event.RestContent(), event.MustMeasureDuration(1), event.Marks{Fermata: fermata})
	}
	part = part.MustSplice(upper, 1, 0, 0, barRest(false)).MustSplice(upper, 2, 0, 0, barRest(true))

	proposal, err := part.PackRests(upper, 1, 2)
	if err != nil {
		fmt.Println(err)
		return
	}
	packed := proposal.Track
	entry := packed.MustEntries(upper, 1)[0]
	fmt.Println(len(packed.MustEntries(upper, 1)), len(packed.MustEntries(upper, 2)))
	fmt.Println(entry.Time.Start, entry.Time.End, entry.Event.MustMarks().Fermata)

	unpacked := packed.MustUnpackRest(entry.Place).Track
	for bar := 1; bar <= 2; bar++ {
		fmt.Println(bar, unpacked.MustEntries(upper, bar)[0].Event.MustMarks().Fermata)
	}
	// Output:
	// 1 0
	// 0/1 2/1 true
	// 1 false
	// 2 true
}
