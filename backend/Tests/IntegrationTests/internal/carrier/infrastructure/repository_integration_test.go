//go:build integration

package infrastructure_test

import (
	"context"
	"log"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
	carrierinfra "github.com/FlavioVilaca/tracking/internal/carrier/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

var sharedPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping carrier infrastructure integration tests: %v", err)
		os.Exit(0)
	}
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		pool.Close()
		_ = container.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}
	sharedPool = pool
	code := m.Run()
	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

func TestRepository_CRUD(t *testing.T) {
	if sharedPool == nil {
		t.Skip("postgres not available")
	}
	repo := carrierinfra.NewRepository(sharedPool)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, sharedPool, "repo-carrier", testfixtures.FreshTenantCNPJ())
	cnpj := testfixtures.FreshCarrierCNPJ()

	c := &domain.Carrier{
		ID:                  uuid.New(),
		TenantID:            tenantID,
		Name:                "Repo Carrier",
		LegalName:           "Repo Carrier LTDA",
		Document:            cnpj,
		ContactName:         "Ana",
		Phone:               "5511987654321",
		BaseAddress:         "Distrito Industrial, Manaus, AM",
		BaseLat:             -3.118,
		BaseLng:             -60.020,
		ContractedVehicles:  1,
		SeatsPerVehicle:     40,
		ContractRoutesCount: 5,
		ContractClosedValue: "100000.00",
		Currency:            "BRL",
		Status:              domain.CarrierStatusActive,
	}
	require.NoError(t, repo.Create(ctx, c))

	got, err := repo.GetByID(ctx, tenantID, c.ID)
	require.NoError(t, err)
	assert.Equal(t, cnpj, got.Document)

	rows, total, err := repo.List(ctx, domain.CarrierFilter{TenantID: tenantID, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Len(t, rows, 1)

	c.Name = "Updated Repo"
	require.NoError(t, repo.Update(ctx, c))
	got, err = repo.GetByID(ctx, tenantID, c.ID)
	require.NoError(t, err)
	assert.Equal(t, "Updated Repo", got.Name)

	require.NoError(t, repo.UpdateStatus(ctx, tenantID, c.ID, domain.CarrierStatusInactive))
	got, err = repo.GetByID(ctx, tenantID, c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.CarrierStatusInactive, got.Status)

	dup := &domain.Carrier{
		ID: uuid.New(), TenantID: tenantID, Name: "Dup", LegalName: "Dup LTDA",
		Document: cnpj, ContactName: "X", Phone: "5511999999999",
		BaseAddress: "Distrito Industrial, Manaus, AM", BaseLat: -3.118, BaseLng: -60.020,
		ContractedVehicles: 1, SeatsPerVehicle: 40, ContractRoutesCount: 1,
		ContractClosedValue: "1.00", Currency: "BRL", Status: domain.CarrierStatusActive,
	}
	err = repo.Create(ctx, dup)
	var dupErr *domain.DuplicateCarrierDocumentError
	require.ErrorAs(t, err, &dupErr)

	_, err = repo.GetByID(ctx, tenantID, uuid.New())
	var nfErr *domain.CarrierNotFoundError
	require.ErrorAs(t, err, &nfErr)
}
