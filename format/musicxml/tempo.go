package musicxml

import (
	"math"
	"math/big"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/tempo"

	gomusicxml "github.com/go-muse/musicxml"
)

// The tempo of the document (П-27…П-27в9). During the walk the import reads
// the tempo indications: a sound with a tempo greater than 0 in a measure
// (kind 1), a direction whose sound has such a tempo (kind 2), and a
// direction without one but with an exact metronome (kind 3). The entries of
// their sounds and exact metronomes are reserved blocks, which are filled
// after the common tempo map is built from all parts (tempoMap, stage 5в).

// tempoMark is the sound or an exact metronome of a tempo indication: its
// entries are decided after the walk (П-27в8).
type tempoMark struct {
	blk     *block            // the reserved block of the element in its parent
	elem    Element           // measure/sound, direction/sound or direction-type/metronome
	at      where             // the place of its entries (П-31)
	speed   fraction.Fraction // quarters per minute
	value   tempo.Tempo       // the designation of a metronome; unset for a sound
	partial *rec              // the loss of untransferred parts, used when transferred
}

// indication is a tempo indication (П-27в1), in traversal order.
type indication struct {
	part    *partState
	measure *measureState
	kind    int
	inBar   fraction.Fraction // the counter before the element plus the shift
	speed   fraction.Fraction // quarters per minute
	sound   *tempoMark        // kinds 1 and 2
	marks   []*tempoMark      // the exact metronomes of the direction, in document order

	pos    fraction.Fraction // the position from the common start, not below 0
	before bool              // the position is before the common start
}

// metronomeClass is the class of a metronome (П-27в1, П-27в8).
type metronomeClass uint8

const (
	metronomeOther      metronomeClass = iota // any other metronome: a loss
	metronomeExact                            // one beat-unit and a numeric per-minute above 0
	metronomeZero                             // as exact, but per-minute is 0
	metronomeModulation                       // two beat-units or a metronome-note
)

// metronomeOf classifies the metronome m by the counts of its children and
// returns, for an exact or zero metronome, the base and the dots of its
// beat unit and the text of its per-minute.
func metronomeOf(m *gomusicxml.Metronome) (class metronomeClass, base duration.Base, dots int, perMinute string) {
	var units, tied, perMinutes, notes int
	var unit gomusicxml.NoteTypeValue
	for _, c := range m.Content {
		switch {
		case c.BeatUnit != nil:
			units++
			unit = *c.BeatUnit
		case c.BeatUnitDot != nil:
			dots++
		case c.BeatUnitTied != nil:
			tied++
		case c.PerMinute != nil:
			perMinutes++
			perMinute = c.PerMinute.Value
		case c.MetronomeNote != nil:
			notes++
		}
	}
	b, known := noteBases[unit]
	if units == 1 && known && tied == 0 && notes == 0 && perMinutes == 1 {
		text := strings.Trim(perMinute, " \t\n\r")
		if numeric(text) {
			if zeroDigits(text) {
				return metronomeZero, b, dots, text
			}
			return metronomeExact, b, dots, text
		}
	}
	if units >= 2 || notes > 0 {
		return metronomeModulation, 0, 0, ""
	}
	return metronomeOther, 0, 0, ""
}

// numeric reports whether the text of a per-minute is numeric: one or more
// ASCII digits, optionally followed by a point and one or more digits.
func numeric(s string) bool {
	whole, frac, dotted := strings.Cut(s, ".")
	if !allDigits(whole) {
		return false
	}
	return !dotted || allDigits(frac)
}

// allDigits reports whether s is one or more ASCII digits.
func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// zeroDigits reports whether the numeric text s has the value 0.
func zeroDigits(s string) bool {
	return strings.Trim(s, "0.") == ""
}

// exactTempo returns the designation and the quarters per minute of an exact
// metronome with the beat unit base with dots and the numeric per-minute
// text.
func exactTempo(base duration.Base, dots int, text string) (tempo.Tempo, fraction.Fraction, error) {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return tempo.Tempo{}, fraction.Fraction{}, refuse(ErrRejected, nil)
	}
	n, err := fraction.FromBigRat(r)
	if err != nil {
		return tempo.Tempo{}, fraction.Fraction{}, fromMusex(err)
	}
	w, err := duration.NewWritten(base, dots)
	if err != nil {
		return tempo.Tempo{}, fraction.Fraction{}, fromMusex(err)
	}
	t, err := tempo.New(w, n)
	if err != nil {
		return tempo.Tempo{}, fraction.Fraction{}, fromMusex(err)
	}
	q, err := t.QuartersPerMinute()
	if err != nil {
		return tempo.Tempo{}, fraction.Fraction{}, fromMusex(err)
	}
	return t, q, nil
}

