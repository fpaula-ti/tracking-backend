// Package handler exposes HTTP routes for driver journey and route executions (module 09).
package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
	notifapp "github.com/FlavioVilaca/tracking/internal/platform/notification/application"
	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

const timeRFC3339Nano = "2006-01-02T15:04:05.999999999Z07:00"

// Handler wires HTTP to route execution use cases.
type Handler struct {
	dr rexecd.DriverReader

	getActiveJourney GetActiveJourneyRunner
	startJourney     StartJourneyRunner
	endJourney       EndJourneyRunner
	createExecution  CreateRouteExecutionRunner
	postEvent        PostExecutionEventRunner
	assumeExecution  AssumeRouteExecutionRunner
	getExecDriver    GetRouteExecutionDriverRunner
	getExecAdmin     GetRouteExecutionAdminRunner
	listMyExec       ListMyRouteExecutionsRunner
	listAdminExec    ListRouteExecutionsAdminRunner
	patchExec        PatchRouteExecutionRunner
	getOpView        GetDriverRouteOperationalViewRunner

	push notifapp.PushDispatcher
}

// HandlerOption configures [Handler] construction.
type HandlerOption func(*Handler)

// WithPushDispatcher registers FCM (or other) notification after driver assignment and future route-change pushes.
func WithPushDispatcher(d notifapp.PushDispatcher) HandlerOption {
	return func(h *Handler) {
		h.push = d
	}
}

// New constructs Handler.
func New(
	dr rexecd.DriverReader,
	getActiveJourney GetActiveJourneyRunner,
	startJourney StartJourneyRunner,
	endJourney EndJourneyRunner,
	createExecution CreateRouteExecutionRunner,
	postEvent PostExecutionEventRunner,
	assumeExecution AssumeRouteExecutionRunner,
	getExecDriver GetRouteExecutionDriverRunner,
	getExecAdmin GetRouteExecutionAdminRunner,
	listMyExec ListMyRouteExecutionsRunner,
	listAdminExec ListRouteExecutionsAdminRunner,
	patchExec PatchRouteExecutionRunner,
	getOpView GetDriverRouteOperationalViewRunner,
	opts ...HandlerOption,
) *Handler {
	h := &Handler{
		dr:               dr,
		getActiveJourney: getActiveJourney,
		startJourney:     startJourney,
		endJourney:       endJourney,
		createExecution:  createExecution,
		postEvent:        postEvent,
		assumeExecution:  assumeExecution,
		getExecDriver:    getExecDriver,
		getExecAdmin:     getExecAdmin,
		listMyExec:       listMyExec,
		listAdminExec:    listAdminExec,
		patchExec:        patchExec,
		getOpView:        getOpView,
	}
	for _, o := range opts {
		o(h)
	}
	return h
}

// DriverMeRoutes mounts /journey and /route-executions (caller: RequireTenantScope + driver role).
func (h *Handler) DriverMeRoutes() http.Handler {
	r := chi.NewRouter()
	r.Get("/journey", h.getActiveJourneyHTTP)
	r.Post("/journey", h.startJourneyHTTP)
	r.Patch("/journey", h.endJourneyHTTP)
	r.Get("/route-executions", h.listMyRouteExecutionsHTTP)
	r.Post("/route-executions", h.createMyRouteExecutionHTTP)
	r.Route("/route-executions/{routeExecutionId}", func(sr chi.Router) {
		sr.Get("/", h.getMyRouteExecutionHTTP)
		if h.getOpView != nil {
			sr.Get("/operational-view", h.getMyRouteOperationalViewHTTP)
		}
		sr.Post("/events", h.postMyRouteExecutionEventHTTP)
		sr.Post("/assume", h.assumeMyRouteExecutionHTTP)
	})
	return r
}

// AdminRouteExecutionRoutes mounts tenant-scoped list/detail/patch with role gates from OpenAPI x-required-roles.
func (h *Handler) AdminRouteExecutionRoutes() http.Handler {
	r := chi.NewRouter()
	officeRead := middleware.RequireAnyRole("tenant_admin", "route_manager", "operations", "viewer")
	officePatch := middleware.RequireAnyRole("tenant_admin", "route_manager")
	r.Group(func(rr chi.Router) {
		rr.Use(officeRead)
		rr.Get("/", h.listAdminRouteExecutionsHTTP)
		rr.Get("/{routeExecutionId}", h.getAdminRouteExecutionHTTP)
	})
	r.With(officePatch).Patch("/{routeExecutionId}", h.patchAdminRouteExecutionHTTP)
	return r
}

