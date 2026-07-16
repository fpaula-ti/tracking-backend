// Package handler exposes HTTP routes for passengers and nested pickup routes (module 07).
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/application"
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
)

// PassengerHandler wires HTTP to passenger use cases.
type PassengerHandler struct {
	createPassengerUC        *application.CreatePassengerUseCase
	listPassengersUC         *application.ListPassengersUseCase
	getPassengerUC           *application.GetPassengerUseCase
	updatePassengerUC        *application.UpdatePassengerUseCase
	patchPassengerStatusUC   *application.PatchPassengerStatusUseCase
	movePickupUC           *application.MovePickupPointUseCase
	movePassengerRouteUC   *application.MovePassengerToRouteUseCase
	regenerateActivationUC *application.RegenerateActivationUseCase
	routeStatusUC            *application.GetPassengerRouteStatusUseCase
	listPickupsUC            *application.ListPickupPointsByRouteUseCase
	getPickupUC              *application.GetPickupPointUseCase
	createPickupUC           *application.CreatePickupPointUseCase
	updatePickupUC           *application.UpdatePickupPointUseCase
	deletePickupUC           *application.DeletePickupPointUseCase
	reorderPickupsUC         *application.ReorderPickupPointsUseCase
	snapPickupUC             *application.SnapPickupPointUseCase
	geocodePickupUC          *application.GeocodePickupAddressUseCase
	permCache                middleware.PermissionCache
}

// New constructs PassengerHandler.
func New(
	createPassengerUC *application.CreatePassengerUseCase,
	listPassengersUC *application.ListPassengersUseCase,
	getPassengerUC *application.GetPassengerUseCase,
	updatePassengerUC *application.UpdatePassengerUseCase,
	patchPassengerStatusUC *application.PatchPassengerStatusUseCase,
	movePickupUC *application.MovePickupPointUseCase,
	movePassengerRouteUC *application.MovePassengerToRouteUseCase,
	regenerateActivationUC *application.RegenerateActivationUseCase,
	routeStatusUC *application.GetPassengerRouteStatusUseCase,
	listPickupsUC *application.ListPickupPointsByRouteUseCase,
	getPickupUC *application.GetPickupPointUseCase,
	createPickupUC *application.CreatePickupPointUseCase,
	updatePickupUC *application.UpdatePickupPointUseCase,
	deletePickupUC *application.DeletePickupPointUseCase,
	reorderPickupsUC *application.ReorderPickupPointsUseCase,
	snapPickupUC *application.SnapPickupPointUseCase,
	geocodePickupUC *application.GeocodePickupAddressUseCase,
	permCache middleware.PermissionCache,
) *PassengerHandler {
	return &PassengerHandler{
		createPassengerUC:        createPassengerUC,
		listPassengersUC:         listPassengersUC,
		getPassengerUC:           getPassengerUC,
		updatePassengerUC:        updatePassengerUC,
		patchPassengerStatusUC:   patchPassengerStatusUC,
		movePickupUC:           movePickupUC,
		movePassengerRouteUC:   movePassengerRouteUC,
		regenerateActivationUC: regenerateActivationUC,
		routeStatusUC:            routeStatusUC,
		listPickupsUC:            listPickupsUC,
		getPickupUC:              getPickupUC,
		createPickupUC:           createPickupUC,
		updatePickupUC:           updatePickupUC,
		deletePickupUC:           deletePickupUC,
		reorderPickupsUC:         reorderPickupsUC,
		snapPickupUC:             snapPickupUC,
		geocodePickupUC:          geocodePickupUC,
		permCache:                permCache,
	}
}

