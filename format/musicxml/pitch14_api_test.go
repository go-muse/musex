package musicxml_test

import (
	"bytes"
	"fmt"
	"math"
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

func pitch14Queries(t *testing.T, n *musicxml.Notation) []rhythmQuery {
	t.Helper()
	part := notationID(t, n, "P1")
	note := notationID(t, n, "a")
	scope := pitch14Scope(t, n, "a")
	m := material(t, n, "a")
	at := *m.Time.Start
	cs, e := n.Clefs(scope)
	require.NoError(t, e)
	ts, e := n.Transposes(scope)
	require.NoError(t, e)
	ks, e := n.Keys(scope)
	require.NoError(t, e)
	fps, e := n.ForParts(part)
	require.NoError(t, e)
	os, e := n.OctaveShifts(scope)
	require.NoError(t, e)
	is, e := n.ScoreInstruments(part)
	require.NoError(t, e)
	ss, e := n.InstrumentStates(part)
	require.NoError(t, e)
	ds, e := n.StaffDetails(scope)
	require.NoError(t, e)
	sc, e := n.Scordaturas(scope)
	require.NoError(t, e)
	frameScope := score.StructureScope{Part: part}
	fs, e := n.Frames(frameScope)
	require.NoError(t, e)
	require.NotEmpty(t, cs)
	require.NotEmpty(t, ts)
	require.NotEmpty(t, ks)
	require.NotEmpty(t, fps)
	require.NotEmpty(t, os)
	require.NotEmpty(t, is)
	require.NotEmpty(t, ss)
	require.NotEmpty(t, ds)
	require.NotEmpty(t, sc)
	require.NotEmpty(t, fs)
	return []rhythmQuery{
		{"note", func() (any, error) { v, _, e := n.Note(note); return v, e }},
		{"clefs", func() (any, error) { return n.Clefs(scope) }}, {"clef", func() (any, error) { return n.Clef(cs[0].Node) }},
		{"transposes", func() (any, error) { return n.Transposes(scope) }}, {"transpose", func() (any, error) { return n.Transpose(ts[0].Node) }},
		{"keys", func() (any, error) { return n.Keys(scope) }}, {"key", func() (any, error) { return n.Key(ks[0].Node) }},
		{"for parts", func() (any, error) { return n.ForParts(part) }}, {"for part", func() (any, error) { return n.ForPart(fps[0].Node) }},
		{"part mode", func() (any, error) { return n.PitchModeForPart(part) }},
		{"octaves", func() (any, error) { return n.OctaveShifts(scope) }}, {"octave", func() (any, error) { return n.OctaveShift(os[0].Node) }}, {"spans", func() (any, error) { return n.OctaveShiftSpans(scope) }},
		{"instruments", func() (any, error) { return n.ScoreInstruments(part) }}, {"instrument", func() (any, error) { return n.ScoreInstrument(is[0].Node) }}, {"references", func() (any, error) { return n.NoteInstruments(note) }},
		{"states", func() (any, error) { return n.InstrumentStates(part) }}, {"state", func() (any, error) { return n.InstrumentState(ss[0].Node) }}, {"instrument context", func() (any, error) { return n.InstrumentAt(is[0].Node, at) }},
		{"staff details", func() (any, error) { return n.StaffDetails(scope) }}, {"staff detail", func() (any, error) { return n.StaffDetail(ds[0].Node) }},
		{"scordaturas", func() (any, error) { return n.Scordaturas(scope) }}, {"scordatura", func() (any, error) { return n.Scordatura(sc[0].Node) }},
		{"frames", func() (any, error) { return n.Frames(frameScope) }}, {"frame", func() (any, error) { return n.Frame(fs[0].Node) }},
		{"positions", func() (any, error) { return n.TechnicalPositions(note) }}, {"fingers", func() (any, error) { return n.Fingerings(note) }}, {"frame fingers", func() (any, error) { return n.Fingerings(fs[0].Notes[0].Node) }}, {"harmonics", func() (any, error) { return n.Harmonics(note) }},
		{"note context", func() (any, error) { return n.PitchContextForNote(note) }}, {"point context", func() (any, error) { return n.PitchContextAt(scope, at) }},
	}
}

// Damage only exported DTO fields. Never inspect a domain value's internals.
func pitch14Damage(value any) {
	rhythmDamage(value)
	var walk func(reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer, reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Struct:
			for i := range v.NumField() {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Float32, reflect.Float64:
			if v.CanSet() {
				v.SetFloat(919.5)
			}
		}
	}
	walk(reflect.ValueOf(value))
}

func TestPitch14DeepOwnershipEveryReadAndInput(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := pitch14Rich()
			text := f.partwise()
			if tw {
				text = f.timewise()
			}
			doc := decodeText(t, text)
			rule := newCountingRule().rule()
			r, e := musicxml.Import(doc, musicxml.WithInstruments(rule))
			require.NoError(t, e)
			control, e := musicxml.Import(decodeText(t, text), musicxml.WithInstruments(rule))
			require.NoError(t, e)
			queries := pitch14Queries(t, r.Notation)
			baseline := make([]string, len(queries))
			for i, q := range queries {
				v, e := q.call()
				require.NoError(t, e, q.name)
				baseline[i] = rhythmFreeze(v)
			}
			for _, q := range queries {
				v, e := q.call()
				require.NoError(t, e, q.name)
				pitch14Damage(&v)
				for i, check := range queries {
					after, e := check.call()
					require.NoError(t, e, check.name)
					assert.Equal(t, baseline[i], rhythmFreeze(after), "%s damaged %s", q.name, check.name)
				}
				assert.True(t, r.Notation.Equal(control.Notation), q.name)
			}
			pitch14Damage(doc)
			for i, q := range queries {
				v, e := q.call()
				require.NoError(t, e, q.name)
				assert.Equal(t, baseline[i], rhythmFreeze(v), q.name)
			}
			assert.True(t, r.Notation.Equal(control.Notation))
			assert.True(t, r.Equal(control))
			// A shallow copy of the immutable shell must remain safe to read.
			copied := *r.Notation
			assert.True(t, copied.Equal(r.Notation))
		})
	}
}

