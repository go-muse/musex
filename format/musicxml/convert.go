package musicxml

import (
	"cmp"
	"errors"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/go-muse/musex/alteration"
	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/track"
	"github.com/go-muse/musex/tuplet"

	gomusicxml "github.com/go-muse/musicxml"
)

// The walk of the document (stage 4 of the import): the header, then the parts
// in the order of the part-list; in a part, its part-level entries, its
// instrument and its measures in order. The walk reads the document only. It
// collects the events and the entries of every measure; the lengths of the
// measures, the grids and the tracks are made afterwards (assemble.go),
// because the length of a measure depends on the measures of all parts.

// config is the applied settings of an import.
type config struct {
	snapshot    *inputState
	inputFields map[string]InputField
	exact       exactInput
	pitchMode   PitchMode
	microtones  MicrotoneMode
	rule        InstrumentRule
	fallback    meter.Meter
	initial     tempo.Tempo // unset without WithInitialTempo
	report      bool
}

// importer holds the state of one import.
type importer struct {
	cfg     config
	concert bool // the document is a concert score (П-26г)
	doc     *docInput
	header  block
	parts   []*partState

	indications []*indication // the tempo indications in traversal order
	dirSound    *tempoMark    // the sound mark of the direction being walked
	dirMarks    []*tempoMark  // its exact metronome marks still to reserve
}

// voiceKey identifies a voice of a part: a voice value of the file, or a
// layer of notes without a voice value.
type voiceKey struct {
	layer int // the 1-based layer; 0 for a voice value of the file
	value string
}

// appearance is the place of the first appearance of a voice value.
type appearance struct {
	measure, index int
}

// less reports whether a comes before b.
func (a appearance) less(b appearance) bool {
	return a.measure < b.measure || (a.measure == b.measure && a.index < b.index)
}

// partState is the state of the walk of one file part.
type sourceVoiceAssignment struct {
	source noteAddress
	voice  voiceKey
}

type partState struct {
	numericFailure    *Error
	exact             exactInput
	sourceVoices      []sourceVoiceAssignment
	sourceProjections []sourceProjection
	notationPlaces    map[track.Place]int
	in                *partInput
	id                string
	inst              *instrument.Instrument
	blk               block // the part-level entries: score-part and its children
	pitches           PitchMode

	unvoiced  int            // notes without voice, except grace notes (П-17)
	transpose transposeState // the transposition in effect (П-26а)
	staves    int            // most recent explicit staff count
	frames    map[track.Occurrence]bool

	divisions fraction.Fraction
	// These flags preserve the pre-extension validation boundary only. They
	// never select material, suppress notes, or resolve slash associations.
	validationSlashAll    bool
	validationSlashStaves map[int]bool
	hasDivisions          bool
	current               meter.Meter // the last declared meter of the part
	pending               meter.Meter // set: the meter applies from the next measure
	layers                int
	usedLayers            map[int]bool
	first                 map[string]appearance

	carry       []*grace     // grace notes that wait for the next measure
	barGraces   []*grace     // grace notes before a barline with a main note
	barFermatas map[int]bool // fermatas at the barline after these measures
	multis      []*multiRest // multiple-rest elements in document order

	measures []*measureState
}

// measureState is a measure of a part: its entries, its events and, after
// assembling, its length and bar.
type measureState struct {
	ordinal   int
	in        *measureInput
	blk       *block // the block of score/measure
	meter     meter.Meter
	mark      bool // a time signature of the part applies from this measure
	content   fraction.Fraction
	events    []*evt
	harmonies []pendingHarmony
	keys      []pendingKey
	others    []span
	layerEnd  map[int]fraction.Fraction

	walk   *measureWalk
	timing map[int]checkedTime

	nominal fraction.Fraction
	length  fraction.Fraction
	start   fraction.Fraction // the start of the measure in the part
	bar     int
}

// span is the time of a note that is not an event, which becomes part of a gap
// of its voice (П-24).
type span struct {
	start, end fraction.Fraction
	voice      voiceKey
	index      int
}

// evt is an event of a voice in a measure.
type evt struct {
	rejected      map[int]bool
	optionalPitch bool
	lengths       []fraction.Fraction
	chord         bool
	voiceEvidence *noteAddress
	sources       []noteAddress
	index         int
	start, length fraction.Fraction
	notes         []note.Note
	nonIdentity   map[int]bool // note slots whose written and sounding pitches differ
	rest          bool
	measureRest   bool // a rest with measure="yes"
	fullMeasure   bool // the only event of its voice: a rest of the whole bar
	mismatch      bool // the written value differs from the duration
	note          *gomusicxml.Note
	written       duration.Written
	hasWritten    bool
	voice         voiceKey
	gap           fraction.Fraction // the gap before the event, 0 when none
	stop          fraction.Fraction // the end of the event in its measure
	blk, restBlk  *block
	at            where
	ms            *measureState

	grace     bool       // a transferred grace note: length 0
	deferRest bool       // a measure rest decided after the lengths
	ties      []noteTies // the tie elements of each note
	tieSlots  []int      // the notes tied to the next event
	arps      []*arpRec  // the arpeggiate elements before the decision
	fermata   bool
	arpeggio  bool
	multi     int  // a rest of this many measures; 0 otherwise
	absorbed  bool // a rest collected into a rest of several measures
}

// end returns the end of e in its measure.
func (e *evt) end() fraction.Fraction {
	return e.stop
}

// noteHead is the last note without chord in a measure: the first note of the
// chord of the following notes with chord.
type noteHead struct {
	start, length fraction.Fraction
	ev            *evt // nil when the note is not an event
	voice         voiceKey
	grace         *grace // the grace note when the note has grace
}

// walkHeader adds the entries of the header of the document (П-30, П-31).
func (im *importer) walkHeader() {
	at := where{level: LevelHeader, pos: fraction.Zero()}
	for _, c := range im.doc.header {
		e := Element{ParentScore, c.name}
		switch c.name {
		case "part", "measure":
		case "part-list":
			b := im.header.sub()
			for _, pc := range nodeOf(im.doc.partList).children() {
				if pc.name == "part-group" {
					im.element(b, Element{"part-list", pc.name}, pc.value, at)
				}
			}
		case "defaults":
			if d, ok := as[gomusicxml.Defaults](c.value); ok && d.ConcertScore != nil {
				im.concert = true
			}
		default:
			im.element(&im.header, e, c.value, at)
		}
	}
}

// walkParts walks the parts in the order of the part-list and returns the
// first refusal.
func (im *importer) walkParts() error {
	var first *Error
	for _, in := range im.doc.parts {
		p := &partState{exact: im.cfg.exact,
			in:                    in,
			id:                    in.scorePart.ID,
			pitches:               im.cfg.pitchMode,
			usedLayers:            make(map[int]bool),
			validationSlashStaves: make(map[int]bool),
			first:                 make(map[string]appearance),
			barFermatas:           make(map[int]bool),
		}
		im.parts = append(im.parts, p)
		im.partMetadata(p)
		if !in.hasPart {
			continue
		}
		if err := im.walkPart(p); err != nil {
			if e := numericImportFailure(err); e != nil {
				p.numericFailure = e
				if first == nil {
					first = e
				}
				continue
			}
			// A nonnumeric barrier excludes this part and everything beyond
			// it, without replacing an earlier admitted numeric refusal.
			if first != nil {
				return first
			}
			return err
		}
	}
	if first != nil {
		return first
	}
	return nil
}

// partWhere returns the place of the part-level entries of p.
func (p *partState) partWhere() where {
	return where{level: LevelPart, partID: p.id, partOrdinal: p.in.ordinal, pos: fraction.Zero()}
}

func (im *importer) partMetadata(p *partState) {
	sp := p.in.scorePart
	at := p.partWhere()
	for _, c := range nodeOf(sp).children() {
		switch c.name {
		case "part-name", "part-abbreviation":
		default:
			im.element(&p.blk, Element{"score-part", c.name}, c.value, at)
		}
	}
}

