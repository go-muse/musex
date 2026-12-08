package musicxml_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance15InvalidEndingTypeCannotCloseAnAlternative(t *testing.T) {
	t.Parallel()
	for _, timewise := range []bool{false, true} {
		t.Run(fmt.Sprint(timewise), func(t *testing.T) {
			t.Parallel()
			fixture := form15Ending("1", "2")
			text := fixture.partwise()
			if timewise {
				text = fixture.timewise()
			}
			doc := decodeText(t, text)
			before, e := musicxml.Import(doc)
			require.NoError(t, e)
			form, e := before.Notation.Form(notationID(t, before.Notation, "P1"))
			require.NoError(t, e)
			require.Len(t, form.Repeats, 2)
			_, baseline := form15Performance(t, before.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: form.Repeats[1].Node, Total: new(uint64(2))}}})
			require.True(t, form15Local(t, baseline).Complete)
			form15Route(t, before.Notation, form15Local(t, baseline), "n1", "n2", "n3", "n4", "n1", "n2", "n3", "n5")
			var end *mx.Ending
			if timewise {
				input, ok := mx.AsScoreTimewise(doc)
				require.True(t, ok)
				for _, item := range input.Measure[3].Part[0].Content {
					if item.Barline != nil && item.Barline.Ending != nil && item.Barline.Ending.Type == mx.StartStopDiscontinue("stop") {
						end = item.Barline.Ending
					}
				}
			} else {
				input, ok := mx.AsScorePartwise(doc)
				require.True(t, ok)
				for _, item := range input.Part[0].Measure[3].Content {
					if item.Barline != nil && item.Barline.Ending != nil && item.Barline.Ending.Type == mx.StartStopDiscontinue("stop") {
						end = item.Barline.Ending
					}
				}
			}
			require.NotNil(t, end)
			end.Type = mx.StartStopDiscontinue("unrecognized")
			after, e := musicxml.Import(doc)
			require.NoError(t, e)
			form, e = after.Notation.Form(notationID(t, after.Notation, "P1"))
			require.NoError(t, e)
			require.Len(t, form.Endings, 4)
			assert.Equal(t, "unrecognized", form.Endings[1].Type)
			assert.Equal(t, "99", form.Endings[1].Number, "the unchanged closing number is not a pairing key")
			form15Status(t, form.Endings[1].Reading, score.ResolutionUnavailable, "form-command-invalid")
			_, d := form15Performance(t, after.Notation, musicxml.PerformanceOptions{Repeats: []musicxml.RepeatInput{{Backward: form.Repeats[1].Node, Total: new(uint64(2))}}})
			p := form15Local(t, d)
			assert.False(t, p.Complete)
			assert.Equal(t, score.ResolutionUnavailable, p.Order.Resolution)
			assert.NotEmpty(t, p.Order.Reason)
			assert.Nil(t, p.Duration)
		})
	}
}

func TestPerformance15FineRequiresDecimalRatherThanRationalLiteral(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"1/2", "1 1/2"} {
		for _, timewise := range []bool{false, true} {
			t.Run(raw+"/"+fmt.Sprint(timewise), func(t *testing.T) {
				t.Parallel()
				r, form := form15Read(t, form15DC(raw, `dacapo="yes"`), timewise)
				var fine []musicxml.NavigationMark
				for _, mark := range form.Navigation {
					if mark.Kind == "fine" {
						fine = append(fine, mark)
					}
				}
				require.Len(t, fine, 1)
				assert.Equal(t, new(raw), fine[0].Value)
				require.NotNil(t, fine[0].Position.Boundary)
				_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				p := form15Local(t, d)
				assert.False(t, p.Complete)
				form15Status(t, p.Order, score.ResolutionUnavailable, "form-command-invalid")
				assert.Nil(t, p.Duration)
			})
		}
	}
}

