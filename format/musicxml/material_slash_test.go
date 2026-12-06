package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func materialSlash(typ, number, extra string) string {
	selector := ""
	if number != "" {
		selector = ` number="` + number + `"`
	}
	return attributes(`<measure-style` + selector + `><slash type="` + typ + `">` + extra + `</slash></measure-style>`)
}

// C11-14/17: known material survives slash and repeat surroundings. The
// association records context, never the final applicability to a voice.
func TestMaterialSlashSimpleStopOpenAndExceptVoice(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, number, extra string
		stop                bool
	}{
		{"staff pair", "1", "", true},
		{"global pair", "", "", true},
		{"open staff", "1", "", false},
		{"except voice", "1", "<except-voice>1</except-voice>", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := []any{materialSlash("start", tc.number, tc.extra), c4("4", "quarter").withStaff("1").withAttrs(` id="c"`),
				backup("4"), pitched("E", 4, "4", "quarter").withVoice("2").withStaff("1").withAttrs(` id="e"`),
				rest("4", "quarter").withStaff("1").withAttrs(` id="rest"`)}
			if tc.stop {
				items = append(items, materialSlash("stop", tc.number, ""))
			}
			items = append(items, pitched("D", 4, "4", "quarter").withStaff("1").withAttrs(` id="after"`))
			materialForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				part := notationID(t, n, "P1")
				markers, err := n.SlashMarkers(score.StructureScope{Part: part})
				require.NoError(t, err)
				count := 1
				if tc.stop {
					count = 2
				}
				require.Len(t, markers, count)
				ids := make([]score.StructureID, len(markers))
				for i, m := range markers {
					ids[i] = m.Node
					assert.NotZero(t, m.Owner)
					assert.Equal(t, part, m.Scope.Part)
					assert.Zero(t, m.Scope.Voice)
					require.NotNil(t, m.Point)
					if tc.number == "" {
						assert.Nil(t, m.Number)
						assert.Zero(t, m.Scope.Staff)
					} else {
						assert.Equal(t, new(tc.number), m.Number)
						assert.NotZero(t, m.Scope.Staff)
					}
					_, found, err := n.Source(m.Node)
					require.NoError(t, err)
					assert.True(t, found)
				}
				assert.Equal(t, "start", markers[0].Type)
				if tc.stop {
					assert.Equal(t, "stop", markers[1].Type)
					assert.Equal(t, "1/2", markers[1].Point.Offset.String())
				}
				for _, id := range []string{"c", "e", "rest"} {
					m := material(t, n, id)
					require.Len(t, m.Slash, 1)
					assert.Equal(t, ids, m.Slash[0].Markers)
					assert.Equal(t, score.ResolutionResolved, m.Slash[0].Resolution)
					assert.Equal(t, score.ResolutionUnavailable, m.Slash[0].Applicability)
				}
				after := material(t, n, "after")
				if tc.stop {
					assert.Empty(t, after.Slash)
				} else {
					require.Len(t, after.Slash, 1)
					assert.Equal(t, ids, after.Slash[0].Markers)
				}
				assert.Equal(t, musicxml.MaterialProjected, material(t, n, "c").Projection)
				assert.Len(t, r.Parts[0].Track.MustSounds(), 3)
				voice := notationOccurrence(t, notationStructure(t, n), material(t, n, "c").Node).Voice.Target
				filtered, err := n.SlashMarkers(score.StructureScope{Part: part, Voice: voice})
				require.NoError(t, err)
				assert.Len(t, filtered, count, "except-voice cannot exclude source markers")
			})
		})
	}
	for _, repeat := range []string{`<beat-repeat type="start"/>`, `<measure-repeat type="start">1</measure-repeat>`} {
		materialForms(t, onePart(materialBar(attributes("<measure-style>"+repeat+"</measure-style>"), c4("4", "quarter").withAttrs(` id="subject"`))), func(t *testing.T, r *musicxml.Result) {
			rows, err := r.Notation.Notes(score.StructureScope{})
			require.NoError(t, err)
			require.Len(t, rows, 1)
			assert.Equal(t, musicxml.MaterialProjected, rows[0].Projection)
			assert.Len(t, r.Parts[0].Track.MustSounds(), 1)
		})
	}
}

