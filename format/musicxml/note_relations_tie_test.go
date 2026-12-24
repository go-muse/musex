package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func nrTie(id, typ, condition string) xnote {
	return c4("4", "quarter").withAttrs(" id=\""+id+"\"").withTieAttrs(typ, condition)
}

func TestNoteRelationTieConditionsPreserveKnownEndpoints(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, a, z string
		resolved   bool
		condition  *string
	}{
		{"unconditional", "", "", true, nil},
		{"conditional", " time-only=\"1,3\"", " time-only=\"1,3\"", true, new("1,3")},
		{"presence differs", "", " time-only=\"1\"", false, nil},
		{"conditions differ", " time-only=\"1\"", " time-only=\"2\"", false, nil},
		{"order is not normalized", " time-only=\"1,2\"", " time-only=\"2,1\"", false, nil},
		{"empty is not unconditional", " time-only=\"\"", " time-only=\"\"", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(nrTie("a", "start", tc.a), nrTie("z", "stop", tc.z))), func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				ms := nrMarkers(t, n)
				require.Len(t, ms, 2)
				gs := nrRelations(t, n)
				require.Len(t, gs, 1)
				g := gs[0]
				assert.Equal(t, musicxml.NoteRelationTie, g.Kind)
				assert.Equal(t, musicxml.NoteRelationSpan, g.Form)
				nrStatus(t, g.Endpoints, score.ResolutionResolved, "", nil)
				assert.Equal(t, ms[0].Node, g.Start)
				assert.Equal(t, ms[1].Node, g.Stop)
				assert.Equal(t, tc.condition, g.TimeOnly)
				if tc.resolved {
					nrStatus(t, g.Connection, score.ResolutionResolved, "", nil)
				} else {
					nrStatus(t, g.Connection, score.ResolutionUnavailable, "note-relation-condition-unavailable", g.Markers)
					notationProblem(t, n, g.Key, "note-relation-condition-unavailable")
				}
				nrStatus(t, g.Membership, score.ResolutionUnavailable, "note-relation-membership-unavailable", g.DeclaredMembers)
			})
		})
	}
}

func TestNoteRelationImplicitTiedAndTieUseRawPitchVoiceAndCue(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"tie", "tied"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			for _, tc := range []struct {
				name    string
				a, z    xnote
				pairs   int
				context bool
			}{
				{"alter absent equals explicit zero", c4("4", "quarter"), c4("4", "quarter").withAlter("0"), 1, false},
				{"cross staff", c4("4", "quarter").withStaff("1"), c4("4", "quarter").withStaff("2"), 1, false},
				{"derived voice", c4("4", "quarter").withoutVoice(), c4("4", "quarter").withoutVoice(), 1, false},
				{"explicit and derived are distinct", c4("4", "quarter").withoutVoice(), c4("4", "quarter"), 2, false},
				{"different raw spelling", c4("4", "quarter").withAlter("1"), pitched("D", 4, "4", "quarter").withAlter("-1"), 2, false},
				{"different octave", c4("4", "quarter"), pitched("C", 5, "4", "quarter"), 2, false},
				{"different voice", c4("4", "quarter"), c4("4", "quarter").withVoice("2"), 2, false},
				{"different cue", c4("4", "quarter"), c4("4", "quarter").asCue(), 2, false},
				{"same cue", c4("4", "quarter").asCue(), c4("4", "quarter").asCue(), 1, false},
				{"derived cue voice", c4("4", "quarter").asCue().withoutVoice(), c4("4", "quarter").asCue().withoutVoice(), 1, false},
				{"rest outside profile", rest("4", "quarter"), c4("4", "quarter"), 2, true},
				{"unpitched outside profile", unpitchedNote("4", "quarter"), c4("4", "quarter"), 2, true},
				{"grace outside profile", c4("", "eighth").asGrace("<grace/>"), c4("4", "quarter"), 2, true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					a, z := tc.a.withAttrs(" id=\"a\""), tc.z.withAttrs(" id=\"z\"")
					if kind == "tie" {
						a = a.withTie("start")
						z = z.withTie("stop")
					} else {
						a = a.withNotations(nrMark(kind, "start", "", ""))
						z = z.withNotations(nrMark(kind, "stop", "", ""))
					}
					rhythmForms(t, onePart(materialBar(a, z)), func(t *testing.T, r *musicxml.Result) {
						gs := nrRelations(t, r.Notation)
						if tc.name == "derived cue voice" {
							first := notationOccurrence(t, notationStructure(t, r.Notation), notationID(t, r.Notation, "a"))
							last := notationOccurrence(t, notationStructure(t, r.Notation), notationID(t, r.Notation, "z"))
							require.NotZero(t, first.Voice.Target)
							assert.Equal(t, first.Voice.Target, last.Voice.Target)
							for _, o := range []score.StructureOccurrence{first, last} {
								assert.Equal(t, score.OriginDerived, o.Voice.Origin)
								assert.Equal(t, "musicxml.voice.p17", o.Voice.Rule)
							}
						}
						require.Len(t, gs, tc.pairs)
						if tc.pairs == 1 {
							nrSpan(t, r.Notation, gs[0], "a", "z")
						} else {
							for _, g := range gs {
								assert.Equal(t, musicxml.NoteRelationUnresolved, g.Form)
								assert.Zero(t, g.Start)
								assert.Zero(t, g.Stop)
							}
							if tc.context {
								assert.Equal(t, "note-relation-context-unavailable", gs[0].Endpoints.Reason)
							} else {
								for _, g := range gs {
									nrStatus(t, g.Endpoints, score.ResolutionMissing, "note-relation-end-missing", g.Markers)
								}
							}
						}
					})
				})
			}
		})
	}
}

