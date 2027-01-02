package voiceleading

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/go-muse/musex/interval"
	"github.com/go-muse/musex/problemsolving/sonority/sonance"
	"github.com/go-muse/musex/system"
)

func measureHarmonization(r *HarmonizationRow, index int, o HarmonizationOptions) error {
	for p := 0; p+1 < len(r.Sonorities); p++ {
		c, err := Connect(r.Sonorities[p], r.Sonorities[p+1])
		if err != nil {
			return harmonizationErr(index, r.ID, "movement", p, p+1, -1, Pair{-1, -1}, err)
		}
		if r.Totals.Movement > system.Step(math.MaxInt)-c.Total {
			return harmonizationErr(index, r.ID, "movement", p, p+1, -1, Pair{-1, -1}, ErrComparisonOutOfRange)
		}
		r.Totals.Movement += c.Total
		r.Transitions = append(r.Transitions, HarmonizationTransition{From: p, To: p + 1, Connection: c})
	}
	if err := harmonizationFindings(r, index, o); err != nil {
		return err
	}
	for p, s := range r.Sonorities {
		score, err := harmonizationScore(s, o.Profile)
		if err != nil {
			pair := Pair{-1, -1}
			if pe, ok := err.(*harmonizationPairError); ok {
				pair = pe.pair
				err = pe.err
			}
			return harmonizationErr(index, r.ID, "sonance", p, p, -1, pair, err)
		}
		total := r.Totals.Sonance + score.Value()
		if !harmonizationFinite(total) {
			return harmonizationErr(index, r.ID, "sonance", p, p, -1, Pair{-1, -1}, ErrComparisonOutOfRange)
		}
		r.Totals.Sonance = total
		r.Sonance = append(r.Sonance, HarmonizationSonance{Position: p, Score: score})
	}
	return nil
}

type harmonizationPairError struct {
	pair Pair
	err  error
}

func (e *harmonizationPairError) Error() string { return e.err.Error() }

func harmonizationScore(s *Sonority, profile sonance.PairProfile) (sonance.Score, error) {
	// Preflight exactly the ScoreNotes distances to localize failures and guard
	// each actual bucket before incrementing. Do not multiply voice counts.
	var counts [12]int
	for i := range s.pitches {
		for j := i + 1; j < len(s.pitches); j++ {
			pair := Pair{i, j}
			d, err := s.sys.Distance(s.pitches[i], s.pitches[j])
			if err != nil || d == math.MinInt {
				if err == nil {
					err = system.ErrOutOfRange
				}
				return sonance.Score{}, &harmonizationPairError{pair, fmt.Errorf("%w: %w", sonance.ErrOutOfRange, err)}
			}
			if d < 0 {
				d = -d
			}
			bucket := int(d % 12)
			if counts[bucket] == math.MaxInt {
				return sonance.Score{}, &harmonizationPairError{pair, ErrComparisonOutOfRange}
			}
			counts[bucket]++
		}
	}
	score, err := sonance.ScoreNotes(s.sys, s.notes, profile)
	if err != nil {
		return sonance.Score{}, err
	}
	var total float64
	for _, c := range score.Contributions() {
		value := c.Value()
		if !harmonizationFinite(value) {
			return sonance.Score{}, ErrComparisonOutOfRange
		}
		total += value
		if !harmonizationFinite(total) {
			return sonance.Score{}, ErrComparisonOutOfRange
		}
	}
	if !harmonizationFinite(score.Value()) {
		return sonance.Score{}, ErrComparisonOutOfRange
	}
	return score, nil
}

