package musicxml_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pitch14Status(t *testing.T, got musicxml.PitchStatus, resolution score.StructureResolution, reason string, related ...score.StructureID) {
	t.Helper()
	assert.Equal(t, resolution, got.Resolution)
	assert.Equal(t, reason, got.Reason)
	assert.Equal(t, len(related), len(got.Related))
	if len(related) > 0 {
		assert.Equal(t, related, got.Related)
	}
}
func pitch14Forms(t *testing.T, f xdoc, check func(*testing.T, *musicxml.Result)) {
	t.Helper()
	materialForms(t, f, check)
}
func pitch14Scope(t *testing.T, n *musicxml.Notation, note string) score.StructureScope {
	t.Helper()
	o := notationOccurrence(t, notationStructure(t, n), notationID(t, n, note))
	return score.StructureScope{Part: o.Part, Staff: o.Staff.Target}
}

// C14-2,8,9: display accidentals never rewrite source spelling or pitch.
func TestPitch14AccidentalOwnPitchAndPresence(t *testing.T) {
	t.Parallel()
	notes := []any{attributes(divisions("1"), timeSig("4", "4")),
		c4("1", "quarter").withAttrs(` id="plain"`),
		c4("1", "quarter").withAlter("0").withAttrs(` id="zero"`).withAccidental(`<accidental cautionary="no">natural</accidental>`),
		pitched("B", 4, "1", "quarter").withAlter("-1").withAttrs(` id="flat"`).withAccidental(`<accidental editorial="yes" parentheses="yes" bracket="no" smufl="custom">quarter-flat</accidental>`),
		pitched("A", 4, "1", "quarter").withAlter("1").withAttrs(` id="sharp"`).withChord(),
		c4("1", "quarter").withAlter("0.5").withAttrs(` id="micro"`).withAccidental(`<accidental>quarter-sharp</accidental>`),
		pitch14Technical(c4("", "eighth").asGrace(`<grace/>`).withAttrs(` id="grace"`), `<harmonic><touching-pitch/></harmonic>`),
		c4("1", "quarter").asCue().withAttrs(` id="cue"`), rest("1", "quarter").withAttrs(` id="rest"`), unpitchedNote("1", "quarter").withAttrs(` id="unpitched"`)}
	pitch14Forms(t, onePart(meas("1", notes...)), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		plain := material(t, n, "plain")
		assert.Nil(t, plain.Pitch.Alter)
		assert.Nil(t, plain.Accidental)
		zero := material(t, n, "zero")
		assert.Equal(t, new(mx.Semitones(0)), zero.Pitch.Alter)
		require.NotNil(t, zero.Accidental)
		assert.Equal(t, new("no"), zero.Accidental.Cautionary)
		assert.Nil(t, zero.Accidental.Editorial)
		assert.Equal(t, new(false), zero.Accidental.EffectiveCautionary)
		assert.Equal(t, new(false), zero.Accidental.EffectiveEditorial)
		pitch14Status(t, zero.Accidental.Defaults, score.ResolutionResolved, "")
		flat := material(t, n, "flat")
		require.NotNil(t, flat.Pitch)
		assert.Equal(t, mx.Step("B"), flat.Pitch.Step)
		assert.Equal(t, new(mx.Semitones(-1)), flat.Pitch.Alter)
		require.NotNil(t, flat.Accidental)
		assert.Equal(t, "quarter-flat", flat.Accidental.Value)
		assert.Equal(t, new("custom"), flat.Accidental.SMuFL)
		assert.Equal(t, new("yes"), flat.Accidental.Parentheses)
		assert.Equal(t, new("no"), flat.Accidental.Bracket)
		assert.Equal(t, new(true), flat.Accidental.EffectiveEditorial)
		sharp := material(t, n, "sharp")
		assert.Equal(t, mx.Step("A"), sharp.Pitch.Step)
		assert.Equal(t, new(mx.Semitones(1)), sharp.Pitch.Alter)
		assert.NotEqual(t, flat.Node, sharp.Node)
		micro := material(t, n, "micro")
		assert.Equal(t, new(mx.Semitones(.5)), micro.Pitch.Alter)
		assert.Equal(t, "quarter-sharp", micro.Accidental.Value)
		for _, id := range []string{"cue", "grace"} {
			m := material(t, n, id)
			require.NotNil(t, m.Pitch)
			assert.Equal(t, mx.Step("C"), m.Pitch.Step)
		}
		for _, id := range []string{"rest", "unpitched"} {
			assert.Nil(t, material(t, n, id).Pitch)
		}
	})
}

