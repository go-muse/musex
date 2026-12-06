package musicxml_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every semantic case runs on both source forms, with and without Report.
func materialForms(t *testing.T, fixture xdoc, check func(*testing.T, *musicxml.Result)) {
	t.Helper()
	for _, tw := range []bool{false, true} {
		for _, report := range []bool{false, true} {
			t.Run(fmt.Sprintf("timewise=%t/report=%t", tw, report), func(t *testing.T) {
				t.Parallel()
				r := notationImport(t, fixture, tw, musicxml.WithReport(report))
				check(t, r)
				if !report {
					assert.Empty(t, r.Report.Entries())
				}
			})
		}
	}
}

func material(t *testing.T, n *musicxml.Notation, id string) musicxml.NoteMaterial {
	t.Helper()
	m, found, err := n.Note(notationID(t, n, id))
	require.NoError(t, err)
	require.True(t, found)
	return m
}

func assertMaterialTime(t *testing.T, m musicxml.NoteMaterial, start, length, end string) {
	t.Helper()
	require.NotNil(t, m.Time.Start)
	assert.Equal(t, start, m.Time.Start.Offset.String())
	assert.Equal(t, length, m.Time.Length.String())
	if end == "" {
		assert.Nil(t, m.Time.End)
	} else {
		require.NotNil(t, m.Time.End)
		assert.Equal(t, end, m.Time.End.String())
	}
}

func materialSlice(t *testing.T, r *musicxml.Result, measureID score.StructureID, offset fraction.Fraction) []musicxml.NoteMaterial {
	t.Helper()
	rows, err := r.Notation.MaterialAt(score.StructureScope{Part: notationID(t, r.Notation, "P1")}, score.StructurePoint{Measure: measureID, Offset: offset})
	require.NoError(t, err)
	return rows
}

func materialIDs(rows []musicxml.NoteMaterial) []score.StructureID {
	ids := make([]score.StructureID, len(rows))
	for i, m := range rows {
		ids[i] = m.Node
	}
	return ids
}

func materialBar(items ...any) xmeasure {
	return meas("1", append([]any{attributes(divisions("4"), timeSig("4", "4"), "<staves>2</staves>")}, items...)...)
}

