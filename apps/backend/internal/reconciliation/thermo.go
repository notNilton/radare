package reconciliation

import (
	"errors"
	"fmt"
	"math"
)

// FluidKind identifies the thermodynamic fluid model used to estimate stream properties.
type FluidKind string

const (
	FluidWater          FluidKind = "water"
	FluidSteam          FluidKind = "steam"
	FluidEthanolWater   FluidKind = "ethanol_water"
	FluidSugarcaneJuice FluidKind = "sugarcane_juice"
	FluidCustom         FluidKind = "custom"
)

// RawStreamReading holds raw process measurements for a single stream before mass/energy conversion.
type RawStreamReading struct {
	Tag               string    `json:"tag"`
	Fluid             FluidKind `json:"fluid"`
	VolumetricFlowM3H float64   `json:"volumetric_flow_m3_h"`
	MassFlowTH        float64   `json:"mass_flow_t_h"`
	TempC             float64   `json:"temp_c"`
	PressureBar       float64   `json:"pressure_bar"`
	BrixPct           float64   `json:"brix_pct"`
	EthanolGL         float64   `json:"ethanol_g_l"`
	CustomDensityKgM3 float64   `json:"custom_density_kg_m3"`
}

// ConvertedStream holds estimated thermodynamic properties and mass/energy flows for a stream.
type ConvertedStream struct {
	Tag                  string  `json:"tag"`
	DensityKgM3          float64 `json:"density_kg_m3"`
	MassFlowTH           float64 `json:"mass_flow_t_h"`
	SpecificEnthalpyKJkg float64 `json:"specific_enthalpy_kj_kg"`
	EnergyFlowMJh        float64 `json:"energy_flow_mj_h"`
}

const (
	waterCpKJkgC      = 4.184
	ethanolCpKJkgC    = 2.44
	steamCpKJkgC      = 2.01
	steamGasConstJkgK = 461.526
	ethanolDensity20  = 789.24
)

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// waterDensityKgM3 estimates liquid water density (kg/m3) using Kell's correlation.
func waterDensityKgM3(tempC float64) float64 {
	t := tempC
	t2 := t * t
	t3 := t2 * t
	t4 := t3 * t
	t5 := t4 * t
	num := 999.83952 + 16.945176*t - 7.9870401e-3*t2 - 46.170461e-6*t3 + 105.56302e-9*t4 - 280.54253e-12*t5
	den := 1.0 + 16.879850e-3*t
	return num / den
}

// steamSaturationTempC estimates the saturation temperature (°C) of water at pressureBar using Antoine's equation.
func steamSaturationTempC(pressureBar float64) float64 {
	pMmHg := pressureBar * 750.062
	logP := math.Log10(pMmHg)
	if pressureBar < 1.01325 {
		return 1730.63/(8.07131-logP) - 233.426
	}
	return 1810.94/(8.14019-logP) - 244.485
}

// EstimateDensityKgM3 estimates fluid density in kg/m3 for a raw stream reading.
func EstimateDensityKgM3(r RawStreamReading) (float64, error) {
	if !isFinite(r.TempC) {
		return 0, errors.New("temperature must be finite")
	}

	switch r.Fluid {
	case FluidWater:
		if r.TempC < 0 || r.TempC > 350 {
			return 0, fmt.Errorf("water temperature %.2f C out of range [0, 350]", r.TempC)
		}
		return waterDensityKgM3(r.TempC), nil

	case FluidSteam:
		if !isFinite(r.PressureBar) || r.PressureBar <= 0 {
			return 0, errors.New("steam pressure_bar must be finite and positive")
		}
		tSat := steamSaturationTempC(r.PressureBar)
		tEff := math.Max(r.TempC, tSat)
		tK := tEff + 273.15
		if tK <= 0 {
			return 0, errors.New("steam absolute temperature must be positive")
		}
		// Compressibility correction factor Z for sub-critical steam.
		ratio := 373.15 / tK
		z := 1.0 - 0.006*r.PressureBar*ratio*ratio
		if z < 0.65 {
			z = 0.65
		}
		pPa := r.PressureBar * 1e5
		return pPa / (z * steamGasConstJkgK * tK), nil

	case FluidSugarcaneJuice:
		if r.TempC < 0 || r.TempC > 150 {
			return 0, fmt.Errorf("sugarcane juice temperature %.2f C out of range [0, 150]", r.TempC)
		}
		if !isFinite(r.BrixPct) || r.BrixPct < 0 || r.BrixPct > 100 {
			return 0, fmt.Errorf("brix_pct %.2f out of range [0, 100]", r.BrixPct)
		}
		b := r.BrixPct
		rho20 := 998.20 + 3.857*b + 0.0155*b*b
		return rho20 * (waterDensityKgM3(r.TempC) / waterDensityKgM3(20.0)), nil

	case FluidEthanolWater:
		if r.TempC < 0 || r.TempC > 120 {
			return 0, fmt.Errorf("ethanol-water temperature %.2f C out of range [0, 120]", r.TempC)
		}
		if !isFinite(r.EthanolGL) || r.EthanolGL < 0 || r.EthanolGL > 790 {
			return 0, fmt.Errorf("ethanol_g_l %.2f out of range [0, 790]", r.EthanolGL)
		}
		v := r.EthanolGL / ethanolDensity20
		if v > 1.0 {
			v = 1.0
		}
		rhoWater := waterDensityKgM3(r.TempC)
		rhoEtoh := ethanolDensity20 * (1.0 - 0.00109*(r.TempC-20.0))
		contraction := 136.0 * v * (1.0 - v) * (1.0 - 0.0005*(r.TempC-20.0))
		return (1.0-v)*rhoWater + v*rhoEtoh + contraction, nil

	case FluidCustom:
		if !isFinite(r.CustomDensityKgM3) || r.CustomDensityKgM3 <= 0 {
			return 0, errors.New("custom_density_kg_m3 must be finite and positive for custom fluid")
		}
		return r.CustomDensityKgM3, nil

	default:
		return 0, fmt.Errorf("unsupported fluid kind: %q", r.Fluid)
	}
}

