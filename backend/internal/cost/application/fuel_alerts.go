package application

import (
	"context"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

// ListFuelAlertsUseCase lists fuel efficiency alerts for a tenant.
type ListFuelAlertsUseCase struct {
	alerts costd.FuelAlertRepository
}

func NewListFuelAlertsUseCase(alerts costd.FuelAlertRepository) *ListFuelAlertsUseCase {
	return &ListFuelAlertsUseCase{alerts: alerts}
}

type ListFuelAlertsOutput struct {
	Alerts []costd.FuelEfficiencyAlert
	Total  int64
	PendingCount int64
}

func (uc *ListFuelAlertsUseCase) Execute(ctx context.Context, tenantID uuid.UUID, f costd.FuelAlertListFilter) (ListFuelAlertsOutput, error) {
	if uc == nil || uc.alerts == nil {
		return ListFuelAlertsOutput{}, errNilUseCase
	}
	list, total, err := uc.alerts.ListAlerts(ctx, tenantID, f)
	if err != nil {
		return ListFuelAlertsOutput{}, err
	}
	pending, err := uc.alerts.CountPending(ctx, tenantID)
	if err != nil {
		return ListFuelAlertsOutput{}, err
	}
	return ListFuelAlertsOutput{Alerts: list, Total: total, PendingCount: pending}, nil
}

// ReviewFuelAlertUseCase marks an alert as reviewed with an optional note.
type ReviewFuelAlertUseCase struct {
	alerts costd.FuelAlertRepository
}

func NewReviewFuelAlertUseCase(alerts costd.FuelAlertRepository) *ReviewFuelAlertUseCase {
	return &ReviewFuelAlertUseCase{alerts: alerts}
}

func (uc *ReviewFuelAlertUseCase) Execute(ctx context.Context, tenantID, alertID, reviewerID uuid.UUID, note *string) (costd.FuelEfficiencyAlert, error) {
	if uc == nil || uc.alerts == nil {
		return costd.FuelEfficiencyAlert{}, errNilUseCase
	}
	if err := uc.alerts.UpdateAlertStatus(ctx, tenantID, alertID, costd.FuelAlertStatusReviewed, &reviewerID, note); err != nil {
		return costd.FuelEfficiencyAlert{}, err
	}
	return uc.alerts.GetAlertByID(ctx, tenantID, alertID)
}
