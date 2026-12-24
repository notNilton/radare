package reconciliation

import (
	"math"
	"testing"
)

func almostEqualFinancial(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestComputeFinancialImpact_EthanolPlant(t *testing.T) {
	streams := []StreamCostInput{
		{Tag: "FT-304", UnitPrice: 3200.0, IsProduct: true},  // Etanol Anidro (R$/t)
		{Tag: "FT-301", UnitPrice: 0.0, IsProduct: false},    // Vinhaça / descarte
		{Tag: "FT-401", UnitPrice: 120.0, IsUtility: true},   // Vapor 12 bar (R$/t)
		{Tag: "FT-101", UnitPrice: 180.0, IsFeed: true},      // Caldo de Cana (R$/t)
	}
	measured := []float64{51.5, 120.0, 22.0, 200.0}
	reconciled := []float64{50.0, 118.0, 20.0, 200.0}

	// hoursPerMonth <= 0 must default to 720
	report, err := ComputeFinancialImpact(streams, measured, reconciled, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// FT-304: |1.5| * 3200 = 4800 R$/h -> 3,456,000 R$/month
	// FT-301: |2.0| * 0    = 0 R$/h
	// FT-401: |2.0| * 120  = 240 R$/h -> 172,800 R$/month
	// FT-101: |0.0| * 180  = 0 R$/h
	if !almostEqualFinancial(report.TotalProductValuePerHour, 160000.0, 1e-6) {
		t.Errorf("expected TotalProductValuePerHour=160000, got %v", report.TotalProductValuePerHour)
	}
	if !almostEqualFinancial(report.UnexplainedLossPerHour, 5040.0, 1e-6) {
		t.Errorf("expected UnexplainedLossPerHour=5040, got %v", report.UnexplainedLossPerHour)
	}
	if !almostEqualFinancial(report.UnexplainedLossPerMonth, 3628800.0, 1e-6) {
		t.Errorf("expected UnexplainedLossPerMonth=3628800, got %v", report.UnexplainedLossPerMonth)
	}
	if !almostEqualFinancial(report.OutlierRiskPerMonth, 3456000.0, 1e-6) {
		t.Errorf("expected OutlierRiskPerMonth=3456000, got %v", report.OutlierRiskPerMonth)
	}
	if report.TopRiskTag != "FT-304" {
		t.Errorf("expected TopRiskTag=FT-304, got %q", report.TopRiskTag)
	}
	if len(report.Streams) != 4 {
		t.Fatalf("expected 4 stream impacts, got %d", len(report.Streams))
	}
	if !report.Streams[0].IsOutlier || report.Streams[1].IsOutlier || report.Streams[2].IsOutlier || report.Streams[3].IsOutlier {
		t.Errorf("unexpected outlier flags: %+v", report.Streams)
	}
	if !almostEqualFinancial(report.Streams[2].DeltaCostPerMonth, 172800.0, 1e-6) {
		t.Errorf("expected FT-401 DeltaCostPerMonth=172800, got %v", report.Streams[2].DeltaCostPerMonth)
	}
}

func TestComputeFinancialImpact_CustomHoursAndNoOutlier(t *testing.T) {
	streams := []StreamCostInput{
		{Tag: "FT-304", UnitPrice: 3200.0, IsProduct: true},
		{Tag: "FT-401", UnitPrice: 120.0, IsUtility: true},
	}
	measured := []float64{40.0, 25.0}
	reconciled := []float64{40.0, 20.0}

	report, err := ComputeFinancialImpact(streams, measured, reconciled, -1, 600)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !almostEqualFinancial(report.TotalProductValuePerHour, 128000.0, 1e-6) {
		t.Errorf("expected TotalProductValuePerHour=128000, got %v", report.TotalProductValuePerHour)
	}
	if !almostEqualFinancial(report.UnexplainedLossPerHour, 600.0, 1e-6) {
		t.Errorf("expected UnexplainedLossPerHour=600, got %v", report.UnexplainedLossPerHour)
	}
	if !almostEqualFinancial(report.UnexplainedLossPerMonth, 360000.0, 1e-6) {
		t.Errorf("expected UnexplainedLossPerMonth=360000, got %v", report.UnexplainedLossPerMonth)
	}
	if !almostEqualFinancial(report.OutlierRiskPerMonth, 0.0, 1e-6) {
		t.Errorf("expected OutlierRiskPerMonth=0, got %v", report.OutlierRiskPerMonth)
	}
	if report.TopRiskTag != "FT-401" {
		t.Errorf("expected TopRiskTag=FT-401, got %q", report.TopRiskTag)
	}
}

func TestComputeFinancialImpact_ValidationErrors(t *testing.T) {
	cases := []struct {
		name       string
		streams    []StreamCostInput
		measured   []float64
		reconciled []float64
		hours      float64
	}{
		{
			name: "empty streams",
		},
		{
			name:       "length mismatch",
			streams:    []StreamCostInput{{Tag: "FT-304", UnitPrice: 3200}},
			measured:   []float64{10, 20},
			reconciled: []float64{10},
		},
		{
			name:       "negative unit price",
			streams:    []StreamCostInput{{Tag: "FT-304", UnitPrice: -10}},
			measured:   []float64{10},
			reconciled: []float64{10},
		},
		{
			name:       "NaN measured",
			streams:    []StreamCostInput{{Tag: "FT-304", UnitPrice: 100}},
			measured:   []float64{math.NaN()},
			reconciled: []float64{10},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ComputeFinancialImpact(tc.streams, tc.measured, tc.reconciled, -1, tc.hours); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
