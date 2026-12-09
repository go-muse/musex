package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempomap"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTrack builds a part of two bars in 4/4 with one empty voice.
func newTrack(t *testing.T, inst *instrument.Instrument) *track.Track {
	t.Helper()
	part, err := track.New(inst, measure.MustNew(meter.FourFour()).MustWithBarCount(2))
	require.NoError(t, err)
	return part
}

// firstVoice returns the key of the first voice of a part.
func firstVoice(t *testing.T, part *track.Track) track.VoiceID {
	t.Helper()
	voices, err := part.Voices()
	require.NoError(t, err)
	require.NotEmpty(t, voices)
	return voices[0]
}

// newPart builds a Part with a file part, the pitch mode, one voice and
// two measures.
func newPart(t *testing.T, part *track.Track) musicxml.Part {
	t.Helper()
	return musicxml.Part{
		Track:     part,
		File:      musicxml.FilePart{ID: "P1", Name: "Violin", Abbreviation: "Vln.", Ordinal: 1},
		PitchMode: musicxml.PitchSounding,
		Voices: []musicxml.VoiceSource{
			{Voice: firstVoice(t, part), Kind: musicxml.VoiceFromFile, Value: "1"},
		},
		Measures: []musicxml.MeasureSource{
			{Bar: 1, Ordinal: 1, Number: "1"},
			{Bar: 2, Ordinal: 2, Number: "2"},
		},
	}
}

// TestResultTracks checks Tracks: nil for a nil result and a result
// without parts, otherwise the tracks in the order of Parts in a new slice
// (architecture 4.5).
func TestResultTracks(t *testing.T) {
	t.Parallel()

	t.Run("nil result", func(t *testing.T) {
		t.Parallel()
		var res *musicxml.Result
		assert.NotPanics(t, func() { assert.Nil(t, res.Tracks()) })
	})
	t.Run("result without parts", func(t *testing.T) {
		t.Parallel()
		assert.Nil(t, (&musicxml.Result{}).Tracks())
		assert.Nil(t, (&musicxml.Result{Parts: []musicxml.Part{}}).Tracks())
	})
	t.Run("tracks in the order of parts", func(t *testing.T) {
		t.Parallel()
		violin := newTrack(t, instrument.MustNew(instrument.Violin()))
		piano := newTrack(t, instrument.MustNew(instrument.Piano()))
		res := &musicxml.Result{Parts: []musicxml.Part{newPart(t, violin), newPart(t, piano)}}

		got := res.Tracks()

		require.Len(t, got, 2)
		assert.Same(t, violin, got[0])
		assert.Same(t, piano, got[1])

		got[0] = nil
		again := res.Tracks()
		require.Len(t, again, 2)
		assert.Same(t, violin, again[0], "changing a returned slice does not change the result")
		assert.Same(t, violin, res.Parts[0].Track)
	})
}