func TestNoteRelationTieUsesOwnSlotEndAndNoGapGuess(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		items    []any
		groups   int
		resolved bool
	}{
		{"member end equals next voice onset", []any{pitched("E", 4, "4", "quarter"), nrTie("a", "start", "").withChord(), nrTie("z", "stop", "")}, 1, true},
		{"member shorter than head", []any{pitched("E", 4, "4", "quarter"), c4("2", "eighth").withChord().withAttrs(" id=\"a\"").withTie("start"), nrTie("z", "stop", "")}, 2, false},
		{"gap", []any{nrTie("a", "start", ""), forward("4", "1"), nrTie("z", "stop", "")}, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, onePart(materialBar(tc.items...)), func(t *testing.T, r *musicxml.Result) {
				gs := nrRelations(t, r.Notation)
				require.Len(t, gs, tc.groups)
				if tc.resolved {
					nrSpan(t, r.Notation, gs[0], "a", "z")
				} else {
					for _, g := range gs {
						nrStatus(t, g.Endpoints, score.ResolutionMissing, "note-relation-end-missing", g.Markers)
					}
				}
			})
		})
	}
	// A source member's actual end, rather than its chord head's end, can prove a tie.
	f := onePart(materialBar(pitched("E", 4, "4", "quarter").asCue(), c4("2", "eighth").withChord().withAttrs(" id=\"a\"").withTie("start"), backup("4"), forward("2", "1"), nrTie("z", "stop", "")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		gs := nrRelations(t, r.Notation)
		require.Len(t, gs, 1)
		nrSpan(t, r.Notation, gs[0], "a", "z")
	})
}

func TestNoteRelationTieChainsAndAmbiguousChordMultiplicity(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"tie", "tied"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			a, b, z := c4("4", "quarter").withAttrs(" id=\"a\""), c4("4", "quarter").withAttrs(" id=\"b\""), c4("4", "quarter").withAttrs(" id=\"z\"")
			if kind == "tie" {
				a = a.withTie("start")
				b = b.withTie("stop").withTie("start")
				z = z.withTie("stop")
			} else {
				a = a.withNotations(nrMark("tied", "start", "", ""))
				b = b.withNotations(nrMark("tied", "stop", "", "") + nrMark("tied", "start", "", ""))
				z = z.withNotations(nrMark("tied", "stop", "", ""))
			}
			rhythmForms(t, onePart(materialBar(a, b, z)), func(t *testing.T, r *musicxml.Result) {
				gs := nrRelations(t, r.Notation)
				if kind == "tie" {
					require.Len(t, gs, 2)
					nrSpan(t, r.Notation, gs[0], "a", "b")
					nrSpan(t, r.Notation, gs[1], "b", "z")
					ms, err := r.Notation.NoteRelationMarkersForNote(notationID(t, r.Notation, "b"))
					require.NoError(t, err)
					require.Len(t, ms, 2)
					assert.NotEqual(t, ms[0].Node, ms[1].Node)
				} else {
					require.Len(t, gs, 1)
					nrStatus(t, gs[0].Endpoints, score.ResolutionAmbiguous, "note-relation-pairing-ambiguous", gs[0].Markers)
				}
			})
			mark := func(id, typ string, chord bool) xnote {
				n := c4("4", "quarter").withAttrs(" id=\"" + id + "\"")
				if chord {
					n = n.withChord()
				}
				if kind == "tie" {
					return n.withTie(typ)
				}
				return n.withNotations(nrMark(kind, typ, "", ""))
			}
			rhythmForms(t, onePart(materialBar(mark("a", "start", false), mark("b", "start", true), mark("c", "stop", false), mark("d", "stop", true))), func(t *testing.T, r *musicxml.Result) {
				gs := nrRelations(t, r.Notation)
				require.Len(t, gs, 1)
				g := gs[0]
				require.Len(t, g.Markers, 4)
				assert.Equal(t, nrMembers(t, r.Notation, "a", "b", "c", "d"), g.DeclaredMembers)
				nrStatus(t, g.Endpoints, score.ResolutionAmbiguous, "note-relation-pairing-ambiguous", g.Markers)
				assert.Zero(t, g.Start)
				assert.Zero(t, g.Stop)
			})
		})
	}
}

