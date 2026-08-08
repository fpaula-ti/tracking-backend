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

func validUpdateInput(tenantID, id uuid.UUID) application.UpdateDriverInput {
	return application.UpdateDriverInput{
		TenantID: tenantID,
		ID:       id,
		Name:     "Updated",
		Document: "52998224725",
		Phone:    "11987654321",
		Email:    "updated@test.com",
	}
}

func TestUpdateDriverUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.DriverNotFoundError{}}
	uc := application.NewUpdateDriverUseCase(repo)
	_, err := uc.Execute(context.Background(), validUpdateInput(uuid.New(), uuid.New()))
	require.Error(t, err)
}

func TestUpdateDriverUseCase_EmptyName(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewUpdateDriverUseCase(repo)
	in := validUpdateInput(tid, did)
	in.Name = "  "
	_, err := uc.Execute(context.Background(), in)
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "name", ve.Field)
}

func TestUpdateDriverUseCase_DuplicateDocument(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver: sampleDriver(tid, did),
		updateErr: &domain.DuplicateDriverDocumentError{},
	}
	uc := application.NewUpdateDriverUseCase(repo)
	_, err := uc.Execute(context.Background(), validUpdateInput(tid, did))
	require.Error(t, err)
	var dup *domain.DuplicateDriverDocumentError
	assert.ErrorAs(t, err, &dup)
}

func TestUpdateDriverUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewUpdateDriverUseCase(repo)
	out, err := uc.Execute(context.Background(), validUpdateInput(tid, did))
	require.NoError(t, err)
	assert.Equal(t, "Updated", out.Driver.Name)
}
