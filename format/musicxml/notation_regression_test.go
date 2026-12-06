package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotationUnprojectedNotesAndCollapsedRestOrigins(t *testing.T) {
	t.Parallel()
	t.Run("every source note has an independent identity", func(t *testing.T) {
		t.Parallel()
		fixture := onePart(bar1(
			c4("1", "quarter").asCue().withAttrs(` id="cue"`), unpitchedNote("1", "quarter").withAttrs(` id="unpitched"`),
			c4("1", "quarter").asGrace(`<grace steal-time-following="10"/>`).withAttrs(` id="grace"`), c4("1", "quarter").withAttrs(` id="ordinary"`)))
		n := notationImport(t, fixture, false).Notation
		s := notationStructure(t, n)
		sources := notationSources(t, n, "note")
		require.Len(t, sources, 4)
		ids := map[score.StructureID]bool{}
		for _, name := range []string{"cue", "unpitched", "grace", "ordinary"} {
			id := notationID(t, n, name)
			assert.False(t, ids[id])
			ids[id] = true
			node, found, e := s.Node(id)
			require.NoError(t, e)
			require.True(t, found)
			assert.Equal(t, score.StructureEvent, node.Kind)
			o := notationOccurrence(t, s, id)
			assert.Equal(t, notationID(t, n, "P1"), o.Part)
		}
		unprojected, e := n.Projections(notationID(t, n, "unpitched"))
		require.NoError(t, e)
		assert.Nil(t, unprojected)
	})
	t.Run("collapsed rest contains every written note", func(t *testing.T) {
		t.Parallel()
		fixture := onePart(
			bar1(attributes(`<measure-style><multiple-rest>2</multiple-rest></measure-style>`), measureRest("4").withAttrs(` id="r1"`)),
			meas("2", measureRest("4").withAttrs(` id="r2"`)))
		n := notationImport(t, fixture, false).Notation
		r1, r2 := notationID(t, n, "r1"), notationID(t, n, "r2")
		a, e := n.Projections(r1)
		require.NoError(t, e)
		require.Len(t, a, 1)
		b, e := n.Projections(r2)
		require.NoError(t, e)
		require.Len(t, b, 1)
		assert.Equal(t, a[0].Place, b[0].Place)
		assert.Equal(t, -1, a[0].NoteIndex)
		assert.Equal(t, -1, b[0].NoteIndex)
		origins, e := n.Origins(a[0].PartIndex, a[0].Place, -1)
		require.NoError(t, e)
		assert.Equal(t, []score.StructureID{r1, r2}, origins)
	})
}

func TestNotationSourcePathsAndCarrierIdentity(t *testing.T) {
	t.Parallel()
	fixture := onePart(bar1(attributes(`<staff-details><line-detail line="1"/><staff-size>80</staff-size></staff-details><for-part id="transposed"><part-transpose><chromatic>0</chromatic></part-transpose></for-part><directive/>`),
		`<direction><direction-type><dashes type="start"/><bracket type="start" line-end="none"/><staff-divide type="down"/><image source="images/local.svg" type="image/svg+xml"/></direction-type><voice>1</voice><staff>1</staff></direction>`, c4w().withAttrs(` id="n"`).withNotations(`<ornaments><wavy-line type="start"/></ornaments>`)))
	fixture.header = `<defaults><concert-score/></defaults>`
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			n := notationImport(t, fixture, tw).Notation
			s := notationStructure(t, n)
			sources, e := n.Sources()
			require.NoError(t, e)
			root := "score-partwise"
			if tw {
				root = "score-timewise"
			}
			seen := map[score.StructureID]bool{}
			for _, source := range sources {
				assert.False(t, seen[source.Node], "each source node appears once")
				seen[source.Node] = true
				require.NotEmpty(t, source.Path)
				assert.Equal(t, musicxml.SourceStep{Element: root, Ordinal: 1}, source.Path[0])
				for _, step := range source.Path {
					assert.Positive(t, step.Ordinal)
					assert.NotEmpty(t, step.Element)
					assert.NotContains(t, step.Element, "@")
				}
			}
			for _, element := range []string{"concert-score", "staff-details", "line-detail", "staff-size", "for-part", "directive", "direction", "direction-type", "dashes", "bracket", "wavy-line", "staff-divide", "image", "note"} {
				assert.NotEmpty(t, notationSources(t, n, element), "carrier %s", element)
			}
			note := notationID(t, n, "n")
			source, found, e := n.Source(note)
			require.NoError(t, e)
			require.True(t, found)
			want := []musicxml.SourceStep{{Element: root, Ordinal: 1}}
			if tw {
				want = append(want, musicxml.SourceStep{Element: "measure", Ordinal: 1}, musicxml.SourceStep{Element: "part", Ordinal: 1})
			} else {
				want = append(want, musicxml.SourceStep{Element: "part", Ordinal: 1}, musicxml.SourceStep{Element: "measure", Ordinal: 1})
			}
			want = append(want, musicxml.SourceStep{Element: "note", Ordinal: 1})
			assert.Equal(t, want, source.Path)
			directionSource := notationSources(t, n, "direction")
			require.Len(t, directionSource, 1)
			parent := notationOccurrence(t, s, directionSource[0].Node)
			dashes := notationSources(t, n, "dashes")
			require.Len(t, dashes, 1)
			child := notationOccurrence(t, s, dashes[0].Node)
			assert.Equal(t, parent.Voice.Target, child.Voice.Target)
			assert.Equal(t, score.OriginDerived, child.Voice.Origin)
			assert.Equal(t, "musicxml.scope.parent", child.Voice.Rule)
			assert.Contains(t, child.Voice.Evidence, parent.Node)
			definitions, e := n.FindXMLID("transposed")
			require.NoError(t, e)
			require.Len(t, definitions, 1, "for-part id is an ID definition")
		})
	}
}

