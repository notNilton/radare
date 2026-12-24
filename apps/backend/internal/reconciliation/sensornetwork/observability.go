// Package sensornetwork classifies observability and redundancy for a measurement network
// defined by linear balance equations (B*x = 0), and greedily recommends where to add
// sensors under a budget. It implements the classical sequential-elimination method for
// observability classification (cf. Kretsovalis & Mah, 1987; Stanley & Mah, 1981) and
// treats sensor placement as the cost/precision trade-off studied by Kelly (1988) and
// Bagajewicz (2000) — see docs/planning/06-PHASE-6-HEURISTIC-OPTIMIZATION.md, Section 5.
package sensornetwork

import (
	"errors"
	"math"

	"gonum.org/v1/gonum/mat"
)

// StreamClass categorizes a variable/stream in the measurement network.
type StreamClass string

const (
	// StreamRedundant is a measured variable whose value can be cross-checked by balance equations.
	StreamRedundant StreamClass = "redundant"
	// StreamNonRedundant is a measured variable with no independent cross-check (its reconciled value equals its measurement).
	StreamNonRedundant StreamClass = "non_redundant"
	// StreamCalculable is an unmeasured variable that can be uniquely determined from measured variables and balances.
	StreamCalculable StreamClass = "calculable"
	// StreamUnobservable is an unmeasured variable that cannot be determined from available sensors and balances.
	StreamUnobservable StreamClass = "unobservable"
)

// Report summarizes which variables can be determined (directly measured, or calculable
// from the balance equations given the measured ones), which measured variables are
// redundant, and how much redundancy is left over once every determinable variable has
// been resolved.
type Report struct {
	// Observable[i] is true if variable i is measured, or can be uniquely calculated from
	// the balance equations given the measured variables.
	Observable []bool
	// Redundant[i] is true if variable i is measured AND remains observable if its sensor
	// were removed (i.e. it participates in at least one redundant cross-check).
	Redundant []bool
	// Unobservable lists the indices of variables that remain unknown even after
	// elimination — no combination of sensors and equations determines them.
	Unobservable []int
	// NonRedundant lists the indices of measured variables that have no redundancy.
	NonRedundant []int
	// Classification provides the per-variable StreamClass.
	Classification []StreamClass
	// Redundancy is the number of independent balance equations left over after resolving
	// every determinable variable (rank(B) - rank(B_u)).
	Redundancy int
	// Rank is the numerical rank of the constraint matrix B.
	Rank int
}

func matrixRank(m *mat.Dense) int {
	if m == nil {
		return 0
	}
	r, c := m.Dims()
	if r == 0 || c == 0 {
		return 0
	}
	var svd mat.SVD
	if !svd.Factorize(m, mat.SVDNone) {
		return 0
	}
	values := svd.Values(nil)
	if len(values) == 0 || values[0] == 0 {
		return 0
	}
	tol := math.Max(float64(r), float64(c)) * 1e-12 * values[0]
	rank := 0
	for _, v := range values {
		if v > tol {
			rank++
		}
	}
	return rank
}

func submatrixCols(m *mat.Dense, cols []int) *mat.Dense {
	if len(cols) == 0 {
		return nil
	}
	r, _ := m.Dims()
	data := make([]float64, r*len(cols))
	for i := 0; i < r; i++ {
		for j, col := range cols {
			data[i*len(cols)+j] = m.At(i, col)
		}
	}
	return mat.NewDense(r, len(cols), data)
}