// walkPart walks one part that has a part element.
func (im *importer) walkPart(p *partState) error {
	if len(p.in.measures) == 0 {
		return &Error{Kind: ErrInconsistent, Place: partPlace(p.id, p.in.ordinal)}
	}
	if err := im.instrument(p); err != nil {
		return err
	}
	p.pitches = PitchWritten
	if im.cfg.pitchMode == PitchSounding && applicable(p.in, im.cfg.exact) {
		p.pitches = PitchSounding
	}
	if im.cfg.fallback.IsSet() {
		p.current = im.cfg.fallback
	}
	for i := range p.in.measures {
		if err := im.walkMeasure(p, i); err != nil {
			return err
		}
	}
	return nil
}

// summaries returns the summary entries of the part p, after the decisions
// on its grace notes: the loss of note/staff (П-16) and the conversion
// "voice not given" (П-17, П-25б4).
func (p *partState) summaries() []*rec {
	at := p.partWhere()
	var out []*rec
	if p.unvoiced > 0 {
		r := conversion(Element{ParentMeasure, "note"}, at, ConversionVoiceNotGiven)
		r.entry.Count = p.unvoiced
		out = append(out, r)
	}
	return out
}

// filePart returns the information about the file part of p.
func (p *partState) filePart() FilePart {
	sp := p.in.scorePart
	fp := FilePart{ID: sp.ID, Name: sp.PartName.Value, Ordinal: p.in.ordinal}
	if sp.PartAbbreviation != nil {
		fp.Abbreviation = sp.PartAbbreviation.Value
	}
	return fp
}

// instrument obtains the instrument of p (П-7, 4.4).
func (im *importer) instrument(p *partState) error {
	place := partPlace(p.id, p.in.ordinal)
	if im.cfg.rule != nil {
		inst, err := im.cfg.rule(p.filePart())
		if err != nil {
			return &Error{Kind: ErrNoInstrument, Place: place, Cause: err}
		}
		if inst == nil || !inst.IsValid() {
			return &Error{Kind: ErrNoInstrument, Place: place}
		}
		p.inst = inst
		return nil
	}
	name := p.in.scorePart.PartName.Value
	if name == "" {
		name = p.id
	}
	inst, err := instrument.FromParts(name, settings.Standard(), instrument.Range{})
	if err != nil {
		e := fromMusex(err)
		e.Place = place
		return e
	}
	p.inst = inst
	return nil
}

// measureWalk is the walk of one measure of a part.
type measureWalk struct {
	im            *importer
	p             *partState
	ms            *measureState
	base          where
	counter       fraction.Fraction
	checkedLength fraction.Fraction
	head          *noteHead
	timeAt0       bool // a time signature of the part at the position 0

	transposes     []measureTranspose // the transposes of the measure
	startTranspose transposeState     // the transposition at the start
	staffCounts    []staffCount
	startStaves    int
	noteStaves     int
	pending        []pendingPitch // the notes to build after the walk
	attrIndex      int            // the element of the attributes being walked

	graces  []*grace // the grace notes of the measure
	unbound []*grace // grace notes of the measure that wait for a main note
	carried []*grace // grace notes of the previous measure that wait
}

// transposeElement walks the transpose t, the order-th of its attributes
// element (П-26г, П-26е, 12.5а): it refuses a transposition that is not an
// octave in a concert score, reports the transpose as a loss and remembers it
// for the pitches of the notes.
func (mw *measureWalk) transposeElement(b *block, t *gomusicxml.Transpose, w where, order int) error {
	if mw.im.concert && nonOctave(t, mw.im.cfg.exact) {
		return mw.refuse(ErrInconsistent, nil, w)
	}
	reason := Reason(0)
	if mw.im.cfg.pitchMode == PitchSounding && mw.p.pitches == PitchWritten {
		reason = ReasonTranspositionNotApplied
	}
	mw.im.structuralLoss(b, Element{"attributes", "transpose"}, reflect.ValueOf(t), w, reason)
	table := transpositionOf(t, mw.im.cfg.exact)
	if table == nil {
		table = unresolvedTranspose
	}
	mw.transposes = append(mw.transposes, measureTranspose{
		pos:   mw.counter,
		staff: staffOf(t.Number),
		index: mw.attrIndex,
		order: order,
		table: table,
	})
	return nil
}

// walkMeasure walks the measure with the index i of p and returns the first
// refusal in it (12.4).
func (im *importer) walkMeasure(p *partState, i int) error {
	in := &p.in.measures[i]
	ms := &measureState{ordinal: i + 1, in: in, content: fraction.Zero(), layerEnd: make(map[int]fraction.Fraction)}
	p.measures = append(p.measures, ms)
	if p.pending.IsSet() {
		p.current, p.pending = p.pending, meter.Meter{}
		ms.mark = true
	}
	ms.meter = p.current
	mw := &measureWalk{
		im: im, p: p, ms: ms,
		base: where{
			level: LevelMeasure, partID: p.id, partOrdinal: p.in.ordinal,
			measure: ms.ordinal, number: in.number, pos: fraction.Zero(),
		},
		counter:        fraction.Zero(),
		startTranspose: p.transpose,
		startStaves:    p.staves,
		carried:        p.carry,
	}
	p.carry = nil
	ms.walk = mw
	ms.blk = &block{}

	failed, failIndex := error(nil), -1
	for j, c := range in.content {
		if err := mw.element(j, c); err != nil {
			failed, failIndex = err, j
			break
		}
	}
	type keyed struct {
		key int
		err error
	}
	sortTransposes(mw.transposes)
	var found []keyed
	if e := mw.decideGraces(mw.graces); e != nil {
		found = append(found, keyed{e.index, e.err})
	}
	if failed != nil {
		found = append(found, keyed{failIndex, failed})
	}
	if e := mw.pitches(); e != nil {
		found = append(found, keyed{e.index, e.err})
	}
	if e := mw.overlaps(); e != nil {
		found = append(found, keyed{e.index, e.err})
	}
	last := ms.ordinal == len(p.in.measures)
	deferred := make(map[voiceKey]bool)
	if !last {
		for _, g := range mw.unbound {
			deferred[g.carryKey()] = true
		}
	}
	if e := mw.measureRests(deferred); e != nil {
		found = append(found, keyed{e.index, e.err})
	}
	if ms.ordinal == 1 && !mw.timeAt0 && !im.cfg.fallback.IsSet() &&
		(failed == nil || !hasPartTime(in.content[failIndex:])) {
		pl := placeOf(mw.base)
		found = append(found, keyed{-1, &Error{Kind: ErrNoMeter, Place: pl}})
	}
	if len(found) > 0 {
		best := slices.MinFunc(found, func(a, b keyed) int { return cmp.Compare(a.key, b.key) })
		return best.err
	}
	for _, g := range mw.carried {
		g.fail(ReasonNoNextNote)
	}
	for _, g := range mw.unbound {
		if last {
			g.fail(ReasonNoNextNote)
			continue
		}
		p.carry = append(p.carry, g)
	}
	for _, ev := range ms.events {
		if !ev.grace {
			ev.decideArpeggio()
		}
	}
	mw.sortStaffCounts()
	if len(mw.staffCounts) > 0 {
		p.staves = mw.staffCounts[len(mw.staffCounts)-1].count
	}
	for _, t := range mw.transposes {
		p.transpose = p.transpose.apply(t)
	}
	return nil
}

// hasPartTime reports whether the content cs holds a time signature that
// could set the meter of the part.
func hasPartTime(cs []content) bool {
	for _, c := range cs {
		if c.Attributes == nil {
			continue
		}
		for _, t := range c.Attributes.Time {
			if t.SenzaMisura == nil && (t.Number == nil || *t.Number <= 1) {
				return true
			}
		}
	}
	return false
}

