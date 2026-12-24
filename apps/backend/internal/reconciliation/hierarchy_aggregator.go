package reconciliation

import (
	"errors"
	"fmt"
	"math"

	"gonum.org/v1/gonum/mat"
)

// AreaModel represents a single plant area's reconciliation sub-model.
type AreaModel struct {
	AreaCode     string
	StreamTags   []string
	Measurements []float64
	Tolerances   []float64
	Constraints  *mat.Dense
}

// GlobalHierarchyResult holds the unified plant-wide reconciliation result
// along with per-area reconciled tag values and shared boundary stream tags.
type GlobalHierarchyResult struct {
	GlobalResult       *ReconcileResult
	AreaResults        map[string]map[string]float64
	SharedBoundaryTags []string
}

// ReconcileHierarchy merges multiple connected plant areas into a single global
// constraint matrix B, runs Reconcile, and maps reconciled values back per area.
func ReconcileHierarchy(areas []AreaModel, alpha float64) (*GlobalHierarchyResult, error) {
	if len(areas) == 0 {
		return nil, errors.New("at least one area model is required")
	}

	seenAreas := make(map[string]struct{}, len(areas))
	tagToGlobalIdx := make(map[string]int)
	tagAreaCount := make(map[string]int)

	var globalTags []string
	var globalMeasurements []float64
	var globalTolerances []float64
	totalConstraintRows := 0

	for i, area := range areas {
		if area.AreaCode == "" {
			return nil, fmt.Errorf("area at index %d has an empty AreaCode", i)
		}
		if _, exists := seenAreas[area.AreaCode]; exists {
			return nil, fmt.Errorf("duplicate AreaCode %q", area.AreaCode)
		}
		seenAreas[area.AreaCode] = struct{}{}

		nStreams := len(area.StreamTags)
		if nStreams == 0 {
			return nil, fmt.Errorf("area %q has no stream tags", area.AreaCode)
		}
		if len(area.Measurements) != nStreams {
			return nil, fmt.Errorf("area %q: measurements (%d) and stream tags (%d) length mismatch", area.AreaCode, len(area.Measurements), nStreams)
		}
		if len(area.Tolerances) != nStreams {
			return nil, fmt.Errorf("area %q: tolerances (%d) and stream tags (%d) length mismatch", area.AreaCode, len(area.Tolerances), nStreams)
		}
		if area.Constraints == nil {
			return nil, fmt.Errorf("area %q: constraints matrix cannot be nil", area.AreaCode)
		}
		cRows, cCols := area.Constraints.Dims()
		if cRows == 0 || cCols != nStreams {
			return nil, fmt.Errorf("area %q: constraints dimensions (%dx%d) incompatible with %d streams", area.AreaCode, cRows, cCols, nStreams)
		}
		totalConstraintRows += cRows

		areaLocalTags := make(map[string]struct{}, nStreams)
		for j, tag := range area.StreamTags {
			if tag == "" {
				return nil, fmt.Errorf("area %q contains an empty stream tag at index %d", area.AreaCode, j)
			}
			if _, dup := areaLocalTags[tag]; dup {
				return nil, fmt.Errorf("area %q contains duplicate stream tag %q", area.AreaCode, tag)
			}
			areaLocalTags[tag] = struct{}{}

			tagAreaCount[tag]++
			if _, exists := tagToGlobalIdx[tag]; !exists {
				tagToGlobalIdx[tag] = len(globalTags)
				globalTags = append(globalTags, tag)
				globalMeasurements = append(globalMeasurements, area.Measurements[j])
				globalTolerances = append(globalTolerances, area.Tolerances[j])
			}
		}
	}

	var sharedBoundaryTags []string
	for _, tag := range globalTags {
		if tagAreaCount[tag] > 1 {
			sharedBoundaryTags = append(sharedBoundaryTags, tag)
		}
	}

	globalB := mat.NewDense(totalConstraintRows, len(globalTags), nil)
	rowOffset := 0
	for _, area := range areas {
		cRows, cCols := area.Constraints.Dims()
		for r := 0; r < cRows; r++ {
			for c := 0; c < cCols; c++ {
				gCol := tagToGlobalIdx[area.StreamTags[c]]
				globalB.Set(rowOffset+r, gCol, area.Constraints.At(r, c))
			}
		}
		rowOffset += cRows
	}

	globalResult, err := Reconcile(globalMeasurements, globalTolerances, globalB)
	if err != nil {
		return nil, fmt.Errorf("global hierarchy reconciliation failed: %w", err)
	}

	if alpha > 0 && alpha < 1 {
		contributions := make([]float64, len(globalMeasurements))
		for i := range globalMeasurements {
			sigma := math.Abs(globalMeasurements[i]) * globalTolerances[i]
			standardized := globalResult.Residuals[i] / sigma
			contributions[i] = standardized * standardized
		}
		globalResult.GlobalTest = GlobalTest(contributions, globalResult.DegreesOfFreedom, alpha)
	}

	areaResults := make(map[string]map[string]float64, len(areas))
	for _, area := range areas {
		tagMap := make(map[string]float64, len(area.StreamTags))
		for _, tag := range area.StreamTags {
			tagMap[tag] = globalResult.ReconciledValues[tagToGlobalIdx[tag]]
		}
		areaResults[area.AreaCode] = tagMap
	}

	return &GlobalHierarchyResult{
		GlobalResult:       globalResult,
		AreaResults:        areaResults,
		SharedBoundaryTags: sharedBoundaryTags,
	}, nil
}
