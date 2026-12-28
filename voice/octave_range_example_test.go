package voice_test

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/pitch"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/voice"
)

func ExampleLine_OctaveFoldsIn() {
	q := voice.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0))
	l := voice.MustNew(
		voice.MustNewSound(note.MustFromASPN(spelling.C(), 4, cents.Zero(), nil), q),
		voice.MustNewSound(note.MustFromASPN(spelling.E(), 4, cents.Zero(), nil), q),
		voice.MustNewSound(note.MustFromASPN(spelling.G(), 4, cents.Zero(), nil), q),
	)
	r := instrument.MustNewRange(pitch.MustFromASPN(spelling.C(), 3), pitch.MustFromASPN(spelling.B(), 3))
	variants, err := l.OctaveFoldsIn(system.Traditional(), r)
	if err != nil {
		fmt.Println(err)
		return
	}
	for moved := range variants {
		for _, n := range moved.MustNotes() {
			fmt.Printf("%s%d ", n.Spelling(), n.MustASPN())
		}
		fmt.Println()
	}
	// Output: C3 E3 G3
}

func ExampleLine_OctaveFoldsIn_multiple() {
	q := voice.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0))
	l := voice.MustNew(voice.MustNewSound(note.MustFromASPN(spelling.C(), 4, cents.Zero(), nil), q))
	r := instrument.MustNewRange(pitch.MustFromASPN(spelling.C(), 3), pitch.MustFromASPN(spelling.C(), 5))
	variants, err := l.OctaveFoldsIn(system.Traditional(), r)
	if err != nil {
		fmt.Println(err)
		return
	}
	for moved := range variants {
		fmt.Println(moved.MustNotes()[0].MustASPN())
	}
	// Output:
	// 3
	// 4
	// 5
}

func ExampleLine_MustOctaveFoldsIn() {
	q := voice.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0))
	l := voice.MustNew(voice.MustNewSound(note.MustFromASPN(spelling.C(), 4, cents.Zero(), nil), q))
	r := instrument.MustNewRange(pitch.MustFromASPN(spelling.C(), 3), pitch.MustFromASPN(spelling.C(), 5))
	variants := l.MustOctaveFoldsIn(system.Traditional(), r)
	for range 2 {
		for moved := range variants {
			fmt.Println(moved.MustNotes()[0].MustASPN())
			break
		}
	}
	// Output:
	// 3
	// 3
}

func ExampleLine_OctaveFoldsIn_noSounds() {
	r := instrument.MustNewRange(pitch.MustFromASPN(spelling.C(), 3), pitch.MustFromASPN(spelling.B(), 3))
	_, err := voice.MustNew().OctaveFoldsIn(system.Traditional(), r)
	fmt.Println(errors.Is(err, voice.ErrNoSounds))
	// Output: true
}
