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

func TestUpdateDriverUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.DriverNotFoundError{}}
	uc := application.NewUpdateDriverUseCase(repo)
	name := "X"
	_, err := uc.Execute(context.Background(), application.UpdateDriverInput{
		TenantID: uuid.New(),
		ID:       uuid.New(),
		Name:     &name,
	})
	require.Error(t, err)
}

func TestUpdateDriverUseCase_EmptyName(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewUpdateDriverUseCase(repo)
	empty := "  "
	_, err := uc.Execute(context.Background(), application.UpdateDriverInput{
		TenantID: tid,
		ID:       did,
		Name:     &empty,
	})
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "name", ve.Field)
}

func TestUpdateDriverUseCase_InvalidCoordinates(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewUpdateDriverUseCase(repo)
	lat := 91.0
	lng := 0.0
	_, err := uc.Execute(context.Background(), application.UpdateDriverInput{
		TenantID: tid,
		ID:       did,
		BaseLat:  &lat,
		BaseLng:  &lng,
	})
	require.Error(t, err)
}

func TestUpdateDriverUseCase_DuplicateDocument(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver: sampleDriver(tid, did),
		updateErr: &domain.DuplicateDriverDocumentError{},
	}
	uc := application.NewUpdateDriverUseCase(repo)
	doc := "52998224725"
	_, err := uc.Execute(context.Background(), application.UpdateDriverInput{
		TenantID: tid,
		ID:       did,
		Document: &doc,
	})
	require.Error(t, err)
	var dup *domain.DuplicateDriverDocumentError
	assert.ErrorAs(t, err, &dup)
}

func TestUpdateDriverUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewUpdateDriverUseCase(repo)
	name := "Updated"
	out, err := uc.Execute(context.Background(), application.UpdateDriverInput{
		TenantID: tid,
		ID:       did,
		Name:     &name,
	})
	require.NoError(t, err)
	assert.Equal(t, "Updated", out.Driver.Name)
}
