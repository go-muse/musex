package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformance17RetainedNoteDoesNotHideResidualChildLoss(t *testing.T) {
	t.Parallel()
	note := form15Note("a").withAttrs(` dynamics="50" pizzicato="yes"`).withLyric("la").withNotations(`<technical><pluck>p</pluck></technical><other-notation type="single">lost</other-notation>`)
	for _, tw := range []bool{false, true} {
		r, d := perf17Read(t, onePart(perf17Bar(note)), tw)
		perf17Number(t, perf17Field(t, perf17Only(t, d, "note"), "@dynamics").Value, 45, 1, "midi1-velocity")
		perf17Text(t, perf17Field(t, perf17Only(t, d, "pluck"), "#text").Value, "text", "p")
		assert.Empty(t, r.Report.ByElement(element("note/lyric")), "M18-13: exact lyric content is now retained")
		assert.Empty(t, r.Report.ByElement(element("notations/other-notation")))
		lyric := authored18RetainedTexts(t, r.Notation, "lyric", "la")
		other := authored18RetainedTexts(t, r.Notation, "other-notation", "lost")
		assert.Equal(t, notationID(t, r.Notation, "a"), lyric[0].Note)
		assert.Equal(t, lyric[0].Note, other[0].Owner)
		assert.Equal(t, notationID(t, r.Notation, "P1"), lyric[0].Part)
		assert.Equal(t, lyric[0].Part, other[0].Part)
		for _, entry := range r.Report.ByKind(musicxml.EntryLoss) {
			assert.NotEqual(t, element("measure/note"), entry.Element)
			assert.NotEqual(t, element("technical/pluck"), entry.Element)
			if entry.Element == element("note/notations") {
				for _, c := range entry.Components {
					assert.NotEqual(t, child("other-notation"), c, "partial child loss is not duplicated as whole loss at parent")
				}
			}
		}
	}
}
func TestPerformance17RetainedUnknownFieldsAndOpenTextAreNotLosses(t *testing.T) {
	t.Parallel()
	f := onePart(perf17Bar(`<sound pizzicato="future"><play><other-play type="author">opaque</other-play></play></sound>`, form15Note("a").withNotations(`<technical><other-technical smufl="customGlyph">author</other-technical></technical>`)))
	r, d := perf17Read(t, f, false)
	unknown := perf17Field(t, perf17Only(t, d, "sound"), "@pizzicato")
	require.NotNil(t, unknown.Raw)
	assert.Equal(t, "future", unknown.Raw.Text)
	assert.Nil(t, unknown.Value)
	assert.Equal(t, "performance-token-unknown", unknown.Reading.Reason)
	perf17Text(t, perf17Field(t, perf17Only(t, d, "other-play"), "#text").Value, "text", "opaque")
	perf17Text(t, perf17Field(t, perf17Only(t, d, "other-technical"), "#text").Value, "text", "author")
	for _, path := range []string{"measure/sound", "sound/play", "play/other-play", "notations/technical", "technical/other-technical"} {
		for _, entry := range r.Report.ByElement(element(path)) {
			assert.NotEqual(t, musicxml.EntryLoss, entry.Kind, path)
		}
	}
	off, offData := perf17Read(t, f, false, musicxml.WithReport(false))
	assert.Empty(t, off.Report.Entries())
	assert.True(t, r.Notation.Equal(off.Notation))
	assert.Equal(t, d, offData)
}
