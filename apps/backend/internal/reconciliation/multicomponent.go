package reconciliation

import (
	"errors"
	"fmt"
	"math"

	"gonum.org/v1/gonum/mat"
)

// StreamMeasurement holds measured flow, composition, and enthalpy for a single process stream.
type StreamMeasurement struct {
	Name                  string
	MassFlow              float64
	MassFlowTolerance     float64
	Compositions          []float64
	CompositionTolerances []float64
	Enthalpy              float64
	EnthalpyTolerance     float64
}

// HeatDutyMeasurement holds a measured heat duty (e.g., heater/cooler Q_k) at a process node.
// Positive Q_k represents heat added to node k: sum_j A[k,j]*M_j*h_j + Q_k = 0.
type HeatDutyMeasurement struct {
	NodeIndex int
	HeatDuty  float64
	Tolerance float64
}

// MulticomponentProblem defines a steady-state mass, multicomponent, and optional energy
// balance reconciliation problem over a process incidence matrix.
type MulticomponentProblem struct {
	IncidenceMatrix     *mat.Dense
	Streams             []StreamMeasurement
	Components          []string
	EnableEnergyBalance bool
	HeatDuties          []HeatDutyMeasurement
	Alpha               float64
	MaxIterations       int
	ConvergenceTol      float64
}

// ReconciledStream holds the reconciled values for a single process stream.
type ReconciledStream struct {
	Name         string
	MassFlow     float64
	Compositions []float64
	Enthalpy     float64
}

// MulticomponentResult contains reconciled stream/duty values, balance residuals, and
// global chi-square test statistics.
type MulticomponentResult struct {
	Streams                   []ReconciledStream
	HeatDuties                []float64
	MassBalanceResiduals      []float64
	ComponentBalanceResiduals [][]float64
	EnergyBalanceResiduals    []float64
	CompositionSumResiduals   []float64
	LagrangeMultipliers       []float64
	ChiSquare                 float64
	DegreesOfFreedom          int
	GlobalTest                GlobalTestResult
	Iterations                int
	Converged                 bool
}

func absDeviation(val, relTol float64) float64 {
	if val == 0 {
		return relTol
	}
	return math.Abs(val) * relTol
}

func validateMulticomponentProblem(p MulticomponentProblem) (int, error) {
	if _, err := ValidateConstraints(p.IncidenceMatrix); err != nil {
		return 0, err
	}
	numNodes, numStreams := p.IncidenceMatrix.Dims()
	if len(p.Streams) == 0 {
		return 0, errors.New("streams slice cannot be empty")
	}
	if len(p.Streams) != numStreams {
		return 0, fmt.Errorf("dimension mismatch: incidence matrix has %d columns, got %d streams", numStreams, len(p.Streams))
	}

	numComp := len(p.Components)
	if numComp == 0 {
		numComp = len(p.Streams[0].Compositions)
	}

	for j, s := range p.Streams {
		if math.IsNaN(s.MassFlow) || math.IsInf(s.MassFlow, 0) {
			return 0, fmt.Errorf("stream %d mass flow is not finite", j)
		}
		if math.IsNaN(s.MassFlowTolerance) || math.IsInf(s.MassFlowTolerance, 0) || s.MassFlowTolerance <= 0 {
			return 0, fmt.Errorf("stream %d mass flow tolerance must be finite and positive", j)
		}
		if absDeviation(s.MassFlow, s.MassFlowTolerance) == 0 {
			return 0, fmt.Errorf("stream %d has zero absolute mass flow deviation", j)
		}
		if len(s.Compositions) != numComp {
			return 0, fmt.Errorf("stream %d has %d compositions, expected %d", j, len(s.Compositions), numComp)
		}
		if len(s.CompositionTolerances) != numComp {
			return 0, fmt.Errorf("stream %d has %d composition tolerances, expected %d", j, len(s.CompositionTolerances), numComp)
		}
		for c := 0; c < numComp; c++ {
			w := s.Compositions[c]
			wt := s.CompositionTolerances[c]
			if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || w > 1 {
				return 0, fmt.Errorf("stream %d component %d mass fraction (%v) must be in [0, 1]", j, c, w)
			}
			if math.IsNaN(wt) || math.IsInf(wt, 0) || wt <= 0 {
				return 0, fmt.Errorf("stream %d component %d tolerance must be finite and positive", j, c)
			}
		}
		if p.EnableEnergyBalance {
			if math.IsNaN(s.Enthalpy) || math.IsInf(s.Enthalpy, 0) {
				return 0, fmt.Errorf("stream %d enthalpy is not finite", j)
			}
			if math.IsNaN(s.EnthalpyTolerance) || math.IsInf(s.EnthalpyTolerance, 0) || s.EnthalpyTolerance <= 0 {
				return 0, fmt.Errorf("stream %d enthalpy tolerance must be finite and positive", j)
			}
		}
	}

	seenNodes := make(map[int]bool, len(p.HeatDuties))
	for d, hd := range p.HeatDuties {
		if hd.NodeIndex < 0 || hd.NodeIndex >= numNodes {
			return 0, fmt.Errorf("heat duty %d node index %d out of range [0, %d)", d, hd.NodeIndex, numNodes)
		}
		if seenNodes[hd.NodeIndex] {
			return 0, fmt.Errorf("duplicate heat duty measurement for node %d", hd.NodeIndex)
		}
		seenNodes[hd.NodeIndex] = true
		if math.IsNaN(hd.HeatDuty) || math.IsInf(hd.HeatDuty, 0) {
			return 0, fmt.Errorf("heat duty %d value is not finite", d)
		}
		if math.IsNaN(hd.Tolerance) || math.IsInf(hd.Tolerance, 0) || hd.Tolerance <= 0 {
			return 0, fmt.Errorf("heat duty %d tolerance must be finite and positive", d)
		}
	}

	return numComp, nil
}

