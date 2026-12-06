package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaterialMeasureRestKeepsSourceDurationTypeAndMeasureFlag(t *testing.T) {
	t.Parallel()
	fixture := onePart(materialBar(measureRest("4").withAttrs(` id="subject"`)))
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		m := material(t, r.Notation, "subject")
		require.NotNil(t, m.Rest)
		assert.Equal(t, new(mx.YesNo("yes")), m.Rest.Measure)
		assert.Nil(t, m.Rhythm.Type)
		assertMaterialTime(t, m, "0/1", "1/4", "1/4")
		assert.Equal(t, new(float64(4)), m.Time.SourceDuration)
		assert.Empty(t, materialSlice(t, r, m.Time.Start.Measure, fraction.MustNew(1, 2)), "source rest is not stretched to the projected whole-bar rest")
		p, err := r.Notation.Projections(m.Node)
		require.NoError(t, err)
		require.Len(t, p, 1)
		ev := r.Parts[0].Track.MustEntries(p[0].Place.Voice, 1)[p[0].Place.Index].Event
		assert.Empty(t, ev.MustNoteLengths())
	})
}

func TestMaterialEffectivePitchModeAndMicrotoneRemainIndependentOfSource(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, diatonic, alter, want string
		requested, effective        musicxml.PitchMode
	}{
		{"sounding", "-1", "", "B(-1)3", musicxml.PitchSounding, musicxml.PitchSounding},
		{"written", "-1", "", "C4", musicxml.PitchWritten, musicxml.PitchWritten},
		{"fallback", "", "", "C4", musicxml.PitchSounding, musicxml.PitchWritten},
		{"microtone", "-1", "0.5", "B(-1)3{50}", musicxml.PitchSounding, musicxml.PitchSounding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			n := c4("4", "whole").withAttrs(` id="subject"`)
			if tc.alter != "" {
				n = n.withAlter(tc.alter)
			}
			fixture := transposed([]string{tr(tc.diatonic, "-2")}, n)
			for _, tw := range []bool{false, true} {
				r := notationImport(t, fixture, tw, musicxml.WithPitchMode(tc.requested), musicxml.WithInitialTempo(quarterTempo(60)))
				m := material(t, r.Notation, "subject")
				assert.Equal(t, tc.effective, m.PitchMode)
				assert.Equal(t, tc.effective, r.Parts[0].PitchMode)
				assert.Equal(t, tc.want, noteText(m.Note))
				require.NotNil(t, m.Pitch)
				assert.Equal(t, mx.Step("C"), m.Pitch.Step)
				assert.Equal(t, mx.Octave(4), m.Pitch.Octave)
				require.NotNil(t, r.Score)
				timed := r.Score.MustSoundSeconds(6, rounding.HalfEven)
				require.Len(t, timed, 1)
				assertExactSeconds(t, tempo.MustNewSeconds(4, 1), timed[0].End, "own note end")
			}
		})
	}
}

func TestMaterialAmbiguousPayloadAndUnavailablePitchArePreserved(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(materialBar(c4("4", "quarter").asCue().withAttrs(` id="subject"`)))
			text := fixture.partwise()
			if tw {
				text = fixture.timewise()
			}
			for _, ambiguous := range []bool{false, true} {
				doc := decodeText(t, text)
				input := notationAliasCarriers(t, doc)
				require.Len(t, input.notes, 1)
				if ambiguous {
					input.notes[0].Unpitched = &mx.Unpitched{}
				} else {
					input.notes[0].Pitch.Step = mx.Step("invalid")
				}
				r, err := musicxml.Import(doc, musicxml.WithReport(false))
				require.NoError(t, err)
				m := material(t, r.Notation, "subject")
				require.NotNil(t, m.Pitch)
				if ambiguous {
					assert.Equal(t, musicxml.MaterialAmbiguous, m.Kind)
					require.NotNil(t, m.Unpitched)
					assert.Equal(t, musicxml.PlaybackUnavailable, m.Playback)
					notationProblem(t, r.Notation, m.Node, "material-payload-ambiguous")
				} else {
					assert.Equal(t, musicxml.MaterialPitch, m.Kind)
					assert.False(t, m.Note.IsValid())
					assert.Zero(t, m.PitchMode)
					notationProblem(t, r.Notation, m.Node, "material-pitch-unavailable")
				}
				assertMaterialTime(t, m, "0/1", "1/4", "1/4")
				assert.Len(t, materialSlice(t, r, m.Time.Start.Measure, fraction.Zero()), 1)
			}
		})
	}
}

