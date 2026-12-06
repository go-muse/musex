package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/common/fraction"
)

// The report is built from blocks, one per element of the document that
// gives entries (КР-MX-20). A block holds, in order, the loss of parts of its
// element, its conversions in the order of the list of conversions, and the
// entries and blocks of its children in document order. Some entries are
// added to a block after it is made, when the measure or the whole document
// is known; the order of the report does not depend on that.

// rec is an entry being built, with the part of its place that is known only
// after the lengths of the measures.
type rec struct {
	structural *structuralLossInput
	entry      Entry
	// measure is the 1-based ordinal of the measure of the entry in its part,
	// 0 for an entry that is not at the measure level.
	measure int
	// pos is the position of the entry in its measure, before the lengths of
	// the measures limit it.
	pos fraction.Fraction
}

// block is the block of entries of one element.
type block struct {
	partial     *rec
	conversions []*rec
	items       []item
}

// item is an entry or the block of a child element.
type item struct {
	rec   *rec
	block *block
}

// add appends the entry r to the children of b.
func (b *block) add(r *rec) {
	b.items = append(b.items, item{rec: r})
}

// sub appends a new block of a child element to b and returns it.
func (b *block) sub() *block {
	c := &block{}
	b.items = append(b.items, item{block: c})
	return c
}

// convert adds the conversion r to b.
func (b *block) convert(r *rec) {
	b.conversions = append(b.conversions, r)
}

// flatten appends the entries of b in report order to out.
func (b *block) flatten(out []*rec) []*rec {
	if b == nil {
		return out
	}
	if b.partial != nil {
		out = append(out, b.partial)
	}
	conv := slices.Clone(b.conversions)
	slices.SortStableFunc(conv, func(x, y *rec) int {
		return cmp.Compare(x.entry.Conversion, y.entry.Conversion)
	})
	out = append(out, conv...)
	for _, it := range b.items {
		if it.rec != nil {
			out = append(out, it.rec)
		} else {
			out = it.block.flatten(out)
		}
	}
	return out
}

// where is the place of the entries of an element and of its descendants.
type where struct {
	level       Level
	partID      string
	partOrdinal int
	measure     int
	number      string
	pos         fraction.Fraction
	voice       string
	hasVoice    bool
	staff       int
}

// withVoice returns w with the voice v when v is not nil.
func (w where) withVoice(v *string) where {
	if v != nil {
		w.voice, w.hasVoice = *v, true
	}
	return w
}

// withStaff returns w with the staff s when it is not 0.
func (w where) withStaff(s int) where {
	if s != 0 {
		w.staff = s
	}
	return w
}

// newRec returns a new entry of the kind kind for the element e at w.
func newRec(kind EntryKind, e Element, w where) *rec {
	r := &rec{entry: Entry{Kind: kind, Element: e, Count: 1}, measure: w.measure, pos: w.pos}
	r.entry.Place.Level = w.level
	if w.level == LevelPart || w.level == LevelMeasure {
		r.entry.Place.PartID = w.partID
		r.entry.Place.PartOrdinal = w.partOrdinal
	}
	if w.level == LevelMeasure {
		r.entry.Place.MeasureOrdinal = w.measure
		r.entry.Place.MeasureNumber = w.number
		r.entry.Place.Voice = w.voice
		r.entry.Place.HasVoice = w.hasVoice
		r.entry.Place.Staff = w.staff
	}
	return r
}

// loss returns a new loss of the whole element e at w with the reason reason.
func loss(e Element, w where, reason Reason) *rec {
	r := newRec(EntryLoss, e, w)
	r.entry.Reason = reason
	return r
}

// partialLoss returns a new loss of the parts components of the element e at
// w, or nil when there are none.
func partialLoss(e Element, w where, components []Component) *rec {
	if len(components) == 0 {
		return nil
	}
	r := newRec(EntryLoss, e, w)
	r.entry.Components = components
	return r
}

// conversion returns a new conversion c of the element e at w.
func conversion(e Element, w where, c Conversion) *rec {
	r := newRec(EntryConversion, e, w)
	r.entry.Conversion = c
	return r
}
