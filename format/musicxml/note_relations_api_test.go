package musicxml_test

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type nrQuery struct {
	name string
	call func() (any, error)
}
type nrPointQuery struct {
	name string
	call func(score.StructureID) (any, bool, error)
}

func nrLists(n *musicxml.Notation, s score.StructureScope) []nrQuery {
	return []nrQuery{
		{"markers", func() (any, error) { return n.NoteRelationMarkers(s) }},
		{"relations", func() (any, error) { return n.NoteRelations(s) }},
		{"fermatas", func() (any, error) { return n.Fermatas(s) }},
		{"arpeggiation markers", func() (any, error) { return n.ArpeggiationMarkers(s) }},
		{"arpeggiations", func() (any, error) { return n.Arpeggiations(s) }},
		{"graces", func() (any, error) { return n.Graces(s) }},
	}
}
func nrForNotes(n *musicxml.Notation, id score.StructureID) []nrQuery {
	return []nrQuery{
		{"markers for note", func() (any, error) { return n.NoteRelationMarkersForNote(id) }},
		{"relations for note", func() (any, error) { return n.NoteRelationsForNote(id) }},
		{"fermatas for note", func() (any, error) { return n.FermatasForNote(id) }},
		{"arpeggiation markers for note", func() (any, error) { return n.ArpeggiationMarkersForNote(id) }},
		{"arpeggiations for note", func() (any, error) { return n.ArpeggiationsForNote(id) }},
	}
}
func nrPoints(n *musicxml.Notation) []nrPointQuery {
	return []nrPointQuery{
		{"marker", func(id score.StructureID) (any, bool, error) { return n.NoteRelationMarker(id) }},
		{"relation", func(id score.StructureID) (any, bool, error) { return n.NoteRelation(id) }},
		{"fermata", func(id score.StructureID) (any, bool, error) { return n.Fermata(id) }},
		{"arpeggiation marker", func(id score.StructureID) (any, bool, error) { return n.ArpeggiationMarker(id) }},
		{"arpeggiation", func(id score.StructureID) (any, bool, error) { return n.Arpeggiation(id) }},
		{"grace", func(id score.StructureID) (any, bool, error) { return n.Grace(id) }},
	}
}
func nrFixture() xdoc {
	return onePart(materialBar(nrGraceNote("g", " slash=\"no\" steal-time-previous=\"0\" steal-time-following=\"33.25\" make-time=\"2.5\""),
		c4("4", "quarter").withAttrs(" id=\"a\"").withTieAttrs("start", " time-only=\"1\"").withNotations(
			"<tied type=\"start\" number=\"2\" line-type=\"dashed\"/><slur type=\"start\" number=\"1\"/><slide type=\"start\" accelerate=\"no\" beats=\"4\" first-beat=\"25\" last-beat=\"75\"> slide </slide><glissando type=\"start\" line-type=\"wavy\"> gliss </glissando><fermata>normal</fermata><arpeggiate number=\"2\" direction=\"up\" unbroken=\"no\"/>"),
		c4("4", "quarter").withAttrs(" id=\"z\"").withTieAttrs("stop", " time-only=\"1\"").withNotations(
			"<tied type=\"stop\" number=\"2\"/><slur type=\"stop\" number=\"1\"/><slide type=\"stop\"> end </slide><glissando type=\"stop\"> end </glissando>"),
		nrNote("orphan", "slur", "continue", " number=\"4\""),
		"<barline location=\"middle\"><fermata type=\"inverted\">square</fermata></barline>"))
}
func TestNoteRelationEveryQueryValidatesNotationIDsAndScope(t *testing.T) {
	t.Parallel()
	unknown := score.StructureID(math.MaxUint64)
	var zero musicxml.Notation
	for _, n := range []*musicxml.Notation{nil, &zero} {
		for _, q := range append(nrLists(n, score.StructureScope{}), nrForNotes(n, 1)...) {
			_, err := q.call()
			assert.ErrorIs(t, err, musicxml.ErrNotation, q.name)
		}
		for _, q := range nrPoints(n) {
			_, found, err := q.call(1)
			assert.ErrorIs(t, err, musicxml.ErrNotation, q.name)
			assert.False(t, found, q.name)
		}
	}
	f := nrFixture()
	f.parts = append(f.parts, xpart{id: "P2", measures: []xmeasure{materialBar(c4("4", "quarter").withAttrs(" id=\"empty\""))}})
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		note, part := notationID(t, n, "a"), notationID(t, n, "P1")
		other := rhythmScope(t, n, "empty")
		for _, bad := range []score.StructureScope{{Part: unknown}, {Part: note}, {Voice: unknown}, {Staff: unknown}, {Voice: part}, {Staff: note}, {Part: part, Voice: other.Voice}, {Part: part, Staff: other.Staff}, {Part: other.Part, Voice: rhythmScope(t, n, "a").Voice}} {
			for _, q := range nrLists(n, bad) {
				_, err := q.call()
				assert.ErrorIs(t, err, musicxml.ErrNotation, q.name)
			}
		}
		for _, bad := range []score.StructureID{0, unknown} {
			for _, q := range nrPoints(n) {
				v, found, err := q.call(bad)
				assert.ErrorIs(t, err, musicxml.ErrNotation, q.name)
				assert.False(t, found, q.name)
				assert.True(t, reflect.ValueOf(v).IsZero(), q.name)
			}
		}
		for _, bad := range []score.StructureID{0, unknown, part, nrMarkers(t, n)[0].Node} {
			for _, q := range nrForNotes(n, bad) {
				_, err := q.call()
				assert.ErrorIs(t, err, musicxml.ErrNotation, q.name)
			}
		}
		for _, q := range nrPoints(n) {
			v, found, err := q.call(part)
			require.NoError(t, err, q.name)
			assert.False(t, found, q.name)
			assert.True(t, reflect.ValueOf(v).IsZero(), q.name)
		}
		for _, q := range append(nrLists(n, score.StructureScope{Part: other.Part}), nrForNotes(n, notationID(t, n, "empty"))...) {
			v, err := q.call()
			require.NoError(t, err, q.name)
			assert.Empty(t, v, q.name)
		}
		g, found, err := n.Grace(note)
		require.NoError(t, err)
		assert.False(t, found)
		assert.Equal(t, musicxml.GraceNotation{}, g)
		gs := nrRelations(t, n)
		require.NotEmpty(t, gs)
		for _, record := range gs {
			for _, marker := range record.Markers {
				if marker != record.Key {
					v, found, err := n.NoteRelation(marker)
					require.NoError(t, err)
					assert.False(t, found)
					assert.Equal(t, musicxml.NoteRelation{}, v)
				}
			}
		}
		for _, record := range nrArps(t, n) {
			for _, marker := range record.Markers {
				if marker != record.Key {
					v, found, err := n.Arpeggiation(marker)
					require.NoError(t, err)
					assert.False(t, found)
					assert.Equal(t, musicxml.ArpeggiationGroup{}, v)
				}
			}
		}
	})
}

