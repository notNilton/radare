package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/reconciliation"

	"gonum.org/v1/gonum/mat"
)

// ImportTopologyCSVRequest defines the payload for POST /api/reconcile/bulk/topology.
type ImportTopologyCSVRequest struct {
	EquipmentCSV string `json:"equipment_csv"`
	StreamsCSV   string `json:"streams_csv"`
}

// BatchReconciliationCSVRequest defines the payload for POST /api/reconcile/bulk/batch.
type BatchReconciliationCSVRequest struct {
	CSVData     string      `json:"csv_data"`
	StreamOrder []string    `json:"stream_order"`
	Tolerances  []float64   `json:"tolerances"`
	Constraints [][]float64 `json:"constraints"`
	Alpha       float64     `json:"alpha,omitempty"`
}

// ImportTopologyCSV parses equipment.csv and streams.csv into a plant topology and constraint matrix.
func ImportTopologyCSV(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	var req ImportTopologyCSVRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("Corpo da requisição inválido: %v", err)}
	}

	topo, err := reconciliation.ParseTopologyCSV(req.EquipmentCSV, req.StreamsCSV)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(topo); err != nil {
		return err
	}
	return nil
}

// RunBatchReconciliationCSV runs batch time-series reconciliation and gross-error ranking on CSV data.
func RunBatchReconciliationCSV(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	var req BatchReconciliationCSVRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("Corpo da requisição inválido: %v", err)}
	}

	if len(req.Constraints) == 0 {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "A matriz 'constraints' não pode estar vazia"}
	}
	rows := len(req.Constraints)
	cols := len(req.Constraints[0])
	if cols == 0 {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "A matriz 'constraints' não pode ter linhas vazias"}
	}

	constraints := mat.NewDense(rows, cols, nil)
	for i, row := range req.Constraints {
		if len(row) != cols {
			return middleware.HTTPError{
				Code:    http.StatusBadRequest,
				Message: fmt.Sprintf("Linha %d de 'constraints' tem %d colunas, esperado %d", i, len(row), cols),
			}
		}
		constraints.SetRow(i, row)
	}

	report, err := reconciliation.RunBatchTimeSeriesCSV(req.CSVData, req.StreamOrder, req.Tolerances, constraints, req.Alpha)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(report); err != nil {
		return err
	}
	return nil
}
