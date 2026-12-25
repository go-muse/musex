package musicxml

import (
	"errors"

	gomusicxml "github.com/go-muse/musicxml"
)

// numericImportFailure identifies a refused model operand, rather than a
// structural prerequisite or a later derived calculation without one field.
func numericImportFailure(err error) *Error {
	e, ok := errors.AsType[*Error](err)
	if !ok || e.Field == nil {
		return nil
	}
	if e.Field.Number != nil || e.Field.EffectiveNumber != nil || e.Field.Reason == "non-finite-model" {
		return e
	}
	return nil
}

// operandFailure orders independent mandatory operands of admitted parts. It is
// consulted only after a numeric refusal: instrument/structural stages keep
// their existing priority, and no user callback or musical calculation is replayed.
func (im *importer) operandFailure(original error) error {
	e, ok := errors.AsType[*Error](original)
	if !ok || e.Field == nil {
		return original
	}
	rank := func(e *Error) int {
		if e.Field == nil {
			return len(im.cfg.snapshot.fields)
		}
		if n, ok := im.cfg.snapshot.index[inputKey{e.Field.Address.Entry, e.Field.Address.Path}]; ok {
			return n
		}
		return len(im.cfg.snapshot.fields)
	}
	best := e
	scopeRank := len(im.cfg.snapshot.fields)
	offer := func(err error) {
		candidate, ok := errors.AsType[*Error](err)
		if ok && candidate.Field != nil && rank(candidate) <= scopeRank && rank(candidate) < rank(best) {
			best = candidate
		}
	}
	number := func(owner any, field string, positive bool) {
		f, ok := im.cfg.exact[owner][field]
		if !ok || f.Presence == PresenceAbsent && f.EffectiveNumber == nil {
			return
		}
		var err error
		if positive {
			_, err = im.cfg.exact.positive(owner, field)
		} else {
			_, err = im.cfg.exact.number(owner, field)
		}
		offer(err)
	}
	sound := func(s *gomusicxml.Sound) bool {
		if s == nil || s.Tempo == nil {
			return false
		}
		sign, err := im.cfg.exact.sign(s, "Tempo")
		if err != nil {
			offer(err)
			return false
		}
		if sign < 0 {
			offer(&Error{Kind: ErrInconsistent, Cause: errNegative, Field: new(inputCopy(im.cfg.exact[s]["Tempo"]))})
			return false
		}
		if sign == 0 {
			return false
		}
		number(s, "Tempo", false)
		return true
	}
	for _, part := range im.parts {
		// A successful part has no blockers. Parts excluded by the first
		// nonnumeric barrier are never searched speculatively.
		if part.numericFailure == nil {
			continue
		}
		scopeRank = rank(part.numericFailure)
		offer(part.numericFailure)
		state := &partState{validationSlashStaves: make(map[int]bool)}
		scan := measureWalk{p: state}
		headRest, headOptional, headExists := false, false, false
		for _, measure := range part.in.measures {
			headRest, headOptional, headExists = false, false, false
			for _, c := range measure.content {
				if a := c.Attributes; a != nil {
					if a.Divisions != nil {
						number(a, "Divisions", true)
					}
					for _, child := range nodeOf(a).children() {
						if child.name != "measure-style" {
							continue
						}
						style, ok := as[gomusicxml.MeasureStyle](child.value)
						if !ok || style.Slash == nil {
							continue
						}
						on := style.Slash.Type == gomusicxml.StartStopStart
						if style.Number == nil {
							state.validationSlashAll = on
							if !on {
								clear(state.validationSlashStaves)
							}
						} else {
							state.validationSlashStaves[staffOf(style.Number)] = on
						}
					}
				}
				if n := c.Note; n != nil {
					kind := scan.kindOf(n)
					if kind == kindGrace {
						continue
					}
					chord := n.Chord != nil
					if chord && !headExists {
						continue
					}
					if n.Pitch == nil && n.Rest == nil && n.Unpitched == nil {
						continue
					}
					optional := scan.previouslyFiltered(n) || chord && headOptional
					if kind == kindPitch && n.Pitch != nil && (!chord || !headRest) && !optional && n.Pitch.Alter != nil {
						number(n.Pitch, "Alter", false)
					}
					if n.Duration != nil {
						number(n, "Duration", true)
					}
					if !chord {
						headExists = true
						headRest = kind == kindRest
						headOptional = optional || kind == kindCue || kind == kindUnpitched
					}
				}
				if c.Backup != nil {
					number(c.Backup, "Duration", true)
				}
				if c.Forward != nil {
					number(c.Forward, "Duration", true)
				}
				if d := c.Direction; d != nil {
					if d.Offset != nil {
						number(d.Offset, "Value", false)
					}
					if sound(d.Sound) && d.Sound.Offset != nil {
						number(d.Sound.Offset, "Value", false)
					}
				}
				if s := c.Sound; s != nil && sound(s) && s.Offset != nil {
					number(s.Offset, "Value", false)
				}
			}
		}
	}
	return best
}
