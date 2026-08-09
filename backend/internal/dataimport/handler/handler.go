package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	carrierUC   *application.CarrierImportUseCase
	vehicleUC   *application.VehicleImportUseCase
	driverUC    *application.DriverImportUseCase
	passengerUC *application.PassengerImportUseCase
	routeUC     *application.RouteImportUseCase
	geocodeUC   *application.GeocodeSelectedPassengersUseCase
	auditRec    auditdomain.Recorder
}

func New(
	carrierUC *application.CarrierImportUseCase,
	vehicleUC *application.VehicleImportUseCase,
	driverUC *application.DriverImportUseCase,
	passengerUC *application.PassengerImportUseCase,
	routeUC *application.RouteImportUseCase,
	geocodeUC *application.GeocodeSelectedPassengersUseCase,
	auditRec auditdomain.Recorder,
) *Handler {
	return &Handler{
		carrierUC:   carrierUC,
		vehicleUC:   vehicleUC,
		driverUC:    driverUC,
		passengerUC: passengerUC,
		routeUC:     routeUC,
		geocodeUC:   geocodeUC,
		auditRec:    auditRec,
	}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Post("/carriers/preview", h.previewCarriers)
	r.Post("/carriers/execute", h.executeCarriers)
	r.Post("/vehicles/preview", h.previewVehicles)
	r.Post("/vehicles/execute", h.executeVehicles)
	r.Post("/drivers/preview", h.previewDrivers)
	r.Post("/drivers/execute", h.executeDrivers)
	r.Post("/passengers/preview", h.previewPassengers)
	r.Post("/passengers/execute", h.executePassengers)
	r.Post("/routes/preview", h.previewRoutes)
	r.Post("/routes/execute", h.executeRoutes)
	r.Post("/passengers/geocode", h.geocodePassengers)
	return r
}

type vehicleImportBody struct {
	Rows []struct {
		CarrierDocument   *string `json:"carrier_document"`
		LicensePlate      string  `json:"license_plate"`
		Description       *string `json:"description"`
		PassengerCapacity *int    `json:"passenger_capacity"`
	} `json:"rows"`
}

type carrierImportBody struct {
	Rows []struct {
		Name                string   `json:"name"`
		LegalName           string   `json:"legal_name"`
		Document            string   `json:"document"`
		ContactName         string   `json:"contact_name"`
		Phone               string   `json:"phone"`
		Email               *string  `json:"email"`
		ContractedVehicles  *int     `json:"contracted_vehicles"`
		SeatsPerVehicle     *int     `json:"seats_per_vehicle"`
		ContractRoutesCount *int     `json:"contract_routes_count"`
		ContractClosedValue string   `json:"contract_closed_value"`
		Currency            *string  `json:"currency"`
		Notes               *string  `json:"notes"`
		BaseAddress         string   `json:"base_address"`
		BaseLat             *float64 `json:"base_lat"`
		BaseLng             *float64 `json:"base_lng"`
	} `json:"rows"`
}

func (h *Handler) previewCarriers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body carrierImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	rows := make([]application.CarrierImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.CarrierImportRow{
			Name: row.Name, LegalName: row.LegalName, Document: row.Document,
			ContactName: row.ContactName, Phone: row.Phone, Email: row.Email,
			ContractedVehicles: row.ContractedVehicles, SeatsPerVehicle: row.SeatsPerVehicle,
			ContractRoutesCount: row.ContractRoutesCount, ContractClosedValue: row.ContractClosedValue,
			Currency: row.Currency, Notes: row.Notes, BaseAddress: row.BaseAddress, BaseLat: row.BaseLat, BaseLng: row.BaseLng,
		})
	}
	out, err := h.carrierUC.Preview(r.Context(), application.CarrierImportInput{TenantID: tenantID, Rows: rows})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, out)
}

func (h *Handler) executeCarriers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body carrierImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	rows := make([]application.CarrierImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.CarrierImportRow{
			Name: row.Name, LegalName: row.LegalName, Document: row.Document,
			ContactName: row.ContactName, Phone: row.Phone, Email: row.Email,
			ContractedVehicles: row.ContractedVehicles, SeatsPerVehicle: row.SeatsPerVehicle,
			ContractRoutesCount: row.ContractRoutesCount, ContractClosedValue: row.ContractClosedValue,
			Currency: row.Currency, Notes: row.Notes, BaseAddress: row.BaseAddress, BaseLat: row.BaseLat, BaseLng: row.BaseLng,
		})
	}
	out, err := h.carrierUC.Execute(r.Context(), application.CarrierImportInput{TenantID: tenantID, Rows: rows})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	application.RecordImportAudit(r.Context(), h.auditRec, tenantID, nil, map[string]any{
		"entity":  "carriers",
		"created": len(out.CreatedCarrierIDs),
		"updated": len(out.UpdatedCarrierIDs),
	})
	apierror.JSONData(w, http.StatusCreated, map[string]any{
		"created_carrier_ids": uuidStrings(out.CreatedCarrierIDs),
		"updated_carrier_ids": uuidStrings(out.UpdatedCarrierIDs),
	})
}

