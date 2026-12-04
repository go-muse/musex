package harmony

import (
	"fmt"
	"slices"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/measure"
	"github.com/go-muse/musex/meter"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/track"
)

const unlinked = -1
const ambiguous = -2

func (a *progressionAnalysis) readScore(in ProgressionRequest) error {
	sounds, err := in.Score.Sounds(in.Selection...)
	if err != nil {
		return err
	}
	parts, err := in.Score.Parts()
	if err != nil {
		return err
	}
	tracks := make(map[score.PartID]*track.Track)
	a.grid = make(map[score.PartID]measure.Grid)
	for _, id := range parts {
		if len(in.Selection) != 0 && !slices.ContainsFunc(in.Selection, func(s score.Selection) bool { return s.Part == id }) {
			continue
		}
		t, err := in.Score.Part(id)
		if err != nil {
			return err
		}
		g, err := t.Grid()
		if err != nil {
			return err
		}
		tracks[id], a.grid[id] = t, g
	}
	if err := a.readMetric(in.Metric); err != nil {
		return err
	}
	if len(a.Sections) == 0 {
		return a.connectLines(in.Links, nil, in.Score, tracks)
	}
	start, end := a.Sections[0].Start, a.Sections[len(a.Sections)-1].End
	index := make(map[NoteSource]int)
	entries := make(map[entryKey][]track.Entry)
	var tones []Tone
	for _, row := range sounds {
		if !intersects(row.Sound.Time.Start, row.Sound.Time.End, start, end) {
			continue
		}
		s := ProgressionSound{Start: row.Sound.Time.Start, End: row.Sound.Time.End}
		for _, occ := range row.Sound.Parts {
			src := NoteSource{Part: row.Part, Occurrence: occ}
			located, err := locateOccurrence(src, tracks[row.Part], a.grid[row.Part], entries)
			if err != nil {
				return err
			}
			s.Sources = append(s.Sources, located)
			index[src] = len(a.Sounds)
		}
		a.Sounds = append(a.Sounds, s)
		tones = append(tones, Tone{Note: row.Sound.Note})
	}
	if err := a.validateSources(index, tracks, in.Score); err != nil {
		return err
	}
	if err := a.connectLines(in.Links, index, in.Score, tracks); err != nil {
		return err
	}
	return a.readSoundPitches(tones)
}

type entryKey struct {
	part  score.PartID
	voice track.VoiceID
	bar   int
}

func locateOccurrence(src NoteSource, t *track.Track, grid measure.Grid, cache map[entryKey][]track.Entry) (LocatedNote, error) {
	p := src.Occurrence.Place
	key := entryKey{src.Part, p.Voice, p.Bar}
	es, ok := cache[key]
	if !ok {
		var err error
		es, err = t.Entries(p.Voice, p.Bar)
		if err != nil {
			return LocatedNote{}, err
		}
		cache[key] = es
	}
	i := slices.IndexFunc(es, func(e track.Entry) bool { return e.Place == p })
	if i < 0 {
		return LocatedNote{}, track.ErrPlace
	}
	e := es[i]
	barStart, err := grid.BarStart(p.Bar)
	if err != nil {
		return LocatedNote{}, err
	}
	offset, err := barStart.OffsetTo(e.Time.Start)
	if err != nil {
		return LocatedNote{}, err
	}
	addr, err := measure.NewAddress(p.Bar, offset)
	return LocatedNote{src, addr, e.Time.Start, e.Time.End}, err
}

func (a *progressionAnalysis) readSoundPitches(tones []Tone) error {
	observations, _, err := observe(a.sys, tones)
	if err != nil {
		return err
	}
	a.observation = observations
	if len(observations) == 0 {
		return nil
	}
	low, high := observations[0], observations[0]
	for i, o := range observations {
		a.Sounds[i].Pitch = o.pitch
		if compareHeight(o, low) < 0 {
			low = o
		}
		if compareHeight(o, high) > 0 {
			high = o
		}
	}
	if _, err := a.sys.Distance(low.pitch, high.pitch); err != nil {
		return fmt.Errorf("%w: %w", ErrRange, err)
	}
	return nil
}

func (a *progressionAnalysis) validateSources(index map[NoteSource]int, tracks map[score.PartID]*track.Track, scoreIn *score.Score) error {
	for i, section := range a.Sections {
		for j, c := range section.Choices {
			for _, src := range c.Sources {
				n, ok := index[src]
				if !ok {
					return fmt.Errorf("section %d choice %d: %w", i, j, sourceError(src, tracks, scoreIn))
				}
				s := a.Sounds[n]
				if !intersects(s.Start, s.End, section.Start, section.End) {
					return fmt.Errorf("section %d choice %d: source does not meet the section", i, j)
				}
			}
		}
	}
	return nil
}

func sourceError(src NoteSource, tracks map[score.PartID]*track.Track, scoreIn *score.Score) error {
	if _, err := scoreIn.Part(src.Part); err != nil {
		return err
	}
	if t, ok := tracks[src.Part]; ok {
		if _, err := t.Entries(src.Occurrence.Place.Voice, src.Occurrence.Place.Bar); err != nil {
			return fmt.Errorf("invalid source voice or bar: %w", err)
		}
	}
	return fmt.Errorf("source does not identify a selected occurrence: %w", track.ErrPlace)
}

type lineBoundary struct {
	part  score.PartID
	voice track.VoiceID
	time  duration.Position
}

type lineEnds struct{ incoming, outgoing []int }

