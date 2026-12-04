package harmony

import (
	"errors"
	"fmt"

	"github.com/go-muse/musex/duration"
)

var (
	// ErrContextPosition reports an unset position or invalid span boundary.
	ErrContextPosition = errors.New("harmony: invalid tonal context position")
	// ErrContextConflict reports different contexts at the requested position.
	ErrContextConflict = errors.New("harmony: conflicting tonal contexts")
)

// ContextSpan applies its context from Start up to, but excluding, End.
// An unset End defers to the next strictly later Start, if present.
type ContextSpan struct {
	Start, End duration.Position
	Context    TonalContext
}

// ContextAt returns the explicit context for pos. It validates the query and
// all spans before considering conflicts or gaps at pos. Spans need not be
// sorted. Overlaps with equal contexts are compatible.
func ContextAt(pos duration.Position, spans ...ContextSpan) (TonalContext, error) {
	if !pos.IsSet() {
		return TonalContext{}, ErrContextPosition
	}
	var latest duration.Position
	var explicit, open contextMatch
	for i, span := range spans {
		if !span.Start.IsSet() || (span.End.IsSet() && span.End.Compare(span.Start) <= 0) {
			return TonalContext{}, fmt.Errorf("span %d: %w", i+1, ErrContextPosition)
		}
		if !span.Context.IsValid() {
			return TonalContext{}, fmt.Errorf("span %d: %w", i+1, ErrNoContext)
		}
		if span.Start.Compare(pos) > 0 {
			continue
		}
		// Any later start ends all earlier open spans, even if the later
		// span itself ends before the query.
		if span.Start.Compare(latest) > 0 {
			latest, open = span.Start, contextMatch{}
		}
		if span.End.IsSet() {
			if pos.Compare(span.End) < 0 {
				explicit.add(span.Context)
			}
		} else if span.Start.Equal(latest) {
			open.add(span.Context)
		}
	}
	if open.context.IsValid() {
		explicit.add(open.context)
	}
	if explicit.conflict || open.conflict {
		return TonalContext{}, ErrContextConflict
	}
	if !explicit.context.IsValid() {
		return TonalContext{}, ErrNoContext
	}
	return explicit.context, nil
}

type contextMatch struct {
	context  TonalContext
	conflict bool
}

func (m *contextMatch) add(c TonalContext) {
	if m.context.IsValid() && !m.context.Equal(c) {
		m.conflict = true
	}
	m.context = c
}
