package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthored18HarmonyGroupsKeepFormsOrderAndMalformedMembers(t *testing.T) {
	t.Parallel()
	r, d := authored18Read(t, onePart(authored18Bar("1", authored18Harmony(
		`<numeral><numeral-root text="V">5</numeral-root><numeral-alter>0.5</numeral-alter><numeral-key><numeral-fifths>-1</numeral-fifths><numeral-mode>major</numeral-mode></numeral-key></numeral><kind text="M">major</kind><inversion text="first">1</inversion>`+
			`<numeral><numeral-root>2</numeral-root></numeral><kind>minor</kind>`+
			`<function font-weight="bold">custom / secondary</function><kind>other</kind><bass><bass-step text="Mi">E</bass-step><bass-separator> / </bass-separator></bass><degree><degree-value text="ninth">9</degree-value><degree-alter>0</degree-alter><degree-type text="added">add</degree-type></degree><degree><degree-value>5</degree-value><degree-alter>-1</degree-alter><degree-type>alter</degree-type></degree>`), authored18Note("n", "1", "1", ""))), false)
	require.Len(t, d.Harmonies, 1)
	h := d.Harmonies[0]
	require.Len(t, h.Groups, 3)
	for i, form := range []string{"numeral", "numeral", "function"} {
		g := h.Groups[i]
		assert.Equal(t, form, g.Form)
		assert.Equal(t, g.Members[0], g.Key)
		tempo16Resolved(t, g.Reading)
		assert.NotZero(t, g.Kind)
		assert.Zero(t, g.Root)
	}
	assert.NotEqual(t, h.Groups[0].Numeral, h.Groups[1].Numeral)
	assert.NotZero(t, h.Groups[0].Inversion)
	assert.Zero(t, h.Groups[1].Inversion)
	assert.NotZero(t, h.Groups[2].Function)
	assert.Zero(t, h.Groups[2].Numeral)
	assert.Len(t, h.Groups[2].Degrees, 2)
	children := authored18Children(t, r.Notation, h.Node, "numeral", "kind", "inversion", "numeral", "kind", "function", "kind", "bass", "degree", "degree")
	assert.Equal(t, children[:3], h.Groups[0].Members)
	assert.Equal(t, children[3:5], h.Groups[1].Members)
	assert.Equal(t, children[5:], h.Groups[2].Members)
	assert.Equal(t, children[0], h.Groups[0].Numeral)
	assert.Equal(t, children[3], h.Groups[1].Numeral)
	assert.Equal(t, children[1], h.Groups[0].Kind)
	assert.Equal(t, children[4], h.Groups[1].Kind)
	assert.Equal(t, children[2], h.Groups[0].Inversion)
	assert.Equal(t, children[5], h.Groups[2].Function)
	assert.Equal(t, children[6], h.Groups[2].Kind)
	assert.Equal(t, children[7], h.Groups[2].Bass)
	assert.Equal(t, children[8:], h.Groups[2].Degrees)
	first := authored18Children(t, r.Notation, h.Groups[0].Numeral, "numeral-root", "numeral-alter", "numeral-key")
	second := authored18Children(t, r.Notation, h.Groups[1].Numeral, "numeral-root")
	authored18Number(t, authored18Field(t, authored18Decl(t, r.Notation, first[0]), "#text"), 5, 1, "count")
	authored18Number(t, authored18Field(t, authored18Decl(t, r.Notation, second[0]), "#text"), 2, 1, "count")
	authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, first[0]), "@text"), "text", "V", "explicit")
	authored18Number(t, authored18Field(t, authored18Decl(t, r.Notation, first[1]), "#text"), 1, 2, "semitones")
	key := authored18Children(t, r.Notation, first[2], "numeral-fifths", "numeral-mode")
	authored18Number(t, authored18Field(t, authored18Decl(t, r.Notation, key[0]), "#text"), -1, 1, "count")
	authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, key[1]), "#text"), "token", "major", "explicit")
	for i, kind := range []string{"major", "minor", "other"} {
		authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, h.Groups[i].Kind), "#text"), "token", kind, "explicit")
	}
	authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, h.Groups[0].Kind), "@text"), "text", "M", "explicit")
	authored18Number(t, authored18Field(t, authored18Decl(t, r.Notation, h.Groups[0].Inversion), "#text"), 1, 1, "count")
	authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, h.Groups[0].Inversion), "@text"), "text", "first", "explicit")
	authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, h.Groups[2].Function), "#text"), "text", "custom / secondary", "explicit")
	bass := authored18Children(t, r.Notation, h.Groups[2].Bass, "bass-separator", "bass-step")
	authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, bass[1]), "#text"), "token", "E", "explicit")
	authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, bass[1]), "@text"), "text", "Mi", "explicit")
	authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, bass[0]), "#text"), "text", " / ", "explicit")
	for i, degree := range h.Groups[2].Degrees {
		ids := authored18Children(t, r.Notation, degree, "degree-value", "degree-alter", "degree-type")
		authored18Number(t, authored18Field(t, authored18Decl(t, r.Notation, ids[0]), "#text"), []int{9, 5}[i], 1, "count")
		authored18Number(t, authored18Field(t, authored18Decl(t, r.Notation, ids[1]), "#text"), []int{0, -1}[i], 1, "semitones")
		authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, ids[2]), "#text"), "token", []string{"add", "alter"}[i], "explicit")
		if i == 0 {
			authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, ids[0]), "@text"), "text", "ninth", "explicit")
			authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, ids[2]), "@text"), "text", "added", "explicit")
		}
	}
	for _, kind := range []string{"none", "custom-kind"} {
		_, d := authored18Read(t, onePart(authored18Bar("1", authored18Harmony(`<root><root-step>C</root-step></root><kind>`+kind+`</kind>`), authored18Note("n", "1", "1", ""))), false)
		f := authored18Field(t, authored18Only(t, d, "kind"), "#text")
		require.NotNil(t, f.Raw)
		assert.Equal(t, kind, f.Raw.Text)
		if kind == "none" {
			authored18Text(t, f, "token", "none", "explicit")
		} else {
			assert.Nil(t, f.Value)
			assert.Equal(t, "authored-token-unknown", f.Reading.Reason)
		}
	}
	_, malformed := authored18Read(t, onePart(authored18Bar("1", authored18Harmony(`<inversion>1</inversion><root><root-step>C</root-step></root><kind>major</kind>`), authored18Note("n", "1", "1", ""))), false)
	require.Len(t, malformed.Harmonies, 1)
	gs := malformed.Harmonies[0].Groups
	require.Len(t, gs, 2)
	assert.Empty(t, gs[0].Form)
	assert.Len(t, gs[0].Members, 1)
	assert.Equal(t, "authored-shape-invalid", gs[0].Reading.Reason)
	assert.Equal(t, "root", gs[1].Form)
	tempo16Resolved(t, gs[1].Reading)
}

