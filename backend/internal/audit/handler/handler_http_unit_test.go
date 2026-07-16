package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auditapp "github.com/FlavioVilaca/tracking/internal/audit/application"
	audithandler "github.com/FlavioVilaca/tracking/internal/audit/handler"
	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type stubAuditRepo struct {
	listFilter auditdomain.ListFilter
	listPage   int
	listPer    int
	listItems  []auditdomain.AuditLog
	listTotal  int64
	listErr    error
	getLog     auditdomain.AuditLog
	getErr     error
}

func (s *stubAuditRepo) Insert(context.Context, auditdomain.Event) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (s *stubAuditRepo) List(_ context.Context, f auditdomain.ListFilter, page, perPage int) ([]auditdomain.AuditLog, int64, error) {
	s.listFilter = f
	s.listPage = page
	s.listPer = perPage
	if s.listErr != nil {
		return nil, 0, s.listErr
	}
	return s.listItems, s.listTotal, nil
}

func (s *stubAuditRepo) GetByID(context.Context, uuid.UUID) (auditdomain.AuditLog, error) {
	if s.getErr != nil {
		return auditdomain.AuditLog{}, s.getErr
	}
	return s.getLog, nil
}

type stubSyncRecorder struct {
	repo *stubAuditRepo
}

func (s *stubSyncRecorder) Record(context.Context, auditdomain.Event) {}

func (s *stubSyncRecorder) RecordSync(ctx context.Context, ev auditdomain.Event) (uuid.UUID, error) {
	return s.repo.Insert(ctx, ev)
}

