package musicxml

// The tables of the classification of the document (П-29…П-31). They are
// built once at package initialization and never changed.

// layoutElements are the elements of the class "view" of the element list,
// which give no entries and whose descendants are not considered (П-30).
// score/credit and note/notehead are not in the table: they are reported.
var layoutElements = setOf(
	Element{"staff-details", "line-detail"},
	Element{"staff-details", "staff-size"},
	Element{ParentMeasure, "print"},
	Element{"note", "stem"},
	Element{"note", "beam"},
	Element{"note", "notehead-text"},
	Element{"barline", "bar-style"},
	Element{"attributes", "part-symbol"},
	Element{"direction-type", "image"},
	Element{"direction-type", "staff-divide"},
	Element{"score-part", "part-name-display"},
	Element{"score-part", "part-abbreviation-display"},
	Element{"part-group", "group-name-display"},
	Element{"part-group", "group-abbreviation-display"},
	Element{"part-group", "group-symbol"},
	Element{"part-group", "group-barline"},
	Element{"part-group", "group-time"},
)

// containers give no entries themselves; each of their children is
// considered, and their untransferred attributes that are not layout give one
// loss of parts (П-31, case 3).
var containers = setOf(
	Element{ParentScore, "part-list"},
	Element{"part-list", "part-group"},
	Element{ParentMeasure, "attributes"},
	Element{ParentMeasure, "direction"},
	Element{"direction", "direction-type"},
	Element{"note", "notations"},
	Element{"notations", "articulations"},
	Element{"notations", "ornaments"},
	Element{"notations", "technical"},
	Element{ParentMeasure, "barline"},
)

// layoutAttrs are the attributes that only describe the position, the font,
// the color, the printing or the placement of a sign (П-30, Д-6): the
// attribute groups position, font, color, print-style, print-style-align,
// printout, placement, orientation, halign, valign, justify, text-decoration,
// text-rotation, letter-spacing, line-height, dashed-formatting, bezier and
// symbol-size, the width of a measure, the attributes of the same purpose
// outside these groups, and id, the address of an element inside the file.
// The id of score-part and part is transferred and never tested against this
// table; location is layout at barline only.
var layoutAttrs = setOf(
	"default-x", "default-y", "relative-x", "relative-y",
	"font-family", "font-style", "font-size", "font-weight",
	"color",
	"halign", "valign",
	"print-object", "print-dot", "print-spacing", "print-lyric",
	"placement", "orientation", "justify",
	"underline", "overline", "line-through",
	"rotation", "letter-spacing", "line-height",
	"dash-length", "space-length",
	"bezier-x", "bezier-y", "bezier-x2", "bezier-y2", "bezier-offset", "bezier-offset2",
	"width",
	"system", "directive", "print-leger", "print-frame", "size", "separator",
	"enclosure", "dir", "line-shape", "line-type", "line-length", "smufl",
	"id",
)

// noteLostAttrs are the attributes of a note that are not transferred: one loss
// of parts of measure/note names them (П-21).
var noteLostAttrs = setOf("attack", "release", "dynamics", "end-dynamics", "pizzicato", "time-only")

// setOf returns a set of the values vs.
func setOf[T comparable](vs ...T) map[T]bool {
	m := make(map[T]bool, len(vs))
	for _, v := range vs {
		m[v] = true
	}
	return m
}