func TestPitch14SharedDependencyPointersRetainEveryPath(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(fmt.Sprint(tw), func(t *testing.T) {
			t.Parallel()
			f := onePart(bar1(pitch14Technical(c4("1", "quarter").withAccidental(`<accidental>sharp</accidental>`), `<string>1</string><fret>0</fret><fingering>2</fingering><harmonic><natural/><base-pitch/></harmonic>`), pitch14Technical(c4("1", "quarter").withAccidental(`<accidental>sharp</accidental>`), `<string>1</string><fret>0</fret><fingering>2</fingering><harmonic><natural/><base-pitch/></harmonic>`)))
			text := f.partwise()
			if tw {
				text = f.timewise()
			}
			doc := decodeText(t, text)
			input := notationAliasCarriers(t, doc)
			input.notes[1].Accidental = input.notes[0].Accidental
			input.notes[1].Notations = input.notes[0].Notations
			r, e := musicxml.Import(doc)
			require.NoError(t, e)
			n := r.Notation
			notes, e := n.Notes(score.StructureScope{})
			require.NoError(t, e)
			require.Len(t, notes, 2)
			for _, element := range []string{"accidental", "string", "fret", "fingering", "harmonic"} {
				sources := notationSources(t, n, element)
				require.Len(t, sources, 2, element)
				assert.NotEqual(t, sources[0].Node, sources[1].Node)
				assert.NotEqual(t, sources[0].Path, sources[1].Path)
			}
			a, e := n.Harmonics(notes[0].Node)
			require.NoError(t, e)
			b, e := n.Harmonics(notes[1].Node)
			require.NoError(t, e)
			require.Len(t, a, 1)
			require.Len(t, b, 1)
			assert.Equal(t, notes[0].Node, a[0].Note)
			assert.Equal(t, notes[1].Node, b[0].Note)
			a[0].Natural = false
			again, e := n.Harmonics(notes[1].Node)
			require.NoError(t, e)
			assert.True(t, again[0].Natural)
		})
	}
}