func TestAuthored18HarmonyFrameOffsetAndCompareCompatibility(t *testing.T) {
	t.Parallel()
	frame := `<frame><frame-strings>6</frame-strings><frame-frets>4</frame-frets><frame-note><string>1</string><fret>0</fret></frame-note></frame>`
	mark := chordMark(` id="authored" type="alternate" print-object="no"`, cRoot, "major", eBass, frame, `<offset>2</offset>`)
	f := chordSymbolControl(mark)
	r, d := authored18Read(t, f, false)
	require.Len(t, d.Harmonies, 1)
	h := d.Harmonies[0]
	assert.Equal(t, notationID(t, r.Notation, "authored"), h.Node)
	assert.NotZero(t, h.Frame)
	fd, err := r.Notation.Frame(h.Frame)
	require.NoError(t, err)
	assert.Equal(t, h.Frame, fd.Node)
	decl := authored18Decl(t, r.Notation, h.Node)
	require.NotNil(t, decl.Position.Source)
	require.NotNil(t, decl.Position.Boundary)
	tempo16Fraction(t, decl.Position.Boundary.Offset, 1, 4)
	assert.True(t, decl.Position.Source.Offset.Equal(fraction.MustNew(0, 1)))
	assert.Len(t, decl.Offsets, 1)
	assert.Contains(t, authored18Decl(t, r.Notation, h.Frame).Existing, "Frame")
	comparison := compareChordMark(t, r, firstChordMarkID())
	assert.Equal(t, musicxml.HarmonyExact, comparison.Status)
	assertChordSymbol(t, comparison, "C/E")
	different := importChordDocument(t, chordSymbolControl(chordMark("", cRoot, "minor", eBass, `<offset>2</offset>`)))
	assert.Equal(t, musicxml.HarmonyDifferent, compareChordMark(t, different, firstChordMarkID()).Status)
	// Identical signs are independent occurrences at one position.
	_, duplicates := authored18Read(t, chordSymbolControl(mark, chordMark(` type="alternate"`, cRoot, "major", eBass, `<offset>2</offset>`)), false)
	require.Len(t, duplicates.Harmonies, 2)
	assert.NotEqual(t, duplicates.Harmonies[0].Node, duplicates.Harmonies[1].Node)
}

