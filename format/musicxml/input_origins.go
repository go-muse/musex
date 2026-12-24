package musicxml

import (
	"reflect"
	"slices"
	"strings"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
)

type inputOriginFact struct {
	origin   validation.SourceOriginContextResult
	location *validation.Location
}

func sourceSchemaComplete(r validation.Report, root string) bool {
	if !r.Requested || r.Target != validation.TargetSource || r.Syntax != validation.SyntaxWellFormed || !r.InputComplete || !r.AssessmentComplete || r.Terminal != nil || r.DiagnosticsTruncated {
		return false
	}
	assembly := "musicxml"
	if root == "opus" {
		assembly = "opus"
	}
	keys := make(map[validation.RuleKey]bool, 6)
	for _, suffix := range []string{"binding", "declaration", "attributes", "scalar", "content", "identity"} {
		key := validation.RuleKey{ID: validation.RuleID("MX40-XSD-" + assembly + "-" + suffix), Revision: 2}
		required, supported := false, false
		for _, k := range r.Profile.Required {
			if k == key {
				required = true
			}
		}
		for _, s := range r.Profile.Support {
			if s.Rule == key && s.State == validation.ImplementationAvailable {
				supported = true
			}
		}
		if !required || !supported {
			return false
		}
		keys[key] = true
	}
	for _, f := range r.Findings {
		if keys[f.Rule] && f.Outcome != validation.OutcomePass && f.Outcome != validation.OutcomeNotApplicable {
			return false
		}
	}
	return true
}
func (s *inputState) prepareOrigins(doc gomusicxml.Document) {
	s.origins = make(map[inputKey]inputOriginFact)
	var primary []*sourceElement
	sourceTree(s.root, reflect.ValueOf(doc), nil, []SourceStep{{Element: s.root, Ordinal: 1}}, &primary)
	for _, r := range s.inputReports() {
		// Only the independent inspection carries requested source origins.
		if r.Target != validation.TargetSource {
			continue
		}
		paths := make(map[validation.NodeRef]inputKey)
		var elements []validation.SourceOriginContextResult
		for _, c := range r.Context {
			o := c.SourceOrigin
			if o == nil || o.Subject != c.Subject {
				continue
			}
			if o.Attribute == nil {
				elements = append(elements, *o)
				if o.Physical.State == validation.EvidenceKnown {
					paths[o.Subject] = inputKey{o.Physical.Value.Entry, expandedInputPath(o.Physical.Value.Path)}
				}
			}
		}
		slices.SortFunc(elements, func(a, b validation.SourceOriginContextResult) int {
			if a.Subject.Node < b.Subject.Node {
				return -1
			}
			if a.Subject.Node > b.Subject.Node {
				return 1
			}
			return 0
		})
		bijection := sourceSchemaComplete(r, s.root) && len(elements) == len(primary) && len(elements) > 0
		if bijection {
			document := elements[0].Subject.DocumentID
			root := elements[0]
			// Ordinal composition requires a positive primary-document anchor.
			// Physical joins below remain valid even without this proof.
			if root.Physical.State != validation.EvidenceKnown || root.Physical.Value.Entry != s.entry || expandedInputPath(root.Physical.Value.Path) != "/"+s.root {
				bijection = false
			}
			for j, o := range elements {
				if o.Subject.DocumentID != document || uint64(o.Subject.Node) != uint64(j+1) {
					bijection = false
					break
				}
				if o.Physical.State == validation.EvidenceKnown && (o.Physical.Value.Entry != s.entry || expandedInputPath(o.Physical.Value.Path) != primary[j].inputPath()) {
					bijection = false
					break
				}
			}
		}
		if bijection {
			for j, o := range elements {
				paths[o.Subject] = inputKey{s.entry, primary[j].inputPath()}
			}
		}
		for _, c := range r.Context {
			o := c.SourceOrigin
			if o == nil || o.Subject != c.Subject {
				continue
			}
			key := paths[o.Subject]
			path, entry := key.path, key.entry
			var loc *validation.Location
			if o.Physical.State == validation.EvidenceKnown {
				v := o.Physical.Value
				path = expandedInputPath(v.Path)
				entry = v.Entry
				loc = new(inputCopy(v))
			} else if path != "" && o.Attribute != nil {
				q := o.Attribute.Local
				if o.Attribute.Space != "" {
					q = "{" + o.Attribute.Space + "}" + q
				}
				path += "/@" + q
			}
			if path == "" {
				continue
			}
			s.origins[inputKey{entry, path}] = inputOriginFact{origin: *o, location: loc}
		}
	}
}
func (s *inputState) sourceOrigin(f *InputField) {
	if f.Presence == PresenceAbsent {
		return
	}
	fact, ok := s.origins[inputKey{f.Address.Entry, f.Address.Path}]
	if !ok {
		if f.Reason == "" {
			f.Reason = "source-origin-unavailable"
		}
		return
	}
	o := fact.origin
	f.Presence = PresencePresent
	if f.Reason == "source-presence-unavailable" {
		f.Reason = ""
	}
	f.OriginEvidence = new(inputCopy(o))
	if fact.location != nil {
		f.Location = new(inputCopy(*fact.location))
	}
	switch o.Kind {
	case validation.SourceOriginPhysical:
		if o.Specified.State == validation.EvidenceKnown && o.Specified.Value && o.Physical.State == validation.EvidenceKnown && o.AncestryComplete.State == validation.EvidenceKnown && o.AncestryComplete.Value && len(o.Ancestry) == 0 {
			f.Origin = OriginWritten
		}
	case validation.SourceOriginDefault:
		f.Origin = OriginDTDDefault
	case validation.SourceOriginEntity:
		f.Origin = OriginEntity
	}
	if f.Origin == OriginUnknown {
		f.Reason = "source-origin-components-unavailable"
	} else if strings.HasPrefix(f.Reason, "source-origin-") {
		f.Reason = ""
	}
}
