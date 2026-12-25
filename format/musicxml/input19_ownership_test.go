package musicxml_test

import (
	"math"
	"math/big"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInput19UnsetAndInputValidation(t *testing.T) {
	t.Parallel()
	var nilInput *musicxml.Input
	a, b := new(musicxml.Input), new(musicxml.Input)
	assert.True(t, nilInput.Equal(nil))
	assert.False(t, nilInput.Equal(a))
	assert.False(t, a.Equal(nil))
	assert.True(t, a.Equal(b))
	for _, in := range []*musicxml.Input{nilInput, a} {
		assert.False(t, in.IsSet())
		assert.Empty(t, in.Kind())
		assert.Empty(t, in.Root())
		assert.Empty(t, in.Entry())
		assert.Nil(t, in.Document())
		assert.Nil(t, in.RootFiles())
		assert.Nil(t, in.Resources())
		assert.Nil(t, in.Fields())
		assert.Nil(t, in.Links())
		assert.Nil(t, in.Fidelity())
		assert.Equal(t, musicxml.InputChecks{}, in.Checks())
		f, ok := in.Field(musicxml.InputAddress{Path: "/unknown", Node: 99})
		assert.False(t, ok)
		assert.Equal(t, musicxml.InputField{}, f)
	}
	for _, doc := range []mx.Document{nil, (*mx.OpusDocument)(nil)} {
		r, err := musicxml.Import(doc)
		assert.ErrorIs(t, err, musicxml.ErrNoDocument)
		assert.Nil(t, r)
	}
	r := input19XML(t, `<opus/>`)
	for _, address := range []musicxml.InputAddress{{}, {Path: "/unknown"}, {Path: "/opus/@version", Entry: "other.xml"}} {
		f, ok := r.Input.Field(address)
		assert.False(t, ok)
		assert.Equal(t, musicxml.InputField{}, f)
	}
	x := *r.Input
	assert.True(t, x.Equal(r.Input))
	assert.True(t, x.IsSet())
}

func TestInput19DeepOwnershipAcrossAllGetters(t *testing.T) {
	t.Parallel()
	text := onePart(materialBar(c4("4", "quarter").withAttrs(` id="a" attack="0"`).withAlter("0"))).partwise()
	r := input19XML(t, text)
	control := input19XML(t, text)
	assert.True(t, r.Input.Equal(control.Input), "IDs from independent runs must normalize")
	n := r.Notation
	note := notationID(t, n, "a")
	before, err := n.NotePerformanceTime(note)
	require.NoError(t, err)
	getters := []struct {
		name string
		get  func() any
	}{
		{"document", func() any { return r.Input.Document() }},
		{"fields", func() any { return r.Input.Fields() }},
		{"checks", func() any { v := r.Input.Checks(); return &v }},
		{"fidelity", func() any { return r.Input.Fidelity() }},
		{"lookup", func() any { v := input19Field(t, r.Input, "", "/score-partwise/part/measure/note/duration"); return &v }},
	}
	for _, tc := range getters {
		t.Run(tc.name, func(t *testing.T) {
			value := tc.get()
			assert.Positive(t, input19Damage(reflect.ValueOf(value)), "exercise populated nested payload")
			assert.True(t, r.Input.Equal(control.Input), "mutating %s leaked into immutable snapshot", tc.name)
			got, e := n.NotePerformanceTime(note)
			require.NoError(t, e)
			assert.Equal(t, before, got)
		})
	}
	// Retain the immutable notation while caller replaces unrelated Result data.
	r.Input = nil
	r.Parts = nil
	r.Score = nil
	r.Report = nil
	got, err := n.NotePerformanceTime(note)
	require.NoError(t, err)
	assert.Equal(t, before, got)
	assert.True(t, n.Equal(control.Notation))
}

func TestInput19ModelOwnershipSharedPointersAndRawValues(t *testing.T) {
	t.Parallel()
	doc := &mx.OpusDocument{Title: new("Original")}
	shared := &mx.OpusScore{Href: "child.xml#f", Title: new("Score")}
	doc.Content = mx.OpusDocumentContents{{Score: shared}, {Score: shared}}
	r, err := musicxml.Import(doc)
	require.NoError(t, err)
	control, err := musicxml.Import(doc)
	require.NoError(t, err)
	*doc.Title = "Caller"
	shared.Href = "other.xml"
	*shared.Title = "Caller"
	assert.True(t, r.Input.Equal(control.Input))
	copyDoc, ok := mx.AsOpusDocument(r.Input.Document())
	require.True(t, ok)
	require.Len(t, copyDoc.Content, 2)
	assert.NotSame(t, copyDoc.Content[0].Score, copyDoc.Content[1].Score)
	copyDoc.Content[0].Score.Href = "edit"
	assert.Equal(t, "child.xml#f", copyDoc.Content[1].Score.Href)
	assert.True(t, r.Input.Equal(control.Input))
	links := r.Input.Links()
	require.Len(t, links, 2)
	assert.NotEqual(t, links[0].Address, links[1].Address)
	assert.Positive(t, input19Damage(reflect.ValueOf(links)))
	assert.True(t, r.Input.Equal(control.Input))
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.MaxFloat64} {
		f := onePart(materialBar(c4("", "eighth").asGrace(`<grace/>`).withAttrs(` id="g"`), c4("4", "quarter")))
		d := decodeText(t, f.partwise())
		pw, _ := mx.AsScorePartwise(d)
		pw.Part[0].Measure[0].Content[1].Note.Duration = new(mx.PositiveDivisions(v))
		r, err := musicxml.Import(d)
		require.NoError(t, err)
		field := input19Field(t, r.Input, "", "/score-partwise/part/measure/note/duration")
		assert.Equal(t, musicxml.OriginModel, field.Origin)
		assert.Nil(t, field.Lexical)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			assert.Nil(t, field.Number)
			assert.Equal(t, "non-finite-model", field.Reason)
			require.NotNil(t, field.Text)
			assert.Equal(t, field.Text, field.EffectiveText)
			want := "NaN"
			if math.IsInf(v, 1) {
				want = "+Inf"
			}
			if math.IsInf(v, -1) {
				want = "-Inf"
			}
			assert.Equal(t, want, *field.Text)
		} else {
			require.NotNil(t, field.Number)
			assert.False(t, field.Number.Exact.IsValid())
			assert.Equal(t, "model-number-range", field.Reason)
		}
	}
	// Finite current model values use their shortest decimal, without inventing
	// XML lexical evidence, while NaNs normalize independently of their bits.
	makeRaw := func(v float64) *musicxml.Result {
		d := decodeText(t, onePart(materialBar(c4("", "eighth").asGrace(`<grace/>`))).partwise())
		pw, _ := mx.AsScorePartwise(d)
		pw.Part[0].Measure[0].Content[1].Note.Duration = new(mx.PositiveDivisions(v))
		r, e := musicxml.Import(d)
		require.NoError(t, e)
		return r
	}
	assert.True(t, makeRaw(math.Float64frombits(0x7ff8000000000001)).Input.Equal(makeRaw(math.Float64frombits(0x7ff8000000000042)).Input))
	assert.True(t, makeRaw(math.Inf(1)).Input.Equal(makeRaw(math.Inf(1)).Input))
	assert.False(t, makeRaw(math.Inf(1)).Input.Equal(makeRaw(math.Inf(-1)).Input))
	finite := makeRaw(0.1)
	input19Number(t, input19Field(t, finite.Input, "", "/score-partwise/part/measure/note/duration"), "", "1/10")
	nilSlice, err := musicxml.Import(&mx.OpusDocument{})
	require.NoError(t, err)
	emptySlice, err := musicxml.Import(&mx.OpusDocument{Content: mx.OpusDocumentContents{}})
	require.NoError(t, err)
	assert.True(t, nilSlice.Input.Equal(emptySlice.Input))
}

