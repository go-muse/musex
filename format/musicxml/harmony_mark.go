package musicxml

import (
	"reflect"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/letter"

	gomusicxml "github.com/go-muse/musicxml"
)

// HarmonyID identifies one mark within one import. All coordinates are
// one-based. Part is the index in Result.Parts plus one. Measure and Ordinal
// follow the source order within that part and measure, respectively.
type HarmonyID struct {
	Part, Measure, Ordinal int
}

// HarmonyMark is an immutable authored chord symbol. The zero value has an
// unset address and position and an empty source.
type HarmonyMark struct {
	chord       authorChord
	chordReason string
	id          HarmonyID
	place       Place
	position    duration.Position
	source      gomusicxml.Harmony
	pitchMode   PitchMode
	transposes  []*transposition // candidate frames at the position of the mark
}

// ID returns the address within the import.
func (m HarmonyMark) ID() HarmonyID { return m.id }

// Place returns the source address and local offset. The offset is unset when
// the mark could not be placed within its measure.
func (m HarmonyMark) Place() Place { return m.place }

// Position returns the absolute musical position, or an unset position.
func (m HarmonyMark) Position() duration.Position { return m.position }

// Source returns a deep copy of the mark in the MusicXML document model.
func (m HarmonyMark) Source() gomusicxml.Harmony { return cloneMusicXML(m.source) }

// Equal reports whether two marks have the same address, position, source
// contents and applied pitch context.
func (m HarmonyMark) Equal(n HarmonyMark) bool {
	return m.id == n.id && m.place.Equal(n.place) && m.position.Equal(n.position) &&
		m.pitchMode == n.pitchMode && reflect.DeepEqual(m.source, n.source) &&
		slices.EqualFunc(m.transposes, n.transposes, equalTransposition)
}

func equalTransposition(a, b *transposition) bool {
	if a.unknownTable() || b.unknownTable() {
		return a.unknownTable() && b.unknownTable()
	}
	if a == nil || b == nil {
		t := a
		if t == nil {
			t = b
		}
		for _, l := range letter.All() {
			if !t.identity(l, true) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}

func (tr *transposition) unknownTable() bool { return tr != nil && tr.unknown }

func cloneMusicXML[T gomusicxml.Harmony | gomusicxml.Key](source T) T {
	return cloneMusicXMLValue(reflect.ValueOf(source)).Interface().(T)
}

// The generated models of Harmony and Key consist of value fields, pointers
// and slices. Copy optional fields whose values are empty, too.
func cloneMusicXMLValue(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			copy := reflect.New(v.Type().Elem())
			copy.Elem().Set(cloneMusicXMLValue(v.Elem()))
			return copy
		}
	case reflect.Slice:
		if !v.IsNil() {
			copy := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			for i := range v.Len() {
				copy.Index(i).Set(cloneMusicXMLValue(v.Index(i)))
			}
			return copy
		}
	case reflect.Struct:
		copy := reflect.New(v.Type()).Elem()
		for i := range v.NumField() {
			copy.Field(i).Set(cloneMusicXMLValue(v.Field(i)))
		}
		return copy
	}
	return v
}

type pendingHarmony struct {
	source *gomusicxml.Harmony
	pos    fraction.Fraction
	at     where
	block  *block
}

func (mw *measureWalk) harmonyElement(source *gomusicxml.Harmony, at where) error {
	at = at.withStaff(staffOf(source.Staff))
	pos := at.pos
	if source.Offset != nil {
		var err error
		pos, err = mw.harmonyPosition(source.Offset, at)
		if err != nil {
			return err
		}
	}
	mw.ms.harmonies = append(mw.ms.harmonies, pendingHarmony{
		source: source, pos: pos, at: at, block: mw.ms.blk.sub(),
	})
	return nil
}

