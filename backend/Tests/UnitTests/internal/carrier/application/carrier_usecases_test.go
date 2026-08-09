package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/carrier/application"
	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

func TestCreateCarrierUseCase_Success(t *testing.T) {
	repo := &stubRepo{}
	uc := application.NewCreateCarrierUseCase(repo)
	tid := uuid.New()

	out, err := uc.Execute(context.Background(), application.CreateCarrierInput{
		TenantID:            tid,
		Name:                "Trans ABC",
		LegalName:           "Trans ABC LTDA",
		Document:            "11222333000181",
		ContactName:         "Maria",
		Phone:               "11987654321",
		Email:               "contato@abc.com",
		ContractedVehicles:  2,
		SeatsPerVehicle:     44,
		ContractRoutesCount: 10,
		ContractClosedValue: "150000",
		BaseAddress:         "Av. das Torres, Manaus - AM",
		BaseLat:             -3.073,
		BaseLng:             -60.025,
	})
	require.NoError(t, err)
	assert.Equal(t, tid, out.Carrier.TenantID)
	assert.Equal(t, domain.CarrierStatusActive, out.Carrier.Status)
	assert.Equal(t, "150000.00", out.Carrier.ContractClosedValue)
	assert.Equal(t, "BRL", out.Carrier.Currency)
}

func TestCreateCarrierUseCase_InvalidDocument(t *testing.T) {
	uc := application.NewCreateCarrierUseCase(&stubRepo{})
	_, err := uc.Execute(context.Background(), application.CreateCarrierInput{
		TenantID:            uuid.New(),
		Name:                "X",
		LegalName:           "X LTDA",
		Document:            "123",
		ContactName:         "A",
		Phone:               "11987654321",
		ContractedVehicles:  1,
		SeatsPerVehicle:     44,
		ContractRoutesCount: 1,
		ContractClosedValue: "100",
		BaseAddress:         "Av. das Torres, Manaus - AM",
		BaseLat:             -3.073,
		BaseLng:             -60.025,
	})
	require.Error(t, err)
}

func TestCreateCarrierUseCase_DuplicateDocument(t *testing.T) {
	repo := &stubRepo{createErr: &domain.DuplicateCarrierDocumentError{Document: "11222333000181"}}
	uc := application.NewCreateCarrierUseCase(repo)
	_, err := uc.Execute(context.Background(), application.CreateCarrierInput{
		TenantID:            uuid.New(),
		Name:                "Trans ABC",
		LegalName:           "Trans ABC LTDA",
		Document:            "11222333000181",
		ContactName:         "Maria",
		Phone:               "11987654321",
		ContractedVehicles:  1,
		SeatsPerVehicle:     44,
		ContractRoutesCount: 1,
		ContractClosedValue: "100",
		BaseAddress:         "Av. das Torres, Manaus - AM",
		BaseLat:             -3.073,
		BaseLng:             -60.025,
	})
	require.Error(t, err)
	var dup *domain.DuplicateCarrierDocumentError
	require.ErrorAs(t, err, &dup)
}

func TestListCarriersUseCase_InvalidStatusFilter(t *testing.T) {
	st := domain.CarrierStatus("blocked")
	uc := application.NewListCarriersUseCase(&stubRepo{})
	_, err := uc.Execute(context.Background(), application.ListCarriersInput{
		TenantID: uuid.New(),
		Status:   &st,
	})
	require.Error(t, err)
}

func TestListCarriersUseCase_Success(t *testing.T) {
	repo := &stubRepo{
		listCarriers: []domain.Carrier{{ID: uuid.New(), Name: "A"}},
		listTotal:    1,
	}
	uc := application.NewListCarriersUseCase(repo)
	out, err := uc.Execute(context.Background(), application.ListCarriersInput{TenantID: uuid.New(), Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.Len(t, out.Carriers, 1)
	assert.Equal(t, 1, out.Total)
}

func TestGetCarrierUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.CarrierNotFoundError{}}
	uc := application.NewGetCarrierUseCase(repo)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
}

func TestUpdateCarrierUseCase_Success(t *testing.T) {
	id := uuid.New()
	tid := uuid.New()
	repo := &stubRepo{
		getCarrier: &domain.Carrier{
			ID: id, TenantID: tid, Status: domain.CarrierStatusActive,
			Document: "11222333000181", Phone: "5511999999999",
		},
	}
	uc := application.NewUpdateCarrierUseCase(repo)
	out, err := uc.Execute(context.Background(), application.UpdateCarrierInput{
		TenantID:            tid,
		ID:                  id,
		Name:                "Updated",
		LegalName:           "Updated LTDA",
		Document:            "11222333000181",
		ContactName:         "Joao",
		Phone:               "11999998888",
		ContractedVehicles:  3,
		SeatsPerVehicle:     40,
		ContractRoutesCount: 5,
		ContractClosedValue: "200000",
		BaseAddress:         "Av. das Torres, Manaus - AM",
		BaseLat:             -3.073,
		BaseLng:             -60.025,
	})
	require.NoError(t, err)
	assert.Equal(t, "Updated", out.Carrier.Name)
	assert.Equal(t, "200000.00", out.Carrier.ContractClosedValue)
}

func TestPatchCarrierStatusUseCase_InvalidStatus(t *testing.T) {
	uc := application.NewPatchCarrierStatusUseCase(&stubRepo{})
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), domain.CarrierStatus("x"))
	require.Error(t, err)
}

func TestPatchCarrierStatusUseCase_NoOp(t *testing.T) {
	id := uuid.New()
	tid := uuid.New()
	cur := &domain.Carrier{ID: id, TenantID: tid, Status: domain.CarrierStatusActive}
	uc := application.NewPatchCarrierStatusUseCase(&stubRepo{getCarrier: cur})
	out, err := uc.Execute(context.Background(), tid, id, domain.CarrierStatusActive)
	require.NoError(t, err)
	assert.Equal(t, domain.CarrierStatusActive, out.Carrier.Status)
}

func TestPatchCarrierStatusUseCase_Inactivate(t *testing.T) {
	id := uuid.New()
	tid := uuid.New()
	cur := &domain.Carrier{ID: id, TenantID: tid, Status: domain.CarrierStatusActive}
	uc := application.NewPatchCarrierStatusUseCase(&stubRepo{getCarrier: cur})
	out, err := uc.Execute(context.Background(), tid, id, domain.CarrierStatusInactive)
	require.NoError(t, err)
	assert.Equal(t, domain.CarrierStatusInactive, out.Carrier.Status)
}
