package musicxml_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func nrNaN() float64 { return math.NaN() }
func nrGrace(t *testing.T, n *musicxml.Notation, id string) musicxml.GraceNotation {
	t.Helper()
	g, found, err := n.Grace(notationID(t, n, id))
	require.NoError(t, err)
	require.True(t, found)
	return g
}
func nrGraceMain(t *testing.T, n *musicxml.Notation, g musicxml.GraceNotation, id string) {
	t.Helper()
	nrStatus(t, g.Attachment, score.ResolutionResolved, "", nil)
	assert.Equal(t, notationID(t, n, id), g.Main)
	assert.Equal(t, []score.StructureID{g.Main}, g.Candidates)
	assert.Equal(t, "following-main-note-p25b3", g.Basis)
}
func nrGraceNote(id, attrs string) xnote {
	return pitched("B", 4, "", "eighth").asGrace("<grace" + attrs + "/>").withAttrs(" id=\"" + id + "\"")
}

// C13-4/15/16: declared timing is preserved independently, without seconds or scaling.
func TestNoteRelationGraceRawPresenceAndDivisions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, attrs          string
		slash                *string
		prev, next, makeTime *float64
	}{
		{"absent", "", nil, nil, nil, nil},
		{"slash no", " slash=\"no\"", new("no"), nil, nil, nil},
		{"slash yes", " slash=\"yes\"", new("yes"), nil, nil, nil},
		{"zero previous", " steal-time-previous=\"0\"", nil, new(float64(0)), nil, nil},
		{"following percent", " steal-time-following=\"33\"", nil, nil, new(float64(33)), nil},
		{"independent fractional fields", " slash=\"yes\" steal-time-previous=\"0\" steal-time-following=\"33.25\" make-time=\"2.5\"", new("yes"), new(float64(0)), new(33.25), new(2.5)},
		{"negative make time declaration", " make-time=\"-2.5\"", nil, nil, nil, new(-2.5)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := onePart(materialBar(nrGraceNote("g", tc.attrs), c4("4", "quarter").withAttrs(" id=\"main\""), attributes(divisions("8")), nrGraceNote("g2", " make-time=\"1.25\""), c4("8", "quarter").withAttrs(" id=\"main2\"")))
			rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				g := nrGrace(t, n, "g")
				assert.Equal(t, notationID(t, n, "g"), g.Note)
				ss := notationSources(t, n, "grace")
				require.Len(t, ss, 2)
				assert.Equal(t, ss[0].Node, g.Node)
				assert.Equal(t, tc.slash, g.Slash)
				assert.Equal(t, tc.prev, g.StealTimePrevious)
				assert.Equal(t, tc.next, g.StealTimeFollowing)
				assert.Equal(t, tc.makeTime, g.MakeTime)
				assert.Equal(t, new(float64(4)), g.Divisions)
				assert.Equal(t, material(t, n, "g").Time.DivisionsNode, g.DivisionsNode)
				assert.NotZero(t, g.DivisionsNode)
				nrGraceMain(t, n, g, "main")
				second := nrGrace(t, n, "g2")
				nrGraceMain(t, n, second, "main2")
				assert.Equal(t, new(float64(8)), second.Divisions)
				assert.NotEqual(t, g.DivisionsNode, second.DivisionsNode)
				assert.Equal(t, new(1.25), second.MakeTime)
				assert.Nil(t, material(t, n, "g").Time.SourceDuration)
				assert.True(t, material(t, n, "g").Time.Length.IsZero())
				assert.Nil(t, r.Score, "no initial tempo was supplied")
				rows, err := n.Graces(score.StructureScope{})
				require.NoError(t, err)
				assert.Equal(t, []musicxml.GraceNotation{g, second}, rows)
			})
		})
	}
	f := onePart(meas("1", nrGraceNote("g", " make-time=\"2.5\"").withoutType(), attributes(divisions("4"), timeSig("4", "4")), c4("4", "quarter").withAttrs(" id=\"main\"")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		g := nrGrace(t, r.Notation, "g")
		assert.Nil(t, g.Divisions)
		assert.Zero(t, g.DivisionsNode)
		assert.Equal(t, new(2.5), g.MakeTime)
		nrGraceMain(t, r.Notation, g, "main")
	})
}