// PassengerRoutes mounts /api/v1/passengers (caller applies jwt + group).
func (h *PassengerHandler) PassengerRoutes() http.Handler {
	r := chi.NewRouter()
	pRead := middleware.RequirePermission("passenger.read", h.permCache)
	pCreate := middleware.RequirePermission("passenger.create", h.permCache)
	pUpdate := middleware.RequirePermission("passenger.update", h.permCache)
	pManage := middleware.RequirePermission("passenger.manage", h.permCache)
	trackRead := middleware.RequirePermission("tracking.read", h.permCache)

	r.With(trackRead).Get("/me/route-status", h.getMyRouteStatus)

	r.With(pRead).Get("/", h.listPassengers)
	r.With(pCreate).Post("/", h.createPassenger)

	pMoveRoute := middleware.RequirePermission("passenger.move_route", h.permCache)
	r.Route("/{passengerId}", func(sr chi.Router) {
		sr.With(pRead).Get("/", h.getPassenger)
		sr.With(pUpdate).Put("/", h.updatePassenger)
		sr.With(pManage).Patch("/", h.patchPassengerStatus)
		sr.With(pUpdate).Patch("/pickup-point", h.patchPickupPoint)
		sr.With(pMoveRoute).Post("/move-route", h.movePassengerToRoute)
		sr.With(pManage).Post("/regenerate-activation", h.regenerateActivation)
	})
	return r
}

// MountPickupRoutes registers /{id}/pickup-points* on the same router used for module 08 /routes.
// Rotas planas (sem r.Route("/{id}", ...)) para nao sombrear POST /{id}/calculate-geometry e afins no mux partilhado.
func (h *PassengerHandler) MountPickupRoutes(r chi.Router) {
	pRead := middleware.RequirePermission("route.read", h.permCache)
	pManage := middleware.RequirePermission("passenger.manage", h.permCache)

	r.With(pRead).Get("/{id}/pickup-points", h.listPickups)
	r.With(pManage).Post("/{id}/pickup-points", h.createPickup)
	r.With(pManage).Post("/{id}/pickup-points/reorder", h.reorderPickups)
	r.With(pRead).Get("/{id}/pickup-points/{pickupPointId}", h.getPickup)
	r.With(pManage).Put("/{id}/pickup-points/{pickupPointId}", h.updatePickup)
	r.With(pManage).Delete("/{id}/pickup-points/{pickupPointId}", h.deletePickup)
}

// PickupPointSnapRoutes mounts POST /api/v1/pickup-points/snap and /geocode.
func (h *PassengerHandler) PickupPointSnapRoutes() http.Handler {
	r := chi.NewRouter()
	pManage := middleware.RequirePermission("passenger.manage", h.permCache)
	r.With(pManage).Post("/geocode", h.geocodePickupAddress)
	r.With(pManage).Post("/snap", h.snapPickupPoint)
	return r
}

type geocodePickupBody struct {
	Address string  `json:"address"`
	City    *string `json:"city"`
	State   *string `json:"state"`
}

func (h *PassengerHandler) geocodePickupAddress(w http.ResponseWriter, r *http.Request) {
	var body geocodePickupBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	in := application.GeocodePickupAddressInput{Address: body.Address}
	if body.City != nil {
		in.City = strings.TrimSpace(*body.City)
	}
	if body.State != nil {
		in.State = strings.TrimSpace(*body.State)
	}
	out, err := h.geocodePickupUC.Execute(r.Context(), in)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	payload := map[string]any{"lat": out.Lat, "lng": out.Lng}
	if out.FormattedAddress != "" {
		payload["formatted_address"] = out.FormattedAddress
	}
	apierror.JSONData(w, http.StatusOK, payload)
}

type snapPickupBody struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	RouteID *string `json:"route_id"`
}

func (h *PassengerHandler) snapPickupPoint(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body snapPickupBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	in := application.SnapPickupPointInput{TenantID: tenantID, Lat: body.Lat, Lng: body.Lng}
	if body.RouteID != nil && strings.TrimSpace(*body.RouteID) != "" {
		rid, err := uuid.Parse(strings.TrimSpace(*body.RouteID))
		if err != nil {
			apierror.BadRequest(w, "invalid route_id", nil)
			return
		}
		in.RouteID = &rid
	}
	out, err := h.snapPickupUC.Execute(r.Context(), in)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"lat":             out.Lat,
		"lng":             out.Lng,
		"distance_m":      out.DistanceM,
		"near_other_stop": out.NearOtherStop,
	})
}

func (h *PassengerHandler) getMyRouteStatus(w http.ResponseWriter, r *http.Request) {
	if middleware.UserRoleFromContext(r.Context()) != "passenger" {
		apierror.Forbidden(w, "passenger role required")
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	out, err := h.routeStatusUC.Execute(r.Context(), tenantID, userID)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, out)
}

