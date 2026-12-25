package scalechoice

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/template"
)

// Section is a nonempty half-open interval of exact positions in a score.
// Both positions must be set; the zero value is not a valid input section.
type Section struct {
	Start duration.Position
	End   duration.Position
}

// SectionResult retains the requested boundaries, full original sounds and
// their independent set analysis. An unset Analysis means no selected sounds.
// Sound order matches Score.Sounds, including duplicates and whole tie chains.
type SectionResult struct {
	Section  Section
	Sounds   []score.Sound
	Analysis Analysis
}

// SectionReport is an immutable snapshot. Its zero value is unset. Copies
// share only private immutable data and support concurrent reads and trials.
type SectionReport struct{ data *sectionReportData }

type sectionReportData struct {
	rows  []SectionResult
	scope template.Catalog
	opts  Options
}

// SectionError locates a failed section by its zero-based request index.
// Index -1 denotes a request-wide error. Unwrap preserves dependency causes.
type SectionError struct {
	Index int
	Err   error
}

func (e *SectionError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return fmt.Sprintf("section %d: %v", e.Index, e.Err)
}

func (e *SectionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// AnalyzeSections analyzes all selected sounds overlapping each section.
// Sections retain request order and may repeat or overlap. Sounds keep their
// original intervals and addresses; a sound ending at Start or starting at End
// is excluded. Empty rows have an unset Analysis, not ErrEmptyInput.
//
// The score must be set and boundaries must satisfy Start < End <= source.End.
// Empty sections still validate options, catalog, selection and the selected
// sound projection. Every error returns an unset report and a *SectionError.
//
// Each used settings source is captured once across the request. An explicit
// System bypasses sources; otherwise each row infers its own common system.
// Input pitches are used as supplied, without transposition or center inference.
func AnalyzeSections(source *score.Score, sections []Section, scope template.Catalog, opts Options, selection ...score.Selection) (SectionReport, error) {
	if !source.IsSet() {
		return SectionReport{}, &SectionError{-1, errors.Join(ErrUnset, score.ErrUnset)}
	}
	opts.System = cloneSystem(opts.System)
	if err := validateOptions(opts); err != nil {
		return SectionReport{}, &SectionError{-1, err}
	}
	if err := validateScope(scope); err != nil {
		return SectionReport{}, &SectionError{-1, err}
	}
	if opts.Comparison == ByPosition && opts.System != nil && opts.Center.IsValid() {
		if _, err := opts.System.Class(opts.Center); err != nil {
			return SectionReport{}, &SectionError{-1, errors.Join(ErrUninterpretableName, err)}
		}
	}
	end, err := source.End()
	if err != nil {
		return SectionReport{}, &SectionError{-1, err}
	}
	for j, section := range sections {
		if err := section.validate(end); err != nil {
			return SectionReport{}, &SectionError{j, err}
		}
	}
	sounds, err := source.Sounds(selection...)
	if err != nil {
		if errors.Is(err, score.ErrPart) || errors.Is(err, score.ErrVoice) || errors.Is(err, score.ErrInvalidArgument) {
			err = errors.Join(ErrInvalidArgument, err)
		}
		return SectionReport{}, &SectionError{-1, err}
	}
	return analyzeSectionSounds(sounds, sections, scope, opts)
}

// MustAnalyzeSections panics with the error returned by AnalyzeSections.
func MustAnalyzeSections(source *score.Score, sections []Section, scope template.Catalog, opts Options, selection ...score.Selection) SectionReport {
	return must(AnalyzeSections(source, sections, scope, opts, selection...))
}

func (s Section) validate(end duration.Position) error {
	if !s.Start.IsSet() || !s.End.IsSet() {
		return errors.Join(ErrInvalidArgument, duration.ErrUnset)
	}
	if s.Start.Compare(s.End) >= 0 {
		return ErrInvalidArgument
	}
	if s.End.Compare(end) > 0 {
		return errors.Join(ErrInvalidArgument, score.ErrPosition)
	}
	return nil
}

func analyzeSectionSounds(sounds []score.Sound, sections []Section, scope template.Catalog, opts Options) (SectionReport, error) {
	indices := make([][]int, len(sections))
	used := make([]bool, len(sounds))
	for j, section := range sections {
		for k, sound := range sounds {
			time := sound.Sound.Time
			if time.Start.Compare(time.End) < 0 && time.Start.Compare(section.End) < 0 && time.End.Compare(section.Start) > 0 {
				indices[j] = append(indices[j], k)
				used[k] = true
			}
		}
	}
	var notes []note.Note
	contextIndex := make([]int, len(sounds))
	for j, sound := range sounds {
		if used[j] {
			contextIndex[j] = len(notes)
			notes = append(notes, sound.Sound.Note)
		}
	}
	contexts := snapshotContexts(notes, opts.System)
	data := &sectionReportData{rows: make([]SectionResult, len(sections)), scope: scope, opts: opts}
	for j, section := range sections {
		row := SectionResult{Section: section}
		var rowNotes []note.Note
		var rowContexts []placeContext
		for _, k := range indices[j] {
			sound := sounds[k]
			if err := sound.Sound.Note.Unbind(); err != nil {
				return SectionReport{}, &SectionError{j, err}
			}
			row.Sounds = append(row.Sounds, sound)
			rowNotes = append(rowNotes, sound.Sound.Note)
			rowContexts = append(rowContexts, contexts[contextIndex[k]])
		}
		if len(rowNotes) > 0 {
			rowContexts, effective, contextErr := resolveContexts(rowContexts)
			if opts.Comparison == ByPosition && contextErr != nil {
				return SectionReport{}, &SectionError{j, contextErr}
			}
			rowOpts := opts
			rowOpts.System = effective
			var err error
			row.Analysis, err = buildAnalysis(rowNotes, rowContexts, scope, rowOpts, false)
			if err != nil {
				return SectionReport{}, &SectionError{j, err}
			}
		}
		data.rows[j] = row
	}
	return SectionReport{data}, nil
}

// IsValid reports whether r was produced by a successful AnalyzeSections call.
func (r SectionReport) IsValid() bool { return r.data != nil }

// Rows returns independent rows, sound slices and nested occurrence chains.
// Changing this output never affects the report or another row in the output.
func (r SectionReport) Rows() []SectionResult {
	if !r.IsValid() {
		return nil
	}
	rows := slices.Clone(r.data.rows)
	for j := range rows {
		rows[j].Sounds = slices.Clone(rows[j].Sounds)
		for k := range rows[j].Sounds {
			sound := &rows[j].Sounds[k].Sound
			sound.Parts = slices.Clone(sound.Parts)
		}
	}
	return rows
}

// Scope returns the immutable input catalog, including an empty scope.
func (r SectionReport) Scope() template.Catalog {
	if !r.IsValid() {
		return template.Catalog{}
	}
	return r.data.scope
}

// Options returns the requested common options with an independent System.
// System stays nil when systems were inferred independently for each row.
func (r SectionReport) Options() Options {
	if !r.IsValid() {
		return Options{}
	}
	opts := r.data.opts
	opts.System = cloneSystem(opts.System)
	return opts
}