// EstimateEnthalpyKJkg estimates specific enthalpy in kJ/kg (reference: liquid water at 0 °C).
func EstimateEnthalpyKJkg(r RawStreamReading) (float64, error) {
	if !isFinite(r.TempC) {
		return 0, errors.New("temperature must be finite")
	}

	switch r.Fluid {
	case FluidWater:
		if r.TempC < 0 || r.TempC > 350 {
			return 0, fmt.Errorf("water temperature %.2f C out of range [0, 350]", r.TempC)
		}
		return waterCpKJkgC * r.TempC, nil

	case FluidSteam:
		if !isFinite(r.PressureBar) || r.PressureBar <= 0 {
			return 0, errors.New("steam pressure_bar must be finite and positive")
		}
		tSat := steamSaturationTempC(r.PressureBar)
		hf := waterCpKJkgC * tSat
		hfg := 2500.9 - 2.36*tSat
		if hfg < 0 {
			hfg = 0
		}
		hg := hf + hfg
		if r.TempC > tSat {
			return hg + steamCpKJkgC*(r.TempC-tSat), nil
		}
		return hg, nil

	case FluidSugarcaneJuice:
		if r.TempC < 0 || r.TempC > 150 {
			return 0, fmt.Errorf("sugarcane juice temperature %.2f C out of range [0, 150]", r.TempC)
		}
		if !isFinite(r.BrixPct) || r.BrixPct < 0 || r.BrixPct > 100 {
			return 0, fmt.Errorf("brix_pct %.2f out of range [0, 100]", r.BrixPct)
		}
		cp := waterCpKJkgC * (1.0 - 0.006*r.BrixPct)
		return cp * r.TempC, nil

	case FluidEthanolWater:
		rho, err := EstimateDensityKgM3(r)
		if err != nil {
			return 0, err
		}
		wEtoh := r.EthanolGL / rho
		if wEtoh > 1.0 {
			wEtoh = 1.0
		}
		cp := (1.0-wEtoh)*waterCpKJkgC + wEtoh*ethanolCpKJkgC
		return cp * r.TempC, nil

	case FluidCustom:
		return waterCpKJkgC * r.TempC, nil

	default:
		return 0, fmt.Errorf("unsupported fluid kind: %q", r.Fluid)
	}
}

// ConvertStream converts a raw stream reading into mass flow, density, specific enthalpy, and energy flow.
func ConvertStream(r RawStreamReading) (ConvertedStream, error) {
	if !isFinite(r.VolumetricFlowM3H) || r.VolumetricFlowM3H < 0 {
		return ConvertedStream{}, errors.New("volumetric_flow_m3_h must be finite and non-negative")
	}
	if !isFinite(r.MassFlowTH) || r.MassFlowTH < 0 {
		return ConvertedStream{}, errors.New("mass_flow_t_h must be finite and non-negative")
	}

	density, err := EstimateDensityKgM3(r)
	if err != nil {
		return ConvertedStream{}, err
	}
	enthalpy, err := EstimateEnthalpyKJkg(r)
	if err != nil {
		return ConvertedStream{}, err
	}

	massFlowTH := r.MassFlowTH
	if massFlowTH == 0 && r.VolumetricFlowM3H > 0 {
		massFlowTH = r.VolumetricFlowM3H * density / 1000.0
	}

	// massFlowTH (t/h = 1000 kg/h) * enthalpy (kJ/kg) = MJ/h.
	energyFlowMJh := massFlowTH * enthalpy

	return ConvertedStream{
		Tag:                  r.Tag,
		DensityKgM3:          density,
		MassFlowTH:           massFlowTH,
		SpecificEnthalpyKJkg: enthalpy,
		EnergyFlowMJh:        energyFlowMJh,
	}, nil
}

// ConvertStreamsBatch converts a slice of raw stream readings, failing fast with context on invalid entries.
func ConvertStreamsBatch(readings []RawStreamReading) ([]ConvertedStream, error) {
	out := make([]ConvertedStream, len(readings))
	for i, r := range readings {
		converted, err := ConvertStream(r)
		if err != nil {
			return nil, fmt.Errorf("stream %d (%s): %w", i, r.Tag, err)
		}
		out[i] = converted
	}
	return out, nil
}
