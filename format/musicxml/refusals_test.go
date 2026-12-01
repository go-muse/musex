package musicxml_test

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/tempo"

	gomusicxml "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingRule is an instrument rule (Н-в) that records the file parts it
// receives. It refuses for the part with failID, returns nil instruments
// when nilInstrument is set and otherwise a new instrument per part.
type recordingRule struct {
	mu            sync.Mutex
	parts         []musicxml.FilePart
	failID        string
	err           error
	nilInstrument bool
}

func (r *recordingRule) rule() musicxml.InstrumentRule {
	return func(part musicxml.FilePart) (*instrument.Instrument, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.parts = append(r.parts, part)
		if part.ID == r.failID {
			return nil, r.err
		}
		if r.nilInstrument {
			return nil, nil
		}
		return instrument.MustNew(instrument.Violin()), nil
	}
}

func (r *recordingRule) received() []musicxml.FilePart {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]musicxml.FilePart(nil), r.parts...)
}

func filePart(id string, ordinal int) musicxml.FilePart {
	return musicxml.FilePart{ID: id, Name: "Part", Ordinal: ordinal}
}

// refusalCase is an import of one text that refuses with the kind and,
// when place is not nil, with exactly that place.
type refusalCase struct {
	name  string
	text  string
	opts  []musicxml.Option
	kind  error
	place *musicxml.Place
	// check makes further checks of the refusal.
	check func(t *testing.T, refusal *musicxml.Error)
}

func placeOf(p musicxml.Place) *musicxml.Place { return &p }

func runRefusalCases(t *testing.T, cases []refusalCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res, err := importText(t, tc.text, tc.opts...)
			refusal := requireRefusal(t, res, err, tc.kind)
			if tc.place != nil {
				assert.Equal(t, *tc.place, refusal.Place)
			}
			if refusal.Place.Level == musicxml.LevelMeasure && refusal.Place.Bar < 0 {
				assert.NotContains(t, err.Error(), "bar", "no bar in the text when the bar is not known")
			}
			if tc.check != nil {
				tc.check(t, refusal)
			}
		})
	}
}

// TestTraversalRefusals checks the refusals Е-5, Е-6, Е-10 and Е-11 of
// contradictory documents and their places (table 3.8, П-33, 4.6).
func TestTraversalRefusals(t *testing.T) {
	t.Parallel()

	runRefusalCases(t, []refusalCase{
		{
			name:  "no divisions before a note with duration",
			text:  docNoDivisions().partwise(),
			kind:  musicxml.ErrInconsistent,
			place: placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:  "backup before the start of the measure",
			text:  docBackupBeforeStart().partwise(),
			kind:  musicxml.ErrInconsistent,
			place: placeOf(refusalPlace(1, "1", "1/4")),
		},
		{
			name:  "duration 0",
			text:  docZeroDuration().partwise(),
			kind:  musicxml.ErrInconsistent,
			place: placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:  "divisions 0",
			text:  docZeroDivisions().partwise(),
			kind:  musicxml.ErrInconsistent,
			place: placeOf(refusalPlace(1, "1", "0")),
		},
		{
			name:  "note without pitch, rest and unpitched",
			text:  noteWithoutContent,
			kind:  musicxml.ErrInconsistent,
			place: placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:  "note without duration",
			text:  onePart(bar1(c4("4", "whole").withoutDuration())).partwise(),
			kind:  musicxml.ErrInconsistent,
			place: placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:  "beats that are not a meter",
			text:  docUnreadableBeats().partwise(),
			kind:  musicxml.ErrNoMeter,
			place: placeOf(refusalPlace(1, "1", "0")),
		},
		{
			name:  "duration beyond exact arithmetic",
			text:  docHugeDuration().partwise(),
			kind:  musicxml.ErrOutOfRange,
			place: placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
		},
		{
			name:  "instrument without a name: Е-11 of instrument",
			text:  docEmptyNameAndID().partwise(),
			kind:  musicxml.ErrRejected,
			place: placeOf(partPlace("", 1)),
			check: func(t *testing.T, refusal *musicxml.Error) {
				assert.Error(t, refusal.Cause, "Е-11 carries the error of the musex package")
			},
		},
	})
}

