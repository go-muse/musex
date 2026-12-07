package musicxml_test

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPitch14TuningScordaturaAndUnmergedContext(t *testing.T) {
	t.Parallel()
	pitch14Forms(t, pitch14Rich(), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ds, e := n.StaffDetails(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, ds, 1)
		d := ds[0]
		assert.Equal(t, new("alternate"), d.StaffType)
		assert.Equal(t, new("alternate"), d.EffectiveStaffType)
		assert.Nil(t, d.ShowFrets)
		assert.Equal(t, new("numbers"), d.EffectiveShowFrets)
		assert.Equal(t, new(uint64(6)), d.StaffLines)
		assert.Equal(t, new(uint64(2)), d.Capo)
		require.Len(t, d.Tunings, 2)
		assert.Equal(t, uint64(1), d.Tunings[0].Line)
		assert.Equal(t, "E", d.Tunings[0].Pitch.Step)
		assert.Equal(t, int64(4), d.Tunings[0].Pitch.Octave)
		assert.Nil(t, d.Tunings[0].Pitch.Alter)
		assert.Equal(t, uint64(6), d.Tunings[1].Line)
		assert.Equal(t, new(float64(0)), d.Tunings[1].Pitch.Alter)
		assert.Equal(t, int64(2), d.Tunings[1].Pitch.Octave)
		one, e := n.StaffDetail(d.Node)
		require.NoError(t, e)
		assert.Equal(t, d, one)
		sc, e := n.Scordaturas(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, sc, 1)
		require.Len(t, sc[0].Accords, 2)
		assert.NotZero(t, sc[0].Direction)
		assert.Equal(t, new(uint64(1)), sc[0].Accords[0].String)
		assert.Equal(t, "D", sc[0].Accords[0].Pitch.Step)
		assert.Equal(t, new(float64(0)), sc[0].Accords[0].Pitch.Alter)
		assert.Nil(t, sc[0].Accords[1].String)
		assert.Nil(t, sc[0].Accords[1].Pitch.Alter)
		copy, e := n.Scordatura(sc[0].Node)
		require.NoError(t, e)
		assert.Equal(t, sc[0], copy)
		ctx, e := n.PitchContextForNote(notationID(t, n, "a"))
		require.NoError(t, e)
		assert.Equal(t, []score.StructureID{d.Node}, ctx.Tuning.StaffDetails)
		assert.Equal(t, []score.StructureID{sc[0].Node}, ctx.Tuning.Scordaturas, "future scordatura is evidence, not an applied perpetual retuning")
		assert.Empty(t, ctx.Tuning.Unplaced)
		pitch14Status(t, ctx.Tuning.Composition, score.ResolutionUnavailable, "tuning-composition-not-supported", d.Node, sc[0].Node)
		pitch14Status(t, ctx.Tuning.LineToString, score.ResolutionUnavailable, "tuning-line-string-not-supported", d.Node, sc[0].Node)
		assert.Equal(t, int64(4), d.Tunings[0].Pitch.Octave)
	})
}

func TestPitch14StaffDetailsDefaultsExplicitZeroAndUnknownEnums(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, body, attrs string
		typ, frets        *string
		reason            string
	}{{"absent", "", "", new("regular"), new("numbers"), ""}, {"explicit zero", "<capo>0</capo>", ` show-frets="letters"`, new("regular"), new("letters"), ""}, {"unknown staff type", "<staff-type>alien</staff-type>", "", nil, new("numbers"), "pitch-default-unavailable"}, {"unknown show frets", "", ` show-frets="alien"`, new("regular"), nil, "pitch-default-unavailable"}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pitch14Forms(t, onePart(bar1(attributes(`<staff-details`+tt.attrs+`>`+tt.body+`</staff-details>`), c4w())), func(t *testing.T, r *musicxml.Result) {
				rows, e := r.Notation.StaffDetails(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, rows, 1)
				d := rows[0]
				assert.Nil(t, d.StaffLines)
				assert.Empty(t, d.Tunings)
				assert.Equal(t, tt.typ, d.EffectiveStaffType)
				assert.Equal(t, tt.frets, d.EffectiveShowFrets)
				if tt.name == "explicit zero" {
					assert.Equal(t, new(uint64(0)), d.Capo)
				} else {
					assert.Nil(t, d.Capo)
				}
				if tt.reason == "" {
					pitch14Status(t, d.Defaults, score.ResolutionResolved, "")
				} else {
					pitch14Status(t, d.Defaults, score.ResolutionUnavailable, tt.reason, d.Node)
				}
			})
		})
	}
}

