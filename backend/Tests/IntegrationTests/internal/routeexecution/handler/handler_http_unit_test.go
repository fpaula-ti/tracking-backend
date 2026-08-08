package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	rexechandler "github.com/FlavioVilaca/tracking/internal/routeexecution/handler"
)

func authMW(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithTenantID(r.Context(), tenantID)
			ctx = middleware.WithUserID(ctx, userID)
			ctx = middleware.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type stubDriverReader struct {
	getByID   func(ctx context.Context, tenantID, driverID uuid.UUID) (*rexecd.DriverBrief, error)
	getByUser func(ctx context.Context, tenantID, userID uuid.UUID) (*rexecd.DriverBrief, error)
}

func (s *stubDriverReader) GetByID(ctx context.Context, tenantID, driverID uuid.UUID) (*rexecd.DriverBrief, error) {
	if s.getByID != nil {
		return s.getByID(ctx, tenantID, driverID)
	}
	return nil, errors.New("stubDriverReader.GetByID not set")
}

func (s *stubDriverReader) GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*rexecd.DriverBrief, error) {
	return s.getByUser(ctx, tenantID, userID)
}

func sampleJourney(tenantID, driverID uuid.UUID) *rexecd.DriverJourney {
	now := time.Now().UTC().Truncate(time.Millisecond)
	op := time.Date(2026, 5, 12, 0, 0, 0, 0, time.UTC)
	return &rexecd.DriverJourney{
		ID:              uuid.New(),
		TenantID:        tenantID,
		DriverID:        driverID,
		OperationalDate: op,
		Status:          rexecd.JourneyActive,
		StartedAt:       now,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}

func sampleRouteExecution(tenantID, jid, rid, vid, did uuid.UUID) *rexecd.RouteExecution {
	now := time.Now().UTC().Truncate(time.Millisecond)
	op := time.Date(2026, 5, 12, 0, 0, 0, 0, time.UTC)
	return &rexecd.RouteExecution{
		ID:                 uuid.New(),
		TenantID:           tenantID,
		JourneyID:          jid,
		RouteID:            rid,
		OperationalDate:    op,
		Direction:          rexecd.DirectionOutbound,
		EffectiveVehicleID: vid,
		EffectiveDriverID:  did,
		Status:             rexecd.ExecPlanned,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
}

func sampleEvent(tenantID uuid.UUID, execID *uuid.UUID) *rexecd.ExecutionEvent {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return &rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         tenantID,
		RouteExecutionID: execID,
		EventType:        rexecd.EventNote,
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: now,
		ReceivedAt:       now,
	}
}

func newStubHandler(t *testing.T, dr *stubDriverReader,
	getActive rexechandler.GetActiveJourneyRunner,
	start rexechandler.StartJourneyRunner,
	end rexechandler.EndJourneyRunner,
	create rexechandler.CreateRouteExecutionRunner,
	post rexechandler.PostExecutionEventRunner,
	assume rexechandler.AssumeRouteExecutionRunner,
	getDrv rexechandler.GetRouteExecutionDriverRunner,
	getAdm rexechandler.GetRouteExecutionAdminRunner,
	listMy rexechandler.ListMyRouteExecutionsRunner,
	listAdm rexechandler.ListRouteExecutionsAdminRunner,
	patch rexechandler.PatchRouteExecutionRunner,
	getOpView rexechandler.GetDriverRouteOperationalViewRunner,
) *rexechandler.Handler {
	t.Helper()
	if dr == nil || dr.getByUser == nil {
		t.Fatal("stubDriverReader.getByUser required")
	}
	if getActive == nil {
		getActive = &stubGetActive{fn: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
			return nil, nil
		}}
	}
	if start == nil {
		start = &stubStartJourney{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.StartJourneyInput) (*rexecd.DriverJourney, error) {
			return nil, errors.New("unexpected start")
		}}
	}
	if end == nil {
		end = &stubEndJourney{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.EndJourneyInput) (*rexecd.DriverJourney, error) {
			return nil, errors.New("unexpected end")
		}}
	}
	if create == nil {
		create = &stubCreateExec{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.CreateRouteExecutionInput) (*rexecd.RouteExecution, error) {
			return nil, errors.New("unexpected create")
		}}
	}
	if post == nil {
		post = &stubPostEvent{fn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecapp.PostExecutionEventInput) (*rexecd.ExecutionEvent, bool, *rexecd.RouteExecution, error) {
			return nil, false, nil, errors.New("unexpected post event")
		}}
	}
	if assume == nil {
		assume = &stubAssume{fn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecapp.AssumeRouteExecutionInput) (*rexecd.RouteExecution, error) {
			return nil, errors.New("unexpected assume")
		}}
	}
	if getDrv == nil {
		getDrv = &stubGetExecDriver{fn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
			return nil, errors.New("unexpected get driver exec")
		}}
	}
	if getAdm == nil {
		getAdm = &stubGetExecAdmin{fn: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
			return nil, errors.New("unexpected get admin exec")
		}}
	}
	if listMy == nil {
		listMy = &stubListMy{fn: func(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
			return nil, errors.New("unexpected list my")
		}}
	}
	if listAdm == nil {
		listAdm = &stubListAdmin{fn: func(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
			return nil, 0, errors.New("unexpected list admin")
		}}
	}
	if patch == nil {
		patch = &stubPatch{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.PatchRouteExecutionInput) (*rexecd.RouteExecution, error) {
			return nil, errors.New("unexpected patch")
		}}
	}
	if getOpView == nil {
		getOpView = &stubGetOpView{fn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*rexecapp.DriverRouteOperationalView, error) {
			return nil, errors.New("unexpected operational view")
		}}
	}
	return rexechandler.New(dr, getActive, start, end, create, post, assume, getDrv, getAdm, listMy, listAdm, patch, getOpView)
}

