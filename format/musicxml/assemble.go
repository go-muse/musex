package musicxml

import (
	"cmp"
	"errors"
	"slices"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/track"
)

// Assembling (stage 5): the lengths of the measures of all parts (П-12), the
// grid of each part (П-13), its voices and the cells of its track (П-16…П-18),
// then the report and the result.

// lengthGroup is the measures of all parts with one ordinal and one nominal
// length, which get one length (П-12).
type lengthGroup struct {
	nominal  fraction.Fraction
	implicit bool
	content  fraction.Fraction
	members  []*measureState
}

// lengths sets the nominal length and the length of every measure of every
// part.
func (im *importer) lengths() error {
	groups := make(map[int][]*lengthGroup)
	for _, p := range im.parts {
		for _, ms := range p.measures {
			d, err := ms.meter.Duration()
			if err != nil {
				return withPart(fromMusex(err), p)
			}
			nominal, err := d.Fraction()
			if err != nil {
				return withPart(fromMusex(err), p)
			}
			ms.nominal = nominal
			var g *lengthGroup
			for _, x := range groups[ms.ordinal] {
				if x.nominal.Equal(nominal) {
					g = x
					break
				}
			}
			if g == nil {
				g = &lengthGroup{nominal: nominal, content: fraction.Zero()}
				groups[ms.ordinal] = append(groups[ms.ordinal], g)
			}
			g.implicit = g.implicit || ms.in.implicit
			if ms.content.Greater(g.content) {
				g.content = ms.content
			}
			g.members = append(g.members, ms)
		}
	}
	for _, gs := range groups {
		for _, g := range gs {
			length := g.content
			switch {
			case g.implicit:
				if length.Sign() == 0 {
					length = g.nominal
				}
			case g.nominal.Greater(length):
				length = g.nominal
			}
			for _, ms := range g.members {
				ms.length = length
			}
		}
	}
	return nil
}

// withPart returns e with the place of the part p when it has no place.
func withPart(e *Error, p *partState) *Error {
	if !e.Place.IsSet() {
		e.Place = partPlace(p.id, p.in.ordinal)
	}
	return e
}

// grid returns the grid of the part p and sets the bars of its measures
// (П-13, 12.6).
func (p *partState) grid() (measure.Grid, error) {
	ms := p.measures
	first := ms[0]
	g, err := measure.New(first.meter)
	if err != nil {
		return measure.Grid{}, withPart(fromMusex(err), p)
	}
	short, pickup := p.bars()
	if pickup {
		d, err := duration.FromFraction(first.length)
		if err == nil {
			g, err = g.WithPickup(d)
		}
		if err != nil {
			return measure.Grid{}, p.barError(err, first)
		}
	}
	for _, m := range ms {
		if m.bar >= 2 && m.mark {
			if g, err = g.WithMark(m.bar, m.meter); err != nil {
				return measure.Grid{}, p.barError(err, m)
			}
		}
	}
	for _, m := range ms {
		if m.bar == 0 || m.length.Equal(m.nominal) {
			continue
		}
		align := measure.AlignStart
		if m.bar == 1 && short && !pickup {
			align = measure.AlignEnd
		}
		d, err := duration.FromFraction(m.length)
		if err == nil {
			g, err = g.WithLength(m.bar, d, align)
		}
		if err != nil {
			return measure.Grid{}, p.barError(err, m)
		}
	}
	bars := len(ms)
	if pickup {
		bars--
	}
	if g, err = g.WithBarCount(bars); err != nil {
		return measure.Grid{}, withPart(fromMusex(err), p)
	}
	return g, nil
}

// bars sets the bars of the measures of p and reports whether the first
// measure is short and whether it is a pickup (П-13).
func (p *partState) bars() (short, pickup bool) {
	ms := p.measures
	first := ms[0]
	short = first.length.Less(first.nominal)
	pickup = short && len(ms) > 1 && ms[1].meter.Equal(first.meter)
	for i, m := range ms {
		m.bar = i + 1
		if pickup {
			m.bar = i
		}
	}
	return short, pickup
}

