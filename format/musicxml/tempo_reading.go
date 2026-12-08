package musicxml

import (
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/score"
	"github.com/go-muse/musex/tempo"
	"github.com/go-muse/musex/tempo/term"
	"github.com/go-muse/musex/tuplet"

	gomusicxml "github.com/go-muse/musicxml"
)

func tempoRat(f fraction.Fraction) *big.Rat { r, _ := f.BigRat(); return r }
func tempoFraction(r *big.Rat) (*fraction.Fraction, string) {
	if r.Num().BitLen() > 65536 || r.Denom().BitLen() > 65536 {
		return nil, "tempo-arithmetic-limit"
	}
	f, e := fraction.FromBigRat(r)
	if e != nil {
		return nil, "tempo-number-range"
	}
	return new(f), ""
}
func tempoBad(reason string, ids ...score.StructureID) FormStatus {
	return formUnavailable(reason, ids...)
}
func tempoAbsentNumber() TempoNumber { return TempoNumber{Kind: "absent", Reading: formResolved()} }
func readTempoWords(raw string) (TempoReading, bool) {
	r := TempoReading{Form: "words", Profile: "musicxml-tempo-words-v1", Number: tempoAbsentNumber(), RelationBasis: "absent", RelationReading: formResolved(), Reading: formResolved()}
	if !utf8.ValidString(raw) {
		return r, false
	}
	text := strings.Join(strings.FieldsFunc(raw, func(c rune) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }), " ")
	for _, c := range []struct{ text, command string }{{"a tempo", "a-tempo"}, {"Tempo I", "tempo-i"}, {"accelerando", "accelerando"}, {"ritardando", "ritardando"}, {"ritenuto", "ritenuto"}} {
		if strings.EqualFold(text, c.text) {
			r.Command = c.command
			if c.command == "ritenuto" {
				r.Reading = formStatus(score.ResolutionAmbiguous, "tempo-ritenuto-ambiguous")
			}
			return r, true
		}
	}
	profiles := []string{"english-wikipedia", "russian-wikipedia", "japanese-metronome", "german-metronome", "french-metronome", "maelzel-metronome", "metronome-1950", "electronic-metronome"}
	for i, l := range term.BuiltIn() {
		if t, e := l.Parse(text); e == nil {
			r.Terms = append(r.Terms, TempoTermReading{Profile: profiles[i], Term: t})
		}
	}
	return r, len(r.Terms) > 0
}
func tempoDecimalToken(s string) bool {
	if s == "" {
		return false
	}
	dot := false
	digits := 0
	for i, c := range s {
		if c == '.' && !dot && i > 0 && i < len(s)-1 {
			dot = true
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
		digits++
	}
	return digits > 0
}
func readTempoNumber(raw string) TempoNumber {
	n := TempoNumber{Kind: "unknown", Raw: new(raw), Reading: tempoBad("tempo-number-invalid")}
	s := strings.Trim(raw, " \t\r\n")
	parts := []string{s}
	for _, prefix := range []string{"ca.", "c.", "~", "≈"} {
		if strings.HasPrefix(s, prefix) {
			n.Kind = "approximate"
			parts = []string{strings.Trim(s[len(prefix):], " \t\r\n")}
			break
		}
	}
	if n.Kind == "unknown" {
		if tempoDecimalToken(s) {
			n.Kind = "exact"
		} else {
			for _, sep := range []string{"-", "–"} {
				if strings.Count(s, sep) == 1 {
					parts = strings.Split(s, sep)
					n.Kind = "range"
					break
				}
			}
		}
	}
	for i := range parts {
		parts[i] = strings.Trim(parts[i], " \t\r\n")
		if !tempoDecimalToken(parts[i]) {
			n.Kind = "unknown"
			return n
		}
	}
	if n.Kind == "unknown" {
		return n
	}
	var values []*fraction.Fraction
	for _, v := range parts {
		if len(v) > 22000 {
			n.Reading = tempoBad("tempo-arithmetic-limit")
			return n
		}
		rat, ok := new(big.Rat).SetString(v)
		if !ok {
			return n
		}
		f, why := tempoFraction(rat)
		if why != "" {
			n.Reading = tempoBad(why)
			return n
		}
		values = append(values, f)
	}
	n.Lower = values[0]
	n.Upper = values[len(values)-1]
	if n.Lower.Sign() <= 0 || n.Upper.Less(*n.Lower) {
		return n
	}
	n.Reading = formResolved()
	return n
}
func readTempoSound(v float64) TempoReading {
	r := TempoReading{Form: "absolute", Profile: "musicxml-tempo-number-v1", RelationBasis: "absent", RelationReading: formResolved(), Reading: formResolved(), Number: TempoNumber{Kind: "exact", Reading: formResolved()}}
	f, e := decimal(v)
	if e != nil {
		r.Number.Reading = tempoBad("tempo-number-range")
	} else {
		r.Number.Lower = new(f)
		r.Number.Upper = new(f)
		if f.Sign() <= 0 {
			r.Number.Reading = tempoBad("tempo-number-invalid")
		} else {
			r.Exact, e = tempo.NewQuarter(f)
			if e != nil {
				r.Number.Reading = tempoBad("tempo-number-range")
			}
		}
	}
	r.Reading = r.Number.Reading
	return r
}
func tempoUnit(id score.StructureID, typ *string, dots int) TempoDuration {
	v := TempoDuration{Node: id, Reading: formResolved()}
	if typ == nil {
		v.Reading = tempoBad("tempo-unit-unknown", id)
		return v
	}
	base, ok := noteBases[gomusicxml.NoteTypeValue(*typ)]
	if !ok {
		v.Reading = tempoBad("tempo-unit-unknown", id)
		return v
	}
	// Dotted bases reduce to (2^(dots+1)-1) * 2^(baseExponent-dots).
	// Check both reduced component sizes before allocating a large expression.
	baseExponent := int(duration.Whole) - int(base)
	if dots > 65535 || dots > 65535+baseExponent {
		v.Reading = tempoBad("tempo-arithmetic-limit", id)
		return v
	}
	w, e := duration.NewWritten(base, dots)
	if e != nil {
		v.Reading = tempoBad("tempo-number-range", id)
		return v
	}
	v.Written = w
	f := w.MustDuration().MustFraction()
	v.Value = new(f)
	return v
}
func tempoChild(c TempoComponent, kind string) *TempoComponent {
	for _, x := range c.Children {
		if x.Kind == kind {
			return &x
		}
	}
	return nil
}
func tempoDots(cs []TempoComponent, kind string) int {
	n := 0
	for _, c := range cs {
		if c.Kind == kind {
			n++
		}
	}
	return n
}
func tempoSide(roots []TempoComponent, beat bool) TempoSide {
	s := TempoSide{Reading: formResolved()}
	var notes []TempoComponent
	for _, c := range roots {
		s.Components = append(s.Components, c.Node)
		if beat {
			if c.Kind == "beat-unit" {
				notes = append(notes, TempoComponent{Node: c.Node, Children: []TempoComponent{{Kind: "metronome-type", Text: c.Text}}})
			} else if c.Kind == "beat-unit-dot" && len(notes) > 0 {
				notes[len(notes)-1].Children = append(notes[len(notes)-1].Children, TempoComponent{Kind: "metronome-dot"})
			} else if c.Kind == "beat-unit-tied" {
				x := TempoComponent{Node: c.Node}
				for _, ch := range c.Children {
					switch ch.Kind {
					case "beat-unit":
						x.Node = ch.Node
						x.Children = append(x.Children, TempoComponent{Kind: "metronome-type", Text: ch.Text})
					case "beat-unit-dot":
						x.Children = append(x.Children, TempoComponent{Kind: "metronome-dot"})
					default:
						s.Reading = tempoBad("tempo-structure-invalid", ch.Node)
					}
				}
				notes = append(notes, x)
			} else {
				s.Reading = tempoBad("tempo-structure-invalid", c.Node)
			}
		} else {
			notes = append(notes, c)
		}
	}
	for _, c := range notes {
		typ := tempoChild(c, "metronome-type")
		var raw *string
		if typ != nil {
			raw = typ.Text
		}
		s.Values = append(s.Values, tempoUnit(c.Node, raw, tempoDots(c.Children, "metronome-dot")))
	}
	if !beat {
		tempoLinks(&s, notes)
	}
	sum := new(big.Rat)
	known := len(s.Values) > 0 && s.Reading.Resolution == score.ResolutionResolved
	for _, v := range s.Values {
		if v.Value == nil {
			known = false
			if s.Reading.Resolution == score.ResolutionResolved {
				s.Reading = v.Reading
			}
		} else {
			sum.Add(sum, tempoRat(*v.Value))
		}
	}
	for _, l := range s.Links {
		if l.Reading.Resolution != score.ResolutionResolved {
			known = false
			s.Reading = l.Reading
		}
	}
	if known {
		var why string
		s.Value, why = tempoFraction(sum)
		if why != "" {
			s.Reading = tempoBad(why, s.Components...)
		}
	}
	tied := beat && len(s.Values) >= 2
	for _, l := range s.Links {
		if l.Kind == "tie" && l.Reading.Resolution == score.ResolutionResolved && len(l.Members) == len(s.Values) {
			tied = true
		}
	}
	if tied && s.Value != nil {
		var ws []duration.Written
		for _, v := range s.Values {
			w := v.Written
			if w.IsSet() && v.Value != nil {
				orig := w.MustDuration().MustFraction()
				coef, e := v.Value.Div(orig)
				if e != nil {
					ws = nil
					break
				}
				if !coef.IsOne() {
					t, e := tuplet.FromCoefficient(coef)
					if e != nil {
						ws = nil
						break
					}
					w, e = w.WithChain(t)
					if e != nil {
						ws = nil
						break
					}
				}
				ws = append(ws, w)
			}
		}
		if len(ws) == len(s.Values) {
			s.Tied, _ = duration.NewTied(ws...)
		}
	}
	return s
}
func tempoLinks(s *TempoSide, notes []TempoComponent) {
	// One pass per marker kind: retain potential intervals instead of all pairs.
	for _, kind := range []string{"tuplet", "tie"} {
		open := -1
		var starts []TempoComponent
		broken := false
		emit := func(lo, hi int, markers []TempoComponent, valid bool) {
			l := TempoLink{Kind: kind, Reading: formResolved()}
			for _, m := range markers {
				l.Markers = append(l.Markers, m.Node)
			}
			for j := lo; j <= hi && j < len(notes); j++ {
				l.Members = append(l.Members, notes[j].Node)
			}
			if kind == "tie" {
				valid = valid && hi == lo+1
			} else {
				valid = valid && len(markers) == 2
				var ratio *fraction.Fraction
				for _, m := range markers {
					a, z := tempoChild(m, "actual-notes"), tempoChild(m, "normal-notes")
					if a == nil || z == nil || a.Value == nil || z.Value == nil || *a.Value == 0 || *z.Value == 0 {
						valid = false
						continue
					}
					r := new(big.Rat).SetFrac(new(big.Int).SetUint64(*z.Value), new(big.Int).SetUint64(*a.Value))
					f, why := tempoFraction(r)
					if why != "" || ratio != nil && !ratio.Equal(*f) {
						valid = false
					} else {
						ratio = f
					}
				}
				if len(markers) == 2 {
					normal := func(m TempoComponent) (*fraction.Fraction, bool) {
						x := tempoChild(m, "normal-type")
						if x == nil {
							return nil, true
						}
						v := tempoUnit(x.Node, x.Text, tempoDots(m.Children, "normal-dot"))
						return v.Value, v.Value != nil
					}
					a, ok := normal(markers[0])
					z, ok2 := normal(markers[1])
					valid = valid && ok && ok2 && (a == nil || z == nil || a.Equal(*z))
				}
				if valid {
					l.Ratio = ratio
					for j := lo; j <= hi; j++ {
						if s.Values[j].Value != nil {
							r := new(big.Rat).Mul(tempoRat(*s.Values[j].Value), tempoRat(*ratio))
							f, why := tempoFraction(r)
							s.Values[j].Value = f
							if why != "" {
								s.Values[j].Reading = tempoBad(why, notes[j].Node)
							}
						}
					}
				}
			}
			if !valid {
				l.Reading = tempoBad("tempo-"+kind+"-unavailable", l.Markers...)
				if kind == "tuplet" {
					for j := lo; j <= hi; j++ {
						s.Values[j].Value = nil
						s.Values[j].Reading = l.Reading
					}
				}
			}
			s.Links = append(s.Links, l)
		}
		for i, n := range notes {
			for _, m := range n.Children {
				if m.Kind != "metronome-"+map[string]string{"tie": "tied", "tuplet": "tuplet"}[kind] {
					continue
				}
				typ := ""
				if m.Type != nil {
					typ = *m.Type
				}
				switch typ {
				case "start":
					if open < 0 {
						open = i
						starts = []TempoComponent{m}
						broken = false
					} else {
						starts = append(starts, m)
						broken = true
					}
				case "stop":
					if open < 0 {
						emit(0, i, []TempoComponent{m}, false)
					} else {
						emit(open, i, append(starts, m), !broken)
						open = -1
						starts = nil
					}
				default:
					lo := i
					if open >= 0 {
						lo = open
						open = -1
					}
					emit(lo, i, append(starts, m), false)
					starts = nil
				}
			}
		}
		if open >= 0 {
			emit(open, len(notes)-1, starts, false)
		}
	}
}
func readMetronome(m MetronomeNotation) TempoReading {
	r := TempoReading{Number: tempoAbsentNumber(), RelationBasis: "absent", RelationReading: formResolved(), Reading: formResolved(), UnitProfile: "musicxml-metronome-simple-v1"}
	cs := m.Content
	invalid := func() TempoReading { r.Form = "invalid"; r.Reading = tempoBad("tempo-structure-invalid"); return r }
	if len(cs) == 0 {
		return invalid()
	}
	beat := cs[0].Kind == "beat-unit"
	if beat {
		var groups [][]TempoComponent
		var current []TempoComponent
		per := -1
		for i, c := range cs {
			switch c.Kind {
			case "beat-unit":
				if len(current) > 0 {
					groups = append(groups, current)
				}
				current = []TempoComponent{c}
			case "beat-unit-dot", "beat-unit-tied":
				if len(current) == 0 {
					return invalid()
				}
				current = append(current, c)
			case "per-minute":
				if per >= 0 || i != len(cs)-1 {
					return invalid()
				}
				per = i
			default:
				return invalid()
			}
		}
		if len(current) > 0 {
			groups = append(groups, current)
		}
		for _, g := range groups {
			r.Sides = append(r.Sides, tempoSide(g, true))
		}
		if per >= 0 {
			if len(groups) != 1 {
				return invalid()
			}
			r.Form = "absolute"
			r.Profile = "musicxml-tempo-number-v1"
			if cs[per].Text == nil {
				return invalid()
			}
			r.Number = readTempoNumber(*cs[per].Text)
		} else {
			if len(groups) != 2 {
				return invalid()
			}
			r.Form = "relation"
			r.RelationBasis = "beat-pair"
		}
	} else {
		var groups [][]TempoComponent
		var current []TempoComponent
		sep := false
		for i, c := range cs {
			switch c.Kind {
			case "metronome-arrows":
				if i != 0 {
					return invalid()
				}
			case "metronome-note":
				current = append(current, c)
			case "metronome-relation":
				if sep || len(current) == 0 {
					return invalid()
				}
				sep = true
				groups = append(groups, current)
				current = nil
				r.Relation = c.Text
				r.RelationBasis = "element"
				if c.Text == nil || (*c.Text != "" && *c.Text != "equals") {
					r.RelationReading = tempoBad("tempo-relation-unknown", c.Node)
				}
			default:
				return invalid()
			}
		}
		if len(current) == 0 {
			return invalid()
		}
		groups = append(groups, current)
		for _, g := range groups {
			r.Sides = append(r.Sides, tempoSide(g, false))
		}
		r.Form = "relation"
		if !sep {
			r.Form = "single-side"
			r.RelationReading = formStatus(score.ResolutionMissing, "tempo-relation-missing")
		}
	}
	for _, s := range r.Sides {
		if s.Reading.Resolution != score.ResolutionResolved {
			r.Reading = s.Reading
			break
		}
	}
	if r.RelationReading.Resolution != score.ResolutionResolved {
		r.Reading = r.RelationReading
	}
	if r.Number.Reading.Resolution != score.ResolutionResolved {
		r.Reading = r.Number.Reading
	}
	if r.Form == "absolute" && r.Number.Kind == "exact" && r.Number.Reading.Resolution == score.ResolutionResolved && len(r.Sides) == 1 && r.Sides[0].Value != nil {
		q := new(big.Rat).Mul(tempoRat(*r.Sides[0].Value), tempoRat(*r.Number.Lower))
		q.Mul(q, big.NewRat(4, 1))
		f, why := tempoFraction(q)
		if why != "" {
			r.Reading = tempoBad(why)
		} else {
			var e error
			r.Exact, e = tempo.NewQuarter(*f)
			if e != nil {
				r.Reading = tempoBad("tempo-number-range")
			}
		}
	}
	return r
}