func TestNotationUnmatchedPartGroups(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, list, code string }{
		{"stop only", `<part-group type="stop"/>` + scorePart("P1", "Part"), "group-unmatched-stop"},
		{"open start", `<part-group type="start"/>` + scorePart("P1", "Part"), "group-unmatched-start"},
		{"repeated start", `<part-group type="start"/><part-group type="start"/>` + scorePart("P1", "Part") + `<part-group type="stop"/>`, "group-ambiguous"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(c4w()))
			fixture.partList = tt.list
			n := notationImport(t, fixture, false).Notation
			markers, e := n.PartGroupMarkers()
			require.NoError(t, e)
			require.NotEmpty(t, markers)
			problems, e := n.Problems()
			require.NoError(t, e)
			var codes []string
			for _, p := range problems {
				codes = append(codes, p.Code)
			}
			assert.Contains(t, codes, tt.code)
			if tt.name == "stop only" {
				assert.Zero(t, markers[0].Group)
			}
		})
	}
}

func TestNotationDocumentMutationAndSourceDistinctEquality(t *testing.T) {
	t.Parallel()
	fixture := onePart(bar1(c4w().withAttrs(` id="note"`).withStaff("1")))
	doc := decodeText(t, fixture.partwise())
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	before, e := musicxml.Import(doc)
	require.NoError(t, e)
	require.NotNil(t, before.Notation)
	for i := range pw.Part[0].Measure[0].Content {
		entry := &pw.Part[0].Measure[0].Content[i]
		if entry.Note != nil {
			require.NotNil(t, entry.Note.ID)
			require.NotNil(t, entry.Note.Voice)
			require.NotNil(t, entry.Note.Staff)
			*entry.Note.ID = "changed"
			*entry.Note.Voice = ""
			*entry.Note.Staff = 2
		}
	}
	after, e := musicxml.Import(doc)
	require.NoError(t, e)
	assert.False(t, before.Notation.Equal(after.Notation))
	assert.False(t, before.Equal(after))
	old, e := before.Notation.FindXMLID("note")
	require.NoError(t, e)
	require.Len(t, old, 1)
	source, found, e := before.Notation.Source(old[0])
	require.NoError(t, e)
	require.True(t, found)
	assert.Equal(t, new("note"), source.XMLID)
	assert.Equal(t, new("1"), source.Voice)
	assert.Equal(t, new(uint64(1)), source.Staff)
	changed, e := before.Notation.FindXMLID("changed")
	require.NoError(t, e)
	assert.Nil(t, changed)
	timewise := notationImport(t, fixture, true)
	assert.False(t, before.Notation.Equal(timewise.Notation), "different source root remains observable")
}

