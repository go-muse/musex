package musicxml

import (
	"slices"

	"github.com/go-muse/musex/score"
)

func sameAuthoredSelector(a, b *string) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
func (b *notationBuilder) authoredLanguage(e *sourceElement, d *AuthoredDeclaration, defaults []*sourceElement) {
	f := authoredField(d, "@xml:lang")
	if f == nil || f.Raw != nil {
		return
	}
	lyric := ancestor(e, "lyric")
	if lyric == nil {
		return
	}
	line := authoredLine(lyric)
	var candidates []*sourceElement
	exact := false
	for _, v := range defaults {
		dl := authoredLine(v)
		if dl.Number != nil && (line.Number == nil || *dl.Number != *line.Number) || dl.Name != nil && (line.Name == nil || *dl.Name != *line.Name) {
			continue
		}
		candidates = append(candidates, v)
		if sameAuthoredSelector(dl.Number, line.Number) && sameAuthoredSelector(dl.Name, line.Name) {
			exact = true
		}
	}
	f.Basis = "unavailable"
	f.Value = nil
	f.From = nil
	for _, v := range candidates {
		f.From = append(f.From, AuthoredEvidence{Node: v.id, Field: "@xml:lang"})
	}
	switch {
	case len(candidates) == 0:
		f.Reading = formStatus(score.ResolutionMissing, "authored-language-missing", e.id)
	case len(candidates) > 1:
		var ids []score.StructureID
		for _, v := range candidates {
			ids = append(ids, v.id)
		}
		f.Reading = formStatus(score.ResolutionAmbiguous, "authored-language-ambiguous", ids...)
	case !exact:
		f.Reading = formUnavailable("authored-language-selector-unavailable", candidates[0].id)
	default:
		source := b.state.authoredDeclaration(candidates[0].id)
		sf := authoredField(source, "@xml:lang")
		f.Basis = "lyric-language"
		f.Value = notationCopy(sf.Value)
		f.Reading = notationCopy(sf.Reading)
		if sf.Raw == nil {
			f.Reading = formUnavailable("authored-shape-invalid", source.Node)
		}
	}
}

type authoredTextPrevious struct {
	field       AuthoredField
	node, group score.StructureID
	explicit    bool
}

func (b *notationBuilder) authoredTextContext() {
	var defaults []*sourceElement
	for _, e := range b.elements {
		if e.name == "lyric-language" && b.state.authoredDeclaration(e.id) != nil {
			defaults = append(defaults, e)
		}
	}
	contexts := make(map[score.StructureID]map[string]authoredTextPrevious)
	for i := range b.state.authored.Declarations {
		d := &b.state.authored.Declarations[i]
		e := b.byNode[d.Node]
		if e.name == "text" && d.Family == "lyric" {
			b.authoredLanguage(e, d, defaults)
		}
		if d.Family != "direction-text" {
			continue
		}
		context := contexts[d.Owner]
		if context == nil {
			context = make(map[string]authoredTextPrevious)
			contexts[d.Owner] = context
		}
		group := d.Parent
		for j := range d.Fields {
			f := &d.Fields[j]
			if f.Name == "#text" {
				continue
			}
			previous, ok := context[f.Name]
			explicit := f.Raw != nil
			if !explicit && ok {
				evidence := []AuthoredEvidence{{Node: previous.node, Field: f.Name}}
				evidence = append(evidence, previous.field.From...)
				evidence = slices.CompactFunc(evidence, func(a, z AuthoredEvidence) bool { return a == z })
				// Only the immediate previous source and the original basis are needed.
				if len(evidence) > 2 {
					evidence = []AuthoredEvidence{evidence[0], evidence[len(evidence)-1]}
				}
				if previous.group == group {
					f.Value = notationCopy(previous.field.Value)
					f.Reading = notationCopy(previous.field.Reading)
					f.Basis = "inherited"
					f.From = evidence
				} else if previous.explicit {
					f.From = evidence
					if f.Value != nil && previous.field.Value != nil && materialEqualValueValue(*f.Value, *previous.field.Value) {
						f.Basis = "boundary-consensus"
						f.Reading = formResolved()
					} else {
						f.Value = nil
						f.Basis = "unavailable"
						f.Reading = formUnavailable("authored-text-boundary-unavailable", previous.node)
					}
				}
			}
			context[f.Name] = authoredTextPrevious{field: notationCopy(*f), node: d.Node, group: group, explicit: explicit || ok && previous.explicit && (previous.group == group || f.Basis == "boundary-consensus" || f.Reading.Reason == "authored-text-boundary-unavailable")}
		}
	}
}
func materialEqualValueValue(a, z AuthoredValue) bool {
	if a.Kind != z.Kind || a.Text != z.Text || a.Unit != z.Unit {
		return false
	}
	if a.Number != nil || z.Number != nil {
		return a.Number != nil && z.Number != nil && a.Number.Equal(*z.Number)
	}
	return a.Flag == nil && z.Flag == nil || a.Flag != nil && z.Flag != nil && *a.Flag == *z.Flag
}