// ReconcileMulticomponent reconciles coupled mass, multicomponent, and optional energy
// balances using successive linearization (Gauss-Newton / SQP Lagrange multipliers).
//
// When components are present (numComp > 0), the system enforces all component mass
// balances sum_j A[k,j]*M_j*w_{j,c} = 0 and composition normalizations sum_c w_{j,c} = 1
// (which together imply total mass conservation without introducing redundant rank-deficient
// total-mass rows). When numComp == 0, total mass balance sum_j A[k,j]*M_j = 0 is enforced.
func ReconcileMulticomponent(problem MulticomponentProblem) (*MulticomponentResult, error) {
	numComp, err := validateMulticomponentProblem(problem)
	if err != nil {
		return nil, err
	}

	numNodes, numStreams := problem.IncidenceMatrix.Dims()
	alpha := problem.Alpha
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}
	maxIter := problem.MaxIterations
	if maxIter <= 0 {
		maxIter = 50
	}
	convTol := problem.ConvergenceTol
	if convTol <= 0 {
		convTol = 1e-8
	}

	// Variable layout:
	// [0 .. numStreams-1]: M_j
	// [numStreams .. numStreams + numStreams*numComp - 1]: w_{j,c}
	// [.. + numStreams]: h_j (if EnableEnergyBalance)
	// [.. + len(HeatDuties)]: Q_d (if EnableEnergyBalance)
	compOffset := numStreams
	enthOffset := compOffset + numStreams*numComp
	dutyOffset := enthOffset
	if problem.EnableEnergyBalance {
		dutyOffset += numStreams
	}
	numDuties := 0
	if problem.EnableEnergyBalance {
		numDuties = len(problem.HeatDuties)
	}
	numVars := dutyOffset + numDuties

	nodeDutyIdx := make(map[int]int, numDuties)
	for d, hd := range problem.HeatDuties {
		nodeDutyIdx[hd.NodeIndex] = d
	}

	meas := make([]float64, numVars)
	sigmas := make([]float64, numVars)
	weights := make([]float64, numVars)

	for j, s := range problem.Streams {
		meas[j] = s.MassFlow
		sigmas[j] = absDeviation(s.MassFlow, s.MassFlowTolerance)
		for c := 0; c < numComp; c++ {
			idx := compOffset + j*numComp + c
			meas[idx] = s.Compositions[c]
			sigmas[idx] = absDeviation(s.Compositions[c], s.CompositionTolerances[c])
		}
		if problem.EnableEnergyBalance {
			idx := enthOffset + j
			meas[idx] = s.Enthalpy
			sigmas[idx] = absDeviation(s.Enthalpy, s.EnthalpyTolerance)
		}
	}
	if problem.EnableEnergyBalance {
		for d, hd := range problem.HeatDuties {
			idx := dutyOffset + d
			meas[idx] = hd.HeatDuty
			sigmas[idx] = absDeviation(hd.HeatDuty, hd.Tolerance)
		}
	}
	for i := 0; i < numVars; i++ {
		weights[i] = 1.0 / (sigmas[i] * sigmas[i])
	}

	// Constraint count:
	// - If numComp == 0: numNodes total mass balances
	// - If numComp > 0: numNodes*numComp component balances + numStreams composition sums
	// - If EnableEnergyBalance: + numNodes energy balances
	numBalanceRows := numNodes
	if numComp > 0 {
		numBalanceRows = numNodes*numComp + numStreams
	}
	numConstraints := numBalanceRows
	if problem.EnableEnergyBalance {
		numConstraints += numNodes
	}

	evaluate := func(x []float64) ([]float64, *mat.Dense) {
		f := make([]float64, numConstraints)
		J := mat.NewDense(numConstraints, numVars, nil)
		row := 0

		if numComp == 0 {
			for k := 0; k < numNodes; k++ {
				sum := 0.0
				for j := 0; j < numStreams; j++ {
					a := problem.IncidenceMatrix.At(k, j)
					if a != 0 {
						sum += a * x[j]
						J.Set(row, j, a)
					}
				}
				f[row] = sum
				row++
			}
		} else {
			for k := 0; k < numNodes; k++ {
				for c := 0; c < numComp; c++ {
					sum := 0.0
					for j := 0; j < numStreams; j++ {
						a := problem.IncidenceMatrix.At(k, j)
						if a != 0 {
							mj := x[j]
							wjc := x[compOffset+j*numComp+c]
							sum += a * mj * wjc
							J.Set(row, j, a*wjc)
							J.Set(row, compOffset+j*numComp+c, a*mj)
						}
					}
					f[row] = sum
					row++
				}
			}
			for j := 0; j < numStreams; j++ {
				sum := 0.0
				for c := 0; c < numComp; c++ {
					idx := compOffset + j*numComp + c
					sum += x[idx]
					J.Set(row, idx, 1.0)
				}
				f[row] = sum - 1.0
				row++
			}
		}

		if problem.EnableEnergyBalance {
			for k := 0; k < numNodes; k++ {
				sum := 0.0
				for j := 0; j < numStreams; j++ {
					a := problem.IncidenceMatrix.At(k, j)
					if a != 0 {
						mj := x[j]
						hj := x[enthOffset+j]
						sum += a * mj * hj
						J.Set(row, j, a*hj)
						J.Set(row, enthOffset+j, a*mj)
					}
				}
				if d, ok := nodeDutyIdx[k]; ok {
					sum += x[dutyOffset+d]
					J.Set(row, dutyOffset+d, 1.0)
				}
				f[row] = sum
				row++
			}
		}

		return f, J
	}

	x := append([]float64(nil), meas...)
	var multipliers []float64
	converged := false
	iterations := 0
	totalDim := numVars + numConstraints
	weightsMatrix := mat.NewDiagDense(numVars, weights)

	for iter := 0; iter < maxIter; iter++ {
		iterations = iter + 1
		f, J := evaluate(x)

		kkt := mat.NewDense(totalDim, totalDim, nil)
		kkt.Slice(0, numVars, 0, numVars).(*mat.Dense).Copy(weightsMatrix)
		kkt.Slice(0, numVars, numVars, totalDim).(*mat.Dense).Copy(J.T())
		kkt.Slice(numVars, totalDim, 0, numVars).(*mat.Dense).Copy(J)

		rhs := make([]float64, totalDim)
		for i := 0; i < numVars; i++ {
			rhs[i] = weights[i] * meas[i]
		}
		xVec := mat.NewVecDense(numVars, x)
		var jx mat.VecDense
		jx.MulVec(J, xVec)
		for r := 0; r < numConstraints; r++ {
			rhs[numVars+r] = jx.AtVec(r) - f[r]
		}

		var lu mat.LU
		lu.Factorize(kkt)
		var sol mat.VecDense
		if err := lu.SolveVecTo(&sol, false, mat.NewVecDense(totalDim, rhs)); err != nil {
			return nil, fmt.Errorf("singular KKT matrix at iteration %d: %w", iterations, err)
		}

		xNext := make([]float64, numVars)
		maxStep := 0.0
		for i := 0; i < numVars; i++ {
			xNext[i] = sol.AtVec(i)
			if diff := math.Abs(xNext[i] - x[i]); diff > maxStep {
				maxStep = diff
			}
		}
		multipliers = make([]float64, numConstraints)
		for r := 0; r < numConstraints; r++ {
			multipliers[r] = sol.AtVec(numVars + r)
		}

		x = xNext
		fNext, _ := evaluate(x)
		maxRes := 0.0
		for _, v := range fNext {
			if a := math.Abs(v); a > maxRes {
				maxRes = a
			}
		}
		if maxStep <= convTol && maxRes <= convTol {
			converged = true
			break
		}
	}

	contributions := make([]float64, numVars)
	for i := 0; i < numVars; i++ {
		z := (x[i] - meas[i]) / sigmas[i]
		contributions[i] = z * z
	}
	globalTest := GlobalTest(contributions, numConstraints, alpha)

	streamsOut := make([]ReconciledStream, numStreams)
	compSumRes := make([]float64, numStreams)
	for j, s := range problem.Streams {
		rs := ReconciledStream{
			Name:     s.Name,
			MassFlow: x[j],
		}
		if numComp > 0 {
			rs.Compositions = make([]float64, numComp)
			sumW := 0.0
			for c := 0; c < numComp; c++ {
				w := x[compOffset+j*numComp+c]
				rs.Compositions[c] = w
				sumW += w
			}
			compSumRes[j] = sumW - 1.0
		}
		if problem.EnableEnergyBalance {
			rs.Enthalpy = x[enthOffset+j]
		}
		streamsOut[j] = rs
	}

	dutiesOut := make([]float64, numDuties)
	for d := 0; d < numDuties; d++ {
		dutiesOut[d] = x[dutyOffset+d]
	}

	massRes := make([]float64, numNodes)
	compRes := make([][]float64, numNodes)
	energyRes := make([]float64, numNodes)
	for k := 0; k < numNodes; k++ {
		mSum := 0.0
		for j := 0; j < numStreams; j++ {
			mSum += problem.IncidenceMatrix.At(k, j) * streamsOut[j].MassFlow
		}
		massRes[k] = mSum

		if numComp > 0 {
			compRes[k] = make([]float64, numComp)
			for c := 0; c < numComp; c++ {
				cSum := 0.0
				for j := 0; j < numStreams; j++ {
					cSum += problem.IncidenceMatrix.At(k, j) * streamsOut[j].MassFlow * streamsOut[j].Compositions[c]
				}
				compRes[k][c] = cSum
			}
		}

		if problem.EnableEnergyBalance {
			eSum := 0.0
			for j := 0; j < numStreams; j++ {
				eSum += problem.IncidenceMatrix.At(k, j) * streamsOut[j].MassFlow * streamsOut[j].Enthalpy
			}
			if d, ok := nodeDutyIdx[k]; ok {
				eSum += dutiesOut[d]
			}
			energyRes[k] = eSum
		}
	}

	return &MulticomponentResult{
		Streams:                   streamsOut,
		HeatDuties:                dutiesOut,
		MassBalanceResiduals:      massRes,
		ComponentBalanceResiduals: compRes,
		EnergyBalanceResiduals:    energyRes,
		CompositionSumResiduals:   compSumRes,
		LagrangeMultipliers:       multipliers,
		ChiSquare:                 globalTest.Statistic,
		DegreesOfFreedom:          numConstraints,
		GlobalTest:                globalTest,
		Iterations:                iterations,
		Converged:                 converged,
	}, nil
}