func TestPerformance15JumpTargetsRequireStrictSourceSideOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		fixture xdoc
		route   []string
	}{
		{"DS same carrier", onePart(form15Bar("1", form15Note("a")), form15Bar("2", form15Note("b"), `<sound segno="S" dalsegno="S"/>`)), nil},
		{"DS same phase separate carriers", onePart(form15Bar("1", form15Note("a")), form15Bar("2", form15Note("b"), `<sound segno="S"/><sound dalsegno="S"/>`)), nil},
		{"DS strictly earlier", onePart(form15Bar("1", form15Note("a")), form15Bar("2", `<sound segno="S"/>`, form15Note("b"), `<sound dalsegno="S"/>`)), []string{"a", "b", "b"}},
		{"Coda same DC carrier", onePart(form15Bar("1", form15Note("a")), form15Bar("2", form15Note("b"), `<sound tocoda="C"/>`), form15Bar("3", form15Note("c"), `<sound coda="C" dacapo="yes"/>`)), nil},
		{"Coda same DS carrier", onePart(form15Bar("1", `<sound segno="S"/>`, form15Note("a")), form15Bar("2", form15Note("b"), `<sound tocoda="C"/>`), form15Bar("3", form15Note("c"), `<sound coda="C" dalsegno="S"/>`)), nil},
		{"Coda next measure left after DC right", onePart(form15Bar("1", form15Note("a")), form15Bar("2", form15Note("b"), `<sound tocoda="C"/>`), form15Bar("3", form15Note("c"), `<sound dacapo="yes"/>`), form15Bar("4", `<barline location="left" coda="C"><coda/></barline>`, form15Note("d"))), []string{"a", "b", "c", "a", "b", "d"}},
		{"Coda next measure left after DS right", onePart(form15Bar("1", `<sound segno="S"/>`, form15Note("a")), form15Bar("2", form15Note("b"), `<sound tocoda="C"/>`), form15Bar("3", form15Note("c"), `<sound dalsegno="S"/>`), form15Bar("4", `<barline location="left" coda="C"><coda/></barline>`, form15Note("d"))), []string{"a", "b", "c", "a", "b", "d"}},
	} {
		for _, timewise := range []bool{false, true} {
			t.Run(tc.name+"/"+fmt.Sprint(timewise), func(t *testing.T) {
				t.Parallel()
				r, form := form15Read(t, tc.fixture, timewise)
				var target, command *musicxml.FormBoundary
				var targetNode score.StructureID
				for _, mark := range form.Navigation {
					if mark.Kind == "segno" && target == nil {
						target = mark.Position.Boundary
						targetNode = mark.Node
					}
					if mark.Kind == "coda" {
						target = mark.Position.Boundary
						targetNode = mark.Node
					}
					if mark.Kind == "dacapo" || mark.Kind == "dalsegno" {
						command = mark.Position.Boundary
					}
				}
				require.NotNil(t, target, "the failure is not a missing or unplaced target")
				require.NotNil(t, command)
				require.NotZero(t, targetNode)
				_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{Limits: musicxml.PerformanceLimits{MaxSteps: 30}})
				p := form15Local(t, d)
				if tc.route == nil {
					assert.Equal(t, command, target, "same boundary has no strict before/after order")
					assert.LessOrEqual(t, len(form15ContextByNode(p.Context, targetNode)), 1, "target lookup must not fabricate another landing visit")
					assert.False(t, p.Complete)
					form15Status(t, p.Order, score.ResolutionUnavailable, "form-repeat-complex")
					assert.Nil(t, p.Duration)
				} else {
					require.True(t, p.Complete)
					form15Status(t, p.Order, score.ResolutionResolved, "")
					form15Route(t, r.Notation, p, tc.route...)
					form15Fraction(t, p.Duration, len(tc.route), 4)
				}
			})
		}
	}
}

