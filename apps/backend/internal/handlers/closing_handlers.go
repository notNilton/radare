package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/workers"
	"radare-datarecon/database"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

var (
	listClosingSnapshotsFn = func(tenantID uint, filter workers.ClosingSnapshotFilter) ([]workers.ClosingSnapshot, int64, error) {
		return workers.ListClosingSnapshots(database.CoreDB, tenantID, filter)
	}
	getClosingSnapshotFn = func(id uint, tenantID uint) (*workers.ClosingSnapshot, error) {
		return workers.GetClosingSnapshot(database.CoreDB, id, tenantID)
	}
	approveClosingSnapshotFn = func(id uint, tenantID uint, userID uint, comment string, approvedAt time.Time) (*workers.ClosingSnapshot, error) {
		return workers.ApproveClosingSnapshot(database.CoreDB, id, tenantID, userID, comment, approvedAt)
	}
	recordClosingAuditLogFn = recordAuditLog
)

type approveClosingRequest struct {
	Comment         string `json:"comment"`
	ApprovalComment string `json:"approval_comment"`
}

// Closings handles the collection endpoint for scheduled closing snapshots (GET /api/closings).
func Closings(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodGet {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}
	return ListClosings(w, r)
}

// ClosingByID handles item-level closing endpoints:
//   - GET  /api/closings/{id}
//   - POST /api/closings/{id}/approve
func ClosingByID(w http.ResponseWriter, r *http.Request) error {
	trimmed := strings.TrimSuffix(r.URL.Path, "/")
	if strings.HasSuffix(trimmed, "/approve") {
		if r.Method != http.MethodPost {
			return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
		}
		return ApproveClosingSnapshot(w, r)
	}

	if r.Method != http.MethodGet {
		return middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}
	return GetClosingSnapshot(w, r)
}

// ListClosings returns a paginated list of closing snapshots for the authenticated tenant.
func ListClosings(w http.ResponseWriter, r *http.Request) error {
	if _, ok := authenticatedUserID(r); !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Usuário não autenticado"}
	}
	tenantID, ok := middleware.TenantIDFromContext(r.Context())
	if !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Tenant não identificado"}
	}

	q := r.URL.Query()
	filter := workers.ClosingSnapshotFilter{}

	if rawWS := q.Get("workspace_id"); rawWS != "" {
		parsed, err := strconv.ParseUint(rawWS, 10, 64)
		if err != nil || parsed == 0 {
			return middleware.HTTPError{Code: http.StatusBadRequest, Message: "workspace_id inválido"}
		}
		wsID := uint(parsed)
		filter.WorkspaceID = &wsID
	}

	if rawType := strings.TrimSpace(q.Get("closing_type")); rawType != "" {
		ct := workers.ClosingType(rawType)
		if !workers.IsValidClosingType(ct) {
			return middleware.HTTPError{Code: http.StatusBadRequest, Message: "closing_type inválido (use shift, daily ou monthly)"}
		}
		filter.ClosingType = rawType
	}

	if rawLocked := q.Get("locked"); rawLocked != "" {
		parsed, err := strconv.ParseBool(rawLocked)
		if err != nil {
			return middleware.HTTPError{Code: http.StatusBadRequest, Message: "locked inválido"}
		}
		filter.Locked = &parsed
	}

	if rawFrom := q.Get("from"); rawFrom != "" {
		t, err := parseAuditDate(rawFrom)
		if err != nil {
			return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Parâmetro 'from' inválido"}
		}
		filter.From = &t
	}
	if rawTo := q.Get("to"); rawTo != "" {
		t, err := parseAuditDate(rawTo)
		if err != nil {
			return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Parâmetro 'to' inválido"}
		}
		filter.To = &t
	}

	page, _ := strconv.Atoi(q.Get("page"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize <= 0 {
		pageSize = 20
	}
	filter.Page = page
	filter.PageSize = pageSize

	snapshots, total, err := listClosingSnapshotsFn(tenantID, filter)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusInternalServerError, Message: "Erro ao listar fechamentos"}
	}

	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(map[string]interface{}{
		"data":      snapshots,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetClosingSnapshot returns a single immutable closing snapshot for inspection.
func GetClosingSnapshot(w http.ResponseWriter, r *http.Request) error {
	if _, ok := authenticatedUserID(r); !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Usuário não autenticado"}
	}
	tenantID, ok := middleware.TenantIDFromContext(r.Context())
	if !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Tenant não identificado"}
	}

	id, err := parseClosingIDFromPath(r.URL.Path)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "ID de fechamento inválido"}
	}

	snapshot, err := getClosingSnapshotFn(id, tenantID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return middleware.HTTPError{Code: http.StatusNotFound, Message: "Fechamento não encontrado"}
		}
		return middleware.HTTPError{Code: http.StatusInternalServerError, Message: "Erro ao buscar fechamento"}
	}

	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(snapshot)
}

// ApproveClosingSnapshot approves and comments on a closing snapshot, locking it
// against further mutation and recording an audit log entry.
func ApproveClosingSnapshot(w http.ResponseWriter, r *http.Request) error {
	userID, ok := authenticatedUserID(r)
	if !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Usuário não autenticado"}
	}
	tenantID, ok := middleware.TenantIDFromContext(r.Context())
	if !ok {
		return middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Tenant não identificado"}
	}

	id, err := parseClosingIDFromPath(r.URL.Path)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusBadRequest, Message: "ID de fechamento inválido"}
	}

	var req approveClosingRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			return middleware.HTTPError{Code: http.StatusBadRequest, Message: "Corpo da requisição inválido"}
		}
	}

	comment := strings.TrimSpace(req.Comment)
	if comment == "" {
		comment = strings.TrimSpace(req.ApprovalComment)
	}

	snapshot, err := approveClosingSnapshotFn(id, tenantID, userID, comment, time.Now().UTC())
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return middleware.HTTPError{Code: http.StatusNotFound, Message: "Fechamento não encontrado"}
		case errors.Is(err, workers.ErrClosingAlreadyLocked):
			return middleware.HTTPError{Code: http.StatusConflict, Message: "Fechamento já aprovado e bloqueado"}
		default:
			return middleware.HTTPError{Code: http.StatusInternalServerError, Message: "Erro ao aprovar fechamento"}
		}
	}

	recordClosingAuditLogFn(tenantID, userID, "closing.approve", "closing_snapshot", strconv.FormatUint(uint64(snapshot.ID), 10), map[string]interface{}{
		"workspace_id":     snapshot.WorkspaceID,
		"closing_type":     snapshot.ClosingType,
		"window_start":     snapshot.WindowStart,
		"window_end":       snapshot.WindowEnd,
		"approval_comment": comment,
		"locked":           snapshot.Locked,
	})

	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(snapshot)
}

func parseClosingIDFromPath(urlPath string) (uint, error) {
	trimmed := strings.Trim(urlPath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 {
		return 0, errors.New("empty path")
	}
	if parts[len(parts)-1] == "approve" {
		if len(parts) < 2 {
			return 0, errors.New("missing closing id")
		}
		parts = parts[:len(parts)-1]
	}
	parsed, err := strconv.ParseUint(parts[len(parts)-1], 10, 64)
	if err != nil || parsed == 0 {
		return 0, errors.New("invalid closing id")
	}
	return uint(parsed), nil
}