func TestPitch14FramePositionsAndFingeringStayOnOwnCarriers(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, first    string
		raw, effective *uint64
		reason         string
	}{{"default", "", nil, new(uint64(1)), ""}, {"explicit one", "<first-fret>1</first-fret>", new(uint64(1)), new(uint64(1)), ""}, {"other fret", "<first-fret>5</first-fret>", new(uint64(5)), new(uint64(5)), ""}, {"zero", "<first-fret>0</first-fret>", new(uint64(0)), nil, "frame-first-fret-unavailable"}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := pitch14Technical(c4("1", "quarter").withAttrs(` id="a"`), `<string>1</string><fret>0</fret><fingering>2</fingering><fingering substitution="yes" alternate="no">thumb</fingering>`)
			b := pitch14Technical(c4("1", "quarter").withAttrs(` id="b"`), `<string>3</string><fret>5</fret>`)
			pitch14Forms(t, onePart(bar1(pitch14Frame(tt.first), a, b)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				fs, e := n.Frames(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, fs, 1)
				f := fs[0]
				assert.Equal(t, uint64(6), f.Strings)
				assert.Equal(t, uint64(4), f.Frets)
				assert.Equal(t, tt.raw, f.FirstFret)
				assert.Equal(t, tt.effective, f.EffectiveFirstFret)
				if tt.reason == "" {
					pitch14Status(t, f.Reading, score.ResolutionResolved, "")
				} else {
					pitch14Status(t, f.Reading, score.ResolutionUnavailable, tt.reason, f.Node)
				}
				require.Len(t, f.Notes, 2)
				assert.Equal(t, uint64(5), f.Notes[0].String)
				assert.Equal(t, uint64(2), f.Notes[0].Fret)
				assert.Equal(t, "start", f.Notes[0].Barre.Type)
				assert.Equal(t, uint64(1), f.Notes[1].String)
				assert.Zero(t, f.Notes[1].Fret)
				assert.Equal(t, "stop", f.Notes[1].Barre.Type)
				assert.NotEqual(t, f.Notes[0].Node, f.Notes[1].Node)
				for i, fn := range f.Notes {
					fingerings, e := n.Fingerings(fn.Node)
					require.NoError(t, e)
					require.Len(t, fingerings, 1)
					assert.Equal(t, *fn.Fingering, fingerings[0])
					assert.Equal(t, fn.Node, fingerings[0].Owner)
					if i == 0 {
						assert.Equal(t, new("no"), fn.Fingering.Substitution)
						assert.Equal(t, new(true), fn.Fingering.EffectiveAlternate)
					} else {
						assert.Nil(t, fn.Fingering.Substitution)
						assert.Equal(t, new(false), fn.Fingering.EffectiveSubstitution)
					}
				}
				for _, id := range []string{"a", "b"} {
					node := notationID(t, n, id)
					positions, e := n.TechnicalPositions(node)
					require.NoError(t, e)
					require.Len(t, positions, 2)
					assert.Equal(t, "string", positions[0].Kind)
					assert.Equal(t, "fret", positions[1].Kind)
					assert.Equal(t, node, positions[0].Note)
					if id == "a" {
						assert.Equal(t, uint64(1), positions[0].Value)
						assert.Zero(t, positions[1].Value)
					} else {
						assert.Equal(t, uint64(3), positions[0].Value)
						assert.Equal(t, uint64(5), positions[1].Value)
					}
				}
				fg, e := n.Fingerings(notationID(t, n, "a"))
				require.NoError(t, e)
				require.Len(t, fg, 2)
				assert.Equal(t, "2", fg[0].Text)
				assert.Equal(t, "thumb", fg[1].Text)
				assert.NotEqual(t, fg[0].Node, fg[1].Node)
				copy, e := n.Frame(f.Node)
				require.NoError(t, e)
				assert.Equal(t, f, copy)
			})
		})
	}
}

