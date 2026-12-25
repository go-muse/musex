package musicxml_test

import (
	"bytes"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/instrument"
	"github.com/go-muse/musex/score"

	mx "github.com/go-muse/musicxml"
	"github.com/go-muse/musicxml/validation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Model checks certify only MuseX's conversion, never the source or decoder.
func input20ModelChecks(t *testing.T, in *musicxml.Input) {
	t.Helper()
	c := in.Checks()
	assert.Nil(t, c.SourceXML)
	assert.Nil(t, c.SourceMXL)
	assert.Nil(t, c.LoadingXML)
	assert.Nil(t, c.LoadingMXL)
	assert.Nil(t, c.ModelXML)
	assert.Nil(t, c.ModelMXL)
	assert.Nil(t, c.Projection)
	assert.Equal(t, validation.ConversionResult{}, c.Conversion)
	assert.Equal(t, musicxml.CheckPassed, c.Musex)
	for _, f := range in.Fields() {
		assert.Nil(t, f.Lexical)
		assert.Nil(t, f.Location)
		assert.Nil(t, f.OriginEvidence)
		assert.Zero(t, f.Model)
		if f.Presence == musicxml.PresencePresent {
			assert.Equal(t, musicxml.OriginModel, f.Origin)
		} else {
			assert.Equal(t, musicxml.OriginUnknown, f.Origin)
		}
	}
	for _, property := range []string{"source-syntax", "source-schema", "source-semantics"} {
		rows := input19Assessment(t, in, in.Entry(), "", property)
		for _, a := range rows {
			assert.Equal(t, musicxml.FidelityNotPerformed, a.State)
			want := "source-checks-not-requested"
			if in.Kind() == musicxml.InputModel {
				want = "model-input"
			}
			assert.Equal(t, want, a.Reason)
		}
	}
	for _, a := range in.Fidelity() {
		if a.Property == "model-projection" {
			assert.Equal(t, musicxml.FidelityNotPerformed, a.State)
			assert.Equal(t, "source-comparison-not-requested", a.Reason)
		}
		if a.State != musicxml.FidelityPreserved {
			assert.NotEmpty(t, a.Reason)
		}
	}
}

func TestModel20IngressAndUnits(t *testing.T) {
	t.Parallel()
	text := onePart(meas("1", attributes(divisions("480"), timeSig("4", "4")), c4("720", "quarter").withAttrs(` id="n"`))).partwise()
	model, e := mx.Decode(strings.NewReader(text))
	require.NoError(t, e)
	baseline, e := musicxml.Import(model)
	require.NoError(t, e)
	input20ModelChecks(t, baseline.Input)
	for _, r := range []*musicxml.Result{baseline, input19XML(t, text)} {
		assertMaterialTime(t, material(t, r.Notation, "n"), "0/1", "3/8", "3/8")
	}
	input19Forms(t, text, func(t *testing.T, r *musicxml.Result, _ string) {
		input20ModelChecks(t, r.Input)
		assert.True(t, r.Notation.Equal(baseline.Notation))
		assertMaterialTime(t, material(t, r.Notation, "n"), "0/1", "3/8", "3/8")
	})
	archive := input19Archive(t, input19Container(`<rootfile full-path="main.xml"/>`), input19Entry{"main.xml", text})
	for _, suffix := range []string{".xml", ".musicxml", ".MxL"} {
		p := filepath.Join(t.TempDir(), "score"+suffix)
		b := []byte(text)
		if suffix == ".MxL" {
			b = archive
		}
		require.NoError(t, os.WriteFile(p, b, 0o600))
		r, e := musicxml.ImportFile(p)
		require.NoError(t, e)
		assert.True(t, baseline.Notation.Equal(r.Notation))
		input20ModelChecks(t, r.Input)
	}
}

func TestModel20CollapsedNumbersAndLexicalEquality(t *testing.T) {
	t.Parallel()
	inst := instrument.MustNew(instrument.Piano())
	rule := musicxml.WithInstruments(func(musicxml.FilePart) (*instrument.Instrument, error) {
		return inst, nil
	})
	for _, group := range [][]string{{"480", "480.0", "480.00"}, {"1", "1.00000000000000000001"}} {
		var first *musicxml.Result
		for _, value := range group {
			r := input19XML(t, onePart(meas("1", attributes(divisions("480"), timeSig("4", "4")), c4(value, "quarter"))).partwise(), rule)
			input20ModelChecks(t, r.Input)
			if first == nil {
				first = r
			} else {
				assert.True(t, first.Input.Equal(r.Input), "Input.Equal: duration %q vs %q", group[0], value)
				assert.True(t, first.Equal(r), "Result.Equal with one instrument instance: duration %q vs %q", group[0], value)
				assert.True(t, first.Notation.Equal(r.Notation), "Notation.Equal: duration %q vs %q", group[0], value)
			}
		}
	}
}

func TestModel20OrdinaryLoaderCompatibility(t *testing.T) {
	t.Parallel()
	plain := onePart(materialBar(c4("1", "quarter"))).partwise()
	t.Run("internal entity error is delegated", func(t *testing.T) {
		text := `<!DOCTYPE score-partwise [<!ENTITY d "1">]>` + strings.Replace(strings.TrimPrefix(plain, xmlDeclaration), "<duration>1</duration>", "<duration>&d;</duration>", 1)
		_, upstream := mx.Decode(strings.NewReader(text))
		require.ErrorIs(t, upstream, mx.ErrUnsupportedXMLFeature)
		r, e := musicxml.ImportXML(strings.NewReader(text))
		assert.Nil(t, r)
		require.ErrorIs(t, e, musicxml.ErrNotRead)
		assert.ErrorIs(t, e, mx.ErrUnsupportedXMLFeature)
		var failure *musicxml.Error
		require.ErrorAs(t, e, &failure)
		require.NotNil(t, failure.Input)
		assert.Nil(t, failure.Input.Document())
		assert.Nil(t, failure.Field)
		assert.Nil(t, failure.Input.Checks().SourceXML)
	})
	t.Run("DTD default not recovered", func(t *testing.T) {
		text := `<!DOCTYPE score-partwise [<!ATTLIST note attack CDATA "0.25">]>` + strings.TrimPrefix(plain, xmlDeclaration)
		r := input19XML(t, text)
		input20ModelChecks(t, r.Input)
		f := input19Field(t, r.Input, "", "/score-partwise/part/measure/note/@attack")
		assert.Equal(t, musicxml.PresenceAbsent, f.Presence)
		assert.Nil(t, f.Number)
		doc, ok := mx.AsScorePartwise(r.Input.Document())
		require.True(t, ok)
		assert.Nil(t, doc.Part[0].Measure[0].Content[1].Note.Attack)
	})
	t.Run("accepted exponent is a model number", func(t *testing.T) {
		r := input19XML(t, strings.Replace(plain, "<duration>1</duration>", "<duration>1e3</duration>", 1))
		input19Number(t, input19Field(t, r.Input, "", "/score-partwise/part/measure/note/duration"), "", "1000")
		input20ModelChecks(t, r.Input)
	})
	t.Run("discarded XML has no invented loss", func(t *testing.T) {
		a := input19XML(t, plain)
		b := input19XML(t, strings.Replace(plain, "</note>", "<future-private-tag/></note>", 1))
		assert.True(t, a.Input.Equal(b.Input))
		assert.True(t, a.Notation.Equal(b.Notation))
		assert.Equal(t, a.Report.Entries(), b.Report.Entries())
		input20ModelChecks(t, b.Input)
	})
}

func TestModel20RawVersusRequiredNumbers(t *testing.T) {
	t.Parallel()
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.MaxFloat64, 0.1} {
		doc, e := mx.Decode(strings.NewReader(onePart(materialBar(c4("", "eighth").asGrace(`<grace/>`))).partwise()))
		require.NoError(t, e)
		pw, _ := mx.AsScorePartwise(doc)
		pw.Part[0].Measure[0].Content[1].Note.Duration = new(mx.PositiveDivisions(v))
		r, e := musicxml.Import(doc)
		require.NoError(t, e)
		f := input19Field(t, r.Input, "", "/score-partwise/part/measure/note/duration")
		if math.IsNaN(v) || math.IsInf(v, 0) {
			assert.Nil(t, f.Number)
			assert.Equal(t, "non-finite-model", f.Reason)
			require.NotNil(t, f.Text)
			assert.Equal(t, f.Text, f.EffectiveText)
		} else {
			require.NotNil(t, f.Number)
			q, ok := new(big.Rat).SetString(strconv.FormatFloat(v, 'g', -1, 64))
			require.True(t, ok)
			assert.Equal(t, q.Num().String(), f.Number.Numerator)
			assert.Equal(t, q.Denom().String(), f.Number.Denominator)
			if v == math.MaxFloat64 {
				assert.False(t, f.Number.Exact.IsValid())
				assert.Equal(t, "model-number-range", f.Reason)
			} else {
				assert.Equal(t, "1/10", f.Number.Exact.String())
			}
		}
		input20ModelChecks(t, r.Input)
	}
}

