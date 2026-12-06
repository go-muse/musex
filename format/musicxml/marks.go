package musicxml

import (
	"cmp"
	"reflect"
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/tuplet"

	gomusicxml "github.com/go-muse/musicxml"
)

// The marks of events (П-25…П-25б11, 12.5б): ties, grace notes, fermatas of
// events and barlines, arpeggios and multiple rests. What depends only on its
// measure is decided during the walk of the measure; what depends on the
// lengths of the measures is decided after them (КР-MX-25б1).

// tieRec is a tie start or stop element of a note of an event: its block,
// which gets its entries when the tie is decided.
type tieRec struct {
	source   reflect.Value
	blk      *block
	elem     Element
	at       where
	timeOnly bool // a tie with a time-only attribute
}

// noteTies are the tie starts and stops of one note of an event.
type noteTies struct {
	starts, stops []*tieRec
}

// arpRec is an arpeggiate element of a note of an event.
type arpRec struct {
	source reflect.Value
	blk    *block
	at     where
	parts  []Component
}

// fill gives the tie element r its entry: a loss with the reason reason, or,
// when the tie is carried over or held (transferred), a loss of its
// time-only attribute if it has one (П-25б2).
func (r *tieRec) fill(transferred bool, reason Reason) {
	if !transferred {
		r.blk.add(sourceLoss(r.elem, r.at, reason, r.source))
		return
	}
	var components []Component
	if r.timeOnly {
		components = []Component{{Name: "time-only", Attribute: true}}
	}
	r.blk.add(sourcePartialLoss(r.elem, r.at, components, r.source))
}

// graceNote is a note of the file with grace: the first note of a grace note
// or a chord member of it.
type graceNote struct {
	optionalPitch bool
	n             *gomusicxml.Note
	index         int
	at            where
	staff         int
	blk           *block // filled when the grace note is decided
}

// mainNote is the main note of a grace note: the first following note of its
// voice value that is neither a grace note nor a chord note (П-25б3). Its
// position and kind are known before the checks of its numbers (КР-MX-25б4).
type mainNote struct {
	ms      *measureState
	pos     fraction.Fraction
	pitched bool // an event note by П-19
	index   int
	key     voiceKey
}

// grace is a grace note of the file with the members of its grace chord.
type grace struct {
	mw      *measureWalk
	notes   []*graceNote
	pos     fraction.Fraction
	voice   *string
	main    *mainNote
	decided bool
	failed  bool
	reason  Reason
	ev      *evt
}

// fail decides g as not transferred: every note of g is one loss of
// note/grace with the reason reason (П-25б5).
func (g *grace) fail(reason Reason) {
	g.decided, g.failed, g.reason = true, true, reason
	for _, gn := range g.notes {
		gn.blk.add(sourceLoss(Element{ParentMeasure, "note"}, gn.at, reason, reflect.ValueOf(gn.n)))
	}
}

// matches reports whether a note with the voice value v can be the main note
// of g: the same voice value, or no voice value for both.
func (g *grace) matches(v *string) bool {
	if g.voice == nil || v == nil {
		return g.voice == nil && v == nil
	}
	return *g.voice == *v
}

// carryKey is the voice of a grace note before a barline before its decision:
// its voice value, or the layer 1 without one (12.4).
func (g *grace) carryKey() voiceKey {
	if g.voice != nil {
		return voiceKey{value: *g.voice}
	}
	return voiceKey{layer: 1}
}

