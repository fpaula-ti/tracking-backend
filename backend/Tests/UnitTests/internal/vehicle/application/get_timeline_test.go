package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/vehicle/application"
)

type timelineReaderStub struct {
	items []application.TimelineItem
	total int64
	listErr error
	summary application.TimelineSummary
	summaryErr error
}

func (s *timelineReaderStub) ListVehicleTimeline(_ context.Context, _, _ uuid.UUID, _ application.TimelineFilter) ([]application.TimelineItem, int64, error) {
	if s.listErr != nil {
		return nil, 0, s.listErr
	}
	return s.items, s.total, nil
}

func (s *timelineReaderStub) GetVehicleTimelineSummary(_ context.Context, _, _ uuid.UUID, _ application.TimelineFilter) (application.TimelineSummary, error) {
	if s.summaryErr != nil {
		return application.TimelineSummary{}, s.summaryErr
	}
	return s.summary, nil
}

func TestGetVehicleTimelineUseCase_DefaultPagination(t *testing.T) {
	reader := &timelineReaderStub{
		items: []application.TimelineItem{{ID: "1", EventType: "route_execution", OccurredAt: time.Now()}},
		total: 1,
		summary: application.TimelineSummary{TotalKm: 5},
	}
	uc := application.NewGetVehicleTimelineUseCase(reader)

	out, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), application.TimelineFilter{})
	require.NoError(t, err)
	require.Len(t, out.Items, 1)
	assert.Equal(t, int64(1), out.Total)
	assert.Equal(t, 5.0, out.Summary.TotalKm)
}

func TestGetVehicleTimelineUseCase_ListError(t *testing.T) {
	reader := &timelineReaderStub{listErr: assert.AnError}
	uc := application.NewGetVehicleTimelineUseCase(reader)

	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), application.TimelineFilter{Page: 1, PerPage: 10})
	require.Error(t, err)
}

func TestGetVehicleTimelineUseCase_SummaryError(t *testing.T) {
	reader := &timelineReaderStub{summaryErr: assert.AnError}
	uc := application.NewGetVehicleTimelineUseCase(reader)

	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), application.TimelineFilter{Page: 1, PerPage: 10})
	require.Error(t, err)
}
