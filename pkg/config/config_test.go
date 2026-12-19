package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/divilla/go-echo-template/pkg/config"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

const testFilePerm = 0o600

//nolint:paralleltest // Subtests mutate process environment variables and working directory.
func TestNewPrecedence(t *testing.T) {
	log := zerolog.Nop()

	t.Run("falls back to .env.example when .env is missing", func(t *testing.T) {
		unsetEnv(t, "PG_CONN", "APP_HOST", "APP_PORT")
		dir := t.TempDir()
		writeFile(t, dir, ".env.example", "PG_CONN=postgres://ex@localhost/exdb\nAPP_PORT=8001\n")
		t.Chdir(dir)

		cfg := config.New(&log, "config/missing.yaml")
		require.Equal(t, "postgres://ex@localhost/exdb", cfg.PGConn)
		require.Equal(t, "8001", cfg.AppPort)
		require.Equal(t, "localhost", cfg.AppHost)
	})

	t.Run(".env overrides .env.example per key", func(t *testing.T) {
		unsetEnv(t, "PG_CONN", "APP_HOST", "APP_PORT")
		dir := t.TempDir()
		writeFile(t, dir, ".env.example", "PG_CONN=postgres://ex@localhost/exdb\nAPP_PORT=8001\n")
		writeFile(t, dir, ".env", "PG_CONN=postgres://dot@localhost/dotdb\n")
		t.Chdir(dir)

		cfg := config.New(&log, "config/missing.yaml")
		require.Equal(t, "postgres://dot@localhost/dotdb", cfg.PGConn)
		require.Equal(t, "8001", cfg.AppPort)
	})

	t.Run("environment overrides .env and .env.example", func(t *testing.T) {
		unsetEnv(t, "PG_CONN", "APP_HOST", "APP_PORT")
		t.Setenv("PG_CONN", "postgres://env@localhost/envdb")

		dir := t.TempDir()
		writeFile(t, dir, ".env.example", "PG_CONN=postgres://ex@localhost/exdb\nAPP_PORT=8001\n")
		writeFile(t, dir, ".env", "PG_CONN=postgres://dot@localhost/dotdb\nAPP_PORT=8002\n")
		t.Chdir(dir)

		cfg := config.New(&log, "config/missing.yaml")
		require.Equal(t, "postgres://env@localhost/envdb", cfg.PGConn)
		require.Equal(t, "8002", cfg.AppPort)
	})
}

func unsetEnv(t *testing.T, keys ...string) {
	t.Helper()

	for _, key := range keys {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), testFilePerm))
}
