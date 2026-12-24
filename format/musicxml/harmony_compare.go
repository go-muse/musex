package musicxml

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/harmony"
	"github.com/go-muse/musex/internal/chordform"
	"github.com/go-muse/musex/letter"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/track"
)

// ErrHarmonyArgument reports an invalid comparison address, part or voice
// selection, or a nil or empty result.
var ErrHarmonyArgument = errors.New("format/musicxml: invalid harmony argument")

// HarmonySelection selects one part and its voices. An empty Voices selects
// every voice. Part is the one-based index in Result.Parts.
type HarmonySelection struct {
	Part   int
	Voices []track.VoiceID
}

// HarmonySound identifies a sound and the one-based index of its part.
type HarmonySound struct {
	Part  int
	Sound track.Sound
}

// HarmonyStatus is the outcome of comparing one mark with the selected notes.
type HarmonyStatus string

const (
	// HarmonyUnavailable means the comparison could not be made.
	HarmonyUnavailable HarmonyStatus = "unavailable"
	// HarmonyDifferent means the notes differ from the authored chord.
	HarmonyDifferent HarmonyStatus = "different"
	// HarmonyExact means the notes realize the full authored chord.
	HarmonyExact HarmonyStatus = "exact"
	// HarmonyCompatible means only permitted members are absent.
	HarmonyCompatible HarmonyStatus = "compatible"
)

// HarmonyComparison contains the author's expected members, the differences
// and the independent observations. The zero value has no computed status.
// Result slices belong to the caller. Reason is set only for unavailable
// comparisons. Inversion is -1 when no inversion is established.
type HarmonyComparison struct {
	Status             HarmonyStatus
	Reason             string
	Root, RequiredBass spelling.Spelling
	Expected, Missing  []harmony.Member
	Extra              []spelling.Spelling
	BassMismatch       bool
	Inversion          int
	Sounds             []HarmonySound
	Analysis           *harmony.Analysis
}

// CompareHarmony compares the mark at id to the sounds of the selected parts.
// With no selection it uses all parts and voices. The analysis is independent
// of the author's chord and uses the same order as Sounds.
func (r *Result) CompareHarmony(id HarmonyID, sel ...HarmonySelection) (*HarmonyComparison, error) {
	if r == nil || len(r.Parts) == 0 || id.Part < 1 || id.Measure < 1 || id.Ordinal < 1 {
		return nil, ErrHarmonyArgument
	}
	selected, err := r.harmonyVoices(sel)
	if err != nil {
		return nil, err
	}
	res := &HarmonyComparison{Status: HarmonyUnavailable, Inversion: -1}
	mark := r.harmonyAt(id)
	switch {
	case mark.id == (HarmonyID{}):
		res.Reason = "no-mark"
		return res, nil
	case !mark.position.IsSet():
		res.Reason = "unknown-position"
		return res, nil
	}
	vertical, err := r.harmonySounds(mark.position, selected)
	if err != nil {
		return nil, err
	}
	res.Sounds = vertical.sounds
	if !vertical.unsupported {
		analysis, err := harmony.Analyze(system.Traditional(), vertical.tones...)
		vertical.unsupported = err != nil
		if analysis != nil && vertical.frame != mixedFrames {
			for i, sound := range res.Sounds {
				analysis.Tones[i].Note = sound.Sound.Note
			}
			res.Analysis = analysis
		}
	}
	chord, reason := mark.chord, mark.chordReason
	if reason != "" {
		res.Reason = reason
		return res, nil
	}
	if vertical.unsupported {
		res.Reason = "unsupported-pitch"
		return res, nil
	}
	chord, reason = chord.inFrame(mark, vertical.frame)
	if reason == "unsupported-pitch" {
		res.Reason = reason
		return res, nil
	}
	if len(vertical.sounds) == 0 {
		res.Reason = "no-sounds"
		return res, nil
	}
	if reason != "" {
		res.Reason = reason
		return res, nil
	}
	res.compare(chord)
	return res, nil
}

