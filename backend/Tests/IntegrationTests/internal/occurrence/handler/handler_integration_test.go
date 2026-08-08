//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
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
		"category":    "delay",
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

func TestOccurrence_FullLifecycleHTTP(t *testing.T) {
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

	createRes := postJSON(t, srv.URL+"/api/v1/occurrences", map[string]any{
		"title": "Atraso", "description": "Trânsito", "severity": "medium", "category": "delay",
		"reported_at": time.Now().UTC().Format(time.RFC3339Nano),
	})
	defer createRes.Body.Close()
	require.Equal(t, http.StatusCreated, createRes.StatusCode)
	var created map[string]map[string]any
	require.NoError(t, json.NewDecoder(createRes.Body).Decode(&created))
	id := created["data"]["id"].(string)

	listRes, err := http.Get(srv.URL + "/api/v1/occurrences?status=open&q=Atraso")
	require.NoError(t, err)
	defer listRes.Body.Close()
	require.Equal(t, http.StatusOK, listRes.StatusCode)

	getRes, err := http.Get(srv.URL + "/api/v1/occurrences/" + id)
	require.NoError(t, err)
	defer getRes.Body.Close()
	require.Equal(t, http.StatusOK, getRes.StatusCode)

	putReq, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/occurrences/"+id, bytes.NewReader(mustJSON(t, map[string]any{
		"title": "Atraso grave", "description": "Trânsito intenso", "severity": "high", "category": "delay",
	})))
	putReq.Header.Set("Content-Type", "application/json")
	putRes, err := http.DefaultClient.Do(putReq)
	require.NoError(t, err)
	defer putRes.Body.Close()
	require.Equal(t, http.StatusOK, putRes.StatusCode)

	statusRes := postJSON(t, srv.URL+"/api/v1/occurrences/"+id+"/status", map[string]any{"status": "in_progress"})
	defer statusRes.Body.Close()
	require.Equal(t, http.StatusOK, statusRes.StatusCode)

	evRes := postJSON(t, srv.URL+"/api/v1/occurrences/"+id+"/evidences", map[string]any{"kind": "link", "title": "Boletim"})
	defer evRes.Body.Close()
	require.Equal(t, http.StatusCreated, evRes.StatusCode)

	evList, err := http.Get(srv.URL + "/api/v1/occurrences/" + id + "/evidences")
	require.NoError(t, err)
	defer evList.Body.Close()
	require.Equal(t, http.StatusOK, evList.StatusCode)
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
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
	return integrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative())
}

func seedTenant(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	slug := fmt.Sprintf("occ-%s", id.String()[:8])
	_, err := pool.Exec(context.Background(), `
		INSERT INTO tenants (id, name, legal_name, document, email, slug, destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		VALUES ($1, 'Occ Tenant', 'Occ Tenant', '11222333000181', 'occ@test.com', $2, 'Av. Paulista, 1000, São Paulo, SP', -23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308)
	`, id, slug)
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
