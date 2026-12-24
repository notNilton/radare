package handlers

import (
	"encoding/json"
	"net/http"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/reconciliation"
)

// AskProcessCopilot diagnoses reconciliation imbalances and returns deterministic
// or LLM-assisted engineering root causes and recommended actions.
func AskProcessCopilot(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	var req reconciliation.CopilotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
	}

	diagnosis, err := reconciliation.DiagnoseReconciliation(r.Context(), req)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusInternalServerError, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(diagnosis)
}
