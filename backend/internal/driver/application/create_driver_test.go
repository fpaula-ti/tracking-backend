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

func validCreateInput(tenantID uuid.UUID) application.CreateDriverInput {
	return application.CreateDriverInput{
		TenantID: tenantID,
		Name:     "New Driver",
		Document: "52998224725",
		Phone:    "11987654321",
		Email:    "driver@test.com",
	}
}

func TestCreateDriverUseCase_EmptyName(t *testing.T) {
	uc := application.NewCreateDriverUseCase(&stubRepo{}, &stubUserRepo{}, &stubCredRepo{})
	in := validCreateInput(uuid.New())
	in.Name = "   "
	_, err := uc.Execute(context.Background(), in)
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "name", ve.Field)
}

func TestCreateDriverUseCase_InvalidCPF(t *testing.T) {
	uc := application.NewCreateDriverUseCase(&stubRepo{}, &stubUserRepo{}, &stubCredRepo{})
	in := validCreateInput(uuid.New())
	in.Document = "123"
	_, err := uc.Execute(context.Background(), in)
	require.Error(t, err)
}

func TestCreateDriverUseCase_DuplicateDocument(t *testing.T) {
	repo := &stubRepo{createAuthErr: &domain.DuplicateDriverDocumentError{}}
	uc := application.NewCreateDriverUseCase(repo, &stubUserRepo{}, &stubCredRepo{})
	_, err := uc.Execute(context.Background(), validCreateInput(uuid.New()))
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

	out, err := uc.Execute(context.Background(), validCreateInput(tid))
	require.NoError(t, err)
	require.NotNil(t, out.Driver)
	assert.Len(t, out.PersonalCode, 6)
}
