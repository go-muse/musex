package harmony

import (
	"slices"

	"github.com/go-muse/musex/internal/chordform"
	"github.com/go-muse/musex/spelling"
)

const (
	majorTriad            = "triad-major"
	minorTriad            = "triad-minor"
	diminishedTriad       = "triad-diminished"
	dominantSeventh       = "seventh-major-minor"
	minorSeventh          = "seventh-minor-minor"
	majorSeventh          = "seventh-major-major"
	halfDiminishedSeventh = "seventh-half-diminished"
	diminishedSeventh     = "seventh-diminished"
)

const (
	ruleDegrees            = "progression/ГС-1"
	ruleLine               = "progression/ГС-2"
	ruleEvidence           = "progression/ГС-3"
	ruleMajorOMT           = "tonal-function/inv-18"
	ruleMinorOMT           = "tonal-function/inv-19"
	ruleDominantOMT        = "tonal-function/inv-20"
	rulePredominantSeventh = "tonal-function/inv-21"
	rulePrincipal          = "tonal-function/inv-22"
	ruleDominantAM         = "tonal-function/inv-23"
	ruleSubdominantSeventh = "tonal-function/inv-24"
	ruleComposition        = "tonal-function/inv-5"
	ruleKinship            = "tonal-function/var-8"
	rulePhrase             = "tonal-function/var-17"
)

type tonalMode uint8

const (
	otherMode tonalMode = iota
	naturalMajor
	harmonicMajor
	melodicMajor
	naturalMinor
	harmonicMinor
	melodicMinor
)

func (m tonalMode) minor() bool { return m >= naturalMinor }

var modeBySteps = map[[7]int]tonalMode{
	{0, 2, 4, 5, 7, 9, 11}: naturalMajor,
	{0, 2, 4, 5, 7, 8, 11}: harmonicMajor,
	{0, 2, 4, 5, 7, 8, 10}: melodicMajor,
	{0, 2, 3, 5, 7, 8, 10}: naturalMinor,
	{0, 2, 3, 5, 7, 8, 11}: harmonicMinor,
	{0, 2, 3, 5, 7, 9, 11}: melodicMinor,
}

type tonalSupport struct {
	context TonalContext
	mode    tonalMode
	reading *Reading
	degree  RootDegree
	roots   []RootDegree
}

func (a *progressionAnalysis) tonalSupport(f TonalFrame, i int) tonalSupport {
	d := f.Degrees[i]
	var steps [7]int
	if f.Context.IsValid() {
		for j, ref := range f.Context.references {
			steps[j] = chordform.Distance(f.Context.references[0], ref, j+1)
		}
	}
	return tonalSupport{f.Context, modeBySteps[steps], a.Sections[f.Section].Choices[i].Reading, d.Reading.Degree, d.Roots}
}

func (s tonalSupport) unavailable() (status, reason string) {
	switch {
	case !s.context.IsValid():
		return insufficient, noContext
	case s.reading == nil:
		count := 0
		for _, root := range s.roots {
			if root.Number != 0 {
				count++
			}
		}
		switch count {
		case 0:
			return insufficient, noRoot
		case 1:
			return outsideRule, unsupportedForm
		default:
			return insufficient, "competing-readings"
		}
	case s.degree.Number == 0:
		return insufficient, noRoot
	case s.mode == otherMode:
		return outsideRule, unsupportedForm
	default:
		return "", ""
	}
}

func (s tonalSupport) form(degree, semitones int, kind string) bool {
	return s.reading != nil && s.degree.Number == degree && s.reading.Kind == kind &&
		chordform.Distance(s.context.references[0], s.reading.Root, degree) == semitones
}

func (s tonalSupport) diatonicKind(offset int) string {
	switch offset {
	case 2:
		if s.mode == naturalMajor || s.mode == melodicMinor {
			return minorSeventh
		}
		return halfDiminishedSeventh
	case 7:
		if s.mode == naturalMinor || s.mode == melodicMajor {
			return minorTriad
		}
		return majorTriad
	case 5:
		if s.mode == naturalMajor || s.mode == melodicMinor {
			return majorTriad
		}
		return minorTriad
	default:
		if s.mode.minor() {
			return minorTriad
		}
		return majorTriad
	}
}

func (s tonalSupport) tonic() bool {
	return s.form(1, 0, s.diatonicKind(0))
}