func TestPitch14HarmonicRolesOwnPitchAndNoAcousticGuess(t *testing.T) {
	t.Parallel()
	cases := []struct {
		id, step   string
		octave     int
		body       string
		kind, role score.StructureResolution
		kr, rr     string
	}{{"base", "C", 4, `<artificial/><base-pitch/>`, score.ResolutionResolved, score.ResolutionResolved, "", ""}, {"touch", "F", 4, `<artificial/><touching-pitch/>`, score.ResolutionResolved, score.ResolutionResolved, "", ""}, {"sounding", "C", 6, `<artificial/><sounding-pitch/>`, score.ResolutionResolved, score.ResolutionResolved, "", ""}, {"unknown", "F", 4, `<natural/>`, score.ResolutionResolved, score.ResolutionMissing, "", "harmonic-role-missing"}, {"empty", "C", 4, "", score.ResolutionMissing, score.ResolutionMissing, "harmonic-kind-missing", "harmonic-role-missing"}, {"conflict", "C", 4, `<natural/><artificial/><base-pitch/><touching-pitch/><sounding-pitch/>`, score.ResolutionAmbiguous, score.ResolutionAmbiguous, "harmonic-kind-ambiguous", "harmonic-role-ambiguous"}}
	var items []any
	for i, tt := range cases {
		v := pitched(tt.step, tt.octave, "1", "quarter").withAttrs(` id="` + tt.id + `"`)
		if tt.id == "sounding" {
			v = v.withAttrs(` print-object="no"`)
		}
		if i == 1 || i == 2 {
			v = v.withChord()
		}
		items = append(items, pitch14Technical(v, `<harmonic print-object="no">`+tt.body+`</harmonic>`))
	}
	pitch14Forms(t, onePart(bar1(items...)), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		for _, tt := range cases {
			note := notationID(t, n, tt.id)
			rows, e := n.Harmonics(note)
			require.NoError(t, e)
			require.Len(t, rows, 1)
			h := rows[0]
			assert.Equal(t, note, h.Note)
			assert.Equal(t, new("no"), h.PrintObject)
			for _, v := range []struct {
				s      musicxml.PitchStatus
				res    score.StructureResolution
				reason string
			}{{h.KindReading, tt.kind, tt.kr}, {h.RoleReading, tt.role, tt.rr}} {
				var related []score.StructureID
				if v.res != score.ResolutionResolved {
					related = []score.StructureID{h.Node}
				}
				pitch14Status(t, v.s, v.res, v.reason, related...)
			}
			m := material(t, n, tt.id)
			assert.Equal(t, tt.step, string(m.Pitch.Step))
			assert.Equal(t, tt.octave, int(m.Pitch.Octave))
			if tt.id == "sounding" {
				assert.True(t, h.SoundingPitch)
				assert.False(t, h.BasePitch)
			}
			if tt.id == "unknown" {
				assert.False(t, h.SoundingPitch)
			}
			if tt.id == "conflict" {
				assert.True(t, h.Natural && h.Artificial && h.BasePitch && h.TouchingPitch && h.SoundingPitch)
			}
		}
		sources := notationSources(t, n, "harmonic")
		assert.Len(t, sources, len(cases), "one profile carrier per XML harmonic")
	})
}

func TestPitch14LargeUnsignedRawFieldsDoNotDriveAllocation(t *testing.T) {
	const marker = "MUSEX_T3614_LARGE_FIELDS_CHILD"
	if os.Getenv(marker) == "" {
		t.Parallel()
		executable, err := os.Executable()
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestPitch14LargeUnsignedRawFieldsDoNotDriveAllocation$", "-test.count=1")
		cmd.Env = append(os.Environ(), marker+"=1", "GOMEMLIMIT=32MiB")
		cmd.WaitDelay = time.Second
		output, err := cmd.CombinedOutput()
		require.NoError(t, ctx.Err(), "child was killed and reaped: %s", output)
		require.NoError(t, err, "%s", output)
		return
	}
	max := fmt.Sprint(uint64(math.MaxUint64))
	f := onePart(bar1(attributes(`<staff-details><staff-lines>`+max+`</staff-lines><staff-tuning line="`+max+`"><tuning-step>E</tuning-step><tuning-octave>-1</tuning-octave></staff-tuning><capo>`+max+`</capo></staff-details>`, `<for-part number="`+max+`"><part-transpose><chromatic>0</chromatic></part-transpose></for-part>`), `<harmony><kind>other</kind><frame><frame-strings>`+max+`</frame-strings><frame-frets>`+max+`</frame-frets><first-fret>`+max+`</first-fret><frame-note><string>`+max+`</string><fret>`+max+`</fret></frame-note></frame></harmony>`, pitch14Technical(c4w().withAttrs(` id="a"`), `<string>`+max+`</string><fret>`+max+`</fret>`)))
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ds, e := n.StaffDetails(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, ds, 1)
		assert.Equal(t, new(uint64(math.MaxUint64)), ds[0].StaffLines)
		assert.Equal(t, new(uint64(math.MaxUint64)), ds[0].Capo)
		assert.Equal(t, uint64(math.MaxUint64), ds[0].Tunings[0].Line)
		fs, e := n.Frames(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, fs, 1)
		assert.Equal(t, uint64(math.MaxUint64), fs[0].Strings)
		assert.Len(t, fs[0].Notes, 1)
		assert.Equal(t, new(uint64(math.MaxUint64)), fs[0].EffectiveFirstFret)
		fps, e := n.ForParts(notationID(t, n, "P1"))
		require.NoError(t, e)
		assert.Equal(t, new(uint64(math.MaxUint64)), fps[0].Number)
		p, e := n.TechnicalPositions(notationID(t, n, "a"))
		require.NoError(t, e)
		require.Len(t, p, 2)
		assert.Equal(t, uint64(math.MaxUint64), p[0].Value)
	})
}

