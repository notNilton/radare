package reconciliation

import (
	"errors"
	"fmt"
	"math"

	"gonum.org/v1/gonum/mat"
	"gonum.org/v1/gonum/stat/distuv"
)

// ErrorClassification categorizes a measurement after iterative gross error detection.
type ErrorClassification string

const (
	// ClassRandomError indicates the measurement is consistent with random Gaussian noise.
	ClassRandomError ErrorClassification = "random_error"
	// ClassGrossError indicates the measurement was isolated as a gross error (miscalibrated/stuck).
	ClassGrossError ErrorClassification = "gross_error"
	// ClassNonRedundant indicates the measurement has no redundancy and cannot be cross-checked.
	ClassNonRedundant ErrorClassification = "non_redundant"
)

// EliminatedMeasurement records a measurement isolated as a gross error during sequential elimination.
type EliminatedMeasurement struct {
	Index               int
	Iteration           int
	MeasurementTestStat float64
	MeasuredValue       float64
	EstimatedValue      float64
	EstimatedBias       float64
}

// GrossErrorStep records the Global Test, Measurement Test, and Nodal Test diagnostics at one iteration.
type GrossErrorStep struct {
	Iteration        int
	ChiSquare        float64
	DegreesOfFreedom int
	CriticalValue    float64
	Consistent       bool
	MeasurementStats []float64
	NodalStats       []float64
	MaxNodalIndex    int
	MaxNodalStat     float64
	EliminatedIndex  int
	EliminatedStat   float64
}

// GrossErrorReport summarizes iterative gross error detection (Global Test + Measurement/Nodal Test
// with sequential elimination) and the resulting clean reconciliation.
type GrossErrorReport struct {
	FinalReconciliation     *ReconcileResult
	Consistent              bool
	Steps                   []GrossErrorStep
	Eliminated              []EliminatedMeasurement
	Classifications         []ErrorClassification
	MeasurementTestCritical float64
	NodalTestCritical       float64
	InitialGlobalTest       GlobalTestResult
	FinalGlobalTest         GlobalTestResult
}

func solveActiveLagrange(measurements, absDeviations []float64, constraints *mat.Dense, active []bool) ([]float64, []float64, *mat.Dense, error) {
	numMeasurements := len(measurements)
	numConstraints, _ := constraints.Dims()
	totalDim := numMeasurements + numConstraints

	kkt := mat.NewDense(totalDim, totalDim, nil)
	rhs := make([]float64, totalDim)
	for i := 0; i < numMeasurements; i++ {
		if active[i] {
			w := 1.0 / (absDeviations[i] * absDeviations[i])
			kkt.Set(i, i, w)
			rhs[i] = w * measurements[i]
		}
	}
	kkt.Slice(0, numMeasurements, numMeasurements, totalDim).(*mat.Dense).Copy(constraints.T())
	kkt.Slice(numMeasurements, totalDim, 0, numMeasurements).(*mat.Dense).Copy(constraints)

	var invKKT mat.Dense
	if err := invKKT.Inverse(kkt); err != nil {
		return nil, nil, nil, err
	}

	var sol mat.VecDense
	sol.MulVec(&invKKT, mat.NewVecDense(totalDim, rhs))

	reconciled := make([]float64, numMeasurements)
	for i := 0; i < numMeasurements; i++ {
		reconciled[i] = sol.AtVec(i)
	}
	multipliers := make([]float64, numConstraints)
	for k := 0; k < numConstraints; k++ {
		multipliers[k] = sol.AtVec(numMeasurements + k)
	}

	return reconciled, multipliers, &invKKT, nil
}

