package handlers

import (
	"encoding/json"
	"net/http"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/reconciliation"
)

type convertStreamsRequest struct {
	Streams []reconciliation.RawStreamReading `json:"streams"`
}

type convertStreamsResponse struct {
	Streams []reconciliation.ConvertedStream `json:"streams"`
}

// ConvertStreamProperties estimates density, mass flow, specific enthalpy, and energy flow for a batch of streams.
func ConvertStreamProperties(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	var req convertStreamsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
	}
	if len(req.Streams) == 0 {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Lista de correntes é obrigatória"}
	}

	converted, err := reconciliation.ConvertStreamsBatch(req.Streams)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(convertStreamsResponse{Streams: converted})
}
