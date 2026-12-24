package handlers

import (
	"bytes"
	"encoding/csv"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"radare-datarecon/apps/backend/internal/models"
)

func sampleExportReconciliation() (models.Reconciliation, exportOptions) {
	periodEnd := time.Date(2026, 3, 15, 14, 0, 0, 0, time.UTC)
	periodStart := periodEnd.Add(-1 * time.Hour)

	rec := models.Reconciliation{
		Model: gorm.Model{
			ID:        42,
			CreatedAt: periodEnd,
		},
		Measurements:        []float64{100.0, 200.0, 300.0},
		Tolerances:          []float64{0.02, 0.02, 0.02}, // sigma = 2.0, 4.0, 6.0
		ReconciledValues:    []float64{101.0, 210.0, 315.0},
		ConsistencyStatus:   "INCONSISTENT",
		ChiSquare:           15.50,
		CriticalValue:       7.81,
		StatisticalValidity: false,
		ConfidenceScore:     0.65,
		OutlierIndex:        2,
		OutlierTag:          "FIC_103",
		OutlierContribution: 6.25,
	}

	opts := exportOptions{
		Unit:        "t/h",
		UnitCost:    50.0,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
	}

	return rec, opts
}

func TestExportExecutivePDFGeneration(t *testing.T) {
	rec, opts := sampleExportReconciliation()

	pdfBytes := buildReconciliationExecutivePDF(rec, opts)
	if len(pdfBytes) == 0 {
		t.Fatal("expected non-empty PDF bytes")
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("expected PDF header %%PDF-, got %q", string(pdfBytes[:min(len(pdfBytes), 16)]))
	}
	if !bytes.Contains(pdfBytes, []byte("%%EOF")) {
		t.Fatal("expected PDF to contain EOF trailer")
	}

	pdfText := string(pdfBytes)
	expectedSnippets := []string{
		"EXECUTIVE DATA RECONCILIATION REPORT",
		"GLOBAL CHI-SQUARED TEST",
		"ESTIMATED FINANCIAL / MASS LOSS IMPACT",
		"BEFORE VS. AFTER",
		"INCONSISTENT",
		"FAIL",
		"15.5000",
		"7.8100",
		"TAG_001",
		"TAG_002",
		"FIC_103",
		"GROSS_ERROR",
		"WARNING",
		"OK",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(pdfText, snippet) {
			t.Errorf("expected PDF content to contain %q", snippet)
		}
	}

	// Ensure simple PDF helper also produces valid PDF bytes even on empty input.
	emptyPDF := buildSimplePDF(nil)
	if !bytes.HasPrefix(emptyPDF, []byte("%PDF-")) {
		t.Fatalf("expected simple PDF header %%PDF-, got %q", string(emptyPDF[:min(len(emptyPDF), 16)]))
	}
}