func TestPitch14ClefDefaultsAndInvalidLocalValues(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, attrs, sign string
		effective         *bool
		reason            string
	}{
		{"absent", "", "G", new(false), ""}, {"explicit no", ` additional="no"`, "F", new(false), ""}, {"additional", ` additional="yes"`, "C", new(true), ""}, {"unknown flag", ` additional="alien"`, "G", nil, "clef-reading-unavailable"}, {"unknown sign", "", "alien", new(false), "clef-reading-unavailable"},
		{"percussion", "", "percussion", new(false), ""}, {"tab", "", "TAB", new(false), ""}, {"jianpu", "", "jianpu", new(false), ""}, {"none", "", "none", new(false), ""}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pitch14Forms(t, onePart(bar1(attributes(pitch14Clef(tt.attrs, tt.sign, "")), c4w())), func(t *testing.T, r *musicxml.Result) {
				rows, e := r.Notation.Clefs(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, rows, 1)
				c := rows[0]
				assert.Equal(t, tt.sign, c.Values.Sign)
				assert.Nil(t, c.Values.Line)
				assert.Nil(t, c.Values.OctaveChange)
				assert.Equal(t, tt.effective, c.EffectiveAdditional)
				assert.Nil(t, c.Number)
				pitch14Status(t, c.ScopeReading, score.ResolutionResolved, "")
				if tt.reason == "" {
					pitch14Status(t, c.Reading, score.ResolutionResolved, "")
				} else {
					pitch14Status(t, c.Reading, score.ResolutionUnavailable, tt.reason, c.Node)
					notationProblem(t, r.Notation, c.Node, tt.reason)
				}
				got, e := r.Notation.Clef(c.Node)
				require.NoError(t, e)
				assert.Equal(t, c, got)
			})
		})
	}
}

func TestPitch14UnknownAccidentalFlagKeepsIndependentFlag(t *testing.T) {
	t.Parallel()
	pitch14Forms(t, onePart(bar1(c4w().withAttrs(` id="a"`).withAccidental(`<accidental cautionary="alien" editorial="yes">sharp</accidental>`))), func(t *testing.T, r *musicxml.Result) {
		a := material(t, r.Notation, "a").Accidental
		require.NotNil(t, a)
		assert.Nil(t, a.EffectiveCautionary)
		assert.Equal(t, new(true), a.EffectiveEditorial)
		pitch14Status(t, a.Defaults, score.ResolutionUnavailable, "pitch-default-unavailable", a.Node)
		notationProblem(t, r.Notation, a.Node, "pitch-default-unavailable")
	})
}

// C14-5..7: profile applicability is independent of requested projection mode.
func TestPitch14TransposeModesAndReasons(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, d, c, o, reason, written, sounding string
		raw                                      musicxml.TransposeValues
	}{
		{"B flat", "-1", "-2", "", "", "C5", "B(-1)4", musicxml.TransposeValues{Diatonic: new(int64(-1)), Chromatic: -2}},
		{"octave plus second", "-1", "-2", "-1", "", "C5", "B(-1)3", musicxml.TransposeValues{Diatonic: new(int64(-1)), Chromatic: -2, OctaveChange: new(int64(-1))}},
		{"octave only", "", "-12", "", "", "C5", "C4", musicxml.TransposeValues{Chromatic: -12}},
		{"explicit zero", "0", "0", "0", "", "C5", "C5", musicxml.TransposeValues{Diatonic: new(int64(0)), Chromatic: 0, OctaveChange: new(int64(0))}},
		{"missing diatonic", "", "-2", "", "transpose-diatonic-unavailable", "C5", "C5", musicxml.TransposeValues{Chromatic: -2}},
		{"fractional", "1", "1.5", "", "transpose-chromatic-unavailable", "C5", "C5", musicxml.TransposeValues{Diatonic: new(int64(1)), Chromatic: 1.5}},
		{"inconsistent spelling", "-1", "-12", "", "transpose-spelling-unavailable", "C5", "C5", musicxml.TransposeValues{Diatonic: new(int64(-1)), Chromatic: -12}},
	}
	for _, tt := range cases {
		for _, mode := range []musicxml.PitchMode{musicxml.PitchWritten, musicxml.PitchSounding} {
			t.Run(fmt.Sprintf("%s/%d", tt.name, mode), func(t *testing.T) {
				t.Parallel()
				f := transposed([]string{transposeEl("", tt.d, tt.c, tt.o)}, c5("4", "whole").withAttrs(` id="a"`))
				r := notationImport(t, f, false, musicxml.WithPitchMode(mode), musicxml.WithReport(false))
				n := r.Notation
				rows, e := n.Transposes(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, rows, 1)
				v := rows[0]
				assert.Equal(t, tt.raw, v.Values)
				direct, e := n.Transpose(v.Node)
				require.NoError(t, e)
				assert.Equal(t, v, direct)

				assert.Nil(t, v.Number)
				assert.Equal(t, score.StructureID(0), v.Scope.Staff)
				if tt.reason == "" {
					pitch14Status(t, v.Applicability, score.ResolutionResolved, "")
				} else {
					pitch14Status(t, v.Applicability, score.ResolutionUnavailable, tt.reason, v.Node)
				}
				p, e := n.PitchModeForPart(notationID(t, n, "P1"))
				require.NoError(t, e)
				assert.True(t, p.Projection)
				assert.Equal(t, mode, p.Requested)
				applied := mode
				if tt.reason != "" {
					applied = musicxml.PitchWritten
					pitch14Status(t, p.Applicability, score.ResolutionUnavailable, "transpose-part-unavailable", v.Node)
					assert.Equal(t, []score.StructureID{v.Node}, p.Blockers)
				} else {
					pitch14Status(t, p.Applicability, score.ResolutionResolved, "")
					assert.Empty(t, p.Blockers)
				}
				assert.Equal(t, applied, p.Applied)
				m := material(t, n, "a")
				assert.Equal(t, mx.Step("C"), m.Pitch.Step)
				assert.Equal(t, mx.Octave(5), m.Pitch.Octave)
				want := tt.written
				if mode == musicxml.PitchSounding {
					want = tt.sounding
				}
				assert.Equal(t, want, noteText(m.Note))
			})
		}
	}
}

