package musicxml

import (
	"github.com/go-muse/musex/duration"

	gomusicxml "github.com/go-muse/musicxml"
)

// content is one element of the musical data of a measure: the fields of
// ScorePartwisePartMeasureContent and ScoreTimewiseMeasurePartContent, which
// are the same. The elements themselves are not copied.
type content struct {
	Note        *gomusicxml.Note
	Backup      *gomusicxml.Backup
	Forward     *gomusicxml.Forward
	Direction   *gomusicxml.Direction
	Attributes  *gomusicxml.Attributes
	Harmony     *gomusicxml.Harmony
	FiguredBass *gomusicxml.FiguredBass
	Print       *gomusicxml.Print
	Sound       *gomusicxml.Sound
	Listening   *gomusicxml.Listening
	Barline     *gomusicxml.Barline
	Grouping    *gomusicxml.Grouping
	Link        *gomusicxml.Link
	Bookmark    *gomusicxml.Bookmark
}

// measureInput is one measure of a file part: the measure element, whose
// attributes apply to the measure of every part of a timewise document, and
// the musical data of the part in it.
type measureInput struct {
	element  any // *ScorePartwisePartMeasure or *ScoreTimewiseMeasure
	number   string
	implicit bool
	content  []content
}

// partInput is a file part: a score-part of the part-list and the measures of
// its part. A score-part without a part has no measures and hasPart false.
type partInput struct {
	scorePart *gomusicxml.ScorePart
	ordinal   int
	hasPart   bool
	measures  []measureInput
}

// docInput is a score document represented as file parts with measures; both
// kinds of document are represented the same way (П-2).
type docInput struct {
	partList *gomusicxml.PartList
	header   []child
	parts    []*partInput
}

// scoreParts returns the score-parts of the part-list in document order.
func scoreParts(pl *gomusicxml.PartList) []*gomusicxml.ScorePart {
	var out []*gomusicxml.ScorePart
	for _, c := range pl.Content {
		if c.ScorePart != nil {
			out = append(out, c.ScorePart)
		}
	}
	return out
}

// newParts returns the file parts of the part-list and the index of their
// ordinals by id. It refuses a repeated score-part id (П-9).
func newParts(pl *gomusicxml.PartList) ([]*partInput, map[string]*partInput, error) {
	var parts []*partInput
	byID := make(map[string]*partInput)
	for i, sp := range scoreParts(pl) {
		p := &partInput{scorePart: sp, ordinal: i + 1}
		if _, dup := byID[sp.ID]; dup {
			return nil, nil, &Error{Kind: ErrInconsistent, Place: partPlace(sp.ID, p.ordinal)}
		}
		byID[sp.ID] = p
		parts = append(parts, p)
	}
	return parts, byID, nil
}

// partPlace returns the place of the file part with the id id and the ordinal
// ordinal.
func partPlace(id string, ordinal int) Place {
	return Place{Level: LevelPart, PartID: id, PartOrdinal: ordinal}
}

// partwiseInput represents a partwise document and makes the checks of the
// part references before the walk (П-9, П-34).
func partwiseInput(doc *gomusicxml.ScorePartwise) (*docInput, error) {
	parts, byID, err := newParts(&doc.PartList)
	if err != nil {
		return nil, err
	}
	for i := range doc.Part {
		if _, ok := byID[doc.Part[i].ID]; !ok {
			return nil, &Error{Kind: ErrInconsistent, Place: partPlace(doc.Part[i].ID, 0)}
		}
	}
	seen := make(map[string]bool)
	for i := range doc.Part {
		pp := &doc.Part[i]
		if seen[pp.ID] {
			p := byID[pp.ID]
			return nil, &Error{Kind: ErrInconsistent, Place: partPlace(pp.ID, p.ordinal)}
		}
		seen[pp.ID] = true
		p := byID[pp.ID]
		p.hasPart = true
		for j := range pp.Measure {
			m := &pp.Measure[j]
			mi := measureInput{element: m, number: m.Number, implicit: isYes(m.Implicit)}
			for _, c := range m.Content {
				mi.content = append(mi.content, content(c))
			}
			p.measures = append(p.measures, mi)
		}
	}
	if !anyMeasures(parts) {
		return nil, &Error{Kind: ErrInconsistent}
	}
	return &docInput{partList: &doc.PartList, header: nodeOf(doc).children(), parts: parts}, nil
}

// timewiseInput represents a timewise document as partwise (musicxml.op-3)
// and makes the checks of the part references before the walk (П-9, П-34).
// A file part is a score-part whose part is in at least one measure; it has
// every measure of the document, an empty one where its part is absent. A
// score-part whose part is in no measure has no measures and hasPart false,
// as a score-part without a part of a partwise document.
func timewiseInput(doc *gomusicxml.ScoreTimewise) (*docInput, error) {
	parts, byID, err := newParts(&doc.PartList)
	if err != nil {
		return nil, err
	}
	for i := range doc.Measure {
		for j := range doc.Measure[i].Part {
			id := doc.Measure[i].Part[j].ID
			if _, ok := byID[id]; !ok {
				return nil, &Error{Kind: ErrInconsistent, Place: partPlace(id, 0)}
			}
		}
	}
	for i := range doc.Measure {
		m := &doc.Measure[i]
		seen := make(map[string]bool)
		for j := range m.Part {
			id := m.Part[j].ID
			if seen[id] {
				p := byID[id]
				return nil, &Error{Kind: ErrInconsistent, Place: Place{
					Level:          LevelMeasure,
					PartID:         id,
					PartOrdinal:    p.ordinal,
					MeasureOrdinal: i + 1,
					MeasureNumber:  m.Number,
					Bar:            -1,
					Offset:         duration.Origin(),
				}}
			}
			seen[id] = true
		}
	}
	for i := range doc.Measure {
		for j := range doc.Measure[i].Part {
			byID[doc.Measure[i].Part[j].ID].hasPart = true
		}
	}
	for i := range doc.Measure {
		m := &doc.Measure[i]
		inPart := make(map[string]*gomusicxml.ScoreTimewiseMeasurePart)
		for j := range m.Part {
			inPart[m.Part[j].ID] = &m.Part[j]
		}
		for _, p := range parts {
			if !p.hasPart {
				continue
			}
			mi := measureInput{element: m, number: m.Number, implicit: isYes(m.Implicit)}
			if mp, ok := inPart[p.scorePart.ID]; ok {
				for _, c := range mp.Content {
					mi.content = append(mi.content, content(c))
				}
			}
			p.measures = append(p.measures, mi)
		}
	}
	if !anyMeasures(parts) {
		return nil, &Error{Kind: ErrInconsistent}
	}
	return &docInput{partList: &doc.PartList, header: nodeOf(doc).children(), parts: parts}, nil
}

// anyMeasures reports whether a part of parts has a measure.
func anyMeasures(parts []*partInput) bool {
	for _, p := range parts {
		if len(p.measures) > 0 {
			return true
		}
	}
	return false
}

// isYes reports whether the yes-no value v is given as yes.
func isYes(v *gomusicxml.YesNo) bool {
	return v != nil && *v == gomusicxml.YesNoYes
}
