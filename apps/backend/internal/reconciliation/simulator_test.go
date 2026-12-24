package reconciliation

import (
	"math"
	"testing"

	"gonum.org/v1/gonum/mat"
)

func TestSimulateScenario_FeedIncrease(t *testing.T) {
	// Balanced 1-feed, 2-product plant: F0 - P1 - P2 = 0
	constraints := mat.NewDense(1, 3, []float64{
		1, -1, -1,
	})

	req := SimulationRequest{
		BaseMeasurements: []float64{100.0, 60.0, 40.0},
		Tolerances:       []float64{0.02, 0.02, 0.02},
		Constraints:      constraints,
		Overrides: map[int]float64{
			0: 110.0, // +10% feed increase
		},
		UnitPrices:     []float64{10.0, 25.0, 15.0},
		FeedIndices:    []int{0},
		ProductIndices: []int{1, 2},
	}

	res, err := SimulateScenario(req)
	if err != nil {
		t.Fatalf("SimulateScenario returned unexpected error: %v", err)
	}

	if len(res.BaselineValues) != 3 || len(res.SimulatedValues) != 3 || len(res.DeltaValues) != 3 {
		t.Fatalf("unexpected result slice lengths: base=%d sim=%d delta=%d",
			len(res.BaselineValues), len(res.SimulatedValues), len(res.DeltaValues))
	}

	// Overridden feed must be pinned very close to 110.0
	if math.Abs(res.SimulatedValues[0]-110.0) > 1e-2 {
		t.Errorf("expected simulated feed ~110.0, got %.6f", res.SimulatedValues[0])
	}

	// Mass balance must still hold: F0 - P1 - P2 = 0
	balance := res.SimulatedValues[0] - res.SimulatedValues[1] - res.SimulatedValues[2]
	if math.Abs(balance) > 1e-6 {
		t.Errorf("mass balance violated after simulation: residual=%.9f", balance)
	}

	// Downstream products must increase proportionally
	if res.DeltaValues[1] <= 0 || res.DeltaValues[2] <= 0 {
		t.Errorf("expected positive downstream product deltas, got P1=%.4f, P2=%.4f",
			res.DeltaValues[1], res.DeltaValues[2])
	}

	// Total product output should increase by ~10%
	if math.Abs(res.ProductYieldDeltaPct-10.0) > 0.05 {
		t.Errorf("expected ProductYieldDeltaPct ~10.0%%, got %.4f%%", res.ProductYieldDeltaPct)
	}

	// Margin delta must be positive and daily = 24 * hourly
	if res.MarginDeltaPerHour <= 0 {
		t.Errorf("expected positive MarginDeltaPerHour, got %.4f", res.MarginDeltaPerHour)
	}
	if math.Abs(res.MarginDeltaPerDay-res.MarginDeltaPerHour*24.0) > 1e-6 {
		t.Errorf("expected MarginDeltaPerDay = 24 * MarginDeltaPerHour, got %.4f vs %.4f",
			res.MarginDeltaPerDay, res.MarginDeltaPerHour*24.0)
	}
}

func TestSimulateScenario_InvalidOverrideIndex(t *testing.T) {
	constraints := mat.NewDense(1, 2, []float64{1, -1})
	_, err := SimulateScenario(SimulationRequest{
		BaseMeasurements: []float64{50.0, 50.0},
		Tolerances:       []float64{0.02, 0.02},
		Constraints:      constraints,
		Overrides:        map[int]float64{5: 60.0},
	})
	if err == nil {
		t.Fatal("expected error for out-of-bounds override index, got nil")
	}
}