func TestNoteRelationGraceSearchUsesOwnRawVoiceAndNearestSource(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		grace      xnote
		after      []any
		main       string
		reason     string
		candidates []string
	}{
		{"nil voices match", nrGraceNote("g", "").withoutVoice(), []any{c4("4", "quarter").withoutVoice().withAttrs(" id=\"main\"")}, "main", "", nil},
		{"explicit voice", nrGraceNote("g", ""), []any{c4("4", "quarter").withAttrs(" id=\"main\"")}, "main", "", nil},
		{"missing is not explicit one", nrGraceNote("g", "").withoutVoice(), []any{c4("4", "quarter").withAttrs(" id=\"main\"")}, "", "grace-main-missing", nil},
		{"different raw strings", nrGraceNote("g", "").withVoice("01"), []any{c4("4", "quarter").withAttrs(" id=\"main\"")}, "", "grace-main-missing", nil},
		{"cross staff", nrGraceNote("g", "").withStaff("1"), []any{c4("4", "quarter").withStaff("2").withAttrs(" id=\"main\"")}, "main", "", nil},
		{"rest cannot be skipped", nrGraceNote("g", ""), []any{rest("4", "quarter").withAttrs(" id=\"obstacle\""), c4("4", "quarter").withAttrs(" id=\"main\"")}, "", "grace-main-context-unavailable", []string{"obstacle"}},
		{"unpitched cannot be skipped", nrGraceNote("g", ""), []any{unpitchedNote("4", "quarter").withAttrs(" id=\"obstacle\""), c4("4", "quarter").withAttrs(" id=\"main\"")}, "", "grace-main-context-unavailable", []string{"obstacle"}},
		{"cue cannot be skipped", nrGraceNote("g", ""), []any{c4("4", "quarter").asCue().withAttrs(" id=\"obstacle\""), c4("4", "quarter").withAttrs(" id=\"main\"")}, "", "grace-main-context-unavailable", []string{"obstacle"}},
		{"different onset", nrGraceNote("g", ""), []any{forward("4", "1"), c4("4", "quarter").withAttrs(" id=\"main\"")}, "", "grace-main-position-mismatch", []string{"main"}},
		{"type absent on grace", nrGraceNote("g", "").withoutType(), []any{c4("4", "quarter").withAttrs(" id=\"main\"")}, "main", "", nil},
		{"at end", nrGraceNote("g", ""), nil, "", "grace-main-missing", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := append([]any{tc.grace}, tc.after...)
			rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				g := nrGrace(t, n, "g")
				if tc.main != "" {
					nrGraceMain(t, n, g, tc.main)
				} else {
					assert.Zero(t, g.Main)
					assert.Empty(t, g.Basis)
					want := nrMembers(t, n, tc.candidates...)
					assert.Equal(t, len(want), len(g.Candidates))
					if len(want) > 0 {
						assert.Equal(t, want, g.Candidates)
					}
					res := score.ResolutionUnavailable
					if tc.reason == "grace-main-missing" {
						res = score.ResolutionMissing
					}
					nrStatus(t, g.Attachment, res, tc.reason, g.Candidates)
					notationProblem(t, n, g.Node, tc.reason)
				}
			})
		})
	}
}

func TestNoteRelationGraceChordMembersFindTheirOwnMain(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(nrGraceNote("g1", " steal-time-previous=\"50\"").withVoice("1"), nrGraceNote("g2", "").withChord().withVoice("2"),
		nrGraceNote("g3", "").withChord().withVoice("3"), pitched("E", 4, "4", "quarter").withChord().withAttrs(" id=\"no-own-grace\""),
		c4("4", "quarter").withVoice("2").withAttrs(" id=\"main2\""), backup("4"), c4("4", "quarter").withVoice("1").withAttrs(" id=\"main1\"")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		nrGraceMain(t, n, nrGrace(t, n, "g1"), "main1")
		nrGraceMain(t, n, nrGrace(t, n, "g2"), "main2")
		g := nrGrace(t, n, "g3")
		nrStatus(t, g.Attachment, score.ResolutionMissing, "grace-main-missing", nil)
		assert.Zero(t, g.Main)
		_, found, err := n.Grace(notationID(t, n, "no-own-grace"))
		require.NoError(t, err)
		assert.False(t, found)
		rows, err := n.Graces(score.StructureScope{})
		require.NoError(t, err)
		require.Len(t, rows, 3)
		assert.Equal(t, nrMembers(t, n, "g1", "g2", "g3"), []score.StructureID{rows[0].Note, rows[1].Note, rows[2].Note})
	})
	// Different cue state and a non-normalizable grace payload do not change its address result.
	for _, mutation := range []string{"cue", "ambiguous payload"} {
		t.Run(mutation, func(t *testing.T) {
			t.Parallel()
			f := onePart(materialBar(nrGraceNote("g1", ""), nrGraceNote("g2", "").withChord(), c4("4", "quarter").withAttrs(" id=\"main\"")))
			graceMaterialForms(t, f, func(t *testing.T, doc mx.Document) {
				t.Helper()
				notes := notationAliasCarriers(t, doc).notes
				switch mutation {
				case "cue":
					notes[1].Cue = &mx.Empty{}
				case "ambiguous payload":
					notes[1].Unpitched = &mx.Unpitched{}
				}
			}, func(t *testing.T, r *musicxml.Result, _ bool) {
				nrGraceMain(t, r.Notation, nrGrace(t, r.Notation, "g2"), "main")
			})
		})
	}
}

