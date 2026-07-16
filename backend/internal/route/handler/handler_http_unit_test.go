package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	routeapp "github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
	routehandler "github.com/FlavioVilaca/tracking/internal/route/handler"
)

type allowPermCache struct{}

func (allowPermCache) GetPermissions(context.Context, string) ([]string, error) { return nil, nil }
func (allowPermCache) HasPermission(context.Context, string, string) (bool, error) {
	return true, nil
}

func authCtx(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithTenantID(r.Context(), tenantID)
			ctx = middleware.WithUserID(ctx, userID)
			ctx = middleware.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type httpRouteRepo struct {
	route      *domain.Route
	err        error
	createErr  error
}

func (s *httpRouteRepo) clone() *domain.Route {
	if s.route == nil {
		return nil
	}
	cp := *s.route
	return &cp
}

func (s *httpRouteRepo) ValidateRouteAssignments(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s *httpRouteRepo) Create(_ context.Context, r *domain.Route) error {
	if s.createErr != nil {
		return s.createErr
	}
	if s.route == nil {
		s.route = r
	} else {
		cp := *r
		s.route = &cp
	}
	return nil
}
func (s *httpRouteRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (*domain.Route, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.route == nil {
		return nil, &domain.RouteNotFoundError{}
	}
	return s.clone(), nil
}
func (s *httpRouteRepo) List(_ context.Context, f domain.RouteFilter) ([]domain.Route, int, error) {
	if s.route == nil {
		return nil, 0, nil
	}
	if f.Status != nil && *f.Status != s.route.Status {
		return nil, 0, nil
	}
	return []domain.Route{*s.route}, 1, nil
}
func (s *httpRouteRepo) Update(_ context.Context, r *domain.Route) error {
	if s.route != nil {
		*s.route = *r
	}
	return nil
}
func (s *httpRouteRepo) UpdateStatus(_ context.Context, _, _ uuid.UUID, st domain.RouteStatus) error {
	if s.route != nil {
		s.route.Status = st
	}
	return nil
}
func (s *httpRouteRepo) HasActiveExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}
func (s *httpRouteRepo) UpdateGeometry(context.Context, uuid.UUID, uuid.UUID, string, float64, int, bool) error {
	return nil
}
func (s *httpRouteRepo) ApproveDurationOverride(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s *httpRouteRepo) Publish(context.Context, uuid.UUID, uuid.UUID, json.RawMessage) error { return nil }
func (s *httpRouteRepo) SetOperationalStatus(context.Context, uuid.UUID, uuid.UUID, domain.OperationalStatus) error {
	return nil
}
func (s *httpRouteRepo) ListRoutesPendingInactive(context.Context, int) ([]domain.PendingRoute, error) {
	return nil, nil
}
func (s *httpRouteRepo) NextInternalCodeSequence(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 1, nil
}
func (s *httpRouteRepo) SetApprovalStatus(_ context.Context, _, _ uuid.UUID, st domain.ApprovalStatus) error {
	if s.route != nil {
		s.route.ApprovalStatus = st
	}
	return nil
}
func (s *httpRouteRepo) HardDeleteProposalRoute(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (s *httpRouteRepo) GetLatestRouteVehicleDriverDeadline(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, uuid.UUID, string, error) {
	return uuid.Nil, uuid.Nil, "", nil
}

type httpPassReader struct{}

func (httpPassReader) CountActivePassengersForRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (httpPassReader) CountActivePassengersForRoutes(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (httpPassReader) CountActivePassengersPerPickupPoint(context.Context, uuid.UUID, uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (httpPassReader) CountActiveBagPassengersByClient(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (httpPassReader) ListActiveBagPassengerIDsByClient(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}
func (httpPassReader) ListMotorEligiblePassengers(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) ([]domain.MotorPassenger, error) {
	return nil, nil
}

type httpGenStore struct {
	exec domain.RouteGenerationExecution
}

func (s *httpGenStore) InsertExecution(context.Context, *domain.RouteGenerationExecution) error { return nil }
func (s *httpGenStore) InsertLink(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error      { return nil }
func (s *httpGenStore) ListExecutions(context.Context, uuid.UUID, *domain.RouteGenerationExecutionStatus, int, int) ([]domain.RouteGenerationExecution, int, error) {
	return []domain.RouteGenerationExecution{s.exec}, 1, nil
}
func (s *httpGenStore) GetExecution(context.Context, uuid.UUID, uuid.UUID) (*domain.RouteGenerationExecution, error) {
	return &s.exec, nil
}
func (s *httpGenStore) ListLinksByExecution(context.Context, uuid.UUID, uuid.UUID) ([]domain.RouteGenerationRouteLink, error) {
	return []domain.RouteGenerationRouteLink{{RouteID: uuid.New(), LinkStatus: domain.RouteGenerationLinkPending}}, nil
}
func (s *httpGenStore) UpdateLinkStatus(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, domain.RouteGenerationLinkStatus) error {
	return nil
}
func (s *httpGenStore) SetExecutionStatus(context.Context, uuid.UUID, uuid.UUID, domain.RouteGenerationExecutionStatus) error {
	return nil
}
func (s *httpGenStore) CountPendingLinks(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (s *httpGenStore) PendingExecutionForRoute(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return s.exec.ID, nil
}

type httpReorder struct{}

func (httpReorder) ReorderPickupPointsForRoute(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) error {
	return nil
}

type httpVehicleReader struct {
	status string
}

func (v httpVehicleReader) GetVehicleCapacityAndStatus(context.Context, uuid.UUID, uuid.UUID) (int, string, error) {
	st := v.status
	if st == "" {
		st = "active"
	}
	return 40, st, nil
}
func (v httpVehicleReader) GetVehicleCapacityCategoryAndStatus(context.Context, uuid.UUID, uuid.UUID) (int, string, string, error) {
	cap, st, _ := v.GetVehicleCapacityAndStatus(context.Background(), uuid.Nil, uuid.Nil)
	return cap, "bus", st, nil
}

type httpClientReader struct{}

func (httpClientReader) GetClientDestination(context.Context, uuid.UUID, uuid.UUID) (float64, float64, string, error) {
	return 0, 0, "active", nil
}
func (httpClientReader) GetSlugAndStatus(context.Context, uuid.UUID, uuid.UUID) (string, string, error) {
	return "acme", "active", nil
}

type httpDriverReader struct{}

func (httpDriverReader) GetDriverStatus(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return "active", nil
}

type httpTenantCfg struct{}

func (httpTenantCfg) GetConfig(context.Context, uuid.UUID) (*domain.TenantConfigValues, error) {
	return &domain.TenantConfigValues{MaxRouteDurationMin: 120, MinStopDistanceM: 200}, nil
}

type httpPickupReader struct{}

func (httpPickupReader) ListActiveOrderedByRoute(context.Context, uuid.UUID, uuid.UUID) ([]domain.RoutePickupStop, error) {
	return nil, nil
}
func (httpPickupReader) CountPickupPointsByRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}

func sampleDraftRoute(tenantID uuid.UUID) *domain.Route {
	now := time.Now().UTC()
	return &domain.Route{
		ID: uuid.New(), TenantID: tenantID, ClientID: uuid.New(), VehicleID: uuid.New(), DriverID: uuid.New(),
		InternalCode: "R-1", Code: "C-1", Name: "Route", ArrivalDeadline: "08:00",
		Status: domain.RouteStatusDraft, ApprovalStatus: domain.ApprovalAwaitingApproval,
		OperationalStatus: domain.OperationalInactive, CreatedAt: now, UpdatedAt: now,
	}
}

func sampleRoute(tenantID uuid.UUID) *domain.Route {
	now := time.Now().UTC()
	dist := 12.5
	dur := 45
	geoAt := now.Add(-time.Hour)
	pubAt := now.Add(-30 * time.Minute)
	approver := uuid.New()
	approvedAt := now.Add(-20 * time.Minute)
	poly := "encoded"
	return &domain.Route{
		ID: uuid.New(), TenantID: tenantID, ClientID: uuid.New(), VehicleID: uuid.New(), DriverID: uuid.New(),
		InternalCode: "R-1", Code: "C-1", Name: "Route", ArrivalDeadline: "08:00",
		Status: domain.RouteStatusPublished, ApprovalStatus: domain.ApprovalApproved,
		OperationalStatus: domain.OperationalActive, CreatedAt: now, UpdatedAt: now,
		EncodedPolyline: &poly, EstimatedDistanceKm: &dist, EstimatedTravelDurationMin: &dur,
		GeometryCalculatedAt: &geoAt, LastPublishedAt: &pubAt,
		DurationOverrideApproved: true, DurationOverrideApprovedBy: &approver, DurationOverrideApprovedAt: &approvedAt,
		PublishedVersion: 1,
	}
}

func mountHandler(t *testing.T, repo *httpRouteRepo, store *httpGenStore) (*httptest.Server, uuid.UUID) {
	return mountHandlerWithVehicle(t, repo, store, httpVehicleReader{})
}

func mountHandlerWithVehicle(t *testing.T, repo *httpRouteRepo, store *httpGenStore, vr httpVehicleReader) (*httptest.Server, uuid.UUID) {
	t.Helper()
	tenantID := uuid.New()
	userID := uuid.New()
	rt := sampleRoute(tenantID)
	if repo.route == nil && repo.err == nil {
		repo.route = rt
	}
	if store == nil {
		store = &httpGenStore{exec: domain.RouteGenerationExecution{
			ID: uuid.New(), TenantID: tenantID, Status: domain.RouteGenerationExecutionPending, CreatedBy: userID,
			CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}}
	}
	detail := routeapp.NewRouteDetailBuilder(httpTenantCfg{}, vr, httpPassReader{}, &httpPickupReader{})
	h := routehandler.New(
		routeapp.NewCreateRouteUseCase(repo, vr, httpDriverReader{}, httpClientReader{}),
		routeapp.NewGetRouteUseCase(repo, detail),
		routeapp.NewListRoutesUseCase(repo, httpPassReader{}),
		routeapp.NewUpdateRouteUseCase(repo, vr, httpDriverReader{}, httpClientReader{}),
		routeapp.NewPatchRouteUseCase(repo, vr, httpDriverReader{}, httpClientReader{}, httpPassReader{}, detail, nil),
		routeapp.NewCalculateGeometryUseCase(repo, &httpPickupReader{}, httpClientReader{}, httpTenantCfg{}, nil, detail),
		routeapp.NewApproveDurationOverrideUseCase(repo, httpClientReader{}, httpTenantCfg{}, detail),
		routeapp.NewPublishRouteUseCase(repo, httpTenantCfg{}, vr, httpClientReader{}, httpPassReader{}, &httpPickupReader{}, detail, nil),
		routeapp.NewGenerateRoutesUseCase(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil),
		routeapp.NewAssignPassengersUseCase(repo, httpPassReader{}, httpVehicleReader{}, nil),
		routeapp.NewListRouteGenerationExecutionsUseCase(store),
		routeapp.NewGetRouteGenerationExecutionUseCase(store, repo),
		routeapp.NewRegenerateRouteGenerationUseCase(routeapp.NewGenerateRoutesUseCase(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)),
		routeapp.NewApproveRouteProposalUseCase(repo, store),
		routeapp.NewRejectRouteProposalUseCase(repo, store),
		routeapp.NewBulkRouteProposalsUseCase(
			routeapp.NewApproveRouteProposalUseCase(repo, store),
			routeapp.NewRejectRouteProposalUseCase(repo, store),
		),
		routeapp.NewReorderRouteStopsUseCase(repo, httpReorder{}),
		allowPermCache{},
	)
	r := chi.NewRouter()
	r.Use(authCtx(tenantID, userID, "route_manager"))
	r.Mount("/api/v1/routes", h.Routes())
	r.Mount("/api/v1/route-generation-executions", h.ExecutionRoutes())
	return httptest.NewServer(r), tenantID
}

func TestHTTP_ListRoutes_InvalidFilters(t *testing.T) {
	srv, _ := mountHandler(t, &httpRouteRepo{}, &httpGenStore{})
	defer srv.Close()
	for _, q := range []string{
		"?status=bad",
		"?operational_status=bad",
		"?approval_status=bad",
		"?client_id=not-uuid",
		"?vehicle_id=not-uuid",
		"?driver_id=not-uuid",
	} {
		resp, err := http.Get(srv.URL + "/api/v1/routes" + q)
		require.NoError(t, err)
		resp.Body.Close()
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, q)
	}
}

func TestHTTP_ListRoutes_WithFilters(t *testing.T) {
	tenantID := uuid.New()
	srv, _ := mountHandler(t, &httpRouteRepo{route: sampleRoute(tenantID)}, &httpGenStore{})
	defer srv.Close()
	st := string(domain.RouteStatusDraft)
	resp, err := http.Get(srv.URL + "/api/v1/routes?status=" + st + "&page=2&per_page=5")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_GetRoute_NotFound(t *testing.T) {
	srv, _ := mountHandler(t, &httpRouteRepo{err: &domain.RouteNotFoundError{}}, &httpGenStore{})
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/routes/" + uuid.New().String())
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestHTTP_GetRoute_InvalidID(t *testing.T) {
	srv, _ := mountHandler(t, &httpRouteRepo{}, &httpGenStore{})
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/routes/not-a-uuid")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHTTP_ReplaceRoute_HappyPath(t *testing.T) {
	tenantID := uuid.New()
	rt := sampleRoute(tenantID)
	repo := &httpRouteRepo{route: rt}
	srv, _ := mountHandler(t, repo, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"name": "Updated", "code": "NEW", "client_id": rt.ClientID.String(),
		"vehicle_id": rt.VehicleID.String(), "driver_id": rt.DriverID.String(), "arrival_deadline": "09:00",
	})
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/routes/"+rt.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_ReplaceRoute_ClientImmutable(t *testing.T) {
	rt := sampleRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"name": "X", "code": "Y", "client_id": uuid.New().String(),
		"vehicle_id": rt.VehicleID.String(), "driver_id": rt.DriverID.String(), "arrival_deadline": "08:00",
	})
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/routes/"+rt.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestHTTP_PatchRoute_ReadonlyFields(t *testing.T) {
	rt := sampleRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	for _, body := range []map[string]any{
		{"internal_code": "X"},
		{"operational_status": "active"},
	} {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/v1/routes/"+rt.ID.String(), bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	}
}

func TestHTTP_ListExecutions_And_Get(t *testing.T) {
	tenantID := uuid.New()
	execID := uuid.New()
	store := &httpGenStore{exec: domain.RouteGenerationExecution{
		ID: execID, TenantID: tenantID, Status: domain.RouteGenerationExecutionPending,
		CreatedBy: uuid.New(), CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}}
	srv, _ := mountHandler(t, &httpRouteRepo{route: sampleRoute(tenantID)}, store)
	defer srv.Close()

	list, err := http.Get(srv.URL + "/api/v1/route-generation-executions?status=pending&page=1")
	require.NoError(t, err)
	list.Body.Close()
	require.Equal(t, http.StatusOK, list.StatusCode)

	get, err := http.Get(srv.URL + "/api/v1/route-generation-executions/" + execID.String())
	require.NoError(t, err)
	get.Body.Close()
	require.Equal(t, http.StatusOK, get.StatusCode)

	bad, err := http.Get(srv.URL + "/api/v1/route-generation-executions?status=invalid")
	require.NoError(t, err)
	bad.Body.Close()
	require.Equal(t, http.StatusBadRequest, bad.StatusCode)
}

func TestHTTP_BulkProposals(t *testing.T) {
	rt := sampleDraftRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{exec: domain.RouteGenerationExecution{ID: uuid.New(), TenantID: rt.TenantID, Status: domain.RouteGenerationExecutionPending}})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{"route_ids": []string{rt.ID.String()}})
	for _, path := range []string{"/api/v1/routes/bulk-approve-proposals", "/api/v1/routes/bulk-reject-proposals"} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}
}

func TestHTTP_ReorderStops(t *testing.T) {
	rt := sampleRoute(uuid.New())
	rt.ApprovalStatus = domain.ApprovalApproved
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	pp := uuid.New()
	body, _ := json.Marshal(map[string]any{"pickup_point_ids": []string{pp.String()}})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes/"+rt.ID.String()+"/reorder-stops", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_AssignPassengers_InvalidBody(t *testing.T) {
	rt := sampleRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes/"+rt.ID.String()+"/assign-passengers", bytes.NewReader([]byte(`{"passenger_ids":["bad"]}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHTTP_Create_ReadonlyBodyFields(t *testing.T) {
	srv, _ := mountHandler(t, &httpRouteRepo{}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"name": "R", "code": "C", "client_id": uuid.New().String(), "vehicle_id": uuid.New().String(),
		"driver_id": uuid.New().String(), "arrival_deadline": "08:00", "internal_code": "X",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestHTTP_Create_HappyPath(t *testing.T) {
	repo := &httpRouteRepo{}
	srv, _ := mountHandler(t, repo, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"name": "New Route", "code": "NR-1", "client_id": uuid.New().String(),
		"vehicle_id": uuid.New().String(), "driver_id": uuid.New().String(), "arrival_deadline": "08:00",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestHTTP_Create_VehicleUnavailable(t *testing.T) {
	srv, _ := mountHandlerWithVehicle(t, &httpRouteRepo{}, &httpGenStore{}, httpVehicleReader{status: "maintenance"})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"name": "R", "code": "C", "client_id": uuid.New().String(),
		"vehicle_id": uuid.New().String(), "driver_id": uuid.New().String(), "arrival_deadline": "08:00",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestHTTP_PatchRoute_UpdateFields(t *testing.T) {
	rt := sampleDraftRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{"name": "Patched", "code": "PC-1"})
	req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/v1/routes/"+rt.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_PatchRoute_Archive(t *testing.T) {
	rt := sampleDraftRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{"status": "archived"})
	req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/v1/routes/"+rt.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_PatchRoute_InvalidStatus(t *testing.T) {
	rt := sampleDraftRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{"status": "published"})
	req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/v1/routes/"+rt.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHTTP_Publish_NoGeometry(t *testing.T) {
	rt := sampleDraftRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes/"+rt.ID.String()+"/publish", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestHTTP_GenerateRoutes_InvalidMode(t *testing.T) {
	srv, _ := mountHandler(t, &httpRouteRepo{}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"client_id": uuid.New().String(), "mode": "bad", "passenger_ids": []string{uuid.New().String()},
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes/generate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHTTP_RejectProposal(t *testing.T) {
	rt := sampleDraftRoute(uuid.New())
	store := &httpGenStore{exec: domain.RouteGenerationExecution{ID: uuid.New(), TenantID: rt.TenantID, Status: domain.RouteGenerationExecutionPending}}
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, store)
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes/"+rt.ID.String()+"/reject-proposal", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func TestHTTP_ApproveProposal(t *testing.T) {
	rt := sampleDraftRoute(uuid.New())
	store := &httpGenStore{exec: domain.RouteGenerationExecution{ID: uuid.New(), TenantID: rt.TenantID, Status: domain.RouteGenerationExecutionPending}}
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, store)
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes/"+rt.ID.String()+"/approve-proposal", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_ListRoutes_AllFilters(t *testing.T) {
	tenantID := uuid.New()
	rt := sampleRoute(tenantID)
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/routes?status=published&operational_status=active&approval_status=approved&per_page=100")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_Create_DuplicateCode(t *testing.T) {
	srv, _ := mountHandler(t, &httpRouteRepo{createErr: &domain.DuplicateRouteCodeError{}}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"name": "R", "code": "DUP", "client_id": uuid.New().String(),
		"vehicle_id": uuid.New().String(), "driver_id": uuid.New().String(), "arrival_deadline": "08:00",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestHTTP_PatchRoute_VehicleDriver(t *testing.T) {
	rt := sampleDraftRoute(uuid.New())
	srv, _ := mountHandler(t, &httpRouteRepo{route: rt}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"vehicle_id": uuid.New().String(), "driver_id": uuid.New().String(), "arrival_deadline": "10:00",
	})
	req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/v1/routes/"+rt.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_GenerateRoutes_InvalidVehicleID(t *testing.T) {
	srv, _ := mountHandler(t, &httpRouteRepo{}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{
		"client_id": uuid.New().String(), "mode": "create", "passenger_ids": []string{uuid.New().String()}, "vehicle_id": "bad",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes/generate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHTTP_BulkProposals_InvalidRouteID(t *testing.T) {
	srv, _ := mountHandler(t, &httpRouteRepo{}, &httpGenStore{})
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{"route_ids": []string{"not-uuid"}})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/routes/bulk-approve-proposals", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}