func TestAuthored18BassTargetsDurationAndSingleLineRelation(t *testing.T) {
	t.Parallel()
	f := onePart(authored18Bar("1",
		`<figured-bass><figure><prefix>flat</prefix><figure-number>7</figure-number><suffix>slash</suffix><extend type="start"/></figure><duration>2</duration></figured-bass>`,
		authored18Note("a", "1", "1", ""),
		`<figured-bass><figure><extend type="stop"/></figure></figured-bass>`,
		authored18Note("b", "1", "1", "")))
	r, d := authored18Read(t, f, false)
	require.Len(t, d.Basses, 2)
	a, b := d.Basses[0], d.Basses[1]
	rootChildren := authored18Children(t, r.Notation, a.Node, "figure", "duration")
	assert.Equal(t, []score.StructureID{rootChildren[0]}, a.Figures)
	assert.Equal(t, rootChildren[1], a.DurationNode)
	figure := authored18Children(t, r.Notation, a.Figures[0], "prefix", "figure-number", "suffix", "extend")
	for i, want := range []string{"flat", "7", "slash"} {
		authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, figure[i]), "#text"), "text", want, "explicit")
	}
	assert.Equal(t, notationID(t, r.Notation, "a"), a.Target)
	assert.Equal(t, notationID(t, r.Notation, "b"), b.Target)
	tempo16Resolved(t, a.TargetReading)
	tempo16Resolved(t, b.TargetReading)
	require.NotNil(t, a.TargetOccurrence)
	assert.Equal(t, a.Target, a.TargetOccurrence.Node)
	tempo16Fraction(t, a.Duration, 1, 8)
	assert.NotZero(t, a.DurationNode)
	assert.Nil(t, b.Duration)
	perf17Status(t, b.DurationReading, score.ResolutionMissing, "authored-field-absent")
	stop := authored18Child(t, r.Notation, b.Figures[0], "extend", 0)
	assert.Len(t, authored18Decl(t, r.Notation, b.Figures[0]).Children, 1, "stop row must not copy figure-number")
	links := authored18Links(d, "figure-extend")
	require.Len(t, links, 1)
	tempo16Resolved(t, links[0].Reading)
	assert.Equal(t, stop, links[0].Stop)
	assert.Equal(t, links[0].Markers, links[0].Members)
	require.NotNil(t, links[0].Scope)
	assert.NotZero(t, links[0].Scope.Voice)
	assert.Zero(t, links[0].Scope.Staff)
	assert.Equal(t, a.TargetOccurrence.Voice.Target, links[0].Scope.Voice)
}

func TestAuthored18BassNextOrdinaryNoteUsesOwnDivisions(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("4"), timeSig("4", "4")), authored18Note("previous", "1", "1", ""),
		`<figured-bass><figure><figure-number>6</figure-number></figure><figure><figure-number>4</figure-number></figure><duration>2</duration></figured-bass>`,
		authored18Note("grace", "1", "1", "").asGrace(`<grace/>`),
		authored18Note("chord", "1", "1", "").withChord(),
		attributes(divisions("8")),
		authored18Note("target", "1", "1", "")))
	r, d := authored18Read(t, f, false)
	require.Len(t, d.Basses, 1)
	b := d.Basses[0]
	assert.Equal(t, notationID(t, r.Notation, "target"), b.Target)
	tempo16Fraction(t, b.Duration, 1, 8)
	assert.Len(t, b.Figures, 2)
	for i, want := range []string{"6", "4"} {
		id := authored18Child(t, r.Notation, b.Figures[i], "figure-number", 0)
		authored18Text(t, authored18Field(t, authored18Decl(t, r.Notation, id), "#text"), "text", want, "explicit")
	}
	root := authored18Decl(t, r.Notation, b.Node)
	require.NotNil(t, root.Position.Source)
	assert.True(t, root.Position.Source.Offset.Equal(fraction.MustNew(1, 4)))
	require.NotNil(t, root.Position.Boundary)
	assert.True(t, root.Position.Boundary.Offset.Equal(fraction.MustNew(1, 4)))
}

