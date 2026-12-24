package reconciliation

import (
	"math"
	"testing"

	"gonum.org/v1/gonum/mat"
)

func TestReconcileMulticomponentMassAndCompositions(t *testing.T) {
	// Mixer: Stream 0 + Stream 1 -> Stream 2 (A = [1, 1, -1])
	// True state:
	//   S0: M=60, w=[0.80, 0.20]
	//   S1: M=40, w=[0.30, 0.70]
	//   S2: M=100, w=[0.60, 0.40] (0.8*60 + 0.3*40 = 60 = 0.6*100)
	incidence := mat.NewDense(1, 3, []float64{1, 1, -1})
	problem := MulticomponentProblem{
		IncidenceMatrix: incidence,
		Components:      []string{"A", "B"},
		Streams: []StreamMeasurement{
			{
				Name:                  "Feed1",
				MassFlow:              61.0,
				MassFlowTolerance:     0.02,
				Compositions:          []float64{0.79, 0.21},
				CompositionTolerances: []float64{0.02, 0.02},
			},
			{
				Name:                  "Feed2",
				MassFlow:              39.5,
				MassFlowTolerance:     0.02,
				Compositions:          []float64{0.31, 0.69},
				CompositionTolerances: []float64{0.02, 0.02},
			},
			{
				Name:                  "Product",
				MassFlow:              99.0,
				MassFlowTolerance:     0.02,
				Compositions:          []float64{0.61, 0.39},
				CompositionTolerances: []float64{0.02, 0.02},
			},
		},
	}

	res, err := ReconcileMulticomponent(problem)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Converged {
		t.Fatalf("expected convergence, stopped at iteration %d", res.Iterations)
	}
	if res.DegreesOfFreedom != 5 { // 2 component balances + 3 composition sums
		t.Errorf("expected 5 degrees of freedom, got %d", res.DegreesOfFreedom)
	}
	for k, r := range res.MassBalanceResiduals {
		if math.Abs(r) > 1e-8 {
			t.Errorf("node %d mass balance residual too large: %e", k, r)
		}
	}
	for k := range res.ComponentBalanceResiduals {
		for c, r := range res.ComponentBalanceResiduals[k] {
			if math.Abs(r) > 1e-8 {
				t.Errorf("node %d comp %d balance residual too large: %e", k, c, r)
			}
		}
	}
	for j, r := range res.CompositionSumResiduals {
		if math.Abs(r) > 1e-8 {
			t.Errorf("stream %d composition sum residual too large: %e", j, r)
		}
	}
	if !res.GlobalTest.StatisticalValidity {
		t.Errorf("expected consistent global test, got chi2=%f crit=%f", res.ChiSquare, res.GlobalTest.CriticalValue)
	}
}

func TestReconcileMulticomponentWithEnergyBalance(t *testing.T) {
	// Heater: Stream 0 -> Stream 1 with heat duty Q_0
	// M0*h0 - M1*h1 + Q0 = 0
	// True: M=10, h0=100, h1=150, Q0=500
	incidence := mat.NewDense(1, 2, []float64{1, -1})
	problem := MulticomponentProblem{
		IncidenceMatrix:     incidence,
		EnableEnergyBalance: true,
		Streams: []StreamMeasurement{
			{Name: "In", MassFlow: 10.2, MassFlowTolerance: 0.03, Enthalpy: 99.0, EnthalpyTolerance: 0.02},
			{Name: "Out", MassFlow: 9.9, MassFlowTolerance: 0.03, Enthalpy: 151.0, EnthalpyTolerance: 0.02},
		},
		HeatDuties: []HeatDutyMeasurement{
			{NodeIndex: 0, HeatDuty: 495.0, Tolerance: 0.03},
		},
	}

	res, err := ReconcileMulticomponent(problem)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Converged {
		t.Fatalf("expected convergence, got false after %d iterations", res.Iterations)
	}
	if math.Abs(res.MassBalanceResiduals[0]) > 1e-8 {
		t.Errorf("mass balance residual not zero: %e", res.MassBalanceResiduals[0])
	}
	if math.Abs(res.EnergyBalanceResiduals[0]) > 1e-8 {
		t.Errorf("energy balance residual not zero: %e", res.EnergyBalanceResiduals[0])
	}
	if !res.GlobalTest.StatisticalValidity {
		t.Errorf("expected statistically valid result, got chi2=%f", res.ChiSquare)
	}
}

func TestReconcileMulticomponentValidation(t *testing.T) {
	incidence := mat.NewDense(1, 2, []float64{1, -1})
	_, err := ReconcileMulticomponent(MulticomponentProblem{
		IncidenceMatrix: incidence,
		Streams: []StreamMeasurement{
			{MassFlow: 10, MassFlowTolerance: 0.01, Compositions: []float64{1.2}, CompositionTolerances: []float64{0.01}},
			{MassFlow: 10, MassFlowTolerance: 0.01, Compositions: []float64{1.0}, CompositionTolerances: []float64{0.01}},
		},
	})
	if err == nil {
		t.Error("expected error for composition > 1")
	}

	_, err = ReconcileMulticomponent(MulticomponentProblem{
		IncidenceMatrix:     incidence,
		EnableEnergyBalance: true,
		Streams: []StreamMeasurement{
			{MassFlow: 10, MassFlowTolerance: 0.01, Enthalpy: 100, EnthalpyTolerance: 0.01},
			{MassFlow: 10, MassFlowTolerance: 0.01, Enthalpy: 100, EnthalpyTolerance: 0.01},
		},
		HeatDuties: []HeatDutyMeasurement{
			{NodeIndex: 5, HeatDuty: 10, Tolerance: 0.01},
		},
	})
	if err == nil {
		t.Error("expected error for out-of-range heat duty node index")
	}
}
