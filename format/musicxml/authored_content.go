package musicxml

import (
	"slices"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

func (b *notationBuilder) authoredHarmony(e *sourceElement) {
	d := b.state.authoredDeclaration(e.id)
	if d == nil {
		return
	}
	out := AuthoredHarmonyData{Node: e.id, Reading: d.Reading}
	// The declaration retains its own missing-kind defect. On the profile,
	// that defect is located at its group, so an earlier group's real field
	// failure must not be hidden merely because Related points to harmony.
	if authoredHarmonyMissingKind(e) && d.Reading.Reason == "authored-shape-invalid" {
		out.Reading = formResolved()
		for _, f := range d.Fields {
			if f.Raw != nil && f.Reading.Resolution != score.ResolutionResolved {
				out.Reading = f.Reading
				break
			}
		}
	}
	var current *AuthoredHarmonyGroup
	finish := func() {
		if current == nil {
			return
		}
		if current.Form == "" {
			current.Reading = formUnavailable("authored-shape-invalid", current.Key)
		} else if current.Kind == 0 {
			// A missing kind occurs after the group's opening root/numeral/function.
			// Its Related container is evidence, not its position in that sequence.
			current.Reading = b.authoredActualReading(b.byNode[current.Members[0]])
			if current.Reading.Resolution == score.ResolutionResolved {
				current.Reading = formUnavailable("authored-shape-invalid", e.id)
			}
		}
		for _, id := range current.Members {
			if current.Reading.Resolution == score.ResolutionResolved {
				current.Reading = b.authoredActualReading(b.byNode[id])
			}
		}
		if out.Reading.Resolution == score.ResolutionResolved && current.Reading.Resolution != score.ResolutionResolved {
			out.Reading = current.Reading
		}
		out.Groups = append(out.Groups, *current)
		current = nil
	}
	for _, c := range e.children {
		switch c.name {
		case "frame":
			out.Frame = c.id
		case "root", "numeral", "function":
			finish()
			current = &AuthoredHarmonyGroup{Key: c.id, Form: c.name, Reading: formResolved()}
			switch c.name {
			case "root":
				current.Root = c.id
			case "numeral":
				current.Numeral = c.id
			case "function":
				current.Function = c.id
			}
			current.Members = append(current.Members, c.id)
		case "kind", "inversion", "bass", "degree":
			if current == nil {
				current = &AuthoredHarmonyGroup{Key: c.id, Reading: formUnavailable("authored-shape-invalid", c.id)}
			}
			current.Members = append(current.Members, c.id)
			switch c.name {
			case "kind":
				if current.Kind != 0 {
					current.Reading = formUnavailable("authored-shape-invalid", c.id)
				}
				current.Kind = c.id
			case "inversion":
				if current.Inversion != 0 {
					current.Reading = formUnavailable("authored-shape-invalid", c.id)
				}
				current.Inversion = c.id
			case "bass":
				if current.Bass != 0 {
					current.Reading = formUnavailable("authored-shape-invalid", c.id)
				}
				current.Bass = c.id
			case "degree":
				current.Degrees = append(current.Degrees, c.id)
			}
		default:
			finish()
		}
	}
	finish()
	if len(out.Groups) == 0 {
		out.Reading = formUnavailable("authored-shape-invalid", e.id)
	}
	b.state.authoredHarmonyIndex[e.id] = len(b.state.authored.Harmonies)
	b.state.authored.Harmonies = append(b.state.authored.Harmonies, out)
}
func authoredLine(e *sourceElement) AuthoredLine {
	return AuthoredLine{Number: e.attribute("number"), Name: e.attribute("name")}
}
func (b *notationBuilder) authoredLyric(e *sourceElement) {
	d := b.state.authoredDeclaration(e.id)
	if d == nil {
		return
	}
	out := AuthoredLyricData{Node: e.id, Note: d.Note, Line: authoredLine(e), Content: slices.Clone(d.Children), Reading: b.authoredActualReading(e)}
	var parts, syllabics []score.StructureID
	flush := func() {
		if len(parts) > 0 {
			s := AuthoredSyllable{Key: parts[0], Parts: parts, Reading: formResolved(), SyllabicReading: formStatus(score.ResolutionMissing, "authored-syllabic-missing", e.id)}
			var text strings.Builder
			for _, id := range parts {
				text.WriteString(valueText(b.byNode[id].value))
			}
			s.Text = text.String()
			if len(syllabics) == 1 {
				s.Syllabic = syllabics[0]
				sd := b.state.authoredDeclaration(s.Syllabic)
				f := authoredField(sd, "#text")
				s.SyllabicReading = f.Reading
				if f.Value != nil {
					s.Type = new(f.Value.Text)
				}
			} else if len(syllabics) > 1 {
				s.SyllabicReading = formStatus(score.ResolutionAmbiguous, "authored-syllabic-ambiguous", syllabics...)
			}
			out.Syllables = append(out.Syllables, s)
		}
		parts = nil
		syllabics = nil
	}
	for _, c := range e.children {
		switch c.name {
		case "text":
			parts = append(parts, c.id)
		case "syllabic":
			syllabics = append(syllabics, c.id)
		case "elision":
			flush()
			v := AuthoredElision{Node: c.id, Form: "application", Reading: formUnavailable("authored-elision-unspecified", c.id)}
			text := valueText(c.value)
			glyph := c.attribute("smufl")
			if text != "" {
				v.Form = "text"
				v.Value = new(text)
				v.Reading = formResolved()
			} else if glyph != nil && *glyph != "" {
				v.Form = "smufl"
				v.Value = glyph
				v.Reading = formResolved()
			}
			out.Elisions = append(out.Elisions, v)
		}
	}
	flush()
	b.state.authoredLyricIndex[e.id] = len(b.state.authored.Lyrics)
	b.state.authored.Lyrics = append(b.state.authored.Lyrics, out)
}
func (b *notationBuilder) authoredBass(e *sourceElement) {
	d := b.state.authoredDeclaration(e.id)
	if d == nil {
		return
	}
	out := AuthoredBassData{Node: e.id, TargetReading: formStatus(score.ResolutionMissing, "authored-bass-target-missing", e.id), DurationReading: formStatus(score.ResolutionMissing, "authored-field-absent", e.id)}
	for _, c := range e.children {
		if c.name == "figure" {
			out.Figures = append(out.Figures, c.id)
		}
	}
	if e.parent != nil {
		found := false
		for _, c := range e.parent.children {
			if c == e {
				found = true
				continue
			}
			if found && c.name == "note" && c.child("grace") == nil && c.child("chord") == nil {
				out.Target = c.id
				o := score.StructureOccurrence{Node: c.id, Part: c.part.id, Voice: c.voice, Staff: c.staff, Point: copyPoint(c.point)}
				out.TargetOccurrence = &o
				out.TargetReading = formResolved()
				break
			}
		}
	}
	d.Position = FormPosition{Source: copyPoint(e.point), Reading: out.TargetReading}
	if out.Target != 0 {
		target := b.byNode[out.Target]
		p := b.authoredPosition(target, target)
		d.Position.Boundary = p.Boundary
		d.Position.Reading = p.Reading
	}
	if c := e.child("duration"); c != nil {
		out.DurationNode = c.id
		f := authoredField(b.state.authoredDeclaration(c.id), "#text")
		out.DurationReading = f.Reading
		if f.Value != nil && f.Value.Number != nil {
			if e.checked == nil || !e.checked.divisions.IsValid() || e.checked.divisions.Sign() <= 0 {
				out.DurationReading = formUnavailable("form-time-unavailable", c.id)
			} else {
				v, err := f.Value.Number.Div(e.checked.divisions)
				if err == nil {
					v, err = v.Div(fraction.FromInt(4))
				}
				if err != nil {
					out.DurationReading = formUnavailable("authored-number-unrepresentable", c.id)
				} else {
					out.Duration = new(v)
					out.DurationReading = formResolved()
				}
			}
		}
	}
	b.state.authoredBassIndex[e.id] = len(b.state.authored.Basses)
	b.state.authored.Basses = append(b.state.authored.Basses, out)
}
