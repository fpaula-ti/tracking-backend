//go:build integration

package infrastructure_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
)

func setupDeviceTokenPool(t *testing.T) (*pgxpool.Pool, uuid.UUID, uuid.UUID, func()) {
	t.Helper()
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := uuid.New()
	userID := uuid.New()
	doc := strings.ReplaceAll(tenantID.String(), "-", "")[:14]
	slug := fmt.Sprintf("tokens-%s", tenantID.String()[:8])
	_, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name, legal_name, document, email, phone, slug, destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		VALUES ($1, 'Push Tenant', 'Push Tenant LTDA', $2, $3, '11999990001', $4, 'Av. Paulista, 1000, São Paulo, SP', -23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308)`,
		tenantID, doc, "tokens-"+tenantID.String()[:8]+"@test.local", slug,
	)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, name, status) VALUES ($1, $2, 'Token User', 'active')`,
		userID, tenantID,
	)
	require.NoError(t, err)

	return pool, tenantID, userID, func() {}
}

func TestDeviceTokenRepository_ListPassengerFCMTokensByUser(t *testing.T) {
	pool, tenantID, userID, cleanup := setupDeviceTokenPool(t)
	defer cleanup()

	repo := identityinfra.NewDeviceTokenRepository(pool)
	ctx := context.Background()

	toks, err := repo.ListPassengerFCMTokensByUser(ctx, tenantID, userID)
	require.NoError(t, err)
	require.Empty(t, toks)

	require.NoError(t, repo.UpsertPassengerToken(ctx, &identitydomain.DeviceToken{
		UserID:   userID,
		TenantID: tenantID,
		FCMToken: "passenger-fcm-token",
		Platform: identitydomain.PlatformAndroid,
	}))

	toks, err = repo.ListPassengerFCMTokensByUser(ctx, tenantID, userID)
	require.NoError(t, err)
	require.Equal(t, []string{"passenger-fcm-token"}, toks)

	require.NoError(t, repo.UpsertPassengerToken(ctx, &identitydomain.DeviceToken{
		UserID:   userID,
		TenantID: tenantID,
		FCMToken: "passenger-fcm-token-rotated",
		Platform: identitydomain.PlatformAndroid,
	}))

	toks, err = repo.ListPassengerFCMTokensByUser(ctx, tenantID, userID)
	require.NoError(t, err)
	require.Equal(t, []string{"passenger-fcm-token-rotated"}, toks)
}

func TestDeviceTokenRepository_ListDriverFCMTokensByUser(t *testing.T) {
	pool, tenantID, userID, cleanup := setupDeviceTokenPool(t)
	defer cleanup()

	repo := identityinfra.NewDeviceTokenRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.UpsertDriverToken(ctx, &identitydomain.DeviceToken{
		UserID:   userID,
		TenantID: tenantID,
		FCMToken: "driver-fcm-a",
		Platform: identitydomain.PlatformAndroid,
	}))
	require.NoError(t, repo.UpsertDriverToken(ctx, &identitydomain.DeviceToken{
		UserID:   userID,
		TenantID: tenantID,
		FCMToken: "driver-fcm-b",
		Platform: identitydomain.PlatformAndroid,
	}))

	toks, err := repo.ListDriverFCMTokensByUser(ctx, tenantID, userID)
	require.NoError(t, err)
	require.Len(t, toks, 2)
}