func TestNoteRelationRawContextInvalidityAndNumberedEnharmonicTied(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"tie", "tied"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			a, z := nrTie("a", "start", ""), nrTie("z", "stop", "")
			if kind == "tied" {
				a = nrNote("a", "tied", "start", "")
				z = nrNote("z", "tied", "stop", "")
			}
			f := onePart(materialBar(a, z))
			for _, payload := range []string{"ambiguous", "nonfinite"} {
				t.Run(payload, func(t *testing.T) {
					t.Parallel()
					graceMaterialForms(t, f, func(t *testing.T, doc mx.Document) {
						t.Helper()
						notes := notationAliasCarriers(t, doc).notes

						if payload == "ambiguous" {
							notes[0].Unpitched = &mx.Unpitched{}
						} else {
							notes[0].Cue = &mx.Empty{}
							notes[1].Cue = &mx.Empty{}
							notes[0].Pitch.Alter = new(mx.Semitones(nrNaN()))
						}
					}, func(t *testing.T, r *musicxml.Result, _ bool) {
						gs := nrRelations(t, r.Notation)
						require.NotEmpty(t, gs)
						assert.Equal(t, "note-relation-context-unavailable", gs[0].Endpoints.Reason)
					})
				})
			}
		})
	}
	rhythmForms(t, onePart(materialBar(nrNote("a", "tied", "start", " number=\"2\"").withAlter("1"), pitched("D", 4, "4", "quarter").withAlter("-1").withAttrs(" id=\"z\"").withNotations(nrMark("tied", "stop", " number=\"2\"", "")))), func(t *testing.T, r *musicxml.Result) {
		gs := nrRelations(t, r.Notation)
		require.Len(t, gs, 1)
		nrSpan(t, r.Notation, gs[0], "a", "z")
	})
}

func nrUnknownOnsetFixture(kind, typ string) xdoc {
	return onePart(meas("1", attributes(divisions("100000000000000010000000000000000000000000000000000000000000000000"), timeSig("4", "4")), c4("1", "")).implicit(),
		meas("2", attributes(divisions("100000000000000030000000000000000000000000000000000000000000000000")), unpitchedNote("1", ""), unpitchedNote("1", "").withAttrs(" id=\"u\"").withNotations(nrMark(kind, typ, " number=\"1\"", "")), backup("2"), forward("100000000000000030000000000000000000000000000000000000000000000000", "1"), unpitchedNote("100000000000000030000000000000000000000000000000000000000000000000", "").withAttrs(" id=\"z\"").withNotations(nrMark(kind, "stop", " number=\"1\"", ""))))
}
func TestNoteRelationUnknownAbsolutePositionAndContinuationCompetitor(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"tied", "slur", "glissando", "slide"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			rhythmForms(t, nrUnknownOnsetFixture(kind, "start"), func(t *testing.T, r *musicxml.Result) {
				gs := nrRelations(t, r.Notation)
				require.Len(t, gs, 1)
				g := gs[0]
				nrStatus(t, g.Endpoints, score.ResolutionUnavailable, "note-relation-position-unavailable", g.Markers)
				assert.Zero(t, g.Start)
				assert.Zero(t, g.Stop)
			})
		})
	}
	f := nrUnknownOnsetFixture("slur", "start")
	f.parts[0].measures[0] = meas("1", attributes(divisions("100000000000000010000000000000000000000000000000000000000000000000"), timeSig("4", "4")), c4("1", "").withNotations(nrMark("slur", "start", " number=\"1\"", "")), c4("1", "").withChord().withNotations(nrMark("slur", "stop", " number=\"1\"", "")+nrMark("slur", "continue", " number=\"1\"", ""))).implicit()
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		gs := nrRelations(t, r.Notation)
		require.Len(t, gs, 3)
		for _, g := range gs {
			if len(g.Markers) == 1 {
				assert.Equal(t, "note-relation-position-unavailable", g.Endpoints.Reason)
				assert.Equal(t, score.ResolutionUnavailable, g.Endpoints.Resolution)
				assert.Len(t, g.Endpoints.Related, 5)
			}
		}
	})
}