type stubGetActive struct {
	fn func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error)
}

func (s *stubGetActive) Execute(ctx context.Context, tenantID, driverID uuid.UUID) (*rexecd.DriverJourney, error) {
	return s.fn(ctx, tenantID, driverID)
}

type stubStartJourney struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, rexecapp.StartJourneyInput) (*rexecd.DriverJourney, error)
}

func (s *stubStartJourney) Execute(ctx context.Context, tenantID, driverID uuid.UUID, in rexecapp.StartJourneyInput) (*rexecd.DriverJourney, error) {
	return s.fn(ctx, tenantID, driverID, in)
}

type stubEndJourney struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, rexecapp.EndJourneyInput) (*rexecd.DriverJourney, error)
}

func (s *stubEndJourney) Execute(ctx context.Context, tenantID, driverID uuid.UUID, in rexecapp.EndJourneyInput) (*rexecd.DriverJourney, error) {
	return s.fn(ctx, tenantID, driverID, in)
}

type stubCreateExec struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, rexecapp.CreateRouteExecutionInput) (*rexecd.RouteExecution, error)
}

func (s *stubCreateExec) Execute(ctx context.Context, tenantID, actingUser uuid.UUID, in rexecapp.CreateRouteExecutionInput) (*rexecd.RouteExecution, error) {
	return s.fn(ctx, tenantID, actingUser, in)
}

type stubPostEvent struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecapp.PostExecutionEventInput) (*rexecd.ExecutionEvent, bool, *rexecd.RouteExecution, error)
}

func (s *stubPostEvent) Execute(ctx context.Context, tenantID, userID, routeExecID uuid.UUID, in rexecapp.PostExecutionEventInput) (*rexecd.ExecutionEvent, bool, *rexecd.RouteExecution, error) {
	return s.fn(ctx, tenantID, userID, routeExecID, in)
}

type stubAssume struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecapp.AssumeRouteExecutionInput) (*rexecd.RouteExecution, error)
}

func (s *stubAssume) Execute(ctx context.Context, tenantID, actingUser, originExecutionID uuid.UUID, in rexecapp.AssumeRouteExecutionInput) (*rexecd.RouteExecution, error) {
	return s.fn(ctx, tenantID, actingUser, originExecutionID, in)
}

type stubGetExecDriver struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error)
}

func (s *stubGetExecDriver) Execute(ctx context.Context, tenantID, userID, executionID uuid.UUID) (*rexecd.RouteExecution, error) {
	return s.fn(ctx, tenantID, userID, executionID)
}

type stubGetExecAdmin struct {
	fn func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error)
}