// placeOf returns the place of a refusal of the walk at w: its bar is not
// known yet (КР-MX-18).
func placeOf(w where) Place {
	p := Place{Level: w.level, PartID: w.partID, PartOrdinal: w.partOrdinal}
	if w.level == LevelMeasure {
		p.MeasureOrdinal = w.measure
		p.MeasureNumber = w.number
		p.Bar = -1
		p.Offset = duration.MustPositionFromFraction(w.pos)
		p.Voice, p.HasVoice, p.Staff = w.voice, w.hasVoice, w.staff
	}
	return p
}

// refuse returns a new refusal of kind kind with the cause cause at w.
func (mw *measureWalk) refuse(kind, cause error, w where) *Error {
	return &Error{Kind: kind, Place: placeOf(w), Cause: cause}
}

// placed returns err, a refusal without a place or an error of a musex
// package, as a refusal at w.
func (mw *measureWalk) placed(err error, w where) error {
	e := fromMusex(err)
	if !e.Place.IsSet() {
		e.Place = placeOf(w)
	}
	return e
}

// at returns the place of an element at the counter.
func (mw *measureWalk) at() where {
	w := mw.base
	w.pos = mw.counter
	return w
}

// advance moves the counter by d; it refuses a position out of the range of
// exact arithmetic with ErrOutOfRange at w.
func (mw *measureWalk) advance(d fraction.Fraction, w where) error {
	next, err := mw.counter.Add(d)
	if err != nil {
		return mw.placed(err, w)
	}
	mw.counter = next
	if mw.counter.Greater(mw.ms.content) {
		mw.ms.content = mw.counter
	}
	return nil
}

// length returns the length of the duration value dur in divisions of the
// current divisions, in whole notes.
func (mw *measureWalk) length(owner any, field string, w where) (fraction.Fraction, error) {
	if !mw.p.hasDivisions {
		return fraction.Fraction{}, mw.refuse(ErrInconsistent, nil, w)
	}
	d, err := mw.im.cfg.exact.positive(owner, field)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, w)
	}
	den, err := mw.p.divisions.MulInt(4)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, w)
	}
	l, err := d.Div(den)
	if err != nil {
		return fraction.Fraction{}, mw.placed(err, w)
	}
	return l, nil
}

// element walks the element with the index j of the musical data.
type checkedTime struct {
	start, to, length, divisions fraction.Fraction
}

func (mw *measureWalk) element(j int, c content) error {
	t := checkedTime{start: mw.counter, divisions: mw.p.divisions}
	if c.Note != nil && c.Note.Chord != nil && mw.head != nil {
		t.start = mw.head.start
	}
	err := mw.elementValue(j, c)
	if err != nil {
		return err
	}
	t.to = mw.counter
	if c.Attributes != nil {
		t.divisions = mw.p.divisions
	}
	if c.Note != nil {
		if c.Note.Grace != nil {
			t.length = fraction.Zero()
		} else {
			t.length = mw.checkedLength
		}
	} else if c.Backup != nil {
		t.length, err = t.start.Sub(t.to)
	} else if c.Forward != nil {
		t.length, err = t.to.Sub(t.start)
	}
	if err != nil {
		return err
	}
	if mw.ms.timing == nil {
		mw.ms.timing = make(map[int]checkedTime)
	}
	mw.ms.timing[j] = t
	return nil
}
func (mw *measureWalk) elementValue(j int, c content) error {
	at := mw.at()
	switch {
	case c.Note != nil:
		return mw.note(j, c.Note)
	case c.Backup != nil:
		l, err := mw.length(c.Backup, "Duration", at)
		if err != nil {
			return err
		}
		next, err := mw.counter.Sub(l)
		if err != nil {
			return mw.placed(err, at)
		}
		if next.Sign() < 0 {
			return mw.refuse(ErrInconsistent, nil, at)
		}
		mw.ms.blk.add(transferredParts(Element{ParentMeasure, "backup"}, at, nodeOf(c.Backup), "duration"))
		mw.counter = next
	case c.Forward != nil:
		w := at.withVoice(c.Forward.Voice).withStaff(staffOf(c.Forward.Staff))
		l, err := mw.length(c.Forward, "Duration", w)
		if err != nil {
			return err
		}
		mw.ms.blk.add(transferredParts(Element{ParentMeasure, "forward"}, w, nodeOf(c.Forward), "duration", "voice", "staff"))
		return mw.advance(l, w)
	case c.Attributes != nil:
		return mw.attributes(j, c.Attributes, at)
	case c.Direction != nil:
		return mw.direction(c.Direction, at)
	case c.Harmony != nil:
		return mw.harmonyElement(c.Harmony, at)
	case c.Sound != nil:
		return mw.measureSound(c.Sound, at)
	case c.Barline != nil:
		mw.barline(c.Barline, at)
	case c.Print != nil:
	case c.Grouping != nil || c.Link != nil || c.Bookmark != nil:
	default:
		name := ""
		switch {
		case c.FiguredBass != nil:
			name = "figured-bass"
		case c.Listening != nil:
			name = "listening"
		case c.Grouping != nil:
			name = "grouping"
		case c.Link != nil:
			name = "link"
		case c.Bookmark != nil:
			name = "bookmark"
		}
		if name != "" {
			var value reflect.Value
			if c.FiguredBass != nil {
				value = reflect.ValueOf(c.FiguredBass)
			} else {
				value = reflect.ValueOf(c.Listening)
			}
			mw.ms.blk.add(sourceLoss(Element{ParentMeasure, name}, at, 0, value))
		}
	}
	return nil
}

// transferredParts returns the loss of parts of the transferred element e:
// its attributes and children that are neither in transferred nor layout, or
// nil when there are none.
func transferredParts(e Element, w where, n node, transferred ...string) *rec {
	keep := setOf(transferred...)
	var comps []Component
	for _, a := range n.attrs() {
		if !keep[a] && !layoutAttrs[a] {
			comps = append(comps, Component{Name: a, Attribute: true})
		}
	}
	seen := make(map[string]bool)
	for _, c := range n.children() {
		if !keep[c.name] && !seen[c.name] {
			seen[c.name] = true
			comps = append(comps, Component{Name: c.name})
		}
	}
	return sourcePartialLoss(e, w, comps, n.value)
}

// staffOf returns the staff number s, or 0 when it is absent.
func staffOf[T ~uint64](s *T) int {
	if s == nil || uint64(*s) > uint64(^uint(0)>>1) {
		return 0
	}
	return int(*s)
}

// attributes walks an attributes element (П-10, П-26, П-30).
func (mw *measureWalk) attributes(j int, a *gomusicxml.Attributes, at where) error {
	b := mw.ms.blk.sub()
	mw.attrIndex = j
	order := 0
	for _, c := range nodeOf(a).children() {
		e := Element{"attributes", c.name}
		w := at.withStaff(numberAttr(c.value))
		switch c.name {
		case "divisions":
			d, err := mw.im.cfg.exact.positive(a, "Divisions")
			if err != nil {
				return mw.placed(err, w)
			}
			mw.p.divisions, mw.p.hasDivisions = d, true
		case "key":
			key, _ := as[gomusicxml.Key](c.value)
			if err := mw.keyElement(b, key, w); err != nil {
				return err
			}
		case "time":
			t, _ := as[gomusicxml.Time](c.value)
			if err := mw.time(b, t, w); err != nil {
				return err
			}
		case "staves":
			if n, err := toInt(*a.Staves); err == nil && n > 0 {
				mw.staffCounts = append(mw.staffCounts, staffCount{mw.counter, n})
			}
		case "transpose":
			t, _ := as[gomusicxml.Transpose](c.value)
			if err := mw.transposeElement(b, t, w, order); err != nil {
				return err
			}
			order++
		case "staff-details":
			for _, sc := range (node{value: c.value}).children() {
				if sc.name == "staff-tuning" || sc.name == "capo" {
					b.add(sourceLoss(Element{"staff-details", sc.name}, w, 0, sc.value))
				}
			}
		case "measure-style":
			ms, _ := as[gomusicxml.MeasureStyle](c.value)
			mw.measureStyle(b, ms, w)
		default:
			mw.im.element(b, e, c.value, w)
		}
	}
	return nil
}

