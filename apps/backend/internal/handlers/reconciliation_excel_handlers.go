package handlers

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/xuri/excelize/v2"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/models"
)

// ExportReconciliationByIDExcel handles GET /api/reconciliations/{id}/export/excel.
// It streams an xlsx workbook containing an ERP-ready flat Reconciliation sheet
// and an Executive_Summary sheet for the given record.
func ExportReconciliationByIDExcel(w http.ResponseWriter, r *http.Request) error {
	rec, err := fetchAuthorizedReconciliation(r)
	if err != nil {
		return err
	}

	opts := exportOptionsFromRequest(r, rec)
	f, err := buildReconciliationExcel(rec, opts)
	if err != nil {
		return middleware.HTTPError{Code: http.StatusInternalServerError, Message: "Erro ao gerar arquivo Excel"}
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"reconciliation_%s.xlsx\"", strconv.FormatUint(uint64(rec.ID), 10)))

	if err := f.Write(w); err != nil {
		return middleware.HTTPError{Code: http.StatusInternalServerError, Message: "Erro ao gerar arquivo Excel"}
	}

	return nil
}

func buildReconciliationExcel(rec models.Reconciliation, opts exportOptions) (*excelize.File, error) {
	summary, rows := buildReconciliationExportData(rec, opts)

	f := excelize.NewFile()

	const dataSheet = "Reconciliation"
	if err := f.SetSheetName("Sheet1", dataSheet); err != nil {
		_ = f.Close()
		return nil, err
	}

	boldStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
	})

	for col, h := range erpExportHeaders {
		cell, _ := excelize.CoordinatesToCellName(col+1, 1)
		_ = f.SetCellValue(dataSheet, cell, h)
		_ = f.SetCellStyle(dataSheet, cell, cell, boldStyle)
	}

	for i, row := range rows {
		excelRow := i + 2
		rowData := []interface{}{
			row.PeriodStart,
			row.PeriodEnd,
			row.TagCode,
			row.Unit,
			row.RawValue,
			row.ReconciledValue,
			row.Adjustment,
			row.DeviationPct,
			row.MeterStatus,
			row.GrossErrorFlag,
			row.EstimatedCostImpact,
		}
		for col, val := range rowData {
			cell, _ := excelize.CoordinatesToCellName(col+1, excelRow)
			_ = f.SetCellValue(dataSheet, cell, val)
		}
	}

	const summarySheet = "Executive_Summary"
	if _, err := f.NewSheet(summarySheet); err != nil {
		_ = f.Close()
		return nil, err
	}

	summaryRows := [][]interface{}{
		{"metric", "value"},
		{"reconciliation_id", summary.ReconciliationID},
		{"period_start", summary.PeriodStart},
		{"period_end", summary.PeriodEnd},
		{"unit", summary.Unit},
		{"unit_cost", summary.UnitCost},
		{"consistency_status", summary.ConsistencyStatus},
		{"chi_square", summary.ChiSquare},
		{"critical_value", summary.CriticalValue},
		{"statistical_validity", summary.StatisticalValidity},
		{"confidence_score", summary.ConfidenceScore},
		{"outlier_tag", summary.OutlierTag},
		{"total_raw_value", summary.TotalRawValue},
		{"total_reconciled_value", summary.TotalReconciled},
		{"net_adjustment", summary.NetAdjustment},
		{"total_mass_loss", summary.TotalMassLoss},
		{"total_estimated_cost_impact", summary.TotalCostImpact},
		{"gross_error_count", summary.GrossErrorCount},
		{"warning_count", summary.WarningCount},
		{"ok_count", summary.OKCount},
	}

	for rIdx, pair := range summaryRows {
		rowNum := rIdx + 1
		c1, _ := excelize.CoordinatesToCellName(1, rowNum)
		c2, _ := excelize.CoordinatesToCellName(2, rowNum)
		_ = f.SetCellValue(summarySheet, c1, pair[0])
		_ = f.SetCellValue(summarySheet, c2, pair[1])
		if rowNum == 1 {
			_ = f.SetCellStyle(summarySheet, c1, c2, boldStyle)
		}
	}

	return f, nil
}
