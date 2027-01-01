package voiceleading

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/system"
)

// ChordChainRequest supplies a start and finite layers of complete chords in
// nominal bass-to-top voice order. System is mandatory, including without
// layers. Nil Layers means no subsequent positions; a nil inner slice is an
// empty layer. All chords must have the same positive voice count.
// Inputs are neither modified nor retained through mutable input containers.
type ChordChainRequest struct {
	Start      chord.Chord
	Layers     [][]chord.Chord
	System     *system.System
	Conditions ChainConditions
}

// ChordChain is one complete path. Indices identify the first equal candidate
// in each original layer. Each result owns its slices, Sonority wrappers and
// connection Moves/Common slices. Within a result, connection endpoints are
// the adjacent Sonorities. Assignment shares these caller-owned containers;
// independently returned results do not share mutable containers or wrappers.
// The zero value does not represent a found path. Use musical Equal methods
// to compare contents; ChordChain is not comparable with ==.
type ChordChain struct {
	Indices     []int
	Sonorities  []*Sonority
	Connections []Connection
}

// ChainChordError locates an invalid chord or note in the original request.
// Layer and Candidate are both -1 for Start. Note is -1 for a container or
// a failure without a known note. Inspect causes with errors.Is/AsType.
type ChainChordError struct {
	Layer, Candidate, Note int
	Err                    error
}

// Error describes the location, or returns an empty string without a cause.
func (e *ChainChordError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return fmt.Sprintf("voiceleading: layer %d candidate %d note %d: %v", e.Layer, e.Candidate, e.Note, e.Err)
}