// C11-1 and C11-6: own ends, source slots, duplicates and cross-staff membership.
func TestMaterialChordOwnEndsAndPlayableProjection(t *testing.T) {
	t.Parallel()
	fixture := onePart(materialBar(
		c4("4", "quarter").withStaff("1").withAttrs(` id="c"`),
		pitched("E", 4, "2", "eighth").withChord().withStaff("2").withAttrs(` id="e"`),
		c4("1", "16th").withChord().withStaff("2").withAttrs(` id="dup"`),
		pitched("D", 4, "4", "quarter").withAttrs(` id="next"`)))
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		rows, err := n.Notes(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, rows, 4)
		c, e, d := material(t, n, "c"), material(t, n, "e"), material(t, n, "dup")
		assertMaterialTime(t, c, "0/1", "1/4", "1/4")
		assertMaterialTime(t, e, "0/1", "1/8", "1/8")
		assertMaterialTime(t, d, "0/1", "1/16", "1/16")
		assertMaterialTime(t, material(t, n, "next"), "1/4", "1/4", "1/2")
		assert.Equal(t, []score.StructureID{c.Node, e.Node, d.Node, material(t, n, "next").Node}, materialIDs(rows))
		for i, m := range []musicxml.NoteMaterial{c, e, d} {
			assert.Equal(t, notationOccurrence(t, notationStructure(t, n), m.Node).Point, m.Time.Start)
			assert.Equal(t, c.Node, m.Head)
			assert.Equal(t, i > 0, m.Chord)
			assert.Equal(t, musicxml.MaterialPitch, m.Kind)
			assert.Equal(t, musicxml.PlaybackPitched, m.Playback)
			assert.Equal(t, musicxml.MaterialProjected, m.Projection)
			assert.True(t, m.Note.IsValid())
			assert.Equal(t, new(float64(4)), m.Time.Divisions)
			projections, err := n.Projections(m.Node)
			require.NoError(t, err)
			require.Len(t, projections, 1)
			p := projections[0]
			assert.Equal(t, i, p.NoteIndex)
			origins, err := n.Origins(p.PartIndex, p.Place, p.NoteIndex)
			require.NoError(t, err)
			assert.Equal(t, []score.StructureID{m.Node}, origins)
			lengths := r.Parts[p.PartIndex].Track.MustEntries(p.Place.Voice, p.Place.Bar)[p.Place.Index].Event.MustNoteLengths()
			assert.True(t, m.Time.Length.Equal(lengths[i]))
		}
		structure := notationStructure(t, n)
		co, eo := notationOccurrence(t, structure, c.Node), notationOccurrence(t, structure, e.Node)
		assert.Equal(t, co.Voice.Target, eo.Voice.Target)
		assert.NotEqual(t, co.Staff.Target, eo.Staff.Target)
		assert.Equal(t, []score.StructureID{c.Node, e.Node}, materialIDs(materialSlice(t, r, c.Time.Start.Measure, fraction.MustNew(1, 16))))
		assert.Equal(t, []score.StructureID{c.Node}, materialIDs(materialSlice(t, r, c.Time.Start.Measure, fraction.MustNew(1, 8))))
		assert.Equal(t, []score.StructureID{material(t, n, "next").Node}, materialIDs(materialSlice(t, r, c.Time.Start.Measure, fraction.MustNew(1, 4))))
		sounds := r.Parts[0].Track.MustSounds()
		require.Len(t, sounds, 4)
		for i, want := range []string{"1/4", "1/8", "1/16", "1/2"} {
			assert.Equal(t, want, sounds[i].Time.End.String())
		}
		assert.Nil(t, r.Score, "C11-10 does not invent an initial tempo")
		_, err = r.Parts[0].Track.SoundSeconds(3, rounding.HalfEven)
		assert.ErrorIs(t, err, track.ErrNoClock)
		s := score.MustNew(tempomap.MustNew(quarterTempo(60)))
		s, _ = s.MustAdd(r.Parts[0].Track)
		assert.Len(t, s.MustSoundingAt(duration.MustNewPosition(1, 8)), 1)
		timed := s.MustSoundSeconds(6, rounding.HalfEven)
		require.Len(t, timed, 4)
		for i, want := range []tempo.Seconds{tempo.MustNewSeconds(1, 1), tempo.MustNewSeconds(1, 2), tempo.MustNewSeconds(1, 4), tempo.MustNewSeconds(2, 1)} {
			assertExactSeconds(t, want, timed[i].End, "own end of slot %d", i)
		}
		for _, entry := range r.Report.Entries() {
			assert.NotEqual(t, musicxml.ConversionChordDuration, entry.Conversion)
		}
	})
}

