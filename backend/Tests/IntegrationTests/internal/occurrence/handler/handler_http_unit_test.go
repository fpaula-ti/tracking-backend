package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	occapp "github.com/FlavioVilaca/tracking/internal/occurrence/application"
	occhandler "github.com/FlavioVilaca/tracking/internal/occurrence/handler"
	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type unitAllowAllPerm struct{}

func (unitAllowAllPerm) GetPermissions(context.Context, string) ([]string, error) {
	return []string{"*"}, nil
}
func (unitAllowAllPerm) HasPermission(context.Context, string, string) (bool, error) { return true, nil }

type stubOccRepo struct {
	occ *domain.Occurrence
	listErr error
	getErr  error
}

func (s *stubOccRepo) Create(_ context.Context, o *domain.Occurrence) error {
	cp := *o
	s.occ = &cp
	return nil
}
func (s *stubOccRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (*domain.Occurrence, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if s.occ == nil || s.occ.ID != id || s.occ.TenantID != tenantID {
		return nil, domain.ErrOccurrenceNotFound
	}
	cp := *s.occ
	return &cp, nil
}
func (s *stubOccRepo) List(_ context.Context, _ uuid.UUID, _ domain.ListFilter) ([]domain.Occurrence, int64, error) {
	if s.listErr != nil {
		return nil, 0, s.listErr
	}
	if s.occ == nil {
		return nil, 0, nil
	}
	return []domain.Occurrence{*s.occ}, 1, nil
}
func (s *stubOccRepo) UpdateOpen(_ context.Context, o *domain.Occurrence) error {
	cp := *o
	s.occ = &cp
	return nil
}
func (s *stubOccRepo) ChangeStatus(_ context.Context, tenantID, id uuid.UUID, to domain.Status, _ *string, _ uuid.UUID, _ time.Time) (*domain.Occurrence, error) {
	o, err := s.GetByID(context.Background(), tenantID, id)
	if err != nil {
		return nil, err
	}
	if !domain.CanTransition(o.Status, to) {
		return nil, domain.ErrInvalidTransition
	}
	o.Status = to
	s.occ = o
	return o, nil
}
func (s *stubOccRepo) Close(_ context.Context, tenantID, id uuid.UUID, finalReport string, _ uuid.UUID, closedAt time.Time) (*domain.Occurrence, error) {
	o, err := s.GetByID(context.Background(), tenantID, id)
	if err != nil {
		return nil, err
	}
	report := finalReport
	o.FinalReport = &report
	o.ClosedAt = &closedAt
	o.Status = domain.StatusClosed
	s.occ = o
	return o, nil
}
func (s *stubOccRepo) AddEvidence(_ context.Context, e *domain.OccurrenceEvidence) error { return nil }
func (s *stubOccRepo) ListEvidences(_ context.Context, _, _ uuid.UUID) ([]domain.OccurrenceEvidence, error) {
	return nil, nil
}
func (s *stubOccRepo) CountByTenantYear(context.Context, uuid.UUID, int) (int64, error) { return 0, nil }

func occCtxMW(tenantID, userID uuid.UUID) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithTenantID(r.Context(), tenantID)
			ctx = middleware.WithUserID(ctx, userID)
			ctx = middleware.WithUserRole(ctx, "tenant_admin")
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func newOccHandler(repo domain.Repository) http.Handler {
	h := occhandler.New(
		occapp.NewCreateOccurrenceUseCase(repo),
		occapp.NewUpdateOccurrenceUseCase(repo),
		occapp.NewChangeStatusUseCase(repo),
		occapp.NewReadOccurrenceUseCase(repo),
		occapp.NewEvidenceUseCase(repo),
		occapp.NewCloseOccurrenceUseCase(repo),
		unitAllowAllPerm{},
	)
	r := chi.NewRouter()
	r.Mount("/", h.Routes())
	return r
}

func TestOccurrenceHandler_Create(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	repo := &stubOccRepo{}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, userID))
	r.Mount("/", newOccHandler(repo))

	body := map[string]any{
		"title":       "Colisão leve",
		"description": "Batida traseira",
		"severity":    "high",
		"category":    "collision",
		"reported_at": time.Now().UTC().Format(time.RFC3339),
	}
	b, _ := json.Marshal(body)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusCreated, rr.Code)
}

func TestOccurrenceHandler_CreateInvalidJSON(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(&stubOccRepo{}))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte("{"))))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestOccurrenceHandler_GetNotFound(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(&stubOccRepo{}))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/"+uuid.New().String(), nil))
	require.Equal(t, http.StatusNotFound, rr.Code)
}

func TestOccurrenceHandler_ListRepoError(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	repo := &stubOccRepo{listErr: errors.New("db")}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestOccurrenceHandler_CloseMissingReport(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen, Code: "OC-2026-0001"}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	body, _ := json.Marshal(map[string]any{"final_report": "   "})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/"+id.String()+"/close", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestOccurrenceHandler_ChangeStatusInvalidTransition(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusClosed, Code: "OC-2026-0002"}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	body, _ := json.Marshal(map[string]any{"status": "open"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/"+id.String()+"/status", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestOccurrenceHandler_GetSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen, Code: "OC-1", Title: "T"}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/"+id.String(), nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestOccurrenceHandler_ListSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: uuid.New(), TenantID: tenantID, Status: domain.StatusOpen, Title: "Busca"}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/?q=Busca", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestOccurrenceHandler_UpdateSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen, Category: domain.CategoryDelay}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	body, _ := json.Marshal(map[string]any{"title": "Atualizado", "category": "police"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/"+id.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestOccurrenceHandler_ChangeStatusSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	body, _ := json.Marshal(map[string]any{"status": "in_progress"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/"+id.String()+"/status", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestOccurrenceHandler_AddEvidenceSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	body, _ := json.Marshal(map[string]any{"kind": "document", "title": "BO"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/"+id.String()+"/evidences", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusCreated, rr.Code)
}

func TestOccurrenceHandler_CloseSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	body, _ := json.Marshal(map[string]any{"final_report": "Encerrado"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/"+id.String()+"/close", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestOccurrenceHandler_ListEvidencesSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/"+id.String()+"/evidences", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestOccurrenceHandler_CreateInvalidSeverity(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(&stubOccRepo{}))
	body, _ := json.Marshal(map[string]any{
		"title": "X", "description": "Y", "severity": "urgent", "category": "delay",
		"reported_at": time.Now().UTC().Format(time.RFC3339),
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestOccurrenceHandler_UpdateInvalidCategory(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen, Category: domain.CategoryDelay}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	body, _ := json.Marshal(map[string]any{"category": "invalid"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/"+id.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestOccurrenceHandler_UpdateClosedOccurrence(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusClosed, Category: domain.CategoryDelay}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	body, _ := json.Marshal(map[string]any{"title": "Nope"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/"+id.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestOccurrenceHandler_UpdateInvalidJSON(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	id := uuid.New()
	repo := &stubOccRepo{occ: &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen}}
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(repo))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/"+id.String(), bytes.NewReader([]byte("{"))))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestOccurrenceHandler_CloseNotFound(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(&stubOccRepo{}))
	body, _ := json.Marshal(map[string]any{"final_report": "ok"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/"+uuid.New().String()+"/close", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusNotFound, rr.Code)
}

func TestOccurrenceHandler_GetInvalidID(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	r := chi.NewRouter()
	r.Use(occCtxMW(tenantID, uuid.New()))
	r.Mount("/", newOccHandler(&stubOccRepo{}))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/not-a-uuid", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}
