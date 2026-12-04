package harmony_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/cents"
	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/mode"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	progressionMajor          = "triad-major"
	progressionMinor          = "triad-minor"
	progressionDominant       = "seventh-major-minor"
	progressionMinorSeventh   = "seventh-minor-minor"
	progressionHalfDiminished = "seventh-half-diminished"
	progressionDiminished     = "seventh-diminished"
)

func progressionTick(n int) duration.Position {
	return duration.MustNewPosition(n, 16)
}

func progressionSupport(root, kind string) harmony.HarmonicSupport {
	name := spelling.MustParse(root)
	return harmony.HarmonicSupport{Reading: &harmony.Reading{Kind: kind, Root: name, Bass: name}}
}

func progressionSection(start, end int, choices ...harmony.HarmonicSupport) harmony.HarmonicSection {
	return harmony.HarmonicSection{Start: progressionTick(start), End: progressionTick(end), Choices: choices}
}

func progressionContext(tonic, code string) harmony.TonalContext {
	return harmony.MustNewTonalContext(spelling.MustParse(tonic), mode.MustFromCode(code))
}

func progressionSequence(tonic, modeCode string, choices ...harmony.HarmonicSupport) harmony.ProgressionRequest {
	in := harmony.ProgressionRequest{
		Contexts: []harmony.ContextSpan{{Start: duration.Origin(), Context: progressionContext(tonic, modeCode)}},
	}
	for i, choice := range choices {
		in.Sections = append(in.Sections, progressionSection(4*i, 4*(i+1), choice))
	}
	return in
}

func progressionAnalyze(t *testing.T, in harmony.ProgressionRequest) *harmony.Progression {
	t.Helper()
	got, err := harmony.AnalyzeProgression(system.Traditional(), in)
	require.NoError(t, err)
	require.NotNil(t, got)
	return got
}

func progressionPath(sections ...int) []harmony.ChoiceRef {
	path := make([]harmony.ChoiceRef, 0, len(sections))
	for _, section := range sections {
		path = append(path, harmony.ChoiceRef{Section: section})
	}
	return path
}

func progressionFindings(out *harmony.Progression, school, kind string, path []harmony.ChoiceRef) []harmony.Finding {
	var found []harmony.Finding
	for _, finding := range out.Findings {
		if finding.School == school && finding.Kind == kind && (path == nil || assert.ObjectsAreEqual(path, finding.Path)) {
			found = append(found, finding)
		}
	}
	return found
}

func progressionFinding(t *testing.T, out *harmony.Progression, school, kind, value, status string, path []harmony.ChoiceRef) harmony.Finding {
	t.Helper()
	for _, finding := range progressionFindings(out, school, kind, path) {
		if finding.Value == value && finding.Status == status {
			assert.NotEmpty(t, finding.Rules, "%s %s at %v", kind, value, path)
			if status == "confirmed" {
				assert.Empty(t, finding.Reason)
			}
			return finding
		}
	}
	t.Fatalf("no %s %s=%q (%s) at %v", school, kind, value, status, path)
	return harmony.Finding{}
}

func progressionHasRule(finding harmony.Finding, applicable ...string) bool {
	for _, rule := range finding.Rules {
		if slices.Contains(applicable, rule) {
			return true
		}
	}
	return false
}

func progressionRequireRule(t *testing.T, finding harmony.Finding, applicable ...string) {
	t.Helper()
	assert.True(t, progressionHasRule(finding, applicable...), "%s %s=%s at %v cites %v; want one of %v",
		finding.School, finding.Kind, finding.Value, finding.Path, finding.Rules, applicable)
}

func TestProgressionRuleMatchingRejectsUnrelatedEvidence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		rules []string
		want  bool
	}{
		{name: "missing rules"},
		{name: "nonempty placeholders", rules: []string{"placeholder", "tonal-function/inv-180"}},
		{name: "only unrelated rule", rules: []string{"non-chord-tone/inv-3"}},
		{name: "includes applicable rule", rules: []string{"tonal-function/var-17", "tonal-function/inv-18"}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, progressionHasRule(harmony.Finding{Rules: tc.rules}, "tonal-function/inv-18", "tonal-function/op-2"))
		})
	}
}

