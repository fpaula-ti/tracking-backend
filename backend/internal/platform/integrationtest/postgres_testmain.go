//go:build integration

package integrationtest

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const defaultPingAttempts = 30

// StartPostgresContainer boots postgres:16-alpine and returns a connected pool.
func StartPostgresContainer(ctx context.Context) (*pgxpool.Pool, testcontainers.Container, error) {
	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("tracking_test"),
		postgres.WithUsername("tracking"),
		postgres.WithPassword("tracking"),
	)
	if err != nil {
		return nil, nil, err
	}

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		return nil, nil, err
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		return nil, nil, err
	}

	if err := PingWithRetry(ctx, pool, defaultPingAttempts); err != nil {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
		return nil, nil, err
	}

	return pool, pgContainer, nil
}

// PingWithRetry waits until the pool accepts connections (Docker Desktop timing).
func PingWithRetry(ctx context.Context, pool *pgxpool.Pool, attempts int) error {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if lastErr = pool.Ping(ctx); lastErr == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("postgres not ready after %d attempts: %w", attempts, lastErr)
}

// ApplyMigrations executes SQL files in order.
func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool, paths []string) error {
	for _, f := range paths {
		sql, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", f, err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("apply migration %s: %w", f, err)
		}
	}
	return nil
}
