package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	driverdomain "github.com/FlavioVilaca/tracking/internal/driver/domain"
	driverinfra "github.com/FlavioVilaca/tracking/internal/driver/infrastructure"
	routedomain "github.com/FlavioVilaca/tracking/internal/route/domain"
	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	vehicleinfra "github.com/FlavioVilaca/tracking/internal/vehicle/infrastructure"
)

type tenantTzReader struct{ pool *pgxpool.Pool }

// NewTenantTimezoneReader loads tenants.timezone.
func NewTenantTimezoneReader(pool *pgxpool.Pool) rexecd.TenantTimezoneReader {
	return &tenantTzReader{pool: pool}
}

func (t *tenantTzReader) GetTenantTimezone(ctx context.Context, tenantID uuid.UUID) (string, error) {
	row := dbExec(ctx, t.pool).QueryRow(ctx, `SELECT timezone FROM tenants WHERE id=$1`, tenantID)
	var tz string
	if err := row.Scan(&tz); err != nil {
		return "", err
	}
	return tz, nil
}

type driverBriefReader struct {
	inner *driverinfra.RepositoryPostgres
}

// NewDriverBriefReader wraps the driver repository into module 09's narrow port.
func NewDriverBriefReader(inner *driverinfra.RepositoryPostgres) rexecd.DriverReader {
	return &driverBriefReader{inner: inner}
}

func (d *driverBriefReader) GetByID(ctx context.Context, tenantID, driverID uuid.UUID) (*rexecd.DriverBrief, error) {
	drv, err := d.inner.GetByID(ctx, tenantID, driverID)
	return mapDriverBrief(drv, err)
}

func (d *driverBriefReader) GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*rexecd.DriverBrief, error) {
	drv, err := d.inner.GetByUserID(ctx, tenantID, userID)
	return mapDriverBrief(drv, err)
}

func mapDriverBrief(drv *driverdomain.Driver, err error) (*rexecd.DriverBrief, error) {
	if err != nil {
		return nil, err
	}
	if drv == nil {
		return nil, pgx.ErrNoRows
	}
	return &rexecd.DriverBrief{
		ID:      drv.ID,
		UserID:  drv.UserID,
		Status:  string(drv.Status),
		BaseLat: drv.BaseLat,
		BaseLng: drv.BaseLng,
	}, nil
}

type vehicleBriefReader struct {
	inner *vehicleinfra.RepositoryPostgres
}

// NewVehicleBriefReader wraps the vehicle repository.
func NewVehicleBriefReader(inner *vehicleinfra.RepositoryPostgres) rexecd.VehicleReader {
	return &vehicleBriefReader{inner: inner}
}

func (v *vehicleBriefReader) GetByID(ctx context.Context, tenantID, vehicleID uuid.UUID) (*rexecd.VehicleBrief, error) {
	veh, err := v.inner.GetByID(ctx, tenantID, vehicleID)
	if err != nil {
		return nil, err
	}
	if veh == nil {
		return nil, pgx.ErrNoRows
	}
	return &rexecd.VehicleBrief{ID: veh.ID, Status: string(veh.Status)}, nil
}

type passengerPickupReader struct {
	pool *pgxpool.Pool
}

// NewPassengerPickupReader validates passenger pickup membership for events.
func NewPassengerPickupReader(pool *pgxpool.Pool) rexecd.PassengerPickupReader {
	return &passengerPickupReader{pool: pool}
}

func (p *passengerPickupReader) GetPassengerRouteID(ctx context.Context, tenantID, passengerID uuid.UUID) (uuid.UUID, error) {
	const q = `
		SELECT pp.route_id FROM passengers pas
		JOIN pickup_points pp ON pp.id = pas.pickup_point_id AND pp.tenant_id = pas.tenant_id
		WHERE pas.tenant_id=$1 AND pas.id=$2`
	var rid uuid.UUID
	err := dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, passengerID).Scan(&rid)
	return rid, err
}

func (p *passengerPickupReader) PickupBelongsToRoute(ctx context.Context, tenantID, pickupPointID, routeID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM pickup_points WHERE tenant_id=$1 AND id=$2 AND route_id=$3)`
	var ok bool
	err := dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, pickupPointID, routeID).Scan(&ok)
	return ok, err
}

type routeOperabilityGate struct {
	routes *routeinfra.RepositoryPostgres
	client *routeinfra.ClientReaderPostgres
	start  *rexecapp.StartRouteExecutionUseCase
}

// NewRouteOperabilityGate wires module 08 route aggregates with precondition checks for execution starts.
func NewRouteOperabilityGate(
	routes *routeinfra.RepositoryPostgres,
	client *routeinfra.ClientReaderPostgres,
	start *rexecapp.StartRouteExecutionUseCase,
) rexecd.RouteOperabilityGate {
	return &routeOperabilityGate{routes: routes, client: client, start: start}
}

func (g *routeOperabilityGate) AssertOperableForExecutionStart(ctx context.Context, tenantID, routeID uuid.UUID) error {
	rt, err := g.routes.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return err
	}
	_, clientStatus, err := g.client.GetSlugAndStatus(ctx, tenantID, rt.ClientID)
	if err != nil {
		return err
	}
	return g.start.Execute(routeOperabilityInput(rt, clientStatus))
}

func routeOperabilityInput(rt *routedomain.Route, clientStatus string) rexecapp.RouteOperabilityInput {
	if rt == nil {
		return rexecapp.RouteOperabilityInput{}
	}
	return rexecapp.RouteOperabilityInput{
		Exists:            true,
		ApprovalStatus:    string(rt.ApprovalStatus),
		Status:            string(rt.Status),
		OperationalStatus: string(rt.OperationalStatus),
		ClientStatus:      clientStatus,
	}
}

type routePublishedReader struct {
	routes *routeinfra.RepositoryPostgres
}

// NewRoutePublishedSnapshotReader reads routes.published_version for route_start stamping.
func NewRoutePublishedSnapshotReader(routes *routeinfra.RepositoryPostgres) rexecd.RoutePublishedSnapshotReader {
	return &routePublishedReader{routes: routes}
}

func (r *routePublishedReader) GetPublishedVersion(ctx context.Context, tenantID, routeID uuid.UUID) (int, error) {
	rt, err := r.routes.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return 0, err
	}
	if rt == nil {
		return 0, pgx.ErrNoRows
	}
	return rt.PublishedVersion, nil
}
