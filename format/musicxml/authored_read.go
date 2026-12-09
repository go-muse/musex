package musicxml

import "github.com/go-muse/musex/score"

type authoredState struct {
	authored                                                    AuthoredNotationData
	authoredIndex                                               map[score.StructureID]int
	authoredHarmonyIndex, authoredLyricIndex, authoredBassIndex map[score.StructureID]int
}

func (n *Notation) authoredQuery(field string, node score.StructureID) error {
	if !n.IsSet() {
		return &AuthoredError{Field: "notation"}
	}
	if node == 0 {
		return &AuthoredError{Field: field, Node: node}
	}
	return nil
}

// AuthoredNotation returns detached declarations and readings for a part, or the document when part is zero.
func (n *Notation) AuthoredNotation(part score.StructureID) (AuthoredNotationData, error) {
	if !n.IsSet() {
		return AuthoredNotationData{}, &AuthoredError{Field: "notation"}
	}
	if part != 0 {
		nd, ok, err := n.state.structure.Node(part)
		if err != nil || !ok || nd.Kind != score.StructurePart {
			return AuthoredNotationData{}, &AuthoredError{Field: "part", Node: part}
		}
	}
	data := n.state.authored
	if part == 0 {
		return notationCopy(data), nil
	}
	out := AuthoredNotationData{Part: part}
	for _, d := range data.Declarations {
		if d.Part == part {
			out.Declarations = append(out.Declarations, d)
		}
	}
	for _, id := range data.Roots {
		if n.state.authored.Declarations[n.state.authoredIndex[id]].Part == part {
			out.Roots = append(out.Roots, id)
		}
	}
	for _, h := range data.Harmonies {
		if n.state.authored.Declarations[n.state.authoredIndex[h.Node]].Part == part {
			out.Harmonies = append(out.Harmonies, h)
		}
	}
	for _, l := range data.Lyrics {
		if n.state.authored.Declarations[n.state.authoredIndex[l.Node]].Part == part {
			out.Lyrics = append(out.Lyrics, l)
		}
	}
	for _, b := range data.Basses {
		if n.state.authored.Declarations[n.state.authoredIndex[b.Node]].Part == part {
			out.Basses = append(out.Basses, b)
		}
	}
	for _, l := range data.Links {
		if l.Part == part {
			out.Links = append(out.Links, l)
		}
	}
	return notationCopy(out), nil
}

// AuthoredDeclaration returns one source occurrence.
func (n *Notation) AuthoredDeclaration(node score.StructureID) (AuthoredDeclaration, error) {
	if err := n.authoredQuery("declaration", node); err != nil {
		return AuthoredDeclaration{}, err
	}
	if i, ok := n.state.authoredIndex[node]; ok {
		return notationCopy(n.state.authored.Declarations[i]), nil
	}
	return AuthoredDeclaration{}, &AuthoredError{Field: "declaration", Node: node}
}

// AuthoredHarmony returns the written groups of a harmony occurrence.
func (n *Notation) AuthoredHarmony(node score.StructureID) (AuthoredHarmonyData, error) {
	if err := n.authoredQuery("harmony", node); err != nil {
		return AuthoredHarmonyData{}, err
	}
	if i, ok := n.state.authoredHarmonyIndex[node]; ok {
		return notationCopy(n.state.authored.Harmonies[i]), nil
	}
	return AuthoredHarmonyData{}, &AuthoredError{Field: "harmony", Node: node}
}

// AuthoredLyric returns text parts and syllables of one lyric occurrence.
func (n *Notation) AuthoredLyric(node score.StructureID) (AuthoredLyricData, error) {
	if err := n.authoredQuery("lyric", node); err != nil {
		return AuthoredLyricData{}, err
	}
	if i, ok := n.state.authoredLyricIndex[node]; ok {
		return notationCopy(n.state.authored.Lyrics[i]), nil
	}
	return AuthoredLyricData{}, &AuthoredError{Field: "lyric", Node: node}
}

// AuthoredBass returns a figured bass and its independently established target and duration.
func (n *Notation) AuthoredBass(node score.StructureID) (AuthoredBassData, error) {
	if err := n.authoredQuery("figured-bass", node); err != nil {
		return AuthoredBassData{}, err
	}
	if i, ok := n.state.authoredBassIndex[node]; ok {
		return notationCopy(n.state.authored.Basses[i]), nil
	}
	return AuthoredBassData{}, &AuthoredError{Field: "figured-bass", Node: node}
}
func authoredField(d *AuthoredDeclaration, name string) *AuthoredField {
	for i := range d.Fields {
		if d.Fields[i].Name == name {
			return &d.Fields[i]
		}
	}
	return nil
}
func authoredToken(d *AuthoredDeclaration, name string) string {
	f := authoredField(d, name)
	if f != nil && f.Value != nil {
		return f.Value.Text
	}
	return ""
}
func (s *notationState) authoredDeclaration(id score.StructureID) *AuthoredDeclaration {
	if i, ok := s.authoredIndex[id]; ok {
		return &s.authored.Declarations[i]
	}
	return nil
}

// AuthoredForVisit evaluates only conditions applicable to the source note of an existing visit.
func (p *Performance) AuthoredForVisit(visit uint64) (AuthoredVisit, error) {
	if !p.IsSet() {
		return AuthoredVisit{}, &AuthoredError{Field: "performance"}
	}
	index, ok := p.state.contexts[visit]
	if !ok || visit == 0 {
		return AuthoredVisit{}, &AuthoredError{Field: "visit", Visit: visit}
	}
	part := p.state.data.Parts[index.part]
	v := part.Notes[index.index]
	out := AuthoredVisit{Visit: visit, Step: v.Step, Note: v.Note}
	for _, d := range p.state.notation.state.authored.Declarations {
		if d.Note != v.Note {
			continue
		}
		a := AuthoredApplication{Node: d.Node, Owner: d.Owner, Note: d.Note, Active: notationCopy(v.Condition.Active), Reading: formResolved()}
		for _, c := range d.Conditions {
			ev := evaluateCondition(c, nil, "absent", 0)
			if c.Node == v.Note {
				ev = v.Condition
			} else {
				for _, cv := range part.Conditions {
					if cv.Step == v.Step && cv.Evaluation.Carrier == c.Node {
						ev = cv.Evaluation
						break
					}
				}
			}
			a.Conditions = append(a.Conditions, ev)
			a.Active = triAnd(a.Active, ev.Active)
		}
		if a.Active == nil {
			var ids []score.StructureID
			for _, c := range a.Conditions {
				if c.Active == nil {
					ids = append(ids, c.Carrier)
				}
			}
			a.Reading = formUnavailable("authored-pass-unavailable", ids...)
		}
		out.Applications = append(out.Applications, a)
	}
	return notationCopy(out), nil
}
