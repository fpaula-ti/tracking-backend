package application

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type TimelineFilter struct {
	From       *time.Time
	To         *time.Time
	EventTypes []string
	Page       int
	PerPage    int
}

type TimelineItem struct {
	ID          string
	EventType   string
	OccurredAt  time.Time
	Title       string
	Description string
	Amount      *float64
	Km          *float64
	Metadata    map[string]any
}

type TimelineSummary struct {
	TotalFuel        float64
	TotalMaintenance float64
	TotalCost        float64
	TotalKm          float64
	CostPerKm        float64
}

type TimelineOutput struct {
	Items   []TimelineItem
	Total   int64
	Summary TimelineSummary
}

type TimelineReader interface {
	ListVehicleTimeline(ctx context.Context, tenantID, vehicleID uuid.UUID, filter TimelineFilter) ([]TimelineItem, int64, error)
	GetVehicleTimelineSummary(ctx context.Context, tenantID, vehicleID uuid.UUID, filter TimelineFilter) (TimelineSummary, error)
}

type GetVehicleTimelineUseCase struct {
	reader TimelineReader
}

func NewGetVehicleTimelineUseCase(reader TimelineReader) *GetVehicleTimelineUseCase {
	return &GetVehicleTimelineUseCase{reader: reader}
}

func (uc *GetVehicleTimelineUseCase) Execute(ctx context.Context, tenantID, vehicleID uuid.UUID, filter TimelineFilter) (TimelineOutput, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PerPage < 1 {
		filter.PerPage = 25
	}
	if filter.PerPage > 100 {
		filter.PerPage = 100
	}
	items, total, err := uc.reader.ListVehicleTimeline(ctx, tenantID, vehicleID, filter)
	if err != nil {
		return TimelineOutput{}, err
	}
	summary, err := uc.reader.GetVehicleTimelineSummary(ctx, tenantID, vehicleID, filter)
	if err != nil {
		return TimelineOutput{}, err
	}
	return TimelineOutput{Items: items, Total: total, Summary: summary}, nil
}
