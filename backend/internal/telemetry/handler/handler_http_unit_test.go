package handler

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

	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	tapp "github.com/FlavioVilaca/tracking/internal/telemetry/application"
	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

func telemetryAuthMW(tenantID, userID uuid.UUID) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithTenantID(r.Context(), tenantID)
			ctx = middleware.WithUserID(ctx, userID)
			ctx = middleware.WithUserRole(ctx, "driver")
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type stubTelDriverReader struct {
	drv *tdomain.DriverProfile
	err error
}

func (s stubTelDriverReader) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*tdomain.DriverProfile, error) {
	return s.drv, s.err
}

type ingestCtxStub struct {
	jid, vid uuid.UUID
	err      error
	mode     tdomain.IngestMode
}

func (c *ingestCtxStub) ResolveOperationalContext(context.Context, uuid.UUID, uuid.UUID) (tdomain.OperationalContext, error) {
	if c.err != nil {
		return tdomain.OperationalContext{}, c.err
	}
	mode := c.mode
	if mode == "" {
		mode = tdomain.IngestModeLiveAndTrail
	}
	return tdomain.OperationalContext{JourneyID: c.jid, VehicleID: c.vid, Mode: mode}, nil
}

type ingestAffStub struct{ ok bool }

func (a *ingestAffStub) ExecutionBelongsToDriverJourney(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) bool {
	return a.ok
}

type ingestLiveStub struct {
	next []bool
	i    int
}

func (s *ingestLiveStub) UpsertIfNewer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, tdomain.TelemetryPoint, time.Time, time.Duration) (bool, error) {
	if s.i >= len(s.next) {
		return false, nil
	}
	ok := s.next[s.i]
	s.i++
	return ok, nil
}

func (s *ingestLiveStub) Delete(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

type ingestTrailStub struct{}

func (ingestTrailStub) AppendBatch(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, []tdomain.TelemetryPoint, []time.Time) error {
	return nil
}

func newTestTelemetryRouter(h *Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(telemetryAuthMW(uuid.New(), uuid.New()))
	h.AttachTo(r)
	return r
}

func TestMapTelemetryErr_StatusCodes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"no journey", tdomain.ErrNoActiveJourney, http.StatusNotFound, "NOT_FOUND"},
		{"vehicle unresolved", tdomain.ErrTelemetryVehicleUnresolved, http.StatusUnprocessableEntity, "TELEMETRY_VEHICLE_CONTEXT_UNAVAILABLE"},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			mapTelemetryErr(rr, tc.err)
			require.Equal(t, tc.status, rr.Code)
			var env struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			require.NoError(t, json.NewDecoder(rr.Body).Decode(&env))
			require.Equal(t, tc.code, env.Error.Code)
		})
	}
}

func TestPostBatch_UnconfiguredHandler_Internal(t *testing.T) {
	t.Parallel()
	h := &Handler{}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", strings.NewReader("{}"))
	h.postBatch(rr, req)
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestPostBatch_DriverNotLinked_Forbidden(t *testing.T) {
	t.Parallel()
	uc := tapp.NewIngestBatchUseCase(
		&ingestCtxStub{jid: uuid.New(), vid: uuid.New()},
		&ingestAffStub{ok: true},
		&ingestLiveStub{next: []bool{true}},
		&ingestTrailStub{},
		nil,
		9000,
	)
	h := New(uc, stubTelDriverReader{err: tdomain.ErrDriverProfileNotLinked})
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	body := telemetrySampleBatchBody(t, 1)
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", bytes.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)
}

func TestPostBatch_InvalidJSON(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", strings.NewReader("{not json"))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostBatch_WrongDataType(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	body := `{"data":{"type":"wrong","attributes":{"points":[{"recorded_at":"` + ts + `","latitude":-23.5,"longitude":-46.6}]}}}`
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", strings.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostBatch_MissingDataType_BadRequest(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	body := `{"data":{"attributes":{"points":[{"recorded_at":"` + ts + `","latitude":-23.5,"longitude":-46.6}]}}}`
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", strings.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostBatch_EmptyPoints(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", strings.NewReader(
		`{"data":{"type":"telemetry_batch","attributes":{"points":[]}}}`,
	))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostBatch_TooManyPoints(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	raw := make([]map[string]any, 121)
	ts := time.Now().UTC()
	for i := range raw {
		raw[i] = map[string]any{
			"recorded_at": ts.Format(time.RFC3339Nano),
			"latitude":    -23.5,
			"longitude":   -46.6,
		}
	}
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type":       "telemetry_batch",
			"attributes": map[string]any{"points": raw},
		},
	})
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", bytes.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostBatch_InvalidCoordinates(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	body := `{"data":{"type":"telemetry_batch","attributes":{"points":[{"recorded_at":"` + ts + `","latitude":200,"longitude":0}]}}}`
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", strings.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostBatch_NoActiveJourney_NotFound(t *testing.T) {
	t.Parallel()
	uc := tapp.NewIngestBatchUseCase(
		&ingestCtxStub{err: tdomain.ErrNoActiveJourney},
		&ingestAffStub{ok: true},
		&ingestLiveStub{next: []bool{true}},
		&ingestTrailStub{},
		nil,
		9000,
	)
	h := New(uc, stubTelDriverReader{drv: &tdomain.DriverProfile{ID: uuid.New()}})
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", bytes.NewReader(telemetrySampleBatchBody(t, 1)))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusNotFound, rr.Code)
}

