package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
)

// GetExecutionBoardUseCase returns pickup-level boarding counts per execution (RN-10.3 aggregates only).
type GetExecutionBoardUseCase struct {
	reader mdomain.LiveReader
}

// NewGetExecutionBoardUseCase constructs executor.
func NewGetExecutionBoardUseCase(reader mdomain.LiveReader) *GetExecutionBoardUseCase {
	return &GetExecutionBoardUseCase{reader: reader}
}

// ExecutionBoardRow exposes HTTP-ready row with clamped pending.
type ExecutionBoardRow struct {
	mdomain.RouteBoardRow
	PendingCount int64
}

// Execute returns rows sorted by Postgres (exec id, pickup order); 404 is handler concern (route absent).
func (uc *GetExecutionBoardUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID, operationalDateYYYYMMDD string) ([]ExecutionBoardRow, error) {
	if uc == nil || uc.reader == nil {
		return nil, ErrUseCaseMisconfigured
	}
	opParsed, err := time.Parse(time.DateOnly, operationalDateYYYYMMDD)
	if err != nil {
		return nil, ErrInvalidOperationalDate
	}

	ok, err := uc.reader.RouteExists(ctx, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrRouteNotFoundForTenant
	}

	rows, err := uc.reader.ListExecutionBoardRows(ctx, tenantID, routeID, opParsed)
	if err != nil {
		return nil, err
	}
	out := make([]ExecutionBoardRow, 0, len(rows))
	for _, r := range rows {
		pending := r.PassengersAtStop - r.BoardedCount - r.AbsentCount
		if pending < 0 {
			pending = 0
		}
		out = append(out, ExecutionBoardRow{
			RouteBoardRow: r,
			PendingCount:  pending,
		})
	}
	return out, nil
}