func TestPerformance15UnplacedControllingCommandsKeepOnlyTheProvenPrefix(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, command, reason string
		backward              bool
	}{
		{"conflicting right backward", form15Backward(` times="2"`), "form-position-conflict", true},
		{"DC beyond its measure", direction(directionType(`<words>DC</words>`), `<offset sound="yes">8</offset><sound dacapo="yes"/>`), "form-position-unavailable", false},
	} {
		for _, timewise := range []bool{false, true} {
			t.Run(tc.name+"/"+fmt.Sprint(timewise), func(t *testing.T) {
				t.Parallel()
				first := form15Bar("1", form15Note("a"))
				if tc.backward {
					first = form15Bar("1", form15Forward(), form15Note("a"))
				}
				r, form := form15Read(t, onePart(first, form15Bar("2", tc.command, form15Note("b"))), timewise)
				var node score.StructureID
				var position musicxml.FormPosition
				if tc.backward {
					require.Len(t, form.Repeats, 2)
					node, position = form.Repeats[1].Node, form.Repeats[1].Position
				} else {
					require.Len(t, form.Navigation, 1)
					assert.Equal(t, "dacapo", form.Navigation[0].Kind)
					node, position = form.Navigation[0].Node, form.Navigation[0].Position
				}
				require.NotNil(t, position.Source)
				assert.Nil(t, position.Boundary)
				form15Status(t, position.Reading, score.ResolutionUnavailable, tc.reason)
				sourceNotes, e := r.Notation.Notes(score.StructureScope{Part: form.Part})
				require.NoError(t, e)
				assert.Len(t, sourceNotes, 2, "unvisited source note b is retained")
				performance, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				p := form15Local(t, d)
				assert.False(t, p.Complete)
				form15Status(t, p.Order, score.ResolutionUnavailable, tc.reason)
				form15Route(t, r.Notation, p, "a")
				if tc.backward {
					assert.Equal(t, []score.StructureID{form.Repeats[1].Barline, node}, p.Unplaced, "parent and child have distinct unknown Positions")
				} else {
					// Direction owns both its offset and a separate ContextChange;
					// Form.Carriers is not the complete list of context sources.
					directions := notationSources(t, r.Notation, "direction")
					require.Len(t, directions, 1)
					declaration, change := declarationChange(t, r.Notation, "direction")
					assert.Equal(t, directions[0].Node, declaration.Node)
					assert.Equal(t, directions[0].Node, change.Node)
					require.NotNil(t, change.Point)
					assert.Equal(t, form.Measures[1].Node, change.Point.Measure)
					form15Fraction(t, new(change.Point.Offset), 1, 2)
					_, soundChange := declarationChange(t, r.Notation, "sound")
					assert.Equal(t, node, soundChange.Node)
					require.NotNil(t, soundChange.Point)
					assert.Equal(t, change.Point.Measure, soundChange.Point.Measure)
					form15Fraction(t, new(soundChange.Point.Offset), 1, 2)
					assert.Equal(t, []score.StructureID{change.Node, node}, p.Unplaced)
					assert.Empty(t, form15ContextByNode(p.Context, change.Node))
					for _, c := range p.Conditions {
						assert.NotEqual(t, change.Node, c.Evaluation.Carrier, "direction does not inherit the sound condition")
					}
					require.Len(t, p.Notes, 1)
					context, e := performance.Context(p.Notes[0].ID)
					require.NoError(t, e)
					assert.Empty(t, form15ContextByNode(context.Encountered, change.Node))
					assert.Empty(t, form15ContextByNode(context.Applied, change.Node))
					// A visit's Unplaced query also filters source position.
					// Inclusion at the earlier a is not asserted unconditionally.
					for _, row := range form15ContextByNode(context.Unplaced, change.Node) {
						assert.Equal(t, "direction", row.Kind)
						assert.Equal(t, change.Node, row.Owner)
						assert.Zero(t, row.Step)
						assert.Nil(t, row.Condition)
						form15Status(t, row.Location, score.ResolutionUnavailable, "form-position-unavailable")
					}
				}
				assert.NotContains(t, p.Unplaced, notationID(t, r.Notation, "b"))
				assert.Empty(t, form15ContextByNode(p.Context, node))
				for _, c := range p.Conditions {
					assert.NotEqual(t, node, c.Evaluation.Carrier)
				}
				assert.Nil(t, p.Duration)
			})
		}
	}
}

func TestPerformance15UnplacedNoncontrollingSoundDoesNotInvalidateOrder(t *testing.T) {
	t.Parallel()
	for _, attrs := range []string{`tempo="77"`, `dacapo="no" time-only=""`} {
		for _, timewise := range []bool{false, true} {
			t.Run(attrs+"/"+fmt.Sprint(timewise), func(t *testing.T) {
				t.Parallel()
				r, form := form15Read(t, onePart(form15Bar("1", form15Note("a")), form15Bar("2", direction(directionType(`<words>unplaced</words>`), `<offset sound="yes">8</offset><sound `+attrs+`/>`), form15Note("b"))), timewise)
				require.Len(t, form.Carriers, 1)
				sound := form.Carriers[0]
				assert.Nil(t, sound.Position.Boundary)
				form15Status(t, sound.Position.Reading, score.ResolutionUnavailable, "form-position-unavailable")
				_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				p := form15Local(t, d)
				require.True(t, p.Complete)
				form15Status(t, p.Order, score.ResolutionResolved, "")
				form15Route(t, r.Notation, p, "a", "b")
				form15Fraction(t, p.Duration, 1, 2)
				assert.Contains(t, p.Unplaced, sound.Node)
				assert.Empty(t, form15ContextByNode(p.Context, sound.Node))
				for _, c := range p.Conditions {
					assert.NotEqual(t, sound.Node, c.Evaluation.Carrier)
				}
			})
		}
	}
}

