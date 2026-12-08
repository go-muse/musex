package musicxml_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/common/rounding"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempomap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tempo16Met(body string) string {
	return `<direction><direction-type><metronome>` + body + `</metronome></direction-type></direction>`
}
func tempo16Words(text string) string {
	return `<direction><direction-type><words>` + text + `</words></direction-type></direction>`
}
func tempo16Number(unit, number string) string {
	return tempo16Met(`<beat-unit>` + unit + `</beat-unit><per-minute>` + number + `</per-minute>`)
}
func tempo16Note(typ, tail string) string {
	return `<metronome-note><metronome-type>` + typ + `</metronome-type>` + tail + `</metronome-note>`
}
func tempo16Tuplet(typ, actual, normal, extra string) string {
	return `<metronome-tuplet type="` + typ + `"` + extra + `><actual-notes>` + actual + `</actual-notes><normal-notes>` + normal + `</normal-notes></metronome-tuplet>`
}
func tempo16Bar(number string, items ...any) xmeasure {
	return meas(number, append([]any{attributes(divisions("4"), timeSig("4", "4"))}, items...)...)
}

// Every source measure fits Fraction. Repeating the first 100 times makes
// only the accumulated performance coordinate exceed Fraction's range.
func tempo16OverflowFixture() xdoc {
	return onePart(
		form15Measure("1", attributes(divisions("1"), timeSig("4", "4")), form15Forward(),
			`<forward><duration>4`+strings.Repeat("0", 75)+`</duration></forward>`,
			form15Backward(` times="100"`)),
		form15Bar("2", `<sound tempo="120"/>`, form15Note("late-a")),
		form15Bar("3", form15Note("late-b")),
	)
}
func tempo16Read(t *testing.T, f xdoc, tw bool, options ...musicxml.Option) (*musicxml.Result, musicxml.TempoData) {
	t.Helper()
	r := notationImport(t, f, tw, options...)
	d, e := r.Notation.Tempos(notationID(t, r.Notation, "P1"))
	require.NoError(t, e)
	assert.Equal(t, notationID(t, r.Notation, "P1"), d.Part)
	return r, d
}
func tempo16Only(t *testing.T, d musicxml.TempoData) musicxml.TempoReading {
	t.Helper()
	require.Len(t, d.Declarations, 1)
	require.Len(t, d.Readings, 1)
	assert.Equal(t, d.Declarations[0].Node, d.Readings[0].Node)
	return d.Readings[0]
}
func tempo16Fraction(t *testing.T, v *fraction.Fraction, num, den int) {
	t.Helper()
	require.NotNil(t, v)
	assert.True(t, fraction.MustNew(num, den).Equal(*v), "got %v want %d/%d", v, num, den)
}
func tempo16Resolved(t *testing.T, s musicxml.FormStatus) {
	t.Helper()
	assert.Equal(t, score.ResolutionResolved, s.Resolution)
	assert.Empty(t, s.Reason)
	assert.Empty(t, s.Related)
}
func tempo16Unavailable(t *testing.T, s musicxml.FormStatus, reason string) {
	t.Helper()
	assert.NotEqual(t, score.ResolutionResolved, s.Resolution)
	if reason != "" {
		assert.Equal(t, reason, s.Reason)
	}
}
func tempo16Options(part score.StructureID) musicxml.TempoOptions {
	return musicxml.TempoOptions{Scope: musicxml.TempoScope{Parts: []score.StructureID{part}}, AbsoluteRole: "main"}
}
func tempo16Timeline(t *testing.T, n *musicxml.Notation, o musicxml.TempoOptions) (*musicxml.TempoTimeline, musicxml.TempoTimelineData) {
	t.Helper()
	tl, e := n.SourceTempo(o)
	require.NoError(t, e)
	require.NotNil(t, tl)
	require.True(t, tl.IsSet())
	d, e := tl.Data()
	require.NoError(t, e)
	return tl, d
}
func tempo16Boundary(f musicxml.FormData, measure int, edge string, point *fraction.Fraction) musicxml.FormBoundary {
	return musicxml.FormBoundary{Measure: f.Measures[measure].Node, Edge: edge, Offset: point}
}
func tempo16Point(f musicxml.FormData, measure int, edge string) musicxml.TempoPoint {
	return musicxml.TempoPoint{Boundary: tempo16Boundary(f, measure, edge, nil)}
}
func tempo16Form(t *testing.T, n *musicxml.Notation) musicxml.FormData {
	t.Helper()
	f, e := n.Form(notationID(t, n, "P1"))
	require.NoError(t, e)
	return f
}
func tempo16Seconds(t *testing.T, r musicxml.TempoElapsed, want string, approx bool, places int) {
	t.Helper()
	tempo16Resolved(t, r.Reading)
	require.True(t, r.Value.IsSet())
	assert.True(t, quarterSeconds16(want).Equal(r.Value.MustValue()), "got %v expected %s", r.Value.MustValue(), want)
	a, e := r.Value.Approximate()
	require.NoError(t, e)
	assert.Equal(t, approx, a)
	p, has, e := r.Value.Places()
	require.NoError(t, e)
	assert.Equal(t, approx, has)
	if approx {
		assert.Equal(t, places, p)
		bound, e := r.Value.ErrorBound()
		require.NoError(t, e)
		den := 1
		for range places {
			den *= 10
		}
		assert.True(t, quarterSeconds16(fmt.Sprintf("1/%d", 2*den)).Equal(bound))
	}
}
func tempo16Between(t *testing.T, tl *musicxml.TempoTimeline, a, b musicxml.TempoPoint, want string, approx bool) {
	t.Helper()
	r, e := tl.Between(a, b, 6, rounding.HalfEven)
	require.NoError(t, e)
	tempo16Seconds(t, r, want, approx, 6)
}
func tempo16ComponentNodes(components []musicxml.TempoComponent) []score.StructureID {
	var ids []score.StructureID
	for _, c := range components {
		ids = append(ids, c.Node)
		ids = append(ids, tempo16ComponentNodes(c.Children)...)
	}
	return ids
}
func tempo16Components(components []musicxml.TempoComponent, kind string) []musicxml.TempoComponent {
	var out []musicxml.TempoComponent
	for _, c := range components {
		if c.Kind == kind {
			out = append(out, c)
		}
		out = append(out, tempo16Components(c.Children, kind)...)
	}
	return out
}

