package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

type fakeActivationRepoGen struct {
	codeSet bool
}

func (f *fakeActivationRepoGen) Create(context.Context, *domain.PassengerActivation) error { return nil }
func (f *fakeActivationRepoGen) GetByUserID(context.Context, uuid.UUID) (*domain.PassengerActivation, error) {
	return nil, domain.ErrActivationCodeUsed
}
func (f *fakeActivationRepoGen) FindByActivationCode(context.Context, string) (*domain.PassengerActivation, error) {
	return nil, domain.ErrActivationCodeUsed
}
func (f *fakeActivationRepoGen) Activate(context.Context, uuid.UUID) error { return nil }
func (f *fakeActivationRepoGen) SetActivationCode(_ context.Context, _ uuid.UUID, _ string) error {
	f.codeSet = true
	return nil
}

func TestGenerateActivationCode_StoresHash(t *testing.T) {
	repo := &fakeActivationRepoGen{}
	raw, err := application.GenerateActivationCode(context.Background(), uuid.New(), repo)
	require.NoError(t, err)
	require.Len(t, raw, 6)
	assert.True(t, repo.codeSet)
}
