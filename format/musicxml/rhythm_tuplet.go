package musicxml

import (
	"math"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tuplet"
)

type rhythmNoteContext struct {
	part, voice score.StructureID
	cue         bool
}

type tupletStream struct {
	part   score.StructureID
	number uint64
}

func (b *notationBuilder) rhythmTuplets() {
	streams := make(map[tupletStream][]TupletMarker)
	var keys []tupletStream
	for _, m := range b.state.tupletMarkers {
		k := tupletStream{b.byNode[m.Note].part.id, m.EffectiveNumber}
		if m.EffectiveNumber == 0 {
			b.tupletCandidate([]TupletMarker{m}, rhythmStatus(score.ResolutionUnavailable, "tuplet-number-unavailable", m.Node))
			continue
		}
		if _, ok := streams[k]; !ok {
			keys = append(keys, k)
		}
		streams[k] = append(streams[k], m)
	}
	for _, k := range keys {
		ms := streams[k]
		if len(ms) == 1 {
			b.tupletCandidate(ms, rhythmStatus(score.ResolutionMissing, "tuplet-end-missing", ms[0].Node))
			continue
		}
		pairs := len(ms)%2 == 0
		unknown := false
		for i, m := range ms {
			if m.Type != "start" && m.Type != "stop" {
				unknown = true
			}
			if i%2 == 1 && (ms[i-1].Type == m.Type || (ms[i-1].Type != "start" && ms[i-1].Type != "stop") || (m.Type != "start" && m.Type != "stop")) {
				pairs = false
			}
		}
		if pairs {
			for i := 0; i < len(ms); i += 2 {
				b.tupletCandidate(ms[i:i+2], rhythmResolved())
			}
			continue
		}
		status := rhythmStatus(score.ResolutionAmbiguous, "tuplet-pairing-ambiguous")
		if unknown {
			status = rhythmStatus(score.ResolutionUnavailable, "tuplet-type-unavailable")
		}
		for _, m := range ms {
			status.Related = append(status.Related, m.Node)
		}
		b.tupletCandidate(ms, status)
	}
	slices.SortStableFunc(b.state.tuplets, func(a, z TupletGroup) int { return b.sourceOrder(a.Key, z.Key) })
}
func (b *notationBuilder) tupletCandidate(ms []TupletMarker, status RhythmStatus) {
	g := TupletGroup{Key: ms[0].Node, Part: b.byNode[ms[0].Note].part.id, Endpoints: status}
	for _, m := range ms {
		g.Markers = append(g.Markers, m.Node)
	}
	if status.Resolution == score.ResolutionResolved {
		a, z := ms[0], ms[1]
		if a.Type == "stop" {
			a, z = z, a
		}
		ap, zp := b.absolutePoint(b.byNode[a.Note].point), b.absolutePoint(b.byNode[z.Note].point)
		if ap == nil || zp == nil {
			g.Endpoints = rhythmStatus(score.ResolutionUnavailable, "position-unavailable", g.Markers...)
		} else if ap.Greater(*zp) {
			g.Endpoints = rhythmStatus(score.ResolutionUnavailable, "tuplet-order-unavailable", g.Markers...)
		} else {
			g.Start = a.Note
			g.Stop = z.Note
		}
	}
	b.tupletMembers(&g)
	g.Reading = readTuplet(ms)
	// Source evidence follows document order even when musical endpoints do not.
	for _, status := range []*RhythmStatus{&g.Endpoints, &g.Membership, &g.Reading.CountsReading, &g.Reading.ActualReading, &g.Reading.NormalReading, &g.Reading.ScaleReading} {
		slices.SortStableFunc(status.Related, b.sourceOrder)
	}
	b.state.tuplets = append(b.state.tuplets, g)
}
func (b *notationBuilder) tupletMembers(g *TupletGroup) {
	g.Membership = rhythmStatus(score.ResolutionUnavailable, "tuplet-endpoints-unavailable", g.Markers...)
	if g.Endpoints.Resolution != score.ResolutionResolved {
		return
	}
	a, z := b.state.notes[b.state.noteIndex[g.Start]], b.state.notes[b.state.noteIndex[g.Stop]]
	ae, ze := b.byNode[g.Start], b.byNode[g.Stop]
	if ae.voice.Target == 0 || ae.voice.Target != ze.voice.Target || a.Cue != z.Cue || a.Grace || z.Grace {
		g.Membership = rhythmStatus(score.ResolutionUnavailable, "tuplet-context-unavailable", g.Start, g.Stop)
		return
	}
	if a.Chord || z.Chord {
		var obstacles []score.StructureID
		if a.Chord {
			obstacles = append(obstacles, g.Start)
		}
		if z.Chord {
			obstacles = append(obstacles, g.Stop)
		}
		g.Membership = rhythmStatus(score.ResolutionUnavailable, "tuplet-chord-membership-unavailable", obstacles...)
		return
	}
	lo, hi := b.absolutePoint(a.Time.Start), b.absolutePoint(z.Time.Start)
	var members, chords, unknown []score.StructureID
	for _, pool := range [][]NoteMaterial{b.rhythmNotes[rhythmNoteContext{g.Part, ae.voice.Target, a.Cue}], b.rhythmNotes[rhythmNoteContext{g.Part, 0, a.Cue}]} {
		for _, m := range pool {
			e := b.byNode[m.Node]
			if e.part.id != g.Part || m.Grace || m.Cue != a.Cue || (e.voice.Target != 0 && e.voice.Target != ae.voice.Target) {
				continue
			}
			p := b.absolutePoint(m.Time.Start)
			if p != nil && (p.Less(*lo) || p.Greater(*hi)) {
				continue
			}
			if m.Chord {
				chords = append(chords, m.Node)
			}
			if p == nil || e.voice.Target == 0 {
				unknown = append(unknown, m.Node)
			}
			members = append(members, m.Node)
		}
	}
	if len(chords) > 0 {
		g.Membership = rhythmStatus(score.ResolutionUnavailable, "tuplet-chord-membership-unavailable", chords...)
		return
	}
	if len(unknown) > 0 {
		g.Membership = rhythmStatus(score.ResolutionUnavailable, "tuplet-membership-unavailable", unknown...)
		return
	}
	slices.SortStableFunc(members, func(a, z score.StructureID) int {
		ap, zp := b.absolutePoint(b.byNode[a].point), b.absolutePoint(b.byNode[z].point)
		if c := ap.Compare(*zp); c != 0 {
			return c
		}
		return b.sourceOrder(a, z)
	})
	g.Members = members
	g.Membership = rhythmResolved()
}