// decideBars makes the decisions of the measures of p that need the lengths
// of the measures (12.6, 12.7) and returns the first refusal of the row: by
// measure, group 1 — the length and the start of the measure, for the last
// measure also the end of the part; group 2 — the grace notes before its
// barline and the measure rests decided by them, in document order. Then it
// completes every measure: gaps, conversions and the first appearances of the
// voices.
func (p *partState) decideBars() error {
	p.bars()
	start := fraction.Zero()
	var startErr error // the start of the next measure is out of range
	for i, m := range p.measures {
		// Group 1 of the measure: its start, its length and, for the last
		// measure, the end of the part.
		if startErr != nil {
			return p.barError(startErr, m)
		}
		if _, err := duration.PositionFromFraction(start); err != nil {
			return p.barError(err, m)
		}
		m.start = start
		if _, err := duration.FromFraction(m.length); err != nil {
			return p.barError(err, m)
		}
		next, err := start.Add(m.length)
		if i+1 == len(p.measures) {
			if err == nil {
				_, err = duration.PositionFromFraction(next)
			}
			if err != nil {
				return p.barError(err, m)
			}
		} else {
			startErr = err
			start = next
		}
		// Group 2: the grace notes before its barline.
		if err := p.barlineGraces(m); err != nil {
			return err
		}
	}
	for _, m := range p.measures {
		m.walk.finish()
	}
	return nil
}

// barlineGraces decides the grace notes before the barline of the measure m
// and the measure rests whose form depends on them (П-25б3, П-25б11, Т-б1),
// and returns the first refusal in document order.
func (p *partState) barlineGraces(m *measureState) error {
	type keyed struct {
		index int
		err   error
	}
	var found []keyed
	for _, g := range p.barGraces {
		if g.mw.ms != m || g.decided {
			continue
		}
		if !g.main.pitched || g.main.pos.Sign() != 0 || !g.pos.Equal(m.length) {
			g.fail(ReasonNoNextNote)
			continue
		}
		if err := g.transfer(); err != nil {
			found = append(found, keyed{g.notes[0].index, err})
		}
	}
	count := make(map[voiceKey]int)
	for _, ev := range m.events {
		count[ev.voice]++
	}
	for _, ev := range m.events {
		if !ev.deferRest {
			continue
		}
		if err := m.walk.restForm(ev, count[ev.voice]); err != nil {
			found = append(found, keyed{ev.index, err})
		}
	}
	if len(found) == 0 {
		return nil
	}
	err := slices.MinFunc(found, func(a, b keyed) int { return cmp.Compare(a.index, b.index) }).err
	if e, ok := errors.AsType[*Error](err); ok && e.Place.Level == LevelMeasure {
		// The refusal comes after the lengths of the measures: its bar is
		// known.
		e.Place.Bar = m.bar
	}
	return err
}

// barError returns the refusal for the error err of assembling the measure m
// of p.
func (p *partState) barError(err error, m *measureState) *Error {
	e := fromMusex(err)
	if !e.Place.IsSet() {
		e.Place = p.barPlace(m)
	}
	return e
}

// barPlace returns the place of the measure m of p, whose bar is known.
func (p *partState) barPlace(m *measureState) Place {
	return Place{
		Level:          LevelMeasure,
		PartID:         p.id,
		PartOrdinal:    p.in.ordinal,
		MeasureOrdinal: m.ordinal,
		MeasureNumber:  m.in.number,
		Bar:            m.bar,
	}
}

// barConversions adds the conversions of П-13 to the measures of p: a bar
// longer than its meter and an incomplete bar.
func (p *partState) barConversions() {
	for _, m := range p.measures {
		at := where{
			level: LevelMeasure, partID: p.id, partOrdinal: p.in.ordinal,
			measure: m.ordinal, number: m.in.number, pos: fraction.Zero(),
		}
		e := Element{ParentScore, "measure"}
		if m.length.Greater(m.nominal) {
			m.blk.convert(conversion(e, at, ConversionLongBar))
		}
		if m.in.implicit {
			continue
		}
		last := fraction.Zero()
		full, hasEvents := false, false
		for _, ev := range m.events {
			if ev.grace {
				continue
			}
			hasEvents = true
			if ev.fullMeasure {
				full = true
				break
			}
			if end := ev.end(); end.Greater(last) {
				last = end
			}
		}
		if hasEvents && !full && last.Less(m.length) {
			m.blk.convert(conversion(e, at, ConversionIncompleteBar))
		}
	}
}