// graceNote walks a note with grace at the counter (П-25б3, П-25б5, 12.5б):
// it reports what is decided at once and keeps the grace notes that wait for
// their main note.
func (mw *measureWalk) graceNote(j int, n *gomusicxml.Note, at where, chord bool) {
	gn := &graceNote{optionalPitch: mw.previouslyFiltered(n), n: n, index: j, at: at, staff: staffOf(n.Staff), blk: mw.ms.blk.sub()}
	if gn.staff == 0 {
		gn.staff = 1
	}
	own := Reason(0)
	ownFails := false
	switch {
	case n.Pitch == nil || n.Cue != nil:
		ownFails = true
	}
	if chord {
		head := mw.head
		switch {
		case ownFails:
			gn.blk.add(sourceLoss(Element{ParentMeasure, "note"}, at, own, reflect.ValueOf(n)))
		case head.grace == nil:
			gn.blk.add(sourceLoss(Element{ParentMeasure, "note"}, at, ReasonNoChordFirstNote, reflect.ValueOf(n)))
		case head.grace.decided && head.grace.failed:
			gn.blk.add(sourceLoss(Element{ParentMeasure, "note"}, at, head.grace.reason, reflect.ValueOf(n)))
		default:
			head.grace.notes = append(head.grace.notes, gn)
		}
		return
	}
	g := &grace{mw: mw, notes: []*graceNote{gn}, pos: mw.counter, voice: n.Voice}
	mw.graces = append(mw.graces, g)
	mw.head = &noteHead{start: mw.counter, length: fraction.Zero(), grace: g}
	switch {
	case ownFails:
		g.fail(own)
	case n.Type == nil:
		g.fail(ReasonNoWrittenDuration)
	default:
		mw.unbound = append(mw.unbound, g)
	}
}

// bind makes the note at the counter with the voice value v the main note of
// every waiting grace note of that voice value: those of this measure and
// those carried over from the previous measure.
func (mw *measureWalk) bind(j int, v *string, pitched bool) *mainNote {
	mn := &mainNote{ms: mw.ms, pos: mw.counter, pitched: pitched, index: j}
	if v != nil {
		mn.key = voiceKey{value: *v}
	}
	bound := false
	keep := mw.unbound[:0]
	for _, g := range mw.unbound {
		if g.matches(v) {
			g.main, bound = mn, true
			continue
		}
		keep = append(keep, g)
	}
	mw.unbound = keep
	keepCarried := mw.carried[:0]
	for _, g := range mw.carried {
		if g.matches(v) {
			g.main, bound = mn, true
			mw.p.barGraces = append(mw.p.barGraces, g)
			continue
		}
		keepCarried = append(keepCarried, g)
	}
	mw.carried = keepCarried
	if !bound {
		return nil
	}
	return mn
}

// decideGraces decides the grace notes whose main note is in this measure,
// after its walk (12.5б), and returns the refusal of building a transferred
// grace note whose main note comes first in the walk, at an equal main note
// the first in document order, with the key of its main note, or nil. The grace
// notes that wait for the next measure are carried over; those of the
// previous measure without a main note here are not transferred.
func (mw *measureWalk) decideGraces(graces []*grace) *overlap {
	var best *overlap
	for _, g := range graces {
		if g.decided || g.main == nil || g.main.ms != mw.ms {
			continue
		}
		if !g.main.pitched || !g.main.pos.Equal(g.pos) {
			g.fail(ReasonNoNextNote)
			continue
		}
		if err := g.transfer(); err != nil && (best == nil || g.main.index < best.index) {
			best = &overlap{index: g.main.index, err: err}
		}
	}
	return best
}

