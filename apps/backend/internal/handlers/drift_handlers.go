package handlers

import (
	"encoding/json"
	"net/http"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/reconciliation/drift"
)

type analyzeDriftRequest struct {
	Tags          []string    `json:"tags"`
	History       [][]float64 `json:"history"`
	Tolerances    []float64   `json:"tolerances"`
	IntervalHours float64     `json:"interval_hours"`
}

type analyzeDriftResponse struct {
	Forecasts []drift.DriftForecast `json:"forecasts"`
}

// AnalyzeSensorDrift computes predictive calibration drift forecasts for a batch of sensors.
func AnalyzeSensorDrift(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	var req analyzeDriftRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
	}
	if len(req.Tags) == 0 {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Lista de tags é obrigatória"}
	}

	forecasts, err := drift.AnalyzePlantDrift(req.Tags, req.History, req.Tolerances, req.IntervalHours)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(analyzeDriftResponse{Forecasts: forecasts})
}
