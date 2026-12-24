package handlers

import (
	"encoding/json"
	"net/http"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/reconciliation"
)

type evaluateFinancialImpactRequest struct {
	Streams       []reconciliation.StreamCostInput `json:"streams"`
	Measured      []float64                        `json:"measured"`
	Reconciled    []float64                        `json:"reconciled"`
	OutlierIdx    *int                             `json:"outlierIdx,omitempty"`
	HoursPerMonth float64                          `json:"hoursPerMonth,omitempty"`
}

// EvaluateFinancialImpact computes hourly and monthly financial exposure from measured and reconciled stream flows.
func EvaluateFinancialImpact(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	var req evaluateFinancialImpactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
	}
	if len(req.Streams) == 0 {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Lista de correntes é obrigatória"}
	}

	outlierIdx := -1
	if req.OutlierIdx != nil {
		outlierIdx = *req.OutlierIdx
	}

	report, err := reconciliation.ComputeFinancialImpact(
		req.Streams,
		req.Measured,
		req.Reconciled,
		outlierIdx,
		req.HoursPerMonth,
	)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(report)
}
