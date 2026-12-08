package musicxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// All expected routes below come from C15 and architecture §§3–8, not from
// the adapter's implementation. IDs are always recovered from source data.
// A leading left-barline fragment in a positive fixture precedes attributes.
// Deliberately conflicting order is built explicitly with meas, not here.
func form15Measure(number, attrs string, items ...any) xmeasure {
	data := stringify(items...)
	if len(data) > 0 && strings.HasPrefix(data[0], `<barline location="left"`) {
		return measureN(number, append([]string{data[0], attrs}, data[1:]...)...)
	}
	return measureN(number, append([]string{attrs}, data...)...)
}
func form15Bar(number string, items ...any) xmeasure {
	return form15Measure(number, attributes(divisions("4"), timeSig("1", "4")), items...)
}
func form15Note(id string) xnote { return c4("4", "quarter").withAttrs(` id="` + id + `"`) }
func form15Forward() string {
	return `<barline location="left"><repeat direction="forward"/></barline>`
}
func form15Backward(attrs string) string {
	return `<barline location="right"><repeat direction="backward"` + attrs + `/></barline>`
}
func form15Repeat(attrs string) xdoc {
	return onePart(form15Bar("1", form15Forward(), form15Note("a")), form15Bar("2", pitched("D", 4, "4", "quarter").withAttrs(` id="b"`)), form15Bar("3", pitched("E", 4, "4", "quarter").withAttrs(` id="c"`), form15Backward(attrs)))
}
func form15Ending(first string, tail string) xdoc {
	return onePart(form15Bar("1", form15Forward(), form15Note("n1")), form15Bar("2", form15Note("n2")), form15Bar("3", form15Note("n3")),
		form15Bar("4", `<barline location="left"><ending number="`+first+`" type="start">First text</ending></barline>`, form15Note("n4"), `<barline location="right"><ending number="99" type="stop">End text</ending><repeat direction="backward" times="9" after-jump="yes"/></barline>`),
		form15Bar("5", `<barline location="left"><ending number="`+tail+`" type="start">Final text</ending></barline>`, form15Note("n5"), `<barline location="right"><ending number="0" type="discontinue">Open text</ending></barline>`))
}
func form15DC(fine string, dc string) xdoc {
	var bars []xmeasure
	for i := 1; i <= 6; i++ {
		var items []any
		items = append(items, form15Note(fmt.Sprintf("n%d", i)))
		if i == 3 && fine != "" {
			items = append(items, `<sound fine="`+fine+`"/>`)
		}
		if i == 6 {
			items = append(items, `<sound `+dc+`/>`)
		}
		bars = append(bars, form15Bar(fmt.Sprint(i), items...))
	}
	return onePart(bars...)
}
func form15DS(target string) xdoc {
	return onePart(form15Bar("1", form15Note("n1")), form15Bar("2", target, form15Note("n2")), form15Bar("3", form15Note("n3"), `<sound tocoda="C"/>`), form15Bar("4", form15Note("n4"), `<sound dalsegno="S"/>`), form15Bar("5", `<sound coda="C"/>`, form15Note("n5")), form15Bar("6", form15Note("n6")))
}
func form15Read(t *testing.T, f xdoc, tw bool, opts ...musicxml.Option) (*musicxml.Result, musicxml.FormData) {
	t.Helper()
	r := notationImport(t, f, tw, opts...)
	form, err := r.Notation.Form(notationID(t, r.Notation, "P1"))
	require.NoError(t, err)
	return r, form
}
func form15Performance(t *testing.T, n *musicxml.Notation, opts musicxml.PerformanceOptions) (*musicxml.Performance, musicxml.PerformanceData) {
	t.Helper()
	p, err := n.Performance(opts)
	require.NoError(t, err)
	require.NotNil(t, p)
	require.True(t, p.IsSet())
	d, err := p.Data()
	require.NoError(t, err)
	return p, d
}
func form15Local(t *testing.T, d musicxml.PerformanceData) musicxml.PartPerformance {
	t.Helper()
	require.Len(t, d.Parts, 1)
	return d.Parts[0]
}
func form15IDs(t *testing.T, n *musicxml.Notation, names ...string) []score.StructureID {
	t.Helper()
	var out []score.StructureID
	for _, s := range names {
		out = append(out, notationID(t, n, s))
	}
	return out
}
func form15Route(t *testing.T, n *musicxml.Notation, p musicxml.PartPerformance, names ...string) {
	t.Helper()
	want := form15IDs(t, n, names...)
	var got []score.StructureID
	for _, v := range p.Notes {
		got = append(got, v.Note)
	}
	assert.Equal(t, want, got)
	for _, v := range p.Notes {
		assert.Equal(t, v.Note, v.Occurrence.Node)
		assert.Equal(t, p.Part, v.Occurrence.Part)
		require.NotZero(t, v.Step)
		_, ok, err := n.Source(v.Note)
		require.NoError(t, err)
		assert.True(t, ok)
	}
}
func form15Fraction(t *testing.T, v *fraction.Fraction, num, den int) {
	t.Helper()
	require.NotNil(t, v)
	assert.True(t, fraction.MustNew(num, den).Equal(*v), "want %d/%d, got %v", num, den, v)
}
func form15Status(t *testing.T, s musicxml.FormStatus, r score.StructureResolution, reason string) {
	t.Helper()
	assert.Equal(t, r, s.Resolution)
	assert.Equal(t, reason, s.Reason)
	if r == score.ResolutionResolved {
		assert.Nil(t, s.Related)
	}
}
func form15Condition(t *testing.T, f musicxml.FormData, kind string) musicxml.PassCondition {
	t.Helper()
	var found []musicxml.PassCondition
	for _, c := range f.Conditions {
		if c.Carrier == kind {
			found = append(found, c)
		}
	}
	require.Len(t, found, 1, kind)
	return found[0]
}
func form15ContextByNode(rows []musicxml.ContextVisit, id score.StructureID) []musicxml.ContextVisit {
	var out []musicxml.ContextVisit
	for _, r := range rows {
		if r.Node == id {
			out = append(out, r)
		}
	}
	return out
}
func form15Sound(t *testing.T, f musicxml.FormData, tempo float64) musicxml.FormCarrier {
	t.Helper()
	for _, c := range f.Carriers {
		if c.Kind == "sound" && c.Tempo != nil && *c.Tempo == tempo {
			return c
		}
	}
	require.FailNow(t, "missing sound carrier")
	return musicxml.FormCarrier{}
}
func form15Nine(raw string) xdoc {
	a := form15Note("conditional").withAttrs(` time-only="`+raw+`"`).withTieAttrs("start", ` time-only="`+raw+`"`)
	a.lyric = `<lyric time-only="` + raw + `"><text>la</text></lyric>`
	note := a.String()
	note = note[:len(note)-len(`</note>`)] + `<listen><assess type="yes" time-only="` + raw + `"/><wait time-only="` + raw + `"/><other-listen time-only="` + raw + `">same</other-listen></listen></note>`
	return onePart(form15Bar("1", form15Forward(), note, `<sound time-only="`+raw+`"/>`, `<listening><sync type="bar" time-only="`+raw+`"/><other-listening time-only="`+raw+`">same</other-listening></listening>`, form15Backward(` times="3"`)))
}
