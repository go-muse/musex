package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Expected DTOs are independent of derived counts/units and of the snapshot
// used by the ownership test. Losing a raw portion must fail this comparison.
func TestRhythmTupletRawPortionsPreservePresenceAndOwnStopValues(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, start, stop                      string
		actual, normal, stopActual, stopNormal *musicxml.TupletPortion
	}{
		{name: "absent portions"},
		{name: "present empty portions", start: `<tuplet-actual/><tuplet-normal/>`, stop: `<tuplet-normal/>`, actual: &musicxml.TupletPortion{}, normal: &musicxml.TupletPortion{}, stopNormal: &musicxml.TupletPortion{}},
		{name: "explicit zero and unknown type", start: rhythmPortion("actual", "0", "alien", 2) + rhythmPortion("normal", "0", "", 1), actual: &musicxml.TupletPortion{Number: new(uint64(0)), Type: new("alien"), Dots: 2}, normal: &musicxml.TupletPortion{Number: new(uint64(0)), Dots: 1}},
		{name: "own stop portions", start: rhythmPortion("actual", "3", "eighth", 1) + rhythmPortion("normal", "2", "quarter", 0), stop: rhythmPortion("actual", "5", "16th", 2) + rhythmPortion("normal", "4", "half", 1), actual: &musicxml.TupletPortion{Number: new(uint64(3)), Type: new("eighth"), Dots: 1}, normal: &musicxml.TupletPortion{Number: new(uint64(2)), Type: new("quarter")}, stopActual: &musicxml.TupletPortion{Number: new(uint64(5)), Type: new("16th"), Dots: 2}, stopNormal: &musicxml.TupletPortion{Number: new(uint64(4)), Type: new("half"), Dots: 1}},
		{name: "present empty type", start: `<tuplet-actual><tuplet-type/></tuplet-actual>`, actual: &musicxml.TupletPortion{Type: new("")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(c4("4", "quarter").withAttrs(` id="a"`).withNotations(rhythmTuplet("start", "", tc.start)), c4("4", "quarter").withAttrs(` id="z"`).withNotations(rhythmTuplet("stop", "", tc.stop)))), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				markers, err := n.TupletMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, markers, 2)
				check := func(rows []musicxml.TupletMarker) {
					t.Helper()
					require.Len(t, rows, 2)
					assert.Equal(t, "start", rows[0].Type)
					assert.Equal(t, "stop", rows[1].Type)
					assert.Equal(t, notationID(t, n, "a"), rows[0].Note)
					assert.Equal(t, notationID(t, n, "z"), rows[1].Note)
					assert.Equal(t, tc.actual, rows[0].Actual)
					assert.Equal(t, tc.normal, rows[0].Normal)
					assert.Equal(t, tc.stopActual, rows[1].Actual)
					assert.Equal(t, tc.stopNormal, rows[1].Normal)
				}
				check(markers)
				for _, m := range markers {
					for _, p := range []*musicxml.TupletPortion{m.Actual, m.Normal} {
						if p == nil {
							continue
						}
						p.Dots = 99
						if p.Number != nil {
							*p.Number = 99
						}
						if p.Type != nil {
							*p.Type = "damaged"
						}
					}
				}
				fresh, err := n.TupletMarkers(score.StructureScope{})
				require.NoError(t, err)
				check(fresh)
			})
		})
	}
}

func TestRhythmSlashRawProfilesAreIndependentForEachStartAndStop(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, startAttrs, startBody, stopAttrs, stopBody string
		start, stop                                      musicxml.SlashProfile
	}{
		{name: "absent fields"},
		{name: "explicit start and own stop", startAttrs: ` use-stems="no" use-dots="yes"`, startBody: `<slash-type>eighth</slash-type><slash-dot/><slash-dot/><except-voice>1</except-voice><except-voice>01</except-voice><except-voice>1</except-voice>`, stopAttrs: ` use-stems="yes" use-dots="no"`, stopBody: `<slash-type>half</slash-type><slash-dot/><except-voice>2</except-voice>`, start: musicxml.SlashProfile{UseStems: new("no"), UseDots: new("yes"), Type: new("eighth"), Dots: 2, ExceptVoices: []string{"1", "01", "1"}}, stop: musicxml.SlashProfile{UseStems: new("yes"), UseDots: new("no"), Type: new("half"), Dots: 1, ExceptVoices: []string{"2"}}},
		{name: "unknown strings", startAttrs: ` use-stems="alien" use-dots="maybe"`, startBody: `<slash-type>unknown</slash-type><slash-dot/>`, stopAttrs: ` use-stems="no" use-dots="yes"`, stopBody: `<slash-type>16th</slash-type><slash-dot/><slash-dot/><slash-dot/>`, start: musicxml.SlashProfile{UseStems: new("alien"), UseDots: new("maybe"), Type: new("unknown"), Dots: 1}, stop: musicxml.SlashProfile{UseStems: new("no"), UseDots: new("yes"), Type: new("16th"), Dots: 3}},
		{name: "present empty strings", startAttrs: ` use-stems="" use-dots=""`, startBody: `<slash-type/>`, stopBody: `<slash-type/>`, start: musicxml.SlashProfile{UseStems: new(""), UseDots: new(""), Type: new("")}, stop: musicxml.SlashProfile{Type: new("")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			start := attributes(`<measure-style><slash type="start"` + tc.startAttrs + `>` + tc.startBody + `</slash></measure-style>`)
			stop := attributes(`<measure-style><slash type="stop"` + tc.stopAttrs + `>` + tc.stopBody + `</slash></measure-style>`)
			rhythmForms(t, onePart(materialBar(start, c4("4", "quarter"), stop, c4("4", "quarter"))), func(t *testing.T, r *musicxml.Result) {
				markers, err := r.Notation.SlashMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, markers, 2)
				assert.Equal(t, "start", markers[0].Type)
				assert.Equal(t, "stop", markers[1].Type)
				for i, want := range []musicxml.SlashProfile{tc.start, tc.stop} {
					got := markers[i].Profile
					assert.Equal(t, want.UseStems, got.UseStems)
					assert.Equal(t, want.UseDots, got.UseDots)
					assert.Equal(t, want.Type, got.Type)
					assert.Equal(t, want.Dots, got.Dots)
					assert.Equal(t, len(want.ExceptVoices), len(got.ExceptVoices))
					if len(want.ExceptVoices) > 0 {
						assert.Equal(t, want.ExceptVoices, got.ExceptVoices)
					}
				}
			})
		})
	}
}

