package handlers

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/models"
	"radare-datarecon/database"
)

const (
	defaultExportUnit     = "kg/h"
	defaultExportUnitCost = 1.0
)

var erpExportHeaders = []string{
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

type exportOptions struct {
	Unit        string
	UnitCost    float64
	PeriodStart time.Time
	PeriodEnd   time.Time
}

type erpExportRow struct {
	PeriodStart         string
	PeriodEnd           string
	TagCode             string
	Unit                string
	RawValue            float64
	ReconciledValue     float64
	Adjustment          float64
	DeviationPct        float64
	MeterStatus         string
	GrossErrorFlag      bool
	EstimatedCostImpact float64
	ChiContribution     float64
	Tolerance           float64
}

type reconciliationExportSummary struct {
	ReconciliationID    uint
	PeriodStart         string
	PeriodEnd           string
	Unit                string
	UnitCost            float64
	ConsistencyStatus   string
	ChiSquare           float64
	CriticalValue       float64
	StatisticalValidity bool
	ConfidenceScore     float64
	OutlierTag          string
	TotalRawValue       float64
	TotalReconciled     float64
	NetAdjustment       float64
	TotalMassLoss       float64
	TotalCostImpact     float64
	GrossErrorCount     int
	WarningCount        int
	OKCount             int
}

// ReconciliationByIDRouter dispatches sub-resource requests under /api/reconciliations/{id}/.
func ReconciliationByIDRouter(w http.ResponseWriter, r *http.Request) error {
	path := r.URL.Path
	switch {
	case strings.HasSuffix(path, "/export/csv"):
		return ExportReconciliationByIDCSV(w, r)
	case strings.HasSuffix(path, "/export/excel"):
		return ExportReconciliationByIDExcel(w, r)
	case strings.HasSuffix(path, "/export/pdf"):
		return ExportReconciliationByIDPDF(w, r)
	default:
		return middleware.HTTPError{Code: http.StatusNotFound, Message: "Rota não encontrada"}
	}
}

// ExportReconciliationByIDCSV handles GET /api/reconciliations/{id}/export/csv.
// It streams an ERP-ready CSV file containing deterministic per-tag reconciliation columns.
func ExportReconciliationByIDCSV(w http.ResponseWriter, r *http.Request) error {
	rec, err := fetchAuthorizedReconciliation(r)
	if err != nil {
		return err
	}

	opts := exportOptionsFromRequest(r, rec)

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"reconciliation_%d.csv\"", rec.ID))

	return writeReconciliationCSV(w, rec, opts)
}

// ExportReconciliationByIDPDF handles GET /api/reconciliations/{id}/export/pdf.
// It streams an executive PDF report summarizing reconciliation results, chi-squared test status,
// financial/mass loss impact, and per-meter gross-error flags.
func ExportReconciliationByIDPDF(w http.ResponseWriter, r *http.Request) error {
	rec, err := fetchAuthorizedReconciliation(r)
	if err != nil {
		return err
	}

	opts := exportOptionsFromRequest(r, rec)
	pdfBytes := buildReconciliationExecutivePDF(rec, opts)

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"reconciliation_%d_executive.pdf\"", rec.ID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
	return nil
}

func fetchAuthorizedReconciliation(r *http.Request) (models.Reconciliation, error) {
	if r.Method != http.MethodGet {
		return models.Reconciliation{}, middleware.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Método não permitido"}
	}

	_, authOK := authenticatedUserID(r)
	if !authOK {
		return models.Reconciliation{}, middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Usuário não autenticado"}
	}
	tenantID, tenantOK := middleware.TenantIDFromContext(r.Context())
	if !tenantOK {
		return models.Reconciliation{}, middleware.HTTPError{Code: http.StatusUnauthorized, Message: "Tenant não identificado"}
	}

	reconID, err := reconciliationIDFromPath(r.URL.Path)
	if err != nil {
		return models.Reconciliation{}, middleware.HTTPError{Code: http.StatusBadRequest, Message: "ID de reconciliação inválido"}
	}

	var rec models.Reconciliation
	if err := database.CoreDB.
		Where("id = ? AND tenant_id = ?", reconID, tenantID).
		First(&rec).Error; err != nil {
		return models.Reconciliation{}, middleware.HTTPError{Code: http.StatusNotFound, Message: "Reconciliação não encontrada"}
	}

	return rec, nil
}

