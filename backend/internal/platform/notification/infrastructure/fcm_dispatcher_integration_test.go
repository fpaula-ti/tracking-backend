//go:build integration

package infrastructure_test

import (
	"context"
	"testing"
	"time"

	"firebase.google.com/go/v4/messaging"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
	notifinfra "github.com/FlavioVilaca/tracking/internal/platform/notification/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

type recordingMessaging struct {
	last messaging.MulticastMessage
}

func (r *recordingMessaging) SendEachForMulticast(_ context.Context, message *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
	r.last = *message
	return &messaging.BatchResponse{}, nil
}

func setupPushIntegrationPool(t *testing.T) (*pgxpool.Pool, uuid.UUID, uuid.UUID, func()) {
	t.Helper()
	ctx := context.Background()
	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("tracking_test"),
		postgres.WithUsername("tracking"),
		postgres.WithPassword("tracking"),
	)
	require.NoError(t, err)

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)

	var pingErr error
	for i := 0; i < 15; i++ {
		if pingErr = pool.Ping(ctx); pingErr == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	require.NoError(t, pingErr)

	require.NoError(t, testfixtures.ApplyTrackingMigrations(ctx, pool))

	tenantID := uuid.New()
	userID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO tenants (
			id, name, legal_name, document, email, phone, slug,
			address_street, address_number, address_city, address_state, address_zip,
			lat, lng, status, timezone, ibge_municipio_id
		) VALUES (
			$1, 'Push', 'Push LTDA', '11222333000199', 'push@test.local', '11999990000', 'push-tenant',
			'Rua Push', '1', 'São Paulo', 'SP', '01310100',
			-23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308
		)`, tenantID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, status) VALUES ($1, $2, 'Pax', 'active')`, userID, tenantID)
	require.NoError(t, err)

	cleanup := func() {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
	}
	return pool, tenantID, userID, cleanup
}

func TestFCMPushDispatcher_SendRouteChangeToPassengers_postgresTokens(t *testing.T) {
	t.Parallel()
	pool, tenantID, userID, cleanup := setupPushIntegrationPool(t)
	defer cleanup()

	ctx := context.Background()
	tokenRepo := identityinfra.NewDeviceTokenRepository(pool)
	require.NoError(t, tokenRepo.UpsertPassengerToken(ctx, &identitydomain.DeviceToken{
		UserID:   userID,
		TenantID: tenantID,
		FCMToken: "integration-passenger-token",
		Platform: identitydomain.PlatformAndroid,
	}))

	rec := &recordingMessaging{}
	d := notifinfra.NewFCMPushDispatcher(notifinfra.FCMPushDispatcherConfig{
		MessagingClient: rec,
		Tokens:          tokenRepo,
	})

	effective := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, d.SendRouteChangeToPassengers(ctx, tenantID, []uuid.UUID{userID}, notifdomain.RouteChangeParams{
		EffectiveDate: effective,
		RouteName:     "Integração",
	}))

	require.Len(t, rec.last.Tokens, 1)
	require.Equal(t, "integration-passenger-token", rec.last.Tokens[0])
	require.Contains(t, rec.last.Data["route_update_message"], "Integração")
}

func TestFCMPushDispatcher_SendRouteChangeToDrivers_postgresTokens(t *testing.T) {
	t.Parallel()
	pool, tenantID, userID, cleanup := setupPushIntegrationPool(t)
	defer cleanup()

	ctx := context.Background()
	tokenRepo := identityinfra.NewDeviceTokenRepository(pool)
	require.NoError(t, tokenRepo.UpsertDriverToken(ctx, &identitydomain.DeviceToken{
		UserID:   userID,
		TenantID: tenantID,
		FCMToken: "integration-driver-token",
		Platform: identitydomain.PlatformAndroid,
	}))

	rec := &recordingMessaging{}
	d := notifinfra.NewFCMPushDispatcher(notifinfra.FCMPushDispatcherConfig{
		MessagingClient: rec,
		Tokens:          tokenRepo,
	})

	require.NoError(t, d.SendRouteChangeToDrivers(ctx, tenantID, []uuid.UUID{userID}, notifdomain.RouteChangeParams{
		EffectiveDate: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
		RouteName:     "Motorista",
	}))

	require.Equal(t, []string{"integration-driver-token"}, rec.last.Tokens)
}

func TestDeviceTokenRepository_ListPassengerFCMTokensByUser_integration(t *testing.T) {
	t.Parallel()
	pool, tenantID, userID, cleanup := setupPushIntegrationPool(t)
	defer cleanup()

	ctx := context.Background()
	repo := identityinfra.NewDeviceTokenRepository(pool)

	toks, err := repo.ListPassengerFCMTokensByUser(ctx, tenantID, userID)
	require.NoError(t, err)
	require.Empty(t, toks)

	require.NoError(t, repo.UpsertPassengerToken(ctx, &identitydomain.DeviceToken{
		UserID: userID, TenantID: tenantID, FCMToken: "pax-tok", Platform: identitydomain.PlatformAndroid,
	}))

	toks, err = repo.ListPassengerFCMTokensByUser(ctx, tenantID, userID)
	require.NoError(t, err)
	require.Equal(t, []string{"pax-tok"}, toks)
}