// voices returns the voices of p in order (П-16, П-17): the voice values of
// the file by their first appearance, then the layers with events by number.
func (p *partState) voices() []voiceKey {
	var values []string
	for v := range p.first {
		values = append(values, v)
	}
	slices.SortFunc(values, func(a, b string) int {
		x, y := p.first[a], p.first[b]
		if x.less(y) {
			return -1
		}
		if y.less(x) {
			return 1
		}
		return 0
	})
	var out []voiceKey
	for _, v := range values {
		out = append(out, voiceKey{value: v})
	}
	for l := 1; l <= p.layers; l++ {
		if p.usedLayers[l] {
			out = append(out, voiceKey{layer: l})
		}
	}
	return out
}

// build assembles the track and the information about the part p.
func (p *partState) build() (Part, error) {
	g, err := p.grid()
	if err != nil {
		return Part{}, err
	}
	p.barConversions()
	tr, err := track.New(p.inst, g)
	if err != nil {
		return Part{}, withPart(fromMusex(err), p)
	}
	ids, err := tr.Voices()
	if err != nil {
		return Part{}, withPart(fromMusex(err), p)
	}
	keys := p.voices()
	sources := make([]VoiceSource, 0, max(len(keys), 1))
	if len(keys) == 0 {
		sources = append(sources, VoiceSource{Voice: ids[0], Kind: VoiceUnmatched})
	}
	for i, k := range keys {
		var id track.VoiceID
		if i == 0 {
			id = ids[0]
		} else if tr, id, err = tr.AddVoice(); err != nil {
			return Part{}, withPart(fromMusex(err), p)
		}
		src := VoiceSource{Voice: id, Kind: VoiceFromFile, Value: k.value}
		if k.layer > 0 {
			src = VoiceSource{Voice: id, Kind: VoiceUnlabeled, Layer: k.layer}
		}
		sources = append(sources, src)
	}
	p.decideMultiRests(keys)
	if err := p.decideTies(keys); err != nil {
		return Part{}, err
	}
	var edits []track.BarEdit
	for i, k := range keys {
		for _, m := range p.measures {
			evs, err := p.cell(k, sources[i].Voice, m)
			if err != nil {
				return Part{}, err
			}
			if len(evs) > 0 {
				edits = append(edits, track.BarEdit{Voice: sources[i].Voice, Bar: m.bar, Events: evs})
			}
		}
	}
	var barlines []track.BarlineEdit
	for _, m := range p.measures {
		if p.barFermatas[m.ordinal] {
			barlines = append(barlines, track.BarlineEdit{AfterBar: m.bar, Fermata: true})
		}
	}
	if len(edits) > 0 || len(barlines) > 0 {
		if tr, err = tr.Edit(track.Edit{Bars: edits, Barlines: barlines}); err != nil {
			return Part{}, p.trackError(err)
		}
	}
	part := Part{Track: tr, File: p.filePart(), PitchMode: p.pitches, Voices: sources, frames: p.frames, pitchSystem: p.inst.Settings().System()}
	for _, m := range p.measures {
		part.Measures = append(part.Measures, MeasureSource{Bar: m.bar, Ordinal: m.ordinal, Number: m.in.number})
	}
	return part, nil
}

// trackError returns the refusal for an error of track: at the bar of its
// first issue when it names one.
func (p *partState) trackError(err error) *Error {
	e := fromMusex(err)
	if probs, ok := errors.AsType[*track.Problems](err); ok && len(probs.Issues) > 0 {
		bar := probs.Issues[0].Place.Bar
		for _, m := range p.measures {
			if m.bar == bar {
				e.Place = p.barPlace(m)
				return e
			}
		}
	}
	return withPart(e, p)
}