func TestPitch14DoubleForPartAndConcertScore(t *testing.T) {
	t.Parallel()
	for _, above := range []string{"", ` above="no"`, ` above="yes"`, ` above="alien"`} {
		t.Run(above, func(t *testing.T) {
			t.Parallel()
			f := withConcertScore(transposed([]string{`<transpose><diatonic>0</diatonic><chromatic>0</chromatic><double` + above + `/></transpose>`, `<for-part id="derived" number="9"><part-clef><sign>F</sign></part-clef><part-transpose><diatonic>-1</diatonic><chromatic>-2</chromatic><double above="yes"/></part-transpose></for-part>`}, c5("4", "whole").withAttrs(` id="a"`)))
			pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				rows, e := n.Transposes(score.StructureScope{})
				require.NoError(t, e)
				require.Len(t, rows, 1)
				d := rows[0].Values.Double
				require.NotNil(t, d)
				if above == ` above="alien"` {
					assert.Nil(t, d.EffectiveAbove)
					assert.Equal(t, "pitch-default-unavailable", d.Reading.Reason)
				} else {
					assert.Equal(t, new(above == ` above="yes"`), d.EffectiveAbove)
					pitch14Status(t, d.Reading, score.ResolutionResolved, "")
				}
				if above == "" {
					assert.Nil(t, d.Above)
				}
				pitch14Status(t, rows[0].Applicability, score.ResolutionResolved, "")
				fps, e := n.ForParts(notationID(t, n, "P1"))
				require.NoError(t, e)
				require.Len(t, fps, 1)
				fp := fps[0]
				assert.Equal(t, notationID(t, n, "derived"), fp.Node)
				assert.Equal(t, new(uint64(9)), fp.Number)
				assert.Equal(t, "F", fp.Clef.Sign)
				assert.NotZero(t, fp.ClefNode)
				assert.NotZero(t, fp.TransposeNode)
				assert.Equal(t, new(int64(-1)), fp.Transpose.Diatonic)
				assert.Equal(t, new(true), fp.Transpose.Double.EffectiveAbove)
				pitch14Status(t, fp.TargetReading, score.ResolutionResolved, "")
				assert.Equal(t, "C5", noteText(material(t, n, "a").Note))
				notes, e := n.Notes(score.StructureScope{})
				require.NoError(t, e)
				assert.Len(t, notes, 1)
			})
		})
	}
}

