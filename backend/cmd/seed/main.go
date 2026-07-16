package main

import (
	"context"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

// seed inserts the base roles and permissions required by module 02 (Auth/RBAC).
// Run once after migrations: `go run ./cmd/seed`
// Safe to re-run — uses INSERT ... ON CONFLICT DO NOTHING.
func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is not set")
	}
	dbURL = config.NormalizeDatabaseURLForPgx(dbURL)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	if err := seedRoles(ctx, pool); err != nil {
		log.Fatalf("seedRoles: %v", err)
	}

	log.Println("seed completed successfully")
}

// seedRoles inserts base roles — to be implemented when module 02 is ready.
// Placeholder: roles and permissions DDL must exist (migration 0002) before running.
func seedRoles(ctx context.Context, pool *pgxpool.Pool) error {
	// TODO: implement when module 02 (identity) is complete.
	// Roles: platform_admin, tenant_admin, route_manager, operations, finance, driver, passenger
	// Permissions: grouped by resource + action (e.g. driver.write, financial.read)
	log.Println("seed: no-op (module 02 not yet implemented)")
	return nil
}