func TestInput19OriginalModelCannotChangeDeferredExactState(t *testing.T) {
	t.Parallel()
	doc := decodeText(t, onePart(materialBar(c4("4", "quarter").withAttrs(` id="a" attack="0.1" release="0.2"`))).partwise())
	r, err := musicxml.Import(doc)
	require.NoError(t, err)
	control, err := musicxml.Import(doc)
	require.NoError(t, err)
	id := notationID(t, r.Notation, "a")
	before, err := r.Notation.NotePerformanceTime(id)
	require.NoError(t, err)
	require.NotNil(t, before.Attack)
	assert.Equal(t, "1/160", before.Attack.String())
	assert.Positive(t, input19Damage(reflect.ValueOf(doc)))
	assert.True(t, r.Input.Equal(control.Input))
	assert.True(t, r.Notation.Equal(control.Notation))
	after, err := r.Notation.NotePerformanceTime(id)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestInput19RequiredModelNumbersRefuseNonfiniteAndRange(t *testing.T) {
	t.Parallel()
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.MaxFloat64} {
		d := decodeText(t, onePart(materialBar(c4("4", "quarter"))).partwise())
		pw, _ := mx.AsScorePartwise(d)
		pw.Part[0].Measure[0].Content[1].Note.Duration = new(mx.PositiveDivisions(v))
		r, err := musicxml.Import(d)
		assert.Nil(t, r)
		var e *musicxml.Error
		require.ErrorAs(t, err, &e)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			assert.ErrorIs(t, err, musicxml.ErrInconsistent)
			assert.Equal(t, "non-finite-model", e.Reason)
		} else {
			assert.ErrorIs(t, err, musicxml.ErrOutOfRange)
			assert.Equal(t, "fraction-range", e.Reason)
		}
	}
}