func progressionHas(out *harmony.Progression, school, kind, value string, path []harmony.ChoiceRef) bool {
	for _, finding := range progressionFindings(out, school, kind, path) {
		if finding.Status == "confirmed" && finding.Value == value {
			return true
		}
	}
	return false
}

func progressionRomans(t *testing.T, out *harmony.Progression, want ...string) {
	t.Helper()
	require.Len(t, out.Frames, len(want))
	for i, roman := range want {
		require.Len(t, out.Frames[i].Degrees, 1)
		assert.Equal(t, roman, out.Frames[i].Degrees[0].Reading.Roman, "frame %d", i)
	}
}

type progressionNote struct {
	pitch string // An empty pitch is a rest.
	base  duration.Base
	tie   bool
}

type progressionLine [][]progressionNote // One slice per local bar.

func progressionWrittenNote(src settings.Source, name string) note.Note {
	// Test data use a single ASPN octave digit and ASCII accidentals.
	octave, err := strconv.Atoi(name[len(name)-1:])
	if err != nil {
		panic(err)
	}
	spellingText := strings.NewReplacer("#", "+1", "b", "-1").Replace(name[:len(name)-1])
	return note.MustFromASPN(spelling.MustParse(spellingText), octave, cents.Zero(), src)
}

func progressionPart(grid measure.Grid, line progressionLine) (*track.Track, track.VoiceID) {
	piano := instrument.MustNew(instrument.Piano())
	part := track.MustNew(piano, grid)
	voice := part.MustVoices()[0]
	var cells []track.BarEdit
	for i, bar := range line {
		var events []*event.Event
		for _, n := range bar {
			d := event.MustWrittenDuration(duration.MustNewWritten(n.base, 0))
			content := event.RestContent()
			if n.pitch != "" {
				content = event.MustNoteContent(progressionWrittenNote(piano, n.pitch))
			}
			var marks event.Marks
			if n.tie {
				marks.Ties = []int{0}
			}
			events = append(events, event.MustNew(content, d, marks))
		}
		cells = append(cells, track.BarEdit{Voice: voice, Bar: i + 1, Events: events})
	}
	return part.MustEdit(track.Edit{Bars: cells}), voice
}

func progressionTempo() tempo.Tempo {
	return tempo.MustNewQuarter(fraction.MustNew(90, 1))
}

func progressionScore(grid measure.Grid, lines ...progressionLine) (*score.Score, []score.PartID) {
	result := score.MustNew(tempomap.MustNew(progressionTempo()))
	var ids []score.PartID
	for _, line := range lines {
		part, _ := progressionPart(grid, line)
		var id score.PartID
		result, id = result.MustAdd(part)
		ids = append(ids, id)
	}
	return result, ids
}

func progressionQuarters(pitches ...string) progressionLine {
	notes := make([]progressionNote, len(pitches))
	for i, p := range pitches {
		notes[i] = progressionNote{pitch: p, base: duration.Quarter}
	}
	return progressionLine{notes}
}

func progressionFourFour() measure.Grid {
	return measure.MustNew(meter.FourFour()).MustWithBarCount(1)
}

func progressionCadence() harmony.ProgressionRequest {
	in := progressionSequence("C", "ionian", progressionSupport("F", progressionMajor),
		progressionSupport("G", progressionDominant), progressionSupport("C", progressionMajor))
	in.Phrases = []harmony.PhraseMark{{Kind: "cadential-dominant", First: 1, Last: 1}}
	return in
}

func progressionCadenceLines() []progressionLine {
	return []progressionLine{
		progressionQuarters("F2", "G2", "C3"),
		progressionQuarters("A3", "B3", "C4"),
		progressionQuarters("C5", "D5", "C5"),
		progressionQuarters("F4", "F4", "E4"),
	}
}