// cell returns the events of the voice k in the measure m: each gap as a rest
// of the exact value, then the event (П-18).
func (p *partState) cell(k voiceKey, voice track.VoiceID, m *measureState) ([]*event.Event, error) {
	var evs []*evt
	for _, ev := range m.events {
		if ev.voice == k && !ev.absorbed {
			evs = append(evs, ev)
		}
	}
	sortEvents(evs)
	var out []*event.Event
	if p.notationPlaces == nil {
		p.notationPlaces = make(map[track.Place]int)
	}
	for _, ev := range evs {
		fail := func(err error) error {
			e := fromMusex(err)
			e.Place = p.barPlace(m)
			e.Place.Offset = duration.MustPositionFromFraction(ev.start)
			e.Place.Voice, e.Place.HasVoice, e.Place.Staff = ev.at.voice, ev.at.hasVoice, ev.at.staff
			return e
		}
		if ev.gap.Sign() > 0 {
			d, err := event.ValueDuration(ev.gap)
			if err != nil {
				return nil, fail(err)
			}
			r, err := event.New(event.RestContent(), d, event.Marks{})
			if err != nil {
				return nil, fail(err)
			}
			p.notationPlaces[track.Place{Voice: voice, Bar: m.bar, Index: len(out)}] = 0
			out = append(out, r)
		}
		var c event.Content
		var err error
		switch {
		case ev.rest:
			c = event.RestContent()
		case len(ev.notes) == 1 && !ev.chord:
			c, err = event.NoteContent(ev.notes[0])
		default:
			var ch chord.Chord
			if ch, err = chord.New(ev.notes...); err == nil {
				c, err = event.ChordContent(ch)
			}
		}
		if err != nil {
			return nil, fail(err)
		}
		var d event.Duration
		switch {
		case ev.multi > 0:
			d, err = event.MeasureDuration(ev.multi)
		case ev.fullMeasure:
			d, err = event.MeasureDuration(1)
		case ev.hasWritten:
			d, err = event.WrittenDuration(ev.written)
		default:
			d, err = event.ValueDuration(ev.length)
		}
		if err != nil {
			return nil, fail(err)
		}
		marks := event.Marks{Ties: ev.tieSlots, Fermata: ev.fermata, Arpeggio: ev.arpeggio, Grace: ev.grace}
		e, err := event.New(c, d, marks)
		if err != nil {
			return nil, fail(err)
		}
		if !ev.grace && c.Kind() == event.KindChord {
			ds := make([]duration.Duration, len(ev.lengths))
			for i, l := range ev.lengths {
				ds[i] = duration.MustFromFraction(l)
			}
			e, err = e.WithNoteLengths(ds...)
			if err != nil {
				return nil, fail(err)
			}
		}
		for slot := range ev.nonIdentity {
			if p.frames == nil {
				p.frames = make(map[track.Occurrence]bool)
			}
			place := track.Place{Voice: voice, Bar: m.bar, Index: len(out)}
			p.frames[track.Occurrence{Place: place, NoteIndex: slot}] = true
		}
		place := track.Place{Voice: voice, Bar: m.bar, Index: len(out)}
		p.notationPlaces[place] = len(ev.notes)
		for slot, source := range ev.sources {
			if ev.rest {
				slot = -1
			}
			var evidence []noteAddress
			if ev.voiceEvidence != nil {
				evidence = append(evidence, *ev.voiceEvidence)
			}
			if len(ev.sources) > 0 && source != ev.sources[0] && !ev.rest {
				evidence = append(evidence, ev.sources[0])
			}
			p.sourceProjections = append(p.sourceProjections, sourceProjection{source: source, place: place, slot: slot, voice: ev.voice, evidence: evidence})
		}
		out = append(out, e)
	}
	return out, nil
}

// report returns the report: the header, then the parts in the order of the
// part-list (2.3, П-31).
func (im *importer) report(notation *notationBuilder) (*Report, error) {
	recs := im.header.flatten(nil)
	for _, p := range im.parts {
		recs = p.blk.flatten(recs)
		recs = append(recs, p.summaries()...)
		for _, m := range p.measures {
			for _, r := range m.blk.flatten(nil) {
				if err := p.finishPlace(r); err != nil {
					return nil, err
				}
				recs = append(recs, r)
			}
		}
	}
	rep := &Report{}
	if im.cfg.report {
		notation.prepareReport()
		for _, r := range recs {
			if r.structural != nil {
				rep.entries = append(rep.entries, notation.reportEntries(r)...)
			} else {
				rep.entries = append(rep.entries, r.entry)
			}
		}
	}
	return rep, nil
}

// finishPlace sets the bar and the position of the measure-level entry r of
// p: the position is limited to the length of its bar (П-31).
func (p *partState) finishPlace(r *rec) error {
	if r.measure == 0 {
		return nil
	}
	m := p.measures[r.measure-1]
	pos := r.pos
	if pos.Sign() < 0 {
		pos = fraction.Zero()
	}
	if pos.Greater(m.length) {
		pos = m.length
	}
	off, err := duration.PositionFromFraction(pos)
	if err != nil {
		e := fromMusex(err)
		e.Place = p.barPlace(m)
		return e
	}
	r.entry.Place.Bar = m.bar
	r.entry.Place.Offset = off
	return nil
}
