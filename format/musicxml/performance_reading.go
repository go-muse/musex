package musicxml

import (
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/score"
)

func performanceDefaults(e *sourceElement, t string) map[string]string {
	d := map[string]string{}
	if _, ok := performanceSchemas[t].Attrs["start-note"]; ok {
		d = map[string]string{"start-note": "upper", "trill-step": "whole", "two-note-turn": "none", "accelerate": "no", "beats": "4", "second-beat": "25", "last-beat": "75"}
		if e.name == "mordent" || e.name == "inverted-mordent" {
			d["start-note"] = "main"
			d["beats"] = "3"
			d["second-beat"] = "12"
			d["last-beat"] = "24"
		}
		if e.name == "trill-mark" {
			for _, k := range []string{"start-note", "beats", "second-beat", "last-beat"} {
				d[k] = "$conflict"
			}
		}
	}
	switch e.name {
	case "wedge":
		d["niente"] = "no"
		d["line-type"] = "solid"
	case "pedal":
		d["line"] = "no"
		d["sign"] = "yes"
		if v := e.attribute("line"); v != nil && *v == "yes" {
			d["sign"] = "no"
		}
		d["abbreviated"] = "no"
	case "bend":
		d["accelerate"] = "no"
		d["beats"] = "4"
		d["first-beat"] = "25"
		d["last-beat"] = "75"
	case "turn", "delayed-turn", "inverted-turn", "delayed-inverted-turn":
		d["slash"] = "no"
	case "mordent", "inverted-mordent":
		d["long"] = "no"
	case "heel", "toe":
		d["substitution"] = "no"
	case "stick":
		d["parentheses"] = "no"
		d["dashed-circle"] = "no"
	case "tremolo":
		if v := e.attribute("type"); v != nil && *v == "unmeasured" {
			d["smufl"] = "buzzRoll"
		}
	}
	if slices.Contains([]string{"wedge", "pedal", "wavy-line"}, e.name) {
		d["number"] = "1"
	}
	return d
}
func performanceRole(e *sourceElement, name, t string) string {
	if e.name == "release" && name == "offset" {
		return "release"
	}
	switch name {
	case "type":
		return "type"
	case "number":
		return "number-level"
	case "id":
		return "instrument-reference"
	case "player":
		return "player-reference"
	case "time-only":
		return "pass-condition"
	case "smufl":
		return "glyph"
	case "dynamics":
		return "note-on-velocity"
	case "end-dynamics":
		return "note-off-velocity"
	case "attack", "release":
		return name
	case "latency":
		return "sync-latency"
	case "damper-pedal", "soft-pedal", "sostenuto-pedal":
		return "pedal-degree"
	case "beats":
		return "trill-beats"
	case "first-beat", "second-beat", "last-beat":
		return "duration-percent"
	case "pan", "elevation":
		return name
	}
	if name == "#text" {
		switch e.name {
		case "bend-alter":
			return "bend-semitones"
		case "pedal-alter":
			return "pitch-semitones"
		case "volume":
			return "channel-volume"
		case "pan", "elevation":
			return e.name
		}
		if strings.HasPrefix(e.name, "other-") || slices.Contains([]string{"tap", "hammer-on", "pull-off", "fingering", "pluck", "principal-voice", "with-bar", "ipa"}, e.name) {
			return "sign-text"
		}
	}
	return t
}
func performanceScalarText(r *PerformanceScalar) string {
	switch r.Kind {
	case "decimal":
		return strconv.FormatFloat(r.Decimal, 'g', -1, 64)
	case "integer":
		return strconv.FormatInt(r.Integer, 10)
	case "unsigned":
		return strconv.FormatUint(r.Unsigned, 10)
	case "boolean":
		return strconv.FormatBool(r.Boolean)
	}
	return r.Text
}
func performanceReadValue(e *sourceElement, name, t string, raw *PerformanceScalar) (*PerformanceValue, FormStatus) {
	text := performanceScalarText(raw)
	bad := func(reason string) (*PerformanceValue, FormStatus) { return nil, formUnavailable(reason, e.id) }
	if raw.Kind == "decimal" && (math.IsNaN(raw.Decimal) || math.IsInf(raw.Decimal, 0)) {
		return bad("performance-number-invalid")
	}
	simple := performanceSimples[t]
	base := simple.Base
	if t == "yes-no" {
		if text != "yes" && text != "no" {
			return bad("performance-token-unknown")
		}
		return &PerformanceValue{Kind: "flag", Flag: new(text == "yes")}, formResolved()
	}
	if simple.Enum != "" {
		if !slices.Contains(strings.Split(simple.Enum, ","), text) {
			return bad("performance-token-unknown")
		}
		return &PerformanceValue{Kind: "token", Text: text}, formResolved()
	}
	if t == "yes-no-number" {
		if text == "yes" {
			text = "100"
		}
		if text == "no" {
			text = "0"
		}
		base = "xs:decimal"
	}
	if base == "" {
		base = t
	}
	numeric := slices.Contains([]string{"xs:decimal", "xs:integer", "xs:positiveInteger", "xs:nonNegativeInteger", "xs:unsignedLong"}, base) || raw.Kind == "decimal" || raw.Kind == "integer" || raw.Kind == "unsigned"
	if !numeric {
		return &PerformanceValue{Kind: "text", Text: text}, formResolved()
	}
	var rat *big.Rat
	if exact, ok := e.inputField(name); ok && exact.EffectiveNumber != nil {
		rat, _ = new(big.Rat).SetString(exact.EffectiveNumber.Numerator + "/" + exact.EffectiveNumber.Denominator)
	} else if raw.Kind == "text" {
		var reason string
		rat, reason = performanceDecimal(text, base != "xs:decimal")
		if reason != "" {
			return bad(reason)
		}
	} else {
		// Numeric Go scalars have a bounded round-trip representation. In
		// particular, its exponent is not an authored xs:decimal lexeme.
		var ok bool
		rat, ok = new(big.Rat).SetString(text)
		if !ok {
			return bad("performance-number-invalid")
		}
	}
	if (base == "xs:positiveInteger" && rat.Sign() <= 0) || (base == "xs:nonNegativeInteger" && rat.Sign() < 0) || ((strings.Contains(base, "Integer") || base == "xs:integer") && !rat.IsInt()) {
		return bad("performance-number-range")
	}
	for _, facet := range strings.Split(simple.Facets, ";") {
		key, value, ok := strings.Cut(facet, "=")
		if !ok {
			continue
		}
		limit, ok := new(big.Rat).SetString(value)
		if ok && ((key == "minInclusive" && rat.Cmp(limit) < 0) || (key == "maxInclusive" && rat.Cmp(limit) > 0)) {
			return bad("performance-number-range")
		}
	}
	if t == "yes-no-number" && (rat.Sign() < 0 || rat.Cmp(big.NewRat(100, 1)) > 0) {
		return bad("performance-number-range")
	}
	unit := "count"
	switch t {
	case "divisions":
		unit = "divisions"
		if e.name == "sound" {
			unit = "divisions-per-quarter"
		}
	case "semitones":
		unit = "semitones"
	case "rotation-degrees":
		unit = "degrees"
	case "tenths":
		unit = "tenths"
	case "trill-beats":
		unit = "notes"
	case "percent":
		unit = "percent-of-duration"
		if e.name == "volume" {
			unit = "percent-of-channel-maximum"
		}
	case "yes-no-number":
		unit = "percent"
	case "milliseconds":
		unit = "seconds"
		rat.Quo(rat, big.NewRat(1000, 1))
	}
	if name == "dynamics" || name == "end-dynamics" {
		unit = "midi1-velocity"
		rat.Mul(rat, big.NewRat(9, 10))
	}
	f, reason := performanceFraction(rat)
	if reason != "" {
		return bad(reason)
	}
	return &PerformanceValue{Kind: "number", Number: f, Unit: unit}, formResolved()
}