func TestPitch14DeclaredOpenTuningAndCapoDoNotShiftEncodedPitch(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(attributes(`<staff-details><staff-tuning line="1"><tuning-step>E</tuning-step><tuning-octave>4</tuning-octave></staff-tuning><capo>2</capo></staff-details>`), pitch14Technical(pitched("F", 4, "1", "quarter").withAlter("1").withAttrs(` id="open"`), `<string>1</string><fret>0</fret>`), attributes(`<staff-details><capo>0</capo></staff-details>`), pitched("F", 4, "1", "quarter").withAlter("1").withAttrs(` id="later"`)))
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		d, e := n.StaffDetails(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, d, 2)
		require.Len(t, d[0].Tunings, 1)
		assert.Equal(t, "E", d[0].Tunings[0].Pitch.Step)
		assert.Equal(t, int64(4), d[0].Tunings[0].Pitch.Octave)
		assert.Equal(t, new(uint64(2)), d[0].Capo)
		assert.Equal(t, new(uint64(0)), d[1].Capo)
		assert.Empty(t, d[1].Tunings)
		assert.Nil(t, d[1].StaffLines)
		for _, id := range []string{"open", "later"} {
			assert.Equal(t, "F(+1)4", noteText(material(t, n, id).Note))
		}
		ctx, e := n.PitchContextForNote(notationID(t, n, "later"))
		require.NoError(t, e)
		assert.Equal(t, []score.StructureID{d[0].Node, d[1].Node}, ctx.Tuning.StaffDetails)
		assert.Equal(t, "tuning-composition-not-supported", ctx.Tuning.Composition.Reason)
	})
}

func TestPitch14ChordMemberPositionsNeverMoveToHead(t *testing.T) {
	t.Parallel()
	head := pitch14Technical(c4("1", "quarter").withAttrs(` id="head"`).withStaff("1"), `<string>1</string><fret>0</fret>`)
	member := pitch14Technical(c4("1", "quarter").withChord().withAttrs(` id="member"`).withStaff("2"), `<string>3</string><fret>5</fret><fingering>thumb</fingering>`)
	pitch14Forms(t, onePart(materialBar(head, member)), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		h := notationID(t, n, "head")
		m := notationID(t, n, "member")
		hp, e := n.TechnicalPositions(h)
		require.NoError(t, e)
		mp, e := n.TechnicalPositions(m)
		require.NoError(t, e)
		require.Len(t, hp, 2)
		require.Len(t, mp, 2)
		assert.Equal(t, uint64(1), hp[0].Value)
		assert.Equal(t, uint64(3), mp[0].Value)
		assert.Equal(t, m, mp[0].Note)
		assert.NotEqual(t, hp[0].Node, mp[0].Node)
		fg, e := n.Fingerings(h)
		require.NoError(t, e)
		assert.Empty(t, fg)
		fg, e = n.Fingerings(m)
		require.NoError(t, e)
		require.Len(t, fg, 1)
		assert.Equal(t, m, fg[0].Owner)
		hc, e := n.PitchContextForNote(h)
		require.NoError(t, e)
		mc, e := n.PitchContextForNote(m)
		require.NoError(t, e)
		assert.NotEqual(t, hc.Staff, mc.Staff)
	})
}