func TestAuthored18BassMissingTargetAndUnknownTime(t *testing.T) {
	t.Parallel()
	f := onePart(authored18Bar("1", authored18Note("previous", "1", "1", ""), `<figured-bass><figure><figure-number>7</figure-number></figure></figured-bass>`), authored18Bar("2", authored18Note("next-measure", "1", "1", "")))
	r, d := authored18Read(t, f, false)
	require.Len(t, d.Basses, 1)
	b := d.Basses[0]
	assert.Zero(t, b.Target)
	assert.Nil(t, b.TargetOccurrence)
	perf17Status(t, b.TargetReading, score.ResolutionMissing, "authored-bass-target-missing")
	assert.Nil(t, authored18Decl(t, r.Notation, b.Node).Position.Boundary)
	// The bass duration uses its own divisions context. Its following note
	// has valid divisions and remains a known target at a known position.
	unknown := onePart(meas("1", attributes(timeSig("4", "4")), `<figured-bass><figure><figure-number>7</figure-number></figure><duration>4</duration></figured-bass>`, attributes(divisions("4")), authored18Note("target", "1", "1", "")))
	ru, du := authored18Read(t, unknown, false)
	require.Len(t, du.Basses, 1)
	u := du.Basses[0]
	assert.Equal(t, notationID(t, ru.Notation, "target"), u.Target)
	tempo16Resolved(t, u.TargetReading)
	require.NotNil(t, u.TargetOccurrence)
	assert.Nil(t, u.Duration)
	assert.NotZero(t, u.DurationNode)
	perf17Status(t, u.DurationReading, score.ResolutionUnavailable, "form-time-unavailable")
	assert.Equal(t, []score.StructureID{u.DurationNode}, u.DurationReading.Related)
	duration := authored18Field(t, authored18Decl(t, ru.Notation, u.DurationNode), "#text")
	assert.Equal(t, &musicxml.AuthoredScalar{Kind: "decimal", Decimal: 4}, duration.Raw)
	authored18Number(t, duration, 4, 1, "divisions")
	position := authored18Decl(t, ru.Notation, u.Node).Position
	require.NotNil(t, position.Boundary)
	tempo16Fraction(t, position.Boundary.Offset, 0, 1)
	tempo16Resolved(t, position.Reading)
}

func TestAuthored18BassMultipleRowsAndChangingVoiceDoNotPair(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, middle, voice string }{
		{"multi row", `<figure><figure-number>6</figure-number><extend type="continue"/></figure><figure><figure-number>4</figure-number><extend type="continue"/></figure>`, "1"},
		{"changed target voice", `<figure><extend type="continue"/></figure>`, "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, d := authored18Read(t, onePart(authored18Bar("1", `<figured-bass><figure><extend type="start"/></figure></figured-bass>`, authored18Note("a", "1", "1", ""), `<figured-bass>`+tc.middle+`</figured-bass>`, authored18Note("b", tc.voice, "1", ""), `<figured-bass><figure><extend type="stop"/></figure></figured-bass>`, authored18Note("c", "1", "1", ""))), false)
			ls := authored18Links(d, "figure-extend")
			require.NotEmpty(t, ls)
			for _, l := range ls {
				assert.NotEqual(t, score.ResolutionResolved, l.Reading.Resolution)
			}
			if tc.name == "multi row" {
				found := false
				for _, l := range ls {
					if l.Reading.Reason == "authored-figure-profile-unavailable" {
						found = true
						assert.Len(t, l.Markers, 2)
						require.NotNil(t, l.Scope)
					}
				}
				assert.True(t, found)
			}
		})
	}
}