func progressionPhraseRole(t *testing.T, got *harmony.Progression, value string, subject harmony.ChoiceRef, neighbors ...harmony.ChoiceRef) {
	t.Helper()
	section := got.Sections[subject.Section]
	wantRefs := append([]harmony.ChoiceRef{subject}, neighbors...)
	var found bool
	for _, f := range progressionFindings(got, "OMT", "phrase-role", nil) {
		if f.Value != value || f.Status != "confirmed" {
			continue
		}
		atSubject := f.Start.Equal(section.Start) && f.End.Equal(section.End)
		if !atSubject && !slices.Contains(f.Path, subject) {
			continue
		}
		found = true
		assert.True(t, atSubject, "%s uses the interval of its subject: %+v", value, f)
		assert.ElementsMatch(t, wantRefs, f.Path, "%s cites the subject and the applicable neighboring readings", value)
		assert.Empty(t, f.Reason)
		assert.NotEmpty(t, f.Rules)
	}
	require.True(t, found, "no confirmed OMT %s for %v", value, subject)
}

// K-1: the harmonic transition and each voice's actual motion are separate findings.
func TestAnalyzeProgressionCadence(t *testing.T) {
	t.Parallel()
	in := progressionCadence()
	var ids []score.PartID
	in.Score, ids = progressionScore(progressionFourFour(), progressionCadenceLines()...)
	got := progressionAnalyze(t, in)
	progressionRomans(t, got, "IV", "V7", "I")
	for _, school := range []struct {
		name   string
		groups []string
	}{{"OMT", []string{"PD", "D", "T"}}, {"AM", []string{"S", "D", "T"}}} {
		for i, group := range school.groups {
			progressionFinding(t, got, school.name, "group", group, "confirmed", progressionPath(i))
		}
		transition := progressionFinding(t, got, school.name, "transition", "resolve-tonic", "confirmed", progressionPath(1, 2))
		assert.True(t, transition.Start.Equal(progressionTick(4)))
		assert.True(t, transition.End.Equal(progressionTick(8)))
		switch school.name {
		case "OMT":
			progressionRequireRule(t, transition, "tonal-function/inv-20", "tonal-function/inv-25", "tonal-function/op-3")
		case "AM":
			progressionRequireRule(t, transition, "tonal-function/inv-23", "tonal-function/inv-25", "tonal-function/op-3")
		}
	}
	strength := progressionFinding(t, got, "OMT", "pd-strength", "strong", "confirmed", progressionPath(0))
	progressionRequireRule(t, strength, "tonal-function/inv-18", "tonal-function/op-2")
	preparation := progressionFinding(t, got, "OMT", "transition", "prepare-dominant", "confirmed", progressionPath(0, 1))
	assert.True(t, preparation.Start.Equal(progressionTick(0)))
	assert.True(t, preparation.End.Equal(progressionTick(4)))
	progressionRequireRule(t, preparation, "tonal-function/inv-7", "tonal-function/inv-18", "tonal-function/var-17", "tonal-function/op-2", "progression/ФП-3")
	progressionPhraseRole(t, got, "predominant", harmony.ChoiceRef{Section: 0}, harmony.ChoiceRef{Section: 1})

	motions := progressionFindings(got, "", "observed-motion", progressionPath(1, 2))
	want := map[score.PartID][3]int{ids[0]: {1, 5, 1}, ids[1]: {3, 7, 1}, ids[2]: {5, 2, 1}, ids[3]: {7, 4, 3}}
	seen := make(map[score.PartID][3]int)
	for _, finding := range motions {
		if finding.Status != "confirmed" {
			continue
		}
		require.NotNil(t, finding.Motion)
		require.Len(t, finding.Sounds, 2)
		from := got.Sounds[finding.Sounds[0]].Sources[0]
		to := got.Sounds[finding.Sounds[1]].Sources[0]
		assert.Equal(t, from.Source.Part, to.Source.Part)
		assert.Equal(t, measure.MustNewAddress(1, progressionTick(4)), from.Address)
		assert.Equal(t, measure.MustNewAddress(1, progressionTick(8)), to.Address)
		assert.NotEmpty(t, finding.Rules)
		seen[from.Source.Part] = [3]int{finding.Motion.Member, finding.Motion.From.Number, finding.Motion.To.Number}
	}
	assert.Equal(t, want, seen)

	in.Score = nil
	withoutScore := progressionAnalyze(t, in)
	for _, school := range []string{"OMT", "AM"} {
		progressionFinding(t, withoutScore, school, "expected-motion", "typical", "confirmed", progressionPath(1, 2))
		noLine := progressionFinding(t, withoutScore, school, "motion-match", "", "insufficient", progressionPath(1, 2))
		assert.Equal(t, "no-line", noLine.Reason)
	}
	assert.Empty(t, progressionFindings(withoutScore, "", "observed-motion", progressionPath(1, 2)))
}