func (h *Handler) previewVehicles(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body vehicleImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	rows := make([]application.VehicleImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.VehicleImportRow{
			CarrierDocument:   row.CarrierDocument,
			LicensePlate:      row.LicensePlate,
			Description:       row.Description,
			PassengerCapacity: row.PassengerCapacity,
		})
	}
	out, err := h.vehicleUC.Preview(r.Context(), application.VehicleImportInput{TenantID: tenantID, Rows: rows})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, out)
}

func (h *Handler) executeVehicles(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	var body vehicleImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	rows := make([]application.VehicleImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.VehicleImportRow{
			CarrierDocument:   row.CarrierDocument,
			LicensePlate:      row.LicensePlate,
			Description:       row.Description,
			PassengerCapacity: row.PassengerCapacity,
		})
	}
	out, err := h.vehicleUC.Execute(r.Context(), application.VehicleImportInput{
		TenantID: tenantID,
		UserID:   userID,
		Rows:     rows,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	application.RecordImportAudit(r.Context(), h.auditRec, tenantID, nil, map[string]any{
		"entity":  "vehicles",
		"created": len(out.CreatedVehicleIDs),
		"updated": len(out.UpdatedVehicleIDs),
	})
	apierror.JSONData(w, http.StatusCreated, map[string]any{
		"created_vehicle_ids": uuidStrings(out.CreatedVehicleIDs),
		"updated_vehicle_ids": uuidStrings(out.UpdatedVehicleIDs),
	})
}

type driverImportBody struct {
	Rows []struct {
		Name     string  `json:"name"`
		Document *string `json:"document"`
		Phone    *string `json:"phone"`
		Email    *string `json:"email"`
	} `json:"rows"`
}

func (h *Handler) previewDrivers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body driverImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	rows := make([]application.DriverImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.DriverImportRow{
			Name:     row.Name,
			Document: row.Document,
			Phone:    row.Phone,
			Email:    row.Email,
		})
	}
	out, err := h.driverUC.Preview(r.Context(), application.DriverImportInput{TenantID: tenantID, Rows: rows})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, out)
}

func (h *Handler) executeDrivers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body driverImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	rows := make([]application.DriverImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.DriverImportRow{
			Name:     row.Name,
			Document: row.Document,
			Phone:    row.Phone,
			Email:    row.Email,
		})
	}
	out, err := h.driverUC.Execute(r.Context(), application.DriverImportInput{TenantID: tenantID, Rows: rows})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	application.RecordImportAudit(r.Context(), h.auditRec, tenantID, nil, map[string]any{
		"entity":  "drivers",
		"created": len(out.CreatedDriverIDs),
		"updated": len(out.UpdatedDriverIDs),
	})
	apierror.JSONData(w, http.StatusCreated, map[string]any{
		"created_driver_ids": uuidStrings(out.CreatedDriverIDs),
		"updated_driver_ids": uuidStrings(out.UpdatedDriverIDs),
	})
}

type passengerImportBody struct {
	Rows []struct {
		Name                    string  `json:"name"`
		Document                *string `json:"document"`
		EmployeeNumber          *string `json:"employee_number"`
		ResidentialStreet       *string `json:"residential_street"`
		ResidentialNumber       *string `json:"residential_number"`
		ResidentialNeighborhood *string `json:"residential_neighborhood"`
		ResidentialCity         *string `json:"residential_city"`
		ResidentialState        *string `json:"residential_state"`
		ResidentialZip          *string `json:"residential_zip"`
	} `json:"rows"`
}

func (h *Handler) previewPassengers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	in, ok := decodePassengerImportBody(w, r, tenantID)
	if !ok {
		return
	}
	out, err := h.passengerUC.Preview(r.Context(), in)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, out)
}

func (h *Handler) executePassengers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	in, ok := decodePassengerImportBody(w, r, tenantID)
	if !ok {
		return
	}
	out, err := h.passengerUC.Execute(r.Context(), in)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	application.RecordImportAudit(r.Context(), h.auditRec, tenantID, nil, map[string]any{
		"entity":  "passengers",
		"created": len(out.CreatedPassengerIDs),
		"updated": len(out.UpdatedPassengerIDs),
	})
	apierror.JSONData(w, http.StatusCreated, map[string]any{
		"created_passenger_ids": uuidStrings(out.CreatedPassengerIDs),
		"updated_passenger_ids": uuidStrings(out.UpdatedPassengerIDs),
	})
}

type routeImportBody struct {
	Rows []struct {
		RouteCode               string  `json:"route_code"`
		RouteName               string  `json:"route_name"`
		CarrierDocument         *string `json:"carrier_document"`
		VehicleLicensePlate     *string `json:"vehicle_license_plate"`
		DriverDocument          *string `json:"driver_document"`
		ArrivalDeadline         *string `json:"arrival_deadline"`
		PassengerName           string  `json:"passenger_name"`
		PassengerDocument       *string `json:"passenger_document"`
		EmployeeNumber          *string `json:"employee_number"`
		ResidentialStreet       *string `json:"residential_street"`
		ResidentialCity         *string `json:"residential_city"`
		ResidentialState        *string `json:"residential_state"`
		ResidentialNumber       *string `json:"residential_number"`
		ResidentialNeighborhood *string `json:"residential_neighborhood"`
		ResidentialZip          *string `json:"residential_zip"`
	} `json:"rows"`
}

