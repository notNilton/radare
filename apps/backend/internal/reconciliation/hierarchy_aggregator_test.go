package reconciliation

import (
	"math"
	"testing"

	"gonum.org/v1/gonum/mat"
)

func TestReconcileHierarchySharedBoundary(t *testing.T) {
	// Area 1 (Upstream): FT-101 -> FT-205 (boundary)
	// Balance: FT-101 - FT-205 = 0
	area1 := AreaModel{
		AreaCode:     "AREA-1",
		StreamTags:   []string{"FT-101", "FT-205"},
		Measurements: []float64{102.0, 99.0},
		Tolerances:   []float64{0.02, 0.01},
		Constraints:  mat.NewDense(1, 2, []float64{1, -1}),
	}

	// Area 2 (Downstream): FT-205 (boundary) -> FT-301 + FT-302
	// Balance: FT-205 - FT-301 - FT-302 = 0
	area2 := AreaModel{
		AreaCode:     "AREA-2",
		StreamTags:   []string{"FT-205", "FT-301", "FT-302"},
		Measurements: []float64{99.0, 58.5, 40.0},
		Tolerances:   []float64{0.01, 0.02, 0.02},
		Constraints:  mat.NewDense(1, 3, []float64{1, -1, -1}),
	}

	res, err := ReconcileHierarchy([]AreaModel{area1, area2}, 0.05)
	if err != nil {
		t.Fatalf("ReconcileHierarchy returned unexpected error: %v", err)
	}

	if len(res.SharedBoundaryTags) != 1 || res.SharedBoundaryTags[0] != "FT-205" {
		t.Fatalf("expected SharedBoundaryTags=[FT-205], got %v", res.SharedBoundaryTags)
	}

	v1, ok1 := res.AreaResults["AREA-1"]["FT-205"]
	v2, ok2 := res.AreaResults["AREA-2"]["FT-205"]
	if !ok1 || !ok2 {
		t.Fatalf("FT-205 missing from area results: ok1=%v ok2=%v", ok1, ok2)
	}
	if math.Abs(v1-v2) > 1e-12 {
		t.Errorf("boundary tag FT-205 diverged across areas: AREA-1=%f, AREA-2=%f", v1, v2)
	}

	// Verify mass balance in both areas
	bal1 := res.AreaResults["AREA-1"]["FT-101"] - v1
	if math.Abs(bal1) > 1e-9 {
		t.Errorf("AREA-1 balance violated: %e", bal1)
	}
	bal2 := v2 - res.AreaResults["AREA-2"]["FT-301"] - res.AreaResults["AREA-2"]["FT-302"]
	if math.Abs(bal2) > 1e-9 {
		t.Errorf("AREA-2 balance violated: %e", bal2)
	}

	if res.GlobalResult.DegreesOfFreedom != 2 {
		t.Errorf("expected 2 degrees of freedom, got %d", res.GlobalResult.DegreesOfFreedom)
	}
}

func TestReconcileHierarchyValidation(t *testing.T) {
	if _, err := ReconcileHierarchy(nil, 0.05); err == nil {
		t.Error("expected error for empty areas slice")
	}

	badArea := AreaModel{
		AreaCode:     "AREA-BAD",
		StreamTags:   []string{"FT-1", "FT-2"},
		Measurements: []float64{10.0},
		Tolerances:   []float64{0.01, 0.01},
		Constraints:  mat.NewDense(1, 2, []float64{1, -1}),
	}
	if _, err := ReconcileHierarchy([]AreaModel{badArea}, 0.05); err == nil {
		t.Error("expected error for mismatched measurements length")
	}
}