func TestNoteRelationGraceChainAndNextMeasureLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		f      xdoc
		main   string
		reason string
	}{
		{"chain before main", onePart(materialBar(nrGraceNote("g", ""), nrGraceNote("g2", ""), c4("4", "quarter").withAttrs(" id=\"main\""))), "main", ""},
		{"next measure same absolute onset", onePart(materialBar(c4("16", "whole"), nrGraceNote("g", " steal-time-previous=\"100\"")), meas("2", c4("4", "quarter").withAttrs(" id=\"main\""))), "main", ""},
		{"cannot search past next measure", onePart(materialBar(c4("16", "whole"), nrGraceNote("g", "")), meas("2"), meas("3", c4("4", "quarter").withAttrs(" id=\"main\""))), "", "grace-main-missing"},
		{"Nachschlag has no backward main", onePart(materialBar(c4("4", "quarter").withAttrs(" id=\"previous\""), nrGraceNote("g", " steal-time-previous=\"50\""))), "", "grace-main-missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, tc.f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				g := nrGrace(t, n, "g")
				if tc.main != "" {
					nrGraceMain(t, n, g, tc.main)
				} else {
					assert.Zero(t, g.Main)
					nrStatus(t, g.Attachment, score.ResolutionMissing, tc.reason, nil)
				}
				if tc.name == "chain before main" {
					nrGraceMain(t, n, nrGrace(t, n, "g2"), "main")
					gs, err := n.Graces(score.StructureScope{})
					require.NoError(t, err)
					require.Len(t, gs, 2)
					assert.Equal(t, []score.StructureID{g.Note, nrGrace(t, n, "g2").Note}, []score.StructureID{gs[0].Note, gs[1].Note})
				}
			})
		})
	}
}

func TestNoteRelationGraceUnknownAbsolutePositionAndNonfiniteDeclarations(t *testing.T) {
	t.Parallel()
	// Only the unprojected grace's absolute A+B requires a denominator
	// above fraction's bound. Main at A and the end A+1 remain representable.
	f := onePart(meas("1", attributes(divisions("10000000000000000000000000000000000000000000000000000000000000000000000000000"), timeSig("4", "4")), c4("1", "")).implicit(),
		meas("2", attributes(divisions("7500000000000000000000000000000000000000000000000000000000000000000000000000")), forward("1", "1"), nrGraceNote("g", "").withoutType(), backup("1"), attributes(divisions("0.25")), c4("1", "").withAttrs(" id=\"main\"")))

	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		g := nrGrace(t, r.Notation, "g")
		assert.Zero(t, g.Main)
		nrStatus(t, g.Attachment, score.ResolutionUnavailable, "grace-main-position-unavailable", nrMembers(t, r.Notation, "main"))
		assert.Equal(t, nrMembers(t, r.Notation, "main"), g.Candidates)
	})
	f = onePart(materialBar(nrGraceNote("g", " make-time=\"2.5\" steal-time-previous=\"1\" steal-time-following=\"2\""), c4("4", "quarter").withAttrs(" id=\"main\"")))
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		t.Run(fmt.Sprint(v), func(t *testing.T) {
			t.Parallel()
			graceMaterialForms(t, f, func(t *testing.T, doc mx.Document) {
				t.Helper()
				g := notationAliasCarriers(t, doc).notes[0].Grace
				require.NotNil(t, g)
				g.MakeTime = new(mx.Divisions(v))
				g.StealTimePrevious = new(mx.Percent(v))
				g.StealTimeFollowing = new(mx.Percent(v))
			},
				func(t *testing.T, r *musicxml.Result, _ bool) {
					g := nrGrace(t, r.Notation, "g")
					for _, got := range []*float64{g.MakeTime, g.StealTimePrevious, g.StealTimeFollowing} {
						require.NotNil(t, got)
						if math.IsNaN(v) {
							assert.True(t, math.IsNaN(*got))
						} else {
							assert.Equal(t, v, *got)
						}
					}
					nrGraceMain(t, r.Notation, g, "main")
				})
		})
	}
}

func TestNoteRelationUnprojectedGraceCanHaveAnUnnormalizableOwnPitch(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(nrGraceNote("g", "").withoutType(), c4("4", "quarter").withAttrs(" id=\"main\"")))
	graceMaterialForms(t, f, func(t *testing.T, doc mx.Document) {
		t.Helper()
		notationAliasCarriers(t, doc).notes[0].Pitch.Alter = new(mx.Semitones(math.NaN()))
	},
		func(t *testing.T, r *musicxml.Result, _ bool) {
			nrGraceMain(t, r.Notation, nrGrace(t, r.Notation, "g"), "main")
			projections, err := r.Notation.Projections(notationID(t, r.Notation, "g"))
			require.NoError(t, err)
			assert.Empty(t, projections)
		})
}
