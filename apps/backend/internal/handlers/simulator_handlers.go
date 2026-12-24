package handlers

import (
	"encoding/json"
	"net/http"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/reconciliation"

	"gonum.org/v1/gonum/mat"
)

// WhatIfSimulationRequest represents the JSON payload for running a what-if plant simulation.
type WhatIfSimulationRequest struct {
	Measurements   []float64       `json:"measurements"`
	Tolerances     []float64       `json:"tolerances"`
	Constraints    [][]float64     `json:"constraints"`
	Overrides      map[int]float64 `json:"overrides"`
	UnitPrices     []float64       `json:"unit_prices,omitempty"`
	FeedIndices    []int           `json:"feed_indices,omitempty"`
	ProductIndices []int           `json:"product_indices,omitempty"`
}

// WhatIfSimulationResponse represents the JSON output of a what-if plant simulation.
type WhatIfSimulationResponse struct {
	BaselineValues       []float64 `json:"baseline_values"`
	SimulatedValues      []float64 `json:"simulated_values"`
	DeltaValues          []float64 `json:"delta_values"`
	ProductYieldDeltaPct float64   `json:"product_yield_delta_pct"`
	MarginDeltaPerHour   float64   `json:"margin_delta_per_hour"`
	MarginDeltaPerDay    float64   `json:"margin_delta_per_day"`
}

// RunWhatIfSimulation executes a what-if scenario against the KKT reconciliation solver.
func RunWhatIfSimulation(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	var req WhatIfSimulationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
	}

	if len(req.Constraints) == 0 || len(req.Constraints[0]) == 0 {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Matriz de restrições é obrigatória"}
	}

	rows := len(req.Constraints)
	cols := len(req.Constraints[0])
	flat := make([]float64, 0, rows*cols)
	for _, row := range req.Constraints {
		if len(row) != cols {
			return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Todas as linhas da matriz de restrições devem ter o mesmo tamanho"}
		}
		flat = append(flat, row...)
	}

	res, err := reconciliation.SimulateScenario(reconciliation.SimulationRequest{
		BaseMeasurements: req.Measurements,
		Tolerances:       req.Tolerances,
		Constraints:      mat.NewDense(rows, cols, flat),
		Overrides:        req.Overrides,
		UnitPrices:       req.UnitPrices,
		FeedIndices:      req.FeedIndices,
		ProductIndices:   req.ProductIndices,
	})
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(WhatIfSimulationResponse{
		BaselineValues:       res.BaselineValues,
		SimulatedValues:      res.SimulatedValues,
		DeltaValues:          res.DeltaValues,
		ProductYieldDeltaPct: res.ProductYieldDeltaPct,
		MarginDeltaPerHour:   res.MarginDeltaPerHour,
		MarginDeltaPerDay:    res.MarginDeltaPerDay,
	})
}
