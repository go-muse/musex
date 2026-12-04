package harmony_test

import (
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func progressionImported(t *testing.T, path string) *musicxml.Result {
	t.Helper()
	got, err := musicxml.ImportFile(path, musicxml.WithPitchMode(musicxml.PitchWritten), musicxml.WithInitialTempo(progressionTempo()))
	require.NoError(t, err)
	require.NotNil(t, got)
	require.NotNil(t, got.Score)
	require.NotEmpty(t, got.Parts)
	require.Len(t, got.Parts[0].Keys, 1)
	key, ok := got.Parts[0].Keys[0].Signature()
	require.True(t, ok)
	require.NotNil(t, key.Fifths)
	// The file records G major. The request supplies the C-major context.
	assert.Equal(t, 1, *key.Fifths)
	return got
}

type progressionAddress struct {
	part, voice, bar, event, occurrence int
	offset                              duration.Position
	start, end                          duration.Position
}

func progressionAddresses(t *testing.T, s *score.Score, notes []harmony.LocatedNote) []progressionAddress {
	t.Helper()
	parts := s.MustParts()
	partOrdinals := make(map[score.PartID]int, len(parts))
	for i, id := range parts {
		partOrdinals[id] = i + 1
	}
	var addresses []progressionAddress
	for _, n := range notes {
		ordinal := partOrdinals[n.Source.Part]
		require.Positive(t, ordinal)
		voices := s.MustPart(n.Source.Part).MustVoices()
		place := n.Source.Occurrence.Place
		voiceOrdinal := 0
		for i, voice := range voices {
			if voice == place.Voice {
				voiceOrdinal = i + 1
				break
			}
		}
		require.Positive(t, voiceOrdinal)
		assert.Equal(t, place.Bar, n.Address.MustBar())
		addresses = append(addresses, progressionAddress{part: ordinal, voice: voiceOrdinal, bar: place.Bar,
			event: place.Index, occurrence: n.Source.Occurrence.NoteIndex, offset: n.Address.MustOffset(), start: n.Start, end: n.End})
	}
	return addresses
}

func progressionRemapMetric(t *testing.T, s *score.Score, findings []harmony.Finding) []harmony.Finding {
	t.Helper()
	parts := s.MustParts()
	out := append([]harmony.Finding(nil), findings...)
	for i, f := range out {
		if len(f.Metric) == 0 {
			continue
		}
		out[i].Metric = append([]harmony.MetricComparison(nil), f.Metric...)
		for j, m := range out[i].Metric {
			assert.Contains(t, parts, m.Part)
			// This fixture has a single part, so the part ordinal is always one.
			require.Len(t, parts, 1)
			out[i].Metric[j].Part = score.PartID{}
		}
	}
	return out
}

// K-10: compare the full musical results and separately match their score-local addresses.
func TestAnalyzeProgressionMusicXML(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"cadence", "suspension"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			imported := progressionImported(t, "testdata/progression-"+name+".musicxml")
			var manual, xml harmony.ProgressionRequest
			if name == "cadence" {
				manual = progressionCadence()
				lines := progressionCadenceLines()
				for i := range lines {
					lines[i][0] = append(lines[i][0], progressionNote{base: duration.Quarter})
				}
				manual.Score, _ = progressionScore(progressionFourFour(), lines...)
				xml = manual
				xml.Score = imported.Score
			} else {
				grid := measure.MustNew(meter.FourFour()).MustWithBarCount(2)
				line := progressionLine{
					{{base: duration.Half}, {base: duration.Quarter}, {pitch: "C4", base: duration.Quarter, tie: true}},
					{{pitch: "C4", base: duration.Sixteenth}, {pitch: "B3", base: duration.Sixteenth},
						{base: duration.Eighth}, {base: duration.Quarter}, {base: duration.Half}},
				}
				var parts []score.PartID
				manual.Score, parts = progressionScore(grid, line)
				manual.Sections = []harmony.HarmonicSection{progressionSection(12, 16, progressionSupport("C", progressionMajor)),
					progressionSection(16, 18, progressionSupport("G", progressionMajor))}
				manual.Contexts = []harmony.ContextSpan{{Start: duration.Origin(), Context: progressionContext("C", "ionian")}}
				manual.Metric = []harmony.MetricPair{{Part: parts[0], A: progressionTick(16), B: progressionTick(17), Relation: "stronger"}}
				xml = manual
				xml.Score = imported.Score
				xml.Metric = append([]harmony.MetricPair(nil), manual.Metric...)
				xml.Metric[0].Part = imported.Score.MustParts()[0]
			}

			direct := progressionAnalyze(t, manual)
			got := progressionAnalyze(t, xml)
			assert.Equal(t, direct.Frames, got.Frames)
			assert.ElementsMatch(t, progressionRemapMetric(t, manual.Score, direct.Findings), progressionRemapMetric(t, xml.Score, got.Findings))
			require.Len(t, got.Sounds, len(direct.Sounds))
			for i, sound := range got.Sounds {
				want := direct.Sounds[i]
				assert.True(t, want.Pitch.Equal(sound.Pitch), "sound %d", i)
				assert.True(t, want.Start.Equal(sound.Start), "sound %d start", i)
				assert.True(t, want.End.Equal(sound.End), "sound %d end", i)
				assert.Equal(t, progressionAddresses(t, manual.Score, want.Sources), progressionAddresses(t, xml.Score, sound.Sources), "sound %d sources", i)
			}
			if name == "cadence" {
				progressionRomans(t, got, "IV", "V7", "I")
				require.Len(t, got.Sounds, 12)
				for _, school := range []string{"OMT", "AM"} {
					progressionFinding(t, got, school, "transition", "resolve-tonic", "confirmed", progressionPath(1, 2))
				}
			} else {
				require.Len(t, got.Sounds, 2)
				require.Len(t, got.Sounds[0].Sources, 2)
				assert.Equal(t, measure.MustNewAddress(1, progressionTick(12)), got.Sounds[0].Sources[0].Address)
				assert.Equal(t, measure.MustNewAddress(2, duration.Origin()), got.Sounds[0].Sources[1].Address)
				progressionGesture(t, got, "suspension", "confirmed", progressionPath(0, 1), 16, 17)
			}
		})
	}
}
