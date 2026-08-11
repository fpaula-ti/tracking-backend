//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	carrierapp "github.com/FlavioVilaca/tracking/internal/carrier/application"
	carrierinfra "github.com/FlavioVilaca/tracking/internal/carrier/infrastructure"
	dataimportapp "github.com/FlavioVilaca/tracking/internal/dataimport/application"
	dataimporthandler "github.com/FlavioVilaca/tracking/internal/dataimport/handler"
	dataimportinfra "github.com/FlavioVilaca/tracking/internal/dataimport/infrastructure"
	driverapp "github.com/FlavioVilaca/tracking/internal/driver/application"
	driverinfra "github.com/FlavioVilaca/tracking/internal/driver/infrastructure"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	passengerdomain "github.com/FlavioVilaca/tracking/internal/passenger/domain"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	routeapp "github.com/FlavioVilaca/tracking/internal/route/application"
	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	vehicleapp "github.com/FlavioVilaca/tracking/internal/vehicle/application"
	vehicleinfra "github.com/FlavioVilaca/tracking/internal/vehicle/infrastructure"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
)

var (
	sharedPool      *pgxpool.Pool
	sharedPermCache *identityinfra.InMemoryPermissionCache
	sharedContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		os.Exit(0)
	}
	sharedContainer = container
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		_ = container.Terminate(ctx)
		pool.Close()
		os.Exit(1)
	}
	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	if err := permCache.Load(ctx); err != nil {
		_ = container.Terminate(ctx)
		pool.Close()
		os.Exit(1)
	}
	sharedPool = pool
	sharedPermCache = permCache
	code := m.Run()
	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

type geocoderStub struct{}

func (geocoderStub) Geocode(context.Context, passengerdomain.AddressQuery) (passengerdomain.GeocodeResult, error) {
	return passengerdomain.GeocodeResult{Lat: -3.119, Lng: -60.021}, nil
}

type auditRecorderStub struct{}

func (auditRecorderStub) Record(context.Context, auditdomain.Event) {}

func authMiddleware(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := platformmw.WithTenantID(r.Context(), tenantID)
			ctx = platformmw.WithUserID(ctx, userID)
			ctx = platformmw.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func seedTenant(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	doc := "99" + strings.ReplaceAll(id.String()[:12], "-", "")
	slug := fmt.Sprintf("di-%s", id.String()[:8])
	_, err := pool.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, slug, destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		 VALUES ($1,'Tenant','Tenant',$2,$3,$4,'Av. Paulista, 1000, São Paulo, SP',-23.5505200,-46.6333080,'active','America/Sao_Paulo',3550308)`,
		id, doc, "tenant-"+id.String()+"@test.local", slug)
	require.NoError(t, err)
	_, err = pool.Exec(context.Background(), `INSERT INTO tenant_configs (tenant_id) VALUES ($1)`, id)
	require.NoError(t, err)
	return id
}

func seedUser(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'User',$3,'active')`,
		id, tenantID, "u-"+id.String()+"@test.local")
	require.NoError(t, err)
	return id
}

