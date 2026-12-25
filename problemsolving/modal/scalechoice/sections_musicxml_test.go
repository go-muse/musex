package scalechoice_test

import (
	"strings"
	"testing"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/problemsolving/modal/scalechoice"
	"github.com/go-muse/musex/settings"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/track"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tiny synthetic documents are isolated exercises, not excerpts of
// published music. No external files or network resources are consulted.
func sectionXML(bodyA, bodyB string) string {
	return `<?xml version="1.0"?><score-partwise version="4.0"><part-list><score-part id="A"><part-name>Clarinet in B-flat</part-name></score-part><score-part id="B"><part-name>Second part</part-name></score-part></part-list><part id="A">` + bodyA + `</part><part id="B">` + bodyB + `</part></score-partwise>`
}
func sectionImport(t *testing.T, text string, options ...musicxml.Option) *musicxml.Result {
	t.Helper()
	options = append(options, musicxml.WithInitialTempo(tempo.MustNewQuarter(fraction.MustNew(60, 1))))
	result, err := musicxml.ImportXML(strings.NewReader(text), options...)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Score)
	require.Len(t, result.Parts, 2)
	return result
}

func TestSectionsMusicXMLAndGoPolymeterTiesUseGlobalPositions(t *testing.T) {
	t.Parallel()
	a := `<measure number="1"><attributes><divisions>1</divisions><time><beats>3</beats><beat-type>4</beat-type></time></attributes><note><pitch><step>C</step><octave>4</octave></pitch><duration>3</duration><tie type="start"/><voice>1</voice><type>half</type><dot/><notations><tied type="start"/></notations></note></measure><measure number="2"><note><pitch><step>C</step><octave>4</octave></pitch><duration>1</duration><tie type="stop"/><voice>1</voice><type>quarter</type><notations><tied type="stop"/></notations></note><note><pitch><step>D</step><octave>4</octave></pitch><duration>1</duration><voice>1</voice><type>quarter</type></note></measure>`
	b := `<measure number="1"><attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes><note><pitch><step>E</step><octave>4</octave></pitch><duration>4</duration><voice>1</voice><type>whole</type></note></measure>`
	imported := sectionImport(t, sectionXML(a, b))
	p := sectionTrack(3, 4, 2)
	v := p.MustVoices()[0]
	p = p.MustEdit(track.Edit{Bars: []track.BarEdit{
		{Voice: v, Bar: 1, Events: []*event.Event{sectionEvent(pitched("C", 4, settings.Standard()), 3, 4, event.Marks{Ties: []int{0}})}},
		{Voice: v, Bar: 2, Events: []*event.Event{sectionEvent(pitched("C", 4, settings.Standard()), 1, 4, event.Marks{}), sectionEvent(pitched("D", 4, settings.Standard()), 1, 4, event.Marks{})}},
	}})
	q := sectionWrite(sectionTrack(4, 4, 1), 1, sectionEvent(pitched("E", 4, settings.Standard()), 1, 1, event.Marks{}))
	goScore, _ := sectionScore(p, q)
	sections := []scalechoice.Section{sectionRange(3, 4, 1, 1), sectionRange(1, 1, 5, 4)}
	fromXML, err := scalechoice.AnalyzeSections(imported.Score, sections, scalechoice.Classical(), opts())
	require.NoError(t, err)
	fromGo := scalechoice.MustAnalyzeSections(goScore, sections, scalechoice.Classical(), opts())
	require.Len(t, fromXML.Rows(), 2)
	for i, row := range fromXML.Rows() {
		other := fromGo.Rows()[i]
		sectionAnalysisEqual(t, other.Analysis, row.Analysis)
		require.Len(t, row.Sounds, len(other.Sounds))
		for j, sound := range row.Sounds {
			want := other.Sounds[j].Sound
			got := sound.Sound
			assert.True(t, got.Time.Start.Equal(want.Time.Start))
			assert.True(t, got.Time.End.Equal(want.Time.End))
			assert.True(t, got.Note.Equal(want.Note))
			require.Len(t, got.Parts, len(want.Parts))
			for k, place := range got.Parts {
				assert.Equal(t, want.Parts[k].Place.Bar, place.Place.Bar)
				assert.Equal(t, want.Parts[k].Place.Index, place.Place.Index)
				assert.Equal(t, want.Parts[k].NoteIndex, place.NoteIndex)
			}
		}
	}
	rows := fromXML.Rows()
	require.Len(t, rows[0].Sounds, 2)
	require.Len(t, rows[0].Sounds[0].Sound.Parts, 2)
	assert.Equal(t, 2, rows[0].Sounds[0].Sound.Parts[1].Place.Bar)
	assert.Equal(t, 1, rows[0].Sounds[1].Sound.Parts[0].Place.Bar)
	ids := imported.Score.MustParts()
	assert.True(t, rows[0].Sounds[0].Part == ids[0])
	assert.True(t, rows[0].Sounds[1].Part == ids[1])
	assert.True(t, rows[0].Sounds[0].Sound.Parts[0].Place.Voice == imported.Parts[0].Track.MustVoices()[0])
	assert.Equal(t, "D", notesText(rows[1].Analysis.Notes()))
	assert.Equal(t, 2, rows[1].Sounds[0].Sound.Parts[0].Place.Bar)
	assert.Equal(t, 1, rows[1].Sounds[0].Sound.Parts[0].Place.Index)
}