func (h *PassengerHandler) listPassengers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := pagination.ParseParams(r)
	f := domain.PassengerFilter{TenantID: tenantID, Page: p.Page, Limit: p.PerPage, Search: strings.TrimSpace(r.URL.Query().Get("q"))}
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		st := domain.PassengerStatus(s)
		if !st.Valid() {
			apierror.BadRequest(w, "invalid status", nil)
			return
		}
		f.Status = &st
	}
	if s := strings.TrimSpace(r.URL.Query().Get("client_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			apierror.BadRequest(w, "invalid client_id", nil)
			return
		}
		f.ClientID = &id
	}
	if s := strings.TrimSpace(r.URL.Query().Get("route_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			apierror.BadRequest(w, "invalid route_id", nil)
			return
		}
		f.RouteID = &id
	}
	if s := strings.TrimSpace(r.URL.Query().Get("has_route")); s != "" {
		switch s {
		case "true":
			v := true
			f.HasRoute = &v
		case "false":
			role := middleware.UserRoleFromContext(r.Context())
			ok, err := h.permCache.HasPermission(r.Context(), role, "passenger.bag.read")
			if err != nil {
				apierror.InternalServerError(w)
				return
			}
			if !ok {
				apierror.Forbidden(w, "passenger.bag.read required for has_route=false")
				return
			}
			v := false
			f.HasRoute = &v
		default:
			apierror.BadRequest(w, "invalid has_route (use true or false)", nil)
			return
		}
	}
	if s := strings.TrimSpace(r.URL.Query().Get("has_pickup_point")); s != "" {
		switch s {
		case "true":
			v := true
			f.HasPickupPoint = &v
		case "false":
			v := false
			f.HasPickupPoint = &v
		default:
			apierror.BadRequest(w, "invalid has_pickup_point (use true or false)", nil)
			return
		}
	}
	list, total, err := h.listPassengersUC.Execute(r.Context(), f)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for i := range list {
		items = append(items, passengerToJSON(&list[i], false))
	}
	apierror.JSON(w, http.StatusOK, map[string]any{
		"data": items,
		"meta": map[string]any{"page": p.Page, "per_page": p.PerPage, "total": total},
	})
}

type passengerCreateBody struct {
	Name                    string   `json:"name"`
	ClientID                string   `json:"client_id"`
	RouteID                 string   `json:"route_id"`
	PickupPointID           string   `json:"pickup_point_id"`
	Document                *string  `json:"document"`
	ResidentialStreet       string   `json:"residential_street"`
	ResidentialNumber       *string  `json:"residential_number"`
	ResidentialNeighborhood *string  `json:"residential_neighborhood"`
	ResidentialCity         string   `json:"residential_city"`
	ResidentialState        string   `json:"residential_state"`
	ResidentialZip          *string  `json:"residential_zip"`
	ResidentialLat          *float64 `json:"residential_lat"`
	ResidentialLng          *float64 `json:"residential_lng"`
	GeocodeQuality          *string  `json:"geocode_quality"`
	PhotoURL                *string  `json:"photo_url"`
	Notes                   *string  `json:"notes"`
}

