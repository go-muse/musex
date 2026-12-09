package musicxml_test

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func authored18Error(t *testing.T, err error, field string, node score.StructureID, visit uint64) {
	t.Helper()
	require.ErrorIs(t, err, musicxml.ErrAuthored)
	ae, ok := errors.AsType[*musicxml.AuthoredError](err)
	require.True(t, ok)
	require.NotNil(t, ae)
	assert.Equal(t, field, ae.Field)
	assert.Equal(t, node, ae.Node)
	assert.Equal(t, visit, ae.Visit)
}

// C18-31: receiver failure precedes argument validation; each failed query
// returns its zero DTO, and an empty successful list means absence.
func TestAuthored18QueryErrorsAndEmptyLayers(t *testing.T) {
	t.Parallel()
	var nilNotation *musicxml.Notation
	for _, n := range []*musicxml.Notation{nilNotation, {}} {
		d, err := n.AuthoredNotation(777)
		authored18Error(t, err, "notation", 0, 0)
		assert.Equal(t, musicxml.AuthoredNotationData{}, d)
		decl, err := n.AuthoredDeclaration(777)
		authored18Error(t, err, "notation", 0, 0)
		assert.Equal(t, musicxml.AuthoredDeclaration{}, decl)
		h, err := n.AuthoredHarmony(777)
		authored18Error(t, err, "notation", 0, 0)
		assert.Equal(t, musicxml.AuthoredHarmonyData{}, h)
		l, err := n.AuthoredLyric(777)
		authored18Error(t, err, "notation", 0, 0)
		assert.Equal(t, musicxml.AuthoredLyricData{}, l)
		b, err := n.AuthoredBass(777)
		authored18Error(t, err, "notation", 0, 0)
		assert.Equal(t, musicxml.AuthoredBassData{}, b)
	}
	r, all := authored18Read(t, onePart(authored18Bar("1", authored18Note("n", "1", "1", ""))), false)
	assert.Empty(t, all.Declarations)
	assert.Empty(t, all.Roots)
	assert.Empty(t, all.Links)
	part := notationID(t, r.Notation, "P1")
	d, err := r.Notation.AuthoredNotation(part)
	require.NoError(t, err)
	assert.Equal(t, part, d.Part)
	assert.Empty(t, d.Declarations)
	for _, id := range []score.StructureID{0, notationID(t, r.Notation, "n"), ^score.StructureID(0)} {
		if id != 0 {
			v, e := r.Notation.AuthoredNotation(id)
			authored18Error(t, e, "part", id, 0)
			assert.Equal(t, musicxml.AuthoredNotationData{}, v)
		}
		v, e := r.Notation.AuthoredDeclaration(id)
		authored18Error(t, e, "declaration", id, 0)
		assert.Equal(t, musicxml.AuthoredDeclaration{}, v)
		h, e := r.Notation.AuthoredHarmony(id)
		authored18Error(t, e, "harmony", id, 0)
		assert.Equal(t, musicxml.AuthoredHarmonyData{}, h)
		l, e := r.Notation.AuthoredLyric(id)
		authored18Error(t, e, "lyric", id, 0)
		assert.Equal(t, musicxml.AuthoredLyricData{}, l)
		b, e := r.Notation.AuthoredBass(id)
		authored18Error(t, e, "figured-bass", id, 0)
		assert.Equal(t, musicxml.AuthoredBassData{}, b)
	}
	var nilPerformance *musicxml.Performance
	for _, p := range []*musicxml.Performance{nilPerformance, {}} {
		v, e := p.AuthoredForVisit(999)
		authored18Error(t, e, "performance", 0, 0)
		assert.Equal(t, musicxml.AuthoredVisit{}, v)
	}
	p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	for _, visit := range []uint64{0, ^uint64(0)} {
		v, e := p.AuthoredForVisit(visit)
		authored18Error(t, e, "visit", 0, visit)
		assert.Equal(t, musicxml.AuthoredVisit{}, v)
	}
	visit := form15Local(t, pd).Notes[0]
	v, err := p.AuthoredForVisit(visit.ID)
	require.NoError(t, err)
	assert.Equal(t, visit.Note, v.Note)
	assert.Equal(t, visit.Step, v.Step)
	assert.Empty(t, v.Applications)
	var typedNil *musicxml.AuthoredError
	assert.NotPanics(t, func() { _ = typedNil.Error() })
	assert.ErrorIs(t, typedNil.Unwrap(), musicxml.ErrAuthored)
}

