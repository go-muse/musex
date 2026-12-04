package harmony

type phaseLocation struct {
	sound, phase int
}

func (g *progressionGestures) analyzePedals() {
	g.indexPedalEvidence()
	for sound, phases := range g.phases {
		for phase, p := range phases {
			if !g.nonmemberAhead[sound][phase] {
				continue
			}
			previous := g.previousPhase(sound, phase)
			if previous != nil && previous.section == p.section &&
				g.Sounds[previous.sound].Pitch.Equal(g.Sounds[p.sound].Pitch) {
				continue
			}
			g.choices(p.section, func(choice int) {
				value, reason := g.membership(p, choice)
				if reason == "" && g.pedalCanStart(p, previous) {
					g.extendPedal(phaseLocation{sound, phase}, pedalRun{
						start: p, path: []ChoiceRef{{p.section, choice}},
						sounds: []int{sound}, nonmember: value == nonmemberTone,
					})
				}
			})
		}
	}
}

// A linked attack always starts later than its predecessor. Visiting sounds
// and phases in reverse order lets each phase see whether the stationary
// suffix can contain a nonmember, before enumerating any choice paths.
func (g *progressionGestures) indexPedalEvidence() {
	g.nonmemberAhead = make([][]bool, len(g.phases))
	for sound := len(g.phases) - 1; sound >= 0; sound-- {
		phases := g.phases[sound]
		g.nonmemberAhead[sound] = make([]bool, len(phases))
		for phase := len(phases) - 1; phase >= 0; phase-- {
			p := phases[phase]
			var canContainNonmember bool
			g.choices(p.section, func(choice int) {
				value, _ := g.membership(p, choice)
				canContainNonmember = canContainNonmember || value == nonmemberTone
			})
			if neighbor, ok := g.nextStationary(phaseLocation{sound, phase}); ok {
				canContainNonmember = canContainNonmember || g.nonmemberAhead[neighbor.sound][neighbor.phase]
			}
			g.nonmemberAhead[sound][phase] = canContainNonmember
		}
	}
}

func (g *progressionGestures) nextStationary(at phaseLocation) (phaseLocation, bool) {
	next := g.nextPhase(at.sound, at.phase)
	if next == nil || !g.Sounds[at.sound].Pitch.Equal(g.Sounds[next.sound].Pitch) {
		return phaseLocation{}, false
	}
	if next.sound == at.sound {
		return phaseLocation{at.sound, at.phase + 1}, true
	}
	return phaseLocation{sound: next.sound}, true
}

func (g *progressionGestures) pedalCanStart(p soundPhase, previous *soundPhase) bool {
	if previous == nil || !g.Sounds[previous.sound].Pitch.Equal(g.Sounds[p.sound].Pitch) {
		return true
	}
	canStart := false
	g.choices(previous.section, func(i int) {
		_, reason := g.membership(*previous, i)
		canStart = canStart || reason != ""
	})
	return canStart
}

type pedalRun struct {
	start                soundPhase
	path                 []ChoiceRef
	sounds               []int
	nonmember, different bool
}

func (g *progressionGestures) extendPedal(at phaseLocation, run pedalRun) {
	if !run.nonmember && !g.nonmemberAhead[at.sound][at.phase] {
		return
	}
	p := g.phases[at.sound][at.phase]
	following, ok := g.nextStationary(at)
	if !ok {
		g.finishPedal(p, run)
		return
	}
	if following.sound != at.sound {
		run.sounds = append(run.sounds, following.sound)
	}
	last := run.path[len(run.path)-1]
	if last.Section == g.phases[following.sound][following.phase].section {
		g.extendPedal(following, run)
		return
	}
	g.extendPedalAcross(at, following, run)
}

func (g *progressionGestures) extendPedalAcross(at, following phaseLocation, run pedalRun) {
	p, next := g.phases[at.sound][at.phase], g.phases[following.sound][following.phase]
	blocked := false
	g.choices(next.section, func(choice int) {
		value, reason := g.membership(next, choice)
		if reason != "" {
			blocked = true
			return
		}
		continued := run
		ref := ChoiceRef{next.section, choice}
		continued.path = append(continued.path, ref)
		continued.nonmember = continued.nonmember || value == nonmemberTone
		continued.different = continued.different || g.differentHarmony(continued.path[0], ref)
		g.extendPedal(following, continued)
	})
	if blocked {
		if following.sound != at.sound {
			run.sounds = run.sounds[:len(run.sounds)-1]
		}
		g.finishPedal(p, run)
	}
}

func (g *progressionGestures) differentHarmony(x, y ChoiceRef) bool {
	a, b := g.supports[x.Section][x.Choice], g.supports[y.Section][y.Choice]
	if len(a.names) != len(b.names) {
		return true
	}
	for name := range a.names {
		if _, ok := b.names[name]; !ok {
			return true
		}
	}
	xa, ya := g.Sections[x.Section].Choices[x.Choice].Reading, g.Sections[y.Section].Choices[y.Choice].Reading
	return xa != nil && ya != nil && xa.Root.IsValid() && ya.Root.IsValid() && !xa.Root.Equal(ya.Root)
}

func (g *progressionGestures) finishPedal(end soundPhase, run pedalRun) {
	if run.nonmember && run.different {
		p := run.start
		p.end = end.end
		g.gesture(p, "pedal", confirmed, "", "non-chord-tone/inv-10", run.path, run.sounds, nil)
	}
}
