package reconciliation

import (
	"fmt"
	"math"

	"gonum.org/v1/gonum/mat"
)

const overrideTolerance = 1e-4

// SimulationRequest defines the inputs for a what-if plant simulation scenario.
type SimulationRequest struct {
	BaseMeasurements []float64
	Tolerances       []float64
	Constraints      *mat.Dense
	Overrides        map[int]float64
	UnitPrices       []float64
	FeedIndices      []int
	ProductIndices   []int
}

// SimulationResult holds the baseline, simulated, and economic delta outputs.
type SimulationResult struct {
	BaselineValues       []float64
	SimulatedValues      []float64
	DeltaValues          []float64
	ProductYieldDeltaPct float64
	MarginDeltaPerHour   float64
	MarginDeltaPerDay    float64
}

// SimulateScenario runs a baseline reconciliation and then re-solves with
// overridden stream values pinned via tight tolerances (1e-4) so the KKT
// Lagrange solver propagates perturbations across the plant mass balance.
func SimulateScenario(req SimulationRequest) (*SimulationResult, error) {
	n := len(req.BaseMeasurements)
	if len(req.UnitPrices) > 0 && len(req.UnitPrices) != n {
		return nil, fmt.Errorf("incompatibilidade de dimensão: preços unitários (%d) e medições (%d)", len(req.UnitPrices), n)
	}

	for idx, val := range req.Overrides {
		if idx < 0 || idx >= n {
			return nil, fmt.Errorf("índice de override fora dos limites: %d", idx)
		}
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return nil, fmt.Errorf("valor de override inválido para o índice %d", idx)
		}
	}
	for _, idx := range req.FeedIndices {
		if idx < 0 || idx >= n {
			return nil, fmt.Errorf("índice de carga (feed) fora dos limites: %d", idx)
		}
	}
	for _, idx := range req.ProductIndices {
		if idx < 0 || idx >= n {
			return nil, fmt.Errorf("índice de produto fora dos limites: %d", idx)
		}
	}

	baseline, err := Reconcile(req.BaseMeasurements, req.Tolerances, req.Constraints)
	if err != nil {
		return nil, fmt.Errorf("falha na reconciliação base: %w", err)
	}

	simMeasurements := make([]float64, n)
	copy(simMeasurements, req.BaseMeasurements)
	simTolerances := make([]float64, n)
	copy(simTolerances, req.Tolerances)

	for idx, val := range req.Overrides {
		simMeasurements[idx] = val
		simTolerances[idx] = overrideTolerance
	}

	simulated, err := Reconcile(simMeasurements, simTolerances, req.Constraints)
	if err != nil {
		return nil, fmt.Errorf("falha na reconciliação simulada: %w", err)
	}

	deltas := make([]float64, n)
	for i := 0; i < n; i++ {
		deltas[i] = simulated.ReconciledValues[i] - baseline.ReconciledValues[i]
	}

	var productYieldDeltaPct float64
	if len(req.ProductIndices) > 0 {
		var baseProdSum, simProdSum float64
		for _, idx := range req.ProductIndices {
			baseProdSum += baseline.ReconciledValues[idx]
			simProdSum += simulated.ReconciledValues[idx]
		}
		if baseProdSum != 0 {
			productYieldDeltaPct = ((simProdSum - baseProdSum) / math.Abs(baseProdSum)) * 100.0
		}
	}

	var marginDeltaPerHour float64
	if len(req.UnitPrices) > 0 {
		if len(req.FeedIndices) > 0 || len(req.ProductIndices) > 0 {
			for _, idx := range req.ProductIndices {
				marginDeltaPerHour += deltas[idx] * req.UnitPrices[idx]
			}
			for _, idx := range req.FeedIndices {
				marginDeltaPerHour -= deltas[idx] * req.UnitPrices[idx]
			}
		} else {
			for i := 0; i < n; i++ {
				marginDeltaPerHour += deltas[i] * req.UnitPrices[i]
			}
		}
	}

	return &SimulationResult{
		BaselineValues:       baseline.ReconciledValues,
		SimulatedValues:      simulated.ReconciledValues,
		DeltaValues:          deltas,
		ProductYieldDeltaPct: productYieldDeltaPct,
		MarginDeltaPerHour:   marginDeltaPerHour,
		MarginDeltaPerDay:    marginDeltaPerHour * 24.0,
	}, nil
}
