package sensornetwork

import (
	"testing"

	"gonum.org/v1/gonum/mat"
)

// splitterConstraints models A - B - C = 0 (a splitter node) chained with B - D = 0
// (a downstream measurement point), variables ordered [A, B, C, D].
func splitterConstraints() *mat.Dense {
	return mat.NewDense(2, 4, []float64{
		1, -1, -1, 0,
		0, 1, 0, -1,
	})
}

func TestAnalyzeFullyObservableWithEndpointSensors(t *testing.T) {
	// A and D measured: B resolves via eq2 (B-D=0), then C resolves via eq1 (A-B-C=0).
	measured := []bool{true, false, false, true}

	report, err := Analyze(splitterConstraints(), measured)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(report.Unobservable) != 0 {
		t.Errorf("expected full observability, got unobservable variables: %v", report.Unobservable)
	}
	if report.Redundancy != 0 {
		t.Errorf("expected zero redundancy (both equations needed to resolve B and C), got %d", report.Redundancy)
	}
}

func TestAnalyzeUnderInstrumented(t *testing.T) {
	// Only A measured: neither equation ever has exactly one unknown, so nothing resolves.
	measured := []bool{true, false, false, false}

	report, err := Analyze(splitterConstraints(), measured)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(report.Unobservable) != 3 {
		t.Errorf("expected B, C and D to be unobservable, got %v", report.Unobservable)
	}
	if report.Redundancy != 0 {
		t.Errorf("expected zero redundancy when no equation can be resolved, got %d", report.Redundancy)
	}
}

func TestAnalyzeOverInstrumentedYieldsRedundancy(t *testing.T) {
	// All four variables measured: both equations become pure cross-checks.
	measured := []bool{true, true, true, true}

	report, err := Analyze(splitterConstraints(), measured)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(report.Unobservable) != 0 {
		t.Errorf("expected full observability, got unobservable variables: %v", report.Unobservable)
	}
	if report.Redundancy != 2 {
		t.Errorf("expected both equations to become redundant cross-checks, got redundancy %d", report.Redundancy)
	}
}

func TestSuggestSensorsAchievesFullObservability(t *testing.T) {
	measured := []bool{true, false, false, false}
	constraints := splitterConstraints()

	suggestions, err := SuggestSensors(constraints, measured, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(suggestions) != 1 {
		t.Fatalf("expected exactly one suggestion, got %v", suggestions)
	}

	augmented := append([]bool(nil), measured...)
	augmented[suggestions[0]] = true

	report, err := Analyze(constraints, augmented)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(report.Unobservable) != 0 {
		t.Errorf("expected the suggested sensor to achieve full observability, still unobservable: %v", report.Unobservable)
	}
}

func TestAnalyzeRejectsMaskLengthMismatch(t *testing.T) {
	_, err := Analyze(splitterConstraints(), []bool{true, false})
	if err == nil {
		t.Fatal("expected an error for mismatched mask length, got nil")
	}
}

func TestAnalyzeCoupledSystemAndRedundancyClassification(t *testing.T) {
	// Coupled system:
	//   A + B + C = 0
	//   A - B + D = 0
	// C and D are measured; A and B are unmeasured.
	// Single-equation elimination fails here, but A and B are uniquely determined
	// (A = -(C+D)/2, B = (D-C)/2) with 0 redundancy and C, D non-redundant.
	constraints := mat.NewDense(2, 4, []float64{
		1, 1, 1, 0,
		1, -1, 0, 1,
	})
	measured := []bool{false, false, true, true}

	report, err := Analyze(constraints, measured)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(report.Unobservable) != 0 {
		t.Errorf("expected A and B to be observable via coupled equations, got unobservable: %v", report.Unobservable)
	}
	if report.Redundancy != 0 {
		t.Errorf("expected redundancy 0, got %d", report.Redundancy)
	}
	if report.Classification[0] != StreamCalculable || report.Classification[1] != StreamCalculable {
		t.Errorf("expected A and B to be StreamCalculable, got %v, %v", report.Classification[0], report.Classification[1])
	}
	if report.Classification[2] != StreamNonRedundant || report.Classification[3] != StreamNonRedundant {
		t.Errorf("expected C and D to be StreamNonRedundant, got %v, %v", report.Classification[2], report.Classification[3])
	}
}

func TestAnalyzePartialRedundancy(t *testing.T) {
	// Node 1: x0 - x1 - x2 = 0
	// Node 2: x2 - x3 = 0
	// Measured: x0, x1, x2 (x3 unmeasured).
	// x3 is calculable from Node 2 (x3 = x2).
	// x0, x1, x2 are all redundant because Node 1 cross-checks x0 = x1 + x2.
	// Wait: x2 is needed to calculate x3, AND participates in Node 1!
	// If x2's sensor were removed, x2 = x0 - x1 from Node 1, so x2 IS redundant!
	constraints := mat.NewDense(2, 4, []float64{
		1, -1, -1, 0,
		0, 0, 1, -1,
	})
	measured := []bool{true, true, true, false}

	report, err := Analyze(constraints, measured)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report.Redundancy != 1 {
		t.Errorf("expected redundancy 1, got %d", report.Redundancy)
	}
	if !report.Redundant[0] || !report.Redundant[1] || !report.Redundant[2] {
		t.Errorf("expected x0, x1, x2 to be redundant, got %v", report.Redundant)
	}
	if report.Classification[3] != StreamCalculable {
		t.Errorf("expected x3 to be StreamCalculable, got %v", report.Classification[3])
	}
}
