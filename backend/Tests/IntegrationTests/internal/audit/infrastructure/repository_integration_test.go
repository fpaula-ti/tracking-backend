//go:build integration

package infrastructure_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	auditinfra "github.com/FlavioVilaca/tracking/internal/audit/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func auditFreshCNPJ() string {
	return testfixtures.FreshTenantCNPJ()
}

func seedAuditTenantUser(t *testing.T, name string) (tenantID, userID uuid.UUID) {
	t.Helper()
	p := requireSharedPool(t)
	tenantID = testfixtures.SeedTenant(t, p, name, auditFreshCNPJ())
	userID = testfixtures.SeedUser(t, p, tenantID)
	return tenantID, userID
}

func TestRepository_Insert_minimalAndGetByID(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, userID := seedAuditTenantUser(t, "AuditRepoA")
	repo := auditinfra.NewRepository(pool)

	ctx := context.Background()
	id, err := repo.Insert(ctx, auditdomain.Event{
		TenantID:    &tenantID,
		ActorUserID: userID,
		ActorRole:   "tenant_admin",
		Action:      "create",
		EntityType:  "route",
		DiffJSON:    json.RawMessage(`{}`),
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)

	al, err := repo.GetByID(ctx, id)
	require.NoError(t, err)
	require.Equal(t, id, al.ID)
	require.NotNil(t, al.TenantID)
	require.Equal(t, tenantID, *al.TenantID)
}

func TestRepository_Insert_allOptionalFields(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, userID := seedAuditTenantUser(t, "AuditRepoB")
	entityID := uuid.New()
	repo := auditinfra.NewRepository(pool)
	ctx := context.Background()

	id, err := repo.Insert(ctx, auditdomain.Event{
		TenantID:      &tenantID,
		ActorUserID:   userID,
		ActorRole:     "tenant_admin",
		Action:        "update",
		EntityType:    "route",
		EntityID:      &entityID,
		DiffJSON:      json.RawMessage(`{"x":1}`),
		CorrelationID: "corr-abc",
		IPUA:          "10.0.0.1",
		TraceID:       "trace-xyz",
	})
	require.NoError(t, err)

	al, err := repo.GetByID(ctx, id)
	require.NoError(t, err)
	require.NotNil(t, al.EntityID)
	require.Equal(t, entityID, *al.EntityID)
	require.NotNil(t, al.CorrelationID)
	require.Equal(t, "corr-abc", *al.CorrelationID)
	require.NotNil(t, al.IPUA)
	require.Equal(t, "10.0.0.1", *al.IPUA)
	require.NotNil(t, al.TraceID)
	require.Equal(t, "trace-xyz", *al.TraceID)
}

func TestRepository_GetByID_notFound(t *testing.T) {
	pool := requireSharedPool(t)
	repo := auditinfra.NewRepository(pool)
	_, err := repo.GetByID(context.Background(), uuid.New())
	require.ErrorIs(t, err, auditdomain.ErrAuditLogNotFound)
}

func TestRepository_List_scopeTenantAndFilters(t *testing.T) {
	pool := requireSharedPool(t)
	tenantA, userA := seedAuditTenantUser(t, "AuditListA")
	tenantB, userB := seedAuditTenantUser(t, "AuditListB")
	repo := auditinfra.NewRepository(pool)
	ctx := context.Background()

	tsEarly := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	tsMid := time.Date(2026, 4, 15, 10, 0, 0, 0, time.UTC)
	tsLate := time.Date(2026, 4, 30, 10, 0, 0, 0, time.UTC)

	insertWithTS := func(tenantID, actorID uuid.UUID, action, entityType string, ts time.Time) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		err := pool.QueryRow(ctx, `
			INSERT INTO audit_logs (ts, tenant_id, actor_user_id, actor_role, action, entity_type, diff_json)
			VALUES ($1, $2, $3, 'tenant_admin', $4, $5, '{}'::jsonb)
			RETURNING id
		`, ts, tenantID, actorID, action, entityType).Scan(&id)
		require.NoError(t, err)
		return id
	}

	idRoute := insertWithTS(tenantA, userA, "update", "route", tsMid)
	insertWithTS(tenantA, userA, "create", "passenger", tsEarly)
	insertWithTS(tenantB, userB, "update", "route", tsLate)

	scope := tenantA
	items, total, err := repo.List(ctx, auditdomain.ListFilter{ScopeTenantID: &scope}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, items, 2)

	entityType := "route"
	action := "update"
	items, total, err = repo.List(ctx, auditdomain.ListFilter{
		ScopeTenantID: &scope,
		EntityType:    &entityType,
		Action:        &action,
	}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, idRoute, items[0].ID)

	from := tsMid.Add(-time.Hour)
	to := tsMid.Add(time.Hour)
	items, total, err = repo.List(ctx, auditdomain.ListFilter{
		ScopeTenantID: &scope,
		FromTS:        &from,
		ToTS:          &to,
	}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)

	actor := userA
	items, total, err = repo.List(ctx, auditdomain.ListFilter{
		ScopeTenantID: &scope,
		ActorUserID:   &actor,
	}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)

	filterTenant := tenantB
	items, total, err = repo.List(ctx, auditdomain.ListFilter{FilterTenantID: &filterTenant}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, tenantB, *items[0].TenantID)
}

func TestRepository_List_pagination(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, userID := seedAuditTenantUser(t, "AuditPage")
	repo := auditinfra.NewRepository(pool)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		_, err := repo.Insert(ctx, auditdomain.Event{
			TenantID: &tenantID, ActorUserID: userID, ActorRole: "tenant_admin",
			Action: "create", EntityType: "route", DiffJSON: json.RawMessage(`{}`),
		})
		require.NoError(t, err)
	}

	scope := tenantID
	items, total, err := repo.List(ctx, auditdomain.ListFilter{ScopeTenantID: &scope}, 1, 2)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, items, 2)

	items, total, err = repo.List(ctx, auditdomain.ListFilter{ScopeTenantID: &scope}, 2, 2)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, items, 1)
}

func TestRepository_Insert_platformEventNilTenant(t *testing.T) {
	pool := requireSharedPool(t)
	_, userID := seedAuditTenantUser(t, "AuditPlat")
	repo := auditinfra.NewRepository(pool)
	ctx := context.Background()

	uid := userID
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, name, email, status)
		VALUES ($1, NULL, 'Plat', $2, 'active')
		ON CONFLICT DO NOTHING
	`, uid, "plat-audit-"+uid.String()[:8]+"@test.com")
	require.NoError(t, err)

	id, err := repo.Insert(ctx, auditdomain.Event{
		TenantID:    nil,
		ActorUserID: uid,
		ActorRole:   "platform_admin",
		Action:      "create",
		EntityType:  "tenant",
		DiffJSON:    json.RawMessage(`{}`),
	})
	require.NoError(t, err)

	al, err := repo.GetByID(ctx, id)
	require.NoError(t, err)
	require.Nil(t, al.TenantID)
}