func TestExportCSVStructureHeadersAndCalculations(t *testing.T) {
	rec, opts := sampleExportReconciliation()

	var buf bytes.Buffer
	if err := writeReconciliationCSV(&buf, rec, opts); err != nil {
		t.Fatalf("writeReconciliationCSV failed: %v", err)
	}

	records, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV output: %v", err)
	}
	if len(records) != 4 {
		t.Fatalf("expected 4 CSV rows (1 header + 3 data), got %d", len(records))
	}

	expectedHeaders := []string{
		"period_start",
		"period_end",
		"tag_code",
		"unit",
		"raw_value",
		"reconciled_value",
		"adjustment",
		"deviation_pct",
		"meter_status",
		"gross_error_flag",
		"estimated_cost_impact",
	}
	for i, want := range expectedHeaders {
		if records[0][i] != want {
			t.Errorf("header[%d] = %q, want %q", i, records[0][i], want)
		}
	}

	// Row 1: TAG_001, raw=100, rec=101, adj=+1, dev=+1%, sigma=2 -> OK, gross=false, impact=50
	r1 := records[1]
	if r1[0] != "2026-03-15T13:00:00Z" || r1[1] != "2026-03-15T14:00:00Z" {
		t.Errorf("unexpected period timestamps in row 1: %v, %v", r1[0], r1[1])
	}
	if r1[2] != "TAG_001" || r1[3] != "t/h" {
		t.Errorf("unexpected tag/unit in row 1: %v, %v", r1[2], r1[3])
	}
	if r1[8] != "OK" || r1[9] != "false" {
		t.Errorf("row 1 status/gross_error = %q/%q, want OK/false", r1[8], r1[9])
	}
	assertFloatStrNear(t, r1[6], 1.0, 1e-6, "row1 adjustment")
	assertFloatStrNear(t, r1[7], 1.0, 1e-4, "row1 deviation_pct")
	assertFloatStrNear(t, r1[10], 50.0, 1e-4, "row1 estimated_cost_impact")

	// Row 2: TAG_002, raw=200, rec=210, adj=+10, sigma=4 (2.5*sigma) -> WARNING, gross=false, impact=500
	r2 := records[2]
	if r2[2] != "TAG_002" || r2[8] != "WARNING" || r2[9] != "false" {
		t.Errorf("row 2 tag/status/gross = %q/%q/%q, want TAG_002/WARNING/false", r2[2], r2[8], r2[9])
	}
	assertFloatStrNear(t, r2[7], 5.0, 1e-4, "row2 deviation_pct")
	assertFloatStrNear(t, r2[10], 500.0, 1e-4, "row2 estimated_cost_impact")

	// Row 3: FIC_103 (OutlierTag at index 2), raw=300, rec=315, adj=+15 -> GROSS_ERROR, gross=true, impact=750
	r3 := records[3]
	if r3[2] != "FIC_103" || r3[8] != "GROSS_ERROR" || r3[9] != "true" {
		t.Errorf("row 3 tag/status/gross = %q/%q/%q, want FIC_103/GROSS_ERROR/true", r3[2], r3[8], r3[9])
	}
	assertFloatStrNear(t, r3[7], 5.0, 1e-4, "row3 deviation_pct")
	assertFloatStrNear(t, r3[10], 750.0, 1e-4, "row3 estimated_cost_impact")
}

func TestExportExcelStructureHeadersAndCalculations(t *testing.T) {
	rec, opts := sampleExportReconciliation()

	f, err := buildReconciliationExcel(rec, opts)
	if err != nil {
		t.Fatalf("buildReconciliationExcel failed: %v", err)
	}
	defer f.Close()

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write excel workbook: %v", err)
	}

	reopened, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatalf("open generated excel workbook: %v", err)
	}
	defer reopened.Close()

	rows, err := reopened.GetRows("Reconciliation")
	if err != nil {
		t.Fatalf("read Reconciliation sheet: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("expected 4 rows in Reconciliation sheet, got %d", len(rows))
	}
	for i, want := range erpExportHeaders {
		if rows[0][i] != want {
			t.Errorf("excel header[%d] = %q, want %q", i, rows[0][i], want)
		}
	}
	if rows[3][2] != "FIC_103" || rows[3][8] != "GROSS_ERROR" {
		t.Errorf("unexpected excel row 3 tag/status: %q / %q", rows[3][2], rows[3][8])
	}

	summaryRows, err := reopened.GetRows("Executive_Summary")
	if err != nil {
		t.Fatalf("read Executive_Summary sheet: %v", err)
	}
	if len(summaryRows) < 10 {
		t.Fatalf("expected Executive_Summary rows, got %d", len(summaryRows))
	}
}

func TestExportReconciliationIDFromPath(t *testing.T) {
	tests := []struct {
		path    string
		wantID  uint
		wantErr bool
	}{
		{"/api/reconciliations/42/export/csv", 42, false},
		{"/api/reconciliations/42/export/excel", 42, false},
		{"/api/reconciliations/42/export/pdf", 42, false},
		{"/api/reconciliations/0/export/pdf", 0, true},
		{"/api/reconciliations/abc/export/csv", 0, true},
	}

	for _, tc := range tests {
		id, err := reconciliationIDFromPath(tc.path)
		if (err != nil) != tc.wantErr {
			t.Errorf("reconciliationIDFromPath(%q) err = %v, wantErr = %v", tc.path, err, tc.wantErr)
			continue
		}
		if id != tc.wantID {
			t.Errorf("reconciliationIDFromPath(%q) = %d, want %d", tc.path, id, tc.wantID)
		}
	}
}

func assertFloatStrNear(t *testing.T, raw string, want, tol float64, label string) {
	t.Helper()
	got, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		t.Fatalf("%s: parse float %q: %v", label, raw, err)
	}
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v (tol %v)", label, got, want, tol)
	}
}
