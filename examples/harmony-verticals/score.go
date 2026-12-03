package main

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

// Each score has its own part and voice keys. Resolve them to written labels
// before comparing the two paths.
type labeledScore struct {
	score *score.Score
	parts map[score.PartID]partSource
}

type partSource struct {
	label   string
	address func(track.Place) (string, error)
}

func importScore(path string, initial tempo.Tempo) (labeledScore, error) {
	result, err := musicxml.ImportFile(path, musicxml.WithInitialTempo(initial))
	if err != nil {
		return labeledScore{}, fmt.Errorf("import: %w", err)
	}
	if result == nil || result.Score == nil {
		return labeledScore{}, errors.New("import did not produce a score")
	}

	clock, err := result.Score.Map()
	if err != nil {
		return labeledScore{}, fmt.Errorf("read tempo map: %w", err)
	}
	got, err := clock.Initial()
	if err != nil {
		return labeledScore{}, fmt.Errorf("read initial tempo: %w", err)
	}
	if !got.Equal(initial) {
		return labeledScore{}, fmt.Errorf("initial tempo: got %v, want %v", got, initial)
	}

	ids, err := result.Score.Parts()
	if err != nil {
		return labeledScore{}, fmt.Errorf("list score parts: %w", err)
	}
	if len(ids) != len(result.Parts) {
		return labeledScore{}, fmt.Errorf("score has %d parts with %d file sources", len(ids), len(result.Parts))
	}
	parts := make(map[score.PartID]partSource, len(ids))
	for i, id := range ids {
		// Both lists are in part-list order. The label itself comes from the file.
		part := result.Parts[i]
		parts[id] = partSource{part.File.ID, func(place track.Place) (string, error) {
			voice, ok := part.Voice(place.Voice)
			if !ok || voice.Kind != musicxml.VoiceFromFile || voice.Value == "" {
				return "", fmt.Errorf("part %q bar %d event %d has no written voice label", part.File.ID, place.Bar, place.Index)
			}
			measure, ok := part.Measure(place.Bar)
			if !ok || measure.Number == "" {
				return "", fmt.Errorf("part %q bar %d has no written measure number", part.File.ID, place.Bar)
			}
			return fmt.Sprintf("%s/%s/%s/%d", part.File.ID, voice.Value, measure.Number, place.Index), nil
		}}
	}
	return labeledScore{result.Score, parts}, nil
}

type writtenNote struct {
	name   spelling.Spelling
	tieOut bool
}

func buildScore(quarter duration.Written, initial tempo.Tempo) (labeledScore, error) {
	clock, err := tempomap.New(initial)
	if err != nil {
		return labeledScore{}, fmt.Errorf("create tempo map: %w", err)
	}
	music, err := score.New(clock)
	if err != nil {
		return labeledScore{}, fmt.Errorf("create score: %w", err)
	}
	signature, err := meter.New(2, 4)
	if err != nil {
		return labeledScore{}, fmt.Errorf("create meter: %w", err)
	}
	grid, err := measure.New(signature)
	if err != nil {
		return labeledScore{}, fmt.Errorf("create measure grid: %w", err)
	}
	grid, err = grid.WithBarCount(1)
	if err != nil {
		return labeledScore{}, fmt.Errorf("set measure count: %w", err)
	}
	length, err := event.WrittenDuration(quarter)
	if err != nil {
		return labeledScore{}, fmt.Errorf("create event duration: %w", err)
	}

	parts := make(map[score.PartID]partSource, 2)
	for _, record := range []struct {
		part  string
		notes []writtenNote
	}{
		{"P1", []writtenNote{{spelling.C(), true}, {spelling.C(), false}}},
		{"P2", []writtenNote{{spelling.G(), false}, {spelling.F(), false}}},
	} {
		part, voice, err := buildPart(grid, length, record.notes)
		if err != nil {
			return labeledScore{}, fmt.Errorf("build part %s: %w", record.part, err)
		}
		next, id, err := music.Add(part)
		if err != nil {
			return labeledScore{}, fmt.Errorf("add part %s: %w", record.part, err)
		}
		music = next
		parts[id] = partSource{record.part, func(place track.Place) (string, error) {
			if place.Voice != voice || place.Bar != 1 {
				return "", fmt.Errorf("part %s bar %d event %d has no matching written address", record.part, place.Bar, place.Index)
			}
			return fmt.Sprintf("%s/1/1/%d", record.part, place.Index), nil
		}}
	}
	return labeledScore{music, parts}, nil
}

func buildPart(grid measure.Grid, length event.Duration, notes []writtenNote) (*track.Track, track.VoiceID, error) {
	piano, err := instrument.New(instrument.Piano())
	if err != nil {
		return nil, track.VoiceID{}, fmt.Errorf("create piano: %w", err)
	}
	part, err := track.New(piano, grid)
	if err != nil {
		return nil, track.VoiceID{}, fmt.Errorf("create track: %w", err)
	}
	voices, err := part.Voices()
	if err != nil {
		return nil, track.VoiceID{}, fmt.Errorf("list voices: %w", err)
	}
	if len(voices) != 1 {
		return nil, track.VoiceID{}, fmt.Errorf("new track has %d voices, want 1", len(voices))
	}

	events := make([]*event.Event, 0, len(notes))
	for index, written := range notes {
		n, err := note.FromASPN(written.name, 4, cents.Zero(), nil)
		if err != nil {
			return nil, track.VoiceID{}, fmt.Errorf("create note for event %d: %w", index, err)
		}
		content, err := event.NoteContent(n)
		if err != nil {
			return nil, track.VoiceID{}, fmt.Errorf("create content for event %d: %w", index, err)
		}
		var marks event.Marks
		if written.tieOut {
			marks.Ties = []int{0}
		}
		entry, err := event.New(content, length, marks)
		if err != nil {
			return nil, track.VoiceID{}, fmt.Errorf("create event %d: %w", index, err)
		}
		events = append(events, entry)
	}
	voice := voices[0]
	// Insert the complete measure so the continuation exists when the tie is checked.
	written, err := part.Splice(voice, 1, 0, 0, events...)
	if err != nil {
		return nil, track.VoiceID{}, fmt.Errorf("write measure 1: %w", err)
	}
	return written, voice, nil
}
