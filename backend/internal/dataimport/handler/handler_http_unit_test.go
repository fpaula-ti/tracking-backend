package handler

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	carrierapp "github.com/FlavioVilaca/tracking/internal/carrier/application"
	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func withTenant(req *http.Request, tenantID uuid.UUID) *http.Request {
	return req.WithContext(middleware.WithTenantID(req.Context(), tenantID))
}

func withTenantUser(req *http.Request, tenantID, userID uuid.UUID) *http.Request {
	ctx := middleware.WithTenantID(req.Context(), tenantID)
	ctx = middleware.WithUserID(ctx, userID)
	return req.WithContext(ctx)
}

func TestPreviewCarriers_invalidJSON(t *testing.T) {
	h := &Handler{carrierUC: application.NewCarrierImportUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.previewCarriers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPreviewCarriers_validPreview(t *testing.T) {
	h := &Handler{carrierUC: application.NewCarrierImportUseCase(nil, nil, nil)}
	body := `{"rows":[{"name":"A","legal_name":"A LTDA","document":"11.222.333/0001-81","contact_name":"C","phone":"5511999999999","contracted_vehicles":2,"seats_per_vehicle":44,"contract_routes_count":10,"contract_closed_value":"150000"}]}`
	rec := httptest.NewRecorder()
	h.previewCarriers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New()))
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestPreviewCarriers_emptyRowsBadRequest(t *testing.T) {
	h := &Handler{carrierUC: application.NewCarrierImportUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.previewCarriers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestExecuteCarriers_invalidJSON(t *testing.T) {
	h := &Handler{carrierUC: application.NewCarrierImportUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.executeCarriers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestExecuteCarriers_cannotCommit409(t *testing.T) {
	h := &Handler{carrierUC: application.NewCarrierImportUseCase(nil, carrierapp.NewCreateCarrierUseCase(nil), carrierapp.NewUpdateCarrierUseCase(nil))}
	rec := httptest.NewRecorder()
	body := `{"rows":[{"name":""}]}`
	h.executeCarriers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New()))
	require.Equal(t, http.StatusConflict, rec.Code)
}

func TestPreviewVehicles_invalidJSON(t *testing.T) {
	h := &Handler{vehicleUC: application.NewVehicleImportUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.previewVehicles(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPreviewRoutes_invalidJSON(t *testing.T) {
	h := &Handler{routeUC: application.NewRouteImportUseCase(nil, nil, nil, nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.previewRoutes(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestExecuteRoutes_emptyRowsBadRequest(t *testing.T) {
	h := &Handler{routeUC: application.NewRouteImportUseCase(nil, nil, nil, nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.executeRoutes(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGeocodePassengers_invalidPassengerIDs(t *testing.T) {
	h := &Handler{geocodeUC: application.NewGeocodeSelectedPassengersUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	body := bytes.NewReader([]byte(`{"passenger_ids":["bad"]}`))
	h.geocodePassengers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", body), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGeocodePassengers_emptyIDsBadRequest(t *testing.T) {
	h := &Handler{geocodeUC: application.NewGeocodeSelectedPassengersUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.geocodePassengers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandleErr_mappings(t *testing.T) {
	h := &Handler{}

	rec := httptest.NewRecorder()
	h.handleErr(rec, dataimportdomain.ErrCannotCommit)
	require.Equal(t, http.StatusConflict, rec.Code)

	rec = httptest.NewRecorder()
	h.handleErr(rec, &dataimportdomain.ValidationError{Field: "rows", Rule: "required", Message: "rows must not be empty"})
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	h.handleErr(rec, errors.New("boom"))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestUuidStrings(t *testing.T) {
	id := uuid.New()
	require.Equal(t, []string{id.String()}, uuidStrings([]uuid.UUID{id}))
}

func TestExecuteDrivers_invalidJSON(t *testing.T) {
	h := &Handler{driverUC: application.NewDriverImportUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.executeDrivers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPreviewDrivers_invalidJSON(t *testing.T) {
	h := &Handler{driverUC: application.NewDriverImportUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.previewDrivers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPreviewPassengers_validationFromUC(t *testing.T) {
	h := &Handler{passengerUC: application.NewPassengerImportUseCase(nil, nil, nil, nil)}
	rec := httptest.NewRecorder()
	body := `{"rows":[]}`
	h.previewPassengers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestExecutePassengers_invalidJSON(t *testing.T) {
	h := &Handler{passengerUC: application.NewPassengerImportUseCase(nil, nil, nil, nil)}
	rec := httptest.NewRecorder()
	h.executePassengers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")), uuid.New()))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestExecuteVehicles_cannotCommit409(t *testing.T) {
	h := &Handler{vehicleUC: application.NewVehicleImportUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	body := `{"rows":[{"license_plate":""}]}`
	req := withTenantUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New(), uuid.New())
	h.executeVehicles(rec, req)
	require.Equal(t, http.StatusConflict, rec.Code)
}

func TestPreviewPassengers_validBody(t *testing.T) {
	h := &Handler{passengerUC: application.NewPassengerImportUseCase(nil, nil, nil, nil)}
	rec := httptest.NewRecorder()
	body := `{"rows":[{"name":"Ana","residential_street":"R","residential_city":"C","residential_state":"SP"}]}`
	h.previewPassengers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New()))
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestPreviewDrivers_validBody(t *testing.T) {
	h := &Handler{driverUC: application.NewDriverImportUseCase(nil, nil, nil)}
	rec := httptest.NewRecorder()
	body := `{"rows":[{"name":"João","document":"390.533.447-05","phone":"5511999999999","email":"j@test.com"}]}`
	h.previewDrivers(rec, withTenant(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New()))
	require.Equal(t, http.StatusOK, rec.Code)
}