// K-2: a raised leading tone supplies the dominant of A minor.
func TestAnalyzeProgressionMinorCadence(t *testing.T) {
	t.Parallel()
	in := progressionSequence("A", "harmonic-minor", progressionSupport("D", progressionMinor),
		progressionSupport("E", progressionDominant), progressionSupport("A", progressionMinor))
	got := progressionAnalyze(t, in)
	progressionRomans(t, got, "iv", "V7", "i")
	progressionFinding(t, got, "OMT", "group", "PD", "confirmed", progressionPath(0))
	progressionFinding(t, got, "AM", "principal", "s", "confirmed", progressionPath(0))
	progressionFinding(t, got, "AM", "principal", "t", "confirmed", progressionPath(2))
	for _, school := range []string{"OMT", "AM"} {
		progressionFinding(t, got, school, "group", "D", "confirmed", progressionPath(1))
		progressionFinding(t, got, school, "group", "T", "confirmed", progressionPath(2))
		progressionFinding(t, got, school, "transition", "resolve-tonic", "confirmed", progressionPath(1, 2))
		motion := progressionExpected(t, got, school, "typical", progressionPath(1, 2), 3, 7, 1)
		assert.Equal(t, "up", motion.Direction)
	}

	natural := progressionSequence("A", "aeolian", progressionSupport("E", progressionMinorSeventh),
		progressionSupport("A", progressionMinor), progressionSupport("G", progressionDominant), progressionSupport("A", progressionMinor))
	got = progressionAnalyze(t, natural)
	progressionRomans(t, got, "v7", "i", "VII7", "i")
	for _, school := range []string{"OMT", "AM"} {
		progressionUnsupportedGroup(t, got, school, progressionPath(2))
	}
	for _, school := range []string{"OMT", "AM"} {
		for _, path := range [][]harmony.ChoiceRef{progressionPath(0, 1), progressionPath(2, 3)} {
			assert.False(t, progressionHas(got, school, "transition", "resolve-tonic", path))
			assert.Empty(t, progressionFindings(got, school, "expected-motion", path))
		}
	}
}

func progressionUnsupportedGroup(t *testing.T, got *harmony.Progression, school string, path []harmony.ChoiceRef) {
	t.Helper()
	for _, finding := range progressionFindings(got, school, "group", path) {
		assert.NotEqual(t, "confirmed", finding.Status, "%s group %s at %v", school, finding.Value, path)
	}
	outside := progressionFinding(t, got, school, "group", "", "outside-rule", path)
	assert.Equal(t, "unsupported-form", outside.Reason)
}