// MustCompareHarmony is like CompareHarmony but panics with its error.
func (r *Result) MustCompareHarmony(id HarmonyID, sel ...HarmonySelection) *HarmonyComparison {
	comparison, err := r.CompareHarmony(id, sel...)
	if err != nil {
		panic(err)
	}
	return comparison
}

func (r *Result) harmonyAt(id HarmonyID) HarmonyMark {
	if id.Part > len(r.Parts) {
		return HarmonyMark{}
	}
	marks := r.Parts[id.Part-1].Harmonies
	for _, mark := range marks {
		if mark.id == id {
			return mark
		}
	}
	return HarmonyMark{}
}

func (r *Result) harmonyVoices(sel []HarmonySelection) (map[int][]track.VoiceID, error) {
	if len(sel) == 0 {
		return nil, nil
	}
	selected := make(map[int][]track.VoiceID, len(sel))
	for _, choice := range sel {
		if choice.Part < 1 || choice.Part > len(r.Parts) {
			return nil, fmt.Errorf("%w: part %d", ErrHarmonyArgument, choice.Part)
		}
		if _, repeated := selected[choice.Part]; repeated {
			return nil, fmt.Errorf("%w: repeated part %d", ErrHarmonyArgument, choice.Part)
		}
		if len(choice.Voices) > 0 {
			available, err := r.Parts[choice.Part-1].Track.Voices()
			if err != nil {
				return nil, fmt.Errorf("select voices of part %d: %w", choice.Part, err)
			}
			seen := make(map[track.VoiceID]bool, len(choice.Voices))
			for _, id := range choice.Voices {
				if seen[id] || !slices.Contains(available, id) {
					return nil, fmt.Errorf("%w: unknown or repeated voice in part %d", ErrHarmonyArgument, choice.Part)
				}
				seen[id] = true
			}
		}
		selected[choice.Part] = choice.Voices
	}
	return selected, nil
}

type pitchFrame uint8

const (
	writtenFrame pitchFrame = 1 << iota
	soundingFrame
	mixedFrames = writtenFrame | soundingFrame
)

type harmonyVertical struct {
	sounds      []HarmonySound
	tones       []harmony.Tone
	frame       pitchFrame
	unsupported bool
}

func (r *Result) harmonySounds(pos duration.Position, selected map[int][]track.VoiceID) (harmonyVertical, error) {
	var vertical harmonyVertical
	for i, part := range r.Parts {
		voices, chosen := selected[i+1]
		if selected != nil && !chosen {
			continue
		}
		here, err := part.soundsAt(pos, voices)
		if err != nil {
			return harmonyVertical{}, fmt.Errorf("read sounds of part %d: %w", i+1, err)
		}
		if len(here) == 0 {
			continue
		}
		sys := part.pitchSystem
		if sys == nil {
			inst, err := part.Track.Instrument()
			if err != nil {
				return harmonyVertical{}, fmt.Errorf("read instrument of part %d: %w", i+1, err)
			}
			sys = inst.Settings().System()
		}
		traditional, err := sys.HasTraditionalLayout()
		vertical.unsupported = vertical.unsupported || err != nil || !traditional

		activeTies := make(map[track.VoiceID]track.Place)
		for _, sound := range here {
			vertical.sounds = append(vertical.sounds, HarmonySound{Part: i + 1, Sound: sound})
			if !vertical.unsupported {
				tone, err := harmonyTone(sound.Note, sys)
				vertical.unsupported = err != nil
				vertical.tones = append(vertical.tones, tone)
			}
			frame, err := part.soundFrame(sound, pos, activeTies)
			if err != nil {
				return harmonyVertical{}, fmt.Errorf("read pitch context of part %d: %w", i+1, err)
			}
			vertical.frame |= frame
		}
	}
	return vertical, nil
}

