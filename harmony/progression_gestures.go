package harmony

import (
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/score"
)

const (
	memberTone          = "member"
	nonmemberTone       = "nonmember"
	incompleteMembers   = "incomplete-members"
	unsupportedInterval = "unsupported-interval"
)

type soundPhase struct {
	sound, section int
	start, end     duration.Position
}

type progressionGestures struct {
	*progressionAnalysis
	phases         [][]soundPhase
	nonmemberAhead [][]bool
}

func (a *progressionAnalysis) analyzeGestures() {
	g := progressionGestures{progressionAnalysis: a, phases: make([][]soundPhase, len(a.Sounds))}
	for i, s := range a.Sounds {
		for j := a.sectionAt(s.Start); j < len(a.Sections) && a.Sections[j].Start.Compare(s.End) < 0; j++ {
			section := a.Sections[j]
			start, end := s.Start, s.End
			if start.Compare(section.Start) < 0 {
				start = section.Start
			}
			if end.Compare(section.End) > 0 {
				end = section.End
			}
			g.phases[i] = append(g.phases[i], soundPhase{i, j, start, end})
		}
	}
	for i, phases := range g.phases {
		for j, p := range phases {
			g.analyzePhase(p, g.previousPhase(i, j), g.nextPhase(i, j))
		}
	}
	g.analyzePedals()
}

func (g *progressionGestures) previousPhase(sound, phase int) *soundPhase {
	if phase > 0 {
		return &g.phases[sound][phase-1]
	}
	if previous := g.previous[sound]; previous >= 0 {
		phases := g.phases[previous]
		return &phases[len(phases)-1]
	}
	return nil
}

func (g *progressionGestures) nextPhase(sound, phase int) *soundPhase {
	if phase+1 < len(g.phases[sound]) {
		return &g.phases[sound][phase+1]
	}
	if next := g.next[sound]; next >= 0 {
		return &g.phases[next][0]
	}
	return nil
}

func (g *progressionGestures) choices(section int, visit func(int)) {
	if len(g.supports[section]) == 0 {
		visit(-1)
		return
	}
	for i := range g.supports[section] {
		visit(i)
	}
}

func (g *progressionGestures) membership(p soundPhase, choice int) (value, reason string) {
	if choice == -1 {
		return "", noSupport
	}
	s := g.supports[p.section][choice]
	if _, ok := s.names[g.Sounds[p.sound].Pitch.Spelling()]; ok {
		return memberTone, ""
	}
	if s.open {
		return "", incompleteMembers
	}
	return nonmemberTone, ""
}

func (g *progressionGestures) analyzePhase(p soundPhase, before, after *soundPhase) {
	g.choices(p.section, func(i int) {
		value, reason := g.membership(p, i)
		status := confirmed
		if reason != "" {
			status = insufficient
		}
		path := []ChoiceRef{{p.section, i}}
		g.finding("membership", "", value, status, reason, "non-chord-tone/op-1", p.start, p.end, path, []int{p.sound})
		if value == nonmemberTone {
			g.gesturesAt(p, i, before, after)
		}
	})
}

func (g *progressionGestures) neighborChoices(p *soundPhase, center ChoiceRef, visit func(int)) {
	if p == nil {
		visit(-1)
	} else if p.section == center.Section {
		visit(center.Choice)
	} else {
		g.choices(p.section, visit)
	}
}

func (g *progressionGestures) gesturesAt(p soundPhase, choice int, before, after *soundPhase) {
	center := ChoiceRef{p.section, choice}
	if before != nil && before.sound != p.sound && !g.inside(g.Sounds[before.sound].Start) {
		before = nil
	}
	var approach, departure string
	if before != nil {
		approach = g.contour(before.sound, p.sound)
	}
	if after != nil {
		departure = g.contour(p.sound, after.sound)
	}
	g.neighborChoices(before, center, func(i int) {
		if before != nil {
			g.contourFinding(*before, p, i, choice, approach, p)
		}
	})
	g.neighborChoices(after, center, func(j int) {
		var anticipated bool
		if after != nil {
			g.contourFinding(p, *after, choice, j, departure, p)
			anticipated = g.anticipation(p, *after, center, j, departure)
		}
		g.neighborChoices(before, center, func(i int) {
			g.localGesture(p, before, after, i, choice, j, approach, departure, anticipated)
		})
	})
}

func (g *progressionGestures) anticipation(p, after soundPhase, center ChoiceRef, nextChoice int, departure string) bool {
	if after.section == p.section || !stationary(departure) {
		return false
	}
	next, _ := g.membership(after, nextChoice)
	if next != memberTone {
		return false
	}
	comparison := g.compareMetric(g.partOf(p.sound), p.start, after.start)
	path := []ChoiceRef{center, {after.section, nextChoice}}
	g.gesture(p, "anticipation", confirmed, "", "non-chord-tone/inv-9", path,
		soundPath(p.sound, after.sound), []MetricComparison{comparison})
	return true
}

func stationary(contour string) bool { return contour == "held" || contour == "reattack" }