func (h *Handler) getActiveJourneyHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	d, ok := h.driverFromRequest(w, r, tenantID)
	if !ok {
		return
	}
	j, err := h.getActiveJourney.Execute(r.Context(), tenantID, d.ID)
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	if j == nil {
		apierror.NotFound(w, "no active journey")
		return
	}
	apierror.JSONData(w, http.StatusOK, journeyToJSON(j, d.BaseLat, d.BaseLng))
}

type journeyStartRequest struct {
	OperationalDate string     `json:"operational_date"`
	StartedAt       string     `json:"started_at"`
	StartLat        *float64   `json:"start_lat"`
	StartLng        *float64   `json:"start_lng"`
	ClientEventID   *uuid.UUID `json:"client_event_id"`
}

func (h *Handler) startJourneyHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	d, ok := h.driverFromRequest(w, r, tenantID)
	if !ok {
		return
	}
	var req journeyStartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	opDay, err := time.Parse("2006-01-02", req.OperationalDate)
	if err != nil {
		apierror.BadRequest(w, "operational_date must be YYYY-MM-DD", nil)
		return
	}
	startedAt, err := time.Parse(time.RFC3339Nano, req.StartedAt)
	if err != nil {
		startedAt, err = time.Parse(time.RFC3339, req.StartedAt)
	}
	if err != nil {
		apierror.BadRequest(w, "started_at must be RFC3339 date-time", nil)
		return
	}
	out, err := h.startJourney.Execute(r.Context(), tenantID, d.ID, rexecapp.StartJourneyInput{
		OperationalDate: opDay,
		StartedAt:       startedAt,
		StartLat:        req.StartLat,
		StartLng:        req.StartLng,
		ClientEventID:   req.ClientEventID,
	})
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, journeyToJSON(out, d.BaseLat, d.BaseLng))
}

type journeyEndRequest struct {
	EndedAt       string     `json:"ended_at"`
	EndLat        *float64   `json:"end_lat"`
	EndLng        *float64   `json:"end_lng"`
	ClientEventID *uuid.UUID `json:"client_event_id"`
}

func (h *Handler) endJourneyHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	d, ok := h.driverFromRequest(w, r, tenantID)
	if !ok {
		return
	}
	var req journeyEndRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	endedAt, err := time.Parse(time.RFC3339Nano, req.EndedAt)
	if err != nil {
		endedAt, err = time.Parse(time.RFC3339, req.EndedAt)
	}
	if err != nil {
		apierror.BadRequest(w, "ended_at must be RFC3339 date-time", nil)
		return
	}
	out, err := h.endJourney.Execute(r.Context(), tenantID, d.ID, rexecapp.EndJourneyInput{
		EndedAt:       endedAt,
		EndLat:        req.EndLat,
		EndLng:        req.EndLng,
		ClientEventID: req.ClientEventID,
	})
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, journeyToJSON(out, d.BaseLat, d.BaseLng))
}

func (h *Handler) listMyRouteExecutionsHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	ds := r.URL.Query().Get("operational_date")
	if ds == "" {
		apierror.BadRequest(w, "operational_date is required", nil)
		return
	}
	opDay, err := time.Parse("2006-01-02", ds)
	if err != nil {
		apierror.BadRequest(w, "operational_date must be YYYY-MM-DD", nil)
		return
	}
	items, err := h.listMyExec.Execute(r.Context(), tenantID, userID, opDay)
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for i := range items {
		out = append(out, routeExecutionToJSON(&items[i]))
	}
	perPage := len(out)
	if perPage < 1 {
		perPage = 1
	}
	apierror.JSON(w, http.StatusOK, pagination.NewResult(out, len(out), pagination.Params{Page: 1, PerPage: perPage}))
}

type routeExecutionCreateRequest struct {
	RouteID            uuid.UUID `json:"route_id"`
	Direction          string    `json:"direction"`
	EffectiveVehicleID uuid.UUID `json:"effective_vehicle_id"`
	RoutePublishedVers *int      `json:"route_published_version"`
}