// K-3: the modal table distinguishes literal chord qualities and each school's coverage.
func TestAnalyzeProgressionSixModes(t *testing.T) {
	t.Parallel()
	type chordCase struct {
		root, kind, principal, am, omt string
		degree                         int
	}
	tests := []struct {
		name, tonic, mode string
		chords            []chordCase
	}{
		{"natural major", "C", "ionian", []chordCase{
			{"C", progressionMajor, "T", "T", "T", 1}, {"F", progressionMajor, "S", "S", "PD", 4},
			{"G", progressionMajor, "D", "D", "D", 5}, {"D", progressionMinorSeventh, "", "S", "PD", 2},
			{"G", progressionDominant, "", "D", "D", 5}, {"B", progressionHalfDiminished, "", "D", "D", 7},
		}},
		{"harmonic major", "C", "harmonic-major", []chordCase{
			{"C", progressionMajor, "T", "T", "", 1}, {"F", progressionMinor, "s", "S", "", 4},
			{"G", progressionMajor, "D", "D", "", 5}, {"D", progressionHalfDiminished, "", "S", "", 2},
			{"G", progressionDominant, "", "D", "", 5}, {"B", progressionDiminished, "", "D", "D", 7},
		}},
		{"melodic major", "C", "melodic-major", []chordCase{
			{"C", progressionMajor, "T", "T", "", 1}, {"F", progressionMinor, "s", "S", "", 4},
			{"G", progressionMinor, "d", "D", "", 5}, {"D", progressionHalfDiminished, "", "S", "", 2},
			{"G", progressionMinorSeventh, "", "", "", 5}, {"B-1", progressionDominant, "", "", "", 7},
		}},
		{"natural minor", "A", "aeolian", []chordCase{
			{"A", progressionMinor, "t", "T", "T", 1}, {"D", progressionMinor, "s", "S", "PD", 4},
			{"E", progressionMinor, "d", "D", "", 5}, {"B", progressionHalfDiminished, "", "S", "PD", 2},
			{"E", progressionMinorSeventh, "", "", "", 5}, {"G", progressionDominant, "", "", "", 7},
		}},
		{"harmonic minor", "A", "harmonic-minor", []chordCase{
			{"A", progressionMinor, "t", "T", "T", 1}, {"D", progressionMinor, "s", "S", "PD", 4},
			{"E", progressionMajor, "D", "D", "D", 5}, {"B", progressionHalfDiminished, "", "S", "PD", 2},
			{"E", progressionDominant, "", "D", "D", 5}, {"G+1", progressionDiminished, "", "D", "D", 7},
			{"C", "triad-augmented", "", "", "", 3},
		}},
		{"melodic minor transposed to D", "D", "melodic-minor", []chordCase{
			{"D", progressionMinor, "t", "T", "T", 1}, {"G", progressionMajor, "S", "S", "", 4},
			{"A", progressionMajor, "D", "D", "D", 5}, {"E", progressionMinorSeventh, "", "S", "", 2},
			{"A", progressionDominant, "", "D", "D", 5}, {"C+1", progressionHalfDiminished, "", "D", "D", 7},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var choices []harmony.HarmonicSupport
			for _, c := range tc.chords {
				choices = append(choices, progressionSupport(c.root, c.kind))
			}
			got := progressionAnalyze(t, progressionSequence(tc.tonic, tc.mode, choices...))
			require.Len(t, got.Frames, len(tc.chords))
			for i, c := range tc.chords {
				path := progressionPath(i)
				require.Len(t, got.Frames[i].Degrees, 1)
				assert.Equal(t, c.degree, got.Frames[i].Degrees[0].Reading.Degree.Number)
				assert.Zero(t, got.Frames[i].Degrees[0].Reading.Degree.Alter)
				if c.principal != "" {
					progressionFinding(t, got, "AM", "principal", c.principal, "confirmed", path)
				}
				if c.am != "" {
					progressionFinding(t, got, "AM", "group", c.am, "confirmed", path)
				}
				if c.omt != "" {
					progressionFinding(t, got, "OMT", "group", c.omt, "confirmed", path)
				}
				if c.kind == "triad-augmented" {
					assert.False(t, progressionHas(got, "OMT", "pd-strength", "weak", path))
					progressionUnsupportedGroup(t, got, "OMT", path)
				}
			}
		})
	}
}

