package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
	driverapp "github.com/FlavioVilaca/tracking/internal/driver/application"
)

func TestDriverImportPreview_DuplicateInFile_Blocks(t *testing.T) {
	uc := application.NewDriverImportUseCase(
		&fakeLookup{},
		driverapp.NewCreateDriverUseCase(nil, nil, nil),
		driverapp.NewUpdateDriverUseCase(nil),
	)
	doc := "529.982.247-36"
	out, err := uc.Preview(context.Background(), application.DriverImportInput{
		TenantID: uuid.New(),
		Rows: []application.DriverImportRow{
			{Name: "A", Document: &doc, Phone: strPtr("11987654321"), Email: strPtr("a@test.com")},
			{Name: "B", Document: strPtr("52998224736"), Phone: strPtr("11987654322"), Email: strPtr("b@test.com")},
		},
	})
	require.NoError(t, err)
	assert.False(t, out.CanCommit)
}

func TestDriverImportPreview_MissingName_Blocks(t *testing.T) {
	uc := application.NewDriverImportUseCase(
		&fakeLookup{},
		driverapp.NewCreateDriverUseCase(nil, nil, nil),
		driverapp.NewUpdateDriverUseCase(nil),
	)
	out, err := uc.Preview(context.Background(), application.DriverImportInput{
		TenantID: uuid.New(),
		Rows:     []application.DriverImportRow{{Name: ""}},
	})
	require.NoError(t, err)
	assert.False(t, out.CanCommit)
}

func strPtr(v string) *string {
	s := v
	return &s
}
