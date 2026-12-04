package harmony

import (
	"slices"

	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/spelling"
)

const (
	ruleDominantMotion = "tonal-function/inv-25"
	ruleLeadingMotion  = "tonal-function/inv-26"
	ruleObservedMotion = "tonal-function/inv-27"
	unknownSpacing     = "unknown-spacing"
)

type lineMotion struct {
	motion ResolutionMotion
	sounds []int
	reason string
}

func (a *progressionAnalysis) observeMotions(t harmonicTransition) []lineMotion {
	var out []lineMotion
	for _, from := range t.voices {
		m := a.motionAcross(t, from)
		value, status := "observed", confirmed
		if m.reason != "" {
			value, status = "", insufficient
		}
		f := a.finding("observed-motion", "", value, status, m.reason, ruleObservedMotion, t.start, t.end, t.path, m.sounds)
		if m.reason == "" {
			f.Motion = new(m.motion)
		}
		out = append(out, m)
	}
	return out
}

func (a *progressionAnalysis) motionAcross(t harmonicTransition, from int) lineMotion {
	s := a.Sounds[from]
	m := lineMotion{sounds: []int{from}}
	m.motion.Member = t.from.names[s.Pitch.Spelling()]
	m.motion.From = degreeOf(t.left.context, s.Pitch.Spelling())
	if s.End.Compare(t.end) > 0 {
		m.motion.Direction = "held"
		m.motion.To = degreeOf(t.right.context, s.Pitch.Spelling())
		return m
	}
	to := a.next[from]
	if to < 0 {
		m.reason = lineReason(to)
		return m
	}
	m.sounds = append(m.sounds, to)
	m.motion.To = degreeOf(t.right.context, a.Sounds[to].Pitch.Spelling())
	m.motion.Direction = motionDirection(a.observation[from], a.observation[to])
	return m
}

func lineReason(link int) string {
	if link == ambiguous {
		return ambiguousLine
	}
	return noLine
}

func degreeOf(context TonalContext, name spelling.Spelling) RootDegree {
	if !context.IsValid() {
		return RootDegree{}
	}
	// Both values have already been checked for whole accidentals and the
	// context contains every letter exactly once.
	degree, _ := context.rootDegree(name)
	return degree
}

func motionDirection(from, to observation) string {
	switch compareHeight(from, to) {
	case -1:
		return "up"
	case 1:
		return "down"
	default:
		return "held"
	}
}

type expectedRule struct {
	motion                ResolutionMotion
	value, status, reason string
}

func (t harmonicTransition) expectation(member, target int, direction string) expectedRule {
	c := t.left.context
	f, _ := formulaFor(t.left.reading.Kind)
	for _, i := range f.members {
		if i.Degree == member {
			name, _ := i.Name(t.left.reading.Root)
			return expectedRule{
				motion: ResolutionMotion{member, degreeOf(c, name), degreeOf(c, t.left.nameAt(target)), direction},
				value:  "typical", status: confirmed,
			}
		}
	}
	return expectedRule{}
}

func (a *progressionAnalysis) compareResolutions(t harmonicTransition, school string, observed []lineMotion) {
	left := t.left
	var rules []expectedRule
	var rule string
	switch {
	case left.dominantSeventh() && t.supportsDominantModel(school):
		rules, rule = a.dominantRules(t, school), ruleDominantMotion
	case (school == omt && left.leadingSeventh() && t.supportsDominantModel(school)) || (school == am && left.leadingSeventhAM()):
		rules, rule = a.leadingRules(t, school), ruleLeadingMotion
	default:
		return
	}
	for _, r := range rules {
		f := a.finding("expected-motion", school, r.value, r.status, r.reason, rule, t.start, t.end, t.path, nil)
		if r.motion.Member != 0 {
			f.Motion = new(r.motion)
		}
	}
	a.matchMotions(t, school, observed, rules, rule)
}

func (t harmonicTransition) supportsDominantModel(school string) bool {
	if school == omt {
		return t.left.omtGroup().group == "D"
	}
	return t.left.amGroup(t.from).group == "D"
}

func (a *progressionAnalysis) dominantRules(t harmonicTransition, school string) []expectedRule {
	rules := []expectedRule{
		t.expectation(3, 1, "up"), t.expectation(5, 1, "down"), t.expectation(7, 3, "down"),
	}
	switch t.left.reading.Inversion {
	case -1:
		missing := t.expectation(1, 1, "either")
		missing.motion.To, missing.motion.Direction = RootDegree{}, ""
		missing.value, missing.status, missing.reason = "", insufficient, noInversion
		rules = append(rules, missing)
	case 0:
		rules = append(rules, t.expectation(1, 1, "either"))
	default:
		rules = append(rules, t.expectation(1, 5, "held"))
	}
	if t.left.reading.Inversion != 0 {
		return rules
	}
	freeThird := t.expectation(3, 5, "down")
	freeThird.value, freeThird.status = "alternative", alternative
	known, allowed := a.allowsFreeThird(t, school)
	if !known {
		freeThird.status, freeThird.reason = insufficient, unknownSpacing
	} else if !allowed {
		freeThird.status, freeThird.reason = outsideRule, unsupportedForm
	}
	return append(rules, freeThird)
}