// Damage only open DTOs owned by the caller, including float pointers omitted by
// the older rhythm helper. No reflection reaches private Notation state.
func nrDamage(v any) {
	rhythmDamage(v)
	var walk func(reflect.Value)
	walk = func(x reflect.Value) {
		switch x.Kind() {
		case reflect.Interface, reflect.Pointer:
			if !x.IsNil() {
				walk(x.Elem())
			}
		case reflect.Slice, reflect.Array:
			for i := range x.Len() {
				walk(x.Index(i))
			}
		case reflect.Struct:
			for i := range x.NumField() {
				if x.Type().Field(i).IsExported() {
					walk(x.Field(i))
				}
			}
		case reflect.Float32, reflect.Float64:
			if x.CanSet() {
				x.SetFloat(123.25)
			}
		}
	}
	walk(reflect.ValueOf(v))
}

func TestNoteRelationSnapshotsDetachInputEveryQueryAndConcurrentRead(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := nrFixture()
			f.parts[0].measures[0].content = append(f.parts[0].measures[0].content, stringify(
				nrNote("deepStart", "slur", "start", " number=\"7\""),
				nrNote("deepContinue", "slur", "continue", " number=\"7\""),
				nrNote("deepStop", "slur", "stop", " number=\"7\""),
				nrArpNote("edgeA", "non-arpeggiate", " type=\"bottom\" number=\"8\""),
				nrArpNote("edgeB", "non-arpeggiate", " type=\"top\" number=\"8\"").withChord(),
				nrArpNote("edgeC", "non-arpeggiate", " type=\"top\" number=\"8\"").withChord(),
				nrGraceNote("blockedGrace", ""),
				rest("4", "quarter").withAttrs(" id=\"badMain\""),
			)...)

			text := f.partwise()
			if tw {
				text = f.timewise()
			}
			doc := decodeText(t, text)
			r, err := musicxml.Import(doc)
			require.NoError(t, err)
			n := r.Notation
			// These preconditions make each newly covered alias observable.
			continuing, queryErr := n.NoteRelationsForNote(notationID(t, n, "deepContinue"))
			require.NoError(t, queryErr)
			require.Len(t, continuing, 1)
			require.NotEmpty(t, continuing[0].Continues)
			nonarps, queryErr := n.ArpeggiationsForNote(notationID(t, n, "edgeA"))
			require.NoError(t, queryErr)
			require.Len(t, nonarps, 1)
			assert.Equal(t, musicxml.ArpeggiationNonArpeggiate, nonarps[0].Kind)
			require.NotEmpty(t, nonarps[0].Endpoints.Related)
			assert.Equal(t, score.ResolutionAmbiguous, nonarps[0].Endpoints.Resolution)
			edgeMarkers, queryErr := n.ArpeggiationMarkersForNote(notationID(t, n, "edgeA"))
			require.NoError(t, queryErr)
			require.Len(t, edgeMarkers, 1)
			require.NotNil(t, edgeMarkers[0].Type)
			assert.Equal(t, "bottom", *edgeMarkers[0].Type)
			blocked := nrGrace(t, n, "blockedGrace")
			require.NotEmpty(t, blocked.Candidates)
			require.NotEmpty(t, blocked.Attachment.Related)
			nrStatus(t, blocked.Attachment, score.ResolutionUnavailable, "grace-main-context-unavailable", nrMembers(t, n, "badMain"))
			qs := nrLists(n, score.StructureScope{})
			for _, name := range []string{"a", "z", "g", "orphan", "deepStart", "deepContinue", "deepStop", "edgeA", "edgeB", "edgeC", "blockedGrace", "badMain"} {
				qs = append(qs, nrForNotes(n, notationID(t, n, name))...)
			}
			pointIDs := nrIDs(nrMarkers(t, n))
			for _, g := range nrRelations(t, n) {
				pointIDs = append(pointIDs, g.Key)
			}
			fermatas, queryErr := n.Fermatas(score.StructureScope{})
			require.NoError(t, queryErr)
			for _, g := range fermatas {
				pointIDs = append(pointIDs, g.Node)
			}
			arps, queryErr := n.ArpeggiationMarkers(score.StructureScope{})
			require.NoError(t, queryErr)
			pointIDs = append(pointIDs, nrArpIDs(arps)...)
			for _, g := range nrArps(t, n) {
				pointIDs = append(pointIDs, g.Key)
			}
			graces, queryErr := n.Graces(score.StructureScope{})
			require.NoError(t, queryErr)
			for _, g := range graces {
				pointIDs = append(pointIDs, g.Note)
			}
			for _, p := range nrPoints(n) {
				for _, id := range pointIDs {
					qs = append(qs, nrQuery{p.name, func() (any, error) { v, _, err := p.call(id); return v, err }})
				}
			}
			snapshots := make([]string, len(qs))
			for i, q := range qs {
				v, err := q.call()
				require.NoError(t, err)
				snapshots[i] = rhythmFreeze(v)
				nrDamage(v)
				fresh, err := q.call()
				require.NoError(t, err)
				assert.Equal(t, snapshots[i], rhythmFreeze(fresh), q.name)
			}
			for _, note := range notationAliasCarriers(t, doc).notes {
				nrDamage(note.Grace)
				nrDamage(note.Tie)
				nrDamage(note.Notations)
			}
			for _, bar := range notationAliasCarriers(t, doc).barlines {
				nrDamage(bar.Fermata)
			}
			copyOfNotation := *n
			var wg sync.WaitGroup
			failures := make(chan string, 8)
			for range 8 {
				wg.Go(func() {
					for range 3 {
						for i, q := range qs {
							v, err := q.call()
							if err != nil || rhythmFreeze(v) != snapshots[i] {
								failures <- q.name
								return
							}
							nrDamage(v)
						}
						if !n.Equal(&copyOfNotation) {
							failures <- "Equal"
							return
						}
					}
				})
			}
			wg.Wait()
			close(failures)
			for failure := range failures {
				assert.Fail(t, "snapshot changed", failure)
			}
		})
	}
}