func setupServer(t *testing.T) (string, uuid.UUID, uuid.UUID, *pgxpool.Pool, func()) {
	t.Helper()
	pool := sharedPool
	tenantID := seedTenant(t, pool)
	userID := seedUser(t, pool, tenantID)

	lookup := dataimportinfra.NewLookupReader(pool)
	vehicleRepo := vehicleinfra.NewRepository(pool)
	driverRepo := driverinfra.NewRepository(pool)
	passengerRepo := passengerinfra.NewPassengerRepository(pool)
	passengerPickupRepo := passengerinfra.NewPickupPointRepository(pool)
	passengerRouteReader := passengerinfra.NewRouteReader(pool)
	passengerVehicleReader := passengerinfra.NewVehicleReader(pool)
	passengerTxRepo := passengerinfra.NewPassengerTxRepository(pool)

	routeRepo := routeinfra.NewRepository(pool)
	routeCarrierReader := routeinfra.NewCarrierReader(pool)
	routeVehicleReader := routeinfra.NewVehicleReader(pool)
	routeDriverReader := routeinfra.NewDriverReader(pool)
	routeClientReader := routeinfra.NewTenantDestinationReader(pool)
	carrierRepo := carrierinfra.NewRepository(pool)

	createVehicleUC := vehicleapp.NewCreateVehicleUseCase(vehicleRepo)
	updateVehicleUC := vehicleapp.NewUpdateVehicleUseCase(vehicleRepo)
	createDriverUC := driverapp.NewCreateDriverUseCase(driverRepo, identityinfra.NewUserRepository(pool), identityinfra.NewDriverCredentialsRepository(pool))
	updateDriverUC := driverapp.NewUpdateDriverUseCase(driverRepo)
	createPassengerUC := passengerapp.NewCreatePassengerUseCase(passengerRepo, passengerPickupRepo, passengerRouteReader, passengerVehicleReader, passengerTxRepo)
	updatePassengerUC := passengerapp.NewUpdatePassengerUseCase(passengerRepo)
	createRouteUC := routeapp.NewCreateRouteUseCase(routeRepo, routeCarrierReader, routeVehicleReader, routeDriverReader, routeClientReader)
	updateRouteUC := routeapp.NewUpdateRouteUseCase(routeRepo, routeCarrierReader, routeVehicleReader, routeDriverReader, routeClientReader)

	h := dataimporthandler.New(
		dataimportapp.NewCarrierImportUseCase(lookup, carrierapp.NewCreateCarrierUseCase(carrierRepo), carrierapp.NewUpdateCarrierUseCase(carrierRepo)),
		dataimportapp.NewVehicleImportUseCase(lookup, createVehicleUC, updateVehicleUC),
		dataimportapp.NewDriverImportUseCase(lookup, createDriverUC, updateDriverUC),
		dataimportapp.NewPassengerImportUseCase(lookup, passengerRepo, createPassengerUC, updatePassengerUC),
		dataimportapp.NewRouteImportUseCase(lookup, passengerRepo, createRouteUC, updateRouteUC, createPassengerUC, updatePassengerUC),
		dataimportapp.NewGeocodeSelectedPassengersUseCase(passengerRepo, updatePassengerUC, geocoderStub{}),
		&auditRecorderStub{},
	)

	r := chi.NewRouter()
	r.Use(authMiddleware(tenantID, userID, "route_manager"))
	r.With(platformmw.RequireTenantScope, platformmw.RequirePermission("import.execute", sharedPermCache)).
		Mount("/api/v1/imports", h.Routes())

	ts := httptest.NewServer(r)
	return ts.URL, tenantID, userID, pool, ts.Close
}

