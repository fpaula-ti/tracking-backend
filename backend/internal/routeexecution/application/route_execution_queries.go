package application

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// GetRouteExecutionDriverUseCase enforces tenant + effective-driver ownership from JWT linkage.
type GetRouteExecutionDriverUseCase struct {
	xr rexecd.RouteExecutionRepository
	dr rexecd.DriverReader
}

func NewGetRouteExecutionDriverUseCase(xr rexecd.RouteExecutionRepository, dr rexecd.DriverReader) *GetRouteExecutionDriverUseCase {
	return &GetRouteExecutionDriverUseCase{xr: xr, dr: dr}
}

func (uc *GetRouteExecutionDriverUseCase) Execute(ctx context.Context, tenantID uuid.UUID, userID uuid.UUID, executionID uuid.UUID) (*rexecd.RouteExecution, error) {
	d, err := uc.dr.GetByUserID(ctx, tenantID, userID)
	if err != nil || d == nil {
		return nil, rexecd.DriverJWTNotLinkedError()
	}
	ex, err := uc.xr.GetByID(ctx, tenantID, executionID)
	if err != nil || ex == nil {
		return nil, rexecd.RouteExecutionNotFoundError()
	}
	if ex.EffectiveDriverID != d.ID {
		return nil, rexecd.ForbiddenExecutionOwnershipError()
	}
	return ex, nil
}

// GetRouteExecutionAdminUseCase is tenant-scope read-only (office roles guarded at HTTP middleware).
type GetRouteExecutionAdminUseCase struct {
	xr rexecd.RouteExecutionRepository
}

func NewGetRouteExecutionAdminUseCase(xr rexecd.RouteExecutionRepository) *GetRouteExecutionAdminUseCase {
	return &GetRouteExecutionAdminUseCase{xr: xr}
}

func (uc *GetRouteExecutionAdminUseCase) Execute(ctx context.Context, tenantID uuid.UUID, executionID uuid.UUID) (*rexecd.RouteExecution, error) {
	ex, err := uc.xr.GetByID(ctx, tenantID, executionID)
	if err != nil {
		return nil, err
	}
	if ex == nil {
		return nil, rexecd.RouteExecutionNotFoundError()
	}
	return ex, nil
}

// ListMyRouteExecutionsUseCase reads executions for the driver's operational date. When the driver has an
// active journey on that date, the list also includes tenant-wide open interrupted_contingency executions
// (RN-17.19) so another driver can assume them.
type ListMyRouteExecutionsUseCase struct {
	xr rexecd.RouteExecutionRepository
	jr rexecd.JourneyRepository
	dr rexecd.DriverReader
}

func NewListMyRouteExecutionsUseCase(xr rexecd.RouteExecutionRepository, jr rexecd.JourneyRepository, dr rexecd.DriverReader) *ListMyRouteExecutionsUseCase {
	return &ListMyRouteExecutionsUseCase{xr: xr, jr: jr, dr: dr}
}

func (uc *ListMyRouteExecutionsUseCase) Execute(ctx context.Context, tenantID uuid.UUID, userID uuid.UUID, operationalDate time.Time) ([]rexecd.RouteExecution, error) {
	d, err := uc.dr.GetByUserID(ctx, tenantID, userID)
	if err != nil || d == nil {
		return nil, rexecd.DriverJWTNotLinkedError()
	}
	own, err := uc.xr.ListForDriverOperationalDate(ctx, tenantID, d.ID, operationalDate)
	if err != nil {
		return nil, err
	}
	active, err := uc.jr.GetActiveForDriver(ctx, tenantID, d.ID)
	if err != nil {
		return nil, err
	}
	if active == nil || !datesEqualUTC(active.OperationalDate, operationalDate) {
		return own, nil
	}
	open, err := uc.xr.ListOpenInterruptedContingencyForOperationalDate(ctx, tenantID, operationalDate)
	if err != nil {
		return nil, err
	}
	return mergeRouteExecutionsByID(own, open), nil
}

func mergeRouteExecutionsByID(own []rexecd.RouteExecution, extra []rexecd.RouteExecution) []rexecd.RouteExecution {
	seen := make(map[uuid.UUID]struct{}, len(own)+len(extra))
	out := make([]rexecd.RouteExecution, 0, len(own)+len(extra))
	for _, x := range own {
		if _, ok := seen[x.ID]; ok {
			continue
		}
		seen[x.ID] = struct{}{}
		out = append(out, x)
	}
	for _, x := range extra {
		if _, ok := seen[x.ID]; ok {
			continue
		}
		seen[x.ID] = struct{}{}
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.UTC().Before(out[j].CreatedAt.UTC())
	})
	return out
}

// ListRouteExecutionsAdminUseCase exposes paginated monitoramento lists.
type ListRouteExecutionsAdminUseCase struct {
	xr rexecd.RouteExecutionRepository
}

func NewListRouteExecutionsAdminUseCase(xr rexecd.RouteExecutionRepository) *ListRouteExecutionsAdminUseCase {
	return &ListRouteExecutionsAdminUseCase{xr: xr}
}

func (uc *ListRouteExecutionsAdminUseCase) Execute(ctx context.Context, f rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	return uc.xr.ListAdmin(ctx, f)
}

// ParseExecutionStatus parses optional GET filter `"status"`.
func ParseExecutionStatus(s string) (*rexecd.RouteExecutionStatus, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil //nolint:nilnil // optional filter sentinel
	}
	st := rexecd.RouteExecutionStatus(s)
	if !st.Valid() {
		return nil, rexecd.InvalidExecutionTransitionError("invalid status filter")
	}
	return &st, nil
}
