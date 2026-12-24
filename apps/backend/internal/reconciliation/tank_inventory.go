package reconciliation

import (
	"errors"
	"fmt"
	"math"

	"gonum.org/v1/gonum/mat"
)

// TankSpec describes a tank node with inventory accumulation ΔM = FinalMass - InitialMass.
type TankSpec struct {
	NodeIndex   int
	Tag         string
	InitialMass float64
	FinalMass   float64
	Tolerance   float64
	Capacity    float64
}

// TankReconcileResult holds the reconciliation result split into stream and tank accumulation values.
type TankReconcileResult struct {
	*ReconcileResult
	StreamReconciled []float64
	TankReconciled   []float64
	TankTags         []string
}

// BuildBalanceWithTanks augments the base mass-balance system with virtual accumulation variables
// ΔM = FinalMass - InitialMass for each tank, adding a -1 entry on the tank's constraint row
// so that Σ In - Σ Out - ΔM = 0.
func BuildBalanceWithTanks(
	baseMeasurements []float64,
	baseTolerances []float64,
	baseConstraints *mat.Dense,
	tanks []TankSpec,
) (measurements []float64, tolerances []float64, constraints *mat.Dense, tankTags []string, err error) {
	numBase := len(baseMeasurements)
	if numBase == 0 {
		return nil, nil, nil, nil, errors.New("o slice de medições base não pode estar vazio")
	}
	if len(baseTolerances) != numBase {
		return nil, nil, nil, nil, fmt.Errorf("incompatibilidade de dimensão: medições (%d) e tolerâncias (%d)", numBase, len(baseTolerances))
	}
	if baseConstraints == nil {
		return nil, nil, nil, nil, errors.New("a matriz de restrições base não pode ser nula")
	}

	numRows, numCols := baseConstraints.Dims()
	if numRows == 0 || numCols == 0 {
		return nil, nil, nil, nil, errors.New("a matriz de restrições base não pode estar vazia")
	}
	if numCols != numBase {
		return nil, nil, nil, nil, fmt.Errorf("incompatibilidade de dimensão: colunas das restrições (%d) e medições (%d)", numCols, numBase)
	}

	numTanks := len(tanks)
	measurements = make([]float64, numBase+numTanks)
	copy(measurements, baseMeasurements)

	tolerances = make([]float64, numBase+numTanks)
	copy(tolerances, baseTolerances)

	constraints = mat.NewDense(numRows, numCols+numTanks, nil)
	constraints.Slice(0, numRows, 0, numCols).(*mat.Dense).Copy(baseConstraints)

	tankTags = make([]string, numTanks)
	for i, tank := range tanks {
		if tank.NodeIndex < 0 || tank.NodeIndex >= numRows {
			return nil, nil, nil, nil, fmt.Errorf("índice de nó inválido para tanque %d: %d (linhas: %d)", i, tank.NodeIndex, numRows)
		}
		if math.IsNaN(tank.InitialMass) || math.IsInf(tank.InitialMass, 0) {
			return nil, nil, nil, nil, fmt.Errorf("massa inicial do tanque %d deve ser finita", i)
		}
		if math.IsNaN(tank.FinalMass) || math.IsInf(tank.FinalMass, 0) {
			return nil, nil, nil, nil, fmt.Errorf("massa final do tanque %d deve ser finita", i)
		}
		if math.IsNaN(tank.Tolerance) || math.IsInf(tank.Tolerance, 0) || tank.Tolerance <= 0 {
			return nil, nil, nil, nil, fmt.Errorf("tolerância do tanque %d deve ser finita e positiva", i)
		}
		if math.IsNaN(tank.Capacity) || math.IsInf(tank.Capacity, 0) || tank.Capacity < 0 {
			return nil, nil, nil, nil, fmt.Errorf("capacidade do tanque %d deve ser finita e não negativa", i)
		}

		deltaM := tank.FinalMass - tank.InitialMass
		col := numCols + i
		measurements[col] = deltaM
		tolerances[col] = tank.Tolerance
		constraints.Set(tank.NodeIndex, col, -1.0)

		if tank.Tag != "" {
			tankTags[i] = tank.Tag
		} else {
			tankTags[i] = fmt.Sprintf("TANK-%d", tank.NodeIndex)
		}
	}

	return measurements, tolerances, constraints, tankTags, nil
}

// ReconcileWithTanks builds the augmented balance with tank inventory accumulations,
// runs Reconcile, and returns both stream and tank reconciled values.
func ReconcileWithTanks(
	baseMeasurements []float64,
	baseTolerances []float64,
	baseConstraints *mat.Dense,
	tanks []TankSpec,
) (*TankReconcileResult, error) {
	measurements, tolerances, constraints, tankTags, err := BuildBalanceWithTanks(
		baseMeasurements,
		baseTolerances,
		baseConstraints,
		tanks,
	)
	if err != nil {
		return nil, err
	}

	res, err := Reconcile(measurements, tolerances, constraints)
	if err != nil {
		return nil, err
	}

	numBase := len(baseMeasurements)
	streamRec := make([]float64, numBase)
	copy(streamRec, res.ReconciledValues[:numBase])

	tankRec := make([]float64, len(tanks))
	copy(tankRec, res.ReconciledValues[numBase:])

	return &TankReconcileResult{
		ReconcileResult:  res,
		StreamReconciled: streamRec,
		TankReconciled:   tankRec,
		TankTags:         tankTags,
	}, nil
}
