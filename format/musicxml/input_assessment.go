package musicxml

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/go-muse/musex/score"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
)

// First appearance in the generated field walk establishes occurrence order.
// Ancestors precede their scalar slots; URI slashes inside Clark names do not
// introduce extra elements. Neither lexical path sorting nor carrier IDs are
// used to order source occurrences.
func (s *inputState) orderFidelity(occurrences []inputOccurrence) {
	ranks := make(map[inputKey]int)
	add := func(entry, path string) {
		key := inputKey{entry, path}
		if _, ok := ranks[key]; !ok {
			ranks[key] = len(ranks)
		}
	}
	for _, o := range occurrences {
		add(s.entry, o.path)
	}
	for _, f := range s.fields {
		clark := false
		for i, c := range f.Address.Path {
			switch c {
			case '{':
				clark = true
			case '}':
				clark = false
			case '/':
				if i > 0 && !clark {
					add(f.Address.Entry, f.Address.Path[:i])
				}
			}
		}
		add(f.Address.Entry, f.Address.Path)
	}
	resources := make(map[string]int, len(s.resources))
	for i, r := range s.resources {
		resources[r.Path] = i
	}
	group := func(a InputAddress) int {
		if a.Path == "" && a.Entry == s.entry {
			return 0
		}
		if a.Entry == "META-INF/container.xml" {
			return 1
		}
		if a.Path == "" {
			return 2
		}
		return 3
	}
	rank := func(a InputAddress) int {
		if group(a) == 2 {
			if i, ok := resources[a.Entry]; ok {
				return i
			}
		}
		if i, ok := ranks[inputKey{a.Entry, a.Path}]; ok {
			return i
		}
		return len(ranks)
	}
	properties := map[InputProperty]int{"content": 0, "number": 1, "model-projection": 2, "presence": 3, "origin": 4, "occurrence": 5, "relationship": 6, "interpretation": 7, "source-syntax": 8, "source-schema": 9, "source-semantics": 10}
	slices.SortStableFunc(s.fidelity, func(a, b InputAssessment) int {
		if d := group(a.Address) - group(b.Address); d != 0 {
			return d
		}
		if d := rank(a.Address) - rank(b.Address); d != 0 {
			return d
		}
		if a.Address.Entry == b.Address.Entry && a.Address.Path == b.Address.Path {
			return properties[a.Property] - properties[b.Property]
		}
		return 0
	})
}

// Material occurrences exist independently of scalar slots, including empty
// generated elements. Presence and provenance remain separate evidence axes.
func (s *inputState) assessOccurrences(occurrences []inputOccurrence) {
	for _, o := range occurrences {
		if !o.material {
			continue
		}
		a := InputAddress{Entry: s.entry, Path: o.path}
		if _, ok := s.index[inputKey{a.Entry, a.Path}]; ok {
			// Simple-content elements already have their own field assessments.
			continue
		}
		f := InputField{Address: a, Presence: PresencePresent, Origin: OriginModel}
		if s.kind != InputModel {
			f.Origin = OriginUnknown
			if !o.presenceKnown {
				f.Presence = PresenceUnknown
			}
			s.sourceOrigin(&f)
		}
		for _, p := range []InputProperty{"content", "presence", "origin", "occurrence"} {
			row := InputAssessment{Address: a, Property: p, State: FidelityPreserved}
			if (p == "origin" && f.Origin == OriginUnknown) || (p == "presence" && f.Presence == PresenceUnknown) {
				row.State = FidelityUnavailable
				row.Reason = "source-origin-unavailable"
				if p == "presence" {
					row.Reason = "source-presence-unavailable"
				}
			}
			s.assess(row)
		}
	}
}