func auditAuthMW(tenantID *uuid.UUID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithUserID(r.Context(), userID)
			ctx = middleware.WithUserRole(ctx, role)
			if tenantID != nil {
				ctx = middleware.WithTenantID(ctx, *tenantID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func newAuditTestHandler(repo *stubAuditRepo) *audithandler.Handler {
	sync := &stubSyncRecorder{repo: repo}
	return audithandler.New(
		auditapp.NewListAuditLogsUseCase(repo),
		auditapp.NewGetAuditLogUseCase(repo),
		auditapp.NewRequestAuditExportUseCase(sync),
	)
}

func TestHandler_List_tenantAdminForbiddenWithoutTenant(t *testing.T) {
	t.Parallel()
	h := newAuditTestHandler(&stubAuditRepo{})
	r := chi.NewRouter()
	r.With(auditAuthMW(nil, uuid.New(), "tenant_admin")).Get("/audit-logs", h.List)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestHandler_List_invalidTenantIDQuery(t *testing.T) {
	t.Parallel()
	h := newAuditTestHandler(&stubAuditRepo{})
	r := chi.NewRouter()
	r.With(auditAuthMW(nil, uuid.New(), "platform_admin")).Get("/audit-logs", h.List)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs?tenant_id=not-uuid", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_List_invalidActorUserID(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Get("/audit-logs", h.List)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs?actor_user_id=bad", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_List_invalidFromTS(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Get("/audit-logs", h.List)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs?from_ts=not-a-date", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_List_invalidToTS(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Get("/audit-logs", h.List)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs?to_ts=not-a-date", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_List_passesFiltersToUseCase(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	actorID := uuid.New()
	filterTenant := uuid.New()
	repo := &stubAuditRepo{listItems: nil, listTotal: 0}
	h := newAuditTestHandler(repo)
	r := chi.NewRouter()
	r.With(auditAuthMW(&filterTenant, actorID, "platform_admin")).Get("/audit-logs", h.List)

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	to := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	url := "/audit-logs?tenant_id=" + tid.String() +
		"&entity_type=route&action=update&actor_user_id=" + actorID.String() +
		"&from_ts=" + from + "&to_ts=" + to + "&page=2&per_page=5"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, repo.listFilter.FilterTenantID)
	require.Equal(t, tid, *repo.listFilter.FilterTenantID)
	require.NotNil(t, repo.listFilter.EntityType)
	require.Equal(t, "route", *repo.listFilter.EntityType)
	require.NotNil(t, repo.listFilter.Action)
	require.Equal(t, "update", *repo.listFilter.Action)
	require.NotNil(t, repo.listFilter.ActorUserID)
	require.Equal(t, actorID, *repo.listFilter.ActorUserID)
	require.NotNil(t, repo.listFilter.FromTS)
	require.NotNil(t, repo.listFilter.ToTS)
	require.Equal(t, 2, repo.listPage)
	require.Equal(t, 5, repo.listPer)
}

func TestHandler_List_tenantScopeFromJWT(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	repo := &stubAuditRepo{}
	h := newAuditTestHandler(repo)
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Get("/audit-logs", h.List)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, repo.listFilter.ScopeTenantID)
	require.Equal(t, tid, *repo.listFilter.ScopeTenantID)
}

func TestHandler_List_repoError(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	repo := &stubAuditRepo{listErr: errors.New("db")}
	h := newAuditTestHandler(repo)
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Get("/audit-logs", h.List)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestHandler_List_nilHandler(t *testing.T) {
	t.Parallel()
	var h *audithandler.Handler
	rec := httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestHandler_Get_invalidID(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Get("/audit-logs/{auditLogId}", h.Get)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs/not-uuid", nil)
	rec := httptest.NewRecorder()
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("auditLogId", "not-uuid")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_Get_notFound(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	repo := &stubAuditRepo{getErr: auditdomain.ErrAuditLogNotFound}
	h := newAuditTestHandler(repo)
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Get("/audit-logs/{auditLogId}", h.Get)

	logID := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/audit-logs/"+logID.String(), nil)
	rec := httptest.NewRecorder()
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("auditLogId", logID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandler_Get_otherTenantReturns404(t *testing.T) {
	t.Parallel()
	tenantA := uuid.New()
	tenantB := uuid.New()
	logID := uuid.New()
	repo := &stubAuditRepo{getLog: auditdomain.AuditLog{
		ID: logID, TenantID: &tenantB, ActorUserID: uuid.New(), ActorRole: "tenant_admin",
		Action: "create", EntityType: "route", DiffJSON: json.RawMessage(`{}`),
	}}
	h := newAuditTestHandler(repo)
	r := chi.NewRouter()
	r.With(auditAuthMW(&tenantA, uuid.New(), "tenant_admin")).Get("/audit-logs/{auditLogId}", h.Get)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs/"+logID.String(), nil)
	rec := httptest.NewRecorder()
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("auditLogId", logID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandler_Get_serializesOptionalFields(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	logID := uuid.New()
	entityID := uuid.New()
	corr := "corr-1"
	ip := "1.2.3.4"
	trace := "trace-1"
	ts := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := &stubAuditRepo{getLog: auditdomain.AuditLog{
		ID: logID, TS: ts, TenantID: &tid, ActorUserID: uuid.New(), ActorRole: "tenant_admin",
		Action: "update", EntityType: "route", EntityID: &entityID,
		DiffJSON: json.RawMessage(`{"status":{"from":"draft","to":"published"}}`),
		CorrelationID: &corr, IPUA: &ip, TraceID: &trace,
	}}
	h := newAuditTestHandler(repo)
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Get("/audit-logs/{auditLogId}", h.Get)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs/"+logID.String(), nil)
	rec := httptest.NewRecorder()
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("auditLogId", logID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var env map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&env))
	data := env["data"].(map[string]any)
	attrs := data["attributes"].(map[string]any)
	require.Equal(t, logID.String(), attrs["id"])
	require.Equal(t, entityID.String(), attrs["entity_id"])
	require.Equal(t, corr, attrs["correlation_id"])
	require.Equal(t, ip, attrs["ip_ua"])
	require.Equal(t, trace, attrs["trace_id"])
}

func TestHandler_Get_platformCanReadNilTenantLog(t *testing.T) {
	t.Parallel()
	logID := uuid.New()
	repo := &stubAuditRepo{getLog: auditdomain.AuditLog{
		ID: logID, TenantID: nil, ActorUserID: uuid.New(), ActorRole: "platform_admin",
		Action: "create", EntityType: "tenant", DiffJSON: json.RawMessage(`{}`),
	}}
	h := newAuditTestHandler(repo)
	r := chi.NewRouter()
	r.With(auditAuthMW(nil, uuid.New(), "platform_admin")).Get("/audit-logs/{auditLogId}", h.Get)

	req := httptest.NewRequest(http.MethodGet, "/audit-logs/"+logID.String(), nil)
	rec := httptest.NewRecorder()
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("auditLogId", logID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestHandler_Export_invalidJSON(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Post("/audit-log-exports", h.Export)

	req := httptest.NewRequest(http.MethodPost, "/audit-log-exports", strings.NewReader("{"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_Export_wrongType(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	body := `{"data":{"type":"wrong","attributes":{"format":"csv"}}}`
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Post("/audit-log-exports", h.Export)

	req := httptest.NewRequest(http.MethodPost, "/audit-log-exports", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_Export_invalidAttributes(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	body := `{"data":{"type":"audit_log_export","attributes":"not-an-object"}}`
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Post("/audit-log-exports", h.Export)

	req := httptest.NewRequest(http.MethodPost, "/audit-log-exports", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_Export_invalidFormat(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	body := `{"data":{"type":"audit_log_export","attributes":{"format":"pdf"}}}`
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Post("/audit-log-exports", h.Export)

	req := httptest.NewRequest(http.MethodPost, "/audit-log-exports", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_Export_forbiddenWithoutTenant(t *testing.T) {
	t.Parallel()
	h := newAuditTestHandler(&stubAuditRepo{})
	body := `{"data":{"type":"audit_log_export","attributes":{"format":"csv"}}}`
	r := chi.NewRouter()
	r.With(auditAuthMW(nil, uuid.New(), "tenant_admin")).Post("/audit-log-exports", h.Export)

	req := httptest.NewRequest(http.MethodPost, "/audit-log-exports", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestHandler_Export_platformWithTenantInAttributes(t *testing.T) {
	t.Parallel()
	filterTenant := uuid.New()
	repo := &stubAuditRepo{}
	h := newAuditTestHandler(repo)
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type": "audit_log_export",
			"attributes": map[string]any{
				"format":    "csv",
				"tenant_id": filterTenant.String(),
			},
		},
	})
	require.NoError(t, err)
	r := chi.NewRouter()
	r.With(auditAuthMW(nil, uuid.New(), "platform_admin")).Post("/audit-log-exports", h.Export)

	req := httptest.NewRequest(http.MethodPost, "/audit-log-exports", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusAccepted, rec.Code)
}

func TestHandler_Export_invalidTenantInAttributes(t *testing.T) {
	t.Parallel()
	h := newAuditTestHandler(&stubAuditRepo{})
	body := `{"data":{"type":"audit_log_export","attributes":{"format":"csv","tenant_id":"bad"}}}`
	r := chi.NewRouter()
	r.With(auditAuthMW(nil, uuid.New(), "platform_admin")).Post("/audit-log-exports", h.Export)

	req := httptest.NewRequest(http.MethodPost, "/audit-log-exports", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_Export_tenantAccepted(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	h := newAuditTestHandler(&stubAuditRepo{})
	body := `{"data":{"type":"audit_log_export","attributes":{"format":"csv"}}}`
	r := chi.NewRouter()
	r.With(auditAuthMW(&tid, uuid.New(), "tenant_admin")).Post("/audit-log-exports", h.Export)

	req := httptest.NewRequest(http.MethodPost, "/audit-log-exports", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusAccepted, rec.Code)

	var env map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&env))
	data := env["data"].(map[string]any)
	require.Equal(t, "audit_log_export_job", data["type"])
}

func TestHandler_Export_nilHandler(t *testing.T) {
	t.Parallel()
	var h *audithandler.Handler
	rec := httptest.NewRecorder()
	h.Export(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestHandler_Get_nilHandler(t *testing.T) {
	t.Parallel()
	var h *audithandler.Handler
	rec := httptest.NewRecorder()
	h.Get(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}
