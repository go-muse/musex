package harmony

import (
	"slices"

	"github.com/go-muse/musex/duration"
)

func cadentialAt(marks []PhraseMark, section int) bool {
	return slices.ContainsFunc(marks, func(mark PhraseMark) bool {
		return mark.Kind == "cadential-dominant" && mark.First == section
	})
}

func (a *progressionAnalysis) tonicChoices(section int, context TonalContext) []int {
	var out []int
	for i := range a.Sections[section].Choices {
		first, last := a.sectionFrames(section)
		if first.Context.Equal(context) && last.Context.Equal(context) && a.tonalSupport(first, i).tonic() {
			out = append(out, i)
		}
	}
	return out
}

func (a *progressionAnalysis) sectionFrames(section int) (TonalFrame, TonalFrame) {
	indices := a.frames[section]
	return a.Frames[indices[0]], a.Frames[indices[len(indices)-1]]
}

func prolongationRule(s tonalSupport, mark PhraseMark) string {
	switch mark.Kind {
	case "plagal":
		if s.form(4, 5, majorTriad) {
			return rulePhrase
		}
	case "tonic-prolongation":
		switch {
		case s.form(5, 7, majorTriad), s.dominantSeventh():
			return rulePhrase
		case s.form(2, 2, minorSeventh), s.form(2, 2, halfDiminishedSeventh):
			return rulePredominantSeventh
		}
	}
	return ""
}

func (a *progressionAnalysis) prolongationFindings(f TonalFrame, i int, s tonalSupport, marks []PhraseMark) bool {
	matched := false
	for _, mark := range marks {
		if f.Section <= mark.First || f.Section >= mark.Last {
			continue
		}
		if mark.Kind == "plagal" && (mark.First != f.Section-1 || mark.Last != f.Section+1) {
			continue
		}
		rule := prolongationRule(s, mark)
		if rule == "" {
			continue
		}
		for _, left := range a.tonicChoices(f.Section-1, f.Context) {
			for _, right := range a.tonicChoices(f.Section+1, f.Context) {
				status, reason := confirmed, ""
				if mark.Kind == "tonic-prolongation" {
					switch s.reading.Inversion {
					case -1:
						status, reason = insufficient, noInversion
					case 0:
						status, reason = outsideRule, unsupportedForm
					}
				}
				path := []ChoiceRef{{f.Section - 1, left}, {f.Section, i}, {f.Section + 1, right}}
				a.finding("phrase-role", omt, "tonic-prolongation", status, reason, rule, f.Start, f.End, path, nil)
				matched = true
			}
		}
	}
	return matched
}

func (a *progressionAnalysis) phraseFindings(f TonalFrame, i int, s tonalSupport, om functionGroup, marks []PhraseMark) {
	prolongation := a.prolongationFindings(f, i, s, marks)
	if om.group != "PD" {
		return
	}
	if !f.End.Equal(a.Sections[f.Section].End) || !cadentialAt(marks, f.Section+1) {
		if !prolongation {
			a.frameFinding(f, i, "phrase-role", omt, "", insufficient, "no-phrase", rulePhrase)
		}
		return
	}
	_, next := a.boundaryFrames(f.Section)
	if len(next.Degrees) == 0 {
		path := []ChoiceRef{{f.Section, i}, {next.Section, -1}}
		a.finding("phrase-role", omt, "", insufficient, noSupport, rulePhrase, f.Start, f.End, path, nil)
		return
	}
	for j := range next.Degrees {
		target := a.tonalSupport(next, j)
		status, reason := sharedContextReason(f.Context, next.Context)
		if status == "" && target.omtGroup().group != "D" {
			continue
		}
		value := "predominant"
		if status == "" {
			status = confirmed
		} else {
			value = ""
		}
		a.finding("phrase-role", omt, value, status, reason, rulePhrase, f.Start, f.End, []ChoiceRef{{f.Section, i}, {next.Section, j}}, nil)
	}
}

func sharedContextReason(left, right TonalContext) (status, reason string) {
	switch {
	case !left.IsValid() || !right.IsValid():
		return insufficient, noContext
	case !left.Equal(right):
		return insufficient, "changed-context"
	default:
		return "", ""
	}
}

type harmonicTransition struct {
	start, end  duration.Position
	path        []ChoiceRef
	left, right tonalSupport
	from        progressionSupport
	voices      []int
}

func (a *progressionAnalysis) analyzeTransitions(marks []PhraseMark) {
	leftVoices := a.soundsBeforeBoundaries()
	for i := 1; i < len(a.Sections); i++ {
		left, right := a.boundaryFrames(i - 1)
		for j := range left.Degrees {
			for k := range right.Degrees {
				t := harmonicTransition{
					start: a.Sections[i-1].Start, end: right.Start,
					path: []ChoiceRef{{i - 1, j}, {i, k}},
					left: a.tonalSupport(left, j), right: a.tonalSupport(right, k),
					from: a.supports[i-1][j], voices: leftVoices[i],
				}
				a.analyzeTransition(t, marks)
			}
		}
	}
}

