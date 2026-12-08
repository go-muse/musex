package musicxml_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPitch14RetainedLocalComponentsAreNotFictitiousLosses(t *testing.T) {
	t.Parallel()
	pitch14Forms(t, pitch14Rich(), func(t *testing.T, r *musicxml.Result) {
		assert.Nil(t, r.Score)
		assert.False(t, r.TempoMap.IsSet())
		for _, path := range []string{"note/accidental", "attributes/clef", "clef/sign", "clef/line", "clef/clef-octave-change", "attributes/transpose", "transpose/double", "attributes/for-part", "for-part/part-clef", "for-part/part-transpose", "direction-type/octave-shift", "score-part/score-instrument", "score-part/midi-instrument", "score-part/midi-device", "note/instrument", "sound/instrument-change", "sound/midi-device", "sound/midi-instrument", "measure/sound", "direction/sound", "attributes/staff-details", "staff-details/staff-tuning", "staff-details/capo", "direction-type/scordatura", "scordatura/accord", "harmony/frame", "frame/frame-note", "frame-note/string", "frame-note/fret", "frame-note/fingering", "frame-note/barre", "technical/string", "technical/fret", "technical/fingering", "technical/harmonic"} {
			for _, e := range r.Report.ByElement(element(path)) {
				assert.NotEqual(t, musicxml.EntryLoss, e.Kind, path)
			}
		}
	})
}

func TestPitch14RetainedParentKeepsResidualTechniqueAndLayoutExclusions(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(attributes(`<clef color="#ff0000"><sign>G</sign><line>2</line></clef>`, `<staff-details><staff-lines>6</staff-lines><line-detail line="1"/><staff-size>80</staff-size><capo>0</capo></staff-details>`), pitch14Frame(`<first-fret text="V" location="left">5</first-fret>`), pitch14Technical(c4w().withAttrs(` id="a"`), `<fingering color="#00ff00">2</fingering><harmonic><natural/><touching-pitch/></harmonic><pluck>p</pluck>`)))
	for _, tw := range []bool{false, true} {
		r := notationImport(t, f, tw)
		// P-30 still excludes pure color, placement and staff layout.
		for _, path := range []string{"staff-details/line-detail", "staff-details/staff-size", "attributes/clef", "technical/fingering", "frame/first-fret"} {
			assert.Empty(t, r.Report.ByElement(element(path)), path)
		}
		// Pluck is retained by the accepted performance-declaration contract.
		for _, entry := range r.Report.ByElement(element("technical/pluck")) {
			assert.NotEqual(t, musicxml.EntryLoss, entry.Kind)
		}

	}
}

func TestPitch14EveryNestedCarrierHasOwnSourceAndParentScope(t *testing.T) {
	t.Parallel()
	pitch14Forms(t, pitch14Rich(), func(t *testing.T, r *musicxml.Result) {
		n := r.Notation
		s := notationStructure(t, n)
		all, e := n.Sources()
		require.NoError(t, e)
		seen := map[score.StructureID]bool{}
		for _, src := range all {
			assert.False(t, seen[src.Node])
			seen[src.Node] = true
		}
		note := notationID(t, n, "a")
		parent := notationOccurrence(t, s, note)
		ids := []score.StructureID{material(t, n, "a").Accidental.Node}
		positions, e := n.TechnicalPositions(note)
		require.NoError(t, e)
		for _, p := range positions {
			ids = append(ids, p.Node)
		}
		fingers, e := n.Fingerings(note)
		require.NoError(t, e)
		for _, f := range fingers {
			ids = append(ids, f.Node)
		}
		harmonics, e := n.Harmonics(note)
		require.NoError(t, e)
		ids = append(ids, harmonics[0].Node)
		for _, id := range ids {
			src, found, e := n.Source(id)
			require.NoError(t, e)
			require.True(t, found)
			assert.Nil(t, src.Voice)
			assert.Nil(t, src.Staff)
			o := notationOccurrence(t, s, id)
			assert.Equal(t, parent.Part, o.Part)
			require.NotNil(t, parent.Point)
			require.NotNil(t, o.Point)
			assert.Equal(t, parent.Point.Measure, o.Point.Measure)
			assert.True(t, parent.Point.Offset.Equal(o.Point.Offset))
			assert.Greater(t, o.Point.Order, parent.Point.Order)
			assert.Equal(t, parent.Staff.Target, o.Staff.Target)
			assert.Equal(t, parent.Voice.Target, o.Voice.Target)
			assert.Equal(t, "musicxml.scope.parent", o.Staff.Rule)
			assert.Equal(t, []score.StructureID{note}, o.Staff.Evidence)
		}
		frames, e := n.Frames(score.StructureScope{})
		require.NoError(t, e)
		for _, frame := range frames {
			ho := notationOccurrence(t, s, frame.Harmony)
			for _, fn := range frame.Notes {
				o := notationOccurrence(t, s, fn.Node)
				assert.Equal(t, ho.Part, o.Part)
				require.NotNil(t, ho.Point)
				require.NotNil(t, o.Point)
				assert.Equal(t, ho.Point.Measure, o.Point.Measure)
				assert.True(t, ho.Point.Offset.Equal(o.Point.Offset))
				assert.Greater(t, o.Point.Order, ho.Point.Order)
				assert.Equal(t, ho.Staff.Target, o.Staff.Target)
				assert.Equal(t, fn.Node, fn.Fingering.Owner)
			}
		}
	})
}

