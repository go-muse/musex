package musicxml

import (
	"cmp"
	"reflect"
	"slices"
	"strconv"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/track"

	gomusicxml "github.com/go-muse/musicxml"
)

// sourceElement records the parsed model's tree, including choice order. It
// exists only while importing; no reflection value escapes into Notation.
type sourceElement struct {
	exact        exactInput
	inputFields  map[string]InputField
	checked      *checkedTime
	measure      int
	name         string
	value        reflect.Value
	parent       *sourceElement
	children     []*sourceElement
	path         []SourceStep
	id           score.StructureID
	part         *notationPart
	point        *score.StructurePoint
	voice, staff score.StructureBinding
	order        int
}
type noteAddress struct{ measure, index int }
type sourceProjection struct {
	evidence []noteAddress
	source   noteAddress
	place    track.Place
	slot     int
	voice    voiceKey
}
type notationPart struct {
	execution   *partState
	id          score.StructureID
	raw         *sourceElement
	input       *partInput
	voices      map[string]score.StructureID
	layers      map[int]score.StructureID
	staves      map[uint64]score.StructureID
	measures    map[int]*sourceElement
	notes       map[noteAddress]*sourceElement
	count       *uint64
	declaration score.StructureID
	order       uint64
}
type notationBuilder struct {
	authoredNodeIndex map[score.StructureID]int
	pitchReferences   map[score.StructureID]StructureReference
	pitchRelations    map[score.StructureID]score.StructureRelation
	rhythmNotes       map[rhythmNoteContext][]NoteMaterial
	rhythmMeasures    map[*notationPart][]MeasureNotation
	rhythmStaffCounts map[score.StructureID]uint64
	reportElements    map[reportSourceKey][]*sourceElement
	reportCursor      map[reportSourceKey]int
	reportUsed        map[*sourceElement]bool
	reportRetained    map[*sourceElement]bool
	chordHeads        map[score.StructureID]score.StructureID
	chordRelations    map[score.StructureID]int
	definitions       map[string][]score.StructureID
	instruments       map[*notationPart][]score.StructureID
	contextIndex      map[score.StructureID]int
	state             *notationState
	data              score.StructureData
	root              *sourceElement
	elements          []*sourceElement
	parts             map[string]*notationPart
	byNode            map[score.StructureID]*sourceElement
	occurrences       map[score.StructureID]int
	next              score.StructureID
}