// K-4: a chord's group and its role in the phrase answer different questions.
func TestAnalyzeProgressionPhraseRoles(t *testing.T) {
	t.Parallel()
	in := progressionSequence("C", "ionian", progressionSupport("E", progressionMinor),
		progressionSupport("D", progressionMinor), progressionSupport("G", progressionDominant), progressionSupport("C", progressionMajor))
	in.Phrases = []harmony.PhraseMark{{Kind: "cadential-dominant", First: 2, Last: 2}}
	got := progressionAnalyze(t, in)
	progressionFinding(t, got, "OMT", "pd-strength", "weak", "confirmed", progressionPath(0))
	progressionFinding(t, got, "OMT", "group", "PD", "confirmed", progressionPath(0))
	progressionFinding(t, got, "AM", "composition", "D", "confirmed", progressionPath(0))
	progressionFinding(t, got, "AM", "kinship", "conditional-tonic", "confirmed", progressionPath(0))

	plagal := progressionSequence("C", "ionian", progressionSupport("C", progressionMajor),
		progressionSupport("F", progressionMajor), progressionSupport("C", progressionMajor))
	plagal.Phrases = []harmony.PhraseMark{{Kind: "plagal", First: 0, Last: 2}}
	plagal.Sections[2].Choices = []harmony.HarmonicSupport{progressionSupport("E", progressionMinor), progressionSupport("C", progressionMajor)}
	got = progressionAnalyze(t, plagal)
	progressionFinding(t, got, "OMT", "group", "PD", "confirmed", progressionPath(1))
	progressionPhraseRole(t, got, "tonic-prolongation", harmony.ChoiceRef{Section: 1}, harmony.ChoiceRef{Section: 0},
		harmony.ChoiceRef{Section: 2, Choice: 1})

	cadential := progressionCadence()
	cadential.Sections[1].Choices = []harmony.HarmonicSupport{progressionSupport("E", progressionMinor), progressionSupport("G", progressionDominant)}
	got = progressionAnalyze(t, cadential)
	progressionPhraseRole(t, got, "predominant", harmony.ChoiceRef{Section: 0}, harmony.ChoiceRef{Section: 1, Choice: 1})

	cadential.Phrases = nil
	got = progressionAnalyze(t, cadential)
	progressionFinding(t, got, "OMT", "group", "PD", "confirmed", progressionPath(0))
	assert.False(t, progressionHas(got, "OMT", "phrase-role", "predominant", nil))
}

// K-4 and K-9: the preceding C–F transition cannot borrow the final C from another reading.
func TestAnalyzeProgressionPlagalContinuationAlternatives(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                string
		hasTonicAlternative bool
	}{
		{name: "only non-tonic continuation"},
		{name: "non-tonic and tonic alternatives", hasTonicAlternative: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := progressionSequence("C", "ionian", progressionSupport("C", progressionMajor),
				progressionSupport("F", progressionMajor), progressionSupport("E", progressionMinor))
			in.Phrases = []harmony.PhraseMark{{Kind: "plagal", First: 0, Last: 2}}
			if tc.hasTonicAlternative {
				in.Sections[2].Choices = append(in.Sections[2].Choices, progressionSupport("C", progressionMajor))
			}
			got := progressionAnalyze(t, in)
			left, middle := harmony.ChoiceRef{Section: 0}, harmony.ChoiceRef{Section: 1}
			tonic := harmony.ChoiceRef{Section: 2, Choice: 1}
			for _, f := range progressionFindings(got, "OMT", "transition", nil) {
				if f.Status != "confirmed" || f.Value != "tonic-prolongation" {
					continue
				}
				firstPair := f.Start.Equal(in.Sections[0].Start) && f.End.Equal(in.Sections[1].Start)
				hasPair := slices.Contains(f.Path, left) && slices.Contains(f.Path, middle)
				if !firstPair && !hasPair {
					continue
				}
				if !tc.hasTonicAlternative {
					t.Errorf("C–F–Em cannot confirm tonic prolongation: %v", f.Path)
					continue
				}
				assert.Contains(t, f.Path, tonic, "confirmed prolongation requires the final tonic")
				assert.NotContains(t, f.Path, harmony.ChoiceRef{Section: 2}, "the Em branch cannot confirm tonic prolongation")
			}
			if tc.hasTonicAlternative {
				progressionPhraseRole(t, got, "tonic-prolongation", middle, left, tonic)
			} else {
				assert.False(t, progressionHas(got, "OMT", "phrase-role", "tonic-prolongation", nil))
			}
		})
	}
}