func (h *Handler) createMyRouteExecutionHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	var req routeExecutionCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	dir := rexecd.RouteExecutionDirection(req.Direction)
	if !dir.Valid() {
		apierror.BadRequest(w, "direction must be outbound or inbound", nil)
		return
	}
	out, err := h.createExecution.Execute(r.Context(), tenantID, userID, rexecapp.CreateRouteExecutionInput{
		RouteID:            req.RouteID,
		Direction:          dir,
		EffectiveVehicleID: req.EffectiveVehicleID,
		PublishedVersion:   req.RoutePublishedVers,
	})
	if err != nil {
		if err.Error() == "invalid direction" {
			apierror.BadRequest(w, err.Error(), nil)
			return
		}
		writeRouteExecutionErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, routeExecutionToJSON(out))
}

func (h *Handler) getMyRouteExecutionHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	eid, ok := parseUUIDParam(w, chi.URLParam(r, "routeExecutionId"))
	if !ok {
		return
	}
	ex, err := h.getExecDriver.Execute(r.Context(), tenantID, userID, eid)
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeExecutionToJSON(ex))
}

func (h *Handler) getMyRouteOperationalViewHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	eid, ok := parseUUIDParam(w, chi.URLParam(r, "routeExecutionId"))
	if !ok {
		return
	}
	v, err := h.getOpView.Execute(r.Context(), tenantID, userID, eid)
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, driverOperationalViewToJSON(v))
}

type executionEventRequest struct {
	ClientEventID    uuid.UUID       `json:"client_event_id"`
	DeviceOccurredAt string          `json:"device_occurred_at"`
	EventType        string          `json:"event_type"`
	PassengerID      *uuid.UUID      `json:"passenger_id"`
	PickupPointID    *uuid.UUID      `json:"pickup_point_id"`
	Payload          json.RawMessage `json:"payload"`
}

func (h *Handler) postMyRouteExecutionEventHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	eid, ok := parseUUIDParam(w, chi.URLParam(r, "routeExecutionId"))
	if !ok {
		return
	}
	var req executionEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	at, err := time.Parse(time.RFC3339Nano, req.DeviceOccurredAt)
	if err != nil {
		at, err = time.Parse(time.RFC3339, req.DeviceOccurredAt)
	}
	if err != nil {
		apierror.BadRequest(w, "device_occurred_at must be RFC3339 date-time", nil)
		return
	}
	payload := []byte(req.Payload)
	if len(req.Payload) == 0 {
		payload = nil
	}
	ev, created, _, err := h.postEvent.Execute(r.Context(), tenantID, userID, eid, rexecapp.PostExecutionEventInput{
		ClientEventID:    req.ClientEventID,
		DeviceOccurredAt: at,
		EventType:        rexecd.ExecutionEventType(req.EventType),
		PassengerID:      req.PassengerID,
		PickupPointID:    req.PickupPointID,
		Payload:          payload,
	})
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	apierror.JSONData(w, status, executionEventToJSON(ev))
}

type assumeRequest struct {
	EffectiveVehicleID *uuid.UUID `json:"effective_vehicle_id"`
}

func (h *Handler) assumeMyRouteExecutionHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	eid, ok := parseUUIDParam(w, chi.URLParam(r, "routeExecutionId"))
	if !ok {
		return
	}
	var req assumeRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	out, err := h.assumeExecution.Execute(r.Context(), tenantID, userID, eid, rexecapp.AssumeRouteExecutionInput{
		EffectiveVehicleID: req.EffectiveVehicleID,
	})
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, routeExecutionToJSON(out))
}

func (h *Handler) listAdminRouteExecutionsHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := parseAdminListPagination(r)
	q := r.URL.Query()

	var opDay *time.Time
	if ds := q.Get("operational_date"); ds != "" {
		t, err := time.Parse("2006-01-02", ds)
		if err != nil {
			apierror.BadRequest(w, "operational_date must be YYYY-MM-DD", nil)
			return
		}
		t = t.UTC().Truncate(24 * time.Hour)
		opDay = &t
	}
	var drv *uuid.UUID
	if s := q.Get("driver_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			apierror.BadRequest(w, "invalid driver_id", nil)
			return
		}
		drv = &id
	}
	st, err := rexecapp.ParseExecutionStatus(q.Get("status"))
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	items, total, err := h.listAdminExec.Execute(r.Context(), rexecd.ExecutionListFilter{
		TenantID:        tenantID,
		OperationalDate: opDay,
		DriverID:        drv,
		Status:          st,
		Page:            p.Page,
		PerPage:         p.PerPage,
	})
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for i := range items {
		out = append(out, routeExecutionToJSON(&items[i]))
	}
	apierror.JSON(w, http.StatusOK, pagination.NewResult(out, total, p))
}

func (h *Handler) getAdminRouteExecutionHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	eid, ok := parseUUIDParam(w, chi.URLParam(r, "routeExecutionId"))
	if !ok {
		return
	}
	ex, err := h.getExecAdmin.Execute(r.Context(), tenantID, eid)
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeExecutionToJSON(ex))
}

type patchExecutionRequest struct {
	EffectiveDriverID *uuid.UUID `json:"effective_driver_id"`
	Status            *string    `json:"status"`
}

func (h *Handler) patchAdminRouteExecutionHTTP(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	eid, ok := parseUUIDParam(w, chi.URLParam(r, "routeExecutionId"))
	if !ok {
		return
	}
	var req patchExecutionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if req.Status == nil && req.EffectiveDriverID == nil {
		apierror.BadRequest(w, "effective_driver_id or status is required", nil)
		return
	}
	in := rexecapp.PatchRouteExecutionInput{EffectiveDriverID: req.EffectiveDriverID}
	if req.Status != nil {
		st := rexecd.RouteExecutionStatus(*req.Status)
		if !st.Valid() {
			apierror.BadRequest(w, "invalid status", nil)
			return
		}
		in.Status = &st
	}
	out, err := h.patchExec.Execute(r.Context(), tenantID, eid, in)
	if err != nil {
		writeRouteExecutionErr(w, err)
		return
	}
	if h.push != nil && req.EffectiveDriverID != nil && out != nil && out.Status == rexecd.ExecAwaitingDriver {
		if err := h.push.SendRouteAssignToDriver(r.Context(), tenantID, *req.EffectiveDriverID, out.ID); err != nil {
			slog.WarnContext(r.Context(), "route_assign_push_notify_failed", "tenant_id", tenantID, "route_execution_id", out.ID, "err", err)
		}
	}
	apierror.JSONData(w, http.StatusOK, routeExecutionToJSON(out))
}

func (h *Handler) driverFromRequest(w http.ResponseWriter, r *http.Request, tenantID uuid.UUID) (*rexecd.DriverBrief, bool) {
	userID := middleware.UserIDFromContext(r.Context())
	d, err := h.dr.GetByUserID(r.Context(), tenantID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeRouteExecutionErr(w, rexecd.DriverJWTNotLinkedError())
			return nil, false
		}
		writeRouteExecutionErr(w, err)
		return nil, false
	}
	if d == nil {
		writeRouteExecutionErr(w, rexecd.DriverJWTNotLinkedError())
		return nil, false
	}
	return d, true
}

func parseUUIDParam(w http.ResponseWriter, s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		apierror.BadRequest(w, "invalid UUID in path", nil)
		return uuid.Nil, false
	}
	return id, true
}

func parseAdminListPagination(r *http.Request) pagination.Params {
	q := r.URL.Query()
	page := pagination.DefaultPage
	if v := q.Get("page"); v != "" {
		page = parsePaginationInt(v, 1, 0, pagination.DefaultPage)
	}
	perPage := 20
	if v := q.Get("per_page"); v != "" {
		perPage = parsePaginationInt(v, 1, pagination.MaxPerPage, 20)
	}
	if page < 1 {
		page = pagination.DefaultPage
	}
	if perPage < 1 {
		perPage = 20
	}
	return pagination.Params{Page: page, PerPage: perPage}
}

func journeyToJSON(j *rexecd.DriverJourney, driverBaseLat, driverBaseLng *float64) map[string]any {
	m := map[string]any{
		"id":               j.ID.String(),
		"tenant_id":        j.TenantID.String(),
		"driver_id":        j.DriverID.String(),
		"operational_date": j.OperationalDate.UTC().Format("2006-01-02"),
		"status":           string(j.Status),
		"started_at":       j.StartedAt.UTC().Format(timeRFC3339Nano),
		"start_lat":        j.StartLat,
		"start_lng":        j.StartLng,
		"ended_at":         nil,
		"end_lat":          nil,
		"end_lng":          nil,
		"created_at":       j.CreatedAt.UTC().Format(timeRFC3339Nano),
		"updated_at":       j.UpdatedAt.UTC().Format(timeRFC3339Nano),
	}
	if driverBaseLat != nil && driverBaseLng != nil {
		m["driver_base_lat"] = *driverBaseLat
		m["driver_base_lng"] = *driverBaseLng
	} else {
		m["driver_base_lat"] = nil
		m["driver_base_lng"] = nil
	}
	if j.EndedAt != nil {
		m["ended_at"] = j.EndedAt.UTC().Format(timeRFC3339Nano)
	}
	if j.EndLat != nil {
		m["end_lat"] = *j.EndLat
	}
	if j.EndLng != nil {
		m["end_lng"] = *j.EndLng
	}
	return m
}