func TestNoteRelationEqualIncludesRawPresenceRatherThanOnlyEffectiveValues(t *testing.T) {
	t.Parallel()
	base := nrFixture().partwise()
	for _, tc := range []struct{ name, from, to string }{
		{"tied number", " number=\"2\" line-type", " line-type"},
		{"tied line", "line-type=\"dashed\"", "line-type=\"solid\""},
		{"slur number", "<slur type=\"start\" number=\"1\"", "<slur type=\"start\""},
		{"tie condition", "time-only=\"1\"", "time-only=\"2\""},
		{"slide text", " slide ", " other "},
		{"slide accelerate", " accelerate=\"no\"", ""},
		{"slide beats", " beats=\"4\"", ""},
		{"slide first beat", " first-beat=\"25\"", ""},
		{"slide last beat", " last-beat=\"75\"", ""},
		{"glissando line", " line-type=\"wavy\"", ""},
		{"glissando text", " gliss ", ""},
		{"fermata normal versus empty", ">normal</fermata>", "></fermata>"},
		{"fermata type", " type=\"inverted\">square", " type=\"upright\">square"},
		{"arpeggiation number", "number=\"2\" direction", "number=\"1\" direction"},
		{"arpeggiation direction", " direction=\"up\"", ""},
		{"arpeggiation unbroken", " unbroken=\"no\"", ""},
		{"grace slash", " slash=\"no\"", ""},
		{"grace previous zero", " steal-time-previous=\"0\"", ""},
		{"grace following", " steal-time-following=\"33.25\"", " steal-time-following=\"33\""},
		{"grace make time", " make-time=\"2.5\"", " make-time=\"2\""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Contains(t, base, tc.from)
			sharedInstrument := musicxml.WithInstruments(newCountingRule().rule())
			a, err := musicxml.Import(decodeText(t, base), sharedInstrument)
			require.NoError(t, err)
			b, err := musicxml.Import(decodeText(t, strings.Replace(base, tc.from, tc.to, 1)), sharedInstrument)
			require.NoError(t, err)
			same, err := musicxml.Import(decodeText(t, base), sharedInstrument, musicxml.WithReport(false))
			require.NoError(t, err)
			assert.False(t, a.Notation.Equal(b.Notation))
			assert.False(t, b.Notation.Equal(a.Notation))
			assert.False(t, a.Equal(b))
			assert.True(t, a.Notation.Equal(same.Notation))
			assert.True(t, same.Notation.Equal(a.Notation))
		})
	}
}

