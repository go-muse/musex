package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func graceMaterialForms(t *testing.T, fixture xdoc, mutate func(*testing.T, mx.Document), check func(*testing.T, *musicxml.Result, bool)) {
	t.Helper()
	for _, tw := range []bool{false, true} {
		for _, report := range []bool{false, true} {
			t.Run(fmt.Sprintf("timewise=%t/report=%t", tw, report), func(t *testing.T) {
				t.Parallel()
				text := fixture.partwise()
				if tw {
					text = fixture.timewise()
				}
				doc := decodeText(t, text)
				if mutate != nil {
					mutate(t, doc)
				}
				r, err := musicxml.Import(doc, musicxml.WithReport(report))
				require.NoError(t, err)
				require.NotNil(t, r)
				check(t, r, report)
				if !report {
					assert.Empty(t, r.Report.Entries())
				}
			})
		}
	}
}

func TestMaterialAmbiguousGraceHasNoDeterminedProjection(t *testing.T) {
	t.Parallel()
	for _, placement := range []string{"standalone", "member", "head"} {
		for _, payload := range []string{"unpitched", "rest"} {
			t.Run(placement+"/"+payload, func(t *testing.T) {
				t.Parallel()
				subject := c4("", "eighth").asGrace("<grace/>").withStaff("1").withAttrs(` id="ambiguous"`)
				items := []any{subject}
				subjectIndex := 0
				if placement == "member" {
					items = []any{pitched("B", 4, "", "eighth").asGrace("<grace/>").withStaff("1").withAttrs(` id="head"`), subject.withChord()}
					subjectIndex = 1
				}
				if placement == "head" {
					items = append(items, pitched("E", 4, "", "eighth").asGrace("<grace/>").withChord().withStaff("1").withAttrs(` id="good-member"`))
				}
				items = append(items, c4("4", "quarter").withStaff("1").withAttrs(` id="main"`))
				graceMaterialForms(t, onePart(materialBar(items...)), func(t *testing.T, doc mx.Document) {
					t.Helper()
					input := notationAliasCarriers(t, doc)
					require.Greater(t, len(input.notes), subjectIndex)
					if payload == "unpitched" {
						input.notes[subjectIndex].Unpitched = &mx.Unpitched{DisplayStep: new(mx.Step("F")), DisplayOctave: new(mx.Octave(3))}
					} else {
						input.notes[subjectIndex].Rest = &mx.Rest{DisplayStep: new(mx.Step("F")), DisplayOctave: new(mx.Octave(3)), Measure: new(mx.YesNo("no"))}
					}
				}, func(t *testing.T, r *musicxml.Result, _ bool) {
					m := material(t, r.Notation, "ambiguous")
					assert.True(t, m.Grace)
					assert.False(t, m.Cue)
					assert.Equal(t, placement == "member", m.Chord)
					assert.Equal(t, musicxml.MaterialAmbiguous, m.Kind)
					assert.Equal(t, musicxml.PlaybackUnavailable, m.Playback)
					assert.Equal(t, musicxml.MaterialProjectionUnavailable, m.Projection)
					require.NotNil(t, m.Pitch)
					assert.Equal(t, mx.Step("C"), m.Pitch.Step)
					assert.Equal(t, mx.Octave(4), m.Pitch.Octave)
					if payload == "unpitched" {
						require.NotNil(t, m.Unpitched)
						assert.Equal(t, new(mx.Step("F")), m.Unpitched.DisplayStep)
						assert.Equal(t, new(mx.Octave(3)), m.Unpitched.DisplayOctave)
					} else {
						require.NotNil(t, m.Rest)
						assert.Equal(t, new(mx.Step("F")), m.Rest.DisplayStep)
						assert.Equal(t, new(mx.Octave(3)), m.Rest.DisplayOctave)
						assert.Equal(t, new(mx.YesNo("no")), m.Rest.Measure)
					}
					assertMaterialTime(t, m, "0/1", "0/1", "")
					assert.Nil(t, m.Time.SourceDuration)
					notationProblem(t, r.Notation, m.Node, "material-payload-ambiguous")
					projections, err := r.Notation.Projections(m.Node)
					require.NoError(t, err)
					assert.Empty(t, projections, "ambiguous payload cannot have a determined pitched EventProjection")
					main := material(t, r.Notation, "main")
					assert.Equal(t, []score.StructureID{main.Node}, materialIDs(materialSlice(t, r, m.Time.Start.Measure, fraction.Zero())), "grace occurrences have no occupied interval")
					assert.Equal(t, musicxml.MaterialProjected, main.Projection)
					mainProjection, err := r.Notation.Projections(main.Node)
					require.NoError(t, err)
					require.Len(t, mainProjection, 1)
					p := mainProjection[0]
					entries := r.Parts[p.PartIndex].Track.MustEntries(p.Place.Voice, p.Place.Bar)
					mainEvent := entries[p.Place.Index].Event
					assert.False(t, mainEvent.MustMarks().Grace)
					require.Len(t, mainEvent.MustContent().MustNotes(), 1)
					assert.Equal(t, "C4", noteText(mainEvent.MustContent().MustNotes()[0]))
					wantEntries := 1
					if placement != "standalone" {
						wantEntries = 2
						id, pitch := "head", "B4"
						if placement == "head" {
							id, pitch = "good-member", "E4"
						}
						kept := material(t, r.Notation, id)
						assert.Equal(t, musicxml.MaterialProjected, kept.Projection)
						assert.True(t, kept.Grace)
						assert.False(t, kept.Cue)
						assertMaterialTime(t, kept, "0/1", "0/1", "")
						if placement == "member" {
							assert.Equal(t, kept.Node, m.Head)
						} else {
							assert.Equal(t, m.Node, kept.Head)
							assert.True(t, kept.Chord)
						}
						keptProjection, err := r.Notation.Projections(kept.Node)
						require.NoError(t, err)
						require.Len(t, keptProjection, 1)
						address := keptProjection[0]
						assert.Equal(t, kept.Node, address.Node)
						e := r.Parts[address.PartIndex].Track.MustEntries(address.Place.Voice, address.Place.Bar)[address.Place.Index].Event
						assert.True(t, e.MustMarks().Grace)
						require.Len(t, e.MustContent().MustNotes(), 1)
						assert.Equal(t, pitch, noteText(e.MustContent().MustNotes()[0]))
					}
					assert.Len(t, entries, wantEntries, "only the ambiguous grace occurrence is omitted")
					sounds := r.Parts[p.PartIndex].Track.MustSounds()
					require.Len(t, sounds, 1)
					assert.Equal(t, "C4", noteText(sounds[0].Note))
					assert.Equal(t, "0/1", sounds[0].Time.Start.String())
					assert.Equal(t, "1/4", sounds[0].Time.End.String())
					assert.Empty(t, r.Report.ByElement(element("note/grace")))
				})
			})
		}
	}
}