// transfer decides g as transferred: it builds its notes, its written value
// and its event in the voice of its main note (П-25б4, 12.5б).
func (g *grace) transfer() (err error) {
	if g.notes[0].optionalPitch {
		defer func() {
			if err != nil {
				g.fail(0)
				err = nil
			}
		}()
	}

	mw := g.mw
	g.decided = true
	ev := &evt{
		index: g.notes[0].index, start: g.pos, length: fraction.Zero(), stop: g.pos,
		grace: true, voice: g.main.key, at: g.notes[0].at, gap: fraction.Zero(), ms: mw.ms,
	}
	ev.voiceEvidence = new(noteAddress{g.main.ms.ordinal, g.main.index})
	var micros []bool
	var projected []*graceNote
	var skipped []*graceNote
	for _, gn := range g.notes {
		// A written grace group can retain usable members without choosing
		// a pitch from another member's ambiguous local payload.
		if payloadCount(gn.n) != 1 {
			skipped = append(skipped, gn)
			continue
		}
		wp, micro, err := mw.readPitch(gn.n.Pitch, gn.at)
		if err != nil {
			if gn.optionalPitch {
				skipped = append(skipped, gn)
				continue
			}
			return err
		}
		var tr *transposition
		if mw.p.pitches == PitchSounding {
			tr = transpositionAt(mw.startTranspose, mw.transposes, g.pos, gn.staff)
		}
		nt, err := mw.buildPitch(wp, tr, gn.at)
		if err != nil {
			if gn.optionalPitch {
				skipped = append(skipped, gn)
				continue
			}
			return err
		}
		ev.sources = append(ev.sources, noteAddress{mw.ms.ordinal, gn.index})
		ev.notes = append(ev.notes, nt)
		micros = append(micros, micro)
		projected = append(projected, gn)
	}
	if len(projected) == 0 {
		g.fail(0)
		return nil
	}
	for _, gn := range skipped {
		gn.blk.add(sourceLoss(Element{ParentMeasure, "note"}, gn.at, 0, reflect.ValueOf(gn.n)))
	}
	head := g.notes[0].n
	base, ok := noteBases[head.Type.Value]
	if !ok {
		g.decided = false
		g.fail(ReasonNoWrittenDuration)
		return nil
	}
	var chain []tuplet.Tuplet
	if tm := head.TimeModification; tm != nil {
		actual, err := toInt(tm.ActualNotes)
		if err != nil {
			return mw.placed(err, g.notes[0].at)
		}
		normal, err := toInt(tm.NormalNotes)
		if err != nil {
			return mw.placed(err, g.notes[0].at)
		}
		t, err := tuplet.New(actual, normal)
		if err != nil {
			return mw.placed(err, g.notes[0].at)
		}
		chain = append(chain, t)
	}
	w, err := duration.NewWritten(base, len(head.Dot), chain...)
	if err != nil {
		return mw.placed(err, g.notes[0].at)
	}
	ev.written, ev.hasWritten = w, true
	ev.blk = g.notes[0].blk
	ev.ties = make([]noteTies, len(projected))
	for i, gn := range projected {
		mw.noteBlock(gn.blk, gn.n, gn.at)
		mw.noteChildren(gn.blk, gn.n, gn.at, ev, i, micros[i])
		if gn.n.Voice == nil {
			mw.p.unvoiced++
		}
	}
	ev.decideArpeggio()
	g.ev = ev
	mw.ms.events = append(mw.ms.events, ev)
	return nil
}

// decideArpeggio decides the arpeggiate elements of ev, whose notes are all
// known (П-25б8): a chord gets the arpeggio sign, a single note cannot hold
// it.
func (e *evt) decideArpeggio() {
	chord := len(e.notes) > 1
	for _, a := range e.arps {
		if chord {
			e.arpeggio = true
			if r := sourcePartialLoss(Element{"notations", "arpeggiate"}, a.at, a.parts, a.source); r != nil {
				a.blk.add(r)
			}
			continue
		}
		a.blk.add(sourceLoss(Element{"notations", "arpeggiate"}, a.at, ReasonNowhereToMove, a.source))
	}
	e.arps = nil
}

