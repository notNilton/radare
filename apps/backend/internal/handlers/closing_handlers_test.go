package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/workers"
	"testing"
	"time"

	"gorm.io/gorm"
)

func withAuthContext(req *http.Request, userID uint, tenantID uint) *http.Request {
	ctx := context.WithValue(req.Context(), "userID", float64(userID))
	ctx = context.WithValue(ctx, "tenantID", tenantID)
	return req.WithContext(ctx)
}

func TestClosingScheduleParsingAndWindows(t *testing.T) {
	ct, dur, ok := workers.ParseClosingSchedule("shift")
	if !ok || ct != workers.ClosingTypeShift || dur != 8*time.Hour {
		t.Fatalf("expected shift/8h, got (%q, %v, %v)", ct, dur, ok)
	}

	ct, dur, ok = workers.ParseClosingSchedule("daily")
	if !ok || ct != workers.ClosingTypeDaily || dur != 24*time.Hour {
		t.Fatalf("expected daily/24h, got (%q, %v, %v)", ct, dur, ok)
	}

	ct, _, ok = workers.ParseClosingSchedule("monthly")
	if !ok || ct != workers.ClosingTypeMonthly {
		t.Fatalf("expected monthly, got (%q, %v)", ct, ok)
	}

	if _, _, ok := workers.ParseClosingSchedule("15m"); ok {
		t.Fatalf("expected 15m not to be treated as a closing schedule")
	}

	now := time.Date(2026, 4, 15, 10, 30, 0, 0, time.UTC)

	sStart, sEnd := workers.ComputeClosingWindow(workers.ClosingTypeShift, now)
	if !sStart.Equal(time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)) || !sEnd.Equal(time.Date(2026, 4, 15, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected shift window: [%v, %v)", sStart, sEnd)
	}

	dStart, dEnd := workers.ComputeClosingWindow(workers.ClosingTypeDaily, now)
	if !dStart.Equal(time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC)) || !dEnd.Equal(time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected daily window: [%v, %v)", dStart, dEnd)
	}

	mStart, mEnd := workers.ComputeClosingWindow(workers.ClosingTypeMonthly, now)
	if !mStart.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)) || !mEnd.Equal(time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected monthly window: [%v, %v)", mStart, mEnd)
	}

	if next := workers.NextClosingTick(workers.ClosingTypeShift, now); next != 5*time.Hour+30*time.Minute {
		t.Fatalf("unexpected next shift tick: %v", next)
	}
}

func TestBuildNodalTestSummary(t *testing.T) {
	summary := workers.BuildNodalTestSummary(
		[]float64{10.2, 9.8},
		[]float64{10.0, 10.0},
		[][]float64{{1.0, -1.0}},
	)
	if len(summary) != 1 {
		t.Fatalf("expected 1 nodal summary entry, got %d", len(summary))
	}
	if balanced, _ := summary[0]["balanced"].(bool); !balanced {
		t.Fatalf("expected node 0 to be balanced, got %+v", summary[0])
	}
}

func TestClosingHandlersLifecycle(t *testing.T) {
	origList := listClosingSnapshotsFn
	origGet := getClosingSnapshotFn
	origApprove := approveClosingSnapshotFn
	origAudit := recordClosingAuditLogFn
	t.Cleanup(func() {
		listClosingSnapshotsFn = origList
		getClosingSnapshotFn = origGet
		approveClosingSnapshotFn = origApprove
		recordClosingAuditLogFn = origAudit
	})

	store := map[uint]*workers.ClosingSnapshot{
		7: {
			ID:                  7,
			TenantID:            1,
			WorkspaceID:         3,
			WorkspaceVersionNum: 2,
			ClosingType:         workers.ClosingTypeDaily,
			WindowStart:         time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC),
			WindowEnd:           time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC),
			RawInput:            map[string]interface{}{"measurements": []float64{10, 10}},
			ReconciledResult:    map[string]interface{}{"consistency_status": "Consistente"},
			GlobalTestSummary:   map[string]interface{}{"chi_square": 0.12},
			NodalTestSummary:    []map[string]interface{}{{"node_index": 0, "balanced": true}},
			Locked:              false,
		},
	}

	var auditAction string
	var auditResourceID string

	listClosingSnapshotsFn = func(tenantID uint, filter workers.ClosingSnapshotFilter) ([]workers.ClosingSnapshot, int64, error) {
		var out []workers.ClosingSnapshot
		for _, s := range store {
			if s.TenantID == tenantID {
				out = append(out, *s)
			}
		}
		return out, int64(len(out)), nil
	}
	getClosingSnapshotFn = func(id uint, tenantID uint) (*workers.ClosingSnapshot, error) {
		s, ok := store[id]
		if !ok || s.TenantID != tenantID {
			return nil, gorm.ErrRecordNotFound
		}
		cp := *s
		return &cp, nil
	}
	approveClosingSnapshotFn = func(id uint, tenantID uint, userID uint, comment string, approvedAt time.Time) (*workers.ClosingSnapshot, error) {
		s, ok := store[id]
		if !ok || s.TenantID != tenantID {
			return nil, gorm.ErrRecordNotFound
		}
		if s.Locked {
			return nil, workers.ErrClosingAlreadyLocked
		}
		s.ApprovedBy = &userID
		s.ApprovedAt = &approvedAt
		s.ApprovalComment = comment
		s.Locked = true
		cp := *s
		return &cp, nil
	}
	recordClosingAuditLogFn = func(tenantID uint, userID uint, action string, resourceType string, resourceID string, details map[string]interface{}) {
		auditAction = action
		auditResourceID = resourceID
	}

	handler := middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		if r.URL.Path == "/api/closings" {
			return Closings(w, r)
		}
		return ClosingByID(w, r)
	})

	// 1. List closings
	req := withAuthContext(httptest.NewRequest(http.MethodGet, "/api/closings?closing_type=daily", nil), 42, 1)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list closings status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// 2. Inspect snapshot
	req = withAuthContext(httptest.NewRequest(http.MethodGet, "/api/closings/7", nil), 42, 1)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get closing status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// 3. Approve & lock snapshot
	body := bytes.NewBufferString(`{"comment":"Shift balance verified"}`)
	req = withAuthContext(httptest.NewRequest(http.MethodPost, "/api/closings/7/approve", body), 42, 1)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve closing status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var approved workers.ClosingSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &approved); err != nil {
		t.Fatalf("unmarshal approved snapshot: %v", err)
	}
	if !approved.Locked || approved.ApprovalComment != "Shift balance verified" || approved.ApprovedBy == nil || *approved.ApprovedBy != 42 {
		t.Fatalf("unexpected approved snapshot: %+v", approved)
	}
	if auditAction != "closing.approve" || auditResourceID != "7" {
		t.Fatalf("expected audit log closing.approve/7, got %q/%q", auditAction, auditResourceID)
	}

	// 4. Re-approving locked snapshot must return 409 Conflict
	req = withAuthContext(httptest.NewRequest(http.MethodPost, "/api/closings/7/approve", bytes.NewBufferString(`{"comment":"mutate"}`)), 42, 1)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on locked closing, got %d (%s)", rec.Code, rec.Body.String())
	}
}