func sourceTree(name string, v reflect.Value, parent *sourceElement, path []SourceStep, all *[]*sourceElement) *sourceElement {
	e := &sourceElement{name: name, value: v, parent: parent, path: path, order: len(*all)}
	*all = append(*all, e)
	n := node{value: v}
	children := n.children()
	// Required simple strings represent a value even when empty. Optional
	// children are pointers in the generated model.
	ev := n.elem()
	if ev.IsValid() {
		if meta := metaOf(ev.Type()); meta != nil {
			children = nil
			for _, f := range meta.children {
				fv := ev.FieldByIndex(f.index)
				if f.kind == fieldContent {
					for i := range fv.Len() {
						for _, variant := range f.variants {
							vv := fv.Index(i).Field(variant.index)
							if present(vv) {
								children = append(children, child{name: variant.name, value: vv})
								break
							}
						}
					}
				} else if fv.Kind() == reflect.Slice {
					for i := range fv.Len() {
						children = append(children, child{name: f.name, value: fv.Index(i)})
					}
				} else if fv.Kind() != reflect.Pointer || !fv.IsNil() {
					children = append(children, child{name: f.name, value: fv})
				}
			}
		}
	}
	counts := make(map[string]int)
	for _, c := range children {
		counts[c.name]++
		p := append(slices.Clone(path), SourceStep{Element: c.name, Ordinal: counts[c.name]})
		e.children = append(e.children, sourceTree(c.name, c.value, e, p, all))
	}
	return e
}
func (e *sourceElement) child(name string) *sourceElement {
	for _, c := range e.children {
		if c.name == name {
			return c
		}
	}
	return nil
}
func (e *sourceElement) field(name string) reflect.Value {
	v := (node{value: e.value}).elem()
	if v.IsValid() {
		return v.FieldByName(name)
	}
	return reflect.Value{}
}
func scalar(v reflect.Value) reflect.Value {
	for v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	return v
}
func valueText(v reflect.Value) string {
	v = scalar(v)
	if !v.IsValid() {
		return ""
	}
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Uint, reflect.Uint64, reflect.Uint32:
		return strconv.FormatUint(v.Uint(), 10)
	case reflect.Int, reflect.Int64, reflect.Int32:
		return strconv.FormatInt(v.Int(), 10)
	case reflect.Float64, reflect.Float32:
		return strconv.FormatFloat(v.Float(), 'g', -1, 64)
	case reflect.Struct:
		f := v.FieldByName("Value")
		if f.IsValid() {
			return valueText(f)
		}
	}
	return ""
}
func fieldText(e *sourceElement, name string) *string {
	v := e.field(name)
	if !v.IsValid() || (v.Kind() == reflect.Pointer && v.IsNil()) {
		return nil
	}
	return new(valueText(v))
}
func fieldUint(e *sourceElement, name string) *uint64 {
	v := scalar(e.field(name))
	if !v.IsValid() {
		return nil
	}
	switch v.Kind() {
	case reflect.Uint64, reflect.Uint, reflect.Uint32:
		return new(v.Uint())
	case reflect.Int64, reflect.Int, reflect.Int32:
		if v.Int() >= 0 {
			return new(uint64(v.Int()))
		}
	}
	return nil
}
func fieldBool(e *sourceElement, name string) *bool {
	v := fieldText(e, name)
	if v == nil {
		return nil
	}
	return new(*v == "yes")
}
func directText(e *sourceElement, name string) *string {
	if c := e.child(name); c != nil {
		return new(valueText(c.value))
	}
	return nil
}
func directUint(e *sourceElement, name string) *uint64 {
	if c := e.child(name); c != nil {
		v := scalar(c.value)
		if v.IsValid() && v.Kind() == reflect.Uint64 {
			return new(v.Uint())
		}
	}
	return nil
}
func (e *sourceElement) attribute(name string) *string {
	v := (node{value: e.value}).elem()
	if !v.IsValid() {
		return nil
	}
	meta := metaOf(v.Type())
	if meta == nil {
		return nil
	}
	for _, f := range meta.attrs {
		if f.name == name {
			fv := v.FieldByIndex(f.index)
			if fv.Kind() != reflect.Pointer || !fv.IsNil() {
				return new(valueText(fv))
			}
		}
	}
	return nil
}
func (b *notationBuilder) node(kind score.StructureKind, parent score.StructureID, staff uint64) score.StructureID {
	b.next++
	id := b.next
	b.data.Nodes = append(b.data.Nodes, score.StructureNode{ID: id, Kind: kind, Parent: parent, StaffNumber: staff})
	return id
}
func (b *notationBuilder) source(e *sourceElement, kind score.StructureKind, parent score.StructureID) score.StructureID {
	if e.id != 0 {
		return e.id
	}
	e.id = b.node(kind, parent, 0)
	b.byNode[e.id] = e
	src := StructureSource{Node: e.id, Path: slices.Clone(e.path), Voice: directText(e, "voice"), Staff: directUint(e, "staff")}
	if !referenceID(e) {
		src.XMLID = e.attribute("id")
	}
	b.state.sources = append(b.state.sources, src)
	return e.id
}