// TestRefusalOrder checks the order of the checks of П-34: Е-2, Е-12, Е-3,
// Е-4, the checks Е-5 of the whole document by kind and by document order,
// then the traversal by parts and, in a measure, by document order.
func TestRefusalOrder(t *testing.T) {
	t.Parallel()

	t.Run("input and settings", func(t *testing.T) {
		t.Parallel()
		invalid := musicxml.WithPitchMode(0)
		tests := []struct {
			name string
			call func(t *testing.T) (*musicxml.Result, error)
			kind error
		}{
			{"Е-2 before Е-12: document", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.Import(nil, invalid)
			}, musicxml.ErrNoDocument},
			{"Е-2 before Е-12: XML stream", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.ImportXML(nil, invalid)
			}, musicxml.ErrNoDocument},
			{"Е-2 before Е-12: MXL stream", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.ImportMXL(nil, invalid)
			}, musicxml.ErrNoDocument},
			{"Е-2 before Е-12: path", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.ImportFile("", invalid)
			}, musicxml.ErrNoDocument},
			{"Е-12 before Е-3: XML stream", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.ImportXML(strings.NewReader(notXML), invalid)
			}, musicxml.ErrInvalidSetting},
			{"Е-12 before Е-3: MXL stream", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.ImportMXL(strings.NewReader(""), invalid)
			}, musicxml.ErrInvalidSetting},
			{"Е-12 before Е-3: missing file", func(t *testing.T) (*musicxml.Result, error) {
				return musicxml.ImportFile(filepath.Join(t.TempDir(), "missing.mxl"), invalid)
			}, musicxml.ErrInvalidSetting},
			{"Е-12 before Е-4: opus document", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.Import(gomusicxml.NewOpusDocument(), invalid)
			}, musicxml.ErrInvalidSetting},
			{"Е-12 before Е-4: opus stream", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.ImportXML(strings.NewReader(opusXML), invalid)
			}, musicxml.ErrInvalidSetting},
			{"Е-12 before Е-5", func(t *testing.T) (*musicxml.Result, error) {
				return importText(t, kp37().partwise(), invalid)
			}, musicxml.ErrInvalidSetting},
			{"Е-3 before Е-4: MXL stream with an opus as XML text", func(*testing.T) (*musicxml.Result, error) {
				return musicxml.ImportMXL(strings.NewReader(opusXML))
			}, musicxml.ErrNotRead},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				res, err := tt.call(t)
				_ = requireRefusal(t, res, err, tt.kind)
			})
		}
	})

	t.Run("checks of the whole document", func(t *testing.T) {
		t.Parallel()
		noPlace := musicxml.Place{}
		runRefusalCases(t, []refusalCase{
			{
				name:  "repeated score-part id first: the second score-part",
				text:  docDuplicateScorePart().partwise(),
				kind:  musicxml.ErrInconsistent,
				place: placeOf(partPlace("P1", 3)),
			},
			{
				name:  "unknown part id before a repeated part id",
				text:  docUnknownAndDuplicatePart().partwise(),
				kind:  musicxml.ErrInconsistent,
				place: placeOf(partPlace("PX", 0)),
			},
			{
				name:  "first unknown part by document order",
				text:  docTwoUnknownParts().partwise(),
				kind:  musicxml.ErrInconsistent,
				place: placeOf(partPlace("PY", 0)),
			},
			{
				name:  "unknown part before the refusals of the traversal",
				text:  docOverlapThenUnknownPart().partwise(),
				kind:  musicxml.ErrInconsistent,
				place: placeOf(partPlace("PX", 0)),
			},
			{
				name:  "repeated part id in score-partwise",
				text:  docDuplicatePart().partwise(),
				kind:  musicxml.ErrInconsistent,
				place: placeOf(partPlace("P1", 1)),
			},
			{
				name: "repeated part id in a measure of score-timewise",
				text: timewiseDuplicateInMeasure,
				kind: musicxml.ErrInconsistent,
				place: placeOf(musicxml.Place{
					Level: musicxml.LevelMeasure, PartID: "P1", PartOrdinal: 1,
					MeasureOrdinal: 1, MeasureNumber: "1", Bar: -1, Offset: pos("0"),
				}),
			},
			{
				name:  "score-partwise without a part with measures: no place",
				text:  docOnlyPartWithoutMeasures().partwise(),
				kind:  musicxml.ErrInconsistent,
				place: &noPlace,
			},
			{
				name:  "score-timewise without measures: no place",
				text:  timewiseWithoutMeasures,
				kind:  musicxml.ErrInconsistent,
				place: &noPlace,
			},
		})
	})

	t.Run("traversal", func(t *testing.T) {
		t.Parallel()
		runRefusalCases(t, []refusalCase{
			{
				name:  "part without measures in score-partwise",
				text:  docPartWithoutMeasures().partwise(),
				kind:  musicxml.ErrInconsistent,
				place: placeOf(partPlace("P1", 1)),
			},
			{
				name:  "in a measure: the overlap before a later note without duration",
				text:  docOverlapBeforeMissingDuration().partwise(),
				kind:  musicxml.ErrVoiceOverlap,
				place: placeOf(voiced(refusalPlace(1, "1", "1/4"), "1")),
			},
			{
				name:  "in a measure: a note without duration before a later overlap",
				text:  docMissingDurationBeforeOverlap().partwise(),
				kind:  musicxml.ErrInconsistent,
				place: placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
			},
			{
				name:  "two overlaps in a voice: the later event first in the document",
				text:  docTwoOverlapsReversed().partwise(),
				kind:  musicxml.ErrVoiceOverlap,
				place: placeOf(voiced(refusalPlace(1, "1", "0"), "1")),
			},
			{
				name:  "an event overlaps only the previous event by start",
				text:  docOverlapOnlyWithPrevious().partwise(),
				kind:  musicxml.ErrVoiceOverlap,
				place: placeOf(voiced(refusalPlace(1, "1", "1/4"), "1")),
			},
			{
				name:  "overlaps in two measures: the first measure",
				text:  docOverlapsInTwoMeasures().partwise(),
				kind:  musicxml.ErrVoiceOverlap,
				place: placeOf(voiced(refusalPlace(1, "1", "1/4"), "1")),
			},
			{
				name:  "overlaps in two voices: the later event first in the document",
				text:  docOverlapsInTwoVoices().partwise(),
				kind:  musicxml.ErrVoiceOverlap,
				place: placeOf(voiced(refusalPlace(1, "1", "1/4"), "2")),
			},
			{
				name:  "no meter in the first measure is found at its start",
				text:  docNoMeterAndMissingDuration().partwise(),
				kind:  musicxml.ErrNoMeter,
				place: placeOf(refusalPlace(1, "1", "0")),
			},
		})
	})
}