// TestPartVoiceAndMeasure checks the lookups of a part: the record with the
// key or bar and true; otherwise an empty record and false (architecture
// 4.5).
func TestPartVoiceAndMeasure(t *testing.T) {
	t.Parallel()

	inst := instrument.MustNew(instrument.Piano())
	part := newTrack(t, inst)
	part, second, err := part.AddVoice()
	require.NoError(t, err)
	first := firstVoice(t, part)
	foreign := firstVoice(t, newTrack(t, inst))

	p := musicxml.Part{
		Track: part,
		Voices: []musicxml.VoiceSource{
			{Voice: first, Kind: musicxml.VoiceFromFile, Value: "1"},
			{Voice: second, Kind: musicxml.VoiceUnlabeled, Layer: 1},
		},
		Measures: []musicxml.MeasureSource{
			{Bar: 0, Ordinal: 1, Number: "0"},
			{Bar: 1, Ordinal: 2, Number: "1"},
			{Bar: 2, Ordinal: 3, Number: "2a"},
		},
	}

	voices := []struct {
		name  string
		voice track.VoiceID
		want  musicxml.VoiceSource
		found bool
	}{
		{"first voice", first, p.Voices[0], true},
		{"second voice", second, p.Voices[1], true},
		{"voice of another part", foreign, musicxml.VoiceSource{}, false},
		{"zero voice key", track.VoiceID{}, musicxml.VoiceSource{}, false},
	}
	for _, tt := range voices {
		t.Run("Voice "+tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := p.Voice(tt.voice)
			assert.Equal(t, tt.found, ok)
			assert.Equal(t, tt.want, got)
		})
	}

	bars := []struct {
		name  string
		bar   int
		want  musicxml.MeasureSource
		found bool
	}{
		{"pickup", 0, p.Measures[0], true},
		{"bar 1", 1, p.Measures[1], true},
		{"bar 2", 2, p.Measures[2], true},
		{"bar after the last", 3, musicxml.MeasureSource{}, false},
		{"negative bar", -1, musicxml.MeasureSource{}, false},
	}
	for _, tt := range bars {
		t.Run("Measure "+tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := p.Measure(tt.bar)
			assert.Equal(t, tt.found, ok)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("empty part", func(t *testing.T) {
		t.Parallel()
		got, ok := musicxml.Part{}.Voice(first)
		assert.False(t, ok)
		assert.Equal(t, musicxml.VoiceSource{}, got)
		m, ok := musicxml.Part{}.Measure(0)
		assert.False(t, ok)
		assert.Equal(t, musicxml.MeasureSource{}, m)
	})
}

// TestPartEqual checks Part.Equal: tracks by Track.Equal, records by ==,
// voices without their keys, nil and empty slices equal (architecture 4.5,
// П-3).
func TestPartEqual(t *testing.T) {
	t.Parallel()

	inst := instrument.MustNew(instrument.Violin())
	base := newPart(t, newTrack(t, inst))
	// The same content in a separately built track: its voice keys differ.
	twin := newPart(t, newTrack(t, inst))
	// The same content with another instance of the same instrument.
	otherInstance := newPart(t, newTrack(t, instrument.MustNew(instrument.Violin())))

	with := func(change func(p *musicxml.Part)) musicxml.Part {
		p := newPart(t, base.Track)
		change(&p)
		return p
	}

	tests := []struct {
		name  string
		a, b  musicxml.Part
		equal bool
	}{
		{"empty parts", musicxml.Part{}, musicxml.Part{}, true},
		{"same content", base, newPart(t, base.Track), true},
		{"separately built tracks, voice keys ignored", base, twin, true},
		{"another instance of the instrument", base, otherInstance, false},
		{"empty and built", musicxml.Part{}, base, false},
		{"file id", base, with(func(p *musicxml.Part) { p.File.ID = "P2" }), false},
		{"file name", base, with(func(p *musicxml.Part) { p.File.Name = "Viola" }), false},
		{"file abbreviation", base, with(func(p *musicxml.Part) { p.File.Abbreviation = "" }), false},
		{"file ordinal", base, with(func(p *musicxml.Part) { p.File.Ordinal = 2 }), false},
		{"pitch mode", base, with(func(p *musicxml.Part) { p.PitchMode = musicxml.PitchWritten }), false},
		{"voice kind", base, with(func(p *musicxml.Part) { p.Voices[0].Kind = musicxml.VoiceUnlabeled }), false},
		{"voice value", base, with(func(p *musicxml.Part) { p.Voices[0].Value = "2" }), false},
		{"voice layer", base, with(func(p *musicxml.Part) { p.Voices[0].Layer = 1 }), false},
		{"extra voice", base, with(func(p *musicxml.Part) {
			p.Voices = append(p.Voices, musicxml.VoiceSource{Kind: musicxml.VoiceFromFile, Value: "2"})
		}), false},
		{"no voices", base, with(func(p *musicxml.Part) { p.Voices = nil }), false},
		{"measure number", base, with(func(p *musicxml.Part) { p.Measures[1].Number = "2a" }), false},
		{"measure ordinal", base, with(func(p *musicxml.Part) { p.Measures[1].Ordinal = 3 }), false},
		{"measure bar", base, with(func(p *musicxml.Part) { p.Measures[0].Bar = 0 }), false},
		{"fewer measures", base, with(func(p *musicxml.Part) { p.Measures = p.Measures[:1] }), false},
		{"nil and empty voices", with(func(p *musicxml.Part) { p.Voices = nil }), with(func(p *musicxml.Part) { p.Voices = []musicxml.VoiceSource{} }), true},
		{"nil and empty measures", with(func(p *musicxml.Part) { p.Measures = nil }), with(func(p *musicxml.Part) { p.Measures = []musicxml.MeasureSource{} }), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.equal, tt.a.Equal(tt.b))
			assert.Equal(t, tt.equal, tt.b.Equal(tt.a), "Equal is symmetric")
			assert.True(t, tt.a.Equal(tt.a), "Equal is reflexive")
		})
	}
}

