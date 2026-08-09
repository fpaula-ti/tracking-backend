package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	carrierapp "github.com/FlavioVilaca/tracking/internal/carrier/application"
	carrierdomain "github.com/FlavioVilaca/tracking/internal/carrier/domain"
	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
)

func validCarrierRow() application.CarrierImportRow {
	cv, sv, cr := 2, 44, 10
	return application.CarrierImportRow{
		Name: "Transportadora A", LegalName: "Transportadora A LTDA", Document: "11.222.333/0001-81",
		ContactName: "Contato", Phone: "5511999999999",
		ContractedVehicles: &cv, SeatsPerVehicle: &sv, ContractRoutesCount: &cr,
		ContractClosedValue: "150000",
		BaseAddress:         "Av. das Torres, Manaus - AM", BaseLat: floatPtr(-3.073), BaseLng: floatPtr(-60.025),
	}
}

func TestCarrierImportExecute_CreatesWhenMissing(t *testing.T) {
	tenantID := uuid.New()
	lookup := &fakeLookup{carrier: nil}
	repo := &carrierRepoStub{}
	uc := application.NewCarrierImportUseCase(
		lookup,
		carrierapp.NewCreateCarrierUseCase(repo),
		carrierapp.NewUpdateCarrierUseCase(repo),
	)

	out, err := uc.Execute(context.Background(), application.CarrierImportInput{
		TenantID: tenantID,
		Rows:     []application.CarrierImportRow{validCarrierRow()},
	})
	require.NoError(t, err)
	require.Len(t, out.CreatedCarrierIDs, 1)
	assert.Empty(t, out.UpdatedCarrierIDs)
}

func TestCarrierImportExecute_UpdatesWhenExists(t *testing.T) {
	tenantID := uuid.New()
	existingID := uuid.New()
	lookup := &fakeLookup{carrier: &dataimportdomain.CarrierLookup{ID: existingID}}
	repo := &carrierRepoStub{getCarrier: &carrierdomain.Carrier{
		ID: existingID, TenantID: tenantID, Name: "Old", LegalName: "Old LTDA",
		Document: "11222333000181", ContactName: "C", Phone: "5511999999999",
		ContractedVehicles: 2, SeatsPerVehicle: 44, ContractRoutesCount: 10,
		ContractClosedValue: "150000", Currency: "BRL", Status: carrierdomain.CarrierStatusActive,
	}}
	uc := application.NewCarrierImportUseCase(
		lookup,
		carrierapp.NewCreateCarrierUseCase(repo),
		carrierapp.NewUpdateCarrierUseCase(repo),
	)

	out, err := uc.Execute(context.Background(), application.CarrierImportInput{
		TenantID: tenantID,
		Rows:     []application.CarrierImportRow{validCarrierRow()},
	})
	require.NoError(t, err)
	require.Len(t, out.UpdatedCarrierIDs, 1)
	assert.Equal(t, existingID, out.UpdatedCarrierIDs[0])
}

func TestCarrierImportExecute_CannotCommit(t *testing.T) {
	uc := application.NewCarrierImportUseCase(
		&fakeLookup{},
		carrierapp.NewCreateCarrierUseCase(&carrierRepoStub{}),
		carrierapp.NewUpdateCarrierUseCase(&carrierRepoStub{}),
	)
	_, err := uc.Execute(context.Background(), application.CarrierImportInput{
		TenantID: uuid.New(),
		Rows:     []application.CarrierImportRow{{Name: ""}},
	})
	require.ErrorIs(t, err, dataimportdomain.ErrCannotCommit)
}
