package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	auditapp "github.com/FlavioVilaca/tracking/internal/audit/application"
	audithandler "github.com/FlavioVilaca/tracking/internal/audit/handler"
	auditinfra "github.com/FlavioVilaca/tracking/internal/audit/infrastructure"
	clienthandler "github.com/FlavioVilaca/tracking/internal/client/handler"
	clientinfra "github.com/FlavioVilaca/tracking/internal/client/infrastructure"
	costapp "github.com/FlavioVilaca/tracking/internal/cost/application"
	costhandler "github.com/FlavioVilaca/tracking/internal/cost/handler"
	costinfra "github.com/FlavioVilaca/tracking/internal/cost/infrastructure"
	dashapp "github.com/FlavioVilaca/tracking/internal/dashboard/application"
	dashhandler "github.com/FlavioVilaca/tracking/internal/dashboard/handler"
	dashinfra "github.com/FlavioVilaca/tracking/internal/dashboard/infrastructure"
	dataimportapp "github.com/FlavioVilaca/tracking/internal/dataimport/application"
	dataimporthandler "github.com/FlavioVilaca/tracking/internal/dataimport/handler"
	dataimportinfra "github.com/FlavioVilaca/tracking/internal/dataimport/infrastructure"
	driverapp "github.com/FlavioVilaca/tracking/internal/driver/application"
	driverhandler "github.com/FlavioVilaca/tracking/internal/driver/handler"
	driverinfra "github.com/FlavioVilaca/tracking/internal/driver/infrastructure"
	identityapp "github.com/FlavioVilaca/tracking/internal/identity/application"
	identityhandler "github.com/FlavioVilaca/tracking/internal/identity/handler"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	monitoringapp "github.com/FlavioVilaca/tracking/internal/monitoring/application"
	monitoringhandler "github.com/FlavioVilaca/tracking/internal/monitoring/handler"
	monitoringinfra "github.com/FlavioVilaca/tracking/internal/monitoring/infrastructure"
	occapp "github.com/FlavioVilaca/tracking/internal/occurrence/application"
	occhandler "github.com/FlavioVilaca/tracking/internal/occurrence/handler"
	occinfra "github.com/FlavioVilaca/tracking/internal/occurrence/infrastructure"
	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	passengerhandler "github.com/FlavioVilaca/tracking/internal/passenger/handler"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/clientlogs"
	"github.com/FlavioVilaca/tracking/internal/platform/config"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	notifapp "github.com/FlavioVilaca/tracking/internal/platform/notification/application"
	notifinfra "github.com/FlavioVilaca/tracking/internal/platform/notification/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/observability"
	recapp "github.com/FlavioVilaca/tracking/internal/recommendation/application"
	recdomain "github.com/FlavioVilaca/tracking/internal/recommendation/domain"
	rechandler "github.com/FlavioVilaca/tracking/internal/recommendation/handler"
	recinfra "github.com/FlavioVilaca/tracking/internal/recommendation/infrastructure"
	routeadapter "github.com/FlavioVilaca/tracking/internal/route/adapter"
	routeapp "github.com/FlavioVilaca/tracking/internal/route/application"
	routehandler "github.com/FlavioVilaca/tracking/internal/route/handler"
	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexechandler "github.com/FlavioVilaca/tracking/internal/routeexecution/handler"
	rexecinfra "github.com/FlavioVilaca/tracking/internal/routeexecution/infrastructure"
	simapp "github.com/FlavioVilaca/tracking/internal/simulation/application"
	simhandler "github.com/FlavioVilaca/tracking/internal/simulation/handler"
	siminfra "github.com/FlavioVilaca/tracking/internal/simulation/infrastructure"
	telemetryapp "github.com/FlavioVilaca/tracking/internal/telemetry/application"
	telemetryhandler "github.com/FlavioVilaca/tracking/internal/telemetry/handler"
	telemetryinfra "github.com/FlavioVilaca/tracking/internal/telemetry/infrastructure"
	tenanthandler "github.com/FlavioVilaca/tracking/internal/tenant/handler"
	tenantinfra "github.com/FlavioVilaca/tracking/internal/tenant/infrastructure"
	vehicleapp "github.com/FlavioVilaca/tracking/internal/vehicle/application"
	vehiclehandler "github.com/FlavioVilaca/tracking/internal/vehicle/handler"
	vehicleinfra "github.com/FlavioVilaca/tracking/internal/vehicle/infrastructure"
)