// measureStyle walks a measure-style element: its named children are
// reported, the rest is layout (П-24, П-25, П-28, П-30).
func (mw *measureWalk) measureStyle(b *block, ms *gomusicxml.MeasureStyle, w where) {
	for _, c := range nodeOf(ms).children() {
		e := Element{"measure-style", c.name}
		switch c.name {
		case "multiple-rest":
			mw.p.multis = append(mw.p.multis, &multiRest{
				ms: mw.ms, source: reflect.ValueOf(ms.MultipleRest), n: uint64(ms.MultipleRest.Value), staff: staffOf(ms.Number), blk: b.sub(), at: w,
			})
		case "measure-repeat", "beat-repeat":
			b.add(sourceLoss(e, w, 0, c.value))
		case "slash":
			b.add(sourceLoss(e, w, 0, c.value))
			on := ms.Slash.Type == gomusicxml.StartStopStart
			if ms.Number == nil {
				mw.p.validationSlashAll = on
				if !on {
					clear(mw.p.validationSlashStaves)
				}
			} else {
				mw.p.validationSlashStaves[staffOf(ms.Number)] = on
			}
		}
	}
}

// time walks a time element (П-10, П-11).
func (mw *measureWalk) time(b *block, t *gomusicxml.Time, w where) error {
	e := Element{"attributes", "time"}
	if t.SenzaMisura != nil {
		b.add(sourceLoss(e, w, 0, reflect.ValueOf(t)))
		return nil
	}
	m, err := meterOf(t)
	if err != nil {
		return mw.placed(err, w)
	}
	if t.Number != nil && *t.Number > 1 {
		declared := mw.p.current
		if mw.p.pending.IsSet() {
			declared = mw.p.pending
		}
		if !declared.IsSet() || !m.Equal(declared) {
			b.add(sourceLoss(e, w, 0, reflect.ValueOf(t)))
		} else {
			b.add(sourcePartialLoss(e, w, nil, reflect.ValueOf(t)))
		}
		return nil
	}
	var comps []Component
	if t.Symbol != nil {
		switch *t.Symbol {
		case gomusicxml.TimeSymbolCommon:
			if m.Equal(meter.FourFour()) {
				m = meter.CommonTime()
			} else {
				comps = append(comps, Component{Name: "symbol", Attribute: true})
			}
		case gomusicxml.TimeSymbolCut:
			if m.Equal(meter.TwoTwo()) {
				m = meter.CutTime()
			} else {
				comps = append(comps, Component{Name: "symbol", Attribute: true})
			}
		case gomusicxml.TimeSymbolNormal:
		default:
			comps = append(comps, Component{Name: "symbol", Attribute: true})
		}
	}
	if t.Interchangeable != nil {
		comps = append(comps, Component{Name: "interchangeable"})
	}
	if mw.counter.Sign() == 0 {
		mw.p.current = m
		mw.ms.meter = m
		mw.ms.mark = true
		mw.timeAt0 = true
		if r := sourcePartialLoss(e, w, comps, reflect.ValueOf(t)); r != nil {
			b.add(r)
		}
		return nil
	}
	if mw.ms.ordinal == len(mw.p.in.measures) {
		b.add(sourceLoss(e, w, ReasonNowhereToMove, reflect.ValueOf(t)))
		return nil
	}
	mw.p.pending = m
	tb := b.sub()
	tb.partial = sourcePartialLoss(e, w, comps, reflect.ValueOf(t))
	tb.convert(conversion(e, w, ConversionMeterMoved))
	return nil
}

// meterOf returns the meter of the beats and beat-type pairs of t
// (time-signature.var-4, var-5, var-9): an error of kind ErrNoMeter when they
// are not read as a meter, or ErrOutOfRange.
func meterOf(t *gomusicxml.Time) (meter.Meter, error) {
	var parts []meter.Meter
	var beats *string
	for _, c := range t.Content {
		switch {
		case c.Beats != nil:
			if beats != nil {
				return meter.Meter{}, refuse(ErrNoMeter, nil)
			}
			beats = c.Beats
		case c.BeatType != nil:
			if beats == nil {
				return meter.Meter{}, refuse(ErrNoMeter, nil)
			}
			m, err := pairMeter(*beats, *c.BeatType)
			if err != nil {
				return meter.Meter{}, err
			}
			parts = append(parts, m)
			beats = nil
		}
	}
	if beats != nil || len(parts) == 0 {
		return meter.Meter{}, refuse(ErrNoMeter, nil)
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	m, err := meter.NewSum(parts...)
	if err != nil {
		return meter.Meter{}, meterError(err)
	}
	return m, nil
}

// pairMeter returns the meter of one pair of beats and beat-type: a simple
// signature, or a compound numerator such as 3+2.
func pairMeter(beats, beatType string) (meter.Meter, error) {
	den, err := atoi(beatType)
	if err != nil {
		return meter.Meter{}, err
	}
	var addends []int
	for s := range strings.SplitSeq(beats, "+") {
		n, err := atoi(s)
		if err != nil {
			return meter.Meter{}, err
		}
		addends = append(addends, n)
	}
	var m meter.Meter
	if len(addends) == 1 {
		m, err = meter.New(addends[0], den)
	} else {
		m, err = meter.NewAdditive(addends, den)
	}
	if err != nil {
		return meter.Meter{}, meterError(err)
	}
	return m, nil
}

// atoi reads a number of a time signature.
func atoi(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		if errors.Is(err, strconv.ErrRange) {
			return 0, refuse(ErrOutOfRange, err)
		}
		return 0, refuse(ErrNoMeter, err)
	}
	return n, nil
}

// meterError returns the refusal for an error of meter: ErrOutOfRange for a
// range error, ErrNoMeter otherwise.
func meterError(err error) error {
	if outOfRange(err) {
		return refuse(ErrOutOfRange, err)
	}
	return refuse(ErrNoMeter, err)
}

// direction walks a direction element: a container whose children have the
// position of the counter plus its offset, its voice and its staff (П-31).
func (mw *measureWalk) direction(d *gomusicxml.Direction, at where) error {
	w := at.withVoice(d.Voice).withStaff(staffOf(d.Staff))
	if d.Offset != nil {
		if _, err := mw.im.cfg.exact.number(d.Offset, "Value"); err != nil {
			return mw.placed(err, w)
		}
	}
	read, err := mw.directionTempo(d, w)
	if err != nil {
		return err
	}
	w, err = mw.directionAt(d, w)
	if err != nil {
		return err
	}
	if err := read(); err != nil {
		return err
	}
	mw.im.container(mw.ms.blk, Element{ParentMeasure, "direction"}, reflect.ValueOf(d), w)
	mw.im.dirSound, mw.im.dirMarks = nil, nil
	return nil
}

// directionAt computes the direction's child position using its own offset.
// It is also the prerequisite of a direction sound's delayed tempo reading.
func (mw *measureWalk) directionAt(d *gomusicxml.Direction, w where) (where, error) {
	if d.Offset == nil {
		return w, nil
	}
	off, err := mw.im.cfg.exact.number(d.Offset, "Value")
	if err != nil {
		return w, mw.placed(err, w)
	}
	if !mw.p.hasDivisions {
		return w, nil
	}
	den, err := mw.p.divisions.MulInt(4)
	if err != nil {
		return w, mw.placed(err, w)
	}
	shift, err := off.Div(den)
	if err != nil {
		return w, mw.placed(err, w)
	}
	pos, err := w.pos.Add(shift)
	if err != nil {
		return w, mw.placed(err, w)
	}
	if pos.Sign() < 0 {
		pos = fraction.Zero()
	}
	w.pos = pos
	return w, nil
}