func driverOperationalViewToJSON(v *rexecapp.DriverRouteOperationalView) map[string]any {
	x := v.Execution
	stops := make([]map[string]any, 0, len(v.PickupStops))
	for _, p := range v.PickupStops {
		stops = append(stops, map[string]any{
			"id":             p.ID.String(),
			"sequence_order": p.SequenceOrder,
			"reference_name": p.ReferenceName,
			"lat":            p.Lat,
			"lng":            p.Lng,
		})
	}
	pax := make([]map[string]any, 0, len(v.Passengers))
	for _, p := range v.Passengers {
		row := map[string]any{
			"id":   p.ID.String(),
			"name": p.Name,
		}
		if p.PickupPointID != nil {
			row["pickup_point_id"] = p.PickupPointID.String()
		} else {
			row["pickup_point_id"] = nil
		}
		if p.PhotoURL != nil && *p.PhotoURL != "" {
			row["photo_url"] = *p.PhotoURL
		} else {
			row["photo_url"] = nil
		}
		pax = append(pax, row)
	}
	out := map[string]any{
		"route_execution":             routeExecutionToJSON(x),
		"route_name":                  v.RouteName,
		"route_code":                  v.RouteCode,
		"encoded_polyline":            nil,
		"route_published_version_now": v.RoutePublishedVersionNow,
		"route_version_mismatch":      v.RouteVersionMismatch,
		"pickup_points":               stops,
		"passengers":                  pax,
	}
	if v.EncodedPolyline != nil {
		out["encoded_polyline"] = *v.EncodedPolyline
	}
	return out
}

func routeExecutionToJSON(x *rexecd.RouteExecution) map[string]any {
	m := map[string]any{
		"id":                      x.ID.String(),
		"tenant_id":               x.TenantID.String(),
		"journey_id":              x.JourneyID.String(),
		"route_id":                x.RouteID.String(),
		"operational_date":        x.OperationalDate.UTC().Format("2006-01-02"),
		"direction":               string(x.Direction),
		"effective_vehicle_id":    x.EffectiveVehicleID.String(),
		"effective_driver_id":     x.EffectiveDriverID.String(),
		"status":                  string(x.Status),
		"started_at":              nil,
		"ended_at":                nil,
		"route_published_version": nil,
		"contingencia_ref":        nil,
		"created_at":              x.CreatedAt.UTC().Format(timeRFC3339Nano),
		"updated_at":              x.UpdatedAt.UTC().Format(timeRFC3339Nano),
	}
	if x.StartedAt != nil {
		m["started_at"] = x.StartedAt.UTC().Format(timeRFC3339Nano)
	}
	if x.EndedAt != nil {
		m["ended_at"] = x.EndedAt.UTC().Format(timeRFC3339Nano)
	}
	if x.RoutePublishedVersion != nil {
		m["route_published_version"] = *x.RoutePublishedVersion
	}
	if x.ContingenciaRef != nil {
		m["contingencia_ref"] = x.ContingenciaRef.String()
	}
	return m
}

func executionEventToJSON(e *rexecd.ExecutionEvent) map[string]any {
	var reID any
	if e.RouteExecutionID != nil {
		reID = e.RouteExecutionID.String()
	}
	var jid any
	if e.JourneyID != nil {
		jid = e.JourneyID.String()
	}
	m := map[string]any{
		"id":                 e.ID.String(),
		"tenant_id":          e.TenantID.String(),
		"route_execution_id": reID,
		"journey_id":         jid,
		"event_type":         string(e.EventType),
		"client_event_id":    e.ClientEventID.String(),
		"device_occurred_at": e.DeviceOccurredAt.UTC().Format(timeRFC3339Nano),
		"received_at":        e.ReceivedAt.UTC().Format(timeRFC3339Nano),
	}
	return m
}