func TestPerformance15ConditionalForwardCannotProveItsOwnPass(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ raw, reason string }{{"", "form-condition-invalid"}, {"2", "form-pass-unavailable"}} {
		for _, backward := range []bool{false, true} {
			for _, timewise := range []bool{false, true} {
				t.Run(fmt.Sprint(tc.raw, backward, timewise), func(t *testing.T) {
					t.Parallel()
					items := []any{`<sound forward-repeat="yes" time-only="` + tc.raw + `"/>`, form15Note("a")}
					if backward {
						items = append(items, form15Backward(` times="2"`))
					}
					r, form := form15Read(t, onePart(form15Bar("1", items...)), timewise)
					var sound musicxml.FormCarrier
					for _, carrier := range form.Carriers {
						if carrier.Kind == "sound" {
							sound = carrier
						}
					}
					require.NotZero(t, sound.Node)
					require.NotNil(t, sound.Position.Boundary)
					var sourceCondition []musicxml.PassCondition
					for _, c := range form.Conditions {
						if c.Node == sound.Node {
							sourceCondition = append(sourceCondition, c)
						}
					}
					require.Len(t, sourceCondition, 1)
					assert.Equal(t, new(tc.raw), sourceCondition[0].Raw)
					if tc.raw == "" {
						form15Status(t, sourceCondition[0].Reading, score.ResolutionUnavailable, "form-condition-invalid")
					} else {
						form15Status(t, sourceCondition[0].Reading, score.ResolutionResolved, "")
						assert.Equal(t, []uint64{2}, sourceCondition[0].Passes)
					}
					_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
					p := form15Local(t, d)
					assert.False(t, p.Complete)
					form15Status(t, p.Order, score.ResolutionUnavailable, tc.reason)
					assert.Empty(t, p.Notes, "the unresolved opening precedes the note onset")
					var reached []musicxml.ConditionVisit
					for _, c := range p.Conditions {
						if c.Evaluation.Carrier == sound.Node {
							reached = append(reached, c)
						}
					}
					require.Len(t, reached, 1)
					assert.Nil(t, reached[0].Evaluation.Pass)
					assert.Equal(t, "unavailable", reached[0].Evaluation.Basis)
					assert.Nil(t, reached[0].Evaluation.Matches)
					assert.Nil(t, reached[0].Evaluation.Active)
					form15Status(t, reached[0].Evaluation.Reading, score.ResolutionUnavailable, tc.reason)
					require.NotZero(t, reached[0].Step)
					stepFound := false
					for _, step := range p.Steps {
						if step.ID == reached[0].Step {
							stepFound = true
							assert.Equal(t, step.From, step.To, "the reached opening stops at its initial boundary")
						}
					}
					assert.True(t, stepFound)
					rows := form15ContextByNode(p.Context, sound.Node)
					require.Len(t, rows, 1)
					assert.Equal(t, reached[0].Step, rows[0].Step)
					assert.Nil(t, p.Duration)
				})
			}
		}
	}
}