// noteKind is the kind of a note of the file (П-19).
type noteKind uint8

const (
	kindGrace noteKind = iota + 1
	kindCue
	kindUnpitched
	kindRest
	kindPitch
)

// kindOf returns the kind of the note n by the first matching sign.
func (mw *measureWalk) kindOf(n *gomusicxml.Note) noteKind {
	switch {
	case n.Grace != nil:
		return kindGrace
	case payloadCount(n) > 1:
		return kindUnpitched
	case n.Cue != nil:
		return kindCue
	case n.Unpitched != nil:
		return kindUnpitched
	case n.Rest != nil:
		return kindRest
	default:
		return kindPitch
	}
}

// previouslyFiltered identifies only the former pitch-validation boundary.
// Source slash interpretation belongs exclusively to the notation snapshot.
func (mw *measureWalk) previouslyFiltered(n *gomusicxml.Note) bool {
	return mw.p.validationSlashAll || mw.p.validationSlashStaves[max(1, staffOf(n.Staff))]
}

// note walks a note element (П-15…П-25б11).
func (mw *measureWalk) note(j int, n *gomusicxml.Note) error {
	p := mw.p
	at := mw.at().withVoice(n.Voice).withStaff(staffOf(n.Staff))
	if n.Voice == nil && n.Grace == nil {
		p.unvoiced++
	}
	chord := n.Chord != nil
	kind := mw.kindOf(n)
	var main *mainNote
	if !chord && kind != kindGrace {
		main = mw.bind(j, n.Voice, kind == kindPitch)
	}
	if n.Pitch == nil && n.Rest == nil && n.Unpitched == nil {
		return mw.refuse(ErrInconsistent, nil, at)
	}
	head := mw.head
	if chord {
		if head == nil {
			return mw.refuse(ErrInconsistent, nil, at)
		}
		at.pos = head.start
	}
	if kind == kindGrace {
		mw.graceNote(j, n, at, chord)
		return nil
	}

	optional := mw.previouslyFiltered(n) || (chord && head.ev != nil && head.ev.optionalPitch)
	pitchUnavailable := false
	var written writtenPitch
	var micro bool
	if kind == kindPitch && (!chord || (head.ev != nil && !head.ev.rest)) {
		wp, m, err := mw.readPitch(n.Pitch, at)
		if err != nil {
			if !optional {
				return err
			}
			pitchUnavailable = true
		} else {
			written, micro = wp, m
		}

	}
	noteStaff := staffOf(n.Staff)
	if noteStaff == 0 {
		noteStaff = 1
	}
	mw.noteStaves = max(mw.noteStaves, noteStaff)
	if n.Duration == nil {
		return mw.refuse(ErrInconsistent, nil, at)
	}
	length, err := mw.length(n, "Duration", at)
	if err != nil {
		return err
	}
	mw.checkedLength = length
	end, err := at.pos.Add(length)
	if err != nil {
		return mw.placed(err, at)
	}

	elem := Element{ParentMeasure, "note"}
	if pitchUnavailable {
		mw.ms.blk.add(sourceLoss(elem, at, 0, reflect.ValueOf(n)))
		key := mw.voiceOf(n, head, chord, at.pos, end)
		p.sourceVoices = append(p.sourceVoices, sourceVoiceAssignment{source: noteAddress{mw.ms.ordinal, j}, voice: key})
		if !chord {
			shell := &evt{optionalPitch: true, index: j, start: at.pos, length: length, stop: end, voice: key, at: at, gap: fraction.Zero(), ms: mw.ms, note: n, blk: mw.ms.blk.sub(), chord: true}
			mw.head = &noteHead{start: at.pos, length: length, voice: key, ev: shell}
			mw.ms.others = append(mw.ms.others, span{start: at.pos, end: end, voice: key, index: j})
			return mw.advance(length, at)
		}
		return nil
	}
	switch kind {
	case kindCue, kindUnpitched:
		mw.ms.blk.add(sourceLoss(elem, at, 0, reflect.ValueOf(n)))
		key := mw.voiceOf(n, head, chord, at.pos, end)
		p.sourceVoices = append(p.sourceVoices, sourceVoiceAssignment{source: noteAddress{mw.ms.ordinal, j}, voice: key})
		if main != nil {
			main.key = key
		}
		mw.ms.others = append(mw.ms.others, span{start: at.pos, end: end, voice: key, index: j})
		if !chord {
			h := &noteHead{start: at.pos, length: length, voice: key}
			if kind == kindUnpitched && payloadCount(n) == 1 && n.Cue == nil {
				h.ev = &evt{optionalPitch: true, index: j, start: at.pos, length: length, stop: end, voice: key, at: at, gap: fraction.Zero(), ms: mw.ms, note: n, blk: mw.ms.blk.sub(), chord: true}
			}
			mw.head = h
			return mw.advance(length, at)
		}
		return nil
	}

	if chord && (kind == kindRest || head.grace != nil || head.ev == nil || head.ev.rest || n.Cue != head.ev.note.Cue || length.Greater(head.length)) {
		mw.ms.blk.add(sourceLoss(elem, at, ReasonNoChordFirstNote, reflect.ValueOf(n)))
		return nil
	}
	if chord && (kind == kindPitch || head.ev == nil || head.ev.rest) {
		if head.ev == nil || head.ev.rest {
			mw.ms.blk.add(sourceLoss(elem, at, ReasonNoChordFirstNote, reflect.ValueOf(n)))
			return nil
		}
		ev := head.ev
		if len(ev.notes) == 0 {
			mw.ms.events = append(mw.ms.events, ev)
		}
		ev.chord = true
		ev.lengths = append(ev.lengths, length)
		ev.sources = append(ev.sources, noteAddress{mw.ms.ordinal, j})
		ev.notes = append(ev.notes, note.Note{})
		ev.ties = append(ev.ties, noteTies{})
		slot := len(ev.notes) - 1
		mw.pending = append(mw.pending, pendingPitch{
			ev: ev, slot: slot, written: written, staff: noteStaff, at: at, index: j, optional: optional, source: n, micro: micro,
		})
		if n.Voice == nil && ev.voice.layer > 0 {
			mw.place(ev.voice.layer, end)
		}
		blk := mw.ms.blk.sub()
		mw.noteBlock(blk, n, at)

		p.sourceVoices = append(p.sourceVoices, sourceVoiceAssignment{source: noteAddress{mw.ms.ordinal, j}, voice: ev.voice})
		if optional {
			mw.pending[len(mw.pending)-1].blk = blk
		} else {
			mw.noteChildren(blk, n, at, ev, slot, micro)
		}
		return nil
	}

	key := mw.voiceOf(n, head, chord, at.pos, end)
	p.sourceVoices = append(p.sourceVoices, sourceVoiceAssignment{source: noteAddress{mw.ms.ordinal, j}, voice: key})
	if main != nil {
		main.key = key
	}
	ev := &evt{
		optionalPitch: optional,
		index:         j, start: at.pos, length: length, stop: end, rest: kind == kindRest,
		voice: key, at: at, gap: fraction.Zero(), ms: mw.ms,
	}
	if kind == kindPitch {
		ev.lengths = []fraction.Fraction{length}
		ev.notes = []note.Note{{}}
		mw.pending = append(mw.pending, pendingPitch{
			ev: ev, slot: 0, written: written, staff: noteStaff, at: at, index: j, optional: optional, source: n, micro: micro,
		})
	} else {
		ev.measureRest = isYes(n.Rest.Measure)
	}
	ev.ties = []noteTies{{}}
	ev.sources = []noteAddress{{mw.ms.ordinal, j}}
	ev.note = n
	if !ev.measureRest {
		// The form of a measure rest is decided after the walk of the
		// measure (measureRests).
		if err := mw.form(ev, n, at); err != nil && !optional {
			return err
		}
		ev.mismatch = !ev.hasWritten && n.Type != nil && !hasDoubleTremolo(n)
	}
	ev.blk = mw.ms.blk.sub()
	mw.noteBlock(ev.blk, n, at)
	if hasDoubleTremolo(n) {
		ev.blk.convert(conversion(elem, at, ConversionTremoloValue))
	}
	if optional && kind == kindPitch {
		mw.pending[len(mw.pending)-1].blk = ev.blk
	} else {
		mw.noteChildren(ev.blk, n, at, ev, 0, micro)
	}
	mw.ms.events = append(mw.ms.events, ev)
	if !chord {
		mw.head = &noteHead{start: at.pos, length: length, ev: ev, voice: key}
		return mw.advance(length, at)
	}
	return nil
}