func (a *progressionAnalysis) connectLines(links []LineLink, index map[NoteSource]int, scoreIn *score.Score, tracks map[score.PartID]*track.Track) error {
	a.previous = make([]int, len(a.Sounds))
	a.next = make([]int, len(a.Sounds))
	for i := range a.Sounds {
		a.previous[i], a.next[i] = unlinked, unlinked
	}
	for i, l := range links {
		from, ok := index[l.From]
		if !ok {
			return fmt.Errorf("line link %d from: %w", i, sourceError(l.From, tracks, scoreIn))
		}
		to, ok := index[l.To]
		if !ok {
			return fmt.Errorf("line link %d to: %w", i, sourceError(l.To, tracks, scoreIn))
		}
		if !a.validLineLink(l, from, to) {
			return fmt.Errorf("line link %d: incompatible attacks or conflicting link", i)
		}
		a.next[from], a.previous[to] = to, from
	}

	ends := make(map[lineBoundary]*lineEnds)
	for i, s := range a.Sounds {
		src := s.Sources[0].Source
		part, voice := src.Part, src.Occurrence.Place.Voice
		if a.previous[i] == unlinked && a.inside(s.Start) {
			b := boundaryAtSound(ends, lineBoundary{part, voice, s.Start})
			b.incoming = append(b.incoming, i)
		}
		if a.next[i] == unlinked && a.inside(s.End) {
			b := boundaryAtSound(ends, lineBoundary{part, voice, s.End})
			b.outgoing = append(b.outgoing, i)
		}
	}
	for _, b := range ends {
		a.connectBoundary(b)
	}
	return nil
}

func (a *progressionAnalysis) validLineLink(l LineLink, from, to int) bool {
	before, after := a.Sounds[from], a.Sounds[to]
	return l.From == before.Sources[0].Source && l.To == after.Sources[0].Source &&
		l.From.Part == l.To.Part && l.From.Occurrence.Place.Voice == l.To.Occurrence.Place.Voice &&
		before.End.Equal(after.Start) && before.Start.Compare(after.Start) < 0 &&
		(a.next[from] == unlinked || a.next[from] == to) && (a.previous[to] == unlinked || a.previous[to] == from)
}

func boundaryAtSound(ends map[lineBoundary]*lineEnds, key lineBoundary) *lineEnds {
	b := ends[key]
	if b == nil {
		b = &lineEnds{}
		ends[key] = b
	}
	return b
}

func (a *progressionAnalysis) connectBoundary(b *lineEnds) {
	if len(b.incoming) == 0 || len(b.outgoing) == 0 {
		return
	}
	if len(b.incoming) == 1 && len(b.outgoing) == 1 {
		from, to := b.outgoing[0], b.incoming[0]
		a.next[from], a.previous[to] = to, from
		return
	}
	for _, from := range b.outgoing {
		a.next[from] = ambiguous
	}
	for _, to := range b.incoming {
		a.previous[to] = ambiguous
	}
}

type metricKey struct {
	part score.PartID
	a, b duration.Position
}

func (a *progressionAnalysis) readMetric(pairs []MetricPair) error {
	a.metric = make(map[metricKey]string, len(pairs))
	for i, p := range pairs {
		grid, ok := a.grid[p.Part]
		if !ok {
			return fmt.Errorf("metric pair %d: %w", i, score.ErrPart)
		}
		switch p.Relation {
		case "stronger", "weaker", "equal":
		default:
			return fmt.Errorf("metric pair %d: invalid relation", i)
		}
		if !a.inside(p.A) || !a.inside(p.B) || p.A.Equal(p.B) {
			return fmt.Errorf("metric pair %d: invalid positions", i)
		}
		k := metricKey{p.Part, p.A, p.B}
		if prior, ok := a.metric[k]; ok && prior != p.Relation {
			return fmt.Errorf("metric pair %d: conflicting explicit comparison", i)
		}
		if actual := gridRelation(grid, p.A, p.B); actual != unknown && actual != p.Relation {
			return fmt.Errorf("metric pair %d: comparison conflicts with meter", i)
		}
		a.metric[k], a.metric[metricKey{p.Part, p.B, p.A}] = p.Relation, inverseRelation(p.Relation)
	}
	return nil
}

func inverseRelation(relation string) string {
	switch relation {
	case "stronger":
		return "weaker"
	case "weaker":
		return "stronger"
	default:
		return relation
	}
}

func (a *progressionAnalysis) compareMetric(part score.PartID, x, y duration.Position) MetricComparison {
	if rel, ok := a.metric[metricKey{part, x, y}]; ok {
		return MetricComparison{part, x, y, rel, "explicit"}
	}
	if rel := gridRelation(a.grid[part], x, y); rel != unknown {
		return MetricComparison{part, x, y, rel, "grid"}
	}
	return MetricComparison{part, x, y, unknown, unknown}
}

func gridRelation(g measure.Grid, a, b duration.Position) string {
	wa, wb := weightAt(g, a), weightAt(g, b)
	if wa == 0 || wb == 0 || wa == wb {
		return unknown
	}
	if wa < wb {
		return "stronger"
	}
	return "weaker"
}

func weightAt(g measure.Grid, p duration.Position) meter.Weight {
	addr, err := g.Locate(p)
	if err != nil {
		return 0
	}
	m, pos, err := g.MetricPlace(addr)
	if err != nil {
		return 0
	}
	w, err := m.WeightAt(pos)
	if err != nil || w == meter.WeightOffUnit {
		return 0
	}
	return w
}