func (h *PassengerHandler) createPassenger(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body passengerCreateBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	cid, err := uuid.Parse(strings.TrimSpace(body.ClientID))
	if err != nil {
		apierror.BadRequest(w, "invalid client_id", nil)
		return
	}
	var ppid *uuid.UUID
	if strings.TrimSpace(body.PickupPointID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(body.PickupPointID))
		if err != nil {
			apierror.BadRequest(w, "invalid pickup_point_id", nil)
			return
		}
		ppid = &id
	}
	var routeID *uuid.UUID
	if strings.TrimSpace(body.RouteID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(body.RouteID))
		if err != nil {
			apierror.BadRequest(w, "invalid route_id", nil)
			return
		}
		routeID = &id
	}
	var gq *domain.GeocodeQuality
	if body.GeocodeQuality != nil && strings.TrimSpace(*body.GeocodeQuality) != "" {
		v := domain.GeocodeQuality(strings.TrimSpace(*body.GeocodeQuality))
		gq = &v
	}
	out, err := h.createPassengerUC.Execute(r.Context(), application.CreatePassengerInput{
		TenantID:                tenantID,
		Name:                    body.Name,
		ClientID:                cid,
		RouteID:                 routeID,
		PickupPointID:           ppid,
		Document:                body.Document,
		ResidentialStreet:       body.ResidentialStreet,
		ResidentialNumber:       body.ResidentialNumber,
		ResidentialNeighborhood: body.ResidentialNeighborhood,
		ResidentialCity:         body.ResidentialCity,
		ResidentialState:        body.ResidentialState,
		ResidentialZip:          body.ResidentialZip,
		ResidentialLat:          body.ResidentialLat,
		ResidentialLng:          body.ResidentialLng,
		GeocodeQuality:          gq,
		PhotoURL:                body.PhotoURL,
		Notes:                   body.Notes,
	})
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	gp, err := h.getPassengerUC.Execute(r.Context(), tenantID, out.PassengerID)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	resp := map[string]any{
		"passenger":       passengerToJSON(&gp.Passenger, gp.HasPendingActivation),
		"activation_code": out.ActivationCode,
	}
	if out.SuggestedPickupPointID != nil {
		resp["suggested_pickup_point_id"] = out.SuggestedPickupPointID.String()
	}
	apierror.JSONData(w, http.StatusCreated, resp)
}

func (h *PassengerHandler) getPassenger(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	pid, ok := parseUUIDParam(w, chi.URLParam(r, "passengerId"))
	if !ok {
		return
	}
	gp, err := h.getPassengerUC.Execute(r.Context(), tenantID, pid)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, passengerToJSON(&gp.Passenger, gp.HasPendingActivation))
}

type movePassengerRouteBody struct {
	TargetRouteID string `json:"target_route_id"`
	RouteID       string `json:"route_id"` // legacy alias
	PickupPointID string `json:"pickup_point_id"`
}

func (h *PassengerHandler) movePassengerToRoute(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	pid, ok := parseUUIDParam(w, chi.URLParam(r, "passengerId"))
	if !ok {
		return
	}
	var body movePassengerRouteBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	routeStr := strings.TrimSpace(body.TargetRouteID)
	if routeStr == "" {
		routeStr = strings.TrimSpace(body.RouteID)
	}
	rid, err := uuid.Parse(routeStr)
	if err != nil {
		apierror.BadRequest(w, "invalid target_route_id", nil)
		return
	}
	ppid, err := uuid.Parse(strings.TrimSpace(body.PickupPointID))
	var pickupID *uuid.UUID
	if err == nil {
		pickupID = &ppid
	} else if strings.TrimSpace(body.PickupPointID) != "" {
		apierror.BadRequest(w, "invalid pickup_point_id", nil)
		return
	}
	p, err := h.movePassengerRouteUC.Execute(r.Context(), application.MovePassengerToRouteInput{
		TenantID:      tenantID,
		PassengerID:   pid,
		TargetRouteID: rid,
		PickupPointID: pickupID,
	})
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	gp, err := h.getPassengerUC.Execute(r.Context(), tenantID, p.ID)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, passengerToJSON(&gp.Passenger, gp.HasPendingActivation))
}

type passengerUpdateBody struct {
	Name                    *string  `json:"name"`
	Document                *string  `json:"document"`
	ResidentialStreet       *string  `json:"residential_street"`
	ResidentialNumber       *string  `json:"residential_number"`
	ResidentialNeighborhood *string  `json:"residential_neighborhood"`
	ResidentialCity         *string  `json:"residential_city"`
	ResidentialState        *string  `json:"residential_state"`
	ResidentialZip          *string  `json:"residential_zip"`
	ResidentialLat          *float64 `json:"residential_lat"`
	ResidentialLng          *float64 `json:"residential_lng"`
	GeocodeQuality          *string  `json:"geocode_quality"`
	PhotoURL                *string  `json:"photo_url"`
	Notes                   *string  `json:"notes"`
}