func (s *stubGetExecAdmin) Execute(ctx context.Context, tenantID, executionID uuid.UUID) (*rexecd.RouteExecution, error) {
	return s.fn(ctx, tenantID, executionID)
}

type stubListMy struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error)
}

func (s *stubListMy) Execute(ctx context.Context, tenantID, userID uuid.UUID, operationalDate time.Time) ([]rexecd.RouteExecution, error) {
	return s.fn(ctx, tenantID, userID, operationalDate)
}

type stubListAdmin struct {
	fn func(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error)
}

func (s *stubListAdmin) Execute(ctx context.Context, f rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	return s.fn(ctx, f)
}

type stubPatch struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, rexecapp.PatchRouteExecutionInput) (*rexecd.RouteExecution, error)
}

func (s *stubPatch) Execute(ctx context.Context, tenantID, executionID uuid.UUID, in rexecapp.PatchRouteExecutionInput) (*rexecd.RouteExecution, error) {
	return s.fn(ctx, tenantID, executionID, in)
}

type stubGetOpView struct {
	fn func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*rexecapp.DriverRouteOperationalView, error)
}

func (s *stubGetOpView) Execute(ctx context.Context, tenantID, userID, executionID uuid.UUID) (*rexecapp.DriverRouteOperationalView, error) {
	return s.fn(ctx, tenantID, userID, executionID)
}

func doReq(t *testing.T, srv *httptest.Server, method, path string, body io.Reader) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, body)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return res
}

func TestHTTP_GetActiveJourney_NotFoundWhenNil(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	get := &stubGetActive{fn: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
		return nil, nil
	}}
	h := newStubHandler(t, dr, get, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/drivers/me/journey", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusNotFound, res.StatusCode)
}

func TestHTTP_GetActiveJourney_OK(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	j := sampleJourney(tenantID, driverID)

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	get := &stubGetActive{fn: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
		return j, nil
	}}
	h := newStubHandler(t, dr, get, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/drivers/me/journey", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&envelope))
	require.Equal(t, j.ID.String(), envelope.Data["id"])
	require.Nil(t, envelope.Data["driver_base_lat"])
	require.Nil(t, envelope.Data["driver_base_lng"])
}

func TestHTTP_GetActiveJourney_OK_includesDriverBase(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	j := sampleJourney(tenantID, driverID)
	baseLat, baseLng := -23.55, -46.63

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active", BaseLat: &baseLat, BaseLng: &baseLng}, nil
	}}
	get := &stubGetActive{fn: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
		return j, nil
	}}
	h := newStubHandler(t, dr, get, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/drivers/me/journey", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&envelope))
	require.InDelta(t, baseLat, envelope.Data["driver_base_lat"].(float64), 1e-9)
	require.InDelta(t, baseLng, envelope.Data["driver_base_lng"].(float64), 1e-9)
}

func TestHTTP_DriverReader_NoRowsMapsError(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return nil, pgx.ErrNoRows
	}}
	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/drivers/me/journey", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusNotFound, res.StatusCode)
}

func TestHTTP_DriverReader_NilBriefMapsLinkedError(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return nil, nil
	}}
	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/drivers/me/journey", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusNotFound, res.StatusCode)
}

func TestHTTP_StartJourney_ValidationBranches(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}

	startOK := &stubStartJourney{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.StartJourneyInput) (*rexecd.DriverJourney, error) {
		return sampleJourney(tenantID, driverID), nil
	}}
	h := newStubHandler(t, dr, nil, startOK, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	res := doReq(t, srv, http.MethodPost, "/drivers/me/journey", strings.NewReader(`not-json`))
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)

	res2 := doReq(t, srv, http.MethodPost, "/drivers/me/journey", strings.NewReader(`{"operational_date":"bad","started_at":"2026-05-12T10:00:00Z"}`))
	defer res2.Body.Close()
	require.Equal(t, http.StatusBadRequest, res2.StatusCode)

	res3 := doReq(t, srv, http.MethodPost, "/drivers/me/journey", strings.NewReader(`{"operational_date":"2026-05-12","started_at":"not-a-time"}`))
	defer res3.Body.Close()
	require.Equal(t, http.StatusBadRequest, res3.StatusCode)

	bodyRFC3339 := `{"operational_date":"2026-05-12","started_at":"2026-05-12T10:00:00Z"}`
	res4 := doReq(t, srv, http.MethodPost, "/drivers/me/journey", strings.NewReader(bodyRFC3339))
	defer res4.Body.Close()
	require.Equal(t, http.StatusCreated, res4.StatusCode)

	bodyNano := `{"operational_date":"2026-05-12","started_at":"2026-05-12T10:00:00.123456789Z"}`
	res5 := doReq(t, srv, http.MethodPost, "/drivers/me/journey", strings.NewReader(bodyNano))
	defer res5.Body.Close()
	require.Equal(t, http.StatusCreated, res5.StatusCode)
}

