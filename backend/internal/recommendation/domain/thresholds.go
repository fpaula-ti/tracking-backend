package domain

// Thresholds holds rule configuration for insight generation (defaults until tenant_configs).
type Thresholds struct {
	LowOccupancyPct      float64
	WindowDays           int
	ExcessKmStdDevFactor  float64
	ExcessPlannedRatio    float64
	OverlapDistanceM     float64
	MinOverlapPoints     int
	TimeWindowMinutes    int
	OversizedSparePct    float64
}

func DefaultThresholds() Thresholds {
	return Thresholds{
		LowOccupancyPct:      40,
		WindowDays:           30,
		ExcessKmStdDevFactor: 1.0,
		ExcessPlannedRatio:   1.25,
		OverlapDistanceM:     300,
		MinOverlapPoints:     3,
		TimeWindowMinutes:    30,
		OversizedSparePct:    50,
	}
}

func SeverityFromOccupancy(pct float64, th Thresholds) Severity {
	switch {
	case pct < 20:
		return SeverityCritical
	case pct < th.LowOccupancyPct*0.75:
		return SeverityWarning
	default:
		return SeverityInfo
	}
}

func SeverityFromExcessKmRatio(ratio float64) Severity {
	switch {
	case ratio >= 1.5:
		return SeverityCritical
	case ratio >= 1.25:
		return SeverityWarning
	default:
		return SeverityInfo
	}
}

func SeverityFromSparePct(sparePct float64, th Thresholds) Severity {
	switch {
	case sparePct >= th.OversizedSparePct*1.5:
		return SeverityCritical
	case sparePct >= th.OversizedSparePct:
		return SeverityWarning
	default:
		return SeverityInfo
	}
}