func (h *PassengerHandler) updatePassenger(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	pid, ok := parseUUIDParam(w, chi.URLParam(r, "passengerId"))
	if !ok {
		return
	}
	var body passengerUpdateBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	var gq *domain.GeocodeQuality
	if body.GeocodeQuality != nil {
		s := strings.TrimSpace(*body.GeocodeQuality)
		if s != "" {
			v := domain.GeocodeQuality(s)
			gq = &v
		}
	}
	if _, err := h.updatePassengerUC.Execute(r.Context(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid,
		Name: body.Name, Document: body.Document,
		ResidentialStreet: body.ResidentialStreet, ResidentialNumber: body.ResidentialNumber,
		ResidentialNeighborhood: body.ResidentialNeighborhood, ResidentialCity: body.ResidentialCity,
		ResidentialState: body.ResidentialState, ResidentialZip: body.ResidentialZip,
		ResidentialLat: body.ResidentialLat, ResidentialLng: body.ResidentialLng,
		GeocodeQuality: gq, PhotoURL: body.PhotoURL, Notes: body.Notes,
	}); err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	gp, err := h.getPassengerUC.Execute(r.Context(), tenantID, pid)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, passengerToJSON(&gp.Passenger, gp.HasPendingActivation))
}

type statusBody struct {
	Status string `json:"status"`
}

func (h *PassengerHandler) patchPassengerStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	pid, ok := parseUUIDParam(w, chi.URLParam(r, "passengerId"))
	if !ok {
		return
	}
	var body statusBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if _, err := h.patchPassengerStatusUC.Execute(r.Context(), tenantID, pid, domain.PassengerStatus(strings.TrimSpace(body.Status))); err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	gp, err := h.getPassengerUC.Execute(r.Context(), tenantID, pid)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, passengerToJSON(&gp.Passenger, gp.HasPendingActivation))
}

type movePickupBody struct {
	PickupPointID string `json:"pickup_point_id"`
}

func (h *PassengerHandler) patchPickupPoint(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	pid, ok := parseUUIDParam(w, chi.URLParam(r, "passengerId"))
	if !ok {
		return
	}
	var body movePickupBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	ppid, err := uuid.Parse(strings.TrimSpace(body.PickupPointID))
	if err != nil {
		apierror.BadRequest(w, "invalid pickup_point_id", nil)
		return
	}
	p, err := h.movePickupUC.Execute(r.Context(), tenantID, pid, ppid)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	gp, err := h.getPassengerUC.Execute(r.Context(), tenantID, p.ID)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, passengerToJSON(&gp.Passenger, gp.HasPendingActivation))
}

func (h *PassengerHandler) regenerateActivation(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	pid, ok := parseUUIDParam(w, chi.URLParam(r, "passengerId"))
	if !ok {
		return
	}
	out, err := h.regenerateActivationUC.Execute(r.Context(), tenantID, pid)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{"activation_code": out.ActivationCode})
}

