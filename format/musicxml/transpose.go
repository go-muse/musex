package musicxml

import (
	"cmp"
	"math"
	"math/big"
	"slices"
	"strconv"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/letter"

	gomusicxml "github.com/go-muse/musicxml"
)

// Transposing instruments (П-26…П-26з, 12.5а). A transpose element gives the
// interval from the written to the sounding pitch: D steps and C semitones.
// Its table gives, for each of the seven letters, the sounding letter, the
// shift of the octave and the shift of the alteration (КР-MX-26а). The
// arithmetic is exact (КР-MX-26г), so a table is applicable or not for any
// values of the document.

// letterSemitones are the semitones of the letters without accidentals from C
// (П-26б, Д-26а), by the ordinal of the letter.
var letterSemitones = [7]int64{0, 2, 4, 5, 7, 9, 11}

// transposition is the table of one transpose element.
type transposition struct {
	unknown bool
	letters [7]letter.Letter // the sounding letter of each written letter
	octaves [7]*big.Int      // the shift of the octave of each written letter
	shifts  [7]int           // the shift of the alteration, from −2 to 2
}

var unresolvedTranspose = &transposition{unknown: true}

func (tr *transposition) identity(l letter.Letter, withOctave bool) bool {
	if tr == nil {
		return true
	}
	if tr.unknown || !l.IsValid() {
		return false
	}
	i := l.Ordinal()
	return tr.letters[i] == l && tr.shifts[i] == 0 && (!withOctave || tr.octaves[i].Sign() == 0)
}

// transpositionOf returns the table of the transpose t, or nil when it is not
// applicable (П-26в): a chromatic that is not an integer, a missing diatonic
// with a chromatic that is not a multiple of 12, or a change of an alteration
// by more than 2.
func transpositionOf(t *gomusicxml.Transpose) *transposition {
	c, ok := integerOf(float64(t.Chromatic))
	if !ok {
		return nil
	}
	o := big.NewInt(0)
	if t.OctaveChange != nil {
		o.SetInt64(int64(*t.OctaveChange))
	}
	d := new(big.Int)
	if t.Diatonic != nil {
		d.SetInt64(int64(*t.Diatonic))
	} else {
		q, m := new(big.Int).DivMod(c, big.NewInt(12), new(big.Int))
		if m.Sign() != 0 {
			return nil
		}
		d.Mul(q, big.NewInt(7))
	}
	steps := new(big.Int).Add(d, new(big.Int).Mul(o, big.NewInt(7)))
	semitones := new(big.Int).Add(c, new(big.Int).Mul(o, big.NewInt(12)))
	q, r := new(big.Int).DivMod(steps, big.NewInt(7), new(big.Int))
	rest := int(r.Int64())

	tr := &transposition{}
	for i := range 7 {
		j := (i + rest) % 7
		s := new(big.Int).Set(q)
		if i+rest >= 7 {
			s.Add(s, big.NewInt(1))
		}
		// k = C − (12·s + n(L′) − n(L))
		k := new(big.Int).Mul(s, big.NewInt(12))
		k.Add(k, big.NewInt(letterSemitones[j]-letterSemitones[i]))
		k.Sub(semitones, k)
		if k.CmpAbs(big.NewInt(2)) > 0 {
			return nil
		}
		tr.letters[i] = letter.MustFromOrdinal(j)
		tr.octaves[i] = s
		tr.shifts[i] = int(k.Int64())
	}
	return tr
}

// integerOf returns the integer value of the decimal value x of the document,
// read by its shortest decimal text (П-33), and false when x is not a finite
// integer.
func integerOf(x float64) (*big.Int, bool) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(x, 'g', -1, 64))
	if !ok || !r.IsInt() {
		return nil, false
	}
	return new(big.Int).Set(r.Num()), true
}

// nonOctave reports whether the transpose t is not an octave transposition: a
// diatonic other than 0, or a chromatic other than 0, including one that is
// not finite (П-26г).
func nonOctave(t *gomusicxml.Transpose) bool {
	if t.Diatonic != nil && *t.Diatonic != 0 {
		return true
	}
	c := float64(t.Chromatic)
	return c != 0 || math.IsNaN(c)
}

// applicable reports whether every transpose of the part in is applicable
// (П-26в): the look at the transpositions of a part before its measures
// (КР-MX-26в). It gives no refusals and no entries.
func applicable(in *partInput) bool {
	for _, m := range in.measures {
		for _, c := range m.content {
			if c.Attributes == nil {
				continue
			}
			for i := range c.Attributes.Transpose {
				if transpositionOf(&c.Attributes.Transpose[i]) == nil {
					return false
				}
			}
		}
	}
	return true
}

// transposeState is the transposition in effect: a common one and those of
// single staves (П-26а). A nil table means no transposition.
type transposeState struct {
	common *transposition
	staves map[int]*transposition
}

// apply returns s after the transpose t of the staff staff, 0 for all staves
// (Т-3).
func (s transposeState) apply(t measureTranspose) transposeState {
	if t.staff == 0 {
		return transposeState{common: t.table}
	}
	staves := make(map[int]*transposition, len(s.staves)+1)
	for k, v := range s.staves {
		staves[k] = v
	}
	staves[t.staff] = t.table
	return transposeState{common: s.common, staves: staves}
}

// of returns the transposition of the staff staff, or nil.
func (s transposeState) of(staff int) *transposition {
	if t, ok := s.staves[staff]; ok {
		return t
	}
	return s.common
}

// measureTranspose is a transpose of a measure: its position, its staff (0 for
// all staves), its order in the document and its table.
type measureTranspose struct {
	pos   fraction.Fraction
	staff int
	index int // the element of the musical data
	order int // the order of the transpose in that element
	table *transposition
}

// sortTransposes orders the transposes of a measure by position and, at an
// equal position, in document order (Т-2).
func sortTransposes(ts []measureTranspose) {
	slices.SortStableFunc(ts, func(a, b measureTranspose) int {
		if c := a.pos.Compare(b.pos); c != 0 {
			return c
		}
		if c := cmp.Compare(a.index, b.index); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
}

// transpositionAt returns the transposition of the staff staff at the
// position pos of the measure, which starts with the state start and holds
// the sorted transposes ts: the transposes at a position not greater than pos
// apply (П-26а, musicxml.inv-38).
func transpositionAt(start transposeState, ts []measureTranspose, pos fraction.Fraction, staff int) *transposition {
	return transposeStateAt(start, ts, pos).of(staff)
}

func transposeStateAt(s transposeState, ts []measureTranspose, pos fraction.Fraction) transposeState {
	for _, t := range ts {
		if t.pos.Greater(pos) {
			break
		}
		s = s.apply(t)
	}
	return s
}
