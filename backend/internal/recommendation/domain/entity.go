package domain

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type InsightType string

const (
	InsightLowOccupancy     InsightType = "low_occupancy"
	InsightLowKmPerLiter     InsightType = "low_km_per_liter"
	InsightGeoOverlap       InsightType = "geo_overlap"
	InsightOversizedVehicle InsightType = "oversized_vehicle"
)

type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

type Insight struct {
	ID                   uuid.UUID
	TenantID             uuid.UUID
	InsightType          InsightType
	Severity             Severity
	Title                string
	Summary              string
	Context              json.RawMessage
	RelatedRouteIDs      []uuid.UUID
	EstimatedImpactScore *float64
	ValidFrom            time.Time
	ValidUntil           time.Time
	DismissedAt          *time.Time
	DismissedBy          *uuid.UUID
	SnoozeUntil          *time.Time
	SnoozedBy            *uuid.UUID
	BatchJobID           string
	CreatedAt            time.Time
}

type TypeRouteSnooze struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	InsightType InsightType
	RouteID     uuid.UUID
	SnoozeUntil time.Time
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
}

type InsightFilter struct {
	InsightType      *InsightType
	Severity         *Severity
	IncludeDismissed bool
	Page             int
	PerPage          int
}

var piiPattern = regexp.MustCompile(`@|\d{11,}`)

func ValidInsightTypes() []InsightType {
	return []InsightType{
		InsightLowOccupancy,
		InsightLowKmPerLiter,
		InsightGeoOverlap,
		InsightOversizedVehicle,
	}
}

func IsValidInsightType(t InsightType) bool {
	for _, v := range ValidInsightTypes() {
		if t == v {
			return true
		}
	}
	return false
}

func IsValidSeverity(s Severity) bool {
	switch s {
	case SeverityInfo, SeverityWarning, SeverityCritical:
		return true
	default:
		return false
	}
}

func AssertNoPII(text string) error {
	if piiPattern.MatchString(text) {
		return ErrPIIInInsightText
	}
	if strings.Contains(strings.ToLower(text), "passenger") {
		return ErrPIIInInsightText
	}
	return nil
}

// NewInsight validates fields before persistence or API mapping.
func NewInsight(
	tenantID uuid.UUID,
	insightType InsightType,
	severity Severity,
	title, summary string,
	context json.RawMessage,
	relatedRouteIDs []uuid.UUID,
	validFrom, validUntil time.Time,
) (*Insight, error) {
	if !IsValidInsightType(insightType) {
		return nil, ErrInvalidInsightType
	}
	if !IsValidSeverity(severity) {
		return nil, ErrInvalidSeverity
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(summary) == "" {
		return nil, ErrEmptyTitleOrSummary
	}
	if validUntil.Before(validFrom) {
		return nil, ErrInvalidValidWindow
	}
	if err := AssertNoPII(title); err != nil {
		return nil, err
	}
	if err := AssertNoPII(summary); err != nil {
		return nil, err
	}
	if len(context) == 0 {
		context = json.RawMessage(`{}`)
	}
	ids := append([]uuid.UUID(nil), relatedRouteIDs...)
	return &Insight{
		ID:              uuid.New(),
		TenantID:        tenantID,
		InsightType:     insightType,
		Severity:        severity,
		Title:           title,
		Summary:         summary,
		Context:         context,
		RelatedRouteIDs: ids,
		ValidFrom:       validFrom.UTC(),
		ValidUntil:      validUntil.UTC(),
	}, nil
}

// SortRouteIDs returns a sorted copy for stable matching (carry-forward D5).
func SortRouteIDs(ids []uuid.UUID) []uuid.UUID {
	out := append([]uuid.UUID(nil), ids...)
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].String() < out[i].String() {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
