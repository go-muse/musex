package harmony

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/spelling"
)

type progressionSupport struct {
	names map[spelling.Spelling]int
	open  bool
}

func (a *progressionAnalysis) readSections(sections []HarmonicSection, hasScore bool) error {
	if len(sections) == 0 {
		return nil
	}
	a.Sections = slices.Clone(sections)
	a.supports = make([][]progressionSupport, len(sections))
	for i, section := range sections {
		if !section.Start.IsSet() || !section.End.IsSet() || section.Start.Compare(section.End) >= 0 ||
			(i > 0 && !sections[i-1].End.Equal(section.Start)) {
			return fmt.Errorf("section %d: invalid boundaries", i)
		}
		a.Sections[i].Choices = slices.Clone(section.Choices)
		for j, choice := range a.Sections[i].Choices {
			if !hasScore && len(choice.Sources) != 0 {
				return fmt.Errorf("section %d choice %d: note sources require a score", i, j)
			}
			support, err := readSupport(choice)
			if err != nil {
				return fmt.Errorf("section %d choice %d: %w", i, j, err)
			}
			a.Sections[i].Choices[j] = cloneSupport(choice)
			a.supports[i] = append(a.supports[i], support)
		}
	}
	return nil
}

func cloneReading(r Reading) Reading {
	r.Present = slices.Clone(r.Present)
	r.Missing = slices.Clone(r.Missing)
	return r
}

func cloneSupport(c HarmonicSupport) HarmonicSupport {
	c.Names = slices.Clone(c.Names)
	c.Sources = slices.Clone(c.Sources)
	if c.Reading != nil {
		c.Reading = new(cloneReading(*c.Reading))
	}
	if c.Structure != nil {
		s := *c.Structure
		s.Indices = slices.Clone(s.Indices)
		s.Gaps = slices.Clone(s.Gaps)
		s.Roots = slices.Clone(s.Roots)
		s.Readings = slices.Clone(s.Readings)
		for i, reading := range s.Readings {
			s.Readings[i] = cloneReading(reading)
		}
		c.Structure = &s
	}
	return c
}

func readSupport(c HarmonicSupport) (progressionSupport, error) {
	s := progressionSupport{names: make(map[spelling.Spelling]int), open: c.Open}
	if (c.Reading == nil) == (c.Structure == nil) {
		return s, errors.New("expected exactly one reading or structure")
	}
	for _, name := range c.Names {
		if !integerName(name) {
			return s, errors.New("invalid member spelling")
		}
		s.names[name] = 0
	}
	if c.Reading != nil {
		if err := s.readMembers(*c.Reading); err != nil {
			return s, err
		}
	} else {
		if c.Structure.Kind == "" || slices.ContainsFunc(c.Structure.Roots, func(name spelling.Spelling) bool {
			return name.IsValid() && !integerName(name)
		}) {
			return s, errors.New("invalid structure kind or root")
		}
	}
	if len(s.names) == 0 && !s.open {
		return s, errors.New("closed support needs at least one member")
	}
	return s, nil
}

func integerName(name spelling.Spelling) bool {
	return name.IsValid() && name.Alteration().IsInteger()
}

func formulaFor(kind string) (formula, bool) {
	for _, f := range catalog {
		if f.kind == kind {
			return f, true
		}
	}
	return formula{}, false
}

func (s *progressionSupport) readMembers(r Reading) error {
	if r.Kind == "" || r.Inversion < -1 ||
		(r.Root.IsValid() && !integerName(r.Root)) || (r.Bass.IsValid() && !integerName(r.Bass)) {
		return errors.New("invalid reading kind, inversion, root, or bass")
	}
	f, known := formulaFor(r.Kind)
	if known && r.Inversion >= len(f.members) {
		return errors.New("inversion outside the formula")
	}
	if r.Bass.IsValid() && slices.ContainsFunc(r.Missing, func(m Member) bool { return m.Name.Equal(r.Bass) }) {
		return errors.New("known bass is listed as missing")
	}
	complete := known && r.Root.IsValid()
	if complete {
		if err := s.applyFormula(r, f); err != nil {
			return err
		}
	} else if r.Root.IsValid() {
		s.names[r.Root] = 1
	}
	for _, group := range [][]Member{r.Present, r.Missing} {
		for _, member := range group {
			if member.Degree < 1 || !integerName(member.Name) || (complete && s.names[member.Name] != member.Degree) {
				return errors.New("invalid member number or spelling")
			}
			s.names[member.Name] = member.Degree
		}
	}
	for _, member := range r.Present {
		if slices.Contains(r.Missing, member) {
			return errors.New("member is both present and missing")
		}
	}
	return nil
}