func TestPitch14EqualityPresenceOrderAndNaN(t *testing.T) {
	t.Parallel()
	base := pitch14Rich()
	rule := newCountingRule().rule()
	left := notationImport(t, base, false, musicxml.WithInstruments(rule))
	right := notationImport(t, base, false, musicxml.WithInstruments(rule))
	assert.True(t, left.Notation.Equal(right.Notation))
	assert.True(t, left.Equal(right))
	for _, tt := range []struct{ name, old, new string }{{"accidental", "quarter-flat", "quarter-sharp"}, {"flag presence", ` cautionary="no"`, ""}, {"instrument ref order", `<instrument id="I1"/><instrument id="I2"/>`, `<instrument id="I2"/><instrument id="I1"/>`}, {"capo", "<capo>2</capo>", "<capo>0</capo>"}, {"fingering", "1-2", "2-1"}, {"harmonic role", "<sounding-pitch/>", "<base-pitch/>"}, {"size presence", `<octave-shift type="down"/>`, `<octave-shift type="down" size="8"/>`}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			text := strings.Replace(base.partwise(), tt.old, tt.new, 1)
			require.NotEqual(t, base.partwise(), text)
			changed, e := musicxml.ImportXML(strings.NewReader(text), musicxml.WithInstruments(rule))
			require.NoError(t, e)
			assert.False(t, left.Notation.Equal(changed.Notation))
			assert.False(t, left.Equal(changed))
		})
	}
	f := transposed([]string{tr("1", "2")}, c4w())
	doc := decodeText(t, f.partwise())
	in := notationAliasCarriers(t, doc)
	in.attributes[0].Transpose[0].Chromatic = mx.Semitones(math.NaN())
	a, e := musicxml.Import(doc, musicxml.WithInstruments(rule))
	require.NoError(t, e)
	b, e := musicxml.Import(doc, musicxml.WithInstruments(rule))
	require.NoError(t, e)
	assert.True(t, a.Notation.Equal(b.Notation))
	assert.True(t, a.Equal(b))
}

func TestPitch14ParallelReadAndPrivateCopyMutation(t *testing.T) {
	t.Parallel()
	n := notationImport(t, pitch14Rich(), false).Notation
	queries := pitch14Queries(t, n)
	baseline := make([]string, len(queries))
	for i, q := range queries {
		v, e := q.call()
		require.NoError(t, e)
		baseline[i] = rhythmFreeze(v)
	}
	var wg sync.WaitGroup
	failures := make(chan string, 8)
	for range 8 {
		wg.Go(func() {
			for range 4 {
				for i, q := range queries {
					v, e := q.call()
					if e != nil || rhythmFreeze(v) != baseline[i] {
						failures <- q.name
						return
					}
					pitch14Damage(&v)
				}
			}
		})
	}
	wg.Wait()
	close(failures)
	for failure := range failures {
		assert.Fail(t, "concurrent snapshot changed", failure)
	}
}

