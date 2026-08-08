//go:build integration

package infrastructure_test

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
	occinfra "github.com/FlavioVilaca/tracking/internal/occurrence/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

var sharedPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := integrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping occurrence infrastructure integration tests: %v", err)
		os.Exit(0)
	}
	if err := integrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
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

func requirePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available")
	}
	return sharedPool
}

func seedTenantUser(t *testing.T, pool *pgxpool.Pool) (uuid.UUID, uuid.UUID) {
	t.Helper()
	tenantID := testfixtures.SeedTenant(t, pool, "OccRepo", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	return tenantID, userID
}

func TestRepository_CreateGetListUpdateStatusEvidenceClose(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	repo := occinfra.NewRepository(pool)
	tenantID, userID := seedTenantUser(t, pool)
	now := time.Now().UTC()

	o := &domain.Occurrence{
		ID:          uuid.New(),
		TenantID:    tenantID,
		Code:        "OC-2026-0001",
		Title:       "Colisão",
		Description: "Batida traseira",
		Severity:    domain.SeverityHigh,
		Category:    domain.CategoryCollision,
		Status:      domain.StatusOpen,
		ReportedAt:  now,
		CreatedBy:   userID,
		UpdatedBy:   userID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	require.NoError(t, repo.Create(ctx, o))

	got, err := repo.GetByID(ctx, tenantID, o.ID)
	require.NoError(t, err)
	require.Equal(t, o.Code, got.Code)

	status := domain.StatusInProgress
	rows, total, err := repo.List(ctx, tenantID, domain.ListFilter{
		Status:  &status,
		Query:   "Colis",
		Page:    1,
		PerPage: 10,
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, rows)

	o.Title = "Colisão atualizada"
	require.NoError(t, repo.UpdateOpen(ctx, o))

	reason := "início da apuração"
	changed, err := repo.ChangeStatus(ctx, tenantID, o.ID, domain.StatusInProgress, &reason, userID, now)
	require.NoError(t, err)
	require.Equal(t, domain.StatusInProgress, changed.Status)

	ev := &domain.OccurrenceEvidence{
		ID:           uuid.New(),
		TenantID:     tenantID,
		OccurrenceID: o.ID,
		Kind:         "image",
		Title:        "Foto lateral",
		UploadedBy:   userID,
		CreatedAt:    now,
	}
	require.NoError(t, repo.AddEvidence(ctx, ev))
	evidences, err := repo.ListEvidences(ctx, tenantID, o.ID)
	require.NoError(t, err)
	require.Len(t, evidences, 1)

	closed, err := repo.Close(ctx, tenantID, o.ID, "Encerrado após acordo", userID, now)
	require.NoError(t, err)
	require.Equal(t, domain.StatusClosed, closed.Status)
	require.NotNil(t, closed.FinalReport)

	count, err := repo.CountByTenantYear(ctx, tenantID, now.Year())
	require.NoError(t, err)
	require.GreaterOrEqual(t, count, int64(1))
}

func TestRepository_GetByID_notFound(t *testing.T) {
	pool := requirePool(t)
	repo := occinfra.NewRepository(pool)
	tenantID, _ := seedTenantUser(t, pool)
	_, err := repo.GetByID(context.Background(), tenantID, uuid.New())
	require.ErrorIs(t, err, domain.ErrOccurrenceNotFound)
}

func TestRepository_ChangeStatus_invalidTransition(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	repo := occinfra.NewRepository(pool)
	tenantID, userID := seedTenantUser(t, pool)
	now := time.Now().UTC()
	o := &domain.Occurrence{
		ID: uuid.New(), TenantID: tenantID, Code: "OC-2026-0099", Title: "X", Description: "Y",
		Severity: domain.SeverityLow, Category: domain.CategoryDelay, Status: domain.StatusClosed,
		ReportedAt: now, CreatedBy: userID, UpdatedBy: userID, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, repo.Create(ctx, o))
	_, err := repo.ChangeStatus(ctx, tenantID, o.ID, domain.StatusOpen, nil, userID, now)
	require.ErrorIs(t, err, domain.ErrInvalidTransition)
}

func TestRepository_ListFiltersAndUpdateNotOpen(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	repo := occinfra.NewRepository(pool)
	tenantID, userID := seedTenantUser(t, pool)
	now := time.Now().UTC()

	o := &domain.Occurrence{
		ID: uuid.New(), TenantID: tenantID, Code: "OC-2026-0200", Title: "Polícia", Description: "Blitz",
		Severity: domain.SeverityCritical, Category: domain.CategoryPolice, Status: domain.StatusOpen,
		ReportedAt: now, CreatedBy: userID, UpdatedBy: userID, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, repo.Create(ctx, o))

	sev := domain.SeverityCritical
	cat := domain.CategoryPolice
	st := domain.StatusOpen
	rows, total, err := repo.List(ctx, tenantID, domain.ListFilter{
		Severity: &sev, Category: &cat, Status: &st, Query: "Pol", Page: 1, PerPage: 5,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, rows, 1)

	_, err = repo.ChangeStatus(ctx, tenantID, o.ID, domain.StatusClosed, nil, userID, now)
	require.NoError(t, err)
	o.Title = "Não deve atualizar"
	err = repo.UpdateOpen(ctx, o)
	require.ErrorIs(t, err, domain.ErrOccurrenceNotOpen)
}

func TestRepository_CloseAlreadyClosed(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	repo := occinfra.NewRepository(pool)
	tenantID, userID := seedTenantUser(t, pool)
	now := time.Now().UTC()
	o := &domain.Occurrence{
		ID: uuid.New(), TenantID: tenantID, Code: "OC-2026-0300", Title: "Fechada", Description: "X",
		Severity: domain.SeverityLow, Category: domain.CategoryDelay, Status: domain.StatusOpen,
		ReportedAt: now, CreatedBy: userID, UpdatedBy: userID, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, repo.Create(ctx, o))
	_, err := repo.Close(ctx, tenantID, o.ID, "primeiro fechamento", userID, now)
	require.NoError(t, err)
	_, err = repo.Close(ctx, tenantID, o.ID, "segundo fechamento", userID, now)
	require.ErrorIs(t, err, domain.ErrOccurrenceClosed)
}
