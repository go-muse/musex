package harmony

type phaseLocation struct {
	sound, phase int
}

func (g *progressionGestures) analyzePedals() {
	for sound, phases := range g.phases {
		for phase, p := range phases {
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
	p := g.phases[at.sound][at.phase]
	next := g.nextPhase(at.sound, at.phase)
	if next == nil || !g.Sounds[at.sound].Pitch.Equal(g.Sounds[next.sound].Pitch) {
		g.finishPedal(p, run)
		return
	}
	following := phaseLocation{at.sound, at.phase + 1}
	if next.sound != at.sound {
		following = phaseLocation{sound: next.sound}
		run.sounds = append(run.sounds, next.sound)
	}
	last := run.path[len(run.path)-1]
	if last.Section == next.section {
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
