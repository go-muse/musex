package musicxml

import (
	"net/url"
	"strings"
)

// buildLinks resolves only occurrences present in the returned model/envelope.
func (s *inputState) buildLinks() {
	if !s.retention.charge(int64(len(s.resources)+2), int64(len(s.resources)+2)*64+128, InputAddress{Entry: s.entry}) {
		return
	}
	inventory := make(map[string]bool, len(s.resources)+2)
	if s.kind == InputMXL && s.document != nil {
		inventory[s.entry] = true
		inventory["META-INF/container.xml"] = true
		for _, r := range s.resources {
			inventory[r.Path] = true
		}
	}
	for _, f := range s.fields {
		if f.Field != "Href" || f.Text == nil {
			continue
		}
		p := f.Address.Path
		if i := strings.LastIndex(p, "/@"); i >= 0 {
			p = p[:i]
		}
		start := 0
		clark := false
		for i, r := range p {
			if r == '{' {
				clark = true
			}
			if r == '}' {
				clark = false
			}
			if r == '/' && !clark {
				start = i + 1
			}
		}
		element, _, _ := strings.Cut(p[start:], "[")
		if i := strings.LastIndex(element, "}"); i >= 0 {
			element = element[i+1:]
		}
		out := InputLink{Address: f.Address, Element: element, Href: *f.Text, State: LinkUnresolved, Interpretation: CheckNotPerformed, Reason: "package-inventory-unavailable"}
		s.resolveModelLink(&out, inventory)
		s.addLink(out)
	}
}
func (s *inputState) resolveModelLink(l *InputLink, inventory map[string]bool) {
	text := strings.Join(strings.FieldsFunc(l.Href, func(r rune) bool { return r == ' ' || r == '\t' || r == '\r' || r == '\n' }), " ")
	u, err := url.Parse(text)
	if err != nil || u.RawQuery != "" || u.ForceQuery {
		l.State = LinkInvalid
		l.Reason = "invalid-link"
		return
	}
	if u.IsAbs() || u.Host != "" {
		l.State = LinkExternal
		l.Reason = "external-link"
		return
	}
	p := u.Path
	last := p[strings.LastIndexByte(p, '/')+1:]
	if strings.ContainsRune(p, 0) || strings.Contains(p, "\\") || strings.HasSuffix(p, "/") || last == "." || last == ".." {
		l.State = LinkInvalid
		l.Reason = "invalid-link"
		return
	}
	if s.kind != InputMXL {
		l.Target = p
		l.Fragment = u.Fragment
		return
	}
	target := s.entry
	if p != "" {
		var parts []string
		if l.Element != "part-link" && !strings.HasPrefix(p, "/") {
			if i := strings.LastIndexByte(s.entry, '/'); i >= 0 {
				parts = strings.Split(s.entry[:i], "/")
			}
		}
		for _, part := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
			switch part {
			case "", ".":
			case "..":
				if len(parts) == 0 {
					l.State = LinkInvalid
					l.Reason = "invalid-link"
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
	if s.kind != InputMXL || s.document == nil {
		return
	}
	if target == "mimetype" {
		l.Reason = "service-entry-evidence-unavailable"
		return
	}
	l.Reason = "link-not-interpreted"
	l.State = LinkMissing
	if inventory[target] {
		l.State = LinkAvailable
	}
}
func (s *inputState) addLink(l InputLink) {
	if s.retain(l, l.Address) && inputGrow(s, &s.links, l.Address) {
		s.links = append(s.links, l)
	}
}