func inputResourceFailure(in *Input, cause error) *Error {
	e := &Error{Kind: ErrNotRead, Input: in, Cause: cause}
	if r, ok := errors.AsType[*validation.ResourceError](cause); ok {
		e.Reason = "resource-limit"
		e.Limit = fmt.Sprintf("%s=%d; used=%d; requested=%d", r.Kind, r.Limit, r.Used, r.Requested)
	} else if errors.Is(cause, gomusicxml.ErrXMLTooDeep) {
		e.Reason = "xml-depth-limit"
		e.Limit = "xml-depth=256"
	} else if errors.Is(cause, gomusicxml.ErrMXLTooLarge) {
		e.Reason = "mxl-resource-limit"
		e.Limit = "mxl-size dimension unavailable; configured archive-bytes=67108864; metadata-bytes=1048576; primary-bytes=268435456; resource-bytes=268435456; resources-bytes=536870912"
	}
	in.state.refusalField(e)
	return e
}
func (s *inputState) documentAssessments() {
	a := InputAddress{Entry: s.entry}
	interpretation := InputAssessment{Address: a, Property: "interpretation", State: FidelityPreserved}
	if s.root == "opus" {
		interpretation.State = FidelityNotApplicable
		interpretation.Reason = "opus-collection"
	}
	s.assess(interpretation)
	report := s.primarySourceReport()
	for _, property := range []InputProperty{"source-syntax", "source-schema", "source-semantics"} {
		row := InputAssessment{Address: a, Property: property, State: FidelityUnavailable, Reason: "source-assessment-unavailable"}
		if s.kind == InputModel {
			row.State = FidelityNotPerformed
			row.Reason = "model-input"
		} else if report != nil {
			if property == "source-syntax" && report.Syntax == validation.SyntaxWellFormed {
				row.State = FidelityPreserved
				row.Reason = ""
			} else if property == "source-schema" && sourceSchemaComplete(*report, s.root) {
				row.State = FidelityPreserved
				row.Reason = ""
			} else if report.Satisfied() {
				row.State = FidelityPreserved
				row.Reason = ""
			} else if !report.InputComplete || !report.AssessmentComplete {
				row.State = FidelityLimited
				row.Reason = "source-assessment-incomplete"
			} else {
				row.Reason = "source-assessment-violated"
			}
		}
		s.assess(row)
	}
	for _, r := range s.inputReports() {
		if r.DiagnosticsTruncated {
			s.assess(InputAssessment{Address: a, Property: "source-semantics", State: FidelityLimited, Reason: "source-diagnostics-truncated"})
		}
	}
	for _, r := range s.resources {
		s.assess(InputAssessment{Address: InputAddress{Entry: r.Path}, Property: "content", State: FidelityPreserved})
	}
	for _, l := range s.links {
		s.assess(InputAssessment{Address: l.Address, Property: "relationship", State: FidelityNotPerformed, Reason: l.Reason})
	}
}
func (s *inputState) inputReports() []validation.Report {
	var out []validation.Report
	for _, p := range []*validation.Report{s.checks.SourceXML, s.checks.LoadingXML, s.checks.ModelXML} {
		if p != nil {
			out = append(out, *p)
		}
	}
	for _, p := range []*validation.AssessmentBundle{s.checks.SourceMXL, s.checks.LoadingMXL, s.checks.ModelMXL} {
		if p != nil {
			out = append(out, p.PackageReport())
			for _, r := range p.Resources() {
				out = append(out, r)
			}
		}
	}
	return out
}
func (b *notationBuilder) inputCarriers(s *inputState) {
	if s == nil {
		return
	}
	b.inputInterpretations(s)
	paths := make(map[string]*sourceElement, len(b.elements))
	for _, e := range b.elements {
		paths[e.inputPath()] = e
	}
	bind := func(a *InputAddress) {
		if a.Entry != s.entry {
			return
		}
		path := a.Path
		if i := strings.LastIndex(path, "/@"); i >= 0 {
			path = path[:i]
		}
		e := paths[path]
		if e == nil {
			if i := strings.LastIndex(path, "/"); i >= 0 {
				e = paths[path[:i]]
			}
		}
		if e != nil && e.name == "measure" && e.parent != nil && e.parent.name == "score-timewise" {
			return
		}
		for e != nil && e.id == 0 {
			e = e.parent
		}
		if e != nil {
			a.Node = e.id
		}
	}
	for j := range s.fields {
		bind(&s.fields[j].Address)
	}
	for j := range s.fidelity {
		bind(&s.fidelity[j].Address)
	}
	for j := range s.links {
		if i, ok := s.index[inputKey{s.links[j].Address.Entry, s.links[j].Address.Path}]; ok {
			s.links[j].Address = s.fields[i].Address
		}
	}
	for _, rel := range b.state.noteRelations {
		var related []InputAddress
		for _, id := range rel.Markers {
			if e := b.byNode[id]; e != nil {
				related = append(related, InputAddress{Entry: s.entry, Path: e.inputPath(), Node: id})
			}
		}
		states := []NoteRelationStatus{rel.Endpoints, rel.Connection, rel.Membership}
		if rel.Form == NoteRelationLetRing {
			states = states[1:]
		}
		resolved := 0
		reason := ""
		for _, state := range states {
			if state.Resolution == score.ResolutionResolved {
				resolved++
			} else if reason == "" {
				reason = state.Reason
			}
		}
		state := FidelityPreserved
		if resolved < len(states) {
			state = FidelityUnavailable
			if resolved > 0 {
				state = FidelityLimited
			}
			if reason == "" {
				reason = "note-relation-unavailable"
			}
		}
		for _, address := range related {
			s.assess(InputAssessment{Address: address, Property: "relationship", State: state, Reason: reason, Related: inputCopy(related)})
		}
	}
}