// nonFinite reports whether the decimal value x of the document is not a
// finite number.
func nonFinite(x float64) bool {
	return math.IsNaN(x) || math.IsInf(x, 0)
}

// soundTempo checks the tempo of the sound s at w: a negative tempo or one
// that is not finite is refused (П-27в9). It reports whether s has a tempo
// greater than 0.
func (mw *measureWalk) soundTempo(s *gomusicxml.Sound, w where) (bool, error) {
	if s == nil || s.Tempo == nil {
		return false, nil
	}
	t := float64(*s.Tempo)
	if nonFinite(t) {
		return false, mw.refuse(ErrInconsistent, errNotFinite, w)
	}
	if t < 0 {
		return false, mw.refuse(ErrInconsistent, errNegative, w)
	}
	return t > 0, nil
}

// shiftOf returns the shift of the offset value off in whole notes with the
// current divisions; the caller has checked that they exist.
func (mw *measureWalk) shiftOf(off float64, w where) (fraction.Fraction, error) {
	v, err := decimal(off)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, w)
	}
	den, err := mw.p.divisions.MulInt(4)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, w)
	}
	shift, err := v.Div(den)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, w)
	}
	return shift, nil
}

// indicationAt adds the indication ind with the shift offset (nil for none)
// at the counter: its position in the measure is the counter plus the shift
// (П-27в3).
func (mw *measureWalk) indicationAt(ind *indication, offset *gomusicxml.Offset, w where) error {
	inBar := mw.counter
	if offset != nil {
		shift, err := mw.shiftOf(float64(offset.Value), w)
		if err != nil {
			return err
		}
		if inBar, err = inBar.Add(shift); err != nil {
			return mw.placed(err, w)
		}
	}
	ind.part, ind.measure, ind.inBar = mw.p, mw.ms, inBar
	mw.im.indications = append(mw.im.indications, ind)
	return nil
}

// measureSound walks a sound element of the musical data of a measure
// (П-27в1, kind 1).
func (mw *measureWalk) measureSound(s *gomusicxml.Sound, at where) error {
	e := Element{ParentMeasure, "sound"}
	positive, err := mw.soundTempo(s, at)
	if err != nil {
		return err
	}
	if s.Tempo == nil {
		mw.ms.blk.add(loss(e, at, 0))
		return nil
	}
	if !positive {
		mw.ms.blk.add(loss(e, at, ReasonZeroTempo))
		return nil
	}
	if s.Offset != nil {
		if nonFinite(float64(s.Offset.Value)) {
			return mw.refuse(ErrInconsistent, errNotFinite, at)
		}
		if !mw.p.hasDivisions {
			return mw.refuse(ErrInconsistent, nil, at)
		}
	}
	speed, err := decimal(float64(*s.Tempo))
	if err != nil {
		return mw.placed(err, at)
	}
	mark := &tempoMark{
		blk: mw.ms.blk.sub(), elem: e, at: at, speed: speed,
		partial: transferredParts(e, at, nodeOf(s), "tempo", "offset"),
	}
	return mw.indicationAt(&indication{kind: 1, speed: speed, sound: mark}, s.Offset, at)
}