func TestHTTP_EndJourney_ValidationAndSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	endOK := &stubEndJourney{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.EndJourneyInput) (*rexecd.DriverJourney, error) {
		return sampleJourney(tenantID, driverID), nil
	}}
	h := newStubHandler(t, dr, nil, nil, endOK, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	res := doReq(t, srv, http.MethodPatch, "/drivers/me/journey", strings.NewReader(`{"ended_at":"broken"}`))
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)

	res2 := doReq(t, srv, http.MethodPatch, "/drivers/me/journey", strings.NewReader(`{"ended_at":"2026-05-12T11:00:00Z"}`))
	defer res2.Body.Close()
	require.Equal(t, http.StatusOK, res2.StatusCode)
}

func TestHTTP_ListMyRouteExecutions_QueryValidation(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	list := &stubListMy{fn: func(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
		return []rexecd.RouteExecution{}, nil
	}}
	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, list, nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/drivers/me/route-executions", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)

	res2 := doReq(t, srv, http.MethodGet, "/drivers/me/route-executions?operational_date=xx", nil)
	defer res2.Body.Close()
	require.Equal(t, http.StatusBadRequest, res2.StatusCode)

	res3 := doReq(t, srv, http.MethodGet, "/drivers/me/route-executions?operational_date=2026-05-12", nil)
	defer res3.Body.Close()
	require.Equal(t, http.StatusOK, res3.StatusCode)
}

func TestHTTP_CreateExecution_InvalidDirectionAndBadJSON(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	routeID := uuid.New()
	vid := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	create := &stubCreateExec{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.CreateRouteExecutionInput) (*rexecd.RouteExecution, error) {
		return sampleRouteExecution(tenantID, uuid.New(), routeID, vid, driverID), nil
	}}
	h := newStubHandler(t, dr, nil, nil, nil, create, nil, nil, nil, nil, nil, nil, nil, nil)

	rt := chi.NewRouter()
	rt.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodPost, "/drivers/me/route-executions", strings.NewReader(`{`))
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)

	body := `{"route_id":"` + routeID.String() + `","direction":"sideways","effective_vehicle_id":"` + vid.String() + `"}`
	res2 := doReq(t, srv, http.MethodPost, "/drivers/me/route-executions", strings.NewReader(body))
	defer res2.Body.Close()
	require.Equal(t, http.StatusBadRequest, res2.StatusCode)

	bodyOK := `{"route_id":"` + routeID.String() + `","direction":"outbound","effective_vehicle_id":"` + vid.String() + `"}`
	res3 := doReq(t, srv, http.MethodPost, "/drivers/me/route-executions", strings.NewReader(bodyOK))
	defer res3.Body.Close()
	require.Equal(t, http.StatusCreated, res3.StatusCode)
}

func TestHTTP_CreateExecution_InvalidDirectionFromUseCase(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	routeID := uuid.New()
	vid := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	create := &stubCreateExec{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.CreateRouteExecutionInput) (*rexecd.RouteExecution, error) {
		return nil, errors.New("invalid direction")
	}}
	h := newStubHandler(t, dr, nil, nil, nil, create, nil, nil, nil, nil, nil, nil, nil, nil)

	rt := chi.NewRouter()
	rt.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	bodyOK := `{"route_id":"` + routeID.String() + `","direction":"outbound","effective_vehicle_id":"` + vid.String() + `"}`
	res := doReq(t, srv, http.MethodPost, "/drivers/me/route-executions", strings.NewReader(bodyOK))
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)
}

func TestHTTP_GetMyRouteExecution_InvalidUUID(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	rt := chi.NewRouter()
	rt.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/drivers/me/route-executions/not-a-uuid", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)
}

