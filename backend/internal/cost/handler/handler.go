package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	costapp "github.com/FlavioVilaca/tracking/internal/cost/application"
	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

const operationalCostEventType = "operational_cost_event"

// Handler exposes fuel supply and efficiency alert HTTP routes.
type Handler struct {
	dr              rexecd.DriverReader
	driverFuel      *costapp.CreateDriverFuelLogUseCase
	webFuel         *costapp.CreateWebFuelSupplyUseCase
	listFuelAlerts  *costapp.ListFuelAlertsUseCase
	reviewFuelAlert *costapp.ReviewFuelAlertUseCase
	perm            middleware.PermissionCache
}

// New constructs the fuel HTTP handler.
func New(
	dr rexecd.DriverReader,
	driverFuel *costapp.CreateDriverFuelLogUseCase,
	webFuel *costapp.CreateWebFuelSupplyUseCase,
	listFuelAlerts *costapp.ListFuelAlertsUseCase,
	reviewFuelAlert *costapp.ReviewFuelAlertUseCase,
	perm middleware.PermissionCache,
) *Handler {
	return &Handler{
		dr:              dr,
		driverFuel:      driverFuel,
		webFuel:         webFuel,
		listFuelAlerts:  listFuelAlerts,
		reviewFuelAlert: reviewFuelAlert,
		perm:            perm,
	}
}

// Routes mounts `/cost/*` with RBAC (caller must apply RequireTenantScope).
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.With(middleware.RequirePermission("cost.fuel.create", h.perm)).Post("/fuel-supplies", h.postWebFuelSupply)
	r.With(middleware.RequirePermission("cost.read", h.perm)).Get("/fuel-alerts", h.getFuelAlerts)
	r.With(middleware.RequirePermission("cost.alert.review", h.perm)).Post("/fuel-alerts/{alertId}/review", h.postReviewFuelAlert)
	return r
}

// AttachDriverRoutes registers `POST /fuel-logs` on the driver mux (caller: driver role + tenant scope).
func (h *Handler) AttachDriverRoutes(sr chi.Router) {
	sr.Post("/fuel-logs", h.postDriverFuelLog)
}

