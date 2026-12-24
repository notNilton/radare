package reconciliation

import (
	"math"
	"testing"
)

func TestThermoWaterDensityAndEnthalpy(t *testing.T) {
	r20 := RawStreamReading{
		Tag:               "FT-101",
		Fluid:             FluidWater,
		VolumetricFlowM3H: 100.0,
		TempC:             20.0,
	}
	rho20, err := EstimateDensityKgM3(r20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(rho20-998.2) > 0.2 {
		t.Fatalf("expected water density ~998.2 kg/m3 at 20C, got %.4f", rho20)
	}

	r80 := RawStreamReading{
		Tag:   "FT-102",
		Fluid: FluidWater,
		TempC: 80.0,
	}
	rho80, err := EstimateDensityKgM3(r80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(rho80-971.8) > 0.5 {
		t.Fatalf("expected water density ~971.8 kg/m3 at 80C, got %.4f", rho80)
	}

	h80, err := EstimateEnthalpyKJkg(r80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(h80-4.184*80.0) > 1e-6 {
		t.Fatalf("expected water enthalpy %.4f kJ/kg, got %.4f", 4.184*80.0, h80)
	}
}

func TestThermoSteamEnthalpy(t *testing.T) {
	satSteam := RawStreamReading{
		Tag:         "ST-201",
		Fluid:       FluidSteam,
		PressureBar: 10.0,
		TempC:       180.0,
	}
	hSat, err := EstimateEnthalpyKJkg(satSteam)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hSat < 2750 || hSat > 2860 {
		t.Fatalf("expected saturated steam enthalpy at 10 bar in [2750, 2860] kJ/kg, got %.2f", hSat)
	}

	superSteam := RawStreamReading{
		Tag:         "ST-202",
		Fluid:       FluidSteam,
		PressureBar: 10.0,
		TempC:       250.0,
	}
	hSup, err := EstimateEnthalpyKJkg(superSteam)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hSup <= hSat {
		t.Fatalf("expected superheated steam enthalpy (%.2f) > saturated (%.2f)", hSup, hSat)
	}

	rhoSteam, err := EstimateDensityKgM3(satSteam)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rhoSteam < 4.5 || rhoSteam > 5.5 {
		t.Fatalf("expected steam density at 10 bar in [4.5, 5.5] kg/m3, got %.3f", rhoSteam)
	}
}

func TestThermoSugarcaneJuiceBrixDensity(t *testing.T) {
	juice := RawStreamReading{
		Tag:     "JC-301",
		Fluid:   FluidSugarcaneJuice,
		TempC:   20.0,
		BrixPct: 15.0,
	}
	rho, err := EstimateDensityKgM3(juice)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(rho-1059.5) > 2.0 {
		t.Fatalf("expected 15 Brix juice density ~1059.5 kg/m3 at 20C, got %.2f", rho)
	}

	syrup := RawStreamReading{
		Tag:     "JC-302",
		Fluid:   FluidSugarcaneJuice,
		TempC:   20.0,
		BrixPct: 65.0,
	}
	rhoSyrup, err := EstimateDensityKgM3(syrup)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rhoSyrup <= rho {
		t.Fatalf("expected 65 Brix syrup density (%.2f) > 15 Brix juice (%.2f)", rhoSyrup, rho)
	}
}

func TestThermoEthanolWaterGLDensity(t *testing.T) {
	pureWater := RawStreamReading{
		Tag:       "ET-401",
		Fluid:     FluidEthanolWater,
		TempC:     20.0,
		EthanolGL: 0.0,
	}
	rhoW, err := EstimateDensityKgM3(pureWater)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(rhoW-998.2) > 0.2 {
		t.Fatalf("expected 0 g/L ethanol-water density ~998.2 kg/m3, got %.2f", rhoW)
	}

	hydro := RawStreamReading{
		Tag:       "ET-402",
		Fluid:     FluidEthanolWater,
		TempC:     20.0,
		EthanolGL: 394.62,
	}
	rhoH, err := EstimateDensityKgM3(hydro)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rhoH < 915 || rhoH > 940 {
		t.Fatalf("expected ~50%% v/v ethanol-water density in [915, 940] kg/m3, got %.2f", rhoH)
	}

	anhydrous := RawStreamReading{
		Tag:       "ET-403",
		Fluid:     FluidEthanolWater,
		TempC:     20.0,
		EthanolGL: 789.24,
	}
	rhoA, err := EstimateDensityKgM3(anhydrous)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(rhoA-789.24) > 0.5 {
		t.Fatalf("expected anhydrous ethanol density ~789.24 kg/m3, got %.2f", rhoA)
	}
}

func TestThermoConvertStreamsBatch(t *testing.T) {
	readings := []RawStreamReading{
		{
			Tag:               "W-01",
			Fluid:             FluidWater,
			VolumetricFlowM3H: 100.0,
			TempC:             25.0,
		},
		{
			Tag:         "S-01",
			Fluid:       FluidSteam,
			MassFlowTH:  12.5,
			PressureBar: 8.0,
			TempC:       200.0,
		},
		{
			Tag:               "C-01",
			Fluid:             FluidCustom,
			VolumetricFlowM3H: 10.0,
			TempC:             50.0,
			CustomDensityKgM3: 1200.0,
		},
	}

	converted, err := ConvertStreamsBatch(readings)
	if err != nil {
		t.Fatalf("unexpected batch error: %v", err)
	}
	if len(converted) != 3 {
		t.Fatalf("expected 3 converted streams, got %d", len(converted))
	}
	if converted[1].MassFlowTH != 12.5 {
		t.Fatalf("expected direct mass flow 12.5 t/h to be preserved, got %.4f", converted[1].MassFlowTH)
	}
	if math.Abs(converted[2].MassFlowTH-12.0) > 1e-6 {
		t.Fatalf("expected custom stream mass flow 12.0 t/h, got %.4f", converted[2].MassFlowTH)
	}
	if math.Abs(converted[0].EnergyFlowMJh-converted[0].MassFlowTH*converted[0].SpecificEnthalpyKJkg) > 1e-6 {
		t.Fatalf("energy flow mismatch: %.4f != %.4f * %.4f",
			converted[0].EnergyFlowMJh, converted[0].MassFlowTH, converted[0].SpecificEnthalpyKJkg)
	}

	_, err = ConvertStreamsBatch([]RawStreamReading{{Tag: "BAD", Fluid: FluidCustom, CustomDensityKgM3: -1}})
	if err == nil {
		t.Fatal("expected error for negative custom density")
	}
}