func TestPostBatch_VehicleUnresolved_Unprocessable(t *testing.T) {
	t.Parallel()
	uc := tapp.NewIngestBatchUseCase(
		&ingestCtxStub{err: tdomain.ErrTelemetryVehicleUnresolved},
		&ingestAffStub{ok: true},
		&ingestLiveStub{next: []bool{true}},
		&ingestTrailStub{},
		nil,
		9000,
	)
	h := New(uc, stubTelDriverReader{drv: &tdomain.DriverProfile{ID: uuid.New()}})
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", bytes.NewReader(telemetrySampleBatchBody(t, 1)))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestPostBatch_OK(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", bytes.NewReader(telemetrySampleBatchBody(t, 2)))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	var env struct {
		Data struct {
			Attributes struct {
				VehicleID     string `json:"vehicle_id"`
				AcceptedCount int    `json:"accepted_count"`
				DroppedCount  int    `json:"dropped_count"`
			} `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&env))
	require.Equal(t, 2, env.Data.Attributes.AcceptedCount)
	require.Equal(t, 0, env.Data.Attributes.DroppedCount)
	require.NotEmpty(t, env.Data.Attributes.VehicleID)
}

func TestRoutes_registersPostBatch(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := chi.NewRouter()
	r.Use(telemetryAuthMW(uuid.New(), uuid.New()))
	r.Mount("/", h.Routes())
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", bytes.NewReader(telemetrySampleBatchBody(t, 1)))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestPostBatch_DriverReaderGenericError(t *testing.T) {
	t.Parallel()
	jid, vid := uuid.New(), uuid.New()
	uc := tapp.NewIngestBatchUseCase(
		&ingestCtxStub{jid: jid, vid: vid},
		&ingestAffStub{ok: true},
		&ingestLiveStub{next: []bool{true}},
		&ingestTrailStub{},
		nil,
		9000,
	)
	h := New(uc, stubTelDriverReader{err: errors.New("db down")})
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", bytes.NewReader(telemetrySampleBatchBody(t, 1)))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestPostBatch_DroppedCount(t *testing.T) {
	t.Parallel()
	jid, vid := uuid.New(), uuid.New()
	uc := tapp.NewIngestBatchUseCase(
		&ingestCtxStub{jid: jid, vid: vid},
		&ingestAffStub{ok: true},
		&ingestLiveStub{next: []bool{true, false}},
		&ingestTrailStub{},
		nil,
		9000,
	)
	h := New(uc, stubTelDriverReader{drv: &tdomain.DriverProfile{ID: uuid.New()}})
	r := newTestTelemetryRouter(h)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", bytes.NewReader(telemetrySampleBatchBody(t, 2)))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	var env struct {
		Data struct {
			Attributes struct {
				AcceptedCount int `json:"accepted_count"`
				DroppedCount  int `json:"dropped_count"`
			} `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&env))
	require.Equal(t, 1, env.Data.Attributes.AcceptedCount)
	require.Equal(t, 1, env.Data.Attributes.DroppedCount)
}

func TestPostBatch_InvalidAccuracySpeedHeading(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	ts := time.Now().UTC().Format(time.RFC3339Nano)

	cases := []struct {
		name string
		body string
	}{
		{"accuracy negative", `{"data":{"type":"telemetry_batch","attributes":{"points":[{"recorded_at":"` + ts + `","latitude":-23.5,"longitude":-46.6,"accuracy_m":-1}]}}}`},
		{"speed negative", `{"data":{"type":"telemetry_batch","attributes":{"points":[{"recorded_at":"` + ts + `","latitude":-23.5,"longitude":-46.6,"speed":-1}]}}}`},
		{"heading out of range", `{"data":{"type":"telemetry_batch","attributes":{"points":[{"recorded_at":"` + ts + `","latitude":-23.5,"longitude":-46.6,"heading":361}]}}}`},
		{"invalid recorded_at", `{"data":{"type":"telemetry_batch","attributes":{"points":[{"recorded_at":"not-a-date","latitude":-23.5,"longitude":-46.6}]}}}`},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", strings.NewReader(tc.body))
			r.ServeHTTP(rr, req)
			require.Equal(t, http.StatusBadRequest, rr.Code)
		})
	}
}

func TestPostBatch_RFC3339Timestamp(t *testing.T) {
	t.Parallel()
	h := newHappyPathHandler(t)
	r := newTestTelemetryRouter(h)
	ts := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	body := `{"data":{"type":"telemetry_batch","attributes":{"points":[{"recorded_at":"` + ts + `","latitude":-23.5,"longitude":-46.6}]}}}`
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/telemetry/batches", strings.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func newHappyPathHandler(t *testing.T) *Handler {
	t.Helper()
	jid, vid := uuid.New(), uuid.New()
	uc := tapp.NewIngestBatchUseCase(
		&ingestCtxStub{jid: jid, vid: vid},
		&ingestAffStub{ok: true},
		&ingestLiveStub{next: []bool{true, true}},
		&ingestTrailStub{},
		nil,
		9000,
	)
	return New(uc, stubTelDriverReader{drv: &tdomain.DriverProfile{ID: uuid.New()}})
}

func telemetrySampleBatchBody(t *testing.T, n int) []byte {
	t.Helper()
	ts := time.Now().UTC()
	arr := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		arr = append(arr, map[string]any{
			"recorded_at": ts.Add(time.Duration(i) * time.Millisecond).Format(time.RFC3339Nano),
			"latitude":    -23.5,
			"longitude":   -46.6,
		})
	}
	raw, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type":       "telemetry_batch",
			"attributes": map[string]any{"points": arr},
		},
	})
	require.NoError(t, err)
	return raw
}