func TestRhythmTimeRawPresenceAndAlternativeAttributes(t *testing.T) {
	t.Parallel()
	standard := []musicxml.TimeComponent{{Kind: "beats", Value: "4"}, {Kind: "beat-type", Value: "4"}}
	for _, tc := range []struct {
		name, attrs, body                             string
		number, symbol, separator, printObject, senza *string
		components                                    []musicxml.TimeComponent
		alternative                                   *musicxml.TimeAlternative
	}{
		{name: "absent optional fields", body: rhythmPair("4", "4"), components: standard},
		{name: "explicit defaults", attrs: ` number="1" symbol="normal" separator="none" print-object="yes"`, body: rhythmPair("4", "4"), number: new("1"), symbol: new("normal"), separator: new("none"), printObject: new("yes"), components: standard},
		{name: "unknown optional strings", attrs: ` symbol="invented" separator="alien" print-object="maybe"`, body: rhythmPair("4", "4"), symbol: new("invented"), separator: new("alien"), printObject: new("maybe"), components: standard},
		{name: "present empty optional strings", attrs: ` symbol="" separator="" print-object=""`, body: rhythmPair("4", "4"), symbol: new(""), separator: new(""), printObject: new(""), components: standard},
		{name: "senza text", attrs: ` symbol="common"`, body: `<senza-misura>freely</senza-misura>`, symbol: new("common"), senza: new("freely")},
		{name: "senza present empty", body: `<senza-misura/>`, senza: new("")},
		{name: "own alternative attributes", attrs: ` symbol="normal" separator="horizontal" print-object="no"`, body: rhythmPair("4", "4") + `<interchangeable symbol="cut" separator="adjacent"><time-relation>equals</time-relation><beats>03+02</beats><beat-type>08</beat-type></interchangeable>`, symbol: new("normal"), separator: new("horizontal"), printObject: new("no"), components: standard, alternative: &musicxml.TimeAlternative{Components: []musicxml.TimeComponent{{Kind: "beats", Value: "03+02"}, {Kind: "beat-type", Value: "08"}}, Relation: new("equals"), Symbol: new("cut"), Separator: new("adjacent")}},
		{name: "unknown alternative attributes", body: rhythmPair("4", "4") + `<interchangeable symbol="invented" separator="alien"><time-relation>unknown</time-relation><beats>6</beats><beat-type>8</beat-type></interchangeable>`, components: standard, alternative: &musicxml.TimeAlternative{Components: []musicxml.TimeComponent{{Kind: "beats", Value: "6"}, {Kind: "beat-type", Value: "8"}}, Relation: new("unknown"), Symbol: new("invented"), Separator: new("alien")}},
		{name: "empty alternative fields", body: rhythmPair("4", "4") + `<interchangeable symbol="" separator=""><time-relation/></interchangeable>`, components: standard, alternative: &musicxml.TimeAlternative{Relation: new(""), Symbol: new(""), Separator: new("")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(meas("1", attributes(divisions("4"), rhythmTime(tc.attrs, tc.body)), c4("4", "quarter"))), func(t *testing.T, r *musicxml.Result) {
				rows, err := r.Notation.Times(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, rows, 1)
				got := rows[0]
				assert.Equal(t, tc.number, got.Number)
				assert.Equal(t, tc.symbol, got.Symbol)
				assert.Equal(t, tc.separator, got.Separator)
				assert.Equal(t, tc.printObject, got.PrintObject)
				assert.Equal(t, tc.senza, got.SenzaMisura)
				// Nil/empty component slices are equivalent, unlike optional field pointers.
				assert.Equal(t, len(tc.components), len(got.Components))
				if len(tc.components) > 0 {
					assert.Equal(t, tc.components, got.Components)
				}
				if tc.alternative == nil {
					assert.Nil(t, got.Interchangeable)
				} else {
					require.NotNil(t, got.Interchangeable)
					a := got.Interchangeable
					assert.Equal(t, tc.alternative.Relation, a.Relation)
					assert.Equal(t, tc.alternative.Symbol, a.Symbol)
					assert.Equal(t, tc.alternative.Separator, a.Separator)
					assert.Equal(t, len(tc.alternative.Components), len(a.Components))
					if len(tc.alternative.Components) > 0 {
						assert.Equal(t, tc.alternative.Components, a.Components)
					}
				}
			})
		})
	}
}
