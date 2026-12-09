package musicxml_test

import (
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempo/term"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func quarterSeconds16(text string) tempo.Seconds { return tempo.MustParseSeconds(text) }
func TestTempo16CompositeUnitsAndBothRoots(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		for _, tc := range []struct {
			name, body           string
			num, den, qpm, parts int
		}{
			{"C16-1 composite", `<beat-unit>eighth</beat-unit><beat-unit-tied><beat-unit>eighth</beat-unit><beat-unit-dot/></beat-unit-tied><per-minute>120</per-minute>`, 5, 16, 150, 2},
			{"C16-2 two dots", `<beat-unit>quarter</beat-unit><beat-unit-dot/><beat-unit-dot/><per-minute>60</per-minute>`, 7, 16, 105, 1},
		} {
			t.Run(fmt.Sprintf("%s/timewise=%v", tc.name, tw), func(t *testing.T) {
				t.Parallel()
				r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(tc.body), c4w())), tw)
				rd := tempo16Only(t, d)
				assert.Equal(t, "absolute", rd.Form)
				assert.Equal(t, "musicxml-metronome-simple-v1", rd.UnitProfile)
				assert.Equal(t, "musicxml-tempo-number-v1", rd.Profile)
				require.Len(t, rd.Sides, 1)
				tempo16Fraction(t, rd.Sides[0].Value, tc.num, tc.den)
				require.Len(t, rd.Sides[0].Values, tc.parts)
				assert.True(t, quarterTempo(tc.qpm).MustEqualSpeed(rd.Exact))
				if tc.parts > 1 {
					assert.True(t, rd.Sides[0].Tied.IsSet())
				}
				tempo16Resolved(t, rd.Reading)
				if tc.parts == 2 {
					tempo16RawTree(t, r.Notation, d.Declarations[0], []musicxml.TempoComponent{
						{Kind: "beat-unit", Text: new("eighth")},
						{Kind: "beat-unit-tied", Children: []musicxml.TempoComponent{
							{Kind: "beat-unit", Text: new("eighth")}, {Kind: "beat-unit-dot"},
						}},
						{Kind: "per-minute", Text: new("120")},
					})
				} else {
					tempo16RawTree(t, r.Notation, d.Declarations[0], []musicxml.TempoComponent{
						{Kind: "beat-unit", Text: new("quarter")}, {Kind: "beat-unit-dot"}, {Kind: "beat-unit-dot"}, {Kind: "per-minute", Text: new("60")},
					})
				}
				ids := tempo16ComponentNodes(d.Declarations[0].Metronome.Content)
				seen := map[score.StructureID]bool{}
				for _, id := range ids {
					assert.NotZero(t, id)
					assert.False(t, seen[id])
					seen[id] = true
					_, found, e := r.Notation.Source(id)
					require.NoError(t, e)
					assert.True(t, found)
				}
				assert.Nil(t, d.Declarations[0].Condition)
				assert.Equal(t, "metronome", d.Declarations[0].Kind)
				assert.NotEqual(t, d.Declarations[0].Owner, d.Declarations[0].Node)
			})
		}
	}
}

func TestTempo16EqualSpeedsKeepDifferentWrittenDeclarations(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			first := tempo16Met(`<beat-unit>quarter</beat-unit><beat-unit-dot/><per-minute>60</per-minute>`)
			second := tempo16Number("eighth", "180")
			r, d := tempo16Read(t, onePart(tempo16Bar("1", first, second, c4w())), tw)
			require.Len(t, d.Declarations, 2)
			require.Len(t, d.Readings, 2)
			assert.NotEqual(t, d.Declarations[0].Node, d.Declarations[1].Node)
			assert.NotEqual(t, d.Declarations[0].Owner, d.Declarations[1].Owner)
			for i, reading := range d.Readings {
				assert.Equal(t, d.Declarations[i].Node, reading.Node)
				require.True(t, reading.Exact.IsSet())
				assert.True(t, quarterTempo(90).MustEqualSpeed(reading.Exact))
			}
			tempo16Fraction(t, d.Readings[0].Sides[0].Value, 3, 8)
			tempo16Fraction(t, d.Readings[1].Sides[0].Value, 1, 8)
			tempo16RawTree(t, r.Notation, d.Declarations[0], []musicxml.TempoComponent{
				{Kind: "beat-unit", Text: new("quarter")}, {Kind: "beat-unit-dot"}, {Kind: "per-minute", Text: new("60")},
			})
			tempo16RawTree(t, r.Notation, d.Declarations[1], []musicxml.TempoComponent{
				{Kind: "beat-unit", Text: new("eighth")}, {Kind: "per-minute", Text: new("180")},
			})
		})
	}
}

