//go:build integration

package infrastructure_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
)

func TestInMemoryPermissionCache_Reload_seesNewRoleFromDB(t *testing.T) {
	ctx := context.Background()

	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("tracking_test"),
		postgres.WithUsername("tracking"),
		postgres.WithPassword("tracking"),
	)
	require.NoError(t, err)
	defer func() { _ = pgContainer.Terminate(ctx) }()

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	defer pool.Close()

	var pingErr error
	for i := 0; i < 15; i++ {
		if pingErr = pool.Ping(ctx); pingErr == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	require.NoError(t, pingErr, "could not connect to test postgres after retries")

	for _, f := range []string{
		"../../../db/migrations/0001_create_tenants.up.sql",
		"../../../db/migrations/0002_create_auth_tables.up.sql",
	} {
		sqlBytes, err := os.ReadFile(f)
		require.NoError(t, err, "read migration %s", f)
		_, err = pool.Exec(ctx, string(sqlBytes))
		require.NoError(t, err, "apply migration %s", f)
	}

	cache := infrastructure.NewInMemoryPermissionCache(pool)
	require.NoError(t, cache.Load(ctx))

	_, err = pool.Exec(ctx, `
		INSERT INTO permissions (code, description)
		VALUES ('b2.integration.test', 'B2 integration test permission')
		ON CONFLICT (code) DO NOTHING
	`)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO roles (name, scope, description)
		VALUES ('b2_integration_role', 'tenant', 'B2 cache reload test')
		ON CONFLICT (name) DO NOTHING
	`)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO role_permissions (role_id, permission_id)
		SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.name = 'b2_integration_role' AND p.code = 'b2.integration.test'
		ON CONFLICT (role_id, permission_id) DO NOTHING
	`)
	require.NoError(t, err)

	require.NoError(t, cache.Reload(ctx))

	perms, err := cache.GetPermissions(ctx, "b2_integration_role")
	require.NoError(t, err)
	assert.Contains(t, perms, "b2.integration.test")
}