// notations walks the notations element nt of the note slot of the event ev
// (П-25б1, П-25б2, П-25б6, П-25б8): ties, fermatas and arpeggios are marks of
// the event; the other children are reported as by П-31.
func (mw *measureWalk) notations(blk *block, nt *gomusicxml.Notations, at where, ev *evt, slot int) {
	nb := blk.sub()
	v := reflect.ValueOf(nt)
	var comps []Component
	for _, a := range (node{value: v}).attrs() {
		if !layoutAttrs[a] {
			comps = append(comps, Component{Name: a, Attribute: true})
		}
	}
	nb.partial = sourcePartialLoss(Element{"note", "notations"}, at, comps, v)
	for _, c := range (node{value: v}).children() {
		e := Element{"notations", c.name}
		switch c.name {
		case "tied":
			t, _ := as[gomusicxml.Tied](c.value)
			mw.tied(nb, t, at, ev, slot)
		case "fermata":
			f, _ := as[gomusicxml.Fermata](c.value)
			ev.fermata = true
			fb := nb.sub()
			fb.partial = sourcePartialLoss(e, at, nil, c.value)
			if fermataShaped(f) {
				fb.convert(conversion(e, at, ConversionFermataShape))
			}
		case "arpeggiate":
			a, _ := as[gomusicxml.Arpeggiate](c.value)
			ab := nb.sub()
			if ev.rest {
				ab.add(sourceLoss(e, at, 0, c.value))
				continue
			}
			var parts []Component
			if a.Direction != nil && *a.Direction == gomusicxml.UpDownDown {
				parts = append(parts, Component{Name: "direction", Attribute: true})
			}
			if a.Unbroken != nil {
				parts = append(parts, Component{Name: "unbroken", Attribute: true})
			}
			ev.arps = append(ev.arps, &arpRec{source: c.value, blk: ab, at: at, parts: parts})
		default:
			mw.im.element(nb, e, c.value, at)
		}
	}
}

// fermataShaped reports whether the fermata f has another shape than normal
// (П-25б6).
func fermataShaped(f *gomusicxml.Fermata) bool {
	return f != nil && f.Value != gomusicxml.FermataShapeEmpty && f.Value != gomusicxml.FermataShapeNormal
}

// tied walks a tied element of the note slot of ev (П-25б2): let-ring and
// continue are losses without a reason, as are ties of rests; starts and
// stops wait for the decision of the ties.
func (mw *measureWalk) tied(blk *block, t *gomusicxml.Tied, at where, ev *evt, slot int) {
	e := Element{"notations", "tied"}
	switch {
	case ev.rest, t.Type == gomusicxml.TiedTypeLetRing, t.Type == gomusicxml.TiedTypeContinue:
		blk.add(sourceLoss(e, at, 0, reflect.ValueOf(t)))
	case t.Type == gomusicxml.TiedTypeStart:
		ev.ties[slot].starts = append(ev.ties[slot].starts, &tieRec{source: reflect.ValueOf(t), blk: blk.sub(), elem: e, at: at})
	case t.Type == gomusicxml.TiedTypeStop:
		ev.ties[slot].stops = append(ev.ties[slot].stops, &tieRec{source: reflect.ValueOf(t), blk: blk.sub(), elem: e, at: at})
	default:
		blk.add(sourceLoss(e, at, 0, reflect.ValueOf(t)))
	}
}

// tie walks a tie element of the note slot of ev (П-25б2).
func (mw *measureWalk) tie(blk *block, t *gomusicxml.Tie, at where, ev *evt, slot int) {
	e := Element{"note", "tie"}
	if ev.rest {
		blk.add(sourceLoss(e, at, 0, reflect.ValueOf(t)))
		return
	}
	r := &tieRec{source: reflect.ValueOf(t), blk: blk.sub(), elem: e, at: at, timeOnly: t.TimeOnly != nil}
	switch t.Type {
	case gomusicxml.StartStopStart:
		ev.ties[slot].starts = append(ev.ties[slot].starts, r)
	case gomusicxml.StartStopStop:
		ev.ties[slot].stops = append(ev.ties[slot].stops, r)
	default:
		r.blk.add(sourceLoss(e, at, 0, reflect.ValueOf(t)))
	}
}