func TestTempo16UnknownAndExplicitDefaultRawFields(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			body := tempo16Note("mystery", `<metronome-beam>unknown beam</metronome-beam><metronome-beam number="1">end</metronome-beam><metronome-tied type="unknown"/><metronome-tuplet type="unknown" bracket="unknown" show-number="unknown"><actual-notes>0</actual-notes><normal-notes>0</normal-notes><normal-type>unknown</normal-type><normal-dot/><normal-dot/></metronome-tuplet>`)
			r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(body), c4w())), tw)
			require.Len(t, d.Declarations, 1)
			assert.Nil(t, d.Declarations[0].Metronome.Parentheses)
			assert.Nil(t, d.Declarations[0].Metronome.PrintObject)
			tempo16RawTree(t, r.Notation, d.Declarations[0], []musicxml.TempoComponent{
				{Kind: "metronome-note", Children: []musicxml.TempoComponent{
					{Kind: "metronome-type", Text: new("mystery")},
					{Kind: "metronome-beam", Text: new("unknown beam")},
					{Kind: "metronome-beam", Text: new("end"), Number: new(uint64(1))},
					{Kind: "metronome-tied", Type: new("unknown")},
					{Kind: "metronome-tuplet", Type: new("unknown"), Bracket: new("unknown"), ShowNumber: new("unknown"), Children: []musicxml.TempoComponent{
						{Kind: "actual-notes", Value: new(uint64(0))}, {Kind: "normal-notes", Value: new(uint64(0))},
						{Kind: "normal-type", Text: new("unknown")}, {Kind: "normal-dot"}, {Kind: "normal-dot"},
					}},
				}},
			})
		})
	}
}
func TestTempo16AllFourteenNoteTypes(t *testing.T) {
	t.Parallel()
	types := []struct {
		name string
		n, d int
	}{{"maxima", 8, 1}, {"long", 4, 1}, {"breve", 2, 1}, {"whole", 1, 1}, {"half", 1, 2}, {"quarter", 1, 4}, {"eighth", 1, 8}, {"16th", 1, 16}, {"32nd", 1, 32}, {"64th", 1, 64}, {"128th", 1, 128}, {"256th", 1, 256}, {"512th", 1, 512}, {"1024th", 1, 1024}}
	for _, tc := range types {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Number(tc.name, "60"), c4w())), false)
			r := tempo16Only(t, d)
			tempo16Fraction(t, r.Sides[0].Value, tc.n, tc.d)
			require.True(t, r.Exact.IsSet())
			assert.True(t, fraction.MustNew(240*tc.n, tc.d).Equal(r.Exact.MustQuartersPerMinute()))
		})
	}
}
func TestTempo16NumbersNeverInventExactBPM(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw, kind string
		lo, hi    string
		exact     bool
		reason    string
	}{
		{" 108.0 ", "exact", "108", "108", true, ""}, {"c.108", "approximate", "108", "108", false, ""}, {"ca. 108", "approximate", "108", "108", false, ""}, {"~108", "approximate", "108", "108", false, ""}, {"≈ 108", "approximate", "108", "108", false, ""}, {"132–144", "range", "132", "144", false, ""}, {"132 - 144", "range", "132", "144", false, ""}, {"108-108", "range", "108", "108", false, ""}, {"108x", "unknown", "", "", false, ""}, {"1e2", "unknown", "", "", false, ""}, {"+108", "unknown", "", "", false, ""}, {".5", "unknown", "", "", false, ""}, {"108.", "unknown", "", "", false, ""}, {"\u00a0108", "unknown", "", "", false, ""}, {"0", "exact", "0", "0", false, "tempo-number-invalid"}, {"144-132", "range", "144", "132", false, "tempo-number-invalid"}, {strings.Repeat("9", 100), "exact", "", "", false, "tempo-number-range"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			t.Parallel()
			body := tempo16Number("quarter", tc.raw)
			if tc.reason == "tempo-number-range" {
				body = tempo16Met(`<beat-unit>quarter</beat-unit><beat-unit-tied><beat-unit>eighth</beat-unit></beat-unit-tied><per-minute>` + tc.raw + `</per-minute>`)
			}
			_, d := tempo16Read(t, onePart(tempo16Bar("1", body, c4w())), false)
			r := tempo16Only(t, d)
			assert.Equal(t, tc.kind, r.Number.Kind)
			require.NotNil(t, r.Number.Raw)
			assert.Equal(t, tc.raw, *r.Number.Raw)
			assert.Equal(t, tc.exact, r.Exact.IsSet())
			if tc.lo != "" {
				lo, _ := new(big.Rat).SetString(tc.lo)
				hi, _ := new(big.Rat).SetString(tc.hi)
				require.NotNil(t, r.Number.Lower)
				require.NotNil(t, r.Number.Upper)
				assert.True(t, fraction.MustFromBigRat(lo).Equal(*r.Number.Lower))
				assert.True(t, fraction.MustFromBigRat(hi).Equal(*r.Number.Upper))
			}
			if tc.reason != "" {
				tempo16Unavailable(t, r.Number.Reading, tc.reason)
			}
		})
	}
}
func TestTempo16NoteRelationsAndSimpleTuplets(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			left := tempo16Note("eighth", `<metronome-beam>begin</metronome-beam>`) + tempo16Note("eighth", `<metronome-beam number="1">end</metronome-beam>`)
			right := tempo16Note("quarter", tempo16Tuplet("start", "3", "2", ` bracket="yes" show-number="both"`)) + tempo16Note("eighth", tempo16Tuplet("stop", "3", "2", ` bracket="no" show-number="actual"`))
			_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(`<metronome-arrows/>`+left+`<metronome-relation>equals</metronome-relation>`+right), c4w())), tw)
			r := tempo16Only(t, d)
			assert.Equal(t, "relation", r.Form)
			assert.Equal(t, "element", r.RelationBasis)
			require.Len(t, r.Sides, 2)
			tempo16Fraction(t, r.Sides[0].Value, 1, 4)
			tempo16Fraction(t, r.Sides[1].Value, 1, 4)
			tempo16Fraction(t, r.Sides[1].Values[0].Value, 1, 6)
			tempo16Fraction(t, r.Sides[1].Values[1].Value, 1, 12)
			assert.True(t, duration.Quarter.MustWritten().Equal(r.Sides[1].Values[0].Written))
			assert.False(t, r.Exact.IsSet())
			assert.False(t, r.Sides[0].Tied.IsSet())
			beam := tempo16Components(d.Declarations[0].Metronome.Content, "metronome-beam")
			require.Len(t, beam, 2)
			assert.Nil(t, beam[0].Number)
			assert.Equal(t, new(uint64(1)), beam[1].Number)
			tuplet := tempo16Components(d.Declarations[0].Metronome.Content, "metronome-tuplet")
			require.Len(t, tuplet, 2)
			assert.Equal(t, new("yes"), tuplet[0].Bracket)
			assert.Equal(t, new("both"), tuplet[0].ShowNumber)
			assert.Equal(t, new("no"), tuplet[1].Bracket)
		})
	}
}
func TestTempo16AdjacentTieKeepsOriginalAndScaledWritten(t *testing.T) {
	t.Parallel()
	a := tempo16Note("eighth", `<metronome-tied type="start"/>`+tempo16Tuplet("start", "3", "2", ""))
	b := tempo16Note("eighth", `<metronome-tied type="stop"/>`+tempo16Tuplet("stop", "3", "2", ""))
	_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(a+b), c4w())), false)
	r := tempo16Only(t, d)
	assert.Equal(t, "single-side", r.Form)
	assert.Nil(t, r.Relation)
	assert.Equal(t, "absent", r.RelationBasis)
	assert.Equal(t, "tempo-relation-missing", r.RelationReading.Reason)
	s := r.Sides[0]
	tempo16Fraction(t, s.Value, 1, 6)
	require.True(t, s.Tied.IsSet())
	assert.True(t, duration.MustNew(1, 6).Equal(s.Tied.MustDuration()))
	for _, v := range s.Values {
		assert.True(t, duration.Eighth.MustWritten().Equal(v.Written))
		tempo16Fraction(t, v.Value, 1, 12)
	}
	require.Len(t, s.Links, 2)
	for _, link := range s.Links {
		require.Len(t, link.Members, 2)
		tempo16Resolved(t, link.Reading)
	}
}
func TestTempo16MalformedSidesRemainAddressable(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		form       string
		firstKnown bool
	}{
		{"single side", tempo16Note("quarter", ""), "single-side", true},
		{"empty equals", tempo16Note("quarter", "") + `<metronome-relation/>` + tempo16Note("eighth", ""), "relation", true},
		{"unknown relation", tempo16Note("quarter", "") + `<metronome-relation> Equals </metronome-relation>` + tempo16Note("eighth", ""), "relation", true},
		{"unknown note", tempo16Note("quarter", "") + `<metronome-relation>equals</metronome-relation>` + tempo16Note("mystery", ""), "relation", true},
		{"open tuplet", tempo16Note("quarter", tempo16Tuplet("start", "3", "2", "")) + tempo16Note("eighth", ""), "single-side", false},
		{"orphan stop", tempo16Note("quarter", "") + tempo16Note("eighth", tempo16Tuplet("stop", "3", "2", "")), "single-side", false},
		{"ratio mismatch", tempo16Note("quarter", tempo16Tuplet("start", "3", "2", "")) + tempo16Note("eighth", tempo16Tuplet("stop", "5", "4", "")), "single-side", false},
		{"zero ratio", tempo16Note("quarter", tempo16Tuplet("start", "0", "2", "")) + tempo16Note("eighth", tempo16Tuplet("stop", "0", "2", "")), "single-side", false},
		{"nested start", tempo16Note("quarter", tempo16Tuplet("start", "3", "2", "")) + tempo16Note("eighth", tempo16Tuplet("start", "3", "2", "")) + tempo16Note("eighth", tempo16Tuplet("stop", "3", "2", "")), "single-side", false},
		{"remote tied", tempo16Note("eighth", `<metronome-tied type="start"/>`) + tempo16Note("eighth", "") + tempo16Note("eighth", `<metronome-tied type="stop"/>`), "single-side", false},
		{"orphan tie", tempo16Note("eighth", `<metronome-tied type="stop"/>`), "single-side", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(tc.body), c4w())), false)
			rd := tempo16Only(t, d)
			assert.Equal(t, tc.form, rd.Form)
			assert.False(t, rd.Exact.IsSet())
			require.NotEmpty(t, d.Declarations[0].Metronome.Content)
			if tc.name == "empty equals" {
				assert.Equal(t, new(""), rd.Relation)
				tempo16Resolved(t, rd.RelationReading)
			}
			if tc.name == "unknown relation" {
				assert.Equal(t, "tempo-relation-unknown", rd.RelationReading.Reason)
			}
			if !tc.firstKnown {
				assert.Nil(t, rd.Sides[0].Value)
				tempo16Unavailable(t, rd.Sides[0].Reading, "")
			}
			if tc.name == "unknown note" {
				tempo16Fraction(t, rd.Sides[0].Value, 1, 4)
				assert.Nil(t, rd.Sides[1].Value)
			}
			for _, node := range tempo16ComponentNodes(d.Declarations[0].Metronome.Content) {
				_, ok, e := r.Notation.Source(node)
				require.NoError(t, e)
				assert.True(t, ok)
			}
		})
	}
}
func TestTempo16WordsFullProfilesAndCommands(t *testing.T) {
	t.Parallel()
	profiles := []string{"english-wikipedia", "russian-wikipedia", "japanese-metronome", "german-metronome", "french-metronome", "maelzel-metronome", "metronome-1950", "electronic-metronome"}
	for _, list := range term.BuiltIn() {
		for _, entry := range list.MustTerms() {
			name := entry.MustName()
			t.Run(list.String()+"/"+name, func(t *testing.T) {
				t.Parallel()
				_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Words(name), c4w())), false)
				r := tempo16Only(t, d)
				assert.Equal(t, "words", r.Form)
				assert.False(t, r.Exact.IsSet())
				var expected []musicxml.TempoTermReading
				for i, l := range term.BuiltIn() {
					if v, e := l.Parse(name); e == nil {
						expected = append(expected, musicxml.TempoTermReading{Profile: profiles[i], Term: v})
					}
				}
				require.Len(t, r.Terms, len(expected))
				for i, v := range expected {
					assert.Equal(t, v.Profile, r.Terms[i].Profile)
					assert.True(t, v.Term.Equal(r.Terms[i].Term))
				}
			})
		}
	}
	for _, tc := range []struct{ text, command string }{{" A\tTEMPO ", "a-tempo"}, {"tEmPo I", "tempo-i"}, {"accelerando", "accelerando"}, {"ritardando", "ritardando"}, {"ritenuto", "ritenuto"}} {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Words(tc.text), c4w())), false)
			r := tempo16Only(t, d)
			assert.Equal(t, tc.command, r.Command)
			assert.Equal(t, "musicxml-tempo-words-v1", r.Profile)
			if tc.command == "ritenuto" {
				assert.Equal(t, score.ResolutionAmbiguous, r.Reading.Resolution)
				assert.Equal(t, "tempo-ritenuto-ambiguous", r.Reading.Reason)
			}
		})
	}
	for _, text := range []string{"play Allegro now", "(Allegro)", "Allegro!", "a tempo please"} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Words(text), c4w())), false)
			assert.Empty(t, d.Declarations)
			assert.Empty(t, d.Readings)
		})
	}
}
func TestTempo16SourceZeroVisibilityAndReport(t *testing.T) {
	t.Parallel()
	body := `<direction><direction-type><metronome parentheses="yes" print-object="no"><beat-unit>quarter</beat-unit><per-minute>0</per-minute></metronome><words>unrecognized prose</words><dynamics><ff/></dynamics></direction-type><sound tempo="0" dynamics="80"/></direction>`
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			r, d := tempo16Read(t, onePart(tempo16Bar("1", body, c4w())), tw)
			require.Len(t, d.Declarations, 2)
			assert.Equal(t, new("yes"), d.Declarations[0].Metronome.Parentheses)
			assert.Equal(t, new("no"), d.Declarations[0].Metronome.PrintObject)
			assert.Equal(t, new(float64(0)), d.Declarations[1].Sound)
			require.NotNil(t, d.Declarations[1].Condition)
			assert.Nil(t, d.Declarations[1].Condition.Raw)
			for _, rd := range d.Readings {
				assert.False(t, rd.Exact.IsSet())
				assert.Equal(t, "tempo-number-invalid", rd.Number.Reading.Reason)
			}
			authored18RetainedTexts(t, r.Notation, "words", "unrecognized prose")
			assert.Empty(t, r.Report.ByElement(element("direction-type/words")))
			assert.Empty(t, r.Report.ByElement(element("direction-type/dynamics")), "visible dynamics is retained")
			for _, e := range r.Report.Entries() {
				if e.Kind == musicxml.EntryLoss {
					assert.NotEqual(t, musicxml.ReasonZeroTempo, e.Reason)
				}
			}
			quiet, qd := tempo16Read(t, onePart(tempo16Bar("1", body, c4w())), tw, musicxml.WithReport(false))
			assert.Equal(t, d, qd)
			assert.Empty(t, quiet.Report.Entries())
		})
	}
}