func TestMaterialSlashUnresolvedChainsRemainExplicit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		markers    []string
		resolution score.StructureResolution
	}{
		{"repeated start", []string{materialSlash("start", "1", ""), materialSlash("start", "1", ""), materialSlash("stop", "1", "")}, score.ResolutionAmbiguous},
		{"competing global and staff", []string{materialSlash("start", "", ""), materialSlash("start", "1", ""), materialSlash("stop", "1", "")}, score.ResolutionAmbiguous},
		{"unmatched stop", []string{materialSlash("stop", "1", "")}, score.ResolutionUnavailable},
		{"unknown selector", []string{materialSlash("start", "99", "")}, score.ResolutionUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := make([]any, 0, len(tc.markers)+2)
			for _, m := range tc.markers {
				items = append(items, m)
			}
			items = append(items, c4("4", "quarter").withStaff("1").withAttrs(` id="subject"`), pitched("D", 4, "4", "quarter").withStaff("1").withAttrs(` id="later"`))
			materialForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				markers, err := n.SlashMarkers(score.StructureScope{})
				require.NoError(t, err)
				require.Len(t, markers, len(tc.markers))
				want := make([]score.StructureID, len(markers))
				for i, m := range markers {
					want[i] = m.Node
				}
				for _, id := range []string{"subject", "later"} {
					m := material(t, n, id)
					require.NotEmpty(t, m.Slash)
					assert.Equal(t, want, m.Slash[0].Markers)
					assert.Equal(t, tc.resolution, m.Slash[0].Resolution)
					assert.Equal(t, score.ResolutionUnavailable, m.Slash[0].Applicability)
				}
				problems, err := n.Problems()
				require.NoError(t, err)
				found := false
				for _, p := range problems {
					if p.Code == "material-slash-context-unresolved" {
						found = true
						assert.NotZero(t, p.Node)
					}
				}
				assert.True(t, found)
				assert.Len(t, r.Parts[0].Track.MustSounds(), 2)
			})
		})
	}
}

func TestMaterialSlashBackwardCursorUsesCompleteMusicalChain(t *testing.T) {
	t.Parallel()
	// The reviewed control in architecture, slash context: source order is
	// start@1/4, stop@0, while musical order is stop@0, start@1/4.
	fixture := onePart(materialBar(
		c4("4", "quarter").withStaff("1").withAttrs(` id="c"`),
		materialSlash("start", "1", ""),
		backup("4"),
		materialSlash("stop", "1", ""),
		pitched("D", 4, "4", "quarter").withVoice("2").withStaff("1").withAttrs(` id="d"`),
		pitched("E", 4, "4", "quarter").withVoice("2").withStaff("1").withAttrs(` id="e"`)))
	materialForms(t, fixture, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		part := notationID(t, n, "P1")
		sources := notationSources(t, n, "slash")
		require.Len(t, sources, 2)
		startID, stopID := sources[0].Node, sources[1].Node
		markers, err := n.SlashMarkers(score.StructureScope{Part: part})
		require.NoError(t, err)
		require.Len(t, markers, 2)
		for i, want := range []struct {
			id          score.StructureID
			typ, offset string
		}{
			{startID, "start", "1/4"},
			{stopID, "stop", "0/1"},
		} {
			assert.Equal(t, want.id, markers[i].Node)
			assert.Equal(t, want.typ, markers[i].Type)
			require.NotNil(t, markers[i].Point)
			assert.Equal(t, want.offset, markers[i].Point.Offset.String())
			assert.Equal(t, new("1"), markers[i].Number)
			assert.NotZero(t, markers[i].Scope.Staff)
		}
		for _, tc := range []struct{ id, start, end string }{
			{"c", "0/1", "1/4"},
			{"d", "0/1", "1/4"},
			{"e", "1/4", "1/2"},
		} {
			t.Run(tc.id, func(t *testing.T) {
				m := material(t, n, tc.id)
				assertMaterialTime(t, m, tc.start, "1/4", tc.end)
				assert.Equal(t, musicxml.PlaybackPitched, m.Playback)
				assert.Equal(t, musicxml.MaterialProjected, m.Projection)
				require.Len(t, m.Slash, 1, "membership uses musical position even for C before both XML markers")
				assert.Equal(t, []score.StructureID{startID, stopID}, m.Slash[0].Markers, "every note sees the full chain in source order")
				assert.Equal(t, score.ResolutionUnavailable, m.Slash[0].Resolution)
				assert.Equal(t, score.ResolutionUnavailable, m.Slash[0].Applicability)
			})
		}
		c, d, e := material(t, n, "c"), material(t, n, "d"), material(t, n, "e")
		assert.Equal(t, []score.StructureID{c.Node, d.Node}, materialIDs(materialSlice(t, r, c.Time.Start.Measure, fraction.Zero())))
		assert.Equal(t, []score.StructureID{e.Node}, materialIDs(materialSlice(t, r, c.Time.Start.Measure, fraction.MustNew(1, 4))))
		assert.Len(t, r.Parts[0].Track.MustSounds(), 3)
		problems, err := n.Problems()
		require.NoError(t, err)
		found := false
		for _, problem := range problems {
			if problem.Code == "material-slash-context-unresolved" {
				found = true
				assert.NotZero(t, problem.Node)
			}
		}
		assert.True(t, found)
		assert.Empty(t, r.Report.ByElement(element("measure-style/slash")), "unresolved interpretation is not loss of the preserved markers")
	})
}
