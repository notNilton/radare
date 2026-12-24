package reconciliation

import (
	"math"
	"testing"

	"gonum.org/v1/gonum/mat"
)

func TestReconcileWithTanks_Filling(t *testing.T) {
	// Node 0 is a tank: Inlet (stream 0) - Outlet (stream 1) - ΔM = 0
	// Tank fills by +10 t (100 -> 110 t). Small measurement noise (0.1 t) should be consistent.
	baseMeasurements := []float64{50.2, 40.1}
	baseTolerances := []float64{0.02, 0.02}
	baseConstraints := mat.NewDense(1, 2, []float64{1, -1})

	tanks := []TankSpec{
		{
			NodeIndex:   0,
			Tag:         "TK-101",
			InitialMass: 100.0,
			FinalMass:   110.0,
			Tolerance:   0.02,
			Capacity:    200.0,
		},
	}

	// Without tank accumulation, Reconcile would see a 10.1 t imbalance and fail consistency.
	withoutTank, err := Reconcile(baseMeasurements, baseTolerances, baseConstraints)
	if err != nil {
		t.Fatalf("Reconcile sem tanque retornou erro inesperado: %v", err)
	}
	if withoutTank.GlobalTest.StatisticalValidity {
		t.Fatalf("Esperava-se inconsistência falsa sem acumulação de tanque, mas StatisticalValidity=true (chi2=%f)", withoutTank.ChiSquare)
	}

	res, err := ReconcileWithTanks(baseMeasurements, baseTolerances, baseConstraints, tanks)
	if err != nil {
		t.Fatalf("ReconcileWithTanks retornou erro inesperado: %v", err)
	}

	if !res.GlobalTest.StatisticalValidity {
		t.Errorf("Esperava-se balanço consistente com tanque enchendo, mas StatisticalValidity=false (chi2=%f, crit=%f)",
			res.ChiSquare, res.GlobalTest.CriticalValue)
	}
	if len(res.StreamReconciled) != 2 || len(res.TankReconciled) != 1 {
		t.Fatalf("Dimensões inesperadas: streams=%d, tanks=%d", len(res.StreamReconciled), len(res.TankReconciled))
	}
	if res.TankTags[0] != "TK-101" {
		t.Errorf("Tag esperada TK-101, obtida %s", res.TankTags[0])
	}

	balanceResidual := res.StreamReconciled[0] - res.StreamReconciled[1] - res.TankReconciled[0]
	if math.Abs(balanceResidual) > 1e-9 {
		t.Errorf("Balanço de massa não fechou: %e", balanceResidual)
	}
	if math.Abs(res.TankReconciled[0]-10.0) > 0.2 {
		t.Errorf("Acumulação reconciliada esperada próxima de +10.0, obtida %f", res.TankReconciled[0])
	}
}

func TestReconcileWithTanks_Draining(t *testing.T) {
	// Tank drains by -8 t (100 -> 92 t).
	// In - Out - ΔM = 30.0 - 38.1 - (-8.0) = -0.1
	baseMeasurements := []float64{30.0, 38.1}
	baseTolerances := []float64{0.02, 0.02}
	baseConstraints := mat.NewDense(1, 2, []float64{1, -1})

	tanks := []TankSpec{
		{
			NodeIndex:   0,
			Tag:         "TK-102",
			InitialMass: 100.0,
			FinalMass:   92.0,
			Tolerance:   0.02,
			Capacity:    200.0,
		},
	}

	res, err := ReconcileWithTanks(baseMeasurements, baseTolerances, baseConstraints, tanks)
	if err != nil {
		t.Fatalf("ReconcileWithTanks retornou erro inesperado: %v", err)
	}

	if !res.GlobalTest.StatisticalValidity {
		t.Errorf("Esperava-se balanço consistente com tanque esvaziando, mas StatisticalValidity=false (chi2=%f, crit=%f)",
			res.ChiSquare, res.GlobalTest.CriticalValue)
	}

	balanceResidual := res.StreamReconciled[0] - res.StreamReconciled[1] - res.TankReconciled[0]
	if math.Abs(balanceResidual) > 1e-9 {
		t.Errorf("Balanço de massa não fechou: %e", balanceResidual)
	}
	if math.Abs(res.TankReconciled[0]-(-8.0)) > 0.2 {
		t.Errorf("Acumulação reconciliada esperada próxima de -8.0, obtida %f", res.TankReconciled[0])
	}
}

func TestBuildBalanceWithTanks_Validation(t *testing.T) {
	baseM := []float64{50, 40}
	baseT := []float64{0.02, 0.02}
	baseC := mat.NewDense(1, 2, []float64{1, -1})

	cases := []struct {
		name  string
		tanks []TankSpec
	}{
		{
			name: "invalid node index",
			tanks: []TankSpec{{NodeIndex: 2, InitialMass: 10, FinalMass: 20, Tolerance: 0.01}},
		},
		{
			name: "non-positive tolerance",
			tanks: []TankSpec{{NodeIndex: 0, InitialMass: 10, FinalMass: 20, Tolerance: 0}},
		},
		{
			name: "NaN initial mass",
			tanks: []TankSpec{{NodeIndex: 0, InitialMass: math.NaN(), FinalMass: 20, Tolerance: 0.01}},
		},
		{
			name: "Inf final mass",
			tanks: []TankSpec{{NodeIndex: 0, InitialMass: 10, FinalMass: math.Inf(1), Tolerance: 0.01}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, _, err := BuildBalanceWithTanks(baseM, baseT, baseC, tc.tanks)
			if err == nil {
				t.Errorf("esperava erro para %s, mas obteve nil", tc.name)
			}
		})
	}
}