func TestModel20RequiredBlockerModelOrder(t *testing.T) {
	t.Parallel()
	// Each invalid duration independently blocks the same transformation. Their
	// combined error must follow Fields order, not physical attributes or maps.
	for _, values := range [][2]float64{{math.NaN(), 4}, {4, math.MaxFloat64}, {math.NaN(), math.MaxFloat64}, {math.MaxFloat64, math.NaN()}} {
		doc, e := mx.Decode(strings.NewReader(onePart(materialBar(c4("4", "quarter"), c4("4", "quarter"))).partwise()))
		require.NoError(t, e)
		pw, _ := mx.AsScorePartwise(doc)
		for i, v := range values {
			pw.Part[0].Measure[0].Content[i+1].Note.Duration = new(mx.PositiveDivisions(v))
		}
		r, e := musicxml.Import(doc)
		require.Error(t, e)
		assert.Nil(t, r)
		var failure *musicxml.Error
		require.ErrorAs(t, e, &failure)
		require.NotNil(t, failure.Field)
		index := 1
		value := values[0]
		if value == 4 {
			index = 2
			value = values[1]
		}
		path := "/score-partwise/part/measure/note/duration"
		if index == 2 {
			path = "/score-partwise/part/measure/note[2]/duration"
		}
		assert.Equal(t, path, failure.Field.Address.Path)
		if math.IsNaN(value) {
			assert.ErrorIs(t, e, musicxml.ErrInconsistent)
			assert.Equal(t, "non-finite-model", failure.Reason)
		} else {
			assert.ErrorIs(t, e, musicxml.ErrOutOfRange)
			assert.Equal(t, "fraction-range", failure.Reason)
		}
		require.NotNil(t, failure.Input)
		fields := failure.Input.Fields()
		rank := map[string]int{}
		for i, f := range fields {
			rank[f.Address.Path] = i
		}
		assert.Contains(t, rank, path)
	}
}

