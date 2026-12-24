package reconciliation

import (
	"errors"
	"fmt"
	"math"
)

// EfficiencyConfig defines the stream tag groups used to compute plant-wide
// industrial efficiency KPIs.
type EfficiencyConfig struct {
	FeedTags    []string `json:"feed_tags"`
	ProductTags []string `json:"product_tags"`
	SteamTags   []string `json:"steam_tags"`
	WaterTags   []string `json:"water_tags"`
}

// ShiftSnapshot holds reconciled or measured stream values for a single
// operating shift (e.g. Turno A, Turno B, Turno C).
type ShiftSnapshot struct {
	ShiftName string             `json:"shift_name"`
	Streams   map[string]float64 `json:"streams"`
}

// ShiftEfficiency holds the computed efficiency KPIs for a single shift.
type ShiftEfficiency struct {
	ShiftName          string  `json:"shift_name"`
	TotalFeed          float64 `json:"total_feed"`
	TotalProduct       float64 `json:"total_product"`
	TotalSteam         float64 `json:"total_steam"`
	TotalWater         float64 `json:"total_water"`
	IndustrialYieldPct float64 `json:"industrial_yield_pct"`
	SpecificSteamRatio float64 `json:"specific_steam_ratio"`
	SpecificWaterRatio float64 `json:"specific_water_ratio"`
}

// EfficiencyKPIs holds plant-wide efficiency KPIs along with per-shift
// comparison metrics.
type EfficiencyKPIs struct {
	TotalFeed          float64           `json:"total_feed"`
	TotalProduct       float64           `json:"total_product"`
	TotalSteam         float64           `json:"total_steam"`
	TotalWater         float64           `json:"total_water"`
	IndustrialYieldPct float64           `json:"industrial_yield_pct"`
	SpecificSteamRatio float64           `json:"specific_steam_ratio"`
	SpecificWaterRatio float64           `json:"specific_water_ratio"`
	ShiftComparison    []ShiftEfficiency `json:"shift_comparison"`
}

// ComputePlantEfficiency calculates industrial yield, specific steam ratio,
// specific water ratio, and optional per-shift comparisons from stream values.
func ComputePlantEfficiency(streams map[string]float64, cfg EfficiencyConfig, shifts []ShiftSnapshot) (*EfficiencyKPIs, error) {
	if len(streams) == 0 {
		return nil, errors.New("streams map cannot be empty")
	}
	if len(cfg.FeedTags) == 0 {
		return nil, errors.New("feed_tags cannot be empty")
	}
	if len(cfg.ProductTags) == 0 {
		return nil, errors.New("product_tags cannot be empty")
	}

	plant, err := computeEfficiencyMetrics("plant", streams, cfg)
	if err != nil {
		return nil, err
	}

	shiftComparison := make([]ShiftEfficiency, 0, len(shifts))
	for i, shift := range shifts {
		if shift.ShiftName == "" {
			return nil, fmt.Errorf("shift at index %d has an empty shift_name", i)
		}
		if len(shift.Streams) == 0 {
			return nil, fmt.Errorf("shift %q has an empty streams map", shift.ShiftName)
		}
		metrics, err := computeEfficiencyMetrics(shift.ShiftName, shift.Streams, cfg)
		if err != nil {
			return nil, fmt.Errorf("shift %q: %w", shift.ShiftName, err)
		}
		shiftComparison = append(shiftComparison, metrics)
	}

	return &EfficiencyKPIs{
		TotalFeed:          plant.TotalFeed,
		TotalProduct:       plant.TotalProduct,
		TotalSteam:         plant.TotalSteam,
		TotalWater:         plant.TotalWater,
		IndustrialYieldPct: plant.IndustrialYieldPct,
		SpecificSteamRatio: plant.SpecificSteamRatio,
		SpecificWaterRatio: plant.SpecificWaterRatio,
		ShiftComparison:    shiftComparison,
	}, nil
}

func computeEfficiencyMetrics(scope string, streams map[string]float64, cfg EfficiencyConfig) (ShiftEfficiency, error) {
	totalFeed, err := sumTags(scope, "feed", streams, cfg.FeedTags)
	if err != nil {
		return ShiftEfficiency{}, err
	}
	totalProduct, err := sumTags(scope, "product", streams, cfg.ProductTags)
	if err != nil {
		return ShiftEfficiency{}, err
	}
	totalSteam, err := sumTags(scope, "steam", streams, cfg.SteamTags)
	if err != nil {
		return ShiftEfficiency{}, err
	}
	totalWater, err := sumTags(scope, "water", streams, cfg.WaterTags)
	if err != nil {
		return ShiftEfficiency{}, err
	}

	if totalFeed <= 0 {
		return ShiftEfficiency{}, fmt.Errorf("%s total feed must be greater than zero (got %g)", scope, totalFeed)
	}

	yieldPct := (totalProduct / totalFeed) * 100.0

	var specificSteam float64
	var specificWater float64
	if totalProduct > 0 {
		specificSteam = totalSteam / totalProduct
		specificWater = totalWater / totalProduct
	}

	return ShiftEfficiency{
		ShiftName:          scope,
		TotalFeed:          totalFeed,
		TotalProduct:       totalProduct,
		TotalSteam:         totalSteam,
		TotalWater:         totalWater,
		IndustrialYieldPct: yieldPct,
		SpecificSteamRatio: specificSteam,
		SpecificWaterRatio: specificWater,
	}, nil
}

func sumTags(scope, group string, streams map[string]float64, tags []string) (float64, error) {
	var total float64
	for _, tag := range tags {
		val, ok := streams[tag]
		if !ok {
			continue
		}
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return 0, fmt.Errorf("%s %s tag %q has non-finite value", scope, group, tag)
		}
		if val < 0 {
			return 0, fmt.Errorf("%s %s tag %q cannot be negative (got %g)", scope, group, tag, val)
		}
		total += val
	}
	return total, nil
}