// C11-2,3,7,8,9,13: independent roles, visibility, source silence and rhythm.
func TestMaterialIndependentRolesRhythmAndVisibility(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, xml  string
		kind       musicxml.MaterialKind
		play       musicxml.MaterialPlayback
		cue, grace bool
	}{
		{"cue", c4("4", "quarter").asCue().String(), musicxml.MaterialPitch, musicxml.PlaybackSilent, true, false},
		{"unpitched", `<note><unpitched><display-step>F</display-step><display-octave>4</display-octave></unpitched><duration>4</duration><voice>1</voice><type>quarter</type></note>`, musicxml.MaterialUnpitched, musicxml.PlaybackUnpitched, false, false},
		{"no display", `<note><unpitched/><duration>4</duration><voice>1</voice></note>`, musicxml.MaterialUnpitched, musicxml.PlaybackUnpitched, false, false},
		{"only display step", `<note><unpitched><display-step>F</display-step></unpitched><duration>4</duration><voice>1</voice></note>`, musicxml.MaterialUnpitched, musicxml.PlaybackUnpitched, false, false},
		{"only display octave", `<note><unpitched><display-octave>4</display-octave></unpitched><duration>4</duration><voice>1</voice></note>`, musicxml.MaterialUnpitched, musicxml.PlaybackUnpitched, false, false},
		{"rest", rest("4", "quarter").String(), musicxml.MaterialRest, musicxml.PlaybackSilent, false, false},
		{"grace typed", c4("", "eighth").asGrace("<grace/>").String(), musicxml.MaterialPitch, musicxml.PlaybackGrace, false, true},
		{"grace untyped", c4("", "").asGrace("<grace/>").String(), musicxml.MaterialPitch, musicxml.PlaybackGrace, false, true},
		{"grace cue", c4("", "eighth").asGrace("<grace/>").asCue().String(), musicxml.MaterialPitch, musicxml.PlaybackSilent, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, visibility := range []string{"", ` print-object="yes"`, ` print-object="no"`} {
				xml := strings.Replace(tc.xml, "<note>", `<note id="subject"`+visibility+`>`, 1)
				fixture := onePart(materialBar(xml, pitched("E", 4, "4", "quarter").withAttrs(` id="next"`)))
				materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
					m := material(t, r.Notation, "subject")
					assert.Equal(t, tc.kind, m.Kind)
					assert.Equal(t, tc.play, m.Playback)
					assert.Equal(t, tc.cue, m.Cue)
					assert.Equal(t, tc.grace, m.Grace)
					if visibility == "" {
						assert.Nil(t, m.PrintObject)
					} else {
						require.NotNil(t, m.PrintObject)
						assert.Contains(t, visibility, string(*m.PrintObject))
					}
					if tc.grace {
						assertMaterialTime(t, m, "0/1", "0/1", "")
						assert.Nil(t, m.Time.SourceDuration)
						assertMaterialTime(t, material(t, r.Notation, "next"), "0/1", "1/4", "1/4")
					} else {
						assertMaterialTime(t, m, "0/1", "1/4", "1/4")
						assert.Equal(t, new(float64(4)), m.Time.SourceDuration)
						assertMaterialTime(t, material(t, r.Notation, "next"), "1/4", "1/4", "1/2")
					}
					if tc.kind == musicxml.MaterialUnpitched {
						require.NotNil(t, m.Unpitched)
						assert.False(t, m.Note.IsValid())
						assert.Zero(t, m.PitchMode)
						assert.Equal(t, strings.Contains(tc.xml, "display-step"), m.Unpitched.DisplayStep != nil)
						assert.Equal(t, strings.Contains(tc.xml, "display-octave"), m.Unpitched.DisplayOctave != nil)
					}
					if tc.kind == musicxml.MaterialRest {
						require.NotNil(t, m.Rest)
					}
					rows := materialSlice(t, r, m.Time.Start.Measure, fraction.Zero())
					if tc.grace {
						assert.NotContains(t, materialIDs(rows), m.Node)
					} else {
						assert.Contains(t, materialIDs(rows), m.Node)
					}
					if tc.cue || tc.kind == musicxml.MaterialUnpitched {
						assert.NotEqual(t, musicxml.MaterialProjected, m.Projection)
					}
					if tc.kind == musicxml.MaterialRest {
						assert.Equal(t, musicxml.MaterialProjected, m.Projection)
						projections, err := r.Notation.Projections(m.Node)
						require.NoError(t, err)
						require.Len(t, projections, 1)
						p := projections[0]
						entries := r.Parts[p.PartIndex].Track.MustEntries(p.Place.Voice, p.Place.Bar)
						require.Greater(t, len(entries), p.Place.Index)
						assert.Equal(t, event.KindRest, entries[p.Place.Index].Event.Kind())
						assert.Equal(t, -1, p.NoteIndex)
					}
				})
			}
		})
	}
}

