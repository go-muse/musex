package musicxml

import (
	"net/url"
	"strings"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
)

func (s *inputState) buildLinks(values *gomusicxml.SourceValues) {
	if values != nil {
		for _, l := range values.Links {
			state := InputLinkState(l.State)
			if l.State == gomusicxml.SourceLinkArchiveEntry {
				state = LinkAvailable
			}
			out := InputLink{Address: InputAddress{Entry: l.Location.Entry, Path: expandedInputPath(l.Location.Path)}, Element: l.Element, Href: l.Href, Target: l.Target, Fragment: l.Fragment, State: state, Interpretation: CheckNotPerformed, Reason: "link-not-interpreted"}
			if s.kind == InputMXL && l.Element == "part-link" {
				s.resolvePartLink(&out)
			}
			s.addLink(out)
		}
		return
	}
	for _, f := range s.fields {
		if f.Field != "Href" || f.Text == nil {
			continue
		}
		i := strings.LastIndex(f.Address.Path, "/@")
		if i < 0 {
			continue
		}
		p := f.Address.Path[:i]
		j := strings.LastIndex(p, "/")
		element := p[j+1:]
		element, _, _ = strings.Cut(element, "[")
		out := InputLink{Address: f.Address, Element: element, Href: *f.Text, State: LinkUnresolved, Interpretation: CheckNotPerformed, Reason: "model-input"}
		u, err := url.Parse(out.Href)
		if err != nil || u.RawQuery != "" {
			out.State = LinkInvalid
		} else if u.IsAbs() || u.Host != "" {
			out.State = LinkExternal
		}
		if err == nil {
			out.Fragment = u.Fragment
		}
		s.addLink(out)
	}
}
func (s *inputState) resolvePartLink(l *InputLink) {
	text := strings.Join(strings.FieldsFunc(l.Href, func(r rune) bool { return r == ' ' || r == '\t' || r == '\r' || r == '\n' }), " ")
	u, err := url.Parse(text)
	if err != nil || u.RawQuery != "" || u.ForceQuery {
		l.State = LinkInvalid
		l.Target = ""
		l.Fragment = ""
		return
	}
	if u.IsAbs() || u.Host != "" {
		return
	}
	p := u.Path
	last := p[strings.LastIndexByte(p, '/')+1:]
	if strings.ContainsRune(p, 0) || last == "." || last == ".." || strings.Contains(p, "\\") || strings.HasSuffix(p, "/") {
		l.State = LinkInvalid
		l.Target = ""
		l.Fragment = ""
		return
	}
	target := s.entry
	if p != "" {
		var parts []string
		for _, part := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
			switch part {
			case "", ".":
			case "..":
				if len(parts) == 0 {
					l.State = LinkInvalid
					l.Target = ""
					l.Fragment = ""
					return
				}
				parts = parts[:len(parts)-1]
			default:
				parts = append(parts, part)
			}
		}
		target = strings.Join(parts, "/")
	}
	l.Target = target
	l.Fragment = u.Fragment
	if s.document == nil {
		l.State = LinkUnresolved
		l.Reason = "package-inventory-unavailable"
		return
	}
	if target == "mimetype" {
		l.State = LinkUnresolved
		l.Reason = "service-entry-evidence-unavailable"
		for _, b := range []*validation.AssessmentBundle{s.checks.SourceMXL, s.checks.LoadingMXL} {
			if rootMimetypeObserved(b) {
				l.State = LinkAvailable
				l.Reason = "link-not-interpreted"
				break
			}
		}
		return
	}
	l.State = LinkMissing
	if target == s.entry || target == "META-INF/container.xml" {
		l.State = LinkAvailable
		return
	}
	for _, r := range s.resources {
		if r.Path == target {
			l.State = LinkAvailable
			return
		}
	}
}

func (s *inputState) addLink(l InputLink) {
	if s.retain(l, l.Address) && inputGrow(s, &s.links, l.Address) {
		s.links = append(s.links, l)
	}
}

// With the fixed no-retrieval source options, the pinned raw-package graph
// starts sequence at zero, allocates root boundary ID 1, and observes mimetype
// first in observeRawEntries. Its entry fact is 2. Boundary file metadata is
// skipped for an empty retrieval URI. Nested archive facts cannot reuse 2.
// A positive observation is still required; an absent root service entry is
// never inferred missing from the ordinary-resource inventory.
func rootMimetypeObserved(b *validation.AssessmentBundle) bool {
	if b == nil {
		return false
	}
	for i := range b.MimetypeCount() {
		m, ok := b.MimetypeAt(i)
		if ok && m.Entry == 2 && m.ContentComplete.State == validation.EvidenceKnown && m.ContentComplete.Value {
			return true
		}
	}
	return false
}
