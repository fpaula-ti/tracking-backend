package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	mapp "github.com/FlavioVilaca/tracking/internal/monitoring/application"
	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// Handler exposes module 10 read APIs for office-operational dashboard.
type Handler struct {
	snapUC         *mapp.GetLiveSnapshotUseCase
	boardUC        *mapp.GetExecutionBoardUseCase
	streamInterval time.Duration
}

// New wires monitoring HTTP handlers.
func New(
	snapUC *mapp.GetLiveSnapshotUseCase,
	boardUC *mapp.GetExecutionBoardUseCase,
	streamInterval time.Duration,
) *Handler {
	if streamInterval <= 0 {
		streamInterval = 10 * time.Second
	}
	return &Handler{snapUC: snapUC, boardUC: boardUC, streamInterval: streamInterval}
}

// Routes mounts monitoring endpoints relative to `/api/v1/monitoring`.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/live-snapshot", h.getLiveSnapshot)
	r.Get("/live-stream", h.getLiveStream)
	r.Get("/routes/{routeId}/execution-board", h.getExecutionBoard)
	return r
}

type liveSnapshotQuery struct {
	operationalDate string
	routeFilter     *uuid.UUID
}

func parseLiveSnapshotQuery(r *http.Request) (liveSnapshotQuery, error) {
	ds := r.URL.Query().Get("operational_date")
	if ds == "" {
		return liveSnapshotQuery{}, errOperationalDateRequired
	}
	var routeFilter *uuid.UUID
	if qs := r.URL.Query().Get("route_id"); qs != "" {
		id, err := uuid.Parse(qs)
		if err != nil {
			return liveSnapshotQuery{}, errRouteIDInvalid
		}
		routeFilter = &id
	}
	return liveSnapshotQuery{operationalDate: ds, routeFilter: routeFilter}, nil
}

var (
	errOperationalDateRequired = errors.New("operational_date query is required")
	errRouteIDInvalid          = errors.New("route_id query must be a UUID")
)

func writeLiveSnapshotQueryError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, errOperationalDateRequired):
		apierror.BadRequest(w, errOperationalDateRequired.Error(), nil)
		return true
	case errors.Is(err, errRouteIDInvalid):
		apierror.BadRequest(w, errRouteIDInvalid.Error(), nil)
		return true
	default:
		return false
	}
}

func buildLiveSnapshotEnvelope(out mdomain.LiveSnapshot) liveSnapshotEnvelope {
	vlist := make([]vehicleMarkerResp, 0, len(out.Vehicles))
	for _, vm := range out.Vehicles {
		vlist = append(vlist, vehicleMarkerResp{
			RouteExecutionID: vm.RouteExecutionID.String(),
			VehicleID:        vm.VehicleID.String(),
			VehicleLabel:     vm.VehicleLabel,
			Lat:              vm.Lat,
			Lng:              vm.Lng,
			RecordedAt:       vm.RecordedAt,
			Stale:            vm.Stale,
			MarkerStatus:     string(vm.MarkerStatus),
		})
	}
	elist := make([]executionSummaryResp, 0, len(out.Executions))
	for _, e := range out.Executions {
		elist = append(elist, executionSummaryResp{
			RouteExecutionID: e.RouteExecutionID.String(),
			RouteID:          e.RouteID.String(),
			RouteName:        e.RouteName,
			RouteCode:        e.RouteCode,
			Direction:        e.Direction,
			Status:           e.Status,
			BoardedCount:     e.BoardedCount,
			AbsentCount:      e.AbsentCount,
			PendingCount:     e.PendingCount,
			StartedAt:        e.StartedAt,
			EndedAt:          e.EndedAt,
		})
	}
	return liveSnapshotEnvelope{
		Data: liveSnapshotData{
			Type: snapshotType,
			Attributes: liveSnapshotAttrs{
				OperationalDate: out.OperationalDate,
				GeneratedAt:     out.GeneratedAt.UTC(),
				Vehicles:        vlist,
				Executions:      elist,
				Alerts:          emptyAlerts,
			},
		},
	}
}

func (h *Handler) getLiveSnapshot(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.snapUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := platformmw.TenantIDFromContext(r.Context())
	q, err := parseLiveSnapshotQuery(r)
	if err != nil {
		writeLiveSnapshotQueryError(w, err)
		return
	}

	out, err := h.snapUC.Execute(r.Context(), tenantID, q.operationalDate, q.routeFilter)
	if err != nil {
		if errors.Is(err, mapp.ErrInvalidOperationalDate) {
			apierror.BadRequest(w, err.Error(), nil)
			return
		}
		apierror.Handle(w, err)
		return
	}

	apierror.JSON(w, http.StatusOK, buildLiveSnapshotEnvelope(out))
}