func progressionExpected(t *testing.T, got *harmony.Progression, school, value string, path []harmony.ChoiceRef, member, from, to int) harmony.ResolutionMotion {
	t.Helper()
	for _, finding := range progressionFindings(got, school, "expected-motion", path) {
		if finding.Value == value && finding.Status == "confirmed" && finding.Motion != nil &&
			finding.Motion.Member == member && finding.Motion.From.Number == from && finding.Motion.To.Number == to {
			assert.NotEmpty(t, finding.Rules)
			return *finding.Motion
		}
	}
	t.Fatalf("no %s %s expected motion for chord member %d: %d to %d", school, value, member, from, to)
	return harmony.ResolutionMotion{}
}

// K-5: a leading tone can resolve during a deceptive transition, and schools may differ on a model motion.
func TestAnalyzeProgressionSchoolSpecificMotions(t *testing.T) {
	t.Parallel()
	t.Run("deceptive transition", func(t *testing.T) {
		t.Parallel()
		in := progressionSequence("C", "ionian", progressionSupport("G", progressionDominant), progressionSupport("A", progressionMinor))
		in.Phrases = []harmony.PhraseMark{{Kind: "cadential-dominant", First: 0, Last: 0}}
		in.Score, _ = progressionScore(progressionFourFour(), progressionQuarters("B3", "C4"))
		got := progressionAnalyze(t, in)
		path := progressionPath(0, 1)
		progressionFinding(t, got, "OMT", "transition", "deceptive", "confirmed", path)
		for _, school := range []string{"OMT", "AM"} {
			assert.False(t, progressionHas(got, school, "transition", "resolve-tonic", path))
		}
		f := progressionFinding(t, got, "", "observed-motion", "observed", "confirmed", path)
		require.NotNil(t, f.Motion)
		assert.Equal(t, 7, f.Motion.From.Number)
		assert.Equal(t, 1, f.Motion.To.Number)
		assert.Equal(t, "up", f.Motion.Direction)
	})
	t.Run("leading-tone seventh", func(t *testing.T) {
		t.Parallel()
		in := progressionSequence("A", "harmonic-minor", progressionSupport("G+1", progressionDiminished), progressionSupport("A", progressionMinor))
		in.Score, _ = progressionScore(progressionFourFour(), progressionQuarters("G#2", "A2"), progressionQuarters("B3", "C4"),
			progressionQuarters("F4", "E4"), progressionQuarters("D5", "C5"))
		got := progressionAnalyze(t, in)
		path := progressionPath(0, 1)
		assert.Equal(t, "up", progressionExpected(t, got, "AM", "typical", path, 3, 2, 3).Direction)
		progressionExpected(t, got, "OMT", "typical", path, 3, 2, 1)
		for _, school := range []struct{ name, match string }{{"AM", "typical"}, {"OMT", "different"}} {
			var matched bool
			for _, f := range progressionFindings(got, school.name, "motion-match", path) {
				if f.Motion != nil && f.Motion.Member == 3 && f.Status == "confirmed" {
					assert.Equal(t, school.match, f.Value)
					assert.NotEmpty(t, f.Rules)
					matched = true
				}
			}
			assert.True(t, matched, "member 3 in %s", school.name)
		}
	})
}