func TestTempo16TupletNormalUnitsAndIndependentNeighbors(t *testing.T) {
	t.Parallel()
	tuple := func(typ, normal string) string {
		return `<metronome-tuplet type="` + typ + `"><actual-notes>3</actual-notes><normal-notes>2</normal-notes>` + normal + `</metronome-tuplet>`
	}
	for _, tc := range []struct {
		name, left, right string
		known             bool
	}{{"both absent", "", "", true}, {"one end carries normal", "<normal-type>eighth</normal-type><normal-dot/>", "", true}, {"matching normal units", "<normal-type>eighth</normal-type>", "<normal-type>eighth</normal-type>", true}, {"different normal units", "<normal-type>eighth</normal-type>", "<normal-type>quarter</normal-type>", false}, {"unknown normal type", "<normal-type>unknown</normal-type>", "", false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := tempo16Note("quarter", "") + tempo16Note("eighth", tuple("start", tc.left)) + tempo16Note("eighth", tuple("stop", tc.right))
			_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(body), c4w())), false)
			r := tempo16Only(t, d)
			s := r.Sides[0]
			require.Len(t, s.Values, 3)
			tempo16Fraction(t, s.Values[0].Value, 1, 4)
			if tc.known {
				tempo16Fraction(t, s.Values[1].Value, 1, 12)
				tempo16Fraction(t, s.Value, 5, 12)
			} else {
				assert.Nil(t, s.Values[1].Value)
				assert.Nil(t, s.Value)
			}
		})
	}
}
func TestTempo16LargeFiniteTupletCounterIsNotExpanded(t *testing.T) {
	t.Parallel()
	counter := "18446744073709551615"
	body := tempo16Note("eighth", tempo16Tuplet("start", counter, "1", "")) + tempo16Note("eighth", tempo16Tuplet("stop", counter, "1", ""))
	_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(body), c4w())), false)
	r := tempo16Only(t, d)
	require.NotNil(t, r.Sides[0].Value)
	expected := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Mul(big.NewInt(4), new(big.Int).SetUint64(^uint64(0))))
	assert.True(t, fraction.MustFromBigRat(expected).Equal(*r.Sides[0].Value))
}

