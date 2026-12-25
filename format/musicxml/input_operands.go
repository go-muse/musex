package musicxml

import "errors"

// numericImportFailure identifies a refused model operand, rather than a
// structural prerequisite or a later derived calculation without one field.
func numericImportFailure(err error) *Error {
	e, ok := errors.AsType[*Error](err)
	if !ok || e.Field == nil {
		return nil
	}
	if e.Field.Number != nil || e.Field.EffectiveNumber != nil || e.Field.Reason == "non-finite-model" {
		return e
	}
	return nil
}

// earlierOperand selects between already admitted, placed numeric failures.
// Readers establish activation and prerequisites before offering a candidate.
func (im *importer) earlierOperand(original, alternative error) error {
	a := numericImportFailure(original)
	b := numericImportFailure(alternative)
	if a == nil || b == nil {
		return original
	}
	rank := func(e *Error) int {
		if n, ok := im.cfg.snapshot.index[inputKey{e.Field.Address.Entry, e.Field.Address.Path}]; ok {
			return n
		}
		return len(im.cfg.snapshot.fields)
	}
	if rank(b) < rank(a) {
		return alternative
	}
	return original
}

// operandFailure orders the actual mandatory failures of admitted parts. No
// operand or callback is replayed, and a nonnumeric barrier excludes later parts.
func (im *importer) operandFailure(original error) error {
	best := original
	for _, part := range im.parts {
		if part.numericFailure != nil {
			best = im.earlierOperand(best, part.numericFailure)
		}
	}
	return best
}