// C14-4,17: same occurrence, one normalizer, optional projection.
func TestPitch14KeyProfilesUseExistingSignature(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(attributes(`<key><fifths>0</fifths></key>`, `<key><cancel>-2</cancel><fifths>8</fifths><mode>none</mode><key-octave number="1" cancel="yes">3</key-octave><key-octave number="8">9</key-octave></key>`, `<key><key-step>F</key-step><key-alter>0.5</key-alter><key-accidental>flat</key-accidental><key-step>B</key-step><key-alter>-1.25</key-alter><key-octave number="2">0</key-octave></key>`, `<key/>`), c4w().withAttrs(` id="a"`)))
	pitch14Forms(t, f, func(t *testing.T, r *musicxml.Result) {
		rows, e := r.Notation.Keys(score.StructureScope{})
		require.NoError(t, e)
		require.Len(t, rows, 4)
		require.Len(t, r.Parts[0].Keys, 4)
		for i, k := range rows {
			require.NotNil(t, k.Projection)
			assert.Equal(t, r.Parts[0].Keys[i].ID(), *k.Projection)
			assert.Equal(t, r.Parts[0].Keys[i].Source(), k.Source)
			sig, known := r.Parts[0].Keys[i].Signature()
			require.True(t, known)
			require.NotNil(t, k.Signature)
			assert.Equal(t, rhythmFreeze(sig), rhythmFreeze(*k.Signature))
			pitch14Status(t, k.Reading, score.ResolutionResolved, "")
			one, e := r.Notation.Key(k.Node)
			require.NoError(t, e)
			assert.Equal(t, k.Source, one.Source)
		}
		assert.Nil(t, rows[0].Signature.Mode)
		assert.Equal(t, new("none"), rows[1].Signature.Mode)
		assert.Equal(t, new(8), rows[1].Signature.Fifths)
		assert.Len(t, rows[2].Signature.Signs, 2)
		assert.Nil(t, material(t, r.Notation, "a").Pitch.Alter)
	})
}

func TestPitch14RawNonfiniteTransposeIsNotRounded(t *testing.T) {
	t.Parallel()
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), .5} {
		t.Run(fmt.Sprint(v), func(t *testing.T) {
			t.Parallel()
			doc := decodeText(t, transposed([]string{tr("1", "2")}, c4w()).partwise())
			in := notationAliasCarriers(t, doc)
			in.attributes[0].Transpose[0].Chromatic = mx.Semitones(v)
			r, e := musicxml.Import(doc, musicxml.WithReport(false))
			require.NoError(t, e)
			rows, e := r.Notation.Transposes(score.StructureScope{})
			require.NoError(t, e)
			require.Len(t, rows, 1)
			if math.IsNaN(v) {
				assert.True(t, math.IsNaN(rows[0].Values.Chromatic))
			} else {
				assert.Equal(t, v, rows[0].Values.Chromatic)
			}
			pitch14Status(t, rows[0].Applicability, score.ResolutionUnavailable, "transpose-chromatic-unavailable", rows[0].Node)
		})
	}
}

func TestPitch14ClefRawValuesAcrossBothProjectionModes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, body string
		raw        musicxml.ClefValues
	}{
		{"absent optional fields", "", musicxml.ClefValues{Sign: "G"}},
		{"explicit zero", "<line>0</line><clef-octave-change>0</clef-octave-change>", musicxml.ClefValues{Sign: "G", Line: new(int64(0)), OctaveChange: new(int64(0))}},
		{"line and octave difference", "<line>2</line><clef-octave-change>-1</clef-octave-change>", musicxml.ClefValues{Sign: "G", Line: new(int64(2)), OctaveChange: new(int64(-1))}},
		{"positive octave difference", "<line>4</line><clef-octave-change>1</clef-octave-change>", musicxml.ClefValues{Sign: "G", Line: new(int64(4)), OctaveChange: new(int64(1))}},
	}
	for _, tt := range cases {
		for _, mode := range []musicxml.PitchMode{musicxml.PitchWritten, musicxml.PitchSounding} {
			for _, tw := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/mode%d/timewise%t", tt.name, mode, tw), func(t *testing.T) {
					t.Parallel()
					f := onePart(bar1(attributes(pitch14Clef("", "G", tt.body)), c5("4", "whole").withAttrs(` id="a"`)))
					n := notationImport(t, f, tw, musicxml.WithPitchMode(mode)).Notation
					rows, e := n.Clefs(score.StructureScope{})
					require.NoError(t, e)
					require.Len(t, rows, 1)
					assert.Equal(t, tt.raw, rows[0].Values)
					one, e := n.Clef(rows[0].Node)
					require.NoError(t, e)
					assert.Equal(t, rows[0], one)
					assert.Equal(t, "C5", noteText(material(t, n, "a").Note))
				})
			}
		}
	}
}