func (h *Handler) postDriverFuelLog(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.driverFuel == nil || h.dr == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())

	d, err := h.dr.GetByUserID(r.Context(), tenantID, userID)
	if err != nil {
		apierror.Handle(w, err)
		return
	}
	if d == nil {
		apierror.Forbidden(w, "driver profile not linked")
		return
	}

	var body dataEnvelope
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.Data.Type != "fuel_log" {
		apierror.BadRequest(w, "data.type must be fuel_log", nil)
		return
	}
	var attrs driverFuelAttrs
	if err := json.Unmarshal(body.Data.Attributes, &attrs); err != nil {
		apierror.BadRequest(w, "invalid attributes", nil)
		return
	}
	if attrs.Liters <= 0 || attrs.OdometerKm < 0 {
		apierror.UnprocessableEntityWithCode(w, "INVALID_FUEL_INPUT", "liters must be positive; odometer_km must be non-negative", nil)
		return
	}
	occ, err := time.Parse(time.RFC3339Nano, attrs.OccurredAt)
	if err != nil {
		occ, err = time.Parse(time.RFC3339, attrs.OccurredAt)
	}
	if err != nil {
		apierror.BadRequest(w, "occurred_at must be RFC3339", nil)
		return
	}

	clientID := attrs.ClientEventID
	if clientID == uuid.Nil {
		clientID = uuid.New()
	}

	out, created, err := h.driverFuel.Execute(r.Context(), tenantID, d.ID, userID, costapp.CreateDriverFuelLogInput{
		Liters:        attrs.Liters,
		OdometerKm:    attrs.OdometerKm,
		OccurredAt:    occ,
		StationName:   attrs.StationName,
		InvoiceRef:    attrs.InvoiceRef,
		ReceiptS3Key:  attrs.ReceiptS3Key,
		ClientEventID: clientID,
	})
	if err != nil {
		writeCostErr(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	apierror.JSON(w, status, map[string]any{"data": costEventData(out)})
}

type dataEnvelope struct {
	Data struct {
		Type       string          `json:"type"`
		Attributes json.RawMessage `json:"attributes"`
	} `json:"data"`
}

type driverFuelAttrs struct {
	Liters        float64   `json:"liters"`
	OdometerKm    float64   `json:"odometer_km"`
	OccurredAt    string    `json:"occurred_at"`
	StationName   *string   `json:"station_name"`
	InvoiceRef    *string   `json:"invoice_ref"`
	ReceiptS3Key  *string   `json:"receipt_s3_key"`
	ClientEventID uuid.UUID `json:"client_event_id"`
}

func (h *Handler) postWebFuelSupply(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.webFuel == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())

	var body dataEnvelope
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.Data.Type != "fuel_supply" {
		apierror.BadRequest(w, "data.type must be fuel_supply", nil)
		return
	}
	var attrs struct {
		VehicleID     uuid.UUID  `json:"vehicle_id"`
		Liters        float64    `json:"liters"`
		OdometerKm    float64    `json:"odometer_km"`
		OccurredAt    string     `json:"occurred_at"`
		StationName   *string    `json:"station_name"`
		InvoiceRef    *string    `json:"invoice_ref"`
		OccurrenceID  *uuid.UUID `json:"occurrence_id"`
		ClientEventID uuid.UUID  `json:"client_event_id"`
	}
	if err := json.Unmarshal(body.Data.Attributes, &attrs); err != nil {
		apierror.BadRequest(w, "invalid attributes", nil)
		return
	}
	if attrs.VehicleID == uuid.Nil {
		apierror.BadRequest(w, "vehicle_id is required", nil)
		return
	}
	occ, err := parseRFC3339(attrs.OccurredAt)
	if err != nil {
		apierror.BadRequest(w, "occurred_at must be RFC3339", nil)
		return
	}
	cid := attrs.ClientEventID
	if cid == uuid.Nil {
		cid = uuid.New()
	}
	out, _, err := h.webFuel.Execute(r.Context(), tenantID, userID, costapp.CreateWebFuelSupplyInput{
		VehicleID:     attrs.VehicleID,
		Liters:        attrs.Liters,
		OdometerKm:    attrs.OdometerKm,
		OccurredAt:    occ,
		StationName:   attrs.StationName,
		InvoiceRef:    attrs.InvoiceRef,
		OccurrenceID:  attrs.OccurrenceID,
		ClientEventID: cid,
	})
	if err != nil {
		writeCostErr(w, err)
		return
	}
	apierror.JSON(w, http.StatusCreated, map[string]any{"data": costEventData(out)})
}

func (h *Handler) getFuelAlerts(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.listFuelAlerts == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := pagination.ParseParams(r)
	f := costd.FuelAlertListFilter{Page: p.Page, PerPage: p.PerPage}
	if qs := r.URL.Query().Get("vehicle_id"); qs != "" {
		id, err := uuid.Parse(qs)
		if err != nil {
			apierror.BadRequest(w, "vehicle_id must be a UUID", nil)
			return
		}
		f.VehicleID = &id
	}
	if qs := r.URL.Query().Get("status"); qs != "" {
		st := costd.FuelAlertStatus(qs)
		f.Status = &st
	}
	if qs := r.URL.Query().Get("severity"); qs != "" {
		sev := costd.FuelAlertSeverity(qs)
		f.Severity = &sev
	}
	out, err := h.listFuelAlerts.Execute(r.Context(), tenantID, f)
	if err != nil {
		writeCostErr(w, err)
		return
	}
	items := make([]map[string]any, 0, len(out.Alerts))
	for _, a := range out.Alerts {
		items = append(items, fuelAlertData(a))
	}
	res := pagination.NewResult(items, int(out.Total), p)
	apierror.JSON(w, http.StatusOK, map[string]any{
		"data":          res.Data,
		"pagination":    res.Pagination,
		"pending_count": out.PendingCount,
	})
}

