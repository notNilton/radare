package reconciliation

import (
	"math"
	"testing"

	"gonum.org/v1/gonum/mat"
)

func TestDetectGrossErrorsIsolatesMiscalibratedMeter(t *testing.T) {
	// 2-node network with 4 streams:
	// Node 0: x0 - x1 - x2 = 0
	// Node 1: x1 + x2 - x3 = 0
	// True values: x0=100, x1=60, x2=40, x3=100.
	// Meter 1 is miscalibrated (+15 bias -> reads 75 instead of 60); others have small random noise.
	constraints := mat.NewDense(2, 4, []float64{
		1, -1, -1, 0,
		0, 1, 1, -1,
	})
	measurements := []float64{100.2, 75.0, 39.9, 100.1}
	tolerances := []float64{0.01, 0.01, 0.01, 0.01}

	report, err := DetectGrossErrors(measurements, tolerances, constraints, 0.05)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report.InitialGlobalTest.StatisticalValidity {
		t.Fatal("expected initial global test to fail due to gross error")
	}
	if !report.Consistent {
		t.Fatalf("expected final reconciliation to be consistent after elimination, got chi2=%f crit=%f",
			report.FinalGlobalTest.Statistic, report.FinalGlobalTest.CriticalValue)
	}
	if len(report.Eliminated) != 1 {
		t.Fatalf("expected 1 eliminated meter, got %d (%+v)", len(report.Eliminated), report.Eliminated)
	}
	if report.Eliminated[0].Index != 1 {
		t.Errorf("expected meter 1 to be isolated, got meter %d", report.Eliminated[0].Index)
	}
	if math.Abs(report.Eliminated[0].EstimatedBias-15.0) > 1.0 {
		t.Errorf("expected estimated bias near +15, got %f", report.Eliminated[0].EstimatedBias)
	}
	if report.Classifications[1] != ClassGrossError {
		t.Errorf("expected meter 1 classified as gross_error, got %s", report.Classifications[1])
	}
	if report.Classifications[0] != ClassRandomError || report.Classifications[3] != ClassRandomError {
		t.Errorf("expected meters 0 and 3 classified as random_error, got %v", report.Classifications)
	}
	// Nodal Test should also have flagged both nodes (> critical value) in step 1.
	if report.Steps[0].MaxNodalStat <= report.NodalTestCritical {
		t.Errorf("expected nodal test stat (%f) > critical (%f) in step 1",
			report.Steps[0].MaxNodalStat, report.NodalTestCritical)
	}
}

func TestDetectGrossErrorsNoFaults(t *testing.T) {
	constraints := mat.NewDense(1, 3, []float64{1, -1, -1})
	measurements := []float64{100.3, 59.9, 40.1}
	tolerances := []float64{0.01, 0.01, 0.01}

	report, err := DetectGrossErrors(measurements, tolerances, constraints, 0.05)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !report.Consistent {
		t.Fatalf("expected consistent result, got chi2=%f", report.FinalGlobalTest.Statistic)
	}
	if len(report.Eliminated) != 0 {
		t.Errorf("expected 0 eliminated meters, got %d", len(report.Eliminated))
	}
	for i, cls := range report.Classifications {
		if cls != ClassRandomError {
			t.Errorf("meter %d: expected random_error, got %s", i, cls)
		}
	}
}