func (s tonalSupport) dominantSeventh() bool { return s.form(5, 7, dominantSeventh) }

func (s tonalSupport) leadingSeventh() bool {
	return s.form(7, 11, diminishedSeventh) || s.form(7, 11, halfDiminishedSeventh)
}

type functionGroup struct {
	group, strength, rule string
}

func (s tonalSupport) omtGroup() functionGroup {
	switch {
	case s.mode == melodicMajor:
		return functionGroup{}
	case s.dominantSeventh() || s.leadingSeventh():
		return functionGroup{"D", "", ruleDominantOMT}
	case s.tonic():
		if s.mode.minor() {
			return functionGroup{"T", "", ruleMinorOMT}
		}
		return functionGroup{"T", "", ruleMajorOMT}
	case s.mode.minor():
		return s.minorOMT()
	default:
		return s.majorOMT()
	}
}

func (s tonalSupport) majorOMT() functionGroup {
	switch {
	case s.form(5, 7, majorTriad), s.form(7, 11, diminishedTriad):
		return functionGroup{"D", "", ruleMajorOMT}
	case s.mode != naturalMajor:
		return functionGroup{}
	case s.form(2, 2, minorTriad), s.form(4, 5, majorTriad):
		return functionGroup{"PD", "strong", ruleMajorOMT}
	case s.form(3, 4, minorTriad), s.form(6, 9, minorTriad):
		return functionGroup{"PD", "weak", ruleMajorOMT}
	case s.form(2, 2, minorSeventh), s.form(4, 5, majorSeventh):
		return functionGroup{"PD", "strong", rulePredominantSeventh}
	case s.form(3, 4, minorSeventh), s.form(6, 9, minorSeventh):
		return functionGroup{"PD", "weak", rulePredominantSeventh}
	default:
		return functionGroup{}
	}
}

func (s tonalSupport) minorOMT() functionGroup {
	switch {
	case s.form(5, 7, majorTriad), s.form(7, 11, diminishedTriad):
		return functionGroup{"D", "", ruleMinorOMT}
	case s.form(2, 2, diminishedTriad), s.form(4, 5, minorTriad):
		return functionGroup{"PD", "strong", ruleMinorOMT}
	case s.form(3, 3, majorTriad), s.form(6, 8, majorTriad), s.form(7, 10, majorTriad):
		return functionGroup{"PD", "weak", ruleMinorOMT}
	case s.form(2, 2, halfDiminishedSeventh), s.form(4, 5, minorSeventh):
		return functionGroup{"PD", "strong", rulePredominantSeventh}
	case s.form(3, 3, majorSeventh), s.form(6, 8, majorSeventh):
		return functionGroup{"PD", "weak", rulePredominantSeventh}
	default:
		return functionGroup{}
	}
}

func (s tonalSupport) principal() string {
	switch {
	case s.tonic():
		if s.mode.minor() {
			return "t"
		}
		return "T"
	case s.form(4, 5, s.diatonicKind(5)):
		if s.reading.Kind == minorTriad {
			return "s"
		}
		return "S"
	case s.form(5, 7, s.diatonicKind(7)):
		if s.reading.Kind == minorTriad {
			return "d"
		}
		return "D"
	default:
		return ""
	}
}

func (s tonalSupport) composition(c progressionSupport) string {
	if s.mode != naturalMajor {
		return ""
	}
	switch s.reading.Kind {
	case majorTriad, minorTriad, diminishedTriad:
	default:
		return ""
	}
	refs := s.context.references
	for name := range c.names {
		if !slices.Contains(refs[:], name) {
			return ""
		}
	}
	if _, ok := c.names[refs[6]]; ok {
		return "D"
	}
	if _, ok := c.names[refs[5]]; ok {
		return "S"
	}
	return ""
}

func (s tonalSupport) amGroup(c progressionSupport) functionGroup {
	switch s.principal() {
	case "T", "t":
		return functionGroup{"T", "", rulePrincipal}
	case "S", "s":
		return functionGroup{"S", "", rulePrincipal}
	case "D", "d":
		return functionGroup{"D", "", rulePrincipal}
	}
	switch {
	case s.form(2, 2, s.diatonicKind(2)):
		return functionGroup{"S", "", ruleSubdominantSeventh}
	case s.dominantSeventh() && s.mode != naturalMinor && s.mode != melodicMajor:
		return functionGroup{"D", "", ruleDominantAM}
	case s.leadingSeventhAM():
		return functionGroup{"D", "", ruleDominantAM}
	}
	if result := s.composition(c); result != "" {
		return functionGroup{result, "", ruleComposition}
	}
	return functionGroup{}
}

