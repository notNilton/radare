package reconciliation

import (
	"math"
	"testing"
)

func TestComputePlantEfficiency_EthanolPlantAndShifts(t *testing.T) {
	cfg := EfficiencyConfig{
		FeedTags:    []string{"FT-101"}, // Cana / Mosto feed (t/h)
		ProductTags: []string{"FT-304"}, // Etanol hidratado product (t/h)
		SteamTags:   []string{"FT-401"}, // Vapor de aquecimento (t/h)
		WaterTags:   []string{"FT-501"}, // Água industrial (t/h)
	}

	streams := map[string]float64{
		"FT-101": 500.0,
		"FT-304": 42.5,
		"FT-401": 106.25,
		"FT-501": 170.0,
	}

	shifts := []ShiftSnapshot{
		{
			ShiftName: "Turno A",
			Streams: map[string]float64{
				"FT-101": 500.0,
				"FT-304": 44.0,
				"FT-401": 101.2,
				"FT-501": 162.8,
			},
		},
		{
			ShiftName: "Turno B",
			Streams: map[string]float64{
				"FT-101": 500.0,
				"FT-304": 42.5,
				"FT-401": 106.25,
				"FT-501": 170.0,
			},
		},
		{
			ShiftName: "Turno C",
			Streams: map[string]float64{
				"FT-101": 500.0,
				"FT-304": 41.0,
				"FT-401": 110.7,
				"FT-501": 176.3,
			},
		},
	}

	kpis, err := ComputePlantEfficiency(streams, cfg, shifts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertNear(t, "TotalFeed", kpis.TotalFeed, 500.0, 1e-6)
	assertNear(t, "TotalProduct", kpis.TotalProduct, 42.5, 1e-6)
	assertNear(t, "TotalSteam", kpis.TotalSteam, 106.25, 1e-6)
	assertNear(t, "TotalWater", kpis.TotalWater, 170.0, 1e-6)

	// FT-304 / FT-101 * 100 = 42.5 / 500 * 100 = 8.5%
	assertNear(t, "IndustrialYieldPct", kpis.IndustrialYieldPct, 8.5, 1e-6)
	// FT-401 / FT-304 = 106.25 / 42.5 = 2.5
	assertNear(t, "SpecificSteamRatio", kpis.SpecificSteamRatio, 2.5, 1e-6)
	// FT-501 / FT-304 = 170.0 / 42.5 = 4.0
	assertNear(t, "SpecificWaterRatio", kpis.SpecificWaterRatio, 4.0, 1e-6)

	if len(kpis.ShiftComparison) != 3 {
		t.Fatalf("expected 3 shifts, got %d", len(kpis.ShiftComparison))
	}

	// Turno A: 44/500*100 = 8.8%, steam = 101.2/44 = 2.3, water = 162.8/44 = 3.7
	turnoA := kpis.ShiftComparison[0]
	if turnoA.ShiftName != "Turno A" {
		t.Errorf("expected Turno A, got %q", turnoA.ShiftName)
	}
	assertNear(t, "Turno A Yield", turnoA.IndustrialYieldPct, 8.8, 1e-6)
	assertNear(t, "Turno A Steam", turnoA.SpecificSteamRatio, 2.3, 1e-6)
	assertNear(t, "Turno A Water", turnoA.SpecificWaterRatio, 3.7, 1e-6)

	// Turno B: 42.5/500*100 = 8.5%, steam = 2.5, water = 4.0
	turnoB := kpis.ShiftComparison[1]
	if turnoB.ShiftName != "Turno B" {
		t.Errorf("expected Turno B, got %q", turnoB.ShiftName)
	}
	assertNear(t, "Turno B Yield", turnoB.IndustrialYieldPct, 8.5, 1e-6)
	assertNear(t, "Turno B Steam", turnoB.SpecificSteamRatio, 2.5, 1e-6)
	assertNear(t, "Turno B Water", turnoB.SpecificWaterRatio, 4.0, 1e-6)

	// Turno C: 41/500*100 = 8.2%, steam = 110.7/41 = 2.7, water = 176.3/41 = 4.3
	turnoC := kpis.ShiftComparison[2]
	if turnoC.ShiftName != "Turno C" {
		t.Errorf("expected Turno C, got %q", turnoC.ShiftName)
	}
	assertNear(t, "Turno C Yield", turnoC.IndustrialYieldPct, 8.2, 1e-6)
	assertNear(t, "Turno C Steam", turnoC.SpecificSteamRatio, 2.7, 1e-6)
	assertNear(t, "Turno C Water", turnoC.SpecificWaterRatio, 4.3, 1e-6)
}

func TestComputePlantEfficiency_ZeroProductAndErrors(t *testing.T) {
	cfg := EfficiencyConfig{
		FeedTags:    []string{"FT-101"},
		ProductTags: []string{"FT-304"},
		SteamTags:   []string{"FT-401"},
		WaterTags:   []string{"FT-501"},
	}

	// Zero product should yield 0% and 0 ratios without dividing by zero.
	kpis, err := ComputePlantEfficiency(map[string]float64{
		"FT-101": 400.0,
		"FT-304": 0.0,
		"FT-401": 50.0,
		"FT-501": 80.0,
	}, cfg, nil)
	if err != nil {
		t.Fatalf("unexpected error for zero product: %v", err)
	}
	assertNear(t, "ZeroProduct Yield", kpis.IndustrialYieldPct, 0.0, 1e-9)
	assertNear(t, "ZeroProduct SteamRatio", kpis.SpecificSteamRatio, 0.0, 1e-9)
	assertNear(t, "ZeroProduct WaterRatio", kpis.SpecificWaterRatio, 0.0, 1e-9)

	// Empty streams should fail.
	if _, err := ComputePlantEfficiency(nil, cfg, nil); err == nil {
		t.Error("expected error for empty streams")
	}

	// Zero feed should fail.
	if _, err := ComputePlantEfficiency(map[string]float64{"FT-101": 0.0, "FT-304": 10.0}, cfg, nil); err == nil {
		t.Error("expected error for zero feed")
	}

	// NaN should fail.
	if _, err := ComputePlantEfficiency(map[string]float64{"FT-101": math.NaN(), "FT-304": 10.0}, cfg, nil); err == nil {
		t.Error("expected error for NaN stream value")
	}

	// Empty shift name should fail.
	if _, err := ComputePlantEfficiency(
		map[string]float64{"FT-101": 100.0, "FT-304": 8.0},
		cfg,
		[]ShiftSnapshot{{ShiftName: "", Streams: map[string]float64{"FT-101": 100.0, "FT-304": 8.0}}},
	); err == nil {
		t.Error("expected error for empty shift name")
	}
}

func assertNear(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %v, want %v (tol %v)", name, got, want, tol)
	}
}