const performanceArithmeticBits = 65536

// performanceDecimal validates authored decimal syntax before allocating big
// numbers. Removing insignificant zeros makes the preflight depend on numeric
// magnitude, not spelling length. The remaining coefficient and scale bounds
// follow from the maximum reduced numerator/denominator and the sole possible
// common prime (2 or 5) of a coefficient with no trailing decimal zeros.
func performanceDecimal(text string, integer bool) (*big.Rat, string) {
	start, dot, first, last := 0, -1, -1, -1
	if len(text) > 0 && (text[0] == '+' || text[0] == '-') {
		start = 1
	}
	digits := 0
	for i := start; i < len(text); i++ {
		c := text[i]
		if c == '.' && !integer && dot < 0 {
			dot = i
			continue
		}
		if c < '0' || c > '9' {
			return nil, "performance-number-invalid"
		}
		digits++
		if c != '0' {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if digits == 0 {
		return nil, "performance-number-invalid"
	}
	if first < 0 {
		return new(big.Rat), ""
	}
	fractional := 0
	if dot >= 0 {
		fractional = len(text) - dot - 1
	}
	trailing := len(text) - last - 1
	if dot > last {
		trailing--
	}
	scale := fractional - trailing
	significant := last - first + 1
	if dot >= first && dot <= last {
		significant--
	}
	limit := func() (*big.Rat, string) { return nil, "performance-arithmetic-limit" }
	finalDigit := text[last]
	if scale <= 0 {
		if significant-scale > 19730 {
			return limit()
		}
	} else {
		switch {
		case finalDigit%2 == 0:
			// The reduced denominator still contains 5^scale.
			if scale > 28227 || significant > 28227 {
				return limit()
			}
		case finalDigit == '5':
			// The reduced denominator still contains 2^scale.
			if scale > performanceArithmeticBits || significant > performanceArithmeticBits+2 {
				return limit()
			}
		default:
			if scale > 19730 || significant > 19730 {
				return limit()
			}
		}
	}
	coefficient, ok := new(big.Int).SetString(strings.ReplaceAll(text[first:last+1], ".", ""), 10)
	if !ok {
		return nil, "performance-number-invalid"
	}
	denominator := big.NewInt(1)
	if scale <= 0 {
		power := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-scale)), nil)
		coefficient.Mul(coefficient, power)
	} else {
		switch {
		case finalDigit%2 == 0:
			shift := min(uint(scale), coefficient.TrailingZeroBits())
			coefficient.Rsh(coefficient, shift)
			denominator.Exp(big.NewInt(5), big.NewInt(int64(scale)), nil)
			if denominator.BitLen()+scale-int(shift) > performanceArithmeticBits {
				return limit()
			}
			denominator.Lsh(denominator, uint(scale)-shift)
		case finalDigit == '5':
			// This intermediate power has a preflight bound of 2.4 times
			// the result budget; cancellation is exact before the final test.
			denominator.Exp(big.NewInt(5), big.NewInt(int64(scale)), nil)
			common := new(big.Int).GCD(nil, nil, coefficient, denominator)
			coefficient.Quo(coefficient, common)
			denominator.Quo(denominator, common)
			if denominator.BitLen()+scale > performanceArithmeticBits {
				return limit()
			}
			denominator.Lsh(denominator, uint(scale))
		default:
			denominator.Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
		}
	}
	if coefficient.BitLen() > performanceArithmeticBits || denominator.BitLen() > performanceArithmeticBits {
		return limit()
	}
	if text[0] == '-' {
		coefficient.Neg(coefficient)
	}
	return new(big.Rat).SetFrac(coefficient, denominator), ""
}