func TestHTTP_GetMyRouteOperationalView_OK(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	jid := uuid.New()
	rid := uuid.New()
	vid := uuid.New()
	ex := sampleRouteExecution(tenantID, jid, rid, vid, driverID)
	ver := 3
	ex.RoutePublishedVersion = &ver

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	poly := "abc"
	opStub := &stubGetOpView{fn: func(_ context.Context, tid, uid, eid uuid.UUID) (*rexecapp.DriverRouteOperationalView, error) {
		require.Equal(t, tenantID, tid)
		require.Equal(t, userID, uid)
		require.Equal(t, ex.ID, eid)
		return &rexecapp.DriverRouteOperationalView{
			Execution:                ex,
			RouteName:                "Rota Teste",
			RouteCode:                "RT-1",
			EncodedPolyline:          &poly,
			RoutePublishedVersionNow: 4,
			RouteVersionMismatch:     true,
			PickupStops: []rexecapp.OperationalPickupStop{
				{ID: uuid.New(), SequenceOrder: 1, ReferenceName: "P1", Lat: -23.5, Lng: -46.6},
			},
			Passengers: []rexecapp.OperationalPassengerRow{
				func() rexecapp.OperationalPassengerRow {
					u := "https://cdn.example/a.png"
					return rexecapp.OperationalPassengerRow{ID: uuid.New(), Name: "Ana", PickupPointID: nil, PhotoURL: &u}
				}(),
			},
		}, nil
	}}
	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, opStub)

	rt := chi.NewRouter()
	rt.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/drivers/me/route-executions/"+ex.ID.String()+"/operational-view", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&envelope))
	require.Equal(t, "Rota Teste", envelope.Data["route_name"])
	require.Equal(t, "RT-1", envelope.Data["route_code"])
	require.Equal(t, "abc", envelope.Data["encoded_polyline"])
	require.Equal(t, float64(4), envelope.Data["route_published_version_now"])
	require.Equal(t, true, envelope.Data["route_version_mismatch"])
	re, ok := envelope.Data["route_execution"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, ex.ID.String(), re["id"])
	paxList, ok := envelope.Data["passengers"].([]any)
	require.True(t, ok)
	require.Len(t, paxList, 1)
	p0, ok := paxList[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "https://cdn.example/a.png", p0["photo_url"])
	points, ok := envelope.Data["pickup_points"].([]any)
	require.True(t, ok)
	require.Len(t, points, 1)
}

func TestHTTP_PostEvent_ValidationAndStatuses(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	eid := uuid.New()
	exPtr := eid

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}

	var sawPayload []byte
	post := &stubPostEvent{fn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID, rid uuid.UUID, in rexecapp.PostExecutionEventInput) (*rexecd.ExecutionEvent, bool, *rexecd.RouteExecution, error) {
		require.Equal(t, eid, rid)
		sawPayload = in.Payload
		ev := sampleEvent(tenantID, &exPtr)
		ev.ClientEventID = in.ClientEventID
		return ev, true, nil, nil
	}}

	postDup := &stubPostEvent{fn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecapp.PostExecutionEventInput) (*rexecd.ExecutionEvent, bool, *rexecd.RouteExecution, error) {
		ev := sampleEvent(tenantID, &exPtr)
		return ev, false, nil, nil
	}}

	h := newStubHandler(t, dr, nil, nil, nil, nil, post, nil, nil, nil, nil, nil, nil, nil)

	rt := chi.NewRouter()
	rt.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	url := "/drivers/me/route-executions/" + eid.String() + "/events"

	res := doReq(t, srv, http.MethodPost, url, strings.NewReader(`{`))
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)

	res2 := doReq(t, srv, http.MethodPost, url, strings.NewReader(`{"client_event_id":"`+uuid.New().String()+`","device_occurred_at":"x","event_type":"note"}`))
	defer res2.Body.Close()
	require.Equal(t, http.StatusBadRequest, res2.StatusCode)

	cid := uuid.New()
	body := `{"client_event_id":"` + cid.String() + `","device_occurred_at":"2026-05-12T12:00:00Z","event_type":"note"}`
	res3 := doReq(t, srv, http.MethodPost, url, strings.NewReader(body))
	defer res3.Body.Close()
	require.Equal(t, http.StatusCreated, res3.StatusCode)
	require.Nil(t, sawPayload)

	// Idempotent replay → 200
	h2 := newStubHandler(t, dr, nil, nil, nil, nil, postDup, nil, nil, nil, nil, nil, nil, nil)
	rt2 := chi.NewRouter()
	rt2.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h2.DriverMeRoutes())
	})
	srv2 := httptest.NewServer(rt2)
	defer srv2.Close()
	url2 := srv2.URL + url

	req, err := http.NewRequest(http.MethodPost, url2, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	res4, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res4.Body.Close()
	require.Equal(t, http.StatusOK, res4.StatusCode)
}