func (mw *measureWalk) harmonyPosition(offset *gomusicxml.Offset, at where) (fraction.Fraction, error) {
	if !mw.p.hasDivisions {
		return fraction.Fraction{}, mw.refuse(ErrInconsistent, nil, at)
	}
	d, err := mw.im.cfg.exact.number(offset, "Value")
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, at)
	}
	divisions, err := mw.p.divisions.MulInt(4)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, at)
	}
	d, err = d.Div(divisions)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, at)
	}
	pos, err := at.pos.Add(d)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, at)
	}
	return pos, nil
}

func (p *partState) harmonyMarks(part int) ([]HarmonyMark, error) {
	var marks []HarmonyMark
	for _, m := range p.measures {
		for i, pending := range m.harmonies {
			mark, err := p.harmonyMark(m, pending, HarmonyID{Part: part, Measure: m.ordinal, Ordinal: i + 1})
			if err != nil {
				return nil, err
			}
			marks = append(marks, mark)
		}
	}
	return marks, nil
}

func (p *partState) harmonyMark(m *measureState, pending pendingHarmony, id HarmonyID) (HarmonyMark, error) {
	mark := HarmonyMark{
		id: id, place: p.barPlace(m), source: cloneMusicXML(*pending.source), pitchMode: p.pitches,
	}
	mark.chord, mark.chordReason = parseHarmony(*pending.source, p.exact)
	mark.place.Staff = pending.at.staff
	abs, err := m.start.Add(pending.pos)
	if err != nil {
		return HarmonyMark{}, measurePlaceError(err, mark.place)
	}
	var converted Conversion
	switch {
	case pending.pos.Sign() < 0:
		converted = ConversionHarmonyBeforeBar
	case !pending.pos.Less(m.length):
		converted = ConversionHarmonyAtOrAfterBar
	}
	if converted != 0 {
		r := conversion(Element{ParentMeasure, "harmony"}, pending.at, converted)
		r.entry.HarmonyOrdinal = id.Ordinal
		pending.block.convert(r)
		return mark, nil
	}
	offset, err := duration.PositionFromFraction(pending.pos)
	if err != nil {
		return HarmonyMark{}, measurePlaceError(err, mark.place)
	}
	mark.position, err = duration.PositionFromFraction(abs)
	if err != nil {
		return HarmonyMark{}, measurePlaceError(err, mark.place)
	}
	mark.place.Offset = offset
	if m.walk.im.cfg.pitchMode == PitchSounding {
		mark.transposes = m.walk.harmonyTransposes(pending.pos, pending.at.staff)
	}
	return mark, nil
}

func measurePlaceError(err error, place Place) error {
	refusal := fromMusex(err)
	refusal.Place = place
	return refusal
}

type staffCount struct {
	pos   fraction.Fraction
	count int
}

func (mw *measureWalk) sortStaffCounts() {
	slices.SortStableFunc(mw.staffCounts, func(a, b staffCount) int { return a.pos.Compare(b.pos) })
}

func (mw *measureWalk) harmonyTransposes(pos fraction.Fraction, staff int) []*transposition {
	state := transposeStateAt(mw.startTranspose, mw.transposes, pos)
	if staff > 0 {
		return []*transposition{state.of(staff)}
	}

	count := mw.startStaves
	for _, change := range mw.staffCounts {
		if change.pos.Greater(pos) {
			break
		}
		count = change.count
	}
	var staves []int
	for n := range state.staves {
		staves = append(staves, n)
	}
	slices.Sort(staves)
	if count == 0 {
		// In the absence of an explicit count, infer it from notes and
		// numbered transpositions in addition to the default first staff.
		count = max(1, mw.noteStaves)
		if len(staves) > 0 {
			count = max(count, staves[len(staves)-1])
		}
	}
	var tables []*transposition
	covered := 0
	for _, n := range staves {
		if n > count {
			break
		}
		covered++
		tr := state.staves[n]
		if !slices.ContainsFunc(tables, func(existing *transposition) bool { return equalTransposition(existing, tr) }) {
			tables = append(tables, tr)
		}
	}
	if covered < count && !slices.ContainsFunc(tables, func(existing *transposition) bool { return equalTransposition(existing, state.common) }) {
		tables = append(tables, state.common)
	}
	return tables
}
