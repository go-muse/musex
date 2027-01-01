package voiceleading

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/pitch"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
)

// ScoreNoteAddress selects one occurrence of a full sustained sound by participation and record address. Its zero value is invalid; it is comparable.
type ScoreNoteAddress struct {
	Part       score.PartID
	Occurrence track.Occurrence
}

// ScoreNoteRepairRequest specifies a finite search, with at least two selected voices and a present target. Its zero value is invalid; nil Candidates means an empty search after validation. Inputs are borrowed only during the call.
type ScoreNoteRepairRequest struct {
	Score      *score.Score
	Options    ScoreFindingOptions
	Target     ScoreFindingPlace
	Edit       ScoreNoteAddress
	Candidates []pitch.Pitch
}

// ScoreRepairStatus classifies one input candidate; values are not bit masks.
type ScoreRepairStatus uint8

const (
	RepairStatusUnset ScoreRepairStatus = iota
	RepairUnchanged
	RepairDuplicate
	RepairRejected
	RepairSolution
)

// ScoreRepairReason explains an unchanged or rejected candidate; reasons are independent and ordered.
type ScoreRepairReason uint8

const (
	RepairReasonUnset ScoreRepairReason = iota
	RepairNoChange
	RepairTargetRetained
	RepairNewFindings
)

// ScoreNoteRepairTrial holds one first distinct pitch replacement and its complete finding diff. Zero values are storable but do not certify a trial.
type ScoreNoteRepairTrial struct {
	Index int
	Pitch pitch.Pitch
	Shift system.Step
	Diff  ScoreFindingsDiff
}

// ScoreNoteRepairCandidate retains the original index, first equal pitch index and classification. Unchanged and duplicate rows have nil Trial.
type ScoreNoteRepairCandidate struct {
	Index, FirstIndex int
	Pitch             pitch.Pitch
	Status            ScoreRepairStatus
	Reasons           []ScoreRepairReason
	Trial             *ScoreNoteRepairTrial
}

// ScoreNoteRepairs owns normalized options, the original target and editable full sound, all input rows and independently copied sorted solutions. Assignment is shallow; containers belong to the caller.
type ScoreNoteRepairs struct {
	Options    ScoreFindingOptions
	Target     ScoreFinding
	Editable   score.Sound
	Candidates []ScoreNoteRepairCandidate
	Solutions  []ScoreNoteRepairTrial
}

// ScoreRepairCandidateStage identifies input validation, shift measurement or trial construction/comparison; it is not a bit mask.
type ScoreRepairCandidateStage uint8

const (
	RepairCandidateStageUnset ScoreRepairCandidateStage = iota
	RepairCandidateInput
	RepairCandidateShift
	RepairCandidateTrial
)

// ScoreRepairCandidateError wraps a candidate failure with its original index and stage. Use errors.AsType for context and errors.Is for dependency causes. The zero value and nil receiver support Error and Unwrap.
type ScoreRepairCandidateError struct {
	Candidate int
	Stage     ScoreRepairCandidateStage
	Err       error
}

// ErrRepairTarget identifies a target absent from the selected original findings.
var ErrRepairTarget = errors.New("voiceleading: repair target not found")

// ErrRepairAddress identifies an occurrence outside the target's full sounds.
var ErrRepairAddress = errors.New("voiceleading: repair address not in target")

// Error describes the candidate and processing stage, including for nil receivers.
func (e *ScoreRepairCandidateError) Error() string {
	if e == nil {
		return "voiceleading: nil repair candidate error"
	}
	return fmt.Sprintf("voiceleading: repair candidate %d stage %d: %v", e.Candidate, e.Stage, e.Err)
}