func authored18RichFixture() xdoc {
	return onePart(authored18Bar("1",
		`<harmony id="h"><root><root-step>C</root-step></root><kind>major</kind><offset>0</offset></harmony>`,
		`<figured-bass><figure><figure-number>7</figure-number><extend type="start"/></figure><duration>2</duration></figured-bass>`,
		authored18Note("a", "1", "1", authored18Lyric(` number="01" name="verse" time-only="2"`, `<syllabic>begin</syllabic><text xml:lang="en">A</text><extend type="start"/>`)),
		`<figured-bass><figure><extend type="stop"/></figure></figured-bass>`,
		authored18Note("b", "1", "1", authored18Lyric(` number="01" name="verse"`, `<syllabic>end</syllabic><text>B</text><extend type="stop"/><footnote>note</footnote><level>ed</level>`)),
		authored18Direction(`<words dir="rtl">x</words><words>y</words>`)))
}

// C18-1/2/30: full source identity, detached DTOs and equality are independent
// of clock projection. Reflection touches only caller-owned public DTOs.
func TestAuthored18IdentityOwnershipEqualityAndConcurrentReads(t *testing.T) {
	t.Parallel()
	f := authored18RichFixture()
	doc := decodeText(t, f.partwise())
	pristine := decodeText(t, f.partwise())
	r, err := musicxml.Import(doc)
	require.NoError(t, err)
	assert.Equal(t, pristine, doc, "import does not change caller-owned MusicXML")
	n := r.Notation
	assert.Nil(t, r.Score)
	assert.False(t, r.TempoMap.IsSet())
	d, err := n.AuthoredNotation(0)
	require.NoError(t, err)
	require.NotEmpty(t, d.Declarations)
	require.Len(t, d.Lyrics, 2)
	require.Len(t, d.Harmonies, 1)
	require.Len(t, d.Basses, 2)
	authored18Identity(t, n, d)
	wrongHarmony, queryErr := n.AuthoredHarmony(d.Lyrics[0].Node)
	authored18Error(t, queryErr, "harmony", d.Lyrics[0].Node, 0)
	assert.Equal(t, musicxml.AuthoredHarmonyData{}, wrongHarmony)
	wrongLyric, queryErr := n.AuthoredLyric(d.Basses[0].Node)
	authored18Error(t, queryErr, "lyric", d.Basses[0].Node, 0)
	assert.Equal(t, musicxml.AuthoredLyricData{}, wrongLyric)
	wrongBass, queryErr := n.AuthoredBass(d.Harmonies[0].Node)
	authored18Error(t, queryErr, "figured-bass", d.Harmonies[0].Node, 0)
	assert.Equal(t, musicxml.AuthoredBassData{}, wrongBass)
	noReport, err := musicxml.Import(decodeText(t, f.partwise()), musicxml.WithReport(false))
	require.NoError(t, err)
	timed, err := musicxml.Import(decodeText(t, f.partwise()), musicxml.WithInitialTempo(quarterTempo(120)))
	require.NoError(t, err)
	assert.True(t, n.Equal(noReport.Notation))
	assert.True(t, n.Equal(timed.Notation))
	for _, note := range []string{"a", "b"} {
		l := authored18LyricFor(t, n, d, note, 0)
		got, e := n.AuthoredLyric(l.Node)
		require.NoError(t, e)
		assert.Equal(t, l, got)
	}
	for _, h := range d.Harmonies {
		got, e := n.AuthoredHarmony(h.Node)
		require.NoError(t, e)
		assert.Equal(t, h, got)
	}
	for _, b := range d.Basses {
		got, e := n.AuthoredBass(b.Node)
		require.NoError(t, e)
		assert.Equal(t, b, got)
	}
	copyDTO, err := n.AuthoredNotation(0)
	require.NoError(t, err)
	mutateNotationDTO(reflect.ValueOf(&copyDTO))
	for _, decl := range d.Declarations {
		v := authored18Decl(t, n, decl.Node)
		mutateNotationDTO(reflect.ValueOf(&v))
	}
	for _, lyric := range d.Lyrics {
		v, e := n.AuthoredLyric(lyric.Node)
		require.NoError(t, e)
		mutateNotationDTO(reflect.ValueOf(&v))
	}
	for _, bass := range d.Basses {
		v, e := n.AuthoredBass(bass.Node)
		require.NoError(t, e)
		mutateNotationDTO(reflect.ValueOf(&v))
	}
	for _, harmony := range d.Harmonies {
		v, e := n.AuthoredHarmony(harmony.Node)
		require.NoError(t, e)
		mutateNotationDTO(reflect.ValueOf(&v))
	}
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	assert.Equal(t, pristine, doc, "all public queries leave the input unchanged")
	// Mutate reachable strings, attributes and numeric values first; removing
	// only the outer slice would miss aliases to the still-live descendants.
	mutateNotationDTO(reflect.ValueOf(doc))
	assert.NotEqual(t, pristine, doc)
	got, err := n.AuthoredNotation(0)
	require.NoError(t, err)
	assert.Equal(t, d, got)
	require.NotEmpty(t, pw.Part)
	require.NotEmpty(t, pw.Part[0].Measure)
	pw.Part[0].Measure[0].Content = nil
	pw.Part = nil
	got, err = n.AuthoredNotation(0)
	require.NoError(t, err)
	assert.Equal(t, d, got)
	nCopy := *n
	got, err = nCopy.AuthoredNotation(0)
	require.NoError(t, err)
	assert.Equal(t, d, got)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			got, e := n.AuthoredNotation(0)
			assert.NoError(t, e)
			assert.Equal(t, d, got)
			for _, lyric := range d.Lyrics {
				v, e := n.AuthoredLyric(lyric.Node)
				assert.NoError(t, e)
				assert.Equal(t, lyric, v)
			}
		})
	}
	wg.Wait()
	different := f
	different.parts = append([]xpart(nil), f.parts...)
	different.parts[0].measures = []xmeasure{authored18Bar("1", authored18Note("a", "1", "1", authored18Lyric(` number="01" name="verse"`, `<text>different</text>`)))}
	b, _ := authored18Read(t, different, false)
	assert.False(t, n.Equal(b.Notation))
}