func TestInput19SharedInvalidNoteReportsFirstOccurrence(t *testing.T) {
	t.Parallel()
	for _, sameMeasure := range []bool{false, true} {
		t.Run(map[bool]string{false: "different measures", true: "same measure"}[sameMeasure], func(t *testing.T) {
			t.Parallel()
			f := onePart(materialBar(c4("4", "quarter")), meas("2", c4("4", "quarter")))
			second := "/score-partwise/part/measure[2]/note/duration"
			if sameMeasure {
				f = onePart(materialBar(c4("4", "quarter"), c4("4", "quarter")))
				second = "/score-partwise/part/measure/note[2]/duration"
			}
			doc := decodeText(t, f.partwise())
			pw, ok := mx.AsScorePartwise(doc)
			require.True(t, ok)
			shared := pw.Part[0].Measure[0].Content[1].Note
			require.NotNil(t, shared)
			shared.Duration = new(mx.PositiveDivisions(math.NaN()))
			if sameMeasure {
				pw.Part[0].Measure[0].Content[2].Note = shared
			} else {
				pw.Part[0].Measure[1].Content[0].Note = shared
			}
			r, err := musicxml.Import(doc)
			require.ErrorIs(t, err, musicxml.ErrInconsistent)
			assert.Nil(t, r)
			var e *musicxml.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, "non-finite-model", e.Reason)
			require.NotNil(t, e.Field)
			const first = "/score-partwise/part/measure/note/duration"
			assert.Equal(t, first, e.Field.Address.Path)
			assert.Empty(t, e.Field.Address.Entry)
			require.NotNil(t, e.Input)
			shared.Duration = new(mx.PositiveDivisions(4))
			for _, path := range []string{first, second} {
				field := input19Field(t, e.Input, "", path)
				assert.Equal(t, new("NaN"), field.Text)
				assert.Nil(t, field.Number)
				assert.Equal(t, musicxml.OriginModel, field.Origin)
			}
			copy, ok := mx.AsScorePartwise(e.Input.Document())
			require.True(t, ok)
			a := copy.Part[0].Measure[0].Content[1].Note
			var b *mx.Note
			if sameMeasure {
				b = copy.Part[0].Measure[0].Content[2].Note
			} else {
				b = copy.Part[0].Measure[1].Content[0].Note
			}
			assert.NotSame(t, a, b, "a shared source pointer still denotes separate retained occurrences")
			require.NotNil(t, a.Duration)
			require.NotNil(t, b.Duration)
			assert.True(t, math.IsNaN(float64(*a.Duration)))
			assert.True(t, math.IsNaN(float64(*b.Duration)))
			*a.Duration = 4
			assert.True(t, math.IsNaN(float64(*b.Duration)), "retained occurrence values do not alias")
			fresh, ok := mx.AsScorePartwise(e.Input.Document())
			require.True(t, ok)
			assert.True(t, math.IsNaN(float64(*fresh.Part[0].Measure[0].Content[1].Note.Duration)))
		})
	}
}