func TestNoteRelationSharedInputPointerHasIndependentSourceOccurrences(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := onePart(materialBar(nrGraceNote("a", "").withNotations("<tied type=\"let-ring\"/><fermata/><arpeggiate/>"), nrGraceNote("z", "").withNotations("<tied type=\"let-ring\"/><fermata/><arpeggiate/>"), c4("4", "quarter")))
			text := f.partwise()
			if tw {
				text = f.timewise()
			}
			doc := decodeText(t, text)
			input := notationAliasCarriers(t, doc)
			input.notes[1].Notations = input.notes[0].Notations
			input.notes[1].Grace = input.notes[0].Grace
			r, err := musicxml.Import(doc)
			require.NoError(t, err)
			n := r.Notation
			for _, kind := range []string{"tied", "fermata", "arpeggiate", "grace"} {
				ss := notationSources(t, n, kind)
				require.Len(t, ss, 2)
				assert.NotEqual(t, ss[0].Node, ss[1].Node)
				assert.NotEqual(t, ss[0].Path, ss[1].Path)
			}
			ms := nrMarkers(t, n)
			require.Len(t, ms, 2)
			assert.Equal(t, nrMembers(t, n, "a", "z"), []score.StructureID{ms[0].Note, ms[1].Note})
			assert.Equal(t, nrGrace(t, n, "a").Main, nrGrace(t, n, "z").Main)
		})
	}
}

func TestNoteRelationSameSourceNotePointerIsTwoOccurrences(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		f := onePart(materialBar(nrGraceNote("", "").withNotations("<tied type=\"let-ring\"/><fermata/><arpeggiate/>"), nrGraceNote("", ""), c4("4", "quarter")))
		text := f.partwise()
		if tw {
			text = f.timewise()
		}
		doc := decodeText(t, text)
		input := notationAliasCarriers(t, doc)
		input.notes[0].ID = nil
		if pw, ok := mx.AsScorePartwise(doc); ok {
			pw.Part[0].Measure[0].Content[2].Note = pw.Part[0].Measure[0].Content[1].Note
		} else {
			twdoc, ok := mx.AsScoreTimewise(doc)
			require.True(t, ok)
			twdoc.Measure[0].Part[0].Content[2].Note = twdoc.Measure[0].Part[0].Content[1].Note
		}
		r, err := musicxml.Import(doc)
		require.NoError(t, err)
		n := r.Notation
		notes := notationSources(t, n, "note")
		require.Len(t, notes, 3)
		ms := nrMarkers(t, n)
		require.Len(t, ms, 2)
		assert.Equal(t, []score.StructureID{notes[0].Node, notes[1].Node}, []score.StructureID{ms[0].Note, ms[1].Note})
		assert.NotEqual(t, notes[0].Path, notes[1].Path)
		assert.NotEqual(t, ms[0].Node, ms[1].Node)
		gs, err := n.Graces(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, gs, 2)
		for _, g := range gs {
			assert.Equal(t, notes[2].Node, g.Main)
			nrStatus(t, g.Attachment, score.ResolutionResolved, "", nil)
		}
	}
}