// directionTempo reads the tempo indication of the direction d (П-27в1,
// П-27в3) before the walk of its children. at is the place of the direction
// at the counter. It makes the checks of refusals ErrInconsistent and
// returns the rest of the reading, with the checks of ErrOutOfRange and
// ErrRejected, which sets the marks that the walk of the children reserves:
// all refusals ErrInconsistent of the direction come first (КР-MX-27в9).
func (mw *measureWalk) directionTempo(d *gomusicxml.Direction, at where) (func() error, error) {
	none := func() error { return nil }
	positive, err := mw.soundTempo(d.Sound, at)
	if err != nil {
		return nil, err
	}
	exact := exactOf(d)
	kind := 0
	var shifting *gomusicxml.Offset
	switch {
	case positive:
		kind = 2
		if d.Sound.Offset != nil {
			if nonFinite(float64(d.Sound.Offset.Value)) {
				return nil, mw.refuse(ErrInconsistent, errNotFinite, at)
			}
			shifting = d.Sound.Offset
		} else if d.Offset != nil && isYes(d.Offset.Sound) {
			shifting = d.Offset
		}
	case len(exact) > 0:
		kind = 3
		shifting = d.Offset
	default:
		return none, nil
	}
	if shifting != nil && !mw.p.hasDivisions {
		return nil, mw.refuse(ErrInconsistent, nil, at)
	}
	return func() error { return mw.readIndication(d, kind, exact, shifting, at) }, nil
}

// exactMetronome is an exact metronome of a direction before its reading.
type exactMetronome struct {
	base duration.Base
	dots int
	text string
}

// exactOf returns the exact metronomes of the direction d in document order.
func exactOf(d *gomusicxml.Direction) []exactMetronome {
	var out []exactMetronome
	for i := range d.DirectionType {
		m := d.DirectionType[i].Metronome
		if m == nil {
			continue
		}
		if class, base, dots, text := metronomeOf(m); class == metronomeExact {
			out = append(out, exactMetronome{base, dots, text})
		}
	}
	return out
}

// readIndication reads the indication of the kind kind of the direction d
// with its exact metronomes and its shifting offset, and sets the marks of
// the direction for the walk of its children.
func (mw *measureWalk) readIndication(d *gomusicxml.Direction, kind int, exact []exactMetronome, shifting *gomusicxml.Offset, at where) error {
	im := mw.im
	ind := &indication{kind: kind}
	if kind == 2 {
		speed, err := decimal(float64(*d.Sound.Tempo))
		if err != nil {
			return mw.placed(err, at)
		}
		ind.speed = speed
		ind.sound = &tempoMark{elem: Element{"direction", "sound"}, speed: speed}
	}
	for _, m := range exact {
		t, q, err := exactTempo(m.base, m.dots, m.text)
		if err != nil {
			return mw.placed(err, at)
		}
		ind.marks = append(ind.marks, &tempoMark{elem: Element{"direction-type", "metronome"}, value: t, speed: q})
	}
	if kind == 3 {
		ind.speed = ind.marks[0].speed
	}
	if err := mw.indicationAt(ind, shifting, at); err != nil {
		return err
	}
	im.dirSound, im.dirMarks = ind.sound, ind.marks
	return nil
}

// metronome adds the entries of the metronome element m at w to parent
// (П-27в8): an exact metronome takes the next reserved mark of its
// direction; the others are losses by their class.
func (im *importer) metronome(parent *block, m *gomusicxml.Metronome, w where) {
	e := Element{"direction-type", "metronome"}
	class, _, _, _ := metronomeOf(m)
	switch class {
	case metronomeExact:
		if len(im.dirMarks) == 0 {
			parent.add(loss(e, w, 0))
			return
		}
		mark := im.dirMarks[0]
		im.dirMarks = im.dirMarks[1:]
		mark.blk, mark.at = parent.sub(), w
		mark.partial = transferredParts(e, w, nodeOf(m), "beat-unit", "beat-unit-dot", "per-minute")
	case metronomeZero:
		parent.add(loss(e, w, ReasonZeroTempo))
	case metronomeModulation:
		parent.add(loss(e, w, ReasonNotYetImported))
	default:
		parent.add(loss(e, w, 0))
	}
}

// directionSound adds the entries of the sound s of a direction at w to
// parent (П-27в8): a sound with a tempo above 0 takes the reserved mark of
// its direction.
func (im *importer) directionSound(parent *block, s *gomusicxml.Sound, w where) {
	e := Element{"direction", "sound"}
	switch {
	case s.Tempo == nil:
		parent.add(loss(e, w, 0))
	case float64(*s.Tempo) <= 0 || im.dirSound == nil:
		parent.add(loss(e, w, ReasonZeroTempo))
	default:
		mark := im.dirSound
		im.dirSound = nil
		mark.blk, mark.at = parent.sub(), w
		mark.partial = transferredParts(e, w, nodeOf(s), "tempo", "offset")
	}
}
