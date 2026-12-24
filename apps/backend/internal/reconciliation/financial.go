package reconciliation

import (
	"errors"
	"fmt"
	"math"
)

const defaultHoursPerMonth = 720.0

// StreamCostInput defines the economic classification and unit price of a process stream.
type StreamCostInput struct {
	Tag       string  `json:"tag"`
	UnitPrice float64 `json:"unitPrice"`
	IsProduct bool    `json:"isProduct"`
	IsUtility bool    `json:"isUtility"`
	IsFeed    bool    `json:"isFeed"`
}

// StreamFinancialImpact captures the measured-vs-reconciled financial deviation for a single stream.
type StreamFinancialImpact struct {
	Tag               string  `json:"tag"`
	Measured          float64 `json:"measured"`
	Reconciled        float64 `json:"reconciled"`
	Delta             float64 `json:"delta"`
	DeltaCostPerHour  float64 `json:"deltaCostPerHour"`
	DeltaCostPerMonth float64 `json:"deltaCostPerMonth"`
	IsOutlier         bool    `json:"isOutlier"`
}

// FinancialImpactReport summarizes plant-wide financial exposure from reconciliation discrepancies.
type FinancialImpactReport struct {
	UnexplainedLossPerHour  float64                 `json:"unexplainedLossPerHour"`
	UnexplainedLossPerMonth float64                 `json:"unexplainedLossPerMonth"`
	OutlierRiskPerMonth     float64                 `json:"outlierRiskPerMonth"`
	TotalProductValuePerHour float64                `json:"totalProductValuePerHour"`
	TopRiskTag              string                  `json:"topRiskTag"`
	Streams                 []StreamFinancialImpact `json:"streams"`
}

// ComputeFinancialImpact calculates hourly and monthly financial impacts from measured and reconciled flows.
// If hoursPerMonth is <= 0, it defaults to 720 hours/month.
func ComputeFinancialImpact(
	streams []StreamCostInput,
	measured, reconciled []float64,
	outlierIdx int,
	hoursPerMonth float64,
) (*FinancialImpactReport, error) {
	if len(streams) == 0 {
		return nil, errors.New("at least one stream is required")
	}
	if len(measured) != len(streams) || len(reconciled) != len(streams) {
		return nil, fmt.Errorf(
			"streams (%d), measured (%d), and reconciled (%d) slices must have equal length",
			len(streams), len(measured), len(reconciled),
		)
	}
	if math.IsNaN(hoursPerMonth) || math.IsInf(hoursPerMonth, 0) {
		return nil, errors.New("hoursPerMonth must be a finite number")
	}
	if hoursPerMonth <= 0 {
		hoursPerMonth = defaultHoursPerMonth
	}

	report := &FinancialImpactReport{
		Streams: make([]StreamFinancialImpact, len(streams)),
	}

	maxRiskPerHour := 0.0

	for i, s := range streams {
		if s.Tag == "" {
			return nil, fmt.Errorf("stream at index %d has an empty tag", i)
		}
		if math.IsNaN(s.UnitPrice) || math.IsInf(s.UnitPrice, 0) || s.UnitPrice < 0 {
			return nil, fmt.Errorf("stream %q has invalid unit price %v", s.Tag, s.UnitPrice)
		}
		if math.IsNaN(measured[i]) || math.IsInf(measured[i], 0) {
			return nil, fmt.Errorf("stream %q has invalid measured value %v", s.Tag, measured[i])
		}
		if math.IsNaN(reconciled[i]) || math.IsInf(reconciled[i], 0) {
			return nil, fmt.Errorf("stream %q has invalid reconciled value %v", s.Tag, reconciled[i])
		}

		delta := measured[i] - reconciled[i]
		deltaCostPerHour := math.Abs(delta) * s.UnitPrice
		deltaCostPerMonth := deltaCostPerHour * hoursPerMonth
		isOutlier := outlierIdx >= 0 && i == outlierIdx

		report.Streams[i] = StreamFinancialImpact{
			Tag:               s.Tag,
			Measured:          measured[i],
			Reconciled:        reconciled[i],
			Delta:             delta,
			DeltaCostPerHour:  deltaCostPerHour,
			DeltaCostPerMonth: deltaCostPerMonth,
			IsOutlier:         isOutlier,
		}

		report.UnexplainedLossPerHour += deltaCostPerHour

		if s.IsProduct {
			report.TotalProductValuePerHour += reconciled[i] * s.UnitPrice
		}
		if isOutlier {
			report.OutlierRiskPerMonth = deltaCostPerMonth
		}
		if deltaCostPerHour > maxRiskPerHour {
			maxRiskPerHour = deltaCostPerHour
			report.TopRiskTag = s.Tag
		}
	}

	report.UnexplainedLossPerMonth = report.UnexplainedLossPerHour * hoursPerMonth

	return report, nil
}