// barline walks a barline element (П-25б7): a container whose fermatas are
// marks of the barline after a measure of the part, chosen by its location.
func (mw *measureWalk) barline(b *gomusicxml.Barline, at where) {
	v := reflect.ValueOf(b)
	e := Element{ParentMeasure, "barline"}
	bb := mw.ms.blk.sub()
	var comps []Component
	for _, a := range (node{value: v}).attrs() {
		if layoutAttrs[a] || a == "location" {
			continue
		}
		comps = append(comps, Component{Name: a, Attribute: true})
	}
	bb.partial = sourcePartialLoss(e, at, comps, v)
	for _, c := range (node{value: v}).children() {
		ce := Element{"barline", c.name}
		if c.name != "fermata" {
			mw.im.element(bb, ce, c.value, at)
			continue
		}
		f, _ := as[gomusicxml.Fermata](c.value)
		after := mw.ms.ordinal
		switch {
		case b.Location != nil && *b.Location == gomusicxml.RightLeftMiddleMiddle:
			after = 0
		case b.Location != nil && *b.Location == gomusicxml.RightLeftMiddleLeft:
			after = mw.ms.ordinal - 1
		}
		if after < 1 {
			bb.add(sourceLoss(ce, at, ReasonNowhereToMove, c.value))
			continue
		}
		mw.p.barFermatas[after] = true
		fb := bb.sub()
		fb.partial = sourcePartialLoss(ce, at, nil, c.value)
		if fermataShaped(f) {
			fb.convert(conversion(ce, at, ConversionFermataShape))
		}
	}
}

// multiRest is a multiple-rest element of a measure-style element (П-25б9).
type multiRest struct {
	source reflect.Value
	ms     *measureState
	n      uint64
	staff  int // the number of the measure-style; 0 for all staves
	blk    *block
	at     where
}

// decideMultiRests collects the rests of several measures of the part p in
// its voices keys, in document order of the multiple-rest elements (П-25б9,
// 12.5б).
func (p *partState) decideMultiRests(keys []voiceKey) {
	taken := make(map[voiceKey]map[int]bool)
	for _, mr := range p.multis {
		first := mr.ms.ordinal
		remaining := uint64(len(p.measures) - first + 1)
		ok := mr.n >= 1 && mr.n <= remaining
		if ok {
			last := first + int(mr.n) - 1
			for k := first + 1; k <= last; k++ {
				if !p.measures[k-1].meter.Equal(mr.ms.meter) {
					ok = false
					break
				}
			}
		}
		collected := false
		if ok {
			last := first + int(mr.n) - 1
			for _, key := range keys {
				if taken[key] == nil {
					taken[key] = make(map[int]bool)
				}
				rests := p.collectable(key, first, last, mr.staff, taken[key])
				if rests == nil {
					continue
				}
				collected = true
				rests[0].multi = int(mr.n)
				rests[0].fermata = rests[len(rests)-1].fermata
				for _, r := range rests[1:] {
					rests[0].sources = append(rests[0].sources, r.sources...)
					r.absorbed = true
				}
				for k := first; k <= last; k++ {
					taken[key][k] = true
				}
			}
		}
		if collected {
			mr.blk.add(sourcePartialLoss(Element{"measure-style", "multiple-rest"}, mr.at, nil, mr.source))
		} else {
			mr.blk.add(sourceLoss(Element{"measure-style", "multiple-rest"}, mr.at, ReasonNowhereToMove, mr.source))
		}
	}
}

// collectable returns the rests of the whole bar of the voice key in the
// measures first…last when they can become one rest of these measures
// (П-25б9), or nil.
func (p *partState) collectable(key voiceKey, first, last, staff int, taken map[int]bool) []*evt {
	var rests []*evt
	for k := first; k <= last; k++ {
		if taken[k] {
			return nil
		}
		var evs []*evt
		for _, ev := range p.measures[k-1].events {
			if ev.voice == key {
				evs = append(evs, ev)
			}
		}
		if len(evs) != 1 || !evs[0].fullMeasure || evs[0].absorbed || evs[0].multi > 0 {
			return nil
		}
		r := evs[0]
		if staff != 0 {
			s := r.at.staff
			if s == 0 {
				s = 1
			}
			if s != staff {
				return nil
			}
		}
		if k < last && r.fermata {
			return nil
		}
		rests = append(rests, r)
	}
	return rests
}