func (a *progressionAnalysis) leadingRules(t harmonicTransition, school string) []expectedRule {
	thirdTarget, thirdDirection := 1, "down"
	if school == am {
		thirdTarget, thirdDirection = 3, "up"
	}
	rules := []expectedRule{
		t.expectation(1, 1, "up"), t.expectation(3, thirdTarget, thirdDirection),
		t.expectation(5, 3, "down"), t.expectation(7, 5, "down"),
	}
	if school != am {
		return rules
	}
	downThird := t.expectation(3, 1, "down")
	downThird.value, downThird.status = "alternative", alternative
	known, allowed := a.allowsWideLeadingSeventh(t)
	if !known {
		downThird.status, downThird.reason = insufficient, unknownSpacing
	} else if !allowed {
		downThird.status, downThird.reason = outsideRule, unsupportedForm
	}
	return append(rules, downThird)
}

func (a *progressionAnalysis) orderedVoicing(t harmonicTransition) ([]int, map[int]int, bool) {
	if len(t.voices) != 4 {
		return nil, nil, false
	}
	indices := slices.Clone(t.voices)
	slices.SortFunc(indices, func(i, j int) int { return compareObservation(a.observation[i], a.observation[j]) })
	roles := make(map[int]int, 4)
	voices := make(map[lineBoundary]bool, 4)
	for _, i := range indices {
		s := a.Sounds[i]
		src := s.Sources[0].Source
		key := lineBoundary{part: src.Part, voice: src.Occurrence.Place.Voice}
		member := t.from.names[s.Pitch.Spelling()]
		if member == 0 || voices[key] {
			return nil, nil, false
		}
		voices[key] = true
		roles[member] = i
	}
	return indices, roles, len(roles) == 4
}

func (a *progressionAnalysis) allowsFreeThird(t harmonicTransition, school string) (known, allowed bool) {
	ordered, roles, complete := a.orderedVoicing(t)
	if !complete {
		return false, false
	}
	bass, third, upper := ordered[0], roles[3], ordered[len(ordered)-1]
	if t.from.names[a.Sounds[bass].Pitch.Spelling()] != 1 ||
		compareHeight(a.observation[bass], a.observation[third]) >= 0 ||
		compareHeight(a.observation[third], a.observation[upper]) >= 0 {
		return true, false
	}
	if school == am {
		if soundingGap(a.observation[bass], a.observation[third]) < 12 {
			return true, false
		}
	}
	return true, true
}

func (a *progressionAnalysis) allowsWideLeadingSeventh(t harmonicTransition) (known, allowed bool) {
	ordered, roles, complete := a.orderedVoicing(t)
	if !complete {
		return false, false
	}
	for i := 1; i < len(ordered); i++ {
		x, y := a.Sounds[ordered[i-1]].Pitch, a.Sounds[ordered[i]].Pitch
		written, err := interval.BetweenPitches(a.sys, x, y)
		if err != nil {
			return false, false
		}
		if written.IsDescending() || written.Size() <= 4 {
			return true, false
		}
	}
	return true, compareHeight(a.observation[roles[3]], a.observation[roles[7]]) > 0
}

func (a *progressionAnalysis) matchMotions(t harmonicTransition, school string, observed []lineMotion, rules []expectedRule, rule string) {
	for _, r := range rules {
		if r.status != confirmed {
			continue
		}
		found := false
		for _, m := range observed {
			if m.motion.Member != r.motion.Member {
				continue
			}
			found = true
			var value, status string
			motion, reason := m.motion, m.reason
			if reason != "" {
				status, motion = insufficient, r.motion
			} else {
				value, status, reason = matchingMotion(rules, motion)
			}
			f := a.finding("motion-match", school, value, status, reason, rule, t.start, t.end, t.path, m.sounds)
			f.Motion = new(motion)
		}
		if !found {
			f := a.finding("motion-match", school, "", insufficient, noLine, rule, t.start, t.end, t.path, nil)
			f.Motion = new(r.motion)
		}
	}
}

func matchingMotion(rules []expectedRule, motion ResolutionMotion) (value, status, reason string) {
	var unresolved string
	for _, r := range rules {
		expected := r.motion
		if expected.Member != motion.Member || expected.From != motion.From || expected.To != motion.To ||
			(expected.Direction != motion.Direction && expected.Direction != "either") {
			continue
		}
		switch r.status {
		case confirmed, alternative:
			return r.value, confirmed, ""
		case insufficient:
			unresolved = r.reason
		}
	}
	if unresolved != "" {
		return "", insufficient, unresolved
	}
	return "different", confirmed, ""
}