func TestMaterialWrittenDurationIsIndependentOfActualLength(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		n       xnote
		written string
	}{
		{"mismatch", c4("3", "quarter"), "1/4"},
		{"absent type", c4("3", ""), ""},
		{"dotted", c4("3", "eighth").withDots(1), "3/16"},
		{"tuplet", c4("3", "eighth").withTuplet(3, 2, ""), "1/12"},
		{"unknown ignored type", c4("4", "invented").asCue(), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			materialForms(t, onePart(materialBar(tc.n.withAttrs(` id="subject"`))), func(t *testing.T, r *musicxml.Result) {
				m := material(t, r.Notation, "subject")
				assert.Equal(t, tc.n.dots, m.Rhythm.Dots)
				if tc.n.typ == "" {
					assert.Nil(t, m.Rhythm.Type)
				} else {
					assert.Equal(t, new(tc.n.typ), m.Rhythm.Type)
				}
				if tc.written == "" {
					assert.False(t, m.Rhythm.Written.IsSet())
				} else {
					assert.Equal(t, tc.written, m.Rhythm.Written.MustDuration().MustFraction().String())
				}
				if tc.name == "unknown ignored type" {
					notationProblem(t, r.Notation, m.Node, "material-written-unavailable")
				} else {
					assert.Equal(t, "3/16", m.Time.Length.String())
				}
				if tc.name == "tuplet" {
					assert.Equal(t, new(uint64(3)), m.Rhythm.ActualNotes)
					assert.Equal(t, new(uint64(2)), m.Rhythm.NormalNotes)
				} else {
					assert.Nil(t, m.Rhythm.ActualNotes)
					assert.Nil(t, m.Rhythm.NormalNotes)
				}
			})
		})
	}
}

// C11-15/16: preserve local data while reporting unavailable group semantics.
func TestMaterialLongAndMixedChordMembers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		head, member string
		code         string
		projected    bool
	}{
		{"long member", c4("2", "eighth").String(), pitched("E", 4, "4", "quarter").withChord().String(), "material-chord-duration", false},
		{"rest member", c4("4", "quarter").String(), rest("2", "eighth").withChord().String(), "material-chord-interpretation-unavailable", false},
		{"cue member", c4("4", "quarter").String(), pitched("E", 4, "2", "eighth").withChord().asCue().String(), "material-chord-interpretation-unavailable", false},
		{"mixed unpitched", c4("4", "quarter").String(), unpitchedNote("2", "eighth").withChord().String(), "", false},
		{"unpitched head", unpitchedNote("4", "quarter").String(), pitched("E", 4, "2", "eighth").withChord().String(), "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			head := strings.Replace(tc.head, "<note>", `<note id="head">`, 1)
			member := strings.Replace(tc.member, "<note>", `<note id="member">`, 1)
			materialForms(t, onePart(materialBar(head, member)), func(t *testing.T, r *musicxml.Result) {
				h, m := material(t, r.Notation, "head"), material(t, r.Notation, "member")
				assert.Equal(t, h.Node, m.Head)
				assert.True(t, m.Chord)
				assert.Equal(t, "0/1", m.Time.Start.Offset.String())
				if tc.code != "" {
					notationProblem(t, r.Notation, m.Node, tc.code)
					assert.Equal(t, musicxml.MaterialProjectionUnavailable, m.Projection)
				}
				if tc.name == "long member" {
					assertMaterialTime(t, h, "0/1", "1/8", "1/8")
					assertMaterialTime(t, m, "0/1", "1/4", "1/4")
					assert.Contains(t, materialIDs(materialSlice(t, r, h.Time.Start.Measure, fraction.MustNew(3, 16))), m.Node)
					assert.Len(t, r.Parts[0].Track.MustSounds(), 1)
					assert.Equal(t, "1/8", r.Parts[0].Track.MustSounds()[0].Time.End.String())
				}
				if tc.projected {
					assert.Equal(t, musicxml.MaterialProjected, m.Projection)
					s := r.Parts[0].Track.MustSounds()
					require.Len(t, s, 1)
					assert.Equal(t, "1/8", s[0].Time.End.String())
					p, _ := r.Notation.Projections(m.Node)
					require.Len(t, p, 1)
					ev := r.Parts[0].Track.MustEntries(p[0].Place.Voice, p[0].Place.Bar)[p[0].Place.Index].Event
					assert.Equal(t, event.KindChord, ev.Kind())
					assert.Equal(t, "1/4", ev.MustLength().String())
				}
			})
		})
	}
}

