package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

const pgUniqueViolation = "23505"

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

type rowScanner interface {
	Scan(dest ...any) error
}

// PassengerRepositoryPostgres implements domain.PassengerRepository.
type PassengerRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewPassengerRepository(db *pgxpool.Pool) *PassengerRepositoryPostgres {
	return &PassengerRepositoryPostgres{db: db}
}

const passengerSelectCols = `
		p.id, p.tenant_id, p.user_id, p.client_id, p.pickup_point_id, p.route_id,
		p.name, p.document, p.residential_street, p.residential_number, p.residential_neighborhood,
		p.residential_city, p.residential_state, p.residential_zip,
		p.residential_lat, p.residential_lng, p.geocode_quality, p.photo_url, p.status, p.notes,
		p.created_at, p.updated_at`

func (r *PassengerRepositoryPostgres) Create(ctx context.Context, p *domain.Passenger) error {
	const q = `
		INSERT INTO passengers (
			id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, document,
			residential_street, residential_number, residential_neighborhood,
			residential_city, residential_state, residential_zip,
			residential_lat, residential_lng, geocode_quality, photo_url, status, notes
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20
		) RETURNING created_at, updated_at`
	err := r.db.QueryRow(ctx, q,
		p.ID, p.TenantID, p.UserID, p.ClientID, p.RouteID, p.PickupPointID, p.Name, p.Document,
		p.ResidentialStreet, p.ResidentialNumber, p.ResidentialNeighborhood,
		p.ResidentialCity, p.ResidentialState, p.ResidentialZip,
		p.ResidentialLat, p.ResidentialLng, string(p.GeocodeQuality), p.PhotoURL, string(p.Status), p.Notes,
	).Scan(&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return &domain.DuplicatePassengerDocumentError{}
		}
		return err
	}
	return nil
}

func (r *PassengerRepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Passenger, error) {
	q := `SELECT ` + passengerSelectCols + ` FROM passengers p WHERE p.tenant_id = $1 AND p.id = $2`
	return scanPassengerRow(r.db.QueryRow(ctx, q, tenantID, id))
}

func (r *PassengerRepositoryPostgres) GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*domain.Passenger, error) {
	q := `SELECT ` + passengerSelectCols + ` FROM passengers p WHERE p.tenant_id = $1 AND p.user_id = $2`
	return scanPassengerRow(r.db.QueryRow(ctx, q, tenantID, userID))
}

func scanPassengerRowWithTotal(row rowScanner) (*domain.Passenger, int, error) {
	var p domain.Passenger
	var doc, num, neigh, zip, photo, notes *string
	var rlat, rlng *float64
	var gq, st string
	var routeName, routeCode *string
	var total int
	if err := row.Scan(
		&p.ID, &p.TenantID, &p.UserID, &p.ClientID, &p.PickupPointID, &p.RouteID,
		&p.Name, &doc, &p.ResidentialStreet, &num, &neigh,
		&p.ResidentialCity, &p.ResidentialState, &zip,
		&rlat, &rlng, &gq, &photo, &st, &notes,
		&p.CreatedAt, &p.UpdatedAt,
		&routeName, &routeCode, &total,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, &domain.PassengerNotFoundError{}
		}
		return nil, 0, err
	}
	p.Document = doc
	p.ResidentialNumber = num
	p.ResidentialNeighborhood = neigh
	p.ResidentialZip = zip
	p.ResidentialLat = rlat
	p.ResidentialLng = rlng
	p.GeocodeQuality = domain.GeocodeQuality(gq)
	p.PhotoURL = photo
	p.Status = domain.PassengerStatus(st)
	p.Notes = notes
	p.RouteName = routeName
	p.RouteCode = routeCode
	return &p, total, nil
}