// TestInstrumentRuleCalls checks when the rule Н-в is called, what it
// receives and what its refusal gives (П-7, П-34, П-34а, 4.4).
func TestInstrumentRuleCalls(t *testing.T) {
	t.Parallel()

	t.Run("once per part, in the order of the part-list", func(t *testing.T) {
		t.Parallel()
		rule := &recordingRule{}
		res := mustImportText(t, docThreeParts().partwise(), musicxml.WithInstruments(rule.rule()))
		assert.Equal(t, []musicxml.FilePart{filePart("P1", 1), filePart("P2", 2), filePart("P3", 3)}, rule.received())
		require.Len(t, res.Parts, 3)
	})
	t.Run("not for a score-part without part", func(t *testing.T) {
		t.Parallel()
		rule := &recordingRule{}
		res := mustImportText(t, docMiddleWithoutPart().partwise(), musicxml.WithInstruments(rule.rule()))

		assert.Equal(t, []musicxml.FilePart{filePart("P1", 1), filePart("P3", 3)}, rule.received())
		require.Len(t, res.Parts, 2)
		assert.Equal(t, filePart("P1", 1), res.Parts[0].File)
		assert.Equal(t, filePart("P3", 3), res.Parts[1].File, "ordinals of Parts may have gaps")
		assertEntries(t, []musicxml.Entry{
			loss("part-list/score-part", partPlace("P2", 2), musicxml.ReasonNoMeasures),
		}, res.Report)
	})
	t.Run("no more calls after a refusal of the rule", func(t *testing.T) {
		t.Parallel()
		ruleErr := errors.New("no instrument for P2")
		rule := &recordingRule{failID: "P2", err: ruleErr}

		res, err := importText(t, docThreeParts().partwise(), musicxml.WithInstruments(rule.rule()))

		refusal := requireRefusal(t, res, err, musicxml.ErrNoInstrument)
		assert.Equal(t, partPlace("P2", 2), refusal.Place)
		assert.ErrorIs(t, err, ruleErr)
		assert.Equal(t, []musicxml.FilePart{filePart("P1", 1), filePart("P2", 2)}, rule.received())
	})
	t.Run("refusal of an earlier part comes before the rule of a later one", func(t *testing.T) {
		t.Parallel()
		rule := &recordingRule{failID: "P2", err: errors.New("no instrument for P2")}

		res, err := importText(t, docOverlapFirst().partwise(), musicxml.WithInstruments(rule.rule()))

		refusal := requireRefusal(t, res, err, musicxml.ErrVoiceOverlap)
		assert.Equal(t, voiced(refusalPlace(1, "1", "1/4"), "1"), refusal.Place)
		assert.Equal(t, []musicxml.FilePart{filePart("P1", 1)}, rule.received())
	})
	t.Run("refusal of the rule comes before the refusals of its measures", func(t *testing.T) {
		t.Parallel()
		rule := &recordingRule{failID: "P1", err: errors.New("no instrument for P1")}

		res, err := importText(t, docOverlapFirst().partwise(), musicxml.WithInstruments(rule.rule()))

		refusal := requireRefusal(t, res, err, musicxml.ErrNoInstrument)
		assert.Equal(t, partPlace("P1", 1), refusal.Place)
		assert.Equal(t, []musicxml.FilePart{filePart("P1", 1)}, rule.received())
	})
	t.Run("not called for refusals before the traversal", func(t *testing.T) {
		t.Parallel()
		texts := []string{
			docOverlapThenUnknownPart().partwise(),
			docOnlyPartWithoutMeasures().partwise(),
			timewiseWithoutMeasures,
		}
		for _, text := range texts {
			rule := &recordingRule{}
			res, err := importText(t, text, musicxml.WithInstruments(rule.rule()))
			_ = requireRefusal(t, res, err, musicxml.ErrInconsistent)
			assert.Empty(t, rule.received())
		}
	})
	t.Run("part without measures refuses before the rule", func(t *testing.T) {
		t.Parallel()
		rule := &recordingRule{}
		res, err := importText(t, docPartWithoutMeasures().partwise(), musicxml.WithInstruments(rule.rule()))
		_ = requireRefusal(t, res, err, musicxml.ErrInconsistent)
		assert.Empty(t, rule.received())
	})
	t.Run("no instance and no error: Е-8 without a cause", func(t *testing.T) {
		t.Parallel()
		rule := &recordingRule{nilInstrument: true}
		res, err := importText(t, kp11().partwise(), musicxml.WithInstruments(rule.rule()))

		refusal := requireRefusal(t, res, err, musicxml.ErrNoInstrument)
		assert.Equal(t, partPlace("P1", 1), refusal.Place)
		assert.Nil(t, refusal.Cause)
	})
	t.Run("unset instance: Е-8 without a cause", func(t *testing.T) {
		t.Parallel()
		rule := func(musicxml.FilePart) (*instrument.Instrument, error) { return &instrument.Instrument{}, nil }
		res, err := importText(t, kp11().partwise(), musicxml.WithInstruments(rule))

		refusal := requireRefusal(t, res, err, musicxml.ErrNoInstrument)
		assert.Equal(t, partPlace("P1", 1), refusal.Place)
		assert.Nil(t, refusal.Cause)
	})
	t.Run("rule receives the name and the abbreviation", func(t *testing.T) {
		t.Parallel()
		rule := &recordingRule{}
		res := mustImportText(t, docAbbreviation().partwise(), musicxml.WithInstruments(rule.rule()))
		want := musicxml.FilePart{ID: "P1", Abbreviation: "Vln.", Ordinal: 1}
		assert.Equal(t, []musicxml.FilePart{want}, rule.received())
		assert.Equal(t, want, onlyPart(t, res).File)
	})
}

