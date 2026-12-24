// Public-only pinned-source probe for Issue 203's ordinal provenance gate.
// Run with "full" to print all source-origin DTOs and the full report metadata
// (compound contexts are emitted separately, avoiding opaque Atomic wrappers).
package main

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	mx "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
)

func main() {
	for _, tc := range []struct {
		kind   string
		future bool
	}{{"entity", false}, {"entity", true}, {"dtd", false}} {
		future := tc.future
		child := `<note id="a"><pitch><step>C</step><octave>4</octave></pitch><duration>1.00000000000000000001</duration><voice>1</voice><type>quarter</type><beam number="1">begin</beam><beam number="1">end</beam></note>`
		if future {
			child = strings.Replace(child, "</pitch>", "</pitch><future/>", 1)
		}
		declaration := `<!ENTITY n '` + child + `'>`
		body := `&n;`
		if tc.kind == "dtd" {
			declaration = `<!ATTLIST note print-object CDATA "yes">`
			body = child
		}
		text := `<!DOCTYPE score-partwise [` + declaration + `]><score-partwise version="4.0"><part-list><score-part id="P1"><part-name>Part</part-name></score-part></part-list><part id="P1"><measure number="1"><attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>` + body + `</measure></part></score-partwise>`
		opts := mx.SourceOptions{Profile: mx.ProfileSourceSemantics, Context: validation.ContextFamilySourceOrigins, Dictionaries: &mx.DictionaryOptions{Source: mx.BundledDictionarySource(), Selections: []validation.DictionarySelection{{Manifest: validation.DictionaryManifestSMuFL14Canonical, Relations: []validation.DictionaryRelation{validation.DictionaryRelationCanonicalName}}, {Manifest: validation.DictionaryManifestIPARepresentation2015Unicode13, Relations: []validation.DictionaryRelation{validation.DictionaryRelationIPARepresentation}}}}}
		report, err := mx.InspectXML(context.Background(), strings.NewReader(text), opts)
		fmt.Printf("kind=%s future=%v err=%v requested=%v syntax=%s conformance=%s inputComplete=%v assessmentComplete=%v truncated=%v counts=%+v blocking=%d model=%d\n", tc.kind, future, err, report.Requested, report.Syntax, report.Conformance, report.InputComplete, report.AssessmentComplete, report.DiagnosticsTruncated, report.Counts, report.BlockingProblems, report.ModelFailures)
		for _, r := range report.Profile.Required {
			if strings.HasPrefix(string(r.ID), "MX40-XSD-") {
				fmt.Printf("required %s rev%d\n", r.ID, r.Revision)
			}
		}
		for _, s := range report.Profile.Support {
			if strings.HasPrefix(string(s.Rule.ID), "MX40-XSD-") {
				fmt.Printf("support %s rev%d %s %s\n", s.Rule.ID, s.Rule.Revision, s.State, s.Reason)
			}
		}
		for _, f := range report.Findings {
			if tc.future && !(strings.HasPrefix(string(f.Rule.ID), "MX40-XSD-") || f.Rule.ID == "MX40-LOCAL-beam-number-distinct") {
				continue
			}
			fmt.Printf("finding %s rev%d %s reason=%s path=%s category=%s\n", f.Rule.ID, f.Rule.Revision, f.Outcome, f.Reason, f.Location.Path, f.Category)
		}
		shown := false
		for _, c := range report.Context {
			if c.SourceOrigin != nil && string(c.SourceOrigin.Kind) != "physical" && (!shown || (len(os.Args) > 1 && os.Args[1] == "full")) {
				shown = true
				b, e := json.Marshal(c.SourceOrigin)
				if e != nil {
					panic(e)
				}
				fmt.Println("origin", string(b))
			}
		}
		loaded, e := mx.DecodeAssessed(context.Background(), strings.NewReader(text), mx.DecodeAssessmentOptions{SourceValues: true, Lenient: true})
		fmt.Printf("loaded document=%T err=%v\n", loaded.Document, e)
		if len(os.Args) > 1 && os.Args[1] == "full" {
			b, e := json.Marshal(map[string]any{"Requested": report.Requested, "Profile": report.Profile, "Target": report.Target, "Syntax": report.Syntax, "Conformance": report.Conformance, "AssessmentComplete": report.AssessmentComplete, "InputComplete": report.InputComplete, "Counts": report.Counts, "BlockingProblems": report.BlockingProblems, "ModelFailures": report.ModelFailures, "Findings": report.Findings, "Rules": report.Rules, "DiagnosticsTruncated": report.DiagnosticsTruncated, "Terminal": report.Terminal})
			if e != nil {
				panic(e)
			}
			fmt.Println("FULL", string(b))
		}
	}
}