func TestInput19RequiredModelRangeRetainsCauseAndBound(t *testing.T) {
	t.Parallel()
	doc := decodeText(t, onePart(materialBar(c4("4", "quarter"))).partwise())
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	pw.Part[0].Measure[0].Content[1].Note.Duration = new(mx.PositiveDivisions(math.MaxFloat64))
	r, err := musicxml.Import(doc)
	assert.Nil(t, r)
	var mustErr error
	func() {
		defer func() {
			value := recover()
			require.NotNil(t, value)
			var ok bool
			mustErr, ok = value.(error)
			require.True(t, ok)
		}()
		musicxml.MustImport(doc)
	}()
	bound := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(1)).String()
	want := input19Rat(t, "1.7976931348623157e308")
	for _, failure := range []error{err, mustErr} {
		require.ErrorIs(t, failure, musicxml.ErrOutOfRange)
		assert.ErrorIs(t, failure, fraction.ErrOutOfRange)
		var e *musicxml.Error
		require.ErrorAs(t, failure, &e)
		assert.Equal(t, "fraction-range", e.Reason)
		assert.Contains(t, e.Limit, "fraction-component")
		assert.True(t, strings.Contains(e.Limit, bound) || strings.Contains(e.Limit, "2^255-1"), "known inclusive fraction bound: %q", e.Limit)
		require.NotNil(t, e.Field)
		assert.Equal(t, "/score-partwise/part/measure/note/duration", e.Field.Address.Path)
		assert.Empty(t, e.Field.Address.Entry)
		require.NotNil(t, e.Field.Number)
		assert.Equal(t, want.Num().String(), e.Field.Number.Numerator)
		assert.Equal(t, want.Denom().String(), e.Field.Number.Denominator)
		assert.False(t, e.Field.Number.Exact.IsValid())
	}
}

func TestInput19ModelCycleAndSnapshotLimits(t *testing.T) {
	root := &mx.OpusDocument{}
	root.AddOpus(root)
	r, err := musicxml.Import(root)
	require.ErrorIs(t, err, musicxml.ErrInconsistent)
	assert.Nil(t, r)
	var e *musicxml.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "cyclic-model", e.Reason)
	require.NotNil(t, e.Field)
	assert.Equal(t, "/opus/opus", e.Field.Address.Path)
	for _, kind := range []string{"depth", "records", "bytes"} {
		t.Run(kind, func(t *testing.T) {
			doc := &mx.OpusDocument{}
			switch kind {
			case "depth":
				child := doc
				for range 256 {
					next := &mx.OpusDocument{}
					child.AddOpus(next)
					child = next
				}
			case "records":
				for range 50000 {
					doc.AddScore(&mx.OpusScore{Href: "child.xml"})
				}
			case "bytes":
				shared := &mx.OpusScore{Href: "child.xml", Title: new(strings.Repeat("x", 1<<20))}
				for range 600 {
					doc.AddScore(shared)
				}
			}
			r, err := musicxml.Import(doc)
			require.ErrorIs(t, err, musicxml.ErrNotRead)
			assert.Nil(t, r)
			var e *musicxml.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, "snapshot-resource-limit", e.Reason)
			assert.Contains(t, e.Limit, "snapshot-"+kind)
			require.NotNil(t, e.Input)
			assert.NotEqual(t, musicxml.CheckPassed, e.Input.Checks().Musex)
		})
	}
}

