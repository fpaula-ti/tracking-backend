package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
)

func TestGetExecutionBoard_Execute_Unconfigured(t *testing.T) {
	t.Parallel()
	uc := NewGetExecutionBoardUseCase(nil)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), "2026-01-02")
	require.ErrorIs(t, err, ErrUseCaseMisconfigured)
}

func TestGetExecutionBoard_Execute_InvalidDate(t *testing.T) {
	t.Parallel()
	r := &stubLiveReader{}
	uc := NewGetExecutionBoardUseCase(r)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), "")
	require.ErrorIs(t, err, ErrInvalidOperationalDate)
}

func TestGetExecutionBoard_RouteMissing(t *testing.T) {
	t.Parallel()
	r := &stubLiveReader{exists: false}
	uc := NewGetExecutionBoardUseCase(r)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), "2026-08-15")
	require.ErrorIs(t, err, ErrRouteNotFoundForTenant)
}

func TestGetExecutionBoard_PendingClamp(t *testing.T) {
	t.Parallel()
	pp := uuid.New()
	ex := uuid.New()
	r := &stubLiveReader{
		exists: true,
		boardRows: []mdomain.RouteBoardRow{
			{
				RouteExecutionID: ex,
				PickupPointID:    pp,
				SequenceOrder:    1,
				BoardedCount:     5,
				AbsentCount:      0,
				PassengersAtStop: 2,
			},
		},
	}
	uc := NewGetExecutionBoardUseCase(r)
	rows, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), "2026-08-15")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, int64(0), rows[0].PendingCount)
}
