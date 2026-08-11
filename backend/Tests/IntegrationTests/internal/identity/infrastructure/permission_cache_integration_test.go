//go:build integration

package infrastructure_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
)

func TestInMemoryPermissionCache_Reload_seesNewRoleFromDB(t *testing.T) {
	ctx := context.Background()
	pool := requireSharedPool(t)

	cache := infrastructure.NewInMemoryPermissionCache(pool)
	require.NoError(t, cache.Load(ctx))

	_, err := pool.Exec(ctx, `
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