func TestTempo16InvalidConstructionDoesNotComputeKnownRemainder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, body string }{{"three units", `<beat-unit>quarter</beat-unit><beat-unit>eighth</beat-unit><beat-unit>half</beat-unit>`}, {"mixed branches", `<beat-unit>quarter</beat-unit>` + tempo16Note("quarter", "") + `<per-minute>60</per-minute>`}, {"multiple separators", tempo16Note("quarter", "") + `<metronome-relation/>` + tempo16Note("eighth", "") + `<metronome-relation/>` + tempo16Note("half", "")}, {"empty left side", `<metronome-relation/>` + tempo16Note("quarter", "")}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(tc.body), c4w())), false)
			r := tempo16Only(t, d)
			assert.Equal(t, "invalid", r.Form)
			assert.False(t, r.Exact.IsSet())
			tempo16Unavailable(t, r.Reading, "tempo-structure-invalid")
			assert.NotEmpty(t, d.Declarations[0].Metronome.Content)
		})
	}
}
func TestTempo16UnknownPresentationDoesNotInvalidateProvenRatio(t *testing.T) {
	t.Parallel()
	body := tempo16Note("quarter", tempo16Tuplet("start", "3", "2", ` bracket="unknown" show-number="unknown"`)) + tempo16Note("eighth", tempo16Tuplet("stop", "3", "2", ""))
	_, d := tempo16Read(t, onePart(tempo16Bar("1", tempo16Met(body), c4w())), false)
	r := tempo16Only(t, d)
	tempo16Fraction(t, r.Sides[0].Value, 1, 4)
	raw := tempo16Components(d.Declarations[0].Metronome.Content, "metronome-tuplet")
	require.Len(t, raw, 2)
	assert.Equal(t, new("unknown"), raw[0].Bracket)
	assert.Equal(t, new("unknown"), raw[0].ShowNumber)
}
