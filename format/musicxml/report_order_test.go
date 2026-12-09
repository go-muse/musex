package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// reportOrderEntries are the entries of docReportOrder: the header, the
// part level, then the block of the note: the conversions in the order of П-32
// (including the gap before the note,
// placed at the start of the gap) and the record of its child (П-31).
func reportOrderEntries() []musicxml.Entry {
	return []musicxml.Entry{
		loss("score/work", headerPlace(), 0),
		loss("score/credit", headerPlace(), 0),
		conv("measure/note", musicxml.ConversionGapRest, v1("0")),
		conv("measure/note", musicxml.ConversionWrittenMismatch, v1("1/4")),
		conv("measure/note", musicxml.ConversionHiddenNote, v1("1/4")),
	}
}

// TestReportOrder checks the order of entries: header, part, measures; in an
// element, its lost parts, its conversions by П-32, then its children
// (П-31, П-32, architecture 4.6).
func TestReportOrder(t *testing.T) {
	t.Parallel()

	res := mustImportText(t, docReportOrder().partwise())
	p := onlyPart(t, res)

	assert.Equal(t, [][]ev{{at("0/1", "rest", "v:1/4"), at("1/4", "C4", "v:1/2"), at("3/4", "rest", "w:4")}},
		allEvents(t, p))
	assertEntries(t, reportOrderEntries(), res.Report)
}

// TestReportReading checks the reading of a real report (О-6,
// architecture 4.6): every method returns new slices in the order of the
// report.
func TestReportReading(t *testing.T) {
	t.Parallel()

	res := mustImportText(t, docReportOrder().partwise())
	r := res.Report
	all := reportOrderEntries()
	pick := func(indexes ...int) []musicxml.Entry {
		out := make([]musicxml.Entry, 0, len(indexes))
		for _, i := range indexes {
			out = append(out, all[i])
		}
		return out
	}
	clean := func(entries []musicxml.Entry) []musicxml.Entry {
		out := make([]musicxml.Entry, 0, len(entries))
		for _, e := range entries {
			e.Comment = ""
			if len(e.Components) == 0 {
				e.Components = nil
			}
			out = append(out, e)
		}
		return out
	}
	note := element("measure/note")

	tests := []struct {
		name string
		got  []musicxml.Entry
		want []musicxml.Entry
	}{
		{"Entries", r.Entries(), all},
		{"Header", r.Header(), pick(0, 1)},
		{"ByPart 1", r.ByPart(1), pick(2, 3, 4)},
		{"ByKind loss", r.ByKind(musicxml.EntryLoss), pick(0, 1)},
		{"ByKind conversion", r.ByKind(musicxml.EntryConversion), pick(2, 3, 4)},
		{"ByElement measure/note", r.ByElement(note), pick(2, 3, 4)},
		{"ByConversion gap", r.ByConversion(musicxml.ConversionGapRest), pick(2)},
		{"ByReason none", r.ByReason(0), pick(0, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, clean(tt.got))
		})
	}

	t.Run("empty selections are nil", func(t *testing.T) {
		t.Parallel()
		assert.Nil(t, r.ByPart(2))
		assert.Nil(t, r.ByPart(0))
		assert.Nil(t, r.ByConversion(0))
		assert.Nil(t, r.ByConversion(musicxml.ConversionLongBar))
		assert.Nil(t, r.ByReason(musicxml.ReasonNotYetImported))
		assert.Nil(t, r.ByElement(element("note/tie")))
	})
	t.Run("totals", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []musicxml.ElementTotal{
			{Element: element("score/work"), Count: 1},
			{Element: element("score/credit"), Count: 1},
			{Element: note, Count: 3},
		}, r.Totals())
		assert.Equal(t, 3, r.Total(note))
		assert.Equal(t, 0, r.Total(element("note/tie")))
		assert.Equal(t, 5, r.Len())
	})
	t.Run("summary entries count their occurrences", func(t *testing.T) {
		t.Parallel()
		unvoiced := mustImportText(t, docGraceWithoutVoice().partwise()).Report
		assert.Equal(t, 2, unvoiced.Total(element("measure/note")))
		summary := unvoiced.ByConversion(musicxml.ConversionVoiceNotGiven)
		require.Len(t, summary, 1)
		assert.Equal(t, 2, summary[0].Count)
	})
	t.Run("returned slices are copies", func(t *testing.T) {
		t.Parallel()
		// M18-13 removes the lyric loss. The established directive residual
		// still exercises deep ownership of nonempty Report.Components.
		residual := notationImport(t, onePart(bar1(attributes(`<directive>Untransferred directive</directive>`), c4w())), false).Report
		assertEntries(t, []musicxml.Entry{loss("attributes/directive", m1("0"), 0, musicxml.Component{Text: true})}, residual)
		entries := residual.ByElement(element("attributes/directive"))
		require.NotEmpty(t, entries)
		require.NotEmpty(t, entries[0].Components)
		entries[0].Components[0] = attr("changed")
		entries[0].Kind = musicxml.EntryConversion
		assert.Equal(t, []musicxml.Component{{Text: true}}, residual.Entries()[0].Components)
		assert.Equal(t, musicxml.EntryLoss, residual.Entries()[0].Kind)
		totals := r.Totals()
		totals[0].Count = 100

		assert.Equal(t, all, clean(r.Entries()))
		assert.Equal(t, 1, r.Totals()[0].Count)
	})
	t.Run("equal reports", func(t *testing.T) {
		t.Parallel()
		other := mustImportText(t, docReportOrder().partwise()).Report
		assert.True(t, r.Equal(other))
		assert.True(t, other.Equal(r))
		assert.False(t, r.Equal(nil))
		assert.False(t, r.Equal(mustImportText(t, kp11().partwise()).Report))
	})
	t.Run("entries meet the invariants", func(t *testing.T) {
		t.Parallel()
		for _, e := range r.Entries() {
			assert.True(t, e.Kind.IsValid())
			assert.NotEmpty(t, e.Element.Name)
			assert.GreaterOrEqual(t, e.Count, 1)
			assert.True(t, e.Place.IsSet())
			if e.Kind == musicxml.EntryLoss {
				assert.Zero(t, e.Conversion)
			} else {
				assert.True(t, e.Conversion.IsValid())
				assert.Zero(t, e.Reason)
				assert.Empty(t, e.Components)
			}
		}
	})
}