func TestPitch14AllPublicReadersRejectUnsetAndWrongIDs(t *testing.T) {
	t.Parallel()
	valid := notationImport(t, pitch14Rich(), false).Notation
	part := notationID(t, valid, "P1")
	note := notationID(t, valid, "a")
	scope := pitch14Scope(t, valid, "a")
	at := *material(t, valid, "a").Time.Start
	calls := func(n *musicxml.Notation, id score.StructureID) []rhythmQuery {
		return []rhythmQuery{
			{"clefs", func() (any, error) { return n.Clefs(score.StructureScope{Part: id}) }}, {"clef", func() (any, error) { return n.Clef(id) }}, {"keys", func() (any, error) { return n.Keys(score.StructureScope{Part: id}) }}, {"key", func() (any, error) { return n.Key(id) }}, {"transposes", func() (any, error) { return n.Transposes(score.StructureScope{Part: id}) }}, {"transpose", func() (any, error) { return n.Transpose(id) }}, {"forparts", func() (any, error) { return n.ForParts(id) }}, {"forpart", func() (any, error) { return n.ForPart(id) }}, {"pitch mode", func() (any, error) { return n.PitchModeForPart(id) }},
			{"octaves", func() (any, error) { return n.OctaveShifts(score.StructureScope{Part: id}) }}, {"octave", func() (any, error) { return n.OctaveShift(id) }}, {"spans", func() (any, error) { return n.OctaveShiftSpans(score.StructureScope{Part: id}) }},
			{"instruments", func() (any, error) { return n.ScoreInstruments(id) }}, {"instrument", func() (any, error) { return n.ScoreInstrument(id) }}, {"states", func() (any, error) { return n.InstrumentStates(id) }}, {"state", func() (any, error) { return n.InstrumentState(id) }}, {"refs", func() (any, error) { return n.NoteInstruments(id) }}, {"instrument at", func() (any, error) { return n.InstrumentAt(id, at) }},
			{"staff details", func() (any, error) { return n.StaffDetails(score.StructureScope{Part: id}) }}, {"staff detail", func() (any, error) { return n.StaffDetail(id) }}, {"scordaturas", func() (any, error) { return n.Scordaturas(score.StructureScope{Part: id}) }}, {"scordatura", func() (any, error) { return n.Scordatura(id) }}, {"frames", func() (any, error) { return n.Frames(score.StructureScope{Part: id}) }}, {"frame", func() (any, error) { return n.Frame(id) }}, {"positions", func() (any, error) { return n.TechnicalPositions(id) }}, {"fingers", func() (any, error) { return n.Fingerings(id) }}, {"harmonics", func() (any, error) { return n.Harmonics(id) }}, {"context note", func() (any, error) { return n.PitchContextForNote(id) }}, {"context point", func() (any, error) { return n.PitchContextAt(scope, at) }}}
	}
	for _, n := range []*musicxml.Notation{nil, {}, valid} {
		ids := []score.StructureID{score.StructureID(math.MaxUint64)}
		if n != valid {
			ids = append(ids, part)
		}
		for _, id := range ids {
			for _, q := range calls(n, id) {
				if n == valid && q.name == "context point" {
					continue
				}
				t.Run(fmt.Sprintf("%p/%d/%s", n, id, q.name), func(t *testing.T) {
					value, e := q.call()
					assert.ErrorIs(t, e, musicxml.ErrNotation)
					assert.True(t, reflect.ValueOf(value).IsZero(), "error returns a zero value")
				})
			}
		}
	}
	for _, id := range []score.StructureID{0, part, note} {
		for _, q := range []rhythmQuery{{"clef", func() (any, error) { return valid.Clef(id) }}, {"transpose", func() (any, error) { return valid.Transpose(id) }}, {"key", func() (any, error) { return valid.Key(id) }}, {"frame", func() (any, error) { return valid.Frame(id) }}, {"staff detail", func() (any, error) { return valid.StaffDetail(id) }}, {"state", func() (any, error) { return valid.InstrumentState(id) }}, {"scordatura", func() (any, error) { return valid.Scordatura(id) }}, {"for part", func() (any, error) { return valid.ForPart(id) }}, {"instrument", func() (any, error) { return valid.ScoreInstrument(id) }}} {
			_, e := q.call()
			assert.ErrorIs(t, e, musicxml.ErrNotation, q.name)
		}
	}
	for _, point := range []score.StructurePoint{{}, {Measure: part, Offset: fraction.Zero()}, {Measure: at.Measure}, {Measure: at.Measure, Offset: fraction.FromInt(-1)}} {
		_, e := valid.PitchContextAt(scope, point)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
		defs, e := valid.ScoreInstruments(part)
		require.NoError(t, e)
		_, e = valid.InstrumentAt(defs[0].Node, point)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
	}
	for _, s := range []score.StructureScope{{}, {Part: part}, {Part: part, Staff: scope.Staff, Voice: note}, {Part: note, Staff: scope.Staff}} {
		_, e := valid.PitchContextAt(s, at)
		assert.ErrorIs(t, e, musicxml.ErrNotation)
	}
}

