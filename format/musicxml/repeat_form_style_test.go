package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func form15Style(kind, typ, body string) string {
	return attributes(`<measure-style><` + kind + ` type="` + typ + `">` + body + `</` + kind + `></measure-style>`)
}

func TestForm15MeasureRepeatIsDisplayNotGeneratedMusic(t *testing.T) {
	t.Parallel()
	for _, tw := range []bool{false, true} {
		t.Run(map[bool]string{false: "partwise", true: "timewise"}[tw], func(t *testing.T) {
			t.Parallel()
			f := onePart(form15Bar("1", form15Style("measure-repeat", "start", "1"), form15Note("a")), form15Bar("2", form15Note("b")), form15Bar("3", form15Style("measure-repeat", "stop", "99"), form15Note("c")))
			r, form := form15Read(t, f, tw)
			require.Len(t, form.Styles, 2)
			assert.Equal(t, new(uint64(1)), form.Styles[0].Count)
			assert.Equal(t, new(uint64(99)), form.Styles[1].Count)
			require.Len(t, form.StyleRegions, 1)
			region := form.StyleRegions[0]
			assert.Equal(t, form.Styles[0].Node, region.Start)
			assert.Equal(t, form.Styles[1].Node, region.Stop)
			assert.Equal(t, form15IDs(t, r.Notation, "a", "b"), region.Notes)
			assert.NotContains(t, region.Notes, notationID(t, r.Notation, "c"))
			form15Status(t, region.Coverage, score.ResolutionResolved, "")
			form15Status(t, region.Material, score.ResolutionResolved, "")
			form15Status(t, region.Sample, score.ResolutionUnavailable, "form-style-sample-unavailable")
			assert.Nil(t, region.SampleMeasures)
			_, d := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
			p := form15Local(t, d)
			assert.True(t, p.Complete)
			form15Route(t, r.Notation, p, "a", "b", "c")
		})
	}
}

func TestForm15MeasureRepeatSampleAndLargeCount(t *testing.T) {
	t.Parallel()
	for _, count := range []string{"1", "18446744073709551615"} {
		t.Run(count, func(t *testing.T) {
			t.Parallel()
			_, f := form15Read(t, onePart(form15Bar("1", form15Note("sample")), form15Bar("2", form15Style("measure-repeat", "start", count), form15Note("a")), form15Bar("3", form15Style("measure-repeat", "stop", ""), form15Note("b"))), false)
			require.Len(t, f.StyleRegions, 1)
			region := f.StyleRegions[0]
			if count == "1" {
				form15Status(t, region.Sample, score.ResolutionResolved, "")
				assert.Equal(t, []score.StructureID{f.Measures[0].Node}, region.SampleMeasures)
			} else {
				form15Status(t, region.Sample, score.ResolutionUnavailable, "form-style-sample-unavailable")
				assert.Nil(t, region.SampleMeasures)
			}
		})
	}
}

