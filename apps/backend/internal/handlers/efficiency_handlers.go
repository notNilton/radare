package handlers

import (
	"encoding/json"
	"net/http"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/reconciliation"
)

type computeEfficiencyRequest struct {
	Streams map[string]float64              `json:"streams"`
	Config  reconciliation.EfficiencyConfig `json:"config"`
	Shifts  []reconciliation.ShiftSnapshot  `json:"shifts,omitempty"`
}

// ComputeEfficiencyKPIs calculates plant-wide industrial efficiency KPIs and
// optional per-shift comparisons from reconciled or measured stream values.
func ComputeEfficiencyKPIs(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	var req computeEfficiencyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
	}
	if len(req.Streams) == 0 {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Mapa de correntes é obrigatório"}
	}

	kpis, err := reconciliation.ComputePlantEfficiency(req.Streams, req.Config, req.Shifts)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(kpis)
}
