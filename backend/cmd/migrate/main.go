package main

import (
	"flag"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

func main() {
	flag.Parse()
	action := flag.Arg(0)
	if action == "" {
		action = "up"
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is not set")
	}
	dbURL = config.NormalizeDatabaseURLForPgx(dbURL)
	// golang-migrate's pgx/v5 driver registers as "pgx5", not "postgres".
	dbURL = normalizeMigrateDatabaseURL(dbURL)

	m, err := migrate.New("file://db/migrations", dbURL)
	if err != nil {
		log.Fatalf("migrate.New: %v", err)
	}
	defer func() {
		srcErr, dbErr := m.Close()
		if srcErr != nil {
			log.Printf("migrate source close error: %v", srcErr)
		}
		if dbErr != nil {
			log.Printf("migrate db close error: %v", dbErr)
		}
	}()

	switch action {
	case "up":
		if err := m.Up(); err != nil && err != migrate.ErrNoChange {
			log.Fatalf("migrate up: %v", err)
		}
		log.Println("migrations applied successfully")

	case "down":
		if err := m.Down(); err != nil && err != migrate.ErrNoChange {
			log.Fatalf("migrate down: %v", err)
		}
		log.Println("migrations reversed successfully")

	case "force":
		rawV := flag.Arg(1)
		if rawV == "" {
			log.Fatal("migrate force: missing version argument")
		}
		v, err := strconv.Atoi(rawV)
		if err != nil || v < 0 {
			log.Fatalf("migrate force: invalid version %q", rawV)
		}
		if err := m.Force(v); err != nil {
			log.Fatalf("migrate force: %v", err)
		}
		log.Printf("forced migration version: %d", v)

	case "version":
		version, dirty, err := m.Version()
		if err != nil {
			log.Fatalf("migrate version: %v", err)
		}
		log.Printf("current version: %d (dirty: %v)", version, dirty)

	default:
		log.Fatalf("unknown action: %q — use 'up', 'down', 'force', or 'version'", action)
	}
}

func normalizeMigrateDatabaseURL(raw string) string {
	switch {
	case strings.HasPrefix(raw, "postgres://"):
		return "pgx5://" + strings.TrimPrefix(raw, "postgres://")
	case strings.HasPrefix(raw, "postgresql://"):
		return "pgx5://" + strings.TrimPrefix(raw, "postgresql://")
	default:
		return raw
	}
}