func TestModel20DeferredAndRepeatedConsumers(t *testing.T) {
	t.Parallel()
	text := onePart(form15Bar("A", form15Forward(), attributes(divisions("1")), c4("1", "quarter").withAttrs(` id="n" attack="0.1" release="0.2"`), form15Backward(` times="2"`))).partwise()
	doc, e := mx.Decode(strings.NewReader(text))
	require.NoError(t, e)
	a, e := musicxml.Import(doc)
	require.NoError(t, e)
	b := input19XML(t, text)
	assert.True(t, a.Notation.Equal(b.Notation))
	id := notationID(t, b.Notation, "n")
	before, e := b.Notation.NotePerformanceTime(id)
	require.NoError(t, e)
	require.NotNil(t, before.Attack)
	assert.Equal(t, "1/40", before.Attack.String())
	require.NotNil(t, before.Release)
	assert.Equal(t, "1/20", before.Release.String())
	p, pd := form15Performance(t, b.Notation, musicxml.PerformanceOptions{})
	assert.NotNil(t, p)
	assert.NotNil(t, pd)
	b.Input = nil
	b.Parts = nil
	b.Score = nil
	after, e := b.Notation.NotePerformanceTime(id)
	require.NoError(t, e)
	assert.Equal(t, before, after)
	rows, e := b.Notation.Notes(score.StructureScope{})
	require.NoError(t, e)
	assert.NotEmpty(t, rows)
}