func exportOptionsFromRequest(r *http.Request, rec models.Reconciliation) exportOptions {
	q := r.URL.Query()

	unit := strings.TrimSpace(q.Get("unit"))
	if unit == "" {
		unit = defaultExportUnit
	}

	unitCost := defaultExportUnitCost
	if rawCost := strings.TrimSpace(q.Get("unit_cost")); rawCost != "" {
		if parsed, err := strconv.ParseFloat(rawCost, 64); err == nil && parsed > 0 {
			unitCost = parsed
		}
	}

	periodEnd := rec.CreatedAt.UTC()
	if periodEnd.IsZero() {
		periodEnd = time.Now().UTC()
	}
	if rawEnd := strings.TrimSpace(q.Get("period_end")); rawEnd != "" {
		if parsed, err := time.Parse(time.RFC3339, rawEnd); err == nil {
			periodEnd = parsed.UTC()
		}
	}

	periodStart := periodEnd.Add(-1 * time.Hour)
	if rawStart := strings.TrimSpace(q.Get("period_start")); rawStart != "" {
		if parsed, err := time.Parse(time.RFC3339, rawStart); err == nil {
			periodStart = parsed.UTC()
		}
	}

	return exportOptions{
		Unit:        unit,
		UnitCost:    unitCost,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
	}
}

func buildReconciliationExportData(rec models.Reconciliation, opts exportOptions) (reconciliationExportSummary, []erpExportRow) {
	unit := strings.TrimSpace(opts.Unit)
	if unit == "" {
		unit = defaultExportUnit
	}
	unitCost := opts.UnitCost
	if unitCost <= 0 {
		unitCost = defaultExportUnitCost
	}

	periodEnd := opts.PeriodEnd.UTC()
	if periodEnd.IsZero() {
		if !rec.CreatedAt.IsZero() {
			periodEnd = rec.CreatedAt.UTC()
		} else {
			periodEnd = time.Unix(0, 0).UTC()
		}
	}
	periodStart := opts.PeriodStart.UTC()
	if periodStart.IsZero() {
		periodStart = periodEnd.Add(-1 * time.Hour)
	}

	periodStartStr := periodStart.Format(time.RFC3339)
	periodEndStr := periodEnd.Format(time.RFC3339)

	n := len(rec.ReconciledValues)
	if len(rec.Measurements) > n {
		n = len(rec.Measurements)
	}

	summary := reconciliationExportSummary{
		ReconciliationID:    rec.ID,
		PeriodStart:         periodStartStr,
		PeriodEnd:           periodEndStr,
		Unit:                unit,
		UnitCost:            unitCost,
		ConsistencyStatus:   rec.ConsistencyStatus,
		ChiSquare:           rec.ChiSquare,
		CriticalValue:       rec.CriticalValue,
		StatisticalValidity: rec.StatisticalValidity,
		ConfidenceScore:     rec.ConfidenceScore,
		OutlierTag:          rec.OutlierTag,
	}

	rows := make([]erpExportRow, 0, n)
	for i := 0; i < n; i++ {
		tagCode := fmt.Sprintf("TAG_%03d", i+1)
		if rec.OutlierTag != "" && i == rec.OutlierIndex {
			tagCode = rec.OutlierTag
		}

		raw := 0.0
		if i < len(rec.Measurements) {
			raw = rec.Measurements[i]
		}
		reconciled := 0.0
		if i < len(rec.ReconciledValues) {
			reconciled = rec.ReconciledValues[i]
		}

		adjustment := reconciled - raw
		deviationPct := 0.0
		if raw != 0 {
			deviationPct = (adjustment / raw) * 100.0
		}

		tolerance := 0.0
		if i < len(rec.Tolerances) {
			tolerance = rec.Tolerances[i]
		}
		sigma := math.Abs(raw) * tolerance
		chiContrib := 0.0
		if sigma > 0 {
			chiContrib = math.Pow(adjustment/sigma, 2)
		}

		grossError := (rec.OutlierTag != "" && i == rec.OutlierIndex) || (sigma > 0 && math.Abs(adjustment) > 3.0*sigma)
		meterStatus := "OK"
		switch {
		case grossError:
			meterStatus = "GROSS_ERROR"
			summary.GrossErrorCount++
		case sigma > 0 && math.Abs(adjustment) > 2.0*sigma:
			meterStatus = "WARNING"
			summary.WarningCount++
		default:
			summary.OKCount++
		}

		costImpact := math.Abs(adjustment) * unitCost

		summary.TotalRawValue += raw
		summary.TotalReconciled += reconciled
		summary.NetAdjustment += adjustment
		summary.TotalMassLoss += math.Abs(adjustment)
		summary.TotalCostImpact += costImpact

		rows = append(rows, erpExportRow{
			PeriodStart:         periodStartStr,
			PeriodEnd:           periodEndStr,
			TagCode:             tagCode,
			Unit:                unit,
			RawValue:            raw,
			ReconciledValue:     reconciled,
			Adjustment:          adjustment,
			DeviationPct:        deviationPct,
			MeterStatus:         meterStatus,
			GrossErrorFlag:      grossError,
			EstimatedCostImpact: costImpact,
			ChiContribution:     chiContrib,
			Tolerance:           tolerance,
		})
	}

	return summary, rows
}