// Package findings establish the declaration ordinal even when no Package was
// returned. No declaration or text is invented for an unreadable container.
func (s *inputState) refusalField(e *Error) {
	if s.kind != InputMXL {
		return
	}
	field := "FullPath"
	attr := "full-path"
	rule := validation.RuleKey{ID: "MX40-PACKAGE-first-root-musicxml", Revision: 1}
	if errors.Is(e.Cause, gomusicxml.ErrMXLUnsupportedMediaType) {
		field = "MediaType"
		attr = "media-type"
		rule.ID = "MX40-PACKAGE-first-media-type"
	}
	for _, r := range s.inputReports() {
		for _, finding := range r.Findings {
			if finding.Rule != rule || finding.Location.Entry != "META-INF/container.xml" || finding.Outcome != validation.OutcomeFail {
				continue
			}
			path := finding.Location.Path
			number, ok := strings.CutPrefix(path, "rootfile[")
			if !ok {
				continue
			}
			number, ok = strings.CutSuffix(number, "]")
			if !ok {
				continue
			}
			ordinal, err := strconv.Atoi(number)
			if err != nil || ordinal < 1 {
				continue
			}
			a := InputAddress{Entry: "META-INF/container.xml", Path: "/container/rootfiles/" + inputOrdinal("rootfile", ordinal) + "/@" + attr}
			f := InputField{Address: a, OwnerType: "MXLRootFile", Field: field, Presence: PresenceUnknown, Origin: OriginUnknown, Default: DefaultUnknown, Reason: "source-content-unavailable"}
			for _, report := range s.inputReports() {
				for _, context := range report.Context {
					o := context.SourceOrigin
					if o == nil || o.Physical.State != validation.EvidenceKnown {
						continue
					}
					loc := o.Physical.Value
					if loc.Entry == a.Entry && expandedInputPath(loc.Path) == a.Path {
						f.Presence = PresencePresent
						f.OriginEvidence = new(inputCopy(*o))
						f.Location = new(inputCopy(loc))
						if o.Kind == validation.SourceOriginPhysical {
							f.Origin = OriginWritten
						}
					}
				}
			}
			if e.Reason == "" {
				e.Reason = string(finding.Reason)
			}
			if i, ok := s.index[inputKey{a.Entry, a.Path}]; ok {
				e.Field = new(inputCopy(s.fields[i]))
				return
			}
			e.Field = new(f)
			s.add(f)
			return
		}
	}
}
func (s *inputState) interpretation(e *sourceElement, name string, resolution score.StructureResolution, reason string) {
	if e == nil {
		return
	}
	path := e.inputPath()
	if name != "#text" {
		path += "/"
		if !strings.HasPrefix(name, "@") {
			path += "@"
		}
		path += name
	}
	path = expandedInputPath(path)
	state := FidelityPreserved
	if resolution != score.ResolutionResolved {
		state = FidelityUnavailable
		if reason == "" {
			reason = "interpretation-unavailable"
		}
	}
	if s.interpretations == nil {
		s.interpretations = make(map[inputKey]InputAssessment)
	}
	s.interpretations[inputKey{s.entry, path}] = InputAssessment{Property: "interpretation", State: state, Reason: reason}
}
func (b *notationBuilder) inputInterpretations(s *inputState) {
	for _, d := range b.state.performanceDeclarations {
		e := b.byNode[d.Node]
		for _, f := range d.Fields {
			s.interpretation(e, f.Name, f.Reading.Resolution, f.Reading.Reason)
		}
	}
	for _, d := range b.state.authored.Declarations {
		e := b.byNode[d.Node]
		for _, f := range d.Fields {
			s.interpretation(e, f.Name, f.Reading.Resolution, f.Reading.Reason)
		}
	}
	for _, d := range b.state.transposes {
		e := b.byNode[d.Node]
		if e != nil {
			s.interpretation(e.child("chromatic"), "#text", d.Applicability.Resolution, d.Applicability.Reason)
		}
	}
	for _, e := range b.elements {
		if e.name != "harmony" {
			continue
		}
		h, ok := as[gomusicxml.Harmony](e.value)
		if !ok || h == nil {
			continue
		}
		_, reason := parseHarmony(*h, e.exact)
		if reason == "" {
			continue
		}
		var visit func(*sourceElement)
		visit = func(n *sourceElement) {
			if n.name == "root-alter" || n.name == "bass-alter" || n.name == "degree-alter" {
				s.interpretation(n, "#text", score.ResolutionUnavailable, reason)
			}
			for _, c := range n.children {
				visit(c)
			}
		}
		visit(e)
	}
}

func (s *inputState) primarySourceReport() *validation.Report {
	if s.checks.SourceXML != nil {
		return s.checks.SourceXML
	}
	if s.checks.SourceMXL == nil {
		return nil
	}
	for _, r := range s.checks.SourceMXL.Resources() {
		if r.Target != validation.TargetSource {
			continue
		}
		for _, c := range r.Context {
			o := c.SourceOrigin
			if o == nil || o.Attribute != nil || o.Subject.Node != 1 {
				continue
			}
			if o.Physical.State == validation.EvidenceKnown && o.Physical.Value.Entry == s.entry && expandedInputPath(o.Physical.Value.Path) == "/"+s.root {
				return new(r)
			}
			if o.Kind == validation.SourceOriginEntity && o.Use.State == validation.EvidenceKnown && o.Use.Value.Entry == s.entry {
				return new(r)
			}
		}
	}
	return nil
}