func TestHTTP_Assume_InvalidUUIDAndSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	jid := uuid.New()
	rid := uuid.New()
	vid := uuid.New()

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return &rexecd.DriverBrief{ID: driverID, Status: "active"}, nil
	}}
	assume := &stubAssume{fn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecapp.AssumeRouteExecutionInput) (*rexecd.RouteExecution, error) {
		return sampleRouteExecution(tenantID, jid, rid, vid, driverID), nil
	}}
	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, assume, nil, nil, nil, nil, nil, nil)

	rt := chi.NewRouter()
	rt.Route("/drivers/me", func(sr chi.Router) {
		sr.Use(authMW(tenantID, userID, "driver"))
		sr.Mount("/", h.DriverMeRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodPost, "/drivers/me/route-executions/bad/assume", strings.NewReader(`{}`))
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)

	eid := uuid.New()
	res2 := doReq(t, srv, http.MethodPost, "/drivers/me/route-executions/"+eid.String()+"/assume", strings.NewReader(`{}`))
	defer res2.Body.Close()
	require.Equal(t, http.StatusCreated, res2.StatusCode)
}

func TestHTTP_AdminList_QueryValidationAndSuccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	officeUser := uuid.New()

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return nil, pgx.ErrNoRows // unused on admin routes
	}}

	list := &stubListAdmin{fn: func(ctx context.Context, f rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
		require.Equal(t, tenantID, f.TenantID)
		require.Equal(t, 2, f.Page)
		require.Equal(t, 99, f.PerPage)
		return []rexecd.RouteExecution{}, 0, nil
	}}

	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, list, nil, nil)

	rt := chi.NewRouter()
	rt.Route("/route-executions", func(sr chi.Router) {
		sr.Use(authMW(tenantID, officeUser, "tenant_admin"))
		sr.Mount("/", h.AdminRouteExecutionRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/route-executions?operational_date=bad-day", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)

	res2 := doReq(t, srv, http.MethodGet, "/route-executions?driver_id=not-uuid", nil)
	defer res2.Body.Close()
	require.Equal(t, http.StatusBadRequest, res2.StatusCode)

	res3 := doReq(t, srv, http.MethodGet, "/route-executions?status=nope", nil)
	defer res3.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, res3.StatusCode)

	res4 := doReq(t, srv, http.MethodGet, "/route-executions?page=2&per_page=99", nil)
	defer res4.Body.Close()
	require.Equal(t, http.StatusOK, res4.StatusCode)
}

func TestHTTP_AdminPatch_ValidationBranches(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	officeUser := uuid.New()
	eid := uuid.New()
	jid := uuid.New()
	rid := uuid.New()
	vid := uuid.New()
	did := uuid.New()

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return nil, pgx.ErrNoRows
	}}

	patch := &stubPatch{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.PatchRouteExecutionInput) (*rexecd.RouteExecution, error) {
		return sampleRouteExecution(tenantID, jid, rid, vid, did), nil
	}}

	patchStatus := &stubPatch{fn: func(_ context.Context, _ uuid.UUID, id uuid.UUID, in rexecapp.PatchRouteExecutionInput) (*rexecd.RouteExecution, error) {
		require.Equal(t, eid, id)
		require.NotNil(t, in.Status)
		require.Equal(t, rexecd.ExecCancelled, *in.Status)
		x := sampleRouteExecution(tenantID, jid, rid, vid, did)
		x.Status = rexecd.ExecCancelled
		return x, nil
	}}

	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, patch, nil)

	rt := chi.NewRouter()
	rt.Route("/route-executions", func(sr chi.Router) {
		sr.Use(authMW(tenantID, officeUser, "tenant_admin"))
		sr.Mount("/", h.AdminRouteExecutionRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodPatch, "/route-executions/"+eid.String(), strings.NewReader(`{`))
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)

	res2 := doReq(t, srv, http.MethodPatch, "/route-executions/"+eid.String(), strings.NewReader(`{}`))
	defer res2.Body.Close()
	require.Equal(t, http.StatusBadRequest, res2.StatusCode)

	res3 := doReq(t, srv, http.MethodPatch, "/route-executions/"+eid.String(), strings.NewReader(`{"status":"not-real"}`))
	defer res3.Body.Close()
	require.Equal(t, http.StatusBadRequest, res3.StatusCode)

	res4 := doReq(t, srv, http.MethodPatch, "/route-executions/"+eid.String(), strings.NewReader(`{"status":"cancelled"}`))
	defer res4.Body.Close()
	require.Equal(t, http.StatusOK, res4.StatusCode)

	h2 := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, patchStatus, nil)
	rt2 := chi.NewRouter()
	rt2.Route("/route-executions", func(sr chi.Router) {
		sr.Use(authMW(tenantID, officeUser, "tenant_admin"))
		sr.Mount("/", h2.AdminRouteExecutionRoutes())
	})
	srv2 := httptest.NewServer(rt2)
	defer srv2.Close()

	res5 := doReq(t, srv2, http.MethodPatch, "/route-executions/"+eid.String(), strings.NewReader(`{"status":"cancelled"}`))
	defer res5.Body.Close()
	require.Equal(t, http.StatusOK, res5.StatusCode)
}