func TestAuthored18EqualityIncludesOnlyChangedAuthoredValueAndPresence(t *testing.T) {
	t.Parallel()
	base := onePart(authored18Bar("1", authored18Note("n", "1", "1", `<lyric><text>A</text></lyric>`)))
	importText := func(text string) (*musicxml.Notation, *musicxml.Performance, musicxml.PerformanceData) {
		r, err := musicxml.ImportXML(strings.NewReader(text))
		require.NoError(t, err)
		p, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
		return r.Notation, p, pd
	}
	a, pa, route := importText(base.partwise())
	identical, pi, same := importText(base.partwise())
	assert.True(t, a.Equal(identical))
	assert.True(t, identical.Equal(a))
	assert.True(t, pa.Equal(pi))
	assert.True(t, pi.Equal(pa))
	assert.Equal(t, route, same)
	for _, text := range []string{
		strings.Replace(base.partwise(), `<text>A</text>`, `<text>B</text>`, 1),
		strings.Replace(base.partwise(), `<lyric>`, `<lyric print-object="yes">`, 1),
	} {
		b, pb, otherRoute := importText(text)
		assert.Equal(t, route, otherRoute, "only the source authored value/presence changed")
		assert.False(t, a.Equal(b))
		assert.False(t, b.Equal(a))
		assert.False(t, pa.Equal(pb), "same route does not erase source text or explicit presence")
		assert.False(t, pb.Equal(pa))
	}
}

