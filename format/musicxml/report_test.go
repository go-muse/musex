package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"

	"github.com/stretchr/testify/assert"
)

// TestEmptyReport checks the reading of a nil and a zero report: no
// entries, nil slices, zero totals, equal to each other (architecture 4.6,
// КР-MX-5). Reports of imports are read in report_order_test.go.
func TestEmptyReport(t *testing.T) {
	t.Parallel()

	reports := []struct {
		name   string
		report *musicxml.Report
	}{
		{"nil report", nil},
		{"zero report", &musicxml.Report{}},
	}
	dynamics := musicxml.Element{Parent: "direction-type", Name: "dynamics"}

	for _, tt := range reports {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := tt.report

			assert.NotPanics(t, func() {
				assert.Zero(t, r.Len())
				assert.Nil(t, r.Entries())
				assert.Nil(t, r.ByKind(musicxml.EntryLoss))
				assert.Nil(t, r.ByKind(musicxml.EntryConversion))
				assert.Nil(t, r.ByKind(0))
				assert.Nil(t, r.ByElement(dynamics))
				assert.Nil(t, r.ByElement(musicxml.Element{}))
				assert.Nil(t, r.ByConversion(0))
				assert.Nil(t, r.ByConversion(1))
				assert.Nil(t, r.ByPart(1))
				assert.Nil(t, r.ByPart(0))
				assert.Nil(t, r.Header())
				assert.Nil(t, r.ByReason(0))
				assert.Nil(t, r.ByReason(1))
				assert.Nil(t, r.Totals())
				assert.Zero(t, r.Total(dynamics))
				assert.Zero(t, r.Total(musicxml.Element{}))
			})
		})
	}

	t.Run("Equal", func(t *testing.T) {
		t.Parallel()
		var none *musicxml.Report
		empty := &musicxml.Report{}

		assert.True(t, none.Equal(nil))
		assert.True(t, none.Equal(empty))
		assert.True(t, empty.Equal(nil))
		assert.True(t, empty.Equal(empty))
		assert.True(t, empty.Equal(&musicxml.Report{}))
	})
}

// TestElementAndComponentText checks the texts of elements and components
// and the root-independent parents (architecture 4.6, КР-MX-6, КР-MX-7).
func TestElementAndComponentText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "score", musicxml.ParentScore)
	assert.Equal(t, "measure", musicxml.ParentMeasure)

	elements := []struct {
		name    string
		element musicxml.Element
		text    string
	}{
		{"direction-type level", musicxml.Element{Parent: "direction-type", Name: "dynamics"}, "direction-type/dynamics"},
		{"note level", musicxml.Element{Parent: "note", Name: "lyric"}, "note/lyric"},
		{"attributes level", musicxml.Element{Parent: "attributes", Name: "key"}, "attributes/key"},
		{"score header level", musicxml.Element{Parent: musicxml.ParentScore, Name: "work"}, "score/work"},
		{"measure data level", musicxml.Element{Parent: musicxml.ParentMeasure, Name: "harmony"}, "measure/harmony"},
		{"element outside the list", musicxml.Element{Parent: "work", Name: "work-title"}, "work/work-title"},
		{"zero element", musicxml.Element{}, "/"},
	}
	for _, tt := range elements {
		t.Run("Element "+tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.text, tt.element.String())
		})
	}

	components := []struct {
		name      string
		component musicxml.Component
		text      string
	}{
		{"attribute", musicxml.Component{Name: "segno", Attribute: true}, "@segno"},
		{"child element", musicxml.Component{Name: "segno"}, "segno"},
		{"namespaced attribute", musicxml.Component{Name: "xml:lang", Attribute: true}, "@xml:lang"},
		{"zero component", musicxml.Component{}, ""},
		{"own text", musicxml.Component{Text: true}, "#text"},
		{"text before attribute", musicxml.Component{Name: "port", Attribute: true, Text: true}, "#text"},
		{"text before child", musicxml.Component{Name: "words", Text: true}, "#text"},
	}
	for _, tt := range components {
		t.Run("Component "+tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.text, tt.component.String())
		})
	}
}

