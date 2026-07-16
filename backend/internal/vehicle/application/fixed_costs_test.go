package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/vehicle/application"
	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

func dayUTC(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestCreateFixedCostUseCase_VehicleNotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.VehicleNotFoundError{}}
	uc := application.NewCreateFixedCostUseCase(repo)

	_, err := uc.Execute(context.Background(), application.CreateFixedCostInput{
		TenantID:      uuid.New(),
		VehicleID:     uuid.New(),
		UserID:        uuid.New(),
		Category:      domain.FixedCostInsurance,
		Amount:        "100.00",
		Periodicity:   domain.FixedCostMonthly,
		EffectiveFrom: dayUTC(2026, 4, 1),
	})
	require.Error(t, err)
	var nfe *domain.VehicleNotFoundError
	assert.ErrorAs(t, err, &nfe)
}

func TestCreateFixedCostUseCase_InvalidCategory(t *testing.T) {
	tid, vid, uid := uuid.New(), uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 10},
	}
	uc := application.NewCreateFixedCostUseCase(repo)

	_, err := uc.Execute(context.Background(), application.CreateFixedCostInput{
		TenantID: tid, VehicleID: vid, UserID: uid,
		Category:      domain.FixedCostCategory("nope"),
		Amount:        "50.00",
		Periodicity:   domain.FixedCostMonthly,
		EffectiveFrom: dayUTC(2026, 4, 1),
	})
	require.Error(t, err)
	var ve *domain.ValidationError
	assert.ErrorAs(t, err, &ve)
	assert.Equal(t, "category", ve.Field)
}

func TestCreateFixedCostUseCase_InvalidAmount(t *testing.T) {
	tid, vid, uid := uuid.New(), uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 10},
	}
	uc := application.NewCreateFixedCostUseCase(repo)

	_, err := uc.Execute(context.Background(), application.CreateFixedCostInput{
		TenantID: tid, VehicleID: vid, UserID: uid,
		Category:      domain.FixedCostIPVA,
		Amount:        "-1",
		Periodicity:   domain.FixedCostYearly,
		EffectiveFrom: dayUTC(2026, 4, 1),
	})
	require.Error(t, err)
}

func TestCreateFixedCostUseCase_Success(t *testing.T) {
	tid, vid, uid := uuid.New(), uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 10},
	}
	uc := application.NewCreateFixedCostUseCase(repo)

	fc, err := uc.Execute(context.Background(), application.CreateFixedCostInput{
		TenantID: tid, VehicleID: vid, UserID: uid,
		Category:      domain.FixedCostLeasing,
		Amount:        "999.50",
		Periodicity:   domain.FixedCostMonthly,
		EffectiveFrom: dayUTC(2026, 4, 10),
	})
	require.NoError(t, err)
	assert.Equal(t, tid, fc.TenantID)
	assert.Equal(t, vid, fc.VehicleID)
	assert.Equal(t, uid, fc.CreatedBy)
	assert.Equal(t, domain.FixedCostLeasing, fc.Category)
	assert.Equal(t, "999.50", fc.Amount)
}

func TestUpdateFixedCostUseCase_TerminatedImmutable(t *testing.T) {
	tid, cid := uuid.New(), uuid.New()
	until := dayUTC(2026, 3, 1)
	repo := &stubRepo{
		getFixed: &domain.VehicleFixedCost{
			ID: cid, TenantID: tid, VehicleID: uuid.New(),
			Category: domain.FixedCostInsurance, Amount: "10",
			Periodicity: domain.FixedCostMonthly, EffectiveFrom: dayUTC(2026, 1, 1),
			EffectiveUntil: &until, CreatedBy: uuid.New(),
		},
	}
	uc := application.NewUpdateFixedCostUseCase(repo)

	_, err := uc.Execute(context.Background(), application.UpdateFixedCostInput{
		TenantID: tid, ID: cid,
		Category: domain.FixedCostInsurance, Amount: "20.00",
		Periodicity: domain.FixedCostMonthly, EffectiveFrom: dayUTC(2026, 1, 1),
	})
	require.Error(t, err)
	var imm *domain.FixedCostImmutableError
	assert.ErrorAs(t, err, &imm)
}

func TestUpdateFixedCostUseCase_Success(t *testing.T) {
	tid, cid := uuid.New(), uuid.New()
	repo := &stubRepo{
		getFixed: &domain.VehicleFixedCost{
			ID: cid, TenantID: tid, VehicleID: uuid.New(),
			Category: domain.FixedCostInsurance, Amount: "10.00",
			Periodicity: domain.FixedCostMonthly, EffectiveFrom: dayUTC(2026, 1, 1),
			CreatedBy: uuid.New(),
		},
	}
	uc := application.NewUpdateFixedCostUseCase(repo)

	out, err := uc.Execute(context.Background(), application.UpdateFixedCostInput{
		TenantID: tid, ID: cid,
		Category: domain.FixedCostOther, Amount: "88.00",
		Periodicity: domain.FixedCostYearly, EffectiveFrom: dayUTC(2026, 2, 1),
	})
	require.NoError(t, err)
	assert.Equal(t, domain.FixedCostOther, out.Category)
	assert.Equal(t, "88.00", out.Amount)
}

func TestTerminateFixedCostUseCase_RepoError(t *testing.T) {
	repo := &stubRepo{terminateErr: &domain.FixedCostAlreadyTerminatedError{}}
	uc := application.NewTerminateFixedCostUseCase(repo)

	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), time.Now().UTC())
	require.Error(t, err)
	var fat *domain.FixedCostAlreadyTerminatedError
	assert.ErrorAs(t, err, &fat)
}

func TestListFixedCostsUseCase_Success(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	costs := []domain.VehicleFixedCost{
		{
			ID: uuid.New(), TenantID: tid, VehicleID: vid,
			Category: domain.FixedCostInsurance, Amount: "100.00",
			Periodicity: domain.FixedCostMonthly, EffectiveFrom: dayUTC(2026, 1, 1),
			CreatedBy: uuid.New(),
		},
	}
	repo := &stubRepo{listFixed: costs}
	uc := application.NewListFixedCostsUseCase(repo)

	out, err := uc.Execute(context.Background(), tid, vid, true)
	require.NoError(t, err)
	assert.Len(t, out, 1)
	assert.Equal(t, costs[0].ID, out[0].ID)
}

func TestListFixedCostsUseCase_RepoError(t *testing.T) {
	repo := &stubRepo{listFixedErr: &domain.VehicleNotFoundError{}}
	uc := application.NewListFixedCostsUseCase(repo)

	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), false)
	require.Error(t, err)
}

func TestGetFixedCostUseCase_Success(t *testing.T) {
	tid, cid := uuid.New(), uuid.New()
	fc := &domain.VehicleFixedCost{
		ID: cid, TenantID: tid, VehicleID: uuid.New(),
		Category: domain.FixedCostIPVA, Amount: "50.00",
		Periodicity: domain.FixedCostYearly, EffectiveFrom: dayUTC(2026, 1, 1),
		CreatedBy: uuid.New(),
	}
	repo := &stubRepo{getFixed: fc}
	uc := application.NewGetFixedCostUseCase(repo)

	out, err := uc.Execute(context.Background(), tid, cid)
	require.NoError(t, err)
	assert.Equal(t, cid, out.ID)
}

func TestGetFixedCostUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getFCErr: &domain.FixedCostNotFoundError{}}
	uc := application.NewGetFixedCostUseCase(repo)

	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
	var nfe *domain.FixedCostNotFoundError
	assert.ErrorAs(t, err, &nfe)
}
