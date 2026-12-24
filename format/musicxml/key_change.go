package musicxml

import (
	"cmp"
	"errors"
	"reflect"

	"github.com/go-muse/musex/duration"

	gomusicxml "github.com/go-muse/musicxml"
)

// ErrKeyArgument reports an invalid staff or unset position in Part.KeyAt.
var ErrKeyArgument = errors.New("format/musicxml: key lookup requires a positive staff and a set position")

// KeyID identifies one key change within an import. Part indexes Result.Parts,
// Measure indexes the source measures of that part, and Ordinal counts all
// key elements in that measure. All coordinates start at 1.
type KeyID struct{ Part, Measure, Ordinal int }

// KeyChange is an immutable written key signature change. The zero value
// represents no change, with an unset position and unavailable signature.
type KeyChange struct {
	id        KeyID
	place     Place
	position  duration.Position
	source    gomusicxml.Key
	signature KeySignature
	known     bool
}

// ID returns the source coordinates within the import.
func (k KeyChange) ID() KeyID { return k.id }

// Place returns the source address and local offset. Staff 0 means the whole
// part.
func (k KeyChange) Place() Place { return k.place }

// Position returns the absolute position in the part, in whole notes.
func (k KeyChange) Position() duration.Position { return k.position }

// Source returns an independent copy of the parsed MusicXML key element.
func (k KeyChange) Source() gomusicxml.Key { return cloneMusicXML(k.source) }

// Signature returns an independent copy of the written signature and whether
// it is known. A known signature may explicitly contain no signs. An
// unavailable signature returns the zero value and false.
func (k KeyChange) Signature() (KeySignature, bool) { return k.signature.clone(), k.known }

// Equal compares the address, position, source contents and signature of two
// changes. Two zero changes are equal.
func (k KeyChange) Equal(other KeyChange) bool {
	return k.id == other.id && k.place.Equal(other.place) && k.position.Equal(other.position) &&
		k.known == other.known && k.signature.equal(other.signature) &&
		equalKeyValue(reflect.ValueOf(k.source), reflect.ValueOf(other.source))
}

// The parsed model can contain NaN in a programmatically built key. Compare
// each value by content, including two NaNs and nil and empty lists as equal.
func equalKeyValue(a, b reflect.Value) bool {
	switch a.Kind() {
	case reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() && b.IsNil()
		}
		return equalKeyValue(a.Elem(), b.Elem())
	case reflect.Float64:
		return cmp.Compare(a.Float(), b.Float()) == 0
	case reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !equalKeyValue(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Struct:
		for i := range a.NumField() {
			if !equalKeyValue(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	default:
		return a.Equal(b)
	}
}

// KeyAt returns the last applicable written key change at or before pos.
// Both part-wide and staff-specific changes apply. Ties in position are
// resolved by source measure and occurrence order. A found change can have
// an unavailable signature. If no change applies, KeyAt returns false with
// no error. An unset position or nonpositive staff returns ErrKeyArgument.
func (p Part) KeyAt(staff int, pos duration.Position) (KeyChange, bool, error) {
	if staff <= 0 || !pos.IsSet() {
		return KeyChange{}, false, ErrKeyArgument
	}
	var latest KeyChange
	for _, key := range p.Keys {
		if !key.position.IsSet() || key.position.Compare(pos) > 0 {
			continue
		}
		if key.place.Staff != 0 && key.place.Staff != staff {
			continue
		}
		if key.compareTime(latest) > 0 {
			latest = key
		}
	}
	return latest, latest.position.IsSet(), nil
}

func (k KeyChange) compareTime(other KeyChange) int {
	return cmp.Or(k.position.Compare(other.position), cmp.Compare(k.id.Measure, other.id.Measure),
		cmp.Compare(k.id.Ordinal, other.id.Ordinal))
}

type pendingKey struct {
	source    *gomusicxml.Key
	at        where
	signature KeySignature
	known     bool
}

func (mw *measureWalk) keyElement(b *block, source *gomusicxml.Key, at where) error {
	if source.Number != nil {
		staff, err := toInt(*source.Number)
		if err != nil {
			return mw.placed(err, at)
		}
		if staff == 0 {
			return mw.refuse(ErrInconsistent, nil, at)
		}
		at.staff = staff
	}
	signature, known := keySignatureOf(source, mw.im.cfg.exact)
	mw.ms.keys = append(mw.ms.keys, pendingKey{source: source, at: at, signature: signature, known: known})
	// Source preserves the complete parsed key even when its normalized
	// signature is unavailable; that state is exposed by Signature and KeyAt.
	return nil
}

func (p *partState) keyChanges(part int) ([]KeyChange, error) {
	var keys []KeyChange
	for _, m := range p.measures {
		for i, pending := range m.keys {
			id := KeyID{Part: part, Measure: m.ordinal, Ordinal: i + 1}
			key, err := p.keyChange(m, pending, id)
			if err != nil {
				return nil, err
			}
			keys = append(keys, key)
		}
	}
	return keys, nil
}

func (p *partState) keyChange(m *measureState, pending pendingKey, id KeyID) (KeyChange, error) {
	place := p.barPlace(m)
	place.Staff = pending.at.staff
	pos := pending.at.pos
	offset, err := duration.PositionFromFraction(pos)
	if err != nil {
		return KeyChange{}, measurePlaceError(err, place)
	}
	place.Offset = offset
	abs, err := m.start.Add(pos)
	if err != nil {
		return KeyChange{}, measurePlaceError(err, place)
	}
	position, err := duration.PositionFromFraction(abs)
	if err != nil {
		return KeyChange{}, measurePlaceError(err, place)
	}
	return KeyChange{
		id: id, place: place, position: position, source: cloneMusicXML(*pending.source),
		signature: pending.signature, known: pending.known,
	}, nil
}
