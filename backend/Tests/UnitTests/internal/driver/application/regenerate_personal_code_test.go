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

func TestRegeneratePersonalCodeUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.DriverNotFoundError{}}
	uc := application.NewRegeneratePersonalCodeUseCase(repo, &stubCredRepo{})
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
}

func TestRegeneratePersonalCodeUseCase_CollisionLoop(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	creds := &stubCredRepo{taken: true}
	uc := application.NewRegeneratePersonalCodeUseCase(repo, creds)
	_, err := uc.Execute(context.Background(), tid, did)
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "personal_code", ve.Field)
}

func TestRegeneratePersonalCodeUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewRegeneratePersonalCodeUseCase(repo, &stubCredRepo{})
	code, err := uc.Execute(context.Background(), tid, did)
	require.NoError(t, err)
	assert.Len(t, code, 6)
}