func TestHTTP_AdminPatch_RoleOperationsForbidden(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	officeUser := uuid.New()
	eid := uuid.New()

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return nil, pgx.ErrNoRows
	}}

	patch := &stubPatch{fn: func(context.Context, uuid.UUID, uuid.UUID, rexecapp.PatchRouteExecutionInput) (*rexecd.RouteExecution, error) {
		require.Fail(t, "patch must not run when JWT role is operations (RN-09.17)")
		return nil, nil
	}}

	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, patch, nil)

	rt := chi.NewRouter()
	rt.Route("/route-executions", func(sr chi.Router) {
		sr.Use(authMW(tenantID, officeUser, "operations"))
		sr.Mount("/", h.AdminRouteExecutionRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodPatch, "/route-executions/"+eid.String(), strings.NewReader(`{"status":"cancelled"}`))
	defer res.Body.Close()
	require.Equal(t, http.StatusForbidden, res.StatusCode)
}

func TestHTTP_AdminGet_InvalidUUID(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	officeUser := uuid.New()
	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return nil, pgx.ErrNoRows
	}}
	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	rt := chi.NewRouter()
	rt.Route("/route-executions", func(sr chi.Router) {
		sr.Use(authMW(tenantID, officeUser, "tenant_admin"))
		sr.Mount("/", h.AdminRouteExecutionRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/route-executions/not-uuid", nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusBadRequest, res.StatusCode)
}

func TestHTTP_AdminGet_OK(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	officeUser := uuid.New()
	eid := uuid.New()
	jid := uuid.New()
	rid := uuid.New()
	vid := uuid.New()
	did := uuid.New()
	x := sampleRouteExecution(tenantID, jid, rid, vid, did)

	dr := &stubDriverReader{getByUser: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
		return nil, pgx.ErrNoRows
	}}
	get := &stubGetExecAdmin{fn: func(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
		return x, nil
	}}
	h := newStubHandler(t, dr, nil, nil, nil, nil, nil, nil, nil, get, nil, nil, nil, nil)

	rt := chi.NewRouter()
	rt.Route("/route-executions", func(sr chi.Router) {
		sr.Use(authMW(tenantID, officeUser, "tenant_admin"))
		sr.Mount("/", h.AdminRouteExecutionRoutes())
	})
	srv := httptest.NewServer(rt)
	defer srv.Close()

	res := doReq(t, srv, http.MethodGet, "/route-executions/"+eid.String(), nil)
	defer res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&envelope))
	require.Equal(t, x.ID.String(), envelope.Data["id"])
}