func scanPassengerRow(row rowScanner) (*domain.Passenger, error) {
	var p domain.Passenger
	var doc, num, neigh, zip, photo, notes *string
	var rlat, rlng *float64
	var gq, st string
	if err := row.Scan(
		&p.ID, &p.TenantID, &p.UserID, &p.ClientID, &p.PickupPointID, &p.RouteID,
		&p.Name, &doc, &p.ResidentialStreet, &num, &neigh,
		&p.ResidentialCity, &p.ResidentialState, &zip,
		&rlat, &rlng, &gq, &photo, &st, &notes,
		&p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.PassengerNotFoundError{}
		}
		return nil, err
	}
	p.Document = doc
	p.ResidentialNumber = num
	p.ResidentialNeighborhood = neigh
	p.ResidentialZip = zip
	p.ResidentialLat = rlat
	p.ResidentialLng = rlng
	p.GeocodeQuality = domain.GeocodeQuality(gq)
	p.PhotoURL = photo
	p.Status = domain.PassengerStatus(st)
	p.Notes = notes
	return &p, nil
}

func (r *PassengerRepositoryPostgres) List(ctx context.Context, filter domain.PassengerFilter) ([]domain.Passenger, int, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * limit

	args := []any{filter.TenantID}
	wheres := "p.tenant_id = $1"
	argPos := 2

	if filter.Status != nil {
		wheres += fmt.Sprintf(" AND p.status = $%d", argPos)
		args = append(args, string(*filter.Status))
		argPos++
	}
	if filter.ClientID != nil {
		wheres += fmt.Sprintf(" AND p.client_id = $%d", argPos)
		args = append(args, *filter.ClientID)
		argPos++
	}
	if filter.HasRoute != nil {
		if *filter.HasRoute {
			wheres += " AND p.route_id IS NOT NULL"
		} else {
			wheres += " AND p.route_id IS NULL"
		}
	}
	if filter.HasPickupPoint != nil {
		if *filter.HasPickupPoint {
			wheres += " AND p.pickup_point_id IS NOT NULL"
		} else {
			wheres += " AND p.route_id IS NOT NULL AND p.pickup_point_id IS NULL"
		}
	}
	if filter.RouteID != nil {
		wheres += fmt.Sprintf(" AND p.route_id = $%d", argPos)
		args = append(args, *filter.RouteID)
		argPos++
	}

	q := strings.TrimSpace(filter.Search)
	if q != "" {
		pat := "%" + q + "%"
		dq := domain.DigitsOnly(q)
		wheres += fmt.Sprintf(" AND (p.name ILIKE $%d OR COALESCE(p.document,'') ILIKE $%d", argPos, argPos)
		args = append(args, pat)
		argPos++
		if dq != "" {
			wheres += fmt.Sprintf(" OR regexp_replace(COALESCE(p.document,''), '[^0-9]', '', 'g') ILIKE $%d", argPos)
			args = append(args, "%"+dq+"%")
			argPos++
		}
		wheres += ")"
	}

	listQ := `
		SELECT p.id, p.tenant_id, p.user_id, p.client_id, p.pickup_point_id, p.route_id,
		       p.name, p.document, p.residential_street, p.residential_number, p.residential_neighborhood,
		       p.residential_city, p.residential_state, p.residential_zip,
		       p.residential_lat, p.residential_lng, p.geocode_quality, p.photo_url, p.status, p.notes,
		       p.created_at, p.updated_at,
		       r.name AS route_name, r.code AS route_code,
		       COUNT(*) OVER()::int AS _list_total
		FROM passengers p
		LEFT JOIN routes r ON r.id = p.route_id AND r.tenant_id = p.tenant_id
		WHERE ` + wheres + `
		ORDER BY p.created_at DESC, p.id DESC
		LIMIT $` + fmt.Sprint(argPos) + ` OFFSET $` + fmt.Sprint(argPos+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []domain.Passenger
	var total int
	for rows.Next() {
		p, rowTotal, err := scanPassengerRowWithTotal(rows)
		if err != nil {
			return nil, 0, err
		}
		if len(out) == 0 {
			total = rowTotal
		}
		out = append(out, *p)
	}
	return out, total, rows.Err()
}

func (r *PassengerRepositoryPostgres) Update(ctx context.Context, p *domain.Passenger) error {
	const q = `
		UPDATE passengers SET
			name = $3,
			document = $4,
			residential_street = $5,
			residential_number = $6,
			residential_neighborhood = $7,
			residential_city = $8,
			residential_state = $9,
			residential_zip = $10,
			residential_lat = $11,
			residential_lng = $12,
			geocode_quality = $13,
			photo_url = $14,
			notes = $15,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		p.TenantID, p.ID, p.Name, p.Document,
		p.ResidentialStreet, p.ResidentialNumber, p.ResidentialNeighborhood,
		p.ResidentialCity, p.ResidentialState, p.ResidentialZip,
		p.ResidentialLat, p.ResidentialLng, string(p.GeocodeQuality), p.PhotoURL, p.Notes,
	).Scan(&p.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.PassengerNotFoundError{}
		}
		return err
	}
	return nil
}

func (r *PassengerRepositoryPostgres) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.PassengerStatus) error {
	const q = `UPDATE passengers SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, id, string(status))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.PassengerNotFoundError{}
	}
	return nil
}