// DetectGrossErrors performs iterative gross error detection using the Global Test (chi-square),
// Measurement Test (standardized residual covariance), and Nodal Test (constraint imbalance)
// with sequential elimination. Eliminated meters are re-estimated from the remaining redundant
// sensors, separating random Gaussian noise from miscalibrated or stuck meters.
func DetectGrossErrors(measurements, tolerances []float64, constraints *mat.Dense, alpha float64) (*GrossErrorReport, error) {
	numMeasurements := len(measurements)
	if numMeasurements == 0 {
		return nil, errors.New("o slice de medições não pode estar vazio")
	}
	if len(tolerances) != numMeasurements {
		return nil, fmt.Errorf("incompatibilidade de dimensão: medições (%d) e tolerâncias (%d)", numMeasurements, len(tolerances))
	}
	if _, err := ValidateConstraints(constraints); err != nil {
		return nil, err
	}
	numConstraints, cCols := constraints.Dims()
	if cCols != numMeasurements {
		return nil, fmt.Errorf("incompatibilidade de dimensão: colunas das restrições (%d) e medições (%d)", cCols, numMeasurements)
	}
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}

	absDeviations := make([]float64, numMeasurements)
	for i := 0; i < numMeasurements; i++ {
		if math.IsNaN(measurements[i]) || math.IsInf(measurements[i], 0) {
			return nil, fmt.Errorf("medição %d contém valor inválido (NaN/Inf)", i)
		}
		if math.IsNaN(tolerances[i]) || math.IsInf(tolerances[i], 0) || tolerances[i] <= 0 {
			return nil, fmt.Errorf("tolerância %d deve ser finita e positiva", i)
		}
		absDeviations[i] = math.Abs(measurements[i]) * tolerances[i]
		if absDeviations[i] == 0 {
			return nil, fmt.Errorf("a tolerância absoluta para a medição %d é zero", i)
		}
	}

	// Dunn-Sidak adjusted normal critical values for Measurement and Nodal tests.
	norm := distuv.UnitNormal
	alphaMT := 1.0 - math.Pow(1.0-alpha, 1.0/float64(numMeasurements))
	mtCritical := norm.Quantile(1.0 - alphaMT/2.0)
	alphaNT := 1.0 - math.Pow(1.0-alpha, 1.0/float64(numConstraints))
	ntCritical := norm.Quantile(1.0 - alphaNT/2.0)

	active := make([]bool, numMeasurements)
	for i := range active {
		active[i] = true
	}

	var steps []GrossErrorStep
	var eliminated []EliminatedMeasurement
	var initialGT, finalGT GlobalTestResult
	var finalReconciled, finalMultipliers []float64
	finalDF := numConstraints

	for iter := 1; iter <= numConstraints+1; iter++ {
		df := numConstraints - len(eliminated)
		reconciled, multipliers, invKKT, err := solveActiveLagrange(measurements, absDeviations, constraints, active)
		if err != nil {
			return nil, fmt.Errorf("falha na solução de Lagrange na iteração %d: %w", iter, err)
		}

		contributions := make([]float64, numMeasurements)
		for i := 0; i < numMeasurements; i++ {
			if active[i] {
				z := (reconciled[i] - measurements[i]) / absDeviations[i]
				contributions[i] = z * z
			}
		}
		gt := GlobalTest(contributions, df, alpha)
		if iter == 1 {
			initialGT = gt
		}
		finalGT = gt
		finalReconciled = reconciled
		finalMultipliers = multipliers
		finalDF = df

		// Measurement Test: z_i = |r_i| / sqrt(sigma_i^2 - (KKT^-1)_{ii})
		mtStats := make([]float64, numMeasurements)
		for i := 0; i < numMeasurements; i++ {
			if !active[i] {
				continue
			}
			vr := absDeviations[i]*absDeviations[i] - invKKT.At(i, i)
			if vr > 1e-12*absDeviations[i]*absDeviations[i] {
				mtStats[i] = math.Abs(reconciled[i]-measurements[i]) / math.Sqrt(vr)
			}
		}

		// Nodal Test: z_k = |y_k| / sqrt((B V_active B^T)_{kk}) for nodes with all incident streams active.
		ntStats := make([]float64, numConstraints)
		maxNodalIdx := -1
		maxNodalStat := 0.0
		for k := 0; k < numConstraints; k++ {
			allActive := true
			yk := 0.0
			vyk := 0.0
			for i := 0; i < numMeasurements; i++ {
				bki := constraints.At(k, i)
				if bki != 0 {
					if !active[i] {
						allActive = false
						break
					}
					yk += bki * measurements[i]
					vyk += bki * bki * absDeviations[i] * absDeviations[i]
				}
			}
			if allActive && vyk > 0 {
				ntStats[k] = math.Abs(yk) / math.Sqrt(vyk)
				if ntStats[k] > maxNodalStat {
					maxNodalStat = ntStats[k]
					maxNodalIdx = k
				}
			}
		}

		step := GrossErrorStep{
			Iteration:        iter,
			ChiSquare:        gt.Statistic,
			DegreesOfFreedom: df,
			CriticalValue:    gt.CriticalValue,
			Consistent:       gt.StatisticalValidity,
			MeasurementStats: mtStats,
			NodalStats:       ntStats,
			MaxNodalIndex:    maxNodalIdx,
			MaxNodalStat:     maxNodalStat,
			EliminatedIndex:  -1,
		}

		if gt.StatisticalValidity || df <= 0 {
			steps = append(steps, step)
			break
		}

		// Select the active redundant measurement with the largest Measurement Test statistic
		// that can be eliminated without making the Lagrange system singular.
		candidate := -1
		candidateStat := 0.0
		tried := make([]bool, numMeasurements)
		for {
			bestIdx := -1
			bestStat := 0.0
			for i := 0; i < numMeasurements; i++ {
				if active[i] && !tried[i] && mtStats[i] > bestStat {
					bestStat = mtStats[i]
					bestIdx = i
				}
			}
			if bestIdx == -1 || bestStat == 0 {
				break
			}
			tried[bestIdx] = true
			active[bestIdx] = false
			if _, _, _, testErr := solveActiveLagrange(measurements, absDeviations, constraints, active); testErr == nil {
				candidate = bestIdx
				candidateStat = bestStat
				break
			}
			active[bestIdx] = true
		}

		if candidate == -1 {
			steps = append(steps, step)
			break
		}

		step.EliminatedIndex = candidate
		step.EliminatedStat = candidateStat
		steps = append(steps, step)
		eliminated = append(eliminated, EliminatedMeasurement{
			Index:               candidate,
			Iteration:           iter,
			MeasurementTestStat: candidateStat,
			MeasuredValue:       measurements[candidate],
		})
	}

	residuals := make([]float64, numMeasurements)
	for i := 0; i < numMeasurements; i++ {
		residuals[i] = finalReconciled[i] - measurements[i]
	}
	for idx := range eliminated {
		mIdx := eliminated[idx].Index
		eliminated[idx].EstimatedValue = finalReconciled[mIdx]
		eliminated[idx].EstimatedBias = measurements[mIdx] - finalReconciled[mIdx]
	}

	classifications := make([]ErrorClassification, numMeasurements)
	lastStep := steps[len(steps)-1]
	for i := 0; i < numMeasurements; i++ {
		if !active[i] {
			classifications[i] = ClassGrossError
		} else if lastStep.MeasurementStats[i] == 0 {
			classifications[i] = ClassNonRedundant
		} else {
			classifications[i] = ClassRandomError
		}
	}

	return &GrossErrorReport{
		FinalReconciliation: &ReconcileResult{
			ReconciledValues:    finalReconciled,
			Residuals:           residuals,
			LagrangeMultipliers: finalMultipliers,
			ChiSquare:           finalGT.Statistic,
			DegreesOfFreedom:    finalDF,
			GlobalTest:          finalGT,
		},
		Consistent:              finalGT.StatisticalValidity,
		Steps:                   steps,
		Eliminated:              eliminated,
		Classifications:         classifications,
		MeasurementTestCritical: mtCritical,
		NodalTestCritical:       ntCritical,
		InitialGlobalTest:       initialGT,
		FinalGlobalTest:         finalGT,
	}, nil
}