func TestAuthored18FigureCrossStaffAndCompetingStartsRecover(t *testing.T) {
	t.Parallel()
	for _, competing := range []bool{false, true} {
		t.Run(map[bool]string{false: "cross staff", true: "competing start and recovery"}[competing], func(t *testing.T) {
			t.Parallel()
			figure := func(typ string) string {
				return `<figured-bass><figure><extend type="` + typ + `"/></figure></figured-bass>`
			}
			var items []any
			items = append(items, attributes(`<staves>2</staves>`), figure("start"))
			if competing {
				items = append(items, figure("start"))
			}
			items = append(items, authored18Note("a", "1", "1", ""), figure("stop"), authored18Note("b", "1", "2", ""))
			if competing {
				items = append(items, figure("start"), authored18Note("c", "1", "1", ""), figure("stop"), authored18Note("d", "1", "2", ""))
			}
			r, d := authored18Read(t, onePart(authored18Bar("1", items...)), false)
			ls := authored18Links(d, "figure-extend")
			markers := authored18Kinds(d, "extend")
			if competing {
				require.Len(t, ls, 2)
				require.Len(t, markers, 5)
				assert.Equal(t, []score.StructureID{markers[0].Node, markers[1].Node, markers[2].Node}, ls[0].Markers)
				perf17Status(t, ls[0].Reading, score.ResolutionAmbiguous, "authored-link-ambiguous")
				assert.Zero(t, ls[0].Start)
				assert.Zero(t, ls[0].Stop)
				assert.Equal(t, []score.StructureID{markers[3].Node, markers[4].Node}, ls[1].Markers)
				tempo16Resolved(t, ls[1].Reading)
			} else {
				require.Len(t, ls, 1)
				require.Len(t, markers, 2)
				assert.Equal(t, []score.StructureID{markers[0].Node, markers[1].Node}, ls[0].Markers)
				tempo16Resolved(t, ls[0].Reading)
				require.Len(t, d.Basses, 2)
				assert.NotEqual(t, d.Basses[0].TargetOccurrence.Staff.Target, d.Basses[1].TargetOccurrence.Staff.Target)
			}
			for _, l := range ls {
				require.NotNil(t, l.Scope)
				assert.Equal(t, &score.StructureScope{Part: notationID(t, r.Notation, "P1"), Voice: d.Basses[0].TargetOccurrence.Voice.Target}, l.Scope)
				assert.Equal(t, l.Markers, l.Members)
				assert.Empty(t, l.CandidateKeys)
			}
		})
	}
}

func TestAuthored18MultiRowFigureBlocksOnlyItsCompatibleSingleLine(t *testing.T) {
	t.Parallel()
	f := onePart(authored18Bar("1",
		`<figured-bass><figure><extend type="start"/></figure></figured-bass>`, authored18Note("a", "1", "1", ""),
		`<figured-bass><figure><figure-number>6</figure-number><extend type="continue"/></figure><figure><figure-number>4</figure-number><extend type="continue"/></figure></figured-bass>`, authored18Note("b", "1", "1", ""),
		`<figured-bass><figure><extend type="stop"/></figure></figured-bass>`, authored18Note("c", "1", "1", "")))
	r, d := authored18Read(t, f, false)
	ls := authored18Links(d, "figure-extend")
	require.Len(t, ls, 2)
	markers := authored18Kinds(d, "extend")
	require.Len(t, markers, 4)
	assert.Equal(t, []score.StructureID{markers[0].Node, markers[3].Node}, ls[0].Markers)
	assert.Equal(t, []score.StructureID{markers[1].Node, markers[2].Node}, ls[1].Markers)
	assert.Equal(t, []score.StructureID{ls[1].Key}, ls[0].CandidateKeys)
	for _, l := range ls {
		perf17Status(t, l.Reading, score.ResolutionUnavailable, "authored-figure-profile-unavailable")
		assert.Equal(t, l.Markers, l.Members)
		require.NotNil(t, l.Scope)
		assert.Equal(t, &score.StructureScope{Part: notationID(t, r.Notation, "P1"), Voice: d.Basses[0].TargetOccurrence.Voice.Target}, l.Scope)
	}
}