func (a *progressionAnalysis) soundsBeforeBoundaries() [][]int {
	out := make([][]int, len(a.Sections))
	for i, s := range a.Sounds {
		first := max(1, a.sectionAt(s.Start)+1)
		for j := first; j < len(a.Sections); j++ {
			if a.Sections[j].Start.Compare(s.End) > 0 {
				break
			}
			out[j] = append(out[j], i)
		}
	}
	return out
}

func (a *progressionAnalysis) analyzeTransition(t harmonicTransition, marks []PhraseMark) {
	observed := a.observeMotions(t)
	for _, school := range []string{omt, am} {
		status, reason := transitionAvailability(t)
		value, rule := "", ruleEvidence
		if status == "" {
			status = confirmed
			if school == omt {
				value, status, reason, rule = a.omtTransition(t, marks)
			} else {
				value, rule = a.amTransition(t)
			}
		}
		a.finding("transition", school, value, status, reason, rule, t.start, t.end, t.path, nil)
		if contextStatus, _ := sharedContextReason(t.left.context, t.right.context); contextStatus == "" {
			if unavailable, _ := t.left.unavailable(); unavailable == "" {
				a.compareResolutions(t, school, observed)
			}
		}
	}
}

func transitionAvailability(t harmonicTransition) (status, reason string) {
	if status, reason = sharedContextReason(t.left.context, t.right.context); status != "" {
		return status, reason
	}
	if status, reason = t.left.unavailable(); status != "" {
		return status, reason
	}
	return t.right.unavailable()
}

func (a *progressionAnalysis) omtTransition(t harmonicTransition, marks []PhraseMark) (value, status, reason, rule string) {
	left, right := t.left.omtGroup(), t.right.omtGroup()
	li, ri := t.path[0].Section, t.path[1].Section
	var hasAlternative bool
	for _, mark := range marks {
		switch a.transitionProlongation(t, mark) {
		case confirmed:
			return "tonic-prolongation", confirmed, "", rulePhrase
		case alternative:
			hasAlternative = true
		}
	}
	if hasAlternative {
		return "tonic-prolongation", alternative, "competing-readings", rulePhrase
	}
	switch {
	case left.group == "PD" && right.group == "D":
		return "prepare-dominant", confirmed, "", left.rule
	case left.group == "D" && t.right.tonic():
		return "resolve-tonic", confirmed, "", left.rule
	case left.group == "D" && cadentialAt(marks, li) && (t.left.dominantSeventh() || t.left.form(5, 7, majorTriad)) &&
		(t.right.form(6, 9, minorTriad) || t.right.form(6, 8, majorTriad)):
		return "deceptive", confirmed, "", "tonal-function/inv-27"
	case left.group == "PD" && right.group == "PD" && left.strength == "weak" && right.strength == "strong":
		return "other", confirmed, "", left.rule
	case cadentialAt(marks, ri):
		return "other", confirmed, "", rulePhrase
	default:
		return "other", confirmed, "", ruleEvidence
	}
}

func (a *progressionAnalysis) transitionProlongation(t harmonicTransition, mark PhraseMark) string {
	li, ri := t.path[0].Section, t.path[1].Section
	var middle tonalSupport
	var sibling, center int
	switch {
	case t.left.tonic() && ri < mark.Last && li >= mark.First:
		middle, sibling, center = t.right, ri+1, ri
	case t.right.tonic() && li > mark.First && ri <= mark.Last:
		middle, sibling, center = t.left, li-1, li
	default:
		return ""
	}
	if prolongationRule(middle, mark) == "" ||
		(mark.Kind == "tonic-prolongation" && middle.reading.Inversion <= 0) ||
		(mark.Kind == "plagal" && (mark.First != center-1 || mark.Last != center+1)) {
		return ""
	}
	// The pair confirms prolongation only when every reading at the third
	// position supplies the required tonic. Phrase-role findings record the
	// individual complete paths that support the role.
	n := len(a.tonicChoices(sibling, middle.context))
	switch {
	case n == 0:
		return ""
	case n < len(a.Sections[sibling].Choices):
		return alternative
	default:
		return confirmed
	}
}

func (a *progressionAnalysis) amTransition(t harmonicTransition) (value, rule string) {
	left := t.left.amGroup(t.from)
	right := t.right.amGroup(a.supports[t.path[1].Section][t.path[1].Choice])
	switch {
	case left.rule == ruleSubdominantSeventh && t.right.tonic():
		return "resolve-tonic", ruleSubdominantSeventh
	case left.group == "S" && (t.right.principal() == "D" || t.right.principal() == "d"):
		return "prepare-dominant", left.rule
	case left.group == "S" && t.right.dominantSeventh() && right.group == "D":
		return "prepare-dominant", rulePrincipal
	case left.group == "D" && t.right.tonic() && (t.left.dominantSeventh() || t.left.leadingSeventhAM() || t.left.principal() == "D"):
		return "resolve-tonic", left.rule
	default:
		return "other", ruleEvidence
	}
}