func TestNotationDirectDocumentDeclarationPresence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, key string
		set       func(*mx.Attributes)
		presence  score.StructurePresence
	}{
		{"staves zero", "staves", func(a *mx.Attributes) { a.Staves = new(mx.NonNegativeInteger(0)) }, score.PresenceValue},
		{"instruments zero", "instruments", func(a *mx.Attributes) { a.Instruments = new(mx.NonNegativeInteger(0)) }, score.PresenceValue},
		{"key empty", "key", func(a *mx.Attributes) { a.Key = []mx.Key{{}} }, score.PresenceEmpty},
		{"key fifths zero", "key", func(a *mx.Attributes) { a.Key = []mx.Key{{Fifths: new(mx.Fifths(0))}} }, score.PresenceValue},
		{"time model choice", "time", func(a *mx.Attributes) {}, score.PresenceValue},
		{"clef empty", "clef", func(a *mx.Attributes) { a.Clef = []mx.Clef{{}} }, score.PresenceEmpty},
		{"clef line zero", "clef", func(a *mx.Attributes) { a.Clef = []mx.Clef{{Line: new(mx.StaffLinePosition(0))}} }, score.PresenceValue},
		{"transpose value zero", "transpose", func(a *mx.Attributes) { a.Transpose = []mx.Transpose{{}} }, score.PresenceValue},
		{"staff details empty", "staff-details", func(a *mx.Attributes) { a.StaffDetails = []mx.StaffDetails{{}} }, score.PresenceEmpty},
		{"staff details capo zero", "staff-details", func(a *mx.Attributes) { a.StaffDetails = []mx.StaffDetails{{Capo: new(mx.NonNegativeInteger(0))}} }, score.PresenceValue},
		{"measure style empty", "measure-style", func(a *mx.Attributes) { a.MeasureStyle = []mx.MeasureStyle{{}} }, score.PresenceEmpty},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			document := decodeText(t, onePart(bar1(c4w())).partwise())
			pw, ok := mx.AsScorePartwise(document)
			require.True(t, ok)
			require.NotEmpty(t, pw.Part[0].Measure[0].Content)
			var attrs *mx.Attributes
			for i := range pw.Part[0].Measure[0].Content {
				if a := pw.Part[0].Measure[0].Content[i].Attributes; a != nil {
					attrs = a
					break
				}
			}
			require.NotNil(t, attrs)
			tt.set(attrs)
			r, e := musicxml.Import(document)
			require.NoError(t, e)
			require.NotNil(t, r.Notation)
			_, c := declarationChange(t, r.Notation, tt.key)
			assert.Equal(t, tt.presence, c.Presence)
		})
	}
}

func TestNotationEmptyTimeRetainsRefusalAndNoPartialResult(t *testing.T) {
	t.Parallel()
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprint(fallback), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(attributes(`<time/>`), c4w()))
			var opts []musicxml.Option
			if fallback {
				opts = append(opts, musicxml.WithFallbackMeter(meter.FourFour()))
			}
			r, e := musicxml.Import(decodeText(t, fixture.partwise()), opts...)
			assert.Nil(t, r)
			assert.ErrorIs(t, e, musicxml.ErrNoMeter)
		})
	}
}

func TestNotationExplicitEmptyIDAndIDREFStayDistinct(t *testing.T) {
	t.Parallel()
	n := notationImport(t, onePart(bar1(`<sound><play id=""/></sound>`, c4w().withAttrs(` id=""`))), false).Notation
	s := notationStructure(t, n)
	ids, e := n.FindXMLID("")
	require.NoError(t, e)
	require.Len(t, ids, 1)
	source, found, e := n.Source(ids[0])
	require.NoError(t, e)
	require.True(t, found)
	assert.Equal(t, new(""), source.XMLID)
	play := notationSources(t, n, "play")
	require.Len(t, play, 1)
	assert.Nil(t, play[0].XMLID)
	relation := notationRelation(t, s, play[0].Node, score.RelationReference)
	assert.Equal(t, score.ResolutionUnavailable, relation.Resolution)
	assert.Nil(t, relation.Targets)
}