// Match every expected field and the exact source path independently of the
// returned tree. Swapping IDs between equal-kind siblings must also fail.
func tempo16RawTree(t *testing.T, n *musicxml.Notation, declaration musicxml.TempoDeclaration, want []musicxml.TempoComponent) {
	t.Helper()
	root, found, e := n.Source(declaration.Node)
	require.NoError(t, e)
	require.True(t, found)
	sources, e := n.Sources()
	require.NoError(t, e)
	var bind func([]musicxml.TempoComponent, []musicxml.SourceStep)
	bind = func(nodes []musicxml.TempoComponent, parent []musicxml.SourceStep) {
		ordinals := map[string]int{}
		for i := range nodes {
			ordinals[nodes[i].Kind]++
			path := append(slices.Clone(parent), musicxml.SourceStep{Element: nodes[i].Kind, Ordinal: ordinals[nodes[i].Kind]})
			matches := 0
			for _, source := range sources {
				if slices.Equal(path, source.Path) {
					nodes[i].Node = source.Node
					matches++
				}
			}
			require.Equal(t, 1, matches, "unique source at %v", path)
			bind(nodes[i].Children, path)
		}
	}
	bind(want, root.Path)
	require.NotNil(t, declaration.Metronome)
	assert.Equal(t, want, declaration.Metronome.Content)
}
func tempo16Projection(t *testing.T, tl *musicxml.TempoTimeline) musicxml.TempoProjection {
	t.Helper()
	p, e := tl.Projection()
	require.NoError(t, e)
	return p
}
func tempo16State(t *testing.T, tl *musicxml.TempoTimeline, p musicxml.TempoPoint) musicxml.TempoState {
	t.Helper()
	s, e := tl.StateAt(p)
	require.NoError(t, e)
	return s
}
func tempo16Current(t *testing.T, s musicxml.TempoState, qpm int) {
	t.Helper()
	tempo16Resolved(t, s.Current.Reading)
	tempo16Fraction(t, s.Current.QPM, qpm, 1)
}
func tempo16ResultValue(t *testing.T, v tempomap.SecondsResult, want string) {
	t.Helper()
	assert.True(t, quarterSeconds16(want).Equal(v.MustValue()))
}
