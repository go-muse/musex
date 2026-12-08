package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTempo16VisualAndPlaybackOffsetsAreIndependent(t *testing.T) {
	t.Parallel()
	fixture := onePart(tempo16Bar("1", `<direction><direction-type><metronome><beat-unit>quarter</beat-unit><per-minute>90</per-minute></metronome></direction-type><offset sound="no">4</offset><sound tempo="60"><offset>8</offset></sound></direction>`, c4w()))
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, fixture, tw)
			require.Len(t, d.Declarations, 2)
			var visual, playback musicxml.TempoDeclaration
			for _, v := range d.Declarations {
				require.NotNil(t, v.Position.Boundary)
				require.NotNil(t, v.Position.Source)
				require.NotEmpty(t, v.Offsets)
				tempo16Resolved(t, v.Address)
				if v.Kind == "sound" {
					playback = v
				} else {
					visual = v
				}
			}
			tempo16Fraction(t, visual.Position.Boundary.Offset, 1, 4)
			tempo16Fraction(t, playback.Position.Boundary.Offset, 1, 2)
			assert.NotEqual(t, visual.Node, playback.Node)
			assert.NotEqual(t, visual.Offsets, playback.Offsets)
			o := tempo16Options(d.Part)
			o.Initial = quarterTempo(120)
			tl, _ := tempo16Timeline(t, r.Notation, o)
			f := tempo16Form(t, r.Notation)
			tempo16Between(t, tl, tempo16Point(f, 0, "start"), tempo16Point(f, 0, "end"), "19/6", false)
		})
	}
}
func TestTempo16UnplacedDeclarationCannotBeAssumedBeforeLastMark(t *testing.T) {
	t.Parallel()
	fixture := onePart(tempo16Bar("1", `<direction><direction-type><metronome><beat-unit>quarter</beat-unit><per-minute>90</per-minute></metronome></direction-type><offset>20</offset></direction>`, `<sound tempo="120"/>`, c4w()))
	r, d := tempo16Read(t, fixture, false)
	require.Len(t, d.Declarations, 2)
	bad := d.Declarations[0]
	assert.Nil(t, bad.Position.Boundary)
	assert.True(t, d.Readings[0].Exact.IsSet())
	o := tempo16Options(d.Part)
	tl, data := tempo16Timeline(t, r.Notation, o)
	assert.Contains(t, data.Unplaced, bad.Node)
	tempo16Unavailable(t, data.Order, "tempo-position-unavailable")
	s := tempo16State(t, tl, tempo16Point(tempo16Form(t, r.Notation), 0, "start"))
	assert.Nil(t, s.Current.QPM)
	o.Inputs = []musicxml.TempoInput{{Node: bad.Node, Role: "ignore", Basis: "explicit unplaced exclusion"}}
	chosen, _ := tempo16Timeline(t, r.Notation, o)
	tempo16Current(t, tempo16State(t, chosen, tempo16Point(tempo16Form(t, r.Notation), 0, "start")), 120)
}
func TestTempo16CommonScopeRequiresActualAxesAndRetainsConflicts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		second    xmeasure
		knownAxis bool
	}{{"same axes conflict", tempo16Bar("1", `<sound tempo="90"/>`, c4w()), true}, {"same label different length", form15Bar("1", `<sound tempo="90"/>`, form15Note("other")), false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixture := xdoc{parts: []xpart{{id: "P1", measures: []xmeasure{tempo16Bar("1", `<sound tempo="120"/>`, c4w())}}, {id: "P2", measures: []xmeasure{tc.second}}}}
			r := notationImport(t, fixture, false)
			p1, p2 := notationID(t, r.Notation, "P1"), notationID(t, r.Notation, "P2")
			o := tempo16Options(p1)
			o.Scope = musicxml.TempoScope{Parts: []score.StructureID{p2, p1}, Common: true}
			tl, data := tempo16Timeline(t, r.Notation, o)
			assert.Equal(t, []score.StructureID{p1, p2}, data.Options.Scope.Parts)
			p := tempo16Projection(t, tl)
			assert.False(t, p.Map.IsSet())
			if !tc.knownAxis {
				assert.Equal(t, "tempo-axis-unavailable", data.Order.Reason)
			} else {
				tempo16Unavailable(t, p.Reading, "tempo-candidate-conflict")
				assert.Len(t, data.Events, 2)
			}
			local, _ := tempo16Timeline(t, r.Notation, tempo16Options(p1))
			d, e := r.Notation.Form(p1)
			require.NoError(t, e)
			tempo16Between(t, local, tempo16Point(d, 0, "start"), tempo16Point(d, 0, "end"), "2/1", false)
		})
	}
}
func TestTempo16LocalStaffAndVoiceAreNotWildcards(t *testing.T) {
	t.Parallel()
	fixture := onePart(meas("1", attributes(divisions("4"), timeSig("4", "4"), `<staves>2</staves>`), `<direction><direction-type><metronome><beat-unit>quarter</beat-unit><per-minute>60</per-minute></metronome></direction-type><voice>1</voice><staff>1</staff></direction>`, c4("16", "whole").withStaff("1"), backup("16"), c4("16", "whole").withVoice("2").withStaff("2")))
	r, d := tempo16Read(t, fixture, false)
	require.Len(t, d.Declarations, 1)
	decl := d.Declarations[0]
	assert.NotZero(t, decl.Scope.Voice)
	assert.NotZero(t, decl.Scope.Staff)
	o := tempo16Options(d.Part)
	o.Initial = quarterTempo(120)
	whole, _ := tempo16Timeline(t, r.Notation, o)
	tempo16Unavailable(t, tempo16Projection(t, whole).Reading, "tempo-scope-unavailable")
	o.Scope.Voice = decl.Scope.Voice
	o.Scope.Staff = decl.Scope.Staff
	local, _ := tempo16Timeline(t, r.Notation, o)
	tempo16Current(t, tempo16State(t, local, tempo16Point(tempo16Form(t, r.Notation), 0, "start")), 60)
	voices, e := r.Notation.VoiceProjections()
	require.NoError(t, e)
	for _, v := range voices {
		if v.Node != decl.Scope.Voice {
			o.Scope.Voice = v.Node
			break
		}
	}
	o.Scope.Staff = 0
	other, _ := tempo16Timeline(t, r.Notation, o)
	tempo16Current(t, tempo16State(t, other, tempo16Point(tempo16Form(t, r.Notation), 0, "start")), 120)
}
func TestTempo16SingleNumericalMapAndLegacyProjectionAreSeparate(t *testing.T) {
	t.Parallel()
	r, d := tempo16Read(t, onePart(tempo16Bar("1", `<sound tempo="108"/>`, tempo16Number("quarter", "c.108"), c4w())), false)
	legacy := r.TempoMap
	scoreBefore := r.Score
	raw := d
	plain, _ := tempo16Timeline(t, r.Notation, tempo16Options(d.Part))
	assert.False(t, tempo16Projection(t, plain).Map.IsSet())
	o := tempo16Options(d.Part)
	o.Inputs = []musicxml.TempoInput{{Node: d.Declarations[1].Node, Role: "ignore", Basis: "choose sound with its own precision"}}
	chosen, _ := tempo16Timeline(t, r.Notation, o)
	p := tempo16Projection(t, chosen)
	tempo16Resolved(t, p.Reading)
	tempo16Resolved(t, p.Coverage)
	tempo16Resolved(t, p.MapReading)
	assert.True(t, p.Map.IsSet())
	f := tempo16Form(t, r.Notation)
	tempo16Between(t, chosen, tempo16Point(f, 0, "start"), tempo16Point(f, 0, "end"), "20/9", false)
	assert.Equal(t, legacy, r.TempoMap)
	assert.Equal(t, scoreBefore, r.Score)
	again, e := r.Notation.Tempos(d.Part)
	require.NoError(t, e)
	assert.Equal(t, raw, again)
	_, e = chosen.Start(tempo16Point(f, 0, "end"), 6, rounding.HalfEven)
	require.NoError(t, e)
}