// TestSettings checks the settings: Е-12 for each setting and its order,
// the zero Option, the last valid value, and the settings that are checked
// but not applied (4.3, 4.4, П-26, П-27, КП-40).
func TestSettings(t *testing.T) {
	t.Parallel()

	t.Run("Е-12 names the setting", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name    string
			opts    []musicxml.Option
			setting musicxml.Setting
		}{
			{"zero pitch mode", []musicxml.Option{musicxml.WithPitchMode(0)}, musicxml.SettingPitchMode},
			{"pitch mode out of the list", []musicxml.Option{musicxml.WithPitchMode(255)}, musicxml.SettingPitchMode},
			{"zero microtone mode", []musicxml.Option{musicxml.WithMicrotones(0)}, musicxml.SettingMicrotones},
			{"microtone mode out of the list", []musicxml.Option{musicxml.WithMicrotones(3)}, musicxml.SettingMicrotones},
			{"nil instrument rule", []musicxml.Option{musicxml.WithInstruments(nil)}, musicxml.SettingInstruments},
			{"unset initial tempo", []musicxml.Option{musicxml.WithInitialTempo(tempo.Tempo{})}, musicxml.SettingInitialTempo},
			{"unset fallback meter", []musicxml.Option{musicxml.WithFallbackMeter(meter.Meter{})}, musicxml.SettingFallbackMeter},
			{"first invalid by the order of arguments", []musicxml.Option{
				musicxml.WithPitchMode(musicxml.PitchWritten),
				musicxml.WithMicrotones(0),
				musicxml.WithPitchMode(0),
			}, musicxml.SettingMicrotones},
			{"first invalid of several kinds", []musicxml.Option{
				musicxml.WithFallbackMeter(meter.Meter{}),
				musicxml.WithInstruments(nil),
			}, musicxml.SettingFallbackMeter},
			{"invalid even when a valid value of the kind follows", []musicxml.Option{
				musicxml.WithPitchMode(0),
				musicxml.WithPitchMode(musicxml.PitchWritten),
			}, musicxml.SettingPitchMode},
			{"invalid after the zero option", []musicxml.Option{
				{},
				musicxml.WithInitialTempo(tempo.Tempo{}),
			}, musicxml.SettingInitialTempo},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				rule := newCountingRule()
				opts := append([]musicxml.Option{musicxml.WithInstruments(rule.rule())}, tt.opts...)

				res, err := importText(t, kp11().partwise(), opts...)

				refusal := requireRefusal(t, res, err, musicxml.ErrInvalidSetting)
				assert.Equal(t, tt.setting, refusal.Setting)
				assert.Equal(t, musicxml.Place{}, refusal.Place)
				assert.Nil(t, refusal.Cause)
				assert.Zero(t, rule.calls.Load(), "the rule is not called after Е-12")
			})
		}
	})

	t.Run("zero Option sets nothing", func(t *testing.T) {
		t.Parallel()
		without := viewOf(t, mustImportText(t, kp11().partwise()))
		with := viewOf(t, mustImportText(t, kp11().partwise(), musicxml.Option{}, musicxml.Option{}))
		assert.Equal(t, without, with)
	})

	t.Run("last valid value of a kind acts", func(t *testing.T) {
		t.Parallel()
		cents := mustImportText(t, kp23().partwise(),
			musicxml.WithMicrotones(musicxml.MicrotonesAlteration), musicxml.WithMicrotones(musicxml.MicrotonesCents))
		assert.Equal(t, [][]ev{{at("0/1", "C4{50}", "w:1")}}, allEvents(t, onlyPart(t, cents)))

		res, err := importText(t, kp23().partwise(),
			musicxml.WithMicrotones(musicxml.MicrotonesCents), musicxml.WithMicrotones(musicxml.MicrotonesAlteration))
		_ = requireRefusal(t, res, err, musicxml.ErrNoteNotAdmitted)

		meters := mustImportText(t, kp31().partwise(),
			musicxml.WithFallbackMeter(meter.TwoFour()), musicxml.WithFallbackMeter(meter.FourFour()))
		assert.Equal(t, grid4(1), gridText(onlyPart(t, meters)))
		assertEntries(t, nil, meters.Report)

		first := newCountingRule()
		last := newCountingRule()
		rules := mustImportText(t, kp11().partwise(),
			musicxml.WithInstruments(first.rule()), musicxml.WithInstruments(last.rule()))
		assert.Same(t, last.inst, onlyPart(t, rules).Track.MustInstrument())
		assert.Zero(t, first.calls.Load())
		assert.Equal(t, int64(1), last.calls.Load())
	})

	t.Run("pitch mode and initial tempo do not change the parts; Н-г gives the map only without a tempo at 0", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			nd      namedDocument
			initial tempo.Tempo
		}{
			{namedDocument{"КП-11", kp11()}, quarterTempo(120)},
			{namedDocument{"КП-21", kp21()}, quarterTempo(96)},
			{namedDocument{"КП-24", kp24()}, quarterTempo(96)},
		} {
			without := viewOf(t, mustImportText(t, tc.nd.doc.partwise()))
			with := mustImportText(t, tc.nd.doc.partwise(),
				musicxml.WithPitchMode(musicxml.PitchWritten), musicxml.WithInitialTempo(quarterTempo(96)))
			assert.True(t, with.TempoMap.Equal(tempoMap(tc.initial)), "%s: the map with Н-г", tc.nd.name)
			assert.NotNil(t, with.Score, "%s: a score with Н-г", tc.nd.name)

			got := viewOf(t, with)
			for i := range got.Parts {
				assert.Equal(t, musicxml.PitchWritten, got.Parts[i].PitchMode, "%s: the applied mode is Н-а", tc.nd.name)
				got.Parts[i].PitchMode = without.Parts[i].PitchMode
			}
			assert.Equal(t, without.Parts, got.Parts, tc.nd.name)
			assert.Equal(t, without.Report, got.Report, tc.nd.name)
		}
	})

	t.Run("pitch mode without transpose is the value of the setting", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, musicxml.PitchSounding, onlyPart(t, mustImportText(t, kp11().partwise())).PitchMode)
		assert.Equal(t, musicxml.PitchSounding, onlyPart(t, mustImportText(t, kp11().partwise(),
			musicxml.WithPitchMode(musicxml.PitchSounding))).PitchMode)
		assert.Equal(t, musicxml.PitchWritten, onlyPart(t, mustImportText(t, kp11().partwise(),
			musicxml.WithPitchMode(musicxml.PitchWritten))).PitchMode)
	})
}