func (r *PassengerRepositoryPostgres) UpdatePickupPoint(ctx context.Context, tenantID, passengerID, pickupPointID uuid.UUID) error {
	const q = `UPDATE passengers SET pickup_point_id = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, passengerID, pickupPointID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.PassengerNotFoundError{}
	}
	return nil
}

func (r *PassengerRepositoryPostgres) UpdateRouteAndPickup(ctx context.Context, tenantID, passengerID uuid.UUID, routeID *uuid.UUID, pickupPointID *uuid.UUID) error {
	const q = `UPDATE passengers SET route_id = $3, pickup_point_id = $4, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, passengerID, routeID, pickupPointID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.PassengerNotFoundError{}
	}
	return nil
}

func (r *PassengerRepositoryPostgres) ClearPickupPoint(ctx context.Context, tenantID, passengerID uuid.UUID) error {
	const q = `UPDATE passengers SET pickup_point_id = NULL, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, passengerID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.PassengerNotFoundError{}
	}
	return nil
}

func (r *PassengerRepositoryPostgres) CountActiveAtPickupPoint(ctx context.Context, tenantID, pickupPointID uuid.UUID) (int, error) {
	const q = `SELECT COUNT(*)::int FROM passengers WHERE tenant_id = $1 AND pickup_point_id = $2 AND status = 'active'`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, pickupPointID).Scan(&n)
	return n, err
}

func (r *PassengerRepositoryPostgres) CountActiveOnRoute(ctx context.Context, tenantID, routeID uuid.UUID) (int, error) {
	const q = `SELECT COUNT(*)::int FROM passengers WHERE tenant_id = $1 AND route_id = $2 AND status = 'active'`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, routeID).Scan(&n)
	return n, err
}

func (r *PassengerRepositoryPostgres) CountPassengersLinkedToPickupPoint(ctx context.Context, tenantID, pickupPointID uuid.UUID) (int, error) {
	const q = `SELECT COUNT(*)::int FROM passengers WHERE tenant_id = $1 AND pickup_point_id = $2`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, pickupPointID).Scan(&n)
	return n, err
}

func (r *PassengerRepositoryPostgres) ExistsActivePassengerWithDocumentDigits(ctx context.Context, tenantID uuid.UUID, digits string) (bool, error) {
	if digits == "" {
		return false, nil
	}
	const q = `
		SELECT EXISTS(
			SELECT 1 FROM passengers
			WHERE tenant_id = $1 AND status = 'active'
			  AND regexp_replace(COALESCE(document, ''), '[^0-9]', '', 'g') = $2
		)`
	var ok bool
	err := r.db.QueryRow(ctx, q, tenantID, digits).Scan(&ok)
	return ok, err
}

var _ domain.PassengerRepository = (*PassengerRepositoryPostgres)(nil)
