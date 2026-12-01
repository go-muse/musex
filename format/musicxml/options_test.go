package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/tempo"

	"github.com/stretchr/testify/assert"
)

// enumCase is one value of an enumeration with its expected validity and
// text.
type enumCase struct {
	name    string
	value   uint8
	valid   bool
	text    string
	isValid func() bool
	str     func() string
}

func pitchModeCase(name string, v musicxml.PitchMode, valid bool, text string) enumCase {
	return enumCase{name, uint8(v), valid, text, v.IsValid, v.String}
}

func microtoneModeCase(name string, v musicxml.MicrotoneMode, valid bool, text string) enumCase {
	return enumCase{name, uint8(v), valid, text, v.IsValid, v.String}
}

func voiceKindCase(name string, v musicxml.VoiceKind, valid bool, text string) enumCase {
	return enumCase{name, uint8(v), valid, text, v.IsValid, v.String}
}

func entryKindCase(name string, v musicxml.EntryKind, valid bool, text string) enumCase {
	return enumCase{name, uint8(v), valid, text, v.IsValid, v.String}
}

func settingCase(name string, v musicxml.Setting, valid bool, text string) enumCase {
	return enumCase{name, uint8(v), valid, text, v.IsValid, v.String}
}

func levelCase(name string, v musicxml.Level, valid bool, text string) enumCase {
	return enumCase{name, uint8(v), valid, text, v.IsValid, v.String}
}

func conversionCase(name string, v musicxml.Conversion, valid bool, text string) enumCase {
	return enumCase{name, uint8(v), valid, text, v.IsValid, v.String}
}

func reasonCase(name string, v musicxml.Reason, valid bool, text string) enumCase {
	return enumCase{name, uint8(v), valid, text, v.IsValid, v.String}
}