// TestResultEqual checks (*Result).Equal: two nil equal, nil and non-nil
// not; otherwise Parts, TempoMap, Score and Report (architecture 4.5, П-3).
// Non-empty reports come from imports.
func TestResultEqual(t *testing.T) {
	t.Parallel()

	inst := instrument.MustNew(instrument.Violin())
	part := newTrack(t, inst)
	slow := tempomap.MustNew(quarterTempo(60))
	fast := tempomap.MustNew(quarterTempo(120))
	ensemble, _ := score.MustNew(slow).MustAdd(part)
	residual := onePart(bar1(attributes(`<directive>Untransferred directive</directive>`), c4w())).partwise()
	lossReport := mustImportText(t, residual).Report
	otherLossReport := mustImportText(t, residual).Report
	require.NotEmpty(t, lossReport.Entries())
	require.NotEmpty(t, otherLossReport.Entries())
	require.Len(t, lossReport.ByElement(element("attributes/directive")), 1)
	assert.Equal(t, []musicxml.Component{{Text: true}}, lossReport.ByElement(element("attributes/directive"))[0].Components)

	build := func(change func(r *musicxml.Result)) *musicxml.Result {
		r := &musicxml.Result{
			Parts:    []musicxml.Part{newPart(t, part)},
			TempoMap: slow,
			Score:    ensemble,
			Report:   &musicxml.Report{},
		}
		if change != nil {
			change(r)
		}
		return r
	}

	tests := []struct {
		name  string
		a, b  *musicxml.Result
		equal bool
	}{
		{"two nil", nil, nil, true},
		{"nil and empty", nil, &musicxml.Result{}, false},
		{"nil and built", nil, build(nil), false},
		{"two empty", &musicxml.Result{}, &musicxml.Result{}, true},
		{"same content", build(nil), build(nil), true},
		{"nil and empty report", build(nil), build(func(r *musicxml.Result) { r.Report = nil }), true},
		{"empty and non-empty report", build(nil), build(func(r *musicxml.Result) { r.Report = lossReport }), false},
		{"equal non-empty reports", build(func(r *musicxml.Result) { r.Report = lossReport }),
			build(func(r *musicxml.Result) { r.Report = otherLossReport }), true},
		{"separately built parts", build(nil), build(func(r *musicxml.Result) {
			r.Parts = []musicxml.Part{newPart(t, newTrack(t, inst))}
		}), true},
		{"parts with another instrument instance", build(nil), build(func(r *musicxml.Result) {
			r.Parts = []musicxml.Part{newPart(t, newTrack(t, instrument.MustNew(instrument.Violin())))}
		}), false},
		{"extra part", build(nil), build(func(r *musicxml.Result) {
			r.Parts = append(r.Parts, newPart(t, part))
		}), false},
		{"no parts", build(nil), build(func(r *musicxml.Result) { r.Parts = nil }), false},
		{"nil and empty parts", build(func(r *musicxml.Result) { r.Parts = nil }), build(func(r *musicxml.Result) {
			r.Parts = []musicxml.Part{}
		}), true},
		{"part file differs", build(nil), build(func(r *musicxml.Result) { r.Parts[0].File.ID = "P2" }), false},
		{"tempo map differs", build(nil), build(func(r *musicxml.Result) { r.TempoMap = fast }), false},
		{"tempo map unset", build(nil), build(func(r *musicxml.Result) { r.TempoMap = tempomap.Map{} }), false},
		{"score nil", build(nil), build(func(r *musicxml.Result) { r.Score = nil }), false},
		{"without map and score", build(func(r *musicxml.Result) {
			r.TempoMap, r.Score = tempomap.Map{}, nil
		}), build(func(r *musicxml.Result) { r.TempoMap, r.Score = tempomap.Map{}, nil }), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.equal, tt.a.Equal(tt.b))
			assert.Equal(t, tt.equal, tt.b.Equal(tt.a), "Equal is symmetric")
		})
	}
}