func (s *progressionSupport) applyFormula(r Reading, f formula) error {
	names := make(map[spelling.Spelling]int, len(f.members))
	for i, member := range f.members {
		name, ok := member.Name(r.Root)
		if !ok {
			return ErrRange
		}
		if r.Inversion == i && r.Bass.IsValid() && !r.Bass.Equal(name) {
			return errors.New("bass does not match the inversion")
		}
		names[name] = member.Degree
	}
	for name := range s.names {
		if _, ok := names[name]; !ok {
			return errors.New("name is outside the formula")
		}
	}
	s.names, s.open = names, false
	return nil
}

func checkPhraseMarks(marks []PhraseMark, n int) error {
	for i, mark := range marks {
		if mark.First < 0 || mark.Last >= n || mark.First > mark.Last {
			return fmt.Errorf("phrase %d: invalid section range", i)
		}
		switch mark.Kind {
		case "cadential-dominant":
			if mark.First == mark.Last {
				continue
			}
		case "plagal", "tonic-prolongation":
			if mark.First < mark.Last {
				continue
			}
		}
		return fmt.Errorf("phrase %d: invalid kind or range", i)
	}
	return nil
}

func (a *progressionAnalysis) readFrames(spans []ContextSpan) error {
	var bounds []duration.Position
	for i, span := range spans {
		if !span.Start.IsSet() || (span.End.IsSet() && span.End.Compare(span.Start) <= 0) {
			return fmt.Errorf("context span %d: %w", i, ErrContextPosition)
		}
		if !span.Context.IsValid() {
			return fmt.Errorf("context span %d: %w", i, ErrNoContext)
		}
		bounds = append(bounds, span.Start)
		if span.End.IsSet() {
			bounds = append(bounds, span.End)
		}
	}
	slices.SortFunc(bounds, duration.Position.Compare)
	bounds = slices.Compact(bounds)
	a.frames = make([][]int, len(a.Sections))
	for i, section := range a.Sections {
		start := section.Start
		next, _ := slices.BinarySearchFunc(bounds, start, duration.Position.Compare)
		for ; next < len(bounds) && bounds[next].Compare(section.End) < 0; next++ {
			if bounds[next].Compare(start) > 0 {
				if err := a.appendFrame(i, start, bounds[next], spans); err != nil {
					return err
				}
				start = bounds[next]
			}
		}
		if err := a.appendFrame(i, start, section.End, spans); err != nil {
			return err
		}
	}
	return nil
}

func (a *progressionAnalysis) appendFrame(section int, start, end duration.Position, spans []ContextSpan) error {
	c, err := ContextAt(start, spans...)
	if err != nil && !errors.Is(err, ErrNoContext) {
		return err
	}
	if n := len(a.Frames); n > 0 && a.Frames[n-1].Section == section && a.Frames[n-1].Context.Equal(c) {
		a.Frames[n-1].End = end
		return nil
	}
	choices := a.Sections[section].Choices
	frame := TonalFrame{Section: section, Start: start, End: end, Context: c, Degrees: make([]SupportDegrees, len(choices))}
	if c.IsValid() {
		for i, choice := range choices {
			d := &frame.Degrees[i]
			if choice.Reading != nil {
				d.Reading, err = c.Interpret(*choice.Reading)
			} else {
				d.Roots, err = c.StructureDegrees(*choice.Structure)
			}
			if err != nil {
				return err
			}
		}
	}
	a.frames[section] = append(a.frames[section], len(a.Frames))
	a.Frames = append(a.Frames, frame)
	return nil
}

func (a *progressionAnalysis) sectionAt(pos duration.Position) int {
	index, _ := slices.BinarySearchFunc(a.Sections, pos, func(s HarmonicSection, p duration.Position) int {
		if s.End.Compare(p) <= 0 {
			return -1
		}
		return 1
	})
	return index
}

func (a *progressionAnalysis) boundaryFrames(section int) (TonalFrame, TonalFrame) {
	left := a.frames[section]
	return a.Frames[left[len(left)-1]], a.Frames[a.frames[section+1][0]]
}