// Consecutive implicit pairs exceed the explicitly limited unnumbered profile.
func TestNoteRelationImplicitTiedNumberDoesNotBecomeExplicitOne(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(nrNote("a", "tied", "start", ""), nrNote("z", "tied", "stop", " number=\"1\"")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		gs := nrRelations(t, r.Notation)
		require.Len(t, gs, 2)
		for _, g := range gs {
			nrStatus(t, g.Endpoints, score.ResolutionMissing, "note-relation-end-missing", g.Markers)
		}
	})
	items := []any{}
	for i, typ := range []string{"start", "stop", "start", "stop"} {
		items = append(items, nrNote(fmt.Sprintf("n%d", i), "tied", typ, ""))
	}
	rhythmForms(t, onePart(materialBar(items...)), func(t *testing.T, r *musicxml.Result) {
		gs := nrRelations(t, r.Notation)
		require.Len(t, gs, 1)
		nrStatus(t, gs[0].Endpoints, score.ResolutionAmbiguous, "note-relation-pairing-ambiguous", gs[0].Markers)
	})
}

func TestNoteRelationTieAcrossMeasureAndGracePreservesLegacyProjection(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(c4("16", "whole").withAttrs(" id=\"a\"").withTie("start").withNotations("<tied type=\"start\"/>")),
		meas("2", nrGraceNote("g", ""), c4("4", "quarter").withAttrs(" id=\"z\"").withTie("stop").withNotations("<tied type=\"stop\"/>")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		gs := nrRelations(t, n)
		require.Len(t, gs, 2)
		require.Len(t, nrMarkers(t, n), 4)
		for _, g := range gs {
			nrSpan(t, n, g, "a", "z")
		}
		nrGraceMain(t, n, nrGrace(t, n, "g"), "z")
		sounds := r.Parts[0].Track.MustSounds()
		require.Len(t, sounds, 1)
		assert.Equal(t, "5/4", sounds[0].Time.End.String())
		assert.Equal(t, [][]ev{{atm("0/1", "C4", "w:1", "ties=0"), g("1/1", "B4", "w:8"), at("1/1", "C4", "w:4")}}, allEvents(t, r.Parts[0]))
	})
}

func TestNoteRelationTieUnknownOwnTimeKeepsPotentialComponent(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("100000000000000010000000000000000000000000000000000000000000000000"), timeSig("4", "4")), c4("1", "").asCue().withAttrs(" id=\"a\"").withTie("start")).implicit(),
		meas("2", attributes(divisions("100000000000000030000000000000000000000000000000000000000000000000")), unpitchedNote("1", ""), c4("1", "").asCue().withAttrs(" id=\"z\"").withTie("stop")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		gs := nrRelations(t, r.Notation)
		require.Len(t, gs, 1)
		nrStatus(t, gs[0].Endpoints, score.ResolutionUnavailable, "note-relation-position-unavailable", gs[0].Markers)
		assert.Zero(t, gs[0].Start)
		assert.Zero(t, gs[0].Stop)
	})
}

// The unnumbered tied profile has its own continuation stream, not default 1.
func TestNoteRelationImplicitTiedContinueBelongsToItsSinglePair(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(nrNote("a", "tied", "start", ""), nrNote("c", "tied", "continue", ""), nrNote("z", "tied", "stop", "")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		gs := nrRelations(t, n)
		require.Len(t, gs, 1)
		g := gs[0]
		nrSpan(t, n, g, "a", "z")
		ms := nrMarkers(t, n)
		require.Len(t, ms, 3)
		for _, m := range ms {
			assert.Nil(t, m.Number)
			assert.Nil(t, m.EffectiveNumber)
		}
		assert.Equal(t, []score.StructureID{ms[1].Node}, g.Continues)
		assert.Equal(t, nrIDs(ms), g.Markers)
		assert.Equal(t, ms[0].Node, g.Key)
		assert.Equal(t, nrMembers(t, n, "a", "c", "z"), g.DeclaredMembers)
		own, err := n.NoteRelationsForNote(notationID(t, n, "c"))
		require.NoError(t, err)
		assert.Equal(t, gs, own)
	})
}