func (h *Handler) getLiveStream(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.snapUC == nil {
		apierror.InternalServerError(w)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		apierror.InternalServerError(w)
		return
	}

	tenantID := platformmw.TenantIDFromContext(r.Context())
	q, err := parseLiveSnapshotQuery(r)
	if err != nil {
		writeLiveSnapshotQueryError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ctx := r.Context()
	ticker := time.NewTicker(h.streamInterval)
	defer ticker.Stop()

	sendSnapshot := func() bool {
		out, execErr := h.snapUC.Execute(ctx, tenantID, q.operationalDate, q.routeFilter)
		if execErr != nil {
			if errors.Is(execErr, mapp.ErrInvalidOperationalDate) {
				_, _ = fmt.Fprintf(w, "event: error\ndata: %q\n\n", execErr.Error())
				flusher.Flush()
				return false
			}
			return true
		}
		payload, marshalErr := json.Marshal(buildLiveSnapshotEnvelope(out))
		if marshalErr != nil {
			return true
		}
		if _, writeErr := fmt.Fprintf(w, "data: %s\n\n", payload); writeErr != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !sendSnapshot() {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, pingErr := fmt.Fprintf(w, ": ping\n\n"); pingErr != nil {
				return
			}
			flusher.Flush()
			if !sendSnapshot() {
				return
			}
		}
	}
}

func (h *Handler) getExecutionBoard(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.boardUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := platformmw.TenantIDFromContext(r.Context())
	ds := r.URL.Query().Get("operational_date")
	if ds == "" {
		apierror.BadRequest(w, "operational_date query is required", nil)
		return
	}

	routeIDStr := chi.URLParam(r, "routeId")
	routeID, err := uuid.Parse(routeIDStr)
	if err != nil {
		apierror.BadRequest(w, "route path id must be a UUID", nil)
		return
	}

	rows, err := h.boardUC.Execute(r.Context(), tenantID, routeID, ds)
	if err != nil {
		switch {
		case errors.Is(err, mapp.ErrInvalidOperationalDate):
			apierror.BadRequest(w, err.Error(), nil)
			return
		case errors.Is(err, mapp.ErrRouteNotFoundForTenant):
			apierror.NotFound(w, "route not found")
			return
		}
		apierror.Handle(w, err)
		return
	}

	rl := make([]boardRowResp, 0, len(rows))
	for _, row := range rows {
		rl = append(rl, boardRowResp{
			RouteExecutionID: row.RouteExecutionID.String(),
			PickupPointID:    row.PickupPointID.String(),
			SequenceOrder:    row.SequenceOrder,
			BoardedCount:     row.BoardedCount,
			AbsentCount:      row.AbsentCount,
			PendingCount:     row.PendingCount,
		})
	}

	apierror.JSON(w, http.StatusOK, routeBoardEnvelope{
		Data: routeBoardData{
			Type: routeBoardType,
			Attributes: routeBoardAttrs{
				OperationalDate: ds,
				RouteID:         routeID.String(),
				Rows:            rl,
			},
		},
	})
}

var emptyAlerts = []struct{}{}

const snapshotType = "monitoring_live_snapshot"
const routeBoardType = "monitoring_route_board"

type liveSnapshotEnvelope struct {
	Data liveSnapshotData `json:"data"`
}

type liveSnapshotData struct {
	Type       string            `json:"type"`
	Attributes liveSnapshotAttrs `json:"attributes"`
}

type liveSnapshotAttrs struct {
	OperationalDate string                 `json:"operational_date"`
	GeneratedAt     time.Time              `json:"generated_at"`
	Vehicles        []vehicleMarkerResp    `json:"vehicles"`
	Executions      []executionSummaryResp `json:"executions"`
	Alerts          []struct{}             `json:"alerts"` // MVP: always empty JSON [] (not null).
}

type vehicleMarkerResp struct {
	RouteExecutionID string     `json:"route_execution_id"`
	VehicleID        string     `json:"vehicle_id"`
	VehicleLabel     string     `json:"vehicle_label,omitempty"`
	Lat              *float64   `json:"lat,omitempty"`
	Lng              *float64   `json:"lng,omitempty"`
	RecordedAt       *time.Time `json:"recorded_at,omitempty"`
	Stale            bool       `json:"stale"`
	MarkerStatus     string     `json:"marker_status"`
}

type executionSummaryResp struct {
	RouteExecutionID string     `json:"route_execution_id"`
	RouteID          string     `json:"route_id"`
	RouteName        string     `json:"route_name,omitempty"`
	RouteCode        string     `json:"route_code,omitempty"`
	Direction        string     `json:"direction,omitempty"`
	Status           string     `json:"status"`
	BoardedCount     int64      `json:"boarded_count"`
	AbsentCount      int64      `json:"absent_count"`
	PendingCount     int64      `json:"pending_count"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	EndedAt          *time.Time `json:"ended_at,omitempty"`
}

type routeBoardEnvelope struct {
	Data routeBoardData `json:"data"`
}

type routeBoardData struct {
	Type       string          `json:"type"`
	Attributes routeBoardAttrs `json:"attributes"`
}

type routeBoardAttrs struct {
	OperationalDate string         `json:"operational_date"`
	RouteID         string         `json:"route_id"`
	Rows            []boardRowResp `json:"rows"`
}

type boardRowResp struct {
	RouteExecutionID string `json:"route_execution_id"`
	PickupPointID    string `json:"pickup_point_id"`
	SequenceOrder    int32  `json:"sequence_order"`
	PendingCount     int64  `json:"pending_count"`
	BoardedCount     int64  `json:"boarded_count"`
	AbsentCount      int64  `json:"absent_count"`
}