func TestPerformance15NoAndUnconditionalForwardHaveIndependentConditions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, attrs         string
		independent, paired bool
		unknown             bool
	}{
		{"unconditional forward pair", `forward-repeat="yes"`, false, true, false},
		{"unconditional lone forward", `forward-repeat="yes"`, false, false, false},
		{"forward no unknown condition", `forward-repeat="no" time-only=""`, false, false, true},
		{"DC no unknown condition", `dacapo="no" time-only=""`, false, false, true},
		{"forward no independent pair", `forward-repeat="no" time-only=""`, true, true, true},
		{"DC no independent pair", `dacapo="no" time-only=""`, true, true, true},
	} {
		for _, timewise := range []bool{false, true} {
			t.Run(tc.name+"/"+fmt.Sprint(timewise), func(t *testing.T) {
				t.Parallel()
				var items []any
				if tc.independent {
					items = append(items, form15Forward())
				}
				items = append(items, `<sound `+tc.attrs+`/>`, form15Note("a"))
				if tc.paired {
					items = append(items, form15Backward(` times="2"`))
				}
				r, form := form15Read(t, onePart(form15Bar("1", items...)), timewise)
				var sound musicxml.FormCarrier
				for _, carrier := range form.Carriers {
					if carrier.Kind == "sound" {
						sound = carrier
					}
				}
				require.NotZero(t, sound.Node)
				_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
				p := form15Local(t, d)
				require.True(t, p.Complete)
				form15Status(t, p.Order, score.ResolutionResolved, "")
				want := []string{"a"}
				if tc.paired {
					want = append(want, "a")
				}
				form15Route(t, r.Notation, p, want...)
				form15Fraction(t, p.Duration, len(want), 4)
				rows := form15ContextByNode(p.Context, sound.Node)
				require.Len(t, rows, len(want))
				for i, row := range rows {
					require.NotNil(t, row.Condition)
					if tc.paired {
						assert.Equal(t, new(uint64(i+1)), row.Condition.Pass)
					} else {
						assert.Nil(t, row.Condition.Pass)
					}
					if tc.unknown {
						assert.Nil(t, row.Condition.Matches)
						assert.Nil(t, row.Condition.Active)
						form15Status(t, row.Condition.Reading, score.ResolutionUnavailable, "form-condition-invalid")
					} else {
						assert.Equal(t, new(true), row.Condition.Active)
					}
				}
				if !tc.paired {
					assert.Nil(t, p.Notes[0].Condition.Pass, "a lone forward creates no established repeat counter")
				}
			})
		}
	}
}

func TestPerformance15MalformedLoneForwardIsStillACommand(t *testing.T) {
	t.Parallel()
	for _, timewise := range []bool{false, true} {
		t.Run(fmt.Sprint(timewise), func(t *testing.T) {
			t.Parallel()
			fixture := onePart(form15Bar("1", `<sound forward-repeat="yes"/>`, form15Note("a")))
			text := fixture.partwise()
			if timewise {
				text = fixture.timewise()
			}
			doc := decodeText(t, text)
			changed := false
			if timewise {
				input, ok := mx.AsScoreTimewise(doc)
				require.True(t, ok)
				for _, item := range input.Measure[0].Part[0].Content {
					if item.Sound != nil {
						item.Sound.ForwardRepeat = new(mx.YesNo("perhaps"))
						changed = true
					}
				}
			} else {
				input, ok := mx.AsScorePartwise(doc)
				require.True(t, ok)
				for _, item := range input.Part[0].Measure[0].Content {
					if item.Sound != nil {
						item.Sound.ForwardRepeat = new(mx.YesNo("perhaps"))
						changed = true
					}
				}
			}
			require.True(t, changed)
			r, e := musicxml.Import(doc)
			require.NoError(t, e)
			form, e := r.Notation.Form(notationID(t, r.Notation, "P1"))
			require.NoError(t, e)
			assert.Empty(t, form.Repeats)
			require.Len(t, form.Navigation, 1)
			assert.Equal(t, "forward-repeat", form.Navigation[0].Kind)
			assert.Equal(t, new("perhaps"), form.Navigation[0].Value)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			p := form15Local(t, d)
			assert.False(t, p.Complete)
			form15Status(t, p.Order, score.ResolutionUnavailable, "form-command-invalid")
			assert.Empty(t, p.Notes)
			rows := form15ContextByNode(p.Context, form.Navigation[0].Node)
			require.Len(t, rows, 1)
			require.NotZero(t, rows[0].Step)
			require.NotNil(t, rows[0].Condition)
			assert.Equal(t, new(true), rows[0].Condition.Active)
			assert.Nil(t, rows[0].Condition.Pass)
		})
	}
}

func TestPerformance15ExplicitNoDoesNotSupplyOrphanBackwardStart(t *testing.T) {
	t.Parallel()
	for _, timewise := range []bool{false, true} {
		t.Run(fmt.Sprint(timewise), func(t *testing.T) {
			t.Parallel()
			r, form := form15Read(t, onePart(form15Bar("1", `<sound forward-repeat="no" time-only=""/>`, form15Note("a"), form15Backward(` times="2"`))), timewise)
			require.Len(t, form.Repeats, 1)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			p := form15Local(t, d)
			assert.False(t, p.Complete)
			form15Status(t, p.Order, score.ResolutionMissing, "form-repeat-complex")
			form15Route(t, r.Notation, p, "a")
			require.Len(t, p.Decisions, 1)
			assert.Nil(t, p.Decisions[0].Start)
			assert.Equal(t, "unavailable", p.Decisions[0].StartBasis)
			assert.Equal(t, new(uint64(2)), p.Decisions[0].Total)
		})
	}
}