// noteBlock sets the loss of parts of the note n in blk and its conversion of
// a hidden note (П-21, П-24).
func (mw *measureWalk) noteBlock(blk *block, n *gomusicxml.Note, at where) {
	elem := Element{ParentMeasure, "note"}
	var comps []Component
	for _, a := range nodeOf(n).attrs() {
		if noteLostAttrs[a] {
			comps = append(comps, Component{Name: a, Attribute: true})
		}
	}
	blk.partial = sourcePartialLoss(elem, at, comps, reflect.ValueOf(n))
	if n.Rest == nil && n.PrintObject != nil && *n.PrintObject == gomusicxml.YesNoNo {
		blk.convert(conversion(elem, at, ConversionHiddenNote))
	}
}

// noteChildren adds the entries of the children of the note n, the note slot
// of the event ev, to blk (П-20…П-25б10, П-29…П-31).
func (mw *measureWalk) noteChildren(blk *block, n *gomusicxml.Note, at where, ev *evt, slot int, micro bool) {
	for _, c := range nodeOf(n).children() {
		e := Element{"note", c.name}
		switch c.name {
		case "pitch":
			pb := blk.sub()
			if micro {
				pb.convert(conversion(e, at, ConversionMicrotoneCents))
			}
		case "rest":
			rb := blk.sub()
			if ev.restBlk == nil && ev.rest {
				ev.restBlk = rb
			}
			if n.PrintObject != nil && *n.PrintObject == gomusicxml.YesNoNo {
				rb.convert(conversion(e, at, ConversionHiddenRest))
			}
		case "grace":
			var comps []Component
			for _, a := range nodeOf(n.Grace).attrs() {
				if a == "slash" && !isYes(n.Grace.Slash) {
					continue
				}
				comps = append(comps, Component{Name: a, Attribute: true})
			}
			if r := sourcePartialLoss(e, at, comps, c.value); r != nil {
				blk.add(r)
			}
		case "duration":
			if ev.grace {
				blk.add(sourceLoss(e, at, 0, c.value))
			}
		case "chord", "voice", "type", "dot", "staff", "cue", "unpitched":
		case "time-modification":
			blk.add(transferredParts(e, at, nodeOf(n.TimeModification), "actual-notes", "normal-notes"))
		case "tie":
			t, _ := as[gomusicxml.Tie](c.value)
			mw.tie(blk, t, at, ev, slot)
		case "accidental":
			acc := n.Accidental
			if acc.Cautionary != nil || acc.Editorial != nil || acc.Parentheses != nil || acc.Bracket != nil {
				blk.add(sourceLoss(e, at, 0, c.value))
			}
		case "notations":
			nt, _ := as[gomusicxml.Notations](c.value)
			mw.notations(blk, nt, at, ev, slot)
		default:
			mw.im.element(blk, e, c.value, at)
		}
	}
}

// voiceOf returns the voice of a note from start to end: its voice value, or
// a layer of notes without a voice value (П-17).
func (mw *measureWalk) voiceOf(n *gomusicxml.Note, head *noteHead, chord bool, start, end fraction.Fraction) voiceKey {
	if n.Voice != nil {
		return voiceKey{value: *n.Voice}
	}
	if chord && head != nil && head.voice.layer > 0 {
		mw.place(head.voice.layer, end)
		return head.voice
	}
	for l := 1; l <= mw.p.layers; l++ {
		last, ok := mw.ms.layerEnd[l]
		if !ok || start.GreaterOrEqual(last) {
			mw.place(l, end)
			return voiceKey{layer: l}
		}
	}
	mw.p.layers++
	mw.place(mw.p.layers, end)
	return voiceKey{layer: mw.p.layers}
}

// place records a note that ends at end in the layer l of the measure.
func (mw *measureWalk) place(l int, end fraction.Fraction) {
	if prev, ok := mw.ms.layerEnd[l]; !ok || end.Greater(prev) {
		mw.ms.layerEnd[l] = end
	}
}

// hasDoubleTremolo reports whether the note n has a tremolo of the type start
// or stop: a note of a double tremolo (tuplet.var-24).
func hasDoubleTremolo(n *gomusicxml.Note) bool {
	for i := range n.Notations {
		for _, nc := range n.Notations[i].Content {
			if nc.Ornaments == nil {
				continue
			}
			for _, oc := range nc.Ornaments.Content {
				if oc.Tremolo != nil && oc.Tremolo.Type != nil &&
					(*oc.Tremolo.Type == gomusicxml.TremoloTypeStart || *oc.Tremolo.Type == gomusicxml.TremoloTypeStop) {
					return true
				}
			}
		}
	}
	return false
}

// noteBases are the bases of the values of type (musicxml.var-4).
var noteBases = map[gomusicxml.NoteTypeValue]duration.Base{
	gomusicxml.NoteTypeValueMaxima:  duration.Maxima,
	gomusicxml.NoteTypeValueLong:    duration.Longa,
	gomusicxml.NoteTypeValueBreve:   duration.Breve,
	gomusicxml.NoteTypeValueWhole:   duration.Whole,
	gomusicxml.NoteTypeValueHalf:    duration.Half,
	gomusicxml.NoteTypeValueQuarter: duration.Quarter,
	gomusicxml.NoteTypeValueEighth:  duration.Eighth,
	gomusicxml.NoteTypeValue16th:    duration.Sixteenth,
	gomusicxml.NoteTypeValue32nd:    duration.ThirtySecond,
	gomusicxml.NoteTypeValue64th:    duration.SixtyFourth,
	gomusicxml.NoteTypeValue128th:   duration.HundredTwentyEighth,
	gomusicxml.NoteTypeValue256th:   duration.TwoHundredFiftySixth,
	gomusicxml.NoteTypeValue512th:   duration.FiveHundredTwelfth,
	gomusicxml.NoteTypeValue1024th:  duration.ThousandTwentyFourth,
}

// form sets the written value of the event ev of the note n when it equals the
// length of the event (П-20).
func (mw *measureWalk) form(ev *evt, n *gomusicxml.Note, at where) error {
	if n.Type == nil || hasDoubleTremolo(n) {
		return nil
	}
	base, ok := noteBases[n.Type.Value]
	if !ok {
		return nil
	}
	var chain []tuplet.Tuplet
	if tm := n.TimeModification; tm != nil {
		actual, err := toInt(tm.ActualNotes)
		if err != nil {
			return mw.placed(err, at)
		}
		normal, err := toInt(tm.NormalNotes)
		if err != nil {
			return mw.placed(err, at)
		}
		t, err := tuplet.New(actual, normal)
		if err != nil {
			return mw.placed(err, at)
		}
		chain = append(chain, t)
	}
	w, err := duration.NewWritten(base, len(n.Dot), chain...)
	if err != nil {
		return mw.placed(err, at)
	}
	wd, err := w.Duration()
	if err != nil {
		return mw.placed(err, at)
	}
	value, err := wd.Fraction()
	if err != nil {
		return mw.placed(err, at)
	}
	if value.Equal(ev.length) {
		ev.written, ev.hasWritten = w, true
	}
	return nil
}