func (g *progressionGestures) contour(from, to int) string {
	x, y := g.Sounds[from].Pitch, g.Sounds[to].Pitch
	if x.Equal(y) {
		if from == to {
			return "held"
		}
		return "reattack"
	}
	direction := motionDirection(g.observation[from], g.observation[to])
	written, err := interval.BetweenPitches(g.sys, x, y)
	if err != nil || !written.IsDiatonic() || direction == "held" || written.IsDescending() != (direction == "down") {
		return ""
	}
	switch written.Size() {
	case 1:
		return ""
	case 2:
		return direction + "-step"
	default:
		return direction + "-leap"
	}
}

func soundPath(sounds ...int) []int { return slices.Compact(sounds) }

func (g *progressionGestures) partOf(i int) score.PartID {
	return g.Sounds[i].Sources[0].Source.Part
}

func (g *progressionGestures) localGesture(p soundPhase, before, after *soundPhase, left, current, right int, approach, departure string, anticipated bool) {
	path := []ChoiceRef{{p.section, current}}
	var prev, next, prevReason, nextReason string
	if before != nil {
		prev, prevReason = g.membership(*before, left)
		if before.section != p.section {
			path = append([]ChoiceRef{{before.section, left}}, path...)
		}
	}
	if after != nil {
		next, nextReason = g.membership(*after, right)
		if after.section != p.section {
			path = append(path, ChoiceRef{after.section, right})
		}
	}
	if before == nil || after == nil {
		if !anticipated {
			reason := noLine
			if (before == nil && g.previous[p.sound] == ambiguous) || (after == nil && g.next[p.sound] == ambiguous) {
				reason = ambiguousLine
			}
			g.gesture(p, "", insufficient, reason, "non-chord-tone/inv-2", path, []int{p.sound}, nil)
		}
		return
	}
	sounds := soundPath(before.sound, p.sound, after.sound)
	if reason := firstEvidenceGap(prevReason, nextReason); reason != "" {
		g.gesture(p, "", insufficient, reason, "non-chord-tone/op-2", path, sounds, nil)
		return
	}
	if prev != memberTone || next != memberTone {
		return
	}
	if approach == "" || departure == "" {
		g.gesture(p, "", insufficient, unsupportedInterval, "non-chord-tone/gap-3", path, sounds, nil)
		return
	}
	value, rule := melodicGesture(approach, departure)
	if value == "" {
		return
	}
	var metric []MetricComparison
	status, reason := confirmed, ""
	switch value {
	case "suspension", "retardation":
		metric = g.gestureMetric(p, before.start, after.start)
		status, reason = suspensionEvidence(metric)
	case "appoggiatura", "escape":
		metric = g.gestureMetric(p, g.Sounds[before.sound].Start, g.Sounds[after.sound].Start)
	}
	g.gesture(p, value, status, reason, rule, path, sounds, metric)
}

func firstEvidenceGap(left, right string) string {
	if left != "" {
		return left
	}
	return right
}

func (g *progressionGestures) contourFinding(from, to soundPhase, left, right int, value string, focus soundPhase) {
	status, reason := confirmed, ""
	if value == "" {
		status, reason = insufficient, unsupportedInterval
	}
	path := []ChoiceRef{{from.section, left}}
	if to.section != from.section {
		path = append(path, ChoiceRef{to.section, right})
	}
	g.finding("contour", "", value, status, reason, "non-chord-tone/inv-13",
		focus.start, focus.end, path, soundPath(from.sound, to.sound))
}

func (g *progressionGestures) gestureMetric(p soundPhase, previous, next duration.Position) []MetricComparison {
	part := g.partOf(p.sound)
	return []MetricComparison{g.compareMetric(part, p.start, previous), g.compareMetric(part, p.start, next)}
}

func suspensionEvidence(metric []MetricComparison) (status, reason string) {
	for _, m := range metric {
		if m.Relation == "equal" || m.Relation == "weaker" {
			return outsideRule, "metric-condition-failed"
		}
	}
	for _, m := range metric {
		if m.Relation == unknown {
			return insufficient, "no-metric-comparison"
		}
	}
	return confirmed, ""
}

func melodicGesture(approach, departure string) (value, rule string) {
	switch {
	case (approach == "up-step" || approach == "down-step") && departure == approach:
		return "passing", "non-chord-tone/inv-3"
	case opposite(approach, departure, "step", "step"):
		return "neighbor", "non-chord-tone/inv-4"
	case opposite(approach, departure, "leap", "step"):
		return "appoggiatura", "non-chord-tone/inv-5"
	case opposite(approach, departure, "step", "leap"):
		return "escape", "non-chord-tone/inv-6"
	case stationary(approach) && departure == "down-step":
		return "suspension", "non-chord-tone/inv-7"
	case stationary(approach) && departure == "up-step":
		return "retardation", "non-chord-tone/inv-8"
	default:
		return "", ""
	}
}

func opposite(a, b, first, second string) bool {
	return (a == "up-"+first && b == "down-"+second) || (a == "down-"+first && b == "up-"+second)
}

func (g *progressionGestures) gesture(p soundPhase, value, status, reason, rule string, path []ChoiceRef, sounds []int, metric []MetricComparison) {
	f := g.finding("gesture", omt, value, status, reason, rule, p.start, p.end, path, sounds)
	f.Metric = metric
}
