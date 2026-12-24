package drift

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// DriftSeverity classifies the urgency of a sensor's calibration drift forecast.
type DriftSeverity string

const (
	SeverityOK                  DriftSeverity = "OK"
	SeverityWatch               DriftSeverity = "WATCH"
	SeverityMaintenanceRequired DriftSeverity = "MAINTENANCE_REQUIRED"
)

// DriftForecast holds the OLS linear-regression drift estimate and maintenance
// recommendation for a single instrument tag.
type DriftForecast struct {
	Tag               string        `json:"tag"`
	DriftPerDay       float64       `json:"drift_per_day"`
	RSquared          float64       `json:"r_squared"`
	CurrentCorrection float64       `json:"current_correction"`
	ToleranceAbs      float64       `json:"tolerance_abs"`
	DaysUntilBreach   float64       `json:"days_until_breach"`
	Severity          DriftSeverity `json:"severity"`
	RecommendedAction string        `json:"recommended_action"`
}

// ForecastSensorDrift fits an ordinary least squares (OLS) linear trend to a
// time-ordered series of reconciliation corrections sampled every intervalHours,
// estimates the daily drift rate, coefficient of determination (R^2), and
// remaining days before |correction| reaches toleranceAbs.
//
// DaysUntilBreach is 0 when the tolerance is already exceeded, and -1 when no
// significant linear drift toward the tolerance limit is detected.
func ForecastSensorDrift(tag string, corrections []float64, toleranceAbs float64, intervalHours float64) (DriftForecast, error) {
	if len(corrections) < 2 {
		return DriftForecast{}, errors.New("at least 2 correction samples are required")
	}
	if toleranceAbs <= 0 {
		return DriftForecast{}, errors.New("toleranceAbs must be positive")
	}
	if intervalHours <= 0 {
		return DriftForecast{}, errors.New("intervalHours must be positive")
	}

	n := float64(len(corrections))
	daysPerSample := intervalHours / 24.0

	var sumX, sumY float64
	for i, y := range corrections {
		x := float64(i) * daysPerSample
		sumX += x
		sumY += y
	}
	meanX := sumX / n
	meanY := sumY / n

	var sxx, sxy, syy float64
	for i, y := range corrections {
		dx := float64(i)*daysPerSample - meanX
		dy := y - meanY
		sxx += dx * dx
		sxy += dx * dy
		syy += dy * dy
	}

	driftPerDay := sxy / sxx
	intercept := meanY - driftPerDay*meanX

	var rSquared float64
	if syy > 0 {
		var ssRes float64
		for i, y := range corrections {
			pred := intercept + driftPerDay*float64(i)*daysPerSample
			res := y - pred
			ssRes += res * res
		}
		rSquared = 1.0 - ssRes/syy
		if rSquared < 0 {
			rSquared = 0
		} else if rSquared > 1 {
			rSquared = 1
		}
	}

	current := corrections[len(corrections)-1]
	daysUntilBreach := -1.0

	const minDriftRate = 1e-9
	if math.Abs(current) >= toleranceAbs {
		daysUntilBreach = 0
	} else if rSquared >= 0.3 && math.Abs(driftPerDay) > minDriftRate {
		if driftPerDay > 0 {
			daysUntilBreach = (toleranceAbs - current) / driftPerDay
		} else {
			daysUntilBreach = (-toleranceAbs - current) / driftPerDay
		}
		if daysUntilBreach < 0 {
			daysUntilBreach = 0
		}
	}

	severity, action := classifyDrift(tag, current, toleranceAbs, driftPerDay, rSquared, daysUntilBreach)

	return DriftForecast{
		Tag:               tag,
		DriftPerDay:       driftPerDay,
		RSquared:          rSquared,
		CurrentCorrection: current,
		ToleranceAbs:      toleranceAbs,
		DaysUntilBreach:   daysUntilBreach,
		Severity:          severity,
		RecommendedAction: action,
	}, nil
}

func classifyDrift(tag string, current, toleranceAbs, driftPerDay, rSquared, daysUntilBreach float64) (DriftSeverity, string) {
	if math.Abs(current) >= toleranceAbs {
		return SeverityMaintenanceRequired, fmt.Sprintf("Calibrar %s imediatamente: correção atual (%.4g) já excede a tolerância (±%.4g).", tag, current, toleranceAbs)
	}

	if daysUntilBreach >= 0 && rSquared >= 0.5 {
		if daysUntilBreach <= 7 {
			return SeverityMaintenanceRequired, fmt.Sprintf("Agendar calibração urgente para %s: limite de tolerância previsto em %.1f dias (deriva %.4g/dia).", tag, daysUntilBreach, driftPerDay)
		}
		if daysUntilBreach <= 30 {
			return SeverityWatch, fmt.Sprintf("Monitorar %s e planejar calibração: limite previsto em %.1f dias (deriva %.4g/dia).", tag, daysUntilBreach, driftPerDay)
		}
	}

	if math.Abs(current) >= 0.85*toleranceAbs {
		return SeverityWatch, fmt.Sprintf("Monitorar %s: correção atual (%.4g) próxima da tolerância (±%.4g).", tag, current, toleranceAbs)
	}

	return SeverityOK, fmt.Sprintf("Sensor %s estável dentro da tolerância (±%.4g).", tag, toleranceAbs)
}

func severityRank(s DriftSeverity) int {
	switch s {
	case SeverityMaintenanceRequired:
		return 0
	case SeverityWatch:
		return 1
	default:
		return 2
	}
}

// AnalyzePlantDrift computes drift forecasts for a plant's instruments and sorts
// them by urgency: SeverityMaintenanceRequired first, then fewest DaysUntilBreach.
func AnalyzePlantDrift(tags []string, history [][]float64, tolerances []float64, intervalHours float64) ([]DriftForecast, error) {
	if len(tags) != len(history) || len(tags) != len(tolerances) {
		return nil, errors.New("tags, history, and tolerances must have the same length")
	}

	forecasts := make([]DriftForecast, 0, len(tags))
	for i, tag := range tags {
		f, err := ForecastSensorDrift(tag, history[i], tolerances[i], intervalHours)
		if err != nil {
			return nil, fmt.Errorf("tag %q: %w", tag, err)
		}
		forecasts = append(forecasts, f)
	}

	sort.SliceStable(forecasts, func(i, j int) bool {
		ri, rj := severityRank(forecasts[i].Severity), severityRank(forecasts[j].Severity)
		if ri != rj {
			return ri < rj
		}
		di, dj := forecasts[i].DaysUntilBreach, forecasts[j].DaysUntilBreach
		if di >= 0 && dj >= 0 {
			if di != dj {
				return di < dj
			}
		} else if di >= 0 || dj >= 0 {
			return di >= 0
		}
		return forecasts[i].Tag < forecasts[j].Tag
	})

	return forecasts, nil
}
