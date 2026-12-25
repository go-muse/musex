package scalechoice

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/system"
)

func readContexts(notes []note.Note, explicit *system.System) ([]placeContext, *system.System, error) {
	return resolveContexts(snapshotContexts(notes, cloneSystem(explicit)))
}

// snapshotContexts records sources without requiring a system common to all
// places. explicit, when present, is already owned by this analysis call.
func snapshotContexts(notes []note.Note, explicit *system.System) []placeContext {
	contexts := make([]placeContext, len(notes))
	if explicit != nil {
		for j := range contexts {
			contexts[j].sys = explicit
		}
		return contexts
	}
	var sources []note.Note
	var cached []placeContext
	for j, n := range notes {
		found := false
		for k, previous := range sources {
			if n.SameSource(previous) {
				contexts[j] = cached[k]
				found = true
				break
			}
		}
		if found {
			continue
		}
		var current placeContext
		set, err := n.Settings()
		switch {
		case errors.Is(err, note.ErrNoSource):
			current.err = errors.Join(ErrNoSystem, err)
		case err != nil:
			current.err = errors.Join(ErrContext, err)
		default:
			current.sys = cloneSystem(set.System())
		}
		if n.IsBound() {
			sources = append(sources, n)
			cached = append(cached, current)
		}
		contexts[j] = current
	}
	return contexts
}

// resolveContexts assigns local place diagnostics and finds the common system
// of this set, without changing or rereading the shared source snapshots.
func resolveContexts(snapshots []placeContext) ([]placeContext, *system.System, error) {
	contexts := slices.Clone(snapshots)
	var common *system.System
	var commonErr error
	for j, current := range contexts {
		if current.err != nil {
			current.err = fmt.Errorf("place %d: %w", j, current.err)
			if commonErr == nil {
				commonErr = current.err
			}
		} else if common == nil {
			common = current.sys
		} else if !common.Equal(current.sys) && commonErr == nil {
			commonErr = errors.Join(ErrDifferentSystems, note.ErrDifferentSystems)
		}
		contexts[j] = current
	}
	if commonErr != nil {
		return contexts, nil, commonErr
	}
	return contexts, common, nil
}