// letters are the letters of the values of step.
var letters = map[gomusicxml.Step]letter.Letter{
	gomusicxml.StepC: letter.C,
	gomusicxml.StepD: letter.D,
	gomusicxml.StepE: letter.E,
	gomusicxml.StepF: letter.F,
	gomusicxml.StepG: letter.G,
	gomusicxml.StepA: letter.A,
	gomusicxml.StepB: letter.B,
}

// writtenPitch is the written pitch of a note: its letter, its alteration as
// an exact fraction (П-33) and its octave. The note is built after the walk of
// the measure, when the transposition in effect is known (КР-MX-26б).
type writtenPitch struct {
	letter letter.Letter
	alter  fraction.Fraction
	octave int64
}

// readPitch reads the written pitch of the pitch element pe, and whether a
// fractional alter becomes a cent offset (П-21).
func (mw *measureWalk) readPitch(pe *gomusicxml.Pitch, at where) (writtenPitch, bool, error) {
	a := fraction.Zero()
	if pe.Alter != nil {
		v, err := mw.im.cfg.exact.number(pe, "Alter")
		if err != nil {
			return writtenPitch{}, false, mw.placed(err, at)
		}
		a = v
	}
	micro := mw.im.cfg.microtones != MicrotonesAlteration && !a.IsInteger()
	return writtenPitch{letter: letters[pe.Step], alter: a, octave: int64(pe.Octave)}, micro, nil
}

// buildPitch returns the note of the written pitch wp bound to the instrument
// of the part: under the transposition tr, when it is not nil, the sounding
// note (П-21, П-26б, П-26ж, 12.5, 12.5а). The note that goes to the part is
// checked against the settings of the instrument.
func (mw *measureWalk) buildPitch(wp writtenPitch, tr *transposition, at where) (note.Note, error) {
	l, a, octave := wp.letter, wp.alter, big.NewInt(wp.octave)
	shift := 0
	if tr != nil && l.IsValid() {
		i := l.Ordinal()
		l, shift = tr.letters[i], tr.shifts[i]
		octave.Add(octave, tr.octaves[i])
	}
	if !octave.IsInt64() || octave.Int64() < math.MinInt || octave.Int64() > math.MaxInt {
		return note.Note{}, mw.refuse(ErrOutOfRange, nil, at)
	}
	var alt alteration.Alteration
	c := cents.Zero()
	var err error
	if mw.im.cfg.microtones == MicrotonesAlteration {
		sum, serr := a.AddInt(shift)
		if serr != nil {
			return note.Note{}, mw.placed(serr, at)
		}
		num, den, ferr := fractionInts(sum)
		if ferr != nil {
			return note.Note{}, mw.placed(ferr, at)
		}
		alt, err = alteration.FromFraction(num, den)
	} else {
		whole, rest, serr := a.SplitFloor()
		if serr != nil {
			return note.Note{}, mw.placed(serr, at)
		}
		if a.Sign() < 0 && rest.Sign() != 0 {
			whole++
			rest = rest.MustSub(fraction.One())
		}
		if whole > math.MaxInt-2 || whole < math.MinInt+2 {
			return note.Note{}, mw.refuse(ErrOutOfRange, nil, at)
		}
		alt, err = alteration.FromInt(whole + shift)
		if err == nil && rest.Sign() != 0 {
			hundredths, merr := rest.MulInt(100)
			if merr != nil {
				return note.Note{}, mw.placed(merr, at)
			}
			rat, _ := hundredths.BigRat()
			c, err = cents.FromComposition(rat.Num(), rat.Denom())
		}
	}
	if err != nil {
		return note.Note{}, mw.placed(err, at)
	}
	name, err := spelling.New(l, alt)
	if err != nil {
		return note.Note{}, mw.placed(err, at)
	}
	inst := mw.p.inst
	nt, err := note.FromWrittenASPN(inst, name, int(octave.Int64()), c)
	if err != nil {
		if errors.Is(err, note.ErrInadmissible) {
			return note.Note{}, mw.refuse(ErrNoteNotAdmitted, err, at)
		}
		return note.Note{}, mw.placed(err, at)
	}
	pt, err := nt.Pitch()
	if err != nil {
		return note.Note{}, mw.placed(err, at)
	}
	set := inst.Settings()
	ok, err := set.ExpressesPitch(pt)
	if err != nil {
		return note.Note{}, mw.placed(err, at)
	}
	if !ok {
		_, ferr := set.FormatPitch(pt)
		return note.Note{}, mw.refuse(ErrNoteNotAdmitted, ferr, at)
	}
	return nt, nil
}

// pendingPitch is a note of an event whose pitch is built after the walk of
// the measure.
type pendingPitch struct {
	optional bool
	source   *gomusicxml.Note
	blk      *block
	micro    bool
	ev       *evt
	slot     int // the index of the note in ev.notes
	written  writtenPitch
	staff    int
	at       where
	index    int
}

// pitches builds the notes of the measure under the transpositions in effect
// (12.5а) and returns the refusal with the smallest key, or nil. Only the
// notes that go to the part are built (П-26б).
func (mw *measureWalk) pitches() *overlap {
	sortTransposes(mw.transposes)
	var best *overlap
	for _, pp := range mw.pending {
		var tr *transposition
		if mw.im.cfg.pitchMode == PitchSounding {
			table := transpositionAt(mw.startTranspose, mw.transposes, pp.at.pos, pp.staff)
			if !table.identity(pp.written.letter, true) {
				if pp.ev.nonIdentity == nil {
					pp.ev.nonIdentity = make(map[int]bool)
				}
				pp.ev.nonIdentity[pp.slot] = true
			}
			if mw.p.pitches == PitchSounding {
				tr = table
			}
		}
		nt, err := mw.buildPitch(pp.written, tr, pp.at)
		if err != nil {
			if pp.optional {
				if pp.ev.rejected == nil {
					pp.ev.rejected = make(map[int]bool)
				}
				pp.ev.rejected[pp.slot] = true
				pp.blk.partial = nil
				pp.blk.add(sourceLoss(Element{ParentMeasure, "note"}, pp.at, 0, reflect.ValueOf(pp.source)))
				continue
			}
			if best == nil || pp.index < best.index {
				best = &overlap{index: pp.index, err: err}
			}
			continue
		}
		pp.ev.notes[pp.slot] = nt
		if pp.optional {
			mw.noteChildren(pp.blk, pp.source, pp.at, pp.ev, pp.slot, pp.micro)
		}
	}
	for _, ev := range mw.ms.events {
		if len(ev.rejected) == 0 || ev.grace {
			continue
		}
		var ns []note.Note
		var lengths []fraction.Fraction
		var sources []noteAddress
		var ties []noteTies
		frames := make(map[int]bool)
		for i, n := range ev.notes {
			if ev.rejected[i] {
				for _, r := range ev.ties[i].starts {
					r.fill(false, ReasonNoNextNote)
				}
				for _, r := range ev.ties[i].stops {
					r.fill(false, ReasonTieWithoutStart)
				}
				continue
			}
			if ev.nonIdentity[i] {
				frames[len(ns)] = true
			}
			ns = append(ns, n)
			lengths = append(lengths, ev.lengths[i])
			sources = append(sources, ev.sources[i])
			ties = append(ties, ev.ties[i])
		}
		ev.notes, ev.lengths, ev.sources, ev.ties, ev.nonIdentity = ns, lengths, sources, ties, frames
		if len(sources) > 0 && sources[0].index != ev.index {
			ev.chord = true
		}
		if len(ns) == 0 {
			mw.ms.others = append(mw.ms.others, span{start: ev.start, end: ev.stop, voice: ev.voice, index: ev.index})
		}
	}
	mw.ms.events = slices.DeleteFunc(mw.ms.events, func(ev *evt) bool { return ev.optionalPitch && !ev.rest && len(ev.notes) == 0 })
	return best
}