// Instruments with the traditional layout can use a different letter as
// their octave boundary. Analyze all parts in the same position system.
func harmonyTone(n note.Note, sys *system.System) (harmony.Tone, error) {
	if sys.Boundary() == letter.C {
		return harmony.Tone{Note: n}, nil
	}
	p, err := n.Pitch()
	if err != nil {
		return harmony.Tone{}, err
	}
	written, err := sys.WrittenOctave(p)
	if err != nil {
		return harmony.Tone{}, err
	}
	p, err = system.Traditional().FromWritten(p.Spelling(), written)
	if err != nil {
		return harmony.Tone{}, err
	}
	converted, err := note.FromPitch(p, n.Cents(), nil)
	return harmony.Tone{Note: converted}, err
}

// A tied sound keeps all its occurrence addresses. The pitch frame at a
// position comes from the active occurrence's note and staff, including when
// the following tied event begins exactly at that position.
func (p Part) soundFrame(sound track.Sound, pos duration.Position, active map[track.VoiceID]track.Place) (pitchFrame, error) {
	if len(p.frames) == 0 {
		return 0, nil
	}
	occurrence := sound.Parts[0]
	if len(sound.Parts) > 1 {
		voice := occurrence.Place.Voice
		place, found := active[voice]
		if !found {
			entry, sounding, err := p.Track.At(voice, pos)
			if err != nil {
				return 0, err
			}
			if !sounding {
				return 0, fmt.Errorf("%w: no active event for tied sound", track.ErrPlace)
			}
			place = entry.Place
			active[voice] = place
		}
		i := slices.IndexFunc(sound.Parts, func(part track.Occurrence) bool { return part.Place == place })
		if i < 0 {
			return 0, fmt.Errorf("%w: no active occurrence for tied sound", track.ErrPlace)
		}
		occurrence = sound.Parts[i]
	}
	if !p.frames[occurrence] {
		return 0, nil
	}
	if p.PitchMode == PitchSounding {
		return soundingFrame, nil
	}
	return writtenFrame, nil
}

func (p Part) soundsAt(pos duration.Position, voices []track.VoiceID) ([]track.Sound, error) {
	grid, err := p.Track.Grid()
	if err != nil {
		return nil, err
	}
	end, finite, err := grid.End()
	if err != nil || (finite && pos.Compare(end) >= 0) {
		return nil, err
	}
	return p.Track.SoundingAt(pos, voices...)
}

func (c authorChord) inFrame(mark HarmonyMark, soundFrame pitchFrame) (authorChord, string) {
	if soundFrame == mixedFrames {
		return authorChord{}, "pitch-frame"
	}
	if mark.pitchMode != PitchSounding {
		if soundFrame == soundingFrame {
			for _, tr := range mark.transposes {
				if !c.identity(tr) {
					return authorChord{}, "pitch-frame"
				}
			}
		}
		return c, ""
	}
	var candidate authorChord
	for i, tr := range mark.transposes {
		if tr.unknownTable() {
			return authorChord{}, "pitch-frame"
		}
		inFrame, ok := c.transposed(tr)
		if !ok {
			return authorChord{}, "unsupported-pitch"
		}
		if i == 0 {
			candidate = inFrame
		} else if !candidate.sameNames(inFrame) {
			return authorChord{}, "pitch-frame"
		}
	}
	if len(mark.transposes) == 0 {
		return c, ""
	}
	if soundFrame == writtenFrame && !c.sameNames(candidate) {
		return authorChord{}, "pitch-frame"
	}
	return candidate, ""
}

func (c authorChord) identity(tr *transposition) bool {
	if !tr.identity(c.root.Letter(), false) || (c.bass.IsValid() && !tr.identity(c.bass.Letter(), false)) {
		return false
	}
	for _, m := range c.members {
		if !tr.identity(m.Name.Letter(), false) {
			return false
		}
	}
	return true
}

