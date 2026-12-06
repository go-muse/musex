package musicxml_test

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func rhythmRichFixture() xdoc {
	a := c4("4", "quarter").withAttrs(` id="a"`).withStaff("1").withStem("up").withTuplet(3, 2, `<normal-type>eighth</normal-type><normal-dot/>`).withNotations(rhythmTuplet("start", "2", rhythmPortion("actual", "3", "eighth", 1)+rhythmPortion("normal", "2", "quarter", 0)))
	a.notehead = `<notehead filled="no" parentheses="yes" smufl="noteheadDiamondWhite">diamond</notehead><notehead-text><display-text xml:lang="en" xml:space="preserve" dir="rtl" underline="1" overline="2" line-through="3" enclosure="circle"> Do </display-text><accidental-text smufl="accidentalSharp">sharp</accidental-text></notehead-text>`
	a = rhythmBeamed(a, rhythmBeam("begin", ` fan="alien" repeater="yes"`))
	b := rhythmBeamed(c4("4", "quarter").withAttrs(` id="b"`).withNotations(rhythmTuplet("stop", "2", rhythmPortion("actual", "5", "eighth", 0))), rhythmBeam("end", ""))
	return onePart(meas("1", attributes(divisions("4"), `<staves>2</staves>`, rhythmTime(` number="1" symbol="normal" separator="none" print-object="yes"`, rhythmPair("4", "4")+`<interchangeable symbol="cut" separator="adjacent"><time-relation>equals</time-relation>`+rhythmPair("2", "2")+`</interchangeable>`), `<measure-style number="1"><multiple-rest>2</multiple-rest><slash type="start" use-stems="no" use-dots="yes"><slash-type>eighth</slash-type><slash-dot/><except-voice>1</except-voice><except-voice>02</except-voice></slash></measure-style>`), a, b, `<barline location="middle"><bar-style>light-heavy</bar-style></barline>`, materialSlash("stop", "1", "")), meas("2", rest("4", "quarter")))
}

// Snapshot only public DTO fields and public String methods; never inspect a
// domain value's private representation. The string owns all expected data.
func rhythmFreeze(value any) string {
	var walk func(reflect.Value) string
	walk = func(v reflect.Value) string {
		if !v.IsValid() {
			return "invalid"
		}
		if v.CanInterface() {
			if s, ok := v.Interface().(fmt.Stringer); ok {
				return v.Type().String() + ":" + s.String()
			}
		}
		switch v.Kind() {
		case reflect.Interface, reflect.Pointer:
			if v.IsNil() {
				return "nil"
			}
			return "&" + walk(v.Elem())
		case reflect.Slice, reflect.Array:
			var b strings.Builder
			b.WriteString("[")
			for i := range v.Len() {
				b.WriteString(walk(v.Index(i)))
				b.WriteString(";")
			}
			return b.String() + "]"
		case reflect.Struct:
			var b strings.Builder
			b.WriteString(v.Type().String() + "{")
			for i := range v.NumField() {
				if v.Type().Field(i).IsExported() {
					b.WriteString(v.Type().Field(i).Name + ":" + walk(v.Field(i)) + ";")
				}
			}
			return b.String() + "}"
		default:
			if v.CanInterface() {
				return fmt.Sprint(v.Interface())
			}
			return "private"
		}
	}
	return walk(reflect.ValueOf(value))
}
func rhythmDamage(value any) {
	var walk func(reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface, reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Slice, reflect.Array:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.String:
			if v.CanSet() {
				v.SetString("damaged")
			}
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			if v.CanSet() {
				v.SetUint(0)
			}
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			if v.CanSet() {
				v.SetInt(-1)
			}
		case reflect.Bool:
			if v.CanSet() {
				v.SetBool(!v.Bool())
			}
		}
	}
	walk(reflect.ValueOf(value))
}

type rhythmQuery struct {
	name string
	call func() (any, error)
}

