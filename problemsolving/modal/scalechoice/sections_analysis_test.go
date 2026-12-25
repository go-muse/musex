package scalechoice_test

import (
	"fmt"
	"testing"

	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/search"
	"github.com/go-muse/musex/spelling"
	"github.com/go-muse/musex/system"
	"github.com/go-muse/musex/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSectionsNaturalSetEmptyRowAndCenter(t *testing.T) {
	t.Parallel()
	p := sectionTrack(4, 4, 2)
	p = sectionWrite(p, 2, sectionEvent(pitched("C D E F G A B", 4, nil), 1, 1, event.Marks{}))
	s, _ := sectionScore(p)
	for _, center := range []spelling.Spelling{{}, spelling.D()} {
		o := full()
		o.Center = center
		o.Comparison = scalechoice.ByPosition
		o.System = system.Traditional()
		report, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 1), sectionRange(1, 1, 2, 1)}, scalechoice.Classical(), o)
		require.NoError(t, err)
		rows := report.Rows()
		require.Len(t, rows, 2)
		assert.False(t, rows[0].Analysis.IsValid())
		assert.Empty(t, rows[0].Sounds)
		require.Len(t, rows[1].Analysis.Groups(), 1)
		want := []string{"ionian/C", "dorian/D", "phrygian/E", "lydian/F", "mixolydian/G", "aeolian/A", "locrian/B"}
		if center.IsValid() {
			want = []string{"dorian/D"}
		}
		assert.Equal(t, want, allReadingKeys(rows[1].Analysis))
		assert.Empty(t, rows[1].Analysis.Groups()[0].Missing)
		assert.Equal(t, []int{0, 2, 4, 5, 7, 9, 11}, classes(rows[1].Analysis.Common()))
		for _, r := range rows[1].Analysis.Groups()[0].Readings {
			require.Len(t, r.Degrees(), 7)
			for i, n := range r.Degrees() {
				assert.Contains(t, r.MustDegreesOf(n), i+1)
			}
		}
	}
}

func TestSectionsEquivalentToSetAcrossOptions(t *testing.T) {
	t.Parallel()
	own := template.MustNewCatalog(template.MustNewEntry("own", []string{"primary", "alias"}, template.Ionian()), template.MustNewEntry("other", []string{"other alias"}, template.Ionian()))
	for _, input := range []string{"C D E F G A B C", "C D E F+1 G-1 A B"} {
		for _, condition := range []search.Condition{search.Containment, search.FullMatch} {
			for _, comparison := range []scalechoice.Comparison{scalechoice.BySpelling, scalechoice.ByPosition} {
				for ci, scope := range []template.Catalog{scalechoice.Classical(), own, {}} {
					for _, withCenter := range []bool{false, true} {
						for _, explicit := range []bool{false, true} {
							name := fmt.Sprintf("%s/condition%d/comparison%d/catalog%d/center%t/explicit%t", input, condition, comparison, ci, withCenter, explicit)
							t.Run(name, func(t *testing.T) {
								t.Parallel()
								src := source(system.Traditional())
								ns := pitched(input, 4, src)
								s, _, _ := sectionSequence(ns)
								o := scalechoice.Options{Condition: condition, Comparison: comparison}
								if withCenter {
									o.Center = spelling.D()
								}
								if explicit {
									o.System = system.Traditional()
								}
								end := sectionPos(len(ns), 4)
								r, err := scalechoice.AnalyzeSections(s, []scalechoice.Section{{Start: sectionPos(0, 1), End: end}}, scope, o)
								require.NoError(t, err)
								require.Len(t, r.Rows(), 1)
								a, err := scalechoice.AnalyzeSet(ns, scope, o)
								require.NoError(t, err)
								sectionAnalysisEqual(t, a, r.Rows()[0].Analysis)
								checkNotes(t, ns, r.Rows()[0].Analysis.Notes())
								if !explicit {
									assert.Nil(t, r.Options().System)
								}
								assert.Equal(t, profileCodes(scope), profileCodes(r.Scope()))
							})
						}
					}
				}
			}
		}
	}
	// This oracle independently distinguishes class merging from spelling:
	// F-sharp and G-flat occupy one class but retain both source records.
	ns := pitched("F+1 G-1", 4, nil)
	s, _, _ := sectionSequence(ns)
	o := positionOptions()
	o.Center = spelling.FSharp()
	r := scalechoice.MustAnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 2)}, oneToneCatalog(), o)
	a := r.Rows()[0].Analysis
	require.Len(t, a.Groups(), 1)
	assert.Equal(t, []int{6}, classes(a.Groups()[0].Tones))
	assert.Equal(t, "F+1 G-1", nameText(a.Groups()[0].Tones[0].Names))
	checkNotes(t, ns, a.Notes())
}

func TestSectionsWithoutOctavesPreserveCentsAndRecordCount(t *testing.T) {
	t.Parallel()
	ns := append(notes("C E C"), pitched("C", 5, nil)...)
	s, _, _ := sectionSequence(ns)
	r := scalechoice.MustAnalyzeSections(s, []scalechoice.Section{sectionRange(0, 1, 1, 1)}, scalechoice.Classical(), opts())
	require.Len(t, r.Rows()[0].Sounds, 4)
	checkNotes(t, ns, r.Rows()[0].Analysis.Notes())
	assert.False(t, r.Rows()[0].Sounds[0].Sound.Note.HasOctave())
	assert.True(t, r.Rows()[0].Sounds[3].Sound.Note.HasOctave())
	direct := scalechoice.MustAnalyzeSet([]note.Note{ns[0], ns[1]}, scalechoice.Classical(), opts())
	assert.Equal(t, allReadingKeys(direct), allReadingKeys(r.Rows()[0].Analysis))
}