func (h *Handler) previewRoutes(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	in, ok := decodeRouteImportBody(w, r, tenantID)
	if !ok {
		return
	}
	out, err := h.routeUC.Preview(r.Context(), in)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	resp := map[string]any{
		"rows":       out.Rows,
		"can_commit": out.CanCommit,
	}
	if v, ok := out.Summary["routes_count"]; ok {
		resp["routes_count"] = v
	}
	if v, ok := out.Summary["passengers_count"]; ok {
		resp["passengers_count"] = v
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *Handler) executeRoutes(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	in, ok := decodeRouteImportBody(w, r, tenantID)
	if !ok {
		return
	}
	out, err := h.routeUC.Execute(r.Context(), in)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	application.RecordImportAudit(r.Context(), h.auditRec, tenantID, nil, map[string]any{
		"entity":             "routes",
		"created_routes":     len(out.CreatedRouteIDs),
		"updated_routes":     len(out.UpdatedRouteIDs),
		"created_passengers": len(out.CreatedPassengerIDs),
		"updated_passengers": len(out.UpdatedPassengerIDs),
	})
	apierror.JSONData(w, http.StatusCreated, map[string]any{
		"created_route_ids":     uuidStrings(out.CreatedRouteIDs),
		"updated_route_ids":     uuidStrings(out.UpdatedRouteIDs),
		"created_passenger_ids": uuidStrings(out.CreatedPassengerIDs),
		"updated_passenger_ids": uuidStrings(out.UpdatedPassengerIDs),
	})
}

type geocodeBody struct {
	PassengerIDs []string `json:"passenger_ids"`
}

func (h *Handler) geocodePassengers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body geocodeBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	ids := make([]uuid.UUID, 0, len(body.PassengerIDs))
	for _, idStr := range body.PassengerIDs {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			apierror.BadRequest(w, "invalid passenger_ids", nil)
			return
		}
		ids = append(ids, id)
	}
	out, err := h.geocodeUC.Execute(r.Context(), application.GeocodeSelectedPassengersInput{
		TenantID:     tenantID,
		PassengerIDs: ids,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, out)
}

func decodePassengerImportBody(w http.ResponseWriter, r *http.Request, tenantID uuid.UUID) (application.PassengerImportInput, bool) {
	var body passengerImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return application.PassengerImportInput{}, false
	}
	rows := make([]application.PassengerImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.PassengerImportRow{
			Name:                    row.Name,
			Document:                row.Document,
			EmployeeNumber:          row.EmployeeNumber,
			ResidentialStreet:       row.ResidentialStreet,
			ResidentialNumber:       row.ResidentialNumber,
			ResidentialNeighborhood: row.ResidentialNeighborhood,
			ResidentialCity:         row.ResidentialCity,
			ResidentialState:        row.ResidentialState,
			ResidentialZip:          row.ResidentialZip,
		})
	}
	return application.PassengerImportInput{TenantID: tenantID, Rows: rows}, true
}

func decodeRouteImportBody(w http.ResponseWriter, r *http.Request, tenantID uuid.UUID) (application.RouteImportInput, bool) {
	var body routeImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return application.RouteImportInput{}, false
	}
	rows := make([]application.RouteImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.RouteImportRow{
			RouteCode:               row.RouteCode,
			RouteName:               row.RouteName,
			CarrierDocument:         row.CarrierDocument,
			VehicleLicensePlate:     row.VehicleLicensePlate,
			DriverDocument:          row.DriverDocument,
			ArrivalDeadline:         row.ArrivalDeadline,
			PassengerName:           row.PassengerName,
			PassengerDocument:       row.PassengerDocument,
			EmployeeNumber:          row.EmployeeNumber,
			ResidentialStreet:       row.ResidentialStreet,
			ResidentialCity:         row.ResidentialCity,
			ResidentialState:        row.ResidentialState,
			ResidentialNumber:       row.ResidentialNumber,
			ResidentialNeighborhood: row.ResidentialNeighborhood,
			ResidentialZip:          row.ResidentialZip,
		})
	}
	return application.RouteImportInput{TenantID: tenantID, Rows: rows}, true
}

func (h *Handler) handleErr(w http.ResponseWriter, err error) {
	if errors.Is(err, dataimportdomain.ErrCannotCommit) {
		apierror.ConflictWithCode(w, "IMPORT_CANNOT_COMMIT", err.Error())
		return
	}
	var ve *dataimportdomain.ValidationError
	if errors.As(err, &ve) {
		apierror.BadRequest(w, ve.Error(), []apierror.FieldError{{Field: ve.Field, Rule: ve.Rule, Message: ve.Message}})
		return
	}
	apierror.Handle(w, err)
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}