func setupServerWithRole(t *testing.T, role string) (string, uuid.UUID, uuid.UUID, *pgxpool.Pool, func()) {
	t.Helper()
	pool := sharedPool
	tenantID := seedTenant(t, pool)
	userID := seedUser(t, pool, tenantID)

	lookup := dataimportinfra.NewLookupReader(pool)
	vehicleRepo := vehicleinfra.NewRepository(pool)
	driverRepo := driverinfra.NewRepository(pool)
	passengerRepo := passengerinfra.NewPassengerRepository(pool)
	passengerPickupRepo := passengerinfra.NewPickupPointRepository(pool)
	passengerRouteReader := passengerinfra.NewRouteReader(pool)
	passengerVehicleReader := passengerinfra.NewVehicleReader(pool)
	passengerTxRepo := passengerinfra.NewPassengerTxRepository(pool)

	routeRepo := routeinfra.NewRepository(pool)
	routeCarrierReader := routeinfra.NewCarrierReader(pool)
	routeVehicleReader := routeinfra.NewVehicleReader(pool)
	routeDriverReader := routeinfra.NewDriverReader(pool)
	routeClientReader := routeinfra.NewTenantDestinationReader(pool)
	carrierRepo := carrierinfra.NewRepository(pool)

	createVehicleUC := vehicleapp.NewCreateVehicleUseCase(vehicleRepo)
	updateVehicleUC := vehicleapp.NewUpdateVehicleUseCase(vehicleRepo)
	createDriverUC := driverapp.NewCreateDriverUseCase(driverRepo, identityinfra.NewUserRepository(pool), identityinfra.NewDriverCredentialsRepository(pool))
	updateDriverUC := driverapp.NewUpdateDriverUseCase(driverRepo)
	createPassengerUC := passengerapp.NewCreatePassengerUseCase(passengerRepo, passengerPickupRepo, passengerRouteReader, passengerVehicleReader, passengerTxRepo)
	updatePassengerUC := passengerapp.NewUpdatePassengerUseCase(passengerRepo)
	createRouteUC := routeapp.NewCreateRouteUseCase(routeRepo, routeCarrierReader, routeVehicleReader, routeDriverReader, routeClientReader)
	updateRouteUC := routeapp.NewUpdateRouteUseCase(routeRepo, routeCarrierReader, routeVehicleReader, routeDriverReader, routeClientReader)

	h := dataimporthandler.New(
		dataimportapp.NewCarrierImportUseCase(lookup, carrierapp.NewCreateCarrierUseCase(carrierRepo), carrierapp.NewUpdateCarrierUseCase(carrierRepo)),
		dataimportapp.NewVehicleImportUseCase(lookup, createVehicleUC, updateVehicleUC),
		dataimportapp.NewDriverImportUseCase(lookup, createDriverUC, updateDriverUC),
		dataimportapp.NewPassengerImportUseCase(lookup, passengerRepo, createPassengerUC, updatePassengerUC),
		dataimportapp.NewRouteImportUseCase(lookup, passengerRepo, createRouteUC, updateRouteUC, createPassengerUC, updatePassengerUC),
		dataimportapp.NewGeocodeSelectedPassengersUseCase(passengerRepo, updatePassengerUC, geocoderStub{}),
		&auditRecorderStub{},
	)

	r := chi.NewRouter()
	r.Use(authMiddleware(tenantID, userID, role))
	r.With(platformmw.RequireTenantScope, platformmw.RequirePermission("import.execute", sharedPermCache)).
		Mount("/api/v1/imports", h.Routes())

	ts := httptest.NewServer(r)
	return ts.URL, tenantID, userID, pool, ts.Close
}

func seedCarrierWithCNPJ(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, cnpj string) uuid.UUID {
	t.Helper()
	return testfixtures.SeedCarrier(t, pool, tenantID, "Import Carrier", cnpj)
}