// TestTimewiseEqualsPartwise checks that score-timewise gives the same
// result and report as the equal score-partwise, and the same refusals
// (П-2, С-11).
func TestTimewiseEqualsPartwise(t *testing.T) {
	t.Parallel()

	same := []namedDocument{
		{"КП-11", kp11()}, {"КП-14", kp14()}, {"КП-15", kp15()}, {"КП-17", kp17()}, {"КП-19", kp19()},
		{"КП-20", kp20()}, {"КП-21", kp21()}, {"КП-24", kp24()}, {"КП-26", kp26()}, {"КП-29", kp29()},
		{"КП-42", kp42()}, {"КП-43", kp43()}, {"КП-44", kp44()}, {"КП-45", kp45()},
		{"repeats", docRepeats()}, {"report order", docReportOrder()}, {"staves", docStaves()},
		{"slash", docSlash()}, {"not yet imported", docNotYetImported()},
		{"direction offsets", docDirectionOffsets()}, {"implicit two parts", docImplicitTwoParts()},
		{"layer skipped", docLayerSkipped()},
		{"КП-11в10 case 2 in two parts", kp11v10TwoParts()}, {"КП-11в17", kp11v17()},
		{"КП-11в18", kp11v18()}, {"КП-11в25 case 1", kp11v25(1)}, {"КП-11в29", kp11v29()},
	}
	for _, nd := range same {
		t.Run(nd.name, func(t *testing.T) {
			t.Parallel()
			partwise := viewOf(t, mustImportText(t, nd.doc.partwise()))
			timewise := viewOf(t, mustImportText(t, nd.doc.timewise()))
			assert.Equal(t, partwise, timewise)
		})
	}

	refused := []namedDocument{{"КП-32", kp32()}, {"КП-38", kp38()}, {"КП-41", kp41()}, {"КП-37", kp37()}}
	for _, nd := range refused {
		t.Run(nd.name+" refusal", func(t *testing.T) {
			t.Parallel()
			_, errPartwise := importText(t, nd.doc.partwise())
			_, errTimewise := importText(t, nd.doc.timewise())
			require.Error(t, errPartwise)
			require.Error(t, errTimewise)
			pw, ok := errPartwise.(*musicxml.Error)
			require.True(t, ok)
			tw, ok := errTimewise.(*musicxml.Error)
			require.True(t, ok)
			assert.True(t, pw.Kind == tw.Kind)
			assert.Equal(t, pw.Place, tw.Place)
		})
	}
}

