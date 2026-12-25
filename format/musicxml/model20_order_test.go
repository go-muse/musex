package musicxml_test

import (
	"errors"
	"math"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	mx "github.com/go-muse/musicxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Model order is P3, P2, P1; callback admission follows P1, P2, P3.
// P4 is in the roster but has no part occurrence.
func model20TimewiseCandidates(t *testing.T, values [3]float64, barrier bool) mx.Document {
	t.Helper()
	const attrs = `<attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>`
	const note = `<note><pitch><step>C</step><octave>4</octave></pitch><duration>4</duration><voice>1</voice><type>whole</type></note>`
	var text string
	text = `<score-timewise version="4.0"><part-list>`
	for _, id := range []string{"P1", "P2", "P3", "P4"} {
		text += `<score-part id="` + id + `"><part-name>Part</part-name></score-part>`
	}
	text += `</part-list><measure number="1">`
	for _, id := range []string{"P3", "P2", "P1"} {
		text += `<part id="` + id + `">` + attrs
		if barrier && id == "P2" {
			// Missing pitch/rest/unpitched is independent of the later duration.
			text += `<note><duration>4</duration><voice>1</voice><type>whole</type></note>`
		}
		text += note + `</part>`
	}
	text += `</measure></score-timewise>`
	doc := decodeText(t, text)
	tw, ok := mx.AsScoreTimewise(doc)
	require.True(t, ok)
	for i := range tw.Measure[0].Part {
		part := &tw.Measure[0].Part[i]
		index := map[string]int{"P1": 0, "P2": 1, "P3": 2}[part.ID]
		for j := len(part.Content) - 1; j >= 0; j-- {
			if part.Content[j].Note != nil {
				part.Content[j].Note.Duration = new(mx.PositiveDivisions(values[index]))
				break
			}
		}
	}
	return doc
}

func model20OrderedCallbacks(t *testing.T, rule *recordingRule) {
	t.Helper()
	last := 0
	for _, p := range rule.received() {
		assert.Greater(t, p.Ordinal, last, "callbacks are once per part in roster order")
		assert.LessOrEqual(t, p.Ordinal, 3, "absent P4 never receives a callback")
		assert.Equal(t, map[int]string{1: "P1", 2: "P2", 3: "P3"}[p.Ordinal], p.ID)
		last = p.Ordinal
	}
}

func TestModel20TimewiseCandidateAdmission(t *testing.T) {
	t.Parallel()
	const p1 = "/score-timewise/measure/part[3]/note/duration"
	const p2 = "/score-timewise/measure/part[2]/note/duration"
	const p3 = "/score-timewise/measure/part/note/duration"
	sentinel := errors.New("instrument rule refused")
	for _, tc := range []struct {
		name               string
		values             [3]float64
		barrier            bool
		failID             string
		kind               error
		path, reason, part string
	}{
		{name: "valid baseline", values: [3]float64{4, 4, 4}},
		{name: "P1 alone blocks", values: [3]float64{math.NaN(), 4, 4}, kind: musicxml.ErrInconsistent, path: p1, reason: "non-finite-model"},
		{name: "P2 alone blocks", values: [3]float64{4, math.MaxFloat64, 4}, kind: musicxml.ErrOutOfRange, path: p2, reason: "fraction-range"},
		{name: "P3 alone blocks", values: [3]float64{4, 4, math.MaxFloat64}, kind: musicxml.ErrOutOfRange, path: p3, reason: "fraction-range"},
		{name: "both admitted choose model P2", values: [3]float64{math.NaN(), math.MaxFloat64, 4}, kind: musicxml.ErrOutOfRange, path: p2, reason: "fraction-range"},
		{name: "late callback excludes P2 and P3", values: [3]float64{math.NaN(), math.MaxFloat64, math.MaxFloat64}, failID: "P2", kind: musicxml.ErrInconsistent, path: p1, reason: "non-finite-model"},
		{name: "late callback without prior numeric", values: [3]float64{4, math.MaxFloat64, math.MaxFloat64}, failID: "P2", kind: musicxml.ErrNoInstrument, part: "P2"},
		{name: "early callback preserves cause", values: [3]float64{math.NaN(), math.MaxFloat64, math.MaxFloat64}, failID: "P1", kind: musicxml.ErrNoInstrument, part: "P1"},
		{name: "independent barrier alone", values: [3]float64{4, 4, 4}, barrier: true, kind: musicxml.ErrInconsistent, part: "P2"},
		{name: "barrier excludes later numeric without prior candidate", values: [3]float64{4, math.MaxFloat64, math.MaxFloat64}, barrier: true, kind: musicxml.ErrInconsistent, part: "P2"},
		{name: "barrier preserves prior P1 and excludes P3", values: [3]float64{math.NaN(), math.MaxFloat64, math.MaxFloat64}, barrier: true, kind: musicxml.ErrInconsistent, path: p1, reason: "non-finite-model"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rule := &recordingRule{failID: tc.failID, err: sentinel}
			result, err := musicxml.Import(model20TimewiseCandidates(t, tc.values, tc.barrier), musicxml.WithInstruments(rule.rule()))
			model20OrderedCallbacks(t, rule)
			if tc.kind == nil {
				require.NoError(t, err)
				require.NotNil(t, result)
				assert.Equal(t, []musicxml.FilePart{filePart("P1", 1), filePart("P2", 2), filePart("P3", 3)}, rule.received())
				return
			}
			require.Error(t, err)
			assert.Nil(t, result)
			assert.ErrorIs(t, err, tc.kind)
			var failure *musicxml.Error
			require.ErrorAs(t, err, &failure)
			if tc.path != "" {
				require.NotNil(t, failure.Field)
				assert.Equal(t, tc.path, failure.Field.Address.Path)
				assert.Equal(t, tc.reason, failure.Reason)
				require.NotNil(t, failure.Input)
				ranks := map[string]int{}
				for i, f := range failure.Input.Fields() {
					ranks[f.Address.Path] = i
				}
				require.Contains(t, ranks, p1)
				if !tc.barrier {
					require.Contains(t, ranks, p2)
					assert.Less(t, ranks[p2], ranks[p1], "numeric selection differs from roster order")
				}
			} else {
				assert.Equal(t, tc.part, failure.Place.PartID)
				assert.NotEqual(t, "fraction-range", failure.Reason)
				assert.NotEqual(t, "non-finite-model", failure.Reason)
			}
			if tc.failID == "P1" {
				assert.Same(t, sentinel, failure.Cause)
				assert.ErrorIs(t, err, sentinel)
				assert.Equal(t, []musicxml.FilePart{filePart("P1", 1)}, rule.received())
			} else if tc.failID == "P2" && tc.kind == musicxml.ErrNoInstrument {
				assert.Same(t, sentinel, failure.Cause)
				assert.ErrorIs(t, err, sentinel)
				assert.Equal(t, []musicxml.FilePart{filePart("P1", 1), filePart("P2", 2)}, rule.received())
			} else if tc.failID == "P2" {
				assert.NotErrorIs(t, err, sentinel, "established numeric P1 precedes the late callback refusal")
				calls := rule.received()
				assert.NotEmpty(t, calls)
				assert.LessOrEqual(t, len(calls), 2, "no callbacks after a reached P2 refusal")
			} else if tc.name == "both admitted choose model P2" {
				calls := rule.received()
				require.GreaterOrEqual(t, len(calls), 2)
				assert.Equal(t, []musicxml.FilePart{filePart("P1", 1), filePart("P2", 2)}, calls[:2])
			}
		})
	}
}