type tupletCountField struct {
	value    *uint64
	ids      []score.StructureID
	conflict bool
}

func (f *tupletCountField) add(v *uint64, id score.StructureID) {
	if v == nil {
		return
	}
	if f.value != nil && *f.value != *v {
		f.conflict = true
	}
	f.value = v
	f.ids = append(f.ids, id)
}

type tupletUnitField struct {
	typ      *string
	dots     int
	ids      []score.StructureID
	conflict bool
}

func (f *tupletUnitField) add(p *TupletPortion, id score.StructureID) {
	if p == nil || (p.Type == nil && p.Dots == 0) {
		return
	}
	if len(f.ids) > 0 && (f.dots != p.Dots || (f.typ == nil) != (p.Type == nil) || (f.typ != nil && p.Type != nil && *f.typ != *p.Type)) {
		f.conflict = true
	}
	f.typ = p.Type
	f.dots = p.Dots
	f.ids = append(f.ids, id)
}
func (f tupletUnitField) read(owners []score.StructureID) (duration.Written, RhythmStatus) {
	if f.conflict {
		return duration.Written{}, rhythmStatus(score.ResolutionAmbiguous, "tuplet-reading-conflict", f.ids...)
	}
	ids := f.ids
	if len(ids) == 0 {
		ids = owners
	}
	return rhythmUnit(f.typ, f.dots, ids...)
}
func readTuplet(ms []TupletMarker) TupletReading {
	var a, z tupletCountField
	var au, zu tupletUnitField
	var owners []score.StructureID
	for _, m := range ms {
		owners = append(owners, m.Node)
		if m.Actual != nil {
			a.add(m.Actual.Number, m.Node)
		}
		if m.Normal != nil {
			z.add(m.Normal.Number, m.Node)
		}
		au.add(m.Actual, m.Node)
		zu.add(m.Normal, m.Node)
	}
	r := TupletReading{}
	switch {
	case a.conflict || z.conflict:
		var ids []score.StructureID
		conflicting := make(map[score.StructureID]bool)
		if a.conflict {
			for _, id := range a.ids {
				conflicting[id] = true
			}
		}
		if z.conflict {
			for _, id := range z.ids {
				conflicting[id] = true
			}
		}
		for _, id := range owners {
			if conflicting[id] {
				ids = append(ids, id)
			}
		}
		r.CountsReading = rhythmStatus(score.ResolutionAmbiguous, "tuplet-reading-conflict", ids...)
	case (a.value != nil && (*a.value == 0 || *a.value > math.MaxInt)) || (z.value != nil && (*z.value == 0 || *z.value > math.MaxInt)):
		var ids []score.StructureID
		if a.value != nil && (*a.value == 0 || *a.value > math.MaxInt) {
			ids = append(ids, a.ids...)
		}
		if z.value != nil && (*z.value == 0 || *z.value > math.MaxInt) {
			ids = append(ids, z.ids...)
		}
		r.CountsReading = rhythmStatus(score.ResolutionUnavailable, "numeric-unavailable", ids...)
	case a.value == nil || z.value == nil:
		r.CountsReading = rhythmStatus(score.ResolutionMissing, "tuplet-counts-missing", owners...)
	default:
		counts, err := tuplet.New(int(*a.value), int(*z.value))
		if err != nil {
			r.CountsReading = rhythmStatus(score.ResolutionUnavailable, "numeric-unavailable", owners...)
		} else {
			r.Counts = counts
			r.CountsReading = rhythmResolved()
		}
	}
	r.ActualUnit, r.ActualReading = au.read(owners)
	r.NormalUnit, r.NormalReading = zu.read(owners)
	r.ScaleReading = rhythmStatus(score.ResolutionUnavailable, "tuplet-scale-unavailable", owners...)
	if r.CountsReading.Resolution == score.ResolutionAmbiguous || r.ActualReading.Resolution == score.ResolutionAmbiguous || r.NormalReading.Resolution == score.ResolutionAmbiguous {
		r.ScaleReading = rhythmStatus(score.ResolutionAmbiguous, "tuplet-reading-conflict", owners...)
		return r
	}
	if r.CountsReading.Resolution != score.ResolutionResolved || r.ActualReading.Resolution != score.ResolutionResolved || r.NormalReading.Resolution != score.ResolutionResolved {
		return r
	}
	scale, err := readTupletScale(r)
	if err == nil {
		r.Scale = scale
		r.ScaleReading = rhythmResolved()
		return r
	}
	r.ScaleReading = rhythmStatus(score.ResolutionUnavailable, "numeric-unavailable", owners...)
	return r
}

func readTupletScale(r TupletReading) (tuplet.Tuplet, error) {
	c, err := r.Counts.Coefficient()
	if err != nil {
		return tuplet.Tuplet{}, err
	}
	ad, err := r.ActualUnit.Duration()
	if err != nil {
		return tuplet.Tuplet{}, err
	}
	zd, err := r.NormalUnit.Duration()
	if err != nil {
		return tuplet.Tuplet{}, err
	}
	af, err := ad.Fraction()
	if err != nil {
		return tuplet.Tuplet{}, err
	}
	zf, err := zd.Fraction()
	if err != nil {
		return tuplet.Tuplet{}, err
	}
	ratio, err := zf.Div(af)
	if err != nil {
		return tuplet.Tuplet{}, err
	}
	coefficient, err := c.Mul(ratio)
	if err != nil {
		return tuplet.Tuplet{}, err
	}
	return tuplet.FromCoefficient(coefficient)
}