// Analyze classifies a network's observability and redundancy using numerical rank
// decomposition of the unmeasured submatrix B_u (Crowe et al., 1983; Kretsovalis & Mah, 1987).
// This handles coupled multi-equation systems that single-equation elimination cannot resolve.
func Analyze(constraints *mat.Dense, measured []bool) (*Report, error) {
	if constraints == nil {
		return nil, errors.New("constraints matrix cannot be nil")
	}
	numConstraints, numVars := constraints.Dims()
	if len(measured) != numVars {
		return nil, errors.New("measured mask length must match the number of variables")
	}

	rankB := matrixRank(constraints)
	if numConstraints == 0 || numVars == 0 {
		obs := append([]bool(nil), measured...)
		red := make([]bool, numVars)
		cls := make([]StreamClass, numVars)
		var unobs, nonRed []int
		for i, m := range measured {
			if m {
				cls[i] = StreamNonRedundant
				nonRed = append(nonRed, i)
			} else {
				cls[i] = StreamUnobservable
				unobs = append(unobs, i)
			}
		}
		return &Report{
			Observable:     obs,
			Redundant:      red,
			Unobservable:   unobs,
			NonRedundant:   nonRed,
			Classification: cls,
			Redundancy:     0,
			Rank:           rankB,
		}, nil
	}

	var unmeasuredCols []int
	for c, m := range measured {
		if !m {
			unmeasuredCols = append(unmeasuredCols, c)
		}
	}

	rankBu := matrixRank(submatrixCols(constraints, unmeasuredCols))
	redundancy := rankB - rankBu
	if redundancy < 0 {
		redundancy = 0
	}

	observable := make([]bool, numVars)
	redundant := make([]bool, numVars)
	classification := make([]StreamClass, numVars)
	var unobservable []int
	var nonRedundant []int

	for c := 0; c < numVars; c++ {
		if measured[c] {
			observable[c] = true
			// Variable c is redundant iff removing its sensor still leaves it observable,
			// i.e., adding column c to B_u increases the rank of B_u.
			plusCols := make([]int, len(unmeasuredCols)+1)
			copy(plusCols, unmeasuredCols)
			plusCols[len(unmeasuredCols)] = c
			if matrixRank(submatrixCols(constraints, plusCols)) > rankBu {
				redundant[c] = true
				classification[c] = StreamRedundant
			} else {
				classification[c] = StreamNonRedundant
				nonRedundant = append(nonRedundant, c)
			}
		} else {
			// Unmeasured variable c is observable iff removing it from B_u drops rank(B_u).
			minusCols := make([]int, 0, len(unmeasuredCols)-1)
			for _, u := range unmeasuredCols {
				if u != c {
					minusCols = append(minusCols, u)
				}
			}
			if matrixRank(submatrixCols(constraints, minusCols)) < rankBu {
				observable[c] = true
				classification[c] = StreamCalculable
			} else {
				classification[c] = StreamUnobservable
				unobservable = append(unobservable, c)
			}
		}
	}

	return &Report{
		Observable:     observable,
		Redundant:      redundant,
		Unobservable:   unobservable,
		NonRedundant:   nonRedundant,
		Classification: classification,
		Redundancy:     redundancy,
		Rank:           rankB,
	}, nil
}

// SuggestSensors greedily recommends up to budget additional sensor placements (among
// currently unmeasured variables) that maximize the resulting redundancy degree — a
// simplified, computational analogue of instrumentation network design under a fixed
// sensor budget.
func SuggestSensors(constraints *mat.Dense, measured []bool, budget int) ([]int, error) {
	if constraints == nil {
		return nil, errors.New("constraints matrix cannot be nil")
	}
	_, numVars := constraints.Dims()
	if len(measured) != numVars {
		return nil, errors.New("measured mask length must match the number of variables")
	}
	if budget <= 0 {
		return []int{}, nil
	}

	current := append([]bool(nil), measured...)
	suggestions := make([]int, 0, budget)

	for step := 0; step < budget; step++ {
		bestCandidate, bestRedundancy, bestUnobs := -1, -1, numVars+1
		for c, isMeasured := range current {
			if isMeasured {
				continue
			}
			trial := append([]bool(nil), current...)
			trial[c] = true
			report, err := Analyze(constraints, trial)
			if err != nil {
				return nil, err
			}
			if report.Redundancy > bestRedundancy ||
				(report.Redundancy == bestRedundancy && len(report.Unobservable) < bestUnobs) {
				bestRedundancy = report.Redundancy
				bestUnobs = len(report.Unobservable)
				bestCandidate = c
			}
		}
		if bestCandidate == -1 {
			break
		}
		current[bestCandidate] = true
		suggestions = append(suggestions, bestCandidate)
	}

	return suggestions, nil
}