// TestDefaultInstruments checks the instruments without Н-в: a new
// instance per part with the standard settings, no range and the part name
// or, when it is empty, the id (П-7, 4.4).
func TestDefaultInstruments(t *testing.T) {
	t.Parallel()

	t.Run("name, settings and range", func(t *testing.T) {
		t.Parallel()
		inst := onlyPart(t, mustImportText(t, kp11().partwise())).Track.MustInstrument()
		assert.Equal(t, "Part", inst.Name())
		assert.True(t, inst.Settings().Equal(settings.Standard()), "the standard settings")
		assert.Equal(t, instrument.Range{}, inst.Range(), "no range")
	})
	t.Run("id when the part name is empty", func(t *testing.T) {
		t.Parallel()
		res := mustImportText(t, docAbbreviation().partwise())
		assert.Equal(t, "P1", onlyPart(t, res).Track.MustInstrument().Name())
		assert.Equal(t, musicxml.FilePart{ID: "P1", Abbreviation: "Vln.", Ordinal: 1}, onlyPart(t, res).File)
	})
	t.Run("a new instance for every part and every import", func(t *testing.T) {
		t.Parallel()
		first := mustImportText(t, kp21().partwise())
		second := mustImportText(t, kp21().partwise())
		require.Len(t, first.Parts, 2)
		require.Len(t, second.Parts, 2)
		a := first.Parts[0].Track.MustInstrument()
		assert.NotSame(t, a, first.Parts[1].Track.MustInstrument())
		assert.NotSame(t, a, second.Parts[0].Track.MustInstrument())
		assert.True(t, a.Equal(second.Parts[0].Track.MustInstrument()), "with an equal state")
	})
}

// TestMXLRefusals checks Е-3 and Е-4 of MXL streams (table 3.8).
func TestMXLRefusals(t *testing.T) {
	t.Parallel()

	t.Run("XML text is not MXL", func(t *testing.T) {
		t.Parallel()
		res, err := musicxml.ImportMXL(strings.NewReader(kp11().partwise()))
		refusal := requireRefusal(t, res, err, musicxml.ErrNotRead)
		assert.Error(t, refusal.Cause)
	})
	t.Run("opus in MXL", func(t *testing.T) {
		t.Parallel()
		data := mxlBytes(t, gomusicxml.NewOpusDocument())
		res, err := musicxml.ImportMXL(bytes.NewReader(data))
		_ = requireRefusal(t, res, err, musicxml.ErrUnsupportedKind)
	})
}
