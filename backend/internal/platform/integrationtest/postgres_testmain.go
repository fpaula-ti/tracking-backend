//go:build integration

package integrationtest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const (
	defaultPingAttempts          = 30
	maxParallelPostGISContainers = 3
	postgresSlotWait             = 5 * time.Minute
	postgresSlotStaleAfter       = 15 * time.Minute
)

// limitedContainer releases the cross-process PostGIS slot when callers end
// the test container. Embedding keeps the Testcontainers interface intact.
type limitedContainer struct {
	testcontainers.Container
	releaseOnce sync.Once
	release     func()
}

func (c *limitedContainer) Terminate(ctx context.Context, opts ...testcontainers.TerminateOption) error {
	err := c.Container.Terminate(ctx, opts...)
	c.releaseOnce.Do(c.release)
	return err
}

// StartPostgresContainer boots the same PostgreSQL/PostGIS family required by
// the single migration baseline and returns a connected pool.
func StartPostgresContainer(ctx context.Context) (*pgxpool.Pool, testcontainers.Container, error) {
	release, err := acquirePostgresSlot(ctx)
	if err != nil {
		return nil, nil, err
	}
	pgContainer, err := postgres.Run(ctx,
		"postgis/postgis:16-3.5",
		postgres.WithDatabase("tracking_test"),
		postgres.WithUsername("tracking"),
		postgres.WithPassword("tracking"),
	)
	if err != nil {
		release()
		return nil, nil, err
	}
	container := &limitedContainer{Container: pgContainer, release: release}

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		release()
		return nil, nil, err
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		release()
		return nil, nil, err
	}

	if err := PingWithRetry(ctx, pool, defaultPingAttempts); err != nil {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
		release()
		return nil, nil, err
	}

	return pool, container, nil
}

func acquirePostgresSlot(ctx context.Context) (func(), error) {
	dir := filepath.Join(os.TempDir(), "tracking-postgis-integration-slots")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create PostGIS slot directory: %w", err)
	}
	deadline := time.Now().Add(postgresSlotWait)
	for {
		for i := 0; i < maxParallelPostGISContainers; i++ {
			path := filepath.Join(dir, fmt.Sprintf("slot-%d.lock", i))
			file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err == nil {
				_, _ = fmt.Fprintf(file, "pid=%d\ncreated_at=%s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339Nano))
				_ = file.Close()
				var once sync.Once
				return func() { once.Do(func() { _ = os.Remove(path) }) }, nil
			}
			if !errors.Is(err, fs.ErrExist) {
				return nil, fmt.Errorf("acquire PostGIS slot %d: %w", i, err)
			}
		}
		removeStalePostgresSlots(dir)
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("wait for PostGIS slot: %w", err)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("wait for PostGIS slot: timed out after %s (limit %d)", postgresSlotWait, maxParallelPostGISContainers)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func removeStalePostgresSlots(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-postgresSlotStaleAfter)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".lock" {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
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
