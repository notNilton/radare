package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"radare-datarecon/apps/backend/internal/connectors"
	"radare-datarecon/apps/backend/internal/middleware"
	"time"
)

// ListSupportedConnectors handles GET /api/connectors/types.
// Returns the registered external historian connector types.
func ListSupportedConnectors(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodGet {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}
	if _, ok := middleware.TenantIDFromContext(r.Context()); !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Tenant não identificado"}
	}

	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(map[string]interface{}{
		"connectors": connectors.SupportedTypes(),
	})
}

// TestConnectorRequest is the payload for validating and testing a connector config.
type TestConnectorRequest struct {
	ConnectorType  string          `json:"connector_type"`
	Config         json.RawMessage `json:"config"`
	TestConnection *bool           `json:"test_connection,omitempty"`
}

// TestConnectorConnection handles POST /api/connectors/test.
// Validates the connector configuration and optionally tests live connectivity.
func TestConnectorConnection(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}
	tenantID, ok := middleware.TenantIDFromContext(r.Context())
	if !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Tenant não identificado"}
	}

	var req TestConnectorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
	}
	if req.ConnectorType == "" {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "connector_type é obrigatório"}
	}

	conn, err := connectors.Create(req.ConnectorType, req.Config)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	runTest := true
	if req.TestConnection != nil {
		runTest = *req.TestConnection
	}

	connected := false
	var connErr string
	if runTest {
		if err := conn.TestConnection(r.Context()); err != nil {
			slog.Warn("Connector connection test failed",
				"tenant_id", tenantID,
				"connector_type", req.ConnectorType,
				"error", err,
			)
			connErr = err.Error()
		} else {
			connected = true
		}
	}

	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(map[string]interface{}{
		"connector_type": conn.Name(),
		"valid":          true,
		"tested":         runTest,
		"connected":      connected,
		"error":          connErr,
	})
}

// PreviewConnectorRequest is the payload for triggering a manual tag-fetch preview.
type PreviewConnectorRequest struct {
	ConnectorType string          `json:"connector_type"`
	Config        json.RawMessage `json:"config"`
	Tags          []string        `json:"tags"`
	From          *time.Time      `json:"from,omitempty"`
	To            *time.Time      `json:"to,omitempty"`
}

// PreviewConnectorReadings handles POST /api/connectors/preview.
// Validates the connector config and fetches historical readings for the requested tags.
func PreviewConnectorReadings(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}
	tenantID, ok := middleware.TenantIDFromContext(r.Context())
	if !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Tenant não identificado"}
	}

	var req PreviewConnectorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
	}
	if req.ConnectorType == "" || len(req.Tags) == 0 {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "connector_type e tags são obrigatórios"}
	}

	conn, err := connectors.Create(req.ConnectorType, req.Config)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	to := time.Now().UTC()
	if req.To != nil {
		to = req.To.UTC()
	}
	from := to.Add(-1 * time.Hour)
	if req.From != nil {
		from = req.From.UTC()
	}

	readings, err := conn.FetchReadings(r.Context(), req.Tags, from, to)
	if err != nil {
		slog.Warn("Connector preview fetch failed",
			"tenant_id", tenantID,
			"connector_type", req.ConnectorType,
			"error", err,
		)
		return middleware.HTTPError{Code: http.StatusBadGateway, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(map[string]interface{}{
		"connector_type": conn.Name(),
		"from":           from,
		"to":             to,
		"count":          len(readings),
		"readings":       readings,
	})
}