func main() {
	cfg := config.Load()

	logger := observability.NewLogger(os.Stdout, observability.Options{
		Service:      "api",
		Environment:  cfg.Environment,
		LogLevel:     cfg.LogLevel,
		SampleRate:   cfg.LogSampleRate,
		IsProduction: cfg.IsProduction(),
	})
	slog.SetDefault(logger)

	ctx := context.Background()

	traceShutdown, err := observability.InitTracing(ctx, observability.TracingConfig{
		OTLPEndpoint: cfg.OTELExporterOTLPEndpoint,
		ServiceName:  cfg.OTELServiceName,
		SampleRatio:  cfg.OTELTracesSamplerArg,
		Environment:  cfg.Environment,
	})
	if err != nil {
		slog.Error("failed to init tracing", "err", err)
		os.Exit(1)
	}
	defer func() {
		if err := traceShutdown(context.Background()); err != nil {
			slog.Error("tracing shutdown", "err", err)
		}
	}()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to create db pool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	txManager := database.NewPgxTxManager(pool)

	// ─── Identity / Auth wiring ───────────────────────────────────────────
	jwtIssuer := identityinfra.NewHMACJWTIssuer(identityinfra.HMACSigningKeys{
		Current:  cfg.JWTSigningKeys.Current,
		Previous: cfg.JWTSigningKeys.Previous,
	}, 5*time.Minute)
	jwtAdapter := identityinfra.NewJWTMiddlewareAdapter(jwtIssuer)

	var cognitoValidator platformmw.IssuerMatcher
	if iss := cfg.CognitoIssuer(); iss != "" {
		cognitoValidator = identityinfra.NewCognitoJWKSValidator(identityinfra.CognitoValidatorOptions{
			Issuer:   iss,
			JWKSURL:  cfg.CognitoJWKSURL(),
			ClientID: cfg.CognitoClientID,
		})
	}
	jwtMW := platformmw.DualIssuerJWT(jwtAdapter, cognitoValidator)

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	if err := permCache.Load(ctx); err != nil {
		slog.Error("failed to load permission cache", "err", err)
		os.Exit(1)
	}

	positionCache := monitoringinfra.NewPostgresPositionCache(pool)

	auditRepo := auditinfra.NewRepository(pool)
	auditSvc := auditapp.NewService(auditRepo, 768)
	auditListUC := auditapp.NewListAuditLogsUseCase(auditRepo)
	auditGetUC := auditapp.NewGetAuditLogUseCase(auditRepo)
	auditExportUC := auditapp.NewRequestAuditExportUseCase(auditSvc)
	auditH := audithandler.New(auditListUC, auditGetUC, auditExportUC)

	// ─── Tenant wiring ────────────────────────────────────────────────────
	tenantRepo := tenantinfra.NewTenantRepository(pool)
	ibgeRepo := tenantinfra.NewIbgeMunicipioRepository(pool)
	tenantH := tenanthandler.New(tenantRepo, ibgeRepo, permCache, auditSvc)
	credRepo := identityinfra.NewDriverCredentialsRepository(pool)
	officeCredRepo := identityinfra.NewOfficeUserCredentialsRepository(pool)
	activRepo := identityinfra.NewPassengerActivationRepository(pool)
	refreshRepo := identityinfra.NewRefreshTokenRepository(pool)
	userRepo := identityinfra.NewUserRepository(pool)
	permRepo := identityinfra.NewPermissionRepository(pool)
	deviceRepo := identityinfra.NewDeviceTokenRepository(pool)
	tenantStatus := identityinfra.NewTenantStatusAdapter(pool)

	adminDriverResetUC := identityapp.NewAdminDriverResetPasswordUseCase(credRepo, refreshRepo)
	createUserUC := identityapp.NewCreateUserUseCase(userRepo, officeCredRepo, txManager)

	listOfficeUsersUC := identityapp.NewListOfficeUsersUseCase(userRepo)
	getOfficeUserUC := identityapp.NewGetOfficeUserUseCase(userRepo)
	listOfficeRoleCatalogUC := identityapp.NewListTenantRolesUseCase(userRepo)
	updateOfficeUserUC := identityapp.NewUpdateOfficeUserUseCase(userRepo)
	patchOfficeUserStatusUC := identityapp.NewPatchOfficeUserStatusUseCase(userRepo)
	assignOfficeUserRoleUC := identityapp.NewAssignOfficeUserRoleUseCase(userRepo, auditSvc)
	removeOfficeUserRoleUC := identityapp.NewRemoveOfficeUserRoleUseCase(userRepo, auditSvc)
	officeUsersH := identityhandler.NewOfficeUsersHandler(
		listOfficeUsersUC,
		getOfficeUserUC,
		listOfficeRoleCatalogUC,
		updateOfficeUserUC,
		patchOfficeUserStatusUC,
		assignOfficeUserRoleUC,
		removeOfficeUserRoleUC,
	)

	officeLoginUC := identityapp.NewOfficeLoginUseCase(officeCredRepo, refreshRepo, userRepo, permRepo, tenantStatus, jwtIssuer, txManager)
	officeChangePasswordUC := identityapp.NewOfficeChangePasswordUseCase(officeCredRepo, refreshRepo, jwtIssuer)

	authHandler := identityhandler.New(
		identityapp.NewDriverLoginUseCase(credRepo, refreshRepo, userRepo, permRepo, tenantStatus, jwtIssuer, txManager),
		identityapp.NewDriverChangePasswordUseCase(credRepo, refreshRepo, jwtIssuer),
		adminDriverResetUC,
		identityapp.NewPassengerActivateUseCase(activRepo, refreshRepo, userRepo, permRepo, jwtIssuer, txManager),
		identityapp.NewRefreshTokenUseCase(refreshRepo, userRepo, permRepo, jwtIssuer, txManager),
		identityapp.NewLogoutUseCase(refreshRepo),
		identityapp.NewUpsertDriverDeviceTokenUseCase(deviceRepo),
		identityapp.NewUpsertPassengerDeviceTokenUseCase(deviceRepo),
		createUserUC,
		officeLoginUC,
		officeChangePasswordUC,
		identityhandler.RefreshCookieOptionsFromConfig(cfg),
	)

	routeRepo := routeinfra.NewRepository(pool)
	markRouteOperationalUC := routeapp.NewMarkRouteOperationalStatusUseCase(routeRepo)
	opStatusPort := routeadapter.NewOperationalStatusAdapter(markRouteOperationalUC)

	// ─── Client wiring (module 03, v3.0) ──────────────────────────────────
	// N active revenue contracts per client, immutable headers, addendums as
	// versions, 1:1 route↔active-contract coverage, mandatory contract code.
	clientRepo := clientinfra.NewClientRepository(pool)
	contractRepo := clientinfra.NewRevenueContractRepository(pool)
	contractVersionRepo := clientinfra.NewRevenueContractVersionRepository(pool)
	routeCoverageRepo := clientinfra.NewRouteCoverageRepository(pool)
	contractCodeSequencer := clientinfra.NewRevenueContractCodeSequencer(pool)

	clientH := clienthandler.New(
		clientRepo,
		contractRepo,
		contractVersionRepo,
		routeCoverageRepo,
		opStatusPort,
		contractCodeSequencer,
		txManager,
		permCache,
	)

	vehicleRepo := vehicleinfra.NewRepository(pool)
	vehicleTimelineReader := vehicleinfra.NewTimelineReader(pool)
	vehicleH := vehiclehandler.NewWithTimeline(vehicleRepo, vehicleTimelineReader, permCache)

	driverRepo := driverinfra.NewRepository(pool)
	tenantCfgReader := routeinfra.NewTenantConfigReader(pool)
	routeVehicleReader := routeinfra.NewVehicleReader(pool)
	routeDriverReader := routeinfra.NewDriverReader(pool)
	routeClientReader := routeinfra.NewClientReader(pool)
	routePickupReader := routeinfra.NewPickupPointReader(pool)
	routePassengerReader := routeinfra.NewPassengerReader(pool)
	routeDetailBuilder := routeapp.NewRouteDetailBuilder(tenantCfgReader, routeVehicleReader, routePassengerReader, routePickupReader)
	osrmHTTP := routeinfra.NewOSRMHTTPClient(cfg)
	osrmRoute := routeinfra.NewOSRMRoutingEngine(cfg.OSRMBaseURL, osrmHTTP, cfg)
	routingEngine := routeinfra.FallbackRoutingEngine{
		Primary:  osrmRoute,
		Fallback: routeinfra.HaversineRoutingEngine{},
		Logger:   logger,
	}
	createRouteUC := routeapp.NewCreateRouteUseCase(routeRepo, routeVehicleReader, routeDriverReader, routeClientReader)
	getRouteUC := routeapp.NewGetRouteUseCase(routeRepo, routeDetailBuilder)
	listRoutesUC := routeapp.NewListRoutesUseCase(routeRepo, routePassengerReader)
	updateRouteUC := routeapp.NewUpdateRouteUseCase(routeRepo, routeVehicleReader, routeDriverReader, routeClientReader)
	patchRouteUC := routeapp.NewPatchRouteUseCase(routeRepo, routeVehicleReader, routeDriverReader, routeClientReader, routePassengerReader, routeDetailBuilder, auditSvc)
	calcGeomUC := routeapp.NewCalculateGeometryUseCase(routeRepo, routePickupReader, routeClientReader, tenantCfgReader, routingEngine, routeDetailBuilder)
	approveDurUC := routeapp.NewApproveDurationOverrideUseCase(routeRepo, routeClientReader, tenantCfgReader, routeDetailBuilder)
	publishRouteUC := routeapp.NewPublishRouteUseCase(routeRepo, tenantCfgReader, routeVehicleReader, routeClientReader, routePassengerReader, routePickupReader, routeDetailBuilder, auditSvc)

	routeExecReader := routeinfra.NewRouteExecutionReader(pool)
	finalizeInactiveWorker := routeapp.NewFinalizeRouteDeactivationWorker(routeRepo, routeExecReader, markRouteOperationalUC)
	workerCtx, workerCancel := context.WithCancel(context.Background())
	go finalizeInactiveWorker.Run(workerCtx, 2*time.Minute, logger)

	passengerRepo := passengerinfra.NewPassengerRepository(pool)
	pickupRepo := passengerinfra.NewPickupPointRepository(pool)
	passengerRouteReader := passengerinfra.NewRouteReader(pool)
	passengerVehicleReader := passengerinfra.NewVehicleReader(pool)
	passengerTenantCfg := passengerinfra.NewTenantConfigReader(pool)
	passengerActivReader := passengerinfra.NewActivationPendingReader(pool)
	passengerTxRepo := passengerinfra.NewPassengerTxRepository(pool)
	passengerRouteApproval := passengerinfra.NewRouteApprovalMarker(pool)

	passengerRouteTx := passengerinfra.NewPassengerRouteTx(pool)

	createPassengerUC := passengerapp.NewCreatePassengerUseCase(passengerRepo, pickupRepo, passengerRouteReader, passengerVehicleReader, passengerTxRepo)
	listPassengersUC := passengerapp.NewListPassengersUseCase(passengerRepo)
	getPassengerUC := passengerapp.NewGetPassengerUseCase(passengerRepo, passengerActivReader)
	updatePassengerUC := passengerapp.NewUpdatePassengerUseCase(passengerRepo)
	patchPassengerStatusUC := passengerapp.NewPatchPassengerStatusUseCase(passengerRepo, passengerTxRepo)
	movePickupUC := passengerapp.NewMovePickupPointUseCase(passengerRepo, pickupRepo, passengerRouteReader, passengerVehicleReader, passengerRouteTx)
	movePassengerRouteUC := passengerapp.NewMovePassengerToRouteUseCase(
		passengerRepo, pickupRepo, passengerRouteReader, passengerVehicleReader, passengerRouteApproval, passengerRouteTx,
	)
	regenerateActivationUC := passengerapp.NewRegenerateActivationUseCase(passengerRepo, passengerTxRepo)
	passengerRouteExecReader := passengerinfra.NewPassengerRouteExecutionReader(pool)
	passengerVehiclePosReader := passengerinfra.NewVehiclePositionReader(positionCache)
	routeStatusUC := passengerapp.NewGetPassengerRouteStatusUseCase(
		passengerRepo, pickupRepo, passengerRouteExecReader, passengerVehiclePosReader,
	)
	listPickupsUC := passengerapp.NewListPickupPointsByRouteUseCase(pickupRepo, passengerRouteReader)
	getPickupUC := passengerapp.NewGetPickupPointUseCase(pickupRepo, passengerRouteReader)
	createPickupUC := passengerapp.NewCreatePickupPointUseCase(pickupRepo, passengerRouteReader, passengerTenantCfg, passengerRouteTx)
	updatePickupUC := passengerapp.NewUpdatePickupPointUseCase(pickupRepo, passengerRouteReader, passengerTenantCfg)
	deletePickupUC := passengerapp.NewDeletePickupPointUseCase(pickupRepo, passengerRepo, passengerRouteReader)
	reorderPickupsUC := passengerapp.NewReorderPickupPointsUseCase(pickupRepo, passengerRouteReader, passengerTenantCfg)
	roadSnapper := passengerinfra.NewOSRMRoadSnapper(cfg.OSRMBaseURL, osrmHTTP)
	snapPickupUC := passengerapp.NewSnapPickupPointUseCase(roadSnapper, pickupRepo, passengerRouteReader, passengerTenantCfg)
	addressGeocoder := passengerinfra.NewAddressGeocoder(cfg)
	geocodePickupUC := passengerapp.NewGeocodePickupAddressUseCase(addressGeocoder)

	routeGenStore := routeinfra.NewRouteGenerationStore(pool)
	osrmTable := routeinfra.NewOSRMTableClient(cfg.OSRMBaseURL, osrmHTTP)
	routeGenEngine := routeinfra.NewRouteMotorEngine(osrmTable)
	routeContractMotor := routeinfra.NewContractMotorReader(pool)
	routeMotorReader := routeinfra.NewRouteMotorReader(pool)
	routePropBinder := routeinfra.NewProposalPassengerBinder(pool)
	generateRoutesUC := routeapp.NewGenerateRoutesUseCase(
		routeRepo, routeGenStore, routeGenEngine, routePassengerReader, routeClientReader,
		routeVehicleReader, routeDriverReader, routeContractMotor, routeMotorReader, routePropBinder,
	)
	assignPassengersUC := routeapp.NewAssignPassengersUseCase(
		routeRepo, routePassengerReader, routeVehicleReader, routePropBinder,
	)
	listExecUC := routeapp.NewListRouteGenerationExecutionsUseCase(routeGenStore)
	getExecUC := routeapp.NewGetRouteGenerationExecutionUseCase(routeGenStore, routeRepo)
	regenerateRouteGenUC := routeapp.NewRegenerateRouteGenerationUseCase(generateRoutesUC)
	approveProposalUC := routeapp.NewApproveRouteProposalUseCase(routeRepo, routeGenStore)
	rejectProposalUC := routeapp.NewRejectRouteProposalUseCase(routeRepo, routeGenStore)
	bulkProposalsUC := routeapp.NewBulkRouteProposalsUseCase(approveProposalUC, rejectProposalUC)
	pickupReorderBridge := &routeadapter.PickupReorderBridge{Inner: reorderPickupsUC}
	reorderRouteStopsUC := routeapp.NewReorderRouteStopsUseCase(routeRepo, pickupReorderBridge)

	routeH := routehandler.New(
		createRouteUC,
		getRouteUC,
		listRoutesUC,
		updateRouteUC,
		patchRouteUC,
		calcGeomUC,
		approveDurUC,
		publishRouteUC,
		generateRoutesUC,
		assignPassengersUC,
		listExecUC,
		getExecUC,
		regenerateRouteGenUC,
		approveProposalUC,
		rejectProposalUC,
		bulkProposalsUC,
		reorderRouteStopsUC,
		permCache,
	)

	passengerH := passengerhandler.New(
		createPassengerUC,
		listPassengersUC,
		getPassengerUC,
		updatePassengerUC,
		patchPassengerStatusUC,
		movePickupUC,
		movePassengerRouteUC,
		regenerateActivationUC,
		routeStatusUC,
		listPickupsUC,
		getPickupUC,
		createPickupUC,
		updatePickupUC,
		deletePickupUC,
		reorderPickupsUC,
		snapPickupUC,
		geocodePickupUC,
		permCache,
	)

	importLookupReader := dataimportinfra.NewLookupReader(pool)
	importVehicleUC := dataimportapp.NewVehicleImportUseCase(
		importLookupReader,
		vehicleapp.NewCreateVehicleUseCase(vehicleRepo),
		vehicleapp.NewUpdateVehicleUseCase(vehicleRepo),
	)
	importDriverUC := dataimportapp.NewDriverImportUseCase(
		importLookupReader,
		driverapp.NewCreateDriverUseCase(driverRepo, userRepo, credRepo),
		driverapp.NewUpdateDriverUseCase(driverRepo),
	)
	importPassengerUC := dataimportapp.NewPassengerImportUseCase(
		importLookupReader,
		passengerRepo,
		createPassengerUC,
		updatePassengerUC,
	)
	importRouteUC := dataimportapp.NewRouteImportUseCase(
		importLookupReader,
		passengerRepo,
		createRouteUC,
		updateRouteUC,
		createPassengerUC,
		updatePassengerUC,
	)
	importGeocodeUC := dataimportapp.NewGeocodeSelectedPassengersUseCase(
		passengerRepo,
		updatePassengerUC,
		passengerinfra.NewAddressGeocoder(cfg),
	)
	dataimportH := dataimporthandler.New(
		importVehicleUC,
		importDriverUC,
		importPassengerUC,
		importRouteUC,
		importGeocodeUC,
		auditSvc,
	)

	routesAPI := chi.NewRouter()
	routesAPI.Mount("/", routeH.Routes())
	passengerH.MountPickupRoutes(routesAPI)
	// Module 03: GET /{id}/revenue-contract (mesmo mux que M08 — sem segundo Mount("/")).
	clientH.MountRouteRevenueContract(routesAPI)

	rexecStore := rexecinfra.NewPostgres(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	rexecVehicleBrief := rexecinfra.NewVehicleBriefReader(vehicleRepo)
	rexecTenantTZ := rexecinfra.NewTenantTimezoneReader(pool)
	rexecRoutePub := rexecinfra.NewRoutePublishedSnapshotReader(routeRepo)
	rexecPickup := rexecinfra.NewPassengerPickupReader(pool)
	startRouteExecPrecond := rexecapp.NewStartRouteExecutionUseCase()
	rexecOperabilityGate := rexecinfra.NewRouteOperabilityGate(routeRepo, routeClientReader, startRouteExecPrecond)

	rexecGetActiveJourney := rexecapp.NewGetActiveJourneyUseCase(rexecStore)
	rexecStartJourney := rexecapp.NewStartJourneyUseCase(txManager, rexecStore, rexecStore, rexecTenantTZ, tenantStatus)

	telExecCtx := telemetryinfra.NewPostgresExecutionContextAdapter(pool)
	telTrailQuery := telemetryinfra.NewPostgresTrailQueryReader(pool)
	telGpsMetricsStore := telemetryinfra.NewPostgresGpsMetricsStore(pool)
	telLive := telemetryinfra.NewPostgresLivePositionStore(pool)
	telComputeKmUC := telemetryapp.NewComputeRouteExecutionKmUseCase(telExecCtx, telTrailQuery, telGpsMetricsStore, telLive)
	telFinalizeJourneyUC := telemetryapp.NewFinalizeJourneyVehicleKmUseCase(
		telExecCtx, telTrailQuery, telGpsMetricsStore, telGpsMetricsStore, telComputeKmUC,
	)
	telMetricsWorker := telemetryapp.NewMetricsWorker(telComputeKmUC, telFinalizeJourneyUC, 64)
	telMetricsWorker.Start(ctx)

	rexecEndJourney := rexecapp.NewEndJourneyUseCase(txManager, rexecStore, rexecStore, tenantStatus,
		rexecapp.WithEndJourneyTelemetryMetricsNotifier(telMetricsWorker))
	rexecCreateExec := rexecapp.NewCreateRouteExecutionUseCase(rexecStore, rexecStore, rexecDriverBrief, rexecVehicleBrief, rexecOperabilityGate, tenantStatus)
	rexecPostEvent := rexecapp.NewPostExecutionEventUseCase(txManager, rexecStore, rexecStore, rexecStore, rexecDriverBrief, tenantStatus, rexecRoutePub, rexecPickup, rexecOperabilityGate,
		rexecapp.WithTelemetryMetricsNotifier(telMetricsWorker))
	rexecAssume := rexecapp.NewAssumeRouteExecutionUseCase(txManager, rexecStore, rexecStore, rexecDriverBrief, rexecVehicleBrief, tenantStatus)
	rexecGetExecDriver := rexecapp.NewGetRouteExecutionDriverUseCase(rexecStore, rexecDriverBrief)
	rexecGetExecAdmin := rexecapp.NewGetRouteExecutionAdminUseCase(rexecStore)
	rexecListMy := rexecapp.NewListMyRouteExecutionsUseCase(rexecStore, rexecStore, rexecDriverBrief)
	rexecListAdmin := rexecapp.NewListRouteExecutionsAdminUseCase(rexecStore)
	rexecPatch := rexecapp.NewPatchRouteExecutionUseCase(rexecStore, rexecDriverBrief)
	rexecGetOpView := rexecapp.NewGetDriverRouteOperationalViewUseCase(rexecGetExecDriver, routeRepo, pickupRepo, passengerRepo, rexecStore)
	var pushDispatcher notifapp.PushDispatcher = notifinfra.NoOpPushDispatcher{}
	if sa := strings.TrimSpace(os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON")); sa != "" {
		driverLookup := &rexecinfra.DriverUserLookupAdapter{Reader: rexecDriverBrief}
		if d, err := notifinfra.NewFCMPushDispatcherFromCredentials(ctx, sa, deviceRepo, driverLookup); err != nil {
			slog.Warn("FCM push dispatcher not initialized", "path", sa, "err", err)
		} else {
			pushDispatcher = d
		}
	}
	var rexecHOpts []rexechandler.HandlerOption
	rexecHOpts = append(rexecHOpts, rexechandler.WithPushDispatcher(pushDispatcher))
	rexecH := rexechandler.New(
		rexecDriverBrief,
		rexecGetActiveJourney,
		rexecStartJourney,
		rexecEndJourney,
		rexecCreateExec,
		rexecPostEvent,
		rexecAssume,
		rexecGetExecDriver,
		rexecGetExecAdmin,
		rexecListMy,
		rexecListAdmin,
		rexecPatch,
		rexecGetOpView,
		rexecHOpts...,
	)

	telTrail := telemetryinfra.NewPostgresTelemetryTrailStore(pool)
	partitionMgr := telemetryinfra.NewPartitionManager(pool, cfg.TelemetryRetentionMonths)
	partitionMgr.StartBackground(ctx)

	telOp := telemetryinfra.NewOperationalContextAdapter(rexecStore, rexecStore)
	telTrailGap := telemetryinfra.NewPostgresTrailGapReader(pool)
	telUC := telemetryapp.NewIngestBatchUseCase(
		telOp, telOp, telLive, telTrail, telTrailGap, int64(cfg.TelemetryMinPointIntervalMs),
	)
	telH := telemetryhandler.New(telUC, telemetryinfra.NewDriverProfileAdapter(rexecDriverBrief))

	monitoringReader := monitoringinfra.NewPostgresLiveReader(pool)
	monitoringSnapUC := monitoringapp.NewGetLiveSnapshotUseCase(
		monitoringReader,
		positionCache,
		time.Duration(cfg.MonitoringStaleGPSSeconds)*time.Second,
		nil,
	)
	monitoringBoardUC := monitoringapp.NewGetExecutionBoardUseCase(monitoringReader)
	monitoringH := monitoringhandler.New(
		monitoringSnapUC,
		monitoringBoardUC,
		time.Duration(cfg.MonitoringStreamIntervalSec)*time.Second,
	)

	costRepo := costinfra.NewRepository(pool)
	costFuelAlertRepo := costinfra.NewFuelAlertRepository(pool)
	costFuelDetector := costapp.NewFuelEfficiencyDetector(costRepo, costFuelAlertRepo)
	costVehicleResolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	costDriverFuelUC := costapp.NewCreateDriverFuelLogUseCase(costRepo, costVehicleResolver, auditSvc, costFuelDetector)
	costWebFuelUC := costapp.NewCreateWebFuelSupplyUseCase(costRepo, auditSvc, costFuelDetector)
	costListFuelAlertsUC := costapp.NewListFuelAlertsUseCase(costFuelAlertRepo)
	costReviewFuelAlertUC := costapp.NewReviewFuelAlertUseCase(costFuelAlertRepo)
	costH := costhandler.New(
		rexecDriverBrief,
		costDriverFuelUC,
		costWebFuelUC,
		costListFuelAlertsUC,
		costReviewFuelAlertUC,
		permCache,
	)

	occRepo := occinfra.NewRepository(pool)
	occH := occhandler.New(
		occapp.NewCreateOccurrenceUseCase(occRepo),
		occapp.NewUpdateOccurrenceUseCase(occRepo),
		occapp.NewChangeStatusUseCase(occRepo),
		occapp.NewReadOccurrenceUseCase(occRepo),
		occapp.NewEvidenceUseCase(occRepo),
		occapp.NewCloseOccurrenceUseCase(occRepo),
		permCache,
	)

	dashRepo := dashinfra.NewPostgresDashboardRepository(pool)
	dashboardH := dashhandler.New(
		dashapp.NewGetRecommendationsSnapshotUseCase(dashRepo),
		dashapp.NewGetCnhAlertsUseCase(dashRepo),
		dashapp.NewGetFuelEfficiencyUseCase(dashRepo),
	)

	simRepo := siminfra.NewSimulationRepository(pool)
	simRouteReader := siminfra.NewRouteReader(pool)
	simPassengerReader := siminfra.NewPassengerReader(pool)
	simVehicleReader := siminfra.NewVehicleReader(pool)
	simBaselineReader := siminfra.NewFinancialBaselineReader(pool)
	simStaleDetector := siminfra.NewStaleDataDetector(pool)
	simRouting := siminfra.NewRoutingEngineAdapter(routingEngine)
	simPDFRenderer := siminfra.NewProposalPDFRenderer()
	simObjectStorage := siminfra.NewMemoryObjectStorage()
	simGenerateUC := simapp.NewGenerateSimulationUseCase(simRepo, simRouteReader, simPassengerReader, simBaselineReader, simRouting)
	simGenRunner := simapp.NewInProcessGenerationRunner(simGenerateUC)
	simJobPublisher := siminfra.NewJobPublisherAdapter(simGenRunner)
	simCreateUC := simapp.NewCreateSimulationUseCase(simRepo, simRouteReader, simPassengerReader, simVehicleReader, simJobPublisher, auditSvc)
	simGetUC := simapp.NewGetSimulationUseCase(simRepo, simStaleDetector)
	simListUC := simapp.NewListSimulationsUseCase(simRepo)
	simPatchUC := simapp.NewPatchSimulationUseCase(simRepo, auditSvc)
	simPDFUC := simapp.NewGenerateProposalPDFUseCase(simRepo, simPDFRenderer, simObjectStorage)
	simPushAdapter := siminfra.NewPushDispatcherAdapter(pool, pushDispatcher)
	simImplementUC := simapp.NewImplementDueSimulationsUseCase(simRepo, siminfra.ProductionApplierStub{}, simPushAdapter, auditSvc)
	simImplementTicker := simapp.NewImplementationTicker(simImplementUC, 24*time.Hour)
	simImplementTicker.Start(workerCtx)
	simulationH := simhandler.New(simCreateUC, simGetUC, simListUC, simPatchUC, simPDFUC, simImplementUC, permCache)

	recRepo := recinfra.NewInsightRepository(pool)
	recClock := recinfra.NewClock()
	recGenUC := recapp.NewGenerateInsightsUseCase(
		nil,
		recinfra.NewOccupancyReader(pool),
		recinfra.NewRouteReader(pool),
		recRepo,
		recinfra.NewTenantLister(pool),
		recdomain.DefaultThresholds(),
		recClock,
	)
	recGenTicker := recapp.NewGenerationTicker(recGenUC, 24*time.Hour)
	recGenTicker.Start(workerCtx)
	recommendationH := rechandler.New(
		recapp.NewListInsightsUseCase(recRepo),
		recapp.NewGetInsightUseCase(recRepo),
		recapp.NewDismissInsightUseCase(recRepo),
		recapp.NewSnoozeInsightUseCase(recRepo, recClock),
		recapp.NewUpsertTypeRouteSnoozeUseCase(recRepo, recClock),
		recGenUC,
		permCache,
	)

	driverMeAPI := chi.NewRouter()
	driverMeAPI.Mount("/", rexecH.DriverMeRoutes())
	costH.AttachDriverRoutes(driverMeAPI)
	telH.AttachTo(driverMeAPI)

	driverH := driverhandler.New(
		driverapp.NewCreateDriverUseCase(driverRepo, userRepo, credRepo),
		driverapp.NewGetDriverUseCase(driverRepo),
		driverapp.NewListDriversUseCase(driverRepo),
		driverapp.NewUpdateDriverUseCase(driverRepo),
		driverapp.NewPatchDriverStatusUseCase(driverRepo),
		driverapp.NewResetDriverPasswordUseCase(driverRepo, adminDriverResetUC),
		driverapp.NewRegeneratePersonalCodeUseCase(driverRepo, credRepo),
		nil, nil, nil, nil,
		permCache,
	)

	// ─── Router ──────────────────────────────────────────────────────────
	r := chi.NewRouter()
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	r.Use(platformmw.CorrelationID())
	r.Use(platformmw.OTelHTTP())
	r.Use(platformmw.RequestLogger(logger))
	r.Use(chimiddleware.Recoverer)
	r.Use(platformmw.SecurityHeaders())
	r.Use(platformmw.CORS(cfg.AllowedOrigins))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	r.Handle("/metrics", promhttp.Handler())

	// Public auth routes — rate-limited per IP (docs/10-seguranca.md §5.1).
	authRateCfg := platformmw.IPRateLimitConfig{RatePerMinute: 5, Burst: 5}
	if cfg.IsDevelopment() {
		// Development: smoke PowerShell + Playwright + integration tests hit /auth/office/login many times from one IP.
		authRateCfg = platformmw.IPRateLimitConfig{RatePerMinute: 600, Burst: 200}
	}
	loginLimiter := platformmw.NewIPRateLimiter(authRateCfg).Handler()
	officeLoginLimiter := platformmw.NewIPRateLimiter(authRateCfg).Handler()
	activateLimiter := platformmw.NewIPRateLimiter(authRateCfg).Handler()
	refreshLimiter := platformmw.NewIPRateLimiter(authRateCfg).Handler()

	r.With(loginLimiter).Post("/api/v1/auth/driver/login", authHandler.HandleDriverLogin())
	r.With(officeLoginLimiter).Post("/api/v1/auth/office/login", authHandler.HandleOfficeLogin())
	r.With(activateLimiter).Post("/api/v1/auth/passenger/activate", authHandler.HandlePassengerActivate())
	r.With(refreshLimiter).Post("/api/v1/auth/token/refresh", authHandler.HandleRefreshToken())

	clientLogsRate := platformmw.IPRateLimitConfig{RatePerMinute: 60, Burst: 30}
	if cfg.IsDevelopment() {
		clientLogsRate = platformmw.IPRateLimitConfig{RatePerMinute: 600, Burst: 200}
	}
	clientLogsH := clientlogs.New(logger)
	r.With(platformmw.NewIPRateLimiter(clientLogsRate).Handler()).Post("/api/v1/client-logs", clientLogsH.Post)

	// Authenticated routes
	r.Group(func(r chi.Router) {
		r.Use(jwtMW)

		// Auth
		r.Post("/api/v1/auth/driver/change-password", authHandler.HandleDriverChangePassword())
		r.Post("/api/v1/auth/office/change-password", authHandler.HandleOfficeChangePassword())
		r.Post("/api/v1/auth/logout", authHandler.HandleLogout())
		r.Put("/api/v1/drivers/me/device-tokens", authHandler.HandleUpsertDriverDeviceToken())
		r.Put("/api/v1/passengers/me/device-tokens", authHandler.HandleUpsertPassengerDeviceToken())

		// Admin: driver reset password (requires driver.manage)
		r.With(platformmw.RequirePermission("driver.manage", permCache)).
			Post("/api/v1/admin/drivers/{id}/reset-password", authHandler.HandleAdminDriverResetPassword())

		usersAPI := chi.NewRouter()
		usersAPI.Use(platformmw.PlatformActiveTenantFromHeader)
		usersAPI.With(platformmw.RequirePermission("user.read", permCache)).Get("/", officeUsersH.HandleList())
		usersAPI.With(platformmw.RequirePermission("user.create", permCache)).Post("/", authHandler.HandleCreateUser())
		usersAPI.With(platformmw.RequirePermission("user.read", permCache)).Get("/{userId}", officeUsersH.HandleGet())
		usersAPI.With(platformmw.RequirePermission("user.update", permCache)).Put("/{userId}", officeUsersH.HandleUpdate())
		usersAPI.With(platformmw.RequirePermission("user.update", permCache)).Patch("/{userId}/status", officeUsersH.HandlePatchStatus())
		usersAPI.With(platformmw.RequirePermission("user.update", permCache)).Post("/{userId}/roles", officeUsersH.HandleAssignRole())
		usersAPI.With(platformmw.RequirePermission("user.update", permCache)).Delete("/{userId}/roles/{roleName}", officeUsersH.HandleRemoveRole())
		r.Mount("/api/v1/users", usersAPI)

		r.With(platformmw.PlatformActiveTenantFromHeader, platformmw.RequirePermission("user.read", permCache)).
			Get("/api/v1/roles", officeUsersH.HandleListRoles())

		pTenantRead := platformmw.RequirePermission("tenant.read", permCache)
		r.With(pTenantRead).Get("/api/v1/meta/brazil-timezones", tenantH.BrazilTimezones())
		r.With(pTenantRead).Get("/api/v1/ibge/municipios", tenantH.ListIbgeMunicipios())

		// Tenants — per-verb RBAC is applied inside tenantH.Routes() (RN-01.1).
		r.Mount("/api/v1/tenants", tenantH.Routes())

		// Clients — tenant scope only (platform_* must not access tenant business data).
		r.With(platformmw.RequireTenantScope, platformmw.RequirePermission("client.read", permCache)).
			Mount("/api/v1/clients", clientH.Routes())

		// Vehicles (module 05) — tenant scope only
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/vehicles", vehicleH.Routes())

		// Drivers (module 06)
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/drivers", driverH.Routes())

		// Routes (module 08) + pickup points (module 07)
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/routes", routesAPI)

		routeGenAPI := chi.NewRouter()
		routeGenAPI.Mount("/", routeH.ExecutionRoutes())
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/route-generation-executions", routeGenAPI)

		// Passengers (module 07)
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/passengers", passengerH.PassengerRoutes())
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/pickup-points", passengerH.PickupPointSnapRoutes())
		r.With(platformmw.RequireTenantScope, platformmw.RequirePermission("import.execute", permCache)).
			Mount("/api/v1/imports", dataimportH.Routes())

		// Route execution — driver journey + executions (module 09) + telemetry ingest (module 11)
		r.With(platformmw.RequireTenantScope, platformmw.RequireAnyRole("driver")).
			Mount("/api/v1/drivers/me", driverMeAPI)
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/route-executions", rexecH.AdminRouteExecutionRoutes())

		r.With(platformmw.RequireTenantScope, platformmw.RequirePermission("monitoring.read", permCache)).
			Mount("/api/v1/monitoring", monitoringH.Routes())

		r.With(platformmw.RequireTenantScope).Mount("/api/v1/cost", costH.Routes())
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/occurrences", occH.Routes())

		r.With(platformmw.RequireTenantScope, platformmw.RequirePermission("dashboard.read", permCache)).
			Mount("/api/v1/dashboard", dashboardH.Routes())

		simulationsAPI := chi.NewRouter()
		simulationsAPI.Mount("/", simulationH.Routes())
		internalSimulationsAPI := chi.NewRouter()
		internalSimulationsAPI.Mount("/", simulationH.InternalRoutes())
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/simulations", simulationsAPI)
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/internal/simulations", internalSimulationsAPI)

		recommendationsAPI := chi.NewRouter()
		recommendationsAPI.Mount("/", recommendationH.Routes())
		internalRecommendationsAPI := chi.NewRouter()
		internalRecommendationsAPI.Mount("/", recommendationH.InternalRoutes())
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/recommendations", recommendationsAPI)
		r.With(platformmw.RequireTenantScope).Mount("/api/v1/internal/recommendations", internalRecommendationsAPI)

		// Audit trail (module 20) — not behind RequireTenantScope (platform roles read globally).
		r.With(platformmw.RequirePermission("audit.read", permCache)).Get("/api/v1/audit-logs", auditH.List)
		r.With(platformmw.RequirePermission("audit.read", permCache)).Get("/api/v1/audit-logs/{auditLogId}", auditH.Get)
		r.With(platformmw.RequirePermission("audit.export", permCache)).Post("/api/v1/audit-log-exports", auditH.Export)
	})

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		observability.LogEvent(ctx, logger, slog.LevelInfo, "platform", observability.EventServerStarted, "server starting", slog.String("port", cfg.Port))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	<-quit
	observability.LogEvent(ctx, logger, slog.LevelInfo, "platform", observability.EventServerStopped, "shutting down server")
	workerCancel()

	shutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutCtx); err != nil {
		slog.Error("forced shutdown", "err", err)
	}
	observability.LogEvent(ctx, logger, slog.LevelInfo, "platform", observability.EventServerStopped, "server stopped")
}
