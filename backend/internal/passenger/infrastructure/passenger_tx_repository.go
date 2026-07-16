package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// PassengerTxRepositoryPostgres implements domain.PassengerTxRepository against pgx.
type PassengerTxRepositoryPostgres struct {
	db *pgxpool.Pool
}

// NewPassengerTxRepository wires the port adapter.
func NewPassengerTxRepository(db *pgxpool.Pool) *PassengerTxRepositoryPostgres {
	return &PassengerTxRepositoryPostgres{db: db}
}

// CreatePassenger runs users + user_roles + passenger_activations + passengers in one tx (RN-07.8).
func (r *PassengerTxRepositoryPostgres) CreatePassenger(ctx context.Context, in domain.CreatePassengerTxInput) (*domain.CreatePassengerTxResult, error) {
	routeID := in.RouteID
	if in.PickupPointID != nil {
		var routeClient uuid.UUID
		var ppRouteID uuid.UUID
		err := r.db.QueryRow(ctx, `
			SELECT r.client_id, pp.route_id FROM pickup_points pp
			INNER JOIN routes r ON r.id = pp.route_id AND r.tenant_id = pp.tenant_id
			WHERE pp.id = $1 AND pp.tenant_id = $2`,
			*in.PickupPointID, in.TenantID,
		).Scan(&routeClient, &ppRouteID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, &domain.PickupPointNotFoundError{}
			}
			return nil, err
		}
		if routeClient != in.ClientID {
			return nil, &domain.ClientMismatchError{}
		}
		if routeID != nil && *routeID != ppRouteID {
			return nil, &domain.ValidationError{Field: "route_id", Rule: "mismatch", Message: "route_id does not match pickup point route"}
		}
		routeID = &ppRouteID
	} else if routeID != nil {
		var routeClient uuid.UUID
		err := r.db.QueryRow(ctx, `
			SELECT client_id FROM routes WHERE id = $1 AND tenant_id = $2`,
			*routeID, in.TenantID,
		).Scan(&routeClient)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, &domain.ValidationError{Field: "route_id", Rule: "invalid", Message: "route not found for tenant"}
			}
			return nil, err
		}
		if routeClient != in.ClientID {
			return nil, &domain.ClientMismatchError{}
		}
	} else {
		var ok bool
		err := r.db.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM clients WHERE id = $1 AND tenant_id = $2 AND status = 'active')`,
			in.ClientID, in.TenantID,
		).Scan(&ok)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, &domain.ValidationError{Field: "client_id", Rule: "invalid", Message: "client not found or inactive for tenant"}
		}
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	userID := uuid.New()
	passengerID := uuid.New()
	activationID := uuid.New()

	if _, err := tx.Exec(ctx, `
		INSERT INTO users (id, tenant_id, name, email, status)
		VALUES ($1, $2, $3, $4, 'active')`,
		userID, in.TenantID, in.Name, in.Email,
	); err != nil {
		if isUniqueViolation(err) {
			return nil, errors.New("user email conflict")
		}
		return nil, err
	}

	var roleID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM roles WHERE name = 'passenger'`).Scan(&roleID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id, tenant_id) VALUES ($1, $2, $3)`,
		userID, roleID, in.TenantID,
	); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO passenger_activations (id, user_id, tenant_id, activation_code_hash)
		VALUES ($1, $2, $3, $4)`,
		activationID, userID, in.TenantID, in.ActivationCodeHash,
	); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO passengers (
			id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, document,
			residential_street, residential_number, residential_neighborhood,
			residential_city, residential_state, residential_zip,
			residential_lat, residential_lng, geocode_quality, photo_url, status, notes
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,'active',$19
		)`,
		passengerID, in.TenantID, userID, in.ClientID, routeID, in.PickupPointID, in.Name, in.Document,
		in.ResidentialStreet, in.ResidentialNumber, in.ResidentialNeighborhood,
		in.ResidentialCity, in.ResidentialState, in.ResidentialZip,
		in.ResidentialLat, in.ResidentialLng, string(in.GeocodeQuality), in.PhotoURL, in.Notes,
	); err != nil {
		if isUniqueViolation(err) {
			return nil, &domain.DuplicatePassengerDocumentError{}
		}
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &domain.CreatePassengerTxResult{UserID: userID, PassengerID: passengerID}, nil
}

// DeactivatePassengerCascade flips status, revokes tokens, clears pickup, deletes orphan (RN-07.3).
func (r *PassengerTxRepositoryPostgres) DeactivatePassengerCascade(ctx context.Context, tenantID, passengerID uuid.UUID) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var uid uuid.UUID
	var pickupID *uuid.UUID
	var oldRouteID uuid.UUID
	var hadPickup bool
	var st string
	err = tx.QueryRow(ctx, `
		SELECT p.user_id, p.pickup_point_id, COALESCE(p.route_id, pp.route_id), p.status
		FROM passengers p
		LEFT JOIN pickup_points pp ON pp.id = p.pickup_point_id AND pp.tenant_id = p.tenant_id
		WHERE p.tenant_id = $1 AND p.id = $2`,
		tenantID, passengerID,
	).Scan(&uid, &pickupID, &oldRouteID, &st)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.PassengerNotFoundError{}
		}
		return err
	}
	if domain.PassengerStatus(st) == domain.PassengerStatusInactive {
		return tx.Commit(ctx)
	}

	if pickupID != nil {
		hadPickup = true
	}

	if _, err := tx.Exec(ctx, `
		UPDATE passengers SET status = 'inactive', pickup_point_id = NULL, updated_at = now()
		WHERE tenant_id = $1 AND id = $2`, tenantID, passengerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, uid); err != nil {
		return err
	}

	if hadPickup && pickupID != nil {
		var ppRouteID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT route_id FROM pickup_points WHERE tenant_id = $1 AND id = $2`, tenantID, *pickupID).Scan(&ppRouteID); err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		} else if err := DeleteOrphanPickupInTx(ctx, tx, tenantID, *pickupID, ppRouteID); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// RegenerateActivationCode swaps the activation hash and revokes refresh tokens in one tx.
func (r *PassengerTxRepositoryPostgres) RegenerateActivationCode(ctx context.Context, tenantID, userID uuid.UUID, codeHash string) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE passenger_activations SET activation_code_hash = $2 WHERE user_id = $1 AND tenant_id = $3`, userID, codeHash, tenantID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var _ domain.PassengerTxRepository = (*PassengerTxRepositoryPostgres)(nil)
