package drift

import (
	"math"
	"testing"
)

func TestForecastSensorDrift_UpwardDriftPredictsBreach(t *testing.T) {
	// 15 daily samples drifting upward at +0.05/day from 0.00 to 0.70.
	// With toleranceAbs = 1.0, breach is expected in (1.0 - 0.70) / 0.05 = 6.0 days.
	corrections := make([]float64, 15)
	for i := range corrections {
		corrections[i] = float64(i) * 0.05
	}

	forecast, err := ForecastSensorDrift("FT-101", corrections, 1.0, 24.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if math.Abs(forecast.DriftPerDay-0.05) > 1e-6 {
		t.Errorf("expected DriftPerDay ~0.05, got %v", forecast.DriftPerDay)
	}
	if forecast.RSquared < 0.99 {
		t.Errorf("expected RSquared ~1.0, got %v", forecast.RSquared)
	}
	if math.Abs(forecast.DaysUntilBreach-6.0) > 1e-6 {
		t.Errorf("expected DaysUntilBreach ~6.0, got %v", forecast.DaysUntilBreach)
	}
	if forecast.Severity != SeverityMaintenanceRequired {
		t.Errorf("expected severity %s, got %s", SeverityMaintenanceRequired, forecast.Severity)
	}
	if forecast.RecommendedAction == "" {
		t.Error("expected non-empty RecommendedAction")
	}
}

func TestForecastSensorDrift_StableSensorIsOK(t *testing.T) {
	// Zero-mean oscillating residuals well below toleranceAbs = 1.0.
	corrections := []float64{0.01, -0.01, 0.02, -0.02, 0.01, -0.01, 0.02, -0.02}

	forecast, err := ForecastSensorDrift("PT-204", corrections, 1.0, 24.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if forecast.Severity != SeverityOK {
		t.Errorf("expected severity %s, got %s", SeverityOK, forecast.Severity)
	}
	if forecast.DaysUntilBreach != -1 {
		t.Errorf("expected DaysUntilBreach -1 for stable sensor, got %v", forecast.DaysUntilBreach)
	}
}

func TestAnalyzePlantDrift_SortsByUrgency(t *testing.T) {
	tags := []string{"STABLE-01", "WATCH-02", "URGENT-03"}
	history := [][]float64{
		{0.01, -0.01, 0.01, -0.01, 0.01, -0.01},
		{0.0, 0.05, 0.10, 0.15, 0.20, 0.25}, // +0.05/day -> 15 days to 1.0 (WATCH)
		{0.0, 0.15, 0.30, 0.45, 0.60, 0.75}, // +0.15/day -> ~1.67 days to 1.0 (MAINTENANCE_REQUIRED)
	}
	tolerances := []float64{1.0, 1.0, 1.0}

	forecasts, err := AnalyzePlantDrift(tags, history, tolerances, 24.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(forecasts) != 3 {
		t.Fatalf("expected 3 forecasts, got %d", len(forecasts))
	}
	if forecasts[0].Tag != "URGENT-03" || forecasts[1].Tag != "WATCH-02" || forecasts[2].Tag != "STABLE-01" {
		t.Errorf("unexpected urgency order: %s, %s, %s", forecasts[0].Tag, forecasts[1].Tag, forecasts[2].Tag)
	}
}