// TestEnumerations checks IsValid and String of all eight enumerations,
// including zero and values outside the list (architecture 4.2).
func TestEnumerations(t *testing.T) {
	t.Parallel()

	tests := []enumCase{
		pitchModeCase("PitchMode zero", 0, false, "PitchMode(invalid)"),
		pitchModeCase("PitchSounding", musicxml.PitchSounding, true, "sounding"),
		pitchModeCase("PitchWritten", musicxml.PitchWritten, true, "written"),
		pitchModeCase("PitchMode after the list", 3, false, "PitchMode(invalid)"),
		pitchModeCase("PitchMode 255", 255, false, "PitchMode(invalid)"),

		microtoneModeCase("MicrotoneMode zero", 0, false, "MicrotoneMode(invalid)"),
		microtoneModeCase("MicrotonesCents", musicxml.MicrotonesCents, true, "cents"),
		microtoneModeCase("MicrotonesAlteration", musicxml.MicrotonesAlteration, true, "alteration"),
		microtoneModeCase("MicrotoneMode after the list", 3, false, "MicrotoneMode(invalid)"),
		microtoneModeCase("MicrotoneMode 255", 255, false, "MicrotoneMode(invalid)"),

		voiceKindCase("VoiceKind zero", 0, false, "VoiceKind(invalid)"),
		voiceKindCase("VoiceFromFile", musicxml.VoiceFromFile, true, "from-file"),
		voiceKindCase("VoiceUnlabeled", musicxml.VoiceUnlabeled, true, "unlabeled"),
		voiceKindCase("VoiceUnmatched", musicxml.VoiceUnmatched, true, "unmatched"),
		voiceKindCase("VoiceKind after the list", 4, false, "VoiceKind(invalid)"),
		voiceKindCase("VoiceKind 255", 255, false, "VoiceKind(invalid)"),

		entryKindCase("EntryKind zero", 0, false, "EntryKind(invalid)"),
		entryKindCase("EntryLoss", musicxml.EntryLoss, true, "loss"),
		entryKindCase("EntryConversion", musicxml.EntryConversion, true, "conversion"),
		entryKindCase("EntryKind after the list", 3, false, "EntryKind(invalid)"),
		entryKindCase("EntryKind 255", 255, false, "EntryKind(invalid)"),

		settingCase("Setting zero", 0, false, "Setting(none)"),
		settingCase("SettingPitchMode", musicxml.SettingPitchMode, true, "pitch-mode"),
		settingCase("SettingMicrotones", musicxml.SettingMicrotones, true, "microtones"),
		settingCase("SettingInstruments", musicxml.SettingInstruments, true, "instruments"),
		settingCase("SettingInitialTempo", musicxml.SettingInitialTempo, true, "initial-tempo"),
		settingCase("SettingFallbackMeter", musicxml.SettingFallbackMeter, true, "fallback-meter"),
		settingCase("Setting after the list", 6, false, "Setting(invalid)"),
		settingCase("Setting 255", 255, false, "Setting(invalid)"),

		levelCase("Level zero", 0, false, "Level(none)"),
		levelCase("LevelHeader", musicxml.LevelHeader, true, "header"),
		levelCase("LevelPart", musicxml.LevelPart, true, "part"),
		levelCase("LevelMeasure", musicxml.LevelMeasure, true, "measure"),
		levelCase("Level after the list", 4, false, "Level(invalid)"),
		levelCase("Level 255", 255, false, "Level(invalid)"),

		conversionCase("Conversion zero", 0, false, "Conversion(none)"),
		conversionCase("ConversionMeterMoved", musicxml.ConversionMeterMoved, true, "meter-moved-to-barline"),
		conversionCase("ConversionLongBar", musicxml.ConversionLongBar, true, "bar-longer-than-meter"),
		conversionCase("ConversionIncompleteBar", musicxml.ConversionIncompleteBar, true, "incomplete-bar"),
		conversionCase("ConversionVoiceNotGiven", musicxml.ConversionVoiceNotGiven, true, "voice-not-given"),
		conversionCase("ConversionGapRest", musicxml.ConversionGapRest, true, "gap-to-rest"),
		conversionCase("ConversionWrittenMismatch", musicxml.ConversionWrittenMismatch, true, "written-duration-mismatch"),
		conversionCase("ConversionTremoloValue", musicxml.ConversionTremoloValue, true, "tremolo-duration-unwritten"),
		conversionCase("ConversionMicrotoneCents", musicxml.ConversionMicrotoneCents, true, "microtone-to-cents"),
		conversionCase("ConversionChordDuration", musicxml.ConversionChordDuration, true, "chord-note-duration-replaced"),
		conversionCase("ConversionMeasureRest", musicxml.ConversionMeasureRest, true, "measure-rest-to-rest"),
		conversionCase("ConversionHiddenNote", musicxml.ConversionHiddenNote, true, "hidden-note"),
		conversionCase("ConversionHiddenRest", musicxml.ConversionHiddenRest, true, "hidden-rest"),
		conversionCase("Conversion far after the list", 200, false, "Conversion(invalid)"),
		conversionCase("Conversion 255", 255, false, "Conversion(invalid)"),

		reasonCase("Reason zero", 0, false, "Reason(none)"),
		reasonCase("ReasonNotYetImported", musicxml.ReasonNotYetImported, true, "not-yet-imported"),
		reasonCase("ReasonTranspositionNotApplied", musicxml.ReasonTranspositionNotApplied, true, "transposition-not-applied"),
		reasonCase("ReasonNoMeasures", musicxml.ReasonNoMeasures, true, "part-without-measures"),
		reasonCase("ReasonConventionalPitch", musicxml.ReasonConventionalPitch, true, "conventional-pitch"),
		reasonCase("ReasonNoChordFirstNote", musicxml.ReasonNoChordFirstNote, true, "chord-without-first-note"),
		reasonCase("ReasonNowhereToMove", musicxml.ReasonNowhereToMove, true, "nowhere-to-move"),
		reasonCase("Reason far after the list", 200, false, "Reason(invalid)"),
		reasonCase("Reason 255", 255, false, "Reason(invalid)"),
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.valid, tt.isValid())
			assert.Equal(t, tt.text, tt.str())
		})
	}
}

