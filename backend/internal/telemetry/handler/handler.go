package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	tapp "github.com/FlavioVilaca/tracking/internal/telemetry/application"
	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

// Handler exposes driver telemetry ingest (module 11).
type Handler struct {
	ingestUC *tapp.IngestBatchUseCase
	dr       tdomain.DriverProfileReader
}

func New(ingest *tapp.IngestBatchUseCase, dr tdomain.DriverProfileReader) *Handler {
	return &Handler{ingestUC: ingest, dr: dr}
}

// Routes mounts `/telemetry/batches` under `/drivers/me`.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	h.AttachTo(r)
	return r
}

// AttachTo registers telemetry routes directly on parent `drivers/me` mux (avoid double Mount("/", ...) with module 09).
func (h *Handler) AttachTo(sr chi.Router) {
	sr.Post("/telemetry/batches", h.postBatch)
}

type telemetryBatchHTTP struct {
	Data struct {
		Type       string `json:"type"`
		Attributes struct {
			Points []telemetryPointHTTP `json:"points"`
		} `json:"attributes"`
	} `json:"data"`
}

type telemetryPointHTTP struct {
	RecordedAt       string     `json:"recorded_at"`
	Latitude         float64    `json:"latitude"`
	Longitude        float64    `json:"longitude"`
	AccuracyM        *float64   `json:"accuracy_m,omitempty"`
	Speed            *float64   `json:"speed,omitempty"`
	Heading          *float64   `json:"heading,omitempty"`
	RouteExecutionID *uuid.UUID `json:"route_execution_id,omitempty"`
}

func (h *Handler) postBatch(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.ingestUC == nil || h.dr == nil {
		apierror.InternalServerError(w)
		return
	}

	tenantID := platformmw.TenantIDFromContext(r.Context())
	userID := platformmw.UserIDFromContext(r.Context())

	drv, err := h.dr.GetByUserID(r.Context(), tenantID, userID)
	if err != nil {
		if errors.Is(err, tdomain.ErrDriverProfileNotLinked) {
			apierror.Forbidden(w, "driver profile not linked to this token")
			return
		}
		apierror.Handle(w, err)
		return
	}
	if drv == nil {
		apierror.Forbidden(w, "driver profile not linked to this token")
		return
	}

	var body telemetryBatchHTTP
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.Data.Type != "telemetry_batch" {
		apierror.BadRequest(w, "data.type must be telemetry_batch", nil)
		return
	}
	rawPts := body.Data.Attributes.Points
	if len(rawPts) == 0 {
		apierror.BadRequest(w, "points cannot be empty", nil)
		return
	}
	if len(rawPts) > 120 {
		apierror.BadRequest(w, "maximum 120 points per batch", nil)
		return
	}

	points := make([]tdomain.TelemetryPoint, 0, len(rawPts))
	for i := range rawPts {
		p, vErr := decodePoint(rawPts[i])
		if vErr != nil {
			apierror.BadRequest(w, vErr.Error(), nil)
			return
		}
		points = append(points, p)
	}

	out, err := h.ingestUC.Execute(r.Context(), tenantID, drv.ID, points)
	if err != nil {
		mapTelemetryErr(w, err)
		return
	}

	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type": "telemetry_batch_result",
		"attributes": map[string]any{
			"vehicle_id":     out.VehicleID.String(),
			"accepted_count": out.AcceptedCount,
			"dropped_count":  out.DroppedCount,
		},
	})
}

func decodePoint(in telemetryPointHTTP) (tdomain.TelemetryPoint, error) {
	if in.AccuracyM != nil && *in.AccuracyM < 0 {
		return tdomain.TelemetryPoint{}, errors.New("accuracy_m must be >= 0")
	}
	if in.Latitude < -90 || in.Latitude > 90 || in.Longitude < -180 || in.Longitude > 180 {
		return tdomain.TelemetryPoint{}, tdomain.ErrInvalidCoordinates
	}
	if in.Speed != nil && *in.Speed < 0 {
		return tdomain.TelemetryPoint{}, errors.New("speed must be >= 0")
	}
	if in.Heading != nil && (*in.Heading < 0 || *in.Heading > 360) {
		return tdomain.TelemetryPoint{}, errors.New("heading must be between 0 and 360")
	}
	ts, err := time.Parse(time.RFC3339Nano, in.RecordedAt)
	if err != nil {
		ts, err = time.Parse(time.RFC3339, in.RecordedAt)
	}
	if err != nil {
		return tdomain.TelemetryPoint{}, tdomain.ErrInvalidRecordedAt
	}
	return tdomain.TelemetryPoint{
		RecordedAt:       ts.UTC(),
		Lat:              in.Latitude,
		Lng:              in.Longitude,
		AccuracyM:        in.AccuracyM,
		SpeedKmh:         in.Speed,
		Heading:          in.Heading,
		RouteExecutionID: in.RouteExecutionID,
	}, nil
}

func mapTelemetryErr(w http.ResponseWriter, err error) {
	if errors.Is(err, tdomain.ErrNoActiveJourney) {
		apierror.NotFound(w, "no active journey")
		return
	}
	if errors.Is(err, tdomain.ErrTelemetryVehicleUnresolved) {
		apierror.UnprocessableEntityWithCode(w, "TELEMETRY_VEHICLE_CONTEXT_UNAVAILABLE",
			"cannot resolve operational vehicle for telemetry — start a route or ensure a prior execution exists on the active journey", nil)
		return
	}
	apierror.Handle(w, err)
}
