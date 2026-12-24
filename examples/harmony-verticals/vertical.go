package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/sonority/hindemith"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
)

type soundingNote struct {
	part      string
	note      note.Note
	addresses []string
}

type vertical struct {
	notes [2]soundingNote
	dyad  hindemith.Dyad
}

type reference struct {
	position duration.Position
	label    string
	notes    [2]soundingNote
	name     string
	series   int
	root     note.Note
}

func referenceVerticals() [2]reference {
	c4 := note.MustFromASPN(spelling.C(), 4, cents.Zero(), nil)
	g4 := note.MustFromASPN(spelling.G(), 4, cents.Zero(), nil)
	f4 := note.MustFromASPN(spelling.F(), 4, cents.Zero(), nil)
	tiedC := soundingNote{"P1", c4, []string{"P1/1/1/0", "P1/1/1/1"}}
	return [2]reference{
		{
			position: duration.Origin(),
			label:    "0",
			notes:    [2]soundingNote{tiedC, {"P2", g4, []string{"P2/1/1/0"}}},
			name:     "perfect fifth",
			series:   3,
			root:     c4,
		},
		{
			position: duration.MustNewPosition(3, 8),
			label:    "3/8",
			notes:    [2]soundingNote{tiedC, {"P2", f4, []string{"P2/1/1/1"}}},
			name:     "perfect fourth",
			series:   4,
			root:     f4,
		},
	}
}

func analyzeVertical(data labeledScore, position duration.Position) (vertical, error) {
	sounds, err := data.score.SoundingAt(position)
	if err != nil {
		return vertical{}, fmt.Errorf("select sounding notes: %w", err)
	}
	if len(sounds) == 0 {
		return vertical{}, errors.New("empty vertical: no sounding notes")
	}
	if len(sounds) != 2 {
		return vertical{}, fmt.Errorf("got %d sounding notes, want 2", len(sounds))
	}

	var notes [2]soundingNote
	for i, sound := range sounds {
		part, ok := data.parts[sound.Part]
		if !ok || part.label == "" {
			return vertical{}, errors.New("sound has no written part label")
		}
		if len(sound.Sound.Parts) == 0 {
			return vertical{}, fmt.Errorf("sound in part %s has no source events", part.label)
		}
		addresses := make([]string, 0, len(sound.Sound.Parts))
		for _, source := range sound.Sound.Parts {
			address, err := part.address(source.Place)
			if err != nil {
				return vertical{}, fmt.Errorf("resolve source address: %w", err)
			}
			addresses = append(addresses, address)
		}
		notes[i] = soundingNote{part.label, sound.Sound.Note, addresses}
	}
	// SoundingAt orders by attack first. Use part labels for the printed dyad.
	if notes[0].part > notes[1].part {
		notes[0], notes[1] = notes[1], notes[0]
	}
	dyad, err := hindemith.AnalyzeDyad(system.Traditional(), notes[0].note, notes[1].note)
	if err != nil {
		return vertical{}, fmt.Errorf("analyze dyad: %w", err)
	}
	return vertical{notes, dyad}, nil
}

func (v vertical) check(want reference) error {
	for i, got := range v.notes {
		expected := want.notes[i]
		if !got.note.Equal(expected.note) {
			return fmt.Errorf("sounding note in part %s: got %s, want %s", got.part, got.note, expected.note)
		}
		if !slices.Equal(got.addresses, expected.addresses) {
			return fmt.Errorf("source addresses in part %s: got %v, want %v", got.part, got.addresses, expected.addresses)
		}
	}
	if v.dyad.Name() != want.name || v.dyad.Series() != want.series {
		return fmt.Errorf("dyad: got %s (Series II %d), want %s (Series II %d)", v.dyad.Name(), v.dyad.Series(), want.name, want.series)
	}
	if !v.dyad.HasRoot() {
		return fmt.Errorf("dyad has no root, want %s", want.root)
	}
	if root := v.dyad.Root(); !root.Equal(want.root) {
		return fmt.Errorf("dyad root: got %s, want %s", root, want.root)
	}
	return nil
}

func (v vertical) format() (string, error) {
	var notes [2]string
	for i, sound := range v.notes {
		label, err := noteLabel(sound.note)
		if err != nil {
			return "", err
		}
		notes[i] = fmt.Sprintf("%s [%s]", label, strings.Join(sound.addresses, ","))
	}
	root, err := noteLabel(v.dyad.Root())
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s | %s | %s | Series II %d | root %s", notes[0], notes[1], v.dyad.Name(), v.dyad.Series(), root), nil
}

func noteLabel(n note.Note) (string, error) {
	octave, err := n.ASPN()
	if err != nil {
		return "", fmt.Errorf("read ASPN octave: %w", err)
	}
	return fmt.Sprintf("%s%d", n.Spelling(), octave), nil
}