// A valid local pair can be read even when no absolute musical comparison is
// available. Any other unnamed end in the part disables that global exception.
func TestNoteRelationImplicitLocalIsolationDoesNotRequireKnownTime(t *testing.T) {
	t.Parallel()
	for _, extraEnd := range []bool{false, true} {
		t.Run(fmt.Sprint(extraEnd), func(t *testing.T) {
			t.Parallel()
			f := nrUnknownOnsetFixture("tied", "start")
			f.parts[0].measures[1].content[2] = unpitchedNote("1", "").withAttrs(" id=\"u\"").withNotations("<tied type=\"stop\"/><tied type=\"start\"/><arpeggiate/>").String()
			z := unpitchedNote("100000000000000030000000000000000000000000000000000000000000000000", "").withAttrs(" id=\"z\"")
			if extraEnd {
				z = pitched("D", 4, "100000000000000030000000000000000000000000000000000000000000000000", "").asCue().withVoice("2").withAttrs(" id=\"z\"").withNotations("<tied type=\"stop\"/>")
			}
			f.parts[0].measures[1].content[5] = z.String()
			rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
				n := r.Notation
				arps := nrArps(t, n)
				require.Len(t, arps, 1)
				nrStatus(t, arps[0].Grouping, score.ResolutionUnavailable, "arpeggiation-position-unavailable", arps[0].Markers)
				own, err := n.NoteRelationsForNote(notationID(t, n, "u"))
				require.NoError(t, err)
				ms, err := n.NoteRelationMarkersForNote(notationID(t, n, "u"))
				require.NoError(t, err)
				require.Len(t, ms, 2)
				if !extraEnd {
					require.Len(t, own, 1)
					g := own[0]
					assert.Equal(t, musicxml.NoteRelationLocal, g.Form)
					assert.Equal(t, ms[0].Node, g.Key)
					assert.Equal(t, ms[1].Node, g.Start)
					assert.Equal(t, ms[0].Node, g.Stop)
					assert.Equal(t, nrIDs(ms), g.Markers)
					assert.Equal(t, nrMembers(t, n, "u"), g.DeclaredMembers)
					nrStatus(t, g.Endpoints, score.ResolutionResolved, "", nil)
					nrStatus(t, g.Connection, score.ResolutionResolved, "", nil)
					nrStatus(t, g.Membership, score.ResolutionResolved, "", nil)
				} else {
					require.Len(t, own, 2)
					for _, g := range own {
						assert.Equal(t, musicxml.NoteRelationUnresolved, g.Form)
						assert.Zero(t, g.Start)
						assert.Zero(t, g.Stop)
						require.Len(t, g.Markers, 1)
						nrStatus(t, g.Endpoints, score.ResolutionUnavailable, "note-relation-context-unavailable", g.Markers)
					}
					others, err := n.NoteRelationsForNote(notationID(t, n, "z"))
					require.NoError(t, err)
					require.Len(t, others, 1)
					assert.Equal(t, musicxml.NoteRelationUnresolved, others[0].Form)
				}
			})
		})
	}
}

// An unknown unnamed type belongs to its raw-context stream and prevents
// selecting an otherwise convenient start/stop pair out of that stream.
func TestNoteRelationImplicitTiedUnknownTypeBlocksWholeStream(t *testing.T) {
	t.Parallel()
	f := onePart(materialBar(nrNote("a", "tied", "start", ""), nrNote("unknown", "tied", "alien", ""), nrNote("z", "tied", "stop", "")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		ms := nrMarkers(t, n)
		require.Len(t, ms, 3)
		gs := nrRelations(t, n)
		require.Len(t, gs, 1)
		g := gs[0]
		assert.Equal(t, musicxml.NoteRelationUnresolved, g.Form)
		assert.Zero(t, g.Start)
		assert.Zero(t, g.Stop)
		assert.Equal(t, nrIDs(ms), g.Markers)
		assert.Equal(t, nrMembers(t, n, "a", "unknown", "z"), g.DeclaredMembers)
		nrStatus(t, g.Endpoints, score.ResolutionUnavailable, "note-relation-type-unavailable", g.Markers)
		nrStatus(t, g.Connection, score.ResolutionUnavailable, "note-relation-endpoints-unavailable", g.Markers)
		nrStatus(t, g.Membership, score.ResolutionUnavailable, "note-relation-membership-unavailable", g.DeclaredMembers)
		notationProblem(t, n, g.Key, "note-relation-type-unavailable")
	})
}