func TestModel20MXLEmptyMediaAndServiceUnknown(t *testing.T) {
	t.Parallel()
	for _, media := range []string{``, ` media-type=""`, ` media-type="   "`} {
		b := input19Archive(t, input19Container(`<rootfile full-path="main.xml"`+media+`/>`), input19Entry{"main.xml", `<opus xmlns:xlink="http://www.w3.org/1999/xlink"><score xlink:href="mimetype"/></opus>`}, input19Entry{"mimetype", "application/vnd.recordare.musicxml"})
		r, e := musicxml.ImportMXL(bytes.NewReader(b))
		require.NoError(t, e)
		input19OpusResult(t, r)
		input20ModelChecks(t, r.Input)
		roots := r.Input.RootFiles()
		require.Len(t, roots, 1)
		if media == "" {
			assert.Nil(t, roots[0].MediaType)
		} else {
			require.NotNil(t, roots[0].MediaType)
			assert.Empty(t, *roots[0].MediaType)
		}
		links := r.Input.Links()
		require.Len(t, links, 1)
		assert.Equal(t, musicxml.LinkUnresolved, links[0].State)
		assert.Equal(t, "service-entry-evidence-unavailable", links[0].Reason)
		assert.Equal(t, "mimetype", links[0].Target)
		assert.Equal(t, musicxml.CheckNotPerformed, links[0].Interpretation)
	}
}

// Receiver methods remain test-only reader fixtures.
func (r *input19Reader) Read(p []byte) (int, error) {
	if r.text == "" {
		return 0, r.failure
	}
	n := copy(p, r.text)
	r.text = r.text[n:]
	if r.text == "" {
		return n, r.failure
	}
	return n, nil
}
func (r *input19Reader) Close() error { r.closed = true; return nil }

func TestModel20IntegerValuesDoNotPassThroughFloat(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"0", "18446744073709551615"} {
		text := onePart(materialBar(c4("4", "quarter").withNotations(`<technical><string>` + value + `</string></technical>`))).partwise()
		input19Forms(t, text, func(t *testing.T, r *musicxml.Result, entry string) {
			input19Number(t, input19Field(t, r.Input, entry, "/score-partwise/part/measure/note/notations/technical/string"), "", value)
			input20ModelChecks(t, r.Input)
		})
	}
}

func TestModel20RawNumberDoesNotDisplaceRequiredBlocker(t *testing.T) {
	t.Parallel()
	doc := decodeText(t, onePart(materialBar(c4("", "eighth").asGrace(`<grace/>`), c4("4", "quarter"))).partwise())
	pw, ok := mx.AsScorePartwise(doc)
	require.True(t, ok)
	pw.Part[0].Measure[0].Content[1].Note.Duration = new(mx.PositiveDivisions(math.NaN()))
	pw.Part[0].Measure[0].Content[2].Note.Duration = new(mx.PositiveDivisions(math.MaxFloat64))
	r, err := musicxml.Import(doc)
	assert.Nil(t, r)
	require.ErrorIs(t, err, musicxml.ErrOutOfRange)
	var e *musicxml.Error
	require.ErrorAs(t, err, &e)
	require.NotNil(t, e.Field)
	assert.Equal(t, "/score-partwise/part/measure/note[2]/duration", e.Field.Address.Path)
	assert.Equal(t, "fraction-range", e.Reason)
}

func TestModel20SignedIntegersAndNoSourceDigitAdmission(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"-9223372036854775808", "9223372036854775807"} {
		text := onePart(materialBar(`<attributes><key><fifths>`+value+`</fifths></key></attributes>`, c4("4", "quarter"))).partwise()
		r := input19XML(t, text)
		input19Number(t, input19Field(t, r.Input, "", "/score-partwise/part/measure/attributes[2]/key/fifths"), "", value)
		input20ModelChecks(t, r.Input)
	}
	// This is an adapter admission witness, not a validator's digit-limit suite.
	text := input19Width(strings.Repeat("0", 65537) + "1")
	model, err := mx.Decode(strings.NewReader(text))
	require.NoError(t, err)
	expected, err := musicxml.Import(model)
	require.NoError(t, err)
	r := input19XML(t, text)
	assert.True(t, expected.Notation.Equal(r.Notation))
	input19Number(t, input19Field(t, r.Input, "", "/score-partwise/part/measure/@width"), "", "1")
	input20ModelChecks(t, r.Input)
}