// TestTimewiseMissingParts checks score-timewise parts that are missing in
// a measure: they get bars without content (П-9, Р-28, 12.2).
func TestTimewiseMissingParts(t *testing.T) {
	t.Parallel()

	t.Run("part that first appears in measure 2 has no time: Е-6", func(t *testing.T) {
		t.Parallel()
		for _, text := range []string{docLatePart().partwise(), docLatePart().timewise()} {
			res, err := importText(t, text)
			refusal := requireRefusal(t, res, err, musicxml.ErrNoMeter)
			assert.Equal(t, inPart(refusalPlace(1, "1", "0"), "P2", 2), refusal.Place)
		}
	})
	t.Run("part that first appears in measure 2 with a fallback meter", func(t *testing.T) {
		t.Parallel()
		fallback := musicxml.WithFallbackMeter(meter.FourFour())
		partwise := viewOf(t, mustImportText(t, docLatePart().partwise(), fallback))
		res := mustImportText(t, docLatePart().timewise(), fallback)
		assert.Equal(t, partwise, viewOf(t, res))

		require.Len(t, res.Parts, 2)
		p2 := res.Parts[1]
		assert.Equal(t, measure.MustNew(meter.FourFour()).MustWithMark(2, meter.FourFour()).MustWithBarCount(2).String(),
			gridText(p2))
		assert.Equal(t, [][]ev{{at("1/1", "E4", "w:1")}}, allEvents(t, p2))
		assertEntries(t, nil, res.Report)
	})
	t.Run("part missing in a later measure", func(t *testing.T) {
		t.Parallel()
		res := mustImportText(t, docPartsOfDifferentLength().timewise())
		require.Len(t, res.Parts, 2)
		p2 := res.Parts[1]
		assert.Equal(t, grid4(2), gridText(p2))
		assert.Equal(t, [][]ev{{at("0/1", "E4", "w:1")}}, allEvents(t, p2))
		assert.Empty(t, barEvents(t, p2, 0, 2))
		assert.Equal(t, []musicxml.MeasureSource{
			{Bar: 1, Ordinal: 1, Number: "1"}, {Bar: 2, Ordinal: 2, Number: "2"},
		}, p2.Measures)
		assertEntries(t, nil, res.Report)
	})
}

// TestDeterminism checks НФ-5: two imports of one document give equal bars,
// voices, events, information about parts and reports; with one instance
// from Н-в the results are equal, without Н-в they differ only by the
// instances (П-3, architecture 4.5).
func TestDeterminism(t *testing.T) {
	t.Parallel()

	for _, nd := range allDocuments() {
		t.Run(nd.name, func(t *testing.T) {
			t.Parallel()
			first, err := importText(t, nd.doc.partwise())
			if err != nil {
				_, again := importText(t, nd.doc.partwise())
				require.Error(t, again)
				a, b := err.(*musicxml.Error), again.(*musicxml.Error)
				require.NotNil(t, a)
				require.NotNil(t, b)
				assert.True(t, a.Kind == b.Kind)
				assert.Equal(t, a.Place, b.Place)
				return
			}
			second := mustImportText(t, nd.doc.partwise())
			assert.Equal(t, viewOf(t, first), viewOf(t, second))
			assert.True(t, first.Report.Equal(second.Report))
			if len(first.Parts) > 0 {
				assert.False(t, first.Equal(second), "without Н-в the instruments are new instances")
			}

			rule := newCountingRule()
			withRule1 := mustImportText(t, nd.doc.partwise(), musicxml.WithInstruments(rule.rule()))
			withRule2 := mustImportText(t, nd.doc.partwise(), musicxml.WithInstruments(rule.rule()))
			assert.True(t, withRule1.Equal(withRule2), "with one instance from Н-в the results are equal")
		})
	}
}
