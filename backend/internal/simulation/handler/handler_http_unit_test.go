package handler

import (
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

	simapp "github.com/FlavioVilaca/tracking/internal/simulation/application"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

func TestHandleSimulationErr_invalidTransition409(t *testing.T) {
	rec := httptest.NewRecorder()
	h := &Handler{}
	h.handleSimulationErr(rec, domain.ErrInvalidTransition)
	require.Equal(t, http.StatusConflict, rec.Code)
}

func TestHandleSimulationErr_crossClient422(t *testing.T) {
	rec := httptest.NewRecorder()
	h := &Handler{}
	h.handleSimulationErr(rec, domain.ErrCrossClientRoute)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestHandleSimulationErr_notFound404(t *testing.T) {
	rec := httptest.NewRecorder()
	h := &Handler{}
	h.handleSimulationErr(rec, domain.ErrSimulationNotFound)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandleSimulationErr_unknownUsesHandle(t *testing.T) {
	rec := httptest.NewRecorder()
	h := &Handler{}
	h.handleSimulationErr(rec, errors.New("boom"))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestParsePageQuery_defaultsAndOverrides(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?page=2&per_page=50", nil)
	page, perPage := parsePageQuery(req)
	require.Equal(t, 2, page)
	require.Equal(t, 50, perPage)

	req = httptest.NewRequest(http.MethodGet, "/?page=0&per_page=200", nil)
	page, perPage = parsePageQuery(req)
	require.Equal(t, 1, page)
	require.Equal(t, 25, perPage)
}

func TestParseOptionalUUID(t *testing.T) {
	id, err := parseOptionalUUID("")
	require.NoError(t, err)
	require.Nil(t, id)

	idStr := uuid.New().String()
	id, err = parseOptionalUUID(idStr)
	require.NoError(t, err)
	require.Equal(t, idStr, id.String())

	_, err = parseOptionalUUID("bad")
	require.Error(t, err)
}

func TestSimulationToAttrs_andResultToAttrs(t *testing.T) {
	now := time.Now().UTC()
	scheduled := now.AddDate(0, 0, 7)
	reason := "motivo"
	notes := "ok"
	sim := domain.RouteSimulation{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(),
		Name: "n", Description: "d", SimulationType: domain.SimTypeMerge,
		InputRouteIDs: []uuid.UUID{uuid.New()}, Parameters: json.RawMessage(`{}`),
		Status: domain.StatusScheduled, AlgorithmVersion: "v1", CreatedBy: uuid.New(),
		CreatedAt: now, UpdatedAt: now, ScheduledImplementOn: &scheduled,
		RejectionReason: &reason, DiscardReason: &reason, FactoryApprovalNotes: &notes,
	}
	attrs := simulationToAttrs(sim)
	require.Equal(t, "scheduled", attrs["status"])
	require.NotNil(t, attrs["scheduled_implement_on"])

	km := 10.0
	savings := 1.5
	conf := 80.0
	internalKey := "int.pdf"
	factoryKey := "fac.pdf"
	res := domain.SimulationResult{
		KmBefore: &km, KmAfter: &km, EstimatedSavings: &savings, ConfidenceIntervalPct: &conf,
		ProposalPDFInternalS3Key: &internalKey, ProposalPDFFactoryS3Key: &factoryKey,
		ProposedRoutes: domain.ProposedRoutes{Routes: []domain.ProposedRoute{{Km: 5}}},
		Disclaimers:    []string{"est"},
	}
	resultAttrs := resultToAttrs(res, true)
	require.Equal(t, true, resultAttrs["stale_data_warning"])
	require.Equal(t, internalKey, resultAttrs["proposal_pdf_internal_s3_key"])
}

func TestWriteSimulationDetail(t *testing.T) {
	rec := httptest.NewRecorder()
	sim := domain.RouteSimulation{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(),
		Name: "x", SimulationType: domain.SimTypeMerge, Status: domain.StatusGenerated,
		CreatedBy: uuid.New(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	writeSimulationDetail(rec, &simapp.SimulationDetail{Simulation: sim})
	require.Equal(t, http.StatusOK, rec.Code)
}

func withTenantUser(req *http.Request, tenantID, userID uuid.UUID) *http.Request {
	ctx := middleware.WithTenantID(req.Context(), tenantID)
	ctx = middleware.WithUserID(ctx, userID)
	return req.WithContext(ctx)
}

func TestPostSimulation_validationErrors(t *testing.T) {
	t.Parallel()
	createUC := simapp.NewCreateSimulationUseCase(nil, nil, nil, nil, nil, nil)
	h := &Handler{createUC: createUC}

	rec := httptest.NewRecorder()
	h.postSimulation(rec, withTenantUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")), uuid.New(), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	h.postSimulation(rec, withTenantUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"data":{"type":"wrong","attributes":{}}}`)), uuid.New(), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	body := `{"data":{"type":"route_simulation","attributes":{"client_id":"bad","name":"n","simulation_type":"merge","input_route_ids":[]}}}`
	h.postSimulation(rec, withTenantUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New(), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	body = `{"data":{"type":"route_simulation","attributes":{"client_id":"` + uuid.New().String() + `","name":"n","simulation_type":"merge","input_route_ids":["not-uuid"]}}}`
	h.postSimulation(rec, withTenantUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New(), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPostSimulation_nilHandler500(t *testing.T) {
	t.Parallel()
	h := &Handler{}
	rec := httptest.NewRecorder()
	h.postSimulation(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestListSimulations_nilHandler500(t *testing.T) {
	t.Parallel()
	h := &Handler{}
	rec := httptest.NewRecorder()
	h.listSimulations(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestPatchSimulation_validationErrors(t *testing.T) {
	t.Parallel()
	h := &Handler{patchUC: simapp.NewPatchSimulationUseCase(nil, nil)}
	simID := uuid.New().String()

	rec := httptest.NewRecorder()
	req := withTenantUser(httptest.NewRequest(http.MethodPatch, "/"+simID, strings.NewReader(`{"data":{"type":"route_simulation","attributes":{}}}`)), uuid.New(), uuid.New())
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("simulationId", simID)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	h.patchSimulation(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	req = withTenantUser(httptest.NewRequest(http.MethodPatch, "/"+simID, strings.NewReader(`{"data":{"type":"wrong","attributes":{"status":"proposed"}}}`)), uuid.New(), uuid.New())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	h.patchSimulation(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	body := `{"data":{"type":"route_simulation","attributes":{"status":"scheduled","scheduled_implement_on":"bad-date"}}}`
	req = withTenantUser(httptest.NewRequest(http.MethodPatch, "/"+simID, strings.NewReader(body)), uuid.New(), uuid.New())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	h.patchSimulation(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPostPDF_andRunImplementation_handlers(t *testing.T) {
	t.Parallel()
	simID := uuid.New().String()
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("simulationId", simID)

	h := &Handler{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/"+simID+"/pdf", nil)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	h.postPDF(rec, req)
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	rec = httptest.NewRecorder()
	h.runImplementation(rec, httptest.NewRequest(http.MethodPost, "/run-implementation", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	h = &Handler{implementUC: simapp.NewImplementDueSimulationsUseCase(nil, nil, nil, nil)}
	rec = httptest.NewRecorder()
	h.runImplementation(rec, httptest.NewRequest(http.MethodPost, "/run-implementation", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestHandleSimulationErr_domainValidationErrors(t *testing.T) {
	t.Parallel()
	h := &Handler{}
	cases := []struct {
		err    error
		status int
	}{
		{domain.ErrSimulationResultNotFound, http.StatusNotFound},
		{domain.ErrDiscardReasonRequired, http.StatusBadRequest},
		{domain.ErrRejectionReasonRequired, http.StatusBadRequest},
		{domain.ErrScheduledDateRequired, http.StatusBadRequest},
		{domain.ErrPDFRequired, http.StatusBadRequest},
		{domain.ErrCapacityExceeded, http.StatusUnprocessableEntity},
		{domain.ErrInvalidSimulationName, http.StatusBadRequest},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.handleSimulationErr(rec, tc.err)
		require.Equal(t, tc.status, rec.Code, tc.err.Error())
	}
}