// TestComparableRecordsEqual checks that Equal of Element, Component and
// Place coincides with == (architecture 4.6, dev.md «Equal»).
func TestComparableRecordsEqual(t *testing.T) {
	t.Parallel()

	accidental := musicxml.Element{Parent: "notations", Name: "accidental-mark"}
	elements := []struct {
		name string
		a, b musicxml.Element
	}{
		{"same", accidental, musicxml.Element{Parent: "notations", Name: "accidental-mark"}},
		{"same name in another parent", accidental, musicxml.Element{Parent: "ornaments", Name: "accidental-mark"}},
		{"another name", accidental, musicxml.Element{Parent: "notations", Name: "fermata"}},
		{"zero", musicxml.Element{}, musicxml.Element{}},
	}
	for _, tt := range elements {
		t.Run("Element "+tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.a == tt.b, tt.a.Equal(tt.b))
			assert.Equal(t, tt.a == tt.b, tt.b.Equal(tt.a))
		})
	}

	components := []struct {
		name string
		a, b musicxml.Component
	}{
		{"same", musicxml.Component{Name: "segno", Attribute: true}, musicxml.Component{Name: "segno", Attribute: true}},
		{"attribute and child element", musicxml.Component{Name: "segno", Attribute: true}, musicxml.Component{Name: "segno"}},
		{"another name", musicxml.Component{Name: "coda"}, musicxml.Component{Name: "segno"}},
		{"zero", musicxml.Component{}, musicxml.Component{}},
		{"text and zero", musicxml.Component{Text: true}, musicxml.Component{}},
		{"same text", musicxml.Component{Text: true}, musicxml.Component{Text: true}},
		{"mixed text preserves name", musicxml.Component{Text: true}, musicxml.Component{Name: "port", Text: true}},
		{"mixed text preserves attribute", musicxml.Component{Name: "port", Text: true}, musicxml.Component{Name: "port", Attribute: true, Text: true}},
	}
	for _, tt := range components {
		t.Run("Component "+tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.a == tt.b, tt.a.Equal(tt.b))
			assert.Equal(t, tt.a == tt.b, tt.b.Equal(tt.a))
		})
	}

	measure := measurePlace()
	places := []struct {
		name string
		a, b musicxml.Place
	}{
		{"same measure place", measure, measurePlace()},
		{"another offset", measure, withPlace(func(p *musicxml.Place) { p.Offset = duration.MustNewPosition(1, 2) })},
		{"unset offset", measure, withPlace(func(p *musicxml.Place) { p.Offset = duration.Position{} })},
		{"another bar", measure, withPlace(func(p *musicxml.Place) { p.Bar = 3 })},
		{"another voice", measure, withPlace(func(p *musicxml.Place) { p.Voice = "2" })},
		{"no voice", measure, withPlace(func(p *musicxml.Place) { p.HasVoice = false })},
		{"another staff", measure, withPlace(func(p *musicxml.Place) { p.Staff = 2 })},
		{"another measure number", measure, withPlace(func(p *musicxml.Place) { p.MeasureNumber = "2a" })},
		{"another level", measure, withPlace(func(p *musicxml.Place) { p.Level = musicxml.LevelPart })},
		{"header places", musicxml.Place{Level: musicxml.LevelHeader}, musicxml.Place{Level: musicxml.LevelHeader}},
		{"part places", musicxml.Place{Level: musicxml.LevelPart, PartID: "P1", PartOrdinal: 1}, musicxml.Place{Level: musicxml.LevelPart, PartID: "P2", PartOrdinal: 1}},
		{"zero places", musicxml.Place{}, musicxml.Place{}},
	}
	for _, tt := range places {
		t.Run("Place "+tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.a == tt.b, tt.a.Equal(tt.b))
			assert.Equal(t, tt.a == tt.b, tt.b.Equal(tt.a))
		})
	}
}

func measurePlace() musicxml.Place {
	return musicxml.Place{
		Level:          musicxml.LevelMeasure,
		PartID:         "P1",
		PartOrdinal:    1,
		MeasureOrdinal: 2,
		MeasureNumber:  "2",
		Bar:            2,
		Offset:         duration.MustNewPosition(1, 4),
		Voice:          "1",
		HasVoice:       true,
		Staff:          1,
	}
}