func TestMaterialUnprojectedMixedGraceKeepsExactUnsupportedLosses(t *testing.T) {
	t.Parallel()
	for _, cueMember := range []bool{false, true} {
		t.Run(fmt.Sprintf("cue-member=%t", cueMember), func(t *testing.T) {
			t.Parallel()
			head := c4("4", "quarter").withStaff("1").withAttrs(` id="head"`)
			main := pitched("F", 4, "4", "quarter").withStaff("1").withAttrs(` id="main"`)
			member := pitched("E", 4, "", "eighth").asGrace("<grace/>").withChord().withStaff("1").withAttrs(` id="member" attack="1"`)
			member.lyric = `<lyric id="unsupported-lyric"><syllabic>single</syllabic><text>la</text></lyric>`
			if cueMember {
				head = pitched("B", 4, "", "eighth").asGrace("<grace/>").withStaff("1").withAttrs(` id="head"`)
				member = member.asCue()
				main = c4("4", "quarter").withStaff("1").withAttrs(` id="main"`)
			}
			graceMaterialForms(t, onePart(materialBar(head, member, main)), nil, func(t *testing.T, r *musicxml.Result, report bool) {
				m := material(t, r.Notation, "member")
				assert.True(t, m.Grace)
				assert.True(t, m.Chord)
				assert.Equal(t, cueMember, m.Cue)
				assert.Equal(t, notationID(t, r.Notation, "head"), m.Head)
				assert.Equal(t, musicxml.MaterialPitch, m.Kind)
				require.NotNil(t, m.Pitch)
				assert.Equal(t, mx.Step("E"), m.Pitch.Step)
				assert.Equal(t, mx.Octave(4), m.Pitch.Octave)
				assertMaterialTime(t, m, "0/1", "0/1", "")
				assert.Nil(t, m.Time.SourceDuration)
				assert.Equal(t, new("eighth"), m.Rhythm.Type)
				assert.Equal(t, musicxml.MaterialProjectionUnavailable, m.Projection)
				notationProblem(t, r.Notation, m.Node, "material-chord-interpretation-unavailable")
				projections, err := r.Notation.Projections(m.Node)
				require.NoError(t, err)
				assert.Empty(t, projections)
				wantHead, wantMain := "C4", "F4"
				if cueMember {
					wantHead, wantMain = "B4", "C4"
				}
				for _, preserved := range []struct{ id, pitch string }{{"head", wantHead}, {"main", wantMain}} {
					kept := material(t, r.Notation, preserved.id)
					assert.Equal(t, musicxml.MaterialProjected, kept.Projection)
					addresses, err := r.Notation.Projections(kept.Node)
					require.NoError(t, err)
					require.Len(t, addresses, 1)
					address := addresses[0]
					entries := r.Parts[address.PartIndex].Track.MustEntries(address.Place.Voice, address.Place.Bar)
					require.Len(t, entries, 2)
					e := entries[address.Place.Index].Event
					require.Len(t, e.MustContent().MustNotes(), 1)
					assert.Equal(t, preserved.pitch, noteText(e.MustContent().MustNotes()[0]))
					assert.Equal(t, cueMember && preserved.id == "head", e.MustMarks().Grace)
				}
				assert.Empty(t, r.Report.ByElement(element("note/grace")), "the preserved grace flag is not a whole-element loss")
				if !report {
					return
				}
				assert.NotZero(t, notationID(t, r.Notation, "unsupported-lyric"))
				attack := r.Report.ByElement(element("measure/note"))
				if assert.Len(t, attack, 1) {
					assert.Equal(t, musicxml.EntryLoss, attack[0].Kind)
					assert.Equal(t, []musicxml.Component{attr("attack")}, attack[0].Components)
					assert.Equal(t, 1, attack[0].Count)
				}
				lyric := r.Report.ByElement(element("note/lyric"))
				if assert.Len(t, lyric, 1) {
					assert.Equal(t, musicxml.EntryLoss, lyric[0].Kind)
					assert.Equal(t, []musicxml.Component{child("syllabic"), child("text")}, lyric[0].Components)
					assert.Equal(t, 1, lyric[0].Count)
				}
				assert.Len(t, r.Report.ByKind(musicxml.EntryLoss), 2, "unsupported fields remain precise losses without a fabricated note/grace loss")
			})
		})
	}
}