// Unwrap returns the cause, or nil for a nil receiver.
func (e *ChainChordError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ChainConnectionError locates a failed neighboring connection. Layer is the
// destination layer; FromIndex is -1 for Start, otherwise an original index in
// Layer-1. ToIndex is an original index in Layer. Causes remain inspectable.
type ChainConnectionError struct {
	Layer, FromIndex, ToIndex int
	Err                       error
}

// Error describes the connection, or returns an empty string without a cause.
func (e *ChainConnectionError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return fmt.Sprintf("voiceleading: layer %d connection %d -> %d: %v", e.Layer, e.FromIndex, e.ToIndex, e.Err)
}

// Unwrap returns the cause, or nil for a nil receiver.
func (e *ChainConnectionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type finiteChainEdge struct {
	connection Connection
	allowed    bool
}

// FindChordChains returns every distinct complete path in lexicographic
// original-index order, without ranking or a fixed length/result limit.
// It checks system, option shapes, all chords, norm applicability, all edges
// (Connect before every selected parallel pair), then vertex conditions before
// deduplication and filtering. Empty layers and rejected paths hide no errors.
// Errors return nil without partial results and preserve dependency causes.
// Without layers a valid allowed start yields one path without connections.
// Calls are synchronous and safe concurrently on unchanged inputs. Subsequent
// input/system replacement does not change results; note sources are retained
// without reading settings. Callers synchronize their own input/DTO mutations.
func FindChordChains(req ChordChainRequest) ([]ChordChain, error) {
	g, err := prepareFiniteChainGraph(req)
	if err != nil {
		return nil, err
	}
	return enumerateFiniteChains(g.positions, g.edges, g.valid), nil
}

type finiteChainGraph struct {
	positions [][]*Sonority
	edges     [][][]finiteChainEdge
	valid     [][]bool
}

// prepareFiniteChainGraph finishes every mandatory measurement before
// filtering. Both searches share its validation order and original indices.
func prepareFiniteChainGraph(req ChordChainRequest) (*finiteChainGraph, error) {
	if err := explicitSystem(req.System); err != nil {
		return nil, err
	}
	if err := operationNorm(req.Conditions.Distances, 0, false); err != nil {
		return nil, err
	}
	p := req.Conditions.Parallels
	if p.Perfect == 0 && (p.Compound || p.Unisons) || p.Perfect != 0 && !validPerfect(p.Perfect) {
		return nil, ErrOption
	}

	sys := *req.System
	start, err := finiteChainSonority(req.Start, &sys, req.Start.Len(), -1, -1)
	if err != nil {
		return nil, err
	}
	// Position zero is Start; the remaining positions correspond to Layers.
	positions := make([][]*Sonority, len(req.Layers)+1)
	positions[0] = []*Sonority{start}
	for l, layer := range req.Layers {
		positions[l+1] = make([]*Sonority, len(layer))
		for i, c := range layer {
			s, err := finiteChainSonority(c, &sys, req.Start.Len(), l, i)
			if err != nil {
				return nil, err
			}
			positions[l+1][i] = s
		}
	}
	if err := operationNorm(req.Conditions.Distances, req.Start.Len(), true); err != nil {
		return nil, err
	}

	edges := make([][][]finiteChainEdge, len(req.Layers))
	for l := range edges {
		edges[l] = make([][]finiteChainEdge, len(positions[l]))
		for i, from := range positions[l] {
			edges[l][i] = make([]finiteChainEdge, len(positions[l+1]))
			for j, to := range positions[l+1] {
				c, allowed, err := chainEdge(from, to, p)
				if err != nil {
					fromIndex := i
					if l == 0 {
						fromIndex = -1
					}
					return nil, &ChainConnectionError{Layer: l, FromIndex: fromIndex, ToIndex: j, Err: err}
				}
				edges[l][i][j] = finiteChainEdge{connection: c, allowed: allowed}
			}
		}
	}

	valid := make([][]bool, len(positions))
	for pos, ss := range positions {
		valid[pos] = make([]bool, len(ss))
		for i, s := range ss {
			allowed, err := operationDistances(s, req.Conditions.Distances)
			if err != nil {
				candidate := i
				if pos == 0 {
					candidate = -1
				}
				return nil, &ChainChordError{Layer: pos - 1, Candidate: candidate, Note: -1, Err: err}
			}
			valid[pos][i] = allowed && (!req.Conditions.NoCrossings || len(s.crossed()) == 0)
		}
	}
	// All mandatory measurements have finished. Only first equal candidates
	// participate in enumeration; equal notes retain the first sources.
	for pos := 1; pos < len(positions); pos++ {
		for i := range positions[pos] {
			if earlierSonority(positions[pos], i) {
				valid[pos][i] = false
			}
		}
	}
	return &finiteChainGraph{positions: positions, edges: edges, valid: valid}, nil
}

func finiteChainSonority(c chord.Chord, sys *system.System, voices, layer, candidate int) (*Sonority, error) {
	at := func(index int, err error) error {
		return &ChainChordError{Layer: layer, Candidate: candidate, Note: index, Err: err}
	}
	if !c.IsValid() {
		return nil, at(-1, unset("chord", chord.ErrUnset))
	}
	if c.Len() == 0 || c.Len() != voices {
		return nil, at(-1, ErrVoiceCount)
	}
	for i, n := range c.Notes() {
		if err := operationNote(sys, n, true); err != nil {
			return nil, at(i, err)
		}
	}
	s, err := NewSonority(c, sys)
	if err != nil {
		index := -1
		if at, ok := errors.AsType[*ChordError](err); ok {
			index = at.Note
		}
		return nil, at(index, err)
	}
	return s, nil
}

func enumerateFiniteChains(positions [][]*Sonority, edges [][][]finiteChainEdge, valid [][]bool) []ChordChain {
	if !valid[0][0] {
		return nil
	}
	// Reachability is computed only after validation. It avoids repeatedly
	// exploring dead prefixes while preserving the input order of all paths.
	for pos := len(positions) - 2; pos >= 0; pos-- {
		for i := range positions[pos] {
			canFinish := false
			for j, e := range edges[pos][i] {
				if e.allowed && valid[pos+1][j] {
					canFinish = true
					break
				}
			}
			valid[pos][i] = valid[pos][i] && canFinish
		}
	}
	if !valid[0][0] {
		return nil
	}
	var out []ChordChain
	path := make([]int, len(positions))
	// Explicit DFS cursor: no recursion and no product of layer sizes.
	for pos := 1; pos > 0; {
		if pos == len(positions) {
			out = append(out, finiteChainResult(positions, edges, path))
			pos--
			path[pos]++
			continue
		}
		i := path[pos]
		if i == len(positions[pos]) {
			path[pos] = 0
			pos--
			path[pos]++
		} else if valid[pos][i] && edges[pos-1][path[pos-1]][i].allowed {
			pos++
		} else {
			path[pos]++
		}
	}
	return out
}

func finiteChainResult(positions [][]*Sonority, edges [][][]finiteChainEdge, path []int) ChordChain {
	chain := ChordChain{
		Indices: slices.Clone(path[1:]), Sonorities: make([]*Sonority, len(path)),
		Connections: make([]Connection, len(edges)),
	}
	for pos, i := range path {
		chain.Sonorities[pos] = cloneSonority(positions[pos][i])
		if pos > 0 {
			chain.Connections[pos-1] = cloneConnection(edges[pos-1][path[pos-1]][i].connection,
				chain.Sonorities[pos-1], chain.Sonorities[pos])
		}
	}
	return chain
}

// MustFindChordChains is like FindChordChains but panics with its error.
func MustFindChordChains(req ChordChainRequest) []ChordChain { return must(FindChordChains(req)) }