func progressionAlternative(got *harmony.Progression, school string, path []harmony.ChoiceRef, member, from, to int, direction string) bool {
	for _, f := range progressionFindings(got, school, "expected-motion", path) {
		if f.Value == "alternative" && (f.Status == "confirmed" || f.Status == "alternative") && f.Motion != nil &&
			f.Motion.Member == member && f.Motion.From.Number == from && f.Motion.To.Number == to && f.Motion.Direction == direction {
			return true
		}
	}
	return false
}

// FP-4: hearing a note go downward does not itself establish a permitted alternative.
func TestAnalyzeProgressionDominantVoicingAlternatives(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		third     string
		inversion int
		holdRoot  bool
		wantAM    bool
	}{
		{name: "inner leading tone above the bass's octave", third: "B3", wantAM: true},
		{name: "leading tone in the bass's octave", third: "B2"},
		{name: "inversion can hold the root", third: "B2", inversion: 1, holdRoot: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g7 := progressionSupport("G", progressionDominant)
			g7.Reading.Inversion = tc.inversion
			root := progressionQuarters("G2", "C3")
			third := progressionQuarters(tc.third, "G3")
			if tc.holdRoot {
				g7.Reading.Bass = spelling.MustParse("B")
				root = progressionLine{{{pitch: "G3", base: duration.Quarter, tie: true}, {pitch: "G3", base: duration.Quarter}}}
				third = progressionQuarters("B2", "C3")
			}
			in := progressionSequence("C", "ionian", g7, progressionSupport("C", progressionMajor))
			in.Score, _ = progressionScore(progressionFourFour(), root, third, progressionQuarters("D4", "C4"), progressionQuarters("F4", "E4"))
			got := progressionAnalyze(t, in)
			path := progressionPath(0, 1)
			if tc.holdRoot {
				for _, school := range []string{"OMT", "AM"} {
					held := progressionAlternative(got, school, path, 1, 5, 5, "held")
					for _, f := range progressionFindings(got, school, "expected-motion", path) {
						if f.Value == "typical" && f.Status == "confirmed" && f.Motion != nil && f.Motion.Member == 1 &&
							f.Motion.From.Number == 5 && f.Motion.To.Number == 5 && f.Motion.Direction == "held" {
							held = true
						}
					}
					assert.True(t, held, "%s permits the common G to remain held", school)
				}
				return
			}
			assert.Equal(t, tc.wantAM, progressionAlternative(got, "AM", path, 3, 7, 5, "down"))
		})
	}
}

func TestAnalyzeProgressionLeadingToneSeventhSpacing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name            string
		lines           []progressionLine
		wideAlternative bool
	}{
		{"wide with third above seventh", []progressionLine{progressionQuarters("G#2", "A2"), progressionQuarters("F3", "E3"),
			progressionQuarters("B4", "A4"), progressionQuarters("D6", "C6")}, true},
		{"mixed with third above seventh", []progressionLine{progressionQuarters("G#2", "A2"), progressionQuarters("F3", "E3"),
			progressionQuarters("B3", "A3"), progressionQuarters("D5", "C5")}, false},
		{"wide with third below seventh", []progressionLine{progressionQuarters("G#2", "A2"), progressionQuarters("B3", "A3"),
			progressionQuarters("F4", "E4"), progressionQuarters("D6", "C6")}, false},
		{"seventh not witnessed", []progressionLine{progressionQuarters("G#2", "A2"), progressionQuarters("B4", "A4"),
			progressionQuarters("D6", "C6")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := progressionSequence("A", "harmonic-minor", progressionSupport("G+1", progressionDiminished), progressionSupport("A", progressionMinor))
			in.Score, _ = progressionScore(progressionFourFour(), tc.lines...)
			got := progressionAnalyze(t, in)
			path := progressionPath(0, 1)
			progressionExpected(t, got, "AM", "typical", path, 3, 2, 3)
			assert.Equal(t, tc.wideAlternative, progressionAlternative(got, "AM", path, 3, 2, 1, "down"))
		})
	}
}
