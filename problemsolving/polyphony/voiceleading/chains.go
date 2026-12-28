package voiceleading

import (
	"slices"

	"github.com/go-muse/musex/chord"
	"github.com/go-muse/musex/note"
	"github.com/go-muse/musex/system"
)

// ChainConditions enables only the stated constraints. Its zero value
// disables all constraints. Perfect zero also requires false parallel flags.
type ChainConditions struct {
	NoCrossings bool
	Distances   DistanceNorm
	Parallels   ParallelOptions
}

// ChainRequest supplies exactly three finite layers, with an explicit system
// and the same positive voice count throughout. Notes remain in record order.
type ChainRequest struct {
	Start      chord.Chord
	First      []chord.Chord
	Second     []chord.Chord
	System     *system.System
	Conditions ChainConditions
}

// Chain is one complete path, in first-then-second candidate order. Indices
// identify the first equal chord in each original layer. Each chain owns its
// wrappers and slices; within it Connections link the corresponding Sonorities.
// Copying a Chain by assignment shares those caller-owned containers.
type Chain struct {
	FirstIndex, SecondIndex int
	Sonorities              [3]*Sonority
	Connections             [2]Connection
}

// FindThreeChordChains enumerates every distinct complete path satisfying the
// enabled conditions, without ranking or generating notes. Every vertex and
// edge (including Connect.Total) is measured before filtering, even when a
// condition would reject it. Errors return no partial paths and preserve
// dependency causes. ChordError indices are Start=0, First=1+i,
// Second=1+len(First)+j. System is mandatory, including for empty layers.
func FindThreeChordChains(req ChainRequest) ([]Chain, error) {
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
	cs := append([]chord.Chord{req.Start}, req.First...)
	cs = append(cs, req.Second...)
	ss := make([]*Sonority, len(cs))
	n := req.Start.Len()
	for i, c := range cs {
		if !c.IsValid() {
			return nil, chordErr(i, -1, unset("chord", chord.ErrUnset))
		}
		if c.Len() == 0 || c.Len() != n {
			return nil, chordErr(i, -1, ErrVoiceCount)
		}
		for j, x := range c.Notes() {
			if err := operationNote(&sys, x, true); err != nil {
				return nil, chordErr(i, j, err)
			}
		}
		s, err := NewSonority(c, &sys)
		if err != nil {
			return nil, remapChordError(i, err)
		}
		ss[i] = s
	}
	if err := operationNorm(req.Conditions.Distances, n, true); err != nil {
		return nil, err
	}
	a, b := ss[1:1+len(req.First)], ss[1+len(req.First):]
	first := make([]Connection, len(a))
	second := make([][]Connection, len(a))
	firstOK := make([]bool, len(a))
	secondOK := make([][]bool, len(a))
	for i, s := range a {
		c, ok, err := chainEdge(ss[0], s, p)
		if err != nil {
			return nil, err
		}
		first[i], firstOK[i] = c, ok
	}
	for i, s := range a {
		second[i], secondOK[i] = make([]Connection, len(b)), make([]bool, len(b))
		for j, t := range b {
			c, ok, err := chainEdge(s, t, p)
			if err != nil {
				return nil, err
			}
			second[i][j], secondOK[i][j] = c, ok
		}
	}
	valid := make([]bool, len(ss))
	for i, s := range ss {
		ok, err := operationDistances(s, req.Conditions.Distances)
		if err != nil {
			return nil, err
		}
		valid[i] = ok && (!req.Conditions.NoCrossings || len(s.crossed()) == 0)
	}
	var out []Chain
	for i := range a {
		if !valid[0] || !valid[1+i] || !firstOK[i] || earlierSonority(a, i) {
			continue
		}
		for j := range b {
			if !valid[1+len(a)+j] || !secondOK[i][j] || earlierSonority(b, j) {
				continue
			}
			path := Chain{FirstIndex: i, SecondIndex: j,
				Sonorities: [3]*Sonority{cloneSonority(ss[0]), cloneSonority(a[i]), cloneSonority(b[j])}}
			path.Connections[0] = cloneConnection(first[i], path.Sonorities[0], path.Sonorities[1])
			path.Connections[1] = cloneConnection(second[i][j], path.Sonorities[1], path.Sonorities[2])
			out = append(out, path)
		}
	}
	return out, nil
}

func earlierSonority(layer []*Sonority, index int) bool {
	return slices.ContainsFunc(layer[:index], func(s *Sonority) bool {
		return slices.EqualFunc(s.notes, layer[index].notes, note.Note.Equal)
	})
}

func cloneSonority(s *Sonority) *Sonority {
	out := *s
	return &out
}

func cloneConnection(c Connection, from, to *Sonority) Connection {
	c.From, c.To = from, to
	c.Moves = slices.Clone(c.Moves)
	c.Common = slices.Clone(c.Common)
	return c
}

// chainEdge composes the same interval measurement and strict parallel
// predicate as Analysis, without assigning artificial time to the two chords.
func chainEdge(from, to *Sonority, opts ParallelOptions) (Connection, bool, error) {
	c, err := Connect(from, to)
	if err != nil {
		return Connection{}, false, err
	}
	ok := true
	if opts.Perfect != 0 {
		for i := range from.notes {
			for j := i + 1; j < len(from.notes); j++ {
				x, err := measurePair(from.sys, from.pitches, i, j)
				if err != nil {
					return Connection{}, false, err
				}
				y, err := measurePair(to.sys, to.pitches, i, j)
				if err != nil {
					return Connection{}, false, err
				}
				t := Transition{
					From:  Vertical{Sounding: true, Specific: x.Interval, Chromatic: x.Chromatic},
					To:    Vertical{Sounding: true, Specific: y.Interval, Chromatic: y.Chromatic},
					First: c.Moves[i].Interval, Second: c.Moves[j].Interval,
					Motion: classify(c.Moves[i].Interval, c.Moves[j].Interval),
				}
				if strictParallel(t, opts) {
					ok = false
				}
			}
		}
	}
	return c, ok, nil
}

// MustFindThreeChordChains is like FindThreeChordChains but panics with its error.
func MustFindThreeChordChains(req ChainRequest) []Chain { return must(FindThreeChordChains(req)) }