func TestPitch14EmptySelectionsAndScopeRules(t *testing.T) {
	t.Parallel()
	n := notationImport(t, onePart(bar1(c4w().withAttrs(` id="a"`))), false).Notation
	part := notationID(t, n, "P1")
	note := notationID(t, n, "a")
	for _, q := range []rhythmQuery{{"clefs", func() (any, error) { return n.Clefs(score.StructureScope{}) }}, {"keys", func() (any, error) { return n.Keys(score.StructureScope{}) }}, {"transposes", func() (any, error) { return n.Transposes(score.StructureScope{}) }}, {"forparts", func() (any, error) { return n.ForParts(part) }}, {"octaves", func() (any, error) { return n.OctaveShifts(score.StructureScope{}) }}, {"spans", func() (any, error) { return n.OctaveShiftSpans(score.StructureScope{}) }}, {"instruments", func() (any, error) { return n.ScoreInstruments(part) }}, {"states", func() (any, error) { return n.InstrumentStates(part) }}, {"staff", func() (any, error) { return n.StaffDetails(score.StructureScope{}) }}, {"scordatura", func() (any, error) { return n.Scordaturas(score.StructureScope{}) }}, {"frames", func() (any, error) { return n.Frames(score.StructureScope{}) }}, {"refs", func() (any, error) { return n.NoteInstruments(note) }}, {"positions", func() (any, error) { return n.TechnicalPositions(note) }}, {"fingers", func() (any, error) { return n.Fingerings(note) }}, {"harmonics", func() (any, error) { return n.Harmonics(note) }}} {
		v, e := q.call()
		require.NoError(t, e, q.name)
		assert.Empty(t, v, q.name)
	}
	ctx, e := n.PitchContextForNote(note)
	require.NoError(t, e)
	pitch14Status(t, ctx.Clef.Status, score.ResolutionMissing, "clef-missing")
	pitch14Status(t, ctx.Key.Status, score.ResolutionMissing, "key-missing")
	pitch14Status(t, ctx.Transpose.Status, score.ResolutionMissing, "transpose-missing")
	bad := pitch14Scope(t, n, "a")
	o := notationOccurrence(t, notationStructure(t, n), note)
	bad.Voice = o.Voice.Target
	_, e = n.Clefs(bad)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
	_, e = n.Keys(bad)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
	_, e = n.Transposes(bad)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
	_, e = n.StaffDetails(bad)
	assert.ErrorIs(t, e, musicxml.ErrNotation)
}

func TestPitch14XMLMXLAndFileEntrypoints(t *testing.T) {
	t.Parallel()
	f := pitch14Rich()
	for _, tw := range []bool{false, true} {
		text := f.partwise()
		if tw {
			text = f.timewise()
		}
		doc := decodeText(t, text)
		mxl := mxlBytes(t, doc)
		var first *musicxml.Result
		for _, q := range []struct {
			name string
			call func() (*musicxml.Result, error)
		}{{"document", func() (*musicxml.Result, error) { return musicxml.Import(doc) }}, {"XML", func() (*musicxml.Result, error) { return musicxml.ImportXML(strings.NewReader(text)) }}, {"MXL", func() (*musicxml.Result, error) { return musicxml.ImportMXL(bytes.NewReader(mxl)) }}, {"file", func() (*musicxml.Result, error) { return musicxml.ImportFile(writeFile(t, "pitch.mxl", mxl)) }}} {
			r, e := q.call()
			require.NoError(t, e, q.name)
			if first == nil {
				first = r
			} else {
				assert.True(t, first.Notation.Equal(r.Notation), q.name)
			}
			assert.NotEmpty(t, pitch14Queries(t, r.Notation))
		}
	}
}