func writeReconciliationCSV(w io.Writer, rec models.Reconciliation, opts exportOptions) error {
	_, rows := buildReconciliationExportData(rec, opts)

	writer := csv.NewWriter(w)
	if err := writer.Write(erpExportHeaders); err != nil {
		return err
	}

	for _, row := range rows {
		record := []string{
			row.PeriodStart,
			row.PeriodEnd,
			row.TagCode,
			row.Unit,
			strconv.FormatFloat(row.RawValue, 'f', 6, 64),
			strconv.FormatFloat(row.ReconciledValue, 'f', 6, 64),
			strconv.FormatFloat(row.Adjustment, 'f', 6, 64),
			strconv.FormatFloat(row.DeviationPct, 'f', 4, 64),
			row.MeterStatus,
			strconv.FormatBool(row.GrossErrorFlag),
			strconv.FormatFloat(row.EstimatedCostImpact, 'f', 4, 64),
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}

	writer.Flush()
	return writer.Error()
}

func buildReconciliationExecutivePDF(rec models.Reconciliation, opts exportOptions) []byte {
	summary, rows := buildReconciliationExportData(rec, opts)

	chiStatus := "FAIL"
	if summary.StatisticalValidity {
		chiStatus = "PASS"
	}
	consistency := summary.ConsistencyStatus
	if consistency == "" {
		consistency = "N/A"
	}
	outlierDisplay := "None"
	if summary.OutlierTag != "" {
		outlierDisplay = summary.OutlierTag
	}

	lines := []string{
		"RADARE - EXECUTIVE DATA RECONCILIATION REPORT",
		"================================================================================================",
		fmt.Sprintf("Reconciliation ID : %-12d Period Start : %s", summary.ReconciliationID, summary.PeriodStart),
		fmt.Sprintf("Generated (UTC)   : %-12s Period End   : %s", time.Now().UTC().Format("2006-01-02"), summary.PeriodEnd),
		"",
		"1. GLOBAL CHI-SQUARED TEST & STATISTICAL STATUS",
		"------------------------------------------------------------------------------------------------",
		fmt.Sprintf("Consistency Status: %-18s Statistical Validity : %s", consistency, chiStatus),
		fmt.Sprintf("Global Chi-Square : %-18.4f Critical Value       : %.4f", summary.ChiSquare, summary.CriticalValue),
		fmt.Sprintf("Confidence Score  : %-17.2f%% Gross Errors / Warn  : %d / %d (Outlier: %s)", summary.ConfidenceScore*100.0, summary.GrossErrorCount, summary.WarningCount, outlierDisplay),
		"",
		"2. MASS BALANCE & ESTIMATED FINANCIAL / MASS LOSS IMPACT",
		"------------------------------------------------------------------------------------------------",
		fmt.Sprintf("Total Raw (Before): %14.4f %-8s Total Reconciled (After): %14.4f %s", summary.TotalRawValue, summary.Unit, summary.TotalReconciled, summary.Unit),
		fmt.Sprintf("Net Adjustment    : %14.4f %-8s Total Mass Discrepancy  : %14.4f %s", summary.NetAdjustment, summary.Unit, summary.TotalMassLoss, summary.Unit),
		fmt.Sprintf("Unit Cost Basis   : %14.4f / %-6s Estimated Cost Impact   : %14.2f", summary.UnitCost, summary.Unit, summary.TotalCostImpact),
		"",
		"3. PER-METER RECONCILIATION & GROSS-ERROR STATUS (BEFORE VS. AFTER)",
		"------------------------------------------------------------------------------------------------",
		fmt.Sprintf("%-12s %-6s %11s %11s %10s %8s %-11s %-8s %10s", "TAG_CODE", "UNIT", "BEFORE", "AFTER", "ADJUST", "DEV_%", "STATUS", "GROSS_ERR", "IMPACT"),
		"------------------------------------------------------------------------------------------------",
	}

	if len(rows) == 0 {
		lines = append(lines, "No meter measurements recorded.")
	} else {
		for _, row := range rows {
			grossLabel := "NO"
			if row.GrossErrorFlag {
				grossLabel = "YES"
			}
			line := fmt.Sprintf("%-12s %-6s %11.3f %11.3f %10.3f %7.2f%% %-11s %-8s %10.2f",
				truncateLabel(row.TagCode, 12),
				truncateLabel(row.Unit, 6),
				row.RawValue,
				row.ReconciledValue,
				row.Adjustment,
				row.DeviationPct,
				row.MeterStatus,
				grossLabel,
				row.EstimatedCostImpact,
			)
			lines = append(lines, line)
		}
	}

	return buildMonospacePDF(lines)
}

func truncateLabel(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 0 {
		return ""
	}
	return s[:maxLen]
}

// reconciliationIDFromPath extracts the numeric ID from paths like
// /api/reconciliations/{id}/export/csv, /export/excel, or /export/pdf.
func reconciliationIDFromPath(path string) (uint, error) {
	after := strings.TrimPrefix(path, "/api/reconciliations/")
	seg := strings.SplitN(after, "/", 2)[0]
	seg = strings.Trim(seg, "/")
	parsed, err := strconv.ParseUint(seg, 10, 64)
	if err != nil || parsed == 0 {
		return 0, fmt.Errorf("invalid id: %s", seg)
	}
	return uint(parsed), nil
}