func TestForm15BeatRepeatPreservesDotsVoicesAndStopBoundary(t *testing.T) {
	t.Parallel()
	f := onePart(meas("1", attributes(divisions("4"), timeSig("2", "4"), `<staves>2</staves>`, `<measure-style number="1"><beat-repeat type="start" slashes="3" use-dots="no"><slash-type>eighth</slash-type><slash-dot/><slash-dot/><except-voice>2</except-voice><except-voice>2</except-voice></beat-repeat></measure-style>`), form15Note("a").withStaff("1"), backup("4"), form15Note("except").withVoice("2").withStaff("1"), form15Note("other-staff").withVoice("2").withStaff("2")),
		form15Bar("2", attributes(`<measure-style number="1"><beat-repeat type="stop" slashes="1" use-dots="yes"><slash-type>quarter</slash-type><slash-dot/><except-voice>1</except-voice></beat-repeat></measure-style>`), form15Note("stop").withStaff("1")))
	r, d := form15Read(t, f, false)
	require.Len(t, d.Styles, 2)
	s := d.Styles[0]
	assert.Equal(t, "beat-repeat", s.Kind)
	assert.Equal(t, new(uint64(3)), s.Slashes)
	assert.Equal(t, new("no"), s.UseDots)
	assert.Equal(t, new("eighth"), s.SlashType)
	assert.Equal(t, []string{"2", "2"}, s.ExceptVoices)
	require.Len(t, s.SlashDots, 2)
	assert.NotEqual(t, s.SlashDots[0], s.SlashDots[1])
	assert.Equal(t, new("1"), s.Number)
	require.Len(t, d.StyleRegions, 1)
	region := d.StyleRegions[0]
	assert.Equal(t, form15IDs(t, r.Notation, "a", "except"), region.Notes)
	assert.Equal(t, form15IDs(t, r.Notation, "except"), region.ExceptedNotes)
	form15Status(t, region.Sample, score.ResolutionUnavailable, "form-style-sample-unavailable")
	_, pd := form15Performance(t, r.Notation, musicxml.PerformanceOptions{})
	p := form15Local(t, pd)
	form15Route(t, r.Notation, p, "a", "except", "other-staff", "stop")
	// The stop's own raw fields survive although they no longer select style.
	assert.Equal(t, new("yes"), d.Styles[1].UseDots)
	assert.Len(t, d.Styles[1].SlashDots, 1)
}

func TestForm15StylesWithoutMaterialOrWithConflictingBounds(t *testing.T) {
	t.Parallel()
	t.Run("empty written material", func(t *testing.T) {
		t.Parallel()
		_, f := form15Read(t, onePart(form15Bar("1", form15Style("measure-repeat", "start", "1")), form15Bar("2", form15Style("measure-repeat", "stop", ""))), false)
		require.Len(t, f.StyleRegions, 1)
		r := f.StyleRegions[0]
		assert.Nil(t, r.Notes)
		form15Status(t, r.Material, score.ResolutionMissing, "form-style-material-missing")
		form15Status(t, r.Sample, score.ResolutionUnavailable, "form-style-sample-unavailable")
	})
	t.Run("unclosed extends only established end", func(t *testing.T) {
		t.Parallel()
		r, f := form15Read(t, onePart(form15Bar("1", form15Style("measure-repeat", "start", "1"), form15Note("a")), form15Bar("2", form15Note("b"))), false)
		require.Len(t, f.StyleRegions, 1)
		v := f.StyleRegions[0]
		assert.Zero(t, v.Stop)
		require.NotNil(t, v.To)
		assert.Equal(t, f.Measures[1].Node, v.To.Measure)
		assert.Equal(t, "end", v.To.Edge)
		assert.Equal(t, form15IDs(t, r.Notation, "a", "b"), v.Notes)
	})
	t.Run("overlap has no invented pairing", func(t *testing.T) {
		t.Parallel()
		_, f := form15Read(t, onePart(form15Bar("1", form15Style("measure-repeat", "start", "1"), form15Note("a")), form15Bar("2", form15Style("measure-repeat", "start", "1"), form15Note("b")), form15Bar("3", form15Style("measure-repeat", "stop", ""), form15Note("c"))), false)
		require.NotEmpty(t, f.StyleRegions)
		for _, r := range f.StyleRegions {
			assert.NotEqual(t, score.ResolutionResolved, r.Coverage.Resolution)
			assert.Equal(t, "form-style-bounds-unavailable", r.Coverage.Reason)
		}
	})
	t.Run("unknown staff not all staves", func(t *testing.T) {
		t.Parallel()
		_, f := form15Read(t, onePart(form15Bar("1", attributes(`<measure-style number="0"><measure-repeat type="start">1</measure-repeat></measure-style>`), form15Note("a"))), false)
		require.Len(t, f.Styles, 1)
		assert.NotEqual(t, score.ResolutionResolved, f.Styles[0].ScopeReading.Resolution)
		require.NotEmpty(t, f.StyleRegions)
		assert.NotEqual(t, score.ResolutionResolved, f.StyleRegions[0].Membership.Resolution)
	})
}
