package musicxml

import (
	"cmp"
	"slices"

	"github.com/go-muse/musex/score"
)

type authoredMarker struct {
	node, member, part, voice, staff, carrier score.StructureID
	kind, typ                                 string
	line                                      *AuthoredLine
	number                                    *uint64
	position                                  FormPosition
	order, measure                            int
	collision                                 bool
	reason                                    string
}
type authoredPartition struct {
	part, voice, staff         score.StructureID
	kind                       string
	number                     uint64
	numberSet                  bool
	lineNumber, lineName       string
	lineNumberSet, lineNameSet bool
}

func (m authoredMarker) partition() authoredPartition {
	k := authoredPartition{part: m.part, voice: m.voice, kind: m.kind}
	if m.kind == "figure-extend" {
		k.voice = 0
	}
	if m.kind == "other-notation" {
		k.staff = m.staff
	}
	if m.number != nil {
		k.number = *m.number
		k.numberSet = true
	}
	if m.line != nil {
		if m.line.Number != nil {
			k.lineNumber = *m.line.Number
			k.lineNumberSet = true
		}
		if m.line.Name != nil {
			k.lineName = *m.line.Name
			k.lineNameSet = true
		}
	}
	return k
}
func authoredNumber(d *AuthoredDeclaration) *uint64 {
	f := authoredField(d, "@number")
	if f == nil || f.Value == nil || f.Value.Number == nil {
		return nil
	}
	rat, ok := f.Value.Number.BigRat()
	if !ok || !rat.IsInt() || !rat.Num().IsUint64() {
		return nil
	}
	return new(rat.Num().Uint64())
}
func (b *notationBuilder) authoredMarker(d *AuthoredDeclaration, kind, typ string, member score.StructureID, line *AuthoredLine) authoredMarker {
	e := b.byNode[d.Node]
	m := authoredMarker{node: d.Node, member: member, part: d.Part, voice: d.Occurrence.Voice.Target, staff: d.Occurrence.Staff.Target, carrier: d.Note, kind: kind, typ: typ, line: line, position: d.Position, order: e.order, measure: e.measure}
	if kind == "other-notation" {
		m.number = authoredNumber(d)
	}
	if kind == "figure-extend" {
		fb := ancestor(e, "figured-bass")
		if fb != nil {
			bass := b.state.authored.Basses[b.state.authoredBassIndex[fb.id]]
			m.carrier = bass.Target
			if bass.TargetOccurrence != nil && bass.TargetOccurrence.Part == d.Part {
				m.voice = bass.TargetOccurrence.Voice.Target
				m.staff = bass.TargetOccurrence.Staff.Target
			} else {
				m.voice = 0
			}
			if len(bass.Figures) != 1 {
				m.reason = "authored-figure-profile-unavailable"
			}
		}
	}
	if m.reason == "" && (m.part == 0 || m.voice == 0 || kind == "other-notation" && (m.staff == 0 || m.number == nil)) {
		m.reason = "authored-link-scope-unavailable"
	}
	if m.reason == "" && (d.Position.Boundary == nil || d.Position.Reading.Resolution != score.ResolutionResolved) {
		m.reason = "authored-link-position-unavailable"
	}
	if m.reason == "" && !slices.Contains([]string{"start", "continue", "stop", "single"}, typ) {
		m.reason = "authored-link-type-unavailable"
	}
	return m
}
func (b *notationBuilder) authoredLink(markers []authoredMarker, status FormStatus) AuthoredLink {
	first := markers[0]
	l := AuthoredLink{Key: first.node, Part: first.part, Kind: first.kind, Line: notationCopy(first.line), Number: notationCopy(first.number), Reading: status}
	voice, staff := first.voice, first.staff
	for _, m := range markers {
		l.Markers = append(l.Markers, m.node)
		l.Members = append(l.Members, m.member)
		if b.sourceOrder(m.node, l.Key) < 0 {
			l.Key = m.node
		}
		if m.part != l.Part {
			l.Part = 0
		}
		if m.voice != voice {
			voice = 0
		}
		if m.staff != staff {
			staff = 0
		}
	}
	if l.Kind != "editorial-level" && l.Part != 0 && voice != 0 && (l.Kind != "other-notation" || staff != 0) {
		l.Scope = &score.StructureScope{Part: l.Part, Voice: voice}
		if l.Kind == "other-notation" {
			l.Scope.Staff = staff
		}
	}
	return l
}
func (b *notationBuilder) buildAuthoredLinks() {
	var markers []authoredMarker
	// Collision identity uses note and presence-aware line, never text or staff.
	lyricCounts := map[authoredPartition]map[score.StructureID]int{}
	for _, ly := range b.state.authored.Lyrics {
		d := b.state.authoredDeclaration(ly.Node)
		k := (authoredMarker{part: d.Part, voice: d.Occurrence.Voice.Target, line: &ly.Line, kind: "lyric"}).partition()
		if lyricCounts[k] == nil {
			lyricCounts[k] = map[score.StructureID]int{}
		}
		lyricCounts[k][ly.Note]++
	}
	usedSyllabic := map[score.StructureID]bool{}
	for _, ly := range b.state.authored.Lyrics {
		d := b.state.authoredDeclaration(ly.Node)
		k := (authoredMarker{part: d.Part, voice: d.Occurrence.Voice.Target, line: &ly.Line, kind: "lyric"}).partition()
		collision := lyricCounts[k][ly.Note] > 1
		for _, s := range ly.Syllables {
			ids := []score.StructureID{s.Syllabic}
			if s.Syllabic == 0 {
				ids = s.SyllabicReading.Related
			}
			if s.SyllabicReading.Reason == "authored-syllabic-missing" {
				continue
			}
			for _, id := range ids {
				sd := b.state.authoredDeclaration(id)
				if sd == nil || sd.Kind != "syllabic" {
					continue
				}
				usedSyllabic[id] = true
				typ := authoredToken(sd, "#text")
				switch typ {
				case "begin":
					typ = "start"
				case "middle":
					typ = "continue"
				case "end":
					typ = "stop"
				}
				m := b.authoredMarker(sd, "lyric-word", typ, s.Key, &ly.Line)
				m.collision = collision || len(ids) > 1
				markers = append(markers, m)
			}
		}
		for _, id := range ly.Content {
			sd := b.state.authoredDeclaration(id)
			if sd != nil && sd.Kind == "extend" {
				m := b.authoredMarker(sd, "lyric-extend", authoredToken(sd, "@type"), id, &ly.Line)
				m.collision = collision
				markers = append(markers, m)
			}
		}
	}
	for i := range b.state.authored.Declarations {
		d := &b.state.authored.Declarations[i]
		switch {
		case d.Kind == "level":
			m := authoredMarker{node: d.Node, member: d.Node, part: d.Part, kind: "editorial-level", typ: authoredToken(d, "@type")}
			status := formResolved()
			if m.typ != "single" {
				status = formUnavailable("authored-editorial-pairing-unspecified", d.Node)
			}
			l := b.authoredLink([]authoredMarker{m}, status)
			if m.typ == "single" {
				l.Start = d.Node
				l.Stop = d.Node
			}
			b.state.authored.Links = append(b.state.authored.Links, l)
		case d.Kind == "other-notation":
			markers = append(markers, b.authoredMarker(d, "other-notation", authoredToken(d, "@type"), d.Node, nil))
		case d.Kind == "extend" && d.Family == "figured-bass":
			markers = append(markers, b.authoredMarker(d, "figure-extend", authoredToken(d, "@type"), d.Node, nil))
		case d.Kind == "syllabic" && !usedSyllabic[d.Node]:
			lyric := ancestor(b.byNode[d.Node], "lyric")
			if lyric != nil {
				line := authoredLine(lyric)
				m := b.authoredMarker(d, "lyric-word", "", d.Node, &line)
				m.reason = "authored-shape-invalid"
				markers = append(markers, m)
			}
		}
	}
	groups := map[authoredPartition][]authoredMarker{}
	var order []authoredPartition
	unknown := map[score.StructureID][]authoredMarker{}
	for _, m := range markers {
		if m.reason != "" {
			key := m.node
			if m.reason == "authored-figure-profile-unavailable" {
				key = ancestor(b.byNode[m.node], "figured-bass").id
			}
			unknown[key] = append(unknown[key], m)
			continue
		}
		k := m.partition()
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], m)
	}
	axes := map[score.StructureID]formAxis{}
	for _, f := range b.state.forms {
		axes[f.Part] = newFormAxis(f)
	}
	for _, k := range order {
		ms := groups[k]
		axis := axes[k.part]
		slices.SortStableFunc(ms, func(a, z authoredMarker) int {
			if c := axis.compare(*a.position.Boundary, *z.position.Boundary); c != 0 {
				return c
			}
			return cmp.Compare(a.order, z.order)
		})
		var block []authoredMarker
		ambiguous := false
		emit := func(complete bool) {
			if len(block) == 0 {
				return
			}
			status := formStatus(score.ResolutionMissing, "authored-link-end-missing", block[0].node)
			if complete {
				status = formResolved()
			}
			if ambiguous {
				status = formStatus(score.ResolutionAmbiguous, "authored-link-ambiguous", block[0].node)
			}
			l := b.authoredLink(block, status)
			if !ambiguous {
				l.Start = block[0].node
				if complete {
					l.Stop = block[len(block)-1].node
				}
			}
			if k.kind == "figure-extend" && l.Scope == nil {
				l.Start = 0
				l.Stop = 0
				l.Reading = formUnavailable("authored-link-scope-unavailable", b.authoredRelated(l.Markers)...)
			}
			b.state.authored.Links = append(b.state.authored.Links, l)
			block = nil
			ambiguous = false
		}
		for i := 0; i < len(ms); {
			// A standalone single outside a chain is complete before the next
			// source marker, even when both belong to the same written note.
			if len(block) == 0 && ms[i].typ == "single" && !ms[i].collision {
				l := b.authoredLink(ms[i:i+1], formResolved())
				l.Start = ms[i].node
				l.Stop = ms[i].node
				b.state.authored.Links = append(b.state.authored.Links, l)
				i++
				continue
			}
			j := i + 1
			for j < len(ms) && ms[j].carrier == ms[i].carrier && (k.kind != "lyric-word" || ms[i].collision || ms[j].collision) {
				j++
			}
			unit := ms[i:j]
			competing := len(unit) > 1 || slices.ContainsFunc(unit, func(m authoredMarker) bool { return m.collision })
			if competing {
				block = append(block, unit...)
				ambiguous = true
				if slices.ContainsFunc(unit, func(m authoredMarker) bool { return m.typ == "stop" }) {
					emit(true)
				}
				i = j
				continue
			}
			m := unit[0]
			switch m.typ {
			case "single":
				if len(block) > 0 {
					block = append(block, m)
					ambiguous = true
				} else {
					l := b.authoredLink(unit, formResolved())
					l.Start = m.node
					l.Stop = m.node
					b.state.authored.Links = append(b.state.authored.Links, l)
				}
			case "start":
				if len(block) > 0 {
					ambiguous = true
				}
				block = append(block, m)
			case "continue", "stop":
				if len(block) > 0 {
					block = append(block, m)
					if m.typ == "stop" {
						emit(true)
					}
				} else {
					l := b.authoredLink(unit, formStatus(score.ResolutionMissing, "authored-link-start-missing", m.node))
					if m.typ == "stop" {
						l.Stop = m.node
					}
					b.state.authored.Links = append(b.state.authored.Links, l)
				}
			}
			i = j
		}
		emit(false)
	}
	// An unresolved marker is retained as its own primary group. Candidate
	// checks operate on groups, never on a Cartesian set of possible endpoints.
	var unresolved []AuthoredLink
	for _, ms := range unknown {
		unresolved = append(unresolved, b.authoredLink(ms, formUnavailable(ms[0].reason, ms[0].node)))
	}
	slices.SortFunc(unresolved, func(a, z AuthoredLink) int { return b.sourceOrder(a.Key, z.Key) })
	b.authoredCandidates(unresolved)

	b.state.authored.Links = append(b.state.authored.Links, unresolved...)
	slices.SortStableFunc(b.state.authored.Links, func(a, z AuthoredLink) int { return b.sourceOrder(a.Key, z.Key) })
}
func (b *notationBuilder) authoredLinkMarkerFacts(l AuthoredLink) authoredMarker {
	d := b.state.authoredDeclaration(l.Markers[0])
	facts := b.authoredMarker(d, l.Kind, "", l.Markers[0], l.Line)
	// Only unanimous known selector facts can exclude another group. A first
	// marker's voice is not the common voice of a mixed-voice figure chain.
	for _, id := range l.Markers[1:] {
		m := b.authoredMarker(b.state.authoredDeclaration(id), l.Kind, "", id, l.Line)
		if m.part != facts.part {
			facts.part = 0
		}
		if m.voice != facts.voice {
			facts.voice = 0
		}
		if m.staff != facts.staff {
			facts.staff = 0
		}
	}
	return facts
}
func (b *notationBuilder) authoredRelated(ids []score.StructureID) []score.StructureID {
	out := make([]score.StructureID, 0, len(ids))
	seen := make(map[score.StructureID]bool, len(ids))
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	slices.SortFunc(out, b.sourceOrder)
	return out
}