func performanceFraction(r *big.Rat) (*fraction.Fraction, string) {
	if r.Num().BitLen() > performanceArithmeticBits || r.Denom().BitLen() > performanceArithmeticBits {
		return nil, "performance-arithmetic-limit"
	}
	f, err := fraction.FromBigRat(r)
	if err != nil {
		return nil, "performance-number-unrepresentable"
	}
	return new(f), ""
}
func performanceShapeValid(e *sourceElement) bool {
	model := performanceModels[performanceType(e)]
	if model == "" {
		return true
	}
	var s strings.Builder
	for _, c := range e.children {
		s.WriteString(c.name)
		s.WriteByte(',')
	}
	ok, err := regexp.MatchString(model, s.String())
	return err == nil && ok
}
func performanceSwingField(e *sourceElement) PerformanceField {
	f := PerformanceField{Name: "$swing", SchemaType: "swing", Role: "swing", Basis: "explicit", Reading: formResolved()}
	s := &SwingDeclaration{Type: "eighth", Style: directText(e, "swing-style")}
	if c := e.child("swing-type"); c != nil {
		s.Type = valueText(c.value)
	}
	if e.child("straight") != nil {
		s.Form = "straight"
	} else {
		s.Form = "ratio"
		for i, k := range []string{"first", "second"} {
			c := e.child(k)
			if c == nil {
				f.Reading = formUnavailable("performance-shape-invalid", e.id)
				continue
			}
			raw := performanceRaw(c.value)
			v, st := performanceReadValue(c, "#text", "xs:positiveInteger", raw)
			if v == nil {
				f.Reading = st
				continue
			}
			if i == 0 {
				s.First = v.Number
			} else {
				s.Second = v.Number
			}
		}
	}
	if !performanceShapeValid(e) {
		f.Reading = formUnavailable("performance-shape-invalid", e.id)
	}
	if s.Type != "eighth" && s.Type != "16th" {
		f.Reading = formUnavailable("performance-token-unknown", e.id)
	}
	if f.Reading.Resolution == score.ResolutionResolved {
		f.Value = &PerformanceValue{Kind: "swing", Swing: s}
	}
	return f
}
