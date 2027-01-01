// Compare one pitch replacement across selected score findings, including ties.
// Run from the checkout root: GOWORK=off go run -mod=readonly ./examples/problemsolving/score-finding-diff
// See README.md for the complete input, address legend and expected JSON output.
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/polyphony/voiceleading"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"
)

type experiment struct {
	before, after *score.Score
	voices        []voiceleading.ScoreVoice
	labels        map[voiceleading.ScoreVoice]string
}

func main() {
	// Three independent quarter-note attacks. Lower A4 becomes E4.
	split := build(measure.MustNew(meter.MustNew(3, 4)).MustWithBarCount(1), [][][]*event.Event{
		{{tone("G4", false), tone("A4", false), tone("B4", false)}},
		{{tone("F4", false), tone("F4", false), tone("F4", false)}},
	})
	lower := split.voices[0]
	part := split.before.MustPart(lower.Part).MustSplice(lower.Voice, 1, 1, 1, tone("E4", false))
	split.after = split.before.MustReplace(lower.Part, part)
	result := summarize("split", split)

	// Bars 1 and 2 each contain one quarter. The outgoing tie crosses the barline.
	tie := build(measure.MustNew(meter.MustNew(1, 4)).MustWithBarCount(3), [][][]*event.Event{
		{{tone("C4", true)}, {tone("C4", false)}, {tone("D4", false)}},
		{{tone("G4", true)}, {tone("G4", false)}, {tone("A4", false)}},
	})
	lower = tie.voices[0]
	part = tie.before.MustPart(lower.Part).MustEdit(track.Edit{Bars: []track.BarEdit{
		{Voice: lower.Voice, Bar: 1, Events: []*event.Event{tone("E4", true)}},
		{Voice: lower.Voice, Bar: 2, Events: []*event.Event{tone("E4", false)}},
	}})
	tie.after = tie.before.MustReplace(lower.Part, part)
	result = append(result, summarize("tie", tie)...)

	output := struct {
		Scenario string   `json:"scenario"`
		Result   []string `json:"result"`
	}{"score-finding-diff", result}
	if err := json.MarshalWrite(os.Stdout, output); err != nil {
		panic(err)
	}
}

func build(grid measure.Grid, bars [][][]*event.Event) experiment {
	out := experiment{
		before: score.MustNew(tempomap.MustNew(tempo.MustNewQuarter(fraction.FromInt(120)))),
		labels: map[voiceleading.ScoreVoice]string{},
	}
	for i, record := range bars {
		part := track.MustNew(instrument.MustNew(instrument.Piano()), grid)
		v := part.MustVoices()[0]
		var edits []track.BarEdit
		for j, events := range record {
			edits = append(edits, track.BarEdit{Voice: v, Bar: j + 1, Events: events})
		}
		part = part.MustEdit(track.Edit{Bars: edits})
		var id score.PartID
		out.before, id = out.before.MustAdd(part)
		selected := voiceleading.ScoreVoice{Part: id, Voice: v}
		out.voices = append(out.voices, selected)
		out.labels[selected] = fmt.Sprintf("p%d/v1", i+1)
	}
	return out
}

func summarize(name string, x experiment) []string {
	diff := voiceleading.MustCompareScoreFindings(x.before, x.after, voiceleading.ScoreFindingOptions{
		Voices: x.voices, Mode: track.Exact, System: system.Traditional(),
		Checks: []voiceleading.ScoreFindingKind{
			voiceleading.FindingFifths, voiceleading.FindingOctaves,
			voiceleading.FindingCrossing, voiceleading.FindingOverlap,
		},
	})
	var result []string
	if c := diff.Change; c != nil {
		result = append(result, fmt.Sprintf("%s change voice=%d: %s->%s %s; before=%s; after=%s",
			name, c.Voice, pitch(c.Before), pitch(c.After), span(c.Before.Sound.Time), locations(c.Before, x.labels), locations(c.After, x.labels)))
	}
	for _, f := range diff.Disappeared {
		result = append(result, name+" disappeared "+finding(f))
	}
	for _, f := range diff.Appeared {
		result = append(result, name+" appeared "+finding(f))
	}
	for _, r := range diff.Retained {
		result = append(result, fmt.Sprintf("%s retained %s; %s -> %s; region=%s -> %s",
			name, place(r.Before.Place), vertical(r.Before.Crossing.Sources), vertical(r.After.Crossing.Sources), span(r.Before.Crossing.Region), span(r.After.Crossing.Region)))
	}
	if name == "tie" {
		for _, f := range diff.Disappeared {
			result = append(result, fmt.Sprintf("tie sources at %s: lower=%s; upper=%s",
				position(f.Place.Start), source(f.Transition.From[0], x.labels), source(f.Transition.From[1], x.labels)))
		}
	}
	return result
}

func tone(text string, tied bool) *event.Event {
	marks := event.Marks{}
	if tied {
		marks.Ties = []int{0}
	}
	return event.MustNew(event.MustNoteContent(note.MustParsePitch(settings.Standard(), text)),
		event.MustWrittenDuration(duration.MustNewWritten(duration.Quarter, 0)), marks)
}

func pitch(s score.Sound) string {
	return fmt.Sprintf("%s%d", s.Sound.Note.Spelling(), s.Sound.Note.MustASPN())
}
func position(p duration.Position) string { return strings.TrimSuffix(p.MustFraction().String(), "/1") }
func span(s track.Span) string            { return fmt.Sprintf("[%s,%s)", position(s.Start), position(s.End)) }
func vertical(s [2]score.Sound) string    { return pitch(s[0]) + "/" + pitch(s[1]) }

func place(p voiceleading.ScoreFindingPlace) string {
	kind := map[voiceleading.ScoreFindingKind]string{
		voiceleading.FindingFifths: "fifths", voiceleading.FindingOctaves: "octaves",
		voiceleading.FindingCrossing: "crossing", voiceleading.FindingOverlap: "overlap",
	}[p.Kind]
	if p.Direction == voiceleading.LowerAbovePreviousUpper {
		kind += " lower-above-previous-upper"
	}
	if p.Direction == voiceleading.UpperBelowPreviousLower {
		kind += " upper-below-previous-lower"
	}
	time := position(p.Start) + "->" + position(p.End)
	if p.Kind == voiceleading.FindingCrossing {
		time = span(track.Span{Start: p.Start, End: p.End})
	}
	return fmt.Sprintf("%s pair=%d,%d %s", kind, p.Pair.First, p.Pair.Second, time)
}

func finding(f voiceleading.ScoreFinding) string {
	if f.Place.Kind == voiceleading.FindingCrossing {
		return fmt.Sprintf("%s; %s; region=%s", place(f.Place), vertical(f.Crossing.Sources), span(f.Crossing.Region))
	}
	return fmt.Sprintf("%s; %s -> %s", place(f.Place), vertical(f.Transition.From), vertical(f.Transition.To))
}

func locations(s score.Sound, labels map[voiceleading.ScoreVoice]string) string {
	var out []string
	for _, occ := range s.Sound.Parts {
		p := occ.Place
		label := labels[voiceleading.ScoreVoice{Part: s.Part, Voice: p.Voice}]
		out = append(out, fmt.Sprintf("%s/%d/%d/%d", label, p.Bar, p.Index, occ.NoteIndex))
	}
	return strings.Join(out, ",")
}

func source(s score.Sound, labels map[voiceleading.ScoreVoice]string) string {
	return fmt.Sprintf("%s %s %s", pitch(s), span(s.Sound.Time), locations(s, labels))
}
