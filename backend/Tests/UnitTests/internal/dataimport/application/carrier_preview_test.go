package application_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
)

func TestCarrierImportPreview_duplicateDocumentBlocks(t *testing.T) {
	cv, sv, cr := 2, 44, 10
	uc := application.NewCarrierImportUseCase(nil, nil, nil)
	out, err := uc.Preview(context.Background(), application.CarrierImportInput{
		Rows: []application.CarrierImportRow{
			{
				Name: "A", LegalName: "A LTDA", Document: "11.222.333/0001-81",
				ContactName: "Contato", Phone: "5511999999999",
				ContractedVehicles: &cv, SeatsPerVehicle: &sv, ContractRoutesCount: &cr,
				ContractClosedValue: "150000",
			},
			{
				Name: "B", LegalName: "B LTDA", Document: "11222333000181",
				ContactName: "Contato", Phone: "5511999999999",
				ContractedVehicles: &cv, SeatsPerVehicle: &sv, ContractRoutesCount: &cr,
				ContractClosedValue: "150000",
			},
		},
	})
	require.NoError(t, err)
	require.False(t, out.CanCommit)
}

func TestCarrierImportPreview_ValidRow_CanCommit(t *testing.T) {
	cv, sv, cr := 2, 44, 10
	uc := application.NewCarrierImportUseCase(nil, nil, nil)
	out, err := uc.Preview(context.Background(), application.CarrierImportInput{
		Rows: []application.CarrierImportRow{{
			Name: "A", LegalName: "A LTDA", Document: "11.222.333/0001-81",
			ContactName: "Contato", Phone: "5511999999999",
			ContractedVehicles: &cv, SeatsPerVehicle: &sv, ContractRoutesCount: &cr,
			ContractClosedValue: "150000",
		}},
	})
	require.NoError(t, err)
	require.True(t, out.CanCommit)
}
