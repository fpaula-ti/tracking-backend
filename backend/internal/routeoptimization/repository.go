package routeoptimization

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) CreateStudy(ctx context.Context, tenantID, userID uuid.UUID, name, deadline string) (*Study, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("create optimization profile: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var profile Profile
	err = tx.QueryRow(ctx, `INSERT INTO tenant_optimization_profiles (tenant_id)
		VALUES ($1) ON CONFLICT (tenant_id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id
		RETURNING max_walking_meters, stop_service_seconds, max_route_seconds`, tenantID).Scan(&profile.MaxWalkingMeters, &profile.StopServiceSecond, &profile.MaxRouteSeconds)
	if err != nil {
		return nil, fmt.Errorf("snapshot tenant input: %w", err)
	}
	profileJSON, _ := json.Marshal(profile)
	var inputJSON []byte
	err = tx.QueryRow(ctx, `SELECT jsonb_build_object(
		'tenant_id', t.id, 'destination', jsonb_build_array(t.destination_lng, t.destination_lat),
		'passenger_count', (SELECT count(*) FROM passengers p WHERE p.tenant_id=t.id AND p.status='active'),
		'vehicle_count', (SELECT count(*) FROM vehicles v WHERE v.tenant_id=t.id AND v.status='active'))
		FROM tenants t WHERE t.id=$1`, tenantID).Scan(&inputJSON)
	if err != nil {
		return nil, fmt.Errorf("insert optimization study: %w", err)
	}
	study := &Study{ID: uuid.New(), TenantID: tenantID, RequestedBy: userID, Name: name, ArrivalDeadline: deadline, Status: StatusQueued}
	var baselineJSON []byte
	err = tx.QueryRow(ctx, `SELECT jsonb_build_object(
		'vehicle_count', count(*),
		'distance_meters', COALESCE(sum(round(COALESCE(r.estimated_distance_km, 0) * 1000))::bigint, 0),
		'duration_seconds', COALESCE(sum(COALESCE(r.estimated_travel_duration_min, 0) * 60)::bigint, 0)
	) FROM routes r
	WHERE r.tenant_id=$1 AND r.status='published' AND r.operational_status='active'`, tenantID).Scan(&baselineJSON)
	if err != nil {
		return nil, fmt.Errorf("snapshot route baseline metrics: %w", err)
	}
	err = tx.QueryRow(ctx, `INSERT INTO route_optimization_studies (id, tenant_id, requested_by, name, arrival_deadline, profile_snapshot, input_snapshot, baseline_metrics)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::text,$5::time,$6::jsonb,$7::jsonb,$8::jsonb) RETURNING created_at, updated_at`, study.ID, tenantID, userID, name, deadline, string(profileJSON), string(inputJSON), string(baselineJSON)).Scan(&study.CreatedAt, &study.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert optimization study: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO route_optimization_input_snapshots (study_id, entity_type, entity_id, payload) VALUES ($1,'profile',$2,$3::jsonb),($1,'tenant',$2,$4::jsonb)`, study.ID, tenantID, string(profileJSON), string(inputJSON)); err != nil {
		return nil, fmt.Errorf("insert study snapshots: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO route_optimization_input_snapshots (study_id, entity_type, entity_id, payload)
		SELECT $1, 'route', r.id, jsonb_build_object(
			'route_id', r.id, 'code', r.code, 'name', r.name, 'vehicle_id', r.vehicle_id,
			'passenger_count', (SELECT count(*) FROM passengers p WHERE p.tenant_id=r.tenant_id AND p.route_id=r.id AND p.status='active'),
			'distance_meters', round(COALESCE(r.estimated_distance_km, 0) * 1000)::bigint,
			'duration_seconds', COALESCE(r.estimated_travel_duration_min, 0) * 60,
			'encoded_polyline', r.encoded_polyline
		) FROM routes r
		WHERE r.tenant_id=$2 AND r.status='published' AND r.operational_status='active'`, study.ID, tenantID); err != nil {
		return nil, fmt.Errorf("snapshot baseline routes: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO route_optimization_jobs (study_id) VALUES ($1)`, study.ID); err != nil {
		return nil, fmt.Errorf("queue optimization job: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return study, nil
}

func (r *Repository) GetStudy(ctx context.Context, tenantID, id uuid.UUID) (*Study, error) {
	var s Study
	var completed *time.Time
	err := r.pool.QueryRow(ctx, `SELECT id, tenant_id, requested_by, name, arrival_deadline::text, status, created_at, updated_at, completed_at
		FROM route_optimization_studies WHERE tenant_id=$1 AND id=$2`, tenantID, id).Scan(&s.ID, &s.TenantID, &s.RequestedBy, &s.Name, &s.ArrivalDeadline, &s.Status, &s.CreatedAt, &s.UpdatedAt, &completed)
	if err != nil {
		return nil, err
	}
	s.CompletedAt = completed
	return &s, nil
}

func (r *Repository) GetStudyDetail(ctx context.Context, tenantID, id uuid.UUID) (*StudyDetail, error) {
	study, err := r.GetStudy(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	out := &StudyDetail{Study: *study, Baseline: BaselineSummary{Routes: []BaselineRouteSummary{}}, Routes: []ProposedRouteSummary{}, Unassigned: []UnassignedPassenger{}}
	var baselineJSON []byte
	if err := r.pool.QueryRow(ctx, `SELECT baseline_metrics FROM route_optimization_studies WHERE id=$1`, id).Scan(&baselineJSON); err != nil {
		return nil, err
	}
	if len(baselineJSON) > 0 {
		if err := json.Unmarshal(baselineJSON, &out.Baseline.Metrics); err != nil {
			return nil, fmt.Errorf("decode baseline metrics: %w", err)
		}
	}
	baselineRoutes, err := r.pool.Query(ctx, `SELECT
		(payload->>'route_id')::uuid, payload->>'code', payload->>'name', (payload->>'vehicle_id')::uuid,
		COALESCE((payload->>'passenger_count')::int, 0), COALESCE((payload->>'distance_meters')::bigint, 0),
		COALESCE((payload->>'duration_seconds')::bigint, 0), payload->>'encoded_polyline'
		FROM route_optimization_input_snapshots
		WHERE study_id=$1 AND entity_type='route' ORDER BY payload->>'code', entity_id`, id)
	if err != nil {
		return nil, err
	}
	for baselineRoutes.Next() {
		var route BaselineRouteSummary
		if err := baselineRoutes.Scan(&route.RouteID, &route.Code, &route.Name, &route.VehicleID, &route.PassengerCount, &route.DistanceMeters, &route.DurationSeconds, &route.EncodedPolyline); err != nil {
			baselineRoutes.Close()
			return nil, err
		}
		out.Baseline.Routes = append(out.Baseline.Routes, route)
	}
	if err := baselineRoutes.Err(); err != nil {
		baselineRoutes.Close()
		return nil, err
	}
	baselineRoutes.Close()
	var result ResultSummary
	err = r.pool.QueryRow(ctx, `SELECT proposed_vehicle_count, proposed_distance_meters, proposed_duration_seconds FROM route_optimization_results WHERE study_id=$1`, id).Scan(&result.VehicleCount, &result.DistanceMeters, &result.DurationSeconds)
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if err == nil {
		out.Result = &result
	}
	routes, err := r.pool.Query(ctx, `SELECT id,vehicle_id,carrier_id,route_order,passenger_count,distance_meters,duration_seconds,encoded_polyline FROM route_optimization_proposed_routes WHERE study_id=$1 ORDER BY route_order`, id)
	if err != nil {
		return nil, err
	}
	for routes.Next() {
		var route ProposedRouteSummary
		if err := routes.Scan(&route.ID, &route.VehicleID, &route.CarrierID, &route.RouteOrder, &route.PassengerCount, &route.DistanceMeters, &route.DurationSeconds, &route.EncodedPolyline); err != nil {
			routes.Close()
			return nil, err
		}
		out.Routes = append(out.Routes, route)
	}
	if err = routes.Err(); err != nil {
		routes.Close()
		return nil, err
	}
	routes.Close()
	rows, err := r.pool.Query(ctx, `SELECT passenger_id,reason_code,detail FROM route_optimization_unassigned_passengers WHERE study_id=$1 ORDER BY passenger_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item UnassignedPassenger
		if err := rows.Scan(&item.PassengerID, &item.ReasonCode, &item.Detail); err != nil {
			return nil, err
		}
		out.Unassigned = append(out.Unassigned, item)
	}
	return out, rows.Err()
}

func (r *Repository) ListStudies(ctx context.Context, tenantID uuid.UUID, limit int) ([]Study, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := r.pool.Query(ctx, `SELECT id, tenant_id, requested_by, name, arrival_deadline::text, status, created_at, updated_at, completed_at
		FROM route_optimization_studies WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Study
	for rows.Next() {
		var s Study
		if err := rows.Scan(&s.ID, &s.TenantID, &s.RequestedBy, &s.Name, &s.ArrivalDeadline, &s.Status, &s.CreatedAt, &s.UpdatedAt, &s.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) ClaimNext(ctx context.Context, workerID string) (uuid.UUID, error) {
	var studyID uuid.UUID
	err := r.pool.QueryRow(ctx, `WITH expired AS (
		UPDATE route_optimization_jobs SET status='queued', locked_at=NULL, locked_by=NULL, updated_at=now()
		WHERE status='running' AND locked_at < now() - interval '15 minutes'
	), next_job AS (
		SELECT id FROM route_optimization_jobs WHERE status='queued' AND available_at <= now() AND attempts < max_attempts
		ORDER BY available_at, created_at FOR UPDATE SKIP LOCKED LIMIT 1
	)
		UPDATE route_optimization_jobs j SET status='running', attempts=j.attempts+1, locked_at=now(), locked_by=$1, updated_at=now()
		FROM next_job WHERE j.id=next_job.id RETURNING j.study_id`, workerID).Scan(&studyID)
	if err == pgx.ErrNoRows {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	if _, err = r.pool.Exec(ctx, `UPDATE route_optimization_studies SET status='running', updated_at=now() WHERE id=$1`, studyID); err != nil {
		return uuid.Nil, err
	}
	return studyID, nil
}

func (r *Repository) LoadProblem(ctx context.Context, studyID uuid.UUID) (Problem, error) {
	var p Problem
	var deadline time.Time
	err := r.pool.QueryRow(ctx, `SELECT s.id, s.tenant_id, s.arrival_deadline, t.destination_lat::float8, t.destination_lng::float8,
		(tp.profile_snapshot->>'max_walking_meters')::int, (tp.profile_snapshot->>'stop_service_seconds')::int, (tp.profile_snapshot->>'max_route_seconds')::int
		FROM route_optimization_studies s JOIN tenants t ON t.id=s.tenant_id
		JOIN LATERAL (SELECT s.profile_snapshot) tp ON true WHERE s.id=$1`, studyID).Scan(&p.StudyID, &p.TenantID, &deadline, &p.Destination.Lat, &p.Destination.Lng, &p.Profile.MaxWalkingMeters, &p.Profile.StopServiceSecond, &p.Profile.MaxRouteSeconds)
	if err != nil {
		return p, err
	}
	p.DeadlineSeconds = deadline.Hour()*3600 + deadline.Minute()*60 + deadline.Second()
	p.Unassigned = map[uuid.UUID]string{}
	rows, err := r.pool.Query(ctx, `SELECT v.id, c.id, v.passenger_capacity, c.base_lat::float8, c.base_lng::float8
		FROM vehicles v JOIN carriers c ON c.id=v.carrier_id
		WHERE v.tenant_id=$1 AND c.tenant_id=$1 AND v.status='active' AND c.status='active'`, p.TenantID)
	if err != nil {
		return p, err
	}
	for rows.Next() {
		var v Vehicle
		if err := rows.Scan(&v.ID, &v.CarrierID, &v.Capacity, &v.Start.Lat, &v.Start.Lng); err != nil {
			rows.Close()
			return p, err
		}
		p.Vehicles = append(p.Vehicles, v)
	}
	rows.Close()
	if len(p.Vehicles) == 0 {
		return p, fmt.Errorf("no active vehicles with carrier bases")
	}
	invalid, err := r.pool.Query(ctx, `SELECT id FROM passengers WHERE tenant_id=$1 AND status='active' AND (residential_location IS NULL OR geocode_quality <> 'ok')`, p.TenantID)
	if err != nil {
		return p, err
	}
	for invalid.Next() {
		var id uuid.UUID
		if err := invalid.Scan(&id); err != nil {
			invalid.Close()
			return p, err
		}
		p.Unassigned[id] = "address_unconfirmed"
	}
	invalid.Close()
	rows, err = r.pool.Query(ctx, `WITH clustered AS (
		SELECT p.id, p.residential_location,
		ST_ClusterDBSCAN(ST_Transform(p.residential_location::geometry, 3857), eps := $2, minpoints := 1) OVER () AS cluster_id
		FROM passengers p WHERE p.tenant_id=$1 AND p.status='active' AND p.residential_location IS NOT NULL AND p.geocode_quality='ok'
	), grouped AS (
		SELECT cluster_id, jsonb_agg(id) AS passenger_ids,
		ST_Transform(ST_Centroid(ST_Collect(ST_Transform(residential_location::geometry,3857))),4326) AS center
		FROM clustered GROUP BY cluster_id
	)
	SELECT passenger_ids, ST_Y(center), ST_X(center) FROM grouped ORDER BY cluster_id`, p.TenantID, p.Profile.MaxWalkingMeters)
	if err != nil {
		return p, err
	}
	nextID := 1
	for rows.Next() {
		var raw []byte
		var stop Stop
		if err := rows.Scan(&raw, &stop.Location.Lat, &stop.Location.Lng); err != nil {
			rows.Close()
			return p, err
		}
		if err := json.Unmarshal(raw, &stop.PassengerIDs); err != nil {
			rows.Close()
			return p, err
		}
		stop.ID = nextID
		nextID++
		p.Stops = append(p.Stops, stop)
	}
	return p, rows.Err()
}

func (r *Repository) SaveResult(ctx context.Context, p Problem, result SolverResult) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, `DELETE FROM route_optimization_results WHERE study_id=$1`, p.StudyID); err != nil {
		return err
	}
	var distance, duration int64
	assignedStops := map[int]bool{}
	for _, route := range result.Routes {
		distance += route.DistanceMeters
		duration += route.DurationSeconds
		for _, id := range route.StopIDs {
			assignedStops[id] = true
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO route_optimization_results (study_id, solver_response, proposed_vehicle_count, proposed_distance_meters, proposed_duration_seconds) VALUES ($1::uuid,$2::jsonb,$3::integer,$4::bigint,$5::bigint)`, p.StudyID, string(result.Raw), len(result.Routes), distance, duration); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM route_optimization_unassigned_passengers WHERE study_id=$1`, p.StudyID); err != nil {
		return err
	}
	for passenger, reason := range p.Unassigned {
		if _, err = tx.Exec(ctx, `INSERT INTO route_optimization_unassigned_passengers(study_id,passenger_id,reason_code) VALUES($1,$2,$3)`, p.StudyID, passenger, reason); err != nil {
			return err
		}
	}
	stopByID := map[int]Stop{}
	for _, stop := range p.Stops {
		stopByID[stop.ID] = stop
	}
	for stopID, reason := range result.UnassignedStops {
		for _, passenger := range stopByID[stopID].PassengerIDs {
			if _, err = tx.Exec(ctx, `INSERT INTO route_optimization_unassigned_passengers(study_id,passenger_id,reason_code) VALUES($1,$2,$3) ON CONFLICT(study_id,passenger_id) DO NOTHING`, p.StudyID, passenger, reason); err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM route_optimization_proposed_routes WHERE study_id=$1`, p.StudyID); err != nil {
		return err
	}
	for i, route := range result.Routes {
		var routeID uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO route_optimization_proposed_routes(study_id,vehicle_id,carrier_id,route_order,distance_meters,duration_seconds,passenger_count,encoded_polyline) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, p.StudyID, route.VehicleID, route.CarrierID, i+1, route.DistanceMeters, route.DurationSeconds, countPassengers(route.StopIDs, stopByID), route.EncodedPolyline).Scan(&routeID)
		if err != nil {
			return err
		}
		for sequence, stopID := range route.StopIDs {
			stop := stopByID[stopID]
			var proposedStopID uuid.UUID
			err = tx.QueryRow(ctx, `INSERT INTO route_optimization_proposed_stops(proposed_route_id,sequence_order,lat,lng,passenger_count) VALUES($1,$2,$3,$4,$5) RETURNING id`, routeID, sequence+1, stop.Location.Lat, stop.Location.Lng, len(stop.PassengerIDs)).Scan(&proposedStopID)
			if err != nil {
				return err
			}
			for _, passenger := range stop.PassengerIDs {
				if _, err = tx.Exec(ctx, `INSERT INTO route_optimization_stop_passengers(proposed_stop_id,passenger_id) VALUES($1,$2)`, proposedStopID, passenger); err != nil {
					return err
				}
			}
		}
	}
	status := StatusCompleted
	if len(p.Unassigned) > 0 || len(result.UnassignedStops) > 0 {
		status = StatusPartial
	}
	if _, err = tx.Exec(ctx, `UPDATE route_optimization_studies SET status=$2,result_metrics=jsonb_build_object('vehicle_count',$3::integer,'distance_meters',$4::bigint,'duration_seconds',$5::bigint),completed_at=now(),updated_at=now(),solver_version='vroom' WHERE id=$1::uuid`, p.StudyID, status, len(result.Routes), distance, duration); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE route_optimization_jobs SET status=$2,locked_at=NULL,locked_by=NULL,updated_at=now() WHERE study_id=$1`, p.StudyID, status)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func countPassengers(stopIDs []int, stops map[int]Stop) int {
	total := 0
	for _, id := range stopIDs {
		total += len(stops[id].PassengerIDs)
	}
	return total
}

func (r *Repository) MarkFailed(ctx context.Context, studyID uuid.UUID, cause error) error {
	_, err := r.pool.Exec(ctx, `UPDATE route_optimization_jobs SET status=CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'queued' END, last_error=$2, available_at=now()+interval '30 seconds', locked_at=NULL,locked_by=NULL,updated_at=now() WHERE study_id=$1`, studyID, cause.Error())
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `UPDATE route_optimization_studies SET status='failed',updated_at=now() WHERE id=$1 AND (SELECT status FROM route_optimization_jobs WHERE study_id=$1)='failed'`, studyID)
	return err
}

// Approve materializes a complete immutable result as draft routes. Drafts are
// deliberately inactive and still pass through the existing route publication gate.
func (r *Repository) Approve(ctx context.Context, tenantID, studyID, approvedBy uuid.UUID) ([]uuid.UUID, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status Status
	if err = tx.QueryRow(ctx, `SELECT status FROM route_optimization_studies WHERE id=$1 AND tenant_id=$2 FOR UPDATE`, studyID, tenantID).Scan(&status); err != nil {
		return nil, err
	}
	if status != StatusCompleted {
		return nil, fmt.Errorf("only complete route optimization studies can be approved")
	}
	var unassigned int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM route_optimization_unassigned_passengers WHERE study_id=$1`, studyID).Scan(&unassigned); err != nil {
		return nil, err
	}
	if unassigned > 0 {
		return nil, fmt.Errorf("partial route optimization studies cannot be approved")
	}
	rows, err := tx.Query(ctx, `SELECT id, vehicle_id, carrier_id, route_order, encoded_polyline, distance_meters, duration_seconds
		FROM route_optimization_proposed_routes WHERE study_id=$1 ORDER BY route_order`, studyID)
	if err != nil {
		return nil, err
	}
	type proposedRoute struct {
		id       uuid.UUID
		vehicle  uuid.UUID
		carrier  uuid.UUID
		order    int
		polyline *string
		distance int64
		duration int64
	}
	var proposals []proposedRoute
	for rows.Next() {
		var proposal proposedRoute
		if err = rows.Scan(&proposal.id, &proposal.vehicle, &proposal.carrier, &proposal.order, &proposal.polyline, &proposal.distance, &proposal.duration); err != nil {
			rows.Close()
			return nil, err
		}
		proposals = append(proposals, proposal)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	var created []uuid.UUID
	for _, proposal := range proposals {
		var driverID uuid.UUID
		err = tx.QueryRow(ctx, `SELECT driver_id FROM routes WHERE tenant_id=$1 AND vehicle_id=$2 ORDER BY updated_at DESC LIMIT 1`, tenantID, proposal.vehicle).Scan(&driverID)
		if err == pgx.ErrNoRows {
			err = tx.QueryRow(ctx, `SELECT id FROM drivers WHERE tenant_id=$1 AND status='active' ORDER BY created_at LIMIT 1`, tenantID).Scan(&driverID)
		}
		if err != nil {
			return nil, fmt.Errorf("draft route %d requires an active driver: %w", proposal.order, err)
		}
		var routeID uuid.UUID
		code := fmt.Sprintf("OPT-%s-%02d", studyID.String()[:8], proposal.order)
		internalCode := fmt.Sprintf("OPT-%s-%02d", studyID.String()[:8], proposal.order)
		err = tx.QueryRow(ctx, `INSERT INTO routes (tenant_id,carrier_id,vehicle_id,driver_id,internal_code,code,name,arrival_deadline,status,operational_status,approval_status,encoded_polyline,estimated_distance_km,estimated_travel_duration_min,parameters_snapshot)
			SELECT $1,$2,$3,$4,$5,$6,$7,s.arrival_deadline,'draft','inactive','approved',$8,$9,$10,jsonb_build_object('optimization_study_id',$11::uuid)
			FROM route_optimization_studies s WHERE s.id=$11::uuid RETURNING id`, tenantID, proposal.carrier, proposal.vehicle, driverID, internalCode, code, "Otimização "+strconv.Itoa(proposal.order), proposal.polyline, float64(proposal.distance)/1000, int(proposal.duration/60), studyID).Scan(&routeID)
		if err != nil {
			return nil, err
		}
		stopRows, err := tx.Query(ctx, `SELECT ps.id, ps.sequence_order, ps.lat::float8, ps.lng::float8, ps.passenger_count
			FROM route_optimization_proposed_stops ps WHERE ps.proposed_route_id=$1 ORDER BY ps.sequence_order`, proposal.id)
		if err != nil {
			return nil, err
		}
		type proposedStop struct {
			id             uuid.UUID
			sequence       int
			lat, lng       float64
			passengerCount int
		}
		var stops []proposedStop
		for stopRows.Next() {
			var stop proposedStop
			if err = stopRows.Scan(&stop.id, &stop.sequence, &stop.lat, &stop.lng, &stop.passengerCount); err != nil {
				stopRows.Close()
				return nil, err
			}
			stops = append(stops, stop)
		}
		if err = stopRows.Err(); err != nil {
			stopRows.Close()
			return nil, err
		}
		stopRows.Close()
		for _, stop := range stops {
			var pickupID uuid.UUID
			if err = tx.QueryRow(ctx, `INSERT INTO pickup_points (tenant_id,route_id,sequence_order,reference_name,lat,lng) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, tenantID, routeID, stop.sequence, fmt.Sprintf("Parada otimizada %d", stop.sequence), stop.lat, stop.lng).Scan(&pickupID); err != nil {
				return nil, err
			}
			if _, err = tx.Exec(ctx, `UPDATE passengers SET route_id=$1,pickup_point_id=$2,updated_at=now() WHERE id IN (SELECT passenger_id FROM route_optimization_stop_passengers WHERE proposed_stop_id=$3)`, routeID, pickupID, stop.id); err != nil {
				return nil, err
			}
		}
		created = append(created, routeID)
	}
	if _, err = tx.Exec(ctx, `UPDATE route_optimization_studies SET status='approved', approved_by=$2, approved_at=now(), updated_at=now() WHERE id=$1`, studyID, approvedBy); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return created, nil
}
