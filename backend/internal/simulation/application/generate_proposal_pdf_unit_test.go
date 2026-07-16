package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/simulation/application"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

type fakeRenderer struct{}

func (fakeRenderer) RenderInternal(context.Context, domain.RouteSimulation, domain.SimulationResult) ([]byte, error) {
	return []byte("internal"), nil
}
func (fakeRenderer) RenderFactory(context.Context, domain.RouteSimulation, domain.SimulationResult) ([]byte, error) {
	return []byte("factory"), nil
}

type fakeStorage struct {
	keys []string
}

func (f *fakeStorage) Put(_ context.Context, key string, _ []byte, _ string) error {
	f.keys = append(f.keys, key)
	return nil
}
func (f *fakeStorage) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://example/" + key, nil
}

func TestGenerateProposalPDFUseCase(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	repo := &fakeRepo{
		sims: map[uuid.UUID]*domain.RouteSimulation{simID: {ID: simID, TenantID: tenantID}},
		result: &domain.SimulationResult{TenantID: tenantID, SimulationID: simID},
	}
	storage := &fakeStorage{}
	uc := application.NewGenerateProposalPDFUseCase(repo, fakeRenderer{}, storage)
	out, err := uc.Execute(context.Background(), tenantID, simID)
	require.NoError(t, err)
	assert.Contains(t, out.InternalPDFURL, "internal.pdf")
	assert.Contains(t, out.FactoryPDFURL, "factory.pdf")
	assert.Len(t, storage.keys, 2)
}
