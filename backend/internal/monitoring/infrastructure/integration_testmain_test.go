//go:build integration

package infrastructure

import (
	"context"
	"log"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"

	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

var (
	sharedPool        *pgxpool.Pool
	sharedPGContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, pgContainer, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping monitoring infrastructure integration tests: %v", err)
		os.Exit(0)
	}
	sharedPGContainer = pgContainer
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}
	sharedPool = pool

	code := m.Run()

	pool.Close()
	_ = pgContainer.Terminate(ctx)
	os.Exit(code)
}

func requireSharedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	return sharedPool
}