// voiceEvents returns the events of the voice key of p in the order of the
// cells: by measure, then by start and document order, without the rests
// absorbed by a rest of several measures.
func (p *partState) voiceEvents(key voiceKey) []*evt {
	var out []*evt
	for _, m := range p.measures {
		var evs []*evt
		for _, ev := range m.events {
			if ev.voice == key && !ev.absorbed {
				evs = append(evs, ev)
			}
		}
		sortEvents(evs)
		out = append(out, evs...)
	}
	return out
}

// sortEvents orders events by start and, at an equal start, in document
// order: grace notes stand before their main event.
func sortEvents(evs []*evt) {
	slices.SortStableFunc(evs, func(a, b *evt) int {
		if c := a.start.Compare(b.start); c != 0 {
			return c
		}
		return cmp.Compare(a.index, b.index)
	})
}

// decideTies decides the ties of the part p in its voices keys (П-25б1,
// П-25б2, 12.5б): each tie start takes the first free note with the same
// written pitch of the next main event, which must start where its event
// ends; then every stop at a note that no tie holds is a loss.
func (p *partState) decideTies(keys []voiceKey) error {
	held := make(map[*evt][]bool)
	var all []*evt
	for _, key := range keys {
		seq := p.voiceEvents(key)
		all = append(all, seq...)
		for i, ev := range seq {
			if !hasTieStarts(ev) {
				continue
			}
			next := nextMain(seq, i)
			ok := next != nil && !next.rest
			if ok {
				end, err := p.absolute(ev.ms, ev.stop)
				if err != nil {
					return err
				}
				start, err := p.absolute(next.ms, next.start)
				if err != nil {
					return err
				}
				ok = end.Equal(start)
			}
			for slot := range ev.ties {
				starts := ev.ties[slot].starts
				if len(starts) == 0 {
					continue
				}
				if !ok {
					for _, r := range starts {
						r.fill(false, ReasonNoNextNote)
					}
					continue
				}
				target := freeEqual(next, ev.notes[slot], held)
				if target < 0 {
					for _, r := range starts {
						r.fill(false, ReasonNoFreeEqualNote)
					}
					continue
				}
				held[next][target] = true
				ev.tieSlots = append(ev.tieSlots, slot)
				for _, r := range starts {
					r.fill(true, 0)
				}
			}
		}
	}
	for _, ev := range all {
		for slot := range ev.ties {
			taken := held[ev] != nil && held[ev][slot]
			for _, r := range ev.ties[slot].stops {
				r.fill(taken, ReasonTieWithoutStart)
			}
		}
	}
	return nil
}

// hasTieStarts reports whether a note of ev starts a tie.
func hasTieStarts(ev *evt) bool {
	for _, t := range ev.ties {
		if len(t.starts) > 0 {
			return true
		}
	}
	return false
}

// nextMain returns the next main event after the event with the index i of
// the voice sequence seq: the next event that is not a grace note, or nil.
func nextMain(seq []*evt, i int) *evt {
	for _, ev := range seq[i+1:] {
		if !ev.grace {
			return ev
		}
	}
	return nil
}

// freeEqual returns the index of the first note of next that is equal by
// writing to n and that no tie holds yet, or -1.
func freeEqual(next *evt, n note.Note, held map[*evt][]bool) int {
	if held[next] == nil {
		held[next] = make([]bool, len(next.notes))
	}
	for j, m := range next.notes {
		if !held[next][j] && m.Equal(n) {
			return j
		}
	}
	return -1
}

// absolute returns the position pos of the measure m from the start of the
// part.
func (p *partState) absolute(m *measureState, pos fraction.Fraction) (fraction.Fraction, error) {
	r, err := m.start.Add(pos)
	if err != nil {
		e := fromMusex(err)
		e.Place = p.barPlace(m)
		return fraction.Fraction{}, e
	}
	return r, nil
}