func (s tonalSupport) leadingSeventhAM() bool {
	switch s.mode {
	case naturalMajor, melodicMinor:
		return s.form(7, 11, halfDiminishedSeventh)
	case harmonicMajor, harmonicMinor:
		return s.form(7, 11, diminishedSeventh)
	default:
		return false
	}
}

func (a *progressionAnalysis) analyzeFunctions(marks []PhraseMark) {
	for _, f := range a.Frames {
		if len(f.Degrees) == 0 {
			for _, school := range []string{omt, am} {
				a.frameFinding(f, -1, "group", school, "", insufficient, noSupport, ruleEvidence)
			}
			continue
		}
		for i, d := range f.Degrees {
			s := a.tonalSupport(f, i)
			a.projectionFindings(f, i, s, d)
			status, reason := s.unavailable()
			if status != "" {
				for _, school := range []string{omt, am} {
					a.frameFinding(f, i, "group", school, "", status, reason, ruleEvidence)
				}
				continue
			}
			c := a.supports[f.Section][i]
			om := s.omtGroup()
			a.groupFinding(f, i, omt, om)
			a.groupFinding(f, i, am, s.amGroup(c))
			a.amFunctionDetails(f, i, s, c)
			a.phraseFindings(f, i, s, om, marks)
		}
	}
}

func (a *progressionAnalysis) frameFinding(f TonalFrame, choice int, kind, school, value, status, reason, rule string) {
	a.finding(kind, school, value, status, reason, rule, f.Start, f.End, []ChoiceRef{{f.Section, choice}}, nil)
}

func (a *progressionAnalysis) groupFinding(f TonalFrame, choice int, school string, group functionGroup) {
	if group.group == "" {
		a.frameFinding(f, choice, "group", school, "", outsideRule, unsupportedForm, "tonal-function/gap-4")
		return
	}
	a.frameFinding(f, choice, "group", school, group.group, confirmed, "", group.rule)
	if group.strength != "" {
		a.frameFinding(f, choice, "pd-strength", school, group.strength, confirmed, "", group.rule)
	}
}

func (a *progressionAnalysis) projectionFindings(f TonalFrame, choice int, s tonalSupport, d SupportDegrees) {
	if !f.Context.IsValid() {
		a.frameFinding(f, choice, "degree", "", "", insufficient, noContext, ruleDegrees)
		a.frameFinding(f, choice, "roman", "", "", insufficient, noContext, ruleDegrees)
	} else if s.degree.Number == 0 && !slices.ContainsFunc(d.Roots, func(root RootDegree) bool { return root.Number != 0 }) {
		a.frameFinding(f, choice, "degree", "", "", insufficient, noRoot, ruleDegrees)
		a.frameFinding(f, choice, "roman", "", "", insufficient, noRoot, ruleDegrees)
	} else if d.Reading.Roman == "" {
		if s.reading != nil && s.reading.Inversion < 0 {
			a.frameFinding(f, choice, "roman", "", "", insufficient, noInversion, ruleDegrees)
		} else {
			a.frameFinding(f, choice, "roman", "", "", outsideRule, unsupportedForm, ruleDegrees)
		}
	}
	if s.reading == nil || s.reading.Inversion < 0 {
		a.frameFinding(f, choice, "inversion", "", "", insufficient, noInversion, ruleDegrees)
	}
}

func (a *progressionAnalysis) amFunctionDetails(f TonalFrame, choice int, s tonalSupport, c progressionSupport) {
	if value := s.principal(); value != "" {
		a.frameFinding(f, choice, "principal", am, value, confirmed, "", rulePrincipal)
	}
	if value := s.composition(c); value != "" {
		a.frameFinding(f, choice, "composition", am, value, confirmed, "", ruleComposition)
	}
	if s.mode == naturalMajor && (s.form(3, 4, minorTriad) || s.form(6, 9, minorTriad)) {
		a.frameFinding(f, choice, "kinship", am, "conditional-tonic", confirmed, "", ruleKinship)
	}
}

func (s tonalSupport) nameAt(degree int) spelling.Spelling {
	return s.context.references[degree-1]
}
