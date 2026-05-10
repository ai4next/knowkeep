package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"github.com/cv70/knowkeep/internal/config"
)

func main() {
	var direction string
	flag.StringVar(&direction, "direction", "up", "migration direction: up or down")
	flag.Parse()

	cfg := config.Load()

	// Resolve migrations directory relative to project root
	execPath, _ := os.Executable()
	migrationsDir := filepath.Join(filepath.Dir(execPath), "..", "..", "migrations")
	// Fallback: when run from project root via `go run`
	if _, err := os.Stat(migrationsDir); os.IsNotExist(err) {
		migrationsDir = "migrations"
	}

	sourceURL := "file://" + migrationsDir
	databaseURL := cfg.Postgres.DSN()

	m, err := migrate.New(sourceURL, databaseURL)
	if err != nil {
		log.Fatalf("migrate init: %v", err)
	}

	log.Printf("running migrations from %s (%s)", migrationsDir, direction)

	switch direction {
	case "up":
		if err := m.Up(); err != nil && err != migrate.ErrNoChange {
			log.Fatalf("migrate up: %v", err)
		}
		log.Println("migrations complete")
	case "down":
		if err := m.Down(); err != nil && err != migrate.ErrNoChange {
			log.Fatalf("migrate down: %v", err)
		}
		log.Println("rollback complete")
	default:
		log.Fatalf("unknown direction: %s (use 'up' or 'down')", direction)
	}
}