func seedVehicleWithPlateForCarrier(t *testing.T, pool *pgxpool.Pool, tenantID, carrierID uuid.UUID, plate string, cap int) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, carrier_id, license_plate, passenger_capacity, status)
		 VALUES ($1,$2,$3,$4,$5,'active')`,
		id, tenantID, carrierID, plate, cap,
	)
	require.NoError(t, err)
	return id
}

func seedDriverWithDocument(t *testing.T, pool *pgxpool.Pool, tenantID, userID uuid.UUID, document string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	email := fmt.Sprintf("driver-%s@test.com", id)
	phone := "5511999999999"
	_, err := pool.Exec(context.Background(),
		`INSERT INTO drivers (id, tenant_id, user_id, name, document, email, phone, status) VALUES ($1,$2,$3,'Driver Import',$4,$5,$6,'active')`,
		id, tenantID, userID, document, email, phone,
	)
	require.NoError(t, err)
	return id
}

func postJSON(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func TestPassengerImportPreviewAndExecute_Smoke(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	body := map[string]any{

		"rows": []map[string]any{
			{
				"name":               "Maria Import",
				"document":           "123.456.789-09",
				"residential_street": "Rua A",
				"residential_city":   "Manaus",
				"residential_state":  "AM",
			},
		},
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/imports/passengers/preview", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	req2, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/imports/passengers/execute", bytes.NewReader(raw))
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req2)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
}

func TestPassengerImportPreview_DuplicateInFile_Blocks(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	body := map[string]any{

		"rows": []map[string]any{
			{"name": "A", "document": "529.982.247-36", "residential_street": "R1", "residential_city": "C", "residential_state": "SP"},
			{"name": "B", "document": "52998224736", "residential_street": "R2", "residential_city": "C", "residential_state": "SP"},
		},
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/imports/passengers/preview", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	require.Equal(t, false, data["can_commit"])
}

func TestImportPreview_TooManyRows_BadRequest(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	rows := make([]map[string]any, 201)
	for i := range rows {
		rows[i] = map[string]any{
			"name":               "P",
			"residential_street": "R",
			"residential_city":   "C",
			"residential_state":  "SP",
		}
	}
	body := map[string]any{"rows": rows}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/imports/passengers/preview", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestVehicleImportExecute_UpsertSmoke(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupServer(t)
	defer cleanup()
	cnpj := testfixtures.FreshCarrierCNPJ()
	seedCarrierWithCNPJ(t, pool, tenantID, cnpj)
	body := map[string]any{
		"rows": []map[string]any{
			{
				"carrier_document":   cnpj,
				"license_plate":      "ABC-1234",
				"description":        "Van A",
				"passenger_capacity": 18,
			},
		},
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/imports/vehicles/execute", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	req2, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/imports/vehicles/execute", bytes.NewReader(raw))
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req2)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
}

func TestVehicleImportPreview_Smoke(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupServer(t)
	defer cleanup()
	cnpj := testfixtures.FreshCarrierCNPJ()
	seedCarrierWithCNPJ(t, pool, tenantID, cnpj)
	resp := postJSON(t, baseURL+"/api/v1/imports/vehicles/preview", map[string]any{
		"rows": []map[string]any{{"carrier_document": cnpj, "license_plate": "XYZ-9876", "passenger_capacity": 20}},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestDriverImportPreviewAndExecute_Smoke(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	body := map[string]any{
		"rows": []map[string]any{{
			"name":     "João Motorista",
			"document": "390.533.447-05",
			"phone":    "11987654321",
			"email":    "joao-import@test.com",
		}},
	}
	resp := postJSON(t, baseURL+"/api/v1/imports/drivers/preview", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp2 := postJSON(t, baseURL+"/api/v1/imports/drivers/execute", body)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
}

func TestDriverImportExecute_Upsert(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	body := map[string]any{
		"rows": []map[string]any{{
			"name":     "Motorista A",
			"document": "529.982.247-36",
			"phone":    "11987654321",
			"email":    "motorista-a@test.com",
		}},
	}
	resp := postJSON(t, baseURL+"/api/v1/imports/drivers/execute", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	body["rows"] = []map[string]any{{"name": "Motorista A Atualizado", "document": "52998224736", "phone": "11987654321", "email": "motorista-a-updated@test.com"}}
	resp2 := postJSON(t, baseURL+"/api/v1/imports/drivers/execute", body)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	updated := data["updated_driver_ids"].([]any)
	require.NotEmpty(t, updated)
}

func TestPassengerImportExecute_UpsertExisting(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	doc := "111.444.777-35"
	body := map[string]any{

		"rows": []map[string]any{{
			"name":               "Passageiro Import",
			"document":           doc,
			"residential_street": "Rua 1",
			"residential_city":   "Manaus",
			"residential_state":  "AM",
		}},
	}
	resp := postJSON(t, baseURL+"/api/v1/imports/passengers/execute", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	body["rows"] = []map[string]any{{
		"name":               "Passageiro Atualizado",
		"document":           doc,
		"residential_street": "Rua 2",
		"residential_city":   "Manaus",
		"residential_state":  "AM",
	}}
	resp2 := postJSON(t, baseURL+"/api/v1/imports/passengers/execute", body)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	updated := data["updated_passenger_ids"].([]any)
	require.NotEmpty(t, updated)
}

func TestPassengerImportExecute_CannotCommit_Conflict(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	body := map[string]any{

		"rows": []map[string]any{
			{"name": "", "residential_street": "R", "residential_city": "C", "residential_state": "SP"},
		},
	}
	resp := postJSON(t, baseURL+"/api/v1/imports/passengers/execute", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestPassengerImport_EmptyRows_BadRequest(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	resp := postJSON(t, baseURL+"/api/v1/imports/passengers/preview", map[string]any{
		"rows": []map[string]any{},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestVehicleImport_InvalidJSON_BadRequest(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/imports/vehicles/preview", bytes.NewReader([]byte("{")))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestRouteImportPreviewAndExecute_Smoke(t *testing.T) {
	baseURL, tenantID, userID, pool, cleanup := setupServer(t)
	defer cleanup()
	cnpj := testfixtures.FreshCarrierCNPJ()
	carrierID := seedCarrierWithCNPJ(t, pool, tenantID, cnpj)
	seedVehicleWithPlateForCarrier(t, pool, tenantID, carrierID, "ABC-1234", 40)
	seedDriverWithDocument(t, pool, tenantID, userID, "390.533.447-05")

	body := map[string]any{

		"rows": []map[string]any{{
			"route_code":            "R-IMPORT-01",
			"route_name":            "Rota Importada",
			"carrier_document":      cnpj,
			"vehicle_license_plate": "ABC-1234",
			"driver_document":       "390.533.447-05",
			"arrival_deadline":      "08:30",
			"passenger_name":        "Colaborador Import",
			"residential_street":    "Rua C",
			"residential_city":      "Manaus",
			"residential_state":     "AM",
		}},
	}
	resp := postJSON(t, baseURL+"/api/v1/imports/routes/preview", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp2 := postJSON(t, baseURL+"/api/v1/imports/routes/execute", body)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	createdRoutes := data["created_route_ids"].([]any)
	require.NotEmpty(t, createdRoutes)

	resp3 := postJSON(t, baseURL+"/api/v1/imports/routes/execute", body)
	defer resp3.Body.Close()
	require.Equal(t, http.StatusCreated, resp3.StatusCode)
	var wrap2 map[string]any
	require.NoError(t, json.NewDecoder(resp3.Body).Decode(&wrap2))
	data2 := wrap2["data"].(map[string]any)
	updatedRoutes := data2["updated_route_ids"].([]any)
	require.NotEmpty(t, updatedRoutes)
}

func TestGeocodeSelectedPassengers_Smoke(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()

	importBody := map[string]any{

		"rows": []map[string]any{{
			"name":               "Geo Test",
			"document":           "390.533.447-05",
			"residential_street": "Rua D",
			"residential_city":   "Manaus",
			"residential_state":  "AM",
		}},
	}
	respImport := postJSON(t, baseURL+"/api/v1/imports/passengers/execute", importBody)
	defer respImport.Body.Close()
	require.Equal(t, http.StatusCreated, respImport.StatusCode)
	var importWrap map[string]any
	require.NoError(t, json.NewDecoder(respImport.Body).Decode(&importWrap))
	importData := importWrap["data"].(map[string]any)
	created := importData["created_passenger_ids"].([]any)
	require.NotEmpty(t, created)
	passengerID := created[0].(string)

	resp := postJSON(t, baseURL+"/api/v1/imports/passengers/geocode", map[string]any{
		"passenger_ids": []string{passengerID},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	results := wrap["data"].(map[string]any)["results"].([]any)
	require.Len(t, results, 1)
	row := results[0].(map[string]any)
	require.Equal(t, true, row["success"])
}

func TestRBAC_Viewer_ImportPreview_Forbidden(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServerWithRole(t, "viewer")
	defer cleanup()
	resp := postJSON(t, baseURL+"/api/v1/imports/passengers/preview", map[string]any{

		"rows": []map[string]any{{"name": "X", "residential_street": "R", "residential_city": "C", "residential_state": "SP"}},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestVehicleImportPreview_InvalidCapacity_Blocks(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	resp := postJSON(t, baseURL+"/api/v1/imports/vehicles/preview", map[string]any{
		"rows": []map[string]any{{"license_plate": "ZZZ-0001", "passenger_capacity": 0}},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	require.Equal(t, false, data["can_commit"])
}

func TestDriverImportPreview_DuplicateInFile_Blocks(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	resp := postJSON(t, baseURL+"/api/v1/imports/drivers/preview", map[string]any{
		"rows": []map[string]any{
			{"name": "A", "document": "529.982.247-36"},
			{"name": "B", "document": "52998224736"},
		},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	require.Equal(t, false, wrap["data"].(map[string]any)["can_commit"])
}

func TestRouteImportPreview_CapacityExceeded_Blocks(t *testing.T) {
	baseURL, tenantID, userID, pool, cleanup := setupServer(t)
	defer cleanup()
	cnpj := testfixtures.FreshCarrierCNPJ()
	carrierID := seedCarrierWithCNPJ(t, pool, tenantID, cnpj)
	seedVehicleWithPlateForCarrier(t, pool, tenantID, carrierID, "CAP-0001", 1)
	seedDriverWithDocument(t, pool, tenantID, userID, "390.533.447-05")

	body := map[string]any{

		"rows": []map[string]any{
			{
				"route_code": "R-CAP", "route_name": "Rota Cap", "carrier_document": cnpj, "vehicle_license_plate": "CAP-0001",
				"driver_document": "390.533.447-05", "arrival_deadline": "08:00", "passenger_name": "P1",
				"residential_street": "R1", "residential_city": "Manaus", "residential_state": "AM",
			},
			{
				"route_code": "R-CAP", "route_name": "Rota Cap", "carrier_document": cnpj, "vehicle_license_plate": "CAP-0001",
				"driver_document": "390.533.447-05", "arrival_deadline": "08:00", "passenger_name": "P2",
				"passenger_document": "111.444.777-35", "residential_street": "R2", "residential_city": "Manaus", "residential_state": "AM",
			},
		},
	}
	resp := postJSON(t, baseURL+"/api/v1/imports/routes/preview", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	require.Equal(t, false, wrap["data"].(map[string]any)["can_commit"])
}

func TestGeocodePassengers_InvalidID_BadRequest(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	resp := postJSON(t, baseURL+"/api/v1/imports/passengers/geocode", map[string]any{
		"passenger_ids": []string{"not-uuid"},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestRouteImportExecute_AssignsExistingBagPassenger(t *testing.T) {
	baseURL, tenantID, userID, pool, cleanup := setupServer(t)
	defer cleanup()
	cnpj := testfixtures.FreshCarrierCNPJ()
	carrierID := seedCarrierWithCNPJ(t, pool, tenantID, cnpj)
	seedVehicleWithPlateForCarrier(t, pool, tenantID, carrierID, "RT-0001", 40)
	seedDriverWithDocument(t, pool, tenantID, userID, "390.533.447-05")

	doc := "529.982.247-36"
	passengerBody := map[string]any{

		"rows": []map[string]any{{
			"name": "Bag Pax", "document": doc,
			"residential_street": "Rua Bag", "residential_city": "Manaus", "residential_state": "AM",
		}},
	}
	respPax := postJSON(t, baseURL+"/api/v1/imports/passengers/execute", passengerBody)
	defer respPax.Body.Close()
	require.Equal(t, http.StatusCreated, respPax.StatusCode)

	routeBody := map[string]any{

		"rows": []map[string]any{{
			"route_code": "R-BAG-01", "route_name": "Rota Bag", "carrier_document": cnpj, "vehicle_license_plate": "RT-0001",
			"driver_document": "390.533.447-05", "arrival_deadline": "08:00", "passenger_name": "Bag Pax",
			"passenger_document": doc, "residential_street": "Rua Bag", "residential_city": "Manaus", "residential_state": "AM",
		}},
	}
	respRoute := postJSON(t, baseURL+"/api/v1/imports/routes/execute", routeBody)
	defer respRoute.Body.Close()
	require.Equal(t, http.StatusCreated, respRoute.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(respRoute.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	updated := data["updated_passenger_ids"].([]any)
	require.NotEmpty(t, updated)
}

func TestCarrierImportPreviewAndExecute_Smoke(t *testing.T) {
	baseURL, _, _, _, cleanup := setupServer(t)
	defer cleanup()
	cnpj := testfixtures.FreshCarrierCNPJ()
	body := map[string]any{
		"rows": []map[string]any{{
			"name":                  "Transportadora Import",
			"legal_name":            "Transportadora Import LTDA",
			"document":              cnpj,
			"contact_name":          "Contato",
			"phone":                 "5511999999999",
			"base_address":          "Distrito Industrial, Manaus, AM",
			"base_lat":              -3.118,
			"base_lng":              -60.020,
			"contracted_vehicles":   2,
			"seats_per_vehicle":     44,
			"contract_routes_count": 10,
			"contract_closed_value": "150000",
		}},
	}
	resp := postJSON(t, baseURL+"/api/v1/imports/carriers/preview", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var preview map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&preview))
	require.Equal(t, true, preview["data"].(map[string]any)["can_commit"])

	resp2 := postJSON(t, baseURL+"/api/v1/imports/carriers/execute", body)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
}