// overlap is a refusal of overlapping events with its key.
type overlap struct {
	index int
	err   error
}

// overlaps returns the refusal of the overlap of events of a voice of the file
// whose later event comes first in the document (Е-7, П-34), or nil. The
// events of a voice are taken by start and, at an equal start, in document
// order; an event that starts before the end of the previous event in that
// order overlaps it and is the later event of the pair. Every such pair of
// every voice of the measure is considered, and the later event with the
// smallest index in the document is refused.
func (mw *measureWalk) overlaps() *overlap {
	var best *overlap
	for _, evs := range mw.byVoice() {
		if evs[0].voice.layer > 0 {
			continue
		}
		var main []*evt
		for _, ev := range evs {
			if !ev.grace {
				main = append(main, ev)
			}
		}
		for k := 1; k < len(main); k++ {
			ev := main[k]
			if ev.start.Less(main[k-1].end()) && (best == nil || ev.index < best.index) {
				best = &overlap{index: ev.index, err: mw.refuse(ErrVoiceOverlap, nil, ev.at)}
			}
		}
	}
	return best
}

// measureRests decides the form of every measure rest of the measure, when
// all events of its voice are known (П-18, П-20, П-23). A measure rest that is
// the only event of its voice and starts at the start of the bar is a rest of
// the whole bar: its type and dots are not used. Any other measure rest, in
// particular one after a gap, which becomes a rest too, is an ordinary rest
// with the written value of its type when that agrees with its duration. It
// returns the refusal of building a written value with the smallest key, or
// nil.
func (mw *measureWalk) measureRests(deferred map[voiceKey]bool) *overlap {
	var best *overlap
	for key, evs := range mw.byVoice() {
		for _, ev := range evs {
			if !ev.measureRest {
				continue
			}
			if deferred[key] {
				// A grace note before the barline in this voice decides
				// it after the lengths of the measures (Т-б1).
				ev.deferRest = true
				continue
			}
			if err := mw.restForm(ev, len(evs)); err != nil && (best == nil || ev.index < best.index) {
				best = &overlap{index: ev.index, err: err}
			}
		}
	}
	return best
}

// restForm decides the measure rest ev, one of count events of its voice in
// the measure, counting transferred grace notes (П-23, П-25б4).
func (mw *measureWalk) restForm(ev *evt, count int) error {
	if count == 1 && ev.start.Sign() == 0 {
		ev.fullMeasure = true
		return nil
	}
	if err := mw.form(ev, ev.note, ev.at); err != nil {
		return err
	}
	ev.mismatch = !ev.hasWritten && ev.note.Type != nil && !hasDoubleTremolo(ev.note)
	return nil
}

// byVoice returns the events of the measure by voice, each by start and, at
// an equal start, in document order.
func (mw *measureWalk) byVoice() map[voiceKey][]*evt {
	out := make(map[voiceKey][]*evt)
	for _, ev := range mw.ms.events {
		out[ev.voice] = append(out[ev.voice], ev)
	}
	for _, evs := range out {
		slices.SortStableFunc(evs, func(a, b *evt) int {
			if c := a.start.Compare(b.start); c != 0 {
				return c
			}
			return cmp.Compare(a.index, b.index)
		})
	}
	return out
}

// finish completes a measure that the walk accepted: full-measure rests,
// gaps and the first appearances of the voices (П-16…П-18, П-23).
func (mw *measureWalk) finish() {
	ms := mw.ms
	for key, evs := range mw.byVoice() {
		prev := fraction.Zero()
		for _, ev := range evs {
			if ev.measureRest && !ev.fullMeasure && ev.restBlk != nil {
				ev.restBlk.convert(conversion(Element{"note", "rest"}, ev.at, ConversionMeasureRest))
			}
			if ev.mismatch && !ev.fullMeasure {
				ev.blk.convert(conversion(Element{ParentMeasure, "note"}, ev.at, ConversionWrittenMismatch))
			}
			if ev.start.Greater(prev) {
				ev.gap = ev.start.MustSub(prev)
				w := ev.at
				w.pos = prev
				ev.blk.convert(conversion(Element{ParentMeasure, "note"}, w, ConversionGapRest))
				for _, o := range ms.others {
					if o.voice == key && o.start.GreaterOrEqual(prev) && o.start.Less(ev.start) {
						mw.appear(key, o.index)
					}
				}
			}
			mw.appear(key, ev.index)
			if e := ev.end(); e.Greater(prev) {
				prev = e
			}
		}
		if key.layer > 0 {
			mw.p.usedLayers[key.layer] = true
		}
	}
}

// appear records an appearance of the voice key at the element index.
func (mw *measureWalk) appear(key voiceKey, index int) {
	if key.layer > 0 {
		return
	}
	a := appearance{measure: mw.ms.ordinal, index: index}
	if old, ok := mw.p.first[key.value]; !ok || a.less(old) {
		mw.p.first[key.value] = a
	}
}

// element adds the entries of the element e with the value v at w to parent,
// by the first matching case of П-31.
func (im *importer) element(parent *block, e Element, v reflect.Value, w where) {
	switch e {
	case Element{"notations", "tuplet"}:
		if t, ok := as[gomusicxml.Tuplet](v); ok && t.Number != nil && *t.Number > 1 {
			parent.add(sourceLoss(e, w, 0, v))
		}
		return
	case Element{"direction-type", "metronome"}:
		if m, ok := as[gomusicxml.Metronome](v); ok {
			im.metronome(parent, m, w)
		}
		return
	case Element{"direction", "offset"}, Element{"direction", "voice"}, Element{"direction", "staff"}:
		return
	case Element{"direction", "sound"}:
		if s, ok := as[gomusicxml.Sound](v); ok {
			im.directionSound(parent, s, w)
		}
		return
	}
	if layoutElements[e] {
		return
	}
	if containers[e] {
		im.container(parent, e, v, w)
		return
	}
	im.structuralLoss(parent, e, v, w)
}

// container adds the block of the container e with the value v at w to parent
// (П-31, case 3).
func (im *importer) container(parent *block, e Element, v reflect.Value, w where) {
	b := parent.sub()
	n := node{value: v}
	var comps []Component
	for _, a := range n.attrs() {
		if layoutAttrs[a] || notationAddressAttr(e.Parent, e.Name, a) || (e.Name == "barline" && a == "location") {
			continue
		}
		comps = append(comps, Component{Name: a, Attribute: true})
	}
	b.partial = sourcePartialLoss(e, w, comps, v)
	for _, c := range n.children() {
		im.element(b, Element{e.Name, c.name}, c.value, w)
	}
}

// as returns the structure of the type T held by v: a pointer to it or an
// addressable value of it.
func as[T any](v reflect.Value) (*T, bool) {
	if !v.IsValid() {
		return nil, false
	}
	if v.Kind() == reflect.Pointer {
		t, ok := v.Interface().(*T)
		return t, ok && t != nil
	}
	if v.CanAddr() {
		t, ok := v.Addr().Interface().(*T)
		return t, ok
	}
	t, ok := v.Interface().(T)
	return &t, ok
}

// numberAttr returns the staff number in the number attribute of an element of
// attributes, or 0 when it has none.
func numberAttr(v reflect.Value) int {
	s := node{value: v}.elem()
	if !s.IsValid() {
		return 0
	}
	f := s.FieldByName("Number")
	if !f.IsValid() {
		return 0
	}
	if n, ok := f.Interface().(*gomusicxml.StaffNumber); ok {
		return staffOf(n)
	}
	return 0
}
