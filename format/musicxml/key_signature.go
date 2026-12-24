package musicxml

import (
	"slices"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/letter"

	gomusicxml "github.com/go-muse/musicxml"
)

// KeySignature holds the written signature of a key change. A traditional
// signature has Fifths and may have Mode and Cancel. A nontraditional
// signature has Signs in source order. Either form may have octave positions.
type KeySignature struct {
	Fifths  *int
	Mode    *string
	Cancel  *int
	Signs   []KeySign
	Octaves []KeyOctave
}

// KeySign is one sign of a nontraditional key signature. Alter is expressed
// in semitones. Accidental is nil when no display sign was supplied.
type KeySign struct {
	Step       letter.Letter
	Alter      fraction.Fraction
	Accidental *string
}

// KeyOctave identifies the octave of a written sign. Number starts at 1.
// Cancel selects the signs of the canceled signature.
type KeyOctave struct {
	Number, Octave int
	Cancel         bool
}

func (s KeySignature) clone() KeySignature {
	s.Fifths = cloneOptional(s.Fifths)
	s.Mode = cloneOptional(s.Mode)
	s.Cancel = cloneOptional(s.Cancel)
	s.Signs = slices.Clone(s.Signs)
	for i := range s.Signs {
		s.Signs[i].Accidental = cloneOptional(s.Signs[i].Accidental)
	}
	s.Octaves = slices.Clone(s.Octaves)
	return s
}

func cloneOptional[T any](v *T) *T {
	if v == nil {
		return nil
	}
	return new(*v)
}

func (s KeySignature) equal(other KeySignature) bool {
	return equalOptional(s.Fifths, other.Fifths) && equalOptional(s.Mode, other.Mode) &&
		equalOptional(s.Cancel, other.Cancel) && slices.Equal(s.Octaves, other.Octaves) &&
		slices.EqualFunc(s.Signs, other.Signs, func(a, b KeySign) bool {
			return a.Step == b.Step && a.Alter.Equal(b.Alter) && equalOptional(a.Accidental, b.Accidental)
		})
}

func equalOptional[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func keySignatureOf(source *gomusicxml.Key, exact exactInput) (KeySignature, bool) {
	var sig KeySignature
	var known bool
	if source.Fifths != nil {
		sig, known = traditionalKey(source)
	} else if source.Mode == nil && source.Cancel == nil {
		sig.Signs, known = nontraditionalSigns(source.Content, exact)
	}
	if !known {
		return KeySignature{}, false
	}
	sig.Octaves, known = keyOctaves(source.KeyOctave, sig)
	if !known {
		return KeySignature{}, false
	}
	return sig, true
}

func traditionalKey(source *gomusicxml.Key) (KeySignature, bool) {
	if len(source.Content) != 0 {
		return KeySignature{}, false
	}
	fifths, err := toInt(*source.Fifths)
	if err != nil {
		return KeySignature{}, false
	}
	sig := KeySignature{Fifths: &fifths}
	if source.Mode != nil {
		sig.Mode = new(string(*source.Mode))
	}
	if source.Cancel != nil {
		cancel, err := toInt(source.Cancel.Value)
		if err != nil {
			return KeySignature{}, false
		}
		sig.Cancel = &cancel
	}
	return sig, true
}

func nontraditionalSigns(content gomusicxml.KeyContents, exact exactInput) ([]KeySign, bool) {
	var signs []KeySign
	for len(content) > 0 {
		if len(content) < 2 {
			return nil, false
		}
		step, alter := content[0], content[1]
		if step.KeyStep == nil || step.KeyAlter != nil || step.KeyAccidental != nil ||
			alter.KeyStep != nil || alter.KeyAlter == nil || alter.KeyAccidental != nil {
			return nil, false
		}
		l := letters[*step.KeyStep]
		f, err := exact.number(&content[1], "KeyAlter")
		if !l.IsValid() || err != nil {
			return nil, false
		}
		sign := KeySign{Step: l, Alter: f}
		content = content[2:]
		if len(content) > 0 && content[0].KeyAccidental != nil {
			accidental := content[0]
			if accidental.KeyStep != nil || accidental.KeyAlter != nil {
				return nil, false
			}
			sign.Accidental = new(string(accidental.KeyAccidental.Value))
			content = content[1:]
		}
		signs = append(signs, sign)
	}
	return signs, true
}

func keyOctaves(source []gomusicxml.KeyOctave, sig KeySignature) ([]KeyOctave, bool) {
	var octaves []KeyOctave
	newCount := uint64(len(sig.Signs))
	if sig.Fifths != nil {
		newCount = keyMagnitude(*sig.Fifths)
	}
	for _, octave := range source {
		cancel := isYes(octave.Cancel)
		count := newCount
		if cancel {
			if sig.Cancel == nil {
				return nil, false
			}
			count = keyMagnitude(*sig.Cancel)
		}
		number, err := toInt(octave.Number)
		if err != nil || number == 0 || uint64(number) > count || octave.Value < 0 || octave.Value > 9 {
			return nil, false
		}
		octaves = append(octaves, KeyOctave{Number: number, Octave: int(octave.Value), Cancel: cancel})
	}
	return octaves, true
}

func keyMagnitude(n int) uint64 {
	if n < 0 {
		return uint64(-(n + 1)) + 1
	}
	return uint64(n)
}
