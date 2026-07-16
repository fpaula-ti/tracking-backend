package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/driver/application"
	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

func TestCreateMonthlyCostUseCase_DriverNotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.DriverNotFoundError{}}
	uc := application.NewCreateMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), application.CreateMonthlyCostInput{
		TenantID: uuid.New(), DriverID: uuid.New(), CreatedBy: uuid.New(),
		YearMonth: "2026-01", Amount: "10.00",
	})
	require.Error(t, err)
}

func TestCreateMonthlyCostUseCase_InvalidYearMonth(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewCreateMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), application.CreateMonthlyCostInput{
		TenantID: tid, DriverID: did, CreatedBy: uuid.New(),
		YearMonth: "bad", Amount: "10.00",
	})
	require.Error(t, err)
}

func TestCreateMonthlyCostUseCase_InvalidAmount(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewCreateMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), application.CreateMonthlyCostInput{
		TenantID: tid, DriverID: did, CreatedBy: uuid.New(),
		YearMonth: "2026-01", Amount: "-1",
	})
	require.Error(t, err)
}

func TestCreateMonthlyCostUseCase_DuplicateActive(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver:     sampleDriver(tid, did),
		createCostErr: &domain.MonthlyCostDuplicateActiveError{},
	}
	uc := application.NewCreateMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), application.CreateMonthlyCostInput{
		TenantID: tid, DriverID: did, CreatedBy: uuid.New(),
		YearMonth: "2026-01", Amount: "10.00",
	})
	require.Error(t, err)
	var dup *domain.MonthlyCostDuplicateActiveError
	assert.ErrorAs(t, err, &dup)
}

func TestCreateMonthlyCostUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewCreateMonthlyCostUseCase(repo, repo)
	c, err := uc.Execute(context.Background(), application.CreateMonthlyCostInput{
		TenantID: tid, DriverID: did, CreatedBy: uuid.New(),
		YearMonth: "2026-01", Amount: "100.50",
	})
	require.NoError(t, err)
	assert.Equal(t, "2026-01", c.YearMonth)
}

func TestListMonthlyCostsUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver: sampleDriver(tid, did),
		listCosts: []domain.DriverMonthlyCost{{YearMonth: "2026-02", Amount: "1.00"}},
	}
	uc := application.NewListMonthlyCostsUseCase(repo, repo)
	list, err := uc.Execute(context.Background(), tid, did, nil, false)
	require.NoError(t, err)
	assert.Len(t, list, 1)
}

func TestGetMonthlyCostUseCase_NotFound(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver:      sampleDriver(tid, did),
		getCostByIDErr: &domain.MonthlyCostNotFoundError{},
	}
	uc := application.NewGetMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), tid, did, uuid.New())
	require.Error(t, err)
}

func TestGetMonthlyCostUseCase_WrongDriver(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	other := uuid.New()
	repo := &stubRepo{
		getDriver: sampleDriver(tid, did),
		getCostByID: &domain.DriverMonthlyCost{
			ID: uuid.New(), TenantID: tid, DriverID: other, YearMonth: "2026-03", Amount: "1.00",
		},
	}
	uc := application.NewGetMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), tid, did, uuid.New())
	require.Error(t, err)
	var nfe *domain.MonthlyCostNotFoundError
	assert.ErrorAs(t, err, &nfe)
}

func TestGetMonthlyCostUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	cid := uuid.New()
	repo := &stubRepo{
		getDriver: sampleDriver(tid, did),
		getCostByID: &domain.DriverMonthlyCost{
			ID: cid, TenantID: tid, DriverID: did, YearMonth: "2026-04", Amount: "2.00",
		},
	}
	uc := application.NewGetMonthlyCostUseCase(repo, repo)
	c, err := uc.Execute(context.Background(), tid, did, cid)
	require.NoError(t, err)
	assert.Equal(t, cid, c.ID)
}

func TestCorrectMonthlyCostUseCase_Superseded(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	sup := uuid.New()
	repo := &stubRepo{
		getDriver: sampleDriver(tid, did),
		getCostByID: &domain.DriverMonthlyCost{
			ID: uuid.New(), TenantID: tid, DriverID: did,
			YearMonth: "2026-05", Amount: "1.00", SupersededByID: &sup,
		},
	}
	uc := application.NewCorrectMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), application.CorrectMonthlyCostInput{
		TenantID: tid, DriverID: did, CostID: uuid.New(), CreatedBy: uuid.New(),
		Amount: "2.00",
	})
	require.Error(t, err)
	var mss *domain.MonthlyCostAlreadySupersededError
	assert.ErrorAs(t, err, &mss)
}

func TestCorrectMonthlyCostUseCase_InvalidAmount(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver: sampleDriver(tid, did),
		getCostByID: &domain.DriverMonthlyCost{
			ID: uuid.New(), TenantID: tid, DriverID: did, YearMonth: "2026-06", Amount: "1.00",
		},
	}
	uc := application.NewCorrectMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), application.CorrectMonthlyCostInput{
		TenantID: tid, DriverID: did, CostID: uuid.New(), CreatedBy: uuid.New(),
		Amount: "x",
	})
	require.Error(t, err)
}

func TestCorrectMonthlyCostUseCase_NotFound(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver:      sampleDriver(tid, did),
		getCostByIDErr: &domain.MonthlyCostNotFoundError{},
	}
	uc := application.NewCorrectMonthlyCostUseCase(repo, repo)
	_, err := uc.Execute(context.Background(), application.CorrectMonthlyCostInput{
		TenantID: tid, DriverID: did, CostID: uuid.New(), CreatedBy: uuid.New(),
		Amount: "2.00",
	})
	require.Error(t, err)
}

func TestCorrectMonthlyCostUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	cid := uuid.New()
	newCost := &domain.DriverMonthlyCost{
		ID: uuid.New(), TenantID: tid, DriverID: did, YearMonth: "2026-07", Amount: "3.00",
	}
	repo := &stubRepo{
		getDriver: sampleDriver(tid, did),
		getCostByID: &domain.DriverMonthlyCost{
			ID: cid, TenantID: tid, DriverID: did, YearMonth: "2026-07", Amount: "1.00",
		},
		correctLedgerOut: newCost,
	}
	uc := application.NewCorrectMonthlyCostUseCase(repo, repo)
	out, err := uc.Execute(context.Background(), application.CorrectMonthlyCostInput{
		TenantID: tid, DriverID: did, CostID: cid, CreatedBy: uuid.New(),
		Amount: "3.00",
	})
	require.NoError(t, err)
	assert.Equal(t, "3.00", out.Amount)
}
