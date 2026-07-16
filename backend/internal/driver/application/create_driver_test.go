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

func TestCreateDriverUseCase_EmptyName(t *testing.T) {
	uc := application.NewCreateDriverUseCase(&stubRepo{}, &stubUserRepo{}, &stubCredRepo{})
	_, err := uc.Execute(context.Background(), application.CreateDriverInput{
		TenantID: uuid.New(),
		Name:     "   ",
	})
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "name", ve.Field)
}

func TestCreateDriverUseCase_InvalidBaseCoordinates(t *testing.T) {
	uc := application.NewCreateDriverUseCase(&stubRepo{}, &stubUserRepo{}, &stubCredRepo{})
	lat := 10.0
	_, err := uc.Execute(context.Background(), application.CreateDriverInput{
		TenantID: uuid.New(),
		Name:     "Driver",
		BaseLat:  &lat,
	})
	require.Error(t, err)
}

func TestCreateDriverUseCase_DuplicateDocument(t *testing.T) {
	repo := &stubRepo{createAuthErr: &domain.DuplicateDriverDocumentError{}}
	uc := application.NewCreateDriverUseCase(repo, &stubUserRepo{}, &stubCredRepo{})
	doc := "12345678901"
	_, err := uc.Execute(context.Background(), application.CreateDriverInput{
		TenantID: uuid.New(),
		Name:     "Dup",
		Document: &doc,
	})
	require.Error(t, err)
	var dup *domain.DuplicateDriverDocumentError
	assert.ErrorAs(t, err, &dup)
}

func TestCreateDriverUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		createAuthOut: domain.CreateDriverAuthOutput{DriverID: did, UserID: uuid.New()},
		getDriver:     sampleDriver(tid, did),
	}
	uc := application.NewCreateDriverUseCase(repo, &stubUserRepo{}, &stubCredRepo{})

	out, err := uc.Execute(context.Background(), application.CreateDriverInput{
		TenantID: tid,
		Name:     "New Driver",
	})
	require.NoError(t, err)
	require.NotNil(t, out.Driver)
	assert.Len(t, out.PersonalCode, 6)
}