// carrier reports only the source units promised by the structural contract.
// Other descendants are materialized individually when selected by an anchor.
func (e *sourceElement) carrier() bool {
	if e.attribute("id") != nil || referenceID(e) || labelRole(e.name) != 0 {
		return true
	}
	switch e.name {
	case "repeat", "ending", "segno", "coda", "listening", "lyric", "assess", "wait", "other-listen", "sync", "other-listening", "measure-repeat", "beat-repeat", "slash-dot", "except-voice", "accidental", "for-part", "part-clef", "part-transpose", "double", "octave-shift", "staff-tuning", "scordatura", "accord", "frame", "frame-note", "fingering", "barre", "harmonic", "tie", "tied", "slur", "glissando", "slide", "fermata", "arpeggiate", "non-arpeggiate", "grace", "beam", "tuplet", "multiple-rest", "part-link", "part-list", "score-part", "part-group", "part", "measure", "score-instrument", "player", "print", "grouping", "link", "bookmark", "attributes", "backup", "divisions", "slash", "forward", "harmony", "direction", "direction-type", "sound", "barline", "measure-style", "dashes", "bracket", "wavy-line", "staff-divide", "image", "part-symbol", "staff-details", "line-detail", "staff-size", "staves", "instruments", "key", "time", "clef", "transpose", "offset":
		return true
	case "group":
		return e.parent != nil && e.parent.name == "score-part"
	case "group-link":
		return e.parent != nil && e.parent.name == "part-link"
	case "directive":
		return e.parent != nil && e.parent.name == "attributes"
	case "concert-score":
		return e.parent != nil && e.parent.name == "defaults"
	}
	if (e.name == "string" || e.name == "fret") && e.parent != nil && e.parent.name == "technical" {
		return true
	}
	return e.name == "note"
}
func referenceID(e *sourceElement) bool {
	switch e.name {
	case "part", "instrument", "midi-instrument", "instrument-change", "play", "midi-device", "instrument-link":
		return true
	}
	return false
}
func (b *notationBuilder) problem(e *sourceElement, code string, related ...score.StructureID) {
	var ids []score.StructureID
	seen := make(map[score.StructureID]bool)
	for _, id := range related {
		if id != 0 && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	slices.SortStableFunc(ids, func(a, c score.StructureID) int {
		return cmp.Compare(b.byNode[a].order, b.byNode[c].order)
	})
	b.state.problems = append(b.state.problems, StructureProblem{Node: e.id, Code: code, Related: ids})
}
func (b *notationBuilder) relation(from score.StructureID, kind score.StructureRelationKind, res score.StructureResolution, targets []score.StructureID) score.StructureID {
	id := b.node(score.StructureAnnotation, from, 0)
	b.data.Relations = append(b.data.Relations, score.StructureRelation{ID: id, Kind: kind, From: from, Resolution: res, Targets: slices.Clone(targets)})
	return id
}
func (b *notationBuilder) staff(p *notationPart, number uint64) score.StructureID {
	if id := p.staves[number]; id != 0 {
		return id
	}
	id := b.node(score.StructureStaff, p.id, number)
	p.staves[number] = id
	return id
}
func (b *notationBuilder) occurrence(e *sourceElement) {
	if e.part == nil {
		return
	}
	o := score.StructureOccurrence{Node: e.id, Part: e.part.id, Voice: e.voice, Staff: e.staff, Point: e.point}
	if i, ok := b.occurrences[e.id]; ok {
		b.data.Occurrences[i] = o
	} else {
		b.occurrences[e.id] = len(b.data.Occurrences)
		b.data.Occurrences = append(b.data.Occurrences, o)
	}
}
func (b *notationBuilder) finish(doc gomusicxml.Document, im *importer, res *Result) (*Notation, error) {
	b.state = &notationState{places: make(map[notationPlace]int), partCount: len(res.Parts)}
	b.parts = make(map[string]*notationPart)
	b.byNode = make(map[score.StructureID]*sourceElement)
	b.occurrences = make(map[score.StructureID]int)
	b.chordHeads = make(map[score.StructureID]score.StructureID)
	b.chordRelations = make(map[score.StructureID]int)
	b.contextIndex = make(map[score.StructureID]int)
	rootName := "score-partwise"
	if _, ok := doc.(*gomusicxml.ScoreTimewise); ok {
		rootName = "score-timewise"
	}
	b.root = sourceTree(rootName, reflect.ValueOf(doc), nil, []SourceStep{{Element: rootName, Ordinal: 1}}, &b.elements)
	for _, e := range b.elements {
		e.inputFields = im.cfg.inputFields
		e.exact = im.cfg.exact
	}
	for _, in := range im.doc.parts {
		b.parts[in.scorePart.ID] = &notationPart{input: in, voices: make(map[string]score.StructureID), layers: make(map[int]score.StructureID), staves: make(map[uint64]score.StructureID), measures: make(map[int]*sourceElement), notes: make(map[noteAddress]*sourceElement), count: new(uint64(1))}
	}
	for _, ps := range im.parts {
		b.parts[ps.id].execution = ps
	}
	b.header()
	// Predeclare explicit voices so reconstructed layers always follow them.
	for _, e := range b.elements {
		if e.name == "part" {
			p := b.parts[valueText(e.field("ID"))]
			if p != nil {
				b.assignPart(e, p)
			}
		}
	}
	voiceNames := make(map[*notationPart][]string)
	seenVoices := make(map[*notationPart]map[string]bool)
	for _, e := range b.elements {
		if e.part == nil || (e.name != "note" && e.name != "forward" && e.name != "direction") {
			continue
		}
		if v := directText(e, "voice"); v != nil {
			seen := seenVoices[e.part]
			if seen == nil {
				seen = make(map[string]bool)
				seenVoices[e.part] = seen
			}
			if !seen[*v] {
				seen[*v] = true
				voiceNames[e.part] = append(voiceNames[e.part], *v)
			}
		}
	}
	for _, in := range im.doc.parts {
		p := b.parts[in.scorePart.ID]
		for _, name := range voiceNames[p] {
			p.voices[name] = b.node(score.StructureVoice, p.id, 0)
		}
		b.staff(p, 1)
	}
	for _, e := range b.root.children {
		switch e.name {
		case "part":
			b.partwise(e)
		case "measure":
			b.timewise(e)
		}
	}
	b.projections(im, res)
	b.materials(im, res)
	b.rhythm()
	b.buildNoteRelations()
	b.indexDefinitions()
	b.references()
	b.buildPitchNotation(im, res)
	b.buildForm()
	b.buildTempos()
	b.buildPerformanceNotation()
	b.buildAuthored()
	b.anchors()
	b.groupingRelations()
	// Re-sort all public source lists by parsed-document position, independent
	// of the ordering required for the graph's parents and synthesized nodes.
	rank := func(id score.StructureID) int {
		if e := b.byNode[id]; e != nil {
			return e.order
		}
		return -1
	}
	slices.SortStableFunc(b.state.sources, func(a, c StructureSource) int { return cmp.Compare(rank(a.Node), rank(c.Node)) })
	b.orderLists(rank)
	codes := []string{"reference-missing", "reference-ambiguous", "reference-unavailable", "group-unmatched-start", "group-unmatched-stop", "group-ambiguous", "staff-outside-declaration", "staff-unavailable", "position-unavailable", "value-unavailable"}
	slices.SortStableFunc(b.state.problems, func(a, c StructureProblem) int {
		if d := cmp.Compare(rank(a.Node), rank(c.Node)); d != 0 {
			return d
		}
		codeRank := func(code string) int {
			i := slices.Index(codes, code)
			if i < 0 {
				return len(codes)
			}
			return i
		}
		if d := cmp.Compare(codeRank(a.Code), codeRank(c.Code)); d != 0 {
			return d
		}
		return cmp.Compare(a.Code, c.Code)
	})
	b.state.problems = slices.CompactFunc(b.state.problems, func(a, c StructureProblem) bool {
		return a.Node == c.Node && a.Code == c.Code && slices.Equal(a.Related, c.Related)
	})
	b.authoredOrderNodes()
	structure, err := score.NewStructure(b.data)
	if err != nil {
		return nil, &Error{Kind: ErrInconsistent, Cause: err}
	}
	b.state.structure = structure
	b.state.index()
	b.state.exactDivisions = make(map[score.StructureID]fraction.Fraction)
	b.state.exactPitches = make(map[score.StructureID]string)
	for _, e := range b.elements {
		if e.name == "divisions" {
			if f, err := e.exactNumber("#text"); err == nil {
				b.state.exactDivisions[e.id] = f
			}
		}
		if e.name == "note" {
			v := "0/1"
			if p := e.child("pitch"); p != nil {
				if a := p.child("alter"); a != nil {
					f, err := a.exactNumber("#text")
					if err == nil {
						v = f.String()
					} else {
						v = "unavailable"
					}
				}
			}
			b.state.exactPitches[e.id] = v
		}
	}
	// Store mathematical values in structural field order, independently of lexical Input data.
	slots, _, _ := catalogueInput(doc)
	for _, slot := range slots {
		if !slot.numeric {
			continue
		}
		f := im.cfg.inputFields[slot.path]
		if f.EffectiveNumber != nil {
			b.state.exactValues = append(b.state.exactValues, slot.path+"="+f.EffectiveNumber.Numerator+"/"+f.EffectiveNumber.Denominator)
		}
	}
	b.inputCarriers(im.cfg.snapshot)
	return &Notation{state: b.state}, nil
}
func (b *notationBuilder) assignPart(e *sourceElement, p *notationPart) {
	e.part = p
	for _, c := range e.children {
		b.assignPart(c, p)
	}
}
