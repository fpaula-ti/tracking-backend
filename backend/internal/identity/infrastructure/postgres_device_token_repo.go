package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

type DeviceTokenRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewDeviceTokenRepository(db *pgxpool.Pool) *DeviceTokenRepositoryPostgres {
	return &DeviceTokenRepositoryPostgres{db: db}
}

func (r *DeviceTokenRepositoryPostgres) UpsertDriverToken(ctx context.Context, dt *domain.DeviceToken) error {
	const q = `
		INSERT INTO driver_device_tokens (id, user_id, tenant_id, fcm_token, platform, app_version)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, fcm_token) DO UPDATE
		SET platform = EXCLUDED.platform, app_version = EXCLUDED.app_version, updated_at = now()`

	_, err := r.db.Exec(ctx, q,
		uuid.New(), dt.UserID, dt.TenantID, dt.FCMToken, string(dt.Platform), nullableStr(dt.AppVersion),
	)
	return err
}

func (r *DeviceTokenRepositoryPostgres) UpsertPassengerToken(ctx context.Context, dt *domain.DeviceToken) error {
	const q = `
		INSERT INTO passenger_device_tokens (id, user_id, tenant_id, fcm_token, platform, app_version)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id) DO UPDATE
		SET fcm_token = EXCLUDED.fcm_token, platform = EXCLUDED.platform,
		    app_version = EXCLUDED.app_version, updated_at = now()`

	_, err := r.db.Exec(ctx, q,
		uuid.New(), dt.UserID, dt.TenantID, dt.FCMToken, string(dt.Platform), nullableStr(dt.AppVersion),
	)
	return err
}

func (r *DeviceTokenRepositoryPostgres) ListDriverFCMTokensByUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error) {
	const q = `
		SELECT DISTINCT fcm_token
		FROM driver_device_tokens
		WHERE tenant_id = $1 AND user_id = $2 AND length(trim(fcm_token)) > 0`
	rows, err := r.db.Query(ctx, q, tenantID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var tok string
		if err := rows.Scan(&tok); err != nil {
			return nil, err
		}
		out = append(out, tok)
	}
	return out, rows.Err()
}

func (r *DeviceTokenRepositoryPostgres) ListPassengerFCMTokensByUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error) {
	const q = `
		SELECT fcm_token
		FROM passenger_device_tokens
		WHERE tenant_id = $1 AND user_id = $2 AND length(trim(fcm_token)) > 0
		LIMIT 1`
	var tok string
	err := r.db.QueryRow(ctx, q, tenantID, userID).Scan(&tok)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return []string{tok}, nil
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