func TestMaterialShortTieImportIsSuccessfulAndReadRefuses(t *testing.T) {
	t.Parallel()
	fixture := onePart(materialBar(c4("4", "quarter").withAttrs(` id="head"`), pitched("E", 4, "2", "eighth").withChord().withTie("start").withAttrs(` id="short"`), pitched("E", 4, "4", "quarter").withTie("stop")))
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		m := material(t, r.Notation, "short")
		notationProblem(t, r.Notation, m.Node, "material-tie-gap")
		assertMaterialTime(t, m, "0/1", "1/8", "1/8")
		got, err := r.Parts[0].Track.Sounds()
		require.ErrorIs(t, err, track.ErrTieGap)
		assert.Nil(t, got)
		p, err := r.Notation.Projections(m.Node)
		require.NoError(t, err)
		require.Len(t, p, 1)
		assert.Contains(t, r.Parts[0].Track.MustEntries(p[0].Place.Voice, p[0].Place.Bar)[p[0].Place.Index].Event.MustMarks().Ties, p[0].NoteIndex)
	})
}

func TestMaterialInvalidRequestsAndUnsetNotation(t *testing.T) {
	t.Parallel()
	for _, n := range []*musicxml.Notation{nil, new(musicxml.Notation)} {
		_, err := n.Notes(score.StructureScope{})
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		_, _, err = n.Note(1)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		_, err = n.MaterialAt(score.StructureScope{}, score.StructurePoint{})
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		_, err = n.CursorMoves(score.StructureScope{})
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		_, err = n.DivisionsChanges(1)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		_, err = n.SlashMarkers(score.StructureScope{})
		assert.ErrorIs(t, err, musicxml.ErrNotation)
	}
	r := notationImport(t, onePart(materialBar(c4("4", "quarter").withAttrs(` id="subject"`))), false)
	n := r.Notation
	part := notationID(t, n, "P1")
	m := material(t, n, "subject")
	for _, id := range []score.StructureID{0, score.StructureID(math.MaxUint64)} {
		_, _, err := n.Note(id)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		_, err = n.DivisionsChanges(id)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
	}
	got, found, err := n.Note(part)
	require.NoError(t, err)
	assert.False(t, found)
	assert.Zero(t, got)
	for _, scope := range []score.StructureScope{{Part: m.Node}, {Part: part, Voice: part}, {Part: part, Staff: m.Node}} {
		_, err := n.Notes(scope)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		_, err = n.CursorMoves(scope)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		_, err = n.SlashMarkers(scope)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
	}
	for _, point := range []score.StructurePoint{{}, {Measure: part, Offset: fraction.Zero()}, {Measure: m.Time.Start.Measure}, {Measure: m.Time.Start.Measure, Offset: fraction.FromInt(-1)}} {
		got, err := n.MaterialAt(score.StructureScope{Part: part}, point)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		assert.Nil(t, got)
	}
	_, err = n.MaterialAt(score.StructureScope{}, *m.Time.Start)
	assert.ErrorIs(t, err, musicxml.ErrNotation)
	point := *m.Time.Start
	point.Order = math.MaxInt
	rows, err := n.MaterialAt(score.StructureScope{Part: part}, point)
	require.NoError(t, err)
	assert.Equal(t, []score.StructureID{m.Node}, materialIDs(rows))
	assert.Empty(t, materialSlice(t, r, point.Measure, fraction.FromInt(2)))
}