func TestPitch14BarreEdgesShareOneFretAndOpenStringStaysSeparate(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(`<harmony><kind>other</kind><frame><frame-strings>6</frame-strings><frame-frets>4</frame-frets><frame-note><string>5</string><fret>2</fret><barre type="start"/></frame-note><frame-note><string>1</string><fret>2</fret><barre type="stop"/></frame-note><frame-note><string>6</string><fret>0</fret></frame-note></frame></harmony>`, c4w()))
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		frames, e := r.Notation.Frames(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, frames, 1)
		notes := frames[0].Notes
		require.Len(t, notes, 3, "barre does not synthesize intermediate frame notes")
		assert.Equal(t, uint64(5), notes[0].String)
		assert.Equal(t, uint64(1), notes[1].String)
		assert.Equal(t, uint64(2), notes[0].Fret)
		assert.Equal(t, uint64(2), notes[1].Fret)
		require.NotNil(t, notes[0].Barre)
		require.NotNil(t, notes[1].Barre)
		assert.Equal(t, "start", notes[0].Barre.Type)
		assert.Equal(t, "stop", notes[1].Barre.Type)
		assert.Equal(t, uint64(6), notes[2].String)
		assert.Zero(t, notes[2].Fret)
		assert.Nil(t, notes[2].Barre)
	})
}

func TestPitch14TuningExcludesKnownFutureDeclarationsWithAnySelector(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("1"), timeSig("4", "4"), `<staves>2</staves>`, `<staff-details number="1"><capo>0</capo></staff-details>`),
		c4("1", "quarter").withStaff("1").withAttrs(` id="before-changes"`),
		attributes(`<staff-details number="1"><capo>2</capo></staff-details>`), c4("1", "quarter").withStaff("1").withAttrs(` id="known-change"`),
		attributes(`<staff-details number="0"><capo>3</capo></staff-details>`), c4("1", "quarter").withStaff("1").withAttrs(` id="unknown-selector-change"`)))
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		rows, e := n.StaffDetails(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, rows, 3)
		for i, capo := range []uint64{0, 2, 3} {
			assert.Equal(t, new(capo), rows[i].Capo)
			require.NotNil(t, rows[i].Point)
		}
		pitch14Status(t, rows[0].ScopeReading, score.ResolutionResolved, "")
		pitch14Status(t, rows[1].ScopeReading, score.ResolutionResolved, "")
		pitch14Status(t, rows[2].ScopeReading, score.ResolutionUnavailable, "staff-unavailable", rows[2].Node)
		assert.Equal(t, "0/1", rows[0].Point.Offset.String())
		assert.Equal(t, "1/4", rows[1].Point.Offset.String())
		assert.Equal(t, "1/2", rows[2].Point.Offset.String())
		for _, tt := range []struct {
			note                       string
			details, unplaced, related []score.StructureID
		}{
			{"before-changes", []score.StructureID{rows[0].Node}, nil, []score.StructureID{rows[0].Node}},
			{"known-change", []score.StructureID{rows[0].Node, rows[1].Node}, nil, []score.StructureID{rows[0].Node, rows[1].Node}},
			{"unknown-selector-change", []score.StructureID{rows[0].Node, rows[1].Node}, []score.StructureID{rows[2].Node}, []score.StructureID{rows[0].Node, rows[1].Node, rows[2].Node}},
		} {
			t.Run(tt.note, func(t *testing.T) {
				ctx, e := n.PitchContextForNote(notationID(t, n, tt.note))
				require.NoError(t, e)
				require.NotNil(t, ctx.Point)
				at, e := n.PitchContextAt(pitch14Scope(t, n, tt.note), *ctx.Point)
				require.NoError(t, e)
				for _, tuning := range []musicxml.TuningContext{ctx.Tuning, at.Tuning} {
					assert.Equal(t, tt.details, tuning.StaffDetails)
					assert.Equal(t, len(tt.unplaced), len(tuning.Unplaced))
					if len(tt.unplaced) > 0 {
						assert.Equal(t, tt.unplaced, tuning.Unplaced)
					}
					assert.Empty(t, tuning.Scordaturas)
					pitch14Status(t, tuning.Composition, score.ResolutionUnavailable, "tuning-composition-not-supported", tt.related...)
					pitch14Status(t, tuning.LineToString, score.ResolutionUnavailable, "tuning-line-string-not-supported", tt.related...)
				}
			})
		}
	})
}