func rhythmQueries(n *musicxml.Notation, s score.StructureScope, at score.StructurePoint, key, slash, voice score.StructureID) []rhythmQuery {
	lists := rhythmListQueries(n, s)
	return append(lists,
		rhythmQuery{"selection", func() (any, error) { return n.TimeAt(s, at) }},

		rhythmQuery{"material at", func() (any, error) { return n.MaterialAt(s, at) }},
		rhythmQuery{"one tuplet", func() (any, error) { v, _, err := n.Tuplet(key); return v, err }},
		rhythmQuery{"nesting", func() (any, error) { _, v, err := n.TupletNesting(key, key); return v, err }},
		rhythmQuery{"exclusion", func() (any, error) { _, v, err := n.SlashExcludes(slash, voice); return v, err }})
}
func rhythmListQueries(n *musicxml.Notation, s score.StructureScope) []rhythmQuery {
	return []rhythmQuery{
		{"times", func() (any, error) { return n.Times(s) }},
		{"tuplets", func() (any, error) { return n.Tuplets(s) }},
		{"tuplet markers", func() (any, error) { return n.TupletMarkers(s) }},
		{"beams", func() (any, error) { return n.Beams(s) }},
		{"beam markers", func() (any, error) { return n.BeamMarkers(s) }},
		{"barlines", func() (any, error) { return n.Barlines(s) }},
		{"multiple rests", func() (any, error) { return n.MultipleRests(s) }},
		{"slashes", func() (any, error) { return n.SlashMarkers(s) }},
		{"notes", func() (any, error) { return n.Notes(s) }},
	}
}

func TestRhythmDeepOwnershipOfEveryPublicQueryAndInput(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := rhythmRichFixture()
			text := f.partwise()
			if tw {
				text = f.timewise()
			}
			doc := decodeText(t, text)
			r, err := musicxml.Import(doc)
			require.NoError(t, err)
			n := r.Notation
			scope := rhythmStaffScope(t, n, "a")
			at := *material(t, n, "a").Time.Start
			gs, err := n.Tuplets(score.StructureScope{})
			require.NoError(t, err)
			require.Len(t, gs, 1)
			ss, err := n.SlashMarkers(score.StructureScope{})
			require.NoError(t, err)
			require.Len(t, ss, 2)
			queries := rhythmQueries(n, scope, at, gs[0].Key, ss[0].Node, rhythmScope(t, n, "a").Voice)
			// Include the single-note deep-copy path alongside Notes and MaterialAt.
			noteID := notationID(t, n, "a")
			queries = append(queries, rhythmQuery{"single note", func() (any, error) { v, _, err := n.Note(noteID); return v, err }})
			expected := make([]string, len(queries))
			for i, q := range queries {
				value, err := q.call()
				require.NoError(t, err, q.name)
				expected[i] = rhythmFreeze(value)
				rhythmDamage(value)
				fresh, err := q.call()
				require.NoError(t, err, q.name)
				assert.Equal(t, expected[i], rhythmFreeze(fresh), q.name)
			}
			input := notationAliasCarriers(t, doc)
			require.NotEmpty(t, input.notes)
			note := input.notes[0]
			require.NotNil(t, note.TimeModification)
			note.TimeModification.NormalType = new(mx.NoteTypeValue("whole"))
			note.TimeModification.NormalDot = nil
			require.NotNil(t, note.Stem)
			note.Stem.Value = "down"
			require.NotNil(t, note.Notehead)
			note.Notehead.Value = "normal"
			require.NotNil(t, note.NoteheadText)
			require.NotEmpty(t, note.NoteheadText.Content)
			require.NotNil(t, note.NoteheadText.Content[0].DisplayText)
			require.NotEmpty(t, note.Beam)
			require.NotEmpty(t, note.Notations)
			require.NotEmpty(t, note.Notations[0].Content)
			require.NotNil(t, note.Notations[0].Content[0].Tuplet)
			note.NoteheadText.Content[0].DisplayText.Value = "changed"
			note.Beam[0].Value = "end"
			note.Notations[0].Content[0].Tuplet.Type = "stop"
			for _, a := range input.attributes {
				for i := range a.Time {
					a.Time[i].Symbol = new(mx.TimeSymbol("cut"))
					a.Time[i].Content = nil
				}
				for i := range a.MeasureStyle {
					if a.MeasureStyle[i].MultipleRest != nil {
						a.MeasureStyle[i].MultipleRest.Value = 99
					}
					if a.MeasureStyle[i].Slash != nil {
						a.MeasureStyle[i].Slash.UseDots = new(mx.YesNo("no"))
						a.MeasureStyle[i].Slash.ExceptVoice = nil
					}
				}
			}
			for _, b := range input.barlines {
				b.Location = new(mx.RightLeftMiddle("left"))
			}
			for i, q := range queries {
				fresh, err := q.call()
				require.NoError(t, err, q.name)
				assert.Equal(t, expected[i], rhythmFreeze(fresh), "input mutation: "+q.name)
			}
			copied := *n
			var wg sync.WaitGroup
			failures := make(chan string, 16)
			for range 8 {
				wg.Go(func() {
					for range 10 {
						for i, q := range queries {
							v, err := q.call()
							if err != nil || rhythmFreeze(v) != expected[i] {
								failures <- q.name
								return
							}
							rhythmDamage(v)
						}
						if !n.Equal(&copied) {
							failures <- "Equal"
							return
						}
					}
				})
			}
			wg.Wait()
			close(failures)
			for failure := range failures {
				assert.Fail(t, "concurrent snapshot changed", failure)
			}
		})
	}
}