func withPlace(change func(p *musicxml.Place)) musicxml.Place {
	p := measurePlace()
	change(&p)
	return p
}

// TestPlaceIsSet checks that IsSet is Level.IsValid (architecture 4.6).
func TestPlaceIsSet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		place musicxml.Place
		set   bool
	}{
		{"zero place", musicxml.Place{}, false},
		{"fields without a level", musicxml.Place{PartID: "P1", PartOrdinal: 1, Bar: 1}, false},
		{"header", musicxml.Place{Level: musicxml.LevelHeader}, true},
		{"part", musicxml.Place{Level: musicxml.LevelPart, PartID: "P1", PartOrdinal: 1}, true},
		{"measure", measurePlace(), true},
		{"level out of list", musicxml.Place{Level: musicxml.Level(4)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.set, tt.place.IsSet())
			assert.Equal(t, tt.place.Level.IsValid(), tt.place.IsSet())
		})
	}
}

// TestEntryEqual checks Entry.Equal: every field by ==, components element
// by element, nil and empty components equal (architecture 4.6).
func TestEntryEqual(t *testing.T) {
	t.Parallel()

	base := func() musicxml.Entry {
		return musicxml.Entry{
			Kind:    musicxml.EntryLoss,
			Element: musicxml.Element{Parent: "barline", Name: "segno"},
			Components: []musicxml.Component{
				{Name: "segno", Attribute: true},
				{Name: "coda"},
			},
			Reason:  0,
			Count:   1,
			Place:   measurePlace(),
			Comment: "not stored by track",
		}
	}
	with := func(change func(e *musicxml.Entry)) musicxml.Entry {
		e := base()
		change(&e)
		return e
	}

	tests := []struct {
		name  string
		a, b  musicxml.Entry
		equal bool
	}{
		{"zero entries", musicxml.Entry{}, musicxml.Entry{}, true},
		{"same content in separate slices", base(), base(), true},
		{"kind", base(), with(func(e *musicxml.Entry) { e.Kind = musicxml.EntryConversion }), false},
		{"element parent", base(), with(func(e *musicxml.Entry) { e.Element.Parent = "direction-type" }), false},
		{"element name", base(), with(func(e *musicxml.Entry) { e.Element.Name = "coda" }), false},
		{"component name", base(), with(func(e *musicxml.Entry) { e.Components[1].Name = "fermata" }), false},
		{"component text flag", base(), with(func(e *musicxml.Entry) { e.Components[0].Text = true }), false},
		{"component attribute flag", base(), with(func(e *musicxml.Entry) { e.Components[0].Attribute = false }), false},
		{"component order", base(), with(func(e *musicxml.Entry) {
			e.Components[0], e.Components[1] = e.Components[1], e.Components[0]
		}), false},
		{"fewer components", base(), with(func(e *musicxml.Entry) { e.Components = e.Components[:1] }), false},
		{"no components", base(), with(func(e *musicxml.Entry) { e.Components = nil }), false},
		{"nil and empty components", with(func(e *musicxml.Entry) { e.Components = nil }), with(func(e *musicxml.Entry) {
			e.Components = []musicxml.Component{}
		}), true},
		{"conversion", base(), with(func(e *musicxml.Entry) { e.Conversion = 1 }), false},
		{"reason", base(), with(func(e *musicxml.Entry) { e.Reason = 1 }), false},
		{"count", base(), with(func(e *musicxml.Entry) { e.Count = 2 }), false},
		{"place", base(), with(func(e *musicxml.Entry) { e.Place.Bar = 1 }), false},
		{"place level", base(), with(func(e *musicxml.Entry) { e.Place = musicxml.Place{Level: musicxml.LevelHeader} }), false},
		{"comment", base(), with(func(e *musicxml.Entry) { e.Comment = "" }), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.equal, tt.a.Equal(tt.b))
			assert.Equal(t, tt.equal, tt.b.Equal(tt.a), "Equal is symmetric")
		})
	}
}