func TestPitch14ProblemsAreAddressedDeduplicatedAndIndependentOfReport(t *testing.T) {
	t.Parallel()
	f := onePart(bar1(attributes(pitch14Clef(` additional="alien"`, "alien", ""), `<staff-details show-frets="alien"><staff-type>alien</staff-type></staff-details>`, tr("", "-2")), pitch14Shift("alien", ` number="1" size="0"`, `<staff>1</staff>`), pitch14Technical(c4w().withAttrs(` id="a"`).withAccidental(`<accidental cautionary="alien" editorial="alien">sharp</accidental>`), `<fingering substitution="alien" alternate="alien">2</fingering><harmonic/>`)))
	for _, tw := range []bool{false, true} {
		on := notationImport(t, f, tw)
		off := notationImport(t, f, tw, musicxml.WithReport(false))
		assert.True(t, on.Notation.Equal(off.Notation))
		assert.Empty(t, off.Report.Entries())
		sources, e := on.Notation.Sources()
		require.NoError(t, e)
		rank := map[score.StructureID]int{}
		for i, s := range sources {
			rank[s.Node] = i
		}
		problems, e := on.Notation.Problems()
		require.NoError(t, e)
		seen := map[string]bool{}
		last := -1
		var codes []string
		node := score.StructureID(0)
		for _, p := range problems {
			key := rhythmFreeze(p)
			assert.False(t, seen[key], "duplicate problem")
			seen[key] = true
			assert.GreaterOrEqual(t, rank[p.Node], last)
			last = rank[p.Node]
			assert.NotContains(t, p.Code, "not-supported")
			assert.NotEqual(t, "harmonic-role-missing", p.Code)
			assert.NotEqual(t, "harmonic-kind-missing", p.Code)
			assert.NotEqual(t, "pitch-selection-unavailable", p.Code)
			if p.Node != node {
				assert.True(t, sort.StringsAreSorted(codes))
				node = p.Node
				codes = nil
			}
			if strings.HasPrefix(p.Code, "pitch-") || strings.HasPrefix(p.Code, "clef-reading") || strings.HasPrefix(p.Code, "octave-shift-") || strings.HasPrefix(p.Code, "transpose-") {
				codes = append(codes, p.Code)
			}
			prev := -1
			for _, id := range p.Related {
				assert.NotZero(t, id)
				assert.Greater(t, rank[id], prev)
				prev = rank[id]
			}
		}
		assert.True(t, sort.StringsAreSorted(codes))
		a := material(t, on.Notation, "a").Accidental
		notationProblem(t, on.Notation, a.Node, "pitch-default-unavailable")
		rows, e := on.Notation.StaffDetails(score.StructureScope{})
		require.NoError(t, e)
		notationProblem(t, on.Notation, rows[0].Node, "pitch-default-unavailable")
	}
}