// Unwrap preserves dependency errors; a nil receiver unwraps to nil.
func (e *ScoreRepairCandidateError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// FindScoreNoteRepairs tests every distinct supplied pitch against all selected
// findings. Only the addressed full sound (including all tied occurrences) may
// change. A solution removes Target without introducing any selected finding.
// Solutions are ordered by mathematical absolute Shift, then original index.
// Source/cents are preserved per occurrence; Source errors during replacement
// are trial errors. All candidate inputs are validated before any trial.
// Every error returns a strictly zero report. Inputs are unchanged; returned
// containers and System wrappers are independently owned, including Solutions.
// DTO assignment remains shallow. Independent calls are safe with immutable
// inputs and sources. No goroutines, external I/O or hidden candidate limits
// are used. A successful empty solution list is not an error.
func FindScoreNoteRepairs(req ScoreNoteRepairRequest) (ScoreNoteRepairs, error) {
	base, err := CompareScoreFindings(req.Score, req.Score, req.Options)
	if err != nil {
		return ScoreNoteRepairs{}, err
	}
	target, found := repairTarget(base.Retained, req.Target)
	if !found {
		return ScoreNoteRepairs{}, ErrRepairTarget
	}
	editable, found := repairSound(target, req.Edit)
	if !found {
		return ScoreNoteRepairs{}, ErrRepairAddress
	}
	for i, p := range req.Candidates {
		if !p.IsValid() {
			return ScoreNoteRepairs{}, &ScoreRepairCandidateError{i, RepairCandidateInput, pitch.ErrInvalid}
		}
		admitted, err := base.Options.System.AdmitsPitch(p)
		if err == nil && !admitted {
			err = system.ErrInadmissible
		}
		if err != nil {
			return ScoreNoteRepairs{}, &ScoreRepairCandidateError{i, RepairCandidateInput, err}
		}
	}
	original, err := editable.Sound.Note.Pitch()
	if err != nil {
		return ScoreNoteRepairs{}, err
	}
	out := ScoreNoteRepairs{Options: copyRepairOptions(base.Options), Target: copyRepairFinding(target), Editable: copyScoreSound(editable)}
	seen := make(map[pitch.Pitch]int)
	for i, p := range req.Candidates {
		row := ScoreNoteRepairCandidate{Index: i, FirstIndex: i, Pitch: p}
		switch first, exists := seen[p]; {
		case exists:
			row.FirstIndex, row.Status = first, RepairDuplicate
		case p.Equal(original):
			row.Status, row.Reasons = RepairUnchanged, []ScoreRepairReason{RepairNoChange}
		default:
			trial, err := repairTrial(req.Score, base.Options, editable, p, original, i)
			if err != nil {
				return ScoreNoteRepairs{}, err
			}
			row.Trial = &trial
			for _, r := range trial.Diff.Retained {
				if compareFindingPlace(r.Before.Place, target.Place) == 0 {
					row.Reasons = append(row.Reasons, RepairTargetRetained)
					break
				}
			}
			if len(trial.Diff.Appeared) > 0 {
				row.Reasons = append(row.Reasons, RepairNewFindings)
			}
			row.Status = RepairRejected
			if len(row.Reasons) == 0 {
				row.Status = RepairSolution
				out.Solutions = append(out.Solutions, copyRepairTrial(trial))
			}
		}
		if row.FirstIndex == i {
			seen[p] = i
		}
		out.Candidates = append(out.Candidates, row)
	}
	slices.SortFunc(out.Solutions, func(a, b ScoreNoteRepairTrial) int {
		if c := cmp.Compare(repairMagnitude(a.Shift), repairMagnitude(b.Shift)); c != 0 {
			return c
		}
		return cmp.Compare(a.Index, b.Index)
	})
	return out, nil
}

// MustFindScoreNoteRepairs calls FindScoreNoteRepairs and panics with its error.
func MustFindScoreNoteRepairs(req ScoreNoteRepairRequest) ScoreNoteRepairs {
	return must(FindScoreNoteRepairs(req))
}

func repairTarget(findings []RetainedScoreFinding, place ScoreFindingPlace) (ScoreFinding, bool) {
	// Invalid positions cannot compare equal to valid positions.
	for _, r := range findings {
		if r.Before.Place == place {
			return r.Before, true
		}
	}
	return ScoreFinding{}, false
}

func repairSound(f ScoreFinding, at ScoreNoteAddress) (score.Sound, bool) {
	sounds := []score.Sound{f.Crossing.Sources[0], f.Crossing.Sources[1]}
	if f.Place.Kind != FindingCrossing {
		sounds = []score.Sound{f.Transition.From[0], f.Transition.From[1], f.Transition.To[0], f.Transition.To[1]}
	}
	for _, s := range sounds {
		if s.Part == at.Part && slices.Contains(s.Sound.Parts, at.Occurrence) {
			return s, true
		}
	}
	return score.Sound{}, false
}

func repairTrial(s *score.Score, opts ScoreFindingOptions, sound score.Sound, p, original pitch.Pitch, index int) (ScoreNoteRepairTrial, error) {
	shift, err := opts.System.Distance(original, p)
	if err != nil {
		return ScoreNoteRepairTrial{}, &ScoreRepairCandidateError{index, RepairCandidateShift, err}
	}
	after, err := repairScore(s, sound, p)
	if err != nil {
		return ScoreNoteRepairTrial{}, &ScoreRepairCandidateError{index, RepairCandidateTrial, err}
	}
	diff, err := CompareScoreFindings(s, after, opts)
	if err != nil {
		return ScoreNoteRepairTrial{}, &ScoreRepairCandidateError{index, RepairCandidateTrial, err}
	}
	return ScoreNoteRepairTrial{Index: index, Pitch: p, Shift: shift, Diff: diff}, nil
}

func repairScore(s *score.Score, sound score.Sound, p pitch.Pitch) (*score.Score, error) {
	part, err := s.Part(sound.Part)
	if err != nil {
		return nil, err
	}
	type cell struct {
		voice track.VoiceID
		bar   int
	}
	cells := make(map[cell]int)
	var bars []track.BarEdit
	for _, occ := range sound.Sound.Parts {
		key := cell{occ.Place.Voice, occ.Place.Bar}
		slot, exists := cells[key]
		if !exists {
			entries, err := part.Entries(key.voice, key.bar)
			if err != nil {
				return nil, err
			}
			events := make([]*event.Event, len(entries))
			for i, e := range entries {
				events[i] = e.Event
			}
			slot = len(bars)
			cells[key] = slot
			bars = append(bars, track.BarEdit{Voice: key.voice, Bar: key.bar, Events: events})
		}
		old := bars[slot].Events[occ.Place.Index]
		content, err := old.Content()
		if err != nil {
			return nil, err
		}
		n, err := content.Note()
		if err != nil {
			return nil, err
		}
		if err := n.ReplaceWithPitch(p); err != nil {
			return nil, err
		}
		content, err = event.NoteContent(n)
		if err != nil {
			return nil, err
		}
		marks, err := old.Marks()
		if err != nil {
			return nil, err
		}
		fresh, err := old.WithContentAndMarks(content, marks)
		if err != nil {
			return nil, err
		}
		bars[slot].Events[occ.Place.Index] = fresh
	}
	changed, err := part.Edit(track.Edit{Bars: bars})
	if err != nil {
		return nil, err
	}
	return s.Replace(sound.Part, changed)
}

func repairMagnitude(s system.Step) uint64 {
	if s < 0 {
		return uint64(-(s + 1)) + 1
	}
	return uint64(s)
}

func copyRepairOptions(o ScoreFindingOptions) ScoreFindingOptions {
	o.Voices = slices.Clone(o.Voices)
	o.Checks = slices.Clone(o.Checks)
	if o.System != nil {
		sys := *o.System
		o.System = &sys
	}
	return o
}
func copyRepairFinding(f ScoreFinding) ScoreFinding {
	for i := range 2 {
		f.Crossing.Sources[i] = copyScoreSound(f.Crossing.Sources[i])
		f.Transition.From[i] = copyScoreSound(f.Transition.From[i])
		f.Transition.To[i] = copyScoreSound(f.Transition.To[i])
	}
	return f
}
func copyRepairTrial(t ScoreNoteRepairTrial) ScoreNoteRepairTrial {
	d := t.Diff
	d.Options = copyRepairOptions(d.Options)
	if d.Change != nil {
		c := *d.Change
		c.Before = copyScoreSound(c.Before)
		c.After = copyScoreSound(c.After)
		d.Change = &c
	}
	d.Appeared = slices.Clone(d.Appeared)
	d.Disappeared = slices.Clone(d.Disappeared)
	d.Retained = slices.Clone(d.Retained)
	for i := range d.Appeared {
		d.Appeared[i] = copyRepairFinding(d.Appeared[i])
	}
	for i := range d.Disappeared {
		d.Disappeared[i] = copyRepairFinding(d.Disappeared[i])
	}
	for i := range d.Retained {
		d.Retained[i].Before = copyRepairFinding(d.Retained[i].Before)
		d.Retained[i].After = copyRepairFinding(d.Retained[i].After)
	}
	t.Diff = d
	return t
}