func TestInput19ModelScalarChildDepthBoundary(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		depth  int
		title  bool
		refuse bool
	}{
		{"scalar at 256", 255, true, false},
		{"absent child at 256", 256, false, false},
		{"scalar at 257", 256, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := &mx.OpusDocument{}
			leaf := doc
			for range tc.depth - 1 {
				leaf = leaf.AddOpus(&mx.OpusDocument{})
			}
			// Attributes do not add element depth, and an absent optional
			// title is not an occurrence. A present empty title is one.
			leaf.Version = new("4.0")
			if tc.title {
				leaf.Title = new("")
			}
			r, err := musicxml.Import(doc)
			if !tc.refuse {
				require.NoError(t, err)
				require.NotNil(t, r)
				input19OpusResult(t, r)
				return
			}
			require.ErrorIs(t, err, musicxml.ErrNotRead)
			assert.Nil(t, r)
			var e *musicxml.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, "snapshot-resource-limit", e.Reason)
			assert.Contains(t, e.Limit, "snapshot-depth")
			assert.Contains(t, e.Limit, "256")
			require.NotNil(t, e.Field)
			assert.Equal(t, strings.Repeat("/opus", 256)+"/title", e.Field.Address.Path)
			assert.Empty(t, e.Field.Address.Entry)
			require.NotNil(t, e.Input)
			assert.NotEqual(t, musicxml.CheckPassed, e.Input.Checks().Musex)
		})
	}
}

func TestInput19ErrorCopiesAndConcurrentGetters(t *testing.T) {
	t.Parallel()
	doc := decodeText(t, onePart(materialBar(c4("4", "quarter"))).partwise())
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	pw.Part[0].Measure[0].Content[1].Note.Duration = new(mx.PositiveDivisions(math.NaN()))
	failed, failureErr := musicxml.Import(doc)
	assert.Nil(t, failed)
	require.ErrorIs(t, failureErr, musicxml.ErrInconsistent)
	var e *musicxml.Error
	require.ErrorAs(t, failureErr, &e)
	require.NotNil(t, e.Input)
	require.NotNil(t, e.Field)
	before := e.Input.Fields()
	checksBefore := e.Input.Checks()
	require.NotNil(t, e.Field)
	assert.Positive(t, input19Damage(reflect.ValueOf(e.Field)))
	e.Related = append(e.Related, musicxml.InputAddress{Path: "caller"})
	input19Damage(reflect.ValueOf(e.Cause))
	assert.Equal(t, before, e.Input.Fields())
	assert.Equal(t, checksBefore, e.Input.Checks())
	r := input19XML(t, onePart(materialBar(c4("4", "quarter").withAttrs(` id="a"`))).partwise())
	control := input19XML(t, onePart(materialBar(c4("4", "quarter").withAttrs(` id="a"`))).partwise())
	in := r.Input
	copyInput := *in
	var wg sync.WaitGroup
	var okay [8]bool
	for i := range okay {
		wg.Go(func() {
			for range 4 {
				fields := in.Fields()
				input19Damage(reflect.ValueOf(fields))
				checks := in.Checks()
				input19Damage(reflect.ValueOf(&checks))
				doc := in.Document()
				input19Damage(reflect.ValueOf(doc))
				fidelity := in.Fidelity()
				input19Damage(reflect.ValueOf(fidelity))
			}
			okay[i] = in.Equal(control.Input) && copyInput.Equal(in)
		})
	}
	wg.Wait()
	for _, ok := range okay {
		assert.True(t, ok)
	}
	assert.Equal(t, "1/4", material(t, r.Notation, "a").Time.Length.String())
	_, err := r.Notation.Notes(score.StructureScope{})
	require.NoError(t, err)
}