func (h *PassengerHandler) listPickups(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUIDParam(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	list, err := h.listPickupsUC.Execute(r.Context(), tenantID, rid)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	data := make([]map[string]any, 0, len(list))
	for i := range list {
		data = append(data, pickupToJSON(&list[i]))
	}
	apierror.JSONData(w, http.StatusOK, data)
}

type pickupCreateBody struct {
	PassengerIDs       []string `json:"passenger_ids"`
	ReferenceName      string   `json:"reference_name"`
	AddressDescription *string  `json:"address_description"`
	Lat                float64  `json:"lat"`
	Lng                float64  `json:"lng"`
}

func (h *PassengerHandler) createPickup(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUIDParam(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var body pickupCreateBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	var passengerIDs []uuid.UUID
	for _, s := range body.PassengerIDs {
		id, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil {
			apierror.BadRequest(w, "invalid passenger_ids", nil)
			return
		}
		passengerIDs = append(passengerIDs, id)
	}
	pp, err := h.createPickupUC.Execute(r.Context(), application.CreatePickupPointInput{
		TenantID: tenantID, RouteID: rid, PassengerIDs: passengerIDs,
		ReferenceName: body.ReferenceName, AddressDescription: body.AddressDescription,
		Lat: body.Lat, Lng: body.Lng,
	})
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, pickupToJSON(pp))
}

type reorderBody struct {
	PickupPointIDs []string `json:"pickup_point_ids"`
}

func (h *PassengerHandler) reorderPickups(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUIDParam(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var body reorderBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	ids := make([]uuid.UUID, 0, len(body.PickupPointIDs))
	for _, s := range body.PickupPointIDs {
		id, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil {
			apierror.BadRequest(w, "invalid pickup_point_ids", nil)
			return
		}
		ids = append(ids, id)
	}
	list, err := h.reorderPickupsUC.Execute(r.Context(), tenantID, rid, ids)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	data := make([]map[string]any, 0, len(list))
	for i := range list {
		data = append(data, pickupToJSON(&list[i]))
	}
	apierror.JSONData(w, http.StatusOK, data)
}

func (h *PassengerHandler) getPickup(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUIDParam(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	puid, ok := parseUUIDParam(w, chi.URLParam(r, "pickupPointId"))
	if !ok {
		return
	}
	pp, err := h.getPickupUC.Execute(r.Context(), tenantID, rid, puid)
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, pickupToJSON(pp))
}

type pickupUpdateBody struct {
	ReferenceName      *string  `json:"reference_name"`
	AddressDescription *string  `json:"address_description"`
	Lat                *float64 `json:"lat"`
	Lng                *float64 `json:"lng"`
	SequenceOrder      *int     `json:"sequence_order"`
}

func (h *PassengerHandler) updatePickup(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUIDParam(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	puid, ok := parseUUIDParam(w, chi.URLParam(r, "pickupPointId"))
	if !ok {
		return
	}
	var body pickupUpdateBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	pp, err := h.updatePickupUC.Execute(r.Context(), application.UpdatePickupPointInput{
		TenantID: tenantID, RouteID: rid, PickupID: puid,
		ReferenceName: body.ReferenceName, AddressDescription: body.AddressDescription,
		Lat: body.Lat, Lng: body.Lng, SequenceOrder: body.SequenceOrder,
	})
	if err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, pickupToJSON(pp))
}

func (h *PassengerHandler) deletePickup(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUIDParam(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	puid, ok := parseUUIDParam(w, chi.URLParam(r, "pickupPointId"))
	if !ok {
		return
	}
	if err := h.deletePickupUC.Execute(r.Context(), tenantID, rid, puid); err != nil {
		h.handlePassengerErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseUUIDParam(w http.ResponseWriter, s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		apierror.BadRequest(w, "invalid UUID in path", nil)
		return uuid.UUID{}, false
	}
	return id, true
}

func passengerToJSON(p *domain.Passenger, pendingActivation bool) map[string]any {
	var routeID any
	if p.RouteID != nil {
		routeID = p.RouteID.String()
	} else {
		routeID = nil
	}
	var pickupID any
	if p.PickupPointID != nil {
		pickupID = p.PickupPointID.String()
	} else {
		pickupID = nil
	}
	m := map[string]any{
		"id":                       p.ID.String(),
		"tenant_id":                p.TenantID.String(),
		"user_id":                  p.UserID.String(),
		"client_id":                p.ClientID.String(),
		"route_id":                 routeID,
		"route_name":               p.RouteName,
		"route_code":               p.RouteCode,
		"pickup_point_id":          pickupID,
		"has_pickup_point":         p.PickupPointID != nil,
		"name":                     p.Name,
		"document":                 p.Document,
		"residential_street":       p.ResidentialStreet,
		"residential_number":       p.ResidentialNumber,
		"residential_neighborhood": p.ResidentialNeighborhood,
		"residential_city":         p.ResidentialCity,
		"residential_state":        p.ResidentialState,
		"residential_zip":          p.ResidentialZip,
		"residential_lat":          p.ResidentialLat,
		"residential_lng":          p.ResidentialLng,
		"geocode_quality":          string(p.GeocodeQuality),
		"photo_url":                p.PhotoURL,
		"status":                   string(p.Status),
		"has_pending_activation":   pendingActivation,
		"notes":                    p.Notes,
		"created_at":               p.CreatedAt.UTC().Format(time.RFC3339Nano),
		"updated_at":               p.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	return m
}

func pickupToJSON(pp *domain.PickupPoint) map[string]any {
	return map[string]any{
		"id":                  pp.ID.String(),
		"tenant_id":           pp.TenantID.String(),
		"route_id":            pp.RouteID.String(),
		"sequence_order":      pp.SequenceOrder,
		"reference_name":      pp.ReferenceName,
		"address_description": pp.AddressDescription,
		"lat":                 pp.Lat,
		"lng":                 pp.Lng,
		"created_at":          pp.CreatedAt.UTC().Format(time.RFC3339Nano),
		"updated_at":          pp.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func (h *PassengerHandler) handlePassengerErr(w http.ResponseWriter, err error) {
	var nfe *domain.PassengerNotFoundError
	if errors.As(err, &nfe) {
		apierror.NotFound(w, nfe.Error())
		return
	}
	var pnf *domain.PickupPointNotFoundError
	if errors.As(err, &pnf) {
		apierror.NotFound(w, pnf.Error())
		return
	}
	var rnf *domain.RouteNotFoundError
	if errors.As(err, &rnf) {
		apierror.NotFound(w, rnf.Error())
		return
	}
	var cm *domain.ClientMismatchError
	if errors.As(err, &cm) {
		writePassengerErr(w, http.StatusUnprocessableEntity, "CLIENT_MISMATCH", cm.Error())
		return
	}
	var cap *domain.CapacityExceededError
	if errors.As(err, &cap) {
		writePassengerErr(w, http.StatusUnprocessableEntity, "CAPACITY_EXCEEDED", cap.Error())
		return
	}
	var ptc *domain.PickupTooCloseError
	if errors.As(err, &ptc) {
		writePassengerErr(w, http.StatusUnprocessableEntity, "PICKUP_TOO_CLOSE", ptc.Error())
		return
	}
	var poa *domain.PickupOutsideRouteAreaError
	if errors.As(err, &poa) {
		writePassengerErr(w, http.StatusUnprocessableEntity, "PICKUP_OUTSIDE_ROUTE_AREA", poa.Error())
		return
	}
	var pnrr *domain.PickupPointNoRoadInRadiusError
	if errors.As(err, &pnrr) {
		writePassengerErr(w, http.StatusUnprocessableEntity, "PICKUP_POINT_NO_ROAD_IN_RADIUS", pnrr.Error())
		return
	}
	var rsa *domain.RoadSnapUnavailableError
	if errors.As(err, &rsa) {
		apierror.ServiceUnavailableWithCode(w, "ROAD_SNAP_UNAVAILABLE", rsa.Error())
		return
	}
	var anf *domain.AddressNotFoundError
	if errors.As(err, &anf) {
		writePassengerErr(w, http.StatusUnprocessableEntity, "ADDRESS_NOT_FOUND", anf.Error())
		return
	}
	var gu *domain.GeocodeUnavailableError
	if errors.As(err, &gu) {
		apierror.ServiceUnavailableWithCode(w, "GEOCODE_UNAVAILABLE", gu.Error())
		return
	}
	var pha *domain.PickupHasActivePassengersError
	if errors.As(err, &pha) {
		apierror.ConflictWithCode(w, "PICKUP_HAS_ACTIVE_PASSENGERS", pha.Error())
		return
	}
	var phl *domain.PickupHasLinkedPassengersError
	if errors.As(err, &phl) {
		apierror.ConflictWithCode(w, "PICKUP_HAS_LINKED_PASSENGERS", phl.Error())
		return
	}
	var dup *domain.DuplicatePassengerDocumentError
	if errors.As(err, &dup) {
		apierror.Conflict(w, dup.Error())
		return
	}
	var pic *domain.PassengerImportCannotCommitError
	if errors.As(err, &pic) {
		apierror.ConflictWithCode(w, "PASSENGER_IMPORT_CANNOT_COMMIT", pic.Error())
		return
	}
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		apierror.BadRequest(w, ve.Error(), []apierror.FieldError{{Field: ve.Field, Rule: ve.Rule, Message: ve.Message}})
		return
	}
	apierror.Handle(w, err)
}

func writePassengerErr(w http.ResponseWriter, status int, code, message string) {
	apierror.UnprocessableEntityWithCode(w, code, message, nil)
}