func TestMaterialKeepsExistingFullNumericAndStructuralRefusals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		fixture xdoc
		cause   error
	}{
		{"missing divisions", docNoDivisions(), musicxml.ErrInconsistent},
		{"backup before start", docBackupBeforeStart(), musicxml.ErrInconsistent},
		{"zero duration", docZeroDuration(), musicxml.ErrInconsistent},
		{"zero divisions", docZeroDivisions(), musicxml.ErrInconsistent},
		{"overflow", docHugeDuration(), musicxml.ErrOutOfRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, tw := range []bool{false, true} {
				for _, report := range []bool{false, true} {
					text := tc.fixture.partwise()
					if tw {
						text = tc.fixture.timewise()
					}
					r, err := musicxml.Import(decodeText(t, text), musicxml.WithReport(report))
					assert.Nil(t, r)
					assert.ErrorIs(t, err, tc.cause)
				}
			}
		})
	}
}

func TestMaterialProblemsRetainRelatedSourceAddresses(t *testing.T) {
	t.Parallel()
	materialForms(t, onePart(materialBar(c4("2", "eighth").withAttrs(` id="head"`), pitched("E", 4, "4", "quarter").withChord().withAttrs(` id="member"`))), func(t *testing.T, r *musicxml.Result) {
		m := material(t, r.Notation, "member")
		head := notationID(t, r.Notation, "head")
		rows, err := r.Notation.Problems()
		require.NoError(t, err)
		for _, p := range rows {
			seen := map[score.StructureID]bool{}
			for _, id := range p.Related {
				assert.NotZero(t, id)
				assert.False(t, seen[id])
				seen[id] = true
			}
			if p.Node == m.Node && p.Code == "material-chord-duration" {
				assert.Contains(t, p.Related, head)
			}
		}
		notationProblem(t, r.Notation, m.Node, "material-projection-unavailable")
	})
}