func TestTempo16InstrumentChildrenDoNotRestrictTempo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, midi, note string
	}{
		{"known child references", "I1", "I1"},
		{"unknown MIDI child", "missing-midi", "I1"},
		{"unknown note instrument", "I1", "missing-note"},
	} {
		for _, tw := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", tc.name, tw), func(t *testing.T) {
				t.Parallel()
				// These are independent carriers. MIDI children of sound and
				// instrument references of notes do not address any tempo carrier.
				declarations := `<direction><direction-type><metronome><beat-unit>quarter</beat-unit><per-minute>120</per-minute></metronome></direction-type><direction-type><words>Allegro</words></direction-type><sound tempo="120"><midi-instrument id="` + tc.midi + `"><midi-channel>1</midi-channel></midi-instrument></sound></direction>`
				fixture := onePart(tempo16Bar("1", declarations,
					`<note><pitch><step>C</step><octave>4</octave></pitch><duration>16</duration><instrument id="`+tc.note+`"/><voice>1</voice><type>whole</type></note>`, backup("16"),
					`<note><pitch><step>E</step><octave>4</octave></pitch><duration>16</duration><instrument id="I2"/><voice>2</voice><type>whole</type></note>`))
				fixture.scoreParts = []string{scorePart("P1", "Part", `<score-instrument id="I1"><instrument-name>One</instrument-name></score-instrument>`, `<score-instrument id="I2"><instrument-name>Two</instrument-name></score-instrument>`)}
				r, d := tempo16Read(t, fixture, tw)
				require.Len(t, d.Declarations, 3)
				require.Len(t, d.Readings, 3)
				assert.Len(t, notationSources(t, r.Notation, "midi-instrument"), 1)
				assert.Len(t, notationSources(t, r.Notation, "instrument"), 2)
				kinds := make([]string, len(d.Declarations))
				for i, declaration := range d.Declarations {
					kinds[i] = declaration.Kind
					assert.Equal(t, declaration.Node, d.Readings[i].Node)
					assert.Nil(t, declaration.Instruments, "no intrinsic instrument restriction")
					tempo16Resolved(t, declaration.Address)
				}
				assert.ElementsMatch(t, []string{"sound", "metronome", "words"}, kinds)
				f := tempo16Form(t, r.Notation)
				for _, selected := range d.Declarations {
					for _, instrument := range []string{"I1", "I2"} {
						t.Run(selected.Kind+"/"+instrument, func(t *testing.T) {
							o := tempo16Options(d.Part)
							o.Initial = quarterTempo(60)
							o.Scope.Instrument = notationID(t, r.Notation, instrument)
							for _, declaration := range d.Declarations {
								if declaration.Node != selected.Node {
									o.Inputs = append(o.Inputs, musicxml.TempoInput{Node: declaration.Node, Role: "ignore", Basis: "test each tempo carrier independently"})
								} else if declaration.Kind == "words" {
									o.Inputs = append(o.Inputs, musicxml.TempoInput{Node: declaration.Node, Number: "caller", Value: quarterTempo(120), Basis: "explicit caller speed for Allegro"})
								}
							}
							tl, _ := tempo16Timeline(t, r.Notation, o)
							tempo16Current(t, tempo16State(t, tl, tempo16Point(f, 0, "start")), 120)
						})
					}
				}
			})
		}
	}
}