func TestAuthored18GlobalDeclarationsAndExactPartFilter(t *testing.T) {
	t.Parallel()
	partBar := func(note string) xmeasure {
		return authored18Bar("1", authored18BasicHarmony(""),
			`<figured-bass><figure><figure-number>7</figure-number></figure></figured-bass>`,
			authored18Direction(`<words>same</words>`),
			authored18Note(note, "1", "1", `<lyric number="1"><syllabic>single</syllabic><text>la</text><level>ed</level></lyric>`).withNotations(`<other-notation type="single">custom</other-notation>`))
	}
	f := twoParts([]xmeasure{partBar("a")}, []xmeasure{partBar("b")})
	f.partList = `<part-group type="start" number="1"><footnote>group</footnote><level>ed</level></part-group>` + scorePart("P1", "One") + scorePart("P2", "Two") + `<part-group type="stop" number="1"/>`
	xml := authored18Header(f, `<defaults><lyric-language number="1" xml:lang="fr"/></defaults>`)
	r, err := musicxml.Import(decodeText(t, xml))
	require.NoError(t, err)
	d, err := r.Notation.AuthoredNotation(0)
	require.NoError(t, err)
	authored18Identity(t, r.Notation, d)
	ld := authored18Only(t, d, "lyric-language")
	assert.Zero(t, ld.Part)
	assert.Zero(t, ld.Note)
	assert.Nil(t, ld.Occurrence.Point)
	assert.Nil(t, ld.Position.Source)
	assert.Nil(t, ld.Position.Boundary)
	perf17Status(t, ld.Position.Reading, score.ResolutionUnavailable, "authored-position-inapplicable")
	structure := notationStructure(t, r.Notation)
	for i, partName := range []string{"P1", "P2"} {
		part := notationID(t, r.Notation, partName)
		pd, e := r.Notation.AuthoredNotation(part)
		require.NoError(t, e)
		assert.Equal(t, part, pd.Part)
		// Expected IDs come from the independent source table, not a filtered
		// copy of the authored result that could already be missing a family.
		var ids []score.StructureID
		for _, kind := range []string{"harmony", "root", "root-step", "kind", "figured-bass", "figure", "figure-number", "words", "other-notation", "lyric", "syllabic", "text", "level"} {
			var matches []score.StructureID
			for _, src := range notationSources(t, r.Notation, kind) {
				if notationOccurrence(t, structure, src.Node).Part == part {
					matches = append(matches, src.Node)
				}
			}
			require.Len(t, matches, 1, "%s/%s", partName, kind)
			ids = append(ids, matches[0])
		}
		var gotIDs []score.StructureID
		for _, decl := range pd.Declarations {
			gotIDs = append(gotIDs, decl.Node)
			assert.Equal(t, part, decl.Part)
			assert.NotEqual(t, ld.Node, decl.Node)
		}
		assert.Equal(t, ids, gotIDs)
		assert.Equal(t, []score.StructureID{ids[0], ids[4], ids[7], ids[8], ids[9]}, pd.Roots)
		require.Len(t, pd.Harmonies, 1)
		assert.Equal(t, ids[0], pd.Harmonies[0].Node)
		require.Len(t, pd.Basses, 1)
		assert.Equal(t, ids[4], pd.Basses[0].Node)
		assert.Equal(t, notationID(t, r.Notation, []string{"a", "b"}[i]), pd.Basses[0].Target)
		require.Len(t, pd.Lyrics, 1)
		assert.Equal(t, ids[9], pd.Lyrics[0].Node)
		var keys []score.StructureID
		var kinds []string
		for _, l := range pd.Links {
			keys = append(keys, l.Key)
			kinds = append(kinds, l.Kind)
			assert.Equal(t, part, l.Part)
		}
		assert.Equal(t, []score.StructureID{ids[8], ids[10], ids[12]}, keys)
		assert.Equal(t, []string{"other-notation", "lyric-word", "editorial-level"}, kinds)
		language := authored18Field(t, authored18Decl(t, r.Notation, ids[11]), "@xml:lang")
		authored18Text(t, language, "text", "fr", "lyric-language")
		assert.Equal(t, []musicxml.AuthoredEvidence{{Node: ld.Node, Field: "@xml:lang"}}, language.From)
		assert.Equal(t, ld, authored18Decl(t, r.Notation, language.From[0].Node))
	}
	levels := authored18Links(d, "editorial-level")
	require.Len(t, levels, 3)
	assert.Zero(t, levels[0].Part)
	assert.Nil(t, levels[0].Scope)
	tempo16Resolved(t, levels[0].Reading)
}
