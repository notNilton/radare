package reconciliation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiagnoseReconciliationCopilot_DistillationOverReading(t *testing.T) {
	req := CopilotRequest{
		Question:      "Por que o balanço abriu?",
		StreamNames:   []string{"FT-301", "FT-302", "FT-303", "FT-304"},
		Measured:      []float64{104.2, 42.0, 58.0, 100.0},
		Reconciled:    []float64{100.0, 42.1, 57.9, 100.0},
		Corrections:   []float64{4.2, -0.1, 0.1, 0.0},
		ChiSquare:     18.45,
		CriticalValue: 7.81,
		OutlierTag:    "FT-301",
		StreamConnections: map[string]string{
			"FT-301": "Feed from V-101 -> T-301 Distillation Column",
			"FT-302": "Overhead Distillate T-301 -> V-302",
			"FT-303": "Bottoms T-301 -> E-305 Reboiler",
			"FT-304": "Reflux Return V-302 -> T-301",
		},
	}

	diag, err := DiagnoseReconciliation(context.Background(), req)
	if err != nil {
		t.Fatalf("DiagnoseReconciliation returned error: %v", err)
	}

	if diag.Source != "deterministic" {
		t.Errorf("expected source=deterministic, got %q", diag.Source)
	}
	if diag.Confidence != "high" {
		t.Errorf("expected confidence=high, got %q", diag.Confidence)
	}
	if !strings.Contains(diag.Summary, "FT-301") || !strings.Contains(diag.Summary, "over-reading") {
		t.Errorf("summary should mention FT-301 over-reading, got %q", diag.Summary)
	}

	joinedCauses := strings.Join(diag.RootCauses, "\n")
	if !strings.Contains(joinedCauses, "18.45") || !strings.Contains(joinedCauses, "7.81") {
		t.Errorf("root causes should reference chi-square and critical value, got: %s", joinedCauses)
	}
	if !strings.Contains(joinedCauses, "FT-301") || !strings.Contains(joinedCauses, "over-reading") {
		t.Errorf("root causes should identify FT-301 over-reading, got: %s", joinedCauses)
	}
	if !strings.Contains(joinedCauses, "V-101 -> T-301") {
		t.Errorf("root causes should include stream connection context, got: %s", joinedCauses)
	}

	joinedActions := strings.Join(diag.RecommendedActions, "\n")
	if !strings.Contains(joinedActions, "FT-301") {
		t.Errorf("recommended actions should reference FT-301, got: %s", joinedActions)
	}
	if !strings.Contains(strings.ToLower(joinedActions), "calibration") {
		t.Errorf("recommended actions for over-reading should mention calibration, got: %s", joinedActions)
	}
}

func TestDiagnoseReconciliationCopilot_UnderReadingLeak(t *testing.T) {
	req := CopilotRequest{
		Question:      "Ação imediata no turno?",
		StreamNames:   []string{"FT-201", "FT-202"},
		Measured:      []float64{80.0, 74.5},
		Reconciled:    []float64{80.0, 80.0},
		Corrections:   []float64{0.0, -5.5},
		ChiSquare:     12.10,
		CriticalValue: 3.84,
		OutlierTag:    "FT-202",
		StreamConnections: map[string]string{
			"FT-202": "Product Rundown P-201 -> TK-204",
		},
	}

	diag, err := DiagnoseReconciliation(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	joinedCauses := strings.Join(diag.RootCauses, "\n")
	if !strings.Contains(joinedCauses, "under-reading") && !strings.Contains(joinedCauses, "leak") {
		t.Errorf("expected under-reading/leak diagnosis, got: %s", joinedCauses)
	}

	joinedActions := strings.Join(diag.RecommendedActions, "\n")
	if !strings.Contains(strings.ToLower(joinedActions), "leak") {
		t.Errorf("expected leak inspection action, got: %s", joinedActions)
	}
}

func TestDiagnoseReconciliationCopilot_LLMFallbackAndSuccess(t *testing.T) {
	// Fallback on server error
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer errSrv.Close()

	t.Setenv("COPILOT_LLM_URL", errSrv.URL)

	req := CopilotRequest{
		Question:      "Por que o balanço abriu?",
		StreamNames:   []string{"FT-301"},
		Measured:      []float64{104.2},
		Reconciled:    []float64{100.0},
		Corrections:   []float64{4.2},
		ChiSquare:     14.0,
		CriticalValue: 3.84,
		OutlierTag:    "FT-301",
	}

	diag, err := DiagnoseReconciliation(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error on fallback: %v", err)
	}
	if diag.Source != "deterministic" {
		t.Errorf("expected deterministic fallback on HTTP 503, got %q", diag.Source)
	}

	// Success on valid Ollama /api/chat response
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]string{
				"role":    "assistant",
				"content": `{"summary":"FT-301 over-reading confirmed by LLM","rootCauses":["Positive bias +4.2 on FT-301"],"recommendedActions":["Check FT-301 DP cell"],"confidence":"high"}`,
			},
		})
	}))
	defer okSrv.Close()

	t.Setenv("COPILOT_LLM_URL", okSrv.URL)

	diagLLM, err := DiagnoseReconciliation(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error on LLM success: %v", err)
	}
	if diagLLM.Source != "llm" {
		t.Errorf("expected source=llm, got %q", diagLLM.Source)
	}
	if !strings.Contains(diagLLM.Summary, "FT-301") {
		t.Errorf("unexpected LLM summary: %q", diagLLM.Summary)
	}
}
