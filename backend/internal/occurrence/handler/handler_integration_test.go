//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	occapp "github.com/FlavioVilaca/tracking/internal/occurrence/application"
	occhandler "github.com/FlavioVilaca/tracking/internal/occurrence/handler"
	occinfra "github.com/FlavioVilaca/tracking/internal/occurrence/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type allowAllPerm struct{}

func (allowAllPerm) GetPermissions(context.Context, string) ([]string, error) {
	return []string{"*"}, nil
}
func (allowAllPerm) HasPermission(context.Context, string, string) (bool, error) { return true, nil }

func TestOccurrence_CreateAndClose(t *testing.T) {
	ctx := context.Background()
	pool, container := startDB(t, ctx)
	defer pool.Close()
	defer func() { _ = container.Terminate(ctx) }()

	tenantID := seedTenant(t, pool)
	userID := seedUser(t, pool, tenantID)

	repo := occinfra.NewRepository(pool)
	h := occhandler.New(
		occapp.NewCreateOccurrenceUseCase(repo),
		occapp.NewUpdateOccurrenceUseCase(repo),
		occapp.NewChangeStatusUseCase(repo),
		occapp.NewReadOccurrenceUseCase(repo),
		occapp.NewEvidenceUseCase(repo),
		occapp.NewCloseOccurrenceUseCase(repo),
		allowAllPerm{},
	)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			c := middleware.WithTenantID(req.Context(), tenantID)
			c = middleware.WithUserID(c, userID)
			c = middleware.WithUserRole(c, "tenant_admin")
			next.ServeHTTP(w, req.WithContext(c))
		})
	})
	r.Mount("/api/v1/occurrences", h.Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	body := map[string]any{
		"title":       "Pane no eixo traseiro",
		"description": "Paragem não planeada durante operação",
		"severity":    "high",
		"category":    "mechanical",
		"reported_at": time.Now().UTC().Format(time.RFC3339Nano),
	}
	res := postJSON(t, srv.URL+"/api/v1/occurrences", body)
	defer res.Body.Close()
	require.Equal(t, http.StatusCreated, res.StatusCode)

	var created map[string]map[string]any
	require.NoError(t, json.NewDecoder(res.Body).Decode(&created))
	id := created["data"]["id"].(string)

	closeRes := postJSON(t, srv.URL+"/api/v1/occurrences/"+id+"/close", map[string]any{
		"final_report": "Ocorrência encerrada após reparo em oficina",
	})
	defer closeRes.Body.Close()
	require.Equal(t, http.StatusOK, closeRes.StatusCode)
}

func postJSON(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return res
}

func startDB(t *testing.T, ctx context.Context) (*pgxpool.Pool, testcontainers.Container) {
	t.Helper()
	pool, container, err := integrationtest.StartPostgresContainer(ctx)
	require.NoError(t, err)
	require.NoError(t, applyMigrations(ctx, pool))
	return pool, container
}

func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	files := []string{
		"0001_create_tenants.up.sql",
		"0002_create_auth_tables.up.sql",
		"0005_create_clients_tables.up.sql",
		"0006_create_vehicles_tables.up.sql",
		"0007_create_drivers_tables.up.sql",
		"0026_create_operational_cost_events.up.sql",
		"0050_create_occurrences.up.sql",
		"0051_create_occurrence_evidences_status_changes.up.sql",
		"0052_seed_occurrence_permissions.up.sql",
		"0053_operational_cost_occurrence_id_idx.up.sql",
	}
	_, current, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(current), "..", "..", "..", ".."))
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, filepath.Join(root, "backend", "db", "migrations", f))
	}
	return integrationtest.ApplyMigrations(ctx, pool, paths)
}

func seedTenant(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO tenants (id, name, legal_name, document, email, status, timezone)
		VALUES ($1, 'Occ Tenant', 'Occ Tenant', '11222333000181', 'occ@test.com', 'active', 'America/Sao_Paulo')
	`, id)
	require.NoError(t, err)
	return id
}

func seedUser(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO users (id, tenant_id, name, email, status)
		VALUES ($1, $2, 'Occ User', 'occ.user@test.com', 'active')
	`, id, tenantID)
	require.NoError(t, err)
	return id
}