// Tie adjacency uses the start note's own end and the stop note's onset.
// An unrelated, unrepresentable first onset must not hide that known boundary.
func TestNoteRelationTieNeedsOnlyItsConnectingBoundaryTimes(t *testing.T) {
	t.Parallel()
	// A=1/(4e76) is the pickup length and B=1/(3e76) is the first
	// cue's length. Its onset A+1-B is out of range; the shared boundary
	// A+1 and the complete part end 1+2A both remain representable.
	f := onePart(meas("1", attributes(divisions("10000000000000000000000000000000000000000000000000000000000000000000000000000"), timeSig("4", "4")), c4("1", "").withAttrs(" id=\"pickup\"")).implicit(),
		meas("2", attributes(divisions("7500000000000000000000000000000000000000000000000000000000000000000000000000")), forward("30000000000000000000000000000000000000000000000000000000000000000000000000000", "1"), backup("1"), c4("1", "").asCue().withAttrs(" id=\"a\"").withTie("start"), attributes(divisions("10000000000000000000000000000000000000000000000000000000000000000000000000000")), c4("1", "").asCue().withAttrs(" id=\"z\"").withTie("stop")))
	rhythmForms(t, f, func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		pickup, a, z := material(t, n, "pickup"), material(t, n, "a"), material(t, n, "z")
		require.NotNil(t, pickup.Time.End)
		require.NotNil(t, a.Time.Start)
		require.NotNil(t, a.Time.End)
		require.NotNil(t, z.Time.Start)
		_, err := pickup.Time.End.Add(a.Time.Start.Offset)
		require.ErrorIs(t, err, fraction.ErrOutOfRange)
		end, err := pickup.Time.End.Add(*a.Time.End)
		require.NoError(t, err)
		onset, err := pickup.Time.End.Add(z.Time.Start.Offset)
		require.NoError(t, err)
		assert.True(t, end.Equal(onset))
		assert.Equal(t, "1/1", a.Time.End.String())
		assert.Equal(t, "1/1", z.Time.Start.Offset.String())
		assert.True(t, z.Time.Length.Equal(*pickup.Time.End))
		for _, note := range []musicxml.NoteMaterial{a, z} {
			assert.True(t, note.Cue)
			assert.False(t, note.Grace)
			require.NotNil(t, note.Pitch)
			assert.Equal(t, mx.Step("C"), note.Pitch.Step)
			assert.Equal(t, mx.Octave(4), note.Pitch.Octave)
			source, found, err := n.Source(note.Node)
			require.NoError(t, err)
			require.True(t, found)
			assert.Equal(t, new("1"), source.Voice)
		}
		ms := nrMarkers(t, n)
		require.Len(t, ms, 2)
		assert.Equal(t, []score.StructureID{a.Node, z.Node}, []score.StructureID{ms[0].Note, ms[1].Note})
		assert.Equal(t, "start", ms[0].Type)
		assert.Equal(t, "stop", ms[1].Type)
		for _, m := range ms {
			assert.Equal(t, musicxml.NoteRelationTie, m.Kind)
			source, found, err := n.Source(m.Node)
			require.NoError(t, err)
			require.True(t, found)
			require.NotEmpty(t, source.Path)
			assert.Equal(t, "tie", source.Path[len(source.Path)-1].Element)
		}
		gs := nrRelations(t, n)
		require.Len(t, gs, 1)
		g := gs[0]
		require.Equal(t, score.ResolutionResolved, g.Endpoints.Resolution, "both required tie boundary times are known; status: %+v", g.Endpoints)
		nrSpan(t, n, g, "a", "z")
		assert.Equal(t, nrIDs(ms), g.Markers)
		assert.Equal(t, nrMembers(t, n, "a", "z"), g.DeclaredMembers)
		problems, err := n.Problems()
		require.NoError(t, err)
		for _, problem := range problems {
			assert.NotEqual(t, "note-relation-position-unavailable", problem.Code)
		}
	})
}