func (h *Handler) postReviewFuelAlert(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.reviewFuelAlert == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	alertID, err := uuid.Parse(chi.URLParam(r, "alertId"))
	if err != nil {
		apierror.BadRequest(w, "alertId must be a UUID", nil)
		return
	}
	var body struct {
		ReviewNote *string `json:"review_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.reviewFuelAlert.Execute(r.Context(), tenantID, alertID, userID, body.ReviewNote)
	if err != nil {
		writeCostErr(w, err)
		return
	}
	apierror.JSON(w, http.StatusOK, map[string]any{"data": fuelAlertData(out)})
}

func fuelAlertData(a costd.FuelEfficiencyAlert) map[string]any {
	m := map[string]any{
		"id":                    a.ID.String(),
		"tenant_id":             a.TenantID.String(),
		"vehicle_id":            a.VehicleID.String(),
		"cost_event_id":         a.CostEventID.String(),
		"km_per_liter":          a.KmPerLiter,
		"baseline_km_per_liter": a.BaselineKmPerLiter,
		"deviation_pct":         a.DeviationPct,
		"severity":              string(a.Severity),
		"status":                string(a.Status),
		"created_at":            a.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if a.ReviewedBy != nil {
		m["reviewed_by"] = a.ReviewedBy.String()
	}
	if a.ReviewedAt != nil {
		m["reviewed_at"] = a.ReviewedAt.UTC().Format(time.RFC3339Nano)
	}
	if a.ReviewNote != nil {
		m["review_note"] = *a.ReviewNote
	}
	return map[string]any{
		"type":       "fuel_efficiency_alert",
		"attributes": m,
	}
}

func parseRFC3339(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Parse(time.RFC3339, s)
	}
	return t, nil
}

func costEventData(ev costd.CostEvent) map[string]any {
	var payload any
	_ = json.Unmarshal(ev.Payload, &payload)
	if payload == nil {
		payload = map[string]any{}
	}
	attrs := map[string]any{
		"id":              ev.ID.String(),
		"tenant_id":       ev.TenantID.String(),
		"vehicle_id":      ev.VehicleID.String(),
		"event_type":      ev.EventType.String(),
		"occurred_at":     ev.OccurredAt.UTC().Format(time.RFC3339Nano),
		"source":          ev.Source,
		"created_by":      ev.CreatedBy.String(),
		"created_at":      ev.CreatedAt.UTC().Format(time.RFC3339Nano),
		"payload":         payload,
		"client_event_id": ev.ClientEventID.String(),
	}
	if ev.Amount != "" {
		attrs["amount"] = mustParseFloat(ev.Amount)
	}
	if ev.Currency != "" {
		attrs["currency"] = ev.Currency
	}
	if ev.RefersToEventID != nil {
		attrs["refers_to_event_id"] = ev.RefersToEventID.String()
	}
	if ev.Reason != nil {
		attrs["reason"] = *ev.Reason
	}
	return map[string]any{
		"type":       operationalCostEventType,
		"attributes": attrs,
	}
}

func mustParseFloat(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func writeCostErr(w http.ResponseWriter, err error) {
	var br *costapp.BusinessRuleViolation
	if errors.As(err, &br) {
		apierror.UnprocessableEntityWithCode(w, br.Code, br.Message, nil)
		return
	}
	if errors.Is(err, costd.ErrNoActiveJourney) {
		apierror.NotFoundWithCode(w, "FUEL_LOG_NO_JOURNEY", "no active journey")
		return
	}
	if errors.Is(err, costd.ErrNoOperationalVehicle) {
		apierror.NotFoundWithCode(w, "FUEL_LOG_NO_VEHICLE", "no operational vehicle resolved for fuel log")
		return
	}
	if errors.Is(err, costd.ErrCostEventNotFound) {
		apierror.NotFound(w, "cost event not found")
		return
	}
	if errors.Is(err, costd.ErrFuelAlertNotFound) {
		apierror.NotFound(w, "fuel alert not found")
		return
	}
	apierror.Handle(w, err)
}