func TestSectionsMusicXMLUsesPreparedPitchModeAndFallback(t *testing.T) {
	t.Parallel()
	baseA := `<measure number="1"><attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time><transpose>TRANSPOSE</transpose></attributes><note><pitch><step>C</step><octave>5</octave></pitch><duration>4</duration><type>whole</type></note></measure>`
	b := `<measure number="1"><attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes><note><pitch><step>E</step><octave>4</octave></pitch><duration>4</duration><type>whole</type></note></measure>`
	for _, tc := range []struct {
		name, transpose, want string
		options               []musicxml.Option
		mode                  musicxml.PitchMode
	}{
		{"default sounding", "<diatonic>-1</diatonic><chromatic>-2</chromatic>", "B-1 E", nil, musicxml.PitchSounding},
		{"explicit sounding", "<diatonic>-1</diatonic><chromatic>-2</chromatic>", "B-1 E", []musicxml.Option{musicxml.WithPitchMode(musicxml.PitchSounding)}, musicxml.PitchSounding},
		{"written", "<diatonic>-1</diatonic><chromatic>-2</chromatic>", "C E", []musicxml.Option{musicxml.WithPitchMode(musicxml.PitchWritten)}, musicxml.PitchWritten},
		{"fallback without diatonic", "<chromatic>-2</chromatic>", "C E", nil, musicxml.PitchWritten},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			imported := sectionImport(t, sectionXML(strings.ReplaceAll(baseA, "TRANSPOSE", tc.transpose), b), tc.options...)
			assert.Equal(t, tc.mode, imported.Parts[0].PitchMode)
			wantSecond := musicxml.PitchSounding
			if tc.name == "written" {
				wantSecond = musicxml.PitchWritten
			}
			assert.Equal(t, wantSecond, imported.Parts[1].PitchMode)
			r, err := scalechoice.AnalyzeSections(imported.Score, []scalechoice.Section{sectionRange(0, 1, 1, 1)}, scalechoice.Classical(), opts())
			require.NoError(t, err)
			row := r.Rows()[0]
			require.Len(t, row.Sounds, 2)
			assert.Equal(t, tc.want, notesText(row.Analysis.Notes()))
			wantOctave := 4
			if tc.mode == musicxml.PitchWritten {
				wantOctave = 5
			}
			assert.Equal(t, wantOctave, row.Sounds[0].Sound.Note.MustASPN())
			assert.Equal(t, 4, row.Sounds[1].Sound.Note.MustASPN())
			original := imported.Score.MustSounds()
			directNotes := []note.Note{original[0].Sound.Note, original[1].Sound.Note}
			direct := scalechoice.MustAnalyzeSet(directNotes, scalechoice.Classical(), opts())
			sectionAnalysisEqual(t, direct, row.Analysis)
		})
	}
}
