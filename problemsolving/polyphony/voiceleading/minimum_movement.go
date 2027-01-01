package voiceleading

import (
	"errors"
	"math/big"

	"github.com/go-muse/musex/system"
)

// ErrChainCostOutOfRange means the exact minimum complete-chain cost exceeds
// the nonnegative range of system.Step. It is not an individual edge error.
var ErrChainCostOutOfRange = errors.New("voiceleading: minimum chain cost out of range")

// MinimumMovementResult contains a canonical minimum complete chain and its
// cost in steps of the explicit system. HasOtherMinimum reports another
// distinct path with the same cost, excluding duplicate candidates.
// Each returned result owns its chain's mutable containers and wrappers.
// Assignment is shallow: copies share those containers. The zero value does
// not represent a found path; compare musical contents rather than addresses.
type MinimumMovementResult struct {
	Chain           ChordChain
	Total           system.Step
	HasOtherMinimum bool
}

type minimumMovementSuffix struct {
	cost big.Int
	ways uint8 // Zero is unreachable; two means at least two optimal suffixes.
	next int
}

// FindMinimumMovementChain returns the complete path with the smallest exact
// sum of Connection.Total. Equal minima use lexicographic original indices.
// It performs all FindChordChains validation before optimization, including
// unreachable and duplicate vertices and edges. It does not enumerate paths.
// No complete path returns nil, nil; no layers returns the allowed Start at
// cost zero. Errors return nil without partial results. Only an unrepresentable
// minimum sum returns ErrChainCostOutOfRange; edge errors retain their context.
// Calls are synchronous and safe concurrently on unchanged inputs. Inputs and
// source settings are not changed; sources are retained without being read.
// Independent results share no mutable containers. Callers synchronize their
// own concurrent input and result mutations.
func FindMinimumMovementChain(req ChordChainRequest) (*MinimumMovementResult, error) {
	g, err := prepareFiniteChainGraph(req)
	if err != nil {
		return nil, err
	}
	suffixes := minimumMovementSuffixes(g)
	start := &suffixes[0][0]
	if start.ways == 0 {
		return nil, nil
	}
	// MuseX supports 64-bit systems; Step is int and all edge costs are
	// nonnegative. big.Int comparisons above never overflow or saturate.
	if !start.cost.IsInt64() {
		return nil, ErrChainCostOutOfRange
	}
	path := make([]int, len(g.positions))
	for pos := 1; pos < len(path); pos++ {
		path[pos] = suffixes[pos-1][path[pos-1]].next
	}
	return &MinimumMovementResult{
		Chain:           finiteChainResult(g.positions, g.edges, path),
		Total:           system.Step(start.cost.Int64()),
		HasOtherMinimum: start.ways == 2,
	}, nil
}

func minimumMovementSuffixes(g *finiteChainGraph) [][]minimumMovementSuffix {
	states := make([][]minimumMovementSuffix, len(g.positions))
	last := len(states) - 1
	for pos := last; pos >= 0; pos-- {
		states[pos] = make([]minimumMovementSuffix, len(g.positions[pos]))
		for i, valid := range g.valid[pos] {
			if !valid {
				continue
			}
			current := &states[pos][i]
			if pos == last {
				current.ways = 1
				continue
			}
			for j, edge := range g.edges[pos][i] {
				tail := &states[pos+1][j]
				if !edge.allowed || tail.ways == 0 {
					continue
				}
				var candidate big.Int
				candidate.SetInt64(int64(edge.connection.Total))
				candidate.Add(&candidate, &tail.cost)
				comparison := candidate.Cmp(&current.cost)
				if current.ways == 0 || comparison < 0 {
					current.cost.Set(&candidate)
					current.ways, current.next = tail.ways, j
				} else if comparison == 0 {
					current.ways = min(2, current.ways+tail.ways)
					// Ascending original indices retain the first equal
					// continuation; its own canonical suffix is settled.
				}
			}
		}
	}
	return states
}

// MustFindMinimumMovementChain calls FindMinimumMovementChain and panics with
// its error. Like the ordinary operation, it returns nil when no path exists.
func MustFindMinimumMovementChain(req ChordChainRequest) *MinimumMovementResult {
	return must(FindMinimumMovementChain(req))
}
