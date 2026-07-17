package testfixtures

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

var (
	tenantCNPJCounter int64
	tenantSlugCounter int64
	plateCounter      int32
)

// FreshTenantCNPJ returns a unique valid-length CNPJ for parallel integration tests.
func FreshTenantCNPJ() string {
	n := atomic.AddInt64(&tenantCNPJCounter, 1)
	return fmt.Sprintf("77%012d", n)
}

// FreshTenantSlug returns a unique slug for parallel integration tests.
func FreshTenantSlug(prefix string) string {
	n := atomic.AddInt64(&tenantSlugCounter, 1)
	if prefix == "" {
		prefix = "fab"
	}
	if len(prefix) > 20 {
		prefix = prefix[:20]
	}
	return fmt.Sprintf("%s-%d", prefix, n)
}

// FreshClientCNPJ is deprecated: tenants are factories now; kept for test document uniqueness.
func FreshClientCNPJ() string {
	return FreshTenantCNPJ()
}

// FreshPlate returns a unique vehicle plate for parallel integration tests.
func FreshPlate(prefix string) string {
	n := atomic.AddInt32(&plateCounter, 1)
	if len(prefix) > 3 {
		prefix = prefix[:3]
	}
	return fmt.Sprintf("%s%04d", prefix, n%10000)
}

// MigrationPathsRelative returns migration paths relative to internal/routeexecution/* packages.
func MigrationPathsRelative() []string {
	out := make([]string, len(migrationFiles))
	for i, name := range migrationFiles {
		out[i] = "../../../db/migrations/" + name
	}
	return out
}

// ApplyTrackingMigrations applies the standard migration set using paths resolved from this package (any caller depth).
func ApplyTrackingMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	dir := migrationsDirectory()
	for _, name := range migrationFiles {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return nil
}

func migrationsDirectory() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("runtime.Caller failed")
	}
	base := filepath.Dir(file)
	backendRoot := filepath.Clean(filepath.Join(base, "..", "..", ".."))
	return filepath.Join(backendRoot, "db", "migrations")
}

var migrationFiles = []string{
	"0001_init.up.sql",
}

// ApplyModule09RelatedMigrations applies DDL from backend/db/migrations required for M09 tests.
// Resolves paths relative to this package (internal/routeexecution/testfixtures).
func ApplyModule09RelatedMigrations(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	dir := migrationDir(t)
	for _, name := range migrationFiles {
		b, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err, "read migration %s", name)
		_, err = pool.Exec(ctx, string(b))
		require.NoError(t, err, "apply migration %s", name)
	}
}

func migrationDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	base := filepath.Dir(file)
	// testfixtures -> routeexecution -> internal -> backend
	backendRoot := filepath.Clean(filepath.Join(base, "..", "..", ".."))
	return filepath.Join(backendRoot, "db", "migrations")
}

const validCNPJTenant = "11222333000181"

// SeedTenant inserts an active tenant (factory/industry) with slug, factory address and lat/lng.
func SeedTenant(t *testing.T, pool *pgxpool.Pool, name, cnpj string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	slug := FreshTenantSlug(strings.ToLower(name))
	if len(slug) > 60 {
		slug = slug[:60]
	}
	_, err := pool.Exec(context.Background(),
		`INSERT INTO tenants (
			id, name, legal_name, document, email, phone, slug,
			address_street, address_number, address_city, address_state, address_zip,
			lat, lng, status, timezone, ibge_municipio_id
		) VALUES (
			$1, $2, $2, $3, $4, '5511972346639', $5,
			'Rua Fixture', '100', 'São Paulo', 'SP', '01310100',
			-23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308
		)`,
		id, name, cnpj, fmt.Sprintf("%s@test.com", slug), slug,
	)
	require.NoError(t, err)
	_, err = pool.Exec(context.Background(),
		`INSERT INTO tenant_configs (tenant_id) VALUES ($1)`, id)
	require.NoError(t, err)
	return id
}

// SeedClient is deprecated: client collapsed into tenant; returns tenantID unchanged.
func SeedClient(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, _ string) uuid.UUID {
	t.Helper()
	_ = pool
	return tenantID
}

// SeedUser inserts an active office/driver user row.
func SeedUser(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1, $2, $3, $4, 'active')`,
		id, tenantID, "U", fmt.Sprintf("u%s@test.com", id.String()[:8]),
	)
	require.NoError(t, err)
	return id
}

// SeedVehicle inserts a vehicle.
func SeedVehicle(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, plate string, cap int, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status)
		 VALUES ($1,$2,$3,$4,$5)`,
		id, tenantID, plate, cap, status,
	)
	require.NoError(t, err)
	return id
}

// SeedDriver links a drivers row to user_id (unique across DB).
func SeedDriver(t *testing.T, pool *pgxpool.Pool, tenantID, userID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	doc := fmt.Sprintf("%011d", time.Now().UnixNano()%100000000000)
	email := fmt.Sprintf("driver-%s@test.com", id)
	phone := "5511999999999"
	_, err := pool.Exec(context.Background(),
		`INSERT INTO drivers (id, tenant_id, user_id, name, document, email, phone, status) VALUES ($1,$2,$3,'D',$4,$5,$6,$7)`,
		id, tenantID, userID, doc, email, phone, status,
	)
	require.NoError(t, err)
	return id
}

// SeedPublishedRoute inserts a published, operationally active, approved route.
func SeedPublishedRoute(t *testing.T, pool *pgxpool.Pool, tenantID, vehicleID, driverID uuid.UUID) uuid.UUID {
	t.Helper()
	rid := uuid.New()
	ctx := context.Background()
	slug := strings.ReplaceAll(rid.String(), "-", "")
	internalCode := "R-fix-" + slug
	commercialCode := "RT-fix-" + slug
	_, err := pool.Exec(ctx, `
INSERT INTO routes (
  id, tenant_id, vehicle_id, driver_id,
  internal_code, code, name, arrival_deadline,
  status, operational_status, operational_status_changed_at,
  published_version, last_published_at, approval_status
) VALUES (
  $1,$2,$3,$4,$5,$6,
  'Fixture route','08:00:00',
  'published','active', now(),
  1, now(), 'approved'
)`, rid, tenantID, vehicleID, driverID, internalCode, commercialCode)
	require.NoError(t, err)
	return rid
}

// TodayOperationalString returns UTC date formatted as DATE for journey checks (caller aligns TZ in HTTP tests).
func TodayOperationalString() string {
	return time.Now().UTC().Format("2006-01-02")
}