// P17 assigns layers before the musical projection can omit a note or an
// entire layer. A derived structural voice preserves that established result.
func TestNotationDerivedUnprojectedLayer(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		unprojected xnote
		slash       bool
	}{
		{"cue", c4w().asCue(), false},
		{"unpitched", unpitchedNote("4", "whole"), false},
		{"slash", c4w(), true},
	}
	for _, tc := range cases {
		for _, tw := range []bool{false, true} {
			t.Run(tc.name+"/"+fmt.Sprint(tw), func(t *testing.T) {
				t.Parallel()
				items := []any{c4w().withoutVoice().withAttrs(` id="first"`), backup("4")}
				if tc.slash {
					items = append(items, attributes(`<measure-style><slash type="start"/></measure-style>`))
				}
				items = append(items, tc.unprojected.withoutVoice().withAttrs(` id="omitted"`))
				if tc.slash {
					items = append(items, attributes(`<measure-style><slash type="stop"/></measure-style>`))
				}
				items = append(items, backup("4"), c4("2", "half").withoutVoice().withAttrs(` id="third"`))
				r := notationImport(t, onePart(bar1(items...)), tw)
				n := r.Notation
				s := notationStructure(t, n)
				part := notationID(t, n, "P1")
				voices, err := s.Voices(part)
				require.NoError(t, err)
				require.Len(t, voices, 3, "P17 layers 1, 2 and 3 exist independently of Track projection")
				for i, name := range []string{"first", "omitted", "third"} {
					id := notationID(t, n, name)
					o := notationOccurrence(t, s, id)
					assert.Equal(t, score.OriginDerived, o.Voice.Origin)
					assert.Equal(t, "musicxml.voice.p17", o.Voice.Rule)
					assert.Equal(t, voices[i].ID, o.Voice.Target)
					assert.Contains(t, o.Voice.Evidence, id)
					source, found, err := n.Source(id)
					require.NoError(t, err)
					require.True(t, found)
					assert.Nil(t, source.Voice, "derived membership does not invent an XML voice")
					_, found, err = n.Source(voices[i].ID)
					require.NoError(t, err)
					assert.False(t, found, "a synthetic voice is not an invented source carrier")
				}
				projections, err := n.Projections(notationID(t, n, "omitted"))
				require.NoError(t, err)
				if tc.slash {
					assert.Len(t, projections, 1, "definite slash material is projected")
					require.Len(t, r.Parts[0].Voices, 3)
					for i, v := range r.Parts[0].Voices {
						assert.Equal(t, i+1, v.Layer)
					}
					vp, err := n.VoiceProjections()
					require.NoError(t, err)
					require.Len(t, vp, 3)
					for i, p := range vp {
						assert.Equal(t, voices[i].ID, p.Node)
						assert.Equal(t, r.Parts[0].Voices[i].Voice, p.Voice)
					}
					return
				}
				assert.Empty(t, projections)
				require.Len(t, r.Parts, 1)
				require.Len(t, r.Parts[0].Voices, 2)
				assert.Equal(t, musicxml.VoiceUnlabeled, r.Parts[0].Voices[0].Kind)
				assert.Equal(t, musicxml.VoiceUnlabeled, r.Parts[0].Voices[1].Kind)
				assert.Equal(t, 1, r.Parts[0].Voices[0].Layer)
				assert.Equal(t, 3, r.Parts[0].Voices[1].Layer)
				vp, err := n.VoiceProjections()
				require.NoError(t, err)
				assert.Equal(t, []musicxml.VoiceProjection{
					{Node: voices[0].ID, PartIndex: 0, Voice: r.Parts[0].Voices[0].Voice},
					{Node: voices[2].ID, PartIndex: 0, Voice: r.Parts[0].Voices[1].Voice},
				}, vp, "no VoiceProjection exists for omitted layer 2")
			})
		}
	}
}

func TestNotationUnestablishedLayerAndNoSourceNotes(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run("untransferred grace/"+fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(bar1(c4("", "eighth").asGrace("<grace/>").asCue().withoutVoice().withAttrs(` id="omitted"`), c4w().withoutVoice().withAttrs(` id="main"`)))
			n := notationImport(t, fixture, tw).Notation
			s := notationStructure(t, n)
			id := notationID(t, n, "omitted")
			o := notationOccurrence(t, s, id)
			assert.Equal(t, score.OriginAbsent, o.Voice.Origin)
			assert.Zero(t, o.Voice.Target)
			assert.Empty(t, o.Voice.Rule)
			assert.Empty(t, o.Voice.Evidence)
			p, err := n.Projections(id)
			require.NoError(t, err)
			assert.Empty(t, p)
			voices, err := s.Voices(notationID(t, n, "P1"))
			require.NoError(t, err)
			require.Len(t, voices, 1, "untransferred grace does not establish a separate P17 layer")
			main := notationOccurrence(t, s, notationID(t, n, "main"))
			assert.Equal(t, score.OriginDerived, main.Voice.Origin)
			assert.Equal(t, voices[0].ID, main.Voice.Target)
		})
		t.Run("no source notes/"+fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r := notationImport(t, onePart(bar1()), tw)
			n := r.Notation
			s := notationStructure(t, n)
			assert.Empty(t, notationSources(t, n, "note"))
			voices, err := s.Voices(notationID(t, n, "P1"))
			require.NoError(t, err)
			assert.Empty(t, voices)
			projections, err := n.VoiceProjections()
			require.NoError(t, err)
			assert.Empty(t, projections, "Track VoiceUnmatched does not fabricate a source voice")
			require.Len(t, r.Parts, 1)
			require.Len(t, r.Parts[0].Voices, 1)
			assert.Equal(t, musicxml.VoiceUnmatched, r.Parts[0].Voices[0].Kind)
		})
	}
}