func TestMaterialNewProjectionWithUnavailablePitchRemainsReadable(t *testing.T) {
	t.Parallel()
	for _, placement := range []string{"unpitched head", "slash", "pitched head before slash"} {
		for _, tc := range []struct {
			name string
			n    xnote
			opts []musicxml.Option
		}{
			{"invalid pitch", pitched("invalid", 4, "2", "eighth"), nil},
			{"not admitted", c4("2", "eighth").withAlter("0.5"), []musicxml.Option{musicxml.WithMicrotones(musicxml.MicrotonesAlteration)}},
		} {
			t.Run(placement+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				n := tc.n.withStaff("1").withAttrs(` id="subject"`)
				var fixture xdoc
				switch placement {
				case "unpitched head":
					fixture = onePart(materialBar(unpitchedNote("4", "quarter").withStaff("1").withAttrs(` id="head"`), n.withChord()))
				case "pitched head before slash":
					fixture = onePart(materialBar(c4("4", "quarter").withStaff("1").withAttrs(` id="head"`), materialSlash("start", "1", ""), n.withChord()))
				default:
					fixture = onePart(materialBar(materialSlash("start", "1", ""), n))
				}
				for _, tw := range []bool{false, true} {
					for _, report := range []bool{false, true} {
						t.Run(fmt.Sprintf("timewise=%t/report=%t", tw, report), func(t *testing.T) {
							t.Parallel()
							opts := append([]musicxml.Option{musicxml.WithReport(report)}, tc.opts...)
							r := notationImport(t, fixture, tw, opts...)
							m := material(t, r.Notation, "subject")
							require.NotNil(t, m.Pitch)
							assert.Equal(t, mx.Step(tc.n.step), m.Pitch.Step)
							if tc.name == "not admitted" {
								assert.Equal(t, new(mx.Semitones(0.5)), m.Pitch.Alter)
							}
							assertMaterialTime(t, m, "0/1", "1/8", "1/8")
							assert.False(t, m.Note.IsValid())
							assert.Zero(t, m.PitchMode)
							assert.Equal(t, musicxml.PlaybackUnavailable, m.Playback)
							assert.Equal(t, musicxml.MaterialProjectionUnavailable, m.Projection)
							notationProblem(t, r.Notation, m.Node, "material-pitch-unavailable")
							notationProblem(t, r.Notation, m.Node, "material-projection-unavailable")
							projections, err := r.Notation.Projections(m.Node)
							require.NoError(t, err)
							assert.Empty(t, projections)
							assert.Contains(t, materialIDs(materialSlice(t, r, m.Time.Start.Measure, fraction.Zero())), m.Node)
							if placement != "slash" {
								assert.Equal(t, notationID(t, r.Notation, "head"), m.Head)
								assert.True(t, m.Chord)
								if placement == "pitched head before slash" {
									// The XML cursor has reached the marker, but this
									// chord slot's musical interval precedes its start.
									assert.Empty(t, m.Slash)
									head := material(t, r.Notation, "head")
									assertMaterialTime(t, head, "0/1", "1/4", "1/4")
									assert.Equal(t, musicxml.MaterialProjected, head.Projection)
									assert.Equal(t, "C4", noteText(head.Note))
									assert.Equal(t, []score.StructureID{head.Node, m.Node}, materialIDs(materialSlice(t, r, m.Time.Start.Measure, fraction.Zero())))
									sounds := r.Parts[0].Track.MustSounds()
									require.Len(t, sounds, 1)
									assert.Equal(t, "C4", noteText(sounds[0].Note))
									assert.Equal(t, "1/4", sounds[0].Time.End.String())
									markers, err := r.Notation.SlashMarkers(score.StructureScope{})
									require.NoError(t, err)
									require.Len(t, markers, 1)
									require.NotNil(t, markers[0].Point)
									assert.Equal(t, "1/4", markers[0].Point.Offset.String())
								}
							} else {
								require.Len(t, m.Slash, 1)
								assert.Equal(t, score.ResolutionResolved, m.Slash[0].Resolution)
								assert.Equal(t, score.ResolutionUnavailable, m.Slash[0].Applicability)
							}
						})
					}
				}
				// These ordinary notes were already on the mandatory path. New
				// source-only recovery must not turn those refusals into success.
				for _, tw := range []bool{false, true} {
					text := onePart(materialBar(n)).partwise()
					if tw {
						text = onePart(materialBar(n)).timewise()
					}
					res, err := musicxml.Import(decodeText(t, text), tc.opts...)
					assert.Nil(t, res)
					require.Error(t, err)
					if tc.name == "not admitted" {
						assert.ErrorIs(t, err, musicxml.ErrNoteNotAdmitted)
					}
				}
			})
		}
	}
}

func TestMaterialNewProjectionKeepsMandatoryDurationRefusals(t *testing.T) {
	t.Parallel()
	for _, placement := range []string{"unpitched head", "slash", "pitched head before slash"} {
		for _, sourceDuration := range []string{"", "0"} {
			t.Run(placement+"/duration="+sourceDuration, func(t *testing.T) {
				t.Parallel()
				n := c4(sourceDuration, "eighth").withStaff("1")
				var fixture xdoc
				switch placement {
				case "unpitched head":
					fixture = onePart(materialBar(unpitchedNote("4", "quarter").withStaff("1"), n.withChord()))
				case "pitched head before slash":
					fixture = onePart(materialBar(c4("4", "quarter").withStaff("1"), materialSlash("start", "1", ""), n.withChord()))
				default:
					fixture = onePart(materialBar(materialSlash("start", "1", ""), n))
				}
				for _, tw := range []bool{false, true} {
					for _, report := range []bool{false, true} {
						text := fixture.partwise()
						if tw {
							text = fixture.timewise()
						}
						res, err := musicxml.Import(decodeText(t, text), musicxml.WithReport(report))
						assert.Nil(t, res)
						assert.ErrorIs(t, err, musicxml.ErrInconsistent)
					}
				}
			})
		}
	}
}
