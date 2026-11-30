//go:build migrate

package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres" // Register PostgreSQL driver for golang-migrate.
	_ "github.com/golang-migrate/migrate/v4/source/file"       // Register file source driver for golang-migrate.
	"github.com/rs/zerolog"
)

const (
	defaultMigrateAttempts = 20
	defaultMigrateTimeout  = time.Second
	migrationsSourceURL    = "file://migrations"
)

var errEmptyDatabaseURL = errors.New("migrate: database URL is empty")

func runMigrations(log *zerolog.Logger, databaseURL string) {
	if err := applyMigrations(log, databaseURL); err != nil {
		log.Fatal().Err(err).Msg("Migrate: failed")
	}
}

func applyMigrations(log *zerolog.Logger, databaseURL string) error {
	trimmedURL := strings.TrimSpace(databaseURL)
	if trimmedURL == "" {
		return errEmptyDatabaseURL
	}

	m, err := openMigrator(log, ensureSSLMode(trimmedURL))
	if err != nil {
		return err
	}

	defer closeMigrator(log, m)

	err = m.Up()
	if errors.Is(err, migrate.ErrNoChange) {
		log.Info().Msg("Migrate: no change")

		return nil
	}

	if err != nil {
		return fmt.Errorf("migrate up: %w", err)
	}

	log.Info().Msg("Migrate: up success")

	return nil
}

func openMigrator(log *zerolog.Logger, databaseURL string) (*migrate.Migrate, error) {
	var (
		m   *migrate.Migrate
		err error
	)

	for attempts := defaultMigrateAttempts; attempts > 0; attempts-- {
		m, err = migrate.New(migrationsSourceURL, databaseURL)
		if err == nil {
			return m, nil
		}

		log.Warn().Err(err).Int("attempts_left", attempts).Msg("Migrate: postgres is trying to connect")
		time.Sleep(defaultMigrateTimeout)
	}

	return nil, fmt.Errorf("migrate connect: %w", err)
}

func closeMigrator(log *zerolog.Logger, m *migrate.Migrate) {
	srcErr, dbErr := m.Close()
	if srcErr != nil {
		log.Error().Err(srcErr).Msg("Migrate: failed to close source")
	}

	if dbErr != nil {
		log.Error().Err(dbErr).Msg("Migrate: failed to close database")
	}
}

func ensureSSLMode(databaseURL string) string {
	if strings.Contains(databaseURL, "sslmode=") {
		return databaseURL
	}

	if strings.Contains(databaseURL, "?") {
		return databaseURL + "&sslmode=disable"
	}

	return databaseURL + "?sslmode=disable"
}
