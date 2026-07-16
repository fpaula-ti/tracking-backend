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
	sharedPool      *pgxpool.Pool
	sharedContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping routeexecution infrastructure integration tests: %v", err)
		os.Exit(0)
	}
	sharedContainer = container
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

func setupPool(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	return sharedPool, func() {}
}