func TestRhythmEqualIncludesRawPresenceAndNewRelations(t *testing.T) {
	t.Parallel()
	f := rhythmRichFixture()
	base := f.partwise()
	for _, tc := range []struct{ name, from, to string }{
		{"time presence", ` symbol="normal"`, ``}, {"time components", `<beats>4</beats>`, `<beats>04</beats>`}, {"alternative", `<time-relation>equals</time-relation>`, `<time-relation>parentheses</time-relation>`},
		{"normal type", `<normal-type>eighth</normal-type>`, `<normal-type>quarter</normal-type>`}, {"normal dot", `<normal-dot/>`, ``},
		{"stem", `<stem>up</stem>`, `<stem>none</stem>`}, {"head filled", ` filled="no"`, ``}, {"head glyph", `noteheadDiamondWhite`, `noteheadDiamondBlack`}, {"head text", ` Do `, ` Re `}, {"text attributes", ` underline="1"`, ` underline="2"`},
		{"tuplet number", `number="2" bracket`, `number="3" bracket`}, {"tuplet portion", `<tuplet-number>3</tuplet-number>`, `<tuplet-number>7</tuplet-number>`}, {"beam fan", ` fan="alien"`, ` fan="none"`}, {"beam repeater", ` repeater="yes"`, ` repeater="no"`},
		{"bar style", `<bar-style>light-heavy</bar-style>`, `<bar-style>dashed</bar-style>`}, {"multiple rest", `<multiple-rest>2</multiple-rest>`, `<multiple-rest>1</multiple-rest>`}, {"slash dots", ` use-dots="yes"`, ` use-dots="no"`}, {"slash exception", `<except-voice>02</except-voice>`, `<except-voice>2</except-voice>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Contains(t, base, tc.from)
			a, err := musicxml.Import(decodeText(t, base), musicxml.WithReport(false))
			require.NoError(t, err)
			b, err := musicxml.Import(decodeText(t, strings.Replace(base, tc.from, tc.to, 1)))
			require.NoError(t, err)
			assert.False(t, a.Notation.Equal(b.Notation))
			assert.False(t, b.Notation.Equal(a.Notation))
			same, err := musicxml.Import(decodeText(t, base))
			require.NoError(t, err)
			assert.True(t, a.Notation.Equal(same.Notation))
		})
	}
}

func TestRhythmQueryErrorsAndEmptySelections(t *testing.T) {
	t.Parallel()
	var zero musicxml.Notation
	for _, q := range rhythmListQueries(&zero, score.StructureScope{}) {
		_, err := q.call()
		assert.ErrorIs(t, err, musicxml.ErrNotation, q.name)
	}
	_, err := zero.TimeAt(score.StructureScope{}, score.StructurePoint{})
	assert.ErrorIs(t, err, musicxml.ErrNotation)
	_, _, err = zero.Tuplet(0)
	assert.ErrorIs(t, err, musicxml.ErrNotation)
	_, _, err = zero.TupletNesting(0, 0)
	assert.ErrorIs(t, err, musicxml.ErrNotation)
	_, _, err = zero.SlashExcludes(0, 0)
	assert.ErrorIs(t, err, musicxml.ErrNotation)
	f := rhythmRichFixture()
	f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{materialBar(c4("4", "quarter").withAttrs(` id="other"`))}})
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		scope := rhythmStaffScope(t, n, "a")
		unknown := score.StructureID(math.MaxUint64)
		note := notationID(t, n, "a")
		part := notationID(t, n, "P1")
		other := rhythmScope(t, n, "other")
		at := *material(t, n, "a").Time.Start
		// Validate a supplied component even if the resulting selection would be empty.
		for _, bad := range []score.StructureScope{{Part: unknown}, {Part: note}, {Voice: part}, {Staff: note}, {Part: part, Staff: other.Staff}, {Part: part, Voice: other.Voice}} {
			for _, q := range rhythmListQueries(n, bad) {
				_, err := q.call()
				assert.ErrorIs(t, err, musicxml.ErrNotation, q.name)
			}
		}
		for _, q := range rhythmListQueries(n, score.StructureScope{Part: other.Part}) {
			v, err := q.call()
			require.NoError(t, err, q.name)
			if q.name != "notes" && q.name != "times" {
				assert.Empty(t, v, q.name)
			}
		}
		for _, bad := range []score.StructureScope{{}, {Part: part}, {Part: part, Voice: rhythmScope(t, n, "a").Voice, Staff: scope.Staff}, {Part: other.Part, Staff: scope.Staff}} {
			_, err := n.TimeAt(bad, at)
			assert.ErrorIs(t, err, musicxml.ErrNotation)
		}
		for _, bad := range []score.StructurePoint{{Measure: 0, Offset: fraction.Zero()}, {Measure: note, Offset: fraction.Zero()}, {Measure: material(t, n, "other").Time.Start.Measure, Offset: fraction.Zero()}, {Measure: at.Measure}, {Measure: at.Measure, Offset: fraction.FromInt(-1)}} {
			_, err := n.TimeAt(scope, bad)
			assert.ErrorIs(t, err, musicxml.ErrNotation)
		}
		for _, id := range []score.StructureID{0, unknown} {
			g, found, err := n.Tuplet(id)
			assert.ErrorIs(t, err, musicxml.ErrNotation)
			assert.False(t, found)
			assert.Equal(t, musicxml.TupletGroup{}, g)
		}
		g, found, err := n.Tuplet(note)
		require.NoError(t, err)
		assert.False(t, found)
		assert.Equal(t, musicxml.TupletGroup{}, g)
		gs, err := n.Tuplets(score.StructureScope{})
		require.NoError(t, err)
		require.NotEmpty(t, gs)
		_, _, err = n.TupletNesting(note, gs[0].Key)
		assert.ErrorIs(t, err, musicxml.ErrNotation)
		for _, q := range []func(score.StructureScope) (any, error){func(s score.StructureScope) (any, error) { return n.Times(s) }, func(s score.StructureScope) (any, error) { return n.Barlines(s) }, func(s score.StructureScope) (any, error) { return n.MultipleRests(s) }} {
			_, err := q(rhythmScope(t, n, "a"))
			assert.ErrorIs(t, err, musicxml.ErrNotation)
		}
		ss, err := n.SlashMarkers(score.StructureScope{})
		require.NoError(t, err)
		require.NotEmpty(t, ss)
		for _, ids := range [][2]score.StructureID{{0, scope.Staff}, {note, other.Voice}, {ss[0].Node, note}, {ss[0].Node, other.Voice}, {ss[0].Node, unknown}} {
			_, _, err := n.SlashExcludes(ids[0], ids[1])
			assert.ErrorIs(t, err, musicxml.ErrNotation)
		}
	})
}