// TestEnumerationValues checks that the constants start at 1 in the order
// of the contract (architecture 4.2).
func TestEnumerationValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  []uint8
	}{
		{"PitchMode", []uint8{uint8(musicxml.PitchSounding), uint8(musicxml.PitchWritten)}},
		{"MicrotoneMode", []uint8{uint8(musicxml.MicrotonesCents), uint8(musicxml.MicrotonesAlteration)}},
		{"VoiceKind", []uint8{uint8(musicxml.VoiceFromFile), uint8(musicxml.VoiceUnlabeled), uint8(musicxml.VoiceUnmatched)}},
		{"EntryKind", []uint8{uint8(musicxml.EntryLoss), uint8(musicxml.EntryConversion)}},
		{"Setting", []uint8{
			uint8(musicxml.SettingPitchMode), uint8(musicxml.SettingMicrotones), uint8(musicxml.SettingInstruments),
			uint8(musicxml.SettingInitialTempo), uint8(musicxml.SettingFallbackMeter),
		}},
		{"Level", []uint8{uint8(musicxml.LevelHeader), uint8(musicxml.LevelPart), uint8(musicxml.LevelMeasure)}},
		{"Conversion", []uint8{
			uint8(musicxml.ConversionMeterMoved), uint8(musicxml.ConversionLongBar),
			uint8(musicxml.ConversionIncompleteBar), uint8(musicxml.ConversionVoiceNotGiven),
			uint8(musicxml.ConversionGapRest), uint8(musicxml.ConversionWrittenMismatch),
			uint8(musicxml.ConversionTremoloValue), uint8(musicxml.ConversionMicrotoneCents),
			uint8(musicxml.ConversionChordDuration), uint8(musicxml.ConversionMeasureRest),
			uint8(musicxml.ConversionHiddenNote), uint8(musicxml.ConversionHiddenRest),
		}},
		{"Reason", []uint8{
			uint8(musicxml.ReasonNotYetImported), uint8(musicxml.ReasonTranspositionNotApplied),
			uint8(musicxml.ReasonNoMeasures), uint8(musicxml.ReasonConventionalPitch),
			uint8(musicxml.ReasonNoChordFirstNote), uint8(musicxml.ReasonNowhereToMove),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for i, v := range tt.got {
				assert.Equal(t, uint8(i+1), v, "constant %d of %s", i+1, tt.name)
			}
		})
	}
}

// TestSettingConstructors checks that every With… accepts every value,
// including invalid ones, without a panic, and that the zero Option is
// usable: validity is checked by the import, not by the constructors
// (ТР-4, architecture 4.4, КП-3).
func TestSettingConstructors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		make  func() musicxml.Option
		valid bool
	}{
		{"pitch mode sounding", func() musicxml.Option { return musicxml.WithPitchMode(musicxml.PitchSounding) }, true},
		{"pitch mode written", func() musicxml.Option { return musicxml.WithPitchMode(musicxml.PitchWritten) }, true},
		{"pitch mode zero", func() musicxml.Option { return musicxml.WithPitchMode(0) }, false},
		{"microtones cents", func() musicxml.Option { return musicxml.WithMicrotones(musicxml.MicrotonesCents) }, true},
		{"microtones alteration", func() musicxml.Option { return musicxml.WithMicrotones(musicxml.MicrotonesAlteration) }, true},
		{"microtones out of list", func() musicxml.Option { return musicxml.WithMicrotones(255) }, false},
		{"instrument rule", func() musicxml.Option { return musicxml.WithInstruments(newCountingRule().rule()) }, true},
		{"nil instrument rule", func() musicxml.Option { return musicxml.WithInstruments(nil) }, false},
		{"initial tempo", func() musicxml.Option { return musicxml.WithInitialTempo(quarterTempo(96)) }, true},
		{"unset initial tempo", func() musicxml.Option { return musicxml.WithInitialTempo(tempo.Tempo{}) }, false},
		{"fallback meter", func() musicxml.Option { return musicxml.WithFallbackMeter(meter.FourFour()) }, true},
		{"unset fallback meter", func() musicxml.Option { return musicxml.WithFallbackMeter(meter.Meter{}) }, false},
		{"zero option", func() musicxml.Option { return musicxml.Option{} }, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var opt musicxml.Option
			assert.NotPanics(t, func() { opt = tt.make() })

			res, err := importText(t, kp11().partwise(), opt)
			if tt.valid {
				assert.NoError(t, err)
				assert.NotNil(t, res)
				return
			}
			_ = requireRefusal(t, res, err, musicxml.ErrInvalidSetting)
		})
	}
}