func (c authorChord) transposed(tr *transposition) (authorChord, bool) {
	if tr == nil {
		return c, true
	}
	var ok bool
	c.root, ok = transposeHarmonyName(c.root, tr)
	if !ok {
		return authorChord{}, false
	}
	if c.bass.IsValid() {
		c.bass, ok = transposeHarmonyName(c.bass, tr)
		if !ok {
			return authorChord{}, false
		}
	}
	c.members = slices.Clone(c.members)
	for i, m := range c.members {
		c.members[i].Name, ok = transposeHarmonyName(m.Name, tr)
		if !ok {
			return authorChord{}, false
		}
	}
	return c, true
}

func transposeHarmonyName(name spelling.Spelling, tr *transposition) (spelling.Spelling, bool) {
	i := name.Letter().Ordinal()
	alter, err := name.Alteration().RaiseBy(tr.shifts[i])
	if err != nil {
		return spelling.Spelling{}, false
	}
	name, err = spelling.New(tr.letters[i], alter)
	return name, err == nil
}

func (c authorChord) sameNames(other authorChord) bool {
	return c.root.Equal(other.root) && c.bass == other.bass &&
		slices.EqualFunc(c.members, other.members, func(a, b authorMember) bool { return a.Name.Equal(b.Name) })
}

func (res *HarmonyComparison) compare(chord authorChord) {
	res.Root, res.RequiredBass = chord.root, chord.bass
	res.Inversion = chord.inversion
	var bassNames []spelling.Spelling
	for _, i := range res.Analysis.BassIndices {
		bassNames = append(bassNames, res.Sounds[i].Sound.Note.Spelling())
	}
	if res.RequiredBass.IsValid() {
		res.BassMismatch = !slices.Contains(bassNames, res.RequiredBass)
	} else if len(bassNames) > 0 && !slices.ContainsFunc(bassNames, func(name spelling.Spelling) bool { return !name.Equal(bassNames[0]) }) {
		res.Inversion = chord.index(bassNames[0])
	}
	external := res.RequiredBass.IsValid() && chord.inversion == -1
	observed := make(map[spelling.Spelling]bool)
	for _, sound := range res.Sounds {
		name := sound.Sound.Note.Spelling()
		if !external || !name.Equal(res.RequiredBass) {
			observed[name] = true
		}
	}
	for _, member := range chord.members {
		res.Expected = append(res.Expected, member.Member)
		if !observed[member.Name] {
			res.Missing = append(res.Missing, member.Member)
		}
		delete(observed, member.Name)
	}
	for extra := range observed {
		res.Extra = append(res.Extra, extra)
	}
	slices.SortFunc(res.Extra, spelling.Spelling.Compare)
	switch {
	case res.BassMismatch || len(res.Extra) > 0:
		res.Status = HarmonyDifferent
	case len(res.Missing) == 0:
		res.Status = HarmonyExact
	case chord.allowsMissing(res.Missing):
		res.Status = HarmonyCompatible
	default:
		res.Status = HarmonyDifferent
	}
}

func (c authorChord) allowsMissing(missing []harmony.Member) bool {
	if c.mode == "explicit" {
		return false
	}
	if c.mode == "implied" && c.kind == "dominant" && c.unmodified && len(missing) == 1 && missing[0].Degree == 1 {
		return true
	}
	base := xmlChordForms[c.kind]
	if len(base) < 4 {
		return false
	}
	highest := base[len(base)-1].Degree
	hasEleventh := false
	for _, m := range c.members {
		hasEleventh = hasEleventh || (m.Degree == 11 && !slices.Contains(missing, m.Member))
	}
	var degrees []int
	for _, m := range missing {
		i := c.index(m.Name)
		if m.Degree == highest || c.members[i].explicit {
			return false
		}
		degrees = append(degrees, m.Degree)
	}
	extended := c.kind == "dominant-ninth" || c.kind == "dominant-11th" || c.kind == "dominant-13th"
	return chordform.AllowsMissing(highest == 7, extended, hasEleventh, degrees)
}