func harmonizationFindings(r *HarmonizationRow, index int, o HarmonizationOptions) error {
	var selected [FindingOverlap + 1]bool
	for _, k := range o.Checks {
		selected[k] = true
		r.Counts = append(r.Counts, HarmonizationRuleCount{Kind: k})
	}
	if len(o.Checks) == 0 {
		return nil
	}
	parallel := selected[FindingFifths] || selected[FindingOctaves]
	fail := func(p, to int, pair Pair, err error) error {
		return harmonizationErr(index, r.ID, "findings", p, to, -1, pair, err)
	}
	// Validate every necessary vertical first, including for a one-position
	// chain. Written intervals require no additional chromatic subtraction.
	for p, s := range r.Sonorities {
		for i := range s.pitches {
			for j := i + 1; j < len(s.pitches); j++ {
				pair := Pair{i, j}
				if parallel {
					if _, err := interval.BetweenPitches(s.sys, s.pitches[i], s.pitches[j]); err != nil {
						return fail(p, p, pair, err)
					}
				}
				if selected[FindingCrossing] || selected[FindingOverlap] && j == i+1 {
					order, err := s.sys.Compare(s.pitches[i], s.pitches[j])
					if err != nil {
						return fail(p, p, pair, err)
					}
					if selected[FindingCrossing] && order > 0 {
						if err := appendHarmonizationFinding(r, HarmonizationFindingPlace{Kind: FindingCrossing, From: p, To: p, Pair: pair}, [2]VoiceMove{}); err != nil {
							return fail(p, p, pair, err)
						}
					}
				}
			}
		}
	}
	for p, t := range r.Transitions {
		from, to := t.Connection.From, t.Connection.To
		for i := range from.pitches {
			for j := i + 1; j < len(from.pitches); j++ {
				pair := Pair{i, j}
				moves := [2]VoiceMove{t.Connection.Moves[i], t.Connection.Moves[j]}
				var tr Transition
				if parallel {
					a, err := interval.BetweenPitches(from.sys, from.pitches[i], from.pitches[j])
					if err != nil {
						return fail(p, p+1, pair, err)
					}
					b, err := interval.BetweenPitches(to.sys, to.pitches[i], to.pitches[j])
					if err != nil {
						return fail(p, p+1, pair, err)
					}
					tr = Transition{From: Vertical{Sounding: true, Specific: a}, To: Vertical{Sounding: true, Specific: b}, Motion: classify(moves[0].Interval, moves[1].Interval)}
				}
				for _, kind := range o.Checks {
					place := HarmonizationFindingPlace{Kind: kind, From: p, To: p + 1, Pair: pair}
					switch kind {
					case FindingFifths, FindingOctaves:
						perfect := PerfectFifths
						if kind == FindingOctaves {
							perfect = PerfectOctaves
						}
						if strictParallel(tr, ParallelOptions{Perfect: perfect, Compound: o.Compound, Unisons: o.Unisons}) {
							if err := appendHarmonizationFinding(r, place, moves); err != nil {
								return fail(p, p+1, pair, err)
							}
						}
					case FindingOverlap:
						if j != i+1 {
							continue
						}
						start, err := from.sys.Compare(from.pitches[i], from.pitches[j])
						if err != nil {
							return fail(p, p+1, pair, err)
						}
						if start > 0 {
							continue
						}
						first, err := from.sys.Compare(to.pitches[i], from.pitches[j])
						if err != nil {
							return fail(p, p+1, pair, err)
						}
						second, err := from.sys.Compare(to.pitches[j], from.pitches[i])
						if err != nil {
							return fail(p, p+1, pair, err)
						}
						if first > 0 {
							place.Direction = LowerAbovePreviousUpper
							if err := appendHarmonizationFinding(r, place, moves); err != nil {
								return fail(p, p+1, pair, err)
							}
						}
						if second < 0 {
							place.Direction = UpperBelowPreviousLower
							if err := appendHarmonizationFinding(r, place, moves); err != nil {
								return fail(p, p+1, pair, err)
							}
						}
					}
				}
			}
		}
	}
	slices.SortFunc(r.Findings, func(a, b HarmonizationFinding) int {
		x, y := a.Place, b.Place
		return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.To, y.To), cmp.Compare(x.Pair.First, y.Pair.First), cmp.Compare(x.Pair.Second, y.Pair.Second), cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.Direction, y.Direction))
	})
	return nil
}
func appendHarmonizationFinding(r *HarmonizationRow, place HarmonizationFindingPlace, moves [2]VoiceMove) error {
	if r.Totals.Findings == math.MaxInt {
		return ErrComparisonOutOfRange
	}
	for j := range r.Counts {
		if r.Counts[j].Kind == place.Kind {
			if r.Counts[j].Count == math.MaxInt {
				return ErrComparisonOutOfRange
			}
			r.Counts[j].Count++
			break
		}
	}
	r.Totals.Findings++
	r.Findings = append(r.Findings, HarmonizationFinding{Place: place, From: r.Sonorities[place.From], To: r.Sonorities[place.To], Moves: moves})
	return nil
}